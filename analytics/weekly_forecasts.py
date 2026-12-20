"""Record and close an Istanbul calendar week in the local database."""

import argparse
from datetime import date, datetime, timedelta
from pathlib import Path
import subprocess
from zoneinfo import ZoneInfo

from daily_baseline import run_local_sql
from live_shop_forecast import forecast_history, load_day_status


def main() -> None:
    parser = argparse.ArgumentParser(description="Haftalık tahmini kaydeder veya tamamlanan haftayı değerlendirir.")
    parser.add_argument("--business-id", required=True, type=int)
    parser.add_argument("--week-start", required=True, metavar="YYYY-MM-DD|auto",
                        help="İstanbul saatine göre pazartesi tarihi veya generate/finalize için auto")
    actions = parser.add_subparsers(dest="action", required=True)
    save = actions.add_parser("save")
    save.add_argument("--visits", required=True, nargs=2, type=int, metavar=("ALT", "ÜST"))
    save.add_argument("--revenue-cents", required=True, nargs=2, type=int, metavar=("ALT", "ÜST"))
    generate = actions.add_parser("generate", help="Ziyaret geçmişinden 7 günlük aralığı üret ve kaydet")
    generate.add_argument("--history-from", required=True, type=date.fromisoformat)
    generate.add_argument("--day-status", type=Path, help="Geçmiş gün durumu CSV'si")
    finalize = actions.add_parser("finalize", help="Ziyaret kayıtları eksiksiz olan, tamamlanmış haftayı değerlendir")
    finalize.add_argument("--day-status", type=Path, help="Eksik gün varsa haftanın kapanmasını engelleyen CSV")
    args = parser.parse_args()
    if not 1 <= args.business_id <= 2**63 - 1:
        parser.error("Pozitif işletme kimliği gir.")

    today = datetime.now(ZoneInfo("Europe/Istanbul")).date()
    if args.week_start == "auto":
        if args.action == "save":
            parser.error("save için açık bir pazartesi tarihi gir.")
        monday = today - timedelta(days=today.weekday())
        week_start = monday + timedelta(days=7 if args.action == "generate" else -7)
    else:
        try:
            week_start = date.fromisoformat(args.week_start)
        except ValueError:
            parser.error("YYYY-MM-DD biçiminde bir pazartesi tarihi gir.")
        if week_start.weekday() != 0:
            parser.error("Pazartesi tarihi gir.")

    variables = {"business_id": str(args.business_id), "week_start": week_start.isoformat()}
    try:
        if args.action == "finalize":
            if args.day_status is not None:
                week_end = week_start + timedelta(days=7)
                if any(week_start <= day < week_end and status == "missing"
                       for day, status in load_day_status(args.day_status).items()):
                    raise ValueError(f"{week_start} haftasında eksik kayıt var. Hafta kapatılmadı.")
            print(run_local_sql("finalize_weekly_forecast.sql", **variables), end="")
            return
        if args.action == "generate":
            from hybrid_forecast import forecast

            if week_start <= today:
                raise ValueError("Tahmin hafta başlamadan kaydedilmeli.")
            days = forecast_history(args.business_id, args.history_from, week_start, today, args.day_status)
            bounds = forecast(days, week_start, 7)
            visit_bounds, revenue_bounds = bounds["visit_count"], bounds["revenue_cents"]
            visits = (visit_bounds.low, visit_bounds.high)
            revenue = (revenue_bounds.low, revenue_bounds.high)
        else:
            visits, revenue = args.visits, args.revenue_cents
        for field, suffix, (low, high) in (("visit", "", visits), ("revenue", "_cents", revenue)):
            if not 0 <= low <= high <= 2**63 - 1:
                parser.error("Aralık sınırları negatif olamaz ve alt sınır üst sınırı aşamaz.")
            variables[f"{field}_low{suffix}"] = str(low)
            variables[f"{field}_high{suffix}"] = str(high)
        print(run_local_sql("save_weekly_forecast.sql", **variables), end="")
    except subprocess.CalledProcessError as exc:
        parser.exit(1, exc.stderr or "Haftalık kayıt işlemi başarısız.\n")
    except (ValueError, OverflowError) as exc:
        parser.exit(1, f"{exc}\n")
    except (OSError, subprocess.TimeoutExpired) as exc:
        parser.exit(1, f"Yerel PostgreSQL'e ulaşılamadı ({type(exc).__name__}).\n")


if __name__ == "__main__":
    main()
