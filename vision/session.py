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


class ChairSession:
    def __init__(self, assignment_id):
        self.assignment_id = assignment_id
        self.reset()

    def reset(self):
        self.armed = False
        self.event_id = None
        self.started_at = None
        self.last_valid = None
        self._clear_streak()

    def _clear_streak(self):
        self.streak = None
        self.since = None
        self.first_at = None

    def observe(self, state, now, observed_at):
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

        if not self.armed:
            if state is Observation.EMPTY and elapsed >= ARM_SECONDS:
                self.armed = True
            return None
        if self.event_id is None:
            if state is Observation.OCCUPIED and elapsed >= START_SECONDS:
                self.event_id = str(uuid4())
                self.started_at = self.first_at
            return None
        if state is Observation.EMPTY and elapsed >= END_SECONDS:
            event = CompletedSession(self.event_id, self.assignment_id, self.started_at, self.first_at)
            self.event_id = self.started_at = None
            return event
        return None
