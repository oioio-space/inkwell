"""Tests of the job TMPDIR of scripts/heavy.sh (block CI3c, docs/plans/2026-11-29-ci3c-test-cache.md).

Why: Go's test cache keys a result on every environment variable the test reads, TMPDIR included (os.TempDir,
os.MkdirTemp("")). A TMPDIR unique to each job made seven root packages (internal/app, internal/sidecar,
internal/typst...) rerun on every `mise run test`. What they prove: two jobs in the same slot see the same TMPDIR,
private (0700, owned), emptied at the start and removed at the end of each job; a job in another slot or an exclusive
one sees another; INKWELL_TEST_NO_CACHE=1 or INKWELL_FORMAL_NO_CACHE=1 (set by scripts/gate.py) keeps today's unique
folder, so a gate never reuses a Go test result through it; a slot folder that is a symlink, or held by a process
left from a killed job, is never used. Block TMP1 (docs/plans/2026-11-29-tmp1-temp-leak.md): the folder's parent is
the scratch root on disk (/var/tmp), never the /tmp tmpfs, short enough for a Unix socket.
"""
import importlib.util
import os
import pathlib
import stat
import subprocess
import tempfile
import unittest

HEAVY = pathlib.Path(__file__).resolve().parent / "heavy.sh"
SHOW = 'printf "%s\\n" "$TMPDIR"; ls -A "$TMPDIR"; stat -c %a "$TMPDIR"'


class JobTmpdir(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.base = pathlib.Path(tmp.name)
        self.parent = self.base / "tmp"
        self.parent.mkdir()
        (self.base / "run").mkdir()
        keep = ("PATH", "HOME", "USER", "LANG", "DBUS_SESSION_BUS_ADDRESS")
        self.env = {k: os.environ[k] for k in keep if k in os.environ}
        # Own slot locks, own temporary parent, no cgroup (CI unset keeps the TMPDIR logic under test).
        self.env.update(XDG_RUNTIME_DIR=str(self.base / "run"), INKWELL_SCRATCH_ROOT=str(self.parent), INKWELL_HEAVY_SLOTS="2",
                        GOTMPDIR=str(self.base / "gotmp"), INKWELL_PERF_MAX_LOAD="1000")

    def job(self, script=SHOW, *, exclusive=False, **extra):
        cmd = [str(HEAVY), *(["--exclusive"] if exclusive else []), "bash", "-c", script]
        out = subprocess.run(cmd, env={**self.env, **extra}, capture_output=True, text=True, timeout=60, check=True)
        lines = out.stdout.splitlines()
        return pathlib.Path(lines[0]), lines[1:-1], lines[-1]

    def test_same_slot_same_private_folder_emptied_and_removed(self):
        first, _, mode = self.job('printf "%s\\n" "$TMPDIR"; touch "$TMPDIR/left"; stat -c %a "$TMPDIR"')
        self.assertEqual(mode, "700")
        self.assertFalse(first.exists(), "the folder is removed when the job ends")
        first.mkdir(mode=0o700)
        (first / "stale").write_text("from a killed job")
        second, listing, _ = self.job()
        self.assertEqual(first, second, "two jobs of one slot must see the same TMPDIR (Go's test cache keys on it)")
        self.assertEqual(listing, [], "a stale entry is removed when the next job of the slot starts")
        self.assertEqual(first.parent, self.parent)

    def test_other_slot_and_exclusive_see_another_folder(self):
        holder = subprocess.Popen([str(HEAVY), "bash", "-c", 'printf "%s\\n" "$TMPDIR"; read -r _'], env=self.env,
                                  stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
        try:
            slot0 = pathlib.Path(holder.stdout.readline().strip())
            slot1, _, _ = self.job()
            self.assertEqual((slot0.name, slot1.name), ("inkwell-slot.0", "inkwell-slot.1"))
        finally:
            holder.communicate("\n", timeout=60)
        exclusive, _, _ = self.job(exclusive=True)
        self.assertEqual(exclusive.name, "inkwell-slot.all")
        self.assertEqual(self.job(exclusive=True)[0], exclusive)

    def test_bypass_keeps_a_unique_folder(self):
        for var in ("INKWELL_TEST_NO_CACHE", "INKWELL_FORMAL_NO_CACHE"):
            with self.subTest(var):
                a, b = self.job(**{var: "1"})[0], self.job(**{var: "1"})[0]
                self.assertNotEqual(a, b, f"{var}=1: a gate must not reuse a Go test result through TMPDIR")
                self.assertTrue(a.name.startswith("inkwell-job."))
        self.assertEqual(self.job(INKWELL_TEST_NO_CACHE="0")[0], self.job(INKWELL_TEST_NO_CACHE="")[0])

    def test_a_symlinked_slot_folder_is_never_used(self):
        stable = self.job()[0]
        target = self.base / "elsewhere"
        target.mkdir()
        (target / "keep").write_text("x")
        stable.symlink_to(target)
        used = self.job()[0]
        self.assertNotEqual(used, stable)
        self.assertTrue((target / "keep").exists(), "the symlink's target must be left alone")
        self.assertTrue(stable.is_symlink())

    def test_a_folder_held_by_a_leftover_process_is_not_emptied(self):
        stable = self.job()[0]
        stable.mkdir(mode=0o700)
        (stable / "busy").write_text("x")
        orphan = subprocess.Popen(["flock", "-s", str(stable), "bash", "-c", "echo held; read -r _"],
                                  stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
        try:
            self.assertEqual(orphan.stdout.readline().strip(), "held")
            used = self.job()[0]
        finally:
            orphan.communicate("\n", timeout=10)
        self.assertNotEqual(used, stable)
        self.assertTrue((stable / "busy").exists())
        self.assertEqual(stat.S_IMODE(stable.stat().st_mode), 0o700)


# The longest socket a Go test binds under TMPDIR: internal/instance's late runtime candidate (TMPDIR set to a
# profile, TestHandoffFallbackCreatedLate), <os.MkdirTemp("", "oi")>/inkwell-<uid>/inkwell-<32 hex>.sock, within
# maxSunPath (103 bytes).
SOCKET_TAIL = f"/oi1313348379/inkwell-{os.getuid()}/inkwell-" + "0" * 32 + ".sock"
MAX_SUN_PATH = 103


class OldGoTmpPurge(unittest.TestCase):
    """The purge of the former Go temp dir (~/.cache/inkwell/gotmp) never removes the one in use: Codex's sandbox sets
    GOTMPDIR there (its only writable root), and an idle machine made heavy.sh delete it before go ran (2026-12-07)."""

    setUp, job = JobTmpdir.setUp, JobTmpdir.job

    def test_the_go_temp_dir_in_use_is_never_purged(self):
        cache = self.base / "cache"
        old = cache / "inkwell" / "gotmp"
        old.mkdir(parents=True)
        (old / "keep").write_text("x")
        self.job('test -e "$GOTMPDIR/keep" && echo kept', XDG_CACHE_HOME=str(cache), GOTMPDIR=str(old))
        self.assertTrue((old / "keep").exists(), "the Go temp dir in use was purged")

    def test_a_former_go_temp_dir_not_in_use_is_purged_when_idle(self):
        cache = self.base / "cache"
        old = cache / "inkwell" / "gotmp"
        old.mkdir(parents=True)
        self.job(XDG_CACHE_HOME=str(cache))
        self.assertFalse(old.exists(), "the former Go temp dir was kept")


class DiskParent(unittest.TestCase):
    """TMP1: a job's TMPDIR lives on disk, in the scratch root of scripts/scratch.sh, short enough for the sockets that
    tests bind there. Under ~/.cache/inkwell/scratch/heavy the instance tests' socket took 116 bytes: four failed."""

    setUp = JobTmpdir.setUp

    def test_the_default_root_is_on_disk_and_leaves_room_for_a_socket(self):
        env = {k: v for k, v in self.env.items() if k != "INKWELL_SCRATCH_ROOT"}
        # A unique inkwell-job.* folder, longer than a slot's name, and never a real slot folder emptied by a test.
        out = subprocess.run([str(HEAVY), "bash", "-c", 'printf "%s\\n" "$TMPDIR"; stat -f -c %T "$TMPDIR"'],
                             env={**env, "TMPDIR": "/tmp", "INKWELL_TEST_NO_CACHE": "1"}, capture_output=True,
                             text=True, timeout=60, check=True)
        used, fstype = out.stdout.splitlines()
        self.assertEqual(pathlib.Path(used).parent, pathlib.Path("/var/tmp"))
        self.assertNotEqual(fstype, "tmpfs")
        self.assertLessEqual(len(used + SOCKET_TAIL), MAX_SUN_PATH, "tests bind Unix sockets under TMPDIR")

    def test_a_root_that_is_a_symlink_is_refused(self):
        target = self.base / "elsewhere"
        target.mkdir()
        link = self.base / "link"
        link.symlink_to(target)
        out = subprocess.run([str(HEAVY), "true"], env={**self.env, "INKWELL_SCRATCH_ROOT": str(link)},
                             capture_output=True, text=True, timeout=60)
        self.assertNotEqual(out.returncode, 0)
        self.assertIn("is not a folder", out.stderr)
        self.assertEqual(list(target.iterdir()), [], "nothing is written through the symlink")


class GateBypass(unittest.TestCase):
    def test_every_gate_criterion_keeps_a_unique_tmpdir(self):
        spec = importlib.util.spec_from_file_location("gate", HEAVY.parent / "gate.py")
        gate = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(gate)
        env = gate.criterion_env(pathlib.Path("/x"), "c", "CI3c")
        self.assertEqual(env["INKWELL_TEST_NO_CACHE"], "1")


if __name__ == "__main__":
    unittest.main()
