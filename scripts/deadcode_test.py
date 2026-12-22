"""Tests for scripts/deadcode.sh (block DC1): the baseline is exactly the set of unreachable exported functions, so a
new name and a stale baseline line each fail, named, and an exact baseline passes."""
import json
import pathlib
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent
SCRIPT = ROOT / "scripts" / "deadcode.sh"

# A saved `deadcode -json` output: one package, an exported function, an exported method, and two unexported names the
# check ignores (a function and a method), as the rule reads only the last segment.
REPORT = [{"Path": "example.com/m/p", "Funcs": [
    {"Name": "Open"}, {"Name": "Scope.Lose"}, {"Name": "helper"}, {"Name": "queue.pending"}]}]
EXACT = "# a comment\n\n   \n  # an indented comment\nexample.com/m/p.Open\n  example.com/m/p.Scope.Lose  \n"


class DeadcodeTest(unittest.TestCase):
    def run_check(self, baseline, report=REPORT, raw=None):
        """Runs the check on a saved report (JSON of report, or raw text) with paths relative to the working
        directory, a temporary one, so the script resolves them before it changes to the repository root."""
        with tempfile.TemporaryDirectory() as d:
            pathlib.Path(d, "report.json").write_text(json.dumps(report) if raw is None else raw)
            pathlib.Path(d, "baseline.txt").write_text(baseline)
            return subprocess.run(["bash", str(SCRIPT), "--report", "report.json", "--baseline", "baseline.txt"],
                                  cwd=d, capture_output=True, text=True, timeout=30)

    def test_dc1_1_stale_line_fails_naming_it(self):
        """DC1-1 a baseline line the analyzer no longer reports is stale: exit 1, the line named, nothing else named."""
        out = self.run_check(EXACT + "example.com/m/q.Gone\nexample.com/m/q.Gone\n")
        self.assertEqual(out.returncode, 1, out.stdout + out.stderr)
        self.assertEqual(out.stdout.splitlines(),
                         ["✗ stale baseline line, now reachable or gone: example.com/m/q.Gone"])
        self.assertIn("-whylive=NAME", out.stderr)

    def test_dc1_2_new_name_fails_naming_it(self):
        """DC1-2 an unreachable exported name the baseline lacks is new: exit 1, the name named, nothing else named."""
        out = self.run_check("example.com/m/p.Open\n")
        self.assertEqual(out.returncode, 1, out.stdout + out.stderr)
        self.assertEqual(out.stdout.splitlines(),
                         ["✗ new unreachable exported function: example.com/m/p.Scope.Lose"])
        self.assertNotIn("-whylive", out.stderr)

    def test_dc1_3_exact_baseline_passes(self):
        """DC1-3 a baseline equal to the set (comments, blank lines, spaces and unexported names aside) passes."""
        out = self.run_check(EXACT)
        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        self.assertIn("✓ deadcode", out.stdout)

    def test_dc1_4_both_kinds_each_named(self):
        """DC1-4 a stale line and a new name together: exit 1, each named once with its kind."""
        out = self.run_check("example.com/m/p.Open\nexample.com/m/q.Gone\n")
        self.assertEqual(out.returncode, 1, out.stdout + out.stderr)
        self.assertEqual(sorted(out.stdout.splitlines()),
                         ["✗ new unreachable exported function: example.com/m/p.Scope.Lose",
                          "✗ stale baseline line, now reachable or gone: example.com/m/q.Gone"])

    def test_names_sorted_within_each_kind(self):
        """Each kind lists its names in sorted order, whatever the order of the report and the baseline."""
        report = [{"Path": "example.com/m/z", "Funcs": [{"Name": "Zed"}, {"Name": "Alpha"}]}]
        out = self.run_check("example.com/m/q.Yon\nexample.com/m/q.Bee\n", report=report)
        self.assertEqual(out.returncode, 1, out.stdout + out.stderr)
        self.assertEqual(out.stdout.splitlines(),
                         ["✗ new unreachable exported function: example.com/m/z.Alpha",
                          "✗ new unreachable exported function: example.com/m/z.Zed",
                          "✗ stale baseline line, now reachable or gone: example.com/m/q.Bee",
                          "✗ stale baseline line, now reachable or gone: example.com/m/q.Yon"])

    def test_null_report_names_every_line_stale(self):
        """The analyzer prints null when nothing is dead: every baseline line is then stale."""
        out = self.run_check("example.com/m/p.Open\n", report=None)
        self.assertEqual(out.returncode, 1, out.stdout + out.stderr)
        self.assertEqual(out.stdout.splitlines(),
                         ["✗ stale baseline line, now reachable or gone: example.com/m/p.Open"])

    def test_unreadable_report_fails_without_a_verdict(self):
        """An empty, truncated, non-array or multi-value report is an error, never read as "no findings"."""
        for raw in ("", '[{"Path": "example.com/m/p", "Funcs": [', "{}", "false", "[] []"):
            with self.subTest(raw=raw):
                out = self.run_check("", raw=raw)
                self.assertNotEqual(out.returncode, 0, out.stdout + out.stderr)
                self.assertNotIn("✓", out.stdout)

    def test_option_without_value_prints_usage(self):
        """An option given without its value stops with the usage line and exit 2."""
        for flag in ("--report", "--baseline"):
            with self.subTest(flag=flag):
                out = subprocess.run(["bash", str(SCRIPT), flag], cwd=ROOT, capture_output=True, text=True,
                                     timeout=30)
                self.assertEqual(out.returncode, 2, out.stdout + out.stderr)
                self.assertIn("usage:", out.stderr)


if __name__ == "__main__":
    unittest.main()
