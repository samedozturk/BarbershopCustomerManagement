"""Coarse service evidence for sorting completed sessions, never for face matching."""
from math import hypot

from .detection import box_iou


class ServiceEvidence:
    def __init__(self):
        self.frames = self.upright = self.nearby = self.staff = self.moving = 0
        self.last_neighbor = None

    def observe(self, body, boxes, employee):
        x, y, right, bottom = body
        width, height = right - x, bottom - y
        self.frames += 1
        # A narrow, tall person visible almost head to toe is a weak standing
        # cue. A cropped seated torso or a single frame is inconclusive.
        if y < .14 and bottom > .88 and width < .36 and height > 2.35 * width:
            self.upright += 1
        cx = (x + right) / 2
        neighbors = [b for b in boxes if b != body and b[3] - b[1] >= .50
                     and b[2] - b[0] >= .18 and abs((b[0] + b[2]) / 2 - cx) <= .42
                     and min(bottom, b[3]) - max(y, b[1]) >= .35]
        if not neighbors:
            self.last_neighbor = None
            return
        self.nearby += 1
        if employee is not None and any(box_iou(employee, b) >= .5 for b in neighbors):
            self.staff += 1
        other = min(neighbors, key=lambda b: abs((b[0] + b[2]) / 2 - cx))
        center = ((other[0] + other[2]) / 2, (other[1] + other[3]) / 2)
        if self.last_neighbor and .015 <= hypot(center[0] - self.last_neighbor[0],
                                                center[1] - self.last_neighbor[1]) <= .15:
            self.moving += 1
        self.last_neighbor = center

    def score(self, seconds, recognized):
        # Ranking points, not a probability. Low coverage fails open.
        if self.frames < 12 or self.frames < seconds * .5:
            return None
        score = 50
        if self.upright >= .8 * self.frames:
            score -= 25
        if seconds >= 300:
            score += 25
        if recognized:
            score += 35
        if self.staff >= 2 or self.moving >= 3:
            score += 35
        elif self.nearby >= 6:
            score += 30
        return min(100, score)
