from datetime import date

from daily_baseline import weekday_baseline
import unittest


class DailyBaselineTest(unittest.TestCase):
    def test_scores_before_adding_actual_and_keeps_zero(self):
        days = [(date(2026, 1, day), count) for day, count in [(5, 0), (12, 4), (19, 2), (26, 8)]]
        days += [(date(2026, 2, 2), 5), (date(2026, 2, 9), 3)]
        # The two predictions are 3 and 4.5, producing errors of 2 and 1.5.
        self.assertEqual(weekday_baseline(days), (2, 1.75))

    def test_does_not_mix_weekdays(self):
        days = [(date(2026, 1, day), 10) for day in (5, 6, 7, 8, 9)]
        self.assertEqual(weekday_baseline(days), (0, None))
