#!/usr/bin/env python3
"""The clock-bounds lint (block TB1): a test asserts a clock bound only as a declared liveness bound.

`--check [--root DIR] [--base-ledger PATH|none] [--changed FILE]` judges the tree against the declared-bounds table
(testdata/clock-bounds.json) and the ledger of today's undeclared sites (testdata/clock-bounds-legacy.json), and the
ledger against the bases scripts/guard-bases.sh prints (transfer rules T1, T2, T3); `--write-ledger` rewrites the
ledger from the census, keeping each surviving entry's reason and numbered sub-block. The census (every site and its
class) is scripts/clock_bounds.py; this file only judges it. Every file it reads is a JSON file of the tree, checked
for shape and types before use; every git answer is checked for its exit code (fail closed).
Rules, decision table and sources: docs/plans/2026-12-22-tb1-clock-bounds.md, « The lint »."""

from __future__ import annotations

import argparse
import collections
import functools
import hashlib
import json
import math
import os
import pathlib
import posixpath
import re
import statistics
import subprocess
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import clock_bounds  # noqa: E402
from clock_bounds import (  # noqa: E402
    CLASSES, SLICE, census, go_ms, is_ts_config, num, reads_real, tree_files,
)


TABLE = "testdata/clock-bounds.json"
LEDGER = "testdata/clock-bounds-legacy.json"
PIN = ".github/ci-image-pin.env"
SCHEMA = 1
RUNNERS = ("go", "vitest", "playwright", "py")  # py: the Python tooling tests, scripts/clock_p99.py (TB1c1)
ALPHA = 1e-3
LAMBDA = math.sqrt((1 - ALPHA) / ALPHA)  # Cantelli: P(X - mu >= l sd) <= 1 / (1 + l^2) = alpha
RUNS_MIN, ORDER_RUNS, HOST_RUNS, CONTENTION_MIN, CPUS_MAX = 99, 999, 21, 2, 4
IMAGE = re.compile(r"ghcr\.io/oioio-space/inkwell-ci@sha256:[0-9a-f]{64}")
MARKER = re.compile(r"clock-bound:\s*([A-Za-z0-9_-]+)")
GROUP = ("file", "lang", "class", "kind", "expr")
ENTRY_KEYS = {*GROUP, "count", "block", "reason"}
# Kinds that are a test's timeout themselves (or a runner's): they are the enclosing bound, nothing encloses them.
OUTER_KINDS = ("set-timeout", "test-timeout-arg", "option-testTimeout")
# A test's call (its title may wrap to the next line), matched on the census's blanked text (no comment, no string
# content); `test.step(`, `test.slow()`, a method `.test(` (`/re/.test(s)`) and the like are no test.
TS_TEST_CALL = re.compile(r"(?<![.\w$])(?:it|test)(?:\.(?:only|skip|fixme|fail|concurrent|todo))?\(\s*(?:[\"'`]|$)")
GO_IDENT = re.compile(r"[A-Za-z_]\w*")
DIGEST = re.compile(r"[0-9a-f]{64}")
FIX = {"liveness": f"declare it in {TABLE}", "cost": "assert the cost by counts or testing/synctest",
       "misuse": "wait on a signal or a fake clock",
       "unattributed": "make it a site the census knows, or mark a data use `clock-data: <why>`"}


@functools.cache
def tool_digest() -> str:
    """The census's digest: the ledger is tied to the classifier that wrote it, not to this lint."""
    return hashlib.sha256(pathlib.Path(clock_bounds.__file__).read_bytes()).hexdigest()


def read_json(path: pathlib.Path) -> tuple[object, str | None]:
    """(value, None) for a JSON file, (None, why) for a missing or malformed one."""
    if not path.is_file():
        return None, "missing"
    try:
        return json.loads(path.read_text()), None
    except (ValueError, UnicodeDecodeError) as e:
        return None, f"not valid JSON ({e})"


def pinned_image(root: pathlib.Path) -> str | None:
    """The CI image's digest reference in the pin file, None when it names none."""
    m = re.search(r"^CI_IMAGE=(\S+)", (root / PIN).read_text(), re.M) if (root / PIN).is_file() else None
    return m.group(1) if m else None


def is_number(x) -> bool:
    return isinstance(x, (int, float)) and not isinstance(x, bool)


def is_int(x) -> bool:
    return isinstance(x, int) and not isinstance(x, bool)


def nonblank(x) -> bool:
    return isinstance(x, str) and bool(x.strip())


def tree_path(files: set[str], p) -> bool:
    """A path of the tree as the tree lists it: relative, normalized, no `..`, and a file of the tree."""
    return isinstance(p, str) and p == posixpath.normpath(p) and not p.startswith(("/", "../")) and p != ".." \
        and p in files


def upper(series: list[float]) -> float:
    m = max(series)
    if len(series) >= ORDER_RUNS:
        return m
    return max(m, statistics.fmean(series) + LAMBDA * statistics.stdev(series))


def series_ok(x, n: int, *, positive: bool = False) -> bool:
    """At least n durations in ms, each a number (never a bool), > 0 when `positive` (a ratio's denominator)."""
    return isinstance(x, list) and len(x) >= n and all(is_number(v) and (v > 0 if positive else v >= 0) for v in x)


def factors_problems(root, files, factors) -> tuple[list[str], dict, float]:
    out, hosts = [], {}
    if not isinstance(factors, dict) or not isinstance(factors.get("host", {}), dict):
        return [f"{TABLE}: factors: want {{\"contention\": n, \"host\": {{runner: {{value, evidence}}}}}}"], hosts, \
            CONTENTION_MIN
    c = factors.get("contention")
    if not is_number(c) or c < CONTENTION_MIN:
        out.append(f"{TABLE}: factors: contention {c}, want >= {CONTENTION_MIN}")
        c = CONTENTION_MIN
    for runner, h in factors.get("host", {}).items():
        where = f"{TABLE}: factors: host {runner}"
        if runner not in RUNNERS or not isinstance(h, dict) or not is_number(h.get("value")):
            out.append(f"{where}: want a runner of {RUNNERS} with a numeric value and an evidence")
            continue
        if not tree_path(files, h.get("evidence")):
            out.append(f"{where}: evidence {h.get('evidence')} is not a file of the tree")
            continue
        ev, why = read_json(root / h["evidence"])
        if why or not isinstance(ev, dict) or ev.get("runner") != runner or \
                not series_ok(ev.get("local"), HOST_RUNS, positive=True) or \
                not series_ok(ev.get("ci"), HOST_RUNS, positive=True) or not is_int(ev.get("run")) or ev["run"] <= 0:
            out.append(f"{where}: evidence wants this runner, >= {HOST_RUNS} local and CI runs (each > 0 ms) and "
                       "the CI run's id")
            continue
        rec = max(1.0, statistics.median(ev["ci"]) / statistics.median(ev["local"]))
        if h["value"] < math.ceil(rec * 100) / 100:
            out.append(f"{where}: value {h['value']}, the evidence gives {rec:.2f}")
        hosts[runner] = max(h["value"], rec)
    return out, hosts, c


def go_modules(root, files) -> dict[str, str]:
    """Each Go module's directory ("" for the root) and its module path."""
    out = {}
    for f in files:
        if posixpath.basename(f) == "go.mod":
            m = re.search(r"^module\s+(\S+)", (root / f).read_text(errors="replace"), re.M)
            if m:
                out[posixpath.dirname(f)] = m.group(1)
    return out


def go_import_path(mods: dict[str, str], d: str) -> str | None:
    """The import path of the package in directory d: its module's path plus d's place in that module."""
    owner = max((m for m in mods if m == "" or d == m or d.startswith(m + "/")), key=len, default=None)
    if owner is None:
        return None
    rel = d[len(owner):].lstrip("/") if owner else d
    return mods[owner] + ("/" + rel if rel else "")


def go_const_ms(root, files, site, name) -> float | None:
    """The value of a product constant `alias.Name` (the package the site's file imports under that name, resolved by
    its exact import path) or of a bare name of the site's own package."""
    alias, _, ident = name.rpartition(".")
    if not GO_IDENT.fullmatch(ident) or (alias and not GO_IDENT.fullmatch(alias)):
        return None
    product = sorted(f for f in files if f.endswith(".go") and not f.endswith("_test.go"))
    d = posixpath.dirname(site["file"])
    if alias:
        imports = re.findall(r'^\s*(?:import\s+)?(?:([A-Za-z_]\w*)\s+)?"([^"]+)"\s*$',
                             (root / site["file"]).read_text(errors="replace"), re.M)
        imp = next((p for a, p in imports if a == alias), None) or \
            next((p for a, p in imports if not a and posixpath.basename(p) == alias), None)
        mods = go_modules(root, files)
        d = next((posixpath.dirname(f) for f in product if go_import_path(mods, posixpath.dirname(f)) == imp), None)
        if imp is None or d is None:
            return None
    for f in product:
        if posixpath.dirname(f) == d:
            for line in (root / f).read_text(errors="replace").splitlines():
                m = re.match(rf"\s*(?:const\s+)?{re.escape(ident)}\s*(?:time\.Duration\s*)?=\s*(.+?)\s*(?://.*)?$", line)
                if m and go_ms(m.group(1)) is not None:
                    return go_ms(m.group(1))
    return None


def subject_pairs(subjects, files) -> list[tuple[str, str | None]] | None:
    """The row's subjects as (file, test) pairs, or None when malformed. The plan's form is `{file, test}`; a bare file
    name (the gate's fixtures) stands for that file's subjects as the evidence lists them (test None)."""
    if not isinstance(subjects, list) or not subjects:
        return None
    out = []
    for s in subjects:
        if isinstance(s, str):
            pair = (s, None)
        elif isinstance(s, dict) and set(s) == {"file", "test"} and nonblank(s["test"]):
            pair = (s["file"], s["test"])
        else:
            return None
        if not tree_path(files, pair[0]):
            return None
        out.append(pair)
    return out


def evidence_subjects(ev, files, row, bad) -> list[dict] | None:
    """The evidence's subjects once its schema and types hold (each problem through `bad`), else None."""
    m = row["measured"]
    if not isinstance(ev, dict):
        bad("evidence", "want an object")
        return None
    ok = True
    for field, good, want in (
            ("schema", ev.get("schema") == SCHEMA, f"want {SCHEMA}"),
            ("image", ev.get("image") == m.get("image"), "measured on another image than the row says"),
            ("cpus", is_number(ev.get("cpus")) and ev.get("cpus") == m.get("cpus"), "the evidence's cpus are not the row's"),
            ("runner", ev.get("runner") in RUNNERS, f"want one of {RUNNERS}")):
        if not good:
            bad("evidence", f"{field}: {want}")
            ok = False
    subjects = ev.get("subjects")
    if not isinstance(subjects, list) or not subjects:
        bad("evidence", "subjects: want a non-empty list")
        return None
    for i, s in enumerate(subjects):
        if not isinstance(s, dict) or not tree_path(files, s.get("file")) or not nonblank(s.get("test")) or \
                not nonblank(s.get("command")):
            bad("evidence", f"subjects[{i}]: want a file of the tree, a test (a name or *) and its command")
            ok = False
            continue
        for ctx in ("alone", "package"):
            if not series_ok(s.get(ctx), RUNS_MIN):
                got = len(s[ctx]) if isinstance(s.get(ctx), list) else 0
                bad("runs", f"{s['file']} {ctx}: {got} durations, want >= {RUNS_MIN} numbers >= 0")
                ok = False
    return subjects if ok else None


def table_problems(root, files) -> tuple[list[str], dict, dict, dict]:
    """The table's problems, its rows by id, each row's measured (file, test) subjects and each valid evidence's
    runner."""
    table, why = read_json(root / TABLE)
    if why:
        return [f"{TABLE}: {why}"], {}, {}, {}
    if not isinstance(table, dict) or table.get("schema") != SCHEMA or not isinstance(table.get("bounds"), list):
        return [f"{TABLE}: want {{\"schema\": {SCHEMA}, \"factors\": …, \"bounds\": [rows]}}"], {}, {}, {}
    out, rows, covered, runners = [], {}, {}, {}
    pin = pinned_image(root)
    fp, hosts, c = factors_problems(root, files, table.get("factors"))
    out += fp
    for i, row in enumerate(table["bounds"]):
        if not isinstance(row, dict):
            out.append(f"{TABLE}: bounds[{i}]: not an object")
            continue
        rid = row.get("id", "?")

        def bad(field, why):
            out.append(f"{TABLE}: {rid}: {field}: {why}")
        if not isinstance(rid, str) or not re.fullmatch(r"[a-z0-9]+(?:-[a-z0-9]+)*", rid) or rid in rows:
            bad("id", "not kebab-case or not unique")
            if not isinstance(rid, str) or rid in rows:
                continue
        rows[rid] = row
        if not nonblank(row.get("what")):
            bad("what", "missing")
        v = row.get("value_ms")
        if not is_int(v) or v <= 0:
            bad("value_ms", f"{v}, want a positive integer")
        pairs = subject_pairs(row.get("subjects"), files)
        if pairs is None:
            bad("subjects", "want the list of the {file, test} it was measured on, each file in the tree and each "
                            "test a name or *")
            pairs = []
        covered[rid] = pairs
        m = row.get("measured")
        if not isinstance(m, dict):
            bad("measured", "want {image, cpus, memory_gb, date, evidence}")
            continue
        if not IMAGE.fullmatch(str(m.get("image", ""))):
            bad("image", "not a pinned ghcr.io/oioio-space/inkwell-ci digest")
        elif pin is None:
            bad("image", f"{PIN} names no CI_IMAGE: the row's image cannot be checked against the pin")
        elif m["image"] != pin:
            bad("image", f"not the image of {PIN}")
        if not is_number(m.get("cpus")) or not 0 < m["cpus"] <= CPUS_MAX:
            bad("cpus", f"{m.get('cpus')}, want 0 < cpus <= {CPUS_MAX} (the CI runner's quota)")
        if not re.fullmatch(r"\d{4}-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])", str(m.get("date", ""))):
            bad("date", "want YYYY-MM-DD")
        if not tree_path(files, m.get("evidence")):
            bad("evidence", f"{m.get('evidence')} is not a JSON file of the tree")
            continue
        ev, why = read_json(root / m["evidence"])
        if why:
            bad("evidence", f"{m['evidence']}: {why}")
            continue
        subjects = evidence_subjects(ev, files, row, bad)
        if subjects is None:
            continue
        got = [(s["file"], s["test"]) for s in subjects]
        if not (all(any(f == ef and t in (None, et) for ef, et in got) for f, t in pairs)
                and all(any(f == ef and t in (None, et) for f, t in pairs) for ef, et in got)):
            bad("subjects", "the evidence's subjects are not the row's")
        covered[rid] = got
        runner = runners[rid] = ev["runner"]
        if runner not in hosts:
            bad("host", f"no measured host-to-runner factor for {runner}")
            continue
        series = [s[ctx] for s in subjects for ctx in ("alone", "package")]
        runs = min(len(x) for x in series)
        if row.get("runs") != runs:
            bad("runs", f"{row.get('runs')}, the evidence has {runs}")
        u = max(upper(x) for x in series)
        d = row.get("derived")
        if d is not None:
            if not isinstance(d, dict) or not nonblank(d.get("constant")) or not is_number(d.get("value_ms")):
                bad("derived", "want {constant, value_ms}: the product constant and its value")
                continue
            floor = d["value_ms"] + math.ceil(max(0.0, u - d["value_ms"]) * hosts[runner] * c)
        else:
            floor = math.ceil(u * hosts[runner] * c)
        if row.get("floor_ms") != floor:
            bad("floor_ms", f"{row.get('floor_ms')}, the evidence gives {floor}")
        if is_int(v) and v < floor:
            bad("value_ms", f"{v} under the floor {floor}")
    return out, rows, covered, runners


def ledger_entries(ledger, where: str) -> tuple[list[dict], list[str]]:
    """The ledger's entries once its shape and types hold, and a problem per malformed entry."""
    if not isinstance(ledger, dict) or not isinstance(ledger.get("sites"), list):
        return [], [f"{where}: want {{\"schema\": {SCHEMA}, \"census\": digest, \"sites\": [entries]}}"]
    out, problems = [], []
    if ledger.get("schema") != SCHEMA or not isinstance(ledger.get("census"), str) \
            or not DIGEST.fullmatch(ledger["census"]):
        problems.append(f"{where}: want schema {SCHEMA} and the census's sha256 digest (64 hex digits)")
    for i, e in enumerate(ledger["sites"]):
        if not isinstance(e, dict) or not set(e) <= ENTRY_KEYS or not all(isinstance(e.get(k), str) for k in GROUP) \
                or not is_int(e.get("count")) or e["count"] < 1 or not isinstance(e.get("block"), str) \
                or not isinstance(e.get("reason", ""), str):
            problems.append(f"{where}: sites[{i}]: want {{{', '.join(GROUP)}: text, count: integer >= 1, block: "
                            "text, reason?: text}")
            continue
        out.append(e)
    return out, problems


def group(e: dict) -> tuple:
    return tuple(e.get(k) or "" for k in GROUP)


def site_marker(root, s, raw):
    """The row id a `clock-bound:` marker names for site s (on its line or on its constant's declaration), and where."""
    if s["file"] not in raw:
        raw[s["file"]] = (root / s["file"]).read_text(errors="replace").splitlines()
    line = raw[s["file"]][s["line"] - 1] if s["line"] else ""
    m = MARKER.search(line)
    if m:
        return m.group(1), f"{s['file']}:{s['line']}"
    if s.get("decl"):
        f, n = s["decl"].rsplit(":", 1)
        if f not in raw:
            raw[f] = (root / f).read_text(errors="replace").splitlines()
        m = MARKER.search(raw[f][int(n) - 1])
        if m:
            return m.group(1), s["decl"]
    return None, None


def is_outer_bound(s: dict, lines: list[str]) -> bool:
    """A site that is a test's (or a runner's) timeout itself: its kind says so, or it is an option of its test's
    header (between the `test(`/`it(` call and the body's arrow), however many lines that header spans. `lines` is
    the census's blanked text, so a call or an arrow in a comment or a string is no header."""
    if s["kind"] in OUTER_KINDS or s["kind"].startswith("default-") or s.get("synthetic"):
        return True
    if s["kind"] != "option-timeout":
        return False
    i = s["line"] - 1
    j = next((k for k in range(i, -1, -1) if TS_TEST_CALL.search(lines[k])), None)
    if j is None:
        return False
    head = next((k for k in range(j, len(lines)) if "=>" in lines[k] or "function" in lines[k]), j)
    return j <= i <= head


def in_slice(block, cls: str, lang: str) -> bool:
    """The block is the slice of (class, language) or one of its numbered sub-blocks (TB1d1, TB1d2)."""
    want = SLICE.get((cls, lang))
    return want is not None and isinstance(block, str) and re.fullmatch(rf"{want}\d*", block) is not None


def lint_sites(root: pathlib.Path) -> list[dict]:
    """The census's sites the lint judges: every one but the gates' caps."""
    return [s for s in census(root) if s["lang"] != "gate"]


def declared_problems(root: pathlib.Path, sites: list[dict]) -> tuple[list[str], list[dict]]:
    """The table's problems and each marked site's (« How a site names its row », « Where a marked site sits »,
    « Nesting »), and the refused sites no row declares."""
    files = tree_files(root)
    problems, rows, covered, runners = table_problems(root, set(files))
    raw, blanked, undeclared = {}, {}, []
    for s in sites:
        rid, at = site_marker(root, s, raw)
        if s.get("data_marker"):
            problems.append(f"{s['file']}:{s['line']}: clock-data marks a site ({s['class']}/{s['kind']}): a bound is never data")
        if rid and rid not in rows:
            problems.append(f"{at}: clock-bound {rid} is not a row of {TABLE}")
            rid = None
        if s["class"] not in CLASSES:
            # A fake-clock site may share a marked declaration with a real wait; marked on its own line, it declares
            # a wall-clock bound it never waits on.
            if rid and (s["class"] != "fake" or at == f"{s['file']}:{s['line']}"):
                problems.append(f"{at}: {s['class']}/{s['kind']} marked {rid}: only a liveness bound is declared"
                                + (" (a fake clock's wait is no wall-clock bound)" if s["class"] == "fake" else ""))
            continue
        if rid is None:
            undeclared.append(s)
            continue
        if s["class"] != "liveness":
            problems.append(f"{at}: {s['class']}/{s['kind']} marked {rid}: only a liveness bound is declared; a cost "
                            "is asserted by counts or testing/synctest, a misuse is removed")
            continue
        row = rows[rid]
        want = row.get("value_ms")
        d = row.get("derived")
        if isinstance(d, dict) and isinstance(d.get("constant"), str):
            const = go_const_ms(root, files, s, d["constant"]) if s["lang"] == "go" else None
            rest = re.fullmatch(rf"{re.escape(d['constant'])}\s*\+\s*(.+)", (s.get("expr") or "").strip())
            got = (const + go_ms(rest.group(1))) if const is not None and rest and go_ms(rest.group(1)) is not None else None
            if const is not None and const != d.get("value_ms"):
                problems.append(f"{at}: clock-bound {rid}: {d['constant']} is {num(const)} ms, the row says {d.get('value_ms')}")
        else:
            got = s.get("value_ms")
        if got != want:
            problems.append(f"{at}: clock-bound {rid}: the bound is {num(got)} ms, {TABLE} says {want} ms")
        pairs = covered.get(rid, [])
        if s["file"] not in {f for f, _ in pairs}:
            problems.append(f"{at}: clock-bound {rid}: {s['file']} is not among the row's measured subjects")
        elif s.get("test") is None and not is_ts_config(s["file"]):
            problems.append(f"{at}: clock-bound {rid}: the site is outside a test: a declared bound sits in a test or a "
                            "runner config; a helper takes its bound as a parameter, declared at each call")
        elif not any(f == s["file"] and t in ("*", s.get("test")) for f, t in pairs):
            problems.append(f"{at}: clock-bound {rid}: test {s.get('test') or '(none: a helper)'} of {s['file']} is not "
                            "among the row's measured subjects (measure that test, or the whole file as `*`)")
        if runners.get(rid, s["lang"]) != s["lang"]:
            problems.append(f"{at}: clock-bound {rid}: a {s['lang']} site, the row was measured by the "
                            f"{runners[rid]} runner (its host factor is not this site's)")
        outer = s.get("outer_ms")  # the census's: mise's smallest go test -timeout for Go, the test's for TypeScript
        if outer is None and s.get("test") is not None:
            if s["file"] not in blanked:
                blanked[s["file"]] = clock_bounds.blank((root / s["file"]).read_text(errors="replace"),
                                                        ts=True).splitlines()
            if not is_outer_bound(s, blanked[s["file"]]):
                why = (f"no test:py entry of mise.toml runs {s['file']}, or the one that does has no cap "
                       "(heavy.sh --timeout N)" if s["lang"] == "py" else "its header spans several lines")
                problems.append(f"{at}: clock-bound {rid}: nesting unproven: the census finds no enclosing timeout for "
                                f"test {s['test']} ({why}); a declared bound nests under a known one")
        if is_int(want) and outer is not None and want >= outer:
            problems.append(f"{at}: clock-bound {rid}: {want} ms is not under its enclosing timeout {num(outer)} ms (nesting)")
    return problems, undeclared


def ledger_problems(root: pathlib.Path, undeclared: list[dict]) -> tuple[list[str], collections.Counter, dict, str]:
    """The ledger against today's undeclared sites (shape, digest, slices, counts), and what it allows: each group's
    count and reason, and its census digest."""
    have = collections.Counter(group(s) for s in undeclared)
    ledger, why = read_json(root / LEDGER)
    problems = []
    if why:
        if why != "missing":
            problems.append(f"{LEDGER}: {why}")
        ledger = {"schema": SCHEMA, "census": tool_digest(), "sites": []}
    entries, bad = ledger_entries(ledger, LEDGER)
    problems += bad
    digest = ledger.get("census") if isinstance(ledger, dict) else None
    if digest != tool_digest():
        problems.append(f"{LEDGER}: census {str(digest)[:12]}… is not this census "
                        f"({tool_digest()[:12]}…): rewrite it with --write-ledger")
    allowed, reasons = collections.Counter(), {}
    for e in entries:
        allowed[group(e)] += e["count"]
        reasons[group(e)] = e.get("reason", "").strip()
        if not in_slice(e["block"], e["class"], e["lang"]):
            problems.append(f"{LEDGER}: {e['file']} {e['kind']}: block {e['block']}, want "
                            f"{SLICE.get((e['class'], e['lang']))}")
    for s in undeclared:
        if have[group(s)] > allowed[group(s)]:
            problems.append(f"{s['file']}:{s['line']}: undeclared {s['class']} ({s['kind']} {s.get('expr') or ''}"
                            f"{' via ' + s['via'] if s.get('via') else ''}): {FIX[s['class']]}")
    for g, n in sorted(allowed.items()):
        if have[g] < n:
            problems.append(f"{LEDGER}: {g[0]} {g[3]} {g[4]}: {n} listed, {have[g]} found: remove the migrated entries")
    return problems, allowed, reasons, digest


def ratchet_problems(root: pathlib.Path, bases: list[tuple], allowed: collections.Counter, reasons: dict,
                     digest) -> list[str]:
    """The ledger never grows against a base except by the transfer rules T1, T2, T3, each with its reason."""
    problems = []
    for name, base, changed, read in bases:
        if base is None:
            continue
        bc = collections.Counter()
        for e in base["sites"]:
            bc[group(e)] += e["count"]
        grown = {g: n - bc[g] for g, n in allowed.items() if n > bc[g]}
        classifier = base.get("census") != digest
        by_file = collections.Counter()  # cost and misuse sites each file converted (T1's budget)
        for g, b in bc.items():
            if g[2] in ("cost", "misuse") and allowed[g] < b:
                by_file[g[0]] += b - allowed[g]
        # T3's cap: the base content of each candidate file, classified as if it read the clock (one more census, run
        # only when a base has a candidate); a group may grow up to what that content holds, no further.
        flipped = {}
        for f in sorted({g[0] for g in grown if g[2] == "unattributed" and reasons.get(g) and read is not None}):
            base_text = read(f)
            if base_text is not None and not reads_real(base_text, f):
                flipped[f] = base_text
        cap = collections.Counter(group(s) for s in census(root, as_real=flipped)
                                  if s["file"] in flipped and s["class"] == "unattributed") if flipped else {}
        for g, extra in sorted(grown.items()):
            why = reasons.get(g, "")
            if classifier and (changed is not None and g[0] not in changed) and why:
                continue
            if g[2] == "liveness" and why and by_file[g[0]] >= extra:
                by_file[g[0]] -= extra
                continue
            if g[2] == "unattributed" and why and g[0] in flipped:  # T3: the file read no clock at the base
                if allowed[g] <= cap[g]:
                    continue
                problems.append(f"{LEDGER}: {g[0]} {g[2]} {g[3]} {g[4]}: {allowed[g]} listed, {name}'s ledger has "
                                f"{bc[g]}: the ledger only shrinks (T3 admits up to {cap[g]} at the base: the tokens its "
                                "file held there, read as if it read the clock; a new token is declared, not flipped)")
                continue
            problems.append(f"{LEDGER}: {g[0]} {g[2]} {g[3]} {g[4]}: {allowed[g]} listed, {name}'s ledger has {bc[g]}: "
                            "the ledger only shrinks (T1: a liveness entry grows by a conversion of cost or misuse sites "
                            "of the same file; T2: any entry grows by a classifier change in a file the diff leaves "
                            "alone; T3: an unattributed entry grows in a file that read no clock at the base, up to the tokens it held there; each with "
                            "its reason)")
    return problems


def check(root: pathlib.Path, bases: list[tuple]) -> list[str]:
    """Every problem of the tree: its declared sites, its ledger, and the ledger against each base."""
    problems, undeclared = declared_problems(root, lint_sites(root))
    ledger_found, allowed, reasons, digest = ledger_problems(root, undeclared)
    return sorted(set(problems + ledger_found + ratchet_problems(root, bases, allowed, reasons, digest)))


def git_env() -> dict[str, str]:
    """The environment without GIT_*: an inherited GIT_DIR or GIT_INDEX_FILE never redirects the lint's git."""
    return {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}


def git(root, *a):
    return subprocess.run(["git", *a], cwd=root, capture_output=True, text=True, env=git_env())


def git_out(root, *a) -> str:
    """git's output, or the end of the check: an error is never read as an empty answer."""
    r = git(root, *a)
    if r.returncode:
        raise SystemExit(f"clock bounds: git {' '.join(a)}: {r.stderr.strip() or f'exit {r.returncode}'}")
    return r.stdout


def names(out: str) -> set[str]:
    return {n for n in out.split("\0") if n}


def base_ledger(text: str, where: str) -> dict:
    """A base's ledger, its shape and types checked; a malformed one ends the check (fail closed)."""
    try:
        ledger = json.loads(text)
    except ValueError as e:
        raise SystemExit(f"clock bounds: {where}: not valid JSON ({e})") from None
    entries, bad = ledger_entries(ledger, where)
    if bad:
        raise SystemExit(f"clock bounds: {bad[0]}")
    return {"census": ledger.get("census"), "sites": entries}


def default_bases(root: pathlib.Path, notes: list[str]):
    p = subprocess.run(["bash", str(pathlib.Path(__file__).resolve().parent / "guard-bases.sh")], cwd=root,
                       capture_output=True, text=True, env=git_env())
    if p.returncode:
        raise SystemExit(f"clock bounds: no base to compare the ledger with: {p.stderr.strip() or p.returncode}")
    out = []
    untracked = names(git_out(root, "ls-files", "-z", "--others", "--exclude-standard"))
    for c in p.stdout.split():
        listed = names(git_out(root, "ls-tree", "-z", "--name-only", c, "--", LEDGER, TABLE))
        if not listed & {LEDGER, TABLE}:
            notes.append(f"base {c[:12]} predates the ledger: the ratchet starts with this tree")
            out.append((c[:12], None, None, None))
            continue
        if LEDGER not in listed:
            raise SystemExit(f"clock bounds: base {c[:12]} holds {TABLE} but no {LEDGER}: a base with half of TB1 "
                             "cannot be judged")
        ledger = base_ledger(git_out(root, "show", f"{c}:{LEDGER}"), f"{c[:12]}:{LEDGER}")
        changed = names(git_out(root, "diff", "-z", "--name-only", "--no-renames", c)) | untracked

        def read(path, c=c):  # T3's base content: an absent file (or an unreadable one) grants nothing
            r = git(root, "show", f"{c}:{path}")
            return r.stdout if r.returncode == 0 else None
        out.append((c[:12], ledger, changed, read))
    return out


def write_ledger(root: pathlib.Path, reason: str = "") -> None:
    """The ledger from the census; a surviving group keeps its reason and its numbered sub-block of the right slice;
    a group the rewrite adds takes `reason` (a transfer rule's, « T1: … », block TB2b), the surviving ones never."""
    old, why = read_json(root / LEDGER)
    kept = {group(e): e for e in (ledger_entries(old, LEDGER)[0] if not why else [])}
    rows = table_problems(root, set(tree_files(root)))[1]
    raw = {}
    sites = [s for s in lint_sites(root) if s["class"] in CLASSES
             and site_marker(root, s, raw)[0] not in rows]  # a declared site is the table's, not the ledger's
    out = []
    for g, n in sorted(collections.Counter(group(s) for s in sites).items()):
        f, lang, cls, kind, expr = g
        prev = kept.get(g, {})
        e = {"file": f, "lang": lang, "class": cls, "kind": kind, "expr": expr, "count": n,
             "block": prev["block"] if in_slice(prev.get("block"), cls, lang) else SLICE[(cls, lang)]}
        chosen = prev.get("reason", "") if g in kept else reason  # a survivor keeps its own (or none), a new group takes the option
        if chosen.strip():
            e["reason"] = chosen
        out.append(e)
    (root / LEDGER).parent.mkdir(parents=True, exist_ok=True)
    (root / LEDGER).write_text(json.dumps({"schema": SCHEMA, "census": tool_digest(), "sites": out}, indent=1,
                                          ensure_ascii=False) + "\n")


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    mode = ap.add_mutually_exclusive_group(required=True)
    mode.add_argument("--check", action="store_true")
    mode.add_argument("--write-ledger", action="store_true")
    ap.add_argument("--root", default=str(pathlib.Path(__file__).resolve().parent.parent))
    ap.add_argument("--base-ledger", help="a base ledger file instead of git's bases, or none (fixtures)")
    ap.add_argument("--changed", help="the base diff's file names, whitespace-separated (fixtures)")
    ap.add_argument("--reason", default="", help="with --write-ledger: the reason of the groups the rewrite adds (T1: …)")
    a = ap.parse_args(argv)
    root = pathlib.Path(a.root)
    if a.write_ledger:
        write_ledger(root, a.reason)
        return 0
    notes = []
    if a.base_ledger == "none":
        bases = []
    elif a.base_ledger:
        changed = set(pathlib.Path(a.changed).read_text().split()) if a.changed else None
        bases = [("base", base_ledger(pathlib.Path(a.base_ledger).read_text(), a.base_ledger), changed, None)]
    else:
        bases = default_bases(root, notes)
    problems = check(root, bases)
    for n in notes:
        print(f"note: {n}")
    for p in problems:
        print(p)
    print(f"clock bounds: {len(problems)} problem(s)")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
