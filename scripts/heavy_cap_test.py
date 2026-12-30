"""Tests of `heavy.sh --timeout [-k K] N` (block CA1a, docs/plans/2026-12-11-ca1-criterion-cache.md part b).

Why: an outer `timeout N heavy.sh cmd` counts the queue for a slot against the command's cap; two criteria were killed
while they waited behind other trees' jobs (NC1 netsim, PQ1d2c4c fuzz-reply). What they prove: the cap starts when the
slot is held (and, with --exclusive, after the load wait), so a wait longer than the cap does not kill the command; the
command is stopped at the cap with status 124, like coreutils timeout. Slots and state are isolated: a private
XDG_RUNTIME_DIR holds the slot locks, INKWELL_HEAVY_SLOTS is 1, and a sleeper holds the slot.
"""
import os
import pathlib
import subprocess
import sys
import tempfile
import time
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import testwait  # noqa: E402

HEAVY = pathlib.Path(__file__).resolve().parent / "heavy.sh"


class HeavyTimeout(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="inkwell-heavycap-")
        self.addCleanup(tmp.cleanup)
        self.runtime = pathlib.Path(tmp.name)
        self.env = {k: v for k, v in os.environ.items()
                    if k not in ("CI", "INKWELL_HEAVY_HELD", "INKWELL_HEAVY_SLOT", "INKWELL_PERF_OUT")}
        self.env.update(XDG_RUNTIME_DIR=str(self.runtime), INKWELL_HEAVY_SLOTS="1", INKWELL_PERF_MAX_LOAD="100000",
                        INKWELL_METRICS_DIR=str(self.runtime / "metrics"))

    def heavy(self, *args, **kw):
        return subprocess.run([str(HEAVY), *args], env=self.env, capture_output=True, text=True, timeout=60, **kw)

    def hold_slot(self, seconds, *flags, end=None, release=None):
        """A heavy job that holds the only slot (every slot with --exclusive) for `seconds`, or, with `release` (a FIFO
        path), until a line arrives there; with `end`, a path, it records the instant it lets go there. Returns once it
        holds them all: --exclusive takes slot 0 first, so the probe is on the last slot it takes."""
        if release is not None:
            command = ["sh", "-c", 'read -r _ < "$1"; date +%s.%N > "$0"', str(end), str(release)]
        else:
            command = ["sleep", str(seconds)] if end is None else ["sh", "-c", f'sleep {seconds}; date +%s.%N > "$0"', str(end)]
        p = subprocess.Popen([str(HEAVY), *flags, *command], env=self.env,
                             stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        self.addCleanup(lambda: (p.kill(), p.wait()))
        last = int(self.env["INKWELL_HEAVY_SLOTS"]) - 1 if "--exclusive" in flags else 0
        lock = self.runtime / "inkwell-heavy" / f"slot-{last}.lock"
        for _ in range(100):
            if lock.exists() and subprocess.run(["flock", "-n", str(lock), "true"]).returncode != 0:
                return p
            time.sleep(0.1)
        self.fail("the sleeper never took the slot")

    def await_queued(self, wait, count):
        """Polls until `count` jobs have written their `queued` line in the wait file; fails when they never do."""
        for _ in range(100):
            if wait.exists() and wait.read_text().count("queued ") >= count:
                return
            time.sleep(0.1)
        self.fail(f"never saw {count} queued line(s): {wait.read_text() if wait.exists() else 'no wait file'!r}")

    def check_cap(self, *flags):
        # The queue wait (3 s held, about 6 s shared since heavy.sh polls every 5 s) is longer than the 2 s cap and must
        # not count: the job starts after the holder let go (two recorded instants, TB2b) and still exits 0.
        end, start, done = (self.runtime / name for name in ("end", "start", "done"))
        self.hold_slot(3, *flags, end=end)
        r = self.heavy(*flags, "--timeout", "2", "sh", "-c", 'date +%s.%N > "$0"', str(start))
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertGreater(float(start.read_text()), float(end.read_text()), "the job ran only once the holder let go")
        r = self.heavy(*flags, "--timeout", "1", "sh", "-c", 'sleep 3; touch "$0"', str(done))
        self.assertEqual(r.returncode, 124, r.stderr)
        self.assertFalse(done.exists(), "stopped at the cap, before the command's own end")
        r = self.heavy(*flags, "--timeout", "-k", "1", "5", "bash", "-c", "exit 7")
        self.assertEqual(r.returncode, 7, "the command's status is kept; -k K N is accepted")

    def test_shared_cap_starts_when_the_slot_is_held(self):
        self.check_cap()

    def test_exclusive_cap_starts_after_the_wait(self):
        self.check_cap("--exclusive")

    def test_the_outer_form_still_works(self):
        r = self.heavy("timeout", "1", "sleep", "3")
        self.assertEqual(r.returncode, 124)

    def waits(self, wait):
        """The wait file as {pid: (queued at, seconds)}; each job writes `queued <pid> <epoch µs>`, then `<pid> <seconds>`."""
        jobs = {}
        for line in wait.read_text().splitlines():
            pid = line.split()[-2]
            jobs.setdefault(pid, []).append(line)
        for pid, lines in jobs.items():
            self.assertEqual(len(lines), 2, lines)
            self.assertRegex(lines[0], rf"^queued {pid} \d{{16,}}$")
            self.assertRegex(lines[1], rf"^{pid} \d+(\.\d+)?$")
        return {pid: (int(lines[0].split()[2]) / 1e6, float(lines[1].split()[1])) for pid, lines in jobs.items()}

    def test_wait_file(self):
        """Block FR1: with INKWELL_HEAVY_WAIT_FILE set, the outermost job appends `queued <pid> <epoch µs>`, then
        `<pid> <seconds waited>` when it queued, nothing when it did not, and --exclusive always reports; no command and
        no nested call inherits the variable."""
        wait, end, start = (self.runtime / name for name in ("wait", "end", "start"))
        probe = ("sh", "-c", 'echo "${INKWELL_HEAVY_WAIT_FILE-unset}"; date +%s.%N > "$0"', str(start))
        # The wait file is a FIFO the test holds open: heavy.sh appends its two lines there, and the test reads the
        # probe's own `queued` line before releasing the holder (no window a slow preamble could miss, TB2b).
        wait_fd = testwait.open_fifo(wait)
        release = testwait.open_fifo(self.runtime / "release")
        self.addCleanup(os.close, release)
        self.hold_slot(0, end=end, release=self.runtime / "release")  # started without the variable: the holder writes nothing
        self.env["INKWELL_HEAVY_WAIT_FILE"] = str(wait)
        before = (self.runtime / "before")
        before.touch()
        before = before.stat().st_mtime  # a recorded instant before the launch: the queue began after it (TB2b)
        job = subprocess.Popen([str(HEAVY), *probe], env=self.env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
        job_fd = testwait.pidfd(job.pid)
        try:
            queued = testwait.wait_fifo(wait_fd, timeout=10, also=job_fd, what="the probe to queue behind the holder")
        finally:
            os.close(job_fd)
        os.write(release, b"go\n")
        out, err = job.communicate(timeout=60)
        self.assertEqual((job.returncode, out.strip()), (0, "unset"), err)
        closing = os.read(wait_fd, 4096)  # written when the slot was taken, before the command ran: there already
        os.close(wait_fd)
        self.assertRegex(queued, rb"^queued \d+ \d{16,}\n$")
        self.assertRegex(closing, rb"^\d+ \d+(\.\d+)?\n$")
        q, seconds = int(queued.split()[2]) / 1e6, float(closing.split()[1])
        # The recorded wait is bounded by recorded instants (TB2b): it began at q (heavy.sh's own queued line, after
        # the launch mark) and ended after the holder let go (end) and before the command ran (start).
        end, start = (float(p.read_text()) for p in (end, start))
        self.assertGreaterEqual(q, before, "the wait began after the launch (q and seconds share heavy.sh's start)")
        self.assertLessEqual(end - q, seconds, "the wait outlasted the holder")
        self.assertLessEqual(seconds, start - q)
        wait.unlink()
        r = self.heavy(*probe)
        self.assertEqual((r.returncode, r.stdout.strip()), (0, "unset"), r.stderr)
        self.assertFalse(wait.exists(), "a job that did not queue writes nothing")
        r = self.heavy("--exclusive", *probe)
        self.assertEqual((r.returncode, r.stdout.strip()), (0, "unset"), r.stderr)
        self.assertEqual(len(self.waits(wait)), 1)
        wait.unlink()
        self.env.update(INKWELL_HEAVY_HELD="1", INKWELL_HEAVY_SLOT="0")
        r = self.heavy(*probe)
        self.assertEqual((r.returncode, r.stdout.strip()), (0, "unset"), r.stderr)
        self.assertFalse(wait.exists(), "a nested call writes nothing")

    def test_wait_file_closes_every_wait(self):
        """Block FR1: concurrent outermost calls are told apart by pid, and a job that never gets to run (an exclusive
        load wait that timed out with 75, killed in the queue) still closes its `queued` line."""
        wait = self.runtime / "wait"
        self.env.update(INKWELL_HEAVY_WAIT_FILE=str(wait), INKWELL_PERF_MAX_LOAD="-1", INKWELL_PERF_LOAD_WAIT="0")
        r = self.heavy("--exclusive", "--timeout", "5", "true")
        self.assertEqual(r.returncode, 75, r.stderr)
        self.assertEqual(len(self.waits(wait)), 1, "an exclusive job refused on load closes its wait")
        wait.unlink()
        del self.env["INKWELL_HEAVY_WAIT_FILE"]  # the sleepers are exclusive: they would write their own lines
        self.env.update(INKWELL_HEAVY_SLOTS="2", INKWELL_PERF_MAX_LOAD="100000")
        release = testwait.open_fifo(self.runtime / "release")
        self.addCleanup(os.close, release)
        self.hold_slot(0, "--exclusive", end=self.runtime / "end", release=self.runtime / "release")
        self.env["INKWELL_HEAVY_WAIT_FILE"] = str(wait)
        jobs = [subprocess.Popen([str(HEAVY), "true"], env=self.env, stderr=subprocess.DEVNULL) for _ in range(2)]
        self.await_queued(wait, 2)
        os.write(release, b"go\n")
        self.assertEqual([j.wait(timeout=60) for j in jobs], [0, 0])  # each gets a slot at its next poll, 5 s on
        self.assertEqual(sorted(self.waits(wait)), sorted(str(j.pid) for j in jobs), "one pair of lines per call")
        wait.unlink()
        del self.env["INKWELL_HEAVY_WAIT_FILE"]
        self.hold_slot(10, "--exclusive")  # outlives the job's first poll: it is killed while still queued
        self.env["INKWELL_HEAVY_WAIT_FILE"] = str(wait)
        job = subprocess.Popen([str(HEAVY), "true"], env=self.env, stderr=subprocess.DEVNULL)
        self.await_queued(wait, 1)
        job.terminate()
        self.assertEqual(job.wait(timeout=30), 143)
        self.assertEqual(list(self.waits(wait)), [str(job.pid)], "killed in the queue, the wait is closed")

    def test_a_malformed_option_is_refused(self):
        for args in (("--timeout",), ("--timeout", "x", "true"), ("--timeout", "-k", "1", "true")):
            self.assertEqual(self.heavy(*args).returncode, 2, args)


if __name__ == "__main__":
    unittest.main()
