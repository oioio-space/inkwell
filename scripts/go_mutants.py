#!/usr/bin/env python3
"""Runs a reviewed catalogue of Go mutants through Go's build overlay (block MUT2; docs/plans/2026-12-11-mut2-go-mutants-overlay.md).

A catalogue is a TOML file of `[[mutant]]` tables (id, file, anchor, replacement). A want map gives, for each mutant id,
the list of {"pkg", "tests", "cap"} that must FAIL on it. For each mutant the script writes the mutated file and an
overlay JSON under `.task/go-mutants/`, then runs `heavy.sh go test -json -count=1 -overlay ...`. The source tree is
never written. A mutant is killed only if every named test has a `fail` event; no `run` event is « did not run »
(the package does not build, or it timed out); a test that did not fail is a survivor.

    python3 scripts/go_mutants.py --catalogue internal/invite/x.mutants.toml --want WANT.json [--ids G1,G2]

From a gate: `sys.path.insert(0, "scripts"); import go_mutants; failures = go_mutants.run(path, want)`.
"""
import argparse
import json
import pathlib
import subprocess
import sys
import tempfile
import time
import tomllib

HEAVY = pathlib.Path(__file__).resolve().parent / "heavy.sh"
REPO = HEAVY.parent.parent
ROOTS = ("internal/", "protocol/", "cmd/", "third_party/")
DEFAULT_CAP = 60


def parse_events(out):
    """Test name -> set of actions seen, from `go test -json` output (non-JSON lines are ignored)."""
    seen = {}
    for line in out.splitlines():
        if not line.startswith("{"):
            continue
        try:
            e = json.loads(line)
        except ValueError:
            continue
        if e.get("Test"):
            seen.setdefault(e["Test"], set()).add(e.get("Action"))
    return seen


def verdict(seen, test):
    """'killed', 'survived' or 'missing' (did not run) for one named test."""
    actions = seen.get(test, set())
    if "fail" in actions:
        return "killed"
    return "survived" if "run" in actions else "missing"


def check(cat, want, root):
    """Problems with the catalogue itself; each mutant that passes is returned as (mutant, mutated text, original)."""
    ids = sorted(m.get("id", "") for m in cat)
    bad = []
    if ids != sorted(want):
        bad.append(f"catalogue ids {ids}, want {sorted(want)}")
    good = []
    for m in cat:
        mid, f = m.get("id", ""), m.get("file", "")
        if mid not in want:
            continue
        src = root / f
        if not (f.endswith(".go") and not f.endswith("_test.go") and f.startswith(ROOTS) and src.is_file()):
            bad.append(f"{mid}: file {f!r} is not an existing non-test .go file of {', '.join(ROOTS)}")
            continue
        text = src.read_text()
        anchor, repl = m.get("anchor", ""), m.get("replacement")
        n = text.count(anchor) if anchor else 0
        if n != 1:
            bad.append(f"{mid}: anchor found {n} times in {f}, want exactly once")
        elif repl is None or repl == anchor:
            bad.append(f"{mid}: replacement missing or equal to the anchor")
        else:
            good.append((m, text.replace(anchor, repl), src))
    return bad, good


def go_command(root, pkg, tests, cap, overlay):
    """(cwd, argv) of one go test run. The module follows the package, not the mutated file: `protocol/` is a nested
    module, so its packages run from there, while a root package that imports it builds the same file through go.mod's
    replace directive (the overlay names the file by its absolute path)."""
    cwd = root
    if pkg in ("./protocol", "protocol") or pkg.startswith(("./protocol/", "protocol/")):
        cwd = root / "protocol"
        pkg = "." if pkg in ("./protocol", "protocol") else pkg.removeprefix("./protocol/")
        pkg = pkg if pkg.startswith(".") else "./" + pkg
    argv = ["timeout", "-k", "5", str(cap), str(HEAVY), "go", "test", "-json", "-count=1", "-overlay", str(overlay),
            "-run", "^(" + "|".join(tests) + ")$", pkg]
    return cwd, argv


def run(catalogue_path, want, root=None, ids=None):
    """Runs the catalogue; returns the list of failures (empty when every mutant is killed)."""
    root = pathlib.Path(root or REPO).resolve()
    path = pathlib.Path(catalogue_path)
    path = path if path.is_absolute() else root / path
    cat = tomllib.loads(path.read_text()).get("mutant", []) if path.exists() else []
    bad, good = check(cat, want, root)
    work = root / ".task" / "go-mutants"
    work.mkdir(parents=True, exist_ok=True)
    for m, mutated, src in good:
        if ids and m["id"] not in ids:
            continue
        with tempfile.TemporaryDirectory(dir=work) as tmp:
            mfile = pathlib.Path(tmp) / "mutant.go"
            mfile.write_text(mutated)
            overlay = pathlib.Path(tmp) / "overlay.json"
            overlay.write_text(json.dumps({"Replace": {str(src.resolve()): str(mfile)}}))
            for spec in want[m["id"]]:
                tests = spec["tests"]
                cwd, argv = go_command(root, spec["pkg"], tests, spec.get("cap", DEFAULT_CAP), overlay)
                out = subprocess.run(argv, cwd=cwd, capture_output=True, text=True).stdout
                seen = parse_events(out)
                for test in tests:
                    v = verdict(seen, test)
                    if v == "killed":
                        print(f"{m['id']} killed by {test}", flush=True)
                    elif v == "missing":
                        bad.append(f"{m['id']}: {test} did not run (the package does not build, or it timed out)")
                        print(bad[-1], flush=True)
                    else:
                        bad.append(f"{m['id']} survived: {test} did not fail")
                        print(bad[-1], flush=True)
    return bad


def main(argv=None):
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    p.add_argument("--catalogue", required=True)
    p.add_argument("--want", required=True, help="JSON file: mutant id -> [{pkg, tests, cap?}]")
    p.add_argument("--ids", default="", help="comma-separated ids to run (default: all)")
    a = p.parse_args(argv)
    want = json.loads(pathlib.Path(a.want).read_text())
    t0 = time.monotonic()
    bad = run(a.catalogue, want, ids=[i for i in a.ids.split(",") if i])
    print(f"go_mutants: {time.monotonic() - t0:.0f} s", flush=True)
    if bad:
        print("go_mutants FAILED:\n  " + "\n  ".join(bad), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
