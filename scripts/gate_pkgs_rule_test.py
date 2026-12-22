#!/usr/bin/env python3
"""Rule G-3 of block CA1b: a suite `go test` criterion takes its packages from scripts/gate_pkgs.py or `./...`.

A hand-kept package list goes stale silently: NC1's fix was in internal/transport/p2p while the architecture test of
internal/transport, which parses the p2p sources, ran only on the push CI. scripts/gate.py refuses to start a gate whose
`go test` criterion without `-run` names its packages by hand. A criterion naming its test with `-run` is exempt, and
the gates written before the rule are listed in gates/legacy-no-gate-pkgs.txt, a closed list.
"""
import contextlib
import hashlib
import importlib.util
import io
import os
import json
import pathlib
import shutil
import subprocess
import tempfile
import tomllib
import unittest
from unittest import mock

SCRIPTS = pathlib.Path(__file__).resolve().parent

# The gates committed before rule G-3 with such a criterion (computed on 2026-12-11). Closed: a name added to the file
# fails this set.
LEGACY = {"BLOB1", "C5S", "CI1c", "E2E3g", "E2E3i", "EX0", "L1", "L2", "L3", "NI2a", "NI2b", "NI2br", "OBS1", "P2",
          "P2PT1", "PB", "PQ1d1", "PQ1d2a", "PQ1d2b1", "PQ1d2c4a", "PQ1d2c4b", "PQ1d2c4br", "PQ1d2c4c", "PQ1d2c4d",
          "PQ1d2c5", "PQ1d2c6", "PQ1f1", "PQ1f1b", "PU1", "PU1b", "PU1c", "PU1d", "RC1", "RT1", "SB1", "SB1b",
          "SB2a1", "SB2b1g", "SP1", "SP1b", "TC1", "WB"}

ACCEPTED = ["scripts/heavy.sh go test ./...",
            "cd protocol && ../scripts/heavy.sh go test ./...",
            "scripts/gate_pkgs.py --module . | xargs -r scripts/heavy.sh go test",
            "go test $(scripts/gate_pkgs.py --module .)",
            "scripts/heavy.sh go test -run 'TestA|TestB' ./internal/app",
            "scripts/heavy.sh go test -count=1 -run=TestA ./internal/app",
            "scripts/heavy.sh go test -test.run TestA ./internal/app",
            "for p in a b; do GOOS=windows go test -count=1 -c -o /dev/null ./internal/$p || exit 1; done",
            "mise run lint", "python3 scripts/x.py"]
REFUSED = ["scripts/heavy.sh go test ./internal/app ./internal/blob",
           "scripts/heavy.sh --timeout 300 go test -count=1 ./internal/transport/...",
           "cd protocol && ../scripts/heavy.sh go test ./trust",
           "go -C protocol test ./admit",
           "scripts/heavy.sh go test -bench . ./a && scripts/heavy.sh go test -count=1 ./b",
           "go test -c -o /dev/null ./a && go test -count=1 ./b"]


def git(root, *args):
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", *args], cwd=root, check=True,
                   capture_output=True)


def load():
    spec = importlib.util.spec_from_file_location("gate_pkgs_rule_under_test", SCRIPTS / "gate.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    module.version = lambda command: "fake " + command
    # Rule G-4 reads the project's history (CANDIDATE_RULE_BASE), absent from this fixture; gate_candidate_rule_test.py tests it.
    module.candidate_problem = lambda lot, config, root: None
    # Rule G-5 too (FREEZE_RULE_BASE, the same history); gate_rehearse_test.py tests it.
    module.freeze_problem = lambda lot, config, root: None
    return module


class PackageRuleTests(unittest.TestCase):
    def setUp(self):
        tmp = pathlib.Path(tempfile.mkdtemp(prefix="gate-pkgs-rule-"))
        self.addCleanup(shutil.rmtree, tmp)
        self.root = tmp / "repo"
        archive = self.root / "docs/perf/baseline/2026-11-02"
        archive.mkdir(parents=True)
        (archive / "measurements.json").write_bytes(b'{"archived":true}\n')
        digest = hashlib.sha256((archive / "measurements.json").read_bytes()).hexdigest()
        (archive / "SHA256SUMS").write_text(digest + "  measurements.json\n")
        self.pins = {"2026-11-02": hashlib.sha256((archive / "SHA256SUMS").read_bytes()).hexdigest()}
        (self.root / "gates").mkdir()
        (self.root / "sentinel").mkdir()
        (self.root / ".gitignore").write_text("/sentinel/\n/gates/*/*\n!/gates/*/*.md\n/gates/*.json\n")
        # Run inside a gate's criterion (test:py), an inherited INKWELL_GATE_PARENT would turn every
        # gate.run() here into a deferral: the same isolation as the other gate tests.
        env = mock.patch.dict(os.environ, {k: v for k, v in os.environ.items() if not k.startswith("INKWELL_")},
                              clear=True)
        env.start()
        self.addCleanup(env.stop)
        git(self.root, "init", "-q", "-b", "main")
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "-m", "base")
        self.gate = load()

    def write(self, *commands):
        criteria = "".join(f'[[criteria]]\nid = "c{i}"\ncommand = {json.dumps(c)}\n' for i, c in enumerate(commands))
        (self.root / "gates/T.toml").write_text("max_minutes = 5\n" + criteria)

    def run_gate(self):
        with contextlib.redirect_stdout(io.StringIO()):
            return self.gate.run("T", self.root, pins=self.pins, guard=False)

    def test_command_shapes(self):
        for command in ACCEPTED:
            self.assertFalse(self.gate.hand_named_suite(command), command)
        for command in REFUSED:
            self.assertTrue(self.gate.hand_named_suite(command), command)

    def test_hand_named_suite_refused_before_any_run(self):
        self.write("touch sentinel/ran", "timeout 60 scripts/heavy.sh go test ./internal/app ./internal/blob")
        with self.assertRaisesRegex(ValueError, r"criterion c1 of gates/T\.toml.*hand-named.*rule G-3"):
            self.run_gate()
        self.assertFalse((self.root / "sentinel/ran").exists(), "no criterion may run")
        self.assertFalse((self.root / "gates/T").exists(), "refused before the evidence is touched")

    def test_derived_and_named_criteria_run(self):
        (self.root / "scripts").mkdir()
        (self.root / "scripts/heavy.sh").write_text("#!/bin/sh\nexit 0\n")
        (self.root / "scripts/heavy.sh").chmod(0o755)
        self.write("timeout 60 scripts/heavy.sh go test ./...", "timeout 60 scripts/heavy.sh go test -run TestX ./a",
                   "touch sentinel/ran")
        self.assertEqual(self.run_gate(), 0)
        self.assertTrue((self.root / "sentinel/ran").exists())

    def test_listed_gate_runs_with_hand_named_packages(self):
        self.write("timeout 60 touch sentinel/ran # go test ./a ./b")
        (self.root / "gates/legacy-no-gate-pkgs.txt").write_text("# before rule G-3\nT\n")
        self.assertEqual(self.run_gate(), 0)

    def test_legacy_list_is_closed_and_each_name_needs_it(self):
        self.assertEqual(self.gate.listed_gates(SCRIPTS.parent, self.gate.LEGACY_GATE_PKGS), LEGACY)
        for lot in LEGACY:
            config = tomllib.loads((SCRIPTS.parent / "gates" / (lot + ".toml")).read_text())
            self.assertTrue(any(self.gate.hand_named_suite(c.get("command", "")) for c in config["criteria"]),
                            f"{lot} names no packages by hand: it needs no listing")

    def test_every_committed_gate_passes_or_is_listed(self):
        for path in sorted((SCRIPTS.parent / "gates").glob("*.toml")):
            config = tomllib.loads(path.read_text())
            problem = self.gate.gate_pkgs_problem(path.stem, config, SCRIPTS.parent)
            self.assertIsNone(problem, path.stem)


if __name__ == "__main__":
    unittest.main()
