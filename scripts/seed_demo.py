#!/usr/bin/env python3
"""Create or clean an isolated, deterministic demo business in the local database.

Default run removes only demo-owned data and recreates a complete test business.
--clean removes only the demo business, its users and all related data.
"""

import argparse
import json
import os
import random
import subprocess
import sys
import time as clock
from uuid import uuid4
from datetime import date, datetime, time, timedelta
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen
from zoneinfo import ZoneInfo

ROOT = Path(__file__).resolve().parent.parent
ISTANBUL = ZoneInfo("Europe/Istanbul")
DEMO_BUSINESS = "Demo Berber (Test)"
OWNER_EMAIL = "demo-sahip@berber.test"
OWNER_PASSWORD = "DemoSahip2026!"
EMPLOYEES = [
    ("demo-calisan1@berber.test", "DemoCalisan12026!", "demo-kamera-1"),
    ("demo-calisan2@berber.test", "DemoCalisan22026!", "demo-kamera-2"),
]
OWNER_CAMERA = "demo-kamera-patron"
DEMO_EMAILS = [OWNER_EMAIL, *(email for email, _, _ in EMPLOYEES)]

SERVICES = [
    ("Saç Kesimi", "350.00"),
    ("Sakal Tıraşı", "200.00"),
    ("Saç + Sakal", "500.00"),
    ("Çocuk Kesimi", "250.00"),
    ("Saç Bakımı", "150.00"),
]

CUSTOMER_NAMES = [
    "Ahmet Yılmaz", "Mehmet Demir", "Mustafa Kaya", "Ali Çelik",
    "Hüseyin Şahin", "İbrahim Yıldız", "Osman Öztürk", "Murat Aydın",
    "Ömer Arslan", "Emre Doğan", "Yusuf Kılıç", "Kemal Aslan",
    "Fatih Koç", "Serkan Kurt", "Burak Özdemir", "Hakan Çetin",
    "Süleyman Kara", "Ramazan Polat", "Onur Erdoğan", "Tolga Güneş",
    "Deniz Ak", "Cemal Yalçın", "Barış Tunç", "Levent Bulut",
]
PROFILES = ["frequent"] * 6 + ["regular"] * 6 + ["at_risk"] * 4 + ["lost"] * 4 + ["insufficient"] * 4

PSQL_COMMAND = [
    "docker", "compose", "exec", "-T", "db", "sh", "-c",
    'exec psql -Xq -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -At -F "|"',
]


class ApiError(RuntimeError):
    def __init__(self, method: str, path: str, status: int, body: str):
        super().__init__(f"{method} {path} -> HTTP {status}: {body}")
        self.status = status
        self.body = body


def sql_quote(value: str) -> str:
    return "'" + value.replace("'", "''") + "'"


def run_sql(sql: str) -> str:
    result = subprocess.run(
        PSQL_COMMAND, cwd=ROOT, input=sql, capture_output=True, text=True,
    )
    if result.returncode != 0:
        raise RuntimeError(result.stderr.strip() or "PostgreSQL komutu başarısız oldu.")
    return result.stdout.strip()


def api_request(base_url: str, method: str, path: str, *, token=None, body=None, allow=()):
    headers = {"Accept": "application/json"}
    data = None
    if body is not None:
        data = json.dumps(body).encode("utf-8")
        headers["Content-Type"] = "application/json"
    if token:
        headers["Authorization"] = "Bearer " + token
    for attempt in range(3):
        request = Request(base_url + path, data=data, headers=headers, method=method)
        try:
            with urlopen(request, timeout=30) as response:
                status = response.status
                raw = response.read().decode("utf-8")
            break
        except HTTPError as error:
            status = error.code
            raw = error.read().decode("utf-8")
            if status == 429 and attempt < 2:
                try:
                    wait = int(error.headers.get("Retry-After", "5"))
                except ValueError:
                    wait = 5
                wait = max(1, min(wait, 65))
                print(f"API hız sınırı; {wait} saniye bekleniyor...", file=sys.stderr, flush=True)
                clock.sleep(wait)
                continue
            if status in allow:
                return status, None
            raise ApiError(method, path, status, raw) from None
        except URLError as error:
            raise RuntimeError(f"API'ye erişilemedi ({base_url}): {error.reason}") from None
    if status in allow:
        return status, None
    if status >= 400:
        raise ApiError(method, path, status, raw)
    return status, json.loads(raw) if raw else None


def cleanup_demo_data(delete_accounts=True, *, keep=None, only=None) -> dict:
    emails_literal = ", ".join(sql_quote(email) for email in DEMO_EMAILS)
    linked_other = run_sql(f"""
        SELECT COALESCE(string_agg(DISTINCT b.name, ', '), '')
        FROM users u
        JOIN business_memberships m ON m.user_id = u.id
        JOIN businesses b ON b.id = m.business_id
        WHERE u.email IN ({emails_literal})
          AND b.name <> {sql_quote(DEMO_BUSINESS)};
    """)
    if linked_other and only is None:
        raise RuntimeError(
            "Demo hesapları başka işletmelere bağlı olduğu için silme durduruldu: " + linked_other
        )

    business_ids_raw = run_sql(f"""
        SELECT COALESCE(string_agg(DISTINCT b.id::text, ','), '')
        FROM businesses b
        JOIN business_memberships m ON m.business_id = b.id AND m.role = 'owner'
        JOIN users u ON u.id = m.user_id
        WHERE b.name = {sql_quote(DEMO_BUSINESS)} AND u.email = {sql_quote(OWNER_EMAIL)};
    """)
    business_ids = [int(value) for value in business_ids_raw.split(",") if value]
    if keep is not None and keep not in business_ids:
        raise RuntimeError("Yeni demo işletmesi doğrulanamadı.")
    business_ids = [key for key in business_ids if key != keep and (only is None or key == only)]
    business_array = "ARRAY[" + ", ".join(str(value) for value in business_ids) + "]::bigint[]" if business_ids else "ARRAY[]::bigint[]"

    statements = ["BEGIN;"]
    if business_ids:
        statements.extend([
            f"DELETE FROM business_invitations WHERE business_id = ANY({business_array});",
            f"DELETE FROM join_requests WHERE business_id = ANY({business_array});",
            f"DELETE FROM service_sessions WHERE business_id = ANY({business_array});",
            f"DELETE FROM visits WHERE business_id = ANY({business_array});",
            f"DELETE FROM customers WHERE business_id = ANY({business_array});",
            f"DELETE FROM services WHERE business_id = ANY({business_array});",
            f"DELETE FROM businesses WHERE id = ANY({business_array});",
        ])
    demo_user_count = 0
    if delete_accounts:
        raw_count = run_sql(f"SELECT count(*) FROM users WHERE email IN ({emails_literal});")
        demo_user_count = int(raw_count or 0)
        statements.append(f"DELETE FROM users WHERE email IN ({emails_literal});")
    statements.append("COMMIT;")
    run_sql("\n".join(statements))
    return {"businesses": len(business_ids), "users": demo_user_count}


def register_or_login(base_url: str, email: str, password: str) -> str:
    status, payload = api_request(
        base_url, "POST", "/api/auth/login",
        body={"email": email, "password": password}, allow=(401,),
    )
    if status == 401:
        _, payload = api_request(
            base_url, "POST", "/api/auth/register",
            body={"email": email, "password": password},
        )
    return payload["token"]


def create_business(base_url: str, owner_token: str) -> int:
    _, payload = api_request(
        base_url, "POST", "/api/businesses",
        token=owner_token, body={"name": DEMO_BUSINESS},
    )
    return int(payload["business_id"])


def create_staff(base_url: str, owner_token: str, business_id: int):
    for email, password, _ in EMPLOYEES:
        employee_token = register_or_login(base_url, email, password)
        _, invitation = api_request(
            base_url, "POST", f"/api/businesses/{business_id}/invitations",
            token=owner_token,
        )
        api_request(
            base_url, "POST", "/api/invitations/accept",
            token=employee_token, body={"token": invitation["token"]},
        )
    rows = run_sql(f"""
        SELECT u.email, m.id, m.role
        FROM business_memberships m JOIN users u ON u.id = m.user_id
        WHERE m.business_id = {business_id} AND m.removed_at IS NULL
        ORDER BY u.email;
    """)
    memberships = {}
    for line in rows.splitlines():
        email, membership_id, role = line.split("|")
        memberships[email] = {"id": int(membership_id), "role": role}
    return memberships


def create_services(base_url: str, owner_token: str, business_id: int):
    for name, price in SERVICES:
        api_request(
            base_url, "POST", f"/api/businesses/{business_id}/services",
            token=owner_token, body={"name": name, "current_price": float(price)},
        )
    _, services = api_request(base_url, "GET", f"/api/businesses/{business_id}/services", token=owner_token)
    return {item["name"]: item for item in services}


def create_customers(business_id, memberships):
    # Bulk import avoids hundreds of API calls, keeping the presentation login responsive.
    rows = []
    profiles = {}
    for group, surname in enumerate(("", "Eren", "Toprak")):
        for original, profile in zip(CUSTOMER_NAMES, PROFILES, strict=True):
            name = original if not group else original.split()[0] + " " + surname
            number = len(rows) + 1
            creator = memberships[DEMO_EMAILS[number % 3]]["id"]
            phone = f"555{number:07d}"
            profiles[name] = profile
            rows.append(f"({business_id},{creator},{sql_quote(name)},'{phone}',false)")
    for index in range(6):
        name = f"Misafir #{index + 1}"
        profiles[name] = "regular" if index < 4 else "insufficient"
        rows.append(f"({business_id},{memberships[OWNER_EMAIL]['id']},{sql_quote(name)},NULL,true)")
    records = run_sql(f"""
        INSERT INTO customers (business_id, created_by_membership_id, name, phone, is_guest)
        VALUES {','.join(rows)} RETURNING id, name;
    """)
    ids = {name: int(key) for key, name in (line.split("|") for line in records.splitlines())}
    return [dict(id=ids[name], name=name, profile=profile, index=i)
            for i, (name, profile) in enumerate(profiles.items())]


def assign_chairs(business_id: int, memberships: dict):
    membership_by_email = {email: memberships[email]["id"] for email in memberships}
    values = [
        (business_id, membership_by_email[OWNER_EMAIL], OWNER_CAMERA),
        *((business_id, membership_by_email[email], camera) for email, _, camera in EMPLOYEES),
    ]
    rows = ", ".join(
        f"({biz}, {membership}, {sql_quote(camera)})" for biz, membership, camera in values
    )
    run_sql(f"INSERT INTO service_chairs (business_id, membership_id, camera_key) VALUES {rows};")


def customer_dates(profile: str, index: int, today: date, start_day: date, rng: random.Random) -> list[date]:
    if profile == "insufficient":
        return [] if index % 2 == 0 else [today - timedelta(days=rng.randint(3, 18))]

    settings = {
        "frequent": ((1, 10), (5, 8)),
        "regular": ((4, 22), (23, 31)),
        "at_risk": ((42, 52), (9, 13)),
        "lost": ((65, 95), (14, 20)),
    }
    last_range, interval_range = settings[profile]
    last_offset = rng.randint(*last_range)
    day = today - timedelta(days=last_offset)
    dates = []
    while day >= start_day:
        dates.append(day - timedelta(days=int(day.weekday() == 6 and day > start_day)))
        day -= timedelta(days=rng.randint(*interval_range))
    return sorted(set(dates))


def create_visits_sql(business_id: int, customers: list, memberships: dict, services: dict, start_day: date, today: date):
    rng = random.Random(20261216)
    service_ids = [services[name]["service_id"] for name, _ in SERVICES]
    service_weights = [0.42, 0.22, 0.24, 0.12]
    staff_ids = [
        memberships[OWNER_EMAIL]["id"],
        memberships[EMPLOYEES[0][0]]["id"],
        memberships[EMPLOYEES[1][0]]["id"],
    ]
    rows = []
    occupied = set()

    def append_visit(customer, visit_index, visited_at):
        chosen = rng.choices(service_ids[:4], weights=service_weights, k=1)
        if chosen[0] in (service_ids[0], service_ids[2]) and rng.random() < 0.32:
            chosen.append(service_ids[4])
        membership_id = staff_ids[(customer["index"] + visit_index) % len(staff_ids)]
        if visited_at.date() < today:
            slots = [datetime.combine(visited_at.date(), time(hour, minute), tzinfo=ISTANBUL)
                     for hour in range(9, 21) for minute in (0, 30)]
            available = [slot for slot in slots if (membership_id, slot) not in occupied]
            visited_at = min(available, key=lambda slot: abs(slot - visited_at))
            occupied.add((membership_id, visited_at))
        service_array = "ARRAY[" + ", ".join(str(value) for value in chosen) + "]::bigint[]"
        rows.append(
            f"({customer['id']}, {membership_id}, {sql_quote(visited_at.isoformat(timespec='seconds'))}, {service_array})"
        )

    for customer in customers:
        dates = customer_dates(customer["profile"], customer["index"], today, start_day, rng)
        for visit_index, day in enumerate(dates):
            if day.weekday() == 5:
                hour = rng.choice([10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20])
            else:
                hour = rng.choice([10, 11, 12, 13, 14, 15, 16, 17, 18, 19])
            minute = rng.choice([0, 15, 30, 45])
            visited_at = datetime.combine(day, time(hour, minute), tzinfo=ISTANBUL)
            append_visit(customer, visit_index, visited_at)

    now = datetime.now(ISTANBUL)
    # Keep today's dashboard populated, including early morning rehearsals.
    opening = now.replace(hour=9 if now.hour >= 10 else 0, minute=0, second=0, microsecond=0)
    for offset, customer in enumerate(customers[:6]):
        append_visit(customer, 0, opening + (now - opening) * ((offset + 1) / 7))

    insert_rows = ",\n".join(rows)
    return f"""
BEGIN;
CREATE TEMP TABLE seed_demo_visits (
    customer_id BIGINT NOT NULL,
    membership_id BIGINT NOT NULL,
    visited_at TIMESTAMPTZ NOT NULL,
    service_ids BIGINT[] NOT NULL
) ON COMMIT DROP;
INSERT INTO seed_demo_visits VALUES
{insert_rows};
DO $$
DECLARE
    r RECORD;
    visit_id BIGINT;
    service_id BIGINT;
BEGIN
    FOR r IN SELECT * FROM seed_demo_visits ORDER BY visited_at, customer_id LOOP
        INSERT INTO visits (business_id, customer_id, employee_membership_id, visited_at)
        VALUES ({business_id}, r.customer_id, r.membership_id, r.visited_at)
        RETURNING id INTO visit_id;
        FOREACH service_id IN ARRAY r.service_ids LOOP
            INSERT INTO visit_services (business_id, visit_id, service_id, price)
            SELECT {business_id}, visit_id, s.id, s.current_price
            FROM services s
            WHERE s.business_id = {business_id} AND s.id = service_id;
        END LOOP;
    END LOOP;
END $$;
COMMIT;
""", len(rows)


def create_pending_sessions(business_id, customers, memberships):
    # Simulate the worker's final decisions without registering any biometric templates.
    owner = memberships[OWNER_EMAIL]["id"]
    scenarios = [
        (owner, "strong", 0), (owner, "ambiguous", 1), (owner, "no_match", 2),
        (memberships[EMPLOYEES[0][0]]["id"], "strong", 3),
        (memberships[EMPLOYEES[1][0]]["id"], "insufficient_samples", 4),
    ]
    statements = ["BEGIN;"]
    for index, (member, reason, customer) in enumerate(scenarios):
        suggestion = customers[customer]["id"] if reason == "strong" else "NULL"
        event = uuid4()
        minutes = 10 + 45 * (index % 3)
        statements.append(f"""
            INSERT INTO service_sessions
                (business_id, assigned_membership_id, started_at, ended_at, suggested_customer_id,
                 event_id, source_assignment_id, event_hash, match_reason)
            SELECT business_id, membership_id, now() - interval '{minutes + 35} minutes',
                   now() - interval '{minutes} minutes', {suggestion},
                   '{event}', assignment_id, 'demo-{event}', '{reason}'
            FROM service_chairs WHERE business_id={business_id} AND membership_id={member};
        """)
        if reason == "ambiguous":
            statements.append(f"""
                INSERT INTO service_session_candidates (business_id, session_id, customer_id, rank)
                SELECT business_id, id, candidate, position FROM service_sessions
                CROSS JOIN (VALUES ({customers[1]["id"]}, 1), ({customers[2]["id"]}, 2)) v(candidate, position)
                WHERE business_id={business_id} AND event_id='{event}';
            """)
    statements.append(f"""
        INSERT INTO customer_notes (business_id, customer_id, membership_id, note)
        VALUES ({business_id}, {customers[0]["id"]}, {owner}, 'Yanlar kısa, üstler makasla. Mat şekillendirici tercih ediyor.');
        COMMIT;
    """)
    run_sql("\n".join(statements))


def prepare_analytics():
    venv = ROOT / "analytics/output/.venv"
    python = venv / "bin/python"
    for candidate in (python, Path(sys.executable)):
        if candidate.exists() and subprocess.run(
            [str(candidate), "-c", "import sklearn; assert sklearn.__version__ == '1.8.0'"],
            capture_output=True,
        ).returncode == 0:
            return candidate
    print("Tahmin bağımlılıkları kuruluyor...", flush=True)
    if not python.exists():
        subprocess.run([sys.executable, "-m", "venv", str(venv)], check=True)
    subprocess.run([str(python), "-m", "pip", "install", "-q", "-r",
                    str(ROOT / "analytics/requirements.txt")], check=True)
    return python


def run_analytics(business_id, history_from, today, memberships, python):
    env = dict(os.environ, OMP_NUM_THREADS="2", OPENBLAS_NUM_THREADS="1")

    def run(*args):
        result = subprocess.run([str(python), *args], cwd=ROOT / "analytics", env=env,
                                capture_output=True, text=True, timeout=900)
        if result.returncode:
            raise RuntimeError(result.stderr.strip() or "Tahmin üretilemedi.")
        if result.stderr:
            print(result.stderr.strip(), file=sys.stderr)
        return result.stdout

    params = ["--business-id", str(business_id)]
    history = ["--history-from", history_from.isoformat()]
    run("hybrid_models.py")
    run("publish_predictions.py", *params, *history)
    run("weekly_forecasts.py", *params, "--week-start", "auto", "generate", *history)
    employees = [m["id"] for m in memberships.values() if m["role"] == "employee"]
    replay_sql = run("demo_history.py", str(business_id), history_from.isoformat(),
                     today.isoformat(), *map(str, employees))
    run_sql(replay_sql)
    monday = today - timedelta(days=today.weekday())
    for weeks in range(1, 5):
        target = monday - timedelta(weeks=weeks)
        run("weekly_forecasts.py", *params, "--week-start", target.isoformat(), "finalize")


def verify_demo(api_url, business_id, owner_token, today):
    prefix = f"/api/businesses/{business_id}"
    _, pending = api_request(api_url, "GET", prefix + "/service-sessions", token=owner_token)
    cases = {item["match_reason"]: item for item in pending}
    if not (cases.get("strong", {}).get("quick_services") and
            len(cases.get("ambiguous", {}).get("candidates", [])) == 2 and "no_match" in cases):
        raise RuntimeError("Bekleyen oturum senaryoları doğrulanamadı.")
    _, activity = api_request(api_url, "GET", prefix + "/forecasts/activity?history_days=30", token=owner_token)
    if len(activity["series"]) != 31 or not all(day["forecast"] for day in activity["series"]):
        raise RuntimeError("Grafik için eksik tahmin var.")
    for days in (1, 30):
        api_request(api_url, "GET", prefix + f"/forecasts/business?start_date={today}&days={days}",
                    token=owner_token)
    ready = run_sql(f"""
        SELECT (SELECT count(*) FROM daily_activity_forecasts WHERE business_id={business_id}
                AND membership_id IS NULL AND visit_count IS NOT NULL) >= 32
           AND (SELECT count(*) FROM weekly_forecasts WHERE business_id={business_id}
                AND finalized_at IS NOT NULL) = 4
           AND EXISTS (SELECT 1 FROM customer_return_forecasts WHERE business_id={business_id}
                AND result->>'probabilities' IS NOT NULL);
    """)
    if ready != "t":
        raise RuntimeError("Tahmin ve rapor doğrulaması başarısız.")


def seed(api_url: str):
    status, health = api_request(api_url, "GET", "/api/health")
    if status != 200 or health.get("status") != "ok" or health.get("database") != "ok":
        raise RuntimeError("API sağlık kontrolü başarısız.")
    python = prepare_analytics()
    owner_token = register_or_login(api_url, OWNER_EMAIL, OWNER_PASSWORD)
    business_id = create_business(api_url, owner_token)
    try:
        memberships = create_staff(api_url, owner_token, business_id)
        services = create_services(api_url, owner_token, business_id)
        customers = create_customers(business_id, memberships)
        assign_chairs(business_id, memberships)
        today = datetime.now(ISTANBUL).date()
        history_from = today - timedelta(days=180)
        visit_sql, visit_count = create_visits_sql(business_id, customers, memberships, services, history_from, today)
        run_sql(visit_sql)
        create_pending_sessions(business_id, customers, memberships)
        print("Tahminler ve haftalık raporlar hazırlanıyor. İlk eğitim biraz sürebilir.", flush=True)
        run_analytics(business_id, history_from, today, memberships, python)
        verify_demo(api_url, business_id, owner_token, today)
        cleanup_demo_data(delete_accounts=False, keep=business_id)
    except (Exception, KeyboardInterrupt):
        cleanup_demo_data(delete_accounts=False, only=business_id)
        raise

    print(f"{DEMO_BUSINESS} hazır · {len(customers)} müşteri · {visit_count} ziyaret")
    print("Patron hesabında 3 bekleyen oturum, 30 günlük grafik ve 4 kapanmış hafta hazır.")
    print(f"Patron: {OWNER_EMAIL} / {OWNER_PASSWORD}")
    for index, (email, password, _) in enumerate(EMPLOYEES, 1):
        print(f"Çalışan {index}: {email} / {password}")


def main():
    parser = argparse.ArgumentParser(description="Demo berber verisini oluşturur veya temizler.")
    parser.add_argument("--clean", action="store_true", help="Yalnızca demo verilerini ve demo hesaplarını temizle")
    parser.add_argument("--api-url", default=os.getenv("API_URL", "http://127.0.0.1:8080").rstrip("/"))
    args = parser.parse_args()
    try:
        if args.clean:
            result = cleanup_demo_data()
            print("Demo verileri temizlendi." if result["businesses"] or result["users"] else "Temizlenecek demo verisi yok.")
            return
        seed(args.api_url)
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as error:
        print(f"Hata: {error}", file=sys.stderr)
        sys.exit(1)


if __name__ == "__main__":
    main()
