"""Record and close an Istanbul calendar week in the local database."""

import argparse
from datetime import date
import subprocess

from daily_baseline import run_local_sql


def main() -> None:
    parser = argparse.ArgumentParser(description="Haftalık tahmini kaydeder veya tamamlanan haftayı değerlendirir.")
    parser.add_argument("--business-id", required=True, type=int)
    parser.add_argument("--week-start", required=True, type=date.fromisoformat, help="İstanbul saatine göre pazartesi")
    actions = parser.add_subparsers(dest="action", required=True)
    save = actions.add_parser("save")
    save.add_argument("--visits", required=True, nargs=2, type=int, metavar=("ALT", "ÜST"))
    save.add_argument("--revenue-cents", required=True, nargs=2, type=int, metavar=("ALT", "ÜST"))
    actions.add_parser("finalize", help="Ziyaret kayıtları eksiksiz olan, tamamlanmış haftayı değerlendir")
    args = parser.parse_args()
    if not 1 <= args.business_id <= 2**63 - 1 or args.week_start.weekday() != 0:
        parser.error("Pozitif işletme kimliği ve pazartesi tarihi gir.")

    variables = {"business_id": str(args.business_id), "week_start": args.week_start.isoformat()}
    if args.action == "save":
        for field, (low, high) in (("visit", args.visits), ("revenue", args.revenue_cents)):
            if not 0 <= low <= high <= 2**63 - 1:
                parser.error("Aralık sınırları negatif olamaz ve alt sınır üst sınırı aşamaz.")
            suffix = "_cents" if field == "revenue" else ""
            variables[f"{field}_low{suffix}"] = str(low)
            variables[f"{field}_high{suffix}"] = str(high)
        sql_file = "save_weekly_forecast.sql"
    else:
        sql_file = "finalize_weekly_forecast.sql"
    try:
        print(run_local_sql(sql_file, **variables), end="")
    except subprocess.CalledProcessError as exc:
        parser.exit(1, exc.stderr or "Haftalık kayıt işlemi başarısız.\n")
    except (OSError, subprocess.TimeoutExpired) as exc:
        parser.exit(1, f"Yerel PostgreSQL'e ulaşılamadı ({type(exc).__name__}).\n")


if __name__ == "__main__":
    main()
