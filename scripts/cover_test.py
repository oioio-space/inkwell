"""CI4b: scripts/cover.sh --check merges the profile of the host job (coverage.host.out) with those of the container job,
against fixture profiles in a temporary repository (no Go test runs: --check reuses the profiles it finds)."""

import os
import pathlib
import subprocess
import tempfile
import unittest

COVER = pathlib.Path(__file__).resolve().parent / "cover.sh"
MODULE = "example.com/m"


def block(pkg, count, line=1):
    return f"{MODULE}/{pkg}/f.go:{line}.1,{line + 1}.2 2 {count}\n"


class Cover(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="inkwell-cover-")
        self.addCleanup(tmp.cleanup)
        self.repo = pathlib.Path(tmp.name)
        env = dict(os.environ, GIT_CONFIG_GLOBAL="/dev/null")
        subprocess.run(["git", "init", "-q", "-b", "main", str(self.repo)], check=True, env=env)
        (self.repo / "go.mod").write_text(f"module {MODULE}\n\ngo 1.26\n")
        self.profile("coverage.out", block("internal/a", 0) + block("cmd/inkwell", 0, 10))
        self.profile("coverage.protocol.out", block("protocol/p", 1))

    def profile(self, name, body):
        (self.repo / name).write_text("mode: atomic\n" + body)

    def cover(self, host_tests=None):
        env = {k: v for k, v in os.environ.items() if k != "INKWELL_HOST_TESTS"}
        if host_tests is not None:
            env["INKWELL_HOST_TESTS"] = host_tests
        return subprocess.run(["bash", str(COVER), "--check"], cwd=self.repo, env=env, capture_output=True, text=True, timeout=60)

    def test_ci4b_cover_without_split_needs_no_host_profile(self):
        """rule: with INKWELL_HOST_TESTS unset (a local run), the profiles of one machine are all there is."""
        self.profile("coverage.out", block("internal/a", 1))
        out = self.cover()
        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)

    def test_ci4b_cover_ignores_a_stale_host_profile_without_split(self):
        """rule: with INKWELL_HOST_TESTS unset, a coverage.host.out left in the tree is not merged (it would lift a
        package the local run left below the minimum)."""
        self.profile("coverage.host.out", block("internal/a", 1))
        out = self.cover()
        self.assertNotEqual(out.returncode, 0, out.stdout)
        self.assertIn("example.com/m/internal/a: 0.0%", out.stdout)

    def test_ci4b_cover_merges_the_host_profile(self):
        """rule: a block covered only in coverage.host.out counts as covered; the module (and so the exemption of its
        cmd/inkwell) is read from go.mod."""
        out = self.cover("./internal/a/...")
        self.assertNotEqual(out.returncode, 0)  # no host profile yet: reported by the next test
        self.profile("coverage.host.out", block("internal/a", 1))
        out = self.cover("./internal/a/...")
        self.assertEqual(out.returncode, 0, out.stdout + out.stderr)
        self.assertIn("example.com/m/internal/a: 100.0%", out.stdout)
        self.assertNotIn("cmd/inkwell", out.stdout)
        self.assertNotIn("go: ", out.stderr)

    def test_ci4b_cover_requires_the_host_profile_when_split(self):
        """rule: INKWELL_HOST_TESTS set and coverage.host.out absent or empty fails, naming the file."""
        for body in (None, ""):
            with self.subTest(host_profile=body):
                host = self.repo / "coverage.host.out"
                host.unlink(missing_ok=True)
                if body is not None:
                    host.write_text(body)
                out = self.cover("./internal/a/...")
                self.assertNotEqual(out.returncode, 0)
                self.assertIn("coverage.host.out", out.stderr)


if __name__ == "__main__":
    unittest.main()
