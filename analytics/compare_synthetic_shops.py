"""Paired 3 vs 30 shop experiment. Run with OMP_NUM_THREADS=2 and a new output path."""
import argparse
import json
from datetime import date, timedelta
from pathlib import Path
from random import Random
from statistics import mean

import customer_return_model as returns
import generate_shop_data as generator
import shop_forecast as forecast
from customer_return_baseline import return_observations

CUTOFF = date(2025, 7, 1)
END = generator.END
SIZES = (3, 30)


def varied_shop(name):
    rng = Random(name)
    closed = rng.choice([0, 1, 2, 6])
    preferred = rng.sample([d for d in range(7) if d != closed], rng.randint(1, 4))
    return generator.Shop(
        name, rng.randint(95, 290), closed, rng.randint(9, 24), tuple(preferred),
        (rng.randint(35, 90), rng.randint(5, 45), rng.randint(1, 50)),
        (rng.randint(10, 70), rng.randint(10, 50), rng.randint(10, 60)),
        rng.uniform(.08, .48), rng.randint(70, 155),
    )


def dataset(root, shops, testing=False):
    result = []
    for shop in shops:
        path = root / shop.name
        path.mkdir()
        end = END + timedelta(days=120) if testing else END
        generator.generate_shop(shop, Random(f"42:{shop.name}"), path, end, CUTOFF if testing else end)
        days = [d for d in forecast.load_shop_days(path / "daily.csv") if d.day < END]
        result.append((days, list(return_observations(path))))
    return result


def compare(label, groups, predictions, report):
    scores = [[mean(errors) for errors in model] for model in predictions]
    before, after = map(mean, scores)
    report[label] = dict(samples=sum(map(len, groups)), small=before, large=after,
                         improved=sum(b < a for a, b in zip(*scores, strict=True)),
                         per_shop=scores)
    print(label, round(before, 5), round(after, 5), report[label]["improved"], flush=True)


def demand(train, test, report):
    for horizon in forecast.HORIZONS:
        for metric, name in enumerate(("visits", "revenue_tl")):
            unit = 100 if metric else 1
            histories = [[r for r in forecast.examples_for(days, horizon, metric)
                          if r.day + timedelta(days=horizon) <= CUTOFF] for days, _ in train]
            groups = [[r for r in forecast.examples_for(days, horizon, metric)
                       if r.day >= CUTOFF] for days, _ in test]
            errors = []
            for size in SIZES:
                models = forecast.fit_models([r for history in histories[:size] for r in history])
                errors.append([[abs(actual - point) / unit for _, actual, _, point, _, _
                                in forecast.evaluate(models, rows)[0]] for rows in groups])
            compare(f"{name}_{horizon}", groups, errors, report)


def customer_returns(train, test, report):
    groups = [[r for r in rows if CUTOFF <= r.day < END and len(r.prior_intervals) >= 2]
              for _, rows in test]
    outputs = []
    for size in SIZES:
        model = returns.fit_return_probability([r for _, rows in train[:size] for r in rows
                                                if r.day < CUTOFF], CUTOFF)
        outputs.append([returns.predict_distribution(model, rows) for rows in groups])
    for horizon in (30, 60, 120):
        errors = []
        for predictions in outputs:
            per_shop = []
            for rows, distributions in zip(groups, predictions, strict=True):
                losses = []
                for row, distribution in zip(rows, distributions, strict=True):
                    outcome = returns.observed_return_by(row, horizon)
                    assert outcome is not None
                    losses.append(float(distribution[horizon - 1] - outcome) ** 2)
                per_shop.append(losses)
            errors.append(per_shop)
        compare(f"brier_{horizon}", groups, errors, report)


def training_shops():
    return list(generator.SHOPS) + [varied_shop(f"train-{i}") for i in range(27)]


def main(output):
    output.mkdir()
    shops = training_shops()
    held_out = [varied_shop(f"test-{i}") for i in range(12)]
    train = dataset(output, shops)
    test = dataset(output, held_out, testing=True)
    counts = {}
    for size in SIZES:
        counts[size] = [sum(day.values[0] for days, _ in train[:size] for day in days
                            if day.day < until and day.values) for until in (CUTOFF, END)]
    print("Training period / full dataset", counts, flush=True)
    report = {}
    demand(train, test, report)
    customer_returns(train, test, report)
    (output / "comparison.json").write_text(json.dumps({"counts": counts, "results": report}, indent=2))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    main(parser.parse_args().output)
