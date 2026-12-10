from collections import Counter
import csv
import json
from dataclasses import replace
from datetime import date
from pathlib import Path
from random import Random
from tempfile import TemporaryDirectory
import unittest

from generate_shop_data import END, FOLLOW_UP_END, SHOPS, START, generate, make_customers, national_phase, service_basket, visit_chance


class GenerateShopDataTest(unittest.TestCase):
    def test_follow_up_extends_histories_of_existing_customers(self):
        original = make_customers(SHOPS[0], Random(42))
        extended = make_customers(SHOPS[0], Random(42), FOLLOW_UP_END)
        self.assertEqual([row.key for row in original], [row.key for row in extended])
        self.assertEqual([row.active_from for row in original], [row.active_from for row in extended])
        self.assertTrue(any(before.active_until == END and after.active_until == FOLLOW_UP_END
                            for before, after in zip(original, extended, strict=True)))
        self.assertEqual((FOLLOW_UP_END - END).days, 120)
        with TemporaryDirectory() as folder:
            output = Path(folder) / "follow-up"
            complete_from = date(2025, 7, 1)
            generate(output, 42, FOLLOW_UP_END, complete_from)
            with (output / SHOPS[0].name / "daily.csv").open(newline="") as stream:
                rows = list(csv.DictReader(stream))
            self.assertEqual(rows[-1]["day"], "2026-04-30")
            self.assertTrue(any(row["status"] == "missing" for row in rows))
            self.assertFalse(any(row["status"] == "missing" and row["day"] >= complete_from.isoformat()
                                 for row in rows))

    def test_trial_customers_can_stop_and_regular_visits_can_slow_down(self):
        day = date(2024, 3, 1)
        customer = replace(
            make_customers(SHOPS[0], Random(42))[0],
            interval=20, active_from=START, active_until=END, last_visit=date(2024, 2, 3),
            vacation_style="year_round", away=(), visit_limit=None, interval_change=None,
        )
        slower = replace(customer, interval_change=(day, 45))
        self.assertGreater(visit_chance(customer, day, ""), visit_chance(slower, day, ""))
        self.assertEqual(visit_chance(replace(customer, visit_limit=1, visits_completed=1), day, ""), 0)

    def test_opposite_holiday_habits_and_seasonal_absence(self):
        day = date(2024, 7, 10)
        profile = replace(
            make_customers(SHOPS[0], Random(42))[0],
            active_from=START, active_until=END, last_visit=date(2024, 5, 1),
            vacation_style="year_round", away=(),
        )
        early = visit_chance(replace(profile, holiday_style="early"), day, "pre_holiday")
        unchanged = visit_chance(replace(profile, holiday_style="unchanged"), day, "pre_holiday")
        avoid = visit_chance(replace(profile, holiday_style="avoid"), day, "pre_holiday")
        self.assertGreater(early, unchanged)
        self.assertGreater(unchanged, avoid)
        away = replace(profile, away=((date(2024, 7, 1), date(2024, 9, 1)),))
        self.assertEqual(visit_chance(away, day, ""), 0)
        self.assertGreater(visit_chance(away, date(2024, 9, 1), ""), 0)
        national_day = date(2024, 4, 22)
        profile = replace(profile, last_visit=date(2024, 2, 1), holiday_style="unchanged")
        self.assertEqual(national_phase(national_day), "pre_holiday")
        early = visit_chance(replace(profile, national_style="early"), national_day, "", national_phase(national_day))
        avoid = visit_chance(replace(profile, national_style="avoid"), national_day, "", national_phase(national_day))
        self.assertGreater(early, avoid)
        before = service_basket(SHOPS[0], date(2024, 12, 31), Random(42))
        after = service_basket(SHOPS[0], date(2025, 1, 1), Random(42))
        self.assertEqual(before.keys(), after.keys())
        self.assertGreater(sum(after.values()), sum(before.values()))

    def test_observed_visits_match_different_shop_calendars(self):
        with TemporaryDirectory() as folder:
            output = Path(folder) / "sample"
            generate(output, 42)
            zero_open_days = 0
            repeat_visits = 0
            for shop in SHOPS:
                with (output / shop.name / "daily.csv").open(newline="") as stream:
                    daily = list(csv.DictReader(stream))
                with (output / shop.name / "visits.csv").open(newline="") as stream:
                    visits = list(csv.DictReader(stream))
                counts = Counter(visit["day"] for visit in visits)
                unique = Counter(day for day, _ in {(row["day"], row["customer_id"]) for row in visits})
                revenue = Counter()
                for visit in visits:
                    self.assertEqual(sum(json.loads(visit["prices_cents"]).values()), int(visit["total_cents"]))
                    revenue[visit["day"]] += int(visit["total_cents"])
                self.assertEqual(len(daily), 731)
                repeat_visits += len(visits) - sum(unique.values())
                self.assertEqual({row["status"] for row in daily}, {"open", "closed", "missing"})
                self.assertTrue({"early", "avoid", "unchanged"} <= {row["holiday_style"] for row in visits})
                self.assertTrue({"early", "avoid", "unchanged"} <= {row["national_holiday_style"] for row in visits})
                self.assertTrue({"summer_away", "summer_visitor"} <= {row["vacation_style"] for row in visits})
                for row in daily:
                    expected = int(row["visit_count"]) if row["status"] == "open" else 0
                    self.assertEqual(counts[row["day"]], expected)
                    self.assertEqual(unique[row["day"]], int(row["customer_count"] or 0))
                    self.assertEqual(revenue[row["day"]], int(row["revenue_cents"] or 0))
                    if row["status"] == "open" and expected == 0:
                        zero_open_days += 1
            self.assertGreater(zero_open_days, 0)
            self.assertGreater(repeat_visits, 0)
