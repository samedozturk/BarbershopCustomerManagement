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
from dataclasses import dataclass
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
    ("Sakal Traşı", "200.00"),
    ("Saç + Sakal", "500.00"),
    ("Çocuk Kesimi", "250.00"),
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


def cleanup_demo_data(delete_accounts=True) -> dict:
    emails_literal = ", ".join(sql_quote(email) for email in DEMO_EMAILS)
    linked_other = run_sql(f"""
        SELECT COALESCE(string_agg(DISTINCT b.name, ', '), '')
        FROM users u
        JOIN business_memberships m ON m.user_id = u.id
        JOIN businesses b ON b.id = m.business_id
        WHERE u.email IN ({emails_literal})
          AND b.name <> {sql_quote(DEMO_BUSINESS)};
    """)
    if linked_other:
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
    if delete_accounts:
        statements.append(f"DELETE FROM users WHERE email IN ({emails_literal});")
    statements.append("COMMIT;")
    run_sql("\n".join(statements))
    return {"businesses": len(business_ids), "users": len(DEMO_EMAILS) if delete_accounts else 0}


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
    tokens = {OWNER_EMAIL: owner_token}
    for email, password, _ in EMPLOYEES:
        employee_token = register_or_login(base_url, email, password)
        tokens[email] = employee_token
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
    return tokens, memberships


def create_services(base_url: str, owner_token: str, business_id: int):
    for name, price in SERVICES:
        api_request(
            base_url, "POST", f"/api/businesses/{business_id}/services",
            token=owner_token, body={"name": name, "current_price": float(price)},
        )
    _, services = api_request(base_url, "GET", f"/api/businesses/{business_id}/services", token=owner_token)
    return {item["name"]: item for item in services}


def create_customers(base_url: str, owner_token: str, business_id: int, tokens: dict, memberships: dict):
    customers = []
    employee_emails = [email for email, _, _ in EMPLOYEES]
    for index, (name, profile) in enumerate(zip(CUSTOMER_NAMES, PROFILES, strict=True)):
        creator = owner_token if profile != "insufficient" else tokens[employee_emails[index % 2]]
        phone = f"555000{index + 1:04d}" if index < 10 else f"555{index + 1:07d}"
        _, customer = api_request(
            base_url, "POST", f"/api/businesses/{business_id}/customers",
            token=creator, body={"name": name, "phone": phone},
        )
        customers.append({
            "id": int(customer["customer_id"]),
            "name": name,
            "profile": profile,
            "index": index,
        })
    return customers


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
        "regular": ((4, 25), (12, 18)),
        "at_risk": ((42, 52), (9, 13)),
        "lost": ((65, 95), (14, 20)),
    }
    last_range, interval_range = settings[profile]
    last_offset = rng.randint(*last_range)
    day = today - timedelta(days=last_offset)
    dates = []
    while day >= start_day:
        if day.weekday() != 6:
            dates.append(day)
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

    def append_visit(customer, visit_index, visited_at):
        count = 2 if rng.random() < 0.38 else 1
        chosen = rng.choices(service_ids, weights=service_weights, k=count)
        chosen = list(dict.fromkeys(chosen))
        membership_id = staff_ids[(customer["index"] + visit_index) % len(staff_ids)]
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
    active_customers = [customer for customer in customers if customer["profile"] != "insufficient"]
    for offset, customer in enumerate(active_customers[:4]):
        visited_at = (now - timedelta(hours=4 - offset)).replace(second=0, microsecond=0)
        if visited_at.date() == today and visited_at.hour >= 9:
            append_visit(customer, len(rows), visited_at)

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


def create_face_embeddings(business_id: int, customers: list, memberships: dict):
    vectors = ["[1,0,0,0]", "[0,1,0,0]", "[0,0,1,0]"]
    chosen = [customer for customer in customers if customer["profile"] != "insufficient"][:3]
    statements = ["BEGIN;"]
    for customer, vector in zip(chosen, vectors, strict=True):
        statements.append(f"""
            INSERT INTO face_embeddings (business_id, customer_id, embedding, model_version, consented_at)
            VALUES ({business_id}, {customer['id']}, {sql_quote(vector)}::vector, 'demo-face-v1', now());
        """)
    statements.append("COMMIT;")
    run_sql("\n".join(statements))
    return chosen


def create_pending_sessions(base_url: str, owner_token: str, business_id: int, customers: list):
    suggestable = [customer for customer in customers if customer["profile"] in ("frequent", "regular")]
    sessions = []
    now = datetime.now(ISTANBUL)
    for (email, _, camera_key), customer in zip(EMPLOYEES, suggestable[:2], strict=True):
        ended = now - timedelta(minutes=5)
        started = ended - timedelta(minutes=35)
        _, result = api_request(
            base_url, "POST", f"/api/businesses/{business_id}/ai/service-sessions",
            token=owner_token,
            body={
                "camera_key": camera_key,
                "started_at": started.isoformat(timespec="seconds"),
                "ended_at": ended.isoformat(timespec="seconds"),
                "suggested_customer_id": customer["id"],
            },
        )
        sessions.append({"session_id": result["session_id"], "employee": email, "customer": customer["name"]})
    return sessions


def run_analytics(business_id: int, history_from: date):
    python = ROOT / "analytics" / "output" / ".venv" / "bin" / "python"
    if not python.exists():
        raise RuntimeError("Analytics sanal ortamı bulunamadı: analytics/output/.venv")
    env = dict(os.environ, OMP_NUM_THREADS="2")

    def run(args):
        result = subprocess.run(args, cwd=ROOT, env=env, capture_output=True, text=True)
        if result.returncode != 0:
            raise RuntimeError(result.stderr.strip() or result.stdout.strip() or "Analytics komutu başarısız oldu.")
        return result.stdout.strip()

    publish_output = run([
        str(python), "analytics/publish_predictions.py",
        "--business-id", str(business_id),
        "--history-from", history_from.isoformat(),
    ])
    week_output = run([
        str(python), "analytics/weekly_forecasts.py",
        "--business-id", str(business_id), "--week-start", "auto",
        "generate", "--history-from", history_from.isoformat(),
    ])

    today = datetime.now(ISTANBUL).date()
    last_monday = today - timedelta(days=today.weekday() + 7)
    run_sql(f"""
        INSERT INTO weekly_forecasts (
            business_id, week_start, visit_low, visit_high,
            revenue_low_cents, revenue_high_cents, created_at
        )
        VALUES (
            {business_id}, DATE {sql_quote(last_monday.isoformat())}, 0, 0, 0, 0,
            (DATE {sql_quote(last_monday.isoformat())}::timestamp AT TIME ZONE 'Europe/Istanbul') - interval '1 day'
        )
        ON CONFLICT (business_id, week_start) DO NOTHING;
    """)
    alert_output = run([
        str(python), "analytics/weekly_forecasts.py",
        "--business-id", str(business_id), "--week-start", last_monday.isoformat(),
        "finalize",
    ])
    return {
        "predictions": publish_output,
        "weekly_forecast": week_output,
        "alert_finalize": alert_output,
    }


def seed(api_url: str):
    status, health = api_request(api_url, "GET", "/api/health")
    if status != 200 or health.get("status") != "ok" or health.get("database") != "ok":
        raise RuntimeError("API sağlık kontrolü başarısız.")

    cleanup = cleanup_demo_data(delete_accounts=False)
    print(f"Eski demo işletme verileri temizlendi: {cleanup['businesses']} işletme")

    owner_token = register_or_login(api_url, OWNER_EMAIL, OWNER_PASSWORD)
    business_id = create_business(api_url, owner_token)
    tokens, memberships = create_staff(api_url, owner_token, business_id)
    services = create_services(api_url, owner_token, business_id)
    customers = create_customers(api_url, owner_token, business_id, tokens, memberships)
    assign_chairs(business_id, memberships)

    today = datetime.now(ISTANBUL).date()
    history_from = today - timedelta(days=200)
    visit_sql, visit_count = create_visits_sql(business_id, customers, memberships, services, history_from, today)
    run_sql(visit_sql)

    face_customers = create_face_embeddings(business_id, customers, memberships)
    sessions = create_pending_sessions(api_url, owner_token, business_id, customers)
    analytics = run_analytics(business_id, history_from)

    print("Demo veri oluşturuldu.")
    print(f"İşletme: {DEMO_BUSINESS} (ID: {business_id})")
    print(f"Patron: {OWNER_EMAIL} / {OWNER_PASSWORD}")
    for index, (email, password, camera) in enumerate(EMPLOYEES, 1):
        print(f"Çalışan {index}: {email} / {password} (kamera: {camera})")
    print(f"Müşteri: {len(customers)}, ziyaret: {visit_count}, hizmet: {len(services)}")
    print(f"Bekleyen AI oturumu: {len(sessions)}")
    print(f"Haftalık tahmin: {analytics['weekly_forecast']}")
    print(f"Haftalık uyarı finalize: {analytics['alert_finalize']}")
    print(f"Tahmin yayını: {analytics['predictions']}")
    if face_customers:
        print("Yüz eşleştirme testi: model_version=demo-face-v1, embedding=[1,0,0,0] -> " + face_customers[0]["name"])


def main():
    parser = argparse.ArgumentParser(description="Demo berber verisini oluşturur veya temizler.")
    parser.add_argument("--clean", action="store_true", help="Yalnızca demo verilerini ve demo hesaplarını temizle")
    parser.add_argument("--api-url", default=os.getenv("API_URL", "http://127.0.0.1:8080").rstrip("/"))
    args = parser.parse_args()
    try:
        if args.clean:
            result = cleanup_demo_data()
            print(f"Demo verileri temizlendi: {result['businesses']} işletme, {result['users']} hesap.")
            return
        seed(args.api_url)
    except (ApiError, RuntimeError, subprocess.SubprocessError) as error:
        print(f"Hata: {error}", file=sys.stderr)
        sys.exit(1)


if __name__ == "__main__":
    main()
