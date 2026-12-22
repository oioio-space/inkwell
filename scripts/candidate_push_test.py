"""scripts/candidate_run.py --pre-push: rule G-4 held at the push to main (block CYC1b, tests PP-1 … PP-12).

A temporary clone of a bare `origin`, a fake `gh` on PATH (the same as candidate_run_test.py's), and git's pre-push
stdin built by hand: `<local ref> <local sha> <remote ref> <remote sha>`.
"""
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
SCRIPT = HERE / "candidate_run.py"
HOOK = HERE.parent / ".githooks" / "pre-push"
sys.path.insert(0, str(HERE))
# The module, not its names: a TestCase class imported here would run a second time under this file.
import candidate_run_test as crt  # noqa: E402 — one fake gh and one run fixture for both suites

ZERO = "0" * 40
CI = """name: ci
on: [push]
jobs:
  ci:
    runs-on: ubuntu-24.04
    steps:
      - run: true
  desktop-walk:
    runs-on: ubuntu-24.04
    steps:
      - run: true
"""


def git(root, *args):
    return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", *args], cwd=root, check=True,
                          capture_output=True, text=True).stdout.strip()


class PrePush(unittest.TestCase):
    def setUp(self):
        tmp = pathlib.Path(tempfile.mkdtemp(prefix="candidate-push-"))
        self.addCleanup(shutil.rmtree, tmp)
        self.tmp = tmp
        self.api = tmp / "api"
        bin_dir = tmp / "bin"
        for d in (self.api, bin_dir):
            d.mkdir()
        # Every gh call is logged, so a test can prove none was made.
        (bin_dir / "gh").write_text(crt.FAKE_GH.replace("#!/usr/bin/env bash\n",
                                                    '#!/usr/bin/env bash\necho "$*" >> "$FAKE_GH_DIR/calls"\n'))
        (bin_dir / "gh").chmod(0o755)
        self.env = {**os.environ, "PATH": f"{bin_dir}:{os.environ['PATH']}", "FAKE_GH_DIR": str(self.api)}
        origin = tmp / "origin.git"
        subprocess.run(["git", "init", "-q", "--bare", "-b", "main", str(origin)], check=True)
        self.root = tmp / "repo"
        subprocess.run(["git", "clone", "-q", str(origin), str(self.root)], check=True, capture_output=True)
        self.write({"scripts/x.py": "print(1)\n", ".github/workflows/ci.yml": CI, "gates/OLD.toml": "max_minutes = 1\n"})
        self.commit("base")
        git(self.root, "push", "-q", "--no-verify", "origin", "HEAD:main")
        self.remote = self.head()

    def write(self, files):
        for path, text in files.items():
            p = self.root / path
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_text(text)

    def commit(self, msg):
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "--allow-empty", "-m", msg)
        return self.head()

    def head(self):
        return git(self.root, "rev-parse", "HEAD")

    def block(self, lot="L", code=None, runs=(7,)):
        """A block: its code, its frozen gate and a GITHUB.md naming runs whose head is the commit with the code."""
        self.write(code or {"scripts/x.py": "print(2)\n"})
        self.write({f"gates/{lot}.toml": "max_minutes = 1\n"})
        tested = self.commit(f"{lot} code")
        self.write({f"gates/{lot}/GITHUB.md": "".join(f"run: {r}\n" for r in runs), f"gates/{lot}.json": "{}\n"})
        for r in runs:
            self.answer(r, tested)
        return tested

    def answer(self, rid, head, **run):
        crt.write_run(self.api, rid, head, **run)

    def push(self, lines=None, local=None, remote=None):
        if lines is None:
            local = local or self.head()
            lines = f"refs/heads/b {local} refs/heads/main {self.remote if remote is None else remote}\n"
        return subprocess.run([sys.executable, "-I", str(SCRIPT), "--pre-push"], cwd=self.root, env=self.env,
                              input=lines, capture_output=True, text=True)

    def gh_calls(self):
        calls = self.api / "calls"
        return calls.read_text().splitlines() if calls.exists() else []

    def assert_passes(self, out):
        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)

    def assert_refused(self, out, pattern):
        self.assertEqual(out.returncode, 1, out.stdout + out.stderr)
        self.assertRegex(out.stderr, pattern)

    def test_pp1_exempt_paths_only_pass_without_a_run(self):
        """PP-1 a push of exempt paths only (PROGRESS.md, docs/autonomous-decisions.md, a freeze: gates/L.toml with
        gates/L/FREEZE.md) passes with no gh call; a push that changes only gates/guard-overrides.json is refused."""
        self.write({"PROGRESS.md": "x\n", "docs/autonomous-decisions.md": "## d\n", "gates/L.toml": "max_minutes = 1\n",
                    "gates/L/FREEZE.md": "frozen\n"})
        self.commit("bookkeeping and a freeze")
        self.assert_passes(self.push())
        self.assertEqual(self.gh_calls(), [])
        git(self.root, "push", "-q", "--no-verify", "origin", "HEAD:main")
        self.remote = self.head()
        self.write({"gates/guard-overrides.json": "[]\n"})
        self.commit("override")
        self.assert_refused(self.push(), r"gates/guard-overrides\.json")

    def test_pp2_code_whose_run_tested_the_tip_passes(self):
        """PP-2 a code push whose lot's green run has the pushed tip as head (gate files aside) passes."""
        self.block()
        self.commit("manifest")
        self.assert_passes(self.push())

    def test_pp3_a_code_commit_after_the_run_is_refused(self):
        """PP-3 a code commit after the run is refused, and the message names the file."""
        self.block()
        self.write({"scripts/late.py": "print(3)\n"})
        self.commit("late fix")
        self.assert_refused(self.push(), r"scripts/late\.py")

    def test_pp4_a_rebase_onto_main_that_took_code_is_refused(self):
        """PP-4 a rebase onto a main that took code since the run is refused, and names main's new file."""
        tested = self.block()
        # main takes other code, then the block rebases onto it.
        git(self.root, "checkout", "-q", "-b", "other", self.remote)
        self.write({"scripts/other.py": "print(4)\n"})
        self.commit("other code")
        git(self.root, "push", "-q", "--no-verify", "origin", "HEAD:main")
        self.remote = self.head()
        git(self.root, "checkout", "-q", "-b", "rebased", tested)
        self.write({"gates/L/GITHUB.md": "run: 7\n", "gates/L.json": "{}\n"})
        self.commit("manifest")
        git(self.root, "rebase", "-q", self.remote)
        self.assert_refused(self.push(), r"scripts/other\.py")

    def test_pp5_other_refs_tags_and_deletions_are_not_checked(self):
        """PP-5 a push to a ref other than main, a tag and a deletion line are not checked (no gh call); a push of a
        non-main local ref to refs/heads/main is checked."""
        self.write({"scripts/x.py": "print(9)\n"})
        tip = self.commit("untested code")
        lines = (f"refs/heads/b {tip} refs/heads/candidate/b {ZERO}\n"
                 f"refs/tags/v1 {tip} refs/tags/v1 {ZERO}\n"
                 f"(delete) {ZERO} refs/heads/main {self.remote}\n")
        self.assert_passes(self.push(lines))
        self.assertEqual(self.gh_calls(), [])
        self.assert_refused(self.push(f"HEAD {tip} refs/heads/main {self.remote}\n"), r"scripts/x\.py")

    def test_pp6_red_rerun_and_non_candidate_runs_are_refused(self):
        """PP-6 a red run, a re-run (attempt 2) and a non-candidate branch are refused (the shared run_problems)."""
        tested = self.block()
        self.commit("manifest")
        for run, pattern in (({"conclusion": "failure"}, r"conclusion 'failure'"),
                             ({"run_attempt": 2}, r"run_attempt 2"),
                             ({"head_branch": "main"}, r"not a candidate/ branch")):
            with self.subTest(**run):
                self.answer(7, tested, **run)
                self.assert_refused(self.push(), pattern)

    def test_pp7_code_without_a_github_record_is_refused(self):
        """PP-7 a code push with no GITHUB.md in range is refused with the reason."""
        self.write({"scripts/x.py": "print(5)\n", "gates/L.toml": "max_minutes = 1\n"})
        self.commit("code, no run")
        self.assert_refused(self.push(), r"no candidate run")

    def test_pp8_a_dropped_ci_job_is_refused(self):
        """PP-8 a pushed ci.yml without one of the remote's job keys is refused, and names the job, also when a
        column-0 comment sits inside jobs: above it."""
        self.block(code={".github/workflows/ci.yml": CI.split("  desktop-walk:")[0]})
        self.commit("manifest")
        self.assert_refused(self.push(), r"desktop-walk")
        # A column-0 comment inside jobs: does not end the block: the job below it is still seen.
        self.remote = self.head()
        git(self.root, "push", "-q", "--no-verify", "origin", "HEAD:main")
        self.write({".github/workflows/ci.yml": CI.replace("  desktop-walk:", "# shards\n\n  desktop-walk:")})
        self.commit("comment, both jobs")
        self.remote = self.head()
        git(self.root, "push", "-q", "--no-verify", "origin", "HEAD:main")
        self.block(code={".github/workflows/ci.yml": CI.split("  desktop-walk:")[0]}, runs=(8,))
        self.commit("manifest")
        self.assert_refused(self.push(), r"desktop-walk")

    def test_pp9_a_new_remote_main_starts_at_the_merge_base(self):
        """PP-9 a remote tip of all zeros takes the range from merge-base(origin/main, tip)."""
        self.write({"PROGRESS.md": "y\n"})
        self.commit("bookkeeping")
        self.assert_passes(self.push(remote=ZERO))
        self.write({"scripts/x.py": "print(6)\n"})
        self.commit("code")
        self.assert_refused(self.push(remote=ZERO), r"scripts/x\.py")

    def test_pp10_the_hook_checks_before_the_ci(self):
        """PP-10 .githooks/pre-push checks rule G-4 (through scripts/prepush_plan.py since MQ2) before mise run, and a
        refused push to main never reaches the CI (mise absent from PATH)."""
        hook_root = self.root
        (hook_root / ".githooks").mkdir(exist_ok=True)
        shutil.copy(HOOK, hook_root / ".githooks/pre-push")
        (hook_root / "scripts/candidate_run.py").write_text(SCRIPT.read_text())
        shutil.copy(HERE / "prepush_plan.py", hook_root / "scripts/prepush_plan.py")
        (hook_root / "scripts/netsim").mkdir(exist_ok=True)
        shutil.copy(HERE / "netsim/affected.py", hook_root / "scripts/netsim/affected.py")
        shutil.copy(HERE / "gate.py", hook_root / "scripts/gate.py")
        (hook_root / "scripts/perf").mkdir(exist_ok=True)
        shutil.copy(HERE / "perf/archive.py", hook_root / "scripts/perf/archive.py")
        # The tooling on main first, so the refused range is the untested code alone.
        self.commit("tooling")
        git(self.root, "push", "-q", "--no-verify", "origin", "HEAD:main")
        self.remote = self.head()
        self.write({"scripts/x.py": "print(7)\n"})
        tip = self.commit("untested code")
        no_mise = ":".join(p for p in self.env["PATH"].split(":") if not (pathlib.Path(p) / "mise").exists())
        out = subprocess.run(["bash", str(hook_root / ".githooks/pre-push"), "origin", "x"], cwd=hook_root,
                             env={**self.env, "PATH": no_mise}, input=f"refs/heads/b {tip} refs/heads/main {self.remote}\n",
                             capture_output=True, text=True)
        self.assertEqual(out.returncode, 1, out.stdout + out.stderr)
        self.assertIn("scripts/x.py", out.stderr)
        self.assertNotIn("mise not found", out.stdout + out.stderr)

    def test_pp11_a_remote_tip_missing_locally_is_refused(self):
        """PP-11 a non-zero remote sha missing locally refuses the push, and the message says to fetch."""
        self.write({"PROGRESS.md": "z\n"})
        self.commit("bookkeeping")
        self.assert_refused(self.push(remote="1" * 40), r"git fetch")

    def test_pp12_a_block_with_another_blocks_freeze_passes(self):
        """PP-12 a push that carries lot A's code, with A's green run at the tip, and lot B's freeze committed before
        A's run (in its head) passes. B's freeze committed after A's run is refused since CG6 (CG6-1,
        case='freeze_after_run'): another lot's gate file is code for A (CG4)."""
        self.write({"gates/B.toml": "max_minutes = 1\n", "gates/B/FREEZE.md": "frozen\n"})
        self.block(lot="A")
        self.commit("A manifest")
        self.assert_passes(self.push())

    def rebased_on(self, change, untracked=None):
        """The push of 2026-12-21 (CG5): main holds lot ORC2's gate; GE1's green run has a commit on that main as
        head; main then takes `change` (path to text, or to None for a deletion); GE1 rebases onto it with its
        manifest; `untracked` (path to text) is then written in the pushing checkout only, in neither the head nor the
        tip, and removed after the push. Returns the pre-push result of GE1's tip over that main."""
        if not hasattr(self, "ge1"):
            self.write({"gates/ORC2.toml": "max_minutes = 1\n", "gates/ORC2/GITHUB.md": "run: 1\n",
                        "gates/ORC2.json": "{}\n", "gates/inventories.toml": "max_minutes = 1\n",
                        "gates/x.y.toml": "max_minutes = 1\n"})
            self.main0 = self.commit("ORC2 merged")
            git(self.root, "push", "-q", "--no-verify", "origin", "HEAD:main")
            self.block(lot="GE1")
            self.write({"PROGRESS.md": "GE1 done\n"})
            self.ge1 = self.commit("GE1 manifest")
        git(self.root, "checkout", "-q", "--detach", self.main0)
        self.write({p: text for p, text in change.items() if text is not None})
        for p in (p for p, text in change.items() if text is None):
            (self.root / p).unlink()
        main1 = self.commit("main takes a change after GE1's run")
        git(self.root, "checkout", "-q", "--detach", self.ge1)
        git(self.root, "rebase", "-q", main1)
        self.write(untracked or {})
        try:
            return self.push(local=self.head(), remote=main1)
        finally:
            for p in untracked or {}:
                (self.root / p).unlink()

    def test_cg5_1_another_gates_evidence_taken_by_main_after_the_run_passes(self):
        """CG5-1 the exact refused push of 2026-12-21: main takes ORC2's new evidence (gates/ORC2/GITHUB.md,
        gates/ORC2.json) after GE1's run, outside the pushed range, gates/ORC2.toml being in the run's head; the push
        of GE1 rebased onto it passes (refused before CG5: « differs from the run's head … in gates/ORC2/GITHUB.md »)."""
        self.assert_passes(self.rebased_on({"gates/ORC2/GITHUB.md": "run: 1\nrun: 2\n", "gates/ORC2.json": "[]\n"}))

    def test_cg5_2_what_is_not_a_gates_evidence_is_refused_at_the_push(self):
        """CG5-2 CG4's refused list, at the push, in each diff shape git diff --no-renames gives: main takes, after
        GE1's run, another gate's file gates/ORC2.toml; gates/guard-overrides.json; gates/inventories/S.toml and
        gates/ORC2/x.py, not reports; a nested gates/ORC2/sub/R.md; evidence of N, with no gates/N.toml;
        gates/x.y/R.md, x.y not a lot name; main deletes gates/ORC2.toml; main renames it to gates/ORC3.toml (a
        deletion plus an addition, both refused); main takes gates/N/REPORT.md while gates/N.toml sits untracked in
        the pushing checkout only (the pushed tree is not the working tree). Main deleting ORC2's evidence, its gate
        file in the run's head, passes."""
        for path in ("gates/ORC2.toml", "gates/guard-overrides.json", "gates/inventories/S.toml", "gates/ORC2/x.py",
                     "gates/ORC2/sub/R.md", "gates/N.json", "gates/N/REPORT.md", "gates/x.y/R.md"):
            with self.subTest(path=path):
                self.assert_refused(self.rebased_on({path: "changed after the run\n"}),
                                    rf"differs from the run's head [0-9a-f]{{12}} in {re.escape(path)}")
        with self.subTest(deleted="gates/ORC2.toml"):
            self.assert_refused(self.rebased_on({"gates/ORC2.toml": None}),
                                r"differs from the run's head [0-9a-f]{12} in gates/ORC2\.toml")
        with self.subTest(renamed="gates/ORC2.toml -> gates/ORC3.toml"):
            out = self.rebased_on({"gates/ORC2.toml": None, "gates/ORC3.toml": "max_minutes = 1\n"})
            for path in ("gates/ORC2.toml", "gates/ORC3.toml"):
                self.assert_refused(out, rf"differs from the run's head [0-9a-f]{{12}} in {re.escape(path)}")
        with self.subTest(untracked_gate="gates/N.toml"):
            self.assert_refused(self.rebased_on({"gates/N/REPORT.md": "changed after the run\n"},
                                                untracked={"gates/N.toml": "max_minutes = 1\n"}),
                                r"differs from the run's head [0-9a-f]{12} in gates/N/REPORT\.md")
        for path in ("gates/ORC2/GITHUB.md", "gates/ORC2.json"):
            with self.subTest(deleted_evidence=path):
                self.assert_passes(self.rebased_on({path: None}))

    def test_cg5_3_a_gate_frozen_on_main_after_the_run_is_refused_by_its_gate_file(self):
        """CG5-3 main freezes and closes lot P after GE1's run (gates/P.toml and gates/P/REPORT.md, absent from the
        run's head): the push is refused and names gates/P.toml, another lot's gate file, whichever tree has_gate
        reads (plan, « Which tree has_gate reads »)."""
        self.assert_refused(self.rebased_on({"gates/P.toml": "max_minutes = 1\n", "gates/P/REPORT.md": "P\n"}),
                            r"differs from the run's head [0-9a-f]{12} in gates/P\.toml")


    def orc2_on_main(self):
        """A fresh fixture (CG6): lot ORC2 merged and pushed to main, with the tracked shapes of the real .gitignore."""
        self.setUp()
        self.write({".gitignore": "/gates/*/*\n!/gates/*/*.md\n", "gates/ORC2.toml": "max_minutes = 1\n",
                    "gates/ORC2/GITHUB.md": "run: 1\n", "gates/ORC2.json": "{}\n"})
        self.commit("ORC2 merged")
        git(self.root, "push", "-q", "--no-verify", "origin", "HEAD:main")
        self.remote = self.head()

    def after_ge1_run(self, change, force=False):
        """CG6's probe: on a fresh ORC2 fixture, GE1's green run (7) has GE1's code commit as head, GE1's manifest
        follows, then one more commit of the pushed range writes `change` (force-added when `force`). Returns the
        pre-push result."""
        self.orc2_on_main()
        self.block(lot="GE1")
        self.commit("GE1 manifest")
        self.write(change)
        git(self.root, "add", "-A", *(["-f", *change] if force else []))
        git(self.root, "commit", "-q", "-m", "after GE1's run")
        return self.push()

    def test_cg6_1_a_gate_path_changed_after_the_run_is_code_for_the_runs_lot(self):
        """CG6-1 after GE1's green run, one commit of the pushed range changes a path that is code for GE1, and the
        push is refused naming it: (a) gates/ORC2.toml, a merged gate's file; (b) a force-added gates/ORC2/x.py;
        (c) gates/Q.toml with a force-added gates/Q/x.py; (own) a force-added gates/GE1/x.py, code under the
        owner's directory; (freeze_after_run) gates/B.toml with gates/B/FREEZE.md, another lot's freeze after the run
        (PP-12 as CYC1b wrote it). The companion form passes: the same freeze with gates/B/GITHUB.md naming GE1's
        run 7 is proven by B's own check (plan D1)."""
        refused = {"a": ({"gates/ORC2.toml": "max_minutes = 2\n"}, False, ["gates/ORC2.toml"]),
                   "b": ({"gates/ORC2/x.py": "print(3)\n"}, True, ["gates/ORC2/x.py"]),
                   "c": ({"gates/Q.toml": "max_minutes = 1\n", "gates/Q/x.py": "print(3)\n"}, True,
                         ["gates/Q.toml", "gates/Q/x.py"]),
                   "own": ({"gates/GE1/x.py": "print(3)\n"}, True, ["gates/GE1/x.py"]),
                   "freeze_after_run": ({"gates/B.toml": "max_minutes = 1\n", "gates/B/FREEZE.md": "frozen\n"},
                                        False, ["gates/B.toml"])}
        for case, (change, force, named) in refused.items():
            with self.subTest(case=case):
                out = self.after_ge1_run(change, force)
                for path in named:
                    self.assert_refused(out, rf"differs from the run's head [0-9a-f]{{12}} in {re.escape(path)}\b")
        with self.subTest(case="companion"):
            self.assert_passes(self.after_ge1_run({"gates/B.toml": "max_minutes = 1\n",
                                                   "gates/B/FREEZE.md": "frozen\n", "gates/B/GITHUB.md": "run: 7\n"}))

    def test_cg6_3_no_run_needs_one_owner_and_no_lot_owns_nothing(self):
        """CG6-3 « does the push need a run » (plan D3, D6). With no lot in the range, gates/.toml or gates/.json
        pushed alone is refused, naming it (the old lot-free exempt owned both). One owner per verdict: a lone edit
        of the merged gates/ORC2.toml passes with no gh call (own for ORC2; frozen-gate edits are gate-freeze's and
        gate-guard's to refuse, not G-4's); a new freeze gates/A.toml with gates/A/FREEZE.md together with that edit
        needs a run, each owner seeing the other's gate file as code, and is refused naming gates/ORC2.toml. The no-run
        verdict may come from any range lot, not the first, with evidence read at the push's base: a freeze of X with
        a late report gates/ORC2/R.md passes with no gh call."""
        for path in ("gates/.toml", "gates/.json"):
            with self.subTest(path=path):
                self.orc2_on_main()
                self.write({path: "x\n"})
                self.commit("a dot-named gate path")
                self.assert_refused(self.push(), rf"outside the exempt list \({re.escape(path)}\)")
        with self.subTest(d6="lone merged gate edit"):
            self.orc2_on_main()
            self.write({"gates/ORC2.toml": "max_minutes = 2\n"})
            self.commit("ORC2 gate edited")
            self.assert_passes(self.push())
            self.assertEqual(self.gh_calls(), [])
        with self.subTest(d6="two owners"):
            self.orc2_on_main()
            self.write({"gates/ORC2.toml": "max_minutes = 2\n", "gates/A.toml": "max_minutes = 1\n",
                        "gates/A/FREEZE.md": "frozen\n"})
            self.commit("A frozen, ORC2 gate edited")
            self.assert_refused(self.push(), r"outside the exempt list \(gates/ORC2\.toml\)")
        with self.subTest(d6="second lot, base evidence"):
            # Range lots sort ORC2 before X: only owner X leaves no code, and gates/ORC2/R.md is evidence for X
            # through the base's gates/ORC2.toml (D4's push row), so the push needs no run.
            self.orc2_on_main()
            self.write({"gates/X.toml": "max_minutes = 1\n", "gates/X/FREEZE.md": "frozen\n",
                        "gates/ORC2/R.md": "late report\n"})
            self.commit("X frozen, ORC2's late report")
            self.assert_passes(self.push())
            self.assertEqual(self.gh_calls(), [])


if __name__ == "__main__":
    unittest.main()
