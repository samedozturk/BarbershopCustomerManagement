"""Generate and atomically publish read-only API forecasts from PostgreSQL records."""

import argparse
from collections import defaultdict
import csv
from datetime import date, timedelta
import io
import json
from pathlib import Path
import subprocess

from customer_return_baseline import observations_from_dates
from customer_return_model import estimate_customer, fit_return_probability, fit_return_timing, predict_distribution
from daily_baseline import run_local_sql
from generate_shop_data import date_range
from intraday_forecast import forecast_slots
from live_shop_forecast import forecast, load_day_status
from shop_forecast import DAY, ShopDay


def allocate_employee_revenue(revenue: dict[str, int], recent_revenue: dict[int | None, int]) -> list[dict]:
    recipients = sorted(
        ((member, amount) for member, amount in recent_revenue.items() if amount > 0),
        key=lambda entry: (-entry[1], entry[0] is None, entry[0]),
    )
    total = sum(amount for _, amount in recipients)
    low, point, high = revenue["low"], revenue["point"], revenue["high"]
    # Allocate the lower bound and both increments separately to preserve ordered bounds.
    components = (low, point - low, high - point)
    previous = (0, 0, 0)
    accumulated = 0
    result = []
    for membership_id, amount in recipients:
        accumulated += amount
        # Round cumulative shares of whole kuruş. The final recipient closes the total exactly.
        current = tuple((part * accumulated + total // 2) // total for part in components)
        share_low, point_increment, high_increment = (value - before for value, before in zip(current, previous))
        share_point = share_low + point_increment
        result.append({
            "membership_id": membership_id, "share": amount / total,
            "revenue_cents": {"point": share_point, "low": share_low, "high": share_point + high_increment},
        })
        previous = current
    return result


def activity_prediction(days: list[ShopDay], slots: dict, target: date) -> dict:
    result = {}
    if not any(day.values and day.values[0] for day in days):
        return result
    try:
        bounds = forecast(days, target, 1)
    except ValueError:
        pass
    else:
        result["visit_count"] = round(bounds["visit_count"].point, 2)
        result["revenue_cents"] = round(bounds["revenue_cents"].point)
    try:
        expected, _ = forecast_slots(slots, target)
    except ValueError:
        pass
    else:
        result["intraday"] = {key: round(value, 2) for key, value in expected.items()}
    return result


def publication(rows: list[dict[str, str]], history_from: date, statuses: dict[date, str]) -> list[tuple]:
    today = date.fromisoformat(rows[0]["today"])
    if not history_from < today:
        raise ValueError("Geçmiş başlangıcı bugünden önce olmalı.")
    totals = defaultdict(lambda: [0, 0])
    counts = defaultdict(lambda: [0, 0, 0])
    member_totals = defaultdict(lambda: defaultdict(lambda: [0, 0]))
    member_slots = defaultdict(lambda: defaultdict(lambda: [0, 0, 0]))
    customers = defaultdict(set)
    revisions = {}
    recent_revenue = defaultdict(int)
    recent_from = today - timedelta(days=28)
    for row in rows:
        customer = row["customer_id"]
        if customer:
            revisions[customer] = int(row["revision"])
        if not row["day"]:
            continue
        day = date.fromisoformat(row["day"])
        if statuses.get(day) == "closed":
            raise ValueError(f"{day}: Kapalı işaretlenen günde kayıtlı ziyaret var.")
        if statuses.get(day) == "missing":
            continue
        hour = int(row["hour"])
        revenue_cents = int(row["revenue_cents"])
        totals[day][0] += 1
        totals[day][1] += revenue_cents
        if recent_from <= day < today:
            membership = row.get("membership_id")
            recent_revenue[int(membership) if membership else None] += revenue_cents
        slot = int(hour >= 12) + int(hour >= 17)
        counts[day][slot] += 1
        membership = row.get("membership_id")
        if membership and day < today:
            member = int(membership)
            member_totals[member][day][0] += 1
            member_totals[member][day][1] += revenue_cents
            member_slots[member][day][slot] += 1
        if customer:
            customers[customer].add(day)

    calendar = list(date_range(history_from, today))
    missing = sorted(day for day, status in statuses.items() if status == "missing" and history_from <= day <= today)
    missing_days = set(missing)
    days = [ShopDay(day, None if day in missing_days else tuple(totals[day]), False, "", "") for day in calendar]
    slots = {day: None if day in missing_days else tuple(counts[day]) for day in calendar}
    results = []
    for horizon in (1, 30):
        try:
            bounds = forecast(days, today, horizon)
        except ValueError:
            continue
        result = {name: {"point": round(value.point, 2), "low": value.low, "high": value.high}
                  for name, value in bounds.items()}
        if "revenue_cents" in result:
            revenue = result["revenue_cents"]
            revenue["point"] = round(bounds["revenue_cents"].point)
            result["employee_revenue"] = allocate_employee_revenue(revenue, recent_revenue)
        results.append(("business", today, horizon, None, result))

    tomorrow = today + DAY
    activity = activity_prediction(days, slots, tomorrow)
    if activity:
        results.append(("activity", tomorrow, None, None, activity))
        if "intraday" in activity:
            results.append(("intraday", tomorrow, None, None, activity["intraday"]))
    for member, member_days in member_totals.items():
        first_day = min(member_days)
        member_calendar = [day for day in calendar if day >= first_day]
        history = [ShopDay(day, None if day in missing_days else tuple(member_days[day]), False, "", "")
                   for day in member_calendar]
        hours = {day: None if day in missing_days else tuple(member_slots[member][day]) for day in member_calendar}
        result = activity_prediction(history, hours, tomorrow)
        if result:
            results.append(("activity", tomorrow, member, None, result))

    observations = list(observations_from_dates(customers, missing, tomorrow))
    latest = {row.customer_id: row for row in observations}
    timing = fit_return_timing(observations, today - timedelta(days=60), today)
    eligible = [row for row in latest.values() if len(row.prior_intervals) >= 2
                and row.duration >= (today - row.day).days]
    distributions = {}
    if eligible and (model := fit_return_probability(observations, today)) is not None:
        distributions = {row.customer_id: distribution for row, distribution in
                         zip(eligible, predict_distribution(model, eligible), strict=True)}
    for customer, revision in revisions.items():
        estimate = estimate_customer(latest.get(customer), today, timing, distributions.get(customer))
        results.append(("customer", None, customer, revision, estimate))
    return results


def publish(business_id: int, history_from: date, statuses: dict[date, str]) -> int:
    rows = list(csv.DictReader(io.StringIO(run_local_sql(
        "prediction_snapshot.sql", business_id=str(business_id), history_from=history_from.isoformat(),
    ))))
    if not rows:
        raise ValueError("İşletme bulunamadı.")
    results = publication(rows, history_from, statuses)
    if not results:
        return 0
    batch = io.StringIO()
    batch.write(
        "BEGIN;\nCREATE TEMP TABLE prediction_batch"
        " (kind text, target date, key bigint, revision bigint, result jsonb);\n"
        "COPY prediction_batch FROM STDIN WITH CSV;\n"
    )
    csv.writer(batch, lineterminator="\n").writerows(
        (*fields, json.dumps(result, allow_nan=False)) for *fields, result in results
    )
    batch.write("\\.\n")
    run_local_sql(
        "publish_prediction_results.sql", sql_prefix=batch.getvalue(),
        business_id=str(business_id), generated_at=rows[0]["snapshot_at"],
    )
    return len(results)


def main() -> None:
    parser = argparse.ArgumentParser(description="Mobil API için PostgreSQL tahminlerini üretir.")
    parser.add_argument("--business-id", type=int, required=True)
    parser.add_argument("--history-from", type=date.fromisoformat, required=True)
    parser.add_argument("--day-status", type=Path)
    args = parser.parse_args()
    if not 1 <= args.business_id <= 2**63 - 1:
        parser.error("Pozitif işletme kimliği gir.")
    try:
        statuses = load_day_status(args.day_status) if args.day_status else {}
        count = publish(args.business_id, args.history_from, statuses)
    except subprocess.CalledProcessError:
        parser.exit(1, "PostgreSQL tahmin okuma veya kayıt işlemi başarısız.\n")
    except (OSError, ValueError, subprocess.TimeoutExpired) as exc:
        parser.exit(1, f"{exc}\n")
    print(f"Hesaplanan tahmin kaydı: {count}")


if __name__ == "__main__":
    main()
