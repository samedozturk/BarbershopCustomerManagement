"""Read-only diagnostics. Keep one preview in memory while a browser watches."""
from collections import deque
from datetime import datetime
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
from threading import Lock, Thread
from time import monotonic
from urllib.parse import parse_qs, urlsplit

import cv2

from .camera import TIMEOUT
from .session import ARM_SECONDS, END_SECONDS, START_SECONDS, Observation

STATUS = {"pending": "Bekleyen oturumlar · Onay bekliyor",
          "confirmed": "Onaylandı", "dismissed": "Reddedildi"}


def timers(machine, state, at):
    elapsed = at - machine.since if machine.since is not None else 0
    if not machine.armed:
        return "Boş koltuk bekleniyor", ARM_SECONDS, elapsed if state is Observation.EMPTY else 0
    if machine.event_id:
        if state is Observation.EMPTY:
            return "Oturumun bitmesine", END_SECONDS, elapsed
        return ("Ölçüm bekleniyor" if state is Observation.UNKNOWN else "Oturum aktif"), 0, 0
    if state is Observation.OCCUPIED:
        return "Oturumun başlamasına", START_SECONDS, elapsed
    return "Müşteri bekleniyor", 0, 0


def preview(image, roi, person, faces):
    h, w = image.shape[:2]
    scale = min(1, 960 / w)
    canvas = cv2.resize(image, (round(w * scale), max(1, round(h * scale))))

    def box(x, y, right, bottom, color):
        cv2.rectangle(canvas, (round(x * scale), round(y * scale)),
                      (round(right * scale), round(bottom * scale)), color, 2)

    for rect, color in [(roi, (255, 184, 48)), (person, (160, 233, 40))]:
        if rect:
            x, y, r, b = rect
            box(x*w, y*h, r*w, b*h, color)
    for x, y, width, height in faces:
        box(x, y, x+width, y+height, (239, 118, 241))
    ok, jpeg = cv2.imencode(".jpg", canvas, [cv2.IMWRITE_JPEG_QUALITY, 78])
    return jpeg.tobytes() if ok else None


class Panel:
    def __init__(self):
        self.lock = Lock()
        self.entries = {}
        self.selected = None
        self.until = 0
        self.frame = None
        self.error = None

    def unavailable(self, clear):
        with self.lock:
            self.error = "Kamera listesi alınamadı"
            if clear:
                self.entries.clear()
                self.selected = self.frame = None

    def sync(self, cameras):
        with self.lock:
            self.error = None
            entries = {}
            for key, camera in cameras.items():
                info = camera.get("panel", {})
                row = self.entries.get(key, dict(events=deque(maxlen=32), ticks=deque(maxlen=10)))
                latest = info.get("latest")
                if latest and latest != row.get("latest"):
                    self._append(row, f"#{latest['id']} · {STATUS.get(latest['status'], 'Bilinmiyor')}")
                row.update(info, key=camera["camera_key"], latest=latest, business_id=key[0])
                entries[key] = row
            self.entries = entries
            if self.selected not in entries:
                self.selected = self.frame = None

    @staticmethod
    def _append(row, message):
        row["events"].appendleft((datetime.now().strftime("%H:%M:%S"), message))

    def event(self, key, message):
        with self.lock:
            if key in self.entries:
                self._append(self.entries[key], message)

    def watching(self, key):
        with self.lock:
            return self.selected == key and monotonic() < self.until

    def update(self, key, task, state, frame, image, body, faces, error):
        machine = task.machine
        at = frame.received_monotonic if frame else monotonic()
        action, total, elapsed = timers(machine, state, at)
        active = None
        if machine.started_at:
            end = machine.first_at if state is Observation.EMPTY else datetime.now(machine.started_at.tzinfo)
            active = max(0, int((end - machine.started_at).total_seconds()))
        with self.lock:
            row = self.entries.get(key)
            if row is None:
                return
            if frame:
                row["ticks"].append(at)
                row["last"] = at
            if action != row.get("action"):
                self._append(row, action)
            if error and error != row.get("error"):
                self._append(row, error)
            job = task.enrollment
            row.update(state=state.value, action=action, total=total, elapsed=round(elapsed, 1),
                       active=active, person=task.detector is not None, face=task.models.model is not None,
                       job=job.id if job else None, samples=len(job.samples) if job else 0,
                       votes=list(task.matches), suggestion=task.suggestion, conflict=task.identity_conflict,
                       match=task.last_candidate, error=error, connected=frame is not None)
            if key == self.selected:
                watching = image is not None and monotonic() < self.until
                self.frame = (image, task.roi, body, faces) if watching else None

    def snapshot(self, assignment):
        now = monotonic()
        with self.lock:
            cameras = [{"id": k[1], "label": f"{r.get('business', k[0])} · {r.get('email', r['key'])}"}
                       for k, r in self.entries.items()]
            result = dict(cameras=cameras, error=self.error)
            key = next((k for k in self.entries if k[1] == assignment), None)
            if not key:
                return result
            if key != self.selected:
                self.selected, self.frame = key, None
            self.until = now + 3
            row = self.entries[key].copy()
            ticks = [t for t in row.pop("ticks") if now - t <= 5]
            row["fps"] = round((len(ticks)-1)/(ticks[-1]-ticks[0]), 1) if len(ticks)>1 and ticks[-1]>ticks[0] else 0
            row["events"] = list(row["events"])
            last = row.pop("last", None)
            row["age"] = round(max(0, now-last), 1) if last is not None else None
            if not row.get("connected") or last is None or now-last >= TIMEOUT:
                row.update(connected=False, state="unknown", action="Kamera bekleniyor", total=0, fps=0)
            result["camera"] = row
            return result

    def jpeg(self, assignment):
        with self.lock:
            if not self.selected or assignment != self.selected[1] or not self.frame:
                return None
            row = self.entries[self.selected]
            if monotonic() - row["last"] >= TIMEOUT or monotonic() >= self.until:
                return None
            data = self.frame
        return preview(*data)


def serve(panel, port=8765):
    page = Path(__file__).with_name("panel.html").read_bytes()

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *_):
            pass

        def do_GET(self):
            host = f"127.0.0.1:{self.server.server_port}"
            if (self.headers.get("Host") != host or self.headers.get("Origin", "http://"+host) != "http://"+host
                    or self.headers.get("Sec-Fetch-Site", "none") not in ("same-origin", "none")):
                return self.send_error(403)
            url = urlsplit(self.path)
            assignment = parse_qs(url.query).get("id", [""])[0]
            if url.path == "/":
                mime, content = "text/html; charset=utf-8", page
            elif url.path == "/state":
                mime, content = "application/json", json.dumps(panel.snapshot(assignment)).encode()
            elif url.path == "/frame":
                mime, content = "image/jpeg", panel.jpeg(assignment)
            else:
                return self.send_error(404)
            self.send_response(200 if content else 204)
            self.send_header("Content-Type", mime)
            self.send_header("Cache-Control", "no-store")
            self.send_header("Cross-Origin-Resource-Policy", "same-origin")
            self.send_header("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; "
                             "style-src 'unsafe-inline'; img-src blob:; frame-ancestors 'none'")
            self.end_headers()
            if content:
                self.wfile.write(content)

    server = ThreadingHTTPServer(("127.0.0.1", port), Handler)
    Thread(target=server.serve_forever, daemon=True).start()
    return server
