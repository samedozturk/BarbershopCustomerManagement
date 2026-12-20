"""Optional employee labels for the local preview. No session state is shared."""
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass
import logging

import cv2

from .delivery import APIError
from .detection import FaceEncoder, MODEL_VERSION
from .preview_tracks import overlap


@dataclass
class Evidence:
    checked: float = float("-inf")
    positive: float = float("-inf")
    confirmed: bool = False


class PreviewStaff:
    def __init__(self, client):
        self.client = client
        self.pool = ThreadPoolExecutor(max_workers=1, thread_name_prefix="preview-staff")
        self.encoder = None
        self.pending = None
        self.source = None
        self.last = float("-inf")
        self.evidence = {}

    def _check(self, key, camera, image, face):
        # Separate encoder so a slow preview never takes the chair model's lock.
        if self.encoder is None:
            self.encoder = FaceEncoder()
        sample, _ = self.encoder.encode_detected(image, face)
        if sample is None:
            return None
        try:
            result = self.client.request("POST", "/v1/match?employee_only=1", {
                "camera_key": camera, "assignment_id": key[1],
                "model_version": MODEL_VERSION, "embedding": sample[2],
            }, business=key[0])
            return result.get("employee_match")
        except APIError:
            return None

    def update(self, source, camera, now, tracks, labels, landmarks, canvas):
        if source != self.source or now - self.last > 1.5:
            self.evidence.clear()
        self.source, self.last = source, now
        visible = {}
        for track in tracks:
            if track.box in labels or any(other is not track and overlap(track.box, other.box) > .1
                                          for other in tracks):
                continue
            visible[track.number] = self.evidence.get(track.number, Evidence())
        self.evidence = visible
        if self.pending:
            future, number, state = self.pending
            if future.done():
                self.pending = None
                try:
                    matched = future.result()
                except (cv2.error, OSError, ValueError, RuntimeError):
                    logging.warning("preview_employee_check_unavailable")
                    matched = None
                # Lost, reassigned or overlapping tracks discard in-flight results.
                if visible.get(number) is state and now - state.checked <= 2:
                    if matched is True:
                        state.confirmed = now - state.positive <= 8
                        state.positive = now
                    elif matched is False:
                        state.confirmed = False
                        state.positive = float("-inf")

        staff_labels = {}
        due = []
        for track in tracks:
            state = visible.get(track.number)
            if state is None:
                continue
            if now - state.positive > 8:
                state.confirmed = False
            else:
                staff_labels[track.box] = "staff" if state.confirmed else "checking"
            face = landmarks.get(track.box)
            if (face is not None and len(face) >= 15 and face[2] >= 80 and face[-1] >= .85
                    and now - state.checked >= (6 if state.confirmed else 2)):
                due.append((state.checked, track.number, face))
        # Keep at most one job in flight. Prefer the least recently checked face.
        if due and not self.pending:
            _, number, face = min(due)
            state = visible[number]
            state.checked = now
            future = self.pool.submit(self._check, source[0], camera, canvas.copy(), face)
            self.pending = future, number, state
        return staff_labels

    def close(self):
        self.pool.shutdown(wait=True)
