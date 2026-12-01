"""Tests of scripts/ci-apt.sh against a stub `sudo` and `apt-get` (block CI3h, docs/plans/2026-12-01-ci3h-e2e-setup.md).

The stub `sudo` records its command line and runs it; the stub `apt-get` records its arguments and the APT_CONFIG it
saw, reads the cache directories from that config, and plays a download (creating one .deb per package that the
archive directory lacks), a failure or a hang on request. Each case states what the cache held and what the script
must then run.
"""

import json
import os
import pathlib
import platform
import subprocess
import tempfile
import time
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent
SCRIPT = ROOT / "scripts" / "ci-apt.sh"

SUDO = """#!/usr/bin/env bash
echo "sudo $*" >> "$STUB_DIR/sudo.log"
exec "$@"
"""

APT_GET = """#!/usr/bin/env python3
import json, os, pathlib, re, sys
d = pathlib.Path(os.environ["STUB_DIR"])
conf = os.environ.get("APT_CONFIG", "")
text = pathlib.Path(conf).read_text() if conf and pathlib.Path(conf).is_file() else ""
m = re.search(r'Dir::Cache::Archives\\s+"([^"]+)"', text)
archives = pathlib.Path(m.group(1)) if m else None
argv = sys.argv[1:]
verb = next((a for a in argv if not a.startswith("-")), "")
pkgs = [a for a in argv[argv.index(verb) + 1:] if not a.startswith("-")] if verb == "install" else []
fetched = []
if verb == "install" and "--download-only" in argv and archives is not None:
    archives.mkdir(parents=True, exist_ok=True)
    for p in pkgs:
        if not (archives / f"{p}.deb").exists():
            (archives / f"{p}.deb").write_text("deb")
            fetched.append(p)
with open(d / "apt.jsonl", "a") as f:
    f.write(json.dumps({"verb": verb, "argv": argv, "pkgs": pkgs, "config": conf, "fetched": fetched}) + "\\n")
print(f"apt-get stub: {verb}", flush=True)
if os.environ.get("STUB_HANG_ON") == verb:
    if os.environ.get("STUB_IGNORE_TERM"):
        import signal
        signal.signal(signal.SIGTERM, signal.SIG_IGN)  # kept across exec: only timeout's KILL ends it
    os.execvp("sleep", ["sleep", "600"])
if os.environ.get("STUB_FAIL_ON") == verb:
    sys.exit(int(os.environ.get("STUB_FAIL_RC", "100")))
"""

LISTS = {"a": "# first list\nzeta\nalpha  # trailing\n\nmid\n", "b": "mid\nomega\n", "c": "only-c\n"}


class CiAptTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        d = self.d = pathlib.Path(self.tmp.name)
        for sub in ("bin", "lists", "cache"):
            (d / sub).mkdir()
        for name, body in (("sudo", SUDO), ("apt-get", APT_GET)):
            p = d / "bin" / name
            p.write_text(body)
            p.chmod(0o755)
        for name, body in LISTS.items():
            (d / "lists" / f"{name}.txt").write_text(body)
        self.image = "20251201.1"
        self.cache = d / "cache"
        self.github_env = d / "github_env"

    def env(self, **extra):
        return {**os.environ, "STUB_DIR": str(self.d), "PATH": f"{self.d / 'bin'}:{os.environ['PATH']}",
                "CI_APT_DIR": str(self.cache), "CI_APT_LIST_DIR": str(self.d / "lists"),
                "ImageOS": "ubuntu24", "ImageVersion": self.image, "GITHUB_ENV": str(self.github_env),
                "CI_APT_BUDGET_S": "60", **extra}

    def run_script(self, *args, timeout=60, **extra):
        return subprocess.run(["bash", str(SCRIPT), *args], env=self.env(**extra), capture_output=True, text=True,
                              timeout=timeout)

    def calls(self):
        f = self.d / "apt.jsonl"
        return [json.loads(line) for line in f.read_text().splitlines()] if f.is_file() else []

    def key(self, *lists, **extra):
        p = self.run_script("--key", *lists, **extra)
        self.assertEqual(p.returncode, 0, p.stderr)
        return dict(line.split("=", 1) for line in p.stdout.splitlines())

    def seed(self, key, debs=()):
        """What an earlier job left in the cache directory: its marker, and the .debs it had downloaded."""
        (self.cache / "archives").mkdir(parents=True, exist_ok=True)
        (self.cache / "lists").mkdir(parents=True, exist_ok=True)
        (self.cache / "marker").write_text(key + "\n")
        for p in debs:
            (self.cache / "archives" / f"{p}.deb").write_text("deb")

    def test_ci3h_key_follows_image_arch_and_package_set(self):
        k = self.key("a", "b")
        arch = platform.machine()
        self.assertEqual(k["key"].split("-")[:4], ["apt", "v1", "ubuntu24", arch])
        self.assertTrue(k["key"].endswith(f"-{self.image}"), k)
        # the same set in any order, or listed twice, gives the same key
        self.assertEqual(self.key("b", "a")["key"], k["key"])
        self.assertEqual(self.key("b", "a", "a")["key"], k["key"])
        # another package set, image or image version gives another one
        self.assertNotEqual(self.key("a")["key"], k["key"])
        self.assertNotEqual(self.key("a", "b", ImageVersion="20251208.1")["key"], k["key"])
        self.assertNotEqual(self.key("a", "b", ImageOS="ubuntu22")["key"], k["key"])
        # the restore key is the same without the image version, and a prefix of the key
        self.assertTrue(k["key"].startswith(k["restore-key"]), k)
        self.assertFalse(k["restore-key"].endswith(self.image))
        self.assertEqual(self.key("a", "b", ImageVersion="20251208.1")["restore-key"], k["restore-key"])

    def test_ci3h_exact_hit_installs_without_network(self):
        self.seed(self.key("a")["key"], debs=["zeta", "alpha", "mid"])
        p = self.run_script("a")
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertIn("ci-apt: cache hit", p.stdout)
        self.assertEqual([c["verb"] for c in self.calls()], ["install"])
        self.assertIn("--no-download", self.calls()[0]["argv"])
        self.assertNotIn("--download-only", self.calls()[0]["argv"])

    def test_ci3h_partial_hit_reuses_debs(self):
        old = self.key("a", ImageVersion="20251124.1")["key"]
        self.seed(old, debs=["zeta", "mid"])
        p = self.run_script("a")
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertIn("ci-apt: cache partial", p.stdout)
        calls = self.calls()
        self.assertEqual([c["verb"] for c in calls], ["update", "install", "install", "autoclean"])
        self.assertIn("--download-only", calls[1]["argv"])
        self.assertNotIn("--download-only", calls[2]["argv"])
        self.assertNotIn("--no-download", calls[2]["argv"])
        self.assertEqual(calls[1]["fetched"], ["alpha"])  # zeta and mid were in the cache
        self.assertEqual((self.cache / "marker").read_text().strip(), self.key("a")["key"])

    def test_ci3h_miss_updates_downloads_then_installs(self):
        p = self.run_script("a")
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertIn("ci-apt: cache miss", p.stdout)
        calls = self.calls()
        self.assertEqual([c["verb"] for c in calls], ["update", "install", "install", "autoclean"])
        self.assertIn("--download-only", calls[1]["argv"])
        self.assertEqual(sorted(calls[1]["fetched"]), ["alpha", "mid", "zeta"])
        conf = (self.cache / "apt.conf").read_text()
        self.assertRegex(conf, r'Acquire::Retries\s+"3"')
        self.assertEqual((self.cache / "marker").read_text().strip(), self.key("a")["key"])

    def test_ci3h_one_transaction_for_all_lists(self):
        p = self.run_script("a", "b", "c")
        self.assertEqual(p.returncode, 0, p.stderr)
        installs = [c for c in self.calls() if c["verb"] == "install" and "--download-only" not in c["argv"]]
        self.assertEqual(len(installs), 1)
        self.assertEqual(sorted(installs[0]["pkgs"]), ["alpha", "mid", "omega", "only-c", "zeta"])
        self.assertIn("--no-install-recommends", installs[0]["argv"])
        self.assertIn("-y", installs[0]["argv"])
        self.assertEqual(len([c for c in self.calls() if c["verb"] == "update"]), 1)

    def test_ci3h_cached_dirs_used_and_owned_by_runner(self):
        p = self.run_script("a")
        self.assertEqual(p.returncode, 0, p.stderr)
        conf = (self.cache / "apt.conf").read_text()
        self.assertRegex(conf, rf'Dir::State::Lists\s+"{self.cache}/lists"')
        self.assertRegex(conf, rf'Dir::Cache::Archives\s+"{self.cache}/archives"')
        for c in self.calls():
            self.assertEqual(c["config"], str(self.cache / "apt.conf"))
        sudo = (self.d / "sudo.log").read_text().splitlines()
        chown = [line for line in sudo if " chown " in line]
        self.assertTrue(chown, sudo)
        self.assertIn(f"{os.getuid()}:{os.getgid()}", chown[-1])
        self.assertTrue(chown[-1].endswith(str(self.cache)), chown[-1])
        # the chown comes after the last apt call, so no root-owned file is left for the cache save
        last_apt = max(i for i, line in enumerate(sudo) if "apt-get" in line)
        self.assertGreater(len(sudo) - 1 - sudo[::-1].index(chown[-1]), last_apt)

    def test_ci3h_apt_config_exported(self):
        p = self.run_script("a")
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertIn(f"APT_CONFIG={self.cache / 'apt.conf'}", self.github_env.read_text().splitlines())

    def test_ci3h_over_budget_names_the_phase(self):
        start = time.monotonic()
        p = self.run_script("a", timeout=30, CI_APT_BUDGET_S="2", STUB_HANG_ON="update")
        self.assertEqual(p.returncode, 124, p.stderr)
        self.assertLess(time.monotonic() - start, 2 + 5)
        self.assertRegex(p.stdout + p.stderr, r"ci-apt: over budget in update after \d+s")
        # an apt that ignores TERM is killed 3 s later (timeout -k 3, exit 137): still over budget, still named
        start = time.monotonic()
        p = self.run_script("a", timeout=30, CI_APT_BUDGET_S="2", STUB_HANG_ON="update", STUB_IGNORE_TERM="1")
        self.assertEqual(p.returncode, 124, p.stderr)
        self.assertLess(time.monotonic() - start, 2 + 3 + 5)
        self.assertRegex(p.stdout + p.stderr, r"ci-apt: over budget in update after \d+s")

    def test_ci3h_apt_failure_keeps_its_exit_code(self):
        p = self.run_script("a", STUB_FAIL_ON="update", STUB_FAIL_RC="100")
        self.assertEqual(p.returncode, 100)
        self.assertEqual([c["verb"] for c in self.calls()], ["update"])  # no retry, nothing after it
        self.assertNotIn("over budget", p.stdout + p.stderr)

    def test_ci3h_unknown_list_fails(self):
        p = self.run_script("a", "nope")
        self.assertNotEqual(p.returncode, 0)
        self.assertIn("nope", p.stderr)
        self.assertEqual(self.calls(), [])
        p = self.run_script("--key", "nope")
        self.assertNotEqual(p.returncode, 0)

    def test_ci3h_output_shown_and_phases_timed(self):
        p = self.run_script("a")
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertIn("apt-get stub: update", p.stdout)  # apt's own output is not hidden
        for c in self.calls():
            self.assertNotIn("-qq", c["argv"])
        for phase in ("update", "download", "install", "autoclean"):
            self.assertRegex(p.stdout, rf"(?m)^ci-apt: {phase} \d+s$")


if __name__ == "__main__":
    unittest.main()
