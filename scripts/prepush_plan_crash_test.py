"""An import-time crash of scripts/prepush_plan.py is not a G-4 refusal (block MQ2, code review finding 1).

Python exits 1 on an uncaught exception, the code the hook reads as rule G-4's refusal. A bad INKWELL_CANDIDATE_RUN_BUDGET
makes `import candidate_run` raise before main() runs: the plan must exit 2, so the hook refuses a push to main and
runs the full CI for a candidate push (plan « Hook and plan »). The hook runs as a process in prepush_plan_test's clone.
"""
import pathlib
import subprocess
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import prepush_plan_test as ppt  # noqa: E402 — the module, not its names: its TestCases run under their own file

BAD = {"INKWELL_CANDIDATE_RUN_BUDGET": "x"}


class ImportCrash(ppt.Hook):
    def test_an_import_time_crash_exits_2_and_the_hook_fails_closed(self):
        tip = self.proven()
        candidate = f"refs/heads/b {tip} refs/heads/candidate/l {ppt.cpt.ZERO}\n"
        plan = subprocess.run([sys.executable, "-I", str(self.root / "scripts/prepush_plan.py")], input=candidate,
                              cwd=self.root, env={**self.env, **BAD}, capture_output=True, text=True, timeout=60)
        self.assertEqual(plan.returncode, 2, plan.stdout + plan.stderr)
        self.assertIn("ValueError", plan.stderr)
        self.assert_full(*self.hook(candidate, **BAD))
        self.assert_refused(*self.hook(self.main_line(tip), **BAD))


if __name__ == "__main__":
    unittest.main()
