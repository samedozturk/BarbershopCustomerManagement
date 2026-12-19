"""CPU inference for chair occupancy and face enrollment."""
import cv2
import numpy as np
import onnxruntime as ort

from .install_models import verified_model
from .session import Observation

MODEL_VERSION = "sface-2021dec-yunet-2023mar-v1"
DEFAULT_ROI = (0.25, 0.15, 0.75, 0.95)


def validate_roi(roi):
    x1, y1, x2, y2 = roi
    if not (0 <= x1 < x2 <= 1 and 0 <= y1 < y2 <= 1):
        raise ValueError("Invalid chair ROI")
    return x1, y1, x2, y2


def in_box(x, y, box):
    return box[0] <= x <= box[2] and box[1] <= y <= box[3]


def box_iou(left, right):
    a, b, c, d = left
    x, y, r, bottom = right
    overlap = max(0, min(c, r)-max(a, x)) * max(0, min(d, bottom)-max(b, y))
    union = (c-a)*(d-b) + (r-x)*(bottom-y) - overlap
    return overlap / union if union > 0 else 0


def continues_body_track(previous, current):
    """Use overlap, or a small move with a comparable visible body area."""
    if box_iou(previous, current) >= .30:
        return True
    x, y, r, b = previous
    a, c, d, e = current
    previous_area = (r - x) * (b - y)
    current_area = (d - a) * (e - c)
    center_shift = np.hypot((a + d - x - r) / 2, (c + e - y - b) / 2)
    return center_shift <= .10 * np.sqrt(2) and .5 * previous_area <= current_area <= 2 * previous_area


def chair_observation(boxes, roi, previous=None):
    candidates = []
    for box in boxes:
        x1, y1, x2, y2 = (max(0, min(1, coord)) for coord in box)
        if x2 - x1 < .20 or y2 - y1 < .30:
            continue
        area = (x2 - x1) * (y2 - y1)
        overlap = max(0, min(x2, roi[2]) - max(x1, roi[0])) * max(0, min(y2, roi[3]) - max(y1, roi[1]))
        if area > 0 and overlap / area >= 0.4 and in_box((x1 + x2) / 2, y1 + 0.45 * (y2 - y1), roi):
            candidates.append((x1, y1, x2, y2))
    if not candidates:
        return Observation.EMPTY, None
    rx, ry, rr, rb = roi
    center_x, center_y = (rx + rr)/2, (ry + rb)/2
    half_diagonal = np.hypot(rr-rx, rb-ry)/2
    scores = []
    for x, y, r, b in candidates:
        dx, dy = (x+r)/2-center_x, y+.45*(b-y)-center_y
        proximity = max(0, 1-np.hypot(dx,dy)/half_diagonal)
        size = min(1, (r-x)*(b-y)/((rr-rx)*(rb-ry)))
        score = .35*proximity + .30*size
        if previous is None:
            score /= .65
        else:
            score += .35*box_iou((x,y,r,b), previous)
        scores.append((score,(x,y,r,b)))
    scores.sort(reverse=True)
    if len(scores)>1 and scores[0][0]-scores[1][0]<.15:
        return Observation.UNKNOWN, None
    return Observation.OCCUPIED, scores[0][1]


def without_known_employee(boxes, employee):
    """Drop only an unambiguously associated box for a verified employee."""
    matching = [index for index, box in enumerate(boxes) if box_iou(box, employee) >= .50]
    if len(matching) != 1:
        return boxes
    return [box for index, box in enumerate(boxes) if index != matching[0]]


class PersonDetector:
    def __init__(self):
        options = ort.SessionOptions()
        options.intra_op_num_threads = 2
        self.model = ort.InferenceSession(verified_model("yolox_tiny.onnx"), options, providers=["CPUExecutionProvider"])
        self.input = self.model.get_inputs()[0]
        _, _, self.height, self.width = self.input.shape
        grids, strides = [], []
        for stride in (8, 16, 32):
            grid = np.indices((self.height // stride, self.width // stride))[::-1]
            grids.append(grid.reshape(2, -1).T)
            strides.append(np.full((grid.size // 2, 1), stride))
        self.grid, self.strides = np.concatenate(grids), np.concatenate(strides)

    def detect(self, bgr, roi=DEFAULT_ROI, previous=None):
        return chair_observation(self.person_boxes(bgr), roi, previous)

    def person_boxes(self, bgr):
        height, width = bgr.shape[:2]
        scale = min(self.width / width, self.height / height)
        resized = cv2.resize(bgr, (max(1, int(width * scale)), max(1, int(height * scale))))
        padded = np.full((self.height, self.width, 3), 114, dtype=np.float32)
        padded[:resized.shape[0], :resized.shape[1]] = resized
        predictions = self.model.run(None, {self.input.name: np.ascontiguousarray(padded.transpose(2, 0, 1)[None])})[0][0]
        scores = predictions[:, 4] * predictions[:, 5]
        selected = (scores >= 0.5) & (predictions[:, 5:].argmax(axis=1) == 0)
        scores = scores[selected]
        centers = (predictions[selected, :2] + self.grid[selected]) * self.strides[selected] / scale
        sizes = np.exp(predictions[selected, 2:4]) * self.strides[selected] / scale
        corners = centers - sizes / 2
        boxes = np.concatenate((corners, sizes), axis=1)
        indices = cv2.dnn.NMSBoxes(boxes.tolist(), scores.tolist(), 0.499999, 0.45)
        return [
            (x / width, y / height, (x + w) / width, (y + h) / height)
            for x, y, w, h in (boxes[i] for i in indices)
        ]


class FaceEncoder:
    def __init__(self, *, phone_scan=False):
        self.phone_scan = phone_scan
        # Use the same detector sensitivity for enrollment and chair observations.
        threshold = 0.85
        self.detector = cv2.FaceDetectorYN.create(verified_model("yunet.onnx"), "", (320, 320), threshold)
        self.encoder = cv2.FaceRecognizerSF.create(verified_model("sface.onnx"), "")

    def locate(self, bgr, body=None, roi=None):
        height, width = bgr.shape[:2]
        self.detector.setInputSize((width, height))
        _, faces = self.detector.detect(bgr)
        if body is None:
            return faces if faces is not None else ()
        # The chair ROI selects the torso. A seated head can be above its top edge.
        face_area = (*body[:3], body[1] + .60 * (body[3] - body[1]))
        candidates = []
        for face in faces if faces is not None else ():
            x, y, w, h = face[:4]
            cx, cy = (x + w / 2) / width, (y + h / 2) / height
            if roi[0] <= cx <= roi[2] and cy <= roi[3] and in_box(cx, cy, face_area):
                candidates.append(face)
        return candidates

    def encode(self, bgr, body=None, roi=None):
        candidates = self.locate(bgr, body, roi)
        if self.phone_scan and len(candidates) == 0:
            for rotation in (cv2.ROTATE_90_COUNTERCLOCKWISE, cv2.ROTATE_90_CLOCKWISE, cv2.ROTATE_180):
                upright = cv2.rotate(bgr, rotation)
                candidates = self.locate(upright)
                if len(candidates):
                    bgr = upright
                    break
        if len(candidates) != 1:
            return None, "ambiguous_face" if len(candidates) else "no_face"
        face = candidates[0]
        if face[2] < 80:
            return None, "low_quality"
        aligned = self.encoder.alignCrop(bgr, face)
        gray = cv2.cvtColor(aligned, cv2.COLOR_BGR2GRAY)
        sharpness = cv2.Laplacian(gray, cv2.CV_64F).var()
        if body is None:
            if not 40 <= gray.mean() <= 215:
                return None, "poor_light"
            if sharpness < 60:
                return None, "blurry_face"
        if sharpness < 60 or not 40 <= gray.mean() <= 215:
            return None, "low_quality"
        vector = self.encoder.feature(aligned).reshape(-1)
        norm = np.linalg.norm(vector)
        if vector.size != 128 or not np.isfinite(norm) or norm == 0:
            return None, "low_quality"
        return (sharpness, float(face[-1]), (vector / norm).tolist()), None
