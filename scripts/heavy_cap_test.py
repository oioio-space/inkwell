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
import tempfile
import time
import unittest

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

    def hold_slot(self, seconds, *flags):
        """A heavy job that holds the only slot (every slot with --exclusive) for `seconds`."""
        p = subprocess.Popen([str(HEAVY), *flags, "sleep", str(seconds)], env=self.env,
                             stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        self.addCleanup(lambda: (p.kill(), p.wait()))
        lock = self.runtime / "inkwell-heavy" / "slot-0.lock"
        for _ in range(100):
            if lock.exists() and subprocess.run(["flock", "-n", str(lock), "true"]).returncode != 0:
                return p
            time.sleep(0.1)
        self.fail("the sleeper never took the slot")

    def check_cap(self, *flags):
        # The queue wait (about 6 s: heavy.sh polls every 5 s) is longer than the 2 s cap and must not count.
        self.hold_slot(3 if flags else 1, *flags)  # shared: heavy.sh polls every 5 s; exclusive: blocks on the lock
        t = time.monotonic()
        r = self.heavy(*flags, "--timeout", "2", "true")
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertGreater(time.monotonic() - t, 2, "the test did not wait for the slot")
        t = time.monotonic()
        r = self.heavy(*flags, "--timeout", "1", "sleep", "3")
        self.assertEqual(r.returncode, 124, r.stderr)
        self.assertLess(time.monotonic() - t, 3, "stopped at the cap, not at the end of the command")
        r = self.heavy(*flags, "--timeout", "-k", "1", "5", "bash", "-c", "exit 7")
        self.assertEqual(r.returncode, 7, "the command's status is kept; -k K N is accepted")

    def test_shared_cap_starts_when_the_slot_is_held(self):
        self.check_cap()

    def test_exclusive_cap_starts_after_the_wait(self):
        self.check_cap("--exclusive")

    def test_the_outer_form_still_works(self):
        r = self.heavy("timeout", "1", "sleep", "3")
        self.assertEqual(r.returncode, 124)

    def test_a_malformed_option_is_refused(self):
        for args in (("--timeout",), ("--timeout", "x", "true"), ("--timeout", "-k", "1", "true")):
            self.assertEqual(self.heavy(*args).returncode, 2, args)


if __name__ == "__main__":
    unittest.main()
