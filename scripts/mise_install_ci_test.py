"""Tests of scripts/mise-install-ci.sh against a stub `mise` (block CI3g, docs/plans/2026-11-30-ci3g-mise-618.md).

The stub plays one scripted answer per call (exit code and output) and records its arguments and environment, so each
case states exactly what mise printed and what the script must do with it.
"""

import json
import os
import pathlib
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent
SCRIPT = ROOT / "scripts" / "mise-install-ci.sh"
GOFUMPT = "https://github.com/mvdan/gofumpt/releases/download/v0.12.0/gofumpt_v0.12.0_linux_amd64"
YAMLFMT = "https://github.com/google/yamlfmt/releases/download/v0.21.0/yamlfmt_0.21.0_Linux_x86_64.tar.gz"

STUB = """#!/usr/bin/env python3
import json, os, pathlib, sys
d = pathlib.Path(os.environ["STUB_DIR"])
plan = json.loads((d / "plan.json").read_text())
n = len(list(d.glob("call-*.json")))
(d / f"call-{n}.json").write_text(json.dumps({"argv": sys.argv[1:], "log": os.environ.get("MISE_LOG_LEVEL")}))
rc, out = plan[min(n, len(plan) - 1)]
sys.stdout.write(out)
sys.exit(rc)
"""


def answered_618(url):
    return f"DEBUG GET {url}\nDEBUG GET {url} 618 <unknown status code>\n"


def mismatch(tool, url):
    return (f"mise ERROR Failed to install aqua:{tool}: lockfile entry for {tool} on linux-x64 locks {url}: "
            f"Checksum mismatch for file ~/.local/share/mise/downloads/x:\nExpected: sha256:aa\nActual:   sha256:bb\n")


class MiseInstallCiTest(unittest.TestCase):
    def run_plan(self, plan, *args):
        with tempfile.TemporaryDirectory() as tmp:
            d = pathlib.Path(tmp)
            (d / "bin").mkdir()
            stub = d / "bin" / "mise"
            stub.write_text(STUB)
            stub.chmod(0o755)
            (d / "plan.json").write_text(json.dumps(plan))
            env = {**os.environ, "STUB_DIR": str(d), "PATH": f"{d / 'bin'}:{os.environ['PATH']}"}
            p = subprocess.run(["bash", str(SCRIPT), *args], env=env, capture_output=True, text=True, timeout=60)
            calls = [json.loads((d / f"call-{i}.json").read_text()) for i in range(len(list(d.glob("call-*.json"))))]
            return p, calls

    def test_ci3g_success_at_once(self):
        p, calls = self.run_plan([[0, "mise all tools installed\n"]])
        self.assertEqual(p.returncode, 0)
        self.assertEqual(len(calls), 1)
        self.assertIn("mise all tools installed", p.stdout)

    def test_ci3g_618_then_success(self):
        p, calls = self.run_plan([[1, answered_618(GOFUMPT) + mismatch("gofumpt@0.12.0", GOFUMPT)], [0, "ok\n"]])
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertEqual(len(calls), 2)
        self.assertIn("attempt 2 of 3", p.stderr)
        self.assertIn(GOFUMPT, p.stderr)

    def test_ci3g_three_618_fail(self):
        bad = [1, answered_618(YAMLFMT) + mismatch("yamlfmt@0.21.0", YAMLFMT)]
        p, calls = self.run_plan([bad, bad, bad, [0, "never reached\n"]])
        self.assertEqual(p.returncode, 1)
        self.assertEqual(len(calls), 3)
        self.assertIn("attempt 3 of 3", p.stderr)

    def test_ci3g_mismatch_without_618_fails_at_once(self):
        p, calls = self.run_plan([[1, f"DEBUG GET {GOFUMPT} 200 OK\n" + mismatch("gofumpt@0.12.0", GOFUMPT)],
                                  [0, "never reached\n"]])
        self.assertEqual(p.returncode, 1)
        self.assertEqual(len(calls), 1)
        self.assertIn("no new attempt", p.stderr)

    def test_ci3g_618_on_another_url_fails_at_once(self):
        p, calls = self.run_plan([[1, answered_618(YAMLFMT) + mismatch("gofumpt@0.12.0", GOFUMPT)],
                                  [0, "never reached\n"]])
        self.assertEqual(p.returncode, 1)
        self.assertEqual(len(calls), 1)

    def test_ci3g_other_failure_keeps_exit_code(self):
        p, calls = self.run_plan([[7, "mise ERROR go failed\n"], [0, "never reached\n"]])
        self.assertEqual(p.returncode, 7)
        self.assertEqual(len(calls), 1)

    def test_ci3g_arguments_and_locked_passed(self):
        p, calls = self.run_plan([[0, ""]], "cosign", "gh")
        self.assertEqual(p.returncode, 0)
        self.assertEqual(calls[0]["argv"], ["install", "--locked", "cosign", "gh"])
        self.assertEqual(calls[0]["log"], "debug")


if __name__ == "__main__":
    unittest.main()
