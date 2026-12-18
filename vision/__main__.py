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
        default_socket = Path(__file__).resolve().parent / ".local" / "api.sock"
        socket_path = Path(os.environ.get("VISION_SOCKET_PATH") or default_socket)
        if not socket_path.is_absolute():
            raise ValueError
        socket_path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
        if socket_path.parent.stat().st_mode & 0o777 != 0o700:
            raise ValueError
        lock = os.open(socket_path.parent / "worker.lock", os.O_CREAT | os.O_WRONLY | os.O_NOFOLLOW, 0o600)
        with closing(os.fdopen(lock, "w")) as worker_lock:
            fcntl.flock(worker_lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            outbox = Outbox(os.environ.get("VISION_OUTBOX_PATH") or socket_path.parent / "outbox.sqlite3")
            run(Client(socket_path), outbox, os.environ.get("VISION_ROI_PATH"), stop)
    except (KeyError, OSError, ValueError):
        logging.error("vision_startup_failed")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
