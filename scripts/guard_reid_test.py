"""Tests of scripts/guard_reid.py: the guard's failing lines are read whatever their kind, an override of the block's
decision moves to the new id when its (file, kind) matches, a finding no override covers is reported, and other
blocks' overrides are never touched."""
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


class Reassign(unittest.TestCase):
    def overrides(self):
        return [
            {"id": "0" * 64, "reason": "scripts/x.py: gate dependency changed (X: new)", "decision": PLAN},
            {"id": "1" * 64, "reason": "scripts/x_test.py: timeout increased: a marker on the line, 30 on both sides", "decision": PLAN},
            {"id": "2" * 64, "reason": "mise.toml: timeout expression removed or rewritten: the test:py caps", "decision": PLAN},
            {"id": "3" * 64, "reason": "mise.toml: gate dependency changed: mise task test:py (another block)", "decision": "docs/plans/other.md"},
        ]

    def test_matching_overrides_move_the_others_stay_and_uncovered_findings_are_reported(self):
        ovs = self.overrides()
        moves, uncovered = gr.reassign(ovs, gr.findings(OUT), PLAN)
        self.assertEqual([o["id"][0] for o in ovs], ["a", "b", "c", "3"])  # the other block's override untouched
        self.assertEqual(len(moves), 3)
        self.assertEqual(uncovered, ["mise.toml: gate dependency changed: mise task test:py"])

    def test_an_override_already_at_the_right_id_is_no_move(self):
        ovs = self.overrides()
        ovs[0]["id"] = "a" * 64
        moves, _ = gr.reassign(ovs, gr.findings(OUT), PLAN)
        self.assertFalse(any(line.startswith("scripts/x.py ") for line in moves))

    def test_a_clean_guard_moves_nothing(self):
        ovs = self.overrides()
        self.assertEqual(gr.reassign(ovs, gr.findings("gate guard: pass\n"), PLAN), ([], []))
        self.assertEqual([o["id"][0] for o in ovs], ["0", "1", "2", "3"])


if __name__ == "__main__":
    unittest.main()
