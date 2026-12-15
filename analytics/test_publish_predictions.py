from datetime import date, timedelta
import unittest
from unittest.mock import patch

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

    def test_short_history_publishes_intraday_and_return_without_business_forecasts(self):
        today = date(2025, 7, 1)
        rows = [
            {"today": today.isoformat(), "day": (today - timedelta(days=offset)).isoformat(),
             "hour": "13", "customer_id": "12", "revision": "8", "revenue_cents": "15000"}
            for offset in range(1, 36)
        ]
        rows.append({"today": today.isoformat(), "day": "", "customer_id": "13", "revision": "4"})
        results = publication(rows, today - timedelta(days=35), {})
        self.assertEqual(results, [
            ("intraday", today + timedelta(days=1), None, None, {"morning": 0, "afternoon": 1, "evening": 0}),
            ("customer", None, "12", 8, {"method": "median", "status": "available",
                                        "estimated_date": "2025-07-01", "from": "2025-07-01", "through": "2025-07-01"}),
            ("customer", None, "13", 4, {"method": None, "status": "insufficient_history"}),
        ])
        with self.assertRaisesRegex(ValueError, "Kapalı işaretlenen"):
            publication(rows, today - timedelta(days=35), {today - timedelta(days=1): "closed"})
