"""Tests of the event hooks of block TM1 (scripts/metrics-lib.sh, heavy.sh, qpush.sh, block_done.py).

What they prove: each script appends one JSON line per event with the fields the report reads; a store that cannot be
written changes neither the exit code nor the output of the command the hook wraps; the Python emit costs under 5 ms;
qpush starts the collection detached and does not wait for it. heavy.sh runs with CI=1 (no scratch folders, no cgroup)
and its own slot folder, so the tests never touch the machine's slots; they clear the slot the test run itself holds.
"""
import json
import os
import shutil
import statistics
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

    def test_heavy_event_records_wait_run_and_exit_code(self):
        p = self.heavy("sh", "-c", "echo hello; sleep 0.2; exit 3")
        self.assertEqual((p.returncode, p.stdout), (3, "hello\n"))
        (e,) = self.events("heavy")
        self.assertEqual((e["exit"], e["exclusive"]), (3, False))
        self.assertGreaterEqual(e["run_s"], 0.2)
        self.assertLess(e["wait_s"], 1.0)

    def test_heavy_exclusive_wait_is_recorded(self):
        holder = subprocess.Popen([str(SCRIPTS / "heavy.sh"), "sleep", "1.5"], env=self.env, stderr=subprocess.DEVNULL)
        self.addCleanup(holder.wait)
        time.sleep(0.4)  # the holder has the only slot
        p = self.heavy("--exclusive", "true")
        self.assertEqual(p.returncode, 0, p.stderr)
        (excl,) = [e for e in self.events("heavy") if e["exclusive"]]
        self.assertGreaterEqual(excl["wait_s"], 0.8)
        self.assertEqual(excl["exit"], 0)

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
        fake = f"import sys, time, pathlib\nassert sys.argv[1:] == ['collect']\ntime.sleep(3)\npathlib.Path({str(marker)!r}).write_text('x')\n"
        qpush, env = self.fake_scripts(mise_rc=0, metrics_py=fake)
        began = time.monotonic()
        p = subprocess.run([str(qpush)], capture_output=True, text=True, env=env, timeout=30)
        took = time.monotonic() - began
        self.assertEqual((p.returncode, p.stdout), (0, "push ok\n"))
        self.assertLess(took, 2.0)  # the fake collect sleeps 3 s
        self.assertFalse(marker.exists())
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

    def test_python_emit_median_under_5ms_over_50_calls(self):
        unwritable = self.tmp / "file"
        unwritable.write_text("")
        for store in (self.store, unwritable / "store"):
            with mock.patch.dict(os.environ, {"INKWELL_METRICS_DIR": str(store)}):
                took = []
                for i in range(50):
                    began = time.perf_counter()
                    metrics.emit("probe", n=i)
                    took.append(time.perf_counter() - began)
            self.assertLess(statistics.median(took), 0.005, store)


if __name__ == "__main__":
    unittest.main()
