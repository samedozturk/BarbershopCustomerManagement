from datetime import date, timedelta
import unittest
from unittest.mock import patch
import numpy as np

from live_shop_forecast import Forecast
from publish_predictions import allocate_employee_revenue, publication


class PublishPredictionsTest(unittest.TestCase):
    def test_employee_revenue_uses_the_last_28_completed_days_for_both_horizons(self):
        today = date(2025, 7, 1)
        rows = [
            {"today": today.isoformat(), "day": (today - timedelta(days=offset)).isoformat(),
             "hour": "13", "customer_id": "", "revision": "0", "revenue_cents": str(amount),
             "membership_id": membership}
            for offset, amount, membership in [
                (28, 3000, "12"), (1, 1000, "14"), (2, 1000, ""),
                (29, 10000, "14"), (0, 10000, "14"), (3, 10000, "14"), (1, 0, "16"),
            ]
        ]
        with patch("publish_predictions.forecast", return_value={
            "revenue_cents": Forecast(100.4, 80, 120, 100),
            "visit_count": Forecast(4, 2, 6, 4),
        }):
            results = publication(rows, today - timedelta(days=40), {today - timedelta(days=3): "missing"})
        business = [row for row in results if row[0] == "business"]
        self.assertEqual([row[2] for row in business], [1, 30])
        for *_, result in business:
            self.assertEqual(result["employee_revenue"], [
                {"membership_id": 12, "share": 0.6, "revenue_cents": {"point": 60, "low": 48, "high": 72}},
                {"membership_id": 14, "share": 0.2, "revenue_cents": {"point": 20, "low": 16, "high": 24}},
                {"membership_id": None, "share": 0.2, "revenue_cents": {"point": 20, "low": 16, "high": 24}},
            ])
            self.assertEqual(result["revenue_cents"]["point"], 100)

    def test_rounding_conserves_each_bound_and_keeps_employee_intervals_ordered(self):
        forecast = {"point": 2, "low": 1, "high": 3}
        shares = allocate_employee_revenue(forecast, {9: 50, 2: 50, 7: 50, None: 50})
        self.assertEqual([row["membership_id"] for row in shares], [2, 7, 9, None])
        self.assertAlmostEqual(sum(row["share"] for row in shares), 1)
        for key, amount in forecast.items():
            self.assertEqual(sum(row["revenue_cents"][key] for row in shares), amount)
        for row in shares:
            bounds = row["revenue_cents"]
            self.assertTrue(0 <= bounds["low"] <= bounds["point"] <= bounds["high"])

    def test_zero_recent_revenue_has_no_employee_shares(self):
        self.assertEqual(allocate_employee_revenue({"point": 2, "low": 1, "high": 3}, {2: 0, None: 0}), [])

    @patch("hybrid_forecast.shared_models", return_value=None)
    def test_short_history_falls_back_when_shared_models_unavailable(self, shared):
        today = date(2025, 7, 1)
        rows = [
            {"today": today.isoformat(), "day": (today - timedelta(days=offset)).isoformat(),
             "hour": "13", "customer_id": "12", "revision": "8", "revenue_cents": "15000"}
            for offset in range(1, 36)
        ]
        rows.append({"today": today.isoformat(), "day": "", "customer_id": "13", "revision": "4"})
        results = publication(rows, today - timedelta(days=35), {})
        self.assertEqual(results, [
            ("activity", today + timedelta(days=1), None, None, {"intraday": {"morning": 0, "afternoon": 1, "evening": 0}}),
            ("intraday", today + timedelta(days=1), None, None, {"morning": 0, "afternoon": 1, "evening": 0}),
            ("customer", None, "12", 8, {"method": "median", "status": "available",
                                        "estimated_date": "2025-07-01", "from": "2025-07-01", "through": "2025-07-01",
                                        "probabilities": None}),
            ("customer", None, "13", 4, {"method": None, "status": "insufficient_history", "probabilities": None}),
        ])
        with self.assertRaisesRegex(ValueError, "Kapalı işaretlenen"):
            publication(rows, today - timedelta(days=35), {today - timedelta(days=1): "closed"})

    def test_tomorrow_activity_uses_only_the_selected_members_completed_visits(self):
        today = date(2025, 7, 1)
        rows = [
            {"today": today.isoformat(), "day": (today - timedelta(days=offset)).isoformat(),
             "hour": hour, "customer_id": "", "revenue_cents": amount, "membership_id": member}
            for offset in range(36)
            for hour, amount, member in [("9", "200", "12"), ("18", "900", "14"), ("15", "50", "")]
        ]

        def mock_forecast(history, target, horizon):
            visits, amount = history[-1].values
            return {"visit_count": Forecast(visits, 0, 50, visits),
                    "revenue_cents": Forecast(amount, 0, 5000, amount)}

        with patch("publish_predictions.forecast", side_effect=mock_forecast):
            results = publication(rows, today - timedelta(days=35), {})
        rows = {member: result for kind, target, member, _, result in results
                if kind == "activity" and target == today + timedelta(days=1)}
        self.assertEqual(rows[None], {"visit_count": 3, "revenue_cents": 1150,
                                      "intraday": {"morning": 1, "afternoon": 1, "evening": 1}})
        self.assertEqual(rows[12], {"visit_count": 1, "revenue_cents": 200,
                                    "intraday": {"morning": 1, "afternoon": 0, "evening": 0}})
        self.assertEqual(rows[14], {"visit_count": 1, "revenue_cents": 900,
                                    "intraday": {"morning": 0, "afternoon": 0, "evening": 1}})

    def test_publication_predicts_once_for_latest_customer_observations(self):
        today = date(2025, 7, 1)
        rows = [
            {"today": today.isoformat(), "day": (today - timedelta(days=offset)).isoformat(),
             "hour": "13", "customer_id": customer, "revision": "2", "revenue_cents": "1000"}
            for customer, offsets in (("11", [1, 11, 21]), ("12", [2, 12, 22]), ("13", [1]))
            for offset in offsets
        ]
        with (
            patch("publish_predictions.fit_return_probability", return_value=object()) as fit,
            patch("hybrid_forecast.shared_models", return_value=None),
            patch("hybrid_forecast.predict_distribution", return_value=np.tile(np.linspace(0, 1, 120), (2, 1))) as predict,
        ):
            results = publication(rows, today - timedelta(days=30), {})
        fit.assert_called_once()
        self.assertEqual(fit.call_args.args[1], today)
        predict.assert_called_once()
        self.assertEqual([row.day for row in predict.call_args.args[1]], [today - timedelta(days=1), today - timedelta(days=2)])
        estimates = {row[2]: row[4]["probabilities"] for row in results if row[0] == "customer"}
        self.assertEqual(estimates["11"], {"30": 0.2437, "60": 0.4958, "120": 1.0})
        self.assertEqual(estimates["12"], estimates["11"])
        self.assertIsNone(estimates["13"])
