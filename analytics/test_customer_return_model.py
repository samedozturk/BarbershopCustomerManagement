from datetime import date, timedelta
from pathlib import Path
import unittest
from unittest.mock import Mock, patch

import numpy as np

from customer_return_baseline import ReturnObservation
from customer_return_model import (
    estimate_customer, evaluate, fit_return_probability, frequent_segment, observed_return_by,
    predict_customer, predict_distribution, return_dates, training_labels,
)


class CustomerReturnModelTest(unittest.TestCase):
    def test_synthetic_rows_never_enter_the_test_period(self):
        cutoff = date(2025, 7, 1)
        training = ReturnObservation(cutoff - timedelta(days=30), (), 1, 20, True)
        target = ReturnObservation(cutoff, (10, 12, 14), 4, 12, True)
        with patch("customer_return_model.return_observations", side_effect=([training, target], [target])):
            with self.assertRaisesRegex(ValueError, "Yapay eğitim günleri"):
                evaluate(Path("observed"), cutoff, synthetic_training=Path("synthetic"))
        with patch("customer_return_model.return_observations", side_effect=([training, target], [training])):
            result = evaluate(Path("observed"), cutoff, synthetic_training=Path("synthetic"))
        self.assertEqual(result["synthetic_training_intervals"], 1)
        self.assertEqual(result["test_intervals"], 1)

    def test_model_is_used_with_enough_data_unless_too_far_from_median(self):
        cutoff = date(2025, 7, 1)
        latest = ReturnObservation(cutoff + timedelta(days=30), (12, 14, 16), 4, 0, False, "customer")
        earlier = ReturnObservation(cutoff - timedelta(days=30), (12, 14, 16), 4, 14, True)
        validation = ReturnObservation(cutoff, (12, 14, 16), 4, 14, True)
        for estimate, count, expected in ((21, 40, "timing_model"), (22, 40, "median"),
                                          (6, 40, "median"), (21, 39, "median")):
            with self.subTest(estimate=estimate, count=count):
                model = Mock()
                model.predict.side_effect = (np.array([21] * count), np.array([estimate]))
                rows = [earlier] * 40 + [validation] * count + [latest]
                with (
                    patch("customer_return_model.return_observations", return_value=rows),
                    patch("customer_return_model.fit_timing", return_value=model),
                ):
                    self.assertEqual(predict_customer(Path("."), "customer", cutoff, latest.day)["method"], expected)

    def test_customer_uses_median_with_limited_history_and_never_uses_future_visit(self):
        day = date(2025, 7, 1)
        rows = [
            ReturnObservation(day, (12, 14, 16), 4, 13, True, "customer"),
            ReturnObservation(day + timedelta(days=13), (12, 14, 16, 13), 5, 4, False, "customer"),
        ]
        with patch("customer_return_model.return_observations", return_value=rows):
            result = predict_customer(Path("."), "customer", day, day + timedelta(days=2))
        self.assertEqual(result, {
            "method": "median", "status": "available",
            "estimated_date": "2025-07-15", "from": "2025-07-14", "through": "2025-07-16", "probabilities": None,
        })

    def test_frequent_groups_use_only_previous_visit_intervals(self):
        self.assertEqual(frequent_segment((14, 17, 21)), "regular")
        self.assertEqual(frequent_segment((12, 14, 22)), "variable")
        self.assertIsNone(frequent_segment((14, 15)))
        self.assertIsNone(frequent_segment((21, 22, 23)))

    def test_regular_timing_model_is_scored_alongside_reference_on_same_visit(self):
        cutoff = date(2025, 7, 1)
        rows = [ReturnObservation(cutoff - timedelta(days=60 + index), (13, 14, 15), 4, 14, True)
                for index in range(40)]
        rows += [
            ReturnObservation(cutoff, (13, 14, 15), 4, 18, True),
            ReturnObservation(cutoff, (8, 14, 22), 4, 15, True),
        ]
        with patch("customer_return_model.return_observations", return_value=rows):
            scores = evaluate(Path("."), cutoff)["frequent_customer_timing"]
        self.assertEqual(scores["regular"]["observed_returns"], 1)
        self.assertEqual(scores["regular"]["timing_model"], {"mae_days": 4, "within_4_days_percent": 100})
        self.assertEqual(scores["regular"]["median"], scores["regular"]["timing_model"])
        self.assertEqual(scores["variable"]["observed_returns"], 1)

    def test_distinguishes_a_late_return_from_incomplete_follow_up(self):
        day = date(2025, 7, 1)
        self.assertIsNone(observed_return_by(ReturnObservation(day, (), 1, 119, False), 120))
        self.assertFalse(observed_return_by(ReturnObservation(day, (), 1, 120, False), 120))
        self.assertFalse(observed_return_by(ReturnObservation(day, (), 1, 121, True), 120))
        self.assertTrue(observed_return_by(ReturnObservation(day, (), 1, 120, True), 120))

    def test_model_trains_and_compares_on_same_returns(self):
        cutoff = date(2025, 7, 1)
        rows = [
            ReturnObservation(cutoff - timedelta(days=60), (20, 25), 3, 20, True),
            ReturnObservation(cutoff - timedelta(days=45), (25, 30), 3, 40, False),
            ReturnObservation(cutoff, (20, 25), 3, 22, True),
            ReturnObservation(cutoff, (), 1, 10, False),
        ]
        with patch("customer_return_model.return_observations", return_value=rows):
            result = evaluate(Path("."), cutoff)
        self.assertEqual(result["training_intervals_censored"], 1)
        self.assertEqual(result["matched_returns"], 1)
        self.assertEqual(result["baseline_mae_days"], 0.5)
        self.assertEqual(result["return_probability"][30]["observations"], 1)

    def test_training_never_uses_events_at_or_after_the_test_cutoff(self):
        day = date(2025, 6, 25)
        cutoff = date(2025, 7, 1)
        at_cutoff = ReturnObservation(day, (20, 25), 3, 6, True)
        before_cutoff = ReturnObservation(day, (), 1, 5, True)
        censored = ReturnObservation(day, (), 1, 3, False)
        self.assertEqual(training_labels(at_cutoff, cutoff), [False] * 5)
        self.assertEqual(training_labels(before_cutoff, cutoff), [False] * 4 + [True])
        self.assertEqual(training_labels(censored, cutoff), [False] * 3)

    def test_publication_model_ignores_returns_at_or_after_snapshot_boundary(self):
        cutoff = date(2025, 7, 1)
        historical = ReturnObservation(cutoff - timedelta(days=10), (), 1, 3, True)
        at_cutoff = ReturnObservation(cutoff - timedelta(days=3), (), 1, 3, True)
        future = ReturnObservation(cutoff + timedelta(days=1), (), 1, 2, True)
        self.assertIsNone(fit_return_probability([at_cutoff] * 20 + [future] * 20, cutoff))
        self.assertIsNone(fit_return_probability([historical] * 19 + [at_cutoff], cutoff))
        with patch("customer_return_model.fit_daily_probability") as fit:
            fit_return_probability([historical] * 20 + [at_cutoff, future], cutoff)
        fit.assert_called_once()
        features, labels = fit.call_args.args
        self.assertEqual(len(features), 62)
        self.assertEqual(sum(labels), 20)
        model = fit_return_probability([historical] * 20, cutoff)
        latest = ReturnObservation(cutoff, (6, 8), 3, 0, False)
        values = list(estimate_customer(latest, cutoff, distribution=predict_distribution(model, [latest])[0])["probabilities"].values())
        self.assertTrue(0 <= values[0] <= values[1] <= values[2] <= 1)
        missing = ReturnObservation(cutoff - timedelta(days=3), (6, 8), 3, 1, False)
        self.assertIsNone(estimate_customer(missing, cutoff, distribution=np.ones(120))["probabilities"])

    def test_dates_are_conditional_on_returning_within_the_horizon(self):
        day = date(2025, 7, 1)
        self.assertEqual(
            return_dates(day, np.array([0.0, 0.1, 0.2, 0.3])),
            tuple(day + timedelta(days=offset) for offset in (2, 3, 4)),
        )
        self.assertIsNone(return_dates(day, np.zeros(4)))
