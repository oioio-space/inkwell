#!/usr/bin/env python3
"""scripts/go_mutants.py: catalogue checks and event parsing (pure), and one run on a tiny Go module (integration)."""
import json
import pathlib
import shutil
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import go_mutants as gm  # noqa: E402

REPO = gm.REPO
(REPO / ".task").mkdir(exist_ok=True)

GO_SRC = "package calc\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n\nfunc Sub(a, b int) int {\n\treturn a - b\n}\n"
GO_TEST = """package calc

import "testing"

func TestAdd(t *testing.T) {
	if Add(2, 3) != 5 {
		t.Fatal("add")
	}
}

func TestSubLoose(t *testing.T) {
	_ = Sub(2, 3) // does not check the result
}
"""
CATALOGUE = """
[[mutant]]
id = "K"
file = "internal/calc/calc.go"
anchor = "return a + b"
replacement = "return a - b"

[[mutant]]
id = "S"
file = "internal/calc/calc.go"
anchor = "return a - b"
replacement = "return a + b"

[[mutant]]
id = "N"
file = "internal/calc/calc.go"
anchor = "return a + b"
replacement = "return 0"
"""


def ev(*pairs):
    return "\n".join(json.dumps({"Action": a, "Test": t}) for t, a in pairs) + "\nFAIL\tpkg [build failed]\n"


class Pure(unittest.TestCase):
    def mutant(self, **kw):
        m = {"id": "G1", "file": "internal/calc/calc.go", "anchor": "return a + b", "replacement": "return 0"}
        m.update(kw)
        return m

    def tree(self):
        d = pathlib.Path(tempfile.mkdtemp(prefix="go-mutants-"))
        self.addCleanup(shutil.rmtree, d, True)
        (d / "internal/calc").mkdir(parents=True)
        (d / "internal/calc/calc.go").write_text(GO_SRC)
        (d / "internal/calc/calc_test.go").write_text(GO_TEST)
        return d

    def test_ids_must_equal_want(self):
        bad, _ = gm.check([self.mutant()], {"G1": [], "G2": []}, self.tree())
        self.assertTrue(any("catalogue ids" in b for b in bad))

    def test_anchor_must_be_unique(self):
        bad, good = gm.check([self.mutant(anchor="return")], {"G1": []}, self.tree())
        self.assertEqual(good, [])
        self.assertTrue(any("2 times" in b for b in bad))

    def test_anchor_must_exist(self):
        bad, _ = gm.check([self.mutant(anchor="absent")], {"G1": []}, self.tree())
        self.assertTrue(any("0 times" in b for b in bad))

    def test_replacement_must_differ(self):
        bad, _ = gm.check([self.mutant(replacement="return a + b")], {"G1": []}, self.tree())
        self.assertTrue(any("equal to the anchor" in b for b in bad))

    def test_test_file_refused(self):
        bad, good = gm.check([self.mutant(file="internal/calc/calc_test.go", anchor="Add(2, 3)")], {"G1": []}, self.tree())
        self.assertEqual(good, [])
        self.assertTrue(any("non-test" in b for b in bad))

    def test_file_outside_roots_refused(self):
        t = self.tree()
        (t / "docs").mkdir()
        (t / "docs/x.go").write_text(GO_SRC)
        bad, _ = gm.check([self.mutant(file="docs/x.go")], {"G1": []}, t)
        self.assertTrue(any("non-test" in b for b in bad))

    def test_valid_mutant_accepted(self):
        bad, good = gm.check([self.mutant()], {"G1": []}, self.tree())
        self.assertEqual(bad, [])
        self.assertIn("return 0", good[0][1])

    def test_events(self):
        out = ev(("TestK", "run"), ("TestK", "fail"), ("TestS", "run"), ("TestS", "pass"))
        seen = gm.parse_events(out)
        self.assertEqual(gm.verdict(seen, "TestK"), "killed")
        self.assertEqual(gm.verdict(seen, "TestS"), "survived")
        self.assertEqual(gm.verdict(seen, "TestN"), "missing")

    def test_nested_module_runs_from_protocol(self):
        cwd, argv = gm.go_command(pathlib.Path("/r"), "./protocol/x", ["T"], 9, "/o.json")
        self.assertEqual(cwd, pathlib.Path("/r/protocol"))
        self.assertEqual(argv[-1], "./x")
        self.assertIn("-overlay", argv)

    def test_root_package_runs_from_root_even_for_a_protocol_file(self):
        # A protocol/ file tested by a root package builds through go.mod's replace directive.
        cwd, argv = gm.go_command(pathlib.Path("/r"), "./internal/identity", ["T"], 9, "/o.json")
        self.assertEqual(cwd, pathlib.Path("/r"))
        self.assertEqual(argv[-1], "./internal/identity")


class Integration(unittest.TestCase):
    def test_killed_survived_and_did_not_run(self):
        root = pathlib.Path(tempfile.mkdtemp(prefix="go-mutants-"))
        self.addCleanup(shutil.rmtree, root, True)
        (root / "internal/calc").mkdir(parents=True)
        (root / "go.mod").write_text("module example.com/calc\n\ngo 1.21\n")
        (root / "internal/calc/calc.go").write_text(GO_SRC)
        (root / "internal/calc/calc_test.go").write_text(GO_TEST)
        (root / "m.toml").write_text(CATALOGUE)
        pkg = "./internal/calc"
        want = {"K": [{"pkg": pkg, "tests": ["TestAdd"], "cap": 120}],
                "S": [{"pkg": pkg, "tests": ["TestSubLoose"], "cap": 120}],
                "N": [{"pkg": pkg, "tests": ["TestNoSuch"], "cap": 120}]}
        bad = gm.run("m.toml", want, root=root)
        self.assertEqual(len(bad), 2, bad)
        self.assertTrue(any(b.startswith("S survived") for b in bad), bad)
        self.assertTrue(any(b.startswith("N: TestNoSuch did not run") for b in bad), bad)
        self.assertEqual((root / "internal/calc/calc.go").read_text(), GO_SRC)


if __name__ == "__main__":
    unittest.main()
