"""Read assigned cameras and deliver completed chair sessions."""
from collections import deque
from datetime import datetime, timezone
import logging
import os
from pathlib import Path
import sqlite3
from threading import Event, Lock, Thread
from time import monotonic

import cv2
import numpy as np

from .camera import CameraReader, TIMEOUT, camera_address
from .delivery import APIError
from .detection import DEFAULT_ROI, MODEL_VERSION, FaceEncoder, PersonDetector, validate_roi
from .session import ChairSession, Observation


class Enrollment:
    def __init__(self, job, now):
        self.id = job["id"]
        self.observed_after = now
        self.expires = datetime.fromisoformat(job["expires_at"])
        self.samples = []
        self.error = "camera_offline"
        self.result = None

    def sample(self, face, error):
        if error is not None:
            if self.error in ("camera_offline", "no_face") or error in ("ambiguous_face", "model_unavailable"):
                self.error = error
            return
        vector = face[2]
        if any(1 - np.dot(vector, saved[2]) > 0.55 for saved in self.samples):
            self.result = {"error_code": "ambiguous_face"}
        else:
            self.samples.append(face)

    def finish(self):
        if self.result is not None:
            return self.result
        if len(self.samples) < 3:
            return {"error_code": "low_quality" if self.samples else self.error}
        vector = max(self.samples, key=lambda face: face[:2])[2]
        return {"model_version": MODEL_VERSION, "embedding": vector}


class CameraTask:
    def __init__(self, camera, address, roi, client, outbox, models, detector, panel=None):
        self.panel = panel
        self.key = camera["business_id"], camera["assignment_id"]
        self.last_candidate = None
        self.camera = camera
        self.business = camera["business_id"]
        self.client = client
        self.outbox = outbox
        self.models = models
        self.detector = detector
        self.roi = roi
        self.machine = ChairSession(camera["assignment_id"])
        self.reader = CameraReader(address)
        self.stop = Event()
        self.lock = Lock()
        self.jobs = []
        self.last_job = None
        self.enrollment = None
        self.matches = deque(maxlen=5)
        self.suggestion = None
        self.identity_conflict = False
        self.last_match = float("-inf")
        self.pending = None
        self.sampled = 0
        self.unknown = 0
        self.thread = Thread(target=self.run, daemon=True)
        self.thread.start()

    def report(self, message):
        if self.panel:
            self.panel.event(self.key, message)

    def update_jobs(self, jobs):
        with self.lock:
            self.jobs = jobs

    def close(self):
        self.stop.set()
        self.thread.join()

    def _get_enrollment(self, now):
        with self.lock:
            current = self.jobs[0] if self.jobs else None
        if self.enrollment is not None:
            if current is None or self.enrollment.id != current["id"] or datetime.now(timezone.utc) >= self.enrollment.expires:
                self.enrollment = None
        if self.enrollment is None and current is not None and self.last_job != current["id"]:
            self.enrollment = Enrollment(current, now)
            self.report("Yüz kaydı başladı")
        return self.enrollment

    def _send_enrollment(self, job, now):
        if job.result is None and now - job.observed_after < 10:
            return
        job.result = job.finish()
        job.samples.clear()
        try:
            outcome = self.client.request("POST", f"/v1/enrollments/{job.id}/result", {
                **job.result, "assignment_id": self.camera["assignment_id"],
            }, business=self.business)
        except APIError as exc:
            self.report(f"Yüz kaydı hatası · HTTP {exc.status}")
            if exc.status == 429 or exc.status >= 500:
                return
        else:
            if self.panel:
                code = outcome.get("error_code") or job.result.get("error_code")
                self.report(f"Yüz kaydı hatası · {code}" if code else "Yüz kaydı tamamlandı")
        self.last_job = job.id
        self.enrollment = None

    def _recognize(self, face, now):
        self.last_match = now
        try:
            response = self.client.request("POST", "/v1/match?panel=1" if self.panel else "/v1/match", {
                "camera_key": self.camera["camera_key"], "assignment_id": self.camera["assignment_id"],
                "model_version": MODEL_VERSION, "embedding": face[2],
            }, business=self.business)
        except APIError as exc:
            self.report(f"Eşleştirme hatası · HTTP {exc.status}")
            return
        if self.panel:
            candidate = response["suggested_customer_id"]
            self.last_candidate = dict(id=candidate, name=response.get("name"), distance=response.get("distance"))
            self.report(f"Aday müşteri #{candidate}" if candidate else "Güvenilir eşleşme yok")
        self.matches.append(response["suggested_customer_id"])
        positive = {value for value in self.matches if value is not None}
        if len(positive) > 1:
            self.identity_conflict = True
            self.report("Çelişkili oylar · öneri yapılmayacak")
        elif positive:
            candidate = next(iter(positive))
            if self.matches.count(candidate) >= 3:
                self.suggestion = candidate
                self.report(f"Öneri sabitlendi · #{candidate}")

    def _observe(self, frame, now, model):
        job = self._get_enrollment(now)
        boxes = []
        error = "camera_offline" if frame is None else None
        watching = self.panel and self.panel.watching(self.key)
        state, body, bgr = Observation.UNKNOWN, None, None
        if frame is not None and model is not None:
            try:
                bgr = cv2.cvtColor(np.asarray(frame.image), cv2.COLOR_RGB2BGR)
                state, body = model.detect(bgr, self.roi)
            except (cv2.error, RuntimeError, ValueError):
                error = "person_inference_error"
                logging.warning("person_inference_error")
        self.sampled += frame is not None
        self.unknown += state is Observation.UNKNOWN
        previous = self.machine.event_id
        event = self.machine.observe(state, frame.received_monotonic if frame else now,
                                     frame.received_at if frame else datetime.now(timezone.utc))
        if event:
            self.report("Oturum olayı oluşturuldu")
            self.pending = {
                "event_id": event.event_id, "camera_key": self.camera["camera_key"],
                "assignment_id": event.assignment_id, "started_at": event.started_at.isoformat(),
                "ended_at": event.ended_at.isoformat(), "suggested_customer_id": self.suggestion,
            }
        if previous != self.machine.event_id:
            self.last_candidate = None
            self.matches.clear()
            self.suggestion = None
            self.identity_conflict = False
            self.last_match = float("-inf")

        matching = self.machine.event_id and self.suggestion is None and not self.identity_conflict
        fresh_job_frame = job and frame and frame.received_monotonic > job.observed_after
        if bgr is not None and (fresh_job_frame or (not job and matching and now - self.last_match >= 1)):
            if body is None:
                if fresh_job_frame:
                    job.sample(None, "ambiguous_face" if state is Observation.UNKNOWN else "no_face")
            else:
                face, error = self.models.encode(bgr, body, self.roi, boxes if watching else None)
                if fresh_job_frame and job.result is None:
                    job.sample(face, error)
                elif not job and face is not None:
                    self._recognize(face, now)
        elif watching and body is not None:
            error = self.models.boxes(bgr, body, self.roi, boxes)
        if job:
            if model is None:
                job.result = {"error_code": "model_unavailable"}
            self._send_enrollment(job, now)
        if self.panel:
            self.panel.update(self.key, self, state, frame, bgr, body, boxes, error)

    def run(self):
        last_frame = last_errors = 0
        with self.reader:
            tick = monotonic()
            while not self.stop.wait(max(0.0, tick - monotonic())):
                tick = max(tick + 0.5, monotonic())
                if self.pending is not None:
                    try:
                        self.outbox.add(self.business, self.pending)
                        self.report("SQLite kuyruğuna eklendi")
                        self.pending = None
                    except (OSError, sqlite3.Error):
                        self.report("Kuyruk yazma hatası · outbox_write_failed")
                        logging.error("outbox_write_failed")
                        self.machine.reset()
                        continue
                now = monotonic()
                frame, _, errors = self.reader.snapshot()
                if errors != last_errors:
                    last_errors = errors
                    self.report("Yayın kesildi · yeniden bağlanılıyor")
                    self.machine.observe(Observation.UNKNOWN, now, datetime.now(timezone.utc))
                if frame is None or now - frame.received_monotonic >= TIMEOUT:
                    self._observe(None, now, self.detector)
                elif frame.number != last_frame:
                    last_frame = frame.number
                    self._observe(frame, now, self.detector)
            if self.pending is not None:
                try:
                    self.outbox.add(self.business, self.pending)
                except (OSError, sqlite3.Error):
                    logging.error("outbox_write_failed")


class FaceModel:
    def __init__(self):
        self.lock = Lock()
        try:
            self.model = FaceEncoder()
        except (OSError, ValueError, cv2.error):
            self.model = None
            logging.error("face_model_unavailable")

    def boxes(self, image, body, roi, boxes):
        if self.model is None:
            return "model_unavailable"
        try:
            with self.lock:
                boxes.extend(face[:4].tolist() for face in self.model.locate(image, body, roi))
        except (cv2.error, ValueError):
            return "face_inference_error"

    def encode(self, image, body, roi, boxes=None):
        if self.model is not None:
            try:
                with self.lock:
                    return self.model.encode(image, body, roi, boxes)
            except (cv2.error, ValueError):
                logging.warning("face_inference_error")
        return None, "model_unavailable"


def run(client, outbox, roi_path, stop):
    cameras = {}
    # ONNX Runtime supports concurrent inference. Per-camera inputs stay local to detect().
    detector = PersonDetector()
    face = FaceModel()
    last_config = float("-inf")
    health_at = monotonic()
    previous_samples = 0
    panel = server = None
    if os.getenv("VISION_PANEL") == "1":
        from .panel import Panel, serve
        try:
            panel = Panel()
            server = serve(panel)
            logging.info("vision_panel http://127.0.0.1:8765")
        except OSError:
            panel = None
            logging.warning("vision_panel_unavailable")
    deliver = Thread(target=deliver_events, args=(client, outbox, stop, panel), daemon=True)
    deliver.start()
    try:
        while not stop.is_set():
            try:
                work = client.request("GET", "/v1/work?panel=1" if panel else "/v1/work")
                requested = {}
                config = read_rois(roi_path)
                jobs = {(job["business_id"], job["assignment_id"]): job for job in work["jobs"]}
                for camera in work["cameras"]:
                    try:
                        address = camera_address(camera["stream_url"])
                        roi = validate_roi(config.get(camera["camera_key"], DEFAULT_ROI))
                    except (TypeError, ValueError):
                        logging.warning("camera_configuration_invalid")
                        continue
                    requested[camera["business_id"], camera["assignment_id"]] = (camera, address, roi)
                if panel:
                    panel.sync({k: v[0] for k, v in requested.items()})
                for assignment in tuple(cameras):
                    if (assignment not in requested or cameras[assignment].roi != requested[assignment][2]
                            or not cameras[assignment].thread.is_alive()):
                        cameras.pop(assignment).close()
                for assignment, (camera, address, roi) in requested.items():
                    if assignment not in cameras:
                        cameras[assignment] = CameraTask(camera, address, roi, client, outbox, face, detector, panel)
                    cameras[assignment].update_jobs([jobs[assignment]] if assignment in jobs else [])
                if last_config == float("-inf"):
                    logging.info("vision_ready")
                last_config = monotonic()
            except (APIError, OSError, ValueError):
                if monotonic() - last_config >= 10:
                    for task in cameras.values():
                        task.close()
                    cameras.clear()
                if panel:
                    panel.unavailable(clear=not cameras)
            now = monotonic()
            if now - health_at >= 30:
                snapshots = [task.reader.snapshot() for task in cameras.values()]
                ages = [now - frame.received_monotonic for frame, _, _ in snapshots if frame is not None]
                samples = sum(task.sampled for task in cameras.values())
                try:
                    logging.info(
                        "vision_health cameras=%d connected=%d max_frame_age_ms=%d sampled_fps=%.2f "
                        "unknown_observations=%d pending_deliveries=%d",
                        len(cameras), len(ages), max(0, int(1000 * max(ages, default=0))),
                        max(0, samples - previous_samples) / (now - health_at),
                        sum(task.unknown for task in cameras.values()), outbox.pending_count(),
                    )
                except sqlite3.Error:
                    logging.error("outbox_unavailable")
                health_at, previous_samples = now, samples
            stop.wait(2)
    finally:
        for task in cameras.values():
            task.close()
        stop.set()
        deliver.join()
        if server:
            server.shutdown()
            server.server_close()


def deliver_events(client, outbox, stop, panel=None):
    while not stop.is_set():
        try:
            expired, error = outbox.deliver(client, panel)
            if expired:
                logging.warning("outbox_expired count=%d", expired)
            if error is not None:
                logging.warning("outbox_delivery_error status=%d", error)
        except sqlite3.Error:
            logging.error("outbox_unavailable")
        stop.wait(0.25)


def read_rois(path):
    import json

    if path and Path(path).is_file():
        settings = json.loads(Path(path).read_text())
        if not isinstance(settings, dict):
            raise ValueError("Invalid ROI settings")
        return settings
    return {}
