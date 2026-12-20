"""Compare a returning occupant to samples from the current chair session."""
from collections import deque
from itertools import combinations
from statistics import median

import numpy as np


def distance(left, right):
    return 1 - np.dot(left, right)


class OccupantIdentity:
    def __init__(self):
        self.reference = []
        self.pending = deque(maxlen=7)
        self.votes = deque(maxlen=5)
        self.challengers = deque(maxlen=3)

    def clear_votes(self):
        self.votes.clear()
        self.challengers.clear()

    def sample(self, vector):
        if len(self.reference) < 3:
            # An incidental first face must not block a later consistent trio.
            for a, b in combinations(self.pending, 2):
                if max(distance(a, b), distance(a, vector), distance(b, vector)) <= .55:
                    self.reference = [a, b, vector]
                    self.pending.clear()
                    return
            self.pending.append(vector)
        else:
            # Preserve the original trio. Later angles can improve coverage
            # even when the first seconds already filled both extra slots.
            distances = [distance(vector, saved) for saved in self.reference]
            if min(distances) < .05 or max(distances) > .55:
                return
            if len(self.reference) < 5:
                self.reference.append(vector)
                return
            # Replace only the most redundant extra view, with a margin
            # to avoid churn. Every pair must still meet the identity gate.
            nearest, slot = min((min(distance(self.reference[i], other)
                                     for j, other in enumerate(self.reference) if j != i), i)
                                for i in (3, 4))
            if min(distances) > nearest + .02:
                self.reference[slot] = vector

    def compare(self, vector):
        if len(self.reference) < 3:
            return None
        score = median(distance(vector, saved) for saved in self.reference)
        self.votes.append("same" if score <= .55 else "different" if score >= .65 else None)
        if self.votes[-1] == "different":
            self.challengers.append(vector)
        if self.votes.count("same") >= 3 and "different" not in self.votes:
            return "same"
        # Three unrelated passers-by do not constitute one new customer.
        if (self.votes.count("different") >= 3 and "same" not in self.votes
                and all(distance(a, b) <= .55 for a, b in combinations(self.challengers, 2))):
            return "different"
        return None


class EmployeeTrack:
    """Keep confirmed staff separate from customer samples on one camera."""
    def __init__(self):
        self.samples = deque(maxlen=5)
        self.challengers = deque(maxlen=3)
        self.confirmed = False
        self.arming_since = None
        self.body = None
        self.last_seen = float("-inf")

    def matches_opener(self, opening):
        # Require three coherent staff hits against the frozen opening evidence.
        # Later samples may belong to a barber standing in front of the client.
        anchors = opening.reference or opening.pending
        hits = list(self.samples)[-3:]
        return (len(anchors) >= 2 and len(hits) == 3
                and all(distance(a, b) <= .55 for a, b in combinations(hits, 2))
                and all(max(distance(hit, anchor) for anchor in anchors) <= .55 for hit in hits))

    def follow(self, body, now):
        if body is not None:
            self.body = body
            self.last_seen = now

    def observe(self, vector, employee_match, returning=False):
        if employee_match:
            self.samples.append(vector)
            self.challengers.clear()
            return
        if not self.confirmed:
            return
        # A failed database match is not proof that the occupant changed.
        if not returning and median(distance(vector, saved) for saved in self.samples) < .65:
            self.challengers.clear()
            return
        self.challengers.append(vector)
        if (len(self.challengers) == 3 and
                all(distance(a, b) <= .55 for a, b in combinations(self.challengers, 2))):
            self.confirmed = False
            self.samples.clear()
            self.challengers.clear()
