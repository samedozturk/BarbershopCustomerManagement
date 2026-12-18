"""Download and verify the pinned vision models."""
from hashlib import file_digest
import json
from pathlib import Path
from shutil import copyfileobj
from tempfile import NamedTemporaryFile
from urllib.request import urlopen

ROOT = Path(__file__).resolve().parent
MANIFEST = json.loads((ROOT / "models_manifest.json").read_text())
MODEL_DIR = ROOT / "models"


def verified_model(name, directory=MODEL_DIR):
    path = directory / name
    with path.open("rb") as stream:
        digest = file_digest(stream, "sha256").hexdigest()
    if digest != MANIFEST[name]["sha256"]:
        raise ValueError(f"Checksum mismatch for {name}")
    return str(path)


def main():
    MODEL_DIR.mkdir(exist_ok=True)
    for name, model in MANIFEST.items():
        try:
            verified_model(name)
        except (FileNotFoundError, ValueError):
            with NamedTemporaryFile(dir=MODEL_DIR, delete=False) as output:
                temporary = Path(output.name)
                try:
                    with urlopen(model["url"], timeout=30) as response:
                        copyfileobj(response, output)
                    output.flush()
                    with temporary.open("rb") as stream:
                        digest = file_digest(stream, "sha256").hexdigest()
                    if digest != model["sha256"]:
                        raise ValueError(f"Checksum mismatch for {name}")
                    temporary.replace(MODEL_DIR / name)
                finally:
                    temporary.unlink(missing_ok=True)
        print(f"Verified {name}")


if __name__ == "__main__":
    main()
