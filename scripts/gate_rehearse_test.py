#!/usr/bin/env python3
"""Block FR1: a gate is frozen only after `gate.py --rehearse` showed it can pass (rule G-5).

Plan: docs/plans/2026-12-21-fr1-freeze-rehearsal.md § 4. Each test builds a throwaway git repository: main holds a fake
scripts/gate-guard.py (refuses when the file `weakened` exists), the block stages its freeze set (the gate T and its
spec test spec.sh), and the witness adds impl.txt, the « implementation » the red criterion reads. The runner is the
working tree's scripts/gate.py (the mutants criterion runs these tests on mutated copies), loaded with rule G-4 off and
fake tool versions: neither is an input here. Each test's docstring starts with the id of the rule it proves.
"""
import fcntl
import hashlib
import importlib.util
import io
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
from unittest import mock

SCRIPTS = pathlib.Path(__file__).resolve().parent
HOOK = SCRIPTS.parent / ".claude/hooks/gate-freeze.sh"
GUARD = ("import pathlib, sys\n"
         "sys.exit(1 if (pathlib.Path(__file__).resolve().parents[1] / 'weakened').exists() else 0)\n")
# The red criterion: red on the base (no impl.txt), green on the witness.
FEATURE = ('[[criteria]]\nid = "feature"\nexpect = "red"\nred_because = "T feature: no impl"\n'
           "command = '''timeout 20 sh spec.sh'''\n")
GUARDS = ('[[criteria]]\nid = "regression"\nexpect = "pass"\ncommand = "timeout 20 true"\n')
GITHUB = ('[[criteria]]\nid = "github"\nexpect = "after-candidate"\n'
          "command = '''timeout 20 sh -c \"echo no run line; exit 1\"'''\n")
SPEC = 'test -f impl.txt || { echo "T feature: no impl"; exit 1; }\n'
# The virtual clock (block FR1b, rule TB1: a duration the tests reason about is never real time; plan
# docs/plans/2026-12-22-fr1b-rehearsal-test-clock.md). The runner reads it as gate.clock and gate.wall; a criterion
# spends virtual seconds with `tick`, on PATH, which never sleeps: a run's time is exactly its ticks, whatever the
# machine's load. `tick --hold` (a heavy.sh slot wait) does not advance the clock itself: it leaves the advance
# pending, and the fixture applies it at the first read of the runner's next deadline check (a read made while
# run_until handles its poll's TimeoutExpired, the first for that TimeoutExpired object), just after the read returns:
# the check's second read sees the new time. An advance left pending between a check's two reads waits for the next
# check's first read. So every held wait meets the worst interleaving of a clock that jumps, on every run (plan § 3).
# The wait stays open until the runner has read gate.clock three more times after the advance: two whole (clock, end)
# pairs, one of them a check made on the advanced time, which may stop the run, and the third read starts after it.
# Real time bounds only liveness: `--hold` and `--barrier` give up after 5 s (a runner that never checks its deadline
# during a slot wait fails there).
TICK = r"""#!/usr/bin/env python3
import fcntl, os, pathlib, sys, time
d = pathlib.Path(os.environ["FAKE_CLOCK"])
def read(name):
    return int((d / name).read_text())
def wait_for(ready, what):
    give_up = time.monotonic() + 5
    while not ready():
        if time.monotonic() > give_up:
            sys.exit(f"tick: {what} never came")
        time.sleep(0.005)
args = sys.argv[1:]
if args == ["--now"]:
    print(read("vclock"))
elif args[0] == "--barrier":
    path, n = pathlib.Path(args[1]), int(args[2])
    wait_for(lambda: path.read_text().count("queued ") >= n, f"{n} queued heavy.sh")
else:
    us = round(float(args[0]) * 1e6)
    with (d / "lock").open("w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        now = read("vclock")
        base = int(args[args.index("--from") + 1]) if "--from" in args else now
        target = max(now, base + us)
        name = "pending" if "--hold" in args else "vclock"
        (d / f"{name}.tmp").write_text(str(target))
        os.replace(d / f"{name}.tmp", d / name)
    if "--hold" in args:
        wait_for(lambda: not (d / "pending").exists(), "the runner's deadline check")
        seen = read("polls")
        wait_for(lambda: read("polls") >= seen + 3, "the runner's next deadline check")
"""
# A heavy.sh that queues HEAVY_FAKE_WAIT virtual seconds (60 by default) from the time it queued, appends them to the
# wait file as scripts/heavy.sh does (`queued <pid> <epoch µs>` first, then `<pid> <seconds>`) and hides that file
# from its child, then runs `[--timeout N] cmd…`. HEAVY_FAKE_PEERS=n: its wait starts once n heavy.sh have queued
# (concurrent waits overlap); HEAVY_FAKE_HOLD=1: the wait stays open until the runner checked its deadline.
HEAVY = ('#!/bin/sh\nw=${HEAVY_FAKE_WAIT:-60}\nf=$INKWELL_HEAVY_WAIT_FILE\nunset INKWELL_HEAVY_WAIT_FILE\n'
         'q=$(tick --now)\n[ -z "$f" ] || echo "queued $$ $q" >> "$f"\n'
         '[ -z "$HEAVY_FAKE_PEERS" ] || tick --barrier "$f" "$HEAVY_FAKE_PEERS" || exit 1\n'
         'tick "$w" --from "$q" ${HEAVY_FAKE_HOLD:+--hold} || exit 1\n[ -z "$f" ] || echo "$$ $w" >> "$f"\n'
         'if [ "$1" = --timeout ]; then n=$2; shift 2; exec timeout "$n" "$@"; fi\nexec "$@"\n')


def git(root, *args, check=True):
    return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", *args],
                          cwd=root, check=check, capture_output=True, text=True).stdout.strip()


def criterion(cid, command, expect="pass", extra=""):
    return f'[[criteria]]\nid = "{cid}"\nexpect = "{expect}"\ncommand = {json.dumps(command)}\n{extra}'


class Rehearsal(unittest.TestCase):
    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="gate-rehearse-"))
        self.addCleanup(shutil.rmtree, self.tmp, True)
        self.root = self.tmp / "repo"
        (self.root / "scripts").mkdir(parents=True)
        (self.root / "gates").mkdir()
        (self.root / "scripts/gate-guard.py").write_text(GUARD)
        (self.root / "heavy.sh").write_text(HEAVY)
        (self.root / "heavy.sh").chmod(0o755)
        self.count_dir = self.tmp / "counts"
        self.count_dir.mkdir()
        (self.root / ".gitignore").write_text("/weakened\n/mise.local.toml\n/gates/*/*\n!/gates/*/*.md\n")
        (self.root / "src.txt").write_text("v1\n")
        git(self.root, "init", "-q", "-b", "main")
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "-m", "base")
        self.main = git(self.root, "rev-parse", "HEAD")
        git(self.root, "checkout", "-q", "-b", "T")
        env = {k: v for k, v in os.environ.items() if not k.startswith(("INKWELL_", "GIT_"))}
        env["XDG_CACHE_HOME"] = str(self.tmp / "cache")
        self.clock_dir = self.tmp / "clock"
        self.clock_dir.mkdir()
        (self.clock_dir / "tick").write_text(TICK)
        (self.clock_dir / "tick").chmod(0o755)
        (self.clock_dir / "vclock").write_text(str(10**15))
        (self.clock_dir / "polls").write_text("0")
        self.polls = 0
        self.check = None  # the TimeoutExpired of the deadline check being made (now())
        env["FAKE_CLOCK"] = str(self.clock_dir)
        env["PATH"] = f"{self.clock_dir}{os.pathsep}{env.get('PATH', os.defpath)}"
        patcher = mock.patch.dict(os.environ, env, clear=True)
        patcher.start()
        self.addCleanup(patcher.stop)
        self.gate = self.load()

    def load(self):
        spec = importlib.util.spec_from_file_location("gate_rehearse_under_test", SCRIPTS / "gate.py")
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        module.candidate_problem = lambda lot, config, root: None
        module.version = lambda command: "fake " + command
        module.FREEZE_RULE_BASE = self.main
        module.clock, module.wall = self.clock, self.wall
        module.EXTENSION_POLL_SECONDS = 0.01  # how often the runner looks, never what it decides
        return module

    def now(self):
        """The virtual time, in seconds. At a deadline check's first read (the first read while run_until handles a
        given poll timeout), a held advance lands just after this read: the check's other read sees the new time.
        Never at its second read: both reads would see the old time and the check would miss the window."""
        value = int((self.clock_dir / "vclock").read_text())
        pending = self.clock_dir / "pending"
        timeout = sys.exc_info()[1]
        first = isinstance(timeout, subprocess.TimeoutExpired) and timeout is not self.check
        if first:
            self.check = timeout  # held, so its identity is never reused by another check's timeout
        if first and pending.exists():
            with (self.clock_dir / "lock").open("w") as lock:
                fcntl.flock(lock, fcntl.LOCK_EX)
                target = max(int((self.clock_dir / "vclock").read_text()), int(pending.read_text()))
                (self.clock_dir / "vclock.tmp").write_text(str(target))
                os.replace(self.clock_dir / "vclock.tmp", self.clock_dir / "vclock")
                pending.unlink()
        return value / 1e6

    def wall(self):
        return self.now()

    def clock(self):
        """The virtual time, each read counted for `tick --hold`."""
        self.polls += 1
        (self.clock_dir / "polls.tmp").write_text(str(self.polls))
        os.replace(self.clock_dir / "polls.tmp", self.clock_dir / "polls")
        return self.now()

    # The block's steps.
    def freeze(self, criteria=FEATURE + GUARDS + GITHUB, extra=None, minutes=30):
        (self.root / "gates/T").mkdir(exist_ok=True)
        (self.root / "gates/T.toml").write_text(f"max_minutes = {minutes}\n" + criteria)
        (self.root / "spec.sh").write_text(SPEC)
        for path, text in (extra or {}).items():
            (self.root / path).parent.mkdir(parents=True, exist_ok=True)
            (self.root / path).write_text(text)
        git(self.root, "add", "-A")

    def witness(self):
        (self.root / "impl.txt").write_text("done\n")

    def rehearse(self, at=None):
        out = io.StringIO()
        code = self.gate.rehearse("T", self.root, at=at, stream=out)
        return code, out.getvalue()

    def record(self):
        return self.gate.read_rehearsal(self.root / "gates/T/REHEARSAL.md")

    def findings(self):
        return self.record()["findings"]

    def g5(self):
        return self.gate.freeze_problem("T", self.config(), self.root)

    def config(self):
        return tomllib.loads((self.root / "gates/T.toml").read_text())

    def counts(self):
        return {p.name: len(p.read_text().splitlines()) for p in self.count_dir.iterdir()}

    def count(self, cid, then=""):
        """A command that counts its runs outside both trees."""
        return f"timeout 20 sh -c 'echo x >> {self.count_dir}/{cid}{then}'"

    def assert_finding(self, pattern):
        self.assertTrue(any(re.search(pattern, f) for f in self.findings()), (pattern, self.findings()))

    def assert_no_finding(self, pattern=".*"):
        self.assertFalse([f for f in self.findings() if re.search(pattern, f)])

    def green(self):
        """A clean rehearsal: the default gate, its witness."""
        self.freeze()
        self.witness()
        code, out = self.rehearse()
        self.assertEqual(code, 0, out)
        return out

    # The base half's verdict.
    def test_expected_pass_red(self):
        """FR1-1 an expected pass red on the base (K3: a too-short internal timeout, DEP4's shape) is a finding."""
        self.freeze(FEATURE + criterion("tests", "timeout 20 timeout 0.2 sleep 3"))
        self.witness()
        self.rehearse()
        self.assert_finding(r"^tests: expected pass, exit 124 on the base")

    def test_red_for_another_reason(self):
        """FR1-2 a red whose log misses red_because (K2: a missing directory, WC1g's shape) is a finding."""
        self.freeze(criterion("walk", "timeout 20 ls walk-out/", "red", 'red_because = "failed on a 1 s step bound"\n'))
        self.rehearse()
        self.assert_finding(r"^walk: red on the base, but its log does not match red_because")

    def test_red_killed_at_cap(self):
        """FR1-3 a red killed at its cap (K4) is a finding, even when its log matches red_because."""
        self.freeze(criterion("slow", "echo slow start; timeout 1 sleep 5", "red", 'red_because = "slow start"\n'))
        self.rehearse()
        self.assert_finding(r"^slow: expected red, killed at its cap on the base \(exit 124\)")

    def test_runner_problem(self):
        """FR1-4 a green exclusive run that never took the heavy lock is a runner problem, so a finding."""
        self.freeze(criterion("bench", "timeout 20 true || ./heavy.sh --exclusive --timeout 20 true", extra="exclusive = true\n"))
        self.rehearse()
        self.assert_finding(r"^bench: runner problem on the base: .*exclusive heavy lock")

    def test_nothing_measured(self):
        """FR1-4b an exclusive red that stops before any heavy.sh call measured nothing: no runner problem (TY1), nor
        with an exclusive record; a record without the lock is a finding whatever the exit."""
        record = """echo '{"criterion":"e2e","exclusive":%s}' >> "$INKWELL_PERF_OUT/exclusive.jsonl"; """
        red = ("timeout 20 sh -c 'test -f impl.txt || { echo no scenario; exit 1; }'"
               " && ./heavy.sh --exclusive --timeout 20 true")
        for step in ("", record % "true"):
            self.freeze(criterion("e2e", step + red, "red", 'exclusive = true\nred_because = "no scenario"\n'))
            self.rehearse()
            self.assert_no_finding(r"^e2e:")
        self.freeze(criterion("e2e", record % "false" + red, "red",
                              'exclusive = true\nred_because = "no scenario"\n'))
        self.rehearse()
        self.assert_finding(r"^e2e: runner problem on the base: .*exclusive heavy lock")

    def test_never_takes_the_lock(self):
        """FR1-4c an exclusive red whose command never calls heavy.sh (E2E4f2's shape, red for want of the scenario) is
        a runner problem on the base."""
        red = "timeout 20 sh -c 'test -f impl.txt || { echo no scenario; exit 1; }'"
        self.freeze(criterion("e2e", red, "red", 'exclusive = true\nred_because = "no scenario"\n'))
        self.witness()
        self.rehearse()
        self.assert_finding(r"^e2e: runner problem on the base: .*exclusive heavy lock")

    def test_required_witness(self):
        """FR1-5 a required criterion not green on the witness is a finding; after-candidate is not run there."""
        self.freeze()
        self.rehearse()  # no impl.txt: the witness is the base
        self.assert_finding(r"^feature: required on the witness, exit 1")
        self.assertNotIn(("witness", "github"), {(r["phase"], r["id"]) for r in self.record()["results"]})
        self.assertIn(("base", "github"), {(r["phase"], r["id"]) for r in self.record()["results"]})

    def test_caps(self):
        """FR1-6 a green run past cap / 1.5 is a finding, its heavy.sh slot wait (read from the run's wait file, never
        from its output) left out only when every cap is heavy.sh's own --timeout (an outer, a mixed or another tool's
        --timeout counts it); concurrent waits count once (their union); a wait longer than the run is a finding; a
        criterion green in neither half is noted unmeasured."""
        self.freeze(FEATURE + criterion("close", "timeout 120 tick 90")
                    + criterion("queued", "./heavy.sh --timeout 120 tick 40")
                    + criterion("outer", "timeout 120 ./heavy.sh tick 40")
                    + criterion("mixed", "timeout 30 true && ./heavy.sh --timeout 60 tick 30")
                    + criterion("output", "./heavy.sh --timeout 120 sh -c 'echo heavy-wait=500 >&2; tick 90'")
                    + criterion("forged", """timeout 20 sh -c 'echo "queued 1 0" >> "$INKWELL_HEAVY_WAIT_FILE"; """
                                          """echo "1 900" >> "$INKWELL_HEAVY_WAIT_FILE"'""")
                    + criterion("foreign", "true --timeout 30 && ./heavy.sh --timeout 60 tick 30")
                    + criterion("parallel", "export HEAVY_FAKE_PEERS=2; ./heavy.sh --timeout 100 true & "
                                            "./heavy.sh --timeout 100 true; wait"))
        self.rehearse()
        self.assert_finding(r"^close: green in 90\.0 s on the base, past cap / 1\.5 \(120 s\)$")
        self.assert_no_finding(r"^queued:")
        self.assert_finding(r"^outer: green in 100\.0 s on the base, past cap / 1\.5 \(120 s\)$")
        self.assert_finding(r"^mixed: green in 90\.0 s on the base, past cap / 1\.5 \(90 s\)$")
        self.assert_finding(r"^output: green in 90\.0 s on the base, past cap / 1\.5 \(120 s\)$")
        self.assert_no_finding(r"^output: a slot wait")
        self.assert_finding(r"^forged: a slot wait of 900\.0 s recorded for a 0\.0 s run on the base$")
        self.assert_finding(r"^foreign: green in 90\.0 s on the base, past cap / 1\.5 \(90 s\)$")
        self.assert_no_finding(r"^parallel:")
        self.assertIn("feature: unmeasured (green in neither half)", self.record()["notes"])

    def test_fail_independent(self):
        """FR1-7 every criterion runs after a failing one, in both halves; the phase deadline (max_minutes) counts work
        only: it moves by the heavy.sh slot waits, those of earlier runs and the one a run is in, up to max_minutes of
        waits: past that the phase stops on a set-up problem (slot-starved), never a criterion finding, and its result
        is never reused."""
        self.freeze(criterion("first", "timeout 20 false") + criterion("second", self.count("second")))
        self.rehearse()
        self.assertEqual(self.counts(), {"second": 2})
        self.assert_finding(r"^first: expected pass")
        # 180 s allowed: w works 70 s, then a waits 130 s (past the 110 s of work budget left, its advance landing
        # inside a deadline check) and b 40 s, past the deadline unless a's wait moved it: 170 s of waits.
        queued = lambda cid, wait: criterion(cid, f"HEAVY_FAKE_WAIT={wait} HEAVY_FAKE_HOLD=1 "
                                                  "./heavy.sh --timeout 20 true")
        self.freeze(criterion("w", "timeout 120 tick 70") + queued("a", 130) + queued("b", 40), minutes=3)
        self.rehearse()
        self.assert_no_finding()
        # 30 s allowed, a waits 80 s: credited 30 s, it is stopped in the queue; the phase stops before b.
        self.freeze(criterion("a", "HEAVY_FAKE_WAIT=80 HEAVY_FAKE_HOLD=1 ./heavy.sh --timeout 20 "
                                   f"sh -c 'echo x >> {self.count_dir}/a'")
                    + criterion("b", self.count("b")), minutes=0.5)
        for _ in range(2):
            out = self.rehearse()[1]
            self.assertNotIn("a reused", out)
            self.assert_finding(r"^set-up \(base, at a\): slot-starved: waited 80\.0 s for a heavy slot; "
                                r"rehearse again$")
            self.assert_no_finding(r"^(a|b):")
        self.assertNotIn("a", self.counts())
        self.assertNotIn("b", self.counts())

    # The record's binding.
    def test_freeze_delta(self):
        """FR1-8 D comes from the index against HEAD, exempt paths out, the toml in; G-5 refuses a changed D path and
        accepts changed notes and bookkeeping."""
        self.freeze(extra={"gates/T/FREEZE.md": "notes\n", "PROGRESS.md": "T frozen\n"})
        self.witness()
        self.assertEqual(self.rehearse()[0], 0)
        self.assertEqual(sorted(self.record()["delta"]), ["gates/T.toml", "spec.sh"])
        for path in ("gates/T/FREEZE.md", "PROGRESS.md"):
            (self.root / path).write_text("changed\n")
            git(self.root, "add", path)
        self.assertIsNone(self.g5())
        (self.root / "spec.sh").write_text(SPEC + "# stubbed\n")
        git(self.root, "add", "spec.sh")
        self.assertRegex(self.g5() or "", r"freeze delta changed since the rehearsal \(spec\.sh\)")

    def test_rule_base_exemption(self):
        """FR1-9 G-5 exempts a gate present at FREEZE_RULE_BASE only, and fails closed when that commit is missing."""
        git(self.root, "checkout", "-q", "main")
        (self.root / "gates/OLD.toml").write_text("max_minutes = 1\n" + GUARDS)
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "-m", "old gate")
        self.gate.FREEZE_RULE_BASE = git(self.root, "rev-parse", "HEAD")
        self.assertIsNone(self.gate.freeze_problem("OLD", {"criteria": []}, self.root))
        self.freeze()
        self.assertRegex(self.g5() or "", r"gates/T/REHEARSAL\.md is missing or unreadable")
        self.gate.FREEZE_RULE_BASE = "0" * 40
        self.assertRegex(self.gate.freeze_problem("OLD", {"criteria": []}, self.root) or "",
                         r"cannot apply rule G-5: commit 000000000000")

    def test_base_tree(self):
        """FR1-10 the base half runs on B + D outside the worktree (main pinned to B, ignored inputs copied, set-up in
        the base tree) and leaves the worktree byte-identical."""
        self.gate.REHEARSE_SETUP = (("spec.sh", ".", "echo set up > setup-ran"),)
        (self.root / "mise.local.toml").write_text("[env]\n")
        probe = ("timeout 20 sh -c 'test \"$(git rev-parse main)\" = \"$(git rev-parse HEAD^)\" && test -f spec.sh "
                 f"&& test -f mise.local.toml && test -f setup-ran && ! test -f impl.txt && pwd > {self.count_dir}/where'")
        self.freeze(FEATURE + criterion("tree", probe, extra='witness = "deferred"\n'))
        self.witness()
        before = (self.gate.candidate_digest(self.root, "T", ("gates/T/REHEARSAL.md",)), git(self.root, "status", "--porcelain", "--untracked-files=all"))
        self.rehearse()
        self.assert_no_finding(r"^tree: (expected|runner)")
        self.assertTrue((self.count_dir / "where").is_file(), self.findings())
        where = pathlib.Path((self.count_dir / "where").read_text().strip())
        self.assertNotIn(self.root.resolve(), [where, *where.parents])
        self.assertFalse((self.root / "setup-ran").exists())
        after = (self.gate.candidate_digest(self.root, "T", ("gates/T/REHEARSAL.md",)), git(self.root, "status", "--porcelain", "--untracked-files=all"))
        self.assertEqual(before[0], after[0])
        self.assertEqual(sorted(after[1].splitlines()), sorted(before[1].splitlines() + ["?? gates/T/REHEARSAL.md"]))

    def test_check_freeze(self):
        """FR1-11 the pre-commit check refuses a staged gate without a matching record, and accepts a rehearsed one."""
        self.freeze()
        self.witness()
        out = io.StringIO()
        self.assertEqual(self.gate.check_freeze(self.root, out), 1)
        self.assertIn("gate.py --check-freeze: gates/T/REHEARSAL.md is missing", out.getvalue())
        self.assertEqual(self.rehearse()[0], 0)
        self.assertEqual(self.gate.check_freeze(self.root, io.StringIO()), 0)

    def test_harness_class(self):
        """FR1-12 a red base log of the harness class (Traceback, exit 127) is reported for review."""
        crash = "timeout 20 python3 -c 'import module_that_is_missing'"
        self.freeze(criterion("crash", crash, "red", 'red_because = "ModuleNotFoundError"\n')
                    + criterion("absent", "timeout 20 command-that-is-missing", "red", 'red_because = "not found"\n'))
        self.rehearse()
        notes = self.record()["notes"]
        self.assertIn("crash: harness error class in a red base log, for review", notes)
        self.assertIn("absent: harness error class in a red base log, for review", notes)

    def test_record_recomputed(self):
        """FR1-13 G-5 recomputes from the logs and refuses the mistakes it targets: a hand-typed record without logs, a
        log edited after the run while the record keeps its hash, a green status over a red log, a trailer key that
        does not recompute, a record copied to another lot; a real rehearsal's record passes. A forgery written on
        purpose (an edited log with its hash updated too) is out of scope (plan § 4.9)."""
        self.green()
        self.assertIsNone(self.g5())
        (self.root / "gates/V").mkdir()
        shutil.copy(self.root / "gates/T.toml", self.root / "gates/V.toml")
        shutil.copy(self.root / "gates/T/REHEARSAL.md", self.root / "gates/V/REHEARSAL.md")
        git(self.root, "add", "gates/V.toml")
        self.assertRegex(self.gate.freeze_problem("V", self.config(), self.root) or "",
                         r"gates/V/REHEARSAL\.md is missing or unreadable")
        git(self.root, "rm", "-q", "--cached", "gates/V.toml")
        path = self.root / "gates/T/REHEARSAL.md"
        real, record = path.read_text(), self.record()
        logs = self.gate.rehearse_logs(self.root, "T")
        result = next(r for r in record["results"] if (r["phase"], r["id"]) == ("base", "regression"))
        log = logs / f"{result['key']}.log"
        original = log.read_bytes()

        def rewrite(**changes):
            path.write_text(real.replace(json.dumps(record, indent=2, sort_keys=True),
                                         json.dumps(dict(record, **changes), indent=2, sort_keys=True)))
        # A hand-typed record: no logs behind its keys.
        rewrite(results=[dict(r, key="f" * 64) for r in record["results"]])
        self.assertRegex(self.g5() or "", r"rehearsal log f{64}\.log is missing")
        # A log changed after the run, the record keeping its hash: refused.
        path.write_text(real)
        log.write_bytes(original.replace(b"exit=0", b"exit=1"))
        self.assertRegex(self.g5() or "", r"changed after the rehearsal")
        # Updating the record's hash as well is the deliberate act of plan § 4.9: G-5 then reads the edited log, here
        # made red, so the recomputed verdict refuses it (an edit toward green would pass: out of scope).
        forged = [dict(r, log_sha256=hashlib.sha256(log.read_bytes()).hexdigest()) if r is result or r == result else r
                  for r in record["results"]]
        rewrite(results=forged)
        self.assertRegex(self.g5() or "", r"regression: expected pass, exit 1 on the base")
        # A trailer whose key is not the recomputed one.
        log.write_bytes(original.replace(result["key"].encode(), b"e" * 64))
        rewrite(results=[dict(r, log_sha256=hashlib.sha256(log.read_bytes()).hexdigest()) if r == result else r
                         for r in record["results"]])
        self.assertRegex(self.g5() or "", r"base/regression: its key does not recompute")
        log.write_bytes(original)
        path.write_text(real)
        self.assertIsNone(self.g5())

    # What the tool checks before any criterion (block GI1).
    def stops_before_the_criteria(self, check):
        """A rehearsal whose logged check `check` fails: no criterion runs, its finding is the only one, G-5 refuses."""
        code, out = self.rehearse()
        self.assertEqual(code, 1, out)
        self.assertEqual(self.counts(), {}, out)
        self.assertEqual(len(self.findings()), 1, self.findings())
        self.assert_finding(rf"^witness: {check} failed")
        self.assertNotRegex(out, "not rehearsed|required on the witness")
        self.assertRegex(self.g5() or "", rf"has findings: witness: {check} failed")
        return out

    def test_a_failed_guard_stops_before_the_criteria(self):
        """GI1-8 a failed guard or freeze delta stops the rehearsal before any criterion, whatever an earlier rehearsal
        logged; with passing checks the criteria run and a missing result is still a finding."""
        self.freeze(criterion("feature", self.count("feature")))
        (self.root / "weakened").write_text("")
        self.stops_before_the_criteria("gate-guard")
        (self.root / "weakened").unlink()
        (self.root / "spec.sh").write_text(SPEC + "# stubbed\n")
        self.stops_before_the_criteria("freeze-delta")
        (self.root / "spec.sh").write_text(SPEC)
        code, out = self.rehearse()
        self.assertEqual((code, self.counts()), (0, {"feature": 2}), out)
        record = self.record()
        record["results"] = [r for r in record["results"] if (r["phase"], r["id"]) != ("base", "feature")]
        self.gate.write_rehearsal(self.root / "gates/T/REHEARSAL.md", record)
        self.assertRegex(self.g5() or "", "feature: not rehearsed on the base")
        (self.count_dir / "feature").unlink()
        (self.root / "weakened").write_text("")
        self.stops_before_the_criteria("gate-guard")  # the logs of the green run are not read

    def test_guard_findings_are_printed_whole(self):
        """GI1-9 each failing line of the guard is printed whole, with its 64-character id."""
        lines = [f"{c * 64}: scripts/{'a_rather_long_directory_name/' * 4}{c}_tool.py: gate dependency changed"
                 for c in "abc"]
        guard = f"import sys\nprint('OVERRIDE ' + 'f' * 64 + ' covered')\nprint({chr(10).join(lines)!r})\nsys.exit(1)\n"
        self.freeze(extra={"scripts/gate-guard.py": guard})
        out = self.stops_before_the_criteria("gate-guard")
        for line in lines:
            self.assertIn(line, out)
            self.assertIn(line, self.findings()[0])
        self.assertNotIn("covered", out)

    def fake_yamlfmt(self):
        """A yamlfmt that rejects a file holding BAD, first on PATH."""
        tool = self.clock_dir / "yamlfmt"
        tool.write_text('#!/bin/sh\nshift\nif grep -rl BAD "$@"; then echo "formatting differs"; exit 1; fi\n')
        tool.chmod(0o755)
        return tool

    def test_a_yaml_lint_failure_stops_before_the_criteria(self):
        """GI1-10 a badly formatted workflow, or no yamlfmt, is a finding before any criterion; the verdict is logged
        and recomputed by G-5, apart from `results` so that a runner predating it reads the record; a record without it
        stands; the paths are those of `lint:yaml`."""
        task = tomllib.loads((SCRIPTS.parent / "mise.toml").read_text())["tasks"]["lint:yaml"]["run"]
        self.assertEqual(task, "yamlfmt -lint " + " ".join(self.gate.YAML_LINT_PATHS))
        tool = self.fake_yamlfmt()
        workflow = ".github/workflows/ci.yml"
        self.freeze(criterion("feature", self.count("feature")), extra={workflow: "BAD: 1\n"})
        self.assertIn("formatting differs", self.stops_before_the_criteria("yaml-lint"))
        tool.unlink()
        (self.root / workflow).write_text("on: push\n")
        git(self.root, "add", "-A")
        with mock.patch.dict(os.environ, {"PATH": f"{self.clock_dir}{os.pathsep}/usr/bin{os.pathsep}/bin"}):
            self.assertIsNone(shutil.which("yamlfmt"), "the test needs a PATH without yamlfmt")
            self.assertIn("yamlfmt is not on PATH", self.stops_before_the_criteria("yaml-lint"))
        self.fake_yamlfmt()
        code, out = self.rehearse()
        self.assertEqual((code, self.counts()), (0, {"feature": 2}), out)
        record = self.record()
        self.assertNotIn("yaml-lint", {r["id"] for r in record["results"]})
        log = self.gate.rehearse_logs(self.root, "T") / f"{record['yaml_lint']['key']}.log"
        log.write_bytes(log.read_bytes().replace(b"exit=0", b"exit=1"))
        self.assertRegex(self.g5() or "", "changed after the rehearsal")
        del record["yaml_lint"]
        self.gate.write_rehearsal(self.root / "gates/T/REHEARSAL.md", record)
        self.assertIsNone(self.g5())

    def test_hook(self):
        """FR1-14 gate-freeze.sh refuses hand writes of the record and the logs, and lets the tool and notes through."""
        def hook(payload):
            env = dict(os.environ, CLAUDE_PROJECT_DIR=str(self.root))
            return subprocess.run(["bash", str(HOOK)], input=json.dumps(payload), cwd=self.root, env=env,
                                  capture_output=True, text=True).returncode
        refused = [{"tool_name": "Write", "tool_input": {"file_path": str(self.root / "gates/T/REHEARSAL.md")}},
                   {"tool_name": "Edit", "tool_input": {"file_path": "gates/T/REHEARSAL.md"}}]
        refused += [{"tool_name": "Bash", "tool_input": {"command": c}} for c in (
            "echo '{}' > gates/T/REHEARSAL.md", "tee .git/inkwell-rehearse/T/x.log < forged",
            "cp forged .git/inkwell-rehearse/T/x.log", "mv forged gates/T/REHEARSAL.md")]
        allowed = [{"tool_name": "Bash", "tool_input": {"command": "python3 scripts/gate.py --rehearse T"}},
                   {"tool_name": "Write", "tool_input": {"file_path": str(self.root / "gates/T/FREEZE.md")}},
                   {"tool_name": "Bash", "tool_input": {"command": "cat gates/T/REHEARSAL.md"}}]
        self.assertEqual([hook(p) for p in refused], [2] * len(refused))
        self.assertEqual([hook(p) for p in allowed], [0] * len(allowed))

    def test_reasons(self):
        """FR1-15 a red_because matching the empty string is a finding; an after-candidate criterion is judged on the
        base for executability only."""
        self.freeze("".join(criterion(f"r{i}", "timeout 20 false", "red", f"red_because = {json.dumps(r)}\n")
                            for i, r in enumerate(("", ".*", "x?")))
                    + criterion("late", "timeout 20 false", "after-candidate")
                    + criterion("broken", "timeout 20 command-that-is-missing", "after-candidate"))
        self.rehearse()
        for i in range(3):
            self.assert_finding(rf"^r{i}: red_because .* matches the empty string")
        self.assert_no_finding(r"^late:")
        self.assert_finding(r"^broken: not executable on the base \(exit 127\)")

    def test_deferral(self):
        """FR1-16 one witness rule for pass and red: required up to 600 s of caps, deferred above only with a reason
        and REVIEW.md naming it with the toml's SHA prefix; exclusive criteria are never witnessed."""
        long = "timeout 700 sh spec.sh"
        cases = {"short": (criterion("x", "timeout 600 true", extra='witness = "deferred"\nwitness_reason = "r"\n'),
                           r"^x: deferred from the witness with caps of 600 s"),
                 "reason": (criterion("x", long, "red", 'red_because = "no impl"\nwitness = "deferred"\n'),
                            r"^x: deferred from the witness without a witness_reason")}
        for name, (text, pattern) in cases.items():
            with self.subTest(name):
                self.freeze(text)
                (self.root / "gates/T/REVIEW.md").write_text("x\n")
                self.rehearse()
                self.assert_finding(pattern)
        deferred = criterion("x", long, "red", 'red_because = "no impl"\nwitness = "deferred"\nwitness_reason = "r"\n')
        self.freeze(deferred + criterion("bench", "timeout 20 true || ./heavy.sh --exclusive --timeout 20 true", extra="exclusive = true\n"))
        sha = hashlib.sha256((self.root / "gates/T.toml").read_bytes()).hexdigest()
        for review in ("x deferred\n", f"{sha[:12]} reviewed\n"):
            with self.subTest(review=review):
                (self.root / "gates/T/REVIEW.md").write_text(review)
                self.rehearse()
                self.assert_finding(r"^x: deferred, but gates/T/REVIEW\.md does not name it")
        (self.root / "gates/T/REVIEW.md").write_text(f"Toml {sha[:12]}: x deferred.\n")
        self.rehearse()
        self.assert_no_finding(r"^x:")
        ran = {(r["phase"], r["id"]) for r in self.record()["results"]}
        self.assertNotIn(("witness", "x"), ran)
        self.assertNotIn(("witness", "bench"), ran)

    def test_witness_constraint(self):
        """FR1-17 a D path changed in the witness (a spec test stubbed) and a gate-guard refusal are findings."""
        self.freeze()
        self.witness()
        (self.root / "spec.sh").write_text("exit 0\n")
        self.rehearse()
        self.assert_finding(r"^witness: freeze-delta failed \(spec\.sh: 100644 \w+ in the witness")
        (self.root / "spec.sh").write_text(SPEC)
        (self.root / "weakened").write_text("")
        self.rehearse()
        self.assert_finding(r"^witness: gate-guard failed")
        self.assert_no_finding(r"freeze-delta")

    def test_reuse(self):
        """FR1-18 reuse: unchanged keys rerun nothing; a result with a finding always reruns; a changed command reruns
        it and every later criterion, not the earlier ones; a changed runner or tool version reruns all."""
        count = lambda cid: criterion(cid, self.count(cid))
        self.freeze(count("a") + count("b") + count("c"))
        self.rehearse()
        self.assertEqual(self.counts(), {"a": 2, "b": 2, "c": 2})
        self.rehearse()
        self.assertEqual(self.counts(), {"a": 2, "b": 2, "c": 2})
        self.freeze(count("a") + criterion("b", self.count("b", "; true")) + count("c"))
        self.rehearse()
        self.assertEqual(self.counts(), {"a": 2, "b": 4, "c": 4})
        self.gate.version = lambda command: "newer " + command
        self.rehearse()
        self.assertEqual(self.counts(), {"a": 4, "b": 6, "c": 6})
        context = self.gate.resume_context
        self.gate.resume_context = lambda root: dict(context(root), runner={"gate.py": "0" * 64})
        self.rehearse()
        self.assertEqual(self.counts(), {"a": 6, "b": 8, "c": 8})
        self.gate.resume_context = context
        self.freeze(count("p") + criterion("f", self.count("f", "; exit 1")))
        self.rehearse()
        self.rehearse()
        self.assertEqual({k: v for k, v in self.counts().items() if k in "pf"}, {"p": 2, "f": 4})

    def test_rebase_and_at(self):
        """FR1-19 D equality is the binding: after a rebase onto a later main the record holds; a D path changed by the
        rebase is refused; `--at F` rehearses a past freeze commit with B = F's parent and D = D(F)."""
        self.green()
        git(self.root, "commit", "-q", "-m", "freeze T")
        freeze = git(self.root, "rev-parse", "HEAD")
        self.assertIsNone(self.g5())
        git(self.root, "checkout", "-q", "main")
        (self.root / "src.txt").write_text("v2\n")
        git(self.root, "commit", "-q", "-am", "later main")
        git(self.root, "checkout", "-q", "T")
        git(self.root, "rebase", "-q", "main")
        self.assertNotEqual(git(self.root, "rev-parse", "HEAD"), freeze)
        self.assertIsNone(self.g5())
        git(self.root, "checkout", "-q", "-b", "T2", "main")
        git(self.root, "cherry-pick", "-n", freeze)
        (self.root / "spec.sh").write_text(SPEC + "# resolved\n")
        git(self.root, "add", "spec.sh")
        git(self.root, "commit", "-q", "-m", "freeze T, conflict resolved")
        self.assertRegex(self.g5() or "", r"freeze delta changed since the rehearsal")
        (self.root / "gates/T/REHEARSAL.md").unlink()
        commit = git(self.root, "rev-parse", "HEAD")
        self.assertEqual(self.rehearse(at=commit)[0], 0)
        record = self.record()
        self.assertEqual(record["base"], git(self.root, "rev-parse", commit + "^"))
        self.assertEqual(record["delta"], self.gate.freeze_delta(self.root, "T", commit))
        self.assertIsNone(self.g5())

    def test_fixtures(self):
        """FR1-20 --rehearse-fixtures: a defect is caught only when a finding's log matches its signature; a control
        allows no finding; preflight, base, witness and a base-then-witness fixture each behave as declared."""
        (self.root / "gates/U.toml").write_text("max_minutes = 0\n" + GUARDS)
        self.freeze()
        git(self.root, "commit", "-q", "-m", "freeze T")
        frozen = git(self.root, "rev-parse", "HEAD")
        self.witness()
        git(self.root, "add", "impl.txt")
        git(self.root, "commit", "-q", "-m", "implement T")
        done = git(self.root, "rev-parse", "HEAD")

        def fixture(fid, defect, runs, gate="T", signature=None):
            text = (f'[[fixture]]\nid = "{fid}"\ngate = "{gate}"\ngate_rev = "{frozen}"\nrefs = {{ main = "{self.main}" }}\n'
                    f"defect = {'true' if defect else 'false'}\n" + (f"signature = {json.dumps(signature)}\n" if signature else ""))
            for phase, tree, extra in runs:
                text += f'[[fixture.run]]\nphase = "{phase}"\ntree = "{tree}"\n{extra}'
            return text
        inventory = self.tmp / "fixtures.toml"
        inventory.write_text("schema = 2\n" + "".join((
            fixture("witness-defect", True, [("witness", frozen, 'criteria = ["feature"]\n')], signature="T feature: no impl"),
            fixture("wrong-signature", True, [("witness", frozen, 'criteria = ["feature"]\n')], signature="another cause"),
            fixture("both-control", False, [("base", frozen, 'criteria = ["feature"]\nred_because = { feature = "no impl" }\n'),
                                            ("witness", done, 'criteria = ["feature", "regression"]\n')]),
            fixture("base-wrong-reason", False, [("base", frozen, 'criteria = ["feature"]\nred_because = { feature = "x y z" }\n')]),
            fixture("preflight-defect", True, [("preflight", frozen, "")], gate="U", signature="past max_minutes = 0"),
            fixture("preflight-control", False, [("preflight", frozen, "")]))))
        out = io.StringIO()
        self.assertEqual(self.gate.rehearse_fixtures(inventory, self.root, out), 1)
        verdicts = dict(re.findall(r"^fixture (\S+): (ok|FAILED)", out.getvalue(), re.M))
        self.assertEqual(verdicts, {"witness-defect": "ok", "wrong-signature": "FAILED", "both-control": "ok",
                                    "base-wrong-reason": "FAILED", "preflight-defect": "ok", "preflight-control": "ok"},
                         out.getvalue())
        self.assertRegex(out.getvalue(), r"fixture wrong-signature: FAILED: defect not caught: .*T feature: no impl")


if __name__ == "__main__":
    unittest.main()
