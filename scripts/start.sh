#!/usr/bin/env bash
set -Eeuo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."

fail() { printf '%s\n' "$*" >&2; exit 1; }

usage="Kullanım: $0 [start|--mobile|stop]"
case "${1:-start}" in start|--mobile|stop) ;; *) fail "$usage";; esac
[[ $# -le 1 ]] || fail "$usage"

umask 077
root=$PWD
runtime="$root/.run"
mkdir -p "$runtime"
exec 9>"$runtime/start.lock"
flock -n 9 || fail 'Başka bir başlatma veya durdurma işlemi sürüyor.'

process_stamp() {
    local stat
    local -a fields
    IFS= read -r stat 2>/dev/null < "/proc/$1/stat" || return 1
    read -ra fields <<< "${stat##*) }"
    [[ ${fields[0]:-Z} != Z && -n ${fields[19]:-} ]] || return 1
    printf '%s\n' "${fields[19]}"
}

stop_process() {
    local pid=$1 stamp=$2
    [[ $(process_stamp "$pid") == "$stamp" ]] || return 0
    kill -TERM "$pid" 2>/dev/null || true
    for ((i=0; i<100; i++)); do
        [[ $(process_stamp "$pid") == "$stamp" ]] || return 0
        sleep 0.1
    done
    return 1
}

stop_managed() {
    local pid stamp file="$runtime/$1.pid"
    if [[ -f "$file" ]]; then
        if read -r pid stamp < "$file" && [[ "$pid" =~ ^[1-9][0-9]*$ && "$stamp" =~ ^[0-9]+$ ]]; then
            stop_process "$pid" "$stamp" || return 1
        fi
        rm -f -- "$file"
    fi
}

stop_application() {
    local stopped=0
    stop_managed mobile-tunnel || stopped=1
    stop_managed vision || stopped=1
    stop_managed frontend || stopped=1
    stop_managed backend || stopped=1
    return "$stopped"
}

if [[ ${1:-start} == stop ]]; then
    stop_failed=0
    docker compose stop mobile-tunnel || stop_failed=1
    stop_application || stop_failed=1
    docker compose stop db || stop_failed=1
    (( stop_failed == 0 )) || fail 'Bazı proje servisleri durdurulamadı. Yukarıdaki hataları kontrol et.'
    printf 'Backend, frontend, kamera servisi, mobil HTTPS tüneli ve PostgreSQL durduruldu. Veritabanı verileri saklandı.\n'
    exit 0
fi

[[ -f .env ]] || fail 'Önce .env.example dosyasını .env olarak kopyalayıp değerleri ayarla.'
(
    source .env
    : "${JWT_SECRET:?JWT_SECRET .env içinde tanımlı olmalı}"
    [[ ${#JWT_SECRET} -ge 32 ]] || fail 'JWT_SECRET en az 32 karakter olmalı.'
    : "${DATABASE_URL:?DATABASE_URL .env içinde tanımlı olmalı}"
)

if [[ ! -x vision/.venv/bin/python || ! -s vision/models/yolox_tiny.onnx ||
      ! -s vision/models/yunet.onnx || ! -s vision/models/sface.onnx ]]; then
    ./scripts/setup-vision.sh >"$runtime/vision-setup.log" 2>&1 ||
        fail 'Kamera servisi kurulamadı. Ayrıntılar: .run/vision-setup.log'
fi

if [[ ! -x frontend/node_modules/.bin/vite ]]; then
    (cd frontend && npm ci --no-audit --no-fund >/dev/null)
fi
(cd backend && go build -o "$runtime/api.next" ./cmd/api)

# Adopt only the previous repository launchers; leave other listeners alone.
stop_legacy_listener() {
    local port=$1 service=$2 pid cwd exe stamp listeners
    listeners=$(ss -Hltnp "sport = :$port")
    [[ -n "$listeners" ]] || return 0
    while read -r pid; do
        [[ -n "$pid" ]] || continue
        stamp=$(process_stamp "$pid") || continue
        cwd=$(readlink -f "/proc/$pid/cwd") || continue
        exe=$(readlink "/proc/$pid/exe") || continue
        if [[ "$service" == backend && "$cwd" == "$root/backend" &&
              ( "$exe" == */go-build/*/api || "$exe" == "$runtime/api" ) ]]; then
            stop_process "$pid" "$stamp" || fail "Backend durdurulamadı ($port)."
        elif [[ "$service" == frontend && "$cwd" == "$root/frontend" && "${exe##*/}" == node ]] &&
             grep -zFxq -e "$root/frontend/node_modules/.bin/vite" -e "$root/frontend/node_modules/vite/bin/vite.js" "/proc/$pid/cmdline"; then
            stop_process "$pid" "$stamp" || fail "Frontend durdurulamadı ($port)."
        fi
    done < <(printf '%s\n' "$listeners" | grep -oE 'pid=[0-9]+' | cut -d= -f2 | sort -u)
    [[ -z $(ss -Hltn "sport = :$port") ]] || fail "$port portu başka bir süreç tarafından kullanılıyor."
}

docker compose stop mobile-tunnel >"$runtime/mobile-tunnel-stop.log" 2>&1 || fail 'Önceki mobil HTTPS tüneli durdurulamadı.'
stop_application || fail 'Önceki uygulama süreci durdurulamadı.'
stop_legacy_listener 8080 backend
stop_legacy_listener 5173 frontend

docker compose up -d --wait db >/dev/null 2>&1 ||
    fail 'PostgreSQL başlatılamadı. Ayrıntı: docker compose logs db'
if ! migration_output=$(./scripts/migrate.sh 2>&1); then
    printf '%s\n' "$migration_output" >&2
    fail 'Migration işlemi tamamlanamadı.'
fi
printf '%s\n' "$migration_output" > "$runtime/migrations.log"
mv -f -- "$runtime/api.next" "$runtime/api"

cleanup_on_error() {
    local exit_status=$?
    if (( exit_status != 0 )); then
        docker compose stop mobile-tunnel >/dev/null 2>&1 || true
        stop_managed mobile-tunnel || true
        stop_managed vision || true
        stop_managed frontend || true
        stop_managed backend || true
    fi
}
trap cleanup_on_error EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Direct executables keep each component under one PID. Close the launch lock in both children.
(
    set -a
    source .env
    set +a
    cd backend
    exec nohup "$runtime/api"
) </dev/null >/dev/null 2>&1 9>&- &
backend_pid=$!
printf '%s %s\n' "$backend_pid" "$(process_stamp "$backend_pid")" > "$runtime/backend.pid"
(cd frontend && exec nohup ./node_modules/.bin/vite --host 127.0.0.1 --port 5173 --strictPort) </dev/null >/dev/null 2>&1 9>&- &
frontend_pid=$!
printf '%s %s\n' "$frontend_pid" "$(process_stamp "$frontend_pid")" > "$runtime/frontend.pid"

wait_ready() {
    local name=$1 pid=$2 url=$3
    for ((i=0; i<30; i++)); do
        process_stamp "$pid" >/dev/null || fail "$name başlatılamadı ($url)."
        if curl --noproxy '*' -fsS --max-time 1 "$url" >/dev/null 2>&1; then
            process_stamp "$pid" >/dev/null || fail "$name başlatılamadı ($url)."
            return
        fi
        sleep 0.25
    done
    fail "$name yanıt vermedi ($url)."
}
wait_ready Backend "$backend_pid" http://127.0.0.1:8080/api/health
wait_ready Frontend "$frontend_pid" http://127.0.0.1:5173/
(
    source .env
    export VISION_SOCKET_PATH VISION_OUTBOX_PATH VISION_ROI_PATH
    export VISION_PANEL="${VISION_PANEL:-1}"
    exec nohup vision/.venv/bin/python -m vision
) </dev/null >"$runtime/vision.log" 2>&1 9>&- &
vision_pid=$!
printf '%s %s\n' "$vision_pid" "$(process_stamp "$vision_pid")" > "$runtime/vision.pid"
for ((i=0; i<80; i++)); do
    process_stamp "$vision_pid" >/dev/null || fail 'Kamera servisi başlatılamadı. .run/vision.log dosyasını kontrol et.'
    grep -q 'vision_ready' "$runtime/vision.log" && break
    sleep 0.1
done
grep -q 'vision_ready' "$runtime/vision.log" || fail 'Kamera servisi yanıt vermedi. .run/vision.log dosyasını kontrol et.'
camera_url=''
if grep -q 'vision_panel http' "$runtime/vision.log"; then
    camera_url=http://127.0.0.1:8765
    wait_ready "Kamera testi" "$vision_pid" "$camera_url/"
elif grep -q 'vision_panel_unavailable' "$runtime/vision.log"; then
    printf 'Kamera test paneli açılamadı. 8765 portunu kontrol et.\n' >&2
fi

start_mobile_tunnel() {
    local log="$runtime/mobile-tunnel.log" url='' deadline attempt reason
    if ! docker compose up -d --force-recreate --no-deps mobile-tunnel >"$runtime/mobile-tunnel-start.log" 2>&1; then
        printf 'Mobil HTTPS tüneli başlatılamadı. Ayrıntılar: .run/mobile-tunnel-start.log\n' >&2
        return 1
    fi

    deadline=$((SECONDS + 45))
    while (( SECONDS < deadline )); do
        docker compose logs --no-color mobile-tunnel >"$log" 2>&1
        # Cloudflared prints its generated URL on a boxed line. Its API URL can also appear in errors.
        url=$(sed -nE 's/^.*\|[[:space:]]+(https:\/\/[a-z0-9-]+[.]trycloudflare[.]com)[[:space:]]+\|[[:space:]]*$/\1/p' "$log")
        url=${url%%$'\n'*}
        [[ -n $(docker compose ps --status running -q mobile-tunnel) ]] || break
        if [[ -n "$url" ]] && grep -q 'INF Registered tunnel connection' "$log"; then
            for ((attempt=1; attempt<=3; attempt++)); do
                if curl -fsS --max-time 3 "$url/api/health" >/dev/null 2>"$runtime/mobile-tunnel-health.log"; then
                    printf '%s\n' "$url"
                    return 0
                fi
                (( attempt == 3 )) || sleep 1
            done
            if [[ -n $(docker compose ps --status running -q mobile-tunnel) ]]; then
                printf 'Mobil HTTPS bu bilgisayardan doğrulanamadı. Tünel açık, adresi telefondan dene. Ayrıntılar: .run/mobile-tunnel-health.log\n' >&2
                printf '%s\n' "$url"
                return 0
            fi
            break
        fi
        sleep 0.5
    done

    if [[ -z "$url" ]]; then
        reason='Cloudflare bir HTTPS adresi vermedi. Ayrıntılar: .run/mobile-tunnel.log'
    else
        reason='Cloudflare HTTPS adresi verdi ancak tünel bağlantısı hazır kalmadı. Ayrıntılar: .run/mobile-tunnel.log'
    fi
    if ! docker compose stop mobile-tunnel >"$runtime/mobile-tunnel-stop.log" 2>&1; then
        printf 'Mobil HTTPS tüneli durdurulamadı. ./scripts/start.sh stop komutunu çalıştır.\n' >&2
    fi
    printf '%s\n' "$reason" >&2
    return 1
}

mobile_failed=0
mobile_url=$(start_mobile_tunnel) || mobile_failed=1
[[ -z "$mobile_url" ]] || printf 'Mobil       %s\n' "$mobile_url"
printf 'Frontend    http://localhost:5173\nBackend     http://localhost:8080\nSwagger     http://localhost:8080/swagger/\n'
[[ -z "$camera_url" ]] || printf 'Kamera testi %s\n' "$camera_url"
if (( mobile_failed )); then
    trap - EXIT
    exit 1
fi
