"""Generate repeatable, fictional shop histories with individual visit patterns."""

import argparse
from collections.abc import Iterable
import csv
from dataclasses import dataclass
from datetime import date, timedelta
import json
from pathlib import Path
from random import Random


START, END = date(2024, 1, 1), date(2026, 1, 1)
# Turkish religious holiday dates, from the Diyanet calendars for 2024 and 2025.
HOLIDAYS = (
    (date(2024, 4, 10), 3), (date(2024, 6, 16), 4),
    (date(2025, 3, 30), 3), (date(2025, 6, 6), 4),
)
CLOSED_HOLIDAY_DAYS = {holiday for holiday, _ in HOLIDAYS}
NATIONAL_DAYS = {(4, 23), (5, 19), (8, 30), (10, 29)}
PRICES_TL = {"haircut": 320, "beard": 160, "wash": 90, "care": 140}


@dataclass(frozen=True)
class Shop:
    name: str
    customer_pool: int
    closed_weekday: int
    capacity: int
    preferred_weekdays: tuple[int, ...]
    vacation_weights: tuple[int, int, int]
    holiday_weights: tuple[int, int, int]
    walk_in_chance: float
    price_level: int


SHOPS = (
    Shop("mahalle", 235, 6, 17, (4, 5), (58, 37, 5), (56, 20, 24), 0.25, 95),
    Shop("sahil", 185, 0, 16, (4, 5, 6), (50, 12, 38), (29, 43, 28), 0.30, 110),
    Shop("is-merkezi", 115, 6, 12, (1, 2, 3), (61, 36, 3), (21, 45, 34), 0.14, 105),
)


@dataclass
class Customer:
    key: str
    rhythm: str
    interval: int
    preferred_day: int
    vacation_style: str
    away: tuple[tuple[date, date], ...]
    holiday_style: str
    national_style: str
    active_from: date
    active_until: date
    last_visit: date


def date_range(start: date, end: date) -> Iterable[date]:
    for offset in range((end - start).days):
        yield start + timedelta(days=offset)


def holiday_phase(day: date) -> str:
    for first, length in HOLIDAYS:
        distance = (day - first).days
        if -7 <= distance < 0:
            return "pre_holiday"
        if 0 <= distance < length:
            return "holiday"
        if length <= distance < length + 4:
            return "post_holiday"
    return ""


def national_phase(day: date) -> str:
    if (day.month, day.day) in NATIONAL_DAYS:
        return "holiday"
    for offset in (1, 2, 3):
        ahead = day + timedelta(days=offset)
        if (ahead.month, ahead.day) in NATIONAL_DAYS:
            return "pre_holiday"
    for offset in (1, 2):
        behind = day - timedelta(days=offset)
        if (behind.month, behind.day) in NATIONAL_DAYS:
            return "post_holiday"
    return ""


def make_customers(shop: Shop, rng: Random) -> list[Customer]:
    customers = []
    for number in range(1, shop.customer_pool + 1):
        rhythm = rng.choices(("frequent", "regular", "occasional"), (24, 53, 23))[0]
        low, high = {"frequent": (12, 23), "regular": (24, 43), "occasional": (45, 88)}[rhythm]
        interval = rng.randint(low, high)
        vacation_style = rng.choices(("year_round", "summer_away", "summer_visitor"), shop.vacation_weights)[0]
        away = []
        if vacation_style == "summer_away":
            for year in (2024, 2025):
                first = date(year, 6, 1) + timedelta(days=rng.randint(0, 52))
                away.append((first, first + timedelta(days=rng.randint(25, 68))))
        holiday_style = rng.choices(("early", "avoid", "unchanged"), shop.holiday_weights)[0]
        national_style = rng.choices(("early", "avoid", "unchanged"), (27, 29, 44))[0]
        active_from = START if rng.random() < 0.80 else START + timedelta(days=rng.randint(20, 595))
        active_until = END if rng.random() < 0.89 else min(END, active_from + timedelta(days=rng.randint(100, 550)))
        preferred = rng.choice(shop.preferred_weekdays) if rng.random() < 0.58 else rng.randrange(7)
        customers.append(Customer(
            f"{shop.name}-{number:04}", rhythm, interval, preferred, vacation_style, tuple(away),
            holiday_style, national_style, active_from, active_until, active_from - timedelta(days=rng.randrange(interval)),
        ))
    return customers


def holiday_multiplier(style: str, phase: str) -> float:
    if phase == "pre_holiday":
        return {"early": 1.8, "avoid": 0.45, "unchanged": 1.0}[style]
    if phase == "post_holiday":
        return {"early": 0.65, "avoid": 1.45, "unchanged": 1.0}[style]
    if phase == "holiday":
        return 0.45 if style == "avoid" else 1.0
    return 1.0


def visit_chance(customer: Customer, day: date, phase: str, national: str = "") -> float:
    if not customer.active_from <= day < customer.active_until:
        return 0.0
    if customer.vacation_style == "summer_visitor" and day.month not in (6, 7, 8, 9):
        return 0.0
    if any(start <= day < end for start, end in customer.away):
        return 0.0

    days_since = (day - customer.last_visit).days
    if days_since < 5:
        return 0.0
    due = max(0.0, min(1.0, (days_since / customer.interval - 0.65) / 0.55))
    chance = (0.008 + 0.22 * due) * (1.45 if day.weekday() == customer.preferred_day else 0.85)
    return chance * holiday_multiplier(customer.holiday_style, phase) * holiday_multiplier(customer.national_style, national)


def service_basket(shop: Shop, day: date, rng: Random, return_visit: bool = False) -> dict[str, int]:
    if return_visit or rng.random() < 0.16:
        services = ["beard"]
    else:
        services = ["haircut"]
        if rng.random() < 0.31:
            services.append("beard")
        if rng.random() < 0.18:
            services.append("wash")
        if rng.random() < 0.09:
            services.append("care")
    # Tariffs change at defined dates; amounts are stored in integer kuruş.
    tariff = 135 if day >= date(2025, 7, 1) else 118 if day >= date(2025, 1, 1) else 100
    return {name: PRICES_TL[name] * shop.price_level * tariff // 100 for name in services}


def generate_shop(shop: Shop, rng: Random, folder: Path) -> None:
    customers = make_customers(shop, rng)
    with (folder / "daily.csv").open("x", encoding="utf-8", newline="") as daily_file, (
        folder / "visits.csv"
    ).open("x", encoding="utf-8", newline="") as visits_file:
        daily, visits = csv.writer(daily_file), csv.writer(visits_file)
        daily.writerow(("day", "customer_count", "status", "visit_count", "revenue_cents",
                        "planned_closed", "religious_phase", "national_phase"))
        visits.writerow(("day", "customer_id", "rhythm", "vacation_style", "holiday_style",
                         "national_holiday_style", "prices_cents", "total_cents"))
        walk_in = 0
        for day in date_range(START, END):
            phase = holiday_phase(day)
            national = national_phase(day)
            scheduled_closed = day.weekday() == shop.closed_weekday and phase != "pre_holiday"
            planned_closed = scheduled_closed or day in CLOSED_HOLIDAY_DAYS or (day.month, day.day) == (10, 29)
            calendar = (int(planned_closed), phase, national)
            if planned_closed or rng.random() < 0.018:
                daily.writerow((day, 0, "closed", 0, 0, *calendar))
                continue

            # Common shocks and capacity make people with different habits share a daily outcome.
            demand = min(1.65, rng.lognormvariate(-0.04, 0.28))
            if rng.random() < 0.020:
                demand *= 0.20
            candidates = [
                customer for customer in customers
                if rng.random() < min(0.65, demand * visit_chance(customer, day, phase, national))
            ]
            capacity = shop.capacity + (2 if phase == "pre_holiday" else 0)
            capacity -= 3 if rng.random() < 0.045 else 0
            walk_ins = sum(rng.random() < shop.walk_in_chance * demand for _ in range(3))
            served = rng.sample(candidates, min(len(candidates), capacity - walk_ins))
            for customer in served:
                customer.last_visit = day

            if rng.random() < 0.013:
                daily.writerow((day, "", "missing", "", "", *calendar))
                continue

            records = []
            extra_slots = capacity - walk_ins - len(served)
            for customer in served:
                identity = (customer.key, customer.rhythm, customer.vacation_style, customer.holiday_style, customer.national_style)
                records.append((identity, service_basket(shop, day, rng)))
                if extra_slots > 0 and rng.random() < 0.025:
                    records.append((identity, service_basket(shop, day, rng, return_visit=True)))
                    extra_slots -= 1
            for _ in range(walk_ins):
                walk_in += 1
                records.append(((f"{shop.name}-walk-in-{walk_in:04}", "walk_in", "", "", ""), service_basket(shop, day, rng)))
            total = 0
            for identity, basket in records:
                amount = sum(basket.values())
                visits.writerow((day, *identity, json.dumps(basket, separators=(",", ":")), amount))
                total += amount
            daily.writerow((day, len(served) + walk_ins, "open", len(records), total, *calendar))


def generate(output: Path, seed: int) -> None:
    output.mkdir(parents=True, exist_ok=False)
    with (output / "holiday-calendar.csv").open("x", encoding="utf-8", newline="") as stream:
        writer = csv.writer(stream)
        writer.writerow(("day", "holiday_phase"))
        for day in date_range(START, END):
            if phase := holiday_phase(day):
                writer.writerow((day, phase))

    for shop in SHOPS:
        folder = output / shop.name
        folder.mkdir()
        generate_shop(shop, Random(f"{seed}:{shop.name}"), folder)


def main() -> None:
    parser = argparse.ArgumentParser(description="Üç yapay işletme için iki yıllık ziyaret ve günlük sayım üretir.")
    parser.add_argument("--output", type=Path, required=True, help="Henüz var olmayan çıktı dizini")
    parser.add_argument("--seed", type=int, default=42)
    args = parser.parse_args()
    try:
        generate(args.output, args.seed)
    except OSError as exc:
        parser.exit(1, f"Veri seti yazılamadı: {exc}\n")
    print(f"3 işletme, {(END - START).days} gün: {args.output}")


if __name__ == "__main__":
    main()
