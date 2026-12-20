"""Blend shared forecasts with estimates fitted only to the current shop."""
from collections import Counter, deque
from math import ceil, floor
from statistics import median

from customer_return_model import HORIZON, MIN_PROBABILITY_RETURNS, predict_distribution
from daily_baseline import WEEKDAY_HISTORY
from hybrid_models import shared_models
from live_shop_forecast import Forecast, LIVE_MINIMUMS, forecast as local_forecast
from shop_forecast import DAY, METRICS, RECENT_DAYS, ShopDay, examples_for, window_features
from train_daily import predict_quantiles


def blend(local, shared, weight):
    return weight * local + (1 - weight) * shared


def shared_bounds(models, days, starts_on, horizon):
    recent = days[-RECENT_DAYS:]
    window = [ShopDay(starts_on + offset * DAY, None, False, "", "") for offset in range(horizon)]
    result = {}
    for metric, name in enumerate(METRICS):
        weekdays = [deque(maxlen=WEEKDAY_HISTORY) for _ in range(7)]
        for day in days:
            if day.values is not None:
                weekdays[day.day.weekday()].append(day.values[metric])
        # Predictable weekdays (including a recurring day off) already have a local baseline.
        regular = all(len(weekdays[row.day.weekday()]) >= 3 and
                      len(set(weekdays[row.day.weekday()])) == 1 for row in window)
        for values in weekdays:
            while len(values) < WEEKDAY_HISTORY:
                values.append(median(values))
        features = window_features(window, weekdays, recent, metric)
        # Scale extreme volumes and prices into the synthetic range, then restore local units.
        level = features[4]
        typical = 5 if metric == 0 else 250_000
        normalized_level = min(typical * 1.6, max(typical * .4, level))
        scale = level / normalized_level
        if scale == 0:
            result[name] = Forecast(0, 0, 0, features[3])
            continue
        normalized = (*features[:3], features[3] / scale, normalized_level, *features[5:])
        [(point, low, high)], _ = predict_quantiles(models[horizon, name], [normalized])
        estimate = features[3] if regular else point * scale
        result[name] = Forecast(estimate, floor(min(estimate, low * scale)),
                                ceil(max(estimate, high * scale)), features[3])
    return result


def forecast(days, starts_on, horizon):
    if not days or starts_on <= days[-1].day:
        raise ValueError("Tahmin için geçerli bir geçmiş gerekli.")
    first = next((i for i, day in enumerate(days) if day.values and day.values[0]), None)
    if first is None:
        raise ValueError("Tamamlanmış ziyaret yok.")
    # Exclude zero-filled dates before trading began, even for a long requested history.
    days = days[first:]
    training, calibration = LIVE_MINIMUMS[horizon]
    examples = examples_for(days, horizon, 0)
    split = len(examples) - calibration
    available = (sum(row.day + horizon * DAY <= examples[split].day for row in examples[:split])
                 if split > 0 else 0)
    local = None
    if available >= training:
        local = local_forecast(days, starts_on, horizon)
        if available >= training + 90:
            return local
    recent = [row for row in days[-RECENT_DAYS:] if row.values is not None]
    counts = Counter(day.day.weekday() for day in recent)
    if not any(row.values[0] for row in recent) or any(counts[i] < 2 for i in range(7)):
        if local:
            return local
        raise ValueError("Son 28 günde her hafta günü için iki gözlem ve ziyaret geçmişi gerekli.")
    models = shared_models()
    if models is None:
        if local:
            return local
        raise ValueError("Ortak model hazır değil.")
    shared = shared_bounds(models, days, starts_on, horizon)
    if not local:
        return shared
    weight = (available - training + 1) / 91
    return {name: Forecast(blend(value.point, shared[name].point, weight),
                           floor(blend(value.low, shared[name].low, weight)),
                           ceil(blend(value.high, shared[name].high, weight)),
                           value.weekday_baseline)
            for name, value in local.items()}


def return_probabilities(observations, eligible, today, local):
    if not eligible:
        return {}
    completed = sum(row.returned and row.duration <= HORIZON and row.day + row.duration * DAY < today
                    for row in observations)
    weight = min(1, completed / (6 * MIN_PROBABILITY_RETURNS)) if local is not None else 0
    predictions = predict_distribution(local, eligible) if local is not None else None
    models = shared_models() if weight < 1 else None
    if models is not None:
        shared = predict_distribution(models["returns"], eligible)
        predictions = shared if predictions is None else blend(predictions, shared, weight)
    if predictions is None:
        return {}
    return {row.customer_id: distribution for row, distribution in zip(eligible, predictions, strict=True)}
