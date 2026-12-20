from concurrent.futures import Future
from types import SimpleNamespace
from unittest import TestCase
from unittest.mock import Mock

import numpy as np

from vision.panel import Preview


class PreviewStaffTest(TestCase):
    def setUp(self):
        self.client = Mock()
        self.preview = Preview(self.client)
        self.preview.detector = Mock()
        self.staff = self.preview.staff
        self.addCleanup(self.staff.close)
        self.staff.encoder = Mock()
        self.staff.encoder.encode_detected.return_value = ((110, .98, [1.0]), None)
        self.image = np.zeros((540, 960, 3), dtype=np.uint8)
        self.chair = (0., 0., .5, 1.)
        self.customer = [60, 50, 65, 80] + [1]*10 + [.99]
        self.employee = [310, 30, 55, 70] + [2]*10 + [.99]

    def render(self, now, key=(7, "assignment"), second=True):
        frame = SimpleNamespace(image=self.image, received_monotonic=now)
        faces = [self.customer] + ([self.employee] if second else [])
        self.preview.detector.detect.return_value = len(faces), np.array(faces)
        metadata = []
        self.preview.render(key, frame, self.chair, {self.chair: "customer"}, metadata, "camera")
        return [role for _, _, role in metadata]

    def test_background_staff_uses_separate_votes_and_cache(self):
        self.client.request.return_value = {"employee_match": True}
        self.assertEqual(self.render(0), ["customer", "unknown"])
        self.staff.pending[0].result(timeout=2)
        self.assertEqual(self.render(1), ["customer", "checking"])
        self.render(2)
        self.staff.pending[0].result(timeout=2)
        for n in range(3, 8):
            self.assertEqual(self.render(n), ["customer", "staff"])
        self.assertEqual(self.client.request.call_count, 2)
        args, kwargs = self.client.request.call_args
        self.assertEqual(args[:2], ("POST", "/v1/match?employee_only=1"))
        self.assertEqual(kwargs, {"business": 7})
        self.assertEqual(args[2]["assignment_id"], "assignment")
        face = self.staff.encoder.encode_detected.call_args.args[1]
        self.assertEqual(list(face[:5]), [620, 60, 110, 140, 4])
        self.assertAlmostEqual(face[-1], .99)
        self.assertEqual(self.render(8, second=False), ["customer"])
        self.assertEqual(self.render(8.5), ["customer", "unknown"])

    def test_no_customer_label_for_bystander(self):
        self.client.request.return_value = {"employee_match": False, "suggested_customer_id": 3}
        self.render(0)
        self.staff.pending[0].result(timeout=2)
        self.assertEqual(self.render(1), ["customer", "unknown"])

    def test_slow_result_never_crosses_cameras_or_blocks_preview(self):
        future = Future()
        self.staff.pool.submit = Mock(return_value=future)
        self.render(0)
        other = (8, "other")
        for n in range(1, 4):
            self.assertEqual(self.render(n, other), ["customer", "unknown"])
        self.staff.pool.submit.assert_called_once()
        future.set_result(True)
        self.assertEqual(self.render(4, other), ["customer", "unknown"])
