"""Tests of the clock-bound measurement harness (block TB1c1, docs/plans/2026-12-29-tb1c1-clock-harness.md): the
driver's JSON report (unittest's own durations, the flagged tests), a run that fails, skips or is an expected failure
refused, both contexts with N entries per subject and each series from its own report, the evidence the lint reads with
what the process observed, the image command from the pin through a stub podman, the host series and their merge. On
fixture trees with real unittest runs of tiny test files; no wall-clock bound of its own (the harness waits for each
run to end)."""
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import textwrap
import unittest
from unittest import mock

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import clock_lint as cl  # noqa: E402
import clock_p99 as cp  # noqa: E402

HERE = pathlib.Path(__file__).resolve().parent
IMG = "ghcr.io/oioio-space/inkwell-ci@sha256:" + "a" * 64
SUBJECT = "scripts/a_test.py::T.test_fast"
OBSERVED = {"python": "3.12.3", "os": "ubuntu 24.04", "cpu_quota": 4.0, "cpus": 32}  # the image: a quota of 4 on a 32-core host
CI_OBSERVED = {"python": "3.12.3", "os": "ubuntu 24.04", "cpu_quota": None, "cpus": 4}  # the CI job: no quota, 4 vCPU
QUIET = lambda _: None  # noqa: E731
A_TEST = """
    import unittest


    class T(unittest.TestCase):
        def test_fast(self):
            self.assertTrue(True)

        def test_other(self):
            self.assertEqual(1, 1)
    """
S_TEST = """
    import unittest


    class T(unittest.TestCase):
        def test_fast(self):
            self.assertTrue(True)

        def test_runtime_skip(self):
            self.skipTest("not here")

        @unittest.skip("never")
        def test_decorated_skip(self):
            self.fail("never runs")

        @unittest.expectedFailure
        def test_expected(self):
            self.fail("known")

        def test_subskip(self):
            for i in range(2):
                with self.subTest(i=i):
                    self.skipTest("each subtest")
    """
F_TEST = """
    import unittest


    class T(unittest.TestCase):
        def test_fails(self):
            self.fail("red")
    """
D_TEST = """
    import subprocess
    import sys
    import time
    import unittest


    class T(unittest.TestCase):
        def test_slow(self):
            print('{"ok": false, "durations": {}}')  # a test's own print, and a child's, land on stdout before the report
            subprocess.run([sys.executable, "-c", "print('child noise')"])
            time.sleep(0.02)
    """


def tree(**files) -> tempfile.TemporaryDirectory:
    d = tempfile.TemporaryDirectory()
    root = pathlib.Path(d.name)
    files = {".github/ci-image-pin.env": f"CI_IMAGE={IMG}\n", "scripts/a_test.py": A_TEST, **files}
    for name, body in files.items():
        p = root / name
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(json.dumps(body) if isinstance(body, dict) else textwrap.dedent(body).lstrip("\n"))
    return d


def drive(root: str, file: str, target: str, *flags: str) -> tuple[int, dict]:
    """The driver as the harness runs it: its own process, from the tree."""
    r = subprocess.run([sys.executable, "-I", str(HERE / "clock_p99.py"), "drive", file, target, *flags], cwd=root,
                       capture_output=True, text=True)
    return r.returncode, cp.py_report(r.stdout)


def reply(cmd, **report) -> subprocess.CompletedProcess:
    """A canned driver report in place of the driver's process (the flag lists absent: none flagged)."""
    return subprocess.CompletedProcess(cmd, 0, cp.SENTINEL + json.dumps(report), "")


def harness(d: str, cmd: str, *args: str, runs: int = 5, log=QUIET) -> int:
    """The harness's CLI on the tree d: `cmd --runner py --runs N` and the rest as given."""
    return cp.main(["--root", d, cmd, "--runner", "py", "--runs", str(runs), *args], log=log)


class Subjects(unittest.TestCase):
    def test_a_subject_is_a_file_and_a_test_or_every_test(self):
        self.assertEqual(cp.parse_subject(SUBJECT), ("scripts/a_test.py", "T.test_fast"))
        self.assertEqual(cp.parse_subject("scripts/a_test.py"), ("scripts/a_test.py", "*"))
        self.assertEqual(cp.parse_subject("scripts/a_test.py::*"), ("scripts/a_test.py", "*"))
        for bad in ("a_test.py::T.t", "/etc/a_test.py::T.t", "../x/a_test.py", "scripts/../x/a_test.py", "scripts//a_test.py",
                    "./scripts/a_test.py", "scripts/a_test.go::T.t"):
            with self.assertRaisesRegex(cp.Problem, "tree-relative Python test file"):
                cp.parse_subject(bad)

    def test_the_command_is_the_driver_on_one_test_or_on_the_whole_file(self):
        alone = cp.py_command(HERE.parent, "scripts/perf/x_test.py", "T.test_a")
        self.assertEqual((alone[0], alone[1], alone[3:]), (sys.executable, "-I", ["drive", "scripts/perf/x_test.py", "T.test_a"]))
        self.assertEqual((HERE.parent / alone[2]).resolve(), cp.DRIVER)  # the driver is this module, named from the tree
        self.assertEqual(cp.py_command(HERE.parent, "scripts/perf/x_test.py", None)[-1], "*")


class Driver(unittest.TestCase):
    def test_the_report_has_unittests_own_durations_in_ms_and_the_flagged_tests(self):
        with tree(**{"scripts/s_test.py": S_TEST}) as d:
            rc, report = drive(d, "scripts/s_test.py", "*")
        self.assertEqual(rc, 0)
        self.assertTrue(report["ok"])
        self.assertEqual(report["tests"], ["T.test_decorated_skip", "T.test_expected", "T.test_fast", "T.test_runtime_skip", "T.test_subskip"])
        # collectedDurations: every test that ran, the runtime skip and the expected failure included, not the decorated skip
        self.assertEqual(sorted(report["durations"]), ["T.test_expected", "T.test_fast", "T.test_runtime_skip", "T.test_subskip"])
        self.assertTrue(all(isinstance(v, float) and v >= 0 for v in report["durations"].values()), report)  # the unit: the 20 ms case
        # a skip inside a subTest is the test's own skip (unittest records the _SubTest; the report names its test)
        self.assertEqual(report["skipped"], ["T.test_decorated_skip", "T.test_runtime_skip", "T.test_subskip"])
        self.assertEqual(report["expected_failures"], ["T.test_expected"])
        self.assertEqual((report["run"], report["failures"], report["errors"]), (5, 0, 0))

    def test_one_test_alone_and_the_listing(self):
        with tree(**{"scripts/d_test.py": D_TEST}) as d:
            rc, one = drive(d, "scripts/a_test.py", "T.test_fast")
            rc2, listing = drive(d, "scripts/a_test.py", "*", "--list")
            rc3, slow = drive(d, "scripts/d_test.py", "T.test_slow")
        self.assertEqual((rc, rc2, rc3), (0, 0, 0))
        self.assertEqual(list(one["durations"]), ["T.test_fast"])
        self.assertEqual(listing, {"tests": ["T.test_fast", "T.test_other"]})
        self.assertGreaterEqual(slow["durations"]["T.test_slow"], 20)  # a 20 ms sleep, in milliseconds

    def test_a_failing_run_and_an_unknown_test_are_reported_not_passed(self):
        with tree(**{"scripts/f_test.py": F_TEST}) as d:
            rc, failed = drive(d, "scripts/f_test.py", "*")
            rc2, unknown = drive(d, "scripts/a_test.py", "Nope.test_x")
        self.assertEqual((rc, failed["ok"], failed["failures"]), (1, False, 1))
        self.assertEqual((rc2, unknown["ok"]), (1, False))
        self.assertIn("has no attribute 'Nope'", unknown["load_errors"][0])

    def test_two_tests_with_one_class_dot_test_key_are_a_load_error(self):
        # A module-level alias of a class (or an imported class with a local namesake, or a load_tests adding a class
        # again): unittest collects the test twice, the report's `Class.test` keys would mix their durations and a
        # `*` subject would get each run twice; the driver refuses the file, the harness never measures it.
        with tree(**{"scripts/alias_test.py": A_TEST + "\n\n    U = T\n"}) as d:
            rc, report = drive(d, "scripts/alias_test.py", "*")
            with self.assertRaisesRegex(cp.Problem, "does not load: .*T.test_fast collected 2 times"):
                cp.py_subjects(pathlib.Path(d), [("scripts/alias_test.py", "T.test_fast")], 1, log=QUIET)
        self.assertEqual((rc, report["ok"], report["tests"]), (1, False, []))
        self.assertEqual(report["load_errors"], ["T.test_fast collected 2 times (alias_test.T.test_fast): one Class.test per test",
                                                 "T.test_other collected 2 times (alias_test.T.test_other): one Class.test per test"])


class Report(unittest.TestCase):
    def test_the_report_is_the_sentinel_line_after_whatever_the_tests_printed(self):
        out = 'hello from a test\n{"ok": false}\n' + cp.SENTINEL + '{"ok": true, "durations": {"T.t": 1.5}}\n'
        self.assertEqual(cp.py_report(out)["durations"], {"T.t": 1.5})
        with self.assertRaisesRegex(cp.Problem, "no report from the driver"):
            cp.py_report("Traceback (most recent call last):\n  boom\n")
        with self.assertRaisesRegex(cp.Problem, "no report from the driver"):
            cp.py_report('{"ok": true, "durations": {}}')  # bare JSON: a test could print that
        with self.assertRaisesRegex(cp.Problem, "malformed report"):
            cp.py_report(cp.SENTINEL + '{"ok": true}')


class Measure(unittest.TestCase):
    def test_one_test_gets_n_durations_alone_and_in_its_file(self):
        with tree() as d:
            (sub,) = cp.py_subjects(pathlib.Path(d), [("scripts/a_test.py", "T.test_fast")], 3, log=QUIET)
        self.assertEqual((sub["file"], sub["test"]), ("scripts/a_test.py", "T.test_fast"))
        self.assertEqual(sub["command"], "python3 -I scripts/clock_p99.py drive scripts/a_test.py T.test_fast")
        self.assertEqual((len(sub["alone"]), len(sub["package"])), (3, 3))
        self.assertTrue(all(isinstance(x, float) and x >= 0 for x in sub["alone"] + sub["package"]))

    def test_each_series_comes_from_its_own_report(self):
        # Canned reports in place of the driver: the alone series is the targeted run's duration, the package series
        # the whole-file run's, run for run, for every test of a star subject.
        def fake_run(cmd, **_):
            target = cmd[-1]
            if "--list" in cmd:
                return reply(cmd, tests=["T.test_fast", "T.test_other"])
            fake_run.calls.append(target)
            n = len(fake_run.calls)  # each run's durations differ: a harness repeating a value, or keeping a minimum, shows
            ms = {"T.test_fast": 10.0 + n, "T.test_other": 20.0 + n} if target == "*" else {target: 1.0 + n}
            return reply(cmd, ok=True, durations=ms)
        fake_run.calls = []
        with tree() as d, mock.patch.object(cp.subprocess, "run", fake_run):
            subs = cp.py_subjects(pathlib.Path(d), [("scripts/a_test.py", "*")], 2, log=QUIET)
        self.assertEqual(fake_run.calls, ["T.test_fast", "T.test_other", "*"] * 2)
        self.assertEqual([(s["test"], s["alone"], s["package"]) for s in subs],
                         [("T.test_fast", [2.0, 5.0], [13.0, 16.0]), ("T.test_other", [3.0, 6.0], [23.0, 26.0])])

    def test_an_unknown_test_is_refused_by_name(self):
        with tree() as d, self.assertRaisesRegex(cp.Problem, "no test T.test_missing"):
            cp.py_subjects(pathlib.Path(d), [("scripts/a_test.py", "T.test_missing")], 1, log=QUIET)
        with tree() as d, self.assertRaisesRegex(cp.Problem, "not a file of the tree"):
            cp.py_subjects(pathlib.Path(d), [("scripts/b_test.py", "*")], 1, log=QUIET)

    def test_a_failing_run_is_a_problem_never_a_duration(self):
        with tree(**{"scripts/f_test.py": F_TEST}) as d, self.assertRaisesRegex(cp.Problem, "did not pass \\(failures 1"):
            cp.py_subjects(pathlib.Path(d), [("scripts/f_test.py", "T.test_fails")], 1, log=QUIET)

    def test_a_test_that_skips_in_its_body_is_a_problem(self):
        with tree(**{"scripts/s_test.py": S_TEST}) as d, self.assertRaisesRegex(cp.Problem, "test_runtime_skip'\\] skipped in this run"):
            cp.py_subjects(pathlib.Path(d), [("scripts/s_test.py", "T.test_runtime_skip")], 1, log=QUIET)

    def test_a_test_skipped_by_a_decorator_is_a_problem(self):
        with tree(**{"scripts/s_test.py": S_TEST}) as d, self.assertRaisesRegex(cp.Problem, "test_decorated_skip'\\] skipped in this run"):
            cp.py_subjects(pathlib.Path(d), [("scripts/s_test.py", "T.test_decorated_skip")], 1, log=QUIET)

    def test_a_test_whose_subtests_skip_is_a_problem(self):
        with tree(**{"scripts/s_test.py": S_TEST}) as d, self.assertRaisesRegex(cp.Problem, "test_subskip'\\] skipped in this run"):
            cp.py_subjects(pathlib.Path(d), [("scripts/s_test.py", "T.test_subskip")], 1, log=QUIET)

    def test_an_expected_failure_is_a_problem(self):
        with tree(**{"scripts/s_test.py": S_TEST}) as d, self.assertRaisesRegex(cp.Problem, "test_expected'\\] expected failures"):
            cp.py_subjects(pathlib.Path(d), [("scripts/s_test.py", "T.test_expected")], 1, log=QUIET)

    def test_a_report_without_the_subject_is_a_problem(self):
        def fake_run(cmd, **_):
            return reply(cmd, tests=["T.test_fast"], ok=True, durations={})
        with tree() as d, mock.patch.object(cp.subprocess, "run", fake_run), \
                self.assertRaisesRegex(cp.Problem, "no duration for \\['T.test_fast'\\]"):
            cp.py_subjects(pathlib.Path(d), [("scripts/a_test.py", "T.test_fast")], 1, log=QUIET)

    def test_a_run_that_outlives_its_tests_is_a_problem_naming_the_held_pipes(self):
        # A helper the tests started and left behind holds the captured stdout and stderr: `subprocess.run` returns
        # only when it exits (CPython issue 31935), long after the tests' own durations. The harness fails closed
        # instead of measuring that wait (TB2b: one minute per run for a two-second file). Time comes from a fake
        # clock: the driver's wall time is 6 s against 1 ms of tests.
        def fake_run(cmd, **_):
            return reply(cmd, tests=["T.test_fast"], ok=True, durations={"T.test_fast": 1.0})
        with tree() as d, mock.patch.object(cp.subprocess, "run", fake_run), \
                mock.patch.object(cp.time, "monotonic", side_effect=[10.0, 16.0]), \
                self.assertRaisesRegex(cp.Problem, "T.test_fast: the process outlived its tests by 6.0 s: a helper process"):
            cp.py_subjects(pathlib.Path(d), [("scripts/a_test.py", "T.test_fast")], 1, log=QUIET)

    def test_a_sibling_that_skips_does_not_spoil_the_subject_in_its_file(self):
        with tree(**{"scripts/s_test.py": S_TEST}) as d:
            (sub,) = cp.py_subjects(pathlib.Path(d), [("scripts/s_test.py", "T.test_fast")], 2, log=QUIET)
        self.assertEqual(len(sub["package"]), 2)


class Evidence(unittest.TestCase):
    def test_run_writes_the_evidence_the_lint_reads_with_what_it_observed(self):
        lines = []
        with tree() as d, mock.patch.object(cp, "observe", lambda: dict(OBSERVED)):
            out = pathlib.Path(d) / "ev/a.json"
            rc = harness(d, "run", "--out", str(out), "--image", IMG, "--subject", SUBJECT, runs=2, log=lines.append)
            ev = json.loads(out.read_text())
        self.assertEqual(rc, 0)
        self.assertEqual({k: ev[k] for k in ("schema", "image", "cpus", "runner", "observed")},
                         {"schema": 1, "image": IMG, "cpus": 4, "runner": "py", "observed": OBSERVED})
        bad = []
        row = {"measured": {"image": IMG, "cpus": 4}}
        cl.evidence_subjects(ev, {"scripts/a_test.py"}, row, lambda f, w: bad.append(f"{f}: {w}"))
        # Two runs here: the lint's only complaint is the count, short of its 99, in each context.
        self.assertEqual(bad, [f"runs: scripts/a_test.py {ctx}: 2 durations, want >= 99 numbers >= 0" for ctx in ("alone", "package")])
        self.assertEqual([(s["file"], s["test"]) for s in ev["subjects"]], [("scripts/a_test.py", "T.test_fast")])
        self.assertTrue(any("no host factor for py" in line for line in lines), lines)

    def test_a_quota_or_a_cpu_count_that_contradicts_cpus_is_refused(self):
        cp.check_quota(OBSERVED, 4)  # the image: a quota of 4
        cp.check_quota(CI_OBSERVED, 4)  # the CI container: no quota, 4 CPUs
        with self.assertRaisesRegex(cp.Problem, "quota is 2 cpus, --cpus says 4"):
            cp.check_quota(dict(OBSERVED, cpu_quota=2.0), 4)
        with self.assertRaisesRegex(cp.Problem, "no cgroup CPU quota and 32 CPUs, --cpus says 4"):
            cp.check_quota(dict(OBSERVED, cpu_quota=None), 4)  # the development host outside the image
        with tree() as d, mock.patch.object(cp, "observe", lambda: dict(OBSERVED, cpu_quota=2.0)):
            rc = harness(d, "run", "--out", f"{d}/x.json", "--image", IMG, "--subject", SUBJECT, runs=2)
            self.assertEqual(rc, 1)
            self.assertFalse(pathlib.Path(d, "x.json").exists())

    def test_observe_reads_the_interpreter_the_os_and_the_cgroup_quota(self):
        got = cp.observe()
        self.assertEqual(got["python"], ".".join(map(str, sys.version_info[:3])))
        self.assertRegex(got["os"], r"^\S+ \S+$")
        self.assertTrue(got["cpu_quota"] is None or got["cpu_quota"] > 0)
        self.assertGreaterEqual(got["cpus"], 1)

    def test_the_floor_is_the_largest_u_of_both_contexts_with_the_factors(self):
        lines = []
        table = {"schema": 1, "factors": {"contention": 2, "host": {"py": {"value": 1.37, "evidence": "x"}}}, "bounds": []}
        with tree(**{"testdata/clock-bounds.json": table}) as d:
            sub = {"file": "scripts/a_test.py", "test": "T.test_fast", "alone": [1001.0] * 99, "package": [1000.0] * 99}
            cp.floors(pathlib.Path(d), "py", [sub], log=lines.append)
            sub["package"] = [1201.0] * 99
            cp.floors(pathlib.Path(d), "py", [sub], log=lines.append)
        self.assertIn("U 1001.0 ms over 99 runs, floor 2743 ms (h 1.37, c 2)", lines[0])
        self.assertIn("U 1201.0 ms over 99 runs, floor 3291 ms", lines[1])

    def test_a_run_count_under_two_or_a_cpu_count_that_is_not_one_is_a_usage_error(self):
        # U is a spread: one run has none (statistics.stdev wants two), and nothing is written before U is computed.
        with tree() as d:
            for runs in (0, 1):
                self.assertEqual(harness(d, "run", "--out", f"{d}/x.json", "--image", IMG, "--subject", SUBJECT, runs=runs), 2)
            self.assertFalse(pathlib.Path(d, "x.json").exists())
            for cpus in ("nan", "inf", "0", "-4", "four"):
                with self.assertRaises(SystemExit):
                    harness(d, "run", "--out", f"{d}/x.json", "--image", IMG, "--cpus", cpus, "--subject", SUBJECT)
        self.assertEqual(cp.cpu_count("4.0"), 4)


class Image(unittest.TestCase):
    def test_measure_runs_in_the_pinned_image_through_ci_image_sh(self):
        lines = []
        with tree() as d:
            rc = harness(d, "measure", "--out", "gates/X/ev.json", "--subject", SUBJECT, "--dry-run", log=lines.append)
        self.assertEqual(rc, 0)
        (cmd,) = lines
        self.assertTrue(cmd.startswith(f"{d}/scripts/ci-image.sh --cpus 4 -- python3 -I scripts/clock_p99.py run "), cmd)
        self.assertIn(f" --out gates/X/ev.json --image {IMG} --cpus 4 --subject {SUBJECT}", cmd)
        self.assertIn(" --runs 5 ", cmd)

    def test_measure_refuses_an_output_outside_the_tree(self):
        with tree() as d:
            rc = harness(d, "measure", "--out", "/tmp/ev.json", "--subject", SUBJECT, "--dry-run")
        self.assertEqual(rc, 1)

    def test_host_dry_run_shows_the_image_command_or_the_bare_one_in_ci(self):
        lines = []
        with tree() as d:
            harness(d, "host", "--out", "h.json", "--subject", SUBJECT, "--dry-run", runs=21, log=lines.append)
            harness(d, "host", "--ci", "--out", "h.json", "--subject", SUBJECT, "--dry-run", runs=21, log=lines.append)
        self.assertIn(f"scripts/ci-image.sh --cpus 4 -- python3 -I scripts/clock_p99.py run --alone --runner py --runs 21 --out … --image {IMG} --cpus 4 --subject {SUBJECT}", lines[0])
        self.assertTrue(lines[1].endswith(" drive scripts/a_test.py T.test_fast"), lines[1])

    def test_the_podman_command_is_ci_image_sh_s_with_the_pin_and_the_runners_quota(self):
        # The real scripts/ci-image.sh, a stub `podman` first on PATH that records its arguments: what the container
        # engine is asked for (the pinned digest, --cpus 4, 8 GB without swap, the tree mounted at its own path, the
        # SELinux label lifted) and the inner command.
        with tree() as d:
            root = pathlib.Path(d)
            shutil.copy(HERE / "ci-image.sh", root / "scripts/ci-image.sh")
            record = root / "podman.args"
            stub = root / "bin/podman"
            stub.parent.mkdir()
            stub.write_text(f'#!/usr/bin/env bash\nprintf "%s\\n" "$@" > {record}\n')
            stub.chmod(0o755)
            with mock.patch.dict(os.environ, {"PATH": f"{stub.parent}:{os.environ['PATH']}"}):
                rc = harness(d, "measure", "--out", "gates/X/ev.json", "--subject", SUBJECT)
            self.assertTrue(record.is_file(), "podman was not run")
            args = record.read_text().splitlines()
        self.assertEqual(rc, 0)
        self.assertEqual(args[0], "run")
        i = args.index(IMG)
        engine = args[:i]  # the engine's own arguments, before the image; the inner command repeats --cpus 4 after it
        pairs = list(zip(engine, engine[1:]))
        for flag in (("--cpus", "4"), ("--memory", "8g"), ("--memory-swap", "8g"), ("--security-opt", "label=disable"),
                     ("-v", f"{d}:{d}"), ("-e", "CI=1")):
            self.assertIn(flag, pairs, engine)
        self.assertIn("--userns=keep-id", engine)
        self.assertEqual(args[i + 1:], ["python3", "-I", "scripts/clock_p99.py", "run", "--runner", "py", "--runs", "5",
                                        "--out", "gates/X/ev.json", "--image", IMG, "--cpus", "4", "--subject", SUBJECT])


class Host(unittest.TestCase):
    def test_host_ci_writes_the_ci_series_and_merge_gives_the_factor(self):
        lines = []
        with tree() as d, mock.patch.object(cp, "observe", lambda: dict(CI_OBSERVED)):
            root = pathlib.Path(d)
            rc = harness(d, "host", "--ci", "--out", str(root / "ci.json"), "--subject", SUBJECT, runs=3, log=lines.append)
            ci = json.loads((root / "ci.json").read_text())
            self.assertEqual(rc, 0)
            self.assertEqual((ci["runner"], ci["subject"], ci["image"], ci["cpus"], ci["observed"], len(ci["ci"])),
                             ("py", SUBJECT, IMG, 4, CI_OBSERVED, 3))
            self.assertNotIn("package", ci)
            local = dict(ci, local=[10.0] * 10 + [20.0] + [30.0] * 10)  # 21 values, the lint's minimum: median 20
            del local["ci"]
            ci["ci"] = [30.0] * 10 + [40.0] * 10 + [20.0]  # median 30
            (root / "local.json").write_text(json.dumps(local))
            (root / "ci.json").write_text(json.dumps(ci))
            rc = cp.main(["host-merge", str(root / "local.json"), str(root / "ci.json"), "--run", "77", "--out", str(root / "host-py.json")], log=lines.append)
            merged = json.loads((root / "host-py.json").read_text())
            lint = cl.factors_problems(root, {"host-py.json"}, {"contention": 2, "host": {"py": {"value": 1.5, "evidence": "host-py.json"}}})
        self.assertEqual(rc, 0)
        self.assertEqual(lint[0], [])
        self.assertEqual({k: merged[k] for k in ("runner", "subject", "image", "cpus", "local", "ci", "run")},
                         {"runner": "py", "subject": SUBJECT, "image": IMG, "cpus": 4, "local": local["local"], "ci": ci["ci"], "run": 77})
        self.assertEqual(merged["observed"], {"local": CI_OBSERVED, "ci": CI_OBSERVED})  # each side's, as measured
        self.assertIn("medians local 20.0 ms, ci 30.0 ms: h = 1.50", lines[-1])

    def test_host_measures_the_alone_series_only(self):
        def fake_run(cmd, **_):
            fake_run.calls.append(cmd[-2] if cmd[-1] == "--list" else cmd[-1])
            if "--list" in cmd:
                return reply(cmd, tests=["T.test_fast"])
            return reply(cmd, ok=True, durations={"T.test_fast": 1.0})
        fake_run.calls = []
        with tree() as d, mock.patch.object(cp.subprocess, "run", fake_run), mock.patch.object(cp, "observe", lambda: dict(OBSERVED)):
            rc = harness(d, "host", "--ci", "--out", f"{d}/ci.json", "--subject", SUBJECT, runs=3)
        self.assertEqual(rc, 0)
        self.assertEqual(fake_run.calls, ["*", "T.test_fast", "T.test_fast", "T.test_fast"])  # the listing, then alone runs only

    def test_a_ci_faster_than_the_host_gives_a_factor_of_one(self):
        lines = []
        with tree() as d:
            root = pathlib.Path(d)
            base = {"runner": "py", "subject": SUBJECT, "image": IMG, "cpus": 4, "observed": CI_OBSERVED}
            (root / "local.json").write_text(json.dumps({**base, "local": [40.0] * 21}))
            (root / "ci.json").write_text(json.dumps({**base, "ci": [20.0] * 21}))
            rc = cp.main(["host-merge", str(root / "local.json"), str(root / "ci.json"), "--run", "77", "--out", str(root / "h.json")], log=lines.append)
        self.assertEqual(rc, 0)
        self.assertIn("medians local 40.0 ms, ci 20.0 ms: h = 1.00", lines[-1])

    def test_merge_refuses_two_different_measurements(self):
        # The two sides must describe one measurement: the same runner, subject, pinned image and cpus, and the same
        # environment as each process observed it (the image is read from the pin on both sides, `observed` is the
        # proof); each series at least the lint's 21 durations.
        base = {"runner": "py", "subject": SUBJECT, "image": IMG, "cpus": 4, "observed": CI_OBSERVED}
        with tree() as d:
            root = pathlib.Path(d)
            (root / "local.json").write_text(json.dumps({**base, "local": [10.0] * 21}))
            for other in ({"subject": "scripts/a_test.py::T.test_other"}, {"cpus": 2}, {"image": "x"}, {"runner": None},
                          {"observed": dict(CI_OBSERVED, python="3.15.3")}, {"observed": dict(CI_OBSERVED, os="fedora 45")},
                          {"observed": None}):
                (root / "ci.json").write_text(json.dumps({**base, **other, "ci": [10.0] * 21}))
                rc = cp.main(["host-merge", str(root / "local.json"), str(root / "ci.json"), "--run", "77", "--out", str(root / "h.json")], log=QUIET)
                self.assertEqual(rc, 1, other)
                self.assertFalse((root / "h.json").exists())
            for short in ([], [10.0] * 20, [10.0] * 20 + [0.0]):
                (root / "ci.json").write_text(json.dumps({**base, "ci": short}))
                rc = cp.main(["host-merge", str(root / "local.json"), str(root / "ci.json"), "--run", "77", "--out", str(root / "h.json")], log=QUIET)
                self.assertEqual(rc, 1, short)
            self.assertFalse((root / "h.json").exists())

    def test_host_wants_one_test(self):
        with tree() as d:
            rc = harness(d, "host", "--ci", "--out", f"{d}/h.json", "--subject", "scripts/a_test.py::*", runs=3)
        self.assertEqual(rc, 1)


if __name__ == "__main__":
    unittest.main()
