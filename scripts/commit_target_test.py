#!/usr/bin/env python3
"""A commit made in a worktree is judged in that worktree (block CA1c, 2026-12-11).

.claude/hooks/pre-commit-simplify.sh reads the target repository of the commit (`git -C <dir>`, a leading
`cd <dir> &&`) and checks the staged diff and the marker of THAT repository; a worktree has its own git dir. When the
target cannot be read confidently the hook allows, and .githooks/pre-commit, which judges its own staged diff and
its own $GIT_DIR, is authoritative. End to end, a block is committed on its branch in its worktree, then merged
`--ff-only` from the main checkout: no port, no patch.
"""
import json
import os
import pathlib
import shutil
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent
CLAUDE_HOOK = ROOT / ".claude/hooks/pre-commit-simplify.sh"
GIT_HOOK = ROOT / ".githooks/pre-commit"
GIT_ENV = {"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com", "GIT_COMMITTER_NAME": "t",
           "GIT_COMMITTER_EMAIL": "t@example.com", "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_SYSTEM": os.devnull}


def git(cwd, *args, check=True, env=None):
    return subprocess.run(["git", *args], cwd=cwd, check=check, capture_output=True, text=True,
                          env={**os.environ, **GIT_ENV, **(env or {})})


def staged_hash(repo):
    diff = git(repo, "diff", "--cached").stdout
    import hashlib
    return hashlib.sha1(diff.encode()).hexdigest()


class CommitTarget(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="commit-target-")
        self.addCleanup(tmp.cleanup)
        self.base = pathlib.Path(tmp.name).resolve()
        self.main = self.base / "main"
        self.main.mkdir()
        git(self.main, "init", "-q", "-b", "main")
        (self.main / "a.txt").write_text("a\n")
        git(self.main, "add", "a.txt")
        git(self.main, "commit", "-q", "-m", "init", "--no-verify")
        self.wt = self.base / "wt"
        git(self.main, "worktree", "add", "-q", "-b", "block", str(self.wt))
        (self.wt / "b.txt").write_text("b\n")
        git(self.wt, "add", "b.txt")

    def hook(self, command, cwd=None):
        """The decision of the Claude hook: True when it denies the commit."""
        payload = {"tool_name": "Bash", "cwd": str(cwd or self.main), "tool_input": {"command": command}}
        p = subprocess.run(["bash", str(CLAUDE_HOOK)], input=json.dumps(payload), capture_output=True, text=True,
                           timeout=60, cwd=self.base)
        self.assertEqual(p.returncode, 0, p.stderr)
        if not p.stdout.strip():
            return False
        return json.loads(p.stdout)["hookSpecificOutput"]["permissionDecision"] == "deny"

    def marker(self, repo, value=None):
        git_dir = pathlib.Path(git(repo, "rev-parse", "--absolute-git-dir").stdout.strip())
        (git_dir / "claude-simplify-ok").write_text(value or staged_hash(repo))

    def test_git_dash_C_worktree_with_its_marker_allowed(self):
        self.marker(self.wt)
        self.assertFalse(self.hook(f"git -C {self.wt} commit -m x"))

    def test_git_dash_C_worktree_without_marker_denied(self):
        self.assertTrue(self.hook(f"git -C {self.wt} commit -m x"))

    def test_main_marker_does_not_cover_the_worktree(self):
        (self.main / "c.txt").write_text("c\n")
        git(self.main, "add", "c.txt")
        self.marker(self.main)
        self.assertTrue(self.hook(f"git -C {self.wt} commit -m x"))

    def test_stale_marker_of_the_worktree_denied(self):
        self.marker(self.wt, "0" * 40)
        self.assertTrue(self.hook(f"git -C {self.wt} commit -m x"))

    def test_relative_and_quoted_dash_C(self):
        self.marker(self.wt)
        self.assertFalse(self.hook("git -C ../wt commit -m x"))
        self.assertFalse(self.hook('git -C "../wt" commit -m x'))
        self.assertFalse(self.hook("git -C '../wt' commit -m x"))

    def test_cd_then_commit_follows_the_worktree(self):
        self.assertTrue(self.hook(f"cd {self.wt} && git commit -m x"))
        self.marker(self.wt)
        self.assertFalse(self.hook(f"cd {self.wt} && git commit -m x"))
        self.assertFalse(self.hook('cd "../wt" && git commit -m x'))

    def test_cd_then_dash_C_relative_to_the_cd(self):
        self.marker(self.wt)
        self.assertFalse(self.hook("cd .. && git -C wt commit -m x"))

    def test_payload_cwd_a_worktree_still_judged_there(self):
        self.assertTrue(self.hook("git commit -m x", cwd=self.wt))
        self.marker(self.wt)
        self.assertFalse(self.hook("git commit -m x", cwd=self.wt))

    def test_plain_commit_in_main_still_needs_its_marker(self):
        (self.main / "c.txt").write_text("c\n")
        git(self.main, "add", "c.txt")
        self.assertTrue(self.hook("git commit -m x"))
        self.marker(self.main)
        self.assertFalse(self.hook("git commit -m x"))

    def test_unparsable_target_allowed(self):
        for command in ("git -C $WT commit -m x", f"cd {self.wt}; git commit -m x", "git -C a -C b commit -m x",
                        f"cd {self.base}/nope && git commit -m x", f"git --git-dir={self.wt}/.git commit -m x",
                        f"git -C $(echo {self.wt}) commit -m x", f"cd {self.wt} && cd .. && git commit -m x"):
            with self.subTest(command=command):
                self.assertFalse(self.hook(command))

    def test_no_verify_and_non_commit_pass(self):
        """GI1-2: `--no-verify` is no bypass of this hook any more; a command that commits nothing passes."""
        self.assertTrue(self.hook(f"git -C {self.wt} commit --no-verify -m x"))
        self.assertFalse(self.hook(f"git -C {self.wt} status"))

    def test_git_hook_blocks_without_marker_and_passes_with_it(self):
        repo = self.stub_repo()
        (repo / "x.txt").write_text("x\n")
        git(repo, "add", "x.txt")
        p = git(repo, "commit", "-m", "x", check=False, env=self.stub_env())
        self.assertNotEqual(p.returncode, 0)
        self.assertIn("/simplify review is not recorded", p.stderr)
        self.marker(repo)
        self.assertEqual(git(repo, "commit", "-m", "x", check=False, env=self.stub_env()).returncode, 0)

    def test_git_hook_reads_the_worktrees_own_marker(self):
        repo = self.stub_repo()
        wt = self.base / "stub-wt"
        git(repo, "worktree", "add", "-q", "-b", "blk", str(wt))
        (wt / "y.txt").write_text("y\n")
        git(wt, "add", "y.txt")
        self.marker(repo, "0" * 40)  # main's marker is irrelevant to the worktree
        p = git(wt, "commit", "-m", "y", check=False, env=self.stub_env())
        self.assertNotEqual(p.returncode, 0)
        self.marker(wt)
        self.assertEqual(git(wt, "commit", "-m", "y", check=False, env=self.stub_env()).returncode, 0)

    def test_end_to_end_commit_in_worktree_then_ff_merge(self):
        repo = self.stub_repo()
        wt = self.base / "e2e-wt"
        git(repo, "worktree", "add", "-q", "-b", "blk", str(wt))
        (wt / "z.txt").write_text("z\n")
        git(wt, "add", "z.txt")
        command = f"git -C {wt} commit -m z"
        self.assertTrue(self.hook(command, cwd=repo))
        self.marker(wt)
        self.assertFalse(self.hook(command, cwd=repo))
        self.assertEqual(git(wt, "commit", "-m", "z", env=self.stub_env()).returncode, 0)
        git(wt, "rebase", "main")
        git(repo, "merge", "--ff-only", "blk")
        self.assertEqual((repo / "z.txt").read_text(), "z\n")

    def stub_env(self):
        stubs = self.base / "bin"
        if not stubs.exists():
            stubs.mkdir()
            (stubs / "gitleaks").write_text("#!/bin/sh\nexit 0\n")
            (stubs / "gitleaks").chmod(0o755)
        return {"PATH": f"{stubs}{os.pathsep}{os.environ['PATH']}"}

    def stub_repo(self):
        """A repository carrying the real .githooks/pre-commit with every gate before the attestation stubbed out."""
        repo = self.base / "stub"
        repo.mkdir()
        git(repo, "init", "-q", "-b", "main")
        (repo / "scripts").mkdir()
        for name in ("clean-artifacts.sh", "sec-scan.sh", "fe-staged.sh", "lint.sh"):
            (repo / "scripts" / name).write_text("#!/bin/sh\nexit 0\n")
            (repo / "scripts" / name).chmod(0o755)
        (repo / "scripts" / "gate.py").write_text("raise SystemExit(0)\n")  # rule G-5's --check-freeze (block FR1)
        (repo / ".githooks").mkdir()
        shutil.copy(GIT_HOOK, repo / ".githooks/pre-commit")
        git(repo, "config", "core.hooksPath", ".githooks")
        git(repo, "add", ".")
        git(repo, "commit", "-q", "-m", "init", "--no-verify")
        return repo


if __name__ == "__main__":
    unittest.main()
