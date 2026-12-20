"""Short-lived spatial tracks for the local preview only."""
from colorsys import hsv_to_rgb
from dataclasses import dataclass

from .detection import body_faces, box_iou

PALETTE = ("#f176ef", "#53adff", "#ffba50", "#ff747d", "#bcdf59", "#ac94ff", "#51dcec")


def next_color(used):
    for color in PALETTE:
        if color not in used:
            return color
    index = 1
    while True:
        rgb = hsv_to_rgb(index * .618034 % 1, .6, 1)
        color = "#" + bytes(round(v * 255) for v in rgb).hex()
        if color not in used:
            return color
        index += 1


@dataclass
class Track:
    number: int
    color: str
    box: tuple
    seen: float
    velocity: tuple = (0., 0.)

    def predicted(self, now):
        x, y, w, h = self.box
        dt = min(now - self.seen, .5)
        dx, dy = self.velocity
        return x + dx * dt, y + dy * dt, w, h


def overlap(a, b):
    x, y, w, h = a
    u, v, width, height = b
    return box_iou((x, y, x+w, y+h), (u, v, u+width, v+height))


class FaceTracks:
    def __init__(self):
        self.recent = {}
        self.serial = 0

    def update(self, boxes, now):
        self.recent = {n: t for n, t in self.recent.items() if now - t.seen <= 1.5}
        pairs = []
        for number, track in self.recent.items():
            predicted = track.predicted(now)
            for i, box in enumerate(boxes):
                score = max(overlap(predicted, box), .8 * overlap(track.box, box))
                if score >= .12:
                    pairs.append((score, number, i))
        assigned = {}
        matched = set()
        for _, number, i in sorted(pairs, reverse=True):
            if number in matched or i in assigned:
                continue
            previous = self.recent[number]
            dt = max(.1, now - previous.seen)
            velocity = tuple((boxes[i][k] - previous.box[k]) / dt for k in (0, 1))
            assigned[i] = Track(number, previous.color, boxes[i], now, velocity)
            matched.add(number)
        used = {t.color for t in self.recent.values()}
        for i, box in enumerate(boxes):
            if i not in assigned:
                self.serial += 1
                color = next_color(used)
                used.add(color)
                assigned[i] = Track(self.serial, color, box, now)
        visible = sorted(assigned.values(), key=lambda t: t.number)
        self.recent.update((t.number, t) for t in visible)
        return visible


def face_roles(tracks, shape, bodies):
    # A track number is never identity evidence. Use only unambiguous, fresh
    # associations with the worker's boxes, not the order returned by YuNet.
    boxes = [t.box for t in tracks]
    roles = {}
    for body, role in bodies.items():
        candidates = body_faces(boxes, body, (0, 0, 1, 1), shape, bodies)
        if candidates and len(candidates) == 1:
            roles[candidates[0]] = role
    return roles
