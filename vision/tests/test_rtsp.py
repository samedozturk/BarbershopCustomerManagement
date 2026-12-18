from contextlib import closing
from fractions import Fraction
import re
from socketserver import StreamRequestHandler, TCPServer
from threading import Thread
import unittest

import av
import numpy as np

from vision.camera import CameraAddress, camera_address
from vision.rtsp import ANNEX_B, H264Units, frames, track_url


def rtp(payload, sequence, marker=True):
    return bytes([0x80, 96 | (128 if marker else 0)]) + sequence.to_bytes(2, "big") + b"\0" * 8 + payload


class RTSPTests(unittest.TestCase):
    def test_rejects_external_track_and_unspecified_path(self):
        with self.assertRaises(ValueError):
            track_url("rtsp://192.168.1.2:554/live", "rtsp://192.168.1.3:554/other", "192.168.1.2", 554)
        with self.assertRaises(ValueError):
            camera_address("rtsp://192.168.1.2", "192.168.1.0/24", {554})
        self.assertEqual(camera_address("rtsp://192.168.1.2/live", "192.168.1.0/24", {554}).port, 554)

    def test_reassembles_fragmented_nal_and_rejects_gaps(self):
        units = H264Units(96)
        self.assertIsNone(units.add(rtp(b"\x7c\x85abc", 1, False)))
        self.assertEqual(units.add(rtp(b"\x7c\x45def", 2)), ANNEX_B + b"\x65abcdef")
        units = H264Units(96)
        self.assertIsNone(units.add(rtp(b"\x7c\x85abc", 1, False)))
        self.assertIsNone(units.add(rtp(b"\x7c\x45def", 3)))

    def test_decodes_frame_from_interleaved_rtsp(self):
        encoder = av.CodecContext.create("libx264", "w")
        encoder.width, encoder.height = 64, 48
        encoder.pix_fmt = "yuv420p"
        encoder.time_base = Fraction(1, 25)
        encoder.options = {"tune": "zerolatency", "preset": "ultrafast"}
        frame = av.VideoFrame.from_ndarray(np.zeros((48, 64, 3), dtype=np.uint8), format="rgb24")
        packets = encoder.encode(frame) + encoder.encode(None)
        nals = [nal for packet in packets for nal in re.split(b"\x00\x00(?:\x00)?\x01", bytes(packet)) if nal]
        payload = b"\x78" + b"".join(len(nal).to_bytes(2, "big") + nal for nal in nals)
        packet = rtp(payload, 1)

        class Server(StreamRequestHandler):
            def handle(self):
                for expected in (b"DESCRIBE", b"SETUP", b"PLAY"):
                    request = self.rfile.readline()
                    if not request.startswith(expected + b" "):
                        return
                    fields = {}
                    while (line := self.rfile.readline()) not in (b"\r\n", b""):
                        key, _, value = line.partition(b":")
                        fields[key] = value.strip()
                    body = b""
                    extra = b""
                    if expected == b"DESCRIBE":
                        body = b"v=0\r\nm=video 0 RTP/AVP 96\r\na=rtpmap:96 H264/90000\r\na=control:trackID=0\r\n"
                    if expected == b"SETUP":
                        extra = b"Session: local\r\nTransport: RTP/AVP/TCP;unicast;interleaved=0-1\r\n"
                    self.wfile.write(b"RTSP/1.0 200 OK\r\nCSeq: " + fields[b"CSeq"] + b"\r\n" + extra +
                                     f"Content-Length: {len(body)}\r\n\r\n".encode() + body)
                self.wfile.write(b"$\0" + len(packet).to_bytes(2, "big") + packet)

        with TCPServer(("127.0.0.1", 0), Server) as server:
            thread = Thread(target=server.serve_forever, daemon=True)
            thread.start()
            try:
                with closing(frames(CameraAddress("127.0.0.1", server.server_address[1], "/live", "rtsp"), 3)) as source:
                    self.assertEqual(next(source).size, (64, 48))
            finally:
                server.shutdown()
                thread.join()
