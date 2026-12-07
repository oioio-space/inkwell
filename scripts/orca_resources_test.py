"""Resource precheck tests use fake proc data and small disposable disk/repository fixtures."""
import os
import pathlib
import shutil
import subprocess
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parent / "orca" / "resources-high.sh"


class ResourcesHigh(unittest.TestCase):
    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="orca-resources-test-"))
        self.addCleanup(shutil.rmtree, self.tmp)
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        (self.bin / "df").write_text(
            "#!/bin/sh\ncase \"$4\" in\n"
            "  *tmp-space*) used=${FAKE_TMP_USED:-10}; free=900; pct=$used ;;\n"
            "  *) used=${FAKE_DISK_USED:-100}; free=${FAKE_DISK_FREE:-100000000}; pct=${FAKE_DISK_PCT:-10} ;;\n"
            "esac\nprintf 'Filesystem 1024-blocks Used Available Capacity Mounted on\\nmock 100000000 %s %s %s%% /\\n' \"$used\" \"$free\" \"$pct\"\n"
        )
        (self.bin / "df").chmod(0o755)
        self.meminfo = self.tmp / "meminfo"
        self.set_mem(8 * 1024 * 1024, 0)
        self.psi = self.tmp / "psi-memory"
        self.set_psi(0.0)
        self.tmp_disk = self.tmp / "tmp-space"
        self.tmp_disk.mkdir()
        self.home = self.tmp / "home"
        self.home.mkdir()
        self.leftovers = self.tmp / "leftovers"
        self.leftovers.mkdir()
        self.repo = self.tmp / "inkwell"
        self.init_repo()
        self.env = {
            **os.environ,
            "PATH": f"{self.bin}:{os.environ['PATH']}",
            "HOME": str(self.home),
            "INKWELL_ORCA_MEMINFO": str(self.meminfo),
            "INKWELL_ORCA_PSI_MEMORY": str(self.psi),
            "INKWELL_ORCA_TMP_DIR": str(self.tmp_disk),
            "INKWELL_ORCA_HOME_DISK": str(self.home),
            "INKWELL_ORCA_LEFTOVER_ROOTS": str(self.leftovers),
            "INKWELL_ORCA_WORKTREE_REPO": str(self.repo),
            "FAKE_TMP_USED": "10",
            "FAKE_DISK_PCT": "10",
            "FAKE_DISK_FREE": str(100 * 1024 * 1024),
            "GIT_CONFIG_GLOBAL": "/dev/null",
            "GIT_CONFIG_NOSYSTEM": "1",
        }

    def set_mem(self, available, swap_used, swap_total=None):
        total = swap_used + 100 if swap_total is None else swap_total
        self.meminfo.write_text(
            f"MemAvailable: {available} kB\nSwapTotal: {total} kB\nSwapFree: {total - swap_used} kB\n"
        )

    def set_psi(self, full_avg60):
        self.psi.write_text(
            "some avg10=0.00 avg60=0.00 avg300=0.00 total=1\n"
            f"full avg10=0.00 avg60={full_avg60:.2f} avg300=0.00 total=1\n"
        )

    def git(self, *args):
        return subprocess.run(
            ["git", "-c", "user.name=test", "-c", "user.email=test@example.com", *args],
            check=True, capture_output=True, text=True,
        ).stdout

    def init_repo(self):
        self.repo.mkdir()
        self.git("init", "-q", "-b", "main", str(self.repo))
        (self.repo / "base").write_text("base")
        self.git("-C", str(self.repo), "add", "base")
        self.git("-C", str(self.repo), "commit", "-q", "-m", "base")

    def run_report(self, **env):
        return subprocess.run([str(SCRIPT), "--report"], env={**self.env, **env}, capture_output=True, text=True, timeout=30)

    def assert_finding(self, text, **env):
        result = self.run_report(**env)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn(text, result.stdout)

    def test_tmp_threshold(self):
        self.assert_finding("tmp: 25% used", FAKE_TMP_USED="25")

    def test_low_available_ram(self):
        self.set_mem(3 * 1024 * 1024, 0)
        self.assert_finding("ram: 3.00 GiB available")

    def test_swap_nearly_full(self):
        self.set_mem(8 * 1024 * 1024, 950, swap_total=1000)
        self.assert_finding("swap: 95% used")

    def test_memory_pressure(self):
        self.set_psi(5.0)
        self.assert_finding("memory pressure: full avg60 5.00%")

    def test_swapped_out_pages_without_pressure_are_healthy(self):
        # 2026-12-07: 2.4 GiB of swap held by idle pages, 24 GiB available, PSI at 0 raised the alarm every hour.
        self.set_mem(24 * 1024 * 1024, 2_500_000, swap_total=8 * 1024 * 1024)
        result = self.run_report()
        self.assertEqual(result.stdout.strip(), "", result.stderr)

    def test_disk_threshold(self):
        self.assert_finding("disk: 90% used", FAKE_DISK_PCT="90")

    def test_large_old_leftover(self):
        leftover = self.leftovers / "inkwell-job.old"
        leftover.mkdir()
        os.utime(leftover, (1, 1))
        (self.bin / "du").write_text("#!/bin/sh\nprintf '1048577\\t%s\\n' \"$2\"\n")
        (self.bin / "du").chmod(0o755)
        self.assert_finding("leftover:", INKWELL_ORCA_LEFTOVER_AGE_HOURS="0")

    def test_more_than_four_worktrees(self):
        for i in range(4):
            path = self.tmp / f"checkout-{i}"
            self.git("-C", str(self.repo), "worktree", "add", "-q", "-b", f"branch-{i}", str(path))
        self.assert_finding("worktrees: 5 checkouts")

    def test_healthy(self):
        result = self.run_report()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout.strip(), "")
        normal = subprocess.run([str(SCRIPT)], env=self.env, capture_output=True, text=True, timeout=30)
        self.assertEqual(normal.returncode, 1, normal.stdout + normal.stderr)


if __name__ == "__main__":
    unittest.main()
