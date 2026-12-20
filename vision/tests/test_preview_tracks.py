from unittest import TestCase

from vision.preview_tracks import FaceTracks, face_roles


class PreviewTracksTest(TestCase):
    def test_numbers_follow_motion_across_order_changes_and_short_gaps(self):
        tracker = FaceTracks()
        left, right = (10, 20, 35, 42), (120, 20, 35, 42)
        first = tracker.update([left, right], 0)
        self.assertNotEqual(first[0].color, first[1].color)
        moved = tracker.update([(111, 20, 35, 42), (20, 20, 35, 42)], .4)
        self.assertEqual([t.box[0] for t in moved], [20, 111])
        self.assertEqual(tracker.update([], .8), [])
        returned = tracker.update([right, left], 1.2)
        self.assertEqual([(t.number, t.color) for t in first], [(t.number, t.color) for t in returned])
        self.assertGreater(tracker.update([left], 3)[0].number, 2)

    def test_roles_require_one_uncontested_face_per_body(self):
        a, b = (10, 15, 10, 14), (70, 15, 10, 14)
        tracks = FaceTracks().update([a, b], 0)
        bodies = {(0, 0, .4, 1): "staff", (.6, 0, 1, 1): "candidate"}
        self.assertEqual(face_roles(tracks, (100, 100), bodies), {a: "staff", b: "candidate"})
        self.assertEqual(face_roles(tracks, (100, 100), {(0, 0, 1, 1): "staff"}), {})
        self.assertEqual(face_roles(tracks, (100, 100), {}), {})

    def test_distinct_colors_in_crowd(self):
        faces = FaceTracks().update([(i*40, 15, 20, 30) for i in range(12)], 0)
        self.assertEqual(len({t.color for t in faces}), 12)
