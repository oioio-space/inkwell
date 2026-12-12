"""E2E4a: the duration-balanced split of the e2e suite (scripts/e2e_shards.py).

Each case builds a `playwright test --list` output and a durations table, and states what the split must be: a partition
of the whole list (no test lost or run twice), LPT on a case whose answer is known by hand, the median for a file
nobody measured, a loud failure on a malformed shard, the per-file sum of a Playwright JSON report, and the order of
the tests inside one file. Standard library only."""
import importlib.util
import json
import pathlib
import subprocess
import sys
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
SCRIPT = HERE / "e2e_shards.py"
spec = importlib.util.spec_from_file_location("e2e_shards", SCRIPT)
shards = importlib.util.module_from_spec(spec)
spec.loader.exec_module(shards)


def listing(files):
    """The output of `playwright test --list --reporter=list`: files maps a spec file to its test titles."""
    out = ["Listing tests:"]
    for f, titles in files.items():
        for i, t in enumerate(titles):
            out.append(f"  [webkit] › {f}:{10 + i * 5}:1 › {t}")
    n = sum(len(t) for t in files.values())
    out.append(f"Total: {n} tests in {len(files)} files")
    return "\n".join(out) + "\n"


KNOWN = {"a.spec.ts": ["A-1", "A-2"], "b.spec.ts": ["B-1"], "c.spec.ts": ["C-1"], "ux/d.spec.ts": ["D-1", "D-2"],
         "e.spec.ts": ["E-1"]}


class SplitTest(unittest.TestCase):
    def test_partition_is_exact(self):
        text = listing(KNOWN)
        durations = {"a.spec.ts": 5, "b.spec.ts": 3, "c.spec.ts": 3, "ux/d.spec.ts": 2, "e.spec.ts": 1}
        for total in (1, 2, 3, 7):
            plan = shards.plan(shards.parse_list(text), durations, total)
            self.assertEqual(len(plan["shards"]), total)
            seen = [f for s in plan["shards"] for f in s["files"]]
            self.assertEqual(sorted(seen), sorted(KNOWN))
            lines = []
            for k in range(1, total + 1):
                lines += shards.shard_lines(text, durations, k, total)
            tests = [l.strip() for l in text.splitlines() if l.strip().startswith("[webkit]")]
            self.assertEqual(sorted(lines), sorted(tests))

    def test_lpt_known_case(self):
        durations = {"f1": 7, "f2": 5, "f3": 4, "f4": 3, "f5": 3}
        files = {f: ["t"] for f in durations}
        plan = shards.plan(shards.parse_list(listing(files)), durations, 2)
        # f1 -> s1 (7); f2 -> s2 (5); f3 -> s2 (9); f4 -> s1 (10); f5 -> s2 (12)
        self.assertEqual(plan["shards"][0], {"files": ["f1", "f4"], "seconds": 10})
        self.assertEqual(plan["shards"][1], {"files": ["f2", "f3", "f5"], "seconds": 12})
        self.assertEqual(plan["unknown"], [])

    def test_ties_go_to_the_lowest_index_and_the_name_order(self):
        files = {"b": ["t"], "a": ["t"], "c": ["t"]}
        plan = shards.plan(shards.parse_list(listing(files)), {"a": 1, "b": 1, "c": 1}, 2)
        self.assertEqual([s["files"] for s in plan["shards"]], [["a", "c"], ["b"]])

    def test_unknown_file_gets_median(self):
        files = {"a": ["t"], "b": ["t"], "c": ["t"], "new": ["t"]}
        plan = shards.plan(shards.parse_list(listing(files)), {"a": 2, "b": 10, "c": 4, "gone": 99}, 2)
        self.assertEqual(plan["unknown"], ["new"])
        self.assertEqual(sum(s["seconds"] for s in plan["shards"]), 2 + 10 + 4 + 4)  # median of 2, 4, 10 is 4

    def test_no_durations_at_all(self):
        plan = shards.plan(shards.parse_list(listing({"a": ["t"], "b": ["t"]})), {}, 2)
        self.assertEqual(plan["unknown"], ["a", "b"])

    def test_malformed_shard_fails(self):
        for bad in ("0/2", "3/2", "1", "a/b", "1/0", "1/2/3", "", "-1/2", "1/-2", " 1/2"):
            with self.assertRaises(SystemExit, msg=bad) as cm:
                shards.parse_shard(bad)
            self.assertNotEqual(cm.exception.code, 0)
        self.assertEqual(shards.parse_shard("2/3"), (2, 3))

    def test_order_inside_file_kept(self):
        files = {"a.spec.ts": ["Z-last-alphabetically", "A-first", "M-middle"], "b.spec.ts": ["B"]}
        text = listing(files)
        lines = shards.shard_lines(text, {"a.spec.ts": 9, "b.spec.ts": 1}, 1, 2)
        self.assertEqual([l.split(" › ")[-1] for l in lines], ["Z-last-alphabetically", "A-first", "M-middle"])

    def test_title_with_separators_survives(self):
        text = listing({"a.spec.ts": ["X › nested: title › more"]})
        self.assertEqual(shards.parse_list(text), {"a.spec.ts": ["[webkit] › a.spec.ts:10:1 › X › nested: title › more"]})

    def test_empty_list_fails(self):
        with self.assertRaises(SystemExit):
            shards.parse_list("Listing tests:\nTotal: 0 tests in 0 files\n")


def report(files):
    """A Playwright JSON report: files maps a spec file to a list of tests, each a list of result durations in ms."""
    suites = []
    for f, tests in files.items():
        specs = [{"title": f"t{i}", "tests": [{"projectName": "webkit", "results": [{"duration": d} for d in results]}]}
                 for i, results in enumerate(tests)]
        suites.append({"title": f, "file": f, "specs": specs[:1], "suites": [{"title": "inner", "file": f, "specs": specs[1:]}]})
    return {"suites": suites}


class RecordTest(unittest.TestCase):
    def test_record_from_report(self):
        rep = report({"a.spec.ts": [[1000, 2040], [500]], "ux/b.spec.ts": [[149]]})
        out = shards.record(rep, {"old.spec.ts": 7.0, "a.spec.ts": [1.0]})
        # a: 1000 + 2040 + 500 ms = 3.54 s -> 3.5, appended to its samples; b: 0.149 -> 0.1; old kept
        self.assertEqual(out, {"a.spec.ts": [1.0, 3.5], "old.spec.ts": [7.0], "ux/b.spec.ts": [0.1]})
        self.assertEqual(list(out), sorted(out))

    def test_malformed_durations_fail(self):
        for bad in ("[]", '{"a.spec.ts": []}', '{"a.spec.ts": ["1"]}', '{"a.spec.ts": true}'):
            with tempfile.TemporaryDirectory() as d, self.subTest(bad=bad):
                p = pathlib.Path(d) / "dur.json"
                p.write_text(bad)
                with self.assertRaises(SystemExit):
                    shards.load_durations(p)

    def test_dump_is_biome_layout(self):
        # Biome (frontend/biome.json, lineWidth 100) keeps short arrays inline; a refresh must commit as written.
        self.assertEqual(shards.dump({"a.spec.ts": [1.5, 2.0], "ux/b.spec.ts": [3]}),
                         '{\n  "a.spec.ts": [1.5, 2.0],\n  "ux/b.spec.ts": [3]\n}\n')
        self.assertEqual(json.loads(shards.dump({"a": [1.0]})), {"a": [1.0]})
        self.assertEqual(shards.dump({}), "{}\n")

    def test_record_keeps_the_last_samples(self):
        rep = report({"a.spec.ts": [[6000]]})
        out = shards.record(rep, {"a.spec.ts": [1.0, 2.0, 3.0, 4.0, 5.0]})
        self.assertEqual(out, {"a.spec.ts": [2.0, 3.0, 4.0, 5.0, 6.0]})

    def test_weight_is_the_median_of_the_samples(self):
        # One slow host (a: 9) or one failing retry must not move a file: the median of its samples weighs it.
        durations = {"a.spec.ts": [9, 4, 4, 4, 9], "b.spec.ts": [5], "c.spec.ts": [3, 2, 3]}  # not first, last, mean, min or max
        files = {f: ["t"] for f in durations}
        plan = shards.plan(shards.parse_list(listing(files)), durations, 2)
        self.assertEqual([s["seconds"] for s in plan["shards"]], [5.0, 7.0])
        self.assertEqual(plan["shards"][0]["files"], ["b.spec.ts"])

    def test_record_with_a_deeply_nested_suite(self):
        rep = {"suites": [{"file": "a.spec.ts", "specs": [], "suites": [{"specs": [], "suites": [
            {"specs": [{"tests": [{"results": [{"duration": 2000}]}]}]}]}]}]}
        self.assertEqual(shards.record(rep, {}), {"a.spec.ts": [2.0]})


class CommandTest(unittest.TestCase):
    def run_script(self, *args):
        return subprocess.run([sys.executable, "-I", str(SCRIPT), *args], capture_output=True, text=True)

    def test_plan_write_and_record_end_to_end(self):
        with tempfile.TemporaryDirectory() as d:
            d = pathlib.Path(d)
            (d / "all.raw").write_text(listing(KNOWN))
            (d / "dur.json").write_text(json.dumps({"a.spec.ts": 5, "b.spec.ts": 3, "c.spec.ts": 3, "ux/d.spec.ts": 2}))
            r = self.run_script("plan", "--list", str(d / "all.raw"), "--durations", str(d / "dur.json"), "--total", "2")
            self.assertEqual(r.returncode, 0, r.stderr)
            plan = json.loads(r.stdout)
            self.assertEqual(plan["unknown"], ["e.spec.ts"])
            again = self.run_script("plan", "--list", str(d / "all.raw"), "--durations", str(d / "dur.json"), "--total", "2")
            self.assertEqual(r.stdout, again.stdout)
            for k in (1, 2):
                r = self.run_script("write", "--list", str(d / "all.raw"), "--durations", str(d / "dur.json"),
                                    "--shard", f"{k}/2", "--out", str(d / f"s{k}"))
                self.assertEqual(r.returncode, 0, r.stderr)
                body = (d / f"s{k}").read_text().splitlines()
                files = {l.split(" › ")[1].split(":")[0] for l in body if l.startswith("[webkit]")}
                self.assertEqual(files, set(plan["shards"][k - 1]["files"]))
            (d / "rep.json").write_text(json.dumps(report({"a.spec.ts": [[1000]]})))
            r = self.run_script("--record", str(d / "rep.json"), "--durations", str(d / "dur.json"))
            self.assertEqual(r.returncode, 0, r.stderr)
            self.assertEqual(json.loads((d / "dur.json").read_text())["a.spec.ts"], [5, 1.0])

    def test_bad_shard_exits_nonzero(self):
        with tempfile.TemporaryDirectory() as d:
            p = pathlib.Path(d)
            (p / "all.raw").write_text(listing(KNOWN))
            (p / "dur.json").write_text("{}")
            r = self.run_script("write", "--list", str(p / "all.raw"), "--durations", str(p / "dur.json"),
                                "--shard", "3/2", "--out", str(p / "o"))
            self.assertNotEqual(r.returncode, 0)
            self.assertIn("3/2", r.stderr)
            self.assertFalse((p / "o").exists())

    def test_usage(self):
        self.assertNotEqual(self.run_script().returncode, 0)


if __name__ == "__main__":
    unittest.main()
