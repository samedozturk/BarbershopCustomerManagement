"""Read assigned cameras and deliver completed chair sessions."""
from collections import Counter, defaultdict, deque
from statistics import median
from datetime import datetime, timezone
import logging
import os
from pathlib import Path
import sqlite3
from threading import Event, Lock, Thread
from base64 import b64decode
from hashlib import sha256
from time import monotonic

import cv2
import numpy as np

from .camera import CameraReader, TIMEOUT, camera_address
from .delivery import APIError
from .detection import (CLOSE_FACE, DEFAULT_ROI, MODEL_VERSION, FaceEncoder, PersonDetector, box_iou,
                        chair_observation, clipped, continues_body_track, face_sizes,
                        validate_roi, without_known_employee)
from .identity import EmployeeTrack, OccupantIdentity, distance
from .service_evidence import ServiceEvidence
from .session import ChairSession, Observation


class FaceSamples:
    def __init__(self):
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
        ranked = sorted(self.samples, key=lambda face: face[:2], reverse=True)
        selected, reserve = [], []
        for _, _, vector in ranked:
            if all(1 - np.dot(vector, saved) >= 0.015 for saved in selected):
                selected.append(vector)
            else:
                reserve.append(vector)
            if len(selected) == 5:
                break
        # A steady pose may yield near-identical vectors from distinct frames.
        vectors = selected + reserve[:max(0, 3 - len(selected))]
        return {"model_version": MODEL_VERSION, "embeddings": vectors}


class Enrollment(FaceSamples):
    def __init__(self, job, now):
        super().__init__()
        self.id = job["id"]
        self.observed_after = now
        self.expires = datetime.fromisoformat(job["expires_at"])


RETURN_SECONDS = 15 * 60


class RecentSession:
    def __init__(self, event, identity, suggestion):
        self.suggestion = suggestion
        self.event = event
        self.identity = identity
        self.clear_votes()

    def clear_votes(self):
        self.identity.clear_votes()
        self.verdict = None
        self.verified_at = None


class CameraTask:
    def __init__(self, camera, address, roi, client, outbox, models, detector, panel=None):
        self.panel = panel
        self.key = camera["business_id"], camera["assignment_id"]
        self.match_failed = False
        self.last_candidate = None
        self.panel_customer = None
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
        self.employee_votes = deque(maxlen=5)
        self.staff_track = EmployeeTrack()
        self.last_employee_check = float("-inf")
        self.employee_body = None
        self.employee_seen_at = float("-inf")
        self.candidate_votes = deque(maxlen=5)
        self.suggestion = None
        self.identity_conflict = False
        self.last_match = float("-inf")
        self.last_identity = float("-inf")
        self.frame_faces = None
        self.size_hints = {}
        self.sizes_at = float("-inf")
        self.close_body = None
        self.current_sizes = {}
        self.selection = None
        self.service_evidence = ServiceEvidence()
        self.identity = OccupantIdentity()
        self.opening = OccupantIdentity()
        self.returning = None
        self.last_body = None
        self.pending = None
        self.pending_samples = None
        self.recent_sessions = deque(maxlen=20)
        self.return_hold = None
        self.next_renewal = 0
        self.retry_return_at = 0
        self.live = None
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

    def _clear_matching(self):
        self.service_evidence = ServiceEvidence()
        self.identity = OccupantIdentity()
        self.opening = OccupantIdentity()
        self.match_failed = False
        self.last_candidate = None
        self.panel_customer = None
        self.matches.clear()
        self.candidate_votes.clear()
        self.suggestion = None
        self.identity_conflict = False
        self.last_match = float("-inf")

    def candidate_ids(self):
        distances = defaultdict(list)
        for observation in self.candidate_votes:
            for item in observation:
                distances[item["customer_id"]].append(item["distance"])
        ranked = sorted((-len(values), median(values), customer)
                        for customer, values in distances.items() if len(values) >= 2)
        return [customer for _, _, customer in ranked[:3]]

    def _match_face(self, face, now):
        self.last_match = now
        try:
            response = self.client.request("POST", "/v1/match?panel=1" if self.panel else "/v1/match", {
                "camera_key": self.camera["camera_key"], "assignment_id": self.camera["assignment_id"],
                "model_version": MODEL_VERSION, "embedding": face[2],
            }, business=self.business)
        except APIError as exc:
            self.match_failed = True
            self.employee_votes.clear()
            self.report(f"Eşleştirme hatası · HTTP {exc.status}")
            return
        self.employee_votes.append(response.get("employee_match", False))
        self.last_employee_check = now
        return response

    def _recognize(self, response):
        if self.panel:
            candidate = response["suggested_customer_id"]
            self.last_candidate = dict(id=candidate, distance=response.get("distance"))
            self.report(f"Aday müşteri #{candidate}" if candidate else "Güvenilir eşleşme yok")
        established = self.suggestion
        self.matches.append(response["suggested_customer_id"])
        self.candidate_votes.append(response.get("candidates") or [])
        positive = {value for value in self.matches if value is not None}
        self.identity_conflict = len(positive) > 1
        # A good profile match early in the 25s countdown used to age out
        # after a head turn. Keep it only on the same face, never across rivals.
        if established:
            current = response["suggested_customer_id"]
            rival = (current != established if current is not None else
                     any(item["customer_id"] != established for item in self.candidate_votes[-1]))
            if rival:
                self.identity_conflict = True
            elif self.identity.votes and self.identity.votes[-1] == "same" and positive <= {established}:
                return
        if self.identity_conflict:
            self.suggestion = None
            self.report("Çelişkili oylar · öneri yapılmayacak")
        elif positive:
            candidate = next(iter(positive))
            if self.matches.count(candidate) >= 3:
                if self.suggestion != candidate:
                    self.report(f"Tutarlı eşleşme · #{candidate}")
                self.suggestion = candidate
            else:
                self.suggestion = None
        else:
            self.suggestion = None

    def _send_return_hold(self, parent, child, *, release=False, verified_at=None, intervening=()):
        try:
            self.client.request("POST", f"/v1/sessions/{parent}/hold-return", {
                "assignment_id": self.camera["assignment_id"], "returning_event_id": child,
                "started_at": self.machine.started_at.isoformat() if self.machine.started_at else None,
                "release": release,
                **({"verified_at": verified_at.isoformat(), "intervening_events": intervening} if verified_at else {}),
            }, business=self.business)
        except APIError as exc:
            self.report(f"Oturum dönüşü bağlanamadı · HTTP {exc.status}")
            return exc.status
        return None

    def _observe_long_return(self, state, face, observed_at, now, event):
        machine = self.machine
        if not machine.armed:
            self.recent_sessions.clear()
        if self.return_hold is not None:
            parent, child = self.return_hold
            if event:
                self.return_hold = None
                return parent
            if self.machine.event_id != child:
                self._send_return_hold(parent, child, release=True)
                self.return_hold = None
            elif now >= self.next_renewal:
                failure = self._send_return_hold(parent, child)
                self.next_renewal = now + (5 if failure and failure >= 500 else 30)
                if failure == 409:
                    self.return_hold = None
            return None

        # The return window is measured at arrival, not when the face
        # becomes visible. Keep comparing while this occupant stays seated.
        seated = (state is Observation.OCCUPIED and machine.vacated_at is None and not event)
        arrival = (machine.started_at or machine.first_at) if seated else None
        cutoff = machine.started_at or arrival or observed_at
        while self.recent_sessions and (cutoff - self.recent_sessions[0].event.ended_at).total_seconds() > RETURN_SECONDS:
            self.recent_sessions.popleft()
        if not self.recent_sessions:
            return None
        for recent in self.recent_sessions:
            if not seated or machine.since == machine.last_valid:
                recent.clear_votes()
            if seated and face is not None and recent.verdict != "different":
                recent.verdict = recent.identity.compare(face[2])
                if recent.verdict == "same" and recent.identity.votes[-1] == "same":
                    recent.verified_at = observed_at
        if (not seated or not machine.event_id or self.identity_conflict
                or len(self.identity.reference) < 3):
            return None
        matches = [r for r in self.recent_sessions if r.verdict == "same"]
        if len(matches) != 1:
            return None
        recent = matches[0]
        if not 45 <= (arrival - recent.event.ended_at).total_seconds() <= RETURN_SECONDS:
            return None
        # Require a distinct identity for every intervening interval. A
        # passer-by must neither absorb nor overwrite the first service.
        intervening = []
        for other in reversed(self.recent_sessions):
            if other is recent:
                break
            if other.verdict != "different":
                return None
            intervening.append(other.event.event_id)
        if recent.suggestion and self.suggestion and recent.suggestion != self.suggestion:
            return None
        # Later views must also agree with the new session's original anchors.
        if any(median(distance(v, old) for old in recent.identity.reference) >= .65
               for v in self.identity.reference[:3]):
            return None
        parent, child = recent.event.event_id, machine.event_id
        if (now < self.retry_return_at or not recent.verified_at
                or ((observed_at - arrival).total_seconds() > 30
                    and (observed_at - recent.verified_at).total_seconds() > 5)):
            return None
        failure = self._send_return_hold(parent, child, verified_at=recent.verified_at, intervening=intervening)
        self.retry_return_at = now + 5 if failure else 0
        if failure is None:
            self.return_hold = (parent, child)
            self.next_renewal = now + 30
            self.report("Müşteri moladan döndü · önceki oturum devam ediyor")
        if failure is None or failure == 409:
            self.recent_sessions.remove(recent)
        return None

    def _detect_chair(self, image, model, now, *, enrollment=False):
        boxes = [clipped(box) for box in model.person_boxes(image)]
        # Share one YuNet pass between selection and encoding. Only sizes, never
        # landmarks, are reused for the intervening occupancy observation.
        self.frame_faces = None
        if not boxes:
            self.size_hints.clear()
        elif enrollment or now - self.last_identity >= 1:
            self.last_identity = now
            self.frame_faces = self.models.locate(image)
            measured = face_sizes(self.frame_faces, boxes, self.roi, image.shape)
            if measured or now - self.sizes_at > 3:
                self.size_hints = measured
                self.sizes_at = now
        self.current_sizes = {}
        for box in boxes:
            matches = [size for old, size in self.size_hints.items() if box_iou(old, box) >= .70]
            if len(matches) == 1:
                self.current_sizes[box] = matches[0]
        # A towel or head turn must not make a previously confirmed partial
        # torso disappear. Retain proximity only for one uninterrupted track.
        if self.close_body is not None and self.machine.event_id and self.machine.vacated_at is None:
            continuing = [box for box in boxes if box_iou(self.close_body, box) >= .70]
            if len(continuing) == 1:
                self.current_sizes.setdefault(continuing[0], CLOSE_FACE)
        if not enrollment and self.employee_body is not None and now - self.employee_seen_at <= 1.5:
            others = without_known_employee(boxes, self.employee_body)
            state, body = chair_observation(others, self.roi, self.last_body, self.current_sizes)
            if body is not None:
                return state, body, boxes
        state, body = chair_observation(boxes, self.roi, self.last_body, self.current_sizes)
        return state, body, boxes

    def _observe(self, frame, now, model):
        job = self._get_enrollment(now)
        error = "camera_offline" if frame is None else None
        state, body, bgr, boxes = Observation.UNKNOWN, None, None, []
        if frame is not None and model is not None:
            try:
                bgr = cv2.cvtColor(np.asarray(frame.image), cv2.COLOR_RGB2BGR)
                state, body, boxes = self._detect_chair(bgr, model, now, enrollment=job is not None)
            except (cv2.error, RuntimeError, ValueError):
                error = "person_inference_error"
                logging.warning("person_inference_error")
        self.selection = ("Görüntü bekleniyor" if frame is None or error else
                          "Birden fazla olası müşteri" if state is Observation.UNKNOWN else
                          "Koltuk adayı seçildi" if body is not None else
                          "Uzak veya koltuk dışında" if boxes else "Koltuk boş")
        self.sampled += frame is not None
        self.unknown += state is Observation.UNKNOWN
        previous = self.machine.event_id
        track_changed = (body is not None and self.last_body is not None
                         and not continues_body_track(self.last_body, body))
        staff = self.staff_track
        moved = body is not None and staff.body is not None and not continues_body_track(staff.body, body)
        if moved or track_changed or (staff.body is not None and now - staff.last_seen > 3):
            staff = self.staff_track = EmployeeTrack()
            self.employee_votes.clear()
        staff.follow(body, now)
        if state is not Observation.OCCUPIED or now - self.last_employee_check > 3:
            self.employee_votes.clear()
            if not staff.confirmed:
                staff.samples.clear()
            staff.challengers.clear()
        if track_changed:
            self.returning = None
            self.identity.clear_votes()
            if previous:
                self.machine.mark_vacated(frame.received_at)
        if body is not None:
            self.last_body = body
        elif state is Observation.EMPTY or frame is None:
            self.last_body = None
        fresh_job_frame = job and frame and frame.received_monotonic > job.observed_after
        face = response = None
        staff_sample = False
        if body is not None and (self.frame_faces is not None or fresh_job_frame or now - self.last_identity >= 1):
            face, error = self.models.encode(bgr, body, self.roi, faces=self.frame_faces, boxes=boxes)
            self.last_identity = now
            if face is not None and not job and now - self.last_match >= 1:
                response = self._match_face(face, now)
                staff_sample = bool(response and response.get("employee_match"))
                if response is not None:
                    returning = bool(previous and self.suggestion and self.identity.reference
                                     and response.get("suggested_customer_id") == self.suggestion
                                     and median(distance(face[2], v) for v in self.identity.reference) <= .55)
                    staff.observe(face[2], staff_sample, returning)
        opening_face = face if not job and not previous and not staff_sample else None
        self.frame_faces = None
        # Ignore short detection gaps, but never transfer votes across tracks.
        employee = (not job and self.employee_votes.count(True) >= 3
                    and any(list(self.employee_votes)[-2:]))
        # Only a lone, continuous track can earn startup time during verification.
        # Never use provisional hits to finish a service or ignore a second person.
        lone = (not self.machine.armed and not job and body is not None and len(boxes) == 1
                and not staff.challengers and state is Observation.OCCUPIED)
        if not lone or not (staff.confirmed or (self.employee_votes and self.employee_votes[-1])):
            staff.arming_since = None
        elif staff.arming_since is None and staff_sample:
            staff.arming_since = frame.received_monotonic
        if not self.machine.armed and staff.challengers:
            employee = False
        if employee or (staff.confirmed and staff.arming_since is not None):
            staff.confirmed = True
            self.employee_body = body
            self.employee_seen_at = now
            others = without_known_employee(boxes, body)
            alternative_state, alternative = chair_observation(others, self.roi, sizes=self.current_sizes)
            if (previous and staff_sample and self.machine.vacated_at is None
                    and staff.matches_opener(self.opening)):
                self.machine.discard_employee_session()
                self.report("Çalışan doğrulandı · yanlış oturum iptal edildi")
            if alternative is not None:
                state, body = alternative_state, alternative
                self.last_body = body
                track_changed = True
                self.staff_track = EmployeeTrack()
                self.employee_votes.clear()
            else:
                # A barber in front of an active customer can obscure the entire chair.
                state = Observation.UNKNOWN if self.machine.event_id else alternative_state
                if self.machine.event_id and len(self.identity.reference) >= 3:
                    self.machine.mark_vacated(frame.received_at)
            self.selection = "Çalışan ayrıldı, müşteri izleniyor" if alternative else "Çalışan müşteri sayılmadı"
            error = "employee_detected"
        elif not job and self.employee_votes and self.employee_votes[-1]:
            # During verification a possible employee cannot start or resume a service.
            state = Observation.UNKNOWN
            error = "employee_checking"
        elif staff.confirmed and body is not None and not job:
            state = Observation.UNKNOWN
            self.selection = "Çalışan takibi sürüyor"
            error = "employee_obscured"
            face = None
        if employee or staff_sample or (not job and response is None):
            face = None
        self.close_body = body if (state is Observation.OCCUPIED and not employee
                                   and self.current_sizes.get(body, 0) >= CLOSE_FACE) else None
        if state is not Observation.OCCUPIED:
            self.identity.clear_votes()
            self.returning = None
        elif face is not None and not job and self.machine.armed:
            # A replacement can occupy exactly the same box without an empty frame.
            verdict = self.identity.compare(face[2])
            if previous is None and verdict == "different":
                track_changed = True
                self.selection = "Kişi değişti, başlangıç yenilendi"
            elif previous:
                if self.machine.vacated_at is None and verdict == "different":
                    self.machine.mark_vacated(frame.received_at)
                if self.machine.vacated_at is not None:
                    self.returning = verdict

        center = ((body[0]+body[2])/2, (body[1]+body[3])/2) if body is not None else None
        observed_at = frame.received_monotonic if frame else now
        utc = frame.received_at if frame else datetime.now(timezone.utc)
        if (previous or self.staff_track.confirmed) and state is Observation.UNKNOWN and boxes and frame is not None:
            # Live occlusion, unlike a camera outage, is not grounds to discard a service.
            self.machine.last_valid = observed_at
        # Hold the opening decision briefly for a conflicting face near 25s.
        # A single outlier must not block a later service indefinitely.
        conflict = self.identity.votes and self.identity.votes[-1] == "different"
        event = self.machine.observe(state, observed_at, utc,
                                     identity=self.returning, center=center, track_changed=track_changed,
                                     verified_empty_since=staff.arming_since if staff.confirmed else None,
                                     defer_start=bool(conflict and now - self.last_match <= 3))
        # Keep votes only for the uninterrupted occupied streak that opens this session.
        starting = self.machine.armed and state is Observation.OCCUPIED and not self.machine.event_id
        if previous is None and not self.machine.event_id and (not starting or self.machine.since == observed_at):
            matched_at, match_failed = self.last_match, self.match_failed
            self._clear_matching()
            self.last_match, self.match_failed = matched_at, match_failed
        if (state is Observation.OCCUPIED and body is not None and not event and not job
                and self.machine.armed and self.machine.vacated_at is None):
            staff_box = self.employee_body if now - self.employee_seen_at <= 1.5 else None
            self.service_evidence.observe(body, boxes, staff_box)
        # Retain local opening evidence even during a match API outage. Never
        # add faces after the countdown or use this buffer for customer matching.
        if opening_face is not None and (starting or self.machine.event_id):
            self.opening.sample(opening_face[2])
        if face is not None and not job and not event and self.machine.vacated_at is None and self.machine.armed:
            self.identity.sample(face[2])
        if self.machine.vacated_at is None:
            self.returning = None
        held_parent = self._observe_long_return(state, None if job else face, utc, now, event)
        if event:
            if len(self.identity.reference) >= 3:
                self.recent_sessions.append(RecentSession(event, self.identity, self.suggestion))
            else:
                # An unidentifiable intervening session is a hard boundary.
                self.recent_sessions.clear()
            self.pending_samples = None
            if len(self.identity.reference) >= 3:
                self.pending_samples = (event.ended_at.timestamp() + 900, {
                    "event_id": event.event_id, "assignment_id": event.assignment_id,
                    "model_version": MODEL_VERSION, "embeddings": self.identity.reference,
                })
            if self.suggestion is not None:
                self.report(f"Oturum önerisi · #{self.suggestion}")
            elif self.candidate_ids():
                self.report("Oturum için müşteri seçimi gerekiyor")
            elif not self.matches:
                self.report("Oturum için geçerli eşleştirme sonucu alınamadı")
            else:
                self.report("Oturumda yeterli eşleşme oyu yok")
            self.report("Oturum olayı oluşturuldu")
            self.pending = {
                "event_id": event.event_id, "camera_key": self.camera["camera_key"],
                "assignment_id": event.assignment_id, "started_at": event.started_at.isoformat(),
                "ended_at": event.ended_at.isoformat(), "suggested_customer_id": self.suggestion,
            }
            if self.suggestion is not None:
                self.pending["match_reason"] = "strong"
            elif self.candidate_ids():
                self.pending["match_reason"] = "ambiguous"
            elif self.match_failed and len(self.matches) < 3:
                self.pending["match_reason"] = "match_unavailable"
            elif len(self.matches) < 3:
                self.pending["match_reason"] = "insufficient_samples"
            else:
                self.pending["match_reason"] = "no_match"
            score = self.service_evidence.score((event.ended_at - event.started_at).total_seconds(),
                                                bool(self.suggestion or self.candidate_ids()))
            if score is not None:
                self.pending["service_score"] = score
            if held_parent:
                self.pending["previous_event_id"] = held_parent
            if self.suggestion is None:
                candidates = self.candidate_ids()
                if candidates:
                    self.pending["candidate_customer_ids"] = candidates
        if previous is not None and previous != self.machine.event_id:
            self._clear_matching()
        matching = starting or (self.machine.event_id and self.machine.vacated_at is None
                                and self.suggestion is None)
        if fresh_job_frame and job.result is None:
            if body is None:
                job.sample(None, "ambiguous_face" if state is Observation.UNKNOWN else "no_face")
            else:
                job.sample(face, error)
        elif not event and matching and face is not None and response is not None:
            # A transient other face must not vote for the current customer.
            if not self.identity.votes or self.identity.votes[-1] != "different":
                self._recognize(response)
        if job:
            if model is None:
                job.result = {"error_code": "model_unavailable"}
            self._send_enrollment(job, now)
        # Publish one immutable observation. Network calls stay off the camera thread.
        seconds = 0
        if frame is None:
            status = "offline"
        elif self.machine.event_id:
            boundary = self.machine.vacated_at
            seconds = max(0, int(((boundary or utc) - self.machine.started_at).total_seconds()))
            status = ("obscured" if state is Observation.UNKNOWN else
                      "break" if boundary else "active")
        elif state is Observation.UNKNOWN:
            status = "unknown"
        elif not self.machine.armed:
            status = "arming"
        else:
            status = "starting" if state is Observation.OCCUPIED else "empty"
        candidate = (self.suggestion if status == "active" and state is Observation.OCCUPIED
                     and not conflict and not self.identity_conflict and self.matches
                     and self.matches[-1] == self.suggestion else None)
        self.live = observed_at, status, seconds, candidate
        if self.panel:
            # Names belong only to a fresh direct hit on the selected face.
            # Do not copy them into votes, event history, or the outbox.
            if (not self.suggestion or job or error or state is not Observation.OCCUPIED
                    or self.machine.vacated_at is not None or conflict or now - self.last_match > 1.5):
                self.panel_customer = None
            elif response is not None:
                name = response.get("name")
                self.panel_customer = (dict(id=self.suggestion, name=name)
                                       if response.get("suggested_customer_id") == self.suggestion and name else None)
            self.panel.update(self.key, self, state, frame, body, error)

    def run(self):
        last_frame = last_errors = 0
        with self.reader:
            tick = monotonic()
            while not self.stop.wait(max(0.0, tick - monotonic())):
                tick = max(tick + 0.5, monotonic())
                if self.pending is not None:
                    try:
                        self.outbox.add(self.business, self.pending, self.pending_samples)
                        self.report("SQLite kuyruğuna eklendi")
                        self.pending = self.pending_samples = None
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
                    self.outbox.add(self.business, self.pending, self.pending_samples)
                except (OSError, sqlite3.Error):
                    logging.error("outbox_write_failed")


class FaceModel:
    def __init__(self, *, phone_scan=False):
        self.lock = Lock()
        try:
            self.model = FaceEncoder(phone_scan=phone_scan)
        except (OSError, ValueError, cv2.error):
            self.model = None
            logging.error("face_model_unavailable")

    def locate(self, image):
        if self.model is not None:
            try:
                with self.lock:
                    return self.model.locate(image)
            except (cv2.error, ValueError):
                logging.warning("face_detection_error")
        return ()

    def encode(self, image, body, roi, **kwargs):
        if self.model is not None:
            try:
                with self.lock:
                    return self.model.encode(image, body, roi, **kwargs)
            except (cv2.error, ValueError):
                logging.warning("face_inference_error")
        return None, "model_unavailable"


def scan_phone_frames(model, frames):
    if model is None:
        logging.info("phone_scan result=model_unavailable")
        return {"error_code": "model_unavailable"}
    enrollment = FaceSamples()
    rejected = Counter()
    seen = set()
    for encoded in frames:
        raw = b64decode(encoded, validate=True)
        image = cv2.imdecode(np.frombuffer(raw, dtype=np.uint8),
                             cv2.IMREAD_COLOR | cv2.IMREAD_IGNORE_ORIENTATION)
        if image is None:
            rejected["decode_failed"] += 1
            continue
        digest = sha256(image.tobytes()).digest()
        if digest in seen:
            rejected["duplicate"] += 1
            continue
        seen.add(digest)
        sample, error = model.encode(image)
        if error is not None:
            rejected[error] += 1
        if error == "ambiguous_face":
            enrollment.result = {"error_code": error}
            break
        enrollment.sample(sample, error)
        if enrollment.result is not None:
            rejected["inconsistent_face"] += 1
            break
    outcome = enrollment.finish()
    # A missed frame does not mean no face was found in the whole scan.
    if enrollment.result is None and len(enrollment.samples) < 3 and enrollment.error in ("poor_light", "blurry_face"):
        outcome = {"error_code": enrollment.error}
    logging.info("phone_scan result=%s accepted=%d rejected=%s", outcome.get("error_code", "ok"),
                 len(enrollment.samples), dict(rejected))
    return outcome


def consume_phone_scans(client, stop):
    model = FaceModel(phone_scan=True).model
    while not stop.wait(0.3):
        try:
            job = client.request("GET", "/v1/phone-scans")
            if job is None:
                continue
            try:
                outcome = scan_phone_frames(model, job["frames"])
            except (cv2.error, ValueError):
                outcome = {"error_code": "low_quality"}
            client.request("POST", "/v1/phone-scans/" + job["id"], outcome)
        except APIError:
            stop.wait(1)


def publish_status(client, cameras, now):
    for (business, assignment), task in cameras.items():
        observation = task.live
        if observation is None or now - observation[0] >= TIMEOUT:
            status, seconds, candidate = "offline", 0, None
        else:
            _, status, seconds, candidate = observation
        try:
            client.request("POST", "/v1/chair-status", {
                "assignment_id": assignment, "state": status, "seconds": seconds,
                **({"suggested_customer_id": candidate} if candidate else {}),
            }, business=business)
        except APIError:
            # Stale summaries expire on the server. Never stop capture on a missed update.
            continue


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
            panel = Panel(client)
            server = serve(panel)
            logging.info("vision_panel http://127.0.0.1:8765")
        except OSError:
            panel = None
            logging.warning("vision_panel_unavailable")
    deliver = Thread(target=deliver_events, args=(client, outbox, stop, panel), daemon=True)
    deliver.start()
    Thread(target=consume_phone_scans, args=(client, stop), daemon=True).start()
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
                if not stop.is_set():
                    publish_status(client, cameras, last_config)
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
            panel.preview.staff.close()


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
