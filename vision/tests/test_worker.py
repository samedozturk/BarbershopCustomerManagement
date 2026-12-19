from datetime import datetime, timedelta, timezone
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from vision.delivery import APIError, Outbox
from vision.detection import chair_observation, validate_roi, without_known_employee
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

    def test_employee_exclusion_preserves_a_second_body_and_ambiguous_overlap(self):
        employee = (.26, .14, .61, .85)
        customer = (.62, .20, .90, .86)
        self.assertEqual(without_known_employee([employee, customer], employee), [customer])
        overlap = (.27, .14, .62, .85)
        self.assertEqual(without_known_employee([employee, overlap], employee), [employee, overlap])

    def test_enrollment_selects_sharpest_consistent_sample(self):
        job = {"id": "job", "expires_at": (datetime.now(timezone.utc) + timedelta(seconds=30)).isoformat()}
        enrollment = Enrollment(job, 0)
        enrollment.sample((100, 0.99, [1.0, 0.0]), None)
        self.assertEqual(enrollment.finish(), {"error_code": "low_quality"})
        enrollment.sample((120, 0.95, [0.99, 0.14]), None)
        enrollment.sample((90, 0.97, [1.0, 0.0]), None)
        self.assertEqual(enrollment.finish()["embeddings"][0], [0.99, 0.14])
        enrollment.sample((110, 0.97, [0.0, 1.0]), None)
        self.assertEqual(enrollment.finish(), {"error_code": "ambiguous_face"})

    def test_outbox_survives_restart_and_keeps_business_scope(self):
        class Client:
            def __init__(self, error=None):
                self.error = error
                self.events = []

            def request(self, method, path, payload, *, business):
                self.events.append((business, method, path, payload))
                if self.error:
                    raise APIError(self.error)

        with TemporaryDirectory() as directory:
            path = Path(directory) / "events.sqlite"
            row = {"event_id": "event", "assignment_id": "chair"}
            first = Outbox(path)
            first.add(1, row)
            first.add(1, row)
            client = Client()
            first.add(2, row)
            self.assertEqual(Outbox(path).deliver(client), (0, None))
            self.assertEqual(client.events, [(1, "POST", "/v1/sessions", row)])
            first.deliver(client)
            self.assertEqual(client.events[-1], (2, "POST", "/v1/sessions", row))
            self.assertEqual(first.pending_count(), 0)
            first.add(1, row)
            failure = Client(503)
            self.assertEqual(first.deliver(failure), (0, 503))
            first.deliver(failure)
            self.assertEqual(len(failure.events), 1)

    def test_one_worker_routes_two_cameras_and_jobs_independently(self):
        from threading import Event
        from unittest.mock import Mock, patch
        from vision.worker import run

        stop = Event()
        tasks = []
        cameras = [
            {"business_id": 1, "assignment_id": "a", "camera_key": "same", "stream_url": "192.168.1.10"},
            {"business_id": 2, "assignment_id": "b", "camera_key": "same", "stream_url": "10.0.0.4:9245"},
        ]
        jobs = [
            {"business_id": 2, "assignment_id": "b", "id": "second"},
            {"business_id": 1, "assignment_id": "a", "id": "first"},
            {"business_id": 1, "assignment_id": "b", "id": "mismatch"},
        ]

        def discover(method, path):
            self.assertEqual((method, path), ("GET", "/v1/work"))
            stop.set()
            return {"cameras": cameras, "jobs": jobs}

        def create_task(camera, address, roi, client, outbox, face, detector, panel=None):
            task = Mock()
            tasks.append((task, address, detector))
            return task

        client = Mock()
        client.request.side_effect = discover
        with patch("vision.worker.CameraTask", side_effect=create_task), patch("vision.worker.PersonDetector"), \
                patch("vision.worker.FaceModel"), patch("vision.worker.deliver_events"):
            run(client, Mock(), None, stop)
        self.assertEqual(len(tasks), 2)
        self.assertIs(tasks[0][2], tasks[1][2])
        self.assertEqual(tasks[1][1].port, 9245)
        tasks[0][0].update_jobs.assert_called_once_with([jobs[1]])
        tasks[1][0].update_jobs.assert_called_once_with([jobs[0]])
        for task, _, _ in tasks:
            task.close.assert_called_once()
