"""Tests of scripts/code_mutants.py (block FM1b-4a): each rule of the catalogue check, CM1 to CM7.

The tests carry no docstring, so that `unittest -v` prints « ... ok » on the test's own line (the gate reads it).
"""
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import code_mutants  # noqa: E402


def git(root, *args):
    subprocess.run(["git", "-C", str(root), *args], check=True, capture_output=True,
                   env={**os.environ, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t",
                        "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"})


class Repo:
    """A throwaway git repository holding `src/a.go` and catalogues, checked with code_mutants.problems."""

    def __init__(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = pathlib.Path(self.tmp.name).resolve()
        git(self.root, "init", "-q", "-b", "main")
        self.write("src/a.go", "package a\n\nfunc f(x int) bool {\n\treturn x > 0\n}\n")

    def write(self, rel, text):
        p = self.root / rel
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(text)
        git(self.root, "add", rel)

    def commit(self):
        git(self.root, "commit", "-q", "-m", "c")

    def problems(self, bases=()):
        return [message for _, message in code_mutants.problems(self.root, bases)[0]]

    def close(self):
        self.tmp.cleanup()


def entry(i="A1", file="src/a.go", anchor="x > 0", replacement="x >= 0", extra=""):
    lines = [f'id = "{i}"'] if i is not None else []
    if file is not None:
        lines.append(f'file = "{file}"')
    if anchor is not None:
        lines.append(f'anchor = "{anchor}"')
    if replacement is not None:
        lines.append(f'replacement = "{replacement}"')
    return "[[mutant]]\n" + "\n".join(lines) + ("\n" + extra if extra else "") + "\n"


class CodeMutantsTest(unittest.TestCase):
    def setUp(self):
        self.repo = Repo()

    def tearDown(self):
        self.repo.close()

    def test_CM1_anchor_found_once(self):
        # Found once: clean. Found 0 times, or twice: stale.
        self.repo.write("src/a.mutants.toml", entry())
        self.assertEqual(self.repo.problems(), [])
        self.repo.write("src/a.mutants.toml", entry(anchor="x < 0"))
        self.assertTrue(any("found 0 times" in p for p in self.repo.problems()))
        self.repo.write("src/b.go", "package a\n\nfunc g(x int) bool { return x > 0 || x > 0 }\n")
        self.repo.write("src/a.mutants.toml", entry(file="src/b.go"))
        self.assertTrue(any("found 2 times" in p for p in self.repo.problems()))

    def test_CM2_retired_needs_a_reason(self):
        gone = entry(anchor="x < 0", extra='retired = "block Z removed the rule; successor K1"')
        self.repo.write("src/a.mutants.toml", gone)
        self.assertEqual(self.repo.problems(), [])
        for bad in ('retired = ""', "retired = true"):
            self.repo.write("src/a.mutants.toml", entry(anchor="x < 0", extra=bad))
            self.assertTrue(any("retired needs its reason" in p for p in self.repo.problems()), bad)

    def test_CM3_file_inside_the_repository(self):
        self.repo.write("src/a.mutants.toml", entry(file="src/none.go"))
        self.assertTrue(any("not a file" in p for p in self.repo.problems()))
        for f in ("/etc/hostname", "../outside.go", "src/../../outside.go"):
            self.repo.write("src/a.mutants.toml", entry(file=f))
            self.assertTrue(any("outside the repository" in p for p in self.repo.problems()), f)
        with tempfile.TemporaryDirectory() as out:
            target = pathlib.Path(out, "o.go")
            target.write_text("x > 0\n")
            (self.repo.root / "src/link.go").symlink_to(target)
            self.repo.write("src/a.mutants.toml", entry(file="src/link.go"))
            self.assertTrue(any("outside the repository" in p for p in self.repo.problems()))

    def test_CM4_duplicate_id(self):
        self.repo.write("src/a.go", "package a\n\nfunc f(x, y int) bool { return x > 0 && y < 9 }\n")
        self.repo.write("src/a.mutants.toml", entry() + entry(anchor="y < 9", replacement="y <= 9"))
        self.assertTrue(any("id A1 twice" in p for p in self.repo.problems()))

    def test_CM5_malformed_entries(self):
        self.repo.write("src/a.mutants.toml", entry(replacement="x > 0"))
        self.assertTrue(any("replacement equals its anchor" in p for p in self.repo.problems()))
        for missing in ("i", "file", "anchor", "replacement"):
            self.repo.write("src/a.mutants.toml", entry(**{missing: None}))
            self.assertTrue(any("lacks" in p for p in self.repo.problems()), missing)
        # An empty replacement is a deletion mutant, not a missing field.
        self.repo.write("src/a.mutants.toml", entry(replacement=""))
        self.assertEqual(self.repo.problems(), [])
        self.repo.write("src/a.mutants.toml", "[[mutant]\nid = 1\n")
        self.assertTrue(any("does not parse" in p for p in self.repo.problems()))

    def test_CM6_retired_entry_still_found(self):
        self.repo.write("src/a.mutants.toml", entry(extra='retired = "block Z removed the rule; successor K1"'))
        self.assertTrue(any("retired but its anchor is still found once" in p for p in self.repo.problems()))

    def test_CM7_id_deleted_rather_than_retired(self):
        self.repo.write("src/a.go", "package a\n\nfunc f(x, y int) bool { return x > 0 && y < 9 }\n")
        self.repo.write("src/a.mutants.toml", entry() + entry(i="A2", anchor="y < 9", replacement="y <= 9"))
        self.repo.commit()
        git(self.repo.root, "checkout", "-q", "-b", "block")
        bases = code_mutants.guard_bases(self.repo.root)
        self.repo.write("src/a.mutants.toml", entry())
        self.assertTrue(any("A2 deleted" in p for p in self.repo.problems(bases)))
        self.repo.write("src/a.mutants.toml", entry() + entry(i="A2", anchor="y < 0", replacement="y <= 0",
                                                              extra='retired = "block Z removed the rule"'))
        self.assertEqual(self.repo.problems(bases), [])
        # The whole catalogue removed: every id it held is deleted.
        git(self.repo.root, "rm", "-q", "-f", "src/a.mutants.toml")
        found = self.repo.problems(bases)
        self.assertTrue(any("A1 deleted" in p for p in found) and any("A2 deleted" in p for p in found), found)
        # On main itself, the last commit is judged too (its parent is a base).
        git(self.repo.root, "checkout", "-q", "-f", "main")
        self.repo.write("src/a.mutants.toml", entry())
        self.repo.commit()
        self.assertTrue(any("A2 deleted" in p for p in self.repo.problems(code_mutants.guard_bases(self.repo.root))))
        # Fails closed: no repository, no green.
        with tempfile.TemporaryDirectory() as bare:
            with self.assertRaises(code_mutants.GitError):
                code_mutants.problems(bare)


if __name__ == "__main__":
    unittest.main()
