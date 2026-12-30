#!/usr/bin/env python3
"""The agents' git hooks (block GI1, rules GI1-2 and GI1-2b).

.claude/hooks/git-guard.sh refuses, on the command's words, a commit or push that skips git's hooks or rewrites a
remote ref, and a write of core.hooksPath; .githooks/pre-push refuses the rewrite or deletion of main. The commands
below are data: this file builds them so that no hook reading this file's text takes one for a command.
"""
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent
GUARD = ROOT / ".claude/hooks/git-guard.sh"
CODEX = ROOT / ".codex/hooks/codex-guard.sh"
PRE_PUSH = ROOT / ".githooks/pre-push"
ZERO = "0" * 40

COMMIT_BYPASSES = [
    "git commit --no-verify -m x", 'git commit "--no-verify" -m x', "git commit --no-veri -m x",
    "git commit -n -m x", "git commit -nm x", "git commit -anm x",
    "git -c core.hooksPath=/dev/null commit -m x", "git -c CORE.HOOKSPATH=/dev/null commit -m x",
    "git --config-env=core.hooksPath=NOHOOKS commit -m x", "git --config-env core.hooksPath=NOHOOKS commit -m x",
    "git config core.hooksPath /dev/null", "git config --global core.hooksPath x", "git config --unset core.hooksPath",
    "git config --add core.hooksPath x", "git config --replace-all core.hooksPath x", "git config set core.hooksPath x",
    "bash -c 'git commit --no-verify'", "eval 'git commit -n -m x'", "cd /w && git -C /w commit --no-verify -m x",
    "git add -A; git commit --no-verify -m x", "git commit -m x 2>&1 --no-verify",
    "git commit -m \"$(cat <<'EOF'\nsay \"why\nEOF\n)\" --no-verify",
    "git commit $'--no-verify' -m x", 'git commit $"--no-verify" -m x', "git commit -m $'it\\'s' --no-verify",
    "bash -euo pipefail -c 'git commit -n -m x'",
]
FORCED_PUSHES = [
    "git push --force", 'git push "--force"', "git push -f", "git push -uf o main", "git push --force-w o main",
    "git push --force-with-lease=x o main", "git push --force-i o main", "git push --mirr o", "git push --no-veri",
    'git push origin "+main"', 'git push origin "+$sha:refs/heads/main"', "scripts/qpush.sh -f",
    "x=$(git push -f)", "git push 2>&1 --force", "git push -o ci.skip -- o +main", "sh -c \"git push -f\"",
    "timeout 60 git push --mirror o", "a=1\ngit push --force",
    "git push $'-f'", 'git push $"-f"', "git push o $'+main'", "bash -o pipefail -c 'git push -f'",
    "bash -euo pipefail -c 'git push -f'", "bash -oeu pipefail -c 'git push -f'",
    "bash -O extglob -c 'git push -f'", "bash +O extglob -c 'git push -f'",
    'x="$(git push -f 2>&1)"', 'echo "$(git push -f)"', 'echo "`git push -f`"',
]
ORDINARY = [
    'git commit -m "--no-verify"', "git commit -m n", 'git commit -am "--force"', "git commit -uno -m x",
    "git commit --message=--no-verify", "git commit -F -n.txt", "git push -n o main", "git push --follow-tags o main",
    'echo "git push --force"', "cat <<'EOF'\ngit push --force\ngit commit --no-verify\nEOF",
    "git push o b; rm -f x", "git config --get core.hooksPath", "git config core.hooksPath",
    "git config core.hooksPath 2>/dev/null", "git commit -m x -- a.txt", "git commit -m x -- -n",
    "git push origin -- main", "git push -o -f o main", "git log -n 3 --grep=push", "git status # git push -f",
    "git commit -m \"$(cat <<'EOF'\ngit push --force is refused\nEOF\n)\"", "scripts/qpush.sh origin main",
]


def run(script, command, *args, cwd=ROOT):
    payload = {"tool_name": "Bash", "cwd": str(cwd), "tool_input": {"command": command}}
    return subprocess.run(["bash", str(script), *args], input=json.dumps(payload), capture_output=True, text=True,
                          cwd=cwd)


class GitGuard(unittest.TestCase):
    def refused(self, commands):
        for command in commands:
            with self.subTest(command=command):
                p = run(GUARD, command)
                self.assertEqual(p.returncode, 2, p.stderr)
                self.assertIn("git-guard", p.stderr)

    def test_commit_bypasses_are_refused(self):
        """GI1-2 --no-verify, its prefixes and -n; every write of core.hooksPath."""
        self.refused(COMMIT_BYPASSES)

    def test_forced_pushes_are_refused(self):
        """GI1-2 every forced form of git push and qpush.sh, quoted or not."""
        self.refused(FORCED_PUSHES)

    def test_ordinary_commands_and_quoted_text_pass(self):
        """GI1-2 option values, quoted text, here-document bodies and other segments are not judged."""
        for command in ORDINARY:
            with self.subTest(command=command):
                p = run(GUARD, command)
                self.assertEqual((p.returncode, p.stderr), (0, ""))

    def test_claude_and_codex_run_the_guard(self):
        """GI1-2 registered for Claude's Bash calls and run by the Codex adapter."""
        settings = json.loads((ROOT / ".claude/settings.json").read_text())
        commands = [h["command"] for group in settings["hooks"]["PreToolUse"] if group["matcher"] == "Bash"
                    for h in group["hooks"]]
        self.assertIn("$CLAUDE_PROJECT_DIR/.claude/hooks/git-guard.sh", commands)
        self.assertTrue(os.access(GUARD, os.X_OK), "the hook is run by its path")
        p = run(CODEX, "git push -f", "pre")
        self.assertEqual(p.returncode, 2, p.stderr)
        self.assertIn("git-guard", p.stderr)


class PrePushForce(unittest.TestCase):
    """The real pre-push hook on a fixture repository: a stub plan that accepts every push, no mise on PATH, so a push
    that passes the checks stops at « mise not found »."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="git-guard-push-")
        self.addCleanup(tmp.cleanup)
        self.root = pathlib.Path(tmp.name) / "repo"
        (self.root / "scripts").mkdir(parents=True)
        (self.root / "scripts/prepush_plan.py").write_text("print('ci:publish stub')\n")
        self.bin = pathlib.Path(tmp.name) / "bin"
        self.bin.mkdir()
        for tool in ("git", "awk", "cat"):
            os.symlink(shutil.which(tool), self.bin / tool)
        os.symlink(sys.executable, self.bin / "python3")
        self.env = {"PATH": str(self.bin), "HOME": str(self.root), "GIT_CONFIG_GLOBAL": os.devnull,
                    "GIT_CONFIG_SYSTEM": os.devnull}
        self.git("init", "-q", "-b", "main")
        self.base = self.commit("base")
        self.tip = self.commit("tip")
        self.git("checkout", "-q", "-b", "other", self.base)
        self.side = self.commit("side")

    def git(self, *args):
        return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", *args], cwd=self.root,
                              env=self.env, check=True, capture_output=True, text=True).stdout.strip()

    def commit(self, message):
        self.git("commit", "-q", "--allow-empty", "-m", message)
        return self.git("rev-parse", "HEAD")

    def push(self, *lines):
        out = subprocess.run(["/bin/bash", str(PRE_PUSH), "o", "url"], input="".join(l + "\n" for l in lines),
                             cwd=self.root, env=self.env, capture_output=True, text=True)
        return out.returncode, out.stdout + out.stderr

    def test_main_is_never_rewritten_or_deleted(self):
        """GI1-2b deletion and non-fast-forward of main are refused; fast-forward, creation and candidate deletions are
        not."""
        delete_main = f"(delete) {ZERO} refs/heads/main {self.tip}"
        delete_candidate = f"(delete) {ZERO} refs/heads/candidate/a {self.tip}"
        refused = {
            "deletion alone": [delete_main],
            "deletion beside a candidate's": [delete_candidate, delete_main],
            "non-fast-forward": [f"refs/heads/other {self.side} refs/heads/main {self.tip}"],
            "unknown remote sha": [f"refs/heads/main {self.tip} refs/heads/main {'1' * 40}"],
        }
        for label, lines in refused.items():
            with self.subTest(case=label):
                code, out = self.push(*lines)
                self.assertEqual(code, 1, out)
                self.assertIn("Push blocked", out)
                self.assertNotIn("mise not found", out)
        passing = {
            "fast-forward": f"refs/heads/main {self.tip} refs/heads/main {self.base}",
            "creation": f"refs/heads/main {self.tip} refs/heads/main {ZERO}",
            "rewritten candidate": f"refs/heads/other {self.side} refs/heads/candidate/b {self.tip}",
        }
        for label, line in passing.items():
            with self.subTest(case=label):
                code, out = self.push(line)
                self.assertEqual(code, 0, out)
                self.assertIn("mise not found", out)
        code, out = self.push(delete_candidate)
        self.assertEqual(code, 0, out)
        self.assertIn("nothing to check", out)


if __name__ == "__main__":
    unittest.main()
