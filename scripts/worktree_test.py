#!/usr/bin/env python3
"""scripts/worktree.sh makes a block's worktree usable at once, on a temporary repository with a fake `mise`.

The fake records each call (arguments and folder) and fails `run sidecar:fetch` when told to, so the test never
fetches anything. The repository is named `inkwell`, so the worktree lands at its sibling `inkwell-<block>`.
"""
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest
import unittest.mock

SCRIPTS = pathlib.Path(__file__).resolve().parent
SCRIPT = SCRIPTS / "worktree.sh"
SECRET = '[env]\nOPENROUTER_API_KEY = "sk-secret"\n'
FAKE_MISE = """#!/bin/sh
printf '%s|%s\\n' "$PWD" "$*" >> "$FAKE_MISE_LOG"
[ "$*" = "run sidecar:fetch" ] && [ -n "$FAKE_MISE_FAIL" ] && exit 7
exit 0
"""
# Fake Orca CLIs (block ORC4); the one that works appends its arguments to $FAKE_ORCA_LOG.
FAKE_ORCA_OK = """#!/bin/sh
printf '%s\\n' "$*" >> "$FAKE_ORCA_LOG"
echo '{"ok":true,"result":{"runId":"run_fake1"}}'
"""
FAKE_ORCA_FAIL = """#!/bin/sh
exit 1
"""
FAKE_ORCA_GARBAGE = """#!/bin/sh
echo 'not json'
"""


# The variables that point git at a repository (`git rev-parse --local-env-vars`): an exported GIT_DIR (a git hook
# exports it) would turn these tests' prune, remove and add against the caller's real repository (block ORC2).
LOCAL_GIT_VARS = set(subprocess.run(["git", "rev-parse", "--local-env-vars"], capture_output=True, text=True,
                                    check=True).stdout.split())


def clean_env():
    return {k: v for k, v in os.environ.items() if k not in LOCAL_GIT_VARS}


def git(root, *args, check=True):
    p = subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", *args], cwd=root, check=check,
                       capture_output=True, text=True, env=clean_env())
    return p.stdout if check else p


class Worktree(unittest.TestCase):
    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="worktree-test-"))
        self.addCleanup(shutil.rmtree, self.tmp)
        self.main = self.tmp / "inkwell"
        self.main.mkdir()
        (self.main / "mise.toml").write_text("[tasks]\n")
        (self.main / ".gitignore").write_text("mise.local.toml\n")
        git(self.main, "init", "-q", "-b", "main")
        git(self.main, "add", "-A")
        git(self.main, "commit", "-q", "-m", "base")
        (self.main / "mise.local.toml").write_text(SECRET)
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        (self.bin / "mise").write_text(FAKE_MISE)
        (self.bin / "mise").chmod(0o755)
        # The real interpreter: a mise shim on PATH refuses to run under this throwaway HOME (untrusted config).
        (self.bin / "python3").symlink_to(sys.executable)
        self.log = self.tmp / "mise.log"
        self.env = {"PATH": f"{self.bin}:{os.environ['PATH']}", "HOME": str(self.tmp), "FAKE_MISE_LOG": str(self.log),
                    "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
                    # Never the real Orca: the default is a fake that exists only once a test writes it (ORC4).
                    "ORCA_CLI_COMMAND": str(self.bin / "orca-ide"), "FAKE_ORCA_LOG": str(self.tmp / "orca.log")}
        self.path = self.tmp / "inkwell-B1"

    def run_script(self, *args, cwd=None, **env):
        return subprocess.run(["bash", str(SCRIPT), *args], cwd=cwd or self.main, env={**self.env, **env},
                              capture_output=True, text=True, timeout=60)

    def calls(self):
        return self.log.read_text().splitlines() if self.log.exists() else []

    def branches(self):
        return git(self.main, "branch", "--format=%(refname:short)").split()

    def test_worktree_is_ready(self):
        p = self.run_script("B1")
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertEqual(p.stdout.splitlines()[-1], str(self.path))
        self.assertEqual(git(self.path, "branch", "--show-current").strip(), "B1")
        link = self.path / "mise.local.toml"
        self.assertTrue(link.is_symlink(), "the secrets are linked, never copied")
        self.assertEqual(link.resolve(), (self.main / "mise.local.toml").resolve())
        self.assertEqual(git(self.path, "status", "--porcelain", "--untracked-files=all"), "", "git sees nothing new")
        self.assertEqual(self.calls(), [f"{self.main}|trust --quiet {self.path}/mise.toml",
                                        f"{self.main}|trust --quiet {self.path}/mise.local.toml",
                                        f"{self.path}|run sidecar:fetch",
                                        f"{self.path}|install",
                                        f"{self.path}|run fe:install",
                                        f"{self.path}|run fe:bindings"])

    def test_from_another_worktree_lands_beside_the_main_tree(self):
        self.assertEqual(self.run_script("B1").returncode, 0)
        p = self.run_script("B2", cwd=self.path)
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertTrue((self.tmp / "inkwell-B2/mise.local.toml").is_symlink())

    def test_base_is_chosen(self):
        first = git(self.main, "rev-parse", "HEAD").strip()
        (self.main / "f").write_text("x")
        git(self.main, "add", "f")
        git(self.main, "commit", "-q", "-m", "second")
        self.assertEqual(self.run_script("B1", first).returncode, 0)
        self.assertEqual(git(self.path, "rev-parse", "HEAD").strip(), first)

    def test_existing_path_refused(self):
        self.path.mkdir()
        p = self.run_script("B1")
        self.assertEqual(p.returncode, 1)
        self.assertIn("already exists", p.stderr)
        self.assertEqual(self.branches(), ["main"])
        self.assertEqual(self.calls(), [])

    def test_existing_branch_refused(self):
        git(self.main, "branch", "B1")
        p = self.run_script("B1")
        self.assertEqual(p.returncode, 1)
        self.assertIn("branch B1 already exists", p.stderr)
        self.assertFalse(self.path.exists())

    def test_bad_arguments_refused(self):
        for args in ([], ["../x"], ["-x"], ["B1", "main", "extra"]):
            self.assertEqual(self.run_script(*args).returncode, 2, args)
        self.assertEqual(self.run_script("B1", "nosuchbase").returncode, 1)
        self.assertEqual(self.branches(), ["main"])

    def test_secrets_not_ignored_refused_and_undone(self):
        (self.main / ".gitignore").write_text("")
        git(self.main, "commit", "-q", "-am", "unignore")
        p = self.run_script("B1")
        self.assertEqual(p.returncode, 1)
        self.assertIn("not ignored", p.stderr)
        self.assertFalse(self.path.exists(), "a failed run leaves no worktree")
        self.assertEqual(self.branches(), ["main"])

    def test_failed_fetch_undone(self):
        p = self.run_script("B1", FAKE_MISE_FAIL="1")
        self.assertNotEqual(p.returncode, 0)
        self.assertFalse(self.path.exists())
        self.assertEqual(self.branches(), ["main"])
        self.assertIn("main", git(self.main, "worktree", "list"))
        self.assertEqual(len(git(self.main, "worktree", "list").splitlines()), 1)

    def test_without_secrets_still_ready(self):
        (self.main / "mise.local.toml").unlink()
        p = self.run_script("B1")
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertIn("no API keys", p.stderr)
        self.assertFalse((self.path / "mise.local.toml").exists())


    def prepare(self, *args):
        return subprocess.run(["bash", str(SCRIPTS / "worktree-prepare.sh"), *args], cwd=self.main, env=self.env,
                              capture_output=True, text=True, timeout=60)

    def test_prepare_twice_keeps_the_link(self):
        """An Orca worktree (made by Orca, prepared by orca.yaml) may be prepared again: same state, no error."""
        git(self.main, "worktree", "add", "-q", "-b", "B1", str(self.path))
        for _ in range(2):
            p = self.prepare(str(self.path), str(self.main))
            self.assertEqual(p.returncode, 0, p.stderr)
        self.assertEqual((self.path / "mise.local.toml").resolve(), (self.main / "mise.local.toml").resolve())
        self.assertEqual(git(self.path, "status", "--porcelain", "--untracked-files=all"), "")

    def test_prepare_refuses_a_foreign_secrets_file(self):
        git(self.main, "worktree", "add", "-q", "-b", "B1", str(self.path))
        (self.path / "mise.local.toml").write_text("[env]\n")
        p = self.prepare(str(self.path), str(self.main))
        self.assertEqual(p.returncode, 1)
        self.assertIn("not a link", p.stderr)
        self.assertFalse((self.path / "mise.local.toml").is_symlink(), "left alone")

    def test_prepare_bad_arguments_refused(self):
        for args in ([], [str(self.tmp / "nope"), str(self.main)], [str(self.main)]):
            self.assertEqual(self.prepare(*args).returncode, 2, args)

    # Block ORC2 (docs/plans/2026-12-21-orc2-worktree-lock.md): locked from birth, one way out.
    def locked_reason(self, path):
        out = git(self.main, "worktree", "list", "--porcelain").split("\n\n")
        entry = next(e for e in out if e.startswith(f"worktree {path}\n"))
        return next((l[len("locked"):].strip() for l in entry.splitlines() if l.startswith("locked")), None)

    def remove(self, block, **env):
        return self.run_script("--remove", block, INKWELL_ARCHIVE=str(self.tmp / "archive"), **env)

    def test_orc2_1_created_locked(self):
        """ORC2-1 a new block worktree is locked with its reason at creation, so remove --force, move and prune
        (its directory gone) leave it registered."""
        self.assertEqual(self.run_script("B1").returncode, 0)
        self.assertEqual(self.locked_reason(self.path),
                         "inkwell block B1: only `scripts/worktree.sh --remove B1` removes it (ORC2)")
        for args in (["remove", "--force", str(self.path)], ["move", str(self.path), str(self.tmp / "moved")]):
            with self.subTest(args=args):
                p = git(self.main, "worktree", *args, check=False)
                self.assertNotEqual(p.returncode, 0)
                self.assertTrue(self.path.is_dir())
        aside = self.tmp / "aside"
        self.path.rename(aside)
        git(self.main, "worktree", "prune", "--expire=now")
        self.path.parent.joinpath(aside.name).rename(self.path)
        self.assertIsNotNone(self.locked_reason(self.path), "prune keeps a locked entry")

    def test_orc2_2_failed_creation_leaves_nothing(self):
        """ORC2-2 a creation that fails after the locked add removes the locked worktree, its git entry and branch."""
        p = self.run_script("B1", FAKE_MISE_FAIL="1")
        self.assertNotEqual(p.returncode, 0)
        self.assertFalse(self.path.exists())
        self.assertEqual(len(git(self.main, "worktree", "list").splitlines()), 1)
        self.assertFalse((self.main / ".git/worktrees").exists() and any((self.main / ".git/worktrees").iterdir()))
        self.assertEqual(self.branches(), ["main"])

    def test_orc2_3_remove_archives_then_removes(self):
        """ORC2-3 --remove archives the uncommitted diff, untracked files and ignored evidence (never the regenerable
        list nor the secrets link), removes the locked worktree and its git entry, deletes a merged branch and keeps an
        unmerged one."""
        self.assertEqual(self.run_script("B1").returncode, 0)
        (self.path / "mise.toml").write_text("[tasks]\n# edited\n")
        (self.path / "notes.md").write_text("draft")
        (self.path / ".gitignore").write_text("mise.local.toml\ngates/*/*.log\nnode_modules/\n__pycache__/\n")
        (self.path / "gates/B1").mkdir(parents=True)
        (self.path / "gates/B1/run.log").write_text("evidence")
        (self.path / "frontend/node_modules/x").mkdir(parents=True)
        (self.path / "scripts/__pycache__").mkdir(parents=True)
        (self.path / "tool/node_modules/dep").mkdir(parents=True)
        (self.path / "tool/node_modules/dep/index.js").write_text("dep")
        (self.path / "frontend/node_modules/x/index.js").write_text("x")
        (self.path / "tool/main.js").write_text("main")
        p = self.remove("B1")
        self.assertEqual(p.returncode, 0, p.stderr)
        archive = next((self.tmp / "archive").glob("*/B1-worktree"), self.tmp / "archive/none")
        read = lambda rel: (archive / rel).read_text() if (archive / rel).is_file() else None
        self.assertIn("# edited", read("uncommitted.patch") or "")
        self.assertEqual(read("notes.md"), "draft")
        self.assertEqual(read("gates/B1/run.log"), "evidence")
        self.assertEqual(read("tool/main.js"), "main")
        for gone in ("frontend/node_modules", "scripts/__pycache__", "mise.local.toml", "tool/node_modules"):
            with self.subTest(path=gone):
                self.assertFalse((archive / gone).exists())
        self.assertFalse(self.path.exists())
        self.assertEqual(len(git(self.main, "worktree", "list").splitlines()), 1)
        self.assertEqual(self.branches(), ["main"], "B1 has no commit of its own: merged, so deleted")
        self.assertEqual(self.run_script("B2").returncode, 0)
        git(self.tmp / "inkwell-B2", "commit", "-q", "--allow-empty", "-m", "own")
        self.assertEqual(self.remove("B2").returncode, 0)
        self.assertIn("B2", self.branches(), "an unmerged branch is kept")

    def test_orc2_4_remove_refusals_keep_the_lock(self):
        """ORC2-4 --remove refuses an unknown block, a worktree on another branch and an archive it cannot write;
        each refusal leaves the worktree in place and locked."""
        self.assertEqual(self.run_script("B1").returncode, 0)
        git(self.main, "worktree", "add", "-q", "-b", "other", str(self.tmp / "inkwell-B3"))
        ro = self.tmp / "ro"
        ro.mkdir()
        ro.chmod(0o500)
        self.addCleanup(ro.chmod, 0o700)
        for name, p in (("unknown", self.remove("B9")), ("branch", self.remove("B3")),
                        ("archive", self.run_script("--remove", "B1", INKWELL_ARCHIVE=str(ro / "a")))):
            with self.subTest(case=name):
                self.assertNotEqual(p.returncode, 0)
        self.assertTrue(self.path.is_dir())
        self.assertIsNotNone(self.locked_reason(self.path))
        self.assertIn("B1", self.branches())
        for args in ([], ["--remove"], ["--remove", "../x"], ["--remove", "B1", "extra"]):
            with self.subTest(args=args):
                self.assertEqual(self.run_script(*args).returncode, 2)

    def test_orc2_7_remove_fails_closed(self):
        """ORC2-7 when the listing of what to archive fails (`git status` fails), --remove stops with nothing removed:
        the tree, its untracked files, its lock and its branch stay."""
        self.assertEqual(self.run_script("B1").returncode, 0)
        (self.path / "notes.md").write_text("draft")
        fake = self.tmp / "failing-status"
        fake.mkdir()
        (fake / "git").write_text(f'''#!/bin/sh
for a in "$@"; do [ "$a" = status ] && exit 128; done
exec {shutil.which("git")} "$@"
''')
        (fake / "git").chmod(0o755)
        p = self.remove("B1", PATH=f"{fake}:{self.env['PATH']}")
        self.assertNotEqual(p.returncode, 0)
        self.assertEqual((self.path / "notes.md").read_text() if (self.path / "notes.md").is_file() else None, "draft")
        self.assertIsNotNone(self.locked_reason(self.path))
        self.assertIn("B1", self.branches())
        self.assertEqual(list((self.tmp / "archive").rglob("*.list")), [], "a failed --remove left its listing")

    def test_orc2_8_tests_ignore_an_exported_git_dir(self):
        """ORC2-8 with GIT_DIR, GIT_WORK_TREE and GIT_INDEX_FILE exported towards another repository, the tests' git
        calls still act on their throwaway repository and leave the other one untouched."""
        trap = self.tmp / "trap"
        trap.mkdir()
        git(trap, "init", "-q", "-b", "main")
        git(trap, "commit", "-q", "--allow-empty", "-m", "trap")
        before = git(trap, "for-each-ref")
        exported = {"GIT_DIR": str(trap / ".git"), "GIT_WORK_TREE": str(trap), "GIT_INDEX_FILE": str(trap / ".git/index")}
        with unittest.mock.patch.dict(os.environ, exported):
            git(self.main, "worktree", "add", "-q", "--lock", "-b", "T", str(self.tmp / "inkwell-T"))
            git(self.main, "worktree", "prune", "--expire=now")
        self.assertFalse((trap / ".git/worktrees").exists(), "the trap repository got a worktree")
        self.assertEqual(git(trap, "for-each-ref"), before)
        self.assertIn("T", self.branches())

    # ---- ORC4: one orchestration Run per block ----

    def fake_orca(self, body, name="orca-ide"):
        (self.bin / name).write_text(body)
        (self.bin / name).chmod(0o755)

    def orca_calls(self):
        log = self.tmp / "orca.log"
        return log.read_text().splitlines() if log.exists() else []

    def runfile(self):
        return self.main / ".git" / "worktrees" / "inkwell-B1" / "orca-run"

    def test_orc4_1_a_run_is_created_and_recorded(self):
        """ORC4-1 with an Orca CLI on PATH, the worktree's creation calls `run-create` once with the objective
        « inkwell block <bloc> », records the run id in the worktree's git metadata folder and prints it on stderr."""
        self.fake_orca(FAKE_ORCA_OK)
        r = self.run_script("B1")
        self.assertEqual((r.returncode, r.stdout.strip()), (0, str(self.path)), r.stderr)
        self.assertEqual([c for c in self.orca_calls() if c.startswith("orchestration")],
                         ["orchestration run-create --environment local --objective inkwell block B1 --json"])
        self.assertEqual(self.runfile().read_text() if self.runfile().is_file() else None, "run_fake1\n", r.stderr)
        self.assertIn("orca run: run_fake1", r.stderr)

    def test_orc4_2_without_orca_the_worktree_is_the_same(self):
        """ORC4-2 no Orca CLI, or a failing `run-create`: the worktree is created and prepared the same (exit 0, path
        printed, mise calls made), no run file, one warning line."""
        for case, body in (("absent", None), ("failing", FAKE_ORCA_FAIL), ("garbage", FAKE_ORCA_GARBAGE)):
            with self.subTest(case=case):
                if body:
                    self.fake_orca(body)
                r = self.run_script("B1")
                self.assertEqual((r.returncode, r.stdout.strip()), (0, str(self.path)), r.stderr)
                self.assertTrue(self.path.is_dir())
                self.assertIn("run sidecar:fetch", "\n".join(self.calls()))
                self.assertFalse(self.runfile().exists())
                self.assertEqual(r.stderr.count("no Orca run for B1"), 1, r.stderr)
                self.assertNotIn("Traceback", r.stderr)
                # A CLI that answers garbage with exit 0 has still set the status.
                self.assertEqual(r.stderr.count("no Orca status for B1"), 0 if case == "garbage" else 1, r.stderr)
                git(self.main, "worktree", "remove", "--force", "--force", str(self.path))
                git(self.main, "branch", "-D", "B1")
                self.log.unlink(missing_ok=True)

    def test_orc4_2_a_foreign_orca_is_never_called(self):
        """ORC4-2 with only a foreign `orca` on PATH (/usr/bin/orca is the GNOME screen reader) and no `orca-ide`,
        that program is never run: the worktree is created and both warnings are printed."""
        self.fake_orca(FAKE_ORCA_OK, name="orca")
        del self.env["ORCA_CLI_COMMAND"]
        self.env["PATH"] = f"{self.bin}:/usr/bin:/bin"
        self.assertIsNone(shutil.which("orca-ide", path=self.env["PATH"]), "the test needs a PATH without the real CLI")
        r = self.run_script("B1")
        self.assertEqual(self.orca_calls(), [], "the foreign orca was run")
        self.assertEqual((r.returncode, r.stdout.strip()), (0, str(self.path)), r.stderr)
        self.assertEqual(r.stderr.count("no Orca run for B1"), 1, r.stderr)
        self.assertEqual(r.stderr.count("no Orca status for B1"), 1, r.stderr)

    def test_orc4_5_the_block_is_shown_in_progress(self):
        """ORC4-5 the new worktree is set « in-progress » with the comment « inkwell block <bloc> » on Orca's board."""
        self.fake_orca(FAKE_ORCA_OK)
        r = self.run_script("B1")
        self.assertEqual((r.returncode, r.stdout.strip()), (0, str(self.path)), r.stderr)
        self.assertEqual([c for c in self.orca_calls() if c.startswith("worktree")],
                         [f"worktree set --environment local --worktree path:{self.path} "
                          "--workspace-status in-progress --comment inkwell block B1"])
        self.assertNotIn("no Orca status", r.stderr)


if __name__ == "__main__":
    unittest.main()
