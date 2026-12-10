"""Estimate visit starts in three Istanbul time slots from timed visits."""

import argparse
from collections import defaultdict
import csv
from datetime import date, datetime, timedelta
import json
from pathlib import Path
from statistics import mean, median
from zoneinfo import ZoneInfo

from daily_baseline import WEEKDAY_HISTORY
from shop_forecast import DAY, load_shop_days


SLOTS = ("morning", "afternoon", "evening")
LOOKBACK = timedelta(weeks=8)


def load_slots(shop: Path) -> dict[date, tuple[int, ...] | None]:
    days = load_shop_days(shop / "daily.csv")
    expected = {row.day: row.values[0] if row.values is not None else None for row in days}
    counts = defaultdict(lambda: [0] * len(SLOTS))
    istanbul = ZoneInfo("Europe/Istanbul")
    with (shop / "visits.csv").open(newline="", encoding="utf-8-sig") as stream:
        reader = csv.DictReader(stream)
        if not {"day", "started_at"}.issubset(reader.fieldnames or ()):
            raise ValueError("Ziyaret CSV'sinde day ve started_at sütunları gerekli.")
        for row in reader:
            day = date.fromisoformat(row["day"] or "")
            started = datetime.fromisoformat(row["started_at"] or "")
            local = started.astimezone(istanbul) if started.tzinfo is not None else started
            if started.tzinfo is None or local.date() != day or not expected.get(day):
                raise ValueError(f"{day}: Saat dilimi, İstanbul tarihi veya gün kaydı geçersiz.")
            slot = int(local.hour >= 12) + int(local.hour >= 17)
            counts[day][slot] += 1

    for day, count in expected.items():
        if count is not None and sum(counts[day]) != count:
            raise ValueError(f"{day}: Saatli ziyaretler günlük ziyaret toplamıyla eşleşmiyor.")
    return {day: tuple(counts[day]) if count is not None else None for day, count in expected.items()}


def forecast_slots(days: dict[date, tuple[int, ...] | None], target: date) -> tuple[dict, dict]:
    recent = [(day, values) for day, values in sorted(days.items())
              if target - LOOKBACK <= day < target and values is not None]
    weekday = [values for day, values in recent if day.weekday() == target.weekday()]
    if len(weekday) < WEEKDAY_HISTORY:
        raise ValueError("Tahmin için aynı hafta gününden en az dört gözlem gerekiyor.")

    forecasts, reference = {}, {}
    for index, slot in enumerate(SLOTS):
        local = [values[index] for values in weekday]
        daily_average = mean(values[index] for _, values in recent)
        forecasts[slot] = (sum(local) + 2 * daily_average) / (len(local) + 2)
        reference[slot] = median(local[-WEEKDAY_HISTORY:])
    return forecasts, reference


def backtest(days: dict[date, tuple[int, ...] | None], first: date) -> dict:
    errors = {slot: [] for slot in SLOTS}
    for target, actual in sorted(days.items()):
        if target < first or actual is None:
            continue
        estimate, reference = forecast_slots(days, target)
        for slot, count in zip(SLOTS, actual, strict=True):
            errors[slot].append((abs(estimate[slot] - count), abs(reference[slot] - count)))
    if not errors[SLOTS[0]]:
        raise ValueError("Değerlendirilebilir gün yok.")
    return {
        slot: {
            "days": len(rows),
            "mae": round(mean(model for model, _ in rows), 2),
            "weekday_median_mae": round(mean(reference for _, reference in rows), 2),
        }
        for slot, rows in errors.items()
    }


def main() -> None:
    parser = argparse.ArgumentParser(description="Yarın için ziyaretlerin gün içi dağılımını tahmin eder.")
    parser.add_argument("--shop", required=True, type=Path)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--start", type=date.fromisoformat)
    mode.add_argument("--test-from", type=date.fromisoformat)
    args = parser.parse_args()
    try:
        days = load_slots(args.shop)
        if not days:
            raise ValueError("Saatli ziyaret geçmişi yok.")
        if args.test_from is not None:
            result = backtest(days, args.test_from)
        else:
            target = args.start or max(days) + DAY
            forecast, _ = forecast_slots(days, target)
            result = {"day": target.isoformat(), "expected_visits": {slot: round(value, 2)
                                                                   for slot, value in forecast.items()}}
        print(json.dumps(result, indent=2))
    except (OSError, ValueError) as exc:
        parser.exit(1, f"{exc}\n")


if __name__ == "__main__":
    main()
