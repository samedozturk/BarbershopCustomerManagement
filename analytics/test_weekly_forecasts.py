from contextlib import redirect_stderr, redirect_stdout
from datetime import date, datetime
import io
import unittest
from unittest.mock import patch

import weekly_forecasts
from live_shop_forecast import Forecast


class WeeklyForecastTest(unittest.TestCase):
    def test_finalize_leaves_week_open_when_records_are_missing(self):
        argv = ["weekly_forecasts.py", "--business-id", "5", "--week-start", "2025-01-06",
                "finalize", "--day-status", "status.csv"]
        with (
            patch("sys.argv", argv),
            patch.object(weekly_forecasts, "load_day_status", return_value={date(2025, 1, 12): "missing"}),
            patch.object(weekly_forecasts, "run_local_sql") as sql,
            redirect_stderr(io.StringIO()) as message,
            self.assertRaises(SystemExit) as failure,
        ):
            weekly_forecasts.main()
        self.assertEqual(failure.exception.code, 1)
        self.assertIn("eksik kayıt var", message.getvalue())
        sql.assert_not_called()

    def test_auto_week_uses_istanbul_midnight_and_action(self):
        cases = (
            ("2026-12-13T20:59:00+00:00", "generate", "2026-12-14"),
            ("2026-12-13T20:59:00+00:00", "finalize", "2026-11-30"),
            ("2026-12-13T21:00:00+00:00", "generate", "2026-12-21"),
            ("2026-12-13T21:00:00+00:00", "finalize", "2026-12-07"),
        )
        for instant, action, expected in cases:
            with self.subTest(instant=instant, action=action):
                argv = ["weekly_forecasts.py", "--business-id", "5", "--week-start", "auto", action]
                if action == "generate":
                    argv.extend(["--history-from", "2026-06-01"])
                with (
                    patch("sys.argv", argv),
                    patch.object(weekly_forecasts, "datetime") as clock,
                    patch.object(weekly_forecasts, "forecast_history"),
                    patch.object(weekly_forecasts, "forecast", return_value={
                        "visit_count": Forecast(10, 8, 12, 9),
                        "revenue_cents": Forecast(1_000, 800, 1_200, 950),
                    }),
                    patch.object(weekly_forecasts, "run_local_sql", return_value="") as sql,
                    redirect_stdout(io.StringIO()),
                ):
                    clock.now.side_effect = datetime.fromisoformat(instant).astimezone
                    weekly_forecasts.main()

                values = {"business_id": "5", "week_start": expected}
                if action == "generate":
                    sql.assert_called_once_with(
                        "save_weekly_forecast.sql", **values, visit_low="8", visit_high="12",
                        revenue_low_cents="800", revenue_high_cents="1200",
                    )
                else:
                    sql.assert_called_once_with("finalize_weekly_forecast.sql", **values)
