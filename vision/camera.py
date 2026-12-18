"""Read a local MJPEG camera without storing frames on disk."""

from dataclasses import dataclass
from datetime import datetime, timezone
from http.client import HTTPConnection, HTTPException
from io import BytesIO
from ipaddress import IPv4Address, IPv4Network
from threading import Event, Lock, Thread
from time import monotonic
from urllib.parse import urlsplit

from PIL import Image

TIMEOUT = 3  # Never use an older frame for observations or preview.
READ_TIMEOUT = 5  # Allow brief Wi-Fi stalls before reopening the stream.
MAX_JPEG_BYTES = 2 * 1024 * 1024
PRIVATE_NETWORKS = tuple(map(IPv4Network, ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16")))


@dataclass(frozen=True)
class CameraAddress:
    host: str
    port: int
    path: str
    scheme: str = "http"


def camera_address(url):
    if any(char.isspace() or not 32 <= ord(char) < 127 for char in url):
        raise ValueError("Invalid camera address")
    parsed = urlsplit(url if "://" in url else "http://" + url)
    host = IPv4Address(parsed.hostname or "")
    port = parsed.port
    if port is None:
        port = {"http": 80, "rtsp": 554}.get(parsed.scheme, 0) if "://" in url else 8080
    path = parsed.path or "/video"
    if (
        parsed.scheme not in ("http", "rtsp") or parsed.username is not None
        or (parsed.scheme == "rtsp" and parsed.path in ("", "/"))
        or "?" in url or "#" in url or "%" in path or "\\" in path
        or path.startswith("//") or {"..", "."}.intersection(path.split("/"))
        or not any(host in private for private in PRIVATE_NETWORKS)
        or parsed.netloc.endswith(":")
        or not 1 <= port <= 65535
    ):
        raise ValueError("Invalid camera address")
    return CameraAddress(str(host), port, path, parsed.scheme)


def valid_size(width, height):
    return max(width, height) <= 1920 and min(width, height) <= 1080


def jpeg_frames(response, clock=monotonic):
    buffer = bytearray()
    last_frame = clock()
    while chunk := response.read1(16 * 1024):
        if clock() - last_frame >= READ_TIMEOUT:
            raise TimeoutError
        buffer.extend(chunk)
        while buffer:
            start = buffer.find(b"\xff\xd8")
            if start < 0:
                del buffer[:max(0, len(buffer) - 1)]
                break
            del buffer[:start]
            end = buffer.find(b"\xff\xd9", 2)
            if end < 0:
                if len(buffer) > MAX_JPEG_BYTES:
                    del buffer[:2]
                    continue
                break
            end += 2
            # On a truncated frame, try the next SOI if decoding fails.
            if end <= MAX_JPEG_BYTES:
                try:
                    with Image.open(BytesIO(buffer[:end]), formats=["JPEG"]) as image:
                        if valid_size(image.width, image.height):
                            frame = image.convert("RGB")
                            last_frame = clock()
                            del buffer[:end]
                            yield frame
                            continue
                except (OSError, ValueError, Image.DecompressionBombError):
                    pass
            next_start = buffer.find(b"\xff\xd8", 2, end)
            del buffer[:next_start if next_start >= 0 else end]


@dataclass(frozen=True)
class Frame:
    number: int
    received_at: datetime
    received_monotonic: float
    image: Image.Image


class CameraReader:
    def __init__(self, address):
        self.address = address
        self.stop = Event()
        self.lock = Lock()
        self.thread = Thread(target=self._run, daemon=True)
        self.latest = None
        self.received = 0
        self.errors = 0

    def __enter__(self):
        self.thread.start()
        return self

    def __exit__(self, *_):
        self.stop.set()
        self.thread.join(READ_TIMEOUT + 1)

    def snapshot(self):
        with self.lock:
            return self.latest, self.received, self.errors

    def _stream(self):
        address = self.address
        if address.scheme == "rtsp":
            from .rtsp import frames
            yield from frames(address, READ_TIMEOUT)
            return
        connection = HTTPConnection(address.host, address.port, timeout=TIMEOUT)
        try:
            connection.request("GET", address.path, headers={"Accept": "multipart/x-mixed-replace"})
            connection.sock.settimeout(READ_TIMEOUT)
            with connection.getresponse() as response:
                if response.status != 200 or response.headers.get_content_type() != "multipart/x-mixed-replace":
                    raise ValueError("Invalid camera response")
                yield from jpeg_frames(response)
        finally:
            connection.close()

    def _run(self):
        from contextlib import closing

        delay = 0.25
        while not self.stop.is_set():
            try:
                with closing(self._stream()) as stream:
                    for image in stream:
                        if self.stop.is_set():
                            return
                        with self.lock:
                            self.received += 1
                            self.latest = Frame(self.received, datetime.now(timezone.utc), monotonic(), image)
                        delay = 0.25
            except (EOFError, KeyError, OSError, HTTPException, ValueError):
                pass
            finally:
                with self.lock:
                    self.latest = None
                    if not self.stop.is_set():
                        self.errors += 1
            self.stop.wait(delay)
            delay = min(delay * 2, 4)
