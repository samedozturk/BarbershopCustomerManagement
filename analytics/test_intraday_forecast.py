from datetime import date, timedelta
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from intraday_forecast import backtest, forecast_slots, load_slots


class IntradayForecastTest(unittest.TestCase):
    def test_counts_istanbul_slot_boundaries_and_keeps_missing_days_unknown(self):
        with TemporaryDirectory() as folder:
            shop = Path(folder)
            (shop / "daily.csv").write_text(
                "day,status,visit_count,revenue_cents\n2025-06-01,open,3,0\n"
                "2025-06-02,missing,,\n2025-06-03,closed,0,0\n",
                encoding="utf-8",
            )
            visits = shop / "visits.csv"
            visits.write_text(
                "day,started_at\n2025-06-01,2025-06-01T08:59:00+00:00\n"
                "2025-06-01,2025-06-01T09:00:00+00:00\n2025-06-01,2025-06-01T17:00:00+03:00\n",
                encoding="utf-8",
            )
            self.assertEqual(list(load_slots(shop).values()), [(1, 1, 1), None, (0, 0, 0)])
            visits.write_text("day,started_at\n2025-06-01,2025-06-01T17:00:00+03:00\n", encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "günlük ziyaret toplamıyla"):
                load_slots(shop)

    def test_forecast_uses_only_days_before_target(self):
        start = date(2025, 6, 1)
        target = start + timedelta(days=35)
        days = {start + timedelta(days=offset): (2, 4, 6) for offset in range(35)}
        days[target] = (102, 104, 106)
        forecast, reference = forecast_slots(days, target)
        self.assertEqual(forecast, {"morning": 2, "afternoon": 4, "evening": 6})
        self.assertEqual(forecast, reference)
        self.assertEqual(backtest(days, target)["evening"]["mae"], 100)
