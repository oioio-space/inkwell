"""CI5: the verdict on WC1's native walk (scripts/wc1_native_check.py), one judgement for the loop and the CI job.

Each case builds the `go test -json` lines a walk writes and states what the verdict must say, so that a verdict
which accepts a walk with a hidden failure, or refuses a green walk, shows here first."""
import importlib.util
import json
import pathlib
import subprocess
import sys
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
SCRIPT = HERE / "wc1_native_check.py"
spec = importlib.util.spec_from_file_location("wc1_native_check", SCRIPT)
check = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check)

CASES = check.CLOSE_CASES
# Named here, not read from the script, so that a list which lost one of them shows.
PREVIEW = ("TestWC1NativeFirstPreview/NoPluginScan", "TestWC1NativeFirstPreview/HungScannerSIGTERM")


def event(action, test=None, output=None):
    e = {"Action": action, "Package": "p"}
    if test:
        e["Test"] = test
    if output is not None:
        e["Output"] = output
    return json.dumps(e)


def walk(results=None, outputs=()):
    """A green walk, with `results` overriding test -> action and `outputs` as extra output lines."""
    want = {f"TestWC1NativeClose/{c}": "pass" for c in CASES}
    want |= {"TestWC1NativeRecovery": "pass", "TestWC1NativeRecovery/relaunch": "pass",
             "TestWC1NativeClose": "pass", "TestWC1NativeZoomGesture": "pass"}
    want |= dict.fromkeys([*PREVIEW, "TestWC1NativeFirstPreview"], "pass")
    want.update(results or {})
    lines = [event(action, test) for test, action in want.items() if action]
    lines += [event("output", output=o) for o in outputs]
    return lines


class VerdictTest(unittest.TestCase):
    def test_green_walk_is_accepted(self):
        bad, summary = check.judge(walk())
        self.assertEqual(bad, [])
        self.assertIn("none failed", summary)

    def test_unlisted_failure_is_refused(self):
        # WAILS1 review: a case the walk gains, or one outside REQUIRED, that fails must not pass unseen.
        bad, _ = check.judge(walk({"TestWC1NativeClose/NEW-CASE": "fail"}))
        self.assertEqual(bad, ["TestWC1NativeClose/NEW-CASE"])

    def test_parent_failure_is_refused(self):
        bad, _ = check.judge(walk({"TestWC1NativeClose": "fail"}))
        self.assertEqual(bad, ["TestWC1NativeClose"])

    def test_sheet_mu_01b_failure_is_refused(self):
        bad, _ = check.judge(walk({"TestWC1NativeClose/SHEET-MU-01b": "fail", "TestWC1NativeClose": "fail"}))
        self.assertEqual(bad, ["TestWC1NativeClose", "TestWC1NativeClose/SHEET-MU-01b"])
        bad, _ = check.judge(walk({"TestWC1NativeClose/SHEET-MU-01b": None}))
        self.assertEqual(bad, ["TestWC1NativeClose/SHEET-MU-01b"])

    def test_a_required_case_failing_is_refused(self):
        for case in sorted(check.REQUIRED):
            with self.subTest(case=case):
                bad, _ = check.judge(walk({case: "fail"}))
                self.assertEqual(bad, [case])

    def test_a_required_case_that_never_ran_is_refused(self):
        for case in sorted(check.REQUIRED):
            with self.subTest(case=case):
                bad, _ = check.judge(walk({case: None}))
                self.assertEqual(bad, [case])

    def test_the_first_preview_cases_are_required(self):
        self.assertLessEqual(set(PREVIEW), check.REQUIRED)

    def test_recovery_needs_a_subtest_and_every_one_passing(self):
        bad, _ = check.judge(walk({"TestWC1NativeRecovery/relaunch": None}))
        self.assertEqual(bad, ["no TestWC1NativeRecovery subtest ran"])
        bad, _ = check.judge(walk({"TestWC1NativeRecovery/relaunch": "fail"}))
        self.assertEqual(bad, ["TestWC1NativeRecovery/relaunch"])

    def test_the_sandbox_exit_is_refused(self):
        bad, _ = check.judge(walk(outputs=["bwrap: Can't make symlink\n", "exit status 2\n"]))
        self.assertEqual(bad, ["an app still exits 2 (sandbox)"])

    def test_the_early_probe_read_names_the_cause(self):
        failing = {"TestWC1NativeClose/SHEET-MU-01b": "fail", "TestWC1NativeClose": "fail"}
        bad, _ = check.judge(walk(failing, outputs=["Error: no file document is open\n"]))
        self.assertEqual(bad, ["TestWC1NativeClose", "TestWC1NativeClose/SHEET-MU-01b",
                               "the probe still reads the document before it exists"])
        bad, _ = check.judge(walk(outputs=["Error: no file document is open\n"]))
        self.assertEqual(bad, [])

    def test_an_empty_walk_is_refused(self):
        bad, _ = check.judge([])
        self.assertIn("no TestWC1NativeRecovery subtest ran", bad)
        self.assertGreaterEqual(len(bad), len(check.REQUIRED))


class CommandTest(unittest.TestCase):
    def run_script(self, *args):
        return subprocess.run([sys.executable, "-I", str(SCRIPT), *args], capture_output=True, text=True, timeout=60)

    def test_no_evidence_file_fails(self):
        with tempfile.TemporaryDirectory() as d:
            r = self.run_script(d)
        self.assertEqual(r.returncode, 1)
        self.assertIn("never ran its tests", r.stderr)

    def test_usage(self):
        self.assertEqual(self.run_script().returncode, 2)

    def test_exit_status_follows_the_verdict(self):
        for lines, rc in ((walk(), 0), (walk({"TestWC1NativeClose/Quit": "fail"}), 1)):
            with tempfile.TemporaryDirectory() as d:
                pathlib.Path(d, "native.jsonl").write_text("\n".join(lines) + "\n")
                r = self.run_script(d)
            self.assertEqual(r.returncode, rc, r.stderr)


if __name__ == "__main__":
    unittest.main()
