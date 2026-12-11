"""Exercise the TLA+ dispatcher with every shard configured in GitHub CI."""

from collections import Counter
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]


class TlaShardsTest(unittest.TestCase):
    def list_runs(self, shard=""):
        env = os.environ.copy()
        env.pop("INKWELL_TLA_ONLY", None)
        env["TLA_SHARD"] = shard
        return subprocess.check_output(
            ["bash", "scripts/tla-check.sh", "--list"], cwd=ROOT, env=env, text=True, stderr=subprocess.PIPE
        ).splitlines()

    def test_matrix_runs_every_case_exactly_once(self):
        workflow = (ROOT / ".github/workflows/ci.yml").read_text()
        # The formal-checks job's matrix only: the ci job has a `shard` list of its own (CI3f, the e2e shards).
        job = workflow.split("\n  formal-checks:\n", 1)[1].split("\n  formal:\n", 1)[0]
        matrix = re.search(r"^        shard: (\[[^\n]+\])$", job, re.MULTILINE)
        self.assertIsNotNone(matrix)
        shards = json.loads(matrix[1])
        self.assertEqual(shards.count("alloy"), 1)
        shards.remove("alloy")
        full = self.list_runs()
        self.assertTrue(full)
        self.assertEqual(len(full), len(set(full)), "duplicate TLA+ run names")
        assigned = Counter()
        for shard in shards:
            runs = self.list_runs(shard)
            self.assertTrue(runs, f"empty TLA+ shard {shard}")
            assigned.update(runs)
        self.assertEqual(assigned, Counter(full))

    def test_invalid_shard_fails(self):
        with self.assertRaises(subprocess.CalledProcessError) as error:
            self.list_runs("4/3")
        self.assertEqual(error.exception.returncode, 1)
        self.assertIn("invalid TLA_SHARD", error.exception.stderr)


class TlaVerdictKeyTest(unittest.TestCase):
    """CI3n: where a run executes changes no verdict, so the shard rule stays out of the verdict key's runner part."""

    SCRIPT = ROOT / "scripts/tla-check.sh"

    def runner_sha(self, source):
        # The runner part is computed before any file of the repository is read: the copy can live anywhere.
        with tempfile.TemporaryDirectory() as tmp:
            copy = Path(tmp) / "tla-check.sh"
            copy.write_text(source)
            return subprocess.check_output(["bash", str(copy), "--runner-sha"], text=True).strip()

    def test_shard_rule_is_not_in_the_key_but_the_runner_is(self):
        source = self.SCRIPT.read_text()
        base = self.runner_sha(source)
        self.assertRegex(base, r"^[0-9a-f]{64}$")
        # The shard-6 assignment, found by its output (unique in the script), not by the last model on its line.
        self.assertEqual(source.count("printf '6/6'"), 1)
        moved = source.replace("printf '6/6'", "printf '1/6'")
        self.assertNotEqual(moved, source)
        self.assertEqual(self.runner_sha(moved), base)
        changed = source.replace('local name="$1" cfg="$2"', 'local name="$1" cfg="$2" # changed')
        self.assertNotEqual(changed, source)
        self.assertNotEqual(self.runner_sha(changed), base)
