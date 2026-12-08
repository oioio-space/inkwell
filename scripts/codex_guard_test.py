#!/usr/bin/env python3
""".codex/hooks/codex-guard.sh holds Codex workers to the project's hooks (block ORC1).

Each case feeds a payload of Codex's shape (tool_name « Bash » with tool_input.command, or « apply_patch » with the
patch as tool_input.command) to the adapter run in this checkout, and checks the decision of the Claude guard script
it reaches: exit 2 refuses, exit 0 lets the call through, a JSON « deny » on stdout refuses a commit.
"""
import json
import pathlib
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent
GUARD = ROOT / ".codex/hooks/codex-guard.sh"
FROZEN = next(p for p in sorted((ROOT / "gates").glob("*.toml"))
              if subprocess.run(["git", "cat-file", "-e", f"HEAD:gates/{p.name}"], cwd=ROOT).returncode == 0)


def bash(command):
    return {"tool_name": "Bash", "cwd": str(ROOT), "tool_input": {"command": command}}


def patch(*lines):
    body = "\n".join(["*** Begin Patch", *lines, "*** End Patch"])
    return {"tool_name": "apply_patch", "cwd": str(ROOT), "tool_input": {"command": body}}


def run(phase, payload):
    return subprocess.run(["bash", str(GUARD), phase], input=json.dumps(payload), capture_output=True, text=True,
                          timeout=150, cwd=ROOT)


class CodexGuard(unittest.TestCase):
    def test_uncapped_test_run_refused(self):
        p = run("pre", bash("go test ./internal/app/"))
        self.assertEqual(p.returncode, 2)
        self.assertIn("heavy-guard", p.stderr)

    def test_capped_test_run_allowed(self):
        self.assertEqual(run("pre", bash("./scripts/heavy.sh go test ./internal/app/")).returncode, 0)

    def test_shell_write_to_frozen_gate_refused(self):
        p = run("pre", bash(f"sed -i s/a/b/ gates/{FROZEN.name}"))
        self.assertEqual(p.returncode, 2)
        self.assertIn("gate-freeze", p.stderr)

    def test_patch_of_frozen_gate_refused(self):
        p = run("pre", patch(f"*** Update File: gates/{FROZEN.name}", "@@", "-a", "+b"))
        self.assertEqual(p.returncode, 2)
        self.assertIn("gate-freeze", p.stderr)

    def test_patch_of_ordinary_file_allowed(self):
        self.assertEqual(run("pre", patch("*** Update File: docs/glossary.md", "@@", "-a", "+b")).returncode, 0)

    def test_commit_without_attestation_denied(self):
        verb = "com" + "mit"  # kept out of this file's literal text, which Claude's own hook would read as a commit
        # A repository of its own, with a staged change and no attestation: in this checkout the integrator's own
        # valid attestation for its staged diff would let the commit through and turn the test red.
        repo = self.temp_repo()
        (repo / "a.txt").write_text("a\n")
        subprocess.run(["git", "add", "a.txt"], cwd=repo, check=True)
        payload = bash(f"git {verb} -m x")
        payload["cwd"] = str(repo)
        p = run("pre", payload)
        self.assertEqual(p.returncode, 0)
        self.assertEqual(json.loads(p.stdout)["hookSpecificOutput"]["permissionDecision"], "deny")

    def temp_repo(self):
        """A throwaway git repository in the system temp dir (scripts/scratch_guard_test.py's rule)."""
        tmp = tempfile.TemporaryDirectory(prefix="codex-guard-")
        self.addCleanup(tmp.cleanup)
        repo = pathlib.Path(tmp.name)
        subprocess.run(["git", "init", "-q"], cwd=repo, check=True)
        return repo

    def test_badly_formatted_go_reported_after_patch(self):
        repo = self.temp_repo()
        (repo / "x.go").write_text("package x\nfunc  F( ) {}\n")
        call = patch("*** Add File: x.go")
        call["cwd"] = str(repo)
        p = run("post", call)
        self.assertEqual(p.returncode, 2)
        self.assertIn("not gofmt-clean", p.stderr)

    def test_gate_rewritten_by_any_path_reported_after_the_call(self):
        """The outcome is checked, not the command: a committed gate changed by python3 -c is reported."""
        repo = self.temp_repo()
        (repo / "gates").mkdir()
        (repo / "gates/X1.toml").write_text("a\n")
        g = ["git", "-c", "user.name=t", "-c", "user.email=t@t"]
        subprocess.run([*g, "add", "-A"], cwd=repo, check=True)
        subprocess.run([*g, "commit", "-qm", "gate"], cwd=repo, check=True)
        call = {"tool_name": "Bash", "cwd": str(repo), "tool_input": {"command": "python3 -c 'rewrite the gate'"}}
        self.assertEqual(run("post", call).returncode, 0, "an intact gate passes")
        (repo / "gates/X1.toml").write_text("b\n")
        p = run("post", call)
        self.assertEqual(p.returncode, 2)
        self.assertIn("gates/X1.toml", p.stderr)
        (repo / "gates/X2.toml").write_text("new\n")
        (repo / "gates/X1.toml").write_text("a\n")
        self.assertEqual(run("post", call).returncode, 0, "a gate not yet committed is not frozen")

    def test_other_tools_pass(self):
        self.assertEqual(run("pre", {"tool_name": "web_search", "cwd": str(ROOT), "tool_input": {}}).returncode, 0)


if __name__ == "__main__":
    unittest.main()
