"""scripts/candidate.sh: N runs dispatched on ONE candidate branch (2026-11-24: five runs on one branch cancelled each other
through ci.yml's per-ref concurrency; block CA1a: a workflow_dispatch run now has its own concurrency group, its run id)."""

import os
import pathlib
import shutil
import stat
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent
SCRIPT = ROOT / "scripts" / "candidate.sh"

FAKE_GH = """#!/usr/bin/env bash
# Records dispatches and answers like gh 2.103 with GitHub on 2026-12-02: `workflow run` prints the created run's URL
# (1000 + the dispatches so far; FAKE_GH_NO_URL: the confirmation alone), and `run list` filtered by --branch or --event
# does not list the run yet (the lagging index that made run 46930665030 « not appear »).
log="$FAKE_GH_LOG"
if [[ $1 == workflow && $2 == run ]]; then
  echo "dispatch ${@: -1}" >> "$log"
  echo "✓ Created workflow_dispatch event for ci.yml at ${@: -1}"
  [[ -n ${FAKE_GH_NO_URL:-} ]] || echo "https://github.com/o/r/actions/runs/$((1000 + $(grep -c '^dispatch ' "$log")))"
  exit 0
fi
if [[ $1 == run && $2 == list ]]; then echo 0; exit 0; fi
echo "unexpected gh $*" >&2; exit 9
"""

FAKE_PUSH = """#!/usr/bin/env bash
echo "push $*" >> "$FAKE_GH_LOG"
exec git push -q "$@"
"""

FAKE_ORCA = """#!/usr/bin/env bash
echo "orca $*" >> "$FAKE_GH_LOG"
"""


class Candidate(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="inkwell-candidate-")
        self.addCleanup(tmp.cleanup)
        t = pathlib.Path(tmp.name)
        self.repo, origin, bin_ = t / "repo", t / "origin.git", t / "bin"
        bin_.mkdir()
        subprocess.run(["git", "init", "-q", "--bare", str(origin)], check=True)
        subprocess.run(["git", "init", "-q", "-b", "main", str(self.repo)], check=True)
        (self.repo / ".github/workflows").mkdir(parents=True)
        (self.repo / "scripts").mkdir()
        shutil.copy(SCRIPT, self.repo / "scripts/candidate.sh")
        shutil.copy(SCRIPT.with_name("objective_row.py"), self.repo / "scripts/objective_row.py")
        (self.repo / ".github/workflows/ci.yml").write_text(
            "concurrency:\n  group: ${{ github.workflow }}-${{ github.event_name == 'workflow_dispatch' && github.run_id || github.ref }}\n  cancel-in-progress: true\n")
        self.git("add", "-A")
        self.git("commit", "-q", "-m", "c")
        self.git("remote", "add", "origin", str(origin))
        for name, body in (("gh", FAKE_GH), ("push", FAKE_PUSH), ("orca-ide", FAKE_ORCA)):
            p = bin_ / name
            p.write_text(body)
            p.chmod(p.stat().st_mode | stat.S_IEXEC)
        self.log = t / "gh.log"
        self.env = dict(os.environ, PATH=f"{bin_}:{os.environ['PATH']}", FAKE_GH_LOG=str(self.log),
                        CANDIDATE_PUSH=str(bin_ / "push"),
                        ORCA_CLI_COMMAND=str(bin_ / "orca-ide"))

    def git(self, *args):
        subprocess.run(["git", "-C", str(self.repo), "-c", "user.name=t", "-c", "user.email=t@example.invalid", *args],
                       check=True)

    def linked_tree(self):
        """A block's tree: a linked worktree of the fixture repository."""
        path = self.repo.parent.resolve() / "inkwell-B1"
        subprocess.run(["git", "-C", str(self.repo), "worktree", "add", "-q", "-b", "B1", str(path)], check=True)
        return path

    def run_script(self, *args, cwd=None):
        return subprocess.run(["bash", "scripts/candidate.sh", *args], cwd=cwd or self.repo, env=self.env,
                              capture_output=True, text=True, timeout=60)

    def commit_files(self, files):
        for path, text in files.items():
            (self.repo / path).parent.mkdir(parents=True, exist_ok=True)
            (self.repo / path).write_text(text)
        self.git("add", *files)
        self.git("commit", "-q", "-m", "block")

    def test_a_block_without_its_objective_row_is_refused_before_the_push(self):
        """GI1-3 a gate the pushed commit adds needs its block named in that commit's objective document; `FM1b-2a` does
        not name FM1b, and the candidate's name is not the block's."""
        self.git("checkout", "-q", "-b", "block")
        self.commit_files({"gates/FM1b.toml": "max_minutes = 1\n", "docs/objectif-en-cours.md": "| FM1b-2a | x |\n"})
        out = self.run_script("xyz")
        self.assertEqual(out.returncode, 1, out.stderr)
        self.assertIn("FM1b", out.stderr)
        self.assertFalse(self.log.exists(), "nothing was pushed or dispatched")
        self.commit_files({"docs/objectif-en-cours.md": "| FM1b-2a | x |\n| FM1b | y |\n"})
        out = self.run_script("xyz")
        self.assertEqual(out.returncode, 0, out.stderr)
        self.assertIn("push ", self.log.read_text())

    def test_several_runs_share_one_branch_and_one_push(self):
        out = self.run_script("x", "HEAD", "3")
        self.assertEqual(out.returncode, 0, out.stderr)
        log = self.log.read_text().splitlines()
        self.assertEqual(sum(line.startswith("push ") for line in log), 1, log)
        self.assertEqual([line for line in log if line.startswith("dispatch")], ["dispatch candidate/x"] * 3)
        self.assertEqual(out.stdout.splitlines(), ["run: 1001", "run: 1002", "run: 1003"])
        heads = subprocess.run(["git", "-C", str(self.repo), "ls-remote", "--heads", "origin"], capture_output=True,
                               text=True, check=True).stdout
        self.assertEqual([line.split("refs/heads/")[1] for line in heads.splitlines()], ["candidate/x"])

    def test_the_old_per_ref_group_is_warned_about(self):
        """With the old group, runs on one branch cancel each other: say so instead of dispatching blindly."""
        (self.repo / ".github/workflows/ci.yml").write_text(
            "concurrency:\n  group: ${{ github.workflow }}-${{ github.ref }}\n  cancel-in-progress: true\n")
        out = self.run_script("old", "HEAD", "2")
        self.assertIn("concurrency group changed", out.stderr)

    def test_one_run_uses_the_bare_name(self):
        out = self.run_script("y")
        self.assertEqual(out.returncode, 0, out.stderr)
        self.assertIn("dispatch candidate/y", self.log.read_text())

    def test_an_existing_branch_is_refused_before_any_push(self):
        self.assertEqual(self.run_script("z").returncode, 0)
        self.log.write_text("")
        out = self.run_script("z")
        self.assertEqual(out.returncode, 1)
        self.assertIn("already exists", out.stderr)
        self.assertNotIn("push", self.log.read_text())

    def test_the_run_is_the_one_the_dispatch_answers(self):
        """2026-12-02: the dispatch printed run 46930665030's URL, then « no run appeared »: the run list filtered by
        branch and event lagged. The run id is the dispatch's own answer, with no list to wait for."""
        out = self.run_script("w")
        self.assertEqual(out.returncode, 0, out.stderr)
        self.assertEqual(out.stdout.splitlines(), ["run: 1001"])
        self.env["FAKE_GH_NO_URL"] = "1"
        out = self.run_script("v")
        self.assertEqual(out.returncode, 1)
        self.assertIn("did not answer the created run for candidate/v", out.stderr)
        self.assertEqual(out.stdout, "")

    def test_orc4_6_a_pushed_candidate_is_shown_in_review(self):
        """ORC4-6 after a successful push the tree is set « in-review » on Orca's board; a failed push sets nothing;
        no CLI or a failing one is one warning line and the runs are dispatched all the same."""
        tree = self.linked_tree()
        out = self.run_script("r", cwd=tree)
        self.assertEqual(out.returncode, 0, out.stderr)
        log = self.log.read_text().splitlines()
        sets = [line for line in log if line.startswith("orca ")]
        self.assertEqual(sets, [f"orca worktree set --environment local --worktree path:{tree} "
                                "--workspace-status in-review"])
        self.assertLess(next(i for i, line in enumerate(log) if line.startswith("push ")), log.index(sets[0]))
        push = self.env["CANDIDATE_PUSH"]
        self.log.write_text("")
        self.env["CANDIDATE_PUSH"] = "false"
        self.assertNotEqual(self.run_script("s", cwd=tree).returncode, 0)
        self.assertNotIn("orca ", self.log.read_text())
        self.env["CANDIDATE_PUSH"] = push
        for name, cli in (("t", str(self.repo / "absent")), ("u", "false")):
            with self.subTest(cli=cli):
                self.env["ORCA_CLI_COMMAND"] = cli
                out = self.run_script(name, cwd=tree)
                self.assertEqual(out.returncode, 0, out.stderr)
                self.assertEqual(out.stderr.count(f"no Orca status for {name}"), 1, out.stderr)
                self.assertRegex(out.stdout, r"^run: \d+\n$")

    def test_orc4_6_the_main_tree_sets_no_status(self):
        """ORC4-6 a candidate pushed from the main tree sets no status and warns of nothing."""
        out = self.run_script("m")
        self.assertEqual(out.returncode, 0, out.stderr)
        self.assertNotIn("orca ", self.log.read_text())
        self.assertNotIn("Orca status", out.stderr)

    def test_orc4_6_a_foreign_orca_is_never_called(self):
        """ORC4-6 with only a foreign `orca` on PATH and no `orca-ide`, that program is never run: one warning."""
        tree = self.linked_tree()
        bin_ = pathlib.Path(self.env["ORCA_CLI_COMMAND"]).parent
        (bin_ / "orca-ide").rename(bin_ / "orca")
        del self.env["ORCA_CLI_COMMAND"]
        self.env["PATH"] = f"{bin_}:/usr/bin:/bin"
        self.assertIsNone(shutil.which("orca-ide", path=self.env["PATH"]), "the test needs a PATH without the real CLI")
        out = self.run_script("f", cwd=tree)
        self.assertNotIn("orca ", self.log.read_text(), "the foreign orca was run")
        self.assertEqual(out.returncode, 0, out.stderr)
        self.assertEqual(out.stderr.count("no Orca status for f"), 1, out.stderr)

    def test_bad_arguments_are_refused(self):
        for args in ((), ("a b",), ("x", "HEAD", "0"), ("x", "nope")):
            self.assertNotEqual(self.run_script(*args).returncode, 0, args)


if __name__ == "__main__":
    unittest.main()
