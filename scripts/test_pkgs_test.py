"""CI4b: scripts/test-pkgs.sh prints the packages the container job tests: every package of the module, less the
packages of INKWELL_HOST_TESTS (the host job's), against a fixture module."""

import os
import pathlib
import subprocess
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parent / "test-pkgs.sh"
PKGS = ("a", "internal/b", "internal/b/c", "internal/d")


class TestPkgs(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="inkwell-test-pkgs-")
        self.addCleanup(tmp.cleanup)
        self.mod = pathlib.Path(tmp.name)
        (self.mod / "go.mod").write_text("module example.com/m\n\ngo 1.26\n")
        for p in PKGS:
            (self.mod / p).mkdir(parents=True, exist_ok=True)
            (self.mod / p / "x.go").write_text(f"package {p.rsplit('/', 1)[-1]}\n")

    def run_script(self, hosts):
        env = {k: v for k, v in os.environ.items() if k != "INKWELL_HOST_TESTS"}
        if hosts is not None:
            env["INKWELL_HOST_TESTS"] = hosts
        return subprocess.run(["bash", str(SCRIPT)], cwd=self.mod, env=env, capture_output=True, text=True, timeout=60)

    def pkgs(self, hosts):
        out = self.run_script(hosts)
        self.assertEqual(out.returncode, 0, out.stderr)
        return out.stdout.split()

    def test_ci4b_test_pkgs_unset_is_every_package(self):
        """rule: without INKWELL_HOST_TESTS (a local run) the script is `go list ./...`."""
        for hosts in (None, ""):
            self.assertEqual(sorted(self.pkgs(hosts)), sorted(f"example.com/m/{p}" for p in PKGS))

    def test_ci4b_test_pkgs_leaves_out_the_host_packages(self):
        """rule: with it set, the host job's packages (patterns included) are left out and the rest stays."""
        got = self.pkgs("./internal/b/... ./internal/d")
        self.assertEqual(got, ["example.com/m/a"])

    def test_ci4b_test_pkgs_refuses_a_host_list_that_matches_nothing(self):
        """rule: a host pattern that fails or matches no package stops the script with nothing printed; it never yields
        an empty or partial list (test:ci would then test the root package alone and pass)."""
        for hosts in ("./missing/...", "./internal/zzz..."):
            with self.subTest(hosts=hosts):
                out = self.run_script(hosts)
                self.assertNotEqual(out.returncode, 0, out.stdout)
                self.assertEqual(out.stdout, "")


if __name__ == "__main__":
    unittest.main()
