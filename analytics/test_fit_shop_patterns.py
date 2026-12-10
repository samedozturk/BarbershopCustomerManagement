import csv
from datetime import date, datetime, timedelta
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from fit_shop_patterns import fit_patterns, generate_backfill


class FitShopPatternsTest(unittest.TestCase):
    def test_short_history_shapes_demand_and_hours_without_using_later_records(self):
        start, cutoff = date(2025, 6, 2), date(2025, 6, 16)
        with TemporaryDirectory() as folder:
            shop = Path(folder)
            daily = ["day,status,visit_count,revenue_cents"]
            visits = ["day,customer_id,started_at"]
            for offset in range(15):
                day = start + timedelta(days=offset)
                if day.weekday() == 6:
                    daily.append(f"{day},closed,0,0")
                    continue
                count = 100 if day == cutoff else 10 if day.weekday() == 4 else 2
                daily.append(f"{day},open,{count},{count * 20_000}")
                hour = 9 if day == cutoff else 16
                visits.extend(f"{day},observed-{i},{day}T{hour:02}:00:00+03:00" for i in range(count))
            (shop / "daily.csv").write_text("\n".join(daily), encoding="utf-8")
            (shop / "visits.csv").write_text("\n".join(visits), encoding="utf-8")

            patterns, evidence = fit_patterns(shop, start, cutoff)
            self.assertEqual(evidence["observed_start_times"], 40)
            self.assertEqual(patterns.closed_weekdays, {6})
            self.assertGreater(patterns.daily_visits[4], patterns.daily_visits[0])
            self.assertGreater(patterns.hour_weights[4][16], patterns.hour_weights[4][9])
            self.assertGreater(evidence["observed_return_intervals"], 0)

            output = shop / "backfill"
            generate_backfill(shop, cutoff, 14, output, 42)
            with (output / "daily.csv").open(newline="") as stream:
                totals = list(csv.DictReader(stream))
            with (output / "visits.csv").open(newline="") as stream:
                generated = list(csv.DictReader(stream))
            self.assertEqual(len(totals), 120)
            self.assertEqual(totals[-1]["day"], "2025-06-01")
            self.assertEqual(sum(int(row["visit_count"]) for row in totals), len(generated))
            self.assertEqual(sum(int(row["revenue_cents"]) for row in totals),
                             sum(int(row["total_cents"]) for row in generated))
            self.assertTrue(all(row["customer_id"].startswith("synthetic-") for row in generated))
            self.assertTrue(all(datetime.fromisoformat(row["started_at"]).date().isoformat() == row["day"]
                                for row in generated))
