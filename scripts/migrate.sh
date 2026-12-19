#!/usr/bin/env bash
set -Eeuo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."

# This script can also be run on its own with a running local PostgreSQL container.
set -a
source .env
set +a
: "${POSTGRES_USER:?POSTGRES_USER .env içinde tanımlı olmalı}"
: "${POSTGRES_DB:?POSTGRES_DB .env içinde tanımlı olmalı}"

if [[ $# -gt 1 || (${1:---all} != --all) ]]; then
    printf 'Kullanım: %s [--all]\n' "$0" >&2
    exit 2
fi

migration_names=()
migration_checksums=()
migration_wrapped=()
for file in backend/migrations/*.sql; do
    name=${file##*/}
    wrapped=0
    if [[ $(head -n 1 "$file") == 'BEGIN;' && $(tail -n 1 "$file") == 'COMMIT;' ]]; then
        wrapped=1
    fi
    # These migrations were shipped without delimiters. Keep their recorded checksums.
    case "$name" in
        022_session_match_reason.sql|023_session_push_notifications.sql|024_session_return_holds.sql|025_employee_faces.sql|027_employee_phone_scan.sql)
            legacy_unwrapped=1 ;;
        *) legacy_unwrapped=0 ;;
    esac
    if [[ ! "$name" =~ ^[0-9]{3}_[a-z0-9_]+\.sql$ ]] ||
       (( ! wrapped && ! legacy_unwrapped )); then
        printf 'Migration adı veya işlem sınırları geçersiz: %s\n' "$name" >&2
        exit 1
    fi
    checksum=$(sha256sum < "$file")
    migration_names+=("$name")
    migration_wrapped+=("$wrapped")
    migration_checksums+=("${checksum%% *}")
done

migration_sql() {
    cat <<'SQL'
SET client_min_messages TO WARNING;
SELECT pg_advisory_lock(84240711) AS migration_lock \gset
CREATE TABLE IF NOT EXISTS public.schema_migrations (
    filename TEXT PRIMARY KEY,
    checksum TEXT NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
SELECT NOT EXISTS (SELECT 1 FROM public.schema_migrations) AS needs_baseline \gset
\if :needs_baseline
BEGIN;
SQL
    cat scripts/legacy-migrations.sql
    for i in "${!migration_names[@]}"; do
        name=${migration_names[i]}
        version=$((10#${name:0:3}))
        printf "INSERT INTO public.schema_migrations (filename, checksum) SELECT '%s', '%s' FROM legacy_migrations WHERE version = %d AND complete;\n" \
            "$name" "${migration_checksums[i]}" "$version"
    done
    printf 'COMMIT;\n\\endif\n'

    for i in "${!migration_names[@]}"; do
        name=${migration_names[i]}
        checksum=${migration_checksums[i]}
        cat <<SQL
SELECT EXISTS (SELECT 1 FROM public.schema_migrations WHERE filename = '$name') AS applied,
       NOT EXISTS (SELECT 1 FROM public.schema_migrations WHERE filename = '$name' AND checksum <> '$checksum') AS unchanged \\gset
\\if :unchanged
\\else
DO \$\$ BEGIN RAISE EXCEPTION 'Uygulanmış migration dosyası değişmiş: $name'; END \$\$;
\\endif
\\if :applied
\\else
\\echo Uygulanıyor: $name
BEGIN;
SQL
        # Keep each migration and its tracking row in the same transaction.
        if (( migration_wrapped[i] )); then
            sed '1d;$d' "backend/migrations/$name"
        else
            cat "backend/migrations/$name"
        fi
        printf "\nINSERT INTO public.schema_migrations (filename, checksum) VALUES ('%s', '%s');\nCOMMIT;\n" "$name" "$checksum"
        printf '%s\n' '\endif'
    done
}
migration_sql | docker compose exec -T db psql -Xq -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"
