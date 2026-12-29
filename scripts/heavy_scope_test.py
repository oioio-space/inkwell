"""Tests of the job scope of scripts/heavy.sh (block CI3d).

Why: `heavy.sh timeout 20 playwright ...` left two inkwell-server processes alive for 68 minutes. Playwright starts its
webServers detached, each in its own session, and does not stop them when `timeout` signals it; systemd-run --scope only
waits for the command, so nothing stopped the scope and every detached child survived. What they prove: after the job
ends (normally, failing, killed by `timeout`, or heavy.sh itself signalled) no process of the job is left, and the exit
status is the command's. They need a user systemd (skipped without), and match their sleep by a unique duration.
"""
import os
import pathlib
import signal
import subprocess
import sys
import tempfile
import time
import unittest
import uuid

SCRIPTS = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(SCRIPTS))
import testwait  # noqa: E402

HEAVY = SCRIPTS / "heavy.sh"


def have_user_systemd():
    return subprocess.run(["systemctl", "--user", "show-environment"], capture_output=True).returncode == 0


def default_signals():
    """A shell cannot trap a signal that was ignored when it started (mise runs tasks that way): restore the defaults."""
    for sig in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP):
        signal.signal(sig, signal.SIG_DFL)


def pids(marker):
    """The processes whose argv is `sleep <marker>` (argv[0] is sleep, so pgrep -x and the full match agree)."""
    found = subprocess.run(["pgrep", "-fx", f"sleep {marker}"], capture_output=True, text=True)
    return [int(pid) for pid in found.stdout.split()]


def alive(marker):
    return bool(pids(marker))


@unittest.skipUnless(have_user_systemd() and not os.environ.get("CI"), "needs a user systemd")
class JobScope(unittest.TestCase):
    def setUp(self):
        # a unique, valid sleep duration (about 3e8 s): the only thing that tells this test's sleep from another
        self.marker = f"3{uuid.uuid4().int % 10**8:08d}"
        self.addCleanup(lambda: subprocess.run(["pkill", "-fx", f"sleep {self.marker}"]))
        self.env = {k: v for k, v in os.environ.items() if k not in ("CI", "INKWELL_HEAVY_HELD", "INKWELL_HEAVY_SLOT")}  # mise runs this inside a held slot
        self.env["INKWELL_HEAVY_SLOTS"] = "8"  # never wait behind a real job
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.pidfile = pathlib.Path(tmp.name) / "pids"  # the detached sleeps' pids, written by the job's script

    def run_heavy(self, script, *, prefix=(), timeout=60):
        return subprocess.run([str(HEAVY), *prefix, "bash", "-c", script], env=self.env, capture_output=True, text=True,
                              timeout=timeout)

    def detached(self):
        # The sleep's pid goes to a file (no job control: the background child is no group leader, so setsid execs in
        # place and $! is the sleep's pid): settled() waits on it even before the child has exec'd into `sleep`.
        return f"setsid sleep {self.marker} </dev/null >/dev/null 2>&1 & echo $! >> {self.pidfile};"

    def settled(self):
        """True once no process of this test's sleep is left; its exit is the signal (a pidfd, TB2b), not a delay."""
        recorded = [int(x) for x in self.pidfile.read_text().split()] if self.pidfile.exists() else []
        for pid in sorted({*recorded, *pids(self.marker)}):
            testwait.wait_exit(pid, timeout=10, what=f"sleep {self.marker} to be stopped")
        return not alive(self.marker)

    def test_detached_child_dies_when_the_command_exits(self):
        r = self.run_heavy(f"{self.detached()} exit 7")
        self.assertEqual(r.returncode, 7, "the exit status is the command's")
        self.assertTrue(self.settled(), "a detached child must not outlive its job")

    def test_detached_child_dies_when_timeout_kills_the_command(self):
        r = self.run_heavy(f"{self.detached()} sleep 60", prefix=("timeout", "2"))
        self.assertEqual(r.returncode, 124, "timeout's status is kept")
        self.assertTrue(self.settled())

    def test_status_zero_kept(self):
        self.assertEqual(self.run_heavy(f"{self.detached()} true").returncode, 0)
        self.assertTrue(self.settled())

    def test_heavy_signalled_stops_the_job(self):
        for sig, status in ((signal.SIGTERM, 143), (signal.SIGINT, 130), (signal.SIGHUP, 129)):
            with self.subTest(sig=sig.name):
                p = subprocess.Popen([str(HEAVY), "bash", "-c", f"{self.detached()} sleep 60"], env=self.env,
                                     stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, preexec_fn=default_signals)
                for _ in range(100):
                    if alive(self.marker):
                        break
                    time.sleep(0.1)
                self.assertTrue(alive(self.marker), "the job started")
                p.send_signal(sig)
                self.assertEqual(p.wait(timeout=30), status)
                self.assertTrue(self.settled())


if __name__ == "__main__":
    unittest.main()
