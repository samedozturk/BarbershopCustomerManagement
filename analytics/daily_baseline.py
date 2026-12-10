"""Measure a daily customer count baseline using the local project database."""

import argparse
from collections import deque
from collections.abc import Iterator
import csv
from datetime import date, datetime
import io
from pathlib import Path
from statistics import median
import subprocess
from zoneinfo import ZoneInfo


ROOT = Path(__file__).resolve().parent.parent
WEEKDAY_HISTORY = 4


def run_local_sql(filename: str, *, sql_prefix: str = "", **variables: str) -> str:
    sql = sql_prefix + Path(__file__).with_name(filename).read_text(encoding="utf-8")
    command = [
        "docker", "compose", "exec", "-T", "db", "sh", "-c",
        'exec psql -Xq -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" "$@"',
        "barbershop-analytics",
    ]
    for key, value in variables.items():
        command.extend(["-v", f"{key}={value}"])
    return subprocess.run(
        command, cwd=ROOT, input=sql, capture_output=True, text=True, check=True, timeout=30,
    ).stdout


def load_days(business_id: int, start: date, end: date) -> list[tuple[date, int]]:
    output = run_local_sql("daily_customers.sql", business_id=str(business_id),
                           from_day=start.isoformat(), to_day=end.isoformat())
    return [
        (date.fromisoformat(row["day"]), int(row["customer_count"]))
        for row in csv.DictReader(io.StringIO(output))
    ]


def weekday_forecasts(days: list[tuple[date, int]]) -> Iterator[tuple[date, int, float]]:
    """Predict with four earlier observations of the weekday."""
    history = [deque(maxlen=WEEKDAY_HISTORY) for _ in range(7)]
    for day, actual in days:
        prior = history[day.weekday()]
        if len(prior) == WEEKDAY_HISTORY:
            yield day, actual, float(median(prior))
        prior.append(actual)


def weekday_baseline(days: list[tuple[date, int]]) -> tuple[int, float | None]:
    errors = [abs(estimate - actual) for _, actual, estimate in weekday_forecasts(days)]
    return len(errors), sum(errors) / len(errors) if errors else None


def main() -> None:
    parser = argparse.ArgumentParser(description="Günlük müşteri sayısı için medyan tahminini ölçer.")
    parser.add_argument("--business-id", required=True, type=int)
    parser.add_argument("--from", dest="start", required=True, type=date.fromisoformat, help="İlk gün, dahil")
    parser.add_argument("--to", dest="end", required=True, type=date.fromisoformat, help="Bitiş günü, hariç")
    parser.add_argument(
        "--exclude-date", action="append", default=[], type=date.fromisoformat,
        help="Kayıtları eksik olduğu bilinen gün. Birden çok kez verilebilir.",
    )
    parser.add_argument("--csv", type=Path, help="Günlük veri seti için isteğe bağlı çıktı yolu")
    args = parser.parse_args()

    today = datetime.now(ZoneInfo("Europe/Istanbul")).date()
    if not 1 <= args.business_id <= 2**63 - 1:
        parser.error("Geçerli bir işletme kimliği gir.")
    if not args.start < args.end <= today:
        parser.error("Başlangıç bitişten önce olmalı. Rapor yalnızca tamamlanmış günleri kapsar.")
    excluded = set(args.exclude_date)
    if any(not args.start <= day < args.end for day in excluded):
        parser.error("Hariç tutulan günler seçilen aralıkta olmalı.")

    try:
        days = load_days(args.business_id, args.start, args.end)
    except (OSError, subprocess.SubprocessError) as exc:
        parser.exit(1, f"PostgreSQL sorgusu çalışmadı. Yerel db konteynerini ve migration durumunu kontrol et ({type(exc).__name__}).\n")
    if not days:
        parser.exit(1, "İşletme bulunamadı.\n")

    days = [(day, count) for day, count in days if day not in excluded]
    scored, mae = weekday_baseline(days)
    if args.csv is not None:
        try:
            args.csv.parent.mkdir(parents=True, exist_ok=True)
            with args.csv.open("x", newline="", encoding="utf-8") as output:
                writer = csv.writer(output)
                writer.writerow(("day", "customer_count"))
                writer.writerows(days)
        except OSError as exc:
            parser.exit(1, f"CSV yazılamadı: {exc.strerror}\n")
        print(f"Veri seti: {args.csv}")

    print(f"İşletme: {args.business_id}")
    print(f"Aralık: {args.start} – {args.end} (bitiş hariç)")
    print(f"Gözlenen gün: {len(days)}, hariç tutulan gün: {len(excluded)}")
    print(f"Geçmişte tahmin edilen gün: {scored}")
    if mae is None:
        print("Ortalama hata: ölçülemedi. Bir günü tahmin etmek için önce aynı hafta gününden dört kayıt gerekir.")
    else:
        print(f"Ortalama mutlak hata (MAE): {mae:.2f} müşteri/gün")


if __name__ == "__main__":
    main()
