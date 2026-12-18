from datetime import datetime, timedelta, timezone
import unittest

from vision.session import ChairSession, Observation


class SessionTests(unittest.TestCase):
    def setUp(self):
        self.chair = ChairSession("assignment")
        self.epoch = datetime(2026, 1, 1, tzinfo=timezone.utc)

    def observe(self, state, now):
        return self.chair.observe(state, now, self.epoch + timedelta(seconds=now))

    def feed(self, state, first, last):
        for now in range(first, last):
            self.assertIsNone(self.observe(state, now))
        return self.observe(state, last)

    def test_session_uses_first_observation_times(self):
        self.feed(Observation.EMPTY, 0, 5)
        self.feed(Observation.OCCUPIED, 6, 30)
        self.assertIsNone(self.observe(Observation.OCCUPIED, 30.9))
        self.assertIsNone(self.chair.event_id)
        self.observe(Observation.OCCUPIED, 31)
        self.feed(Observation.EMPTY, 32, 76)
        self.assertIsNone(self.observe(Observation.EMPTY, 76.9))
        event = self.observe(Observation.EMPTY, 77)
        self.assertEqual(event.started_at, self.epoch + timedelta(seconds=6))
        self.assertEqual(event.ended_at, self.epoch + timedelta(seconds=32))
        self.assertIsNone(self.observe(Observation.EMPTY, 78))

    def test_short_gap_and_empty_period_preserve_active_session(self):
        self.feed(Observation.EMPTY, 0, 5)
        self.feed(Observation.OCCUPIED, 6, 31)
        event_id = self.chair.event_id
        self.feed(Observation.EMPTY, 32, 76)
        self.observe(Observation.UNKNOWN, 77)
        self.observe(Observation.EMPTY, 86)
        self.observe(Observation.OCCUPIED, 87)
        self.assertEqual(self.chair.event_id, event_id)

    def test_long_gap_requires_empty_chair(self):
        self.feed(Observation.EMPTY, 0, 5)
        self.feed(Observation.OCCUPIED, 6, 31)
        self.observe(Observation.UNKNOWN, 42)
        self.assertIsNone(self.chair.event_id)
        self.feed(Observation.OCCUPIED, 43, 75)
        self.assertFalse(self.chair.armed)

    def test_stale_frame_gap_breaks_start_streak(self):
        self.feed(Observation.EMPTY, 0, 5)
        self.feed(Observation.OCCUPIED, 6, 29)
        self.observe(Observation.OCCUPIED, 32)
        self.assertIsNone(self.chair.event_id)
        self.assertIsNone(ChairSession("other").event_id)
