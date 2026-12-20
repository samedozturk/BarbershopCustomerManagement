"""Shared synthetic estimators. Only the offline generator can supply training rows."""
from dataclasses import replace
from functools import lru_cache
import os
from pathlib import Path
import sys
from tempfile import NamedTemporaryFile, TemporaryDirectory

import joblib
import sklearn
from threadpoolctl import threadpool_limits

from compare_synthetic_shops import CUTOFF, dataset, training_shops
from customer_return_model import fit_return_probability
from shop_forecast import HORIZONS, METRICS, examples_for
from train_daily import fit_models


def train():
    with TemporaryDirectory() as folder:
        shops = dataset(Path(folder), training_shops())
    # Live inputs include zero-visit days and do not have a planned holiday calendar.
    histories = [[replace(day, planned_closed=False, religious_phase="", national_phase="")
                  for day in days if day.day < CUTOFF] for days, _ in shops]
    models = {}
    for days in HORIZONS:
        for metric, name in enumerate(METRICS):
            examples = [row for history in histories for row in examples_for(history, days, metric)]
            models[days, name] = fit_models(examples)
    observations = [row for _, rows in shops for row in rows if row.day < CUTOFF]
    models["returns"] = fit_return_probability(observations, CUTOFF)
    return models


def load_or_train(directory):
    import fcntl

    directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    info = directory.lstat()
    if directory.is_symlink() or info.st_uid != os.getuid() or info.st_mode & 0o077:
        raise PermissionError("Model cache must be private")
    cache = directory / f"synthetic-v1-{sklearn.__version__}.joblib"
    with (directory / "training.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        if cache.is_file() and not cache.is_symlink():
            try:
                return joblib.load(cache)
            except Exception:
                print("Tahmin önbelleği okunamadı, yeniden eğitiliyor.", file=sys.stderr)
        with threadpool_limits(limits=2):
            models = train()
        with NamedTemporaryFile(dir=directory, delete=False) as stream:
            temporary = Path(stream.name)
            try:
                joblib.dump(models, stream, compress=3)
                stream.flush()
                temporary.replace(cache)
            finally:
                temporary.unlink(missing_ok=True)
        return models


@lru_cache(maxsize=1)
def shared_models():
    try:
        root = Path(os.environ.get("XDG_CACHE_HOME") or Path.home() / ".cache")
        return load_or_train(root / "barbershop-forecasts")
    except Exception as error:
        print(f"Ortak tahmin modeli kullanılamadı ({type(error).__name__}). Yerel tahmin kullanılacak.",
              file=sys.stderr)
        return None


if __name__ == "__main__":
    if shared_models() is None:
        raise SystemExit(1)
    print("Ortak tahmin modelleri hazır.")
