"""Tests of scripts/scratch.sh and scripts/tmp-usage.sh (block TMP1, docs/plans/2026-11-29-tmp1-temp-leak.md).

Why: on 2026-11-29 the 16 GB /tmp tmpfs filled up. A session scratchpad held 9.4 GB of hand-made app profiles
(19 x 131 MB), checkout clones and run outputs that their launchers never removed. What they prove: the scratch
folder is on disk under INKWELL_SCRATCH_ROOT, removed whether the command succeeds, fails or is signalled; a folder
left by a SIGKILL is removed by the next run, unless a process still holds it; --app gives a fresh, distinct profile
and keeps the user's sidecar cache; tmp-usage.sh reports a filling folder and stays silent below its threshold.
"""
import os
import pathlib
import signal
import subprocess
import sys
import tempfile
import time
import unittest

SCRIPTS = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(SCRIPTS))
import testwait  # noqa: E402

SCRATCH = SCRIPTS / "scratch.sh"
USAGE = SCRIPTS / "tmp-usage.sh"
SHOW = 'printf "%s\\n" "$INKWELL_SCRATCH"'


class Scratch(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.base = pathlib.Path(tmp.name)
        self.root = self.base / "scratch"
        self.root.mkdir()  # the root is a system folder (/var/tmp by default): it exists, scratch.sh never makes it
        keep = ("PATH", "HOME", "USER", "LANG")
        self.env = {k: os.environ[k] for k in keep if k in os.environ}
        self.env.update(INKWELL_SCRATCH_ROOT=str(self.root), XDG_CACHE_HOME=str(self.base / "cache"),
                        INKWELL_TMP_WARN_PCT="101")

    def run_scratch(self, script, *flags, check=True):
        return subprocess.run([str(SCRATCH), *flags, "t", "bash", "-c", script], env=self.env, capture_output=True,
                              text=True, timeout=60, check=check)

    def test_folder_is_under_the_root_and_removed_after_success_and_failure(self):
        out = self.run_scratch(SHOW + '; printf "%s\\n" "$TMPDIR"; touch "$TMPDIR/x"').stdout.splitlines()
        folder, tmpdir = map(pathlib.Path, out)
        self.assertEqual(folder.parent, self.root)
        self.assertTrue(folder.name.startswith("inkwell-scratch.t."))
        self.assertEqual(tmpdir.parent, folder)
        self.assertFalse(folder.exists(), "removed when the command ends")
        failed = self.run_scratch(SHOW + "; exit 7", check=False)
        self.assertEqual(failed.returncode, 7, "the command's exit code is kept")
        self.assertFalse(pathlib.Path(failed.stdout.strip()).exists(), "removed after a failure too")

    def test_standard_input_reaches_the_command(self):
        out = subprocess.run([str(SCRATCH), "t", "cat"], input="hello\n", env=self.env, capture_output=True,
                             text=True, timeout=60, check=True)
        self.assertEqual(out.stdout, "hello\n")

    def test_a_signal_to_the_script_alone_removes_the_folder(self):
        proc = subprocess.Popen([str(SCRATCH), "t", "bash", "-c", SHOW + "; exec sleep 60"], env=self.env,
                                stdout=subprocess.PIPE, text=True)
        self.addCleanup(proc.stdout.close)
        folder = pathlib.Path(proc.stdout.readline().strip())
        self.assertTrue(folder.is_dir())
        proc.send_signal(signal.SIGTERM)
        self.assertEqual(proc.wait(timeout=20), 143)
        self.assertFalse(folder.exists(), "a TERM to scratch.sh must stop the command and remove the folder")

    def test_a_killed_run_is_reclaimed_by_the_next_unless_still_held(self):
        proc = subprocess.Popen([str(SCRATCH), "t", "bash", "-c", SHOW + "; exec sleep 60"], env=self.env,
                                stdout=subprocess.PIPE, text=True, start_new_session=True)
        self.addCleanup(proc.stdout.close)
        folder = pathlib.Path(proc.stdout.readline().strip())
        os.kill(proc.pid, signal.SIGKILL)
        proc.wait(timeout=20)
        old = time.time() - 300
        os.utime(folder, (old, old))
        self.run_scratch("true")
        self.assertTrue(folder.exists(), "its child still holds the lock: the folder is in use")
        os.killpg(proc.pid, signal.SIGKILL)
        group = subprocess.run(["pgrep", "-g", str(proc.pid)], capture_output=True, text=True).stdout.split()
        for pid in group:  # the child's exit is the signal (a pidfd, TB2b), not a delay
            testwait.wait_exit(int(pid), timeout=10, what="the killed command to be gone")
        self.run_scratch("true")
        self.assertFalse(folder.exists(), "nobody holds it any more: the next run removes it")

    def test_heavy_slot_folders_under_the_same_root_are_spared(self):
        slot = self.root / "inkwell-slot.0"
        slot.mkdir()
        old = time.time() - 300
        os.utime(slot, (old, old))
        self.run_scratch("true")
        self.assertTrue(slot.is_dir(), "heavy.sh's slot folder is not a scratch.sh run: never reclaimed by it")

    def test_app_profile_is_fresh_distinct_and_keeps_the_sidecar_cache(self):
        names = ("INKWELL_DOCS", "INKWELL_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME")
        script = SHOW + "".join(f'; printf "%s\\n" "${n}"; ls -A "${n}" | wc -l' for n in names)
        script += '; printf "%s\\n" "$XDG_CACHE_HOME"'
        lines = self.run_scratch(script, "--app").stdout.splitlines()
        folder, rest, cache = pathlib.Path(lines[0]), lines[1:-1], lines[-1]
        dirs = [pathlib.Path(p) for p in rest[0::2]]
        self.assertEqual(len(set(dirs)), len(names), "every profile folder is its own")
        self.assertTrue(all(d.parent == folder for d in dirs))
        self.assertEqual(rest[1::2], ["0"] * len(names), "fresh: empty at launch")
        self.assertEqual(cache, str(self.base / "cache"), "the sidecar cache is shared, not copied per profile")
        self.assertFalse(folder.exists())

    def test_a_name_cannot_leave_the_root(self):
        out = subprocess.run([str(SCRATCH), "../x", "true"], env=self.env, capture_output=True, text=True,
                             timeout=60)
        self.assertEqual(out.returncode, 2)
        self.assertFalse((self.base / "x").exists())


class TmpUsage(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.folder = pathlib.Path(tmp.name)
        (self.folder / "big").mkdir()
        (self.folder / "big/blob").write_bytes(b"\0" * 2_000_000)

    def usage(self, pct):
        return subprocess.run([str(USAGE), str(self.folder)], env={**os.environ, "INKWELL_TMP_WARN_PCT": pct},
                              capture_output=True, text=True, timeout=60)

    def test_reports_the_largest_entries_above_the_threshold(self):
        out = self.usage("0")
        self.assertEqual(out.returncode, 0, "a report, never a failure")
        self.assertIn("% full", out.stderr)
        self.assertIn(str(self.folder / "big"), out.stderr)

    def test_silent_below_the_threshold(self):
        out = self.usage("101")
        self.assertEqual((out.returncode, out.stderr), (0, ""))


if __name__ == "__main__":
    unittest.main()
