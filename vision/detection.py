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


MIN_WIDTH, MIN_HEIGHT, MIN_OVERLAP = .20, .30, .40
MIN_AREA, MIN_LOWER_EDGE = .145, .64
MIN_SCORE_GAP = .15
CLOSE_FACE, DISTANT_FACE = .15, .085
MIN_PARTIAL_AREA = .10


def continues_body_track(previous, current):
    """A scale jump at the same position can be a nearer person entering."""
    x, y, r, b = previous
    a, c, d, e = current
    previous_area = (r - x) * (b - y)
    current_area = (d - a) * (e - c)
    if not .5 * previous_area <= current_area <= 2 * previous_area:
        return False
    center_shift = np.hypot((a + d - x - r) / 2, (c + e - y - b) / 2)
    return box_iou(previous, current) >= .30 or center_shift <= .10 * np.sqrt(2)


def clipped(box):
    return tuple(max(0, min(1, float(coord))) for coord in box)


def body_faces(faces, body, roi, shape, boxes=()):
    """Return None for contested ownership. Never assign a face by size alone."""
    height, width = shape[:2]

    def contains(box, cx, cy):
        return in_box(cx, cy, (*box[:3], box[1] + .60 * (box[3] - box[1])))

    candidates = []
    for face in faces:
        x, y, w, h = face[:4]
        cx, cy = (x + w / 2) / width, (y + h / 2) / height
        if not (roi[0] <= cx <= roi[2] and cy <= roi[3] and contains(body, cx, cy)):
            continue
        if any(other != body and contains(other, cx, cy) for other in boxes):
            return None
        candidates.append(face)
    return candidates


def face_sizes(faces, boxes, roi, shape):
    sizes = {}
    for body in boxes:
        candidates = body_faces(faces, body, roi, shape, boxes)
        if candidates and len(candidates) == 1:
            sizes[body] = float(candidates[0][2]) / min(shape[:2])
    return sizes


def chair_observation(boxes, roi, previous=None, sizes=None):
    rx, ry, rr, rb = roi
    center_x, center_y = (rx + rr)/2, (ry + rb)/2
    half_diagonal = np.hypot(rr-rx, rb-ry)/2
    scores = []
    for box in boxes:
        body = x, y, r, b = clipped(box)
        w, h = r-x, b-y
        if w < MIN_WIDTH or h < MIN_HEIGHT:
            continue
        area = w*h
        overlap = max(0, min(r, rr)-max(x, rx))*max(0, min(b, rb)-max(y, ry))
        cx, cy = (x+r)/2, y+.45*h
        if overlap + 1e-9 < MIN_OVERLAP*area or not in_box(cx, cy, roi):
            continue
        face = (sizes or {}).get(body)
        # Near the mirror a seated customer's upper body normally fills the lower
        # part of the frame. A close face can support a partially cropped torso.
        close = face is not None and face >= CLOSE_FACE
        if area < MIN_PARTIAL_AREA or (not close and (area < MIN_AREA or b < ry+MIN_LOWER_EDGE*(rb-ry))):
            continue
        if not close and w < .30 and h > 2.7*w:
            continue
        if face is not None and face < DISTANT_FACE and area < .30:
            continue
        proximity = max(0, 1-np.hypot(cx-center_x, cy-center_y)/half_diagonal)
        size = min(1, area/((rr-rx)*(rb-ry)))
        score = .35*proximity + .30*size
        if face is not None:
            score += .18*min(1, face/.20)
        if previous is not None and continues_body_track(previous, body):
            score += .28*box_iou(body, previous)
        scores.append((score, body))
    if not scores:
        return Observation.EMPTY, None
    scores.sort(reverse=True)
    if len(scores) > 1 and scores[0][0]-scores[1][0] < MIN_SCORE_GAP:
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
        return body_faces(faces if faces is not None else (), body, roi, bgr.shape)

    def encode(self, bgr, body=None, roi=None, *, faces=None, boxes=()):
        if faces is None:
            candidates = self.locate(bgr, body, roi)
        else:
            candidates = body_faces(faces, body, roi, bgr.shape, boxes)
            if candidates is None:
                return None, "ambiguous_face"
        if self.phone_scan and len(candidates) == 0:
            for rotation in (cv2.ROTATE_90_COUNTERCLOCKWISE, cv2.ROTATE_90_CLOCKWISE, cv2.ROTATE_180):
                upright = cv2.rotate(bgr, rotation)
                candidates = self.locate(upright)
                if len(candidates):
                    bgr = upright
                    break
        if len(candidates) != 1:
            return None, "ambiguous_face" if len(candidates) else "no_face"
        return self.encode_detected(bgr, candidates[0], detailed=body is None)

    def encode_detected(self, bgr, face, *, detailed=False):
        if face[2] < 80:
            return None, "low_quality"
        aligned = self.encoder.alignCrop(bgr, face)
        gray = cv2.cvtColor(aligned, cv2.COLOR_BGR2GRAY)
        sharpness = cv2.Laplacian(gray, cv2.CV_64F).var()
        if detailed:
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
