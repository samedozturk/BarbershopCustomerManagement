"""Read-only diagnostics. Render the latest camera frame on demand."""
from collections import deque
from datetime import datetime
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import logging
from pathlib import Path
from threading import Lock, Thread
from time import monotonic
from urllib.parse import parse_qs, urlsplit

import cv2
import numpy as np

from .camera import TIMEOUT
from .install_models import verified_model
from .preview_staff import PreviewStaff
from .preview_tracks import FaceTracks, face_roles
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
        if state is Observation.OCCUPIED and machine.vacated_at is not None:
            return "Müşterinin dönüşü doğrulanıyor", 0, 0
        return ("Ölçüm bekleniyor" if state is Observation.UNKNOWN else "Oturum aktif"), 0, 0
    if state is Observation.OCCUPIED:
        return "Oturumun başlamasına", START_SECONDS, elapsed
    return "Müşteri bekleniyor", 0, 0


class Preview:
    """Draw diagnostics without using or changing recognition candidates."""
    def __init__(self, client=None):
        self.lock = Lock()
        self.staff = PreviewStaff(client) if client else None
        self.staff_labels = {}
        self.detector = None
        self.failed = False
        self.source = None
        self.faces = []
        self.checked = float("-inf")
        self.tracker = FaceTracks()

    def render(self, key, frame, body, roles, metadata, camera=None):
        rgb = np.asarray(frame.image)
        h, w = rgb.shape[:2]
        scale = min(1, 960 / max(w, h))
        if scale < 1:
            rgb = cv2.resize(rgb, (max(1, round(w*scale)), max(1, round(h*scale))))
        canvas = cv2.cvtColor(rgb, cv2.COLOR_RGB2BGR)
        h, w = canvas.shape[:2]
        with self.lock:
            source = key, w, h
            if self.source != source or frame.received_monotonic - self.checked >= 1/3:
                if self.source != source:
                    self.tracker = FaceTracks()
                self.source, self.checked = source, frame.received_monotonic
                self.faces = []
                self.staff_labels = {}
                try:
                    if self.detector is None:
                        self.detector = cv2.FaceDetectorYN.create(verified_model("yunet.onnx"), "", (320, 320), 0.75)
                    ratio = min(1, 480 / max(w, h))
                    size = max(1, round(w*ratio)), max(1, round(h*ratio))
                    self.detector.setInputSize(size)
                    _, faces = self.detector.detect(cv2.resize(canvas, size))
                    boxes = [] if faces is None else np.rint(faces[:, :4] / ratio).astype(int).tolist()
                    self.faces = self.tracker.update([tuple(box) for box in boxes], self.checked)
                    self.failed = False
                    if self.staff and camera:
                        landmarks = {}
                        if faces is not None:
                            for box, face in zip(boxes, faces):
                                scaled = face.astype(np.float32)
                                scaled[:14] /= ratio
                                landmarks[tuple(box)] = scaled
                        selected = face_roles(self.faces, canvas.shape, roles)
                        self.staff_labels = self.staff.update(
                            source, camera, self.checked, self.faces, selected, landmarks, canvas)
                except (cv2.error, OSError, ValueError):
                    if not self.failed:
                        logging.warning("preview_face_unavailable")
                    self.failed = True
                    self.detector = None
            faces = self.faces
            labels = self.staff_labels.copy()
        if body:
            x, y, r, b = body
            cv2.rectangle(canvas, (round(x*w), round(y*h)), (round(r*w), round(b*h)), (160, 233, 40), 2)
        labels.update(face_roles(faces, canvas.shape, roles))
        for track in faces:
            x, y, width, height = track.box
            color = tuple(bytes.fromhex(track.color[1:])[::-1])
            cv2.rectangle(canvas, (x, y), (x+width, y+height), color, 3)
            label = f"#{track.number}"
            font = cv2.FONT_HERSHEY_SIMPLEX
            size = max(.42, min(.65, w / 1450))
            (tw, th), baseline = cv2.getTextSize(label, font, size, 2)
            left = max(0, min(x, w-tw-10))
            top = max(0, min(y-th-baseline-8, h-th-baseline-8))
            cv2.rectangle(canvas, (left, top), (left+tw+9, top+th+baseline+6), color, -1)
            cv2.putText(canvas, label, (left+4, top+th+3), font, size, (15, 20, 24), 1, cv2.LINE_AA)
            metadata.append((track.number, track.color, labels.get(track.box, "unknown")))
        ok, jpeg = cv2.imencode(".jpg", canvas, [cv2.IMWRITE_JPEG_QUALITY, 78])
        return jpeg.tobytes() if ok else None


class Panel:
    def __init__(self, client=None):
        self.lock = Lock()
        self.entries = {}
        self.selected = None
        self.until = 0
        self.preview = Preview(client)
        self.error = None

    def unavailable(self, clear):
        with self.lock:
            self.error = "Kamera listesi alınamadı"
            if clear:
                self.entries.clear()
                self.selected = None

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
                self.selected = None

    @staticmethod
    def _append(row, message):
        row["events"].appendleft((datetime.now().strftime("%H:%M:%S"), message))

    def event(self, key, message):
        with self.lock:
            if key in self.entries:
                self._append(self.entries[key], message)

    def update(self, key, task, state, frame, body, error):
        machine = task.machine
        at = frame.received_monotonic if frame else monotonic()
        action, total, elapsed = timers(machine, state, at)
        if not machine.armed and error == "employee_checking" and task.staff_track.arming_since is not None:
            # Stay above zero until the worker confirms the employee.
            elapsed = min(ARM_SECONDS - 1, at - task.staff_track.arming_since)
        active = None
        if machine.started_at:
            end = machine.vacated_at or (frame.received_at if frame else datetime.now(machine.started_at.tzinfo))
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
            row.update(state=state.value, selection=task.selection, action=action, total=total, elapsed=round(elapsed, 1),
                       active=active, person=task.detector is not None, face=task.models.model is not None,
                       job=job.id if job else None, samples=len(job.samples) if job else 0,
                       reference_count=len(task.identity.reference), employee_votes=task.employee_votes.count(True),
                       votes=list(task.matches), suggestion=task.suggestion, conflict=task.identity_conflict,
                       customer=task.panel_customer, match=task.last_candidate, match_failed=task.match_failed, candidates=task.candidate_ids(),
                       identity_votes=list(task.identity.votes), error=error, connected=frame is not None)
            row["reader"] = task.reader
            row["body"] = body
            roles = {}
            if body is not None and not job:
                if error == "employee_detected" and task.employee_body == body:
                    roles[body] = "staff"
                elif error in ("employee_obscured", "employee_checking"):
                    roles[body] = "checking"
                elif state is Observation.OCCUPIED:
                    roles[body] = ("customer" if machine.event_id and machine.vacated_at is None
                                   else "candidate")
                if (task.employee_body is not None and task.employee_body != body
                        and at - task.employee_seen_at <= 1.5):
                    roles[task.employee_body] = "staff"
            row["roles"] = roles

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
                self.selected = key
            self.until = now + 3
            row = self.entries[key].copy()
            ticks = [t for t in row.pop("ticks") if now - t <= 5]
            row["fps"] = round((len(ticks)-1)/(ticks[-1]-ticks[0]), 1) if len(ticks)>1 and ticks[-1]>ticks[0] else 0
            row["events"] = list(row["events"])
            last = row.pop("last", None)
            reader = row.pop("reader", None)
            row.pop("body", None)
            row.pop("roles", None)
            frame, _, errors = reader.snapshot() if reader else (None, 0, 0)
            row["interruptions"] = errors
            if self.preview.failed and not row.get("error"):
                row["error"] = "preview_face_unavailable"
            row["age"] = round(max(0, now-frame.received_monotonic), 2) if frame else None
            row["connected"] = frame is not None and now-frame.received_monotonic < TIMEOUT
            if not row["connected"] or last is None or now-last >= TIMEOUT:
                action = "Analiz bekleniyor" if row["connected"] else "Kamera bekleniyor"
                row.update(state="unknown", action=action, total=0, fps=0, customer=None)
            result["camera"] = row
            return result

    def jpeg(self, assignment, after, metadata=None):
        with self.lock:
            key = self.selected
            if not key or assignment != key[1] or monotonic() >= self.until:
                return None, None
            row = self.entries[key]
            reader = row.get("reader")
            frame = reader.snapshot()[0] if reader else None
            if not frame or monotonic() - frame.received_monotonic >= TIMEOUT:
                return None, None
            number = str(frame.number)
            if number == after:
                return number, None
            body = row["body"] if frame.received_monotonic - row.get("last", 0) < 1 else None
            roles = row.get("roles", {}) if body is not None else {}
        return number, self.preview.render(key, frame, body, roles, metadata if metadata is not None else [], row["key"])


def serve(panel, port=8765):
    page = Path(__file__).with_name("panel.html").read_bytes()

    class Handler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"
        timeout = 5

        def handle(self):
            try:
                super().handle()
            except ConnectionError:
                # Closing the tab can interrupt a frame write or a keep-alive read.
                pass

        def log_message(self, *_):
            pass

        def do_GET(self):
            host = f"127.0.0.1:{self.server.server_port}"
            if (self.headers.get("Host") != host or self.headers.get("Origin", "http://"+host) != "http://"+host
                    or self.headers.get("Sec-Fetch-Site", "none") not in ("same-origin", "none")):
                return self.send_error(403)
            url = urlsplit(self.path)
            query = parse_qs(url.query)
            assignment = query.get("id", [""])[0]
            number = None
            tracks = []
            if url.path == "/":
                mime, content = "text/html; charset=utf-8", page
            elif url.path == "/state":
                mime, content = "application/json", json.dumps(panel.snapshot(assignment)).encode()
            elif url.path == "/frame":
                mime = "image/jpeg"
                number, content = panel.jpeg(assignment, query.get("after", [""])[0], tracks)
            else:
                return self.send_error(404)
            self.send_response(200 if content else 204)
            if number:
                self.send_header("X-Frame", number)
            if tracks:
                self.send_header("X-Faces", json.dumps(tracks, separators=(",", ":")))
            self.send_header("Content-Type", mime)
            if content:
                self.send_header("Content-Length", str(len(content)))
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
