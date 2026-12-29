"""Tests of scripts/guard_reid.py: the guard's failing lines are read whatever their kind, a finding whose (file, kind)
an override of the block's decision covers gets its own override at the new id (nothing moved: the other base's id
stays valid), a finding no override covers is reported, and other blocks' overrides are never touched."""
import pathlib
import sys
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

    def test_a_clean_guard_adds_nothing(self):
        ovs = self.overrides()
        self.assertEqual(gr.cover(ovs, gr.findings("gate guard: pass\n"), PLAN), ([], []))
        self.assertEqual([o["id"][0] for o in ovs], ["0", "1", "2", "3"])


if __name__ == "__main__":
    unittest.main()
