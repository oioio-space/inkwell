"""Tests of scripts/guard_reid.py: the guard's failing lines are read whatever their kind, a finding whose (file, kind)
an override of the block's decision covers gets its own override at the new id (nothing moved: the other base's id
stays valid), a finding no override covers is reported, and other blocks' overrides are never touched."""
import contextlib
import io
import json
import pathlib
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import guard_reid as gr  # noqa: E402

PLAN = "docs/plans/2026-12-29-x.md"
OUT = """OVERRIDE 1111111111111111111111111111111111111111111111111111111111111111 mise.toml: fine
aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa: scripts/x.py: gate dependency changed
bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb: scripts/x_test.py: timeout increased: p = run(timeout=#)
cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc: mise.toml: timeout expression removed or rewritten: run = ["a"]
dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd: mise.toml: gate dependency changed: mise task test:py
"""


class Findings(unittest.TestCase):
    def test_every_failing_line_is_read_and_override_lines_are_not(self):
        self.assertEqual([(f, gr.kind(t)) for _, f, t in gr.findings(OUT)],
                         [("scripts/x.py", "gate dependency changed"), ("scripts/x_test.py", "timeout increased"),
                          ("mise.toml", "timeout expression removed or rewritten"), ("mise.toml", "gate dependency changed")])
        self.assertEqual(gr.findings("gate guard: pass\n"), [])

    def test_kind_is_the_leading_words_a_reason_repeats(self):
        self.assertEqual(gr.kind("gate dependency changed (TB1c1: new; the harness)"), "gate dependency changed")
        self.assertEqual(gr.kind("timeout increased: p = run(timeout=#)"), "timeout increased")


class Cover(unittest.TestCase):
    def overrides(self):
        return [
            {"id": "0" * 64, "reason": "scripts/x.py: gate dependency changed (X: new)", "decision": PLAN},
            {"id": "1" * 64, "reason": "scripts/x_test.py: timeout increased: a marker on the line, 30 on both sides", "decision": PLAN},
            {"id": "2" * 64, "reason": "mise.toml: timeout expression removed or rewritten: the test:py caps", "decision": PLAN},
            {"id": "3" * 64, "reason": "mise.toml: gate dependency changed: mise task test:py (another block)", "decision": "docs/plans/other.md"},
        ]

    def test_covered_findings_get_their_own_override_the_old_ones_stay_and_uncovered_findings_are_reported(self):
        ovs = self.overrides()
        added, uncovered = gr.cover(ovs, gr.findings(OUT), PLAN)
        # The four originals untouched (their ids may be another base's); the whole-file finding gets a copy with the
        # same reason; the two line-level findings (texts nobody covered) and the other block's key are left.
        self.assertEqual([o["id"][0] for o in ovs], ["0", "1", "2", "3", "a"])
        self.assertEqual((ovs[4]["reason"], ovs[4]["decision"]), (ovs[0]["reason"], PLAN))
        self.assertEqual(added, ["scripts/x.py (gate dependency changed): + aaaaaaaaaaaa"])
        self.assertEqual(uncovered, ["scripts/x_test.py: timeout increased: p = run(timeout=#)",
                                     'mise.toml: timeout expression removed or rewritten: run = ["a"]',
                                     "mise.toml: gate dependency changed: mise task test:py"])

    def test_an_override_already_at_the_right_id_is_no_addition(self):
        ovs = self.overrides()
        ovs[0]["id"] = "a" * 64
        added, _ = gr.cover(ovs, gr.findings(OUT), PLAN)
        self.assertFalse(any(line.startswith("scripts/x.py ") for line in added))
        self.assertEqual(len(ovs), 4)

    def test_a_line_level_finding_is_never_copied(self):
        # A rewritten timeout on another line of a file with a justified timeout override is not that justification
        # (TB2b: the two probes of heavy_cap_test.py each got a hand-written override).
        out = ("e" * 64 + ": scripts/y_test.py: timeout increased: a = run(timeout=#)\n"
               + "f" * 64 + ": scripts/y_test.py: timeout expression removed or rewritten: b = heavy(\"--timeout\", \"#\")\n")
        ovs = [{"id": "7" * 64, "reason": "scripts/y_test.py: timeout increased: the a line, a marker only", "decision": PLAN},
               {"id": "8" * 64, "reason": "scripts/y_test.py: timeout expression removed or rewritten: the b probe", "decision": PLAN}]
        added, uncovered = gr.cover(ovs, gr.findings(out), PLAN)
        self.assertEqual((added, [o["id"][0] for o in ovs]), ([], ["7", "8"]))
        self.assertEqual(uncovered, ["scripts/y_test.py: timeout increased: a = run(timeout=#)",
                                     'scripts/y_test.py: timeout expression removed or rewritten: b = heavy("--timeout", "#")'])

    def left_to_a_human(self, covered, findings):
        """cover() with the overrides `covered` (reasons) writes no id for `findings` and keeps the old ones."""
        ovs = [{"id": str(i) * 64, "reason": r, "decision": PLAN} for i, r in enumerate(covered)]
        out = "".join(f"{c * 64}: {finding}\n" for c, finding in zip("abc", findings))
        before = [dict(o) for o in ovs]
        added, uncovered = gr.cover(ovs, gr.findings(out), PLAN)
        self.assertEqual((added, uncovered, ovs), ([], findings, before))

    def test_a_raised_timeout_is_left_to_a_human(self):
        """GI1-6 the finding's text hides the numbers: `timeoutFor(5 * 2)` covered, then `timeoutFor(5 * 100000)` in the
        file, is the same text at a new id. Raised, removed and increased timeouts are all left, whatever a reason
        quotes."""
        for finding, reason in (("a.ts: timeout expression removed or rewritten: timeoutFor(# * #)",) * 2,
                                ("a.ts: timeout increased: timeoutFor(# * #)",) * 2,
                                ("a.ts: timeout removed: setTimeout(run, #);",
                                 "a.ts: timeout removed: setTimeout(run, #): the frame bound replaces it")):
            with self.subTest(finding=finding):
                self.left_to_a_human([reason], [finding])

    def test_a_second_skip_is_left_to_a_human(self):
        """GI1-6 one skip covered, then three in the file: the same text at a new id; a build constraint beside a
        covered whole-file finding is not covered by it."""
        self.left_to_a_human(["a.test.ts: added test skip: the one Windows case"], ["a.test.ts: added test skip"])
        self.left_to_a_human(["x_test.go: gate dependency changed (X)"],
                             ["x_test.go: added build constraint to a test file"])

    def test_a_clean_guard_adds_nothing(self):
        ovs = self.overrides()
        self.assertEqual(gr.cover(ovs, gr.findings("gate guard: pass\n"), PLAN), ([], []))
        self.assertEqual([o["id"][0] for o in ovs], ["0", "1", "2", "3"])


class NewFiles(unittest.TestCase):
    def test_new_covers_the_files_the_block_creates_and_nothing_else(self):
        """GI1-7 `--new` adds an override for the dependency finding of a file absent from the freeze commit; an
        existing file, a new machinery file and a timeout stay uncovered."""
        with tempfile.TemporaryDirectory(prefix="guard-reid-") as tmp:
            root = pathlib.Path(tmp)
            (root / "scripts").mkdir()
            (root / "gates").mkdir()
            (root / "scripts/old.py").write_text("x = 1\n")
            git = ["git", "-c", "user.name=t", "-c", "user.email=t@example.invalid"]
            for args in (["init", "-q"], ["add", "-A"], ["commit", "-q", "-m", "freeze"]):
                subprocess.run(git + args, cwd=root, check=True, capture_output=True)
            out = "".join(f"{c * 64}: {finding}\n" for c, finding in zip("abcd", (
                "scripts/new.py: gate dependency changed", "scripts/old.py: gate dependency changed",
                "scripts/gate_new.py: gate machinery changed", "scripts/new_test.py: timeout increased: p(timeout=#)")))
            (root / "scripts/gate.py").write_text("print('gate guard: pass')\n")
            (root / "scripts/gate-guard.py").write_text(
                "import json, pathlib, sys\n"
                "listed = json.loads(pathlib.Path('gates/guard-overrides.json').read_text())['overrides']\n"
                "done = {o['id'] for o in listed}\n"
                f"left = [l for l in {out!r}.splitlines() if l[:64] not in done]\n"
                "print('\\n'.join(left) or 'gate guard: pass')\nsys.exit(bool(left))\n")
            for name in ("new.py", "gate_new.py", "new_test.py"):
                (root / "scripts" / name).write_text("x = 1\n")
            path = root / "gates/guard-overrides.json"
            path.write_text('{"overrides": []}\n')
            with contextlib.redirect_stdout(io.StringIO()):
                gr.main([PLAN, "--freeze", "HEAD", "--new"], root)
            self.assertEqual(json.loads(path.read_text())["overrides"], [{
                "id": "a" * 64, "decision": PLAN,
                "reason": "scripts/new.py: gate dependency changed: new file of the block, named by its frozen gate"}])
            with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                gr.main([PLAN, "--new"], root)


if __name__ == "__main__":
    unittest.main()
