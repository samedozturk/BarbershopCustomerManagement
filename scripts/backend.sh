#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

if [[ ! -f .env ]]; then
	printf 'Önce .env.example dosyasını .env olarak kopyalayıp değerleri düzenle.\n' >&2
	exit 1
fi
set -a
source .env
set +a
: "${DATABASE_URL:?DATABASE_URL .env içinde tanımlı olmalı}"
: "${JWT_SECRET:?JWT_SECRET .env içinde tanımlı olmalı}"
if (( ${#JWT_SECRET} < 32 )); then
	printf 'JWT_SECRET en az 32 karakter olmalı.\n' >&2
	exit 1
fi

docker compose up -d --wait db
cd backend
exec go run ./cmd/api
