#!/usr/bin/env python3
"""The clock-bound measurement harness (block TB1c1; docs/plans/2026-12-29-tb1c1-clock-harness.md): the durations a
declared liveness bound's floor rests on (docs/plans/2026-12-22-tb1-clock-bounds.md, « Measuring on the CI image »),
measured by the runner's own clock on the pinned CI image, written as the evidence scripts/clock_lint.py reads.

    scripts/clock_p99.py run --runner py --subject FILE[::TEST]… --runs N --out EVIDENCE.json --image DIGEST [--cpus 4]
    scripts/clock_p99.py measure --runner py --subject … --runs N --out EVIDENCE.json [--cpus 4] [--dry-run]
    scripts/clock_p99.py host [--ci] --runner py --subject FILE::TEST --runs N --out SERIES.json [--cpus 4] [--dry-run]
    scripts/clock_p99.py host-merge LOCAL.json CI.json --run ID --out testdata/clock-bounds/host-<runner>.json
    scripts/clock_p99.py drive FILE TEST|* [--list]        (the py runner's driver: one unittest run, a JSON report)

`run` measures where it stands (inside the image, or any host the caller vouches for with --image): for each subject,
N durations of the test **alone** (one process per run, the test by itself) and N **in its file** (the whole file per
run, the subject's duration from the same report), each process started from the file's directory with that directory
first on sys.path (what every tooling test does for its siblings; `test:py`'s perf entry runs there, its scripts entry
runs the same modules from the root). The duration is unittest's own: `TestResult.collectedDurations` (Python 3.12,
`TestResult.addDuration`, kept for every test that ran whatever the runner prints), read unrounded by the `drive`
subcommand, never the text report rounded to a millisecond. A run whose
process fails, whose subject skipped (alone or in its file), was an expected failure or an unexpected success, or
whose report lacks the subject, is a problem, never a zero. It records what the process observed about itself
(`observed`: the interpreter's version, the OS release, the cgroup CPU quota, the CPUs of its affinity mask), refuses
a quota, or without one a CPU count, that contradicts `--cpus`, and writes `{"schema": 1, "image", "cpus", "runner", "observed", "subjects": [{"file", "test", "command",
"alone": [ms…], "package": [ms…]}]}`, printing each subject's U (clock_lint.upper: the largest of 999 runs, else
max(largest, μ + 31.6 σ)) with the floor ⌈U × h × c⌉ when the table has the runner's host factor.

`measure` is `run` inside the pinned image through scripts/ci-image.sh (the image's digest and the runner's quota come
from there); run it under `scripts/heavy.sh --exclusive` on a machine at rest. `host` measures one subject's alone
series only: on the development host inside the image (the `local` series), or in the CI job itself (`--ci`: the
step already runs in the container; the `ci` series). `host-merge` joins the two into the lint's host evidence
`{"runner", "subject", "image", "cpus", "observed", "local", "ci", "run"}` once they measured the same thing;
h = max(1, median ci / median local), rounded up to the hundredth, is the table's `factors.host.<runner>`.

Self-contained (run with `python3 -I`): the standard library, scripts/clock_lint.py for the statistics, podman through
scripts/ci-image.sh only. Fails closed: a subject that cannot be measured N times stops the harness with its reason.
"""
from __future__ import annotations

import argparse
import io
import json
import math
import os
import pathlib
import platform
import posixpath
import statistics
import subprocess
import sys
import time
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from clock_lint import HOST_RUNS, PIN, SCHEMA, TABLE, is_number, pinned_image as lint_pin, read_json, series_ok, upper  # noqa: E402

ROOT = pathlib.Path(__file__).resolve().parent.parent
DRIVER = pathlib.Path(__file__).resolve()
RUNNERS = ("py",)
FLAGS = ("skipped", "expected_failures")  # unittest passes a run that has these; an unexpected success fails it
HELD_MS = 5000  # a driver process that outlives its tests' durations by more: a grandchild holds the captured pipes (TB2b)
SENTINEL = "CLOCK_P99_REPORT "  # the driver's report is its last stdout line, after whatever the tests printed


class Problem(Exception):
    """A measurement that cannot stand: the harness stops and names it."""


# ── The driver: one unittest run, a JSON report ──────────────────────────────────────────────────────────────────────

def test_key(test_id: str) -> str:
    """`Class.test` of a test id (`module.Class.test`), the subject's form."""
    return ".".join(test_id.split(".")[-2:])


def _leaves(suite):
    for t in suite:
        if isinstance(t, unittest.TestSuite):
            yield from _leaves(t)
        else:
            yield t


def drive(file: str, target: str, list_only: bool) -> dict:
    """Runs the file's tests (one, or every one for `*`) from the file's directory and reports unittest's own
    durations in ms (collectedDurations, unrounded), the flagged tests and the verdict."""
    path = pathlib.Path(file).resolve()
    os.chdir(path.parent)
    sys.path.insert(0, str(path.parent))
    loader = unittest.TestLoader()
    name = path.stem if target == "*" else f"{path.stem}.{target}"
    suite = loader.loadTestsFromName(name)
    if loader.errors:
        return {"tests": [], "ok": False, "load_errors": [e.strip().splitlines()[-1] for e in loader.errors]}
    ids: dict[str, list[str]] = {}
    for t in _leaves(suite):
        ids.setdefault(test_key(t.id()), []).append(t.id())
    twice = {k: v for k, v in ids.items() if len(v) > 1}
    if twice:  # a module-level alias of a class, an imported class with a local namesake, a load_tests adding a class
        # again: the report's keys would mix their durations, so the file is refused before any run
        return {"tests": [], "ok": False, "load_errors": [f"{k} collected {len(v)} times ({', '.join(sorted(set(v)))}): "
                                                          "one Class.test per test" for k, v in sorted(twice.items())]}
    tests = sorted(ids)
    if list_only:
        return {"tests": tests}
    result = unittest.TextTestRunner(stream=io.StringIO(), verbosity=0).run(suite)  # collectedDurations: always kept
    return {"tests": tests, "ok": result.wasSuccessful(), "run": result.testsRun, "failures": len(result.failures),
            "errors": len(result.errors),
            "durations": {test_key(name.split("(")[-1].rstrip(")")): secs * 1000
                          for name, secs in result.collectedDurations},
            "skipped": sorted({test_key(getattr(t, "test_case", t).id()) for t, _ in result.skipped}),  # a subTest's skip is its test's
            "expected_failures": [test_key(t.id()) for t, _ in result.expectedFailures],
            "unexpected_successes": [test_key(t.id()) for t in result.unexpectedSuccesses]}


# ── The py runner ─────────────────────────────────────────────────────────────────────────────────────────────────────

def pinned_image(root: pathlib.Path) -> str:
    image = lint_pin(root)
    if image is None:
        raise Problem(f"{PIN}: no CI_IMAGE")
    return image


def parse_subject(arg: str) -> tuple[str, str]:
    """`FILE[::TEST]`: the tree-relative file and the test (`Class.test`, or `*` for every test of the file)."""
    file, _, test = arg.partition("::")
    if not file.endswith(".py") or "/" not in file or file.startswith("/") or ".." in file.split("/") \
            or posixpath.normpath(file) != file:  # normalized, as the lint's tree_path wants it in the evidence
        raise Problem(f"subject {arg!r}: want a tree-relative Python test file, with ::Class.test or ::* after it")
    return file, test or "*"


def py_command(root: pathlib.Path, file: str, target: str | None) -> list[str]:
    """The driver on the file, alone on one test (target) or on the whole module (None), run from the tree."""
    return [sys.executable, "-I", str(DRIVER), "drive", file, target or "*"]


def py_report(output: str) -> dict:
    """The driver's report (its sentinel line, the last one; the tests' own prints before it are not read), or a
    problem for anything else (a crash before the report)."""
    lines = [l for l in output.splitlines() if l.startswith(SENTINEL)]
    if not lines:
        raise Problem(f"no report from the driver: {output.strip()[-300:]!r}")
    try:
        report = json.loads(lines[-1][len(SENTINEL):])
    except ValueError:
        report = None
    if not isinstance(report, dict) or ("tests" not in report and not isinstance(report.get("durations"), dict)):
        raise Problem(f"malformed report from the driver: {output.strip()[-300:]!r}")
    return report


def py_drive(root: pathlib.Path, file: str, target: str | None, *flags: str) -> tuple[subprocess.CompletedProcess, dict]:
    """One driver process from the tree and its report; without a report, a problem with the process's stderr."""
    r = subprocess.run([*py_command(root, file, target), *flags], cwd=root, capture_output=True, text=True)
    try:
        return r, py_report(r.stdout)
    except Problem as e:
        raise Problem(f"{file}::{target or '*'}: {e} {r.stderr.strip()[-300:]!r}") from None


def py_tests(root: pathlib.Path, file: str) -> list[str]:
    """Every `Class.test` of the file, as unittest loads it."""
    _, report = py_drive(root, file, None, "--list")
    if report.get("load_errors"):
        raise Problem(f"{file}: does not load: {report['load_errors']}")
    return report["tests"]


def py_measure_once(root: pathlib.Path, file: str, target: str | None, wanted: list[str]) -> dict[str, float]:
    """One run of the file (target None) or of one test, the wanted tests' durations from its report."""
    t = time.monotonic()
    r, report = py_drive(root, file, target)
    wall = (time.monotonic() - t) * 1000  # the process's wall time, against its tests' durations below
    where = f"{file}::{target or '*'}"
    if r.returncode != 0 or not report.get("ok"):
        raise Problem(f"{where}: the run did not pass (failures {report.get('failures')}, errors {report.get('errors')}, "
                      f"unexpected successes {len(report.get('unexpected_successes', []))})")
    held = wall - sum(report.get("durations", {}).values())
    if held > HELD_MS:
        raise Problem(f"{where}: the process outlived its tests by {held / 1000:.1f} s: a helper process the tests started "
                      "still held their stdout or stderr (exec the long command, or send its output to /dev/null), or the "
                      "file's imports and setUpModule/setUpClass, which the durations leave out, take that long")
    for flag in FLAGS:
        hit = [t for t in wanted if t in report.get(flag, [])]
        if hit:
            raise Problem(f"{where}: {hit} {flag.replace('_', ' ')} in this run: no measurement of a test that did not run "
                          "to its end")
    found = {t: report["durations"].get(t) for t in wanted}
    missing = [t for t, v in found.items() if v is None]
    if missing:
        raise Problem(f"{where}: the report has no duration for {missing} (not run)")
    return found


def py_subjects(root: pathlib.Path, subjects: list[tuple[str, str]], runs: int, log=print, *,
                package: bool = True) -> list[dict]:
    """Each subject's series: `alone` (one process per test per run) and, unless `package` is off (the host factor's
    alone-only series), `package` (the whole file per run, every wanted duration from that one report)."""
    out = []
    for file, test in subjects:
        if not (root / file).is_file():
            raise Problem(f"{file}: not a file of the tree")
        known = py_tests(root, file)
        if test != "*" and test not in known:
            raise Problem(f"{file}: no test {test} (want Class.test among {known[:5]}…)")
        tests = known if test == "*" else [test]
        alone = {t: [] for t in tests}
        in_file = {t: [] for t in tests}
        for i in range(runs):
            for t in tests:
                alone[t].append(py_measure_once(root, file, t, [t])[t])
            if package:
                got = py_measure_once(root, file, None, tests)
                for t in tests:
                    in_file[t].append(got[t])
            if (i + 1) % 10 == 0 or i + 1 == runs:
                log(f"{file}::{test}: {i + 1}/{runs} runs")
        for t in tests:
            out.append({"file": file, "test": t, "command": " ".join(["python3", "-I", "scripts/clock_p99.py", "drive", file, t]),
                        "alone": alone[t], "package": in_file[t]})
    return out


def observe() -> dict:
    """What this process sees of its environment: the interpreter, the OS release, the cgroup v2 CPU quota (cpus, or
    None when unlimited or unreadable): the evidence's proof that it was measured where it says."""
    try:
        release = platform.freedesktop_os_release()
    except OSError:
        release = {}
    quota = None
    try:
        q, period = pathlib.Path("/sys/fs/cgroup/cpu.max").read_text().split()[:2]
        if q != "max":
            quota = int(q) / int(period)
    except (OSError, ValueError):
        pass
    try:
        cpus = len(os.sched_getaffinity(0))
    except (AttributeError, OSError):
        cpus = os.cpu_count()
    return {"python": platform.python_version(), "os": f"{release.get('ID', '?')} {release.get('VERSION_ID', '?')}",
            "cpu_quota": quota, "cpus": cpus}


def cpu_count(arg: str) -> float:
    """`--cpus`: a positive finite count; 4 stays an integer, as the table's `measured.cpus` says it."""
    n = float(arg)
    if not math.isfinite(n) or n <= 0:
        raise argparse.ArgumentTypeError(f"{arg}: want a positive CPU count")
    return int(n) if n.is_integer() else n


def check_quota(observed: dict, cpus: float) -> None:
    """The process has `cpus` CPUs: a cgroup quota of that many (the image under scripts/ci-image.sh), or no quota and
    that many CPUs in its affinity mask (the CI job's container: the runner's size is its CPU count, Docker sets no
    quota). Anything else would make the evidence lie about where it was measured."""
    q, n = observed.get("cpu_quota"), observed.get("cpus")
    if q is not None and abs(q - cpus) > 1e-9:
        raise Problem(f"the cgroup CPU quota is {q:g} cpus, --cpus says {cpus:g}: the evidence would lie about its quota")
    if q is None and n != cpus:
        raise Problem(f"no cgroup CPU quota and {n} CPUs, --cpus says {cpus:g}: the evidence would lie about its CPUs")


def floors(root: pathlib.Path, runner: str, subjects: list[dict], log=print) -> None:
    """Each subject's U and, when the table has the runner's host factor, its floor."""
    table, why = read_json(root / TABLE)
    factors = table.get("factors", {}) if isinstance(table, dict) and not why else {}
    host = factors.get("host", {}).get(runner, {}).get("value") if isinstance(factors.get("host"), dict) else None
    contention = factors.get("contention")
    for s in subjects:
        u = max(upper(s["alone"]), upper(s["package"])) if s["package"] else upper(s["alone"])
        line = f"{s['file']}::{s['test']}: U {u:.1f} ms over {len(s['alone'])} runs"
        if is_number(host) and is_number(contention):
            line += f", floor {math.ceil(u * host * contention)} ms (h {host}, c {contention})"
        else:
            line += f" (no host factor for {runner} in {TABLE}: no floor yet)"
        log(line)


def evidence(image: str, cpus: float, runner: str, observed: dict, subjects: list[dict]) -> dict:
    return {"schema": SCHEMA, "image": image, "cpus": cpus, "runner": runner, "observed": observed, "subjects": subjects}


def write_json(path: pathlib.Path, value: dict) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, indent=1) + "\n")


def cmd_run(args, root: pathlib.Path, log) -> int:
    subjects = [parse_subject(s) for s in args.subject]
    observed = observe()
    check_quota(observed, args.cpus)
    measured = py_subjects(root, subjects, args.runs, log, package=not args.alone)
    floors(root, args.runner, measured, log)  # before the evidence exists: a series U cannot be computed on is none
    write_json(pathlib.Path(args.out), evidence(args.image, args.cpus, args.runner, observed, measured))
    log(f"wrote {args.out} (python {observed['python']}, {observed['os']}, quota {observed['cpu_quota']}"
        f"{', alone series only' if args.alone else ''})")
    return 0


def image_command(root: pathlib.Path, inner: list[str], cpus: float) -> list[str]:
    return [str(root / "scripts/ci-image.sh"), "--cpus", str(cpus), "--", "python3", "-I", "scripts/clock_p99.py", *inner]


def in_image(root: pathlib.Path, inner: list[str], cpus: float, dry_run: bool, log) -> int:
    cmd = image_command(root, inner, cpus)
    if dry_run:
        log(" ".join(cmd))
        return 0
    r = subprocess.run(cmd, cwd=root)
    if r.returncode != 0:
        raise Problem(f"the run in the image failed (exit {r.returncode})")
    return 0


def run_inner(args, root: pathlib.Path, out: str, *subjects: str, alone: bool = False) -> list[str]:
    return ["run", *(["--alone"] if alone else []), "--runner", args.runner, "--runs", str(args.runs), "--out", out,
            "--image", pinned_image(root), "--cpus", str(args.cpus), "--subject", *subjects]


def cmd_measure(args, root: pathlib.Path, log) -> int:
    out = pathlib.Path(args.out)
    if out.is_absolute() or ".." in out.parts:
        raise Problem(f"--out {args.out}: want a path under the tree (the container sees the tree only)")
    return in_image(root, run_inner(args, root, str(out), *args.subject), args.cpus, args.dry_run, log)


def host_series(root: pathlib.Path, args, log) -> tuple[list[float], dict]:
    """The subject's alone series and what the measuring process observed: measured here (--ci), or inside the image
    (one `run --alone` with a scratch file under the tree)."""
    if args.ci:
        observed = observe()
        check_quota(observed, args.cpus)
        (sub,) = py_subjects(root, [parse_subject(args.subject)], args.runs, log, package=False)
        return sub["alone"], observed
    scratch = pathlib.Path(".task/clock-p99") / f"host-{pathlib.Path(args.out).stem}.json"
    in_image(root, run_inner(args, root, str(scratch), args.subject, alone=True), args.cpus, False, log)
    ev, why = read_json(root / scratch)
    if why or not isinstance(ev, dict) or len(ev.get("subjects", [])) != 1:
        raise Problem(f"{scratch}: the run in the image left no evidence of the one subject ({why or 'shape'})")
    return ev["subjects"][0]["alone"], ev.get("observed", {})


def cmd_host(args, root: pathlib.Path, log) -> int:
    file, test = parse_subject(args.subject)
    if test == "*":
        raise Problem("host: the subject is one test (FILE::Class.test)")
    if args.dry_run:
        log(" ".join(py_command(root, file, test) if args.ci else
                     image_command(root, run_inner(args, root, "…", args.subject, alone=True), args.cpus)))
        return 0
    series, observed = host_series(root, args, log)
    key = "ci" if args.ci else "local"
    out = {"schema": SCHEMA, "runner": args.runner, "subject": args.subject, "image": pinned_image(root),
           "cpus": args.cpus, "observed": observed, key: series}
    write_json(pathlib.Path(args.out), out)
    log(f"{key}: median {statistics.median(series):.1f} ms over {len(series)} runs; wrote {args.out}")
    return 0


def cmd_host_merge(args, root: pathlib.Path, log) -> int:
    local, lw = read_json(pathlib.Path(args.local))
    ci, cw = read_json(pathlib.Path(args.ci))
    for name, ev, why, key in ((args.local, local, lw, "local"), (args.ci, ci, cw, "ci")):
        if why or not isinstance(ev, dict) or not series_ok(ev.get(key), HOST_RUNS, positive=True):
            raise Problem(f"{name}: {why or f'no {key} series of at least {HOST_RUNS} durations > 0'}")
    for k in ("runner", "subject", "image", "cpus"):
        if local.get(k) is None or local.get(k) != ci.get(k):
            raise Problem(f"{k}: local {local.get(k)!r} and CI {ci.get(k)!r} measured different things")
    for k in ("python", "os"):  # the image is read from the pin on both sides; what each process saw is the proof
        seen = [(ev.get("observed") or {}).get(k) for ev in (local, ci)]
        if seen[0] is None or seen[0] != seen[1]:
            raise Problem(f"observed {k}: local {seen[0]!r} and CI {seen[1]!r} are not the same environment")
    if args.run <= 0:
        raise Problem("--run: the CI run's id, a positive integer")
    out = {"schema": SCHEMA, "runner": local["runner"], "subject": local["subject"], "image": local["image"],
           "cpus": local["cpus"], "observed": {"local": local.get("observed"), "ci": ci.get("observed")},
           "local": local["local"], "ci": ci["ci"], "run": args.run}
    write_json(pathlib.Path(args.out), out)
    h = max(1.0, statistics.median(ci["ci"]) / statistics.median(local["local"]))
    log(f"host factor {local['runner']}: medians local {statistics.median(local['local']):.1f} ms, ci "
        f"{statistics.median(ci['ci']):.1f} ms: h = {math.ceil(h * 100) / 100:.2f}; wrote {args.out}")
    return 0


def parser() -> argparse.ArgumentParser:
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0], formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--root", default=str(ROOT), help=argparse.SUPPRESS)
    sub = ap.add_subparsers(dest="command", required=True)

    def common(p):
        p.add_argument("--runner", choices=RUNNERS, required=True)
        p.add_argument("--runs", type=int, required=True)
        p.add_argument("--out", required=True)
        p.add_argument("--cpus", type=cpu_count, default=4)
    run = sub.add_parser("run", help="measure here, N runs alone and in the file per subject")
    common(run)
    run.add_argument("--image", required=True, help="the digest of the image this runs in")
    run.add_argument("--subject", nargs="+", required=True, metavar="FILE[::TEST]")
    run.add_argument("--alone", action="store_true", help="the alone series only (the host factor's)")
    measure = sub.add_parser("measure", help="run inside the pinned CI image (scripts/ci-image.sh)")
    common(measure)
    measure.add_argument("--subject", nargs="+", required=True, metavar="FILE[::TEST]")
    measure.add_argument("--dry-run", action="store_true", help="print the image command only")
    host = sub.add_parser("host", help="one subject's alone series, in the image (local) or in the CI job (--ci)")
    common(host)
    host.add_argument("--subject", required=True, metavar="FILE::TEST")
    host.add_argument("--ci", action="store_true", help="this process already runs in the image (the CI job)")
    host.add_argument("--dry-run", action="store_true", help="print the command only")
    merge = sub.add_parser("host-merge", help="join a local and a CI series into the lint's host evidence")
    merge.add_argument("local")
    merge.add_argument("ci")
    merge.add_argument("--run", type=int, required=True, help="the CI run's id")
    merge.add_argument("--out", required=True)
    drv = sub.add_parser("drive", help="the py runner's driver: one unittest run, a JSON report on stdout")
    drv.add_argument("file")
    drv.add_argument("target", help="Class.test, or * for every test of the file")
    drv.add_argument("--list", action="store_true", help="the tests only, none run")
    return ap


def say(line: str) -> None:
    print(line, flush=True)  # progress reaches a log or the container's pipe as it happens


COMMANDS = {"run": cmd_run, "measure": cmd_measure, "host": cmd_host, "host-merge": cmd_host_merge}


def main(argv: list[str], log=say) -> int:
    args = parser().parse_args(argv)
    if args.command == "drive":
        report = drive(args.file, args.target, args.list)
        sys.stdout.flush()
        print("\n" + SENTINEL + json.dumps(report), flush=True)  # on its own line, whatever the tests left unterminated
        return 0 if report.get("ok", True) else 1
    root = pathlib.Path(args.root).resolve()  # the tree the container mounts at its own path, whatever the cwd
    if getattr(args, "runs", 2) < 2:
        print("clock_p99: --runs wants at least two runs (U is a spread; the lint wants 99)", file=sys.stderr)
        return 2
    try:
        return COMMANDS[args.command](args, root, log)
    except Problem as e:
        print(f"clock_p99: {e}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
