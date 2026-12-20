"""Local Unix HTTP client and durable, business-scoped session outbox."""
from contextlib import closing
import http.client
import json
import os
from pathlib import Path
import socket
import sqlite3
from time import time
from threading import Lock


class UnixHTTP(http.client.HTTPConnection):
    def __init__(self, path):
        super().__init__("localhost", timeout=3)
        self.path = path

    def connect(self):
        with closing(socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)) as candidate:
            candidate.settimeout(self.timeout)
            candidate.connect(os.fspath(self.path))
            self.sock = candidate.dup()
            self.sock.settimeout(self.timeout)


class APIError(Exception):
    def __init__(self, status):
        super().__init__(f"HTTP {status}")
        self.status = status


class Client:
    def __init__(self, path):
        self.path = path

    def request(self, method, route, payload=None, *, business=None):
        try:
            with closing(UnixHTTP(self.path)) as connection:
                data = json.dumps(payload) if payload is not None else None
                headers = {"Content-Type": "application/json"}
                if business is not None:
                    headers["X-Vision-Business"] = str(business)
                connection.request(method, route, data, headers)
                response = connection.getresponse()
                if not 200 <= response.status < 300:
                    raise APIError(response.status)
                return json.load(response)
        except (OSError, http.client.HTTPException, ValueError) as exc:
            raise APIError(503) from exc


class Outbox:
    def __init__(self, path):
        self.samples = {}
        self.lock = Lock()
        self.path = Path(path)
        self.path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
        if self.path.parent.stat().st_mode & 0o777 != 0o700:
            raise ValueError("Outbox directory requires mode 0700")
        descriptor = os.open(self.path, os.O_CREAT | os.O_WRONLY | os.O_NOFOLLOW, 0o600)
        os.close(descriptor)
        os.chmod(self.path, 0o600)
        with closing(sqlite3.connect(self.path)) as db:
            db.execute("""CREATE TABLE IF NOT EXISTS outbox (
                business INTEGER, event TEXT, body TEXT, created REAL,
                next REAL, attempts INTEGER, PRIMARY KEY(business,event)
            )""")

    def add(self, business, body, samples=None):
        now = time()
        if samples:
            with self.lock:
                if len(self.samples) < 1024:
                    self.samples.setdefault((business, body["event_id"]), samples)
        with closing(sqlite3.connect(self.path)) as db, db:
            db.execute("INSERT OR IGNORE INTO outbox VALUES(?,?,?,?,?,0)", (
                business, body["event_id"], json.dumps(body), now, now,
            ))

    def pending_count(self):
        with closing(sqlite3.connect(self.path)) as db:
            return db.execute("SELECT count(*) FROM outbox").fetchone()[0]

    def deliver(self, client, panel=None):
        now = time()
        with self.lock:
            for key, (expires, _) in tuple(self.samples.items()):
                if expires <= now:
                    del self.samples[key]
        with closing(sqlite3.connect(self.path)) as db, db:
            expired = db.execute("DELETE FROM outbox WHERE created < ?", (now - 86400,)).rowcount
        with closing(sqlite3.connect(self.path)) as db:
            row = db.execute("""SELECT business,event,body,attempts FROM outbox
                WHERE next<=? ORDER BY next LIMIT 1""", (now,)).fetchone()
        if row is None:
            return expired, None
        business, event, body, attempts = row
        error = None
        payload = json.loads(body)
        sample_status = "Yüz örneği yok"
        try:
            result = client.request("POST", "/v1/sessions", payload, business=business)
            with self.lock:
                samples = self.samples.get((business, event))
            if samples:
                _, data = samples
                try:
                    reply = client.request("POST", f"/v1/sessions/{result['session_id']}/samples", data, business=business)
                    sample_status = "Yüz örnekleri gönderildi" if reply and reply.get("accepted") else "Yüz örnekleri alınamadı"
                except APIError as exc:
                    sample_status = f"Yüz örnekleri gönderilemedi · HTTP {exc.status}"
                    if exc.status == 429 or exc.status >= 500:
                        raise
                with self.lock:
                    self.samples.pop((business, event), None)
        except APIError as exc:
            error = exc.status
        with closing(sqlite3.connect(self.path)) as db, db:
            if error == 429 or (error is not None and error >= 500):
                delay = min(2 ** min(attempts, 5), 30)
                db.execute("UPDATE outbox SET next=?,attempts=? WHERE business=? AND event=?",
                           (time() + delay, attempts + 1, business, event))
            else:
                db.execute("DELETE FROM outbox WHERE business=? AND event=?", (business, event))
        if panel:
            message = (f"Go API hatası · HTTP {error}" if error else
                       f"Oturum #{result['session_id']} · {sample_status}")
            panel.event((business, payload["assignment_id"]), message)
        return expired, error
