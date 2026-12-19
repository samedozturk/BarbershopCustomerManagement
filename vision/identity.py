"""Compare a returning occupant to samples from the current chair session."""
from collections import deque
from statistics import median

import numpy as np


class OccupantIdentity:
    def __init__(self):
        self.reference = []
        self.votes = deque(maxlen=5)

    def sample(self, vector):
        if len(self.reference) < 3:
            if all(1 - np.dot(vector, saved) <= .45 for saved in self.reference):
                self.reference.append(vector)
            return

    def compare(self, vector):
        if len(self.reference) < 3:
            return None
        distance = median(1 - np.dot(vector, saved) for saved in self.reference)
        self.votes.append("same" if distance <= .45 else "different" if distance >= .65 else None)
        for result, opposite in (("same", "different"), ("different", "same")):
            if self.votes.count(result) >= 3 and opposite not in self.votes:
                return result
        return None
