"""Train quantile models and compare them to the weekday median on later days."""

import argparse
from bisect import bisect_left
import csv
from dataclasses import dataclass
from datetime import date, timedelta
import io
from math import ceil, cos, floor, pi, sin
from pathlib import Path
import pickle
from statistics import mean
from urllib.request import urlopen
from zipfile import BadZipFile, ZipFile

from daily_baseline import weekday_forecasts


# Fanaee-T, H. (2013). Bike Sharing [Dataset]. UCI, CC BY 4.0.
BIKE_SHARING_URL = "https://archive.ics.uci.edu/ml/machine-learning-databases/00275/Bike-Sharing-Dataset.zip"
DEMO_CSV = Path(__file__).with_name("output") / "bike-sharing-daily.csv"
CSV_FIELDS = ("day", "customer_count")
QUANTILES = (0.1, 0.5, 0.9)
TARGET_COVERAGE = 0.80
HOLIDAY_PHASES = ("pre_holiday", "holiday", "post_holiday")
FEATURE_NAMES = (
    "weekday", "month_sin", "month_cos", "lag_1", "lag_7", "lag_14", "lag_28",
    "mean_7", "mean_28", "weekday_median", *HOLIDAY_PHASES,
)
MIN_TRAIN_DAYS = 60
MIN_CALIBRATION_DAYS = 20
MIN_TEST_DAYS = 14
Prediction = tuple[date, int, float, float, int, int]


@dataclass(frozen=True)
class Example:
    day: date
    features: tuple[float, ...]
    actual: int
    baseline: float


def load_csv(path: Path) -> list[tuple[date, int]]:
    with path.open(newline="", encoding="utf-8-sig") as source:
        reader = csv.DictReader(source)
        if reader.fieldnames is None or not set(CSV_FIELDS).issubset(reader.fieldnames):
            raise ValueError("CSV dosyasında day ve customer_count sütunları bulunmalı.")
        has_status = "status" in reader.fieldnames
        previous = None
        days = []
        for line, row in enumerate(reader, start=2):
            try:
                day = date.fromisoformat(row["day"])
            except (TypeError, ValueError):
                raise ValueError(f"CSV satırı {line}: tarih geçersiz.") from None
            if previous is not None and day <= previous:
                raise ValueError(f"CSV satırı {line}: günler artan, tekil olmalı.")
            previous = day
            status = row["status"] if has_status else "open"
            raw_count = row["customer_count"]
            if (status == "closed" and raw_count in ("", "0")) or (status == "missing" and raw_count == ""):
                continue
            if status != "open":
                raise ValueError(f"CSV satırı {line}: gün durumu veya bu duruma ait müşteri sayısı geçersiz.")
            try:
                count = int(raw_count)
            except (TypeError, ValueError):
                raise ValueError(f"CSV satırı {line}: müşteri sayısı tam sayı olmalı.") from None
            if count < 0:
                raise ValueError(f"CSV satırı {line}: müşteri sayısı negatif olamaz.")
            days.append((day, count))
    return days


def download_demo() -> Path:
    if DEMO_CSV.is_file():
        return DEMO_CSV
    with urlopen(BIKE_SHARING_URL, timeout=20) as response:
        data = response.read(1_000_001)
    if len(data) > 1_000_000:
        raise ValueError("UCI arşivi beklenen boyutu aşıyor.")
    with ZipFile(io.BytesIO(data)) as archive:
        entry = archive.getinfo("day.csv")
        if entry.file_size > 1_000_000:
            raise ValueError("UCI günlük dosyası beklenen boyutu aşıyor.")
        with archive.open(entry) as source:
            rows = csv.DictReader(io.TextIOWrapper(source, encoding="utf-8-sig"))
            days = [(date.fromisoformat(row["dteday"]), int(row["cnt"])) for row in rows]
    DEMO_CSV.parent.mkdir(parents=True, exist_ok=True)
    with DEMO_CSV.open("x", newline="", encoding="utf-8") as target:
        writer = csv.writer(target)
        writer.writerow(CSV_FIELDS)
        writer.writerows(days)
    return DEMO_CSV


def load_holiday_calendar(path: Path) -> dict[date, str]:
    phases = {}
    with path.open(newline="", encoding="utf-8-sig") as source:
        reader = csv.DictReader(source)
        if not {"day", "holiday_phase"}.issubset(reader.fieldnames or ()):
            raise ValueError("Bayram takviminde day ve holiday_phase sütunları gerekli.")
        for line, row in enumerate(reader, start=2):
            day = date.fromisoformat(row["day"] or "")
            phase = row["holiday_phase"]
            if phase not in HOLIDAY_PHASES or day in phases:
                raise ValueError(f"Bayram takvimi satır {line}: tarih tekil ve dönem geçerli olmalı.")
            phases[day] = phase
    return phases


def make_examples(days: list[tuple[date, int]], holidays: dict[date, str] | None = None) -> list[Example]:
    history = dict(days)
    calendar = holidays or {}
    examples = []
    for day, actual, baseline in weekday_forecasts(days):
        angle = 2 * pi * (day.month - 1) / 12
        prior_days = [history.get(day - timedelta(days=offset)) for offset in range(1, 29)]
        recent = [count for count in prior_days[:7] if count is not None]
        monthly = [count for count in prior_days if count is not None]
        lags = tuple(float("nan") if prior_days[i - 1] is None else prior_days[i - 1] for i in (1, 7, 14, 28))
        features = (
            day.weekday(), sin(angle), cos(angle), *lags,
            mean(recent) if recent else float("nan"),
            mean(monthly) if monthly else float("nan"), baseline,
            *(int(calendar.get(day) == phase) for phase in HOLIDAY_PHASES),
        )
        examples.append(Example(day, features, actual, baseline))
    return examples


def split_examples(examples: list[Example], test_from: date | None = None) -> tuple[list[Example], list[Example], list[Example]]:
    holdout_size = ceil(len(examples) * 0.2)
    if test_from is None:
        calibration_end = len(examples) - max(MIN_TEST_DAYS, holdout_size)
        calibration_size = holdout_size
    else:
        calibration_end = bisect_left(examples, test_from, key=lambda example: example.day)
        calibration_size = ceil(calibration_end * 0.2)
    training_end = calibration_end - max(MIN_CALIBRATION_DAYS, calibration_size)
    if training_end < MIN_TRAIN_DAYS or len(examples) - calibration_end < MIN_TEST_DAYS:
        raise ValueError(
            f"Eğitim, aralık ayarı ve test için sırasıyla en az "
            f"{MIN_TRAIN_DAYS}, {MIN_CALIBRATION_DAYS} ve {MIN_TEST_DAYS} tahmin edilebilir gün gerekiyor. "
            f"İlk dört aynı hafta günü yalnızca geçmiş olarak kullanılır. Şu an {len(examples)} gün uygun."
        )
    return examples[:training_end], examples[training_end:calibration_end], examples[calibration_end:]


def fit_models(training: list[Example]):
    from numpy import asarray
    from sklearn.ensemble import HistGradientBoostingRegressor

    features = asarray([row.features for row in training], dtype=float)
    targets = [row.actual for row in training]
    models = []
    for quantile in QUANTILES:
        model = HistGradientBoostingRegressor(
            loss="quantile", quantile=quantile, max_leaf_nodes=15, max_iter=150,
            categorical_features=[0], early_stopping=False, random_state=0,
        )
        model.fit(features, targets)
        models.append(model)
    return models


def predict_quantiles(models, features: list[tuple[float, ...]]) -> tuple[list[tuple[float, int, int]], int]:
    from numpy import asarray

    test_features = asarray(features, dtype=float)
    quantiles = [model.predict(test_features) for model in models]
    crossed = 0
    predictions = []
    for p10, p50, p90 in zip(*quantiles, strict=True):
        crossed += int(p10 > p50 or p90 < p50)
        point = float(max(0, p50))
        lower = floor(max(0, min(p10, point)))
        upper = ceil(max(p90, point))
        predictions.append((point, lower, upper))
    return predictions, crossed


def evaluate(models, testing: list[Example]) -> tuple[list[Prediction], int]:
    quantiles, crossed = predict_quantiles(models, [row.features for row in testing])
    return [(row.day, row.actual, row.baseline, *bounds)
            for row, bounds in zip(testing, quantiles, strict=True)], crossed


def interval_padding(calibration: list[Prediction]) -> int:
    # Score the middle period only, expanding the raw interval where it undercovers.
    errors = sorted(max(lower - actual, actual - upper, 0) for _, actual, _, _, lower, upper in calibration)
    rank = ceil((len(errors) + 1) * TARGET_COVERAGE)
    if rank > len(errors):
        raise ValueError("Tahmin aralığını ayarlamak için yeterli kayıt yok.")
    return errors[rank - 1]


def interval_metrics(predictions: list[Prediction], padding: int = 0) -> tuple[float, float]:
    bounds = [(max(0, lower - padding), upper + padding) for _, _, _, _, lower, upper in predictions]
    coverage = mean(lo <= row[1] <= hi for row, (lo, hi) in zip(predictions, bounds, strict=True))
    width = mean(hi - lo for lo, hi in bounds)
    return coverage, width


def save_models(path: Path, models, trained_through: date, calibrated_through: date, padding: int, source: str) -> None:
    from sklearn import __version__

    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("xb") as stream:
        pickle.dump({
            "format_version": 3,
            "source": source,
            "trained_through": trained_through.isoformat(),
            "calibrated_through": calibrated_through.isoformat(),
            "interval_padding": padding,
            "target_coverage": TARGET_COVERAGE,
            "sklearn_version": __version__,
            "feature_names": FEATURE_NAMES,
            "quantiles": QUANTILES,
            "models": models,
        }, stream, protocol=pickle.HIGHEST_PROTOCOL)


def main() -> None:
    parser = argparse.ArgumentParser(description="Günlük sayılarla Gradient Boosting eğitir ve medyan tahminle karşılaştırır.")
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--csv", type=Path, help="day,customer_count ve isteğe bağlı status sütunlu günlük veri")
    source.add_argument("--demo", action="store_true", help="Açık UCI Bike Sharing günlük verisiyle dene")
    parser.add_argument("--synthetic", action="store_true", help="CSV'nin yapay işletme verisi olduğunu belirt")
    parser.add_argument("--holiday-calendar", type=Path, help="day,holiday_phase sütunlu bilinen bayram takvimi")
    parser.add_argument("--test-from", type=date.fromisoformat, help="Son değerlendirme döneminin ilk günü")
    parser.add_argument("--predictions", type=Path, help="Test günlerinin tahminlerini CSV'ye yaz")
    parser.add_argument("--model-out", type=Path, help="Değerlendirilen modelleri yerel dosyaya kaydet")
    args = parser.parse_args()
    if args.demo and args.synthetic:
        parser.error("--synthetic yalnızca --csv ile kullanılabilir.")

    try:
        path = download_demo() if args.demo else args.csv
        days = load_csv(path)
        holidays = load_holiday_calendar(args.holiday_calendar) if args.holiday_calendar is not None else None
        training, calibration, testing = split_examples(make_examples(days, holidays), args.test_from)
        models = fit_models(training)
        calibration_predictions, _ = evaluate(models, calibration)
        padding = interval_padding(calibration_predictions)
        predictions, crossed = evaluate(models, testing)
        if args.predictions is not None:
            args.predictions.parent.mkdir(parents=True, exist_ok=True)
            with args.predictions.open("x", newline="", encoding="utf-8") as stream:
                writer = csv.writer(stream)
                writer.writerow(("day", "actual", "baseline", "estimate", "raw_lower", "raw_upper", "lower", "upper"))
                writer.writerows((*row, max(0, row[4] - padding), row[5] + padding) for row in predictions)
        if args.model_out is not None:
            source_kind = "uci-bike-sharing" if args.demo else "synthetic-shop" if args.synthetic else "business-daily-csv"
            save_models(args.model_out, models, training[-1].day, calibration[-1].day, padding, source_kind)
    except ModuleNotFoundError:
        parser.exit(1, "Bağımlılıkları kur: python -m pip install -r analytics/requirements.txt\n")
    except (OSError, ValueError, BadZipFile, KeyError) as exc:
        parser.exit(1, f"{exc}\n")

    baseline_mae = mean(abs(actual - baseline) for _, actual, baseline, _, _, _ in predictions)
    model_mae = mean(abs(actual - estimate) for _, actual, _, estimate, _, _ in predictions)
    raw_coverage, raw_width = interval_metrics(predictions)
    coverage, width = interval_metrics(predictions, padding)
    print(f"Veri: {path} ({len(days)} gün)")
    print(f"Eğitim: {len(training)} gün. Aralık ayarı: {len(calibration)} gün. Test: {len(testing)} gün ({testing[0].day} – {testing[-1].day}).")
    print(f"Referans MAE: {baseline_mae:.2f}. Model MAE: {model_mae:.2f}.")
    print(f"Ham P10–P90 kapsaması: %{raw_coverage * 100:.1f}. Ortalama genişlik: {raw_width:.2f}.")
    print(f"Ayarlanmış aralık (hedef %{TARGET_COVERAGE * 100:.0f}): %{coverage * 100:.1f}. Ortalama genişlik: {width:.2f}.")
    print(f"Ayarlama döneminden hesaplanan iki yönlü pay: {padding}.")
    print(f"Ortanca tahminle çakıştığı için düzeltilen aralık: {crossed}.")
    if args.model_out is not None:
        print(f"Model dosyası: {args.model_out} ({args.model_out.stat().st_size:,} bayt).")
    if args.demo:
        print("Ölçü birimi: günlük bisiklet kiralaması. Berber performansı bu deneyden çıkarılamaz.")
    elif args.synthetic:
        print("Ölçü birimi: günlük yapay müşteri sayısı. Sonuçlar oluşturulan senaryoya aittir.")


if __name__ == "__main__":
    main()
