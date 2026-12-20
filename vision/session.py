"""Turn independent chair observations into completed service intervals."""
from dataclasses import dataclass
from datetime import datetime
from enum import Enum
from uuid import uuid4


ARM_SECONDS, START_SECONDS, END_SECONDS = 5, 25, 45
ARM_PAUSE_SECONDS = 2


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
        self.vacated_at = None
        self.candidate_center = None
        self._clear_streak()

    def discard_employee_session(self):
        """Drop a false start without producing a completed service."""
        self.reset()
        self.armed = True

    def _clear_streak(self):
        self.arm_paused_at = None
        self.streak = None
        self.since = None
        self.first_at = None

    def mark_vacated(self, observed_at):
        if self.event_id and self.vacated_at is None:
            self.vacated_at = observed_at
            self._clear_streak()

    def observe(self, state, now, observed_at, *, identity=None, center=None, track_changed=False,
                defer_start=False, verified_empty_since=None):
        if self.last_valid is not None:
            gap = now - self.last_valid
            if gap > 10:
                self.reset()
            elif gap >= 3:
                self._clear_streak()
        if state is Observation.UNKNOWN:
            if not self.armed and self.streak is Observation.EMPTY:
                if self.arm_paused_at is None:
                    self.arm_paused_at = now
                if now - self.arm_paused_at <= ARM_PAUSE_SECONDS:
                    return None
            self._clear_streak()
            return None
        if self.arm_paused_at is not None:
            pause = now - self.arm_paused_at
            if state is Observation.EMPTY and pause <= ARM_PAUSE_SECONDS:
                self.since += pause
            else:
                self._clear_streak()
            self.arm_paused_at = None
        if state is Observation.OCCUPIED and track_changed:
            if self.event_id is None:
                self._clear_streak()
            else:
                self.mark_vacated(observed_at)
                # A different returning track must earn its own stability window.
                if self.streak is Observation.OCCUPIED:
                    self._clear_streak()
        self.last_valid = now
        if state is not self.streak:
            self.streak, self.since, self.first_at = state, now, observed_at
        if not self.armed and state is Observation.EMPTY and verified_empty_since is not None:
            self.since = min(self.since, verified_empty_since)
        elapsed = now - self.since
        if (self.event_id is None or self.vacated_at is not None) and state is Observation.OCCUPIED and center is not None:
            if elapsed == 0 or self.candidate_center is None:
                self.candidate_center = center
            elif sum((a-b)**2 for a,b in zip(center,self.candidate_center)) > .02:
                self.since, self.first_at, self.candidate_center = now, observed_at, center
                elapsed = 0

        if not self.armed:
            if state is Observation.EMPTY and elapsed >= ARM_SECONDS:
                self.armed = True
            return None
        if self.event_id is None:
            if state is Observation.OCCUPIED and elapsed >= START_SECONDS and not defer_start:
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
                return self._finish(self.vacated_at)
        return None

    def _finish(self, ended_at):
        event = CompletedSession(self.event_id, self.assignment_id, self.started_at, ended_at)
        self.event_id = self.started_at = self.vacated_at = None
        return event
