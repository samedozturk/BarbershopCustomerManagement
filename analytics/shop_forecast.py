"""Evaluate shop visit and recorded revenue forecasts for 1, 7 and 30 calendar days."""

import argparse
from collections import deque
import csv
from dataclasses import dataclass
from datetime import date, timedelta
import json
from math import cos, pi, sin
from pathlib import Path
from statistics import mean, median

from daily_baseline import WEEKDAY_HISTORY
from train_daily import (
    Example, MIN_CALIBRATION_DAYS, MIN_TRAIN_DAYS, Prediction, evaluate, fit_models,
    interval_metrics, interval_padding, split_examples,
)


HORIZONS = (1, 7, 30)
METRICS = ("visit_count", "revenue_cents")
DAY = timedelta(days=1)
RECENT_DAYS = 28


@dataclass(frozen=True)
class ShopDay:
    day: date
    values: tuple[int, int] | None
    planned_closed: bool
    religious_phase: str
    national_phase: str


def load_shop_days(path: Path) -> list[ShopDay]:
    with path.open(newline="", encoding="utf-8-sig") as stream:
        reader = csv.DictReader(stream)
        if not {"day", "status", *METRICS}.issubset(reader.fieldnames or ()):
            raise ValueError("CSV sütunları day, status, visit_count ve revenue_cents olmalı.")
        days = []
        for row in reader:
            day = date.fromisoformat(row["day"] or "")
            status = row["status"]
            if days and day != days[-1].day + DAY:
                raise ValueError("CSV kesintisiz ve tarih sırasına göre olmalı. Eksik günleri missing olarak yaz.")
            if status not in ("open", "closed", "missing"):
                raise ValueError("Gün durumu open, closed veya missing olmalı.")
            if status == "missing":
                if any(row[name] != "" for name in METRICS):
                    raise ValueError("Eksik bir günün sayı ve gelir alanları boş olmalı.")
                values = None
            else:
                values = (int(row["visit_count"]), int(row["revenue_cents"]))
                if min(values) < 0 or (status == "closed" and values != (0, 0)):
                    raise ValueError("Sayılar negatif olamaz. Kapalı günün sayı ve geliri sıfır olmalı.")
            planned = row.get("planned_closed", "0")
            if planned not in ("0", "1") or (planned == "1" and status == "open"):
                raise ValueError("Planlı kapalı günlerde planned_closed 1, diğer günlerde 0 olmalı.")
            days.append(ShopDay(day, values, planned == "1", row.get("religious_phase", ""), row.get("national_phase", "")))
    return days


def examples_for(days: list[ShopDay], horizon: int, metric: int) -> list[Example]:
    history = [deque(maxlen=WEEKDAY_HISTORY) for _ in range(7)]
    examples = []
    for index, day in enumerate(days):
        window = days[index:index + horizon]
        if len(window) != horizon:
            break
        if all(row.values is not None for row in window):
            expected = 0.0
            for row in window:
                if row.planned_closed:
                    continue
                prior = history[row.day.weekday()]
                if len(prior) < WEEKDAY_HISTORY:
                    break
                expected += median(prior)
            else:
                if not all(row.planned_closed for row in window):
                    month = 2 * pi * (day.day.timetuple().tm_yday - 1) / 365.25
                    recent = [row.values[metric] for row in days[max(0, index - RECENT_DAYS):index] if row.values is not None]
                    features = (
                        day.day.weekday(), sin(month), cos(month),
                        expected, mean(recent) if recent else float("nan"),
                        sum(not row.planned_closed for row in window),
                        *(sum(getattr(row, key) == phase for row in window)
                          for key in ("religious_phase", "national_phase")
                          for phase in ("pre_holiday", "holiday", "post_holiday")),
                    )
                    actual = sum(row.values[metric] for row in window if row.values is not None)
                    examples.append(Example(day.day, features, actual, expected))
        if day.values is not None and not day.planned_closed:
            history[day.day.weekday()].append(day.values[metric])
    return examples


def split_windows(examples: list[Example], horizon: int, test_from: date):
    training, calibration, test = split_examples(examples, test_from)
    window_length = timedelta(days=horizon)
    # A training or calibration label cannot use outcomes inside the next block.
    training = [row for row in training if row.day + window_length <= calibration[0].day]
    calibration = [row for row in calibration if row.day + window_length <= test[0].day]
    if len(training) < MIN_TRAIN_DAYS or len(calibration) < MIN_CALIBRATION_DAYS:
        raise ValueError(f"{horizon} günlük kesişmeyen dönemler için yeterli veri yok.")
    return training, calibration, test


def recent_ticket_cents(days: list[ShopDay]) -> dict[date, float]:
    tickets = {}
    for index, day in enumerate(days):
        history = [row.values for row in days[max(0, index - RECENT_DAYS):index] if row.values is not None]
        visits = sum(count for count, _ in history)
        if visits:
            tickets[day.day] = sum(cents for _, cents in history) / visits
    return tickets


def weekly_comparison(
    days: list[ShopDay], forecasts: dict[str, tuple[Prediction, int]],
) -> dict | None:
    if len(days) < 7 or any(row.values is None for row in days[-7:]):
        return None
    start = days[-7].day
    if any(name not in forecasts or forecasts[name][0][0] != start for name in METRICS):
        return None

    comparison = {
        "from": start.isoformat(),
        "through": days[-1].day.isoformat(),
        "alerts": [],
    }
    for name, label, unit in (("visit_count", "visits", 1), ("revenue_cents", "revenue_tl", 100)):
        (_, actual, _, _, lower, upper), padding = forecasts[name]
        lower, upper = max(0, lower - padding), upper + padding
        status = "below" if actual < lower else "above" if actual > upper else "within"
        comparison[label] = {
            "actual": actual / unit, "expected_low": lower / unit, "expected_high": upper / unit, "status": status,
        }
        if status != "within":
            comparison["alerts"].append(f"{label}_{status}_expected")

    visit_count = forecasts["visit_count"][0][1]
    recent_tickets = []
    recent_totals = []
    for offset in range(7, 57, 7):
        values = [row.values for row in days[-offset - 7:-offset]]
        if len(values) == 7 and all(value is not None for value in values):
            visits = sum(count for count, _ in values)
            revenue = sum(cents for _, cents in values)
            if offset <= 28:
                recent_totals.append(revenue)
            if visits:
                recent_tickets.append(revenue / visits)

    comparison["recent_weekly_revenue_tl"] = None
    if len(recent_totals) == 4:
        low, high = min(recent_totals), max(recent_totals)
        comparison["recent_weekly_revenue_tl"] = {
            "low": low / 100,
            "high": high / 100,
            "within_recent_range": low <= forecasts["revenue_cents"][0][1] <= high,
        }

    comparison["revenue_per_visit_tl"] = None
    if visit_count and len(recent_tickets) >= 4:
        actual_ticket = forecasts["revenue_cents"][0][1] / visit_count
        low, high = min(recent_tickets), max(recent_tickets)
        comparison["revenue_per_visit_tl"] = {
            "actual": round(actual_ticket / 100, 2),
            "recent_low": round(low / 100, 2),
            "recent_high": round(high / 100, 2),
            "within_recent_range": low <= actual_ticket <= high,
        }
    return comparison


def benchmark(days: list[ShopDay], test_from: date) -> dict:
    rows = []
    weekly_forecasts = {}
    tickets = recent_ticket_cents(days)
    for horizon in HORIZONS:
        for metric, name in enumerate(METRICS):
            training, calibration, test = split_windows(examples_for(days, horizon, metric), horizon, test_from)
            models = fit_models(training)
            calibration_predictions, _ = evaluate(models, calibration)
            padding = interval_padding(calibration_predictions)
            predictions, _ = evaluate(models, test)
            if horizon == 7:
                weekly_forecasts[name] = (predictions[-1], padding)
            coverage, width = interval_metrics(predictions, padding)
            unit = 100 if name == "revenue_cents" else 1
            rows.append({
                "days": horizon, "metric": "revenue_tl" if metric else "visits",
                "test_days": len(test), "test_from": test[0].day.isoformat(), "last_forecast_day": test[-1].day.isoformat(),
                "baseline_mae": round(mean(abs(actual - baseline) for _, actual, baseline, _, _, _ in predictions) / unit, 2),
                "model_mae": round(mean(abs(actual - point) for _, actual, _, point, _, _ in predictions) / unit, 2),
                "coverage_percent": round(coverage * 100, 1), "interval_width": round(width / unit, 2),
            })
            if name == "visit_count":
                baseline_error = sum(abs(actual - baseline) for _, actual, baseline, _, _, _ in calibration_predictions)
                model_error = sum(abs(actual - point) for _, actual, _, point, _, _ in calibration_predictions)
                visit_method = "model" if model_error < baseline_error else "weekday_baseline"
                visit_counts = {
                    day: point if visit_method == "model" else baseline
                    for day, _, baseline, point, _, _ in predictions
                }
            else:
                matched = [row for row in predictions if row[0] in tickets and row[0] in visit_counts]
                if matched:
                    rows[-1]["recent_ticket_comparison"] = {
                        "visit_method": visit_method,
                        "test_windows": len(matched),
                        "mae_tl": round(mean(abs(actual - visit_counts[day] * tickets[day])
                                             for day, actual, _, _, _, _ in matched) / 100, 2),
                        "weekday_baseline_mae_tl": round(mean(abs(actual - baseline)
                                                              for _, actual, baseline, _, _, _ in matched) / 100, 2),
                        "direct_model_mae_tl": round(mean(abs(actual - point)
                                                         for _, actual, _, point, _, _ in matched) / 100, 2),
                    }
    return {"metrics": rows, "latest_week": weekly_comparison(days, weekly_forecasts)}


def main() -> None:
    parser = argparse.ArgumentParser(description="1, 7 ve 30 günlük ziyaret ve gelir tahminini ölçer.")
    parser.add_argument("--csv", required=True, type=Path)
    parser.add_argument("--test-from", required=True, type=date.fromisoformat)
    parser.add_argument("--report", type=Path)
    args = parser.parse_args()
    try:
        text = json.dumps(benchmark(load_shop_days(args.csv), args.test_from), indent=2)
        if args.report is not None:
            with args.report.open("x", encoding="utf-8") as stream:
                stream.write(text + "\n")
    except (OSError, TypeError, ValueError) as exc:
        parser.exit(1, f"{exc}\n")
    print(text)


if __name__ == "__main__":
    main()
