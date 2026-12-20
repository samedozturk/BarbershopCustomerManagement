from datetime import date
import unittest
from unittest.mock import patch

import numpy as np

from customer_return_baseline import ReturnObservation
from hybrid_forecast import forecast, return_probabilities
from live_shop_forecast import Forecast
from publish_predictions import publication
from shop_forecast import DAY, ShopDay


TODAY = date(2026, 6, 1)


def history(count):
    return [ShopDay(TODAY - i * DAY, (i % 3 + 3, 100000 + i), False, "", "")
            for i in range(count, 0, -1)]


class HybridTest(unittest.TestCase):
    @patch("hybrid_forecast.shared_models")
    def test_empty_and_incomplete_weekdays(self, shared):
        for days in ([], history(13), [ShopDay(row.day, (0, 0), False, "", "") for row in history(180)]):
            with self.assertRaises(ValueError):
                forecast(days, TODAY, 1)
        shared.assert_not_called()

    @patch("hybrid_forecast.shared_models", return_value={})
    @patch("hybrid_forecast.shared_bounds", return_value={"visit_count": Forecast(8, 3, 10, 5)})
    @patch("hybrid_forecast.local_forecast", return_value={"visit_count": Forecast(4, 2, 6, 5)})
    def test_weight_increases_and_shared_model_retires(self, local, bounds, shared):
        points = [forecast(history(n), TODAY, 1)["visit_count"].point for n in (14, 96, 140, 186)]
        self.assertEqual(points[0], 8)
        self.assertEqual(points[-1], 4)
        self.assertTrue(all(a > b for a, b in zip(points, points[1:])))
        self.assertEqual(shared.call_count, 3)
        self.assertEqual(local.call_count, 3)

    @patch("hybrid_forecast.shared_models", return_value={"returns": "shared"})
    @patch("hybrid_forecast.predict_distribution")
    def test_return_mix_excludes_unfinished_labels(self, predict, shared):
        predict.side_effect = lambda model, rows: np.full((len(rows), 120), .8 if model == "local" else .2)
        record = ReturnObservation(TODAY - 20 * DAY, (10, 10), 3, 10, True, "a")
        current = ReturnObservation(TODAY, (10, 10), 3, 0, False, "a")
        for count, expected in ((0, .2), (60, .5), (120, .8)):
            result = return_probabilities([record] * count + [current], [current], TODAY,
                                          "local" if count else None)
            self.assertAlmostEqual(result["a"][29], expected)
        self.assertEqual(shared.call_count, 2)

    @patch("hybrid_forecast.shared_models")
    @patch("hybrid_forecast.predict_quantiles", return_value=([(5, 2, 9)], 0))
    @patch("hybrid_forecast.predict_distribution", return_value=np.linspace(0, 1, 120)[None, :])
    def test_short_history_publication(self, distribution, quantiles, shared):
        rows = [dict(today=str(TODAY), day=str(TODAY - i * DAY), hour="10", customer_id="1",
                     revision="1", revenue_cents="30000") for i in range(1, 15)]
        results = publication(rows, TODAY - 14 * DAY, {})
        self.assertEqual([item[2] for item in results if item[0] == "business"], [1, 30])
        self.assertEqual(results[-1][-1]["probabilities"]["120"], 1)
        for kind, _, _, _, values in results:
            if kind == "business":
                for key in ("visit_count", "revenue_cents"):
                    item = values[key]
                    self.assertTrue(0 <= item["low"] <= item["point"] <= item["high"])
