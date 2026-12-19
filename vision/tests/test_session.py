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

    def test_return_does_not_continue_before_identity_vote(self):
        self.feed(Observation.EMPTY, 0, 5)
        self.feed(Observation.OCCUPIED, 6, 31)
        event_id = self.chair.event_id
        self.feed(Observation.EMPTY, 32, 70)
        for now in range(71, 76):
            self.assertIsNone(self.chair.observe(Observation.OCCUPIED, now,
                                                self.epoch + timedelta(seconds=now), identity=None))
        self.assertIsNotNone(self.chair.vacated_at)
        self.chair.observe(Observation.OCCUPIED, 76, self.epoch + timedelta(seconds=76), identity="same")
        self.assertIsNone(self.chair.vacated_at)
        self.assertEqual(self.chair.event_id, event_id)

    def test_different_and_uncertain_returns_end_at_original_boundary(self):
        for answer, delay in (("different", 5), (None, 25)):
            with self.subTest(answer=answer):
                self.chair.reset()
                self.feed(Observation.EMPTY, 0, 5)
                self.feed(Observation.OCCUPIED, 6, 31)
                first = self.chair.event_id
                self.feed(Observation.EMPTY, 32, 43)
                for now in range(44, 44 + delay):
                    self.assertIsNone(self.chair.observe(Observation.OCCUPIED, now,
                                                        self.epoch + timedelta(seconds=now), identity=answer))
                event = self.chair.observe(Observation.OCCUPIED, 44 + delay,
                                           self.epoch + timedelta(seconds=44+delay), identity=answer)
                self.assertEqual(event.event_id, first)
                self.assertEqual(event.ended_at, self.epoch + timedelta(seconds=32))
                self.assertEqual(event.review, answer is None)
                self.observe(Observation.OCCUPIED, 70 if answer is None else 50)
                if answer is not None:
                    self.feed(Observation.OCCUPIED, 51, 69)
                self.assertNotEqual(self.chair.event_id, first)
                self.assertEqual(self.chair.started_at, self.epoch + timedelta(seconds=44))

    def test_start_timer_resets_when_body_track_changes(self):
        for tick in range(11):
            self.observe(Observation.EMPTY, tick / 2)
        for tick in range(12, 42):
            self.observe(Observation.OCCUPIED, tick / 2)
        for tick in range(42, 92):
            now = tick / 2
            self.chair.observe(Observation.OCCUPIED, now, self.epoch + timedelta(seconds=now),
                               track_changed=tick == 42)
            self.assertIsNone(self.chair.event_id)
        self.observe(Observation.OCCUPIED, 46)
        self.assertEqual(self.chair.started_at, self.epoch + timedelta(seconds=21))

    def test_short_occlusion_pauses_arming(self):
        self.feed(Observation.EMPTY, 0, 3)
        self.observe(Observation.UNKNOWN, 3.5)
        for now in (4, 4.5, 5, 5.49):
            self.observe(Observation.EMPTY, now)
            self.assertFalse(self.chair.armed)
        self.observe(Observation.EMPTY, 5.5)
        self.assertTrue(self.chair.armed)

    def test_late_vote_can_confirm_a_return_that_started_before_deadline(self):
        self.feed(Observation.EMPTY, 0, 5)
        self.feed(Observation.OCCUPIED, 6, 31)
        original = self.chair.event_id
        self.feed(Observation.EMPTY, 32, 75)
        for now in (76, 77, 78):
            self.observe(Observation.OCCUPIED, now)
            self.assertIsNotNone(self.chair.vacated_at)
        self.chair.observe(Observation.OCCUPIED, 79, self.epoch + timedelta(seconds=79), identity="same")
        self.assertIsNone(self.chair.vacated_at)
        self.assertEqual(self.chair.event_id, original)
