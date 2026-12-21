"""Tests of block GE1 (docs/plans/2026-12-21-ge1-git-env-isolation.md): a heavy job, and the reference build run on its
own, never write into the repository an inherited GIT_DIR names. Each test's docstring starts with its id
(gates/GE1.toml).

Run from the repository root: ./scripts/heavy.sh timeout 120 python3 -m unittest scripts/heavy_git_env_test.py
"""

import hashlib
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import textwrap
import unittest

SCRIPTS = pathlib.Path(__file__).resolve().parent
HEAVY = SCRIPTS / "heavy.sh"
# Exported by a hook or a harness, outside `--local-env-vars`; GIT_FUTURE_CONTROL stands for a variable a later git adds.
EXTRA = ("GIT_EDITOR", "GIT_EXEC_PATH", "GIT_PREFIX", "GIT_CONFIG_GLOBAL", "GIT_CEILING_DIRECTORIES", "GIT_SSH_COMMAND",
         "GIT_FUTURE_CONTROL")
KEPT = {"GIT_TRACE": "0", "GIT_TRACE2_EVENT": "0", "GIT_DEBUG_GE1": "0", "INKWELL_GE1_MARK": "kept"}


def local_vars():
    """The repository-local variables of the installed git, asked without any of them set."""
    env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
    return subprocess.run(["git", "rev-parse", "--local-env-vars"], env=env, capture_output=True, text=True,
                          check=True).stdout.split()


def digest(tree):
    """Content digest of every file under tree (names and bytes), so any write into it shows."""
    h = hashlib.sha256()
    for p in sorted(pathlib.Path(tree).rglob("*")):
        if p.is_file():
            h.update(str(p.relative_to(tree)).encode() + b"\0" + p.read_bytes() + b"\0")
    return h.hexdigest()


def plain_env():
    return {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}


class Trap:
    """A throwaway repository with one commit, and an environment whose repository-locating variables all name it."""

    def __init__(self, test):
        tmp = tempfile.TemporaryDirectory()
        test.addCleanup(tmp.cleanup)
        self.root = pathlib.Path(tmp.name) / "trap"
        self.root.mkdir()
        env = dict(plain_env(), GIT_AUTHOR_NAME="t", GIT_AUTHOR_EMAIL="t@t", GIT_COMMITTER_NAME="t",
                   GIT_COMMITTER_EMAIL="t@t")
        for args in (["init", "-q", "-b", "main"], ["commit", "-q", "--allow-empty", "-m", "trap"]):
            subprocess.run(["git", "-C", str(self.root), *args], env=env, check=True, capture_output=True)
        (self.root / "f").write_text("trap\n")
        git_dir = self.root / ".git"
        self.env = dict(plain_env(), GIT_DIR=str(git_dir), GIT_WORK_TREE=str(self.root),
                        GIT_INDEX_FILE=str(git_dir / "index"), GIT_COMMON_DIR=str(git_dir),
                        GIT_OBJECT_DIRECTORY=str(git_dir / "objects"), GIT_AUTHOR_NAME="t", GIT_AUTHOR_EMAIL="t@t",
                        GIT_COMMITTER_NAME="t", GIT_COMMITTER_EMAIL="t@t")
        self.before = digest(self.root)

    def touched(self):
        return digest(self.root) != self.before


def private_heavy(test, env):
    """env for an outer heavy.sh with its own slot locks and no cgroup (heavy_tmpdir_test.py's pattern), so the test
    neither waits for nor takes a slot of the machine."""
    tmp = tempfile.TemporaryDirectory()
    test.addCleanup(tmp.cleanup)
    base = pathlib.Path(tmp.name)
    (base / "run").mkdir()
    env = {k: v for k, v in env.items() if k not in ("INKWELL_HEAVY_HELD", "INKWELL_HEAVY_SLOT")}
    return dict(env, XDG_RUNTIME_DIR=str(base / "run"), INKWELL_HEAVY_SLOTS="2", GOTMPDIR=str(base / "gotmp"))


# A test's git in a temporary directory, as a script under test runs it: plain subprocess, inherited environment.
CHILD = textwrap.dedent("""\
    import os, subprocess, sys, tempfile
    with tempfile.TemporaryDirectory() as tmp:
        for args in (["init", "-q", "-b", "main"], ["add", "-A"], ["commit", "-q", "--allow-empty", "-m", "x"]):
            subprocess.run(["git", "-C", tmp, *args], capture_output=True)
        print(os.path.isdir(os.path.join(tmp, ".git", "refs")))
    """)


class HeavyGitEnv(unittest.TestCase):
    def test_heavy_clears_every_inherited_git_variable(self):
        """GE1-1 A heavy job entered from outside a job (plain, --timeout, --exclusive: own slot locks, as
        heavy_tmpdir_test.py) sees none of the variables `git rev-parse --local-env-vars` prints (asked of the installed
        git), nor GIT_EDITOR, GIT_EXEC_PATH, GIT_PREFIX, GIT_CONFIG_GLOBAL, GIT_CEILING_DIRECTORIES, GIT_SSH_COMMAND, nor a
        synthetic GIT_FUTURE_CONTROL (deny by default); it keeps GIT_TRACE*, GIT_DEBUG* and every non-git variable; no
        local variable is a trace or debug switch, so the prefix rule covers git's list. A nested call (inside a held
        slot) keeps every GIT_* the job set on purpose."""
        local = local_vars()
        self.assertIn("GIT_DIR", local)
        self.assertEqual([n for n in local if n.startswith(("GIT_TRACE", "GIT_DEBUG")) or not n.startswith("GIT_")], [])
        names = (*local, *EXTRA)
        inherited = dict(os.environ, **{n: "/ge1-trap" for n in names}, **KEPT)
        for path, flags in (("outer", []), ("timeout", ["--timeout", "30"]), ("exclusive", ["--exclusive"])):
            seen = self.job(flags, dict(private_heavy(self, inherited), INKWELL_PERF_MAX_LOAD="100000"))
            for name in names:
                with self.subTest(path=path, name=name):
                    self.assertFalse(name in seen, f"{name} reached the job")
            for name, value in KEPT.items():
                with self.subTest(path=path, kept=name):
                    self.assertEqual(seen.get(name), value)
        seen = self.job([], dict(inherited, INKWELL_HEAVY_HELD="1", INKWELL_HEAVY_SLOT="0"))
        for name in names:
            with self.subTest(path="nested", inner=name):
                self.assertEqual(seen.get(name), "/ge1-trap", f"{name} set inside the job was dropped")

    def job(self, flags, env):
        """The environment a heavy job sees."""
        out = subprocess.run([str(HEAVY), *flags, "env", "-0"], env=env, capture_output=True, text=True, timeout=60,
                             check=True).stdout
        return dict(e.split("=", 1) for e in out.split("\0") if "=" in e)

    def test_trap_witness_through_heavy(self):
        """GE1-2 Trap witness: a child that runs a plain `git init/add/commit` in a temporary directory, launched
        through heavy.sh with GIT_DIR, GIT_WORK_TREE, GIT_INDEX_FILE, GIT_COMMON_DIR and GIT_OBJECT_DIRECTORY naming a
        throwaway repository, leaves that repository byte for byte unchanged and makes its own; the same child launched
        directly writes into the trap (the trap is live, the witness is not vacuous)."""
        for via, harmed in (("heavy", False), ("direct", True)):
            with self.subTest(via=via):
                trap = Trap(self)
                cmd = [sys.executable, "-I", "-c", CHILD]
                if via == "heavy":
                    cmd = [str(HEAVY), *cmd]
                out = subprocess.run(cmd, env=private_heavy(self, trap.env), capture_output=True, text=True,
                                     timeout=60, check=True).stdout.strip()
                self.assertEqual(trap.touched(), harmed)
                self.assertEqual(out, str(not harmed))

    def test_refbuild_tests_through_heavy_leave_a_trap_alone(self):
        """GE1-3 The 2026-12-21 incident: refbuild_test.py launched through heavy.sh (as test:py and every gate run
        it) with the repository variables exported towards a trap leaves the trap unchanged and passes."""
        trap = Trap(self)
        done = subprocess.run([str(HEAVY), sys.executable, "-m", "unittest",
                               "refbuild_test.Reference.test_reference_is_the_merge_base",
                               "refbuild_test.Reference.test_source_git_is_never_written"],
                              cwd=SCRIPTS / "perf", env=private_heavy(self, trap.env), capture_output=True, text=True,
                              timeout=120)
        self.assertFalse(trap.touched(), "refbuild_test.py wrote into the repository GIT_DIR names")
        self.assertEqual(done.returncode, 0, done.stderr[-2000:])

    def test_reference_build_alone_ignores_an_inherited_repository(self):
        """GE1-4 refbuild.ensure_reference, called outside heavy.sh by a process whose environment names a trap (a
        hook's GIT_DIR, a perf criterion run by hand), builds its reference from its own repository and leaves the trap
        unchanged: the independent entrypoint protects itself (git_env, the githooks(5) idiom)."""
        trap = Trap(self)
        child = textwrap.dedent("""\
            import os, sys, unittest
            trap = dict(os.environ)
            for k in [k for k in os.environ if k.startswith("GIT_")]:
                del os.environ[k]  # the fixture's own repository is built clean
            sys.path.insert(0, sys.argv[1])
            import refbuild_test
            class T(refbuild_test.Fixture):
                def test(self):
                    os.environ.update(trap)  # then the entrypoint runs with the trap inherited
                    record = self.ensure()
                    assert open(record["binary"]).read() == "v1", record
            r = unittest.TextTestRunner().run(unittest.defaultTestLoader.loadTestsFromTestCase(T))
            sys.exit(0 if r.wasSuccessful() else 1)
            """)
        done = subprocess.run([sys.executable, "-c", child, str(SCRIPTS / "perf")], cwd=SCRIPTS / "perf",
                              env=trap.env, capture_output=True, text=True, timeout=120)
        self.assertFalse(trap.touched(), "refbuild.py wrote into the repository GIT_DIR names")
        self.assertEqual(done.returncode, 0, done.stderr[-2000:])


    def test_guard_routes_test_runs_through_heavy(self):
        """GE1-5 heavy-guard.sh, the agents' gate to the boundary, admits a test run only when heavy.sh is one of that
        command's own wrappers (behind timeout, systemd-run, cd …&&), and refuses the same run under a bare systemd-run
        scope (options with or without a separate value), under another *.sh wrapper (memcap.sh, the retired
        gotest-caged.sh) or go test -exec memcap.sh, or with heavy.sh elsewhere in the text (an echo, a comment); its
        refusal no longer proposes systemd-run."""
        guard = SCRIPTS.parent / ".claude/hooks/heavy-guard.sh"
        run = "python3 -m unittest refbuild_test"
        cases = {
            f"./scripts/heavy.sh timeout 300 {run}": 0,
            f"scripts/heavy.sh --timeout -k 10 300 {run}": 0,
            f"cd scripts/perf && ../heavy.sh {run}": 0,
            "systemd-run --user --scope -q scripts/heavy.sh go test ./...": 0,
            "mise run test:py": 0,
            f"timeout 300 systemd-run --user --scope -q -p MemoryMax=4G -p MemorySwapMax=0 {run}": 2,
            f"systemd-run --user --scope --unit ge1 {run}": 2,
            f"scripts/memcap.sh {run}": 2,
            "go test -exec $PWD/scripts/memcap.sh ./internal/trust": 2,
            "scripts/gotest-caged.sh go test ./...": 2,
            f"echo heavy.sh; {run}": 2,
            f"{run} # heavy.sh": 2,
            f"timeout -k 10 300 {run}": 2,
        }
        for command, code in cases.items():
            with self.subTest(command=command):
                done = subprocess.run([str(guard)], input=json.dumps({"tool_input": {"command": command}}),
                                      capture_output=True, text=True, timeout=30)
                self.assertEqual(done.returncode, code, done.stderr)
                if code:
                    self.assertNotIn("systemd-run --user", done.stderr)

if __name__ == "__main__":
    unittest.main()
