from datetime import datetime, timedelta, timezone
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from vision.delivery import APIError, Outbox
from vision.detection import chair_observation, validate_roi
from vision.session import Observation
from vision.worker import Enrollment


class WorkerTests(unittest.TestCase):
    def test_roi_distinguishes_empty_occupied_and_ambiguous(self):
        roi = validate_roi((0.25, 0.15, 0.75, 0.95))
        self.assertEqual(chair_observation([(0, 0, .2, .7)], roi), (Observation.EMPTY, None))
        body = (0.3, 0.2, 0.7, 0.9)
        self.assertEqual(chair_observation([body], roi), (Observation.OCCUPIED, body))
        self.assertEqual(chair_observation([body, body], roi), (Observation.UNKNOWN, None))
        with self.assertRaises(ValueError):
            validate_roi((0.25, 0.15, 1.1, 0.95))

    def test_enrollment_selects_sharpest_consistent_sample(self):
        job = {"id": "job", "expires_at": (datetime.now(timezone.utc) + timedelta(seconds=30)).isoformat()}
        enrollment = Enrollment(job, 0)
        enrollment.sample((100, 0.99, [1.0, 0.0]), None)
        self.assertEqual(enrollment.finish(), {"error_code": "low_quality"})
        enrollment.sample((120, 0.95, [0.99, 0.14]), None)
        enrollment.sample((90, 0.97, [1.0, 0.0]), None)
        self.assertEqual(enrollment.finish()["embedding"], [0.99, 0.14])
        enrollment.sample((110, 0.97, [0.0, 1.0]), None)
        self.assertEqual(enrollment.finish(), {"error_code": "ambiguous_face"})

    def test_outbox_survives_restart_and_keeps_business_scope(self):
        class Client:
            def __init__(self, error=None):
                self.error = error
                self.events = []

            def request(self, method, path, payload):
                self.events.append((method, path, payload))
                if self.error:
                    raise APIError(self.error)

        with TemporaryDirectory() as directory:
            path = Path(directory) / "events.sqlite"
            row = {"event_id": "event", "assignment_id": "chair"}
            first = Outbox(path, 1)
            first.add(row)
            first.add(row)
            client = Client()
            self.assertEqual(Outbox(path, 2).deliver(client), (0, None))
            self.assertEqual(client.events, [])
            self.assertEqual(Outbox(path, 1).deliver(client), (0, None))
            self.assertEqual(client.events, [("POST", "/v1/sessions", row)])
            first.deliver(client)
            self.assertEqual(len(client.events), 1)
            first.add(row)
            failure = Client(503)
            self.assertEqual(first.deliver(failure), (0, 503))
            first.deliver(failure)
            self.assertEqual(len(failure.events), 1)
