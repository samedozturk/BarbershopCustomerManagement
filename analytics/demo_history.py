"""Replay completed demo days using only records known before each forecast."""
import argparse
from collections import defaultdict
import csv
from datetime import date
import io

from daily_baseline import run_local_sql
from hybrid_forecast import forecast
from shop_forecast import DAY, ShopDay


def replay(business_id: int, history_from: date, today: date, members: list[int]) -> str:
    snapshot = run_local_sql("prediction_snapshot.sql", business_id=str(business_id),
                             history_from=history_from.isoformat())
    totals = defaultdict(lambda: [0, 0])
    for row in csv.DictReader(io.StringIO(snapshot)):
        if row["today"] != today.isoformat():
            raise ValueError("Gün değişti. Demo kurulumunu yeniden çalıştır.")
        if not row["day"]:
            continue
        for member in (None, int(row["membership_id"])):
            values = totals[member, date.fromisoformat(row["day"])]
            values[0] += 1
            values[1] += int(row["revenue_cents"])

    def predict(target, member, horizon):
        # A forecast for tomorrow is issued the previous evening.
        history = [ShopDay(day, tuple(totals[member, day]), False, "", "")
                   for day in (target - i * DAY for i in range(57, 1, -1))]
        bounds = forecast(history, target, horizon)
        return bounds["visit_count"], bounds["revenue_cents"]

    statements = ["BEGIN;"]
    for offset in range(30, -1, -1):
        target = today - offset * DAY
        for member in (None, *members):
            visits, revenue = predict(target, member, 1)
            statements.append(f"""
                INSERT INTO daily_activity_forecasts
                    (business_id, membership_id, target_date, visit_count, revenue_cents, generated_at)
                VALUES ({business_id}, {member or 'NULL'}, '{target}', {visits.point:.2f}, {round(revenue.point)},
                    ('{target}'::timestamp AT TIME ZONE 'Europe/Istanbul') - interval '2 hours');
            """)
    monday = today - today.weekday() * DAY
    for weeks in range(4, -1, -1):
        target = monday - weeks * 7 * DAY
        visits, revenue = predict(target, None, 7)
        statements.append(f"""
            INSERT INTO weekly_forecasts
                (business_id, week_start, visit_low, visit_high, revenue_low_cents, revenue_high_cents, created_at)
            VALUES ({business_id}, '{target}', {visits.low}, {visits.high}, {revenue.low}, {revenue.high},
                    ('{target}'::timestamp AT TIME ZONE 'Europe/Istanbul') - interval '2 hours');
        """)
    statements.append("COMMIT;")
    return "\n".join(statements)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("business_id", type=int)
    parser.add_argument("history_from", type=date.fromisoformat)
    parser.add_argument("today", type=date.fromisoformat)
    parser.add_argument("members", type=int, nargs="+")
    args = parser.parse_args()
    print(replay(args.business_id, args.history_from, args.today, args.members))
