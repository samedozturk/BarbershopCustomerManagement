from contextlib import closing
import fcntl
import logging
import os
from pathlib import Path
import signal
from threading import Event

from .delivery import Client, Outbox
from .worker import run


def main():
    logging.basicConfig(level=logging.INFO, format="%(levelname)s %(message)s")
    stop = Event()
    for sig in (signal.SIGINT, signal.SIGTERM):
        signal.signal(sig, lambda *_: stop.set())
    try:
        socket_path = Path(os.environ["VISION_SOCKET_PATH"])
        business = int(os.environ["VISION_BUSINESS_ID"])
        subnet = os.environ["VISION_CAMERA_CIDR"]
        ports = set(map(int, os.environ["VISION_CAMERA_PORTS"].split(",")))
        if business < 1 or not socket_path.is_absolute():
            raise ValueError
        lock = os.open(socket_path.parent / "worker.lock", os.O_CREAT | os.O_WRONLY | os.O_NOFOLLOW, 0o600)
        with closing(os.fdopen(lock, "w")) as worker_lock:
            fcntl.flock(worker_lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            outbox = Outbox(os.environ.get("VISION_OUTBOX_PATH") or socket_path.parent / "outbox.sqlite3", business)
            run(Client(socket_path, business), outbox, subnet, ports, os.environ.get("VISION_ROI_PATH"), stop)
    except (KeyError, OSError, ValueError):
        logging.error("vision_startup_failed")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
