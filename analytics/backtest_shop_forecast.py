"""Replay the live shop forecast against completed historical windows."""

import argparse
from bisect import bisect_left
from datetime import date, datetime
import json
from pathlib import Path
from statistics import mean
import subprocess
from zoneinfo import ZoneInfo

from hybrid_forecast import forecast
from live_shop_forecast import forecast_history, load_forecast_csv
from shop_forecast import DAY, HORIZONS, METRICS, ShopDay, recent_ticket_cents


def backtest(days: list[ShopDay], first: date, end: date, horizon: int) -> dict:
    if not days or not days[0].day <= first < end <= days[-1].day + DAY:
        raise ValueError("Test dönemi tamamlanmış veri aralığında olmalı.")
    tickets = recent_ticket_cents(days)
    target = first
    if horizon == 7:
        target += (-first.weekday() % 7) * DAY
    scored = []
    skipped_missing = 0
    while target + horizon * DAY <= end:
        origin = target - DAY if horizon == 7 else target
        origin_index = bisect_left(days, origin, key=lambda row: row.day)
        start_index = bisect_left(days, target, key=lambda row: row.day)
        actual = [row.values for row in days[start_index:start_index + horizon]]
        history = days[:origin_index]
        if None in actual:
            skipped_missing += 1
        else:
            bounds = forecast(history, target, horizon)
            totals = tuple(map(sum, zip(*actual, strict=True)))
            ticket = tickets.get(origin)
            ticket_revenue = bounds["visit_count"].point * ticket if ticket is not None else None
            scored.append((target, bounds, totals, ticket_revenue))
        target += horizon * DAY
    if not scored:
        raise ValueError(f"{horizon} günlük tahmin için değerlendirilebilir pencere yok.")

    metrics = {}
    for index, name in enumerate(METRICS):
        results = [(bounds[name], actual[index]) for _, bounds, actual, _ in scored]
        metrics[name] = {
            "model_mae": mean(abs(result.point - actual) for result, actual in results),
            "weekday_baseline_mae": mean(abs(result.weekday_baseline - actual) for result, actual in results),
            "coverage_percent": 100 * mean(result.low <= actual <= result.high for result, actual in results),
            "mean_interval_width": mean(result.high - result.low for result, _ in results),
        }
    matched = [(bounds["revenue_cents"].point, totals[1], ticket)
               for _, bounds, totals, ticket in scored if ticket is not None]
    if matched:
        metrics["revenue_cents"]["recent_ticket_comparison"] = {
            "windows": len(matched),
            "mae": mean(abs(ticket - actual) for _, actual, ticket in matched),
            "direct_model_mae": mean(abs(point - actual) for point, actual, _ in matched),
        }
    return {
        "windows": len(scored), "skipped_missing": skipped_missing, "first_target": scored[0][0].isoformat(),
        "last_target": scored[-1][0].isoformat(), "metrics": metrics,
    }


def main() -> None:
    parser = argparse.ArgumentParser(description="Canlı işletme tahminini geçmiş dönemlerde ölçer.")
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--business-id", type=int)
    source.add_argument("--csv", type=Path)
    parser.add_argument("--history-from", type=date.fromisoformat)
    parser.add_argument("--day-status", type=Path, help="PostgreSQL geçmişi için gün durumu CSV'si")
    parser.add_argument("--from", dest="first", required=True, type=date.fromisoformat)
    parser.add_argument("--to", dest="end", required=True, type=date.fromisoformat, help="Test bitişi, hariç")
    parser.add_argument("--horizon", type=int, choices=HORIZONS, nargs="+", default=HORIZONS)
    args = parser.parse_args()
    today = datetime.now(ZoneInfo("Europe/Istanbul")).date()
    if not args.first < args.end <= today:
        parser.error("Test döneminin başlangıcı bitişten önce, bitişi bugün veya daha önce olmalı.")
    try:
        if args.business_id is not None:
            if not 1 <= args.business_id <= 2**63 - 1 or args.history_from is None:
                parser.error("Geçerli bir işletme kimliği ve --history-from gir.")
            days = forecast_history(args.business_id, args.history_from, args.end, args.end, args.day_status)
        else:
            if args.day_status is not None:
                parser.error("--day-status yalnızca PostgreSQL geçmişiyle kullanılabilir.")
            days = [
                day for day in load_forecast_csv(args.csv)
                if (args.history_from is None or args.history_from <= day.day) and day.day < args.end
            ]
        results = {horizon: backtest(days, args.first, args.end, horizon) for horizon in args.horizon}
    except subprocess.CalledProcessError as exc:
        parser.exit(1, exc.stderr or "Geçmiş ziyaretler okunamadı.\n")
    except (OSError, subprocess.TimeoutExpired, ValueError, OverflowError) as exc:
        parser.exit(1, f"{exc}\n")
    print(json.dumps(results, indent=2))


if __name__ == "__main__":
    main()
