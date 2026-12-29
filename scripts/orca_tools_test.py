#!/usr/bin/env python3
"""scripts/orca/run.sh (block ORC4) against a fake `orca-ide` that records its calls. The test never reaches a real Orca:
the fake is first on PATH and ORCA_CLI_COMMAND is unset.
"""
import os
import pathlib
import re
import shutil
import subprocess
import tempfile
import unittest

SCRIPTS = pathlib.Path(__file__).resolve().parent
RUN = SCRIPTS / "orca" / "run.sh"
LOCAL_GIT_VARS = set(subprocess.run(["git", "rev-parse", "--local-env-vars"], capture_output=True, text=True,
                                    check=True).stdout.split())

FAKE_ORCA = """#!/usr/bin/env bash
printf '%s\\n' "$*" >> "$FAKE_ORCA_LOG"
"""


class Tools(unittest.TestCase):
    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="orca-tools-test-"))
        self.addCleanup(shutil.rmtree, self.tmp)
        self.main = self.tmp / "inkwell"
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        (self.bin / "orca-ide").write_text(FAKE_ORCA)
        (self.bin / "orca-ide").chmod(0o755)
        self.log = self.tmp / "orca.log"
        self.env = {k: v for k, v in os.environ.items() if k not in LOCAL_GIT_VARS and k != "ORCA_CLI_COMMAND"}
        self.env.update(PATH=f"{self.bin}:{os.environ['PATH']}", FAKE_ORCA_LOG=str(self.log),
                        GIT_CONFIG_GLOBAL="/dev/null", GIT_CONFIG_NOSYSTEM="1")

    def calls(self):
        return self.log.read_text().splitlines() if self.log.exists() else []

    def git(self, *args):
        subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "-C", str(self.main), *args], check=True,
                       env=self.env)

    def run_script(self, *args, cwd=None):
        return subprocess.run(["bash", str(RUN), *args], cwd=cwd or self.main, env=self.env, capture_output=True, text=True)

    def add_worktree(self, block):
        self.git("worktree", "add", "-q", "-b", block, str(self.tmp / f"inkwell-{block}"))

    def repo_with_recorded_run(self):
        """The main tree, and the worktree of block B1 with the Run run_abc recorded as scripts/worktree.sh does."""
        self.main.mkdir()
        self.git("init", "-q", "-b", "main")
        self.git("commit", "-q", "--allow-empty", "-m", "base")
        self.add_worktree("B1")
        (self.main / ".git/worktrees/inkwell-B1/orca-run").write_text("run_abc\n")

    def test_orc4_3_run_resumes_the_recorded_run(self):
        """ORC4-3 run.sh binds the recorded Run (run-use --id) and prints its id; without a recorded Run it exits 1
        naming scripts/worktree.sh and calls Orca for nothing."""
        self.repo_with_recorded_run()
        r = self.run_script("B1")
        self.assertEqual((r.returncode, r.stdout.strip()), (0, "run_abc"), r.stderr)
        self.assertEqual(self.calls(), ["orchestration run-use --environment local --id run_abc"])
        self.log.unlink()
        self.add_worktree("B2")
        r = self.run_script("B2")
        self.assertEqual(r.returncode, 1, r.stdout)
        self.assertIn("scripts/worktree.sh", r.stderr)
        # An existing tree cannot be created again: the message gives the Run to create and the file to write.
        self.assertIn('orca-ide orchestration run-create --environment local --objective "inkwell block B2" --json',
                      r.stderr)
        self.assertIn(str(self.main / ".git/worktrees/inkwell-B2/orca-run"), r.stderr)
        self.assertEqual(self.calls(), [])
        r = self.run_script("B3")
        self.assertEqual(r.returncode, 1, r.stdout)
        self.assertEqual(self.run_script().returncode, 2)
        # From a linked worktree outside the sibling folder (an Orca workspace), the Run is still found.
        other = pathlib.Path(tempfile.mkdtemp(prefix="orca-tools-elsewhere-"))
        self.addCleanup(shutil.rmtree, other)
        self.git("worktree", "add", "-q", "-b", "far", str(other / "far"))
        r = self.run_script("B1", cwd=other / "far")
        self.assertEqual((r.returncode, r.stdout.strip()), (0, "run_abc"), r.stderr)

    def test_orc4_3_a_foreign_orca_is_never_called(self):
        """ORC4-3 with only a foreign `orca` on PATH and no `orca-ide`, run.sh fails and that program is never run."""
        self.repo_with_recorded_run()
        (self.bin / "orca-ide").rename(self.bin / "orca")
        self.env["PATH"] = f"{self.bin}:/usr/bin:/bin"
        self.assertIsNone(shutil.which("orca-ide", path=self.env["PATH"]), "the test needs a PATH without the real CLI")
        r = self.run_script("B1")
        self.assertEqual(self.calls(), [], "the foreign orca was run")
        self.assertNotEqual(r.returncode, 0, r.stdout)

    def test_orc4_7_every_orca_call_is_bounded(self):
        """ORC4-7 every call of the CLI in the three scripts is preceded on its line by `timeout -k 5 <seconds>`."""
        for script in (SCRIPTS / "worktree.sh", SCRIPTS / "candidate.sh", RUN):
            with self.subTest(script=script.name):
                calls = [line[:m.start()] for line in script.read_text().splitlines()
                         for m in re.finditer(re.escape('"$orca"'), line) if not line[:m.start()].endswith("command -v ")]
                self.assertTrue(calls, "no call found: the check would be empty")
                self.assertEqual([c for c in calls if not re.search(r"timeout -k 5 \d+ $", c)], [])


if __name__ == "__main__":
    unittest.main()
