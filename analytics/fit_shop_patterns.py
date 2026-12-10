"""Fit the synthetic generator to a short history of one shop."""

from collections import Counter, defaultdict
import csv
from dataclasses import replace
from datetime import date, datetime, timedelta
import json
from math import ceil
from pathlib import Path
from random import Random
from statistics import mean
from zoneinfo import ZoneInfo

from generate_shop_data import HOURS, HOUR_WEIGHTS, SHOPS, ShopPatterns, generate_shop
from shop_forecast import load_shop_days


def fit_patterns(shop: Path, first: date, end: date) -> tuple[ShopPatterns, dict]:
    daily_path = shop / "daily.csv"
    days = [row for row in load_shop_days(daily_path) if first <= row.day < end]
    with daily_path.open(newline="", encoding="utf-8-sig") as stream:
        closed = {date.fromisoformat(row["day"]) for row in csv.DictReader(stream) if row["status"] == "closed"}
    open_days = [row for row in days if row.values is not None and row.day not in closed]
    tickets = [{"service": round(row.values[1] / row.values[0])} for row in open_days if row.values[0]]
    if not tickets:
        raise ValueError("Uyarlama için en az bir tamamlanmış ziyaret günü gerekiyor.")
    global_count = mean(row.values[0] for row in open_days)
    closed_weekdays = frozenset(
        weekday for weekday in range(7)
        if sum(row.day.weekday() == weekday and row.day in closed for row in days) >= 2
        and not any(row.day.weekday() == weekday for row in open_days)
    )
    weekday_counts = [[row.values[0] for row in open_days if row.day.weekday() == weekday] for weekday in range(7)]
    daily_visits = tuple((sum(counts) + 2 * global_count) / (len(counts) + 2) for counts in weekday_counts)

    baskets, customers = [], defaultdict(set)
    hours = [Counter() for _ in range(7)]
    valid_days = {row.day for row in open_days}
    istanbul = ZoneInfo("Europe/Istanbul")
    visits_path = shop / "visits.csv"
    if visits_path.exists():
        with visits_path.open(newline="", encoding="utf-8-sig") as stream:
            reader = csv.DictReader(stream)
            if not {"day", "customer_id"}.issubset(reader.fieldnames or ()):
                raise ValueError("Ziyaret CSV'sinde day ve customer_id sütunları olmalı.")
            for row in reader:
                day = date.fromisoformat(row["day"] or "")
                if day not in valid_days:
                    continue
                if row["customer_id"]:
                    customers[row["customer_id"]].add(day)
                if started := row.get("started_at"):
                    instant = datetime.fromisoformat(started)
                    if instant.tzinfo is None or instant.astimezone(istanbul).date() != day:
                        raise ValueError("Ziyaret saati saat dilimi içermeli ve İstanbul tarihi day ile eşleşmeli.")
                    hours[day.weekday()][instant.astimezone(istanbul).hour] += 1
                if prices := row.get("prices_cents"):
                    basket = json.loads(prices)
                    if not isinstance(basket, dict) or not basket or any(
                        type(value) is not int or value < 0 for value in basket.values()
                    ):
                        raise ValueError("Hizmet tutarları kuruş cinsinden negatif olmayan tam sayı olmalı.")
                    baskets.append(basket)

    missing = {row.day for row in days if row.values is None}
    gaps = Counter()
    for dates in customers.values():
        ordered = sorted(dates)
        for day, following in zip(ordered, ordered[1:]):
            if not any(day < unknown < following for unknown in missing):
                gap = (following - day).days
                gaps[0 if gap <= 23 else 1 if gap <= 43 else 2] += 1

    total_hours = sum(hours, Counter())
    default_hours = dict(zip(HOURS, HOUR_WEIGHTS, strict=True))
    # Sparse observations borrow strength from the shop-wide and default patterns.
    weight_by_hour = [total_hours[hour] + default_hours.get(hour, 0) / 5 for hour in range(24)]
    hour_total = sum(weight_by_hour)
    hour_weights = tuple(tuple(counts[hour] + 12 * weight_by_hour[hour] / hour_total
                               for hour in range(24)) for counts in hours)
    rhythms = tuple(prior + gaps[index] for index, prior in enumerate((12, 27, 11)))
    return (
        ShopPatterns(daily_visits, closed_weekdays, rhythms, hour_weights, tuple(baskets or tickets)),
        {"observed_days": len(open_days), "observed_return_intervals": sum(gaps.values()),
         "observed_start_times": total_hours.total(), "observed_baskets": len(baskets)},
    )


def generate_backfill(shop: Path, fit_before: date, fit_days: int, output: Path, seed: int) -> None:
    first = fit_before - timedelta(days=fit_days)
    start = first - timedelta(days=120)
    patterns, evidence = fit_patterns(shop, first, fit_before)
    volume = max(patterns.daily_visits)
    profile = replace(SHOPS[0], name="synthetic", customer_pool=max(1, ceil(volume * 36)),
                      capacity=max(3, ceil(volume * 1.6)))
    output.mkdir(parents=True, exist_ok=False)
    generate_shop(profile, Random(seed), output, first, first, start, patterns)
    (output / "profile.json").write_text(json.dumps({
        "source": "synthetic", "fit_from": first.isoformat(), "fit_before": fit_before.isoformat(),
        "synthetic_from": start.isoformat(), "synthetic_before": first.isoformat(),
        **evidence,
    }, indent=2) + "\n", encoding="utf-8")
