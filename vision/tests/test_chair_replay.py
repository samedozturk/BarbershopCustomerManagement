"""2 Hz camera replays. Only the detector, encoder and remote API are stubbed."""
from datetime import datetime, timedelta, timezone
from unittest import TestCase
from unittest.mock import Mock, patch

from PIL import Image

from vision.camera import Frame
from vision.delivery import APIError
from vision.detection import (DEFAULT_ROI, FaceEncoder, chair_observation,
                              continues_body_track)
from vision.service_evidence import ServiceEvidence
from vision.session import Observation
from vision.worker import CameraTask

NEAR = (.29, .12, .71, .96)
FAR = (.39, .18, .61, .72)
STANDING = (.36, .05, .64, .96)
CUSTOMER = [1., 0.]
OTHER = [0., 1.]


class ChairReplay(TestCase):
    def setUp(self):
        camera = dict(business_id=1, assignment_id="chair", camera_key="cam")
        with patch("vision.worker.Thread"):
            self.task = CameraTask(camera, None, DEFAULT_ROI, Mock(), Mock(), Mock(), Mock())
        self.time = datetime.now(timezone.utc)
        self.image = Image.new("RGB", (400, 400))
        self.tick = 0
        self.events = []

    def play(self, seconds, boxes, vector=CUSTOMER, faces=(), employee=False):
        task = self.task
        task.detector.person_boxes.return_value = boxes
        task.models.locate.return_value = faces
        task.models.encode.return_value = ((100, .95, vector), None) if vector else (None, "no_face")
        candidate = None if employee else 1 if vector == CUSTOMER else 2
        task.client.request.return_value = dict(suggested_customer_id=candidate, employee_match=employee)
        for _ in range(int(seconds*2)):
            now = self.tick/2
            frame = Frame(self.tick, self.time+timedelta(seconds=now), now, self.image)
            task._observe(frame if boxes is not None else None, now, task.detector)
            if task.pending:
                self.events.append((task.pending, task.pending_samples))
                task.pending = task.pending_samples = None
            self.tick += 1

    def test_first_guest_still_starts_and_collects_samples_without_barber(self):
        self.task.client.request.side_effect = lambda *args, **kwargs: dict(suggested_customer_id=None)
        self.play(6, [])
        self.play(25, [NEAR])
        self.assertIsNone(self.task.machine.event_id)
        self.play(.5, [NEAR])
        self.assertIsNotNone(self.task.machine.event_id)
        self.play(46, [])
        event, samples = self.events[0]
        self.assertEqual(event["service_score"], 50)
        self.assertEqual(event["match_reason"], "no_match")
        self.assertEqual(len(samples[1]["embeddings"]), 3)

    def test_upright_short_session_keeps_face_matching_and_resets_evidence(self):
        upright = (.34, .08, .66, .94)
        self.task.client.request.side_effect = lambda *args, **kwargs: dict(suggested_customer_id=None)
        self.play(6, [])
        self.play(90, [upright])
        self.play(46, [])
        self.assertEqual(self.events[0][0]["service_score"], 25)
        self.assertIsNotNone(self.events[0][1])
        self.task.client.request.side_effect = None
        self.play(80, [upright], OTHER)
        self.play(46, [])
        self.assertGreater(self.events[1][0]["service_score"], 50)
        self.assertEqual(self.events[1][0]["suggested_customer_id"], 2)

    def test_evidence_requires_repeated_observations_and_rewards_nearby_activity(self):
        upright = (.34, .08, .66, .94)
        staff = (.10, .15, .32, .96)
        evidence = ServiceEvidence()
        evidence.observe(upright, [upright], None)
        self.assertIsNone(evidence.score(100, False))
        for i in range(100):
            neighbor = (.10 + .03*(i%2), .15, .32 + .03*(i%2), .96)
            evidence.observe(upright, [upright, neighbor], staff if i < 2 else None)
        self.assertEqual(evidence.staff, 2)
        self.assertGreater(evidence.moving, 3)
        self.assertGreater(evidence.score(100, False), 50)

    def test_waiting_person_stays_before_during_and_after_service(self):
        self.play(40, [FAR, STANDING], OTHER)
        self.assertTrue(self.task.machine.armed)
        self.assertIsNone(self.task.machine.event_id)
        self.task.models.encode.assert_not_called()
        self.play(25, [STANDING, NEAR, FAR])
        self.assertIsNone(self.task.machine.event_id)
        self.play(.5, [NEAR, FAR])
        self.assertIsNotNone(self.task.machine.event_id)
        self.play(45, [FAR], OTHER)
        self.assertFalse(self.events)
        self.play(30, [FAR], OTHER)
        self.assertEqual(len(self.events), 1)
        event, samples = self.events[0]
        self.assertEqual(event["suggested_customer_id"], 1)
        self.assertEqual(samples[1]["embeddings"], [CUSTOMER]*3)
        self.assertEqual(event["started_at"], (self.time+timedelta(seconds=40)).isoformat())
        self.assertEqual(event["ended_at"], (self.time+timedelta(seconds=65.5)).isoformat())

    def test_later_angles_improve_guest_profile_without_replacing_anchors(self):
        self.play(6, [])
        anchor = [1., 0., 0.]
        self.play(28, [NEAR], anchor)
        for view in ([.94, .341, 0.], [.94, -.341, 0.], [.8, 0., .6], [0., 1., 0.]):
            self.play(2, [NEAR], view)
        self.play(46, [])
        vectors = self.events[0][1][1]["embeddings"]
        self.assertEqual(vectors[:3], [anchor] * 3)
        self.assertEqual(len(vectors), 5)
        self.assertIn([.8, 0., .6], vectors)
        self.assertNotIn([0., 1., 0.], vectors)

    def test_five_minute_break_with_three_minutes_at_mirror(self):
        self.play(6, [])
        self.play(30, [NEAR])
        self.play(60, [])
        first = self.events[0][0]["event_id"]
        self.play(180, [NEAR], OTHER)
        self.play(60, [])
        mirror = self.events[1][0]
        self.assertNotIn("previous_event_id", mirror)
        self.assertEqual(mirror["suggested_customer_id"], 2)
        self.play(28, [NEAR])
        self.assertEqual(self.task.return_hold, (first, self.task.machine.event_id))
        holds = [call.args[2] for call in self.task.client.request.call_args_list
                 if call.args[1].endswith("/hold-return")]
        self.assertEqual(holds[0]["intervening_events"], [mirror["event_id"]])
        self.play(46, [])
        self.assertEqual(len(self.events), 3)
        self.assertEqual(self.events[2][0]["previous_event_id"], first)
        self.assertEqual(self.events[2][0]["suggested_customer_id"], 1)

    def test_mirror_occupant_arrives_before_the_first_45_seconds(self):
        self.play(6, [])
        self.play(30, [NEAR])
        self.play(10, [])
        self.play(180, [NEAR], OTHER)
        self.play(110, [])
        self.assertEqual(len(self.events), 2)
        self.play(30, [NEAR])
        self.assertEqual(self.task.return_hold, (self.events[0][0]["event_id"], self.task.machine.event_id))

    def test_late_face_after_fifteen_minute_boundary_uses_arrival(self):
        self.play(6, [])
        self.play(30, [NEAR])
        self.play(46, [])
        self.play(854, [])
        self.play(50, [NEAR], None)
        self.assertIsNone(self.task.return_hold)
        self.play(5, [NEAR])
        self.assertEqual(self.task.return_hold, (self.events[0][0]["event_id"], self.task.machine.event_id))

    def test_return_after_fifteen_minutes_stays_separate(self):
        self.play(6, [])
        self.play(30, [NEAR])
        self.play(46, [])
        self.play(855, [])
        self.play(30, [NEAR])
        self.assertIsNone(self.task.return_hold)
        self.assertFalse(self.task.recent_sessions)

    def test_long_camera_outage_forgets_return_evidence(self):
        self.play(6, [])
        self.play(30, [NEAR])
        self.play(60, [])
        self.play(12, None)
        self.play(6, [])
        self.play(30, [NEAR])
        self.assertIsNone(self.task.return_hold)
        self.assertFalse(self.task.recent_sessions)

    def test_rejected_return_is_not_retried_or_sent_as_merged(self):
        self.play(6, [])
        self.play(30, [NEAR])
        self.play(60, [])
        def unavailable(method, path, data, **kwargs):
            if path.endswith("/hold-return"):
                raise APIError(409)
            return dict(suggested_customer_id=1, employee_match=False)
        self.task.client.request.side_effect = unavailable
        self.play(40, [NEAR])
        self.play(46, [])
        self.assertEqual(len(self.events), 2)
        self.assertNotIn("previous_event_id", self.events[1][0])
        self.assertEqual(sum(call.args[1].endswith("/hold-return")
                             for call in self.task.client.request.call_args_list), 1)

    def test_unknown_intervening_guest_blocks_automatic_return(self):
        self.play(6, [])
        self.play(30, [NEAR])
        self.play(60, [])
        self.play(60, [NEAR], None)
        self.play(60, [])
        self.play(30, [NEAR])
        self.assertIsNone(self.task.return_hold)

    def test_small_background_face_and_near_partial_body(self):
        self.play(36, [(.34, .20, .66, .82)], OTHER, [(190, 100, 20, 24)])
        self.assertTrue(self.task.machine.armed)
        self.task.models.encode.assert_not_called()
        self.play(28, [(.32, .32, .68, .69)], CUSTOMER, [(165, 135, 70, 80)])
        self.assertIsNotNone(self.task.machine.event_id)
        self.assertLessEqual(self.task.models.locate.call_count, 64)

    def test_same_box_swap_near_deadline_never_combines_start_times(self):
        self.play(6, [])
        self.play(24, [NEAR])
        self.play(10, [NEAR], OTHER)
        self.assertIsNone(self.task.machine.event_id)
        self.play(22, [NEAR], OTHER)
        self.assertEqual(self.task.suggestion, 2)
        self.assertGreaterEqual(self.task.machine.started_at, self.time+timedelta(seconds=30))
        self.assertEqual(self.task.identity.reference, [OTHER]*3)

    def test_customer_replacing_employee_at_start_does_not_finish_empty_timer(self):
        self.play(5, [NEAR], employee=True)
        self.assertFalse(self.task.machine.armed)
        self.play(8, [NEAR], OTHER)
        self.assertFalse(self.task.machine.armed)
        self.play(6, [])
        self.assertTrue(self.task.machine.armed)

    def test_missed_employee_matches_during_startup_keep_verified_track(self):
        self.play(3, [NEAR], employee=True)
        self.play(2.5, [NEAR])
        self.assertTrue(self.task.machine.armed)
        self.assertIsNone(self.task.machine.event_id)

    def test_employee_missed_matches_and_track_gaps_do_not_start_countdown(self):
        self.play(9, [NEAR], employee=True)
        self.assertTrue(self.task.machine.armed)
        for boxes in ([NEAR], [], None):
            self.play(1, boxes, None)
            self.play(9, [NEAR], None)
            # The backend now misses the same staff face, even suggesting a customer.
            self.play(32, [NEAR], CUSTOMER)
            self.assertIsNone(self.task.machine.event_id)
            self.assertNotEqual(self.task.machine.streak, Observation.OCCUPIED)
            self.assertFalse(self.task.identity.reference)
            self.assertFalse(self.task.matches)
        self.play(2, [NEAR], OTHER)
        self.assertNotEqual(self.task.machine.streak, Observation.OCCUPIED)
        self.play(29, [NEAR], OTHER)
        self.assertIsNotNone(self.task.machine.event_id)
        self.assertEqual(self.task.suggestion, 2)

    def test_employee_leaving_clears_guard_for_faceless_customer(self):
        self.play(10, [NEAR], employee=True)
        self.play(6, [])
        self.play(28, [NEAR], None)
        self.assertIsNotNone(self.task.machine.event_id)

    def test_late_employee_confirmation_discards_only_false_service(self):
        self.play(6, [])
        self.play(28, [NEAR])
        first = self.task.machine.event_id
        self.assertIsNotNone(first)
        self.play(2, [NEAR], employee=True)
        self.assertEqual(first, self.task.machine.event_id)
        self.play(2, [NEAR], employee=True)
        self.assertIsNone(self.task.machine.event_id)
        self.assertEqual(self.task.live[1:3], ("empty", 0))
        self.assertFalse(self.task.identity.reference)
        self.assertIsNone(self.task.suggestion)
        self.play(50, [])
        self.assertFalse(self.events)
        self.play(28, [NEAR], OTHER)
        self.play(46, [])
        self.assertEqual(len(self.events), 1)
        self.assertEqual(self.events[0][0]["suggested_customer_id"], 2)

    def test_local_opening_faces_survive_match_outage(self):
        self.play(6, [])
        self.task.client.request.side_effect = APIError(503)
        self.play(27, [NEAR])
        self.assertIsNotNone(self.task.machine.event_id)
        self.assertFalse(self.task.identity.reference)
        self.task.client.request.side_effect = None
        self.play(5, [NEAR], employee=True)
        self.assertIsNone(self.task.machine.event_id)
        self.assertFalse(self.events)

    def test_staff_covering_same_box_cannot_replace_opening_evidence(self):
        self.play(6, [])
        self.play(27, [NEAR], None)
        first = self.task.machine.event_id
        self.assertIsNotNone(first)
        self.play(4, [NEAR], OTHER)
        self.play(12, [NEAR], OTHER, employee=True)
        self.assertEqual(first, self.task.machine.event_id)
        self.assertFalse(self.events)

    def test_employee_in_same_box_preserves_known_customer(self):
        self.play(6, [])
        self.play(27, [NEAR])
        first = self.task.machine.event_id
        self.play(50, [NEAR], OTHER, employee=True)
        self.play(10, [NEAR])
        self.assertEqual(first, self.task.machine.event_id)
        self.assertIsNone(self.task.machine.vacated_at)
        self.play(46, [])
        self.assertEqual(len(self.events), 1)
        self.assertEqual(self.events[0][0]["event_id"], first)

    def test_employee_and_short_outage_do_not_replace_customer(self):
        self.play(6, [])
        self.play(27, [NEAR])
        first = self.task.machine.event_id
        self.play(4, None)
        self.play(15, [NEAR], OTHER, employee=True)
        self.play(10, [NEAR])
        self.assertEqual(first, self.task.machine.event_id)
        self.assertIsNone(self.task.machine.vacated_at)
        self.assertEqual(self.task.identity.reference, [CUSTOMER]*3)
        self.assertFalse(self.events)

    def test_hidden_face_and_short_passer_do_not_split_service(self):
        self.play(6, [])
        self.play(27, [NEAR])
        first = self.task.machine.event_id
        self.play(60, [NEAR], None)
        self.play(2, [NEAR], OTHER)
        self.play(10, [NEAR])
        self.assertEqual(first, self.task.machine.event_id)
        self.assertFalse(self.events)

    def test_face_shared_by_two_bodies_is_not_encoded(self):
        encoder = FaceEncoder.__new__(FaceEncoder)
        encoder.phone_scan = False
        image = Mock(shape=(400, 400, 3))
        self.assertEqual(encoder.encode(image, NEAR, DEFAULT_ROI, faces=[(165, 90, 90, 95)],
                                        boxes=[NEAR, FAR]), (None, "ambiguous_face"))

    def test_equal_candidates_and_scale_jump(self):
        left, right = (.26, .18, .56, .92), (.44, .18, .74, .92)
        self.assertEqual(chair_observation([left, right], DEFAULT_ROI), (Observation.UNKNOWN, None))
        self.assertFalse(continues_body_track(FAR, NEAR))
        self.assertEqual(chair_observation([NEAR, FAR], DEFAULT_ROI, FAR), (Observation.OCCUPIED, NEAR))

    def test_partial_torso_remains_visible_under_towel(self):
        partial = (.32, .32, .68, .69)
        self.play(6, [])
        self.play(28, [partial], CUSTOMER, [(165, 135, 70, 80)])
        first = self.task.machine.event_id
        self.assertIsNotNone(first)
        self.play(55, [partial], None)
        self.assertEqual(self.task.machine.event_id, first)
        self.play(46, [])
        self.assertEqual(len(self.events), 1)

    def test_moving_person_cannot_accumulate_time_across_chair(self):
        self.play(6, [])
        for i in range(40):
            x = .12 + i*.01
            self.play(1, [(x, .12, x+.36, .96)])
        self.assertIsNone(self.task.machine.event_id)
        self.play(26, [NEAR])
        self.assertIsNotNone(self.task.machine.event_id)

    def test_late_outlier_does_not_freeze_start_when_face_is_covered(self):
        self.play(6, [])
        self.play(24, [NEAR])
        self.play(1, [NEAR], OTHER)
        self.play(6, [NEAR], None)
        self.assertIsNotNone(self.task.machine.event_id)
        self.assertEqual(self.task.identity.reference, [CUSTOMER]*3)
        self.assertEqual(self.task.suggestion, 1)

    def test_clipped_torso_and_background_head(self):
        self.assertEqual(chair_observation([(-.1, -.1, 1.1, 1.1)], DEFAULT_ROI),
                         (Observation.OCCUPIED, (0, 0, 1, 1)))
        self.assertEqual(chair_observation([(.3, .15, .7, .44)], DEFAULT_ROI),
                         (Observation.EMPTY, None))

    def test_customer_retains_priority_when_another_person_walks_behind(self):
        self.play(6, [])
        self.play(15, [NEAR])
        self.play(15, [(.47, .2, .8, .9), NEAR])
        self.assertEqual(self.task.last_body, NEAR)
        self.assertIsNotNone(self.task.machine.event_id)
        self.assertEqual(self.task.suggestion, 1)

    def test_two_similar_candidates_never_start_by_guessing(self):
        self.play(6, [])
        self.play(40, [(.26, .18, .56, .92), (.44, .18, .74, .92)])
        self.assertIsNone(self.task.machine.event_id)
        self.assertFalse(self.task.identity.reference)
        self.task.models.encode.assert_not_called()

    def test_return_while_waiting_person_stays_in_background(self):
        self.play(6, [FAR])
        self.play(30, [NEAR, FAR])
        first = self.task.machine.event_id
        self.play(40, [FAR], OTHER)
        self.play(12, [FAR, NEAR])
        self.assertIsNotNone(first)
        self.assertEqual(first, self.task.machine.event_id)
        self.assertIsNone(self.task.machine.vacated_at)
        self.assertFalse(self.events)

    def test_live_summary_only_sends_candidate_while_active(self):
        from vision.worker import publish_status
        self.play(6, [])
        self.assertEqual(self.task.live[1:3], ("empty", 0))
        self.play(5, [NEAR])
        self.assertEqual(self.task.live[1:3], ("starting", 0))
        self.play(22, [NEAR])
        self.assertEqual(self.task.live[1:3], ("active", 26))
        client = Mock()
        publish_status(client, {self.task.key: self.task}, self.tick/2)
        self.assertEqual(client.request.call_args.args[2]["suggested_customer_id"], 1)
        self.play(2, [])
        self.assertEqual(self.task.live[1:3], ("break", 27))
        client = Mock()
        publish_status(client, {self.task.key: self.task}, self.tick/2)
        client.request.assert_called_once_with("POST", "/v1/chair-status",
            {"assignment_id": "chair", "state": "break", "seconds": 27}, business=1)
        publish_status(client, {self.task.key: self.task}, self.tick/2+5)
        self.assertEqual(client.request.call_args.args[2]["state"], "offline")

    def test_live_status_failure_does_not_block_another_business(self):
        from vision.worker import publish_status
        from vision.delivery import APIError
        client = Mock()
        client.request.side_effect = [APIError(503), {}]
        publish_status(client, {(1, "a"): self.task, (2, "b"): self.task}, 1)
        self.assertEqual(client.request.call_count, 2)
        self.assertEqual(client.request.call_args.kwargs["business"], 2)
