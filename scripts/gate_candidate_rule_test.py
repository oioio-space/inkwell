"""Rule G-4 of scripts/gate.py (blocks CYC1, CYC1r): a block that changes code has a criterion checking its candidate run.

Tests G4-1 … G4-9 of docs/plans/2026-12-20-cyc1-candidate-before-merge.md. The fixture is a temporary repository whose
first commit plays CANDIDATE_RULE_BASE: gates/OLD.toml predates the rule, gates/T.toml is the block's new gate.
"""
import contextlib
import hashlib
import importlib.util
import io
import os
import pathlib
import shutil
import subprocess
import tempfile
import unittest
from unittest import mock

SCRIPTS = pathlib.Path(__file__).resolve().parent
CHECK = "timeout -k 10 180 python3 -I scripts/candidate_run.py T"


def git(root, *args):
    return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", *args], cwd=root, check=True,
                          capture_output=True, text=True).stdout.strip()


def load(path=SCRIPTS / "gate.py"):
    spec = importlib.util.spec_from_file_location("gate_candidate_rule_under_test", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    module.version = lambda command: "fake " + command
    return module


def gate_toml(*commands):
    """A gate file whose criteria run `commands`, each as a TOML literal string."""
    return "max_minutes = 5\n" + "".join(f"[[criteria]]\nid = \"c{i}\"\ncommand = '''{c}'''\n"
                                         for i, c in enumerate(commands))


class CandidateRule(unittest.TestCase):
    def setUp(self):
        tmp = pathlib.Path(tempfile.mkdtemp(prefix="gate-candidate-rule-"))
        self.addCleanup(shutil.rmtree, tmp)
        self.root = tmp / "repo"
        archive = self.root / "docs/perf/baseline/2026-11-02"
        archive.mkdir(parents=True)
        (archive / "measurements.json").write_bytes(b'{"archived":true}\n')
        digest = hashlib.sha256((archive / "measurements.json").read_bytes()).hexdigest()
        (archive / "SHA256SUMS").write_text(digest + "  measurements.json\n")
        self.pins = {"2026-11-02": hashlib.sha256((archive / "SHA256SUMS").read_bytes()).hexdigest()}
        for d in ("gates", "scripts", "sentinel"):
            (self.root / d).mkdir()
        (self.root / "gates/OLD.toml").write_text(gate_toml("touch sentinel/ran"))
        (self.root / "scripts/x.py").write_text("print(1)\n")
        (self.root / "prose-été.md").write_text("tracked prose with a non-ASCII name\n")
        (self.root / ".gitignore").write_text("/sentinel/\n/gates/*/*\n!/gates/*/*.md\n/gates/*.json\n*.log\n")
        git(self.root, "init", "-q", "-b", "main")
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "-m", "base")
        self.gate = load()
        self.gate.CANDIDATE_RULE_BASE = git(self.root, "rev-parse", "HEAD")
        env = mock.patch.dict(os.environ, {k: v for k, v in os.environ.items() if not k.startswith("INKWELL_")},
                              clear=True)
        env.start()
        self.addCleanup(env.stop)

    def problem(self, lot="T", *commands):
        if commands:
            (self.root / f"gates/{lot}.toml").write_text(gate_toml(*commands))
        config = self.gate.tomllib.loads((self.root / f"gates/{lot}.toml").read_text())
        return self.gate.candidate_problem(lot, config, self.root)

    def test_cg4_3_another_gates_evidence_needs_no_criterion(self):
        """CG4-3 a block that changes only the evidence of OLD, whose gates/OLD.toml exists, starts without the
        criterion; evidence of N, with no gates/N.toml, does not."""
        (self.root / "gates/OLD").mkdir()
        (self.root / "gates/OLD/REPORT.md").write_text("evidence\n")
        (self.root / "gates/T.toml").write_text(gate_toml("true"))
        self.assertIsNone(self.problem("T"))
        (self.root / "gates/N").mkdir()
        (self.root / "gates/N/REPORT.md").write_text("no gate\n")
        self.assertRegex(self.problem("T") or "", r"rule G-4")

    def test_g4_1_exempt_changes_need_no_criterion(self):
        """G4-1 a block that changes only exempt paths (its gate files, the ledger, PROGRESS.md, docs/exigences.md)
        starts without the criterion; one that changes only notes.md, prose outside the closed list, does not."""
        (self.root / "gates/T").mkdir()
        (self.root / "gates/T/FREEZE.md").write_text("freeze\n")
        (self.root / self.gate.LEDGER).write_text('{"written": "by the gate runner"}\n')
        (self.root / "PROGRESS.md").write_text("bookkeeping\n")
        (self.root / "docs").mkdir(exist_ok=True)
        (self.root / "docs/exigences.md").write_text("| W1 | done |\n")
        self.assertIsNone(self.problem("T", "true"))
        (self.root / "notes.md").write_text("prose\n")
        self.assertRegex(self.problem("T", "true") or "", r"changes code \(notes\.md\).*rule G-4")

    def test_g4_2_code_change_without_criterion_is_refused_before_any_run(self):
        """G4-2 a block that changes scripts/x.py without the criterion is refused, naming G-4, before any run."""
        (self.root / "scripts/x.py").write_text("print(2)\n")
        (self.root / "gates/T.toml").write_text(gate_toml("touch sentinel/ran"))
        with self.assertRaisesRegex(ValueError, r"changes code \(scripts/x\.py\).*rule G-4"):
            with contextlib.redirect_stdout(io.StringIO()):
                self.gate.run("T", self.root, pins=self.pins, guard=False)
        self.assertFalse((self.root / "sentinel/ran").exists(), "no criterion may run")
        for path in ("docs/protocol/spec.md", "gates/inventories/S.toml", "gates/M.toml"):
            with self.subTest(path=path):
                f = self.root / path
                f.parent.mkdir(parents=True, exist_ok=True)
                f.write_text("code\n")
                self.assertRegex(self.problem("T", "true") or "", r"rule G-4")

    def test_g4_3_only_the_exact_command_satisfies_the_rule(self):
        """G4-3 the exact criterion starts; a comment, a chain or another lot does not."""
        (self.root / "scripts/x.py").write_text("print(2)\n")
        for command in (CHECK, "  " + CHECK + "\n"):
            with self.subTest(accepted=command):
                self.assertIsNone(self.problem("T", "true", command))
        for command in ("# " + CHECK + "\ntrue", CHECK + " || true", CHECK + "; true", "echo " + CHECK,
                        "python3 -I scripts/candidate_run.py T",
                        "timeout -k 10 180 python3 -I scripts/candidate_run.py OTHER",
                        "timeout -k 10 180 python3 -I scripts/candidate_run.py T2"):
            with self.subTest(refused=command):
                self.assertRegex(self.problem("T", "true", command) or "", r"rule G-4")

    def test_g4_4_gates_of_the_base_commit_are_legacy(self):
        """G4-4 a gate present in the base commit starts without the criterion; a new one does not."""
        (self.root / "scripts/x.py").write_text("print(2)\n")
        self.assertIsNone(self.problem("OLD"))
        (self.root / "gates/OLD.toml").write_text(gate_toml("true"))  # editing it does not make it new
        self.assertIsNone(self.problem("OLD"))
        self.assertRegex(self.problem("T", "true") or "", r"rule G-4")

    def test_g4_5_missing_base_commit_refuses(self):
        """G4-5 the base commit missing (another history, a shallow clone): the gate refuses."""
        self.gate.CANDIDATE_RULE_BASE = "0" * 40
        self.assertRegex(self.problem("OLD") or "", r"CANDIDATE_RULE_BASE\) is missing")

    def test_g4_6_unknown_changes_refuse(self):
        """G4-6 git cannot tell the changed files (no main to diff against): the gate refuses."""
        git(self.root, "branch", "-q", "-m", "main", "trunk")
        self.assertRegex(self.problem("T", "true") or "", r"cannot tell whether the block changes code")

    def test_g4_7_an_untracked_new_file_triggers_the_rule(self):
        """G4-7 a block whose only change is an untracked scripts/new.py triggers G-4; an ignored file does not; G-2 sees
        an untracked docs/protocol/spec.md through the same helper."""
        (self.root / "scripts/build.log").write_text("ignored\n")
        self.assertIsNone(self.problem("T", "true"))
        (self.root / "scripts/new.py").write_text("print(3)\n")
        self.assertRegex(self.problem("T", "true") or "", r"changes code \(scripts/new\.py\)")
        # The shared helper serves G-2 too: an untracked docs/protocol/spec.md asks for the protocol tests.
        (self.root / "docs/protocol").mkdir(parents=True)
        (self.root / "docs/protocol/spec.md").write_text("## 16. Limits\n")
        config = self.gate.tomllib.loads(gate_toml("true"))
        self.assertRegex(self.gate.spec_tests_problem("T", config, self.root) or "", r"spec\.md")

    def test_g4_8_the_base_runner_alone_applies_the_rule(self):
        """G4-8 the runner as gate.sh copies the merge-base's into an empty folder (scripts/gate.py and
        scripts/perf/archive.py, nothing else) refuses and accepts as G4-2 and G4-3."""
        alone = pathlib.Path(tempfile.mkdtemp(prefix="gate-alone-"))
        self.addCleanup(shutil.rmtree, alone)
        (alone / "scripts/perf").mkdir(parents=True)
        shutil.copyfile(SCRIPTS / "gate.py", alone / "scripts/gate.py")
        shutil.copyfile(SCRIPTS / "perf/archive.py", alone / "scripts/perf/archive.py")
        self.gate = load(alone / "scripts/gate.py")
        self.gate.CANDIDATE_RULE_BASE = git(self.root, "rev-parse", "HEAD")
        (self.root / "scripts/x.py").write_text("print(2)\n")
        self.assertRegex(self.problem("T", "true") or "", r"changes code \(scripts/x\.py\).*rule G-4")
        self.assertIsNone(self.problem("T", "true", CHECK))

    def test_g4_9_non_ascii_paths_are_reported_as_written(self):
        """G4-9 a changed tracked file and an untracked one with non-ASCII names are named as written, not in git's
        quoted form."""
        (self.root / "prose-été.md").write_text("changed\n")
        (self.root / "scripts/été.py").write_text("print(4)\n")
        self.assertRegex(self.problem("T", "true") or "", r"changes code \(prose-été\.md, scripts/été\.py\)")

    def test_the_real_base_is_a_full_commit_id(self):
        """CANDIDATE_RULE_BASE names one commit; the gate's structure criterion checks CYC1 is absent from it."""
        self.assertRegex(load().CANDIDATE_RULE_BASE, r"^[0-9a-f]{40}$")


if __name__ == "__main__":
    unittest.main()
