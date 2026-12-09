from dataclasses import replace
from datetime import date, timedelta
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from shop_forecast import ShopDay, examples_for, load_shop_days, recent_ticket_cents, split_windows, weekly_comparison


class ShopForecastTest(unittest.TestCase):
    def test_recent_ticket_uses_visit_weighted_prior_revenue(self):
        start = date(2025, 1, 1)
        values = [(1, 10_000), None, (0, 0), (3, 60_000), (1, 80_000)]
        days = [ShopDay(start + timedelta(days=i), value, False, "", "") for i, value in enumerate(values)]
        tickets = recent_ticket_cents(days)
        self.assertNotIn(start, tickets)
        self.assertEqual(tickets[days[3].day], 10_000)
        self.assertEqual(tickets[days[4].day], 17_500)

    def test_weekly_warning_uses_calibrated_bounds_and_prior_average_tickets(self):
        start = date(2025, 1, 1)
        days = [ShopDay(start + timedelta(days=i), (2, 30_000), False, "", "") for i in range(63)]
        last_week = days[-7].day
        days[-7:] = [replace(row, values=(1, 15_000)) for row in days[-7:]]
        forecasts = {
            "visit_count": ((last_week, 7, 14, 14, 10, 18), 2),
            "revenue_cents": ((last_week, 105_000, 210_000, 210_000, 110_000, 270_000), 5_000),
        }
        result = weekly_comparison(days, forecasts)
        self.assertEqual(result["alerts"], ["visits_below_expected"])
        self.assertEqual(result["visits"]["expected_low"], 8)
        self.assertEqual(result["revenue_tl"]["expected_low"], 1050)
        self.assertEqual(result["revenue_tl"]["status"], "within")
        self.assertFalse(result["recent_weekly_revenue_tl"]["within_recent_range"])
        self.assertTrue(result["revenue_per_visit_tl"]["within_recent_range"])
        self.assertEqual(result["revenue_per_visit_tl"]["actual"], 150)

        days[-7:] = [replace(row, values=(1, 30_000)) for row in days[-7:]]
        forecasts["revenue_cents"] = ((last_week, 210_000, 100_000, 100_000, 80_000, 190_000), 5_000)
        result = weekly_comparison(days, forecasts)
        self.assertIn("revenue_tl_above_expected", result["alerts"])
        self.assertTrue(result["recent_weekly_revenue_tl"]["within_recent_range"])

        days[-1] = replace(days[-1], values=None)
        self.assertIsNone(weekly_comparison(days, forecasts))
        self.assertIsNone(weekly_comparison(days[:-1], forecasts))

    def test_windows_total_every_visit_and_do_not_use_future_outcomes_as_features(self):
        start = date(2025, 1, 1)
        days = [ShopDay(start + timedelta(days=i), (2, 30_000), False, "", "") for i in range(45)]
        first = examples_for(days, 7, 0)[0]
        self.assertEqual(first.actual, 14)
        self.assertEqual(examples_for(days, 7, 1)[0].actual, 210_000)
        days[30] = replace(days[30], values=(100, 100_000))
        changed = examples_for(days, 7, 0)[0]
        self.assertEqual(first.day, changed.day)
        self.assertEqual(first.features, changed.features)
        self.assertEqual(changed.actual, 112)

    def test_label_windows_do_not_cross_training_and_calibration_boundaries(self):
        start = date(2024, 1, 1)
        days = [ShopDay(start + timedelta(days=i), (2, 30_000), False, "", "") for i in range(500)]
        training, calibration, test = split_windows(examples_for(days, 30, 1), 30, date(2025, 1, 1))
        self.assertLessEqual(training[-1].day + timedelta(days=30), calibration[0].day)
        self.assertLessEqual(calibration[-1].day + timedelta(days=30), test[0].day)

    def test_closed_days_contribute_zero_and_unknown_days_are_excluded(self):
        start = date(2025, 1, 1)
        days = [ShopDay(start + timedelta(days=i), (2, 30_000), False, "", "") for i in range(45)]
        days[30] = replace(days[30], values=(0, 0), planned_closed=True)
        self.assertEqual(examples_for(days, 7, 0)[0].actual, 12)
        days[30] = replace(days[30], values=None, planned_closed=False)
        self.assertGreater(examples_for(days, 7, 0)[0].day, days[30].day)

    def test_loader_distinguishes_observed_zero_from_missing(self):
        with TemporaryDirectory() as folder:
            path = Path(folder) / "daily.csv"
            path.write_text(
                "day,status,visit_count,revenue_cents,planned_closed\n"
                "2025-01-01,closed,0,0,1\n2025-01-02,missing,,,0\n"
                "2025-01-03,open,2,18000,0\n",
                encoding="utf-8",
            )
            self.assertEqual([row.values for row in load_shop_days(path)], [(0, 0), None, (2, 18000)])
