#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

password=$(openssl rand -hex 24)
container=$(docker run --detach --rm \
    --env "POSTGRES_PASSWORD=$password" \
    --publish 127.0.0.1::5432 pgvector/pgvector:pg17)
trap 'docker rm --force "$container" >/dev/null 2>&1 || true' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

ready=false
for ((attempt = 0; attempt < 60; attempt++)); do
    if docker exec "$container" pg_isready -h 127.0.0.1 -U postgres -d postgres >/dev/null 2>&1; then
        ready=true
        break
    fi
    sleep 1
done
if [[ $ready != true ]]; then
    echo "Geçici PostgreSQL 60 saniye içinde hazır olmadı." >&2
    docker logs "$container" >&2
    exit 1
fi

export LC_ALL=C
cat backend/migrations/*.sql | docker exec -i "$container" psql -Xq -v ON_ERROR_STOP=1 -U postgres -d postgres
binding=$(docker port "$container" 5432/tcp)
port=${binding##*:}

cd backend
BARBERSHOP_TEST_DATABASE_URL="postgres://postgres:$password@127.0.0.1:$port/postgres?sslmode=disable" \
    go test -count=1 -v ./...
