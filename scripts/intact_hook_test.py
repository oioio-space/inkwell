#!/usr/bin/env python3
""".claude/hooks/gate-intact.sh reports a committed gate that no longer equals HEAD (block GI1, rule GI1-1).

Each case runs the real hook on a throwaway repository holding one committed gate, gates/OLD.toml.
"""
import json
import os
import pathlib
import subprocess
import tempfile
import unittest

HOOK = pathlib.Path(__file__).resolve().parent.parent / ".claude/hooks/gate-intact.sh"


class GateIntact(unittest.TestCase):
    def setUp(self):
        self.env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
        self.env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_SYSTEM=os.devnull)
        self.fresh()

    def fresh(self):
        tmp = tempfile.TemporaryDirectory(prefix="intact-hook-")
        self.addCleanup(tmp.cleanup)
        self.root = pathlib.Path(tmp.name)
        (self.root / "gates").mkdir()
        (self.root / "gates/OLD.toml").write_text("max_minutes = 1\n")
        self.git("init", "-q", "-b", "main")
        self.git("add", "-A")
        self.git("-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "base")

    def git(self, *args):
        subprocess.run(["git", *args], cwd=self.root, env=self.env, check=True, capture_output=True)

    def hook(self):
        return subprocess.run(["bash", str(HOOK)], input=json.dumps({"cwd": str(self.root)}), env=self.env,
                              capture_output=True, text=True)

    def test_an_added_gate_is_silent(self):
        """GI1-1 a new staged gate, alone or beside an untouched committed one, is no changed gate."""
        for name in ("NEW", "SECOND"):
            (self.root / f"gates/{name}.toml").write_text("max_minutes = 2\n")
            self.git("add", f"gates/{name}.toml")
            out = self.hook()
            self.assertEqual((out.returncode, out.stderr), (0, ""), name)

    def test_a_changed_removed_or_renamed_committed_gate_is_reported(self):
        """GI1-1 an edit, a removal or a rename of a committed gate is reported under its committed path."""
        changes = {
            "edit": lambda: (self.root / "gates/OLD.toml").write_text("max_minutes = 9\n"),
            "git rm": lambda: self.git("rm", "-q", "gates/OLD.toml"),
            "git mv": lambda: self.git("mv", "gates/OLD.toml", "gates/MOVED.toml"),
        }
        for label, change in changes.items():
            with self.subTest(change=label):
                self.fresh()
                change()
                out = self.hook()
                self.assertEqual(out.returncode, 2, out.stderr)
                self.assertIn("gates/OLD.toml", out.stderr)
                self.assertNotIn("MOVED", out.stderr)


if __name__ == "__main__":
    unittest.main()
