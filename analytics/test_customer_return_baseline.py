from datetime import date
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from customer_return_baseline import evaluate


class CustomerReturnBaselineTest(unittest.TestCase):
    def test_uses_only_previous_gaps_and_ignores_same_day_and_missing_observations(self):
        with TemporaryDirectory() as folder:
            shop = Path(folder)
            daily = ["day,status,visit_count,revenue_cents"]
            visits = ["day,customer_id"]
            for day in range(1, 20):
                stamp = f"2025-01-{day:02}"
                if day == 10:
                    daily.append(f"{stamp},missing,,")
                    continue
                count = 2 if day == 3 else int(day in (1, 7, 12, 17))
                daily.append(f"{stamp},open,{count},0")
                visits.extend([f"{stamp},customer"] * count)
            (shop / "daily.csv").write_text("\n".join(daily), encoding="utf-8")
            (shop / "visits.csv").write_text("\n".join(visits), encoding="utf-8")

            result = evaluate(shop, date(2025, 1, 7))
            self.assertEqual(result["scored_returns"], 1)
            self.assertEqual(result["return_unobserved"], 2)
            self.assertEqual(result["mae_days"], 2)
            self.assertEqual(result["interval_coverage_percent"], 0)
