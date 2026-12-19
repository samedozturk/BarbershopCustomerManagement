"""Turn independent chair observations into completed service intervals."""
from dataclasses import dataclass
from datetime import datetime
from enum import Enum
from uuid import uuid4


ARM_SECONDS, START_SECONDS, END_SECONDS = 5, 25, 45


class Observation(Enum):
    EMPTY = "empty"
    OCCUPIED = "occupied"
    UNKNOWN = "unknown"


@dataclass(frozen=True)
class CompletedSession:
    event_id: str
    assignment_id: str
    started_at: datetime
    ended_at: datetime
    review: bool = False


class ChairSession:
    def __init__(self, assignment_id):
        self.assignment_id = assignment_id
        self.reset()

    def reset(self):
        self.armed = False
        self.event_id = None
        self.started_at = None
        self.last_valid = None
        self.vacated_at = None
        self.candidate_center = None
        self._clear_streak()

    def _clear_streak(self):
        self.streak = None
        self.since = None
        self.first_at = None

    def mark_vacated(self, observed_at):
        if self.event_id and self.vacated_at is None:
            self.vacated_at = observed_at
            self._clear_streak()

    def observe(self, state, now, observed_at, *, identity="same", center=None):
        if self.last_valid is not None:
            gap = now - self.last_valid
            if gap > 10:
                self.reset()
            elif gap >= 3:
                self._clear_streak()
        if state is Observation.UNKNOWN:
            self._clear_streak()
            return None
        self.last_valid = now
        if state is not self.streak:
            self.streak, self.since, self.first_at = state, now, observed_at
        elapsed = now - self.since
        if self.event_id is None and state is Observation.OCCUPIED and center is not None:
            if elapsed == 0 or self.candidate_center is None:
                self.candidate_center = center
            elif elapsed <= 2 and sum((a-b)**2 for a,b in zip(center,self.candidate_center)) > .02:
                self.since, self.first_at, self.candidate_center = now, observed_at, center
                elapsed = 0

        if not self.armed:
            if state is Observation.EMPTY and elapsed >= ARM_SECONDS:
                self.armed = True
            return None
        if self.event_id is None:
            if state is Observation.OCCUPIED and elapsed >= START_SECONDS:
                self.event_id = str(uuid4())
                self.started_at = self.first_at
            return None
        if state is Observation.EMPTY:
            if self.vacated_at is None:
                self.vacated_at = self.first_at
            if elapsed >= END_SECONDS:
                return self._finish(self.vacated_at)
        elif self.vacated_at is not None:
            if identity == "same":
                self.vacated_at = None
            elif (identity == "different" and elapsed >= 5) or elapsed >= START_SECONDS:
                return self._finish(self.vacated_at, review=identity != "different")
        return None

    def _finish(self, ended_at, review=False):
        event = CompletedSession(self.event_id, self.assignment_id, self.started_at, ended_at, review)
        self.event_id = self.started_at = self.vacated_at = None
        return event
