"""Tests of scripts/ux_states.py (UX1-0a, rule H-4): the runs are an all-pairs covering, every state in both themes,
deterministic, and the committed states.toml is what the inputs give."""
import importlib.util
import pathlib
import tomllib
import unittest

HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("ux_states", HERE / "ux_states.py")
ux_states = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ux_states)

SURFACES = {"surface": {"s": {"states": ["a", "b", "c", "d"]}}}
AXES = {"axes": {"theme": ["light", "dark"], "width": [1280, 640], "locale": ["fr", "en-XA", "ar-XB"]}}


class UxStatesTest(unittest.TestCase):
    def test_ux1_0a_h4_every_pair_is_covered(self):
        runs = ux_states.runs_of(SURFACES, AXES)
        factors = {"state": SURFACES["surface"]["s"]["states"], **AXES["axes"]}
        self.assertEqual(ux_states.missing_pairs([{k: r[k] for k in factors} for r in runs], factors), [])
        # Fewer runs than the full product (4 × 2 × 2 × 3 = 48): the point of all-pairs.
        self.assertLess(len(runs), 48)
        self.assertEqual(ux_states.runs_of(SURFACES, AXES), runs, "deterministic")

    def test_ux1_0a_h4_each_state_in_both_themes(self):
        runs = ux_states.runs_of({"surface": {"s": {"states": ["a", "b", "c", "d", "e"]}}},
                                 {"axes": {"theme": ["light", "dark"], "width": [1280, 640]}})
        for state in "abcde":
            self.assertEqual({r["theme"] for r in runs if r["state"] == state}, {"light", "dark"}, state)

    def test_ux1_0a_h4_generated_states_are_committed(self):
        text = (HERE.parent / "docs/ux/elements/states.toml").read_text()
        self.assertEqual(ux_states.generate(HERE.parent), text)
        runs = tomllib.loads(text)["run"]
        self.assertGreaterEqual(len({r["state"] for r in runs if r["surface"] == "shell"}), 4)

    def test_ux1_0a_h4_a_broken_covering_is_refused(self):
        factors = {"state": ["a", "b"], "theme": ["light", "dark"], "width": [1280, 640]}
        runs = ux_states.covering(factors)
        self.assertEqual(ux_states.missing_pairs(runs, factors), [])
        for i in range(len(runs)):
            broken = runs[:i] + runs[i + 1:]
            self.assertTrue(ux_states.missing_pairs(broken, factors), f"run {i} removed and still covering")


if __name__ == "__main__":
    unittest.main()
