"""Waits on a signal for the Python tooling tests (block TB2b, docs/plans/2026-12-29-tb2b-python-waits-on-signals.md).

A test never sleeps before checking a state (TB1's rule, docs/engineering-principles.md § 0 point 5): it waits on
the signal that says the state is reached, under a bound that is a liveness bound (a `timeout=` the census sees,
handed to the ledger by transfer T1 in a converted file, declared in testdata/clock-bounds.json in this module's own
tests). Three signals cover the tooling tests:

- a process's exit, through a pidfd (`os.pidfd_open`, Linux >= 5.3): the kernel marks it readable when the process
  terminates, for a child or any other process (pidfd_open(2); psutil >= 7 waits this way);
- a line on a FIFO the command writes when it reaches the state (`echo > "$fifo"`): the test opens the FIFO
  read-write and non-blocking before starting the command, so neither side ever blocks on the open and the read
  end never reports an end of file while the test waits (Linux keeps a FIFO opened O_RDWR as its own writer, fifo(7));
- a `threading.Event` set by another thread of the test.

Imported by tests only (`*_test.py`, `gate-selftest.py`), never by a script a gate runs.
"""
import os
import select
import threading


def pidfd(pid: int) -> int | None:
    """A file descriptor on the process `pid`, readable once it has exited; None when it is already gone (reaped)."""
    try:
        return os.pidfd_open(pid)
    except ProcessLookupError:
        return None


def wait_exit(pid: int, *, timeout: float, what: str = "") -> None:
    """Returns once the process `pid` has exited (at once when it already has); TimeoutError after `timeout` s."""
    fd = pidfd(pid)
    if fd is None:
        return
    try:
        _ready([fd], timeout, what or f"process {pid} to exit")
    finally:
        os.close(fd)


def open_fifo(path) -> int:
    """Creates the FIFO at `path` and returns its read end, open read-write and non-blocking (close it when done)."""
    os.mkfifo(path)
    return os.open(path, os.O_RDWR | os.O_NONBLOCK)


def wait_fifo(fd: int, *, timeout: float, also: int | None = None, what: str = "") -> bytes:
    """Returns the bytes a writer put on the FIFO `fd` (from `open_fifo`); TimeoutError after `timeout` s. With
    `also`, a pidfd of the writer, its exit before any byte raises ChildProcessError at once instead of waiting the
    whole timeout. The FIFO's state decides, never the order select reports: bytes are the signal even when the writer
    has already exited; nothing to read with the writer gone is the dead writer."""
    fds = [fd] if also is None else [fd, also]
    _ready(fds, timeout, what or "a line on the FIFO")
    try:
        return os.read(fd, 4096)
    except BlockingIOError:
        raise ChildProcessError(f"the writer exited before {what or 'writing the FIFO'}") from None


def wait_event(event: threading.Event, *, timeout: float, what: str = "") -> None:
    """Returns once `event` is set; TimeoutError after `timeout` s."""
    if not event.wait(timeout):
        raise TimeoutError(f"waited {timeout} s for {what or 'the event'}")


def _ready(fds: list[int], timeout: float, what: str) -> None:
    """Returns once one of `fds` is readable; the caller reads the state, never which one select named first."""
    readable, _, _ = select.select(fds, [], [], timeout)
    if not readable:
        raise TimeoutError(f"waited {timeout} s for {what}")
