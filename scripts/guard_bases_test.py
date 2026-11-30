"""CI3e: the base a shrink-only list is compared with (scripts/guard-bases.sh, docs/plans/2026-11-30-ci3e-merge-base.md).

The rule: the merge-base of HEAD with `main` when that branch exists, else with `origin/main`; on main itself also
HEAD's parent; fail closed (exit 1, the reason on stderr) when neither ref exists, the clone is shallow or git gives
no merge-base. Each case is a throwaway clone of a small origin, shaped as a CI checkout is (GitHub run 46364255643: a
candidate branch checked out, every other branch only as origin/*). Scratch is Python's default temp dir, which
heavy.sh points at its job folder on disk.
"""
import importlib.util
import itertools
import json
import os
import pathlib
import subprocess
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
HELPER = HERE / "guard-bases.sh"
spec = importlib.util.spec_from_file_location("inventory_ci3e", HERE / "inventory.py")
inventory = importlib.util.module_from_spec(spec)
spec.loader.exec_module(inventory)

FINDING = {"check": "H-8", "el": "status.zoom", "kind": "target", "block": "UX1-1", "limit": 34,
           "runs": {"shell.document/light/1280/chromium/linux-host": 28}}


ENV = dict(os.environ, GIT_CONFIG_GLOBAL="/dev/null", GIT_CONFIG_NOSYSTEM="1")


def git(root, *args):
    return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "-C", str(root), *args],
                          check=True, capture_output=True, text=True, timeout=60, env=ENV).stdout.strip()


def helper(root):
    return subprocess.run(["bash", str(HELPER)], cwd=root, capture_output=True, text=True, timeout=60, env=ENV)


class GuardBasesTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        """One origin with three commits (c0 without the finding, c1 and c2 with it), only read by the clones."""
        cls.tmp = pathlib.Path(cls.enterClassContext(tempfile.TemporaryDirectory(prefix="ci3e-")))
        cls.names = itertools.count()
        cls.origin = cls.tmp / "origin"
        (cls.origin / "docs/ux/elements").mkdir(parents=True)
        git(cls.origin, "init", "-q", "-b", "main")
        cls.commits = []
        for i in range(3):
            (cls.origin / "docs/ux/elements/findings.json").write_text(json.dumps([FINDING] if i else []))
            (cls.origin / f"f{i}").write_text(str(i))
            git(cls.origin, "add", "-A")
            git(cls.origin, "commit", "-q", "-m", f"c{i}")
            cls.commits.append(git(cls.origin, "rev-parse", "HEAD"))

    def clone(self, *flags, main_at=None):
        """A clone on branch `candidate` (one commit past origin/main), with no local main unless main_at."""
        root = self.tmp / f"clone{next(self.names)}"
        git(self.tmp, "clone", "-q", *flags, f"file://{self.origin}", str(root))
        git(root, "checkout", "-q", "-b", "candidate")
        (root / "g").write_text("candidate")
        git(root, "add", "-A")
        git(root, "commit", "-q", "-m", "candidate")
        git(root, "branch", "-q", "-D", "main")
        if main_at is not None:
            git(root, "branch", "-q", "main", main_at)
        return root

    def test_ci3e_only_origin_main_gives_its_merge_base(self):
        root = self.clone()
        self.assertFalse(git(root, "for-each-ref", "refs/heads/main"))
        p = helper(root)
        self.assertEqual((p.returncode, p.stdout.split()), (0, [self.commits[2]]), p.stderr)
        self.assertEqual(inventory.guard_bases(root), ([self.commits[2]], None))
        self.assertEqual(inventory.check_ui_guards(root, {"UX1"}), [])

    def test_ci3e_local_main_wins_over_origin_main(self):
        root = self.clone(main_at=self.commits[1])
        p = helper(root)
        self.assertEqual((p.returncode, p.stdout.split()), (0, [self.commits[1]]), p.stderr)
        # Judged against c1: c2 changed nothing in findings.json, so no finding.
        self.assertEqual(inventory.check_ui_guards(root, {"UX1"}), [])

    def test_ci3e_on_main_the_parent_is_judged_too(self):
        root = self.clone()
        git(root, "checkout", "-q", "--detach", "origin/main")
        p = helper(root)
        self.assertEqual((p.returncode, p.stdout.split()), (0, [self.commits[2], self.commits[1]]), p.stderr)
        self.assertEqual(inventory.check_ui_guards(root, {"UX1"}), [])

    def test_ci3e_neither_ref_fails_closed(self):
        root = self.clone()
        git(root, "update-ref", "-d", "refs/remotes/origin/main")
        git(root, "remote", "set-head", "origin", "-d")
        p = helper(root)
        self.assertEqual((p.returncode, p.stdout), (1, ""))
        self.assertIn("neither main nor origin/main", p.stderr)
        bases, reason = inventory.guard_bases(root)
        self.assertIsNone(bases)
        self.assertIn("neither main nor origin/main", reason)
        found = " ".join(inventory.check_ui_guards(root, {"UX1"}))
        self.assertIn("no merge-base", found)
        self.assertIn("neither main nor origin/main", found)

    def test_ci3e_shallow_clone_fails_closed(self):
        root = self.clone("--depth", "1")
        p = helper(root)
        self.assertEqual((p.returncode, p.stdout), (1, ""))
        self.assertIn("shallow", p.stderr)
        self.assertIn("shallow", " ".join(inventory.check_ui_guards(root, {"UX1"})))

    def test_ci3e_no_common_history_fails_closed(self):
        root = self.clone()
        git(root, "checkout", "-q", "--orphan", "lone")
        git(root, "commit", "-q", "-m", "lone")
        p = helper(root)
        self.assertEqual((p.returncode, p.stdout), (1, ""))
        self.assertIn("no merge-base of HEAD with origin/main", p.stderr)

    def test_ci3e_callers_keep_no_merge_base_of_their_own(self):
        for name in ("ux_elements.mjs", "inventory.py"):
            text = (HERE / name).read_text()
            self.assertFalse('"merge-base"' in text, f"{name} still runs git merge-base itself")
            self.assertIn("guard-bases.sh", text, name)


if __name__ == "__main__":
    unittest.main()
