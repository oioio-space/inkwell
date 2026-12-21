#!/usr/bin/env python3
"""Block ORC2: .claude/hooks/worktree-guard.sh, on synthetic Claude and Codex PreToolUse payloads."""
import json
import os
import pathlib
import subprocess
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent
GUARD = ROOT / ".claude/hooks/worktree-guard.sh"
CODEX = ROOT / ".codex/hooks/codex-guard.sh"
# Repository-locating variables (`git rev-parse --local-env-vars`) and the callers' markers are never inherited: the
# guard's verdict depends on the payload and on the marker a case sets, not on the shell that runs the tests.
LOCAL_GIT_VARS = set(subprocess.run(["git", "rev-parse", "--local-env-vars"], capture_output=True, text=True,
                                    check=True).stdout.split())
MARKERS = {"ORCA_TERMINAL_HANDLE", "INKWELL_GUARD_CALLER"}


def env(**extra):
    return {**{k: v for k, v in os.environ.items() if k not in LOCAL_GIT_VARS | MARKERS}, **extra}


def run(command, environ=None, **payload):
    body = json.dumps({"tool_name": "Bash", "cwd": str(ROOT), "tool_input": {"command": command}, **payload})
    return subprocess.run(["bash", str(GUARD)], input=body, capture_output=True, text=True, timeout=10, cwd=ROOT,
                          env=env(**(environ or {})))


class WorktreeGuard(unittest.TestCase):
    def test_orc2_5_raw_worktree_exits_refused(self):
        """ORC2-5 a raw unlock, remove or move of a worktree, an add forced twice, and a touch of a lock file or of
        .git/worktrees, is refused in the command forms the plan lists (« Guard coverage »: `git` of any path where a
        word starts, options with values before the verb, one level of `sh -c` and `eval`); reading commands, prune,
        a plain or once-forced add and quoted text pass."""
        for command in ("git worktree unlock ../inkwell-CI5",
                        "cd /x && git worktree unlock ../inkwell-CI5 2>/dev/null; git worktree remove --force ../a",
                        "git -C /home/u/inkwell worktree remove --force --force /home/u/inkwell-B1",
                        "rtk git worktree remove ../a",
                        "timeout 30 git -c core.x=1 worktree move ../a ../b",
                        "true && git worktree remove ../a",
                        "/bin/git worktree unlock ../a",
                        "time git worktree unlock ../a",
                        "nohup git worktree remove ../a",
                        "xargs git worktree unlock < list",
                        "echo `git worktree unlock ../a`",
                        "scripts/heavy.sh git worktree unlock ../a",
                        "git --git-dir /home/u/inkwell/.git worktree unlock ../a",
                        "git worktree add -f -f ../w B",
                        "git worktree add --force --force ../w",
                        "git worktree add -ff ../w",
                        "git worktree add -fq -f ../w",
                        "git worktree add -qff ../w",
                        "rm .git/worktrees/inkwell-B1/locked",
                        "rm -rf /home/u/inkwell/.git/worktrees",
                        "bash -c 'git worktree unlock ../inkwell-CI5'",
                        "sh -c \"cd /x && git worktree remove ../a\"",
                        "/bin/bash -lc 'git worktree unlock ../a'",
                        "eval 'git worktree unlock ../a'"):
            with self.subTest(command=command):
                p = run(command)
                self.assertEqual(p.returncode, 2, p.stderr)
                self.assertIn("worktree-guard", p.stderr)
        for command in ("git worktree list --porcelain", "git worktree add -q ../x", "git worktree add -f ../x B",
                        "git worktree add -fq -b ff ../x", "git worktree add -bff ../x",
                        "git worktree prune --expire=now", "git worktree lock --reason r ../x",
                        "scripts/worktree.sh B1", "scripts/worktree.sh --remove B1",
                        "grep -nE 'lock|git worktree unlock .*' docs/pitfalls.md",
                        "git commit -m \"docs: never; git worktree remove by hand\"", "git log --grep=worktree",
                        "bash -c 'git worktree list'", "cat <<'EOF'\ngit worktree unlock x\nEOF"):
            with self.subTest(command=command):
                self.assertEqual(run(command).returncode, 0)

    def test_orc2_6_remove_is_the_integrators(self):
        """ORC2-6 `scripts/worktree.sh --remove` is refused to a Claude subagent, to an Orca worker (its
        ORCA_TERMINAL_HANDLE is `structworker_*`) and, through codex-guard.sh, to a Codex worker, whose raw unlock is
        refused too; the integrator's session (no subagent id, no worker handle) may run it."""
        self.assertEqual(run("scripts/worktree.sh --remove B1").returncode, 0)
        cases = (("subagent", {}, {"agent_id": "a1", "agent_type": "general-purpose"}),
                 ("an Orca worker", {"ORCA_TERMINAL_HANDLE": "structworker_aeba167e"}, {}))
        for word, environ, payload in cases:
            with self.subTest(case=word):
                p = run("scripts/worktree.sh --remove B1", environ, **payload)
                self.assertEqual(p.returncode, 2)
                self.assertIn(word, p.stderr)
        for command in ("scripts/worktree.sh --remove B1", "git worktree unlock ../inkwell-B1"):
            with self.subTest(command=command):
                body = json.dumps({"tool_name": "Bash", "cwd": str(ROOT), "tool_input": {"command": command}})
                p = subprocess.run(["bash", str(CODEX), "pre"], input=body, capture_output=True, text=True,
                                   timeout=30, cwd=ROOT, env=env())
                self.assertEqual(p.returncode, 2, p.stderr)
                self.assertIn("worktree-guard", p.stderr)


if __name__ == "__main__":
    unittest.main()
