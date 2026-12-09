from datetime import date, timedelta
from math import isnan
from pathlib import Path
import pickle
from tempfile import TemporaryDirectory
import unittest

from train_daily import (
    FEATURE_NAMES, evaluate, fit_models, interval_metrics, interval_padding, load_csv, load_holiday_calendar,
    make_examples, save_models, split_examples,
)


def sample_days(length: int) -> list[tuple[date, int]]:
    start = date(2025, 1, 6)
    return [(start + timedelta(days=offset), offset % 7 + 3) for offset in range(length)]


class TrainDailyTest(unittest.TestCase):
    def test_features_use_prior_dates_and_keep_gaps(self):
        days = sample_days(35)
        target_day, _ = days[29]
        days.pop(28)
        days[28] = (target_day, 1000)
        example = next(row for row in make_examples(days) if row.day == target_day)
        self.assertEqual(example.actual, 1000)
        self.assertTrue(isnan(example.features[3]))
        self.assertEqual(example.features[4], 4)
        self.assertEqual(example.baseline, 4)
        self.assertLess(example.features[FEATURE_NAMES.index("mean_28")], 10)

    def test_csv_rejects_duplicate_days(self):
        with TemporaryDirectory() as folder:
            path = Path(folder) / "daily.csv"
            path.write_text("day,customer_count\n2025-01-06,0\n2025-01-06,3\n", encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "tekil"):
                load_csv(path)

    def test_open_zero_is_kept_and_closed_or_missing_days_are_excluded(self):
        with TemporaryDirectory() as folder:
            path = Path(folder) / "daily.csv"
            path.write_text(
                "day,customer_count,status\n2025-01-06,0,open\n2025-01-07,0,closed\n"
                "2025-01-08,,missing\n2025-01-09,3,open\n",
                encoding="utf-8",
            )
            self.assertEqual(load_csv(path), [(date(2025, 1, 6), 0), (date(2025, 1, 9), 3)])

    def test_split_and_calibration_use_older_days_than_test(self):
        training, calibration, testing = split_examples(make_examples(sample_days(140)))
        self.assertLess(training[-1].day, calibration[0].day)
        self.assertLess(calibration[-1].day, testing[0].day)
        models = fit_models(training)
        padding = interval_padding(evaluate(models, calibration)[0])
        predictions, _ = evaluate(models, testing)
        self.assertEqual(len(predictions), len(testing))
        self.assertTrue(all(0 <= lower <= point <= upper for _, _, _, point, lower, upper in predictions))
        with TemporaryDirectory() as folder:
            path = Path(folder) / "test-model.pkl"
            save_models(path, models, training[-1].day, calibration[-1].day, padding, "uci-bike-sharing")
            with path.open("rb") as stream:
                artifact = pickle.load(stream)
            self.assertEqual(artifact["source"], "uci-bike-sharing")
            self.assertEqual(artifact["interval_padding"], padding)
            self.assertEqual(artifact["calibrated_through"], calibration[-1].day.isoformat())
            self.assertEqual(evaluate(artifact["models"], testing)[0], predictions)

    def test_holiday_features_and_explicit_holdout_start(self):
        days = sample_days(240)
        start = days[150][0]
        with TemporaryDirectory() as folder:
            path = Path(folder) / "holidays.csv"
            path.write_text(f"day,holiday_phase\n{start},pre_holiday\n", encoding="utf-8")
            examples = make_examples(days, load_holiday_calendar(path))
        training, calibration, testing = split_examples(examples, start)
        self.assertLess(training[-1].day, calibration[0].day)
        self.assertLess(calibration[-1].day, testing[0].day)
        self.assertEqual(testing[0].day, start)
        self.assertEqual(testing[0].features[-3:], (1, 0, 0))
        self.assertEqual(testing[1].features[-3:], (0, 0, 0))

    def test_padding_handles_both_tails_and_never_produces_a_negative_lower_bound(self):
        day = date(2025, 1, 6)
        calibration = [(day, actual, 4.0, 4.0, 3, 5) for actual in (0, 1, 2, 3, 4, 5, 6, 7, 15)]
        padding = interval_padding(calibration)
        self.assertEqual(padding, 3)
        self.assertEqual(interval_metrics(calibration), (3 / 9, 2))
        self.assertEqual(interval_metrics(calibration, padding), (8 / 9, 8))
