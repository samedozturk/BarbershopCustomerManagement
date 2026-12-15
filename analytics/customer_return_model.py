"""Learn the daily probability of a customer's next visit."""

import argparse
from collections.abc import Iterator
from datetime import date
import json
from itertools import chain
from math import ceil, floor
from pathlib import Path
from statistics import mean, median, quantiles

import numpy as np
from sklearn.ensemble import HistGradientBoostingClassifier, HistGradientBoostingRegressor

from customer_return_baseline import ReturnObservation, return_observations
from shop_forecast import DAY


HORIZON = 120
MIN_TIMING_RETURNS = 40
MIN_PROBABILITY_RETURNS = 20
PROBABILITY_HORIZONS = (30, 60, HORIZON)
MAX_MEDIAN_DIFFERENCE_DAYS = 7


def frequent_segment(gaps: tuple[int, ...]) -> str | None:
    if len(gaps) < 3 or median(gaps) > 21:
        return None
    return "regular" if max(gaps) - min(gaps) <= 7 else "variable"


def timing_features(row: ReturnObservation) -> tuple:
    gaps = row.prior_intervals
    return row.day.weekday(), row.day.month, row.visits_seen, median(gaps), min(gaps), max(gaps), gaps[-1]


def timing_metrics(errors: list[int]) -> dict:
    return {
        "mae_days": round(mean(errors), 2) if errors else None,
        "within_4_days_percent": round(100 * mean(error <= 4 for error in errors), 1) if errors else None,
    }


def fit_timing(rows: list[ReturnObservation]) -> HistGradientBoostingRegressor | None:
    if len(rows) < MIN_TIMING_RETURNS:
        return None
    return HistGradientBoostingRegressor(
        loss="absolute_error", categorical_features=[0, 1], max_leaf_nodes=7, max_iter=80,
        early_stopping=False, random_state=0,
    ).fit(np.asarray([timing_features(row) for row in rows]), [row.duration for row in rows])


def within_median_limit(model_days: int, median_days: int) -> bool:
    return abs(model_days - median_days) <= MAX_MEDIAN_DIFFERENCE_DAYS


def fit_return_timing(rows: list[ReturnObservation], test_from: date, as_of: date):
    training, validation = [], []
    for row in rows:
        end = row.day + row.duration * DAY
        if (not row.returned or row.duration > HORIZON or end > as_of
                or frequent_segment(row.prior_intervals) != "regular"):
            continue
        if row.day >= test_from:
            validation.append(row)
        elif end < test_from:
            training.append(row)
    if len(validation) < MIN_TIMING_RETURNS:
        return None
    model = fit_timing(training)
    if model is None:
        return None
    predicted = model.predict(np.asarray([timing_features(row) for row in validation]))
    residuals = [row.duration - round(days) for row, days in zip(validation, predicted, strict=True)]
    lower, _, upper = quantiles(residuals, n=4, method="inclusive")
    return model, lower, upper


def estimate_customer(latest: ReturnObservation | None, as_of: date, timing=None,
                      distribution: np.ndarray | None = None) -> dict:
    if latest is None or len(latest.prior_intervals) < 2:
        return {"method": None, "status": "insufficient_history", "probabilities": None}
    if not latest.returned and latest.duration < (as_of - latest.day).days:
        return {"method": None, "status": "missing_records", "probabilities": None}

    probabilities = None if distribution is None else {
        str(horizon): round(float(distribution[horizon - 1]), 4) for horizon in PROBABILITY_HORIZONS
    }
    method = "median"
    low, point, high = quantiles(latest.prior_intervals, n=4, method="inclusive")
    if timing is not None and frequent_segment(latest.prior_intervals) == "regular":
        model, lower_error, upper_error = timing
        estimate = round(model.predict(np.asarray([timing_features(latest)]))[0])
        if within_median_limit(estimate, round(point)):
            method = "timing_model"
            point = estimate
            low, high = max(1, point + min(0, lower_error)), point + max(0, upper_error)

    lower_day = latest.day + floor(low) * DAY
    estimate = latest.day + round(point) * DAY
    upper_day = latest.day + ceil(high) * DAY
    if upper_day < as_of:
        return {"method": method, "status": "estimate_elapsed", "probabilities": probabilities}
    return {
        "method": method, "status": "available",
        "estimated_date": estimate.isoformat() if estimate >= as_of else None,
        "from": max(as_of, lower_day).isoformat(), "through": upper_day.isoformat(), "probabilities": probabilities,
    }


def predict_customer(shop: Path, customer_id: str, test_from: date, as_of: date) -> dict:
    if test_from > as_of:
        raise ValueError("Test başlangıcı tahmin tarihinden sonra olamaz.")
    rows = list(return_observations(shop, as_of))
    latest = max((row for row in rows if row.customer_id == customer_id and row.day <= as_of),
                 default=None, key=lambda row: row.day)
    timing = (fit_return_timing(rows, test_from, as_of)
              if latest is not None and frequent_segment(latest.prior_intervals) == "regular" else None)
    return estimate_customer(latest, as_of, timing)

def daily_features(row: ReturnObservation, duration: int) -> Iterator[tuple]:
    gaps = row.prior_intervals
    typical = median(gaps) if gaps else np.nan
    last = gaps[-1] if gaps else np.nan
    for offset in range(1, duration + 1):
        day = row.day + offset * DAY
        yield offset, day.weekday(), day.month, row.visits_seen, typical, last


def training_labels(row: ReturnObservation, test_from: date) -> list[bool]:
    duration = min(row.duration, (test_from - row.day).days - 1, HORIZON)
    if duration <= 0:
        return []
    return [False] * (duration - 1) + [row.returned and duration == row.duration]


def fit_return_probability(rows: list[ReturnObservation], as_of: date) -> HistGradientBoostingClassifier | None:
    training, labels = [], []
    for row in rows:
        if outcomes := training_labels(row, as_of):
            training.extend(daily_features(row, len(outcomes)))
            labels.extend(outcomes)
    if sum(labels) < MIN_PROBABILITY_RETURNS or all(labels):
        return None
    return fit_daily_probability(training, labels)


def fit_daily_probability(training: list[tuple], labels: list[bool]) -> HistGradientBoostingClassifier:
    return HistGradientBoostingClassifier(
        categorical_features=[1, 2], max_leaf_nodes=15, max_iter=100, early_stopping=False, random_state=0,
    ).fit(np.asarray(training), labels)


def predict_distribution(model: HistGradientBoostingClassifier, rows: list[ReturnObservation]) -> np.ndarray:
    features = [features for row in rows for features in daily_features(row, HORIZON)]
    daily_risk = model.predict_proba(np.asarray(features))[:, 1].reshape(len(rows), HORIZON)
    return 1 - np.cumprod(1 - daily_risk, axis=1)


def return_dates(day: date, distribution: np.ndarray) -> tuple[date, date, date] | None:
    probability = float(distribution[-1])
    if probability == 0:
        return None
    offsets = np.searchsorted(distribution, probability * np.array([0.25, 0.5, 0.75])) + 1
    return tuple(day + int(offset) * DAY for offset in offsets)


def observed_return_by(row: ReturnObservation, horizon: int) -> bool | None:
    if row.returned or row.duration >= horizon:
        return row.returned and row.duration <= horizon
    return None


def evaluate(
    shop: Path, test_from: date, test_to: date | None = None, synthetic_training: Path | None = None,
) -> dict:
    if test_to is not None and test_to <= test_from:
        raise ValueError("Test bitişi başlangıçtan sonra olmalı.")
    training, labels, test, regular_training = [], [], [], []
    censored = synthetic_intervals = 0
    observed = ((row, False) for row in return_observations(shop, test_from))
    synthetic = ((row, True) for row in return_observations(synthetic_training)) if synthetic_training else ()
    for row, is_synthetic in chain(observed, synthetic):
        if row.day >= test_from:
            if is_synthetic:
                raise ValueError("Yapay eğitim günleri test başlangıcından önce olmalı.")
            if test_to is None or row.day < test_to:
                test.append(row)
        elif outcomes := training_labels(row, test_from):
            training.extend(daily_features(row, len(outcomes)))
            labels.extend(outcomes)
            censored += not outcomes[-1]
            synthetic_intervals += is_synthetic
            if outcomes[-1] and frequent_segment(row.prior_intervals) == "regular":
                regular_training.append(row)
    if not test or not any(labels) or all(labels):
        raise ValueError("Eğitim ve test için yeterli ziyaret geçmişi yok.")

    model = fit_daily_probability(training, labels)
    distributions = predict_distribution(model, test)
    timing_model = fit_timing(regular_training)
    segments = {
        name: ([], [], [])  # rows, daily probability model errors, median errors
        for name in ("regular", "variable")
    }
    model_errors, baseline_errors, covered, widths = [], [], [], []
    for row, distribution in zip(test, distributions, strict=True):
        if not row.returned or row.duration > HORIZON:
            continue
        dates = return_dates(row.day, distribution)
        if dates is None:
            continue
        low, point, high = dates
        actual = row.day + row.duration * DAY
        covered.append(low <= actual <= high)
        widths.append((high - low).days)
        if len(row.prior_intervals) >= 2:
            model_errors.append(abs((point - actual).days))
            baseline_errors.append(abs(median(row.prior_intervals) - row.duration))
        if (segment := frequent_segment(row.prior_intervals)) is not None:
            rows, daily_errors, median_errors = segments[segment]
            rows.append(row)
            daily_errors.append(abs((point - actual).days))
            median_errors.append(abs(round(median(row.prior_intervals)) - row.duration))

    regular_rows = segments["regular"][0]
    regular_errors = []
    guarded_errors = []
    median_fallbacks = 0
    if timing_model is not None and regular_rows:
        predictions = timing_model.predict(np.asarray([timing_features(row) for row in regular_rows]))
        for predicted, row in zip(predictions, regular_rows, strict=True):
            model_days = round(predicted)
            median_days = round(median(row.prior_intervals))
            regular_errors.append(abs(model_days - row.duration))
            use_model = within_median_limit(model_days, median_days)
            median_fallbacks += not use_model
            guarded_errors.append(abs((model_days if use_model else median_days) - row.duration))

    probability_scores = {}
    for horizon in (30, 60, HORIZON):
        outcomes = [
            (float(distribution[horizon - 1]), actual)
            for row, distribution in zip(test, distributions, strict=True)
            if (actual := observed_return_by(row, horizon)) is not None
        ]
        returns = sum(actual for _, actual in outcomes)
        probability_scores[horizon] = {
            "observations": len(outcomes),
            "returns": returns,
            "brier": round(mean((prediction - actual) ** 2 for prediction, actual in outcomes), 4)
            if 0 < returns < len(outcomes) else None,
        }
    matched = [
        (float(distribution[-1]) >= 0.5, median(row.prior_intervals) <= HORIZON, actual)
        for row, distribution in zip(test, distributions, strict=True)
        if len(row.prior_intervals) >= 2 and (actual := observed_return_by(row, HORIZON)) is not None
    ]
    return {
        "training_intervals_censored": censored,
        "synthetic_training_intervals": synthetic_intervals,
        "test_intervals": len(test),
        "matched_returns": len(model_errors),
        "model_mae_days": round(mean(model_errors), 2) if model_errors else None,
        "baseline_mae_days": round(mean(baseline_errors), 2) if baseline_errors else None,
        "model_within_4_days_percent": round(100 * mean(error <= 4 for error in model_errors), 1) if model_errors else None,
        "baseline_within_4_days_percent": round(100 * mean(error <= 4 for error in baseline_errors), 1)
        if baseline_errors else None,
        "frequent_customer_timing": {
            name: {
                "observed_returns": len(rows),
                "daily_probability_model": timing_metrics(daily_errors),
                "median": timing_metrics(median_errors),
                **({"timing_model": timing_metrics(regular_errors), "training_returns": len(regular_training),
                    "guarded_timing_model": timing_metrics(guarded_errors), "median_fallbacks": median_fallbacks}
                   if name == "regular" else {}),
            }
            for name, (rows, daily_errors, median_errors) in segments.items()
        },
        "interval_returns": len(covered),
        "interval_coverage_percent": round(100 * mean(covered), 1) if covered else None,
        "mean_interval_width_days": round(mean(widths), 2) if widths else None,
        "return_probability": probability_scores,
        "matched_120_day_comparison": {
            "observations": len(matched),
            "did_not_return": sum(not actual for _, _, actual in matched),
            "model_correct_no_return": sum(not prediction and not actual for prediction, _, actual in matched),
            "baseline_correct_no_return": sum(not baseline and not actual for _, baseline, actual in matched),
            "model_accuracy_percent": round(100 * mean(prediction == actual for prediction, _, actual in matched), 1)
            if matched else None,
            "baseline_accuracy_percent": round(100 * mean(baseline == actual for _, baseline, actual in matched), 1)
            if matched else None,
        },
    }


def main() -> None:
    parser = argparse.ArgumentParser(description="Müşterinin dönüş zamanı modelini eğitir ve ölçer.")
    parser.add_argument("--shop", required=True, type=Path)
    parser.add_argument("--test-from", required=True, type=date.fromisoformat)
    parser.add_argument("--test-to", type=date.fromisoformat, help="Testte başlangıç ziyaretleri için bitiş, hariç")
    parser.add_argument("--synthetic-training", type=Path, help="Yalnız eğitim için ayrı yapay işletme dizini")
    parser.add_argument("--customer-id", help="Belirli bir müşteri için tarih tahmini üretir")
    parser.add_argument("--as-of", type=date.fromisoformat, help="Tahminde kullanılabilecek son kayıt günü, dahil")
    args = parser.parse_args()
    if (args.customer_id is None) != (args.as_of is None) or (args.as_of is not None and args.test_to is not None):
        parser.error("Müşteri tahmini için --customer-id ve --as-of birlikte verilir.")
    if args.customer_id is not None and args.synthetic_training is not None:
        parser.error("--synthetic-training yalnızca değerlendirmede kullanılabilir.")
    try:
        results = (evaluate(args.shop, args.test_from, args.test_to, args.synthetic_training) if args.as_of is None
                   else predict_customer(args.shop, args.customer_id, args.test_from, args.as_of))
        print(json.dumps(results, indent=2))
    except (OSError, ValueError) as exc:
        parser.exit(1, f"{exc}\n")


if __name__ == "__main__":
    main()
