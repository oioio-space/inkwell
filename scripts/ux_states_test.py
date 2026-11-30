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

    # UX1-0b, rule H-16: the locale axis.
    LOCALES = ["fr", "en-XA", "en-XS", "ar-XB", "ja", "zh-Hans", "ko", "th", "ar", "hi", "tr"]

    def test_ux1_0b_h16_every_locale_meets_every_state(self):
        root = HERE.parent / "docs/ux/elements"
        axes = tomllib.loads((root / "axes.toml").read_text())["axes"]
        self.assertEqual(axes.get("locale"), self.LOCALES)
        shell = [r for r in tomllib.loads((root / "states.toml").read_text())["run"] if r["surface"] == "shell"]
        for other in ("state", "theme", "width"):
            have = {(r.get("locale"), r[other]) for r in shell}
            for value in {r[other] for r in shell}:
                for locale in self.LOCALES:
                    self.assertIn((locale, value), have, f"locale {locale} never meets {other} {value}")

    def test_ux1_0b_h16_fr_rows_of_ux1_0a_kept(self):
        # UX1-0a's covering (no locale) is kept whole as the fr rows: its runs and their findings keep their keys.
        plain = {"axes": {k: v for k, v in AXES["axes"].items() if k != "locale"}}
        before = ux_states.runs_of(SURFACES, plain)
        after = ux_states.runs_of(SURFACES, AXES)
        key = lambda r: (r["surface"], r["state"], r["theme"], r["width"])
        self.assertTrue({key(r) for r in before} <= {key(r) for r in after if r.get("locale") == "fr"})
        self.assertEqual(ux_states.missing_pairs(
            [{k: r[k] for k in ("state", "theme", "width", "locale")} for r in after],
            {"state": SURFACES["surface"]["s"]["states"], **AXES["axes"]}), [])


if __name__ == "__main__":
    unittest.main()
