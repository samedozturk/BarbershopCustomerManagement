"""Read H.264 carried as interleaved RTP on one pinned RTSP TCP connection."""
from base64 import b64decode
from contextlib import closing
from socket import create_connection
from time import monotonic
from urllib.parse import urljoin, urlsplit

import av

from .camera import valid_size

ANNEX_B = b"\x00\x00\x00\x01"
MAX_UNIT = 2 * 1024 * 1024


def exact(stream, size):
    data = stream.read(size)
    if len(data) != size:
        raise EOFError
    return data


def message(stream):
    first = exact(stream, 1)
    if first == b"$":
        channel, high, low = exact(stream, 3)
        return channel, exact(stream, high * 256 + low)
    status_line = first + stream.readline(4096)
    if not status_line.startswith(b"RTSP/1.0 ") or not status_line.endswith(b"\r\n"):
        raise ValueError("Invalid RTSP response")
    status = int(status_line.split()[1])
    headers = {}
    for _ in range(32):
        line = stream.readline(4096)
        if line == b"\r\n":
            size = int(headers.get("content-length", "0"))
            if not 0 <= size <= 65536:
                raise ValueError("Invalid RTSP response length")
            return None, (status, headers, exact(stream, size))
        name, separator, value = line.partition(b":")
        if not separator or not line.endswith(b"\r\n"):
            raise ValueError("Invalid RTSP header")
        headers[name.decode("ascii").lower()] = value.strip().decode("ascii")
    raise ValueError("Too many RTSP headers")


def h264_track(sdp):
    for section in sdp.decode("ascii").replace("\r", "").split("\nm=")[1:]:
        lines = section.splitlines()
        if not lines[0].startswith("video "):
            continue
        for line in lines[1:]:
            if line.startswith("a=rtpmap:") and line.split()[-1].upper() == "H264/90000":
                payload = int(line.split()[0].removeprefix("a=rtpmap:"))
                control = next((item[10:] for item in lines if item.startswith("a=control:")), None)
                if control is None or not 0 <= payload <= 127:
                    continue
                parameters = next((item.split(" ", 1)[1] for item in lines
                                   if item.startswith(f"a=fmtp:{payload} ")), "")
                attributes = dict(part.strip().split("=", 1) for part in parameters.split(";") if "=" in part)
                if attributes.get("packetization-mode", "0") not in ("0", "1"):
                    continue
                raw = attributes.get("sprop-parameter-sets")
                extra = b"".join(ANNEX_B + b64decode(part, validate=True) for part in raw.split(",")) if raw else b""
                return payload, control, extra
    raise ValueError("No supported H.264 track")


def track_url(base, control, host, port):
    target = urljoin(base.rstrip("/") + "/", control)
    parsed = urlsplit(target)
    if (parsed.scheme != "rtsp" or parsed.hostname != host or (parsed.port or 554) != port
            or parsed.username is not None or parsed.fragment
            or any(ord(char) <= 32 or ord(char) >= 127 for char in target)):
        raise ValueError("RTSP track must remain on the configured camera")
    return target


def rtp_payload(packet, payload):
    if len(packet) < 12 or packet[0] >> 6 != 2 or packet[1] & 127 != payload:
        return None
    offset = 12 + (packet[0] & 15) * 4
    end = len(packet)
    if packet[0] & 0x10:
        if offset + 4 > end:
            return None
        offset += 4 + 4 * int.from_bytes(packet[offset + 2:offset + 4], "big")
    if packet[0] & 0x20:
        padding = packet[-1]
        if padding == 0:
            return None
        end -= padding
    if offset >= end:
        return None
    return (int.from_bytes(packet[2:4], "big"), packet[4:8], bool(packet[1] & 128), packet[offset:end])


class H264Units:
    def __init__(self, payload):
        self.payload = payload
        self.timestamp = None
        self.sequence = None
        self.data = bytearray()
        self.fragment = False
        self.valid = True

    def add(self, packet):
        fields = rtp_payload(packet, self.payload)
        if fields is None:
            return None
        sequence, timestamp, marker, data = fields
        if timestamp != self.timestamp:
            self.timestamp = timestamp
            self.data.clear()
            self.fragment = False
            self.valid = True
        if self.sequence is not None and sequence != (self.sequence + 1) % 65536:
            self.valid = False
        self.sequence = sequence
        if self.valid:
            self.valid = self._append(data) and len(self.data) <= MAX_UNIT
            if not self.valid:
                self.data.clear()
        if marker:
            unit = bytes(self.data) if self.valid and not self.fragment and self.data else None
            self.data.clear()
            self.valid = False
            return unit
        return None

    def _append(self, payload):
        kind = payload[0] & 31
        if self.fragment and kind != 28:
            return False
        if 1 <= kind <= 23:
            self.data.extend(ANNEX_B + payload)
            return True
        if kind == 24:
            index = 1
            while index + 2 <= len(payload):
                length = int.from_bytes(payload[index:index + 2], "big")
                index += 2
                if length == 0 or index + length > len(payload):
                    return False
                self.data.extend(ANNEX_B + payload[index:index + length])
                index += length
            return index == len(payload)
        if kind == 28 and len(payload) > 2:
            start, end = bool(payload[1] & 128), bool(payload[1] & 64)
            if start == self.fragment or (start and end):
                return False
            if start:
                self.data.extend(ANNEX_B + bytes([(payload[0] & 224) | (payload[1] & 31)]))
            self.data.extend(payload[2:])
            self.fragment = not end
            return True
        return False


def frames(address, timeout):
    target = f"rtsp://{address.host}:{address.port}{address.path}"
    with closing(create_connection((address.host, address.port), timeout=timeout)) as connection, connection.makefile("rb") as stream:
        cseq = 0
        session = ""

        def send(method, uri, extra=""):
            nonlocal cseq
            cseq += 1
            headers = f"CSeq: {cseq}\r\n"
            if session:
                headers += f"Session: {session}\r\n"
            connection.sendall(f"{method} {uri} RTSP/1.0\r\n{headers}{extra}\r\n".encode("ascii"))

        def response():
            channel, reply = message(stream)
            if channel is not None:
                raise ValueError("Unexpected RTP before PLAY")
            status, headers, body = reply
            if status != 200 or headers.get("cseq") != str(cseq):
                raise ValueError("RTSP request refused")
            return headers, body

        send("DESCRIBE", target, "Accept: application/sdp\r\n")
        headers, sdp = response()
        payload, control, parameters = h264_track(sdp)
        track = track_url(headers.get("content-base", target), control, address.host, address.port)
        send("SETUP", track, "Transport: RTP/AVP/TCP;unicast;interleaved=0-1\r\n")
        headers, _ = response()
        session = headers["session"].split(";", 1)[0]
        transport = headers.get("transport", "").lower()
        if "rtp/avp/tcp" not in transport or "interleaved=0-1" not in transport:
            raise ValueError("RTSP TCP interleaving required")
        send("PLAY", target)
        response()

        codec = av.CodecContext.create("h264", "r")
        codec.options = {"max_pixels": str(1920 * 1088), "threads": "1"}
        if parameters:
            codec.extradata = parameters
        units = H264Units(payload)
        last_frame = last_keepalive = monotonic()
        while True:
            channel, packet = message(stream)
            now = monotonic()
            if now - last_frame >= timeout:
                raise TimeoutError
            if now - last_keepalive >= 15:
                send("OPTIONS", target)
                last_keepalive = now
            if channel != 0:
                continue
            unit = units.add(packet)
            if unit is None:
                continue
            try:
                decoded = codec.decode(av.Packet(unit))
            except av.error.FFmpegError as exc:
                if isinstance(exc, av.error.InvalidDataError):
                    continue
                raise OSError("RTSP video decoder failed") from exc
            for frame in decoded:
                if valid_size(frame.width, frame.height):
                    last_frame = monotonic()
                    yield frame.to_image()
