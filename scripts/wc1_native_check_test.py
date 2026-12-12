"""CI5: the verdict on WC1's native walk (scripts/wc1_native_check.py), one judgement for the loop and the CI job.

Each case builds the `go test -json` lines a walk writes and states what the verdict must say, so that a verdict
which accepts a walk with a hidden failure, or refuses a walk that is green but for FM1, shows here first. The last case
runs the script on the real evidence of the TMP2 gate when the author's archive holds it."""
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

CASES = ["SAV-03b", "PC1b-join", "Quit", "SIGTERM", "GNOMELogout"]
ARCHIVE = pathlib.Path.home() / "inkwell-archive/2026-12-12/TMP2-gate/tmp2/native.jsonl"


def event(action, test=None, output=None):
    e = {"Action": action, "Package": "p"}
    if test:
        e["Test"] = test
    if output is not None:
        e["Output"] = output
    return json.dumps(e)


def walk(results=None, outputs=()):
    """A green walk (FM1's case red), with `results` overriding test -> action and `outputs` as extra output lines."""
    want = {f"TestWC1NativeClose/{c}": "pass" for c in CASES}
    want |= {"TestWC1NativeRecovery": "pass", "TestWC1NativeRecovery/relaunch": "pass",
             check.FM1: "fail", "TestWC1NativeClose": "fail"}
    want.update(results or {})
    lines = [event(action, test) for test, action in want.items() if action]
    lines += [event("output", output=o) for o in outputs]
    return lines


class VerdictTest(unittest.TestCase):
    def test_green_but_for_fm1(self):
        bad, summary = check.judge(walk())
        self.assertEqual(bad, [])
        self.assertIn("SHEET-MU-01b: fail (FM1)", summary)

    def test_unlisted_failure_is_refused(self):
        # WAILS1 review: a case the walk gains, or one outside REQUIRED, that fails must not pass unseen.
        bad, _ = check.judge(walk({"TestWC1NativeClose/NEW-CASE": "fail"}))
        self.assertEqual(bad, ["TestWC1NativeClose/NEW-CASE"])

    def test_parent_failure_without_fm1_is_refused(self):
        bad, _ = check.judge(walk({check.FM1: "pass"}))
        self.assertEqual(bad, ["TestWC1NativeClose"])

    def test_fm1_fixed_is_accepted(self):
        bad, summary = check.judge(walk({check.FM1: "pass", "TestWC1NativeClose": "pass"}))
        self.assertEqual(bad, [])
        self.assertIn("SHEET-MU-01b: pass", summary)

    def test_a_required_case_failing_is_refused(self):
        for case in CASES:
            with self.subTest(case=case):
                bad, _ = check.judge(walk({f"TestWC1NativeClose/{case}": "fail"}))
                self.assertEqual(bad, [f"TestWC1NativeClose/{case}"])

    def test_a_required_case_that_never_ran_is_refused(self):
        bad, _ = check.judge(walk({"TestWC1NativeClose/Quit": None}))
        self.assertEqual(bad, ["TestWC1NativeClose/Quit"])

    def test_recovery_needs_a_subtest_and_every_one_passing(self):
        bad, _ = check.judge(walk({"TestWC1NativeRecovery/relaunch": None}))
        self.assertEqual(bad, ["no TestWC1NativeRecovery subtest ran"])
        bad, _ = check.judge(walk({"TestWC1NativeRecovery/relaunch": "fail"}))
        self.assertEqual(bad, ["TestWC1NativeRecovery/relaunch"])

    def test_the_sandbox_exit_is_never_fm1(self):
        bad, _ = check.judge(walk(outputs=["bwrap: Can't make symlink\n", "exit status 2\n"]))
        self.assertEqual(bad, ["an app still exits 2 (sandbox)"])

    def test_the_early_probe_read_is_never_fm1(self):
        bad, _ = check.judge(walk(outputs=["Error: no file document is open\n"]))
        self.assertEqual(bad, ["the probe still reads the document before it exists"])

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

    @unittest.skipUnless(ARCHIVE.is_file(), "the TMP2 gate evidence is not in this machine's archive")
    def test_the_evidence_of_the_tmp2_gate_passes(self):
        r = self.run_script(str(ARCHIVE.parent))
        self.assertEqual((r.returncode, r.stderr), (0, ""))
        self.assertIn("SHEET-MU-01b: fail (FM1)", r.stdout)


if __name__ == "__main__":
    unittest.main()
