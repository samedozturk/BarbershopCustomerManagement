import base64
import unittest
from unittest.mock import Mock

import cv2
import numpy as np

from vision.detection import MODEL_VERSION
from vision.worker import scan_phone_frames


class PhoneScanTests(unittest.TestCase):
    @staticmethod
    def frames(count):
        return [base64.b64encode(cv2.imencode(".jpg", np.full((100, 100, 3), 30 + i, np.uint8))[1]).decode()
                for i in range(count)]

    def test_distinct_frames_create_profile(self):
        face = (100, 0.99, [1.0] + [0.0] * 127)
        model = Mock()
        model.encode.return_value = (face, None)
        result = scan_phone_frames(model, self.frames(5))
        self.assertEqual(result["model_version"], MODEL_VERSION)
        self.assertEqual(len(result["embeddings"]), 3)

    def test_duplicate_frame_does_not_count(self):
        model = Mock()
        model.encode.return_value = ((100, 0.99, [1.0] + [0.0] * 127), None)
        self.assertEqual(scan_phone_frames(model, self.frames(1) * 5), {"error_code": "low_quality"})
        model.encode.assert_called_once()

    def test_multiple_faces_reject_entire_scan(self):
        model = Mock()
        face = (100, 0.99, [1.0] + [0.0] * 127)
        model.encode.side_effect = [(face, None)] * 3 + [(None, "ambiguous_face")]
        self.assertEqual(scan_phone_frames(model, self.frames(5)), {"error_code": "ambiguous_face"})


    def test_partially_detected_scan_reports_insufficient_quality(self):
        face = (100, 0.99, [1.0] + [0.0] * 127)
        model = Mock()
        model.encode.side_effect = [(face, None)] * 2 + [(None, "no_face")] * 3
        self.assertEqual(scan_phone_frames(model, self.frames(5)), {"error_code": "low_quality"})
