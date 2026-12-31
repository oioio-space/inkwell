"""Tests of the event hooks of block TM1 (scripts/metrics-lib.sh, heavy.sh, qpush.sh, block_done.py).

What they prove: each script appends one JSON line per event with the fields the report reads; a store that cannot be
written changes neither the exit code nor the output of the command the hook wraps; the Python emit opens the store
once per event and never retries; qpush starts the collection detached and does not wait for it. Every wait is on a
signal (scripts/testwait.py, TB2b): the only durations asserted are ones a sleep guarantees. heavy.sh runs with CI=1 (no scratch folders, no cgroup)
and its own slot folder, so the tests never touch the machine's slots; they clear the slot the test run itself holds.
"""
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
import unittest
from pathlib import Path
from unittest import mock

SCRIPTS = Path(__file__).resolve().parent
sys.path.insert(0, str(SCRIPTS))
import block_done  # noqa: E402
import metrics  # noqa: E402
import testwait  # noqa: E402


class Hooks(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()  # TMPDIR is on disk under heavy.sh
        self.addCleanup(self._tmp.cleanup)
        self.tmp = Path(self._tmp.name)
        self.store = self.tmp / "store"
        self.env = {k: v for k, v in os.environ.items() if k not in ("INKWELL_HEAVY_HELD", "INKWELL_HEAVY_SLOT")}
        self.env.update(CI="1", XDG_RUNTIME_DIR=str(self.tmp / "run"), INKWELL_HEAVY_SLOTS="1",
                        INKWELL_PERF_MAX_LOAD="100000", INKWELL_METRICS_DIR=str(self.store), TMPDIR=str(self.tmp))
        (self.tmp / "run").mkdir()

    def events(self, kind=None):
        lines = (self.store / "events.jsonl").read_text().splitlines()
        return [e for e in map(json.loads, lines) if kind in (None, e["kind"])]

    def heavy(self, *args, env=None, **kw):
        return subprocess.run([str(SCRIPTS / "heavy.sh"), *args], capture_output=True, text=True, env=env or self.env,
                              timeout=60, **kw)

    def fake_scripts(self, mise_rc, metrics_py=None):
        """A copy of qpush.sh and the lib beside stubs of `mise` and `git`; returns (qpush path, environment)."""
        scripts, bin_dir = self.tmp / "scripts", self.tmp / "bin"
        scripts.mkdir(exist_ok=True)
        bin_dir.mkdir(exist_ok=True)
        for name in ("qpush.sh", "metrics-lib.sh"):
            shutil.copy(SCRIPTS / name, scripts / name)
        if metrics_py:
            (scripts / "metrics.py").write_text(metrics_py)
        stub = "#!/bin/sh\n" + ("echo '[lint] ERROR task failed'; echo 'Finished'; exit 1\n" if mise_rc else "exit 0\n")
        (bin_dir / "mise").write_text(stub)
        (bin_dir / "git").write_text("#!/bin/sh\nexit 0\n")
        for name in ("mise", "git"):
            (bin_dir / name).chmod(0o755)
        return scripts / "qpush.sh", dict(self.env, PATH=f"{bin_dir}:{os.environ['PATH']}")

    def before(self):
        """A recorded instant just before a launch (a file's mtime, TB2b): the job's own instants (its `queued` line,
        its event's `ts`) come after it, so a wait heavy.sh measured from a stale start is caught without a literal."""
        mark = self.tmp / "before"
        mark.touch()
        return mark.stat().st_mtime

    def test_heavy_event_records_wait_run_and_exit_code(self):
        wait = self.tmp / "wait"
        before = self.before()
        p = self.heavy("sh", "-c", "echo hello; sleep 0.2; exit 3", env=dict(self.env, INKWELL_HEAVY_WAIT_FILE=str(wait)))
        self.assertEqual((p.returncode, p.stdout), (3, "hello\n"))
        (e,) = self.events("heavy")
        self.assertEqual((e["exit"], e["exclusive"]), (3, False))
        self.assertGreaterEqual(e["run_s"], 0.2)  # the run holds a `sleep 0.2`, which never returns early
        self.assertLessEqual(e["wait_s"] + e["run_s"], e["ts"] - before, "the wait and the run fit between the launch and the event")
        self.assertFalse(wait.exists(), "the slot was free: the job never queued")

    def test_heavy_exclusive_wait_is_recorded(self):
        held = testwait.open_fifo(self.tmp / "held")  # the holder says when it holds the only slot (TB2b)
        self.addCleanup(os.close, held)
        holder = subprocess.Popen([str(SCRIPTS / "heavy.sh"), "sh", "-c", 'echo > "$0/held"; sleep 1.5; date +%s.%N > "$0/end"',
                                   str(self.tmp)], env=self.env, stderr=subprocess.DEVNULL)
        self.addCleanup(holder.wait)
        holder_fd = testwait.pidfd(holder.pid)
        self.addCleanup(os.close, holder_fd)
        testwait.wait_fifo(held, timeout=10, also=holder_fd, what="the holder to take the slot")
        wait = self.tmp / "wait"
        before = self.before()
        p = self.heavy("--exclusive", "sh", "-c", 'date +%s.%N > "$0/start"', str(self.tmp),
                       env=dict(self.env, INKWELL_HEAVY_WAIT_FILE=str(wait)))
        self.assertEqual(p.returncode, 0, p.stderr)
        start, end = (float((self.tmp / name).read_text()) for name in ("start", "end"))
        self.assertGreater(start, end, "the exclusive job ran only once the holder let go")
        (excl,) = [e for e in self.events("heavy") if e["exclusive"]]
        self.assertEqual(excl["exit"], 0)
        # The recorded wait is heavy.sh's own measure, bounded by recorded instants (TB2b): from its `queued` line
        # (q) to after the holder let go (end) and before the command ran (start); the event carries the file's value.
        queued, closing = wait.read_text().splitlines()
        q, seconds = int(queued.split()[2]) / 1e6, float(closing.split()[1])
        self.assertGreaterEqual(q, before, "the wait began after the launch: q and seconds share heavy.sh's start, so this pins it")
        self.assertLessEqual(end - q, excl["wait_s"])
        self.assertLessEqual(excl["wait_s"], start - q)
        self.assertEqual(excl["wait_s"], seconds)

    def test_qpush_event_records_attempt_outcome_and_failing_task(self):
        qpush, env = self.fake_scripts(mise_rc=1)
        p = subprocess.run([str(qpush)], capture_output=True, text=True, env=env, timeout=30)  # clock-bound: py-qpush-stub-run
        self.assertEqual(p.returncode, 1)
        start, end = self.events("push")
        self.assertEqual(start["phase"], "start")
        self.assertEqual((end["phase"], end["outcome"], end["failing_task"], end["exit"]), ("end", "pregate_failed", "lint", 1))
        qpush, env = self.fake_scripts(mise_rc=0)
        p = subprocess.run([str(qpush)], capture_output=True, text=True, env=env, timeout=30)  # clock-bound: py-qpush-stub-run
        self.assertEqual((p.returncode, p.stdout), (0, "push ok\n"))
        self.assertEqual(self.events("push")[-1]["outcome"], "ok")
        # candidate.sh's arguments reach `git push` as they are.
        calls = self.tmp / "calls"
        (self.tmp / "bin" / "git").write_text(f'#!/bin/sh\nprintf "git %s\\n" "$*" >>"{calls}"\n')
        refspec = "d861927a:refs/heads/candidate/x-1"
        p = subprocess.run([str(qpush), "origin", refspec], capture_output=True, text=True, env=env, timeout=30)  # clock-bound: py-qpush-stub-run
        self.assertEqual((p.returncode, p.stdout), (0, "push ok\n"), p.stderr)
        self.assertEqual(calls.read_text(), f"git push -q origin {refspec}\n")
        # An option is refused before anything runs: neither mise nor git, and no metrics event.
        (self.tmp / "bin" / "mise").write_text(f'#!/bin/sh\necho mise >>"{calls}"\n')
        calls.unlink()
        recorded = self.events()
        p = subprocess.run([str(qpush), "--help"], capture_output=True, text=True, env=env, timeout=30)  # clock-bound: py-qpush-stub-run
        self.assertEqual((p.returncode, p.stdout), (2, ""))
        self.assertIn("usage: scripts/qpush.sh [<remote> <refspec>]", p.stderr)
        self.assertFalse(calls.exists(), "neither mise nor git is called")
        self.assertEqual(self.events(), recorded, "no metrics event")

    def test_block_done_step_events(self):
        with mock.patch.dict(os.environ, {"INKWELL_METRICS_DIR": str(self.store)}):
            with block_done.timed("TM1", 3):
                block_done.must("true", 3)
            with self.assertRaises(SystemExit), block_done.timed("TM1", 4):
                block_done.must("false", 4)
            with self.assertRaises(SystemExit), block_done.timed("TM1", 2):
                sys.exit("no report")
        got = [(e["step"], e["phase"], e.get("outcome")) for e in self.events("done")]
        self.assertEqual(got, [(3, "start", None), (3, "end", "ok"), (4, "start", None), (4, "end", "fail"),
                               (2, "start", None), (2, "end", "fail")])
        self.assertTrue(all(e["block"] == "TM1" for e in self.events("done")))

    def test_qpush_starts_detached_collect_without_waiting(self):
        marker = self.tmp / "collect-done"
        # The fake collection holds until the test releases it (one byte on a FIFO the test keeps open, TB2b): at
        # qpush's return the marker is absent by construction, and a qpush that waited for the collection would block
        # on the release until its own bound.
        release = testwait.open_fifo(self.tmp / "release")
        self.addCleanup(os.close, release)
        fake = (f"import os, sys, pathlib\nassert sys.argv[1:] == ['collect']\n"
                f"os.read(os.open({str(self.tmp / 'release')!r}, os.O_RDONLY), 1)\npathlib.Path({str(marker)!r}).write_text('x')\n")
        qpush, env = self.fake_scripts(mise_rc=0, metrics_py=fake)
        p = subprocess.run([str(qpush)], capture_output=True, text=True, env=env, timeout=30)
        self.assertEqual((p.returncode, p.stdout), (0, "push ok\n"))
        self.assertFalse(marker.exists())
        os.write(release, b"go")
        deadline = time.monotonic() + 15
        while not marker.exists() and time.monotonic() < deadline:
            time.sleep(0.2)
        self.assertTrue(marker.exists(), "the detached collection never ran")

    def test_unwritable_store_changes_neither_exit_code_nor_output(self):
        blocker = self.tmp / "file"
        blocker.write_text("")
        readonly = self.tmp / "ro"
        readonly.mkdir()
        readonly.chmod(0o555)
        self.addCleanup(readonly.chmod, 0o755)
        for store in (readonly / "store", blocker / "store"):
            env = dict(self.env, INKWELL_METRICS_DIR=str(store))
            p = self.heavy("sh", "-c", "echo hello; exit 7", env=env)
            self.assertEqual((p.returncode, p.stdout), (7, "hello\n"), store)
            qpush, qenv = self.fake_scripts(mise_rc=0)
            q = subprocess.run([str(qpush)], capture_output=True, text=True, env=dict(qenv, INKWELL_METRICS_DIR=str(store)),
                               timeout=30)
            self.assertEqual((q.returncode, q.stdout, q.stderr), (0, "push ok\n", ""), store)
            with mock.patch.dict(os.environ, {"INKWELL_METRICS_DIR": str(store)}):
                with block_done.timed("TM1", 1):
                    block_done.must("true", 1)
                self.assertIsNone(metrics.emit("done", block="TM1"))
        self.assertFalse((self.tmp / "ro" / "store").exists())

    def test_python_emit_opens_the_store_once_per_event_and_never_retries(self):
        """The cost of emit is one open of the store per event, whether the store can be written or not (the first
        event on a missing store opens twice: once to learn it is missing, once after creating it); no probe, no
        retry. A count, where a median of measured durations stood (TB2b)."""
        unwritable = self.tmp / "file"
        unwritable.write_text("")
        events = 50
        for store, opens in ((self.store, events + 1), (unwritable / "store", events)):
            with mock.patch.dict(os.environ, {"INKWELL_METRICS_DIR": str(store)}), \
                    mock.patch.object(metrics, "open", create=True, side_effect=open) as opened:
                for i in range(events):
                    metrics.emit("probe", n=i)
            self.assertEqual(opened.call_count, opens, store)
        self.assertEqual(len(self.events("probe")), events)


if __name__ == "__main__":
    unittest.main()
