from datetime import date, timedelta
import unittest

from publish_predictions import publication


class PublishPredictionsTest(unittest.TestCase):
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
