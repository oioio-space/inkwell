"""Rule G-4's one evidence classifier, gate.classify (block CG6, plan docs/plans/2026-12-22-cg6-evidence-classifier.md).

CG6-4 checks the plan's table row by row and the gate.py callers (candidate_problem, freeze_delta) and the resume
digest; CG6-5 and CG6-6 are seeded properties over generated repositories: path-classification equivalence of the two
modes of candidate_run.check (CG6-5), and agreement of the pushed-tip comparison and of G-4 at the gate's start with an
oracle written here from the plan's table, independently of gate.py (CG6-6).
"""
import contextlib
import importlib.util
import os
import pathlib
import random
import re
import shutil
import subprocess
import sys
import tempfile
import time
import unittest
from unittest import mock

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import candidate_run_test as crt  # noqa: E402 — the fake gh and its run answers

SEEDS = int(os.environ.get("INKWELL_CG6_SEEDS") or 40)
BOOKKEEPING = {"PROGRESS.md", "docs/exigences.md", "docs/autonomous-decisions.md", "gates/deferred.jsonl"}
OWNERS = ("A", "ORC2", "Q")
VOCABULARY = sorted({*BOOKKEEPING, "notes.md", "scripts/x.py", "gates/x.y.toml", "gates/x.y/R.md",
                     "gates/guard-overrides.json", "gates/inventories.toml", "gates/inventories/S.toml",
                     "gates/.toml", "gates/.json",
                     *(f"gates/{lot}.{ext}" for lot in OWNERS for ext in ("toml", "json")),
                     *(f"gates/{lot}/{name}" for lot in OWNERS for name in ("GITHUB.md", "R.md", "x.py", "sub/R.md"))})


def load(name):
    spec = importlib.util.spec_from_file_location(name, HERE / f"{name}.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def git(root, *args, **kwargs):
    return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", *args], cwd=root, check=True,
                          capture_output=True, text=True, **kwargs).stdout.strip()


def oracle(changed, owner, gates):
    """The plan's table, written again here: the changed paths that are code for `owner` when `gates` are the lots
    whose gate file is in the reference tree."""
    def code(p):
        if p in BOOKKEEPING:
            return False
        m = re.fullmatch(r"gates/([A-Za-z0-9_-]+)\.json", p) or re.fullmatch(r"gates/([A-Za-z0-9_-]+)/[^/]+\.md", p)
        lot = m[1] if m else None
        if owner is not None and (p == f"gates/{owner}.toml" or lot == owner):
            return False
        return not (lot is not None and lot in gates)
    return sorted(p for p in changed if code(p))


def mutate(rng, tree, rate):
    """A copy of `tree` (path -> text) with each vocabulary path added, edited or deleted with probability `rate`."""
    out = dict(tree)
    for p in VOCABULARY:
        if rng.random() < rate:
            if p in out and rng.random() < 0.4:
                del out[p]
            else:
                out[p] = f"{p} v{rng.randrange(1000)}\n"
    return out


def lots_with_gates(tree):
    return {m[1] for p in tree if (m := re.fullmatch(r"gates/([A-Za-z0-9_-]+)\.toml", p))}


def differing(a, b):
    return sorted(p for p in {*a, *b} if a.get(p) != b.get(p))


class Repo:
    """A temporary repository whose commits hold given trees (path -> text), without .gitignore (every row is seen)."""

    def __init__(self, test):
        self.root = pathlib.Path(tempfile.mkdtemp(prefix="evidence-classifier-"))
        test.addCleanup(shutil.rmtree, self.root)
        git(self.root, "init", "-q", "-b", "main")

    def write(self, tree):
        for p in git(self.root, "ls-files", "-z").split("\0"):
            if p and p not in tree:
                (self.root / p).unlink()
        for p, text in tree.items():
            f = self.root / p
            f.parent.mkdir(parents=True, exist_ok=True)
            f.write_text(text)

    def commit(self, tree, msg):
        self.write(tree)
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "--allow-empty", "-m", msg)
        return git(self.root, "rev-parse", "HEAD")


def lines_paths(problems):
    """The paths named by tree_problems' lines; other lines kept whole (a problem that is not a path)."""
    return sorted(m[1] if (m := re.search(r"differs from the run's head [0-9a-f]{12} in (.+)$", line)) else line
                  for line in problems)


class Classifier(unittest.TestCase):
    def setUp(self):
        self.gate = load("gate")

    def test_cg6_4_the_table_and_the_gate_py_callers(self):
        """CG6-4 the plan's table, one assertion per row and per example of « code », with owner None or a lot and
        gated None, true or false; candidate_problem reads gated at the merge-base: a block that changes only
        gates/OLD/REPORT.md, gates/OLD.toml committed there, needs no criterion, and deleting gates/OLD.toml in the
        working tree is refused naming gates/OLD.toml alone (the report stays evidence); freeze_delta keeps a
        force-added gates/T/x.py in the delta and leaves gates/T/FREEZE.md and bookkeeping out; the resume digest
        changes with a force-added gates/T/x.py and not with gates/T.json."""
        c = self.gate.classify
        yes, no = (lambda l: True), (lambda l: False)
        rows = [("PROGRESS.md", None, None, "bookkeeping"), ("docs/exigences.md", "T", yes, "bookkeeping"),
                ("docs/autonomous-decisions.md", None, no, "bookkeeping"), ("gates/deferred.jsonl", "T", None, "bookkeeping"),
                ("gates/T.toml", "T", None, "own"), ("gates/T.json", "T", no, "own"), ("gates/T/R.md", "T", None, "own"),
                ("gates/M.json", "T", yes, "evidence"), ("gates/M/R.md", None, yes, "evidence"),
                ("gates/M.json", "T", no, "code"), ("gates/M/R.md", "T", None, "code"), ("gates/M.toml", "T", yes, "code"),
                ("gates/T/x.py", "T", yes, "code"), ("gates/T/sub/R.md", "T", yes, "code"),
                ("gates/guard-overrides.json", None, no, "code"), ("gates/inventories/S.toml", "inventories", yes, "code"),
                ("gates/x.y/R.md", "T", yes, "code"), ("gates/.toml", None, yes, "code"), ("gates/.json", None, yes, "code"),
                ("notes.md", "T", yes, "code"), ("scripts/x.py", None, None, "code")]
        for path, owner, gated, want in rows:
            with self.subTest(what="row", path=path, owner=owner):
                self.assertEqual(c(path, owner, gated), want)

        repo = Repo(self)
        root = repo.root
        empty = git(root, "commit-tree", git(root, "hash-object", "-t", "tree", "/dev/null"), "-m", "rule base")
        self.gate.CANDIDATE_RULE_BASE = empty
        config = {"criteria": [{"id": "c", "command": "true"}]}
        repo.commit({"gates/OLD.toml": "max_minutes = 1\n", "scripts/x.py": "print(1)\n"}, "main")
        with self.subTest(what="candidate_problem"):
            (root / "gates/T.toml").write_text("max_minutes = 1\n")
            (root / "gates/OLD").mkdir()
            (root / "gates/OLD/REPORT.md").write_text("evidence\n")
            self.assertIsNone(self.gate.candidate_problem("T", config, root))
            (root / "gates/OLD.toml").unlink()
            self.assertRegex(self.gate.candidate_problem("T", config, root) or "",
                             r"changes code \(gates/OLD\.toml\) .*rule G-4")
        with self.subTest(what="freeze_delta"):
            git(root, "add", "-A")
            (root / "gates/T/x.py").parent.mkdir(exist_ok=True)
            (root / "gates/T/x.py").write_text("print(2)\n")
            (root / "gates/T/FREEZE.md").write_text("frozen\n")
            (root / "PROGRESS.md").write_text("T frozen\n")
            git(root, "add", "-f", "gates/T/x.py", "gates/T/FREEZE.md", "PROGRESS.md", "gates/T.toml")
            self.assertEqual(sorted(self.gate.freeze_delta(root, "T")),
                             ["gates/OLD.toml", "gates/OLD/REPORT.md", "gates/T.toml", "gates/T/x.py"])
        with self.subTest(what="digest"):
            before = self.gate.candidate_digest(root, "T")
            (root / "gates/T.json").write_text("{}\n")
            self.assertEqual(self.gate.candidate_digest(root, "T"), before)
            (root / "gates/T/x.py").write_text("print(3)\n")
            self.assertNotEqual(self.gate.candidate_digest(root, "T"), before)

    def seeded(self, body):
        """Runs body(rng, seed) for every seed; a failure names its seed."""
        for seed in range(SEEDS):
            with self.subTest(seed=seed):
                body(random.Random(seed), seed)

    def test_cg6_5_both_modes_of_check_name_the_same_paths(self):
        """CG6-5 path-classification equivalence, per owner and per run (property, seeded): for a generated run head H
        and tip T, candidate_run.check(root, owner) on a working tree that holds T's files in mixed index states
        (part committed on top of H, staged, staged then edited, unstaged, untracked, deletions staged or not, and
        unchanged files removed from the index only) names the same paths as check(root, owner, T) on the commit T.
        It does not cover push_problems' aggregation (range lots, the no-run verdict): CG6-1 and CG6-3 do."""
        def body(rng, seed):
            owner = rng.choice(OWNERS)
            base = mutate(rng, {"scripts/x.py": "print(1)\n"}, 0.5)
            head = mutate(rng, base, 0.3)
            tip = mutate(rng, head, 0.3)
            tip[f"gates/{owner}/GITHUB.md"] = "run: 7\n"
            repo = Repo(self)
            root = repo.root
            repo.commit(base, "base")
            h = repo.commit(head, "run head")
            t = repo.commit(tip, "tip")
            git(root, "checkout", "-q", "--detach", h)
            changes = differing(head, tip)
            rng.shuffle(changes)
            committed = changes[:rng.randrange(len(changes) + 1)]
            middle = {**head, **{p: tip[p] for p in committed if p in tip}}
            for p in committed:
                if p not in tip:
                    middle.pop(p, None)
            repo.commit(middle, "part of the tip on top of the head")
            for p in differing(middle, tip):
                f = root / p
                if p not in tip:
                    if rng.random() < 0.5:
                        git(root, "rm", "-q", "--cached", p)
                    f.unlink()
                    continue
                f.parent.mkdir(parents=True, exist_ok=True)
                state = rng.choice(("staged", "edited after staging", "unstaged"))
                if state == "edited after staging":
                    f.write_text("an intermediate version\n")
                    git(root, "add", "-f", p)
                f.write_text(tip[p])
                if state == "staged":
                    git(root, "add", "-f", p)
            for p in sorted(set(middle) & set(tip)):
                if middle[p] == tip[p] and rng.random() < 0.2:
                    git(root, "rm", "-q", "--cached", p)  # the same bytes, untracked: no change (CG5's index case)
            api = root.parent / f"{root.name}-api"
            api.mkdir()
            self.addCleanup(shutil.rmtree, api)
            crt.write_run(api, 7, h)
            bin_dir = api / "bin"
            bin_dir.mkdir()
            (bin_dir / "gh").write_text(crt.FAKE_GH)
            (bin_dir / "gh").chmod(0o755)
            cr = load("candidate_run")
            with mock.patch.dict(os.environ, {"PATH": f"{bin_dir}:{os.environ['PATH']}", "FAKE_GH_DIR": str(api)}):
                gate_mode = cr.check(root, owner)
                cr._deadline = time.monotonic() + cr.BUDGET
                pushed = cr.check(root, owner, t)
            strip = lambda lines: lines_paths(re.sub(r"^run 7: ", "", l) for l in lines)
            self.assertEqual(strip(gate_mode), strip(pushed), f"seed {seed}, owner {owner}")
        self.seeded(body)

    def test_cg6_6_the_comparisons_follow_the_table(self):
        """CG6-6 the table, as a property (seeded): for generated base, run head H and tip T, tree_problems with the
        pushed tip T names exactly the oracle's code paths of H -> T (owner, gates of H), and candidate_problem for
        the owner (main at the base, HEAD at T) refuses exactly when the oracle finds code in base -> T (gates of the
        base)."""
        gate = self.gate

        def body(rng, seed):
            owner = rng.choice(OWNERS)
            base = mutate(rng, {"scripts/x.py": "print(1)\n"}, 0.5)
            head = mutate(rng, base, 0.3)
            tip = mutate(rng, head, 0.3)
            repo = Repo(self)
            root = repo.root
            b = repo.commit(base, "base")
            git(root, "checkout", "-q", "-b", "work")
            h = repo.commit(head, "run head")
            t = repo.commit(tip, "tip")
            cr = load("candidate_run")
            want = oracle(differing(head, tip), owner, lots_with_gates(head))
            self.assertEqual(lines_paths(cr.tree_problems(root, owner, h, t)), want, f"seed {seed}, owner {owner}")
            empty = git(root, "commit-tree", git(root, "hash-object", "-t", "tree", "/dev/null"), "-m", "rule base")
            gate.CANDIDATE_RULE_BASE = empty
            refused = gate.candidate_problem(owner, {"criteria": [{"id": "c", "command": "true"}]}, root)
            code = oracle(differing(base, tip), owner, lots_with_gates(base))
            self.assertEqual(refused is not None, bool(code), f"seed {seed}, owner {owner}: {refused} vs {code}")
            self.assertTrue(b)
        self.seeded(body)


if __name__ == "__main__":
    unittest.main()
