"""Block TB2b: the three waits of scripts/testwait.py return on their signal and fail, naming it, when it never comes.

Every bound of this file is `timeout=10`, the declared row py-testwait-signal of testdata/clock-bounds.json (measured
on this file with scripts/clock_p99.py): the signals arrive at once, the bound only stops a broken wait in ten seconds.
The expiry path is proved without the clock (a fake `select` that reports nothing; a stub event whose wait returns
False): a wait expected to expire can never be a declared row (plan, « The wait module's own bounds »). A state is read,
never waited for (`os.read` on the non-blocking FIFO, `os.kill(pid, 0)`, `child.poll()`).
"""
import os
import pathlib
import subprocess
import sys
import tempfile
import threading
import unittest
from unittest import mock

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import testwait  # noqa: E402


class Never:
    """An event that is never set: `wait` reports the timeout at once, without waiting it out."""

    def wait(self, timeout):
        return False


class WaitExit(unittest.TestCase):
    def test_returns_when_the_child_exits(self):
        child = subprocess.Popen(["sh", "-c", "exit 3"])
        self.addCleanup(child.wait)
        testwait.wait_exit(child.pid, timeout=10)  # clock-bound: py-testwait-signal
        self.assertEqual(child.poll(), 3)  # exited for real: a wait that returned early on a live child reads None

    def test_a_process_already_gone_returns_at_once(self):
        child = subprocess.Popen(["true"])
        child.wait(timeout=10)  # clock-bound: py-testwait-signal
        testwait.wait_exit(child.pid, timeout=10)  # reaped: the pid no longer exists  # clock-bound: py-testwait-signal

    def test_an_invalid_pid_is_an_error_not_a_gone_process(self):
        with self.assertRaises(OSError) as cm:
            testwait.pidfd(-1)
        self.assertNotIsInstance(cm.exception, ProcessLookupError)

    def test_names_the_process_it_timed_out_on(self):
        child = subprocess.Popen(["sleep", "30"])
        self.addCleanup(child.wait)
        self.addCleanup(child.kill)
        with mock.patch.object(testwait.select, "select", return_value=([], [], [])) as fake:
            with self.assertRaisesRegex(TimeoutError, rf"waited 10 s for process {child.pid} to exit"):
                testwait.wait_exit(child.pid, timeout=10)  # clock-bound: py-testwait-signal
            with self.assertRaisesRegex(TimeoutError, "waited 10 s for the holder to leave"):
                testwait.wait_exit(child.pid, timeout=10, what="the holder to leave")  # clock-bound: py-testwait-signal
        self.assertEqual(fake.call_count, 2)
        (fds, _, _, timeout), _ = fake.call_args
        self.assertEqual((len(fds), timeout), (1, 10))

    def test_works_on_a_process_that_is_not_a_child(self):
        # A grandchild, reparented when its parent exits: wait_exit sees it through a pidfd like any process.
        parent = subprocess.run(["sh", "-c", "sleep 30 >/dev/null 2>&1 & echo $!"], capture_output=True, text=True,
                                check=True, timeout=10)  # clock-bound: py-testwait-signal
        pid = int(parent.stdout)
        self.addCleanup(lambda: subprocess.run(["kill", str(pid)], stderr=subprocess.DEVNULL))
        os.kill(pid, 0)  # alive: the signal 0 is delivered to nobody but proves the process exists
        subprocess.run(["kill", str(pid)], check=True)
        testwait.wait_exit(pid, timeout=10)  # clock-bound: py-testwait-signal


class WaitFifo(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.fifo = pathlib.Path(tmp.name) / "signal"
        self.fd = testwait.open_fifo(self.fifo)
        self.addCleanup(os.close, self.fd)

    def test_a_fresh_fifo_has_nothing_to_read(self):
        with self.assertRaises(BlockingIOError):  # a FIFO: nothing yet; an empty regular file would read b""
            os.read(self.fd, 1)

    def test_returns_what_the_command_writes(self):
        # `exec`: the kill below reaches the sleep itself; a sleep left behind the shell would hold the test's stdout
        # and stderr open for 30 s, and a runner that captures them would wait that long (TB2b's first measurement).
        writer = subprocess.Popen(["sh", "-c", f'echo started > "{self.fifo}"; exec sleep 30'])
        self.addCleanup(writer.wait)
        self.addCleanup(writer.kill)
        self.assertEqual(testwait.wait_fifo(self.fd, timeout=10), b"started\n")  # clock-bound: py-testwait-signal

    def test_times_out_when_nobody_writes(self):
        with mock.patch.object(testwait.select, "select", return_value=([], [], [])) as fake:
            with self.assertRaisesRegex(TimeoutError, "waited 10 s for a line on the FIFO"):
                testwait.wait_fifo(self.fd, timeout=10)  # clock-bound: py-testwait-signal
        fake.assert_called_once_with([self.fd], [], [], 10)
        with mock.patch.object(testwait.select, "select", return_value=([], [], [])):
            with self.assertRaisesRegex(TimeoutError, "waited 10 s for the holder to take the slot"):
                testwait.wait_fifo(self.fd, timeout=10, what="the holder to take the slot")  # clock-bound: py-testwait-signal

    def test_a_writer_that_dies_first_fails_at_once(self):
        writer = subprocess.Popen(["sh", "-c", "exit 1"])
        self.addCleanup(writer.wait)
        pfd = testwait.pidfd(writer.pid)
        self.addCleanup(os.close, pfd)
        with self.assertRaisesRegex(ChildProcessError, "the writer exited before the slot"):
            testwait.wait_fifo(self.fd, timeout=10, also=pfd, what="the slot")  # clock-bound: py-testwait-signal

    def test_a_writer_that_wrote_then_left_is_a_signal(self):
        # Both descriptors readable (the line is there, the writer is a zombie not yet reaped): the FIFO's state wins.
        writer = subprocess.Popen(["sh", "-c", f'echo x > "{self.fifo}"'])
        self.addCleanup(writer.wait)
        pfd = testwait.pidfd(writer.pid)
        self.addCleanup(os.close, pfd)
        testwait.wait_exit(writer.pid, timeout=10)  # clock-bound: py-testwait-signal
        self.assertEqual(testwait.wait_fifo(self.fd, timeout=10, also=pfd), b"x\n")  # clock-bound: py-testwait-signal

    def test_a_signal_sent_before_the_wait_is_not_lost(self):
        subprocess.run(["sh", "-c", f'echo early > "{self.fifo}"'], check=True, timeout=10)  # clock-bound: py-testwait-signal
        self.assertEqual(testwait.wait_fifo(self.fd, timeout=10), b"early\n")  # clock-bound: py-testwait-signal

    def test_a_wait_after_the_writer_left_still_waits(self):
        # The read end is open read-write: a writer that wrote and left is no end of file (which would read b"").
        subprocess.run(["sh", "-c", f'echo first > "{self.fifo}"'], check=True, timeout=10)  # clock-bound: py-testwait-signal
        self.assertEqual(testwait.wait_fifo(self.fd, timeout=10), b"first\n")  # clock-bound: py-testwait-signal
        with self.assertRaises(BlockingIOError):
            os.read(self.fd, 4096)


class WaitEvent(unittest.TestCase):
    def test_returns_when_set(self):
        event = threading.Event()
        threading.Thread(target=event.set).start()
        testwait.wait_event(event, timeout=10)  # clock-bound: py-testwait-signal

    def test_times_out_naming_what_it_waited_for(self):
        with self.assertRaisesRegex(TimeoutError, "waited 10 s for the event"):
            testwait.wait_event(Never(), timeout=10)  # clock-bound: py-testwait-signal
        with self.assertRaisesRegex(TimeoutError, "waited 10 s for the other builds"):
            testwait.wait_event(Never(), timeout=10, what="the other builds")  # clock-bound: py-testwait-signal


if __name__ == "__main__":
    unittest.main()
