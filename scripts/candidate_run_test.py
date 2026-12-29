"""scripts/candidate_run.py: a block's candidate runs prove the gated tree (blocks CYC1 and CYC1r, tests CR-1 … CR-7).

A fake `gh` on PATH answers `gh api <path>` from JSON files; the repository is a temporary git checkout whose HEAD is
the run's head.
"""
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parent / "candidate_run.py"

FAKE_GH = """#!/usr/bin/env bash
# gh api <path>: the JSON in $FAKE_GH_DIR/<path with / ? = & as _>.json, or exit 1.
[[ $1 == api ]] || { echo "unexpected gh $*" >&2; exit 9; }
f="$FAKE_GH_DIR/$(printf '%s' "$2" | tr '/?=&' '____').json"
[[ -f $f ]] || { echo "HTTP 404: $2" >&2; exit 1; }
[[ -f $f.hang ]] && exec sleep 30  # an API that never answers (CR-7); exec, so a timeout kills the sleep itself
cat "$f"
"""

REPO = "oioio-space/inkwell"


def write_run(api, rid, head, jobs=None, total=None, **run):
    """The fake gh's answers for run `rid`: a green first-try candidate run of ci.yml at `head`, overridden by `run`."""
    body = {"path": ".github/workflows/ci.yml@refs/heads/candidate/l", "event": "workflow_dispatch",
            "run_attempt": 1, "repository": {"full_name": REPO}, "head_branch": "candidate/l",
            "head_sha": head, "conclusion": "success", **run}
    jobs = jobs if jobs is not None else [{"name": "ci", "conclusion": "success"},
                                          {"name": "desktop-walk", "conclusion": "success"}]
    base = f"repos_{REPO.replace('/', '_')}_actions_runs_{rid}"
    (api / f"{base}.json").write_text(json.dumps(body))
    (api / f"{base}_attempts_1_jobs_per_page_100.json").write_text(
        json.dumps({"total_count": len(jobs) if total is None else total, "jobs": jobs}))


def git(root, *args):
    return subprocess.run(["git", *args], cwd=root, check=True, capture_output=True, text=True).stdout.strip()


class CandidateRun(unittest.TestCase):
    def setUp(self):
        tmp = pathlib.Path(tempfile.mkdtemp(prefix="candidate-run-"))
        self.addCleanup(shutil.rmtree, tmp)
        self.root = tmp / "repo"
        self.api = tmp / "api"
        bin_dir = tmp / "bin"
        for d in (self.root / "scripts", self.root / "docs/protocol", self.root / "gates/L", self.api, bin_dir):
            d.mkdir(parents=True)
        (bin_dir / "gh").write_text(FAKE_GH)
        (bin_dir / "gh").chmod(0o755)
        (self.root / "scripts/x.py").write_text("print(1)\n")
        (self.root / "notes.md").write_text("notes\n")
        (self.root / "docs/protocol/spec.md").write_text("## 16. Limits\n")
        (self.root / ".gitignore").write_text("*.log\n")
        git(self.root, "init", "-q", "-b", "main")
        git(self.root, "-c", "user.name=t", "-c", "user.email=t@t", "add", "-A")
        git(self.root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "candidate")
        self.sha = git(self.root, "rev-parse", "HEAD")
        self.env = {**os.environ, "PATH": f"{bin_dir}:{os.environ['PATH']}", "FAKE_GH_DIR": str(self.api)}
        self.record(7)

    def record(self, *ids):
        (self.root / "gates/L/GITHUB.md").write_text("".join(f"run: {i}\n" for i in ids))
        for i in ids:
            self.answer(i)

    def answer(self, rid, jobs=None, total=None, **run):
        write_run(self.api, rid, self.sha, jobs, total, **run)

    def check(self, lot="L"):
        # Every check is bounded (TB2b): a script that ignored its own budget (CR-7) fails here instead of hanging.
        return subprocess.run([sys.executable, "-I", str(SCRIPT), lot], cwd=self.root, env=self.env,
                              capture_output=True, text=True, timeout=15)

    def assert_refused(self, pattern):
        out = self.check()
        self.assertEqual(out.returncode, 1, out.stdout + out.stderr)
        self.assertRegex(out.stderr, pattern)

    def test_cr1_green_run_on_the_same_tree_is_accepted(self):
        """CR-1 a green run whose head equals the tree is accepted."""
        out = self.check()
        self.assertEqual(out.returncode, 0, out.stderr)

    def test_cr2_exempt_changes_after_the_run_are_accepted(self):
        """CR-2 the tree differs from the run's head only in exempt paths (the lot's gate files, the gate runner's ledger,
        PROGRESS.md, docs/exigences.md), and a `superseded:` line does not count."""
        (self.root / "PROGRESS.md").write_text("new prose\n")
        (self.root / "docs/exigences.md").write_text("| W1 | done |\n")
        (self.root / "gates/L/x.log").write_text("evidence\n")
        (self.root / "gates/L.json").write_text("{}\n")
        (self.root / "gates/L.toml").write_text("max_minutes = 1\n")
        (self.root / "gates/deferred.jsonl").write_text('{"written": "by the gate runner"}\n')
        out = self.check()
        self.assertEqual(out.returncode, 0, out.stderr)
        # A run a later fix superseded stays on record without counting (its answer would refuse: red).
        self.answer(5, conclusion="failure")
        (self.root / "gates/L/GITHUB.md").write_text("superseded: 5 (red, fixed)\nrun: 7\n")
        out = self.check()
        self.assertEqual(out.returncode, 0, out.stderr)

    def companion(self, *more):
        """Commits gates/M.toml, a second gate frozen before the shared run, gates/inventories.toml, a gate whose name
        is that of a directory of code, and gates/<name>.toml for each of `more`, and records run 7 on the new head."""
        gates = [f"gates/{name}.toml" for name in ("M", "inventories", *more)]
        for g in gates:
            (self.root / g).write_text("max_minutes = 1\n")
        git(self.root, "add", *gates)
        git(self.root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "companion gate")
        self.sha = git(self.root, "rev-parse", "HEAD")
        self.record(7)

    def test_cg4_1_another_gates_evidence_after_the_run_is_accepted(self):
        """CG4-1 the tree differs from the run's head only in another gate's evidence (gates/M.json, gates/M/REPORT.md),
        gates/M.toml being in the head: a companion gate's or a stacked block's run written after the shared run."""
        self.companion()
        (self.root / "gates/M").mkdir()
        (self.root / "gates/M/REPORT.md").write_text("evidence of M\n")
        (self.root / "gates/M.json").write_text("{}\n")
        out = self.check()
        self.assertEqual(out.returncode, 0, out.stderr)

    def test_cg4_2_what_is_not_a_gates_evidence_is_refused(self):
        """CG4-2 refused after the run: another gate's file gates/M.toml; gates/guard-overrides.json (no gate file of
        that name); gates/inventories/S.toml and gates/M/x.py, not reports, though gates/inventories.toml and
        gates/M.toml are in the head; a nested gates/M/sub/R.md; evidence of N, whose gates/N.toml is not in the head;
        gates/x.y/R.md, whose directory is not a lot name (gate.NAME) though gates/x.y.toml is in the head."""
        self.companion("x.y")
        for path in ("gates/M.toml", "gates/guard-overrides.json", "gates/inventories/S.toml", "gates/M/x.py",
                     "gates/M/sub/R.md", "gates/N.json", "gates/N/REPORT.md", "gates/x.y/R.md"):
            with self.subTest(path=path):
                f = self.root / path
                f.parent.mkdir(parents=True, exist_ok=True)
                old = f.read_text() if f.exists() else None
                f.write_text("changed after the run\n")
                try:
                    self.assert_refused(f"differs from the run's head {self.sha[:12]} in {path}")
                finally:
                    if old is None:
                        f.unlink()
                    else:
                        f.write_text(old)

    def test_cg6_2_the_gate_mode_owns_the_gate_file_and_evidence_only(self):
        """CG6-2 the gate mode, one owner (the checked lot) against the run's head: after the run, a force-added
        gates/L/x.py is code and refused, naming it; gates/L.toml, gates/L.json and gates/L/R.md are own and accepted.
        The companion frozen after the shared run (plan D1): gates/C.toml, gates/C/R.md and gates/C/GITHUB.md naming
        run 7 pass C's own check, and L's check refuses gates/C.toml (CG4)."""
        with self.subTest(path="gates/L/x.py"):
            (self.root / "gates/L/x.py").write_text("print(3)\n")
            git(self.root, "add", "-f", "gates/L/x.py")
            try:
                self.assert_refused(f"differs from the run's head {self.sha[:12]} in gates/L/x.py")
            finally:
                git(self.root, "rm", "-q", "--cached", "gates/L/x.py")
                (self.root / "gates/L/x.py").unlink()
        with self.subTest(own="gates/L.toml, gates/L.json, gates/L/R.md"):
            for path in ("gates/L.toml", "gates/L.json", "gates/L/R.md"):
                (self.root / path).write_text("after the run\n")
            out = self.check()
            self.assertEqual(out.returncode, 0, out.stderr)
        with self.subTest(companion="C"):
            # The shared run's head holds L's gate, so L's evidence is evidence for C too.
            git(self.root, "add", "gates/L.toml")
            git(self.root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "L frozen")
            self.sha = git(self.root, "rev-parse", "HEAD")
            self.record(7)
            (self.root / "gates/C").mkdir()
            (self.root / "gates/C.toml").write_text("max_minutes = 1\n")
            (self.root / "gates/C/R.md").write_text("evidence of C\n")
            (self.root / "gates/C/GITHUB.md").write_text("run: 7\n")
            out = self.check("C")
            self.assertEqual(out.returncode, 0, out.stderr)
            self.assert_refused(f"differs from the run's head {self.sha[:12]} in gates/C.toml")

    def test_cr3_code_changed_after_the_run_is_refused(self):
        """CR-3 a tracked code file, docs/protocol/spec.md, another lot's gate file, or prose outside the closed list
        (notes.md, docs/design/spec.md, which commands.test.ts reads) changed after the run."""
        for path in ("scripts/x.py", "docs/protocol/spec.md", "gates/M.toml", "gates/inventories/S.toml", "notes.md",
                     "docs/design/spec.md"):
            with self.subTest(path=path):
                f = self.root / path
                f.parent.mkdir(parents=True, exist_ok=True)
                old = f.read_text() if f.exists() else None
                f.write_text("changed after the run\n")
                if old is None:
                    git(self.root, "add", "-N", path)  # tracked, as a block's new file is once staged
                self.assert_refused(f"differs from the run's head {self.sha[:12]} in {path}")
                if old is None:
                    git(self.root, "rm", "-q", "--cached", path)
                    f.unlink()
                else:
                    f.write_text(old)

    def test_cr4_untracked_code_is_refused_and_ignored_files_are_not_compared(self):
        """CR-4 an untracked code file is refused; an ignored one is not compared."""
        (self.root / "scripts/build.log").write_text("ignored\n")
        self.assertEqual(self.check().returncode, 0)
        (self.root / "scripts/new.py").write_text("print(2)\n")
        self.assert_refused(r"in scripts/new\.py")

    def test_cr4_untracked_file_equal_to_the_head_is_accepted_and_deletions_are_refused(self):
        """CR-4 a block's new file, committed on the candidate branch and untracked here with the same bytes, is
        accepted; changed, it is refused; a file of the head deleted here is refused."""
        (self.root / "scripts/new.py").write_text("print(2)\n")
        git(self.root, "add", "scripts/new.py")
        git(self.root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "block")
        self.sha = git(self.root, "rev-parse", "HEAD")
        git(self.root, "reset", "-q", "HEAD~1")  # the gated tree: the base plus the block's untracked file
        self.answer(7)
        out = self.check()
        self.assertEqual(out.returncode, 0, out.stderr)
        (self.root / "scripts/new.py").write_text("print(3)\n")
        self.assert_refused(r"in scripts/new\.py")
        (self.root / "scripts/new.py").write_text("print(2)\n")
        (self.root / "scripts/x.py").unlink()
        self.assert_refused(r"in scripts/x\.py")

    def test_cr5_each_defect_of_a_run_is_refused(self):
        """CR-5 a missing record, and each defect of a run, refuse on its own."""
        (self.root / "gates/L/GITHUB.md").write_text("no run here\n")
        self.assert_refused(r"names no « run: <id> »")
        (self.root / "gates/L/GITHUB.md").unlink()
        self.assert_refused(r"names no « run: <id> »")
        (self.root / "gates/L/GITHUB.md").write_text("run: 7\n")
        cases = [({"event": "push"}, r"not a workflow_dispatch"),
                 ({"path": ".github/workflows/ci-image.yml"}, r"not a workflow_dispatch"),
                 ({"run_attempt": 2}, r"run_attempt 2"),
                 ({"repository": {"full_name": "someone/fork"}}, r"not a run of oioio-space/inkwell"),
                 ({"head_branch": "main"}, r"not a candidate/ branch"),
                 ({"conclusion": "failure"}, r"conclusion 'failure'"),
                 ({"conclusion": None}, r"conclusion None")]
        for run, pattern in cases:
            with self.subTest(run=run):
                self.answer(7, **run)
                self.assert_refused(pattern)
        for conclusion in ("failure", "skipped"):
            with self.subTest(job=conclusion):
                self.answer(7, jobs=[{"name": "ci", "conclusion": "success"},
                                     {"name": "desktop-install", "conclusion": conclusion}])
                self.assert_refused(f"job 'desktop-install' \\(attempt 1\\): '{conclusion}'")
        self.answer(7, jobs=[])
        self.assert_refused(r"0 jobs listed")
        self.answer(7, total=120)  # a second page of jobs, unseen, could hold a failure
        self.assert_refused(r"2 jobs listed of 120")
        self.answer(7, head_sha="0" * 40)
        self.assert_refused(r"not available locally")

    def test_cr6_every_listed_run_must_be_green(self):
        """CR-6 with two run lines, a red second run is refused."""
        self.record(7, 8)
        self.assertEqual(self.check().returncode, 0)
        self.answer(8, conclusion="failure")
        self.assert_refused(r"run 8: conclusion 'failure'")
        self.assertNotRegex(self.check().stderr, r"run 7:")

    def test_cr7_a_call_past_the_deadline_is_a_reported_problem(self):
        """CR-7 a `gh api` call, then a `git fetch`, that outlives the budget is reported naming the run, within it:
        `check()` is bounded (a liveness bound, TB2b), so a script that ignored its budget fails there."""
        self.env["INKWELL_CANDIDATE_RUN_BUDGET"] = "2"
        base = f"repos_{REPO.replace('/', '_')}_actions_runs_7"
        (self.api / f"{base}.json.hang").write_text("")
        self.assert_refused(r"run 7: gh api .*out of the 2 s budget")
        (self.api / f"{base}.json.hang").unlink()
        # A head missing locally is fetched from origin; an origin that never answers runs out of the budget too.
        self.answer(7, head_sha="0" * 40)
        git(self.root, "remote", "add", "origin", "ssh://hang.invalid/repo")
        self.env["GIT_SSH_COMMAND"] = "exec sleep 30 #"  # git appends host and command: commented out
        self.assert_refused(r"run 7: git fetch origin 000000000000: out of the 2 s budget")

    def test_invalid_lot_name_is_refused(self):
        out = self.check("../L")
        self.assertEqual(out.returncode, 1)
        self.assertIn("invalid lot name", out.stderr)


if __name__ == "__main__":
    unittest.main()
