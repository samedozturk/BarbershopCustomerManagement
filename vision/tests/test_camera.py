from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from io import BytesIO
from threading import Event, Thread
from time import monotonic
import unittest

from PIL import Image

from vision.camera import MAX_JPEG_BYTES, READ_TIMEOUT, CameraAddress, CameraReader, camera_address, jpeg_frames


def jpeg(color, size=(32, 24)):
    output = BytesIO()
    Image.new("RGB", size, color).save(output, format="JPEG")
    return output.getvalue()


class CameraTests(unittest.TestCase):
    def test_camera_address(self):
        self.assertEqual(camera_address("10.11.12.13:9412").port, 9412)
        self.assertEqual(camera_address("172.16.2.1").port, 8080)
        self.assertEqual(
            camera_address("192.168.1.50"),
            CameraAddress("192.168.1.50", 8080, "/video"),
        )
        for url in (
            "127.0.0.1", "169.254.1.1", "example.com", "8.8.8.8",
            "http://user@192.168.1.50:8080/video", "http://192.168.1.50:0/video",
            "http://192.168.1.50:8080/../video", "http://192.168.1.50:8080/video?",
        ):
            with self.subTest(url=url), self.assertRaises(ValueError):
                camera_address(url)

    def test_decode_rejects_corrupt_and_oversized_frames(self):
        valid = jpeg("green")
        stream = BytesIO(b"headers\r\n\xff\xd8broken\xff\xd9" + jpeg("red", (1921, 24)) + valid)
        self.assertEqual([frame.size for frame in jpeg_frames(stream)], [(32, 24)])

    def test_decode_recovers_after_truncated_frame(self):
        stream = BytesIO(jpeg("red")[:100] + jpeg("green"))
        self.assertEqual(len(list(jpeg_frames(stream))), 1)

    def test_decode_recovers_after_frame_exceeds_byte_limit(self):
        stream = BytesIO(b"\xff\xd8" + b"x" * MAX_JPEG_BYTES + jpeg("green"))
        self.assertEqual(len(list(jpeg_frames(stream))), 1)

    def test_portrait_frame_survives_brief_wifi_stall(self):
        times = iter((0, 3.5, 3.5))
        stream = BytesIO(jpeg("green", (720, 1280)))
        self.assertEqual(next(jpeg_frames(stream, clock=lambda: next(times))).size, (720, 1280))

    def test_garbage_stream_times_out(self):
        times = iter((0, READ_TIMEOUT))
        with self.assertRaises(TimeoutError):
            list(jpeg_frames(BytesIO(b"garbage"), clock=lambda: next(times)))

    def test_http_reader_publishes_and_clears_frame(self):
        release = Event()
        release_retry = Event()
        first_request = Event()
        sample = jpeg("green")

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *_):
                pass

            def do_GET(self):
                self.send_response(200)
                self.send_header("Content-Type", "multipart/x-mixed-replace; boundary=frame")
                self.end_headers()
                self.wfile.write(b"--frame\r\nContent-Type: image/jpeg\r\n\r\n" + sample)
                if first_request.is_set():
                    release_retry.wait(3)
                else:
                    first_request.set()
                    release.wait(3)

        with ThreadingHTTPServer(("127.0.0.1", 0), Handler) as server:
            thread = Thread(target=server.serve_forever, daemon=True)
            thread.start()
            try:
                with CameraReader(CameraAddress("127.0.0.1", server.server_port, "/video")) as reader:
                    self.assertTrue(self.wait_until(lambda: reader.snapshot()[0] is not None))
                    frame, received, errors = reader.snapshot()
                    self.assertEqual((frame.number, received, errors), (1, 1, 0))
                    release.set()
                    self.assertTrue(self.wait_until(lambda: reader.snapshot()[2] > 0))
                    self.assertIsNone(reader.snapshot()[0])
                    self.assertTrue(self.wait_until(lambda: reader.snapshot()[1] == 2))
                    self.assertEqual(reader.snapshot()[0].number, 2)
                    release_retry.set()
            finally:
                release.set()
                release_retry.set()
                server.shutdown()
                thread.join()

    @staticmethod
    def wait_until(predicate):
        pause = Event()
        end = monotonic() + 2
        while monotonic() < end:
            if predicate():
                return True
            pause.wait(0.01)
        return False
