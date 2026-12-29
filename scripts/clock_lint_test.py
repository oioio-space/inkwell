"""Tests of the clock-bounds lint (block TB1, docs/plans/2026-12-22-tb1-clock-bounds.md, « The lint »), beyond the
decision table the gate's `lint-spec` pins: each case is a way the lint used to judge a tree wrongly or to crash on it
(fail-open bases, an unknown enclosing timeout, malformed table, evidence or ledger, paths outside the tree), on a
fixture tree that is no git work tree, or a fixture repository built with git plumbing only."""
import copy
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import clock_lint as cl  # noqa: E402

IMG = "ghcr.io/oioio-space/inkwell-ci@sha256:" + "a" * 64
GO = 'package p\n\nimport (\n\t"testing"\n\t"time"\n)\n\n'
ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}


def series(ms, n=100):
    return [ms] * n


def evidence(runner, subjects, ms=1000, tests=None):
    return {"schema": 1, "image": IMG, "cpus": 4, "runner": runner,
            "subjects": [{"file": f, "test": (tests or {}).get(f, "*"), "command": "c", "alone": series(ms),
                          "package": series(ms)} for f in subjects]}


def row(rid, v, subjects, floor=2000):
    return {"id": rid, "what": "a wait", "value_ms": v, "floor_ms": floor, "runs": 100, "subjects": subjects,
            "measured": {"image": IMG, "cpus": 4, "memory_gb": 8, "date": "2026-12-22", "evidence": f"ev/{rid}.json"}}


def host(runner):
    return {"runner": runner, "subject": "x", "local": series(1000, 21), "ci": series(1000, 21), "run": 1}


FACTORS = {"contention": 2, "host": {"go": {"value": 1.0, "evidence": "ev/host-go.json"},
                                     "playwright": {"value": 1.0, "evidence": "ev/host-playwright.json"}}}
ROWS = [row("peer-wait", 30000, ["p/a_test.go"])]
BASE = {
    ".github/ci-image-pin.env": f"CI_IMAGE={IMG}\n",
    "p/a_test.go": GO + "const peerWait = 30 * time.Second // clock-bound: peer-wait\n\nfunc TestA(t *testing.T) {\n"
                        "\tselect {\n\tcase <-done:\n\tcase <-time.After(peerWait):\n\t\tt.Fatal(\"never done\")\n\t}\n}\n",
    "ev/host-go.json": host("go"), "ev/host-playwright.json": host("playwright"),
    "ev/peer-wait.json": evidence("go", ["p/a_test.go"]),
    "testdata/clock-bounds.json": {"schema": 1, "factors": FACTORS, "bounds": ROWS},
}
# A Playwright test whose parameters span several lines: the census names the test but finds no enclosing timeout.
WRAPPED = ('test("w", async ({\n  page,\n}) => {\n'
           '  await expect(page.getByRole("status")).toHaveText(/ok/, { timeout: 60_000 }); // clock-bound: e2e-wait\n'
           '});\n')
SLEEPY = GO + "func TestB(t *testing.T) {\n\ttime.Sleep(50 * time.Millisecond)\n}\n"


def with_(tree, **files):
    t = copy.deepcopy(tree)
    t.update(files)
    return t


def with_rows(tree, *rows, tests=None, runner="go"):
    t = copy.deepcopy(tree)
    t["testdata/clock-bounds.json"]["bounds"] = list(rows)
    for r in rows:
        files = [s if isinstance(s, str) else s["file"] for s in r["subjects"]]
        t[f"ev/{r['id']}.json"] = evidence(runner, files, tests=tests)
    return t


def write(d, tree):
    for f, body in tree.items():
        p = pathlib.Path(d) / f
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(json.dumps(body) if isinstance(body, (dict, list)) else body)


def check(tree, bases=()):
    with tempfile.TemporaryDirectory() as d:
        write(d, tree)
        return cl.check(pathlib.Path(d), list(bases))


def git(d, *a, inp=None):
    r = subprocess.run(["git", "-c", "user.name=tb1", "-c", "user.email=tb1@example.invalid", *a], cwd=d, env=ENV,
                       capture_output=True, text=True, input=inp)
    if r.returncode:
        raise AssertionError(f"fixture git {a[0]}: {r.stderr.strip()}")
    return r.stdout.strip()


def repo(d, commits):
    """Each (branch, tree) becomes a commit on that branch, built with plumbing; the work tree is the last one's."""
    git(d, "init", "-q")
    heads, last = {}, None
    for branch, tree in commits:
        for p in sorted(pathlib.Path(d).iterdir()):
            if p.name != ".git":
                subprocess.run(["rm", "-rf", str(p)], check=True)
        write(d, tree)
        git(d, "read-tree", "--empty")
        files = git(d, "ls-files", "--others", "-z").split("\0")
        git(d, "update-index", "--add", "-z", "--stdin", inp="\0".join(f for f in files if f))
        parent = heads.get(branch, last)
        c = git(d, "commit-tree", git(d, "write-tree"), "-m", branch, *(["-p", parent] if parent else []))
        git(d, "update-ref", f"refs/heads/{branch}", c)
        heads[branch], last = c, c
        git(d, "symbolic-ref", "HEAD", f"refs/heads/{branch}")


def ledger(*entries):
    return {"schema": 1, "census": cl.tool_digest(), "sites": list(entries)}


E_SLEEP = {"file": "p/b_test.go", "lang": "go", "class": "misuse", "kind": "sleep", "expr": "50 * time.Millisecond",
           "count": 1, "block": "TB1e"}


def has(problems, *needles):
    return any(all(n in p for n in needles) for p in problems)


class Baseline(unittest.TestCase):
    def test_fixture_is_clean(self):
        self.assertEqual(check(BASE), [])


class Nesting(unittest.TestCase):
    """Finding: a marked site whose enclosing timeout the census does not know was never checked for nesting."""

    def test_unknown_enclosing_timeout_is_refused(self):
        tree = with_rows(with_(BASE, **{"frontend/e2e/w.spec.ts": WRAPPED}), ROWS[0],
                         row("e2e-wait", 60000, ["frontend/e2e/w.spec.ts"]), runner="playwright")
        tree["ev/peer-wait.json"] = evidence("go", ["p/a_test.go"])
        p = check(tree)
        self.assertTrue(has(p, "frontend/e2e/w.spec.ts:4", "e2e-wait", "enclosing timeout"), p)

    def test_a_call_in_the_body_is_no_header(self):
        body = WRAPPED.replace("  await expect", "  test.setTimeout(90_000);\n  test.slow();\n  await expect")
        tree = with_rows(with_(BASE, **{"frontend/e2e/w.spec.ts": body}), ROWS[0],
                         row("e2e-wait", 60000, ["frontend/e2e/w.spec.ts"]), runner="playwright")
        tree["ev/peer-wait.json"] = evidence("go", ["p/a_test.go"])
        p = check(tree)
        self.assertTrue(has(p, "frontend/e2e/w.spec.ts:6", "e2e-wait", "enclosing timeout"), p)

    def test_a_test_call_in_a_string_comment_or_method_is_no_header(self):
        # Replayed fail-open (re-check N1): a `test("` in a string, a comment or a method call such as `/re/.test("x")`
        # above the wait, and an arrow below it, made the wait look like its test's own header option.
        for line in ("  await page.fill(\"#q\", 'test(\"x\")');", "  // test(\"x\") is retried below",
                     "  const ok = /ok/.test(\"ok\");", "  ok.it(\"x\");"):
            with self.subTest(line=line):
                body = WRAPPED.replace("  await expect", line + "\n  await expect").replace(
                    "e2e-wait\n", "e2e-wait\n  await page.evaluate(() => 1);\n")
                tree = with_rows(with_(BASE, **{"frontend/e2e/w.spec.ts": body}), ROWS[0],
                                 row("e2e-wait", 60000, ["frontend/e2e/w.spec.ts"]), runner="playwright")
                tree["ev/peer-wait.json"] = evidence("go", ["p/a_test.go"])
                p = check(tree)
                self.assertTrue(has(p, "frontend/e2e/w.spec.ts:5", "e2e-wait", "enclosing timeout"), p)

    def test_the_tests_own_timeout_is_its_outer_bound(self):
        own = ('test("w", { timeout: 60_000 }, async ({\n  page,\n}) => { // clock-bound: e2e-wait\n'
               '  await page.goto("/");\n});\n')
        tree = with_rows(with_(BASE, **{"frontend/e2e/w.spec.ts": own}), ROWS[0],
                         row("e2e-wait", 60000, ["frontend/e2e/w.spec.ts"]), runner="playwright")
        tree["ev/peer-wait.json"] = evidence("go", ["p/a_test.go"])
        self.assertFalse(has(check(tree), "enclosing timeout"), check(tree))


class Subjects(unittest.TestCase):
    """Finding: the plan's `{file, test}` subjects crashed the lint (TypeError); a malformed table was no message."""

    def test_plan_form_subjects_pass(self):
        tree = with_rows(BASE, row("peer-wait", 30000, [{"file": "p/a_test.go", "test": "TestA"}]),
                         tests={"p/a_test.go": "TestA"})
        self.assertEqual(check(tree), [])

    def test_plan_form_subject_differs_from_the_evidence(self):
        tree = with_rows(BASE, row("peer-wait", 30000, [{"file": "p/a_test.go", "test": "TestA"}]))
        self.assertTrue(has(check(tree), "peer-wait", "subjects"), check(tree))

    def test_plan_form_subject_must_cover_the_site(self):
        tree = with_rows(BASE, row("peer-wait", 30000, [{"file": "p/a_test.go", "test": "TestOther"}]),
                         tests={"p/a_test.go": "TestOther"})
        self.assertTrue(has(check(tree), "peer-wait", "TestA"), check(tree))

    def test_malformed_subjects_are_problems(self):
        for bad in ([3], [{"file": "p/a_test.go"}], [{"file": "p/a_test.go", "test": ""}], [{"file": 3, "test": "*"}],
                    ["../p/a_test.go"], "p/a_test.go"):
            with self.subTest(bad=bad):
                t = with_(BASE)
                t["testdata/clock-bounds.json"]["bounds"] = [dict(ROWS[0], subjects=bad)]
                self.assertTrue(has(check(t), "peer-wait", "subjects"), check(t))

    def test_malformed_table_is_a_problem(self):
        for table in (["x"], {"schema": 1, "factors": FACTORS, "bounds": ["x"]},
                      {"schema": 1, "factors": FACTORS, "bounds": {}}, {"schema": 1, "factors": [], "bounds": []},
                      {"schema": 1, "factors": {"contention": 2, "host": {"go": 1}}, "bounds": []},
                      {"schema": 2, "factors": FACTORS, "bounds": ROWS}):
            with self.subTest(table=table):
                p = check(with_(BASE, **{"testdata/clock-bounds.json": table}))
                self.assertTrue(has(p, cl.TABLE), p)
        p = check(with_(BASE, **{"testdata/clock-bounds.json": "{not json"}))
        self.assertTrue(has(p, cl.TABLE, "JSON"), p)

    def test_the_trees_ledger_schema_and_digest_are_checked(self):
        for bad in (dict(ledger(E_SLEEP), schema=2), dict(ledger(E_SLEEP), census=None),
                    dict(ledger(E_SLEEP), census="G" * 64)):
            with self.subTest(bad=bad):
                p = check(with_(BASE, **{"p/b_test.go": SLEEPY, cl.LEDGER: bad}))
                self.assertTrue(has(p, cl.LEDGER), p)

    def test_malformed_ledger_entries_are_problems(self):
        for e in (dict(E_SLEEP, count="1"), dict(E_SLEEP, count=0), dict(E_SLEEP, count=True), dict(E_SLEEP, file=3),
                  "x", dict(E_SLEEP, reason=3)):
            with self.subTest(entry=e):
                p = check(with_(BASE, **{"p/b_test.go": SLEEPY, cl.LEDGER: ledger(e)}))
                self.assertTrue(has(p, cl.LEDGER), p)
        p = check(with_(BASE, **{cl.LEDGER: {"schema": 1, "census": cl.tool_digest(), "sites": {}}}))
        self.assertTrue(has(p, cl.LEDGER), p)


class Evidence(unittest.TestCase):
    """Findings: evidence read from outside the tree, and its schema and types taken on trust."""

    def test_evidence_outside_the_tree_is_refused(self):
        with tempfile.TemporaryDirectory() as d:
            root = pathlib.Path(d) / "root"
            write(root, BASE)
            (pathlib.Path(d) / "outside.json").write_text(json.dumps(BASE["ev/peer-wait.json"]))
            for path in ("../outside.json", str(pathlib.Path(d) / "outside.json"), "ev/../ev/peer-wait.json"):
                with self.subTest(path=path):
                    t = json.loads(json.dumps(BASE["testdata/clock-bounds.json"]))
                    t["bounds"][0]["measured"]["evidence"] = path
                    (root / cl.TABLE).write_text(json.dumps(t))
                    self.assertTrue(has(cl.check(root, []), "peer-wait", "evidence"), path)
            t = json.loads(json.dumps(BASE["testdata/clock-bounds.json"]))
            t["factors"]["host"]["go"]["evidence"] = "../outside.json"
            (pathlib.Path(d) / "outside.json").write_text(json.dumps(host("go")))
            (root / cl.TABLE).write_text(json.dumps(t))
            self.assertTrue(has(cl.check(root, []), "host go", "evidence"), cl.check(root, []))

    def test_evidence_schema_is_checked(self):
        good = BASE["ev/peer-wait.json"]
        subj = good["subjects"][0]
        for name, ev in (("schema", dict(good, schema=2)), ("cpus", dict(good, cpus=2)), ("runner", dict(good, runner="jest")),
                         ("command", dict(good, subjects=[{k: v for k, v in subj.items() if k != "command"}])),
                         ("test", dict(good, subjects=[dict(subj, test=None)])),
                         ("bools", dict(good, subjects=[dict(subj, alone=[True] * 100)])),
                         ("subjects", dict(good, subjects="p/a_test.go")), ("not a dict", [good])):
            with self.subTest(name=name):
                p = check(with_(BASE, **{"ev/peer-wait.json": ev}))
                self.assertTrue(has(p, "peer-wait"), p)

    def test_host_evidence_types(self):
        for name, h in (("zero median", dict(host("go"), local=series(0, 21))), ("bool run", dict(host("go"), run=True)),
                        ("other runner", host("playwright")), ("bool series", dict(host("go"), ci=[True] * 21))):
            with self.subTest(name=name):
                p = check(with_(BASE, **{"ev/host-go.json": h}))
                self.assertTrue(has(p, "host go"), p)

    def test_missing_pin_refuses_rows(self):
        t = with_(BASE)
        del t[".github/ci-image-pin.env"]
        self.assertTrue(has(check(t), "peer-wait", "image", cl.PIN), check(t))
        self.assertTrue(has(check(with_(BASE, **{".github/ci-image-pin.env": "OTHER=1\n"})), "peer-wait", cl.PIN))


class Markers(unittest.TestCase):
    def test_marker_on_a_fake_clock_site_is_refused(self):
        fake = ('describe("b", () => {\n  beforeEach(() => {\n    vi.useFakeTimers();\n  });\n  it("c", async () => {\n'
                '    await new Promise((r) => setTimeout(r, 20)); // clock-bound: peer-wait\n  });\n});\n')
        p = check(with_(BASE, **{"frontend/src/a.test.ts": fake}))
        self.assertTrue(has(p, "frontend/src/a.test.ts:6", "peer-wait", "fake"), p)

    def test_a_row_measured_on_another_runner_is_refused(self):
        # Re-check N3: a row measured by the go runner (its host factor) declared a Playwright wait.
        spec = ('test("w", async ({ page }) => {\n'
                '  await expect(page.getByRole("status")).toHaveText(/ok/, { timeout: 20_000 }); // clock-bound: e2e-wait\n'
                '});\n')
        rows = (ROWS[0], row("e2e-wait", 20000, ["frontend/e2e/w.spec.ts"]))
        good = with_rows(with_(BASE, **{"frontend/e2e/w.spec.ts": spec}), *rows, runner="playwright")
        good["ev/peer-wait.json"] = evidence("go", ["p/a_test.go"])
        self.assertEqual(check(good), [])
        p = check(with_rows(with_(BASE, **{"frontend/e2e/w.spec.ts": spec}), *rows, runner="go"))
        self.assertTrue(has(p, "frontend/e2e/w.spec.ts:2", "e2e-wait", "runner"), p)

    def test_derived_constant_resolves_the_exact_package(self):
        mod = {"go.mod": "module example.com/m\n\ngo 1.27\n", "mise.toml": "[tasks.test]\nrun = \"go test -timeout=20m ./...\"\n",
               "invite/ttl.go": "package invite\n\nimport \"time\"\n\nconst TicketTTL = 10 * time.Minute\n"}

        def tree(imp, use):
            src = GO.replace('"time"\n)', f'"time"\n\n\t{imp}\n)') + "func TestD(t *testing.T) {\n\tselect {\n" \
                f"\tcase <-gone:\n\tcase <-time.After({use}.TicketTTL + time.Minute): // clock-bound: ttl-expiry\n" \
                "\t\tt.Fatal(\"kept\")\n\t}\n}\n"
            r = dict(row("ttl-expiry", 660000, ["p/d_test.go"], floor=601000),
                     derived={"constant": f"{use}.TicketTTL", "value_ms": 600000})
            t = with_rows(with_(BASE, **mod, **{"p/d_test.go": src}), ROWS[0], r)
            t["ev/ttl-expiry.json"] = dict(evidence("go", ["p/d_test.go"], ms=600500))
            return t
        self.assertEqual(check(tree('inv "example.com/m/invite"', "inv")), [])
        p = check(tree('"other.org/lib/invite"', "invite"))
        self.assertTrue(has(p, "ttl-expiry"), p)


class Ledger(unittest.TestCase):
    def test_write_ledger_keeps_reasons_and_sub_blocks(self):
        with tempfile.TemporaryDirectory() as d:
            root = pathlib.Path(d)
            write(root, with_(BASE, **{"p/b_test.go": SLEEPY + "\nfunc TestC(t *testing.T) {\n\ttime.Sleep(time.Second)\n}\n",
                                       cl.LEDGER: ledger(dict(E_SLEEP, reason="kept on purpose", block="TB1e2"),
                                                         dict(E_SLEEP, expr="time.Second", block="TB1a"))}))
            cl.write_ledger(root)
            got = {e["expr"]: e for e in json.loads((root / cl.LEDGER).read_text())["sites"]}
            self.assertEqual((got["50 * time.Millisecond"]["block"], got["50 * time.Millisecond"].get("reason")),
                             ("TB1e2", "kept on purpose"))
            self.assertEqual(got["time.Second"]["block"], "TB1e")
            self.assertNotIn("reason", got["time.Second"])
            self.assertEqual(cl.check(root, []), [])

    def test_write_ledger_reason_applies_to_the_groups_the_rewrite_adds(self):
        """TB2b: `--reason` names the transfer rule of the new groups; a surviving group keeps its own reason, and a
        surviving group without one stays without (the option never rewrites history)."""
        with tempfile.TemporaryDirectory() as d:
            root = pathlib.Path(d)
            write(root, with_(BASE, **{"p/b_test.go": SLEEPY + "\nfunc TestC(t *testing.T) {\n\ttime.Sleep(time.Second)\n}\n",
                                       cl.LEDGER: ledger(dict(E_SLEEP, reason="kept on purpose", block="TB1e2"))}))
            self.assertEqual(cl.main(["--write-ledger", "--root", d, "--reason", "T1: TB2b converted the file's sleeps"]), 0)
            got = {e["expr"]: e for e in json.loads((root / cl.LEDGER).read_text())["sites"]}
            self.assertEqual(got["50 * time.Millisecond"]["reason"], "kept on purpose")
            self.assertEqual(got["time.Second"]["reason"], "T1: TB2b converted the file's sleeps")
            write(root, {cl.LEDGER: ledger(dict(E_SLEEP, block="TB1e2"), dict(E_SLEEP, expr="time.Second", block="TB1e"))})
            cl.write_ledger(root, "T1: a reason for new groups only")
            got = {e["expr"]: e for e in json.loads((root / cl.LEDGER).read_text())["sites"]}
            self.assertFalse(any("reason" in e for e in got.values()), got)


class Bases(unittest.TestCase):
    """Finding: a git error read as « absent » started the ratchet over; a half-TB1 base granted T2; names split."""

    LEG = with_(BASE, **{"p/b_test.go": SLEEPY, cl.LEDGER: ledger(E_SLEEP)})

    def bases(self, commits, **files):
        with tempfile.TemporaryDirectory() as d:
            repo(d, commits)
            write(d, files)
            notes = []
            return cl.default_bases(pathlib.Path(d), notes), notes

    def test_bootstrap_only_when_both_files_are_absent(self):
        pre = {k: v for k, v in BASE.items() if not k.startswith("testdata/")}
        out, notes = self.bases([("main", pre), ("topic", self.LEG)])
        self.assertEqual([b[1] for b in out], [None])
        self.assertTrue(has(notes, "predates the ledger"))

    def test_base_with_the_table_but_no_ledger_fails_closed(self):
        with self.assertRaises(SystemExit) as e:
            self.bases([("main", BASE), ("topic", self.LEG)])
        self.assertIn(cl.LEDGER, str(e.exception))

    def test_a_git_error_is_no_absence(self):
        real = cl.git
        for cmd in ("ls-tree", "ls-files", "diff"):
            with self.subTest(cmd=cmd), mock.patch.object(cl, "git", side_effect=lambda root, *a, c=cmd: (
                    subprocess.CompletedProcess(a, 128, "", "fatal: boom") if a[0] == c else real(root, *a))):
                with self.assertRaises(SystemExit) as e:
                    self.bases([("main", self.LEG), ("topic", self.LEG)])
                self.assertIn("boom", str(e.exception))

    def test_changed_names_are_whole(self):
        odd = {"p/a b_test.go": SLEEPY, "p/é_test.go": SLEEPY}
        out, _ = self.bases([("main", self.LEG), ("topic", with_(self.LEG, **odd))], **{"p/c d_test.go": SLEEPY})
        changed = out[0][2]
        self.assertTrue({"p/a b_test.go", "p/é_test.go", "p/c d_test.go"} <= changed, changed)

    def test_a_malformed_base_ledger_fails_closed(self):
        # Re-check N2: a base ledger without a census digest made every reasoned growth a « classifier change » (T2).
        for bad in ("{not json", dict(ledger(E_SLEEP), census=None), dict(ledger(E_SLEEP), census="x" * 64),
                    dict(ledger(E_SLEEP), schema=2), {k: v for k, v in ledger(E_SLEEP).items() if k != "schema"}):
            with self.subTest(bad=bad), self.assertRaises(SystemExit):
                self.bases([("main", with_(self.LEG, **{cl.LEDGER: bad})), ("topic", self.LEG)])

    def test_a_malformed_base_ledger_file_fails_closed(self):
        with tempfile.TemporaryDirectory() as d:
            f = pathlib.Path(d) / "base.json"
            f.write_text(json.dumps(dict(ledger(E_SLEEP), census=None)))
            with self.assertRaises(SystemExit):
                cl.main(["--check", "--root", d, "--base-ledger", str(f)])


class PyRunner(unittest.TestCase):
    """TB1c1: `py` is a runner. Its host factor is accepted with its evidence and refused without it; a `py` row's
    marked site is judged as a Go or TypeScript one: in a test the evidence measured, under its test:py cap."""

    PY = ('import subprocess\nimport unittest\n\n\nclass T(unittest.TestCase):\n    def test_a(self):\n'
          '        subprocess.run(["x"], timeout=30)  # clock-bound: py-row\n')
    MISE = '[tasks."test:py"]\nrun = ["./scripts/heavy.sh --timeout -k 5 600 python3 -m unittest scripts/a_test.py"]\n'

    def tree(self, **files):
        t = with_(BASE, **{"scripts/a_test.py": self.PY, "mise.toml": self.MISE, "ev/host-py.json": host("py"),
                           "ev/py-row.json": evidence("py", ["scripts/a_test.py"], tests={"scripts/a_test.py": "T.test_a"})})
        t["testdata/clock-bounds.json"] = {
            "schema": 1, "factors": {"contention": 2, "host": {**FACTORS["host"], "py": {"value": 1.0, "evidence": "ev/host-py.json"}}},
            "bounds": ROWS + [row("py-row", 30000, [{"file": "scripts/a_test.py", "test": "T.test_a"}])]}
        t.update(files)
        return t

    def test_a_py_row_with_its_host_factor_passes(self):
        self.assertEqual(check(self.tree()), [])

    def test_the_py_host_factor_needs_its_evidence(self):
        t = self.tree()
        del t["ev/host-py.json"]
        self.assertTrue(has(check(t), "host py", "evidence"), check(t))
        t = self.tree()
        del t["testdata/clock-bounds.json"]["factors"]["host"]["py"]
        self.assertTrue(has(check(t), "py-row", "host", "py"), check(t))

    def test_a_py_site_under_an_uncapped_entry_has_its_nesting_unproven(self):
        t = self.tree(**{"mise.toml": '[tasks."test:py"]\nrun = ["./scripts/heavy.sh python3 -m unittest scripts/a_test.py"]\n'})
        self.assertTrue(has(check(t), "a_test.py:7", "py-row", "nesting unproven"), check(t))


if __name__ == "__main__":
    unittest.main()
