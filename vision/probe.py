"""Measure camera connectivity independently of the API."""

import argparse
from collections import Counter
from math import isfinite
from os import environ
from time import monotonic, sleep

from .camera import TIMEOUT, CameraReader, camera_address


def main():
    parser = argparse.ArgumentParser(description="Measure a local IP Webcam stream.")
    parser.add_argument("--seconds", type=float, default=15)
    parser.add_argument("--sample-rate", type=int, choices=(2, 3), default=2)
    parser.add_argument("--detect", action="store_true", help="Measure chair occupancy with the installed model.")
    parser.add_argument("--preview", action="store_true", help="Show frames and the ROI in a local Tk window.")
    parser.add_argument("--roi", nargs=4, type=float, default=(0.25, 0.15, 0.75, 0.95))
    args = parser.parse_args()
    if not isfinite(args.seconds) or args.seconds <= 0:
        parser.error("--seconds must be finite and positive")
    try:
        ports = set(map(int, environ.get("VISION_CAMERA_PORTS", "8080").split(",")))
        address = camera_address(environ["VISION_CAMERA_URL"], environ["VISION_CAMERA_CIDR"], ports)
    except (KeyError, ValueError):
        parser.error("Set VISION_CAMERA_URL and VISION_CAMERA_CIDR to a private camera address and subnet.")

    counts = Counter()
    detector, window = None, None
    if args.detect or args.preview:
        from .detection import PersonDetector, validate_roi
        try:
            validate_roi(args.roi)
            if args.detect:
                detector = PersonDetector()
        except Exception:
            parser.error("Check ROI bounds and install the pinned vision models.")
    if args.preview:
        try:
            window = Preview(args.roi)
        except Exception:
            parser.error("Local preview requires Tk and an active display.")

    checked = last_number = 0
    max_age = 0.0
    started = monotonic()
    with CameraReader(address) as reader:
        tick = started
        while (remaining := args.seconds - (monotonic() - started)) > 0:
            tick = max(tick + 1 / args.sample_rate, monotonic())
            sleep(max(0.0, min(tick - monotonic(), remaining)))
            if window and not window.refresh():
                break
            frame, _, _ = reader.snapshot()
            if frame is not None and frame.number != last_number:
                age = monotonic() - frame.received_monotonic
                if age < TIMEOUT:
                    last_number = frame.number
                    checked += 1
                    max_age = max(max_age, age)
                    if detector:
                        import cv2
                        import numpy as np

                        bgr = cv2.cvtColor(np.asarray(frame.image), cv2.COLOR_RGB2BGR)
                        state, _ = detector.detect(bgr, args.roi)
                        counts[state.value] += 1
                    if window:
                        window.show(frame.image)
        _, received, errors = reader.snapshot()
        elapsed = monotonic() - started
    print(f"received={received} sampled={checked} sampled_fps={checked / elapsed:.2f} "
          f"max_sample_age_ms={max_age * 1000:.0f} connection_errors={errors}")
    if detector:
        print(f"empty={counts['empty']} occupied={counts['occupied']} unknown={counts['unknown']}")
    return 0 if checked else 1


class Preview:
    def __init__(self, roi):
        import tkinter as tk

        self.roi = roi
        self.root = tk.Tk()
        self.root.title("Yerel kamera ve koltuk alanı")
        self.label = tk.Label(self.root)
        self.label.pack()

    def refresh(self):
        from tkinter import TclError

        try:
            self.root.update()
            return self.root.winfo_exists()
        except TclError:
            return False

    def show(self, original):
        from PIL import ImageDraw, ImageTk

        image = original.copy()
        image.thumbnail((640, 480))
        x1, y1, x2, y2 = self.roi
        ImageDraw.Draw(image).rectangle(
            (x1 * image.width, y1 * image.height, x2 * image.width, y2 * image.height),
            outline="green", width=3,
        )
        self.picture = ImageTk.PhotoImage(image)
        self.label.configure(image=self.picture)


if __name__ == "__main__":
    raise SystemExit(main())
