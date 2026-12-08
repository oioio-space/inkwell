"""Routing guard tests use synthetic Claude PreToolUse payloads."""
import json
import pathlib
import subprocess
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent
GUARD = ROOT / ".claude/hooks/route-guard.sh"


def run(tool, tool_input):
    payload = {"tool_name": tool, "cwd": str(ROOT), "tool_input": tool_input}
    return subprocess.run(["bash", str(GUARD)], input=json.dumps(payload), capture_output=True, text=True,
                          timeout=10, cwd=ROOT)


class RouteGuard(unittest.TestCase):
    def test_agent_without_model_denied(self):
        result = run("Agent", {"subagent_type": "general-purpose"})
        self.assertEqual(result.returncode, 2)
        self.assertIn("route-guard", result.stderr)

    def test_fork_without_model_allowed(self):
        self.assertEqual(run("Agent", {"subagent_type": "fork"}).returncode, 0)

    def test_project_agent_with_front_matter_model_allowed(self):
        self.assertEqual(run("Agent", {"subagent_type": "go-dev"}).returncode, 0)

    def test_agent_with_explicit_model_allowed(self):
        self.assertEqual(run("Agent", {"subagent_type": "general-purpose", "model": "haiku"}).returncode, 0)

    def test_orca_opencode_worker_needs_model_only(self):
        # Orca refuses every --effort level for opencode models; the model alone sets the cost.
        ok = "orca orchestration worker-start --agent opencode --model openrouter/deepseek/deepseek-v4-pro --spec x"
        self.assertEqual(run("Bash", {"command": ok}).returncode, 0)
        for command in ("orca orchestration worker-start --agent opencode",
                        "orca orchestration worker-start --agent opencodex --model m",
                        "orca orchestration worker-start --agent codex --model gpt-6-luna"):
            with self.subTest(command=command):
                self.assertEqual(run("Bash", {"command": command}).returncode, 2)

    def test_orca_worker_start_requires_both_flags(self):
        for command in ("orca orchestration worker-start --agent codex",
                        "orca orchestration worker-start --agent codex --model sonnet",
                        "orca orchestration worker-start --agent codex --effort low"):
            with self.subTest(command=command):
                result = run("Bash", {"command": command})
                self.assertEqual(result.returncode, 2)
                self.assertIn("--model and --effort", result.stderr)

    def test_orca_agent_launch_with_both_flags_allowed(self):
        self.assertEqual(run("Bash", {"command": "orca agent launch --model sonnet --effort medium"}).returncode, 0)

    def test_orca_worktree_create_with_agent_requires_both_flags(self):
        result = run("Bash", {"command": "orca worktree create --name ORC1 --agent codex"})
        self.assertEqual(result.returncode, 2)
        self.assertIn("--model and --effort", result.stderr)

    def test_orca_worktree_create_with_agent_and_both_flags_allowed(self):
        command = "orca worktree create --name ORC1 --agent codex --model sonnet --effort medium"
        self.assertEqual(run("Bash", {"command": command}).returncode, 0)

    def test_worktree_create_without_agent_passes(self):
        self.assertEqual(run("Bash", {"command": "orca worktree create --name ORC1"}).returncode, 0)

    def test_flags_of_another_command_do_not_count(self):
        command = "orca orchestration worker-start --agent codex; other --model x --effort low"
        self.assertEqual(run("Bash", {"command": command}).returncode, 2)

    def test_quoted_worker_start_mention_inside_echo_passes(self):
        self.assertEqual(run("Bash", {"command": "echo 'orca orchestration worker-start'"}).returncode, 0)

    def test_here_document_worker_start_mention_passes(self):
        command = "cat <<EOF\norca orchestration worker-start\nEOF"
        self.assertEqual(run("Bash", {"command": command}).returncode, 0)


if __name__ == "__main__":
    unittest.main()
