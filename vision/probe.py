"""Measure camera connectivity independently of the API."""

import argparse
from math import isfinite
from os import environ
from time import monotonic, sleep

from .camera import TIMEOUT, CameraReader, camera_address


def main():
    parser = argparse.ArgumentParser(description="Measure a local IP Webcam MJPEG stream.")
    parser.add_argument("--seconds", type=float, default=15)
    parser.add_argument("--sample-rate", type=int, choices=(2, 3), default=2)
    args = parser.parse_args()
    if not isfinite(args.seconds) or args.seconds <= 0:
        parser.error("--seconds must be finite and positive")
    try:
        ports = set(map(int, environ.get("VISION_CAMERA_PORTS", "8080").split(",")))
        address = camera_address(environ["VISION_CAMERA_URL"], environ["VISION_CAMERA_CIDR"], ports)
    except (KeyError, ValueError):
        parser.error("Set VISION_CAMERA_URL and VISION_CAMERA_CIDR to a private HTTP camera address and subnet.")

    checked = last_number = 0
    max_age = 0.0
    started = monotonic()
    with CameraReader(address) as reader:
        while (remaining := args.seconds - (monotonic() - started)) > 0:
            sleep(min(1 / args.sample_rate, remaining))
            frame, _, _ = reader.snapshot()
            if frame is not None and frame.number != last_number:
                age = monotonic() - frame.received_monotonic
                if age < TIMEOUT:
                    last_number = frame.number
                    checked += 1
                    max_age = max(max_age, age)
        _, received, errors = reader.snapshot()
        elapsed = monotonic() - started
    print(f"received={received} sampled={checked} sampled_fps={checked / elapsed:.2f} "
          f"max_sample_age_ms={max_age * 1000:.0f} connection_errors={errors}")
    return 0 if checked else 1


if __name__ == "__main__":
    raise SystemExit(main())
