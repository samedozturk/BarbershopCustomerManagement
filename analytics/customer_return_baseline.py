"""Evaluate next-visit timing using only a customer's observed visit dates."""

import argparse
from bisect import bisect_right
from collections import defaultdict, deque
from collections.abc import Iterator, Mapping
import csv
from dataclasses import dataclass
from datetime import date
import json
from math import ceil, floor
from pathlib import Path
from statistics import mean, median, quantiles

from shop_forecast import DAY, load_shop_days


@dataclass(frozen=True)
class ReturnObservation:
    day: date
    prior_intervals: tuple[int, ...]
    visits_seen: int
    duration: int
    returned: bool
    customer_id: str = ""


def return_observations(shop: Path, test_from: date | None = None) -> Iterator[ReturnObservation]:
    days = load_shop_days(shop / "daily.csv")
    if not days or (test_from is not None and not days[0].day <= test_from <= days[-1].day):
        raise ValueError("Test başlangıcı veri setinin tarih aralığında olmalı.")
    end = days[-1].day + DAY
    missing = [row.day for row in days if row.values is None]
    observed = {row.day for row in days if row.values is not None and row.values[0] > 0}
    visits = defaultdict(set)
    with (shop / "visits.csv").open(newline="", encoding="utf-8-sig") as stream:
        reader = csv.DictReader(stream)
        if not {"day", "customer_id"}.issubset(reader.fieldnames or ()):
            raise ValueError("Ziyaret CSV'sinde day ve customer_id sütunları olmalı.")
        for row in reader:
            day = date.fromisoformat(row["day"] or "")
            if day not in observed or not row["customer_id"]:
                raise ValueError(f"{day}: Ziyaret için gözlemlenmiş gün ve müşteri kimliği gerekli.")
            visits[row["customer_id"]].add(day)

    yield from observations_from_dates(visits, missing, end)


def observations_from_dates(
    visits: Mapping[str, set[date]], missing: list[date], end: date,
) -> Iterator[ReturnObservation]:
    for customer_id, dates in visits.items():
        ordered = sorted(dates)
        intervals = deque(maxlen=4)
        for visits_seen, (day, next_day) in enumerate(zip(ordered, [*ordered[1:], end], strict=True), 1):
            missing_index = bisect_right(missing, day)
            cutoff = missing[missing_index] if missing_index < len(missing) else end
            returned = next_day < cutoff
            duration = (next_day - day).days if returned else (cutoff - day).days - 1
            yield ReturnObservation(day, tuple(intervals), visits_seen, duration, returned, customer_id)
            if returned:
                intervals.append(duration)


def evaluate(shop: Path, test_from: date) -> dict:
    errors, covered, widths = [], [], []
    unobserved = insufficient = 0
    for row in return_observations(shop, test_from):
        if row.day < test_from:
            continue
        if not row.returned:
            unobserved += 1
        if len(row.prior_intervals) < 2:
            insufficient += 1
        elif row.returned:
            low, _, high = quantiles(row.prior_intervals, n=4, method="inclusive")
            lower, upper = floor(low), ceil(high)
            errors.append(abs(median(row.prior_intervals) - row.duration))
            covered.append(lower <= row.duration <= upper)
            widths.append(upper - lower)

    return {
        "scored_returns": len(errors),
        "return_unobserved": unobserved,
        "insufficient_history": insufficient,
        "mae_days": round(mean(errors), 2) if errors else None,
        "interval_coverage_percent": round(100 * mean(covered), 1) if covered else None,
        "mean_interval_width_days": round(mean(widths), 2) if widths else None,
    }


def main() -> None:
    parser = argparse.ArgumentParser(description="Müşterinin bir sonraki ziyaret günü için referans modeli ölçer.")
    parser.add_argument("--shop", required=True, type=Path, help="daily.csv ve visits.csv içeren dizin")
    parser.add_argument("--test-from", required=True, type=date.fromisoformat)
    args = parser.parse_args()
    try:
        print(json.dumps(evaluate(args.shop, args.test_from), indent=2))
    except (OSError, ValueError) as exc:
        parser.exit(1, f"{exc}\n")


if __name__ == "__main__":
    main()
