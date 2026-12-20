from datetime import datetime, timedelta, timezone
from http.client import HTTPConnection
import json
from pathlib import Path
from tempfile import TemporaryDirectory
from time import monotonic
import unittest
from unittest.mock import Mock, patch

from io import BytesIO

import numpy as np
from PIL import Image

from vision.camera import Frame
from vision.delivery import Outbox
from vision.detection import DEFAULT_ROI
from vision.panel import Panel, serve
from vision.session import Observation
from vision.worker import CameraTask


class PanelTests(unittest.TestCase):
    def setUp(self):
        self.panel = Panel()
        self.camera = dict(business_id=7, assignment_id="test", camera_key="key", stream_url="private",
                           panel=dict(business="Test", role="owner", email="test@example.org"))
        self.key = 7, "test"
        self.panel.sync({self.key: self.camera})
        self.panel.snapshot("test")
        self.client = Mock()
        self.client.request.return_value = dict(name="Test", suggested_customer_id=2, distance=0.24)
        self.models = Mock()
        self.models.encode.return_value = ((100, 1, [1.0]), None)
        with patch("vision.worker.Thread"):
            self.task = CameraTask(self.camera, None, DEFAULT_ROI, self.client, None,
                                   self.models, Mock(), self.panel)
        self.start = monotonic()
        self.utc = datetime.now(timezone.utc)

    def observe(self, n, state=Observation.EMPTY):
        body = (.3, .2, .7, .9) if state == Observation.OCCUPIED else None
        self.task._detect_chair = Mock(return_value=(state, body, [body] if body else []))
        frame = Frame(n, self.utc + timedelta(seconds=n), self.start+n, Image.new("RGB", (160, 120)))
        self.task.reader.latest = frame
        with patch("vision.panel.monotonic", return_value=self.start+n):
            self.panel.snapshot("test")
            self.task._observe(frame, self.start+n, self.task.detector)
            return self.panel.snapshot("test")["camera"]

    def test_real_thresholds_votes_and_delivery(self):
        for n in range(6):
            row = self.observe(n)
            self.assertEqual(row["total"], 5 if n < 5 else 0)
        for n in range(6, 34):
            row = self.observe(n, Observation.OCCUPIED)
            if n < 31:
                self.assertEqual(row["total"]-row["elapsed"], 31-n)
        self.assertEqual(row["suggestion"], 2)
        self.assertEqual(row["votes"], [2] * 5)
        self.assertNotIn("name", row["match"])
        self.assertEqual(row["match"]["distance"], 0.24)
        self.assertNotIn("embedding", json.dumps(row))
        for n in range(34, 79):
            row = self.observe(n)
            self.assertEqual(row["total"]-row["elapsed"], 79-n)
            self.assertEqual(row["active"], 28)
        self.observe(79)
        self.assertEqual(self.task.pending["match_reason"], "strong")
        with TemporaryDirectory() as directory:
            queue = Outbox(Path(directory)/"outbox")
            queue.add(7, self.task.pending)
            self.client.request.return_value = {"session_id": 8}
            queue.deliver(self.client, self.panel)
        self.camera["panel"]["latest"] = {"id": 8, "status": "pending"}
        self.panel.sync({self.key: self.camera})
        events = self.panel.snapshot("test")["camera"]["events"]
        self.assertIn("Onay bekliyor", events[0][1])
        self.assertIn("Oturum #8", events[1][1])

    def test_named_return_keeps_strong_early_match_through_later_misses(self):
        # Simulate the first guest booking and use its delivered samples as
        # the only known reference for the second visit.
        self.client.request.return_value = dict(suggested_customer_id=None)
        self.models.encode.return_value = ((100, 1, [1., 0.]), None)
        for n in range(6):
            self.observe(n)
        for n in range(6, 34):
            self.observe(n, Observation.OCCUPIED)
        for n in range(34, 80):
            self.observe(n)
        self.assertIsNone(self.task.pending["suggested_customer_id"])
        profile = self.task.pending_samples[1]["embeddings"]
        self.assertEqual(len(profile), 3)
        self.task.pending = self.task.pending_samples = None
        self.task.recent_sessions.clear()
        def match(method, route, payload, **kwargs):
            self.assertEqual(route, "/v1/match?panel=1")
            hit = min(1 - np.dot(v, payload["embedding"]) for v in profile) <= .55
            return dict(suggested_customer_id=23 if hit else None, name="İpek" if hit else None)
        self.client.request.side_effect = match
        for n in range(80, 83):
            row = self.observe(n, Observation.OCCUPIED)
            if n < 82:
                self.assertIsNone(row["customer"])
        self.assertEqual(row["customer"], {"id": 23, "name": "İpek"})
        self.assertNotIn("İpek", str(row["events"]))
        self.client.request.side_effect = None
        self.client.request.return_value = dict(suggested_customer_id=None)
        for n in range(83, 96):
            row = self.observe(n, Observation.OCCUPIED)
        self.assertIsNone(row["customer"])
        self.client.request.side_effect = match
        row = self.observe(96, Observation.OCCUPIED)
        self.assertEqual(row["customer"]["id"], 23)
        self.client.request.side_effect = None
        for n in range(97, 111):
            row = self.observe(n, Observation.OCCUPIED)
        self.assertEqual(row["suggestion"], 23)
        for n in range(111, 157):
            self.observe(n)
        self.assertEqual(self.task.pending["suggested_customer_id"], 23)
        self.assertNotIn("İpek", str(self.task.pending))

    def test_rival_and_employee_clear_displayed_name(self):
        for n in range(6):
            self.observe(n)
        for n in range(6, 15):
            row = self.observe(n, Observation.OCCUPIED)
        self.assertEqual(row["customer"]["name"], "Test")
        self.client.request.return_value = dict(suggested_customer_id=7, name="Other")
        row = self.observe(15, Observation.OCCUPIED)
        self.assertTrue(row["conflict"])
        self.assertIsNone(row["customer"])
        self.assertIsNone(row["suggestion"])
        self.client.request.return_value = dict(suggested_customer_id=None, employee_match=True)
        for n in range(16, 21):
            row = self.observe(n, Observation.OCCUPIED)
        self.assertIsNone(row["customer"])
        self.assertEqual(row["error"], "employee_detected")

    def test_verified_return_after_long_break_links_the_next_interval(self):
        for n in range(6):
            self.observe(n)
        for n in range(6, 34):
            self.observe(n, Observation.OCCUPIED)
        for n in range(34, 80):
            self.observe(n)
        first = self.task.pending["event_id"]
        for n in range(80, 108):
            self.observe(n)
        for n in range(108, 135):
            self.observe(n, Observation.OCCUPIED)
        second = self.task.machine.event_id
        self.assertEqual(self.task.return_hold, (first, second))
        for n in range(135, 181):
            self.observe(n)
        self.assertEqual(self.task.pending["event_id"], second)
        self.assertEqual(self.task.pending["previous_event_id"], first)
        self.assertIsNone(self.task.return_hold)

    def test_verified_employee_does_not_open_service_by_standing_in_chair(self):
        self.client.request.return_value = dict(suggested_customer_id=None, employee_match=True)
        for n in range(6):
            self.observe(n)
        for n in range(6, 66):
            self.observe(n, Observation.OCCUPIED)
        self.assertIsNone(self.task.machine.event_id)
        self.assertIsNone(self.task.pending)

    def test_unknown_interrupts_countdown(self):
        for n in range(6):
            self.observe(n)
        self.observe(6, Observation.OCCUPIED)
        row = self.observe(7, Observation.UNKNOWN)
        self.assertEqual(row["total"], 0)
        self.assertEqual(self.observe(8, Observation.OCCUPIED)["elapsed"], 0)

    def test_preview_uses_newest_frame_and_draws_faces_without_body(self):
        self.observe(1)
        detector = Mock()
        detector.detect.return_value = (1, np.array([[6, 10, 20, 35]], dtype=float))
        self.panel.preview.detector = detector
        reader = self.task.reader
        reader.latest = Frame(8, self.utc, self.start+1.2, Image.new("RGB", (160, 120), "white"))
        number, data = self.panel.jpeg("test", "1")
        self.assertEqual(number, "8")
        with Image.open(BytesIO(data)) as image:
            red, green, blue = image.getpixel((6, 20))
            self.assertGreater(min(red, blue), green+50)
            # The chair ROI starts at (40,18). No blue rectangle should remain.
            self.assertGreater(min(image.getpixel((40, 60))), 235)
        self.assertEqual(self.panel.jpeg("test", "8"), ("8", None))
        self.models.encode.assert_not_called()
        self.assertEqual(self.task.sampled, 1)
        self.assertEqual(self.panel.snapshot("test")["camera"]["state"], "empty")
        reader.latest = None
        self.assertEqual(self.panel.jpeg("test", ""), (None, None))
        self.assertFalse(self.panel.snapshot("test")["camera"]["connected"])

    def test_frame_carries_employee_and_unselected_face_labels(self):
        self.client.request.return_value = dict(suggested_customer_id=None, employee_match=True)
        for n in range(5):
            self.observe(n, Observation.OCCUPIED)
        detector = Mock()
        detector.detect.return_value = (2, np.array([[60, 32, 24, 28], [118, 20, 21, 25]]))
        self.panel.preview.detector = detector
        tracks = []
        _, jpeg = self.panel.jpeg("test", "", tracks)
        self.assertTrue(jpeg)
        self.assertEqual([role for _, _, role in tracks], ["staff", "unknown"])
        self.assertNotEqual(tracks[0][1], tracks[1][1])
        self.assertNotIn("roles", self.panel.snapshot("test")["camera"])

    def test_loopback_no_cache_no_stale_frame(self):
        self.observe(0)
        server = serve(self.panel, 0)
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        self.assertEqual(server.server_address[0], "127.0.0.1")

        def get(path, status=200, **headers):
            conn = HTTPConnection(*server.server_address, timeout=2)
            try:
                conn.request("GET", path, headers=headers)
                response = conn.getresponse()
                self.assertEqual(response.status, status)
                if status == 200:
                    self.assertEqual(response.getheader("Cache-Control"), "no-store")
                return response.read()
            finally:
                conn.close()

        get("/")
        get("/state", 403, Host="outside.example")
        get("/frame?id=test", 403, Origin="https://outside.example")
        get("/../worker.py", 404)
        state = get("/state?id=test")
        self.assertNotIn(b"private", state)
        self.assertEqual(json.loads(state)["camera"]["state"], "empty")
        self.assertTrue(get("/frame?id=test").startswith(b"\xff\xd8"))
        get("/frame?id=unknown", 204)
        with patch("vision.panel.monotonic", return_value=self.start+4):
            self.assertFalse(json.loads(get("/state?id=test"))["camera"]["connected"])
            get("/frame?id=test", 204)
        self.panel.sync({})
        self.assertNotIn("camera", json.loads(get("/state?id=test")))
        get("/frame?id=test", 204)

    def test_short_visit_matches_from_startup_frames(self):
        for n in range(6):
            self.observe(n)
        for n in range(6, 31):
            self.observe(n, Observation.OCCUPIED)
        self.assertIsNone(self.task.machine.event_id)
        self.assertEqual(self.panel.snapshot("test")["camera"]["reference_count"], 3)
        self.models.encode.return_value = (None, "no_face")
        self.observe(31, Observation.OCCUPIED)
        for n in range(32, 78):
            self.observe(n)
        self.assertEqual(self.task.pending["suggested_customer_id"], 2)

    def test_aborted_start_does_not_suggest_previous_person(self):
        for n in range(6):
            self.observe(n)
        for n in range(6, 12):
            self.observe(n, Observation.OCCUPIED)
        self.observe(12)
        self.models.encode.return_value = (None, "no_face")
        for n in range(13, 39):
            row = self.observe(n, Observation.OCCUPIED)
        self.assertIsNone(row["suggestion"])
        self.assertEqual(row["votes"], [])
        self.assertEqual(self.task.identity.reference, [])

    def test_employee_start_counts_from_first_hit_and_survives_head_turn(self):
        self.client.request.return_value = dict(suggested_customer_id=None, employee_match=True)
        for n in range(6):
            if n == 3:
                self.models.encode.return_value = (None, "no_face")
            row = self.observe(n, Observation.OCCUPIED)
            self.assertEqual(row["total"] - row["elapsed"], 5 - n)
            self.assertEqual(self.task.machine.armed, n == 5)
        self.assertEqual(row["action"], "Müşteri bekleniyor")
        self.assertFalse(self.task.machine.event_id)

    def test_single_employee_hit_cannot_arm_or_shorten_real_empty_period(self):
        self.client.request.return_value = dict(suggested_customer_id=None, employee_match=True)
        self.observe(0, Observation.OCCUPIED)
        self.models.encode.return_value = (None, "no_face")
        for n in range(1, 8):
            self.observe(n, Observation.OCCUPIED)
        for n in range(8, 13):
            self.observe(n)
            self.assertFalse(self.task.machine.armed)
        self.observe(13)
        self.assertTrue(self.task.machine.armed)

    def test_employee_at_start_with_missed_frames_allows_arming(self):
        self.client.request.return_value = dict(suggested_customer_id=None, employee_match=True)
        for n in range(65):
            self.models.encode.return_value = (None, "no_face") if n % 2 else ((100, 1, [1.0]), None)
            row = self.observe(n, Observation.OCCUPIED)
        self.assertTrue(self.task.machine.armed)
        self.assertEqual(row["error"], "employee_detected")
        self.assertIsNone(self.task.machine.event_id)
        self.assertFalse(self.task.identity.reference)

    def test_employee_occlusion_then_same_customer_in_same_box(self):
        for n in range(6):
            self.observe(n)
        self.models.encode.return_value = ((100, 1, [1., 0.]), None)
        for n in range(6, 35):
            self.observe(n, Observation.OCCUPIED)
        first = self.task.machine.event_id
        self.assertTrue(first)
        self.client.request.return_value = dict(suggested_customer_id=None, employee_match=True)
        self.models.encode.return_value = ((100, 1, [0., 1.]), None)
        for n in range(35, 95):
            self.observe(n, Observation.OCCUPIED)
        self.assertEqual(self.task.machine.event_id, first)
        self.assertIsNotNone(self.task.machine.vacated_at)
        self.assertEqual(self.task.identity.reference, [[1., 0.]] * 3)
        self.client.request.return_value = dict(suggested_customer_id=2)
        self.models.encode.return_value = ((100, 1, [.5, .8660254]), None)
        for n in range(95, 105):
            self.observe(n, Observation.OCCUPIED)
        self.assertIsNone(self.task.machine.vacated_at)
        self.assertEqual(self.task.machine.event_id, first)
        self.assertEqual(self.task.suggestion, 2)
        self.assertIsNone(self.task.pending)

    def test_different_face_in_same_box_splits_without_empty_frame(self):
        for n in range(6):
            self.observe(n)
        self.models.encode.return_value = ((100, 1, [1., 0.]), None)
        for n in range(6, 35):
            self.observe(n, Observation.OCCUPIED)
        first = self.task.machine.event_id
        self.models.encode.return_value = ((100, 1, [0., 1.]), None)
        self.client.request.return_value = dict(suggested_customer_id=3)
        for n in range(35, 70):
            self.observe(n, Observation.OCCUPIED)
        self.assertEqual(self.task.pending["event_id"], first)
        self.assertEqual(self.task.pending["suggested_customer_id"], 2)
        self.assertNotEqual(self.task.machine.event_id, first)
        self.assertIsNotNone(self.task.machine.event_id)
        self.assertEqual(self.task.suggestion, 3)

    def test_incidental_first_face_does_not_poison_guest_samples(self):
        self.client.request.return_value = dict(suggested_customer_id=None)
        for n in range(6):
            self.observe(n)
        self.models.encode.return_value = ((100, 1, [0., 1.]), None)
        self.observe(6, Observation.OCCUPIED)
        self.models.encode.return_value = ((100, 1, [1., 0.]), None)
        for n in range(7, 33):
            self.observe(n, Observation.OCCUPIED)
        for n in range(33, 79):
            self.observe(n)
        self.assertEqual(self.task.pending_samples[1]["embeddings"], [[1., 0.]] * 3)

    def test_employee_turning_away_does_not_start_service(self):
        self.client.request.return_value = dict(suggested_customer_id=None, employee_match=True)
        self.models.encode.return_value = ((100, 1, [1., 0.]), None)
        for n in range(10):
            self.observe(n, Observation.OCCUPIED)
        self.assertTrue(self.task.machine.armed)
        self.models.encode.return_value = (None, "no_face")
        for n in range(10, 60):
            self.observe(n, Observation.OCCUPIED)
        self.assertIsNone(self.task.machine.event_id)
        self.client.request.return_value = dict(suggested_customer_id=3)
        # A missed database match on the same face must still block the timer.
        self.models.encode.return_value = ((100, 1, [1., 0.]), None)
        for n in range(60, 90):
            row = self.observe(n, Observation.OCCUPIED)
        self.assertEqual(row["error"], "employee_obscured")
        self.assertEqual(row["total"], 0)
        self.assertIsNone(self.task.machine.event_id)
        self.models.encode.return_value = ((100, 1, [0., 1.]), None)
        for n in range(90, 119):
            self.observe(n, Observation.OCCUPIED)
        self.assertIsNotNone(self.task.machine.event_id)
        self.assertEqual(self.task.suggestion, 3)

    def test_unrelated_faces_do_not_split_active_service(self):
        for n in range(6):
            self.observe(n)
        for n in range(6, 56):
            vector = np.eye(4)[0 if n < 35 else 1 + n % 3].tolist()
            self.models.encode.return_value = ((100, 1, vector), None)
            self.observe(n, Observation.OCCUPIED)
        self.assertIsNotNone(self.task.machine.event_id)
        self.assertIsNone(self.task.machine.vacated_at)
        self.assertIsNone(self.task.pending)

    def test_active_time_uses_camera_timestamps_and_pauses_during_return_check(self):
        for n in range(6):
            self.observe(n)
        for n in range(6, 34):
            row = self.observe(n, Observation.OCCUPIED)
        self.assertEqual(row["active"], 27)
        self.assertEqual(self.observe(34)["active"], 28)
        row = self.observe(35, Observation.OCCUPIED)
        self.assertEqual(row["active"], 28)
        self.assertEqual(row["action"], "Müşterinin dönüşü doğrulanıyor")
        self.assertFalse(row["match_failed"])
