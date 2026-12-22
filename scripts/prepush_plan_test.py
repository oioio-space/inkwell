"""What the pre-push hook runs (block MQ2, plan docs/plans/2026-12-22-mq2-skip-proven-prepush.md; tests MQ2-1 … MQ2-7).

MQ2-1 … MQ2-4 run the hook for real (.githooks/pre-push as a process) in a temporary clone whose base commit carries
this checkout's tooling (scripts, .githooks, mise.toml, ci.yml, .gitignore, .env.reference), with a fake `gh`
(candidate_run_test.py's), a fake `go list` stream for the netsim selector (INKWELL_AFFECTED_GOLIST, as
scripts/netsim/affected_test.py) and a fake `mise` that logs the task it is asked to run, with INKWELL_PUSHED_SHAS, and
exits 0 (or 1 for the task FAKE_MISE_FAIL names): no test starts the real CI. MQ2-5 and MQ2-6 read the real ci.yml,
the netsim selector and rule G-4's classifier; MQ2-7 runs the `scan:secrets:pushed` task's command with the real
gitleaks.

Contract (plan « Hook and plan »): `prepush_plan.py` reads git's pre-push stdin and prints one task of a closed set
(`ci`, `ci:core`, `ci:publish`), exit 0; the hook narrows `ci` to `ci:core` with the netsim selector on the pushed range,
as today; exit 1 is a refusal (rule G-4); any other outcome (a crash, an unknown task) refuses a push that sends code to
refs/heads/main and runs the full CI otherwise. Row 3 (a push to main proven by a run) prints
`pre-push plan: ci:core (proven by run <id>…)`; no other row says « proven by ».
"""
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import tomllib
import unittest

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent
sys.path.insert(0, str(HERE))
# Modules, not names: a TestCase class imported here would run a second time under this file.
import candidate_push_test as cpt  # noqa: E402 — the bare origin, its clone and the fake gh

FULL = ({"ci"}, {"ci:core"})
# Row 3's line; every other outcome must not claim it.
PROVEN = re.compile(r"pre-push plan: \S+ \(proven by run")
FAKE_MISE = """#!/usr/bin/env bash
echo "$1 $2 shas=${INKWELL_PUSHED_SHAS:-}" >> "$FAKE_MISE_LOG"
[[ -n ${FAKE_MISE_FAIL:-} && $2 == "$FAKE_MISE_FAIL" ]] && exit 1
exit 0
"""
# The files the hook and its scripts read in the clone: the tooling as this checkout has it.
TOOLING = ("scripts", ".githooks", "mise.toml", ".github/workflows/ci.yml", ".gitignore", ".env.reference")
GUARD = '\nif __name__ == "__main__":'


def tracked(paths, root=ROOT):
    """Tracked and untracked, not ignored: the tree a gate checks."""
    out = subprocess.run(["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", *paths],
                         cwd=root, capture_output=True, check=True)
    return sorted({os.fsdecode(p) for p in out.stdout.split(b"\0") if p})


def add_dependency(text, task, dep):
    """mise.toml `text` with `dep` first in the depends list of [tasks."<task>"] (unchanged when there is none)."""
    return re.sub(rf'(\[tasks\."{re.escape(task)}"\][^\[]*?depends = \[)', rf'\g<1>"{dep}", ', text, count=1)


def before_guard(body):
    """An edit that inserts `body` before a script's main guard (the shape of the gate's mutants)."""
    def edit(text):
        assert text.count(GUARD) == 1, "not exactly one main guard"
        return text.replace(GUARD, "\n\n" + body + "\n\n" + GUARD)
    return edit


# candidate_push_test.PrePush's fixture without its tests (PP-*, CG*-*), which run in their own file.
Fixture = type("Fixture", (unittest.TestCase,), {k: v for k, v in vars(cpt.PrePush).items() if not k.startswith("test")})


class Hook(Fixture):
    """A clone whose base commit holds the real tooling, so the hook and its scripts run as on main."""

    def setUp(self, edits=None):
        super().setUp()
        for rel in tracked(TOOLING):
            dest = self.root / rel
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(ROOT / rel, dest)
        for rel, edit in (edits or {}).items():
            p = self.root / rel
            # A script the block has not written yet is left absent: the subtest then fails on its assertion.
            if p.is_file():
                p.write_text(edit(p.read_text()))
        self.commit("tooling")
        cpt.git(self.root, "push", "-q", "--no-verify", "origin", "HEAD:main")
        self.remote = self.head()
        bin_dir = self.tmp / "bin"
        (bin_dir / "mise").write_text(FAKE_MISE)
        (bin_dir / "mise").chmod(0o755)
        # The interpreter running this test, not `which python3`: that can be mise's shim, which needs the real mise.
        (bin_dir / "python3").symlink_to(sys.executable)
        self.mise_log = self.tmp / "mise.log"
        # One package of the netsim's binaries under the clone, so the selector decides without a Go module.
        golist = self.tmp / "golist.json"
        golist.write_text(json.dumps({"Dir": str((self.root / "cmd/x").resolve()), "GoFiles": ["main.go"]}))
        self.env = {**self.env, "FAKE_MISE_LOG": str(self.mise_log), "INKWELL_AFFECTED_GOLIST": str(golist)}
        for name in ("INKWELL_PREPUSH_FULL", "INKWELL_PUSHED_SHAS", "FAKE_MISE_FAIL"):
            self.env.pop(name, None)

    def proven(self):
        """A block with its green run, then its manifest commit and bookkeeping: the tip differs from the run's head
        only by the lot's evidence and PROGRESS.md (the pushes D measured in MQ1)."""
        self.block(lot="L", runs=(7,))
        self.write({"PROGRESS.md": "L done\n"})
        return self.commit("L manifest")

    def hook(self, lines, **env):
        """(process, [(task, pushed shas)]) for one run of the hook."""
        if self.mise_log.exists():
            self.mise_log.unlink()
        out = subprocess.run(["/bin/bash", str(self.root / ".githooks" / "pre-push"), "origin",
                              "https://example.invalid/repo.git"], input=lines, cwd=self.root,
                             env={**self.env, **env}, capture_output=True, text=True, timeout=120)
        log = self.mise_log.read_text().splitlines() if self.mise_log.exists() else []
        return out, [(l.split()[1], l.split("shas=", 1)[1]) for l in log if l.startswith("run ")]

    def main_line(self, tip=None):
        return f"refs/heads/main {tip or self.head()} refs/heads/main {self.remote}\n"

    def assert_full(self, out, runs):
        """The full CI as before MQ2: `ci`, or `ci:core` when the selector skips the netsim for the pushed range, and
        never row 3's claim of a proving run."""
        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        self.assertIn({t for t, _ in runs}, FULL, f"want the full CI, ran {runs}\n{out.stdout}{out.stderr}")
        self.assertNotRegex(out.stdout + out.stderr, PROVEN)

    def assert_refused(self, out, runs):
        self.assertEqual(out.returncode, 1, out.stdout + out.stderr)
        self.assertEqual(runs, [], f"a refused push ran {runs}")

    def fresh(self, edits=None):
        """A new clone for one subtest (the previous one is removed)."""
        self.doCleanups()
        self.setUp(edits=edits)


class PrePushPlan(Hook):
    def test_mq2_1_a_main_push_proven_by_a_run_runs_ci_core(self):
        """MQ2-1 a push to main whose tip is a green run's head plus the lot's evidence and bookkeeping, from a clean
        tree equal to the tip, runs `mise run ci:core` and nothing else (the netsim selector skips on head..tip, though
        the pushed range holds code), and the hook names the run that proved it; when ci:core fails, the push is
        refused."""
        tip = self.proven()
        out, runs = self.hook(self.main_line(tip))
        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        self.assertEqual([t for t, _ in runs], ["ci:core"], f"ran {runs}\n{out.stdout}{out.stderr}")
        self.assertRegex(out.stdout + out.stderr, r"pre-push plan: ci:core \(proven by run 7\b")
        out, runs = self.hook(self.main_line(tip), FAKE_MISE_FAIL="ci:core")
        self.assertEqual(out.returncode, 1, f"a failed ci:core must block the push\n{out.stdout}{out.stderr}")

    def test_mq2_2_any_doubt_runs_the_full_ci(self):
        """MQ2-2 fail closed: each case runs the full CI (`ci` or `ci:core`), never row 3 (« proven by run »)."""
        cases = {
            # G-4 passes because no run is needed, not because a run proved the tree.
            "no run needed": lambda: (self.write({"PROGRESS.md": "bookkeeping only\n"}), self.commit("b"))[1],
            # The tree the readers would check is not the pushed tip.
            "untracked code": lambda: (self.proven(), self.write({"scripts/y.py": "print(9)\n"}))[0],
            "modified tracked file": lambda: (self.proven(), self.write({"PROGRESS.md": "edited after\n"}))[0],
            "tip is not HEAD": lambda: (self.proven(), self.write({"PROGRESS.md": "later\n"}),
                                        self.commit("later bookkeeping"))[0],
            # The switch that forces the full CI (a debugging run; git's own CI keeps one).
            "INKWELL_PREPUSH_FULL=1": self.proven,
        }
        for name, make in cases.items():
            with self.subTest(case=name):
                self.fresh()
                tip = make()
                env = {"INKWELL_PREPUSH_FULL": "1"} if name.startswith("INKWELL") else {}
                self.assert_full(*self.hook(self.main_line(tip), **env))
        with self.subTest(case="two refs pushed"):
            self.fresh()
            tip = self.proven()
            self.assert_full(*self.hook(self.main_line(tip) + f"refs/heads/x {tip} refs/heads/feature {cpt.ZERO}\n"))
        with self.subTest(case="an exempt path becomes a netsim input"):
            # The netsim selector (scripts/netsim/affected.py, CI1) now counts PROGRESS.md as an input: on head..tip it
            # says run, so the run's netsim does not stand for the tip.
            edit = lambda t: t.replace('INPUT_FILES = {"', 'INPUT_FILES = {"PROGRESS.md", "', 1)
            self.fresh(edits={"scripts/netsim/affected.py": edit})
            self.assertIn('{"PROGRESS.md", ', (self.root / "scripts/netsim/affected.py").read_text(), "no edit")
            out, runs = self.hook(self.main_line(self.proven()))
            self.assert_full(out, runs)
            self.assertIn("PROGRESS.md", out.stdout + out.stderr)
        with self.subTest(case="the selector fails on head..tip"):
            # No `go list` stream and no Go module in the clone: the selector cannot decide, so the netsim runs.
            self.fresh()
            del self.env["INKWELL_AFFECTED_GOLIST"]
            self.assert_full(*self.hook(self.main_line(self.proven())))

    def test_mq2_3_a_candidate_push_runs_ci_publish_on_the_pushed_commits(self):
        """MQ2-3 a push whose every code-sending ref is refs/heads/candidate/* runs `mise run ci:publish` (lint:actions
        and gitleaks over the pushed commits, INKWELL_PUSHED_SHAS) and nothing else; a failure refuses the push; a
        candidate ref beside another ref, or with INKWELL_PREPUSH_FULL=1, runs the full CI."""
        tip = self.proven()
        one = f"refs/heads/b {tip} refs/heads/candidate/l {cpt.ZERO}\n"
        out, runs = self.hook(one)
        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        self.assertEqual(runs, [("ci:publish", tip)], f"ran {runs}\n{out.stdout}{out.stderr}")
        out, runs = self.hook(one + f"(delete) {cpt.ZERO} refs/heads/candidate/old {tip}\n")
        self.assertEqual(runs, [("ci:publish", tip)], f"a deletion beside it changes nothing; ran {runs}")
        out, _ = self.hook(one, FAKE_MISE_FAIL="ci:publish")
        self.assertEqual(out.returncode, 1, f"a failed ci:publish must block the push\n{out.stdout}{out.stderr}")
        self.assert_full(*self.hook(one + f"refs/heads/b {tip} refs/heads/feature {cpt.ZERO}\n"))
        self.assert_full(*self.hook(one, INKWELL_PREPUSH_FULL="1"))

    def test_mq2_4_g4_fails_closed(self):
        """MQ2-4 rule G-4 refuses first and fails towards refusal: a code commit after the run, an exception in
        push_verdict, a crash of prepush_plan.py and an unknown task each stop a push to main (exit 1, no mise call);
        the same crash on a candidate push runs the full CI; a push that only deletes refs runs nothing."""
        with self.subTest(case="code after the run"):
            self.fresh()
            self.proven()
            self.write({"scripts/late.py": "print(3)\n"})
            out, runs = self.hook(self.main_line(self.commit("late fix")))
            self.assert_refused(out, runs)
            self.assertRegex(out.stderr, r"scripts/late\.py")
        broken = {
            "push_verdict raises": {"scripts/candidate_run.py": before_guard(
                "def push_verdict(root, local, remote):\n    raise ValueError('MQ2-4 injected')")},
            "prepush_plan.py crashes": {"scripts/prepush_plan.py": lambda t: "raise SystemExit(3)\n" + t},
            "unknown task": {"scripts/prepush_plan.py": before_guard(
                "def plan(root, lines, env):\n    return 'lint', 'MQ2-4 injected'")},
        }
        for name, edits in broken.items():
            with self.subTest(case=name):
                self.fresh(edits=edits)
                tip = self.proven()
                self.assert_refused(*self.hook(self.main_line(tip)))
                if name != "push_verdict raises":
                    self.assert_full(*self.hook(f"refs/heads/b {tip} refs/heads/candidate/l {cpt.ZERO}\n"))
        with self.subTest(case="deletions only"):
            self.fresh()
            out, runs = self.hook(f"(delete) {cpt.ZERO} refs/heads/candidate/a {cpt.ZERO[:-1]}1\n")
            self.assertEqual((out.returncode, runs), (0, []), out.stdout + out.stderr)


def netsim_step_problems(ci_text):
    """Why ci.yml does not run the impaired netsim on every candidate run with its failure failing the job, as a list:
    the job `netsim` has a step whose run is exactly `mise run e2e:netsim:impaired`, with no `if:` on it, no
    `continue-on-error` in the job, and nothing in the step that swallows a failure (standard library only: the job's
    block is the indented text under its key)."""
    m = re.search(r"^  netsim:\n((?:(?:    .*)?\n)+)", ci_text, re.M)
    if not m:
        return ["ci.yml has no job netsim"]
    job = m.group(1)
    steps = re.split(r"^      - ", job, flags=re.M)[1:]
    step = [s for s in steps if re.search(r"^\s*run: mise run e2e:netsim:impaired\s*$", s, re.M)]
    if len(step) != 1:
        return [f"job netsim has {len(step)} steps running `mise run e2e:netsim:impaired`, want 1"]
    bad = []
    if re.search(r"^(?:        )?if:", step[0], re.M):
        bad.append("its step has an if:")
    if "continue-on-error" in job:
        bad.append("job netsim has continue-on-error")
    if re.search(r"\|\|\s*(?:true|:)|set \+e", step[0]):
        bad.append("its step swallows a failure")
    return bad


class NetsimProof(unittest.TestCase):
    def test_mq2_5_the_run_proves_the_netsim(self):
        """MQ2-5 the job `netsim` of ci.yml runs `mise run e2e:netsim:impaired` with no `if:`, no `continue-on-error`
        and no swallowed failure (candidate_run already requires every job of the run to succeed), so a green run ran
        it; each hole, written into a copy of the text, is reported."""
        ci = (ROOT / ".github/workflows/ci.yml").read_text()
        self.assertEqual(netsim_step_problems(ci), [])
        line = "        run: mise run e2e:netsim:impaired\n"
        self.assertIn(line, ci)
        holes = {
            "step if": ci.replace(line, "        if: github.event_name == 'push'\n" + line, 1),
            "continue-on-error": ci.replace(line, line + "        continue-on-error: true\n", 1),
            "swallowed": ci.replace(line, line.rstrip("\n") + " || true\n", 1),
            "dropped": ci.replace(line, "        run: true\n", 1),
        }
        for name, text in holes.items():
            with self.subTest(case=name):
                self.assertNotEqual(text, ci, "the edit did not apply")
                self.assertNotEqual(netsim_step_problems(text), [], name)

    def test_mq2_6_every_exempt_path_is_inert_for_the_netsim(self):
        """MQ2-6 every path rule G-4 lets a tip change after its run (gate.classify: the bookkeeping files, the ledger,
        the lot's gate file and evidence) is inert for the netsim selector (affected.is_input false with no Go package)
        and none is in its INPUT_FILES: the selector's « skip » on head..tip cannot depend on a bookkeeping edit."""
        sys.path.insert(0, str(HERE / "netsim"))
        import affected  # noqa: E402 — scripts/netsim is not a package
        import gate  # noqa: E402
        lot = "L"
        paths = [*gate.BOOKKEEPING, gate.LEDGER, f"gates/{lot}.toml", f"gates/{lot}.json", f"gates/{lot}/GITHUB.md",
                 f"gates/{lot}/SIMPLIFY.md"]
        for path in paths:
            with self.subTest(path=path):
                self.assertNotEqual(gate.classify(path, lot, lambda _: True), "code", f"{path} is not exempt (CG6)")
                self.assertFalse(affected.is_input(path, set(), set()), f"{path} is a netsim input")
                self.assertNotIn(path, affected.INPUT_FILES)


class PushedSecrets(unittest.TestCase):
    def test_mq2_7_gitleaks_scans_exactly_the_pushed_commits(self):
        """MQ2-7 the `scan:secrets:pushed` task's command, run with the real gitleaks in a scratch repository, finds a
        token in a commit that no ref names (the image-pin commit `candidate.sh --image` writes with git commit-tree),
        passes a clean pushed commit, and fails when INKWELL_PUSHED_SHAS is empty (fail closed)."""
        task = tomllib.loads((ROOT / "mise.toml").read_text())["tasks"].get("scan:secrets:pushed", {})
        command = task.get("run")
        self.assertIsInstance(command, str, "mise.toml has no task scan:secrets:pushed with one run line")
        self.assertTrue(shutil.which("gitleaks"), "gitleaks is not on PATH (mise.toml pins it)")
        with tempfile.TemporaryDirectory(prefix="mq2-leaks-") as tmp:
            repo = pathlib.Path(tmp)
            g = lambda *a: subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", *a], cwd=repo,
                                          capture_output=True, text=True, check=True).stdout.strip()
            g("init", "-q")
            (repo / "a.txt").write_text("clean\n")
            g("add", "a.txt")
            g("commit", "-q", "-m", "clean")
            clean = g("rev-parse", "HEAD")
            # Built at run time, so this file holds no token itself; written as objects only, so no ref names the
            # commit, as when the hook runs before candidate.sh pushes its image-pin commit.
            secret = "token = " + "ghp" + "_" + "Zq7Lx2Vb9Nc4Md8Kf1Hs6Jt3Rw5Py0Ue2Ga7Q" + "\n"
            blob = subprocess.run(["git", "hash-object", "-w", "--stdin"], cwd=repo, input=secret, capture_output=True,
                                  text=True, check=True).stdout.strip()
            tree = subprocess.run(["git", "mktree"], cwd=repo, input=f"100644 blob {blob}\ta.txt\n", capture_output=True,
                                  text=True, check=True).stdout.strip()
            leaked = g("commit-tree", tree, "-p", clean, "-m", "pin")
            (repo / "scripts").symlink_to(ROOT / "scripts")
            run = lambda shas: subprocess.run(["bash", "-c", command], cwd=repo, capture_output=True, text=True,
                                              timeout=120, env={**os.environ, "INKWELL_PUSHED_SHAS": shas})
            out = run(leaked)
            self.assertNotEqual(out.returncode, 0, "the unreferenced commit's token was not found\n" + out.stdout + out.stderr)
            out = run(clean)
            self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
            self.assertNotEqual(run("").returncode, 0, "an empty INKWELL_PUSHED_SHAS must fail")


if __name__ == "__main__":
    unittest.main()
