#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."

if [[ ! -x vision/.venv/bin/python ]]; then
    python3 -m venv vision/.venv
fi
vision/.venv/bin/python -m pip install -r vision/requirements.txt
vision/.venv/bin/python -m vision.install_models
