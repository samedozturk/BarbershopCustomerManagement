#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

if [[ ! -f .env ]]; then
	printf 'Önce proje kökünde .env dosyası oluştur.\n' >&2
	exit 1
fi
set -a
source .env
set +a
: "${POSTGRES_USER:?POSTGRES_USER .env içinde tanımlı olmalı}"
: "${POSTGRES_DB:?POSTGRES_DB .env içinde tanımlı olmalı}"

if [[ $# -ne 1 ]]; then
	printf 'Kullanım: %s --all | <migration-dosya-adı.sql>\n' "$0" >&2
	exit 2
fi

if [[ "$1" == "--all" ]]; then
	migrations=(backend/migrations/*.sql)
else
	if [[ "$1" != *.sql || "$1" == */* || ! -f "backend/migrations/$1" ]]; then
		printf 'Migration dosyası backend/migrations içinde bulunamadı.\n' >&2
		exit 2
	fi
	migrations=("backend/migrations/$1")
fi

docker compose up -d --wait db
for migration in "${migrations[@]}"; do
	printf 'Uygulanıyor: %s\n' "$migration"
	docker compose exec -T db psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" < "$migration"
done
