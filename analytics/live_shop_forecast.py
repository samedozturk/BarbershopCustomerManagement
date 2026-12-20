"""Forecast shop demand and recorded revenue from local PostgreSQL visits."""

import argparse
from collections import deque
import csv
from dataclasses import replace
from datetime import date, datetime
import io
import json
from pathlib import Path
import subprocess
from typing import NamedTuple
from zoneinfo import ZoneInfo

from daily_baseline import WEEKDAY_HISTORY, run_local_sql
from shop_forecast import DAY, HORIZONS, METRICS, RECENT_DAYS, ShopDay, examples_for, load_shop_days, window_features
from train_daily import MIN_CALIBRATION_DAYS, MIN_TRAIN_DAYS, evaluate, fit_models, interval_padding, predict_quantiles


LIVE_MINIMUMS = {1: (50, 18), 7: (40, 16), 30: (MIN_TRAIN_DAYS, MIN_CALIBRATION_DAYS)}


class Forecast(NamedTuple):
    point: float
    low: int
    high: int
    weekday_baseline: float


def load_forecast_csv(path: Path) -> list[ShopDay]:
    return [replace(day, planned_closed=False, religious_phase="", national_phase="")
            for day in load_shop_days(path)]


def load_day_status(path: Path) -> dict[date, str]:
    with path.open(newline="", encoding="utf-8-sig") as stream:
        reader = csv.DictReader(stream)
        if not {"day", "status"}.issubset(reader.fieldnames or ()):
            raise ValueError("Gün durumu CSV'sinde day ve status sütunları olmalı.")
        statuses = {}
        for row in reader:
            day = date.fromisoformat(row["day"] or "")
            status = row["status"]
            if day in statuses or status not in ("open", "closed", "missing"):
                raise ValueError(f"{day}: Tek gün durumu gir. Seçenekler open, closed ve missing.")
            statuses[day] = status
    return statuses


def forecast_history(
    business_id: int, history_from: date, starts_on: date, today: date, day_status: Path | None = None,
) -> list[ShopDay]:
    if not history_from < today <= starts_on:
        raise ValueError("Geçmiş başlangıcı bugünden önce, tahmin başlangıcı bugün veya ileride olmalı.")
    output = run_local_sql(
        "daily_shop_totals.sql", business_id=str(business_id),
        from_day=history_from.isoformat(), to_day=today.isoformat(),
    )
    days = [
        ShopDay(date.fromisoformat(row["day"]), (int(row["visit_count"]), int(row["revenue_cents"])), False, "", "")
        for row in csv.DictReader(io.StringIO(output))
    ]
    if not days:
        raise ValueError("İşletme bulunamadı veya tamamlanmış gün yok.")
    if day_status is not None:
        statuses = load_day_status(day_status)
        for index, day in enumerate(days):
            status = statuses.get(day.day)
            if status == "closed" and day.values != (0, 0):
                raise ValueError(f"{day.day}: Kapalı işaretlenen günde kayıtlı ziyaret veya gelir var.")
            if status == "missing":
                days[index] = replace(day, values=None)
    return days


def forecast(
    days: list[ShopDay], starts_on: date, horizon: int, *,
    minimums: tuple[int, int] | None = None,
) -> dict[str, Forecast]:
    if not days:
        raise ValueError("Tahmin için geçmiş ziyaret verisi gerekiyor.")
    if not any(day.values and day.values[0] for day in days):
        raise ValueError("Seçilen tamamlanmış kayıtlarda iptal edilmemiş ziyaret yok.")
    if starts_on <= days[-1].day:
        raise ValueError("Tahmin dönemi geçmişle çakışamaz.")
    recent = days[-RECENT_DAYS:]
    window = [ShopDay(starts_on + offset * DAY, None, False, "", "") for offset in range(horizon)]
    weekdays = [deque(maxlen=WEEKDAY_HISTORY) for _ in range(7)]
    for row in days:
        if row.values is not None:
            weekdays[row.day.weekday()].append(row.values)
    forecasts = {}
    min_training, min_calibration = minimums or LIVE_MINIMUMS[horizon]
    for metric, name in enumerate(METRICS):
        examples = examples_for(days, horizon, metric)
        calibration = examples[-min_calibration:]
        training = [row for row in examples[:-min_calibration]
                    if row.day + horizon * DAY <= calibration[0].day]
        if len(training) < min_training:
            raise ValueError(f"{horizon} günlük tahmin için yeterli tamamlanmış geçmiş yok.")

        history = [deque(values[metric] for values in entries) for entries in weekdays]
        features = window_features(window, history, recent, metric)
        if features is None:
            raise ValueError(f"{horizon} günlük tahmin için aynı hafta günlerinden yeterli kayıt yok.")
        models = fit_models(training)
        padding = interval_padding(evaluate(models, calibration)[0])
        [(point, lower, upper)], _ = predict_quantiles(models, [features])
        forecasts[name] = Forecast(point, max(0, lower - padding), upper + padding, features[3])
    return forecasts


def main() -> None:
    from hybrid_forecast import forecast as hybrid_forecast

    parser = argparse.ArgumentParser(description="PostgreSQL veya CSV'den 1, 7 ve 30 günlük tahmin üretir.")
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--business-id", type=int)
    source.add_argument("--csv", type=Path)
    parser.add_argument("--history-from", type=date.fromisoformat)
    parser.add_argument("--day-status", type=Path, help="PostgreSQL geçmişi için gün durumu CSV'si")
    parser.add_argument("--start", type=date.fromisoformat, help="Tahminin ilk günü")
    parser.add_argument("--horizon", type=int, choices=HORIZONS, nargs="+", default=HORIZONS)
    args = parser.parse_args()
    try:
        if args.business_id is not None:
            if not 1 <= args.business_id <= 2**63 - 1 or args.history_from is None:
                parser.error("Geçerli bir işletme kimliği ve --history-from gir.")
            today = datetime.now(ZoneInfo("Europe/Istanbul")).date()
            start = args.start or today
            days = forecast_history(args.business_id, args.history_from, start, today, args.day_status)
        else:
            if args.day_status is not None:
                parser.error("--day-status yalnızca PostgreSQL geçmişiyle kullanılabilir.")
            days = load_forecast_csv(args.csv)
            if not days:
                raise ValueError("CSV'de geçmiş gün yok.")
            start = args.start or days[-1].day + DAY
            days = [day for day in days if day.day < start
                    and (args.history_from is None or day.day >= args.history_from)]
        results = {
            horizon: {name: {"point": result.point, "low": result.low, "high": result.high}
                      for name, result in hybrid_forecast(days, start, horizon).items()}
            for horizon in args.horizon
        }
    except subprocess.CalledProcessError as exc:
        parser.exit(1, exc.stderr or "Geçmiş ziyaretler okunamadı.\n")
    except (OSError, subprocess.TimeoutExpired, ValueError, OverflowError) as exc:
        parser.exit(1, f"{exc}\n")
    print(json.dumps({"start": start.isoformat(), "history_through": days[-1].day.isoformat(),
                      "forecasts": results}, indent=2))


if __name__ == "__main__":
    main()
