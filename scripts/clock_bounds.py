#!/usr/bin/env python3
"""Census of every clock assertion in the tests and the gates (block TB1, docs/plans/2026-12-22-tb1-clock-bounds.md).

Eleven blocks (TC1, E2E3er, DEP4r/p/s, E2E4a/a2/a3, MR3, MR4, WC1g, TC2) broke on one cause: a wall-clock bound that
nobody measured. TB1's rule: a test asserts a clock bound only as a liveness bound, declared with a measured floor; a
cost is asserted by counts or testing/synctest; real time is never a synchronization; a gate cap follows FR1's
rehearsal. This script is the rule's measuring tool: it finds every site and classifies it.

Completeness by construction (the plan, « Census », « What the lint guarantees »):
  - scope: every Go test file and every file of a test-only package (a package whose importers are all tests or
    test-only packages); every TypeScript test or spec, every e2e module, the runner configs, and every frontend
    module a test reaches that the product entries do not;
  - every call of a real-clock primitive in scope is a site, whatever its shape;
  - a duration parameter that reaches a site makes the helper a relay: each call of it is a site of the same kind,
    with the argument as its bound (to a fixpoint, across files and packages);
  - every time token (Go time.Nanosecond..Hour, time.Duration(, time.ParseDuration(, time.Until(; TypeScript
    setTimeout, setInterval, Date.now, performance.now, timeout options, waitForTimeout, expect.poll, toPass) lies on
    a site, a site's linked line or a declaration a site resolves, or is a site of class `unattributed`;
  - a never-refused class is given only on a positive proof; without it the site falls into a refused class.

Refused classes (unless declared, liveness only, or counted in the ledger):
  liveness      a bound on waiting for something that must happen;
  cost          an elapsed time compared with a bound (or used in a way that is not provably a measurement);
  misuse        real time used as a synchronization: a sleep, a timed silence, a delayed fault, waitForTimeout;
  unattributed  a time token the census cannot attach to a site (a product parameter, a timestamp as data).
Never refused (each on a proof): fake (testing/synctest bubble, Vitest fake timers), measure (an elapsed time that
only reaches a log or report call), interval (the poll step of a loop holding a failing deadline, linked to it; a
zero-delay flush), stub (a sleep of ten minutes or more standing for a hang), relay (a helper's site whose bound is a
parameter: its calls are the sites), order (an elapsed time compared with zero), data (a time token in a test file
that never reads the real clock, a marked `clock-data:` line, a cleared deadline).

The scanners read gofmt'd Go and Biome-formatted TypeScript line by line after blanking comments and string contents:
the formatters' indentation gives the blocks. Every site has a key (file, enclosing function, kind, normalized line,
occurrence) that survives a line move.

  scripts/clock_bounds.py --census [--json PATH] [--root DIR]
"""
from __future__ import annotations

import argparse
import ast
import collections
import fnmatch
import io
import json
import math
import pathlib
import posixpath
import re
import shlex
import subprocess
import sys
import tokenize
import tomllib

CLASSES = ("liveness", "cost", "misuse", "unattributed")
NOT_BOUNDS = ("fake", "measure", "interval", "stub", "relay", "order", "data")
REFUSED = set(CLASSES)

# ── Source text ──────────────────────────────────────────────────────────────────────────────────────────────────────


def blank(text: str, *, ts: bool) -> str:
    """The text with comments removed and string contents replaced by spaces; newlines and quotes are kept, so line
    numbers and indentation hold."""
    out, i, n = [], 0, len(text)
    quotes = "\"'`"
    while i < n:
        c = text[i]
        if c == "/" and i + 1 < n and text[i + 1] == "/":
            j = text.find("\n", i)
            i = n if j < 0 else j
            continue
        if c == "/" and i + 1 < n and text[i + 1] == "*":
            j = text.find("*/", i + 2)
            j = n if j < 0 else j + 2
            out.append("".join("\n" if ch == "\n" else " " for ch in text[i:j]))
            i = j
            continue
        if c in quotes:
            raw = c == "`"
            j = i + 1
            while j < n and text[j] != c:
                if text[j] == "\\" and not (raw and not ts):
                    j += 1
                elif text[j] == "\n" and not raw:
                    break
                j += 1
            body = text[i + 1:j]
            out.append(c + "".join("\n" if ch == "\n" else " " for ch in body) + (c if j < n and text[j] == c else ""))
            i = j + 1 if j < n and text[j] == c else j
            continue
        out.append(c)
        i += 1
    return "".join(out)


def indent(line: str, *, ts: bool) -> int:
    """Nesting depth: tabs for gofmt, two spaces for Biome."""
    stripped = line.lstrip("\t" if not ts else " ")
    width = len(line) - len(stripped)
    return width if not ts else width // 2


def block_end(lines: list[str], start: int, *, ts: bool) -> int:
    """Index of the line closing the block opened at `start` (the first later line at the same depth or shallower
    that starts with a closing bracket), or the last line."""
    depth = indent(lines[start], ts=ts)
    for j in range(start + 1, len(lines)):
        s = lines[j].strip()
        if not s:
            continue
        if indent(lines[j], ts=ts) <= depth:
            if re.match(r"(case\b|default:)", s):
                continue  # gofmt puts a switch's or select's cases at its own depth
            return j if s[0] in "})]" else j - 1
    return len(lines) - 1


def norm(line: str) -> str:
    return " ".join(line.split())


def words(expr: str) -> set[str]:
    return set(re.findall(r"[A-Za-z_$][\w$]*", expr or ""))


def call_span(lines: list[str], i: int, at: int, limit: int = 12) -> tuple[str, int]:
    """The text of the call whose `(` is at (i, at), joined across lines until balanced, and its last line."""
    depth, text = 0, ""
    for k in range(i, min(len(lines), i + limit)):
        seg = lines[k][at:] if k == i else " " + lines[k].strip()
        for ch in seg:
            text += ch
            if ch in "([{":
                depth += 1
            elif ch in ")]}":
                depth -= 1
                if depth == 0:
                    return text, k
    return text, min(len(lines), i + limit) - 1


def split_args(call: str) -> list[str]:
    """The top-level arguments of `(…)`."""
    out, depth, cur = [], 0, ""
    for ch in call[1:]:
        if ch in "([{":
            depth += 1
        elif ch in ")]}":
            if depth == 0:
                break
            depth -= 1
        if ch == "," and depth == 0:
            out.append(cur.strip())
            cur = ""
            continue
        cur += ch
    if cur.strip():
        out.append(cur.strip())
    return out


def call_args(lines: list[str], i: int, at: int) -> list[str]:
    return split_args(call_span(lines, i, at)[0])


def nth(args: list[str], k: int) -> str:
    return args[k] if -len(args) <= k < len(args) else ""


# ── Durations ────────────────────────────────────────────────────────────────────────────────────────────────────────

GO_UNIT_MS = {"Nanosecond": 1e-6, "Microsecond": 1e-3, "Millisecond": 1, "Second": 1000, "Minute": 60_000,
              "Hour": 3_600_000}
GO_DURATION = re.compile(r"(?:(\d+(?:\.\d+)?)\s*\*\s*)?time\.(Nanosecond|Microsecond|Millisecond|Second|Minute|Hour)\b")


def go_ms(expr: str) -> float | None:
    """Milliseconds of a literal Go duration (`5 * time.Second`, `time.Minute`), or None for any other expression."""
    m = GO_DURATION.fullmatch((expr or "").strip())
    if not m:
        return None
    return float(m.group(1) or 1) * GO_UNIT_MS[m.group(2)]


def ts_ms(expr: str) -> float | None:
    s = (expr or "").strip().replace("_", "")
    return float(s) if re.fullmatch(r"\d+(?:\.\d+)?", s) else None


def num(v: float | None) -> float | int | None:
    return None if v is None else (int(v) if float(v).is_integer() else v)


# ── Scope ────────────────────────────────────────────────────────────────────────────────────────────────────────────


def go_test_only_packages(root: pathlib.Path, files: list[str]) -> set[str]:
    """Package directories whose importers are all test files or test-only packages (to a fixpoint), with one importer
    at least: test helpers that live outside _test.go files (transporttest, memnet, conformance, testutil)."""
    mods = []
    for f in files:
        if f == "go.mod" or f.endswith("/go.mod"):
            m = re.search(r"^module\s+(\S+)", (root / f).read_text(errors="replace"), re.M)
            if m:
                mods.append((str(pathlib.PurePosixPath(f).parent), m.group(1)))
    mods.sort(key=lambda dm: -len(dm[1]))
    gofiles = [f for f in files if f.endswith(".go") and "/testdata/" not in f]
    dirs = {str(pathlib.PurePosixPath(f).parent) for f in gofiles if not f.endswith("_test.go")}
    importers: dict[str, list[tuple[str, bool]]] = collections.defaultdict(list)
    for f in gofiles:
        text = (root / f).read_text(errors="replace")
        for block in re.findall(r"^import\s*\((.*?)^\)|^import\s+(?:\w+\s+)?(\"[^\"]+\")", text, re.M | re.S):
            for imp in re.findall(r"\"([^\"]+)\"", " ".join(block)):
                for d, mod in mods:
                    if imp == mod or imp.startswith(mod + "/"):
                        rest = imp[len(mod):].lstrip("/")
                        target = posixpath.normpath(posixpath.join(d, rest)) if rest else d
                        importers[target].append((str(pathlib.PurePosixPath(f).parent), f.endswith("_test.go")))
                        break
    only: set[str] = set()
    changed = True
    while changed:
        changed = False
        for d in dirs - only:
            imps = importers.get(d, [])
            if imps and all(test or src in only for src, test in imps if src != d) and \
                    any(src != d for src, _ in imps):
                only.add(d)
                changed = True
    return only


TS_IMPORT = re.compile(r"""(?:\bfrom|\bimport)\s*\(?\s*["']([^"']+)["']|\bnew\s+URL\(\s*["']([^"']+)["']\s*,\s*import\.meta\.url""")
TS_EXT = (".ts", ".mts", ".js", ".mjs", ".svelte")


def ts_resolver(root: pathlib.Path, files: list[str]):
    fs = set(files)
    aliases = {}
    for f in files:
        m = re.fullmatch(r"(frontend/packages/[^/]+)/package\.json", f)
        if m:
            try:
                name = json.loads((root / f).read_text()).get("name")
            except ValueError:
                continue
            if name and f"{m.group(1)}/src/index.ts" in fs:
                aliases[name] = f"{m.group(1)}/src/index.ts"

    def resolve(f: str, spec: str) -> str | None:
        if spec in aliases:
            return aliases[spec]
        if not spec.startswith("."):
            return None
        base = posixpath.normpath(posixpath.join(posixpath.dirname(f), spec))
        for c in (base, base + ".ts", base + ".js", base + ".svelte", base + "/index.ts", re.sub(r"\.js$", ".ts", base)):
            if c in fs:
                return c
        return None
    return resolve


def glob_regex(pattern: str) -> str:
    """The regex source a POSIX path fully matches when it matches the glob pattern, as glob.translate(pattern,
    recursive=True, include_hidden=True) gives it: `*` and `?` stay inside one segment, a whole `**` segment spans any
    number of non-empty segments (none included), `[...]` is a class (`[!...]` negated), hidden names match; on the
    census's domain (patterns after posixpath.normpath, paths of files, so no empty segment) it decides as glob.translate
    does (scripts/clock_bounds_test.py, TsGlobs). Written out because
    glob.translate is Python 3.13+ and the CI image runs Ubuntu noble's Python 3.12 (block TB1r)."""
    out = []
    segs = pattern.split("/")
    for n, seg in enumerate(segs):
        last = n == len(segs) - 1
        if seg == "**":
            out.append(".*" if last else "(?:[^/]+/)*")
            continue
        part, i = [], 0
        while i < len(seg):
            c = seg[i]
            if c == "*":
                part.append("[^/]*")
            elif c == "?":
                part.append("[^/]")
            elif c == "[":
                j = i + 1
                j += seg[j:j + 1] == "!"
                j += seg[j:j + 1] == "]"
                k = seg.find("]", j)
                if k < 0:
                    part.append(re.escape(c))
                else:
                    body = seg[i + 1:k]
                    part.append("[" + ("^" + body[1:] if body.startswith("!") else body).replace("\\", "\\\\") + "]")
                    i = k
            else:
                part.append(re.escape(c))
            i += 1
        out.append("".join(part) + ("" if last else "/"))
    return "".join(out)


def ts_globs(f: str, raw: str, frontend: list[str]) -> set[str]:
    """Files an `import.meta.glob(…)` of f reaches (negated patterns honoured)."""
    out: set[str] = set()
    for m in re.finditer(r"import\.meta\.glob\s*(?:<[^>]*>)?\(", raw):
        text = split_args(call_span(raw[m.end() - 1:].splitlines() or [""], 0, 0, limit=20)[0])
        pats = re.findall(r"[\"']([^\"']+)[\"']", text[0] if text else "")
        pos = [posixpath.normpath(posixpath.join(posixpath.dirname(f), p)) for p in pats if not p.startswith("!")]
        neg = [posixpath.normpath(posixpath.join(posixpath.dirname(f), p[1:])) for p in pats if p.startswith("!")]
        pos_re = [re.compile(glob_regex(p)) for p in pos]
        neg_re = [re.compile(glob_regex(p)) for p in neg]
        out |= {x for x in frontend if any(r.fullmatch(x) for r in pos_re) and not any(r.fullmatch(x) for r in neg_re)}
    return out


def is_ts_test(f: str) -> bool:
    return bool(re.search(r"\.(?:test|spec)\.(?:ts|js|mts)$", f)) or (f.startswith("frontend/e2e/") and f.endswith(".ts"))


def is_ts_config(f: str) -> bool:
    return bool(re.fullmatch(r"frontend/(?:vite|vitest|playwright[\w.]*)\.config\.ts", f))


def ts_scope(root: pathlib.Path, files: list[str]) -> tuple[list[str], list[str], list[str]]:
    """(tests and configs, test-only modules, shared modules): the modules a test reaches (relative imports, workspace
    packages, import.meta.glob, the setup files of the configs) that no product entry (a module script of
    frontend/*.html) reaches; and the product modules a test reaches, whose waiting functions make test calls sites."""
    frontend = [f for f in files if f.startswith("frontend/") and "/node_modules/" not in f and f.endswith(TS_EXT)]
    resolve = ts_resolver(root, frontend + [f for f in files if f.endswith("package.json")])
    raw = {f: (root / f).read_text(errors="replace") for f in frontend}
    deps = {f: {r for specs in TS_IMPORT.findall(t) for spec in specs if spec and (r := resolve(f, spec))}
            | ts_globs(f, t, frontend) for f, t in raw.items()}

    def reach(starts):
        seen, todo = set(starts), list(starts)
        while todo:
            for y in deps.get(todo.pop(), ()):
                if y not in seen:
                    seen.add(y)
                    todo.append(y)
        return seen
    entries = []
    for f in files:
        if re.fullmatch(r"frontend/[^/]+\.html", f):
            for src in re.findall(r"<script[^>]*type=\"module\"[^>]*src=\"/?([^\"]+)\"", (root / f).read_text(errors="replace")):
                entries.append(posixpath.normpath(posixpath.join("frontend", src)))
    tests = sorted(f for f in frontend if is_ts_test(f) or is_ts_config(f))
    roots = [f for f in tests if not is_ts_config(f)]  # a config's own imports are build plugins, not test code
    for f in tests:
        if is_ts_config(f):
            for spec in re.findall(r"setupFiles\s*:\s*\[([^\]]*)\]", raw[f]):
                roots += [posixpath.normpath(posixpath.join("frontend", s)) for s in re.findall(r"[\"']([^\"']+)[\"']", spec)]
    from_tests, from_product = reach([r for r in roots if r in raw]), reach([e for e in entries if e in raw])
    only = from_tests - from_product - set(tests)
    shared = (from_tests & from_product) - set(tests)
    ts_like = lambda f: f.endswith((".ts", ".mts")) and not f.endswith(".d.ts")
    return tests, sorted(f for f in only if not f.endswith(".d.ts")), sorted(f for f in shared if ts_like(f))


# ── Shared site record ───────────────────────────────────────────────────────────────────────────────────────────────


class FileScan:
    """The sites of one file, with the lines each site accounts for."""

    def __init__(self, path: str, lang: str, lines: list[str], raw: list[str]):
        self.path, self.lang, self.lines, self.raw = path, lang, lines, raw
        self.sites: list[dict] = []
        self.accounted: set[int] = set()

    def add(self, i: int, col: int, cls: str, kind: str, expr: str = "", *, value=None, span=None, **extra) -> dict:
        if value is None and expr:
            value = go_ms(expr) if self.lang == "go" else py_ms(expr) if self.lang == "py" else ts_ms(expr)
        s = {"lang": self.lang, "file": self.path, "line": i + 1, "col": col, "func": "", "kind": kind, "class": cls,
             "expr": expr, "value_ms": num(value), "text": norm(self.lines[i]) if i < len(self.lines) else "",
             "synthetic": False, "outer_ms": None, "nesting": False}
        s.update(extra)
        a, b = span if span else (i, i)
        self.accounted |= set(range(a, b + 1))
        self.sites.append(s)
        return s


def fails_go(body: list[str]) -> bool:
    """A Go block reports a failure: a test failure, a panic, or a return of anything but nil or true."""
    return any(GO_TESTFAIL.search(l) or re.search(r"\breturn\s+(?!nil\b|true\b)\S", l) for l in body)


def fails_ts(body: list[str]) -> bool:
    return any(re.search(r"\bthrow\b|\breject\(|\bexpect\.fail\(|\bassert\.fail\(|\.toBe\(\s*false\s*\)|"
                         r"\bfail\(", l) for l in body)


# ── Go ───────────────────────────────────────────────────────────────────────────────────────────────────────────────

GO_FUNC = re.compile(r"^func\s+(\([^)]*\)\s*)?(\w+)\s*(?:\[[^\]]*\])?\(")
GO_LIT_FUNC = re.compile(r"^\s*(\w+)\s*:?=\s*func\(")
GO_BUBBLE = re.compile(r"\bsynctest\.(?:Test|Run)\(")
HANG_MS = 10 * 60_000  # a sleep this long stands for a process or peer that never answers (a hang stub)
GO_TESTFAIL = re.compile(r"\b(?:t|tb|b|f|s|rt|\w+\.rt|\w+\.t)\.(?:Fatal|Fatalf|Error|Errorf|FailNow|Fail)\(|"
                         r"\b(?:require|assert)\.\w+\(|\bpanic\(")
CMP_FLIP = {"<": ">", ">": "<", "<=": ">=", ">=": "<=", "==": "==", "!=": "!="}  # the other operand order
GO_CMP = r"(?:<=|>=|==|!=|<(?!-)|>)"
GO_SUFFIX = r"(?:\.(?:Seconds|Milliseconds|Microseconds|Nanoseconds|Minutes|Hours)\(\)|\.(?:Round|Truncate)\([^()]*\))?"
GO_TOKEN = re.compile(r"\btime\.(?:Nanosecond|Microsecond|Millisecond|Second|Minute|Hour)\b|\btime\.Duration\(|"
                      r"\btime\.ParseDuration\(|\btime\.Until\(")
GO_REAL = re.compile(r"\btime\.(?:Now|Sleep|After|AfterFunc|NewTimer|NewTicker|Tick|Since|Until)\(|"
                     r"\bcontext\.With(?:Timeout|Deadline)|\bSet(?:Read|Write)?Deadline\(|"
                     r"\b(?:require|assert)\.(?:Eventually|Never)")
GO_DEADLINE_CMP = re.compile(r"time\.Now\(\)\.(?:After|Before)\(|\.(?:After|Before)\(time\.Now\(\)\)|time\.Since\(|"
                             r"time\.Until\(|\.Err\(\)\s*[!=]=\s*nil|\.Sub\(")
GO_LOG = re.compile(r"(?:\.(?:Log|Logf|Error|Errorf|Fatal|Fatalf|Skip|Skipf|Print|Printf|Println|Sprintf|Sprint|"
                    r"Errorf|ReportMetric|Info|Debug|Warn)|\bfmt\.\w+|\blog\.\w+)$")


class GoFunc:
    def __init__(self, name, start, end, params, method, literal):
        self.name, self.start, self.end, self.params, self.method, self.literal = name, start, end, params, method, literal
        self.dur = {p: k for k, (p, typ) in enumerate(params) if typ == "time.Duration"}


def go_params(sig: str) -> list[tuple[str, str]]:
    items = split_args(sig)
    out, typ = [], ""
    for item in reversed(items):
        parts = item.split(None, 1)
        if len(parts) == 2:
            name, typ = parts
        else:
            name = parts[0] if parts else ""
        out.append((name, typ.strip()))
    return list(reversed(out))


def go_functions(lines: list[str]) -> list[GoFunc]:
    out = []
    for i, line in enumerate(lines):
        m = GO_FUNC.match(line)
        lit = None if m else GO_LIT_FUNC.match(line)
        if not (m or lit):
            continue
        at = m.end() - 1 if m else lit.end() - 1
        sig = call_span(lines, i, at)[0]
        out.append(GoFunc((m or lit).group(2 if m else 1), i, block_end(lines, i, ts=False), go_params(sig),
                          bool(m and m.group(1)), bool(lit)))
    return out


def innermost(funcs, i):
    best = None
    for f in funcs:
        if f.start <= i <= f.end and (best is None or f.start >= best.start):
            best = f
    return best


def enclosing_loop(lines: list[str], i: int) -> int | None:
    """The nearest `for` line holding line i (line i itself when it is a for header)."""
    if lines[i].lstrip().startswith("for ") or lines[i].strip() == "for {":
        return i
    depth = indent(lines[i], ts=False)
    for j in range(i - 1, -1, -1):
        s = lines[j].strip()
        if not s:
            continue
        d = indent(lines[j], ts=False)
        if d < depth:
            if s.startswith("for ") or s == "for {":
                return j
            if GO_FUNC.match(lines[j]) or re.search(r"\bfunc\(", s):
                return None
            depth = d
    return None


def fails_after(lines: list[str], head: int, end: int, *, ts: bool) -> bool:
    """One of the (at most three) statements that follow the loop opened at `head` and closed at `end`, in the same
    block, fails: the loop's exit at its deadline is a failure, not the success of a timed window."""
    depth, n = indent(lines[head], ts=ts), 0
    for j in range(end + 1, len(lines)):
        s = lines[j].strip()
        if not s:
            continue
        if indent(lines[j], ts=ts) < depth or n == 3:
            return False
        if indent(lines[j], ts=ts) > depth:
            continue
        n += 1
        if s.endswith("{") and not re.match(r"(?:if|\} else if)\b|if\s*\(", s):
            continue  # a loop, switch, select or literal after it: its inner failures are its own
        block = lines[j:block_end(lines, j, ts=ts) + 1] if s.endswith("{") else [lines[j]]
        if (fails_ts(block) if ts else fails_go(block)):
            return True
    return False


def go_loop_deadline(lines: list[str], loop: int) -> int | None:
    """The line of a failing deadline comparison of the loop at `loop`: an `if` on the clock whose body fails, a
    failing timer or cancellation arm, or a header on the clock whose loop is followed by a failure."""
    end = block_end(lines, loop, ts=False)
    for j in range(loop + 1, end):
        s = lines[j].strip()
        if re.match(r"(?:if|\} else if)\b", s) and GO_DEADLINE_CMP.search(s):
            if fails_go(lines[j:block_end(lines, j, ts=False) + 1]):
                return j
        if re.match(r"case\s+<-\s*(?:.*\.Done\(\)|time\.After\(|\w+\.C\b)", s) and "Ticker" not in s:
            arms_end = next((k for k in range(j + 1, end) if indent(lines[k], ts=False) <= indent(lines[j], ts=False)
                             and lines[k].strip()), end)
            if fails_go(lines[j + 1:arms_end]):
                return j
    header = lines[loop]
    if GO_DEADLINE_CMP.search(header) or re.search(r"\b(?:end|deadline|until|stop|limit)\w*\b", header):
        if fails_after(lines, loop, end, ts=False):
            return loop
    return None


def select_arms(lines: list[str], case_at: int) -> tuple[list[int], int]:
    depth = indent(lines[case_at], ts=False)
    start = case_at
    for j in range(case_at - 1, -1, -1):
        if lines[j].strip() and indent(lines[j], ts=False) == depth and not re.match(r"\s*(case\b|default:)", lines[j]):
            start = j
            break
    end = block_end(lines, start, ts=False)
    arms = [j for j in range(start + 1, end) if indent(lines[j], ts=False) == depth and
            re.match(r"\s*(case\b|default:)", lines[j])]
    nxt = [j for j in arms if j > case_at]
    return arms, (nxt[0] - 1 if nxt else end - 1)


def arm_body(lines: list[str], arms: list[int], k: int, last: int) -> list[str]:
    a = arms[k]
    b = arms[k + 1] - 1 if k + 1 < len(arms) else last
    return lines[a:b + 1]


def cancel_arm(line: str) -> bool:
    return bool(re.search(r"<-\s*(?:\w+\.)*(?:ctx|Context\(\))\.Done\(\)|<-\s*ctx\.Done\(\)", line))


def cmp_ops(cond: str, subject: str) -> list[tuple[str, str]]:
    """(operator, other operand) of each comparison applied to `subject` (a regex), the subject on the left."""
    subj = rf"(?:float64\(|int64\(|int\()?(?:{subject}){GO_SUFFIX}\)?"
    out = [(m.group(1), m.group(2)) for m in re.finditer(rf"{subj}\s*(?:/\s*[\w.]+\s*)?({GO_CMP})\s*([\w.()*+ -]*)", cond)]
    out += [(CMP_FLIP[m.group(2)], m.group(1)) for m in re.finditer(rf"([\w.()]+)\s*({GO_CMP})\s*{subj}", cond)]
    return out


def elapsed_class(ops: list[tuple[str, str]]) -> tuple[str, str]:
    o = [op for op, _ in ops]
    if "in" in o:
        return "cost", "elapsed-use"  # a membership or identity test beside the comparison: another use
    if all(re.fullmatch(r"\s*0\s*\)?\s*\{?\s*", other) for _, other in ops) and not {"==", "!="} & set(o):
        return "order", "elapsed-sign"
    if any(x in ("==", "!=") for x in o):
        return "misuse", "exact-elapsed"
    up = any(x in (">", ">=") for x in o)
    lo = any(x in ("<", "<=") for x in o)
    if up and lo:
        return "cost", "band-elapsed"
    return "cost", "upper-elapsed" if up else "lower-elapsed"


class GoPackage:
    """Every scanned Go file of one directory, its functions, and its relays."""

    def __init__(self, d: str, files: dict[str, tuple[list[str], list[str]]], test_only: bool):
        self.dir, self.files, self.test_only = d, files, test_only
        self.funcs = {f: go_functions(lines) for f, (lines, _) in files.items()}


def go_bubbles(pkg: GoPackage) -> dict[str, list[tuple[int, int]]]:
    """Line ranges run inside a testing/synctest bubble: the function literal passed to synctest.Test or Run, a
    function passed by name, and (to a fixpoint) a helper whose every call lies in a bubble."""
    ranges: dict[str, list[tuple[int, int]]] = {f: [] for f in pkg.files}
    by_name: dict[str, list[tuple[str, int, int]]] = collections.defaultdict(list)
    for f, fs in pkg.funcs.items():
        for fn in fs:
            if not fn.literal:
                by_name[fn.name].append((f, fn.start, fn.end))
    bubble_funcs: set[str] = set()
    for f, (lines, _) in pkg.files.items():
        for i, line in enumerate(lines):
            m = GO_BUBBLE.search(line)
            if not m:
                continue
            arg = nth(call_args(lines, i, m.end() - 1), -1)
            if re.fullmatch(r"\w+", arg) and arg in by_name:
                bubble_funcs.add(arg)
            else:
                ranges[f].append((i, block_end(lines, i, ts=False)))

    def inside(f, i):
        return any(a <= i <= b for a, b in ranges[f]) or any(
            a <= i <= b for name in bubble_funcs for g, a, b in by_name[name] if g == f)
    calls_of: dict[str, list[tuple[str, int]]] = collections.defaultdict(list)
    for f, (lines, _) in pkg.files.items():
        for i, line in enumerate(lines):
            if GO_FUNC.match(line):
                continue
            for m in re.finditer(r"(\w+)\(", line):
                if m.group(1) in by_name:
                    calls_of[m.group(1)].append((f, i))
    changed = True
    while changed:
        changed = False
        for name in by_name:
            if name in bubble_funcs or name.startswith(("Test", "Benchmark", "Fuzz", "Example")):
                continue
            calls = calls_of.get(name, [])
            if calls and all(inside(f, i) for f, i in calls):
                bubble_funcs.add(name)
                changed = True
    for name in bubble_funcs:
        for f, a, b in by_name[name]:
            ranges[f].append((a, b))
    return ranges


def reads_real(text: str, path: str) -> bool:
    """A Go file reads the real clock (a primitive call outside comments and strings): the proof `data`/`virtual`
    rests on its absence, and transfer rule T3 reads it at a base. TypeScript has no virtual class."""
    return not path.endswith(".go") or bool(GO_REAL.search(blank(text, ts=False)))


GO_TIME_ALIAS = re.compile(r"^\s*(?:import\s+)?([A-Za-z_]\w*|\.)\s+\"time\"\s*$")


def go_scan_file(fs: FileScan, funcs: list[GoFunc], elapsed_fns: set[str], compare_helpers: dict,
                 real: bool = False) -> None:
    """The direct sites of one Go file (relay calls are added by the package pass); `real` denies the file its virtual
    proof (transfer rule T3 classifies a base's content that way)."""
    lines = fs.lines
    real = real or bool(GO_REAL.search("\n".join(lines)))
    fs.real = real
    for i, line in enumerate(fs.raw):  # `time` under another name: its calls are beyond the census
        m = GO_TIME_ALIAS.match(line)
        if m and m.group(1) not in ("_", "import"):
            fs.add(i, 0, "unattributed", "time-alias", "")
    timers: dict[tuple[int, str], tuple[str, str]] = {}

    def func_of(i):
        return innermost(funcs, i)

    for i, line in enumerate(lines):
        if not any(k in line for k in ("time.", "context.", "Deadline(", "Eventually", "Never", ".Reset(", ".Sub(")) \
                and not any(re.search(rf"\b{re.escape(n)}\(", line) for n in elapsed_fns):
            continue
        fn = func_of(i)
        for m in re.finditer(r"\btime\.Sleep\(", line):
            expr = nth(call_args(lines, i, m.end() - 1), 0)
            if (go_ms(expr) or 0) >= HANG_MS:
                fs.add(i, m.start(), "stub", "hang-stub", expr)
            else:
                go_sleep(fs, i, m.start(), expr, "sleep")
        for m in re.finditer(r"\btime\.After\(", line):
            go_after(fs, i, m)
        for m in re.finditer(r"\btime\.(NewTimer|NewTicker|Tick)\(", line):
            expr = nth(call_args(lines, i, m.end() - 1), 0)
            name = re.match(r"\s*(\w+)\s*:?=", line)
            if m.group(1) == "NewTimer":
                cls, kind = "liveness", "timer"
            else:
                cls, kind, link = go_ticker(lines, i, name.group(1) if name else None, fn)
            s = fs.add(i, m.start(), cls, kind, expr)
            if m.group(1) != "NewTimer" and cls == "interval":
                s["link"] = link + 1
            if name:
                timers[(fn.start if fn else -1, name.group(1))] = (s["class"], s["kind"])
        for m in re.finditer(r"\b(\w+)\.Reset\(", line):
            known = timers.get((fn.start if fn else -1, m.group(1)))
            expr = nth(call_args(lines, i, m.end() - 1), 0)
            if known or GO_TOKEN.search(expr):
                fs.add(i, m.start(), *(known or ("liveness", "timer")), expr)
        for m in re.finditer(r"\btime\.AfterFunc\(", line):
            args = call_args(lines, i, m.end() - 1)
            cb = nth(args, 1)
            body = [cb]
            if cb.startswith("func("):
                body = lines[i:block_end(lines, i, ts=False) + 1]
            watchdog = fails_go(body[1:] if len(body) > 1 else body) or re.search(r"\b\w*[cC]ancel\w*\b", " ".join(body))
            fs.add(i, m.start(), *(("liveness", "watchdog") if watchdog else ("misuse", "delayed-fault")), nth(args, 0))
        for m in re.finditer(r"\bcontext\.With(?:Timeout|Deadline)(?:Cause)?\(", line):
            expr = nth(call_args(lines, i, m.end() - 1), 1)
            expr = go_now_add(expr) or expr
            silent = any(re.search(r"\berr\s*==\s*nil\b", lines[j]) and fails_go(lines[j:block_end(lines, j, ts=False) + 1])
                         for j in range(i + 1, min(len(lines), i + 8)) if re.match(r"\s*if\b", lines[j]))
            fs.add(i, m.start(), *(("misuse", "absence-by-silence") if silent else ("liveness", "context-timeout")), expr)
        for m in re.finditer(r"\bSet(?:Read|Write)?Deadline\(", line):
            if re.match(r"\s*func\b", line):  # a method's declaration (a fake conn), not a call
                continue
            arg = nth(call_args(lines, i, m.end() - 1), 0)
            if re.fullmatch(r"time\.Time\{\}", arg):
                fs.add(i, m.start(), "data", "deadline-clear", arg)
            elif arg == "time.Now()":
                fs.add(i, m.start(), "data", "deadline-now", arg)
            else:
                fs.add(i, m.start(), "liveness", "io-deadline", go_now_add(arg) or arg)
        for m in re.finditer(r"\b(?:require|assert)\.(Eventually\w*|Never\w*)\(", line):
            args = call_args(lines, i, m.end() - 1)
            never = m.group(1).startswith("Never")
            fs.add(i, m.start(), *(("misuse", "absence-by-silence") if never else ("liveness", "eventually")), nth(args, 2))
        for m in re.finditer(r"\btime\.Now\(\)\.Add\(", line):
            if re.search(r"\b(?:Set(?:Read|Write)?Deadline|context\.With\w+)\([^)]*$", line[:m.start()]):
                continue
            go_deadline(fs, i, m, fn)
        sources = [(m.start(), m.end()) for m in re.finditer(r"\btime\.Since\(", line)]
        if real:
            sources += [(m.start(), m.end()) for m in re.finditer(r"(?:\b\w+(?:\(\))?(?:\.\w+(?:\(\))?)*|\])\.Sub\(", line)]
        sources += [(m.start(), m.end()) for n in elapsed_fns for m in re.finditer(rf"(?<![\w.]){re.escape(n)}\(", line)
                    if not GO_FUNC.match(line)]
        for a, b in sources:
            go_elapsed(fs, i, a, b, fn, compare_helpers, elapsed_fns)


def go_now_add(expr: str) -> str | None:
    m = re.fullmatch(r"time\.Now\(\)\.Add\((.*)\)", expr.strip())
    return m.group(1).strip() if m else None


def go_sleep(fs: FileScan, i: int, col: int, expr: str, misuse_kind: str) -> None:
    lines = fs.lines
    loop = enclosing_loop(lines, i)
    if loop is not None:
        dl = go_loop_deadline(lines, loop)
        if dl is not None:
            s = fs.add(i, col, "interval", "poll-interval", expr)
            s["link"] = go_deadline_site_line(lines, dl) + 1
            return
        head = lines[loop]
        body = lines[loop:block_end(lines, loop, ts=False) + 1]
        cm = re.match(r"\s*for\s+(?:\w+\s*:=\s*0;\s*\w+\s*<\s*([\w.]+)|(?:\w+\s*:=\s*)?range\s+(\d+|\w+)\s*\{)", head)
        if cm and any(re.search(r"\b(?:break|return)\b", l) for l in body):
            count = cm.group(1) or cm.group(2)
            step = go_ms(expr)
            value = int(count) * step if count.isdigit() and step is not None else None
            fs.add(i, col, "liveness", "count-poll", f"{count} * ({expr})", value=value)
            return
    fs.add(i, col, "misuse", misuse_kind, expr)


def go_deadline_site_line(lines: list[str], dl: int) -> int:
    """The line defining the deadline a comparison at dl uses (its `time.Now().Add` assignment), else dl itself."""
    for name in re.findall(r"\b(\w+)\b", lines[dl]):
        for j in range(dl, max(-1, dl - 60), -1):
            if re.search(rf"\b{re.escape(name)}\s*:?=\s*time\.Now\(\)\.Add\(", lines[j]):
                return j
    return dl


def go_after(fs: FileScan, i: int, m: re.Match) -> None:
    lines, line = fs.lines, fs.lines[i]
    expr = nth(call_args(lines, i, m.end() - 1), 0)
    if re.match(r"\s*case\b", line):
        arms, last = select_arms(lines, i)
        k = arms.index(i) if i in arms else 0
        own = arm_body(lines, arms, k, last) if arms else [line]
        others = [arm_body(lines, arms, j, last) for j in range(len(arms)) if j != k and not cancel_arm(lines[arms[j]])]
        if fails_go(own):
            fs.add(i, m.start(), "liveness", "select-timeout", expr)
        elif any(fails_go(b) for b in others):
            fs.add(i, m.start(), "misuse", "absence-by-silence", expr)
        elif not others and len(own) == 1:
            go_sleep(fs, i, m.start(), expr, "sleep-after")
        else:
            fs.add(i, m.start(), "liveness", "select-timeout", expr)
    elif re.search(r"(?<![\w.])<-\s*time\.After\(", line) and not re.search(r"\bcase\b|:=|=", line):
        go_sleep(fs, i, m.start(), expr, "sleep-after")
    else:
        fs.add(i, m.start(), "liveness", "timer", expr)


def go_ticker(lines, i, name, fn) -> tuple[str, str, int | None]:
    """A ticker is a poll step only when the loop it drives holds a failing deadline."""
    uses = [i]
    if name and fn:
        uses = [j for j in range(i, fn.end + 1) if re.search(rf"\b{re.escape(name)}\.C\b", lines[j])] or [i]
    for j in uses:
        loop = enclosing_loop(lines, j)
        if loop is not None and (dl := go_loop_deadline(lines, loop)) is not None:
            return "interval", "ticker", go_deadline_site_line(lines, dl)
    return "misuse", "ticker", None


def go_deadline(fs: FileScan, i: int, m: re.Match, fn) -> None:
    """`time.Now().Add(x)` held in a name: a liveness deadline when a comparison on it fails, a timed window (a
    silence) when it only ends a loop that does not fail; not a site otherwise (its tokens are accounted alone)."""
    lines, line = fs.lines, fs.lines[i]
    expr = nth(call_args(lines, i, m.end() - 1), 0)
    a = re.search(r"(?:for\s+)?(\w+)\s*:?=\s*time\.Now\(\)\.Add\(", line)
    if not a:
        return
    name = a.group(1)
    end = fn.end if fn else min(len(lines) - 1, i + 60)
    uses = [j for j in range(i, end + 1) if re.search(rf"(?<![\w.]){re.escape(name)}\b", lines[j])]
    failing = window = False
    for j in uses:
        s = lines[j].strip()
        if re.match(r"(?:if|\} else if)\b", s) and j != i and fails_go(lines[j:block_end(lines, j, ts=False) + 1]):
            failing = True
        elif s.startswith("for "):
            if fails_after(lines, j, block_end(lines, j, ts=False), ts=False):
                failing = True
            else:
                window = True
        elif j != i:
            failing = True  # given to a deadline primitive or a helper: a bound
    if failing or not window:
        fs.add(i, m.start(), "liveness", "deadline", expr)
    else:
        fs.add(i, m.start(), "misuse", "timed-window", expr)


def go_call_at(line: str, pos: int) -> tuple[str, int] | None:
    """The name of the innermost call whose parentheses hold position pos, and the argument index pos is in."""
    depth, k = 0, 0
    for j in range(pos - 1, -1, -1):
        ch = line[j]
        if ch in ")]}":
            depth += 1
        elif ch in "([{":
            if depth == 0:
                if ch != "(":
                    return None
                m = re.search(r"([\w.]+)\s*$", line[:j])
                return (m.group(1) if m else "", k)
            depth -= 1
        elif ch == "," and depth == 0:
            k += 1
    return None


def go_elapsed(fs: FileScan, i: int, a: int, b: int, fn, compare_helpers: dict, elapsed_fns: set[str]) -> None:
    """An elapsed time (time.Since, a .Sub of the real clock, a helper returning one): compared, it is a cost (an
    order when compared with zero, a deadline when it fails a poll loop); only logged or reported, a measurement;
    returned, its function is a relay; any other use is a cost the census cannot prove harmless."""
    lines, line = fs.lines, fs.lines[i]
    span, _ = call_span(lines, i, b - 1)
    src = line[a:b - 1] + span
    esc = re.escape(src)
    head = line.lstrip()
    if head.startswith("for ") and src in line.split("{")[0]:
        end = block_end(lines, i, ts=False)
        cls = ("liveness", "deadline") if fails_after(lines, i, end, ts=False) else ("misuse", "time-loop")
        fs.add(i, a, *cls)
        return
    ops = cmp_ops(line, esc)
    if ops:
        go_elapsed_cmp(fs, i, a, ops)
        return
    asg = re.match(r"\s*(?:if\s+)?([\w, ]+?)\s*(?::=|=)\s*(.*?)(?:;(.*))?$", line)
    parts = split_args("(" + asg.group(2) + ")") if asg else []
    idx = None
    if asg and asg.start(2) <= a:
        offset, rhs = asg.start(2), asg.group(2)
        for k, p in enumerate(parts):
            at = rhs.find(p, offset - asg.start(2))
            if at + asg.start(2) <= a < at + asg.start(2) + len(p):
                idx = k
                break
            offset = at + asg.start(2) + len(p)
    if idx is not None and re.fullmatch(rf"{esc}{GO_SUFFIX}", parts[idx].strip()):
        names = [n.strip() for n in asg.group(1).split(",")]
        name = names[idx] if idx < len(names) else names[-1]
        if name == "_":
            fs.add(i, a, "measure", "elapsed-logged")
            return
        if asg.group(3) and (ops := cmp_ops(asg.group(3), rf"(?<![\w.]){re.escape(name)}\b")):
            go_elapsed_cmp(fs, i, a, ops)
            return
        go_elapsed_name(fs, i, a, name, fn, compare_helpers, elapsed_fns)
        return
    if re.match(r"\s*return\b", line):
        fs.add(i, a, "relay", "elapsed-return")
        return
    call = go_call_at(line, a)
    if call and GO_LOG.search(call[0]):
        fs.add(i, a, "measure", "elapsed-logged")
    elif call and call[0].split(".")[-1] in compare_helpers:
        return  # the helper's call is the site (package pass)
    else:
        fs.add(i, a, "cost", "elapsed-unknown")


def go_elapsed_cmp(fs: FileScan, i: int, col: int, ops) -> None:
    lines = fs.lines
    cls = elapsed_class(ops)
    if cls[0] == "cost" and re.match(r"\s*(?:if|\} else if)\b", lines[i]):
        loop = enclosing_loop(lines, i)
        if loop is not None and fails_go(lines[i:block_end(lines, i, ts=False) + 1]) and any(
                re.search(r"time\.Sleep\(|time\.After\(|\.C\b|Ticker", l)
                for l in lines[loop:block_end(lines, loop, ts=False) + 1]):
            cls = ("liveness", "deadline")
    expr = next((o.strip(" {)") for _, o in ops if GO_TOKEN.search(o) or re.search(r"\w", o)), "")
    fs.add(i, col, *cls, expr if go_ms(expr) is not None else "")


def go_elapsed_name(fs: FileScan, i: int, col: int, name: str, fn, compare_helpers, elapsed_fns) -> None:
    lines = fs.lines
    end = fn.end if fn else min(len(lines) - 1, i + 40)
    pat = rf"(?<![\w.]){re.escape(name)}\b"
    found, unknown, returned, logged = [], False, False, False
    for j in range(i + 1, end + 1):
        line = lines[j]
        if not re.search(pat, line):
            continue
        if re.match(rf"\s*{re.escape(name)}\s*=", line):
            break
        if ops := cmp_ops(line, pat):
            found.append((j, ops))
            continue
        if re.match(rf"\s*return\b.*{pat}", line):
            returned = True
            continue
        for m in re.finditer(pat, line):
            call = go_call_at(line, m.start())
            if call and GO_LOG.search(call[0]):
                logged = True
            elif call and call[0].split(".")[-1] in compare_helpers:
                pass
            else:
                unknown = True
    for j, ops in found:
        go_elapsed_cmp(fs, j, 0, ops)
    if found:
        fs.accounted.add(i)
    elif unknown:
        fs.add(i, col, "cost", "elapsed-unknown")
    elif returned:
        fs.add(i, col, "relay", "elapsed-return")
    else:
        fs.add(i, col, "measure", "elapsed-logged")


def go_resolve(pkg: GoPackage, product: dict[str, list[str]], f: str, s: dict, funcs) -> None:
    """The value of a site whose bound is a name: a declaration of the package's tests (value and place), or a
    product constant (`derived`: the row adds a measured slack to it)."""
    expr = (s.get("expr") or "").strip()
    if not expr or s.get("value_ms") is not None:
        return
    if re.fullmatch(r"\w+", expr):
        for g, (lines, _) in sorted(pkg.files.items(), key=lambda kv: kv[0] != f):
            for j, line in enumerate(lines):
                m = re.match(rf"\s*(?:const\s+|var\s+)?{re.escape(expr)}\s*(?:time\.Duration\s*)?:?=\s*(.+?)\s*$", line)
                if m and (go_ms(m.group(1)) is not None):
                    s["value_ms"], s["decl"] = num(go_ms(m.group(1))), f"{g}:{j + 1}"
                    return
        for g, lines in product.items():
            for line in lines:
                if re.match(rf"\s*(?:const\s+)?{re.escape(expr)}\s*(?:time\.Duration\s*)?=", line):
                    s["derived"] = expr
                    return
        return
    m = re.match(r"([A-Za-z_]\w*\.[A-Z]\w*)\b", expr)
    if m and not re.match(r"time\.", m.group(1)):
        s["derived"] = m.group(1)


def go_sites(root: pathlib.Path, files: list[str], accounted: dict, as_real: dict[str, str] | None = None) -> list[dict]:
    test_only = go_test_only_packages(root, files)
    by_dir: dict[str, dict[str, tuple[list[str], list[str]]]] = collections.defaultdict(dict)
    product: dict[str, dict[str, list[str]]] = collections.defaultdict(dict)
    prod_dir: dict[str, dict[str, tuple[list[str], list[str]]]] = collections.defaultdict(dict)
    for f in files:
        if not f.endswith(".go") or "/testdata/" in f:
            continue
        d = str(pathlib.PurePosixPath(f).parent)
        text = as_real[f] if as_real and f in as_real else (root / f).read_text(errors="replace")
        if f.endswith("_test.go") or d in test_only:
            by_dir[d][f] = (blank(text, ts=False).splitlines(), text.splitlines())
        else:
            product[d][f] = blank(text, ts=False).splitlines()
            prod_dir[d][f] = (product[d][f], text.splitlines())
    pkgs = {d: GoPackage(d, fs, d in test_only) for d, fs in by_dir.items()}
    # Product packages: their sites are not reported, but a function whose duration parameter reaches one makes each
    # test call a site (rule « Bounds that travel », into product code).
    ppkgs = {d: GoPackage(d, fs, False) for d, fs in prod_dir.items()}
    pscans: dict[str, FileScan] = {}
    for d, pkg in ppkgs.items():
        for f, (lines, raw) in pkg.files.items():
            if not any(k in "\n".join(lines) for k in ("time.", "context.", "Deadline(")) and not pkg.funcs[f]:
                continue
            fs = FileScan(f, "go", lines, raw)
            go_scan_file(fs, pkg.funcs[f], set(), {})
            pscans[f] = fs
    scans: dict[str, FileScan] = {}
    # Elapsed-returning functions and comparing helpers, per package, before the scan that uses them.
    for d, pkg in sorted(pkgs.items()):
        pkg.elapsed_fns, pkg.compare = set(), {}
        for f, (lines, _) in pkg.files.items():
            for fn in pkg.funcs[f]:
                body = lines[fn.start:fn.end + 1]
                if any(re.match(r"\s*return\s+time\.Since\(", l) for l in body):
                    pkg.elapsed_fns.add(fn.name)
                for p, k in fn.dur.items():
                    for j in range(fn.start + 1, fn.end + 1):
                        ops = [o for o in cmp_ops(lines[j], rf"(?<![\w.]){re.escape(p)}\b")
                               if not re.fullmatch(r"\s*0\s*\)?\s*\{?\s*", o[1])]
                        if ops:
                            pkg.compare.setdefault(fn.name, {})[k] = (ops, f, j)
        for f, (lines, raw) in sorted(pkg.files.items()):
            fs = FileScan(f, "go", lines, raw)
            go_scan_file(fs, pkg.funcs[f], pkg.elapsed_fns, pkg.compare, real=bool(as_real) and f in as_real)
            for name, params in pkg.compare.items():
                for k, (ops, g, j) in params.items():
                    if g == f and j not in fs.accounted:
                        fs.add(j, 0, "relay", "compare")
            scans[f] = fs
    go_relays(pkgs, scans, ppkgs, pscans)
    sites = []
    for d, pkg in sorted(pkgs.items()):
        bubbles = go_bubbles(pkg)
        for f in sorted(pkg.files):
            fs = scans[f]
            go_tokens(fs)
            for s in fs.sites:
                fn = innermost(pkg.funcs[f], s["line"] - 1)
                s["func"] = fn.name if fn and not fn.literal else (innermost([g for g in pkg.funcs[f] if not g.literal],
                                                                              s["line"] - 1) or GoFunc("<file>", 0, 0, [], 0, 0)).name
                s["test"] = s["func"] if re.match(r"(?:Test|Fuzz)[A-Z_\d]|(?:Test|Fuzz)$", s["func"]) else None
                if s["class"] in REFUSED and any(a <= s["line"] - 1 <= b for a, b in bubbles[f]):
                    s["class"] = "fake"
                elif s["class"] in ("cost", "misuse") and s["func"].startswith("Benchmark"):
                    # rule 2: a benchmark is where the clock measures; its elapsed times and pacing are measurements
                    s["class"], s["kind"], s["was"] = "measure", "bench", s["kind"]
                go_resolve(pkg, product.get(d, {}), f, s, pkg.funcs[f])
            sites += sorted(fs.sites, key=lambda s: (s["line"], s["col"]))
            accounted[f] = sorted(k + 1 for k in fs.accounted)
    return sites


def go_relays(pkgs: dict[str, GoPackage], scans: dict[str, FileScan], ppkgs: dict[str, GoPackage] | None = None,
              pscans: dict[str, FileScan] | None = None) -> None:
    """A site whose bound is a duration parameter of its function becomes a relay, and each call of the function in
    scope a site of the same class and kind with the argument as bound; to a fixpoint (a helper passing its own
    parameter on is a relay too). Product package functions relay the same way (their own sites are not reported);
    a relay of the scope that no call reaches is unattributed. Comparing helpers (a duration parameter compared) make
    each call a cost."""
    ppkgs, pscans = ppkgs or {}, pscans or {}
    relays: dict[tuple[str, str], list[tuple[int, str, str]]] = collections.defaultdict(list)
    funcs_of = {f: pkg.funcs[f] for pkg in list(pkgs.values()) + list(ppkgs.values()) for f in pkg.files}
    all_scans = {**pscans, **scans}
    called: set = set()

    def register(d, f, s):
        fn = innermost(funcs_of[f], s["line"] - 1)
        if not fn or f in pscans and (fn.method or fn.literal):  # a product method is out of reach by name
            return False
        hit = [p for p in fn.dur if p in words(s["expr"])]
        if not hit or s["class"] == "relay" and s.get("via") is None and s["kind"] in ("compare",):
            return False
        new = False
        for p in hit:
            entry = (fn.dur[p], s["class"] if s["class"] != "relay" else s.get("relay_of", ("liveness", "deadline"))[0],
                     s["kind"])
            if s["class"] != "relay":
                s["relay_of"] = (s["class"], s["kind"])
                s["class"] = "relay"
            key = (d if not fn.literal else f, fn.name)
            s["relay_key"] = key
            if entry not in relays[key]:
                relays[key].append(entry)
                new = True
        return new
    for f, fs in all_scans.items():
        d = str(pathlib.PurePosixPath(f).parent)
        for s in list(fs.sites):
            if s["class"] not in ("fake",):
                register(d, f, s)
    imports = {}
    every = [(d, pkg) for d, pkg in sorted(pkgs.items())] + [(d, pkg) for d, pkg in sorted(ppkgs.items())]
    for d, pkg in every:
        for f, (_, raw) in pkg.files.items():
            imports[f] = {m.group(1) or m.group(2).rsplit("/", 1)[-1]: m.group(2)
                          for m in re.finditer(r"^\s*(?:import\s+)?(\w+\s+)?\"([^\"]+)\"\s*$", "\n".join(raw), re.M)}
            imports[f] = {k.strip(): v for k, v in imports[f].items()}
    dirs = set(pkgs) | set(ppkgs)
    alias_dirs = {f: {alias: od for alias, imp in imp_map.items() for od in dirs if imp == od or imp.endswith("/" + od)}
                  for f, imp_map in imports.items()}
    done: set[tuple[str, int, int, str]] = set()
    for _ in range(20):
        new = False
        names = {n for _, n in relays} | {n for pkg in pkgs.values() for n in pkg.compare}
        for d, pkg in every:
            for f, (lines, _) in sorted(pkg.files.items()):
                fs = all_scans.get(f)
                if fs is None:
                    continue
                for i, line in enumerate(lines):
                    start = 0
                    if GO_FUNC.match(line):  # a declaration: only a one-line body after its brace holds calls
                        body = re.search(r"(?<!interface)(?<!struct)\{\s+\S", line)
                        if not body:
                            continue
                        start = body.start()
                    for m in re.finditer(r"(?<![\w])((?:(\w+)\.)?(\w+))\(", line):
                        if m.start() < start:
                            continue
                        qual, name = m.group(2), m.group(3)
                        if name not in names:
                            continue
                        targets = []
                        if qual is None:
                            targets = [(d, name), (f, name)]
                        else:
                            if name[:1].isupper() and qual in alias_dirs[f]:
                                targets.append((alias_dirs[f][qual], name))
                            targets.append((d, name))  # a method of a test type of this package
                        for key in targets:
                            ents = relays.get(key)
                            cmp = pkgs[key[0]].compare.get(name) if key[0] in pkgs and f in scans else None
                            if not ents and not cmp:
                                continue
                            if ents:
                                called.add(key)
                            args = call_args(lines, i, m.end() - 1)
                            _, last = call_span(lines, i, m.end() - 1)
                            caller = innermost(funcs_of[f], i)
                            for k, cls, kind in ents or []:
                                arg = nth(args, k)
                                tag = (f, i, m.start(), f"{k}{kind}")
                                if not arg or tag in done:
                                    continue
                                done.add(tag)
                                s = fs.add(i, m.start(), cls, kind, arg, span=(i, last), via=name)
                                if caller and arg.strip() in caller.dur:
                                    new |= register(d, f, s)
                            if cmp and (f, i, m.start(), "cmp") not in done:
                                done.add((f, i, m.start(), "cmp"))
                                k_el = next((k for k in cmp if re.search(r"time\.Since\(|\.Sub\(", nth(args, k))), None)
                                ops = cmp[k_el if k_el is not None else min(cmp)][0]
                                real = getattr(fs, "real", True)
                                cls = elapsed_class(ops) if real else ("data", "virtual")
                                fs.add(i, m.start(), *cls, span=(i, last), via=name)
                            break
        if not new:
            break
    for fs in scans.values():  # a relay no call reaches (a function value, a caller beyond the census) is not free
        for s in fs.sites:
            if s["class"] == "relay" and s.get("relay_key") and s["kind"] != "compare" and s["relay_key"] not in called:
                s["class"], s["kind"] = "unattributed", "relay-uncalled"


def go_tokens(fs: FileScan) -> None:
    """Every time token of the file not on a site, a linked line or a resolved declaration: data in a file that never
    reads the real clock or on a `clock-data:` line, unattributed otherwise."""
    linked = {s["link"] - 1 for s in fs.sites if s.get("link")}
    names = set().union(*(words(s["expr"]) for s in fs.sites)) if fs.sites else set()
    for i, line in enumerate(fs.lines):
        toks = list(GO_TOKEN.finditer(line))
        if not toks or i in fs.accounted or i in linked:
            continue
        d = re.match(r"\s*(?:const\s+|var\s+)?(\w+)\s*(?:time\.Duration\s*)?:?=", line)
        if d and d.group(1) in names:
            fs.accounted.add(i)
            continue
        marked = re.search(r"clock-data:\s*\S", fs.raw[i]) if i < len(fs.raw) else None
        for m in toks:
            cls, kind = ("data", "marked") if marked else ("data", "virtual") if not fs.real else \
                ("unattributed", m.group(0))
            fs.add(i, m.start(), cls, kind, "")
    fs.accounted |= linked
    for s in fs.sites:
        if s["class"] not in ("data",) and s["line"] - 1 < len(fs.raw) and re.search(r"clock-data:", fs.raw[s["line"] - 1]):
            s["data_marker"] = True


# ── TypeScript (Vitest, Playwright) ──────────────────────────────────────────────────────────────────────────────────

TS_ELAPSED_NAME = re.compile(r"^\s*(?:ms|\w+Ms|elapsed\w*|took|duration\w*|secs|seconds|[\w.]+\.(?:ms|\w+Ms))\s*$")
TS_TIMEOUT_NUM = r"([0-9][0-9_]*(?:\.\d+)?|[A-Za-z_$][\w$.]*)"
TS_NOW = r"(?:Date|performance)\.now\(\)"
TS_TIMER = r"(?:(?<![\w.$])|\b(?:window|globalThis|self)\.)"  # a global timer, bare or through the global object
TS_TOKEN = re.compile(rf"{TS_TIMER}setTimeout\(|{TS_TIMER}setInterval\(|\bDate\.now\(|\bperformance\.now\(|"
                      r"\btimeout\s*:|[{,]\s*timeout\s*(?=[,}])|\.waitForTimeout\(|\bexpect\.poll\(|\.toPass\(|"
                      r"\bvi\.wait(?:For|Until)\(")
TS_POLL_MS = {"vitest": 1_000, "playwright": 5_000}  # vi.waitFor, vi.waitUntil, expect.poll: the runners' defaults
TS_COUNT_LOOP = re.compile(r"\bfor\s*\(\s*let\s+\w+\s*=\s*0\s*;\s*\w+\s*<\s*([\w.]+)")
TS_TIMEOUT_CALLBACK = re.compile(r"\breject\(|\bthrow\b|\babort\(|\bkill\(|signal\w*\(|\(\s*false\s*\)|timedOut|"
                                 r"\bresolve\(\s*(?:null|undefined|false|\"\w+\")\s*\)|\br\(\s*\"\s*\w*\s*\"\s*\)")
TS_FUNC = [re.compile(r"^\s*(?:export\s+)?(?:default\s+)?(?:async\s+)?function\s*\*?\s*([\w$]+)\s*(?:<[^>]*>)?\("),
           re.compile(r"^\s*(?:export\s+)?(?:const|let)\s+([\w$]+)\s*(?::[^=]+)?=\s*(?:async\s+)?(?:function\s*)?\("),
           re.compile(r"^\s+(?:async\s+)?(?!if\b|for\b|while\b|switch\b|catch\b|return\b)([\w$]+)\s*\(.*\)\s*(?::[^{]+)?\{\s*$")]
TS_LOG = re.compile(r"(?:console\.\w+|\.log|annotations\.push|process\.stdout\.write|\.info)$")


class TsFunc:
    def __init__(self, name, start, end, params, method):
        self.name, self.start, self.end, self.params, self.method = name, start, end, params, method


def ts_functions(lines: list[str]) -> list[TsFunc]:
    out = []
    for i, line in enumerate(lines):
        for k, rx in enumerate(TS_FUNC):
            m = rx.match(line)
            if not m:
                continue
            at = line.index("(", m.end(1))
            sig = call_args(lines, i, at)
            params = []
            for p in sig:
                p = p.strip()
                if p.startswith("{"):
                    for q in re.findall(r"([\w$]+)\s*(?:=\s*([\w.]+))?\s*(?=[,}])", p.split("}")[0] + "}"):
                        params.append((q[0], q[1], True))
                else:
                    pm = re.match(r"(?:\.\.\.)?([\w$]+)\??\s*(?::[^=]+)?(?:=\s*(.+))?$", p)
                    if pm:
                        params.append((pm.group(1), (pm.group(2) or "").strip(), False))
            end = block_end(lines, i, ts=True)
            out.append(TsFunc(m.group(1), i, max(end, i), params, k == 2))
            break
    return out


def ts_fake_ranges(lines: list[str]) -> list[tuple[int, int]]:
    """Lines under Vitest fake timers: from vi.useFakeTimers to vi.useRealTimers or the end of its block; in a
    beforeEach or beforeAll, the whole enclosing describe (or file)."""
    out = []
    for i, line in enumerate(lines):
        if "useFakeTimers(" not in line:
            continue
        hook = None
        for j in range(i - 1, max(-1, i - 6), -1):
            if re.search(r"\b(?:beforeEach|beforeAll)\(", lines[j]):
                hook = j
                break
        if hook is not None:
            d = indent(lines[hook], ts=True)
            end = len(lines) - 1
            for j in range(hook + 1, len(lines)):
                if lines[j].strip() and indent(lines[j], ts=True) < d:
                    end = j
                    break
            out.append((hook, end))
            continue
        end = block_end(lines, i, ts=True)
        for j in range(i + 1, end + 1):
            if "useRealTimers(" in lines[j]:
                end = j
                break
        out.append((i, end))
    return out


TS_TEST_OPEN = re.compile(r"\b(?:it|test)(?:\.(?:only|skip|fixme|fail|concurrent))?\(\s*[\"'`]")


def ts_enclosing(lines: list[str], i: int) -> str:
    for j in range(i, -1, -1):
        m = re.search(r"\b(?:it|test|describe)(?:\.\w+)?\(\s*[\"'`]", lines[j])
        if m:
            return f"{m.group(0).split('(')[0]}@{j + 1}"
        m = re.match(r"\s*(?:export\s+)?(?:async\s+)?function\s+(\w+)|\s*(?:export\s+)?const\s+(\w+)\s*=", lines[j])
        if m and indent(lines[j], ts=True) == 0:
            return m.group(1) or m.group(2)
    return "<file>"


def ts_test_of(fs: FileScan, i: int) -> str | None:
    """The title of the test (`test(…)`, `it(…)`) whose body holds line i, or None (a helper, a hook, a config)."""
    def call_end(j: int) -> int:
        # The call ends where its bracket closes for good: `}) => {` closes the parameters and opens the body.
        end = block_end(fs.lines, j, ts=True)
        while end < len(fs.lines) - 1 and fs.lines[end].rstrip().endswith(("{", "(", "[")):
            end = block_end(fs.lines, end, ts=True)
        return end

    for j in range(i, -1, -1):
        if re.search(r"\b(?:it|test)(?:\.(?:only|skip|fixme|fail|slow|concurrent|todo))?\(\s*[\"'`]", fs.lines[j]) \
                and call_end(j) >= i:
            m = re.search(r"\b(?:it|test)(?:\.\w+)?\(\s*([\"'`])(.*?)\1", fs.raw[j] if j < len(fs.raw) else "")
            return m.group(2) if m else None
    return None


def ts_loop(lines: list[str], i: int) -> tuple[int, int] | None:
    """(first, last) line of the loop holding line i: a `for`, `while` or `do` block, or a one-line loop."""
    if re.search(r"\b(?:for|while)\s*\(", lines[i]):
        return i, block_end(lines, i, ts=True)
    depth = indent(lines[i], ts=True)
    for j in range(i - 1, -1, -1):
        s = lines[j].strip()
        if not s or indent(lines[j], ts=True) >= depth:
            continue
        depth = indent(lines[j], ts=True)
        if re.match(r"(?:for|while)\s*\(|do\s*\{", s):
            return j, block_end(lines, j, ts=True)
        if re.search(r"=>\s*\{$|\bfunction\b", s):
            return None
    return None


def ts_loop_deadline(lines: list[str], loop: tuple[int, int]) -> int | None:
    """The line of a failing clock comparison of the loop: an `if` on the clock that throws, or a header on the clock
    (a `while` or a do-while's tail) followed by a failure."""
    a, b = loop
    for j in range(a, b + 1):
        s = lines[j]
        if re.search(r"\bif\s*\(", s) and re.search(rf"{TS_NOW}|deadline|\bend\b", s):
            body = lines[j:block_end(lines, j, ts=True) + 1] if s.rstrip().endswith("{") else [s]
            if fails_ts(body):
                return j
    for j in (a, b):
        if re.search(rf"\bwhile\s*\(.*(?:{TS_NOW}|deadline|\bend\b)", lines[j]):
            if fails_after(lines, a, b, ts=True):
                return j
    return None


def ts_deadline_site_line(lines: list[str], dl: int) -> int:
    for name in re.findall(r"\b([\w$]+)\b", lines[dl]):
        for j in range(dl, max(-1, dl - 40), -1):
            if re.search(rf"\b(?:const|let)\s+{re.escape(name)}\s*=\s*{TS_NOW}\s*\+", lines[j]):
                return j
    return dl


class TsFile(FileScan):
    pass


def ts_step(fs: FileScan, i: int, col: int, expr: str, misuse_kind: str = "sleep", callback: str = "") -> None:
    """A timer step: a flush (zero), a poll interval of a loop with a failing clock comparison (linked), a step of a
    count-bounded poll, a timeout racing a promise (its callback rejects, aborts or kills), or a misuse."""
    lines, line = fs.lines, fs.lines[i]
    if ts_ms(expr) == 0:
        fs.add(i, col, "interval", "flush", expr)
        return
    loop = ts_loop(lines, i)
    if loop:
        dl = ts_loop_deadline(lines, loop)
        if dl is not None:
            s = fs.add(i, col, "interval", "poll-interval", expr)
            s["link"] = ts_deadline_site_line(lines, dl) + 1
            return
        cm = TS_COUNT_LOOP.search(lines[loop[0]])
        if cm:
            step = ts_ms(expr)
            count = cm.group(1)
            value = float(count) * step if ts_ms(count) is not None and step is not None else None
            fs.add(i, col, "liveness", "count-poll", f"{count} * ({expr})", value=value)
            return
    if callback and not re.fullmatch(r"[\w$]+", callback):
        if TS_TIMEOUT_CALLBACK.search(callback + " " + " ".join(lines[i + 1:i + 3])) or "Promise.race(" in line:
            fs.add(i, col, "liveness", "race-timeout", expr)
            return
        if not (re.search(r"=>\s*\w+\(\s*\)", callback) and "new Promise" in " ".join(lines[max(0, i - 2):i + 1])):
            fs.add(i, col, "misuse", "delayed-action", expr)
            return
    fs.add(i, col, "misuse", misuse_kind, expr)


def ts_cmp(text: str) -> list[str]:
    return re.findall(r"(?<![=!<>])(<=|>=|<(?![=<])|>(?![=>]))(?!=)", text)


def ts_elapsed_class(ops: list[str], up_word=None) -> tuple[str, str]:
    up = any(o in (">", ">=") for o in ops)
    lo = any(o in ("<", "<=") for o in ops)
    return ("cost", "band-elapsed") if up and lo else ("cost", "upper-elapsed" if up else "lower-elapsed")


def ts_compare_line(fs: FileScan, j: int, col: int, subject: str) -> bool:
    """A comparison of an elapsed subject on line j: an expect matcher, an expect of a boolean comparison, or an `if`
    (a deadline when it throws inside a poll loop)."""
    lines, line = fs.lines, fs.lines[j]
    m = re.search(rf"\bexpect(?:\.soft)?\(\s*{subject}\s*(?:,[^)]*)?\)\s*\.(?:not\.)?(toBeLessThan|toBeLessThanOrEqual|"
                  r"toBeGreaterThan|toBeGreaterThanOrEqual)\(", line)
    if m:
        up = m.group(1).startswith("toBeLess")
        expr = nth(call_args(lines, j, m.end() - 1), 0)
        fs.add(j, col, "cost", "upper-elapsed" if up else "lower-elapsed", expr)
        return True
    m = re.search(rf"\bexpect\(\s*{subject}\s*(<=|>=|<|>)\s*([\w$.]+)\s*\)\s*\.(toBe\((?:true|false)\)|toBeTruthy|toBeFalsy)", line)
    if m:
        neg = "false" in m.group(3) or "Falsy" in m.group(3)
        up = m.group(1).startswith("<") != neg
        fs.add(j, col, "cost", "upper-elapsed" if up else "lower-elapsed", m.group(2))
        return True
    m = re.search(rf"{subject}\s*(<=|>=|<|>)\s*([\w$.]+)", line) or re.search(rf"([\w$.]+)\s*(<=|>=|<|>)\s*{subject}", line)
    if m and re.search(r"\bif\s*\(|\?|&&|\|\|", line):
        op, other = (m.group(1), m.group(2)) if re.match(subject, m.group(0)) else (
            {"<": ">", ">": "<", "<=": ">=", ">=": "<="}[m.group(2)], m.group(1))
        cls = ts_elapsed_class([op])
        loop = ts_loop(lines, j)
        body = lines[j:block_end(lines, j, ts=True) + 1] if line.rstrip().endswith("{") else [line]
        if loop and fails_ts(body) and any(re.search(r"setTimeout\(|sleep\(|delay\(", l) for l in lines[loop[0]:loop[1] + 1]):
            cls = ("liveness", "deadline")
        fs.add(j, col, *cls, other)
        return True
    return False


def ts_elapsed(fs: FileScan, i: int, col: int, src: str, fn) -> None:
    lines, line = fs.lines, fs.lines[i]
    if ts_compare_line(fs, i, col, re.escape(src) + r"(?:\s*-\s*[\w$.]+)?"):
        return
    a = re.match(r"\s*(?:const|let|var)?\s*([\w$]+)\s*=\s*(?:await\s+)?" + re.escape(src), line)
    if a:
        name = a.group(1)
        end = fn.end if fn else min(len(lines) - 1, i + 40)
        pat = rf"(?<![\w$.]){re.escape(name)}\b"
        found = unknown = logged = False
        for j in range(i + 1, end + 1):
            if not re.search(pat, lines[j]):
                continue
            if ts_compare_line(fs, j, 0, pat):
                found = True
                continue
            if re.search(rf"\b(?:{TS_LOG.pattern[3:-2]})\s*\(.*{pat}", lines[j]) or re.search(r"console\.\w+\(", lines[j]):
                logged = True
            else:
                unknown = True
        if found:
            fs.accounted.add(i)
        elif unknown or not logged:
            fs.add(i, col, *(("cost", "elapsed-unknown") if unknown else ("measure", "elapsed-logged")))
        else:
            fs.add(i, col, "measure", "elapsed-logged")
        return
    if re.search(r"console\.\w+\(", line):
        fs.add(i, col, "measure", "elapsed-logged")
    else:
        fs.add(i, col, "cost", "elapsed-unknown")


def ts_deadline(fs: FileScan, i: int, col: int, fn) -> None:
    lines, line = fs.lines, fs.lines[i]
    m = re.search(rf"(?:const|let)\s+([\w$]+)\s*=\s*{TS_NOW}\s*\+\s*([\w$.]+)", line)
    if not m:
        fs.add(i, col, "liveness", "deadline", (re.search(rf"{TS_NOW}\s*\+\s*([\w$.]+)", line) or [None, ""])[1])
        return
    name, expr = m.group(1), m.group(2)
    end = fn.end if fn else min(len(lines) - 1, i + 40)
    failing = window = False
    for j in range(i + 1, end + 1):
        if not re.search(rf"(?<![\w$.]){re.escape(name)}\b", lines[j]):
            continue
        fs.accounted.add(j)
        if re.search(r"\bif\s*\(", lines[j]):
            body = lines[j:block_end(lines, j, ts=True) + 1] if lines[j].rstrip().endswith("{") else [lines[j]]
            failing |= fails_ts(body)
        elif re.search(r"\bwhile\s*\(", lines[j]):
            loop = ts_loop(lines, j) or (j, j)
            if fails_after(lines, loop[0], max(loop[1], j), ts=True):
                failing = True
            else:
                window = True
        else:
            failing = True
    fs.add(i, col, *(("misuse", "timed-window") if window and not failing else ("liveness", "deadline")), expr)


def ts_scan_file(fs: FileScan, funcs: list[TsFunc], primitives: dict[str, str]) -> None:
    lines = fs.lines
    for i, line in enumerate(lines):
        fn = innermost(funcs, i)
        for m in re.finditer(rf"\b(timeout|testTimeout|hookTimeout|actionTimeout|navigationTimeout)\s*:\s*{TS_TIMEOUT_NUM}",
                             line):
            fs.add(i, m.start(), "liveness", f"option-{m.group(1)}", m.group(2))
        for m in re.finditer(r"[{,]\s*(timeout)\s*(?=[,}])", line):
            fs.add(i, m.start(1), "liveness", "option-timeout", "timeout")
        for m in re.finditer(r"\b(?:test|it|describe)\.setTimeout\(|\bthis\.timeout\(", line):
            fs.add(i, m.start(), "liveness", "set-timeout", nth(call_args(lines, i, m.end() - 1), 0))
        m = re.match(rf"\s*\}}\s*,\s*{TS_TIMEOUT_NUM}\s*\)\s*;?\s*$", line)
        if m:
            opener = next((lines[j] for j in range(i - 1, -1, -1) if lines[j].strip() and
                           indent(lines[j], ts=True) <= indent(line, ts=True)), "")
            if TS_TEST_OPEN.search(opener) or re.search(r"\b(?:describe|it|test)(?:\.\w+)?\(", opener):
                fs.add(i, m.start(1), "liveness", "test-timeout-arg", m.group(1))
            elif re.search(r"\b(?:before|after)(?:Each|All)\(", opener):
                fs.add(i, m.start(1), "liveness", "hook-timeout-arg", m.group(1))
        for m in re.finditer(r"\.waitForTimeout\(", line):
            fs.add(i, m.start(), "misuse", "wait-for-timeout", nth(call_args(lines, i, m.end() - 1), 0))
        for m in re.finditer(rf"{TS_TIMER}setTimeout\(", line):
            args = call_args(lines, i, m.end() - 1)
            ts_step(fs, i, m.start(), nth(args, -1) if len(args) > 1 else "", callback=nth(args, 0))
        for local, kind in primitives.items():
            for m in re.finditer(rf"(?<![\w.$]){re.escape(local)}\(", line):
                if re.match(r"\s*import\b", line):
                    continue
                args = call_args(lines, i, m.end() - 1)
                if kind == "setTimeout":
                    ts_step(fs, i, m.start(), nth(args, 0))
                else:
                    fs.add(i, m.start(), "misuse", "interval-timer", nth(args, 0))
        for m in re.finditer(rf"{TS_TIMER}setInterval\(", line):
            args = call_args(lines, i, m.end() - 1)
            expr = nth(args, -1) if len(args) > 1 else ""
            dl = None
            if fn:
                for j in range(fn.start, fn.end + 1):
                    if re.search(r"\breject\(|\bthrow\b", lines[j]) and re.search(r"setTimeout\(|deadline|now\(\)", " ".join(lines[max(0, j - 2):j + 1])):
                        dl = j
                        break
            if dl is not None:
                s = fs.add(i, m.start(), "interval", "poll-interval", expr)
                s["link"] = dl + 1
            else:
                fs.add(i, m.start(), "misuse", "interval-timer", expr)
        for m in re.finditer(rf"{TS_NOW}\s*\+", line):
            ts_deadline(fs, i, m.start(), fn)
        for m in re.finditer(rf"{TS_NOW}\s*-\s*[\w$.]+", line):
            ts_elapsed(fs, i, m.start(), m.group(0).split("-")[0].strip(), fn)
        for m in re.finditer(r"\bexpect\.poll\(|\bvi\.wait(?:For|Until)\(", line):
            text, last = call_span(lines, i, m.end() - 1)
            tail = " ".join(lines[last:last + 1])
            second = nth(call_args(lines, i, m.end() - 1), 1)
            if re.search(r"\btimeout\s*:", text + tail):
                fs.accounted |= set(range(i, last + 1))
            elif m.group(0).startswith("vi.") and second and not second.startswith("{"):
                fs.add(i, m.start(), "liveness", "wait-timeout-arg", second, span=(i, last))
            else:
                fs.add(i, m.start(), "liveness", "poll-default", "", value=TS_POLL_MS[fs.lang], span=(i, last))
        for m in re.finditer(r"\.toPass\(", line):
            arg = nth(call_args(lines, i, m.end() - 1), 0)
            if "timeout" in arg:
                continue
            fs.add(i, m.start(), "liveness", "pass-option" if arg else "pass-default", arg)
        m = re.search(r"\bexpect(?:\.soft)?\((.*?)\)\s*\.(?:not\.)?(toBeLessThan|toBeLessThanOrEqual|toBeGreaterThan|"
                      r"toBeGreaterThanOrEqual)\(", line)
        if m and TS_ELAPSED_NAME.match(m.group(1).split(",")[0]) and not any(s["line"] == i + 1 for s in fs.sites):
            up = m.group(2).startswith("toBeLess")
            fs.add(i, m.start(), "cost", "upper-elapsed" if up else "lower-elapsed",
                   nth(call_args(lines, i, line.index(m.group(2)) + len(m.group(2))), 0))


def ts_tokens(fs: FileScan) -> None:
    linked = {s["link"] - 1 for s in fs.sites if s.get("link")}
    text = "\n".join(fs.lines)
    for i, line in enumerate(fs.lines):
        if i in fs.accounted or i in linked:
            continue
        for m in TS_TOKEN.finditer(line):
            st = re.match(rf"\s*(?:const|let)\s+([\w$]+)\s*=\s*(?:await\s+[\w$.]+\(\s*\(\)\s*=>\s*)?{TS_NOW}", line)
            if st and any(re.search(rf"-\s*{re.escape(st.group(1))}\b", fs.lines[s["line"] - 1]) for s in fs.sites):
                fs.accounted.add(i)
                continue
            marked = i < len(fs.raw) and re.search(r"clock-data:\s*\S", fs.raw[i])
            fs.add(i, m.start(), *(("data", "marked") if marked else ("unattributed", m.group(0).strip(" {,(:"))))
    fs.accounted |= linked
    del text


def ts_imports(raw: str) -> list[tuple[str, str, str]]:
    """(local name, imported name, specifier) of each named import."""
    out = []
    for m in re.finditer(r"import\s+(?:type\s+)?\{([^}]*)\}\s*from\s*[\"']([^\"']+)[\"']", raw, re.S):
        for part in m.group(1).split(","):
            p = part.strip().split()
            if not p or p[0] == "type" and len(p) == 1:
                continue
            p = [x for x in p if x != "type"]
            out.append((p[-1], p[0], m.group(2)))
    return out


def ts_config_sites(fs: FileScan, playwright: bool) -> None:
    """The runners' implicit defaults, each a synthetic liveness site where its config key is absent: Vitest's test
    timeout (5 s) and hook timeout (10 s), Playwright's test timeout (30 s) and expect timeout (5 s)."""
    lines = fs.lines
    if playwright:
        for i, line in enumerate(lines):
            if not re.search(r"\bdefineConfig\(\s*\{", line):
                continue
            end, d = block_end(lines, i, ts=True), indent(line, ts=True) + 1
            top = [lines[j] for j in range(i + 1, end) if indent(lines[j], ts=True) == d]
            has_test = any(re.match(r"\s*timeout\s*:", l) for l in top)
            ex = next((j for j in range(i + 1, end) if indent(lines[j], ts=True) == d and re.match(r"\s*expect\s*:", lines[j])), None)
            has_expect = ex is not None and any(re.search(r"\btimeout\s*:", lines[k]) for k in range(ex, block_end(lines, ex, ts=True) + 1))
            if not has_test:
                fs.add(i, 0, "liveness", "default-test-timeout", "", value=30_000, synthetic=True)
            if not has_expect:
                fs.add(i, 1, "liveness", "default-expect-timeout", "", value=5_000, synthetic=True)
    else:
        for i, line in enumerate(lines):
            if not re.match(r"\s*test\s*:\s*\{", line):
                continue
            block = " ".join(lines[i:block_end(lines, i, ts=True) + 1])
            if not re.search(r"\btestTimeout\s*:", block):
                fs.add(i, 0, "liveness", "default-test-timeout", "", value=5_000, synthetic=True)
            if not re.search(r"\bhookTimeout\s*:", block):
                fs.add(i, 1, "liveness", "default-hook-timeout", "", value=10_000, synthetic=True)


def ts_outer(fs: FileScan, defaults: dict) -> None:
    """Each site's enclosing test timeout (Chromium's CHECK_LE): the test's own, its describe's, the file's, the
    config's, or the runner's default; a wait at or above it never fires as written (`nesting`)."""
    lines, pw = fs.lines, fs.lang == "playwright"
    if not is_ts_test(fs.path) or (pw and not fs.path.endswith(".spec.ts")):
        return
    file_level = None
    for line in lines:
        m = re.search(r"vi\.setConfig\(\s*\{[^}]*testTimeout\s*:\s*([\d_]+)", line) or \
            re.search(r"test\.describe\.configure\(\s*\{[^}]*timeout\s*:\s*([\d_]+)", line)
        if m and indent(line, ts=True) == 0:
            file_level = ts_ms(m.group(1))
    base = defaults["playwright" if pw else "vitest"]
    for pat, top in defaults.get("match", []):
        if pw and fnmatch.fnmatch(posixpath.basename(fs.path), pat):
            base = top
    for s in fs.sites:
        if s["kind"] in ("set-timeout", "test-timeout-arg") or s["kind"].startswith("default-") or s.get("synthetic"):
            continue
        if s["kind"] == "option-testTimeout":
            continue
        i = s["line"] - 1
        outer, inside = None, False
        for j in range(i, -1, -1):
            if TS_TEST_OPEN.search(lines[j]) and indent(lines[j], ts=True) <= indent(lines[i], ts=True):
                end = block_end(lines, j, ts=True)
                if end < i:
                    continue
                inside = True
                head = next((k for k in range(j, end + 1) if "=>" in lines[k] or "function" in lines[k]), j)
                if j <= i <= head and s["kind"] == "option-timeout":
                    inside = False  # the test's own options: it is the outer bound
                    break
                for k in range(j, head + 1):
                    m = re.search(r"\btimeout\s*:\s*([\d_]+)", lines[k])
                    if m:
                        outer = ts_ms(m.group(1))
                for k in range(j, end + 1):
                    m = re.search(r"\btest\.setTimeout\(\s*([\d_]+)", lines[k])
                    if m:
                        outer = ts_ms(m.group(1))
                    m = re.match(r"\s*\}\s*,\s*([\d_]+)\s*\)", lines[end])
                    if m:
                        outer = ts_ms(m.group(1))
                if outer is None:
                    for k in range(j, -1, -1):
                        m = re.search(r"test\.describe\.configure\(\s*\{[^}]*timeout\s*:\s*([\d_]+)", lines[k])
                        if m and indent(lines[k], ts=True) < indent(lines[j], ts=True):
                            outer = ts_ms(m.group(1))
                            break
                break
        if not inside:
            continue
        outer = outer or file_level or base
        if any(re.search(r"\btest\.slow\(\)", lines[k]) for k in range(max(0, i - 30), i)):
            outer *= 3
        s["outer_ms"] = num(outer)
        s["nesting"] = s["value_ms"] is not None and s["value_ms"] >= outer


def ts_sites(root: pathlib.Path, files: list[str], accounted: dict) -> list[dict]:
    tests, only, shared = ts_scope(root, files)
    scope = sorted(set(tests) | set(only))
    resolve = ts_resolver(root, files)
    scans: dict[str, FileScan] = {}
    funcs: dict[str, list[TsFunc]] = {}
    raws: dict[str, str] = {}
    for f in scope + shared:
        raw = (root / f).read_text(errors="replace")
        raws[f] = raw
        lang = "playwright" if f.startswith("frontend/e2e/") or re.fullmatch(r"frontend/playwright[\w.]*\.config\.ts", f) \
            else "vitest"
        fs = FileScan(f, lang, blank(raw, ts=True).splitlines(), raw.splitlines())
        funcs[f] = ts_functions(fs.lines)
        prims = {}
        for local, name, spec in ts_imports(raw):
            if spec in ("node:timers/promises", "timers/promises") and name in ("setTimeout", "setInterval"):
                prims[local] = name
        ts_scan_file(fs, funcs[f], prims)
        if is_ts_config(f):
            ts_config_sites(fs, lang == "playwright")
        for i, line in enumerate(fs.raw):  # a timers module under a namespace: its calls are beyond the census
            if re.match(r"\s*import\s+\*\s+as\s+[\w$]+\s+from\s+[\"'](?:node:)?timers(?:/promises)?[\"']", line):
                fs.add(i, 0, "unattributed", "timers-namespace", "")
        scans[f] = fs
    # Relays: a site whose bound is a parameter of its function; each call (same file, an importer, or a method of
    # a scope module) becomes a site of the same class and kind.
    relays: dict[tuple[str, str], list[tuple[int, str, str, str]]] = collections.defaultdict(list)
    methods: dict[str, list[tuple[int, str, str, str]]] = collections.defaultdict(list)

    product = set(shared)

    def register(f, s):
        fn = innermost(funcs[f], s["line"] - 1)
        if not fn or f in product and fn.method:  # a product method is out of reach by name
            return False
        new = False
        for k, (p, default, destructured) in enumerate(fn.params):
            if p not in words(s["expr"]) or destructured:
                continue
            of = s.get("relay_of") or (s["class"], s["kind"])
            if s["class"] != "relay":
                s["relay_of"], s["class"] = of, "relay"
            entry = (k, of[0], of[1], default)
            key = ("method", fn.name) if fn.method else (f, fn.name)
            s["relay_key"] = key
            target = methods[fn.name] if fn.method else relays[(f, fn.name)]
            if entry not in target:
                target.append(entry)
                new = True
                if default and ts_ms(default) is not None:
                    scans[f].add(fn.start, 0, of[0], of[1], default)
                    called.add(key)
        return new
    called: set = set()
    for f, fs in scans.items():
        for s in list(fs.sites):
            if s["class"] != "fake":
                register(f, s)
    done = set()
    for _ in range(20):
        new = False
        for f, fs in scans.items():
            imports = {local: (resolve(f, spec), name) for local, name, spec in ts_imports(raws[f])}
            for i, line in enumerate(fs.lines):
                if re.match(r"\s*import\b", line):
                    continue
                for m in re.finditer(r"(?<![\w$])(\.)?([\w$]+)\(", line):
                    name = m.group(2)
                    if m.group(1):
                        key = ("method", name)
                        ents = methods.get(name)
                    elif name in imports and imports[name][0]:
                        key = (imports[name][0], imports[name][1])
                        ents = relays.get(key)
                    else:
                        key = (f, name)
                        ents = relays.get(key)
                    fn = innermost(funcs[f], i)
                    if not ents or (fn and fn.start == i and fn.name == name):
                        continue
                    called.add(key)
                    args = call_args(fs.lines, i, m.end() - 1)
                    _, last = call_span(fs.lines, i, m.end() - 1)
                    for k, cls, kind, _default in ents:
                        arg = nth(args, k)
                        tag = (f, i, m.start(), k, kind)
                        if not arg or tag in done:
                            continue
                        done.add(tag)
                        s = fs.add(i, m.start(), cls, kind, arg, span=(i, last), via=name)
                        if fn and arg.strip() in {p for p, _, _ in fn.params}:
                            new |= register(f, s)
        if not new:
            break
    for f in scope:  # a relay no call reaches (a function value, a caller beyond the census) is not free
        for s in scans[f].sites:
            if s["class"] == "relay" and s.get("relay_key") and s["relay_key"] not in called:
                s["class"], s["kind"] = "unattributed", "relay-uncalled"
    defaults = {"vitest": 5_000, "playwright": 30_000, "match": [], "expect": TS_POLL_MS["playwright"]}
    for f, fs in scans.items():
        if is_ts_config(f):
            for s in fs.sites:
                if s["kind"] == "option-testTimeout" and s["value_ms"]:
                    defaults["vitest"] = s["value_ms"]
            if fs.lang == "playwright":
                top, match = None, None
                for i, line in enumerate(fs.lines):
                    m = re.match(r"\s*timeout\s*:\s*([\d_]+)", line)
                    if m and indent(line, ts=True) == 1 and any(re.search(r"defineConfig\(", fs.lines[k]) for k in range(i)):
                        top = ts_ms(m.group(1))
                    m = re.match(r"\s*testMatch\s*:\s*[\"']([^\"']+)[\"']", fs.raw[i] if i < len(fs.raw) else "")
                    if m and indent(line, ts=True) == 1:
                        match = m.group(1)
                m = re.search(r"\bexpect\s*:\s*\{[^}]*?\btimeout\s*:\s*([\d_]+)", "\n".join(fs.lines))
                if m and f.endswith("/playwright.config.ts"):
                    defaults["expect"] = ts_ms(m.group(1))
                if match:
                    defaults["match"].append((match, top or 30_000))
                elif f.endswith("/playwright.config.ts") and top:
                    defaults["playwright"] = top
    sites = []
    for f in scope:
        fs = scans[f]
        fake = ts_fake_ranges(fs.lines)
        ts_tokens(fs)
        ts_outer(fs, defaults)
        for s in fs.sites:
            s["func"] = ts_enclosing(fs.lines, s["line"] - 1)
            s["test"] = ts_test_of(fs, s["line"] - 1)
            if s["kind"] == "poll-default" and fs.lang == "playwright":
                s["value_ms"] = num(defaults["expect"])
            if s["class"] in REFUSED and any(a <= s["line"] - 1 <= b for a, b in fake) and s["kind"] not in (
                    "option-timeout",) and not s["kind"].startswith(("option-", "set-", "test-timeout", "default-")):
                s["class"] = "fake"
            ts_resolve(fs, s, raws, resolve)
        sites += sorted(fs.sites, key=lambda s: (s["line"], s["col"]))
        accounted[f] = sorted(k + 1 for k in fs.accounted)
    return sites


def ts_resolve(fs: FileScan, s: dict, raws: dict, resolve) -> None:
    expr = (s.get("expr") or "").strip()
    if not expr or s.get("value_ms") is not None or not re.fullmatch(r"[\w$]+", expr):
        return
    for j, line in enumerate(fs.lines):
        m = re.match(rf"\s*(?:export\s+)?const\s+{re.escape(expr)}\s*(?::[^=]+)?=\s*([\d_.]+)\s*;?\s*$", line)
        if m:
            s["value_ms"], s["decl"] = num(ts_ms(m.group(1))), f"{fs.path}:{j + 1}"
            return
    for local, name, spec in ts_imports(raws[fs.path]):
        if local == expr and (target := resolve(fs.path, spec)) and target in raws:
            for j, line in enumerate(raws[target].splitlines()):
                m = re.match(rf"\s*export\s+const\s+{re.escape(name)}\s*(?::[^=]+)?=\s*([\d_.]+)\s*;?", line)
                if m:
                    s["value_ms"], s["decl"] = num(ts_ms(m.group(1))), f"{target}:{j + 1}"
                    return


# ── Python (the tooling's tests, block TB2a) ─────────────────────────────────────────────────────────────────────────
# The Python scanner reads the syntax tree (`ast`): every call, keyword, loop, function span and string is exact, so no
# blanking and no indentation heuristic. Sites are found by one walk over the whole tree (a class body, a decorator, a
# default expression, a `match` case and a lambda are visited like a function body); the statement structure serves
# only as context (the enclosing loop of a sleep, the later uses of a stored value). The census starts from the
# real-clock primitives of the `time` module, followed through `import … as`, `from time import` and a clock function
# stored under a name (an alias): a call through an alias is the primitive's call. The `clock-data:` marker is read
# from the line's comment (`tokenize`), never from a string.

PY_NOW = ("time.monotonic", "time.time", "time.perf_counter")
PY_HANG_S = HANG_MS // 1000  # the same hang stub as Go's, in seconds
PY_LOG_NAMES = {"print"}
PY_LOG_ATTRS = {"debug", "info", "warning", "error", "exception", "log", "emit", "write"}
PY_ASSERT_OP = {"assertLess": ">=", "assertLessEqual": ">", "assertGreater": "<=", "assertGreaterEqual": "<",
                "assertEqual": "!=", "assertNotEqual": "=="}  # each assert method, read on its failing side
PY_CMP_OP = {ast.Lt: "<", ast.LtE: "<=", ast.Gt: ">", ast.GtE: ">=", ast.Eq: "==", ast.NotEq: "!="}
PY_FAILING = {"<": ">=", "<=": ">", ">": "<=", ">=": "<", "==": "!=", "!=": "=="}  # the failing side of an assertion
PY_FLIP = CMP_FLIP | {"in": "in"}  # a membership or identity test reads the same from either side
PY_WAIT_POS = {"wait": 0, "join": 0, "communicate": 1, "get": 1}  # positional index of a wait's duration
PY_FROM = {"signal": ("alarm",), "select": ("select",), "threading": ("Timer",)}  # from-imports of bound-taking calls
PY_FAIL_CALLS = ("self.fail", "sys.exit", "pytest.fail")


def py_ms(expr: str) -> float | None:
    """Milliseconds of a literal Python duration in seconds (`0.1`, `2 * 60`), or None for a name; a sum or product
    only, never a power (`10**400` is no duration, and `9**9**9` would never finish)."""
    s = (expr or "").strip().replace("_", "")
    if not s or not re.fullmatch(r"[\d.\s*+/()-]+", s) or not re.search(r"\d", s) or "**" in s:
        return None
    try:
        return float(eval(s, {"__builtins__": {}})) * 1000  # noqa: S307 - digits and arithmetic only, checked above
    except (SyntaxError, ZeroDivisionError, TypeError, OverflowError, ValueError):  # a 5000-digit literal: no duration
        return None


def py_comments(text: str) -> dict[int, str]:
    """The comment of each line (1-based), from the token stream; nothing when the text does not tokenize."""
    out: dict[int, str] = {}
    try:
        for t in tokenize.generate_tokens(io.StringIO(text).readline):
            if t.type == tokenize.COMMENT:
                out[t.start[0]] = t.string
    except (tokenize.TokenError, SyntaxError):
        return {}
    return out


class PyScan:
    """One Python tooling test: its tree, its clock aliases, its functions, and the sites found."""

    def __init__(self, fs: FileScan, tree: ast.Module, comments: dict[int, str]):
        self.fs, self.tree, self.comments = fs, tree, comments
        self.parent: dict[int, ast.AST] = {}
        self.nodes = list(ast.walk(tree))  # the whole tree, breadth-first, walked once
        for node in self.nodes:
            for child in ast.iter_child_nodes(node):
                self.parent[id(child)] = node
        self.shared_names = {name for n in self.nodes if isinstance(n, (ast.Global, ast.Nonlocal)) for name in n.names}
        self.funcs = [n for n in self.nodes if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef))]
        self.alias: dict[str, str] = {}  # a name → "time", "time.<function>" or "<module>.<bound-taking call>"
        self.mod_alias: dict[str, str] = {}  # `import signal as sig`: sig → signal
        self.alias_defs: list[tuple[ast.AST, str]] = []  # (node, name) of each clock alias definition
        self.done: set[int] = set()  # ids of clock nodes a site consumed
        # (function line, name) → each `name = now() + x` of the scope, in order: (line, class, x)
        self.deadlines: dict[tuple[int, str], list[tuple[int, str, str]]] = collections.defaultdict(list)
        self.collect_aliases()

    # ── structure ────────────────────────────────────────────────────────────
    def collect_aliases(self) -> None:
        for node in self.nodes:
            if isinstance(node, ast.Import):
                for a in node.names:
                    if a.name == "time":
                        self.alias[a.asname or "time"] = "time"
                        if a.asname:
                            self.alias_defs.append((node, a.asname))
                    elif a.name in PY_FROM and a.asname:
                        self.mod_alias[a.asname] = a.name
            elif isinstance(node, ast.ImportFrom) and node.module == "time":
                for a in node.names:
                    self.alias[a.asname or a.name] = f"time.{a.name}"
                    self.alias_defs.append((node, a.asname or a.name))
            elif isinstance(node, ast.ImportFrom) and node.module in PY_FROM:
                for a in node.names:
                    if a.name in PY_FROM[node.module]:
                        self.alias[a.asname or a.name] = f"{node.module}.{a.name}"
            elif isinstance(node, ast.Assign):  # `nap = time.sleep`, `a, b = time.sleep, time.time`, `nap = rest = time.sleep`
                targets = [e for t in node.targets for e in (t.elts if isinstance(t, ast.Tuple) else [t])]
                values = node.value.elts if isinstance(node.value, ast.Tuple) and len(targets) == len(node.value.elts) else [node.value] * len(targets)
                for t, v in zip(targets, values):
                    if isinstance(t, ast.Name) and isinstance(v, ast.Attribute) and self.clock(v) in PY_NOW + ("time.sleep",):
                        self.alias[t.id] = self.clock(v)
                        self.alias_defs.append((v, t.id))

    def clock(self, node: ast.AST) -> str | None:
        """The clock primitive a node denotes (`time.sleep`, `time.monotonic`, …), through the aliases, or None."""
        if isinstance(node, ast.Attribute) and isinstance(node.value, ast.Name) and self.alias.get(node.value.id) == "time":
            return f"time.{node.attr}"
        if isinstance(node, ast.Name) and self.alias.get(node.id, "").startswith("time."):
            return self.alias[node.id]
        return None

    def dotted(self, func: ast.AST) -> str:
        """The dotted name a call's function denotes (`signal.alarm` for `alarm` after `from signal import alarm`, or
        for `sig.alarm` after `import signal as sig`)."""
        if isinstance(func, ast.Name) and func.id in self.alias and not self.alias[func.id].startswith("time"):
            return self.alias[func.id]
        if isinstance(func, ast.Attribute) and isinstance(func.value, ast.Name) and func.value.id in self.mod_alias:
            return f"{self.mod_alias[func.value.id]}.{func.attr}"
        return ast.unparse(func)

    def is_now(self, node: ast.AST) -> bool:
        return isinstance(node, ast.Call) and self.clock(node.func) in PY_NOW and not node.args and not node.keywords

    def now_in(self, node: ast.AST) -> bool:
        return any(self.is_now(n) for n in ast.walk(node))

    def func_of(self, node: ast.AST):
        """The innermost function holding the node, by position (None at module or class level); the module and a
        `match` case have no position of their own: the nearest positioned ancestor stands for them."""
        while not hasattr(node, "lineno"):
            if id(node) not in self.parent:
                return None
            node = self.parent[id(node)]
        return self.func_at(node.lineno)

    def func_at(self, line: int):
        best = None
        for f in self.funcs:
            if f.lineno <= line <= (f.end_lineno or f.lineno) and (best is None or f.lineno >= best.lineno):
                best = f
        return best

    def scope_of(self, node: ast.AST) -> ast.AST:
        return self.func_of(node) or self.tree

    def statements(self, scope: ast.AST) -> list[ast.stmt]:
        """Every statement inside a scope (a function or the module), nested blocks and nested defs included."""
        return [n for n in ast.walk(scope) if isinstance(n, ast.stmt) and n is not scope]

    @staticmethod
    def header(stmt: ast.stmt) -> ast.AST | None:
        """The part of a statement that is its own text: the test of a loop or `if`, the iterable of a `for`, the
        items of a `with` (`async` forms alike), the subject of a `match`, the decorators and defaults of a `def`, the
        decorators and bases of a `class`, the whole of a simple statement; nothing for a `try` (its body is
        statements of its own)."""
        if isinstance(stmt, (ast.While, ast.If)):
            return stmt.test
        if isinstance(stmt, (ast.For, ast.AsyncFor)):
            return stmt.iter
        if isinstance(stmt, ast.Match):
            return stmt.subject
        if isinstance(stmt, (ast.With, ast.AsyncWith)):
            return ast.Tuple(elts=[i.context_expr for i in stmt.items], ctx=ast.Load())
        if isinstance(stmt, (ast.FunctionDef, ast.AsyncFunctionDef)):
            defaults = [d for d in stmt.args.defaults + stmt.args.kw_defaults if d is not None]
            return ast.Tuple(elts=stmt.decorator_list + defaults, ctx=ast.Load())
        if isinstance(stmt, ast.ClassDef):
            return ast.Tuple(elts=stmt.decorator_list + stmt.bases, ctx=ast.Load())
        if isinstance(stmt, (ast.Try, ast.TryStar)):
            return None
        return stmt

    def stmt_of(self, node: ast.AST) -> ast.stmt:
        while not isinstance(node, ast.stmt):
            node = self.parent[id(node)]
        return node

    def ancestors(self, node: ast.AST):
        while id(node) in self.parent:
            node = self.parent[id(node)]
            yield node

    def enclosing_loop(self, node: ast.AST):
        """The nearest loop whose body holds the node (a loop's `else:` runs once, after it: not inside)."""
        prev = node
        for a in self.ancestors(node):
            if isinstance(a, (ast.For, ast.While)) and prev not in a.orelse:
                return a
            if isinstance(a, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef, ast.Lambda)):
                return None
            prev = a
        return None

    def shared(self, name: str) -> bool:
        """The name is declared `global` or `nonlocal` somewhere: its loads and stores are the whole file's."""
        return name in self.shared_names

    @staticmethod
    def same(n: ast.AST, start: ast.AST) -> bool:
        """The node names the same variable as `start`: a plain name by its id, an attribute by its last component
        whatever the receiver (`self.t0`, `cls.t0`, `r.t0` are one stamp)."""
        if isinstance(start, ast.Attribute):
            return isinstance(n, ast.Attribute) and n.attr == start.attr
        return isinstance(n, ast.Name) and n.id == start.id

    @staticmethod
    def binds(n: ast.AST) -> set[str]:
        """The plain names a node binds with a string instead of a `Store` context (the `ast` grammar's other
        binders): a parameter, an import, `except … as`, a `def` or `class`, a `match` capture or `**rest`. Such a
        binding is a store of unknown value: it ends a stamp's purity and a deadline's reach (a star import binds
        nothing visible: a name it alone could bind has no binding, and is impure for that)."""
        if isinstance(n, ast.arg):
            return {n.arg}
        if isinstance(n, ast.alias):
            return {n.asname or n.name.split(".")[0]}
        if isinstance(n, (ast.ExceptHandler, ast.MatchAs, ast.MatchStar, ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            return {n.name} - {None}
        if isinstance(n, ast.MatchMapping):
            return {n.rest} - {None}
        return set()  # a type parameter (`def f[T]`) binds in its def's own annotation scope: never the enclosing name

    def binders(self, scope: ast.AST, name: str) -> list[ast.AST]:
        """Every node of `scope` (nested functions included) that binds `name` by a `Store` or `Del` context or by
        one of the other binders."""
        return [n for n in ast.walk(scope) if (isinstance(n, ast.Name) and n.id == name and isinstance(n.ctx, (ast.Store, ast.Del)))
                or name in self.binds(n)]

    def own_binders(self, scope: ast.AST, name: str) -> list[ast.AST]:
        """The binders of `name` that belong to `scope` itself: not those of a nested function (its parameters and
        locals are its own), nor of a class body inside the function; a `def` or `class` binds its name in the scope
        around it."""
        own = []
        for n in self.binders(scope, name):
            home = self.scope_of(self.parent.get(id(n), n)) if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)) \
                else self.scope_of(n)
            if home is scope and not any(isinstance(a, ast.ClassDef) and self.func_of(a) is scope and a is not n for a in self.ancestors(n)):
                own.append(n)
        return own

    @staticmethod
    def names_in(node: ast.AST) -> set[str]:
        """Names and dotted attribute paths (`took`, `self.seen`) anywhere inside the node."""
        return {n.id for n in ast.walk(node) if isinstance(n, ast.Name)} | \
            {ast.unparse(n) for n in ast.walk(node) if isinstance(n, ast.Attribute)}

    @staticmethod
    def fails(stmts: list[ast.AST]) -> bool:
        """An unconditional failure among the statements themselves (not inside a nested block): raise, self.fail(),
        sys.exit(), pytest.fail(), assert False; a branch of a conditional expression is read the same way."""
        for s in stmts:
            if isinstance(s, ast.Raise):
                return True
            if isinstance(s, ast.Assert) and isinstance(s.test, ast.Constant) and s.test.value is False:
                return True
            call = s.value if isinstance(s, ast.Expr) else s
            if isinstance(call, ast.Call) and ast.unparse(call.func) in PY_FAIL_CALLS:
                return True
        return False

    def fails_after(self, loop: ast.stmt) -> bool:
        """The loop's `else:` fails, or a statement right after the loop (same block, at most three) does."""
        if loop.orelse and self.fails(loop.orelse):
            return True
        block = self.block_of(loop)
        after = block.index(loop) + 1
        return self.fails(block[after:after + 3])

    def block_of(self, stmt: ast.stmt) -> list[ast.stmt]:
        """The statement list that holds the statement: its parent's body, `else:` or `finally:`."""
        parent = self.parent[id(stmt)]
        return next(seq for seq in (getattr(parent, f, None) for f in ("body", "orelse", "finalbody"))
                    if isinstance(seq, list) and stmt in seq)

    def leaves_early(self, loop: ast.For) -> bool:
        """A `return` anywhere in the loop's body outside a nested `def` (it leaves the function, nested loops
        included), or a `break` of this loop itself (not of a loop nested in it, `async for` included)."""
        if any(isinstance(n, ast.Return) and self.func_of(n) is self.func_of(loop) for b in loop.body for n in ast.walk(b)):
            return True
        todo = list(loop.body)
        while todo:
            n = todo.pop()
            if isinstance(n, ast.Break):
                return True
            if isinstance(n, ast.AsyncFor):
                continue
            if isinstance(n, (ast.For, ast.While, ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                continue
            todo.extend(ast.iter_child_nodes(n))
        return False

    # ── sites ────────────────────────────────────────────────────────────────
    def head_end(self, stmt: ast.stmt) -> int:
        """The last line of a statement's own text: the header of a compound statement (a `def` up to its first
        body line, a loop or `if` up to its test, a `with` up to its items), the whole of a simple one."""
        if isinstance(stmt, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            return stmt.body[0].lineno - 1
        if isinstance(stmt, (ast.With, ast.AsyncWith)):
            return max(i.context_expr.end_lineno for i in stmt.items)
        head = self.header(stmt)
        return stmt.lineno if head is None else head.end_lineno

    def add(self, node: ast.AST, cls: str, kind: str, expr: str = "", **extra) -> dict:
        stmt = self.stmt_of(node)
        return self.fs.add(node.lineno - 1, node.col_offset, cls, kind, expr,
                           span=(node.lineno - 1, max(node.lineno, self.head_end(stmt)) - 1), **extra)

    def account(self, stmt: ast.stmt) -> None:
        """A site-less statement of a known form (a stamp, a deadline read back later, a stored elapsed judged at its
        comparison): every line of its own text is accounted for."""
        self.fs.accounted.update(range(stmt.lineno - 1, max(stmt.lineno, self.head_end(stmt))))

    def mark(self, node: ast.AST) -> None:
        for n in ast.walk(node):
            self.done.add(id(n))

    def scan(self) -> None:
        for fn in self.funcs + [n for n in ast.walk(self.tree) if isinstance(n, ast.Lambda)]:  # every def and lambda
            self.scan_defaults(fn)
        nodes = list(ast.walk(self.tree))  # one walk: a class body, a decorator, a default, a match case, a lambda
        for n in nodes:
            if isinstance(n, ast.Assign) and isinstance(n.value, ast.BinOp) and isinstance(n.value.op, ast.Add) \
                    and (self.is_now(n.value.left) or self.is_now(n.value.right)) and len(n.targets) == 1:
                self.deadline(n)
        for n in nodes:
            if isinstance(n, ast.BinOp) and isinstance(n.op, ast.Sub):
                self.scan_elapsed(n)
        for n in nodes:
            if isinstance(n, ast.Call) and id(n) not in self.done:
                self.scan_call(n)
        self.scan_tokens()

    def deadline(self, stmt: ast.Assign) -> None:
        """`name = now() + x`: liveness when a later loop on the name also waits on a state, an `if` on it fails,
        or the target is an attribute (an injected bound); a stamp when every later use of the name is inside an
        elapsed (`deadline - now()`, judged there); a misuse timed window otherwise (any other mention is no proof)."""
        now = stmt.value.left if self.is_now(stmt.value.left) else stmt.value.right
        other = stmt.value.right if now is stmt.value.left else stmt.value.left
        x = ast.unparse(other)
        target = stmt.targets[0]
        failing = isinstance(target, ast.Attribute)
        name = target.id if isinstance(target, ast.Name) else None
        scope = self.scope_of(stmt)
        key = scope.lineno if scope is not self.tree else 0
        self.mark(now)
        if name:
            wide = self.tree if self.shared(name) else scope
            if any(isinstance(n, ast.AugAssign) and self.same(n.target, target) for n in ast.walk(wide)):
                x = f"{x} += …"  # the deadline moves later: no value
            # the name's life: up to its next assignment in the same block (a second window reuses the name)
            block = self.block_of(stmt)
            until = min([s.lineno for s in block if s.lineno > stmt.lineno and isinstance(s, ast.Assign)
                         and any(isinstance(t, ast.Name) and t.id == name for t in s.targets)] + [sys.maxsize])
            loads = [n for n in ast.walk(wide) if isinstance(n, ast.Name) and n.id == name and isinstance(n.ctx, ast.Load)]
            if loads and all(self.in_elapsed(u) for u in loads):  # every load, wherever it stands, is an elapsed
                self.account(stmt)
                self.deadlines[(key, name)].append((stmt.lineno, "stamp", x))
                return
            for later in self.statements(scope):
                own_loop = isinstance(later, (ast.While, ast.For)) and stmt in self.statements(later)  # extended inside
                if not (stmt.lineno < later.lineno < until or own_loop) or not isinstance(later, (ast.While, ast.If, ast.For)):
                    continue
                test = self.header(later)
                if name not in self.names_in(test):
                    continue
                self.account(later)
                for cmp in ast.walk(test):  # the clock reads compared with the deadline belong to it, no other
                    if isinstance(cmp, ast.Compare) and name in self.names_in(cmp):
                        for n in ast.walk(cmp):
                            if self.is_now(n):
                                self.mark(n)
                if isinstance(later, ast.If):
                    failing |= self.fails(later.body)
                else:
                    failing |= self.has_state(test, name) or self.fails_after(later)
        cls, kind = ("liveness", "deadline") if failing else ("misuse", "timed-window")
        self.add(stmt.value, cls, kind, x)
        if name:
            self.deadlines[(key, name)].append((stmt.lineno, cls, x))

    def has_state(self, test: ast.AST, name: str) -> bool:
        """A loop test waits on a state besides the clock: an operand of its `and`/`or` (under a `not` too) that
        holds neither a clock read nor the deadline's name (`pending()`, `running`, `not done()`); a comparison
        around the clock or with the deadline (`end - now() > 0`, `int(now()) < int(end)`, `t < end`) is the clock
        test itself, and a constant (`and True`) is no state."""
        if isinstance(test, ast.BoolOp):
            return any(self.has_state(v, name) for v in test.values)
        if isinstance(test, ast.UnaryOp) and isinstance(test.op, ast.Not):
            return self.has_state(test.operand, name)
        if isinstance(test, ast.Constant):
            return False
        return not self.now_in(test) and name not in self.names_in(test)

    def deadline_of(self, name: str, at: ast.AST) -> tuple[int, str, str] | None:
        """The deadline `name = now() + x` seen from `at`: the latest one set above `at` in its own function, else in
        the enclosing ones, else in the module (a name reused for a second window names the second from there on);
        a function that binds the name otherwise (a parameter, an import, any other store) hides the outer ones, and
        a deadline rebound since (`end = tool.rounds()`, `for end in …`), inside the loop it bounds, or anywhere in
        the file for a `global`/`nonlocal` name (another function may set it at any time), is no longer that deadline."""
        scopes = [a for a in self.ancestors(at) if isinstance(a, (ast.FunctionDef, ast.AsyncFunctionDef))] + [self.tree]
        for scope in scopes:
            key = scope.lineno if scope is not self.tree else 0
            above = [d for d in self.deadlines.get((key, name), []) if d[0] <= at.lineno]
            if above:
                last = max(above, key=lambda d: d[0])  # the walk is breadth-first: the latest by line, not by visit
                set_at = {d[0] for d in self.deadlines[(key, name)]}

                def other_value(n: ast.AST) -> bool:  # a binding that is neither a deadline of the name nor `+=`
                    return self.stmt_of(n).lineno not in set_at and not isinstance(self.stmt_of(n), ast.AugAssign)

                if self.shared(name) and any(other_value(n) for n in self.binders(self.tree, name)):
                    return None  # a `global`/`nonlocal` name bound elsewhere in the file: another value, at any time
                if any(last[0] < n.lineno <= at.lineno and self.stmt_of(n).lineno not in set_at
                       and not isinstance(self.stmt_of(n), ast.AugAssign) for n in self.own_binders(scope, name)) \
                        or any(at.lineno < n.lineno <= (at.body[-1] if isinstance(at, (ast.While, ast.For)) else at).end_lineno
                               and other_value(n) for n in self.own_binders(scope, name)):
                    return None  # rebound by this scope between the deadline and the use, or inside the loop's body
                    # (not its `else:`, which runs once, after it): another value
                return last
            if self.binders(scope, name):
                return None  # bound here by something else: not an outer deadline
        return None

    def in_elapsed(self, use: ast.AST, *, tests: bool = False) -> bool:
        """The name is read inside `name - now()` or `now() - name` (or a sum with a literal beside the clock), with
        nothing but `+`/`-` arithmetic between the name and the subtraction (handed to a call, a conditional or a
        walrus first, the name leaves the proof: `now() - tool.wait_until(end)`); the test of a loop or `if` counts
        only when `tests` is set (for a deadline it is a wait, judged by the deadline rules; for a start stamp it is
        an elapsed like any other)."""
        stmt = self.stmt_of(use)
        head = self.header(stmt)
        if not tests and isinstance(stmt, (ast.While, ast.If, ast.For)) and head is not None \
                and any(n is use for n in ast.walk(head)):
            return False
        for a in self.ancestors(use):
            if isinstance(a, ast.BinOp) and isinstance(a.op, ast.Sub) and (self.is_now(a.left) or self.is_now(a.right)):
                return True
            if not (isinstance(a, ast.BinOp) and isinstance(a.op, (ast.Add, ast.Sub))):
                return False
        return False

    def wait_arg(self, node: ast.Call) -> ast.AST | None:
        """The positional duration of a wait (`p.wait(5)`, `t.join(0.5)`, `q.get(True, t)`, `p.communicate(None, t)`),
        or None: `sep.join(parts)`, `os.path.join("/tmp", name)` and `t.join(limit)` are no waits (a join needs a
        numeric literal), `d.get(key, default)` is a dictionary default (a get needs a boolean first), a communicate
        needs a constant input."""
        f = node.func
        if not isinstance(f, ast.Attribute) or f.attr not in PY_WAIT_POS or self.clock(f) \
                or any(kw.arg == "timeout" for kw in node.keywords):
            return None
        k = PY_WAIT_POS[f.attr]
        if len(node.args) <= k:
            return None
        arg, first = node.args[k], node.args[0]
        shaped = (py_ms(ast.unparse(arg)) is not None if f.attr == "join"
                  else isinstance(first, ast.Constant) and isinstance(first.value, bool) if f.attr == "get"
                  else isinstance(first, ast.Constant) if f.attr == "communicate" else True)
        return arg if shaped else None

    def scan_call(self, node: ast.Call) -> None:
        callee = self.clock(node.func)
        if callee == "time.sleep":
            self.mark(node.func)
            self.sleep(node)
            return
        if callee in PY_NOW:
            return  # a clock read on no site: a token (scan_tokens)
        for kw in node.keywords:
            if kw.arg == "timeout":
                self.add(kw, "liveness", "timeout-arg", ast.unparse(kw.value))
        dotted = self.dotted(node.func)
        if dotted == "signal.alarm" and node.args:
            arg = ast.unparse(node.args[0])
            self.add(node, *(("data", "deadline-clear") if py_ms(arg) == 0 else ("liveness", "alarm")), arg)
        elif dotted == "select.select":
            if len(node.args) >= 4:
                self.add(node, "liveness", "select-timeout", ast.unparse(node.args[3]))
            else:
                self.add(node, "misuse", "select-forever", "")
        elif dotted in ("threading.Timer", "Timer"):
            if node.args:
                self.add(node, "liveness", "timer", ast.unparse(node.args[0]))
            for kw in node.keywords:
                if kw.arg == "interval":
                    self.add(kw, "liveness", "timer", ast.unparse(kw.value))
        elif (arg := self.wait_arg(node)) is not None:
            self.add(arg, "liveness", "wait-arg", ast.unparse(arg))

    def sleep(self, node: ast.Call) -> None:
        expr = ast.unparse(node.args[0]) if node.args else ""
        secs = py_ms(expr)
        if secs is not None and secs >= PY_HANG_S * 1000:
            self.add(node, "stub", "hang-stub", expr)
            return
        loop = self.enclosing_loop(node)
        if loop is not None:
            test = self.header(loop)
            for name in sorted(self.names_in(test)):
                d = self.deadline_of(name, loop)
                if d is not None and d[1] == "liveness":
                    self.add(node, "interval", "poll-interval", expr, link=d[0])
                    return
            if isinstance(loop, ast.For) and isinstance(loop.iter, ast.Call) and ast.unparse(loop.iter.func) == "range" \
                    and self.leaves_early(loop):  # bounded by its count, as in Go
                rargs = [ast.unparse(a) for a in loop.iter.args]
                count = str(len(range(*map(int, rargs)))) if rargs and all(a.isdigit() for a in rargs) else ", ".join(rargs)
                value = int(count) * secs if count.isdigit() and secs is not None else None
                self.add(node, "liveness", "count-poll", f"range({count}) * ({expr})", value=value)
                return
        self.add(node, "misuse", "sleep", expr)

    def scan_elapsed(self, node: ast.BinOp) -> None:
        """`now() - start`, `deadline - now()`, `now() - (start + x)`: compared here (an assert method, an operator,
        chained included) is a cost; stored in a plain local name, each load of the name in its function (nested
        functions included) is a comparison operand (a cost, judged at the first comparison), a log argument or
        another use: only logs is a measure, only comparisons with zero of a plain `now() - start` whose start is a
        pure stamp is an order, anything else (another use, an append, an attribute or module target, a `global` or
        `nonlocal` name) is a cost. Only the clock read is consumed: a bound nested in the other operand keeps its
        own site."""
        left_now, right_now = self.is_now(node.left), self.is_now(node.right)
        if not (left_now or right_now) or (left_now and right_now):
            return
        now, other = (node.left, node.right) if left_now else (node.right, node.left)
        if id(now) in self.done:
            return  # the clock test of a deadline's own loop (`while end - now() > 0`), judged by the deadline
        if py_ms(ast.unparse(other)) is not None:
            return  # `time.time() - 300`, `- 2 * 86400`: a timestamp (a data use, marked or unattributed), not an elapsed
        self.mark(now)
        scope = self.scope_of(node)
        # the elapsed's own shape: `now() - start` (plain), `deadline - now()` (a remainder: x - elapsed), or
        # `now() - (start + x)` (elapsed - x); `x` from the deadline's definition or the arithmetic
        x = None
        pure = {ast.unparse(n): self.stamp(n, node) for n in ast.walk(other)
                if isinstance(n, (ast.Name, ast.Attribute)) and self.deadline_of(ast.unparse(n), node) is None}
        if isinstance(other, (ast.Name, ast.Attribute)):
            d = self.deadline_of(ast.unparse(other), node)
            if d is not None:
                x = d[2]
        elif isinstance(other, ast.BinOp) and isinstance(other.op, ast.Add):
            # `start + 1 + 2`, `end + 1`: the sum of its literals and of the deadlines' own x, around one stamp at most
            terms, parts, rest, starts = [other], [], [], 0
            while terms:
                e = terms.pop()
                if isinstance(e, ast.BinOp) and isinstance(e.op, ast.Add):
                    terms += [e.right, e.left]
                elif py_ms(ast.unparse(e)) is not None:
                    parts.append(ast.unparse(e))
                elif isinstance(e, (ast.Name, ast.Attribute)) and (d := self.deadline_of(ast.unparse(e), node)) is not None:
                    parts.append(d[2])
                    starts += 1  # the deadline is the stamp: no other name may stand beside it
                else:
                    rest.append(e)
            whole = parts and starts + len(rest) <= 1 and all(isinstance(e, (ast.Name, ast.Attribute)) for e in rest)
            x = " + ".join(parts) if whole else ast.unparse(other)
        else:
            x = ast.unparse(other)
        plain = left_now and isinstance(other, (ast.Name, ast.Attribute)) and x is None
        order_ok = plain and isinstance(other, ast.Name) and pure.get(other.id, False)  # an order needs a plain name holding a pure stamp

        def bound(ops: list[tuple[str, str]]) -> list[tuple[str, str]]:
            if plain:
                return ops
            if right_now:  # x - elapsed <op> b  ⇔  elapsed <flip op> x - b
                return [(PY_FLIP[op], f"({x}) - ({b})") for op, b in ops]
            return [(op, f"({x}) + ({b})") for op, b in ops]  # elapsed - x <op> b  ⇔  elapsed <op> x + b

        stmt = self.stmt_of(node)
        ops = self.compare_ops(stmt, node, None)
        if ops:
            ops = bound(ops)
            cls, kind = elapsed_class(ops)
            if (cls == "order" and not order_ok) or kind == "elapsed-use":
                self.add(node, "cost", "elapsed-use", "")  # a sign check of no pure stamp (`limit = t0 + 5`), a membership test
            else:
                self.add(node, cls, kind, ", ".join(b for _, b in ops))
            return
        local = isinstance(stmt, ast.Assign) and stmt.value is node and len(stmt.targets) == 1 \
            and isinstance(stmt.targets[0], ast.Name) and scope is not self.tree \
            and not any(isinstance(a, ast.ClassDef) and self.func_of(a) is scope for a in self.ancestors(stmt))  # a class body in a function is no local
        if not local or self.shared(stmt.targets[0].id):
            self.add(node, "cost", "elapsed-use", "")  # a return, a call, an append, an attribute, a class or module name
            return
        name = stmt.targets[0].id
        compare_at: ast.stmt | None = None
        logged = used = restored = False
        for n in ast.walk(scope):  # every load of the name in the function, nested functions included
            if not isinstance(n, ast.Name) or n.id != name or n is stmt.targets[0]:
                continue
            s = self.stmt_of(n)
            if isinstance(n.ctx, ast.Store):
                if not (isinstance(s, ast.Assign) and (isinstance(s.value, ast.Constant) or ast.unparse(s.value) in ("[]", "{}"))):
                    used = True  # a second value under the name: the loads may read either
                    restored = True  # … so no comparison is this elapsed's: a cost at each store
                continue  # `took = 0`: an initialization
            head = self.header(s)
            found = self.compare_ops(head, n, None) if head is not None else []
            if found:
                ops += found
                if compare_at is None or (s.lineno, s.col_offset) < (compare_at.lineno, compare_at.col_offset):
                    compare_at = s  # the first comparison by position (the walk is breadth-first)
            elif self.is_log(s, {name}):
                logged = True
            else:
                used = True
        if ops and not restored:
            ops = bound(ops)
            cls, kind = elapsed_class(ops)
            if (cls == "order" and (used or not order_ok)) or kind == "elapsed-use":
                self.add(node, "cost", "elapsed-use", "")  # a sign check beside another use or of no pure stamp, a membership test
            else:
                self.add(compare_at, cls, kind, ", ".join(b for _, b in ops))
                self.account(stmt)  # the stored elapsed, judged at its comparison
        elif logged and not used:
            self.add(node, "measure", "elapsed-logged", "")
        else:
            self.add(node, "cost", "elapsed-use", "")

    def stamp(self, start: ast.AST, at: ast.AST) -> bool:
        """`start = now()`, read by the elapsed at `at`. A plain name is looked for in the enclosing functions,
        innermost first (a nested callback reads its test's stamp); an attribute in the whole file. The stamp is
        accounted and its clock read consumed only when every load of the name in that scope is inside an elapsed;
        otherwise its token stays (unattributed). True for a pure stamp: every binding of the name (a store, a `del`,
        a parameter, an import, `except … as`, a `def`, a `class`, a `match` capture, a star import) is `name = now()`,
        every load an elapsed. The first scope that binds the name itself (a nested function's own bindings are not
        its parent's) is the one judged: a parameter named like a stamp of an outer scope or another test is that
        parameter, of unknown value; a name no scope binds (set by a tool) is impure."""
        scopes = [a for a in self.ancestors(at) if isinstance(a, (ast.FunctionDef, ast.AsyncFunctionDef))] + [self.tree] \
            if isinstance(start, ast.Name) and not self.shared(start.id) else [self.tree]
        for scope in scopes:
            hits = [s for s in self.statements(scope) if isinstance(s, ast.Assign) and len(s.targets) == 1
                    and self.same(s.targets[0], start) and self.is_now(s.value)]
            stores = (self.binders if scope is self.tree and self.shared(start.id) else self.own_binders)(scope, start.id) \
                if isinstance(start, ast.Name) else \
                [n for n in ast.walk(scope) if self.same(n, start) and isinstance(n.ctx, (ast.Store, ast.Del))]  # a shared name: the file's
            if not stores:
                continue
            loads = [n for n in ast.walk(scope) if self.same(n, start) and isinstance(n.ctx, ast.Load)]
            consumed = bool(hits) and all(self.in_elapsed(n, tests=True) for n in loads)
            if consumed:
                for s in hits:
                    self.account(s)
                    self.mark(s.value)
            return consumed and all(any(n is h.targets[0] for h in hits) for n in stores)  # every store is `= now()`
        return False

    def is_log(self, stmt: ast.stmt, names: set[str]) -> bool:
        """The statement is one log call (print, a logger method, a write) whose arguments carry the value
        directly or in an f-string, and nothing else: not the receiver, not a method of `self`, `cls`, `super()` or a
        call, nor one handed `self` or `cls` (`T.log(self, took)`: a test helper of that name is no log), not a call,
        a walrus, a `yield` or an `await` at any depth around or beside the value (`fmt(took)`, `self.check(took).label`,
        a format spec, `print(d := took)`)."""
        if not isinstance(stmt, ast.Expr) or not isinstance(stmt.value, ast.Call):
            return False
        f = stmt.value.func
        if not ((isinstance(f, ast.Name) and f.id in PY_LOG_NAMES) or (isinstance(f, ast.Attribute) and f.attr in PY_LOG_ATTRS)):
            return False
        if isinstance(f, ast.Attribute) and isinstance(f.value, ast.Name) and f.value.id in ("self", "cls"):
            return False
        args = [*stmt.value.args, *(k.value for k in stmt.value.keywords)]
        handed = [e for a in args for e in (a.elts if isinstance(a, (ast.List, ast.Tuple)) else [a.value] if isinstance(a, ast.Starred) else [a])]
        handed = [e for a in handed for e in (a.elts if isinstance(a, (ast.List, ast.Tuple)) else [a])]
        if names & self.names_in(f) or any(isinstance(z, ast.Call) for z in ast.walk(f)) \
                or any(isinstance(a, ast.Name) and a.id in ("self", "cls") for a in handed):
            return False
        for a in args:
            if names & self.names_in(a) and any(isinstance(z, (ast.Call, ast.NamedExpr, ast.Yield, ast.YieldFrom, ast.Await)) for z in ast.walk(a)):
                return False
        return True

    def compare_ops(self, where: ast.AST, subject: ast.AST, _: None) -> list[tuple[str, str]]:
        """Every comparison of the subject (an elapsed expression, or a load of the name holding one) inside `where`, read on
        its failing side (assertLess → `>=`; assertTrue(d < 5) → `>=`; assertFalse and `if … : fail` as written,
        `assert` and `… if d < 5 else fail` inverted), as (operator, bound)."""
        ops: list[tuple[str, str]] = []

        def is_subject(n: ast.AST) -> bool:
            return n is subject

        def failing_side(n: ast.AST) -> bool:
            """Whether the comparison states the passing condition (to invert) or the failing one (as written); each
            `not` around it, up to its statement or assert method, reverses the reading (`assert not d > 8`)."""
            nots = 0
            for a in self.ancestors(n):
                if isinstance(a, ast.UnaryOp) and isinstance(a.op, ast.Not):
                    nots += 1
                elif isinstance(a, ast.stmt) or (isinstance(a, ast.Call) and isinstance(a.func, ast.Attribute) and a.func.attr.startswith("assert")):
                    break
            return stated(n) != (nots % 2 == 1)

        def stated(n: ast.AST) -> bool:
            for a in self.ancestors(n):
                if isinstance(a, ast.Call) and isinstance(a.func, ast.Attribute) and a.func.attr.startswith("assert"):
                    return a.func.attr != "assertFalse"
                if isinstance(a, ast.Assert):
                    return True
                if isinstance(a, (ast.If, ast.IfExp)):
                    # `if d < 5: ... else: self.fail()` states the passing side; `if d > 5: self.fail()` the failing one
                    body, orelse = (a.body, a.orelse) if isinstance(a, ast.If) else ([a.body], [a.orelse])
                    return self.fails(orelse) and not self.fails(body)
                if isinstance(a, ast.stmt):
                    return False
            return False

        for n in ast.walk(where):
            if isinstance(n, ast.Call) and isinstance(n.func, ast.Attribute) and n.func.attr in PY_ASSERT_OP and len(n.args) >= 2:
                op = PY_ASSERT_OP[n.func.attr]
                if is_subject(n.args[0]):
                    ops.append((op, ast.unparse(n.args[1])))
                elif is_subject(n.args[1]):
                    ops.append((PY_FLIP[op], ast.unparse(n.args[0])))
            elif isinstance(n, ast.Compare):
                operands = [n.left, *n.comparators]
                invert = failing_side(n)
                for i, op_node in enumerate(n.ops):
                    op = PY_CMP_OP.get(type(op_node), "in")  # `in`, `not in`, `is`, `is not`: a use beside the bound
                    a, b = operands[i], operands[i + 1]
                    if op == "in":
                        if is_subject(a) or is_subject(b):
                            ops.append(("in", ast.unparse(b if is_subject(a) else a)))
                        continue
                    if is_subject(a):
                        ops.append((PY_FAILING[op] if invert else op, ast.unparse(b)))
                    elif is_subject(b):
                        op = PY_FLIP[op]
                        ops.append((PY_FAILING[op] if invert else op, ast.unparse(a)))
        return ops

    def scan_defaults(self, fn) -> None:
        """A `timeout=` default of a def or a method: data when the parameter is unused or every use is a site of its
        own (a `timeout=` keyword, the positional slot of a wait the scanner reports); a refused liveness site
        otherwise (the bound acts where no site shows it: `kw["timeout"] = timeout`, `t.join(timeout)`, a recorded
        value)."""
        args = fn.args
        positional = args.posonlyargs + args.args
        pairs = list(zip(positional[len(positional) - len(args.defaults):], args.defaults)) + \
            [(a, d) for a, d in zip(args.kwonlyargs, args.kw_defaults) if d is not None]
        body = fn.body if isinstance(fn.body, list) else [fn.body]  # a lambda's body is one expression
        for arg, default in pairs:
            if arg.arg != "timeout":
                continue
            ok = True
            for n in (x for b in body for x in ast.walk(b)):
                if isinstance(n, ast.Name) and n.id == "timeout" and isinstance(n.ctx, ast.Load):
                    p = self.parent.get(id(n))
                    on_site = (isinstance(p, ast.keyword) and p.arg == "timeout") or \
                        (isinstance(p, ast.Call) and self.wait_arg(p) is n)
                    ok &= on_site
            self.add(default, "data" if ok else "liveness", "def-default", ast.unparse(default))

    def marked(self, lineno: int) -> bool:
        return bool(re.search(r"clock-data:\s*\S", self.comments.get(lineno, "")))

    def scan_tokens(self) -> None:
        """Every clock token on no site: an alias definition is accounted when the alias is called and an
        unattributed `time-alias` otherwise (its calls are beyond the census); the `time` module or a clock function
        used as a value is an alias too; the rest is data on a `clock-data:` comment, unattributed otherwise."""
        used = {n.id for n in self.nodes if isinstance(n, ast.Name) and isinstance(n.ctx, ast.Load) and n.id in self.alias}
        for node, name in self.alias_defs:
            if name in used:
                self.fs.accounted.add(node.lineno - 1)
            else:
                self.add(node, "unattributed", "time-alias", self.alias[name] if self.alias[name] != "time" else name)
            self.mark(node)
        for n in self.nodes:
            if id(n) in self.done or not isinstance(n, (ast.Attribute, ast.Name)):
                continue
            if isinstance(n, ast.Name) and isinstance(n.ctx, ast.Store):
                continue  # the alias's own definition, reported above
            p = self.parent.get(id(n))
            if isinstance(n, ast.Name) and self.alias.get(n.id) == "time":
                if not (isinstance(p, ast.Attribute) and p.value is n):
                    self.add(n, "unattributed", "time-alias", "time")  # the module as a value: `clk = time`, `getattr(time, …)`
                    self.mark(n)
                continue
            tok = self.clock(n)
            if not tok or (isinstance(n, ast.Attribute) and id(n.value) in self.done):
                continue
            if isinstance(p, ast.Call) and p.func is n:
                self.add(n, *(("data", "marked") if self.marked(n.lineno) else ("unattributed", tok)))
                self.mark(p)
            else:
                self.add(n, "unattributed", "time-alias", tok)  # a clock function used as a value
            self.mark(n)
        for s in self.fs.sites:
            if s["class"] != "data" and s["kind"] != "time-alias" and self.marked(s["line"]):
                s["data_marker"] = True


def py_scope(files: list[str]) -> list[str]:
    """The Python tooling tests: every tracked `*_test.py` under scripts/ and the gate self-test (`mise run test:py`
    runs these but six perf tests, which the census scans all the same)."""
    return sorted(f for f in files if (f.startswith("scripts/") and f.endswith("_test.py")) or f == "scripts/gate-selftest.py")


def py_test_caps(root: pathlib.Path) -> dict[str, int | None]:
    """Each file a `test:py` entry of mise.toml runs, with that entry's cap in ms (`heavy.sh --timeout N` or `timeout N`,
    the gate census's CAP; None under an entry without one): the enclosing timeout a Python bound nests under (TB1c1).
    An entry names its files outright (`python3 -m unittest scripts/a_test.py …`, `python3 scripts/gate-selftest.py`) or
    lists a directory (`cd scripts/perf && … $(ls *_test.py | grep -v -e '^x_test\\.py$' …)`), after a `cd`. A file two
    entries run keeps the smaller cap, and no cap when one of them has none."""
    p = root / "mise.toml"
    if not p.is_file():
        return {}
    try:
        runs = tomllib.loads(p.read_text(errors="replace"))["tasks"]["test:py"]["run"]
    except (tomllib.TOMLDecodeError, UnicodeDecodeError, KeyError, TypeError):
        return {}
    caps: dict[str, int | None] = {}
    for entry in [runs] if isinstance(runs, str) else runs:
        if not isinstance(entry, str):
            continue
        m = re.match(r"\s*cd\s+(\S+)\s*&&\s*(.*)", entry, re.S)
        base, cmd = (m.group(1), m.group(2)) if m else ("", entry)
        cap = CAP.search(cmd.split("python3")[0] + " ")  # the entry's own cap, before the interpreter's arguments
        ms = int(float(cap.group(1)) * UNIT_MS[cap.group(2)]) if cap else None
        for other in CAP.finditer(cmd.split("python3")[0] + " "):  # two caps (heavy.sh's and timeout's): the smaller holds
            ms = min(ms, int(float(other.group(1)) * UNIT_MS[other.group(2)]))
        if re.search(r"&&|\|\||;", cmd.split("python3")[0]):
            ms = None  # a cap before `&&`, `||` or `;` belongs to another command: this entry caps nothing (fails closed)
        named = []
        for sub in re.finditer(r"\$\(ls\s+(\S+)(.*?)\)", cmd):
            stages = [st.strip() for st in sub.group(2).split("|")[1:]]
            if any(not re.fullmatch(r"grep\s+-v\s+.*|sed\s+'s/\\\.py\$//'", st) for st in stages):
                ms = None  # a stage the census does not read (a filter it cannot invert, head, …): caps nothing (fails closed)
            excluded = re.findall(r"'\^(.+?)\$'", sub.group(2))
            for g in re.findall(r"grep\s+-v\s+([^|)]*)", sub.group(2)):
                patterns = [t for t in shlex.split(g) if t != "-e"]
                if len(patterns) != len(re.findall(r"-e\s+'\^.+?\$'", g)):
                    ms = None  # an exclusion the census cannot read as `-e '^…$'`: this entry caps nothing (fails closed)
            named += [posixpath.join(base, q.name) for q in sorted((root / base).glob(sub.group(1)))
                      if not any(re.fullmatch(x, q.name) for x in excluded)]
        plain = re.sub(r"\$\(.*?\)", " ", cmd)
        named += [posixpath.normpath(posixpath.join(base, t)) for t in re.findall(r"(?<![\w/.-])([\w./-]+\.py)\b", plain)]
        for f in named:
            seen = caps.get(f, ms)
            caps[f] = None if ms is None or seen is None else min(ms, seen)
    return caps


def py_test_cases(tree: ast.Module) -> set[str]:
    """The names of the module-level classes unittest's loader collects: those deriving, through module-level classes,
    from `TestCase` (`unittest.TestCase` or a bare `TestCase`). A class nested in a function or another class, or
    deriving from nothing the loader knows, runs no test."""
    classes = {n.name: n for n in tree.body if isinstance(n, ast.ClassDef)}
    bases = {name: [b.id if isinstance(b, ast.Name) else b.attr if isinstance(b, ast.Attribute) else "" for b in c.bases]
             for name, c in classes.items()}
    cases: set[str] = set()
    changed = True
    while changed:
        changed = False
        for name, bs in bases.items():
            if name not in cases and any(b == "TestCase" or b in cases for b in bs):
                cases.add(name)
                changed = True
    return cases


def py_sites(root: pathlib.Path, files: list[str], accounted: dict) -> list[dict]:
    """The sites of the Python tooling tests, in reading order, every clock token accounted; each with its enclosing
    test (`test`: `Class.method` when unittest would run the enclosing function, a `test*` method of a module-level
    TestCase (py_test_cases); None in a helper, in setUp, in a module-level or nested function, in a class the loader
    never collects, or at module level) and its enclosing cap (`outer_ms`, py_test_caps)."""
    out: list[dict] = []
    caps = py_test_caps(root)
    for f in py_scope(files):
        raw = (root / f).read_text(errors="replace")
        lines = raw.split("\n")
        fs = FileScan(f, "py", lines, lines)
        try:
            tree = ast.parse(raw)
        except (SyntaxError, ValueError, RecursionError, MemoryError) as e:
            # an unparsable test (or one too deep for the parser) cannot be read: one refused site, every line accounted
            # (the lint refuses the file)
            fs.add((getattr(e, "lineno", None) or 1) - 1, 0, "unattributed", "unparsable", str(e).split("(")[0].strip())
            fs.accounted |= set(range(len(fs.lines)))
        else:
            scan = PyScan(fs, tree, py_comments(raw))
            try:
                scan.scan()
            except Exception as e:  # a shape beyond the scanner (a 1500-deep expression): the lint stops, naming the file
                raise RuntimeError(f"{f}: the Python census cannot read this file ({type(e).__name__}: {e})") from e
            cases = py_test_cases(tree)
            for s in fs.sites:
                fn = scan.func_at(s["line"])
                s["func"] = fn.name if fn else ""
                owner = scan.parent.get(id(fn)) if fn else None
                s["test"] = f"{owner.name}.{fn.name}" if isinstance(owner, ast.ClassDef) and owner.name in cases \
                    and fn.name.startswith("test") else None
        for s in fs.sites:
            s["outer_ms"] = caps.get(f)
            s["nesting"] = s["value_ms"] is not None and s["class"] == "liveness" and s["outer_ms"] is not None \
                and s["value_ms"] >= s["outer_ms"]
        accounted[f] = sorted(k + 1 for k in fs.accounted)
        out += sorted(fs.sites, key=lambda s: (s["line"], s["col"]))  # in reading order, whatever the scan order
    return out


# ── Gate caps ────────────────────────────────────────────────────────────────────────────────────────────────────────

CAP = re.compile(r"(?:\btimeout|--timeout)\s+(?:-k\s+\S+\s+)?(?:-s\s+\S+\s+)?(\d+(?:\.\d+)?)([smhd]?)(?=\s)")
UNIT_MS = {"": 1000, "s": 1000, "m": 60_000, "h": 3_600_000, "d": 86_400_000}


def gate_sites(root: pathlib.Path, files: list[str]) -> list[dict]:
    """One site per cap of every criterion of every frozen gate, liveness by definition, declared by FR1's rehearsal
    when gates/<lot>/REHEARSAL.md exists."""
    sites = []
    for f in sorted(files):
        m = re.fullmatch(r"gates/([\w.-]+)\.toml", f)
        if not m:
            continue
        lot = m.group(1)
        try:
            cfg = tomllib.loads((root / f).read_text())
        except (tomllib.TOMLDecodeError, UnicodeDecodeError):
            continue
        rehearsed = (root / "gates" / lot / "REHEARSAL.md").is_file()
        done = (root / "gates" / f"{lot}.json").is_file()
        for c in cfg.get("criteria", []):
            for k, (n, unit) in enumerate(CAP.findall(c.get("command", ""))):
                sites.append({"lang": "gate", "file": f, "line": 0, "col": 0, "func": c.get("id", "?"), "kind": "cap",
                              "class": "liveness", "expr": f"{n}{unit}", "value_ms": num(float(n) * UNIT_MS[unit]),
                              "text": f"{c.get('id', '?')}#{k}", "rehearsed": rehearsed, "done": done,
                              "synthetic": False, "outer_ms": None, "nesting": False})
    return sites


# ── Census ───────────────────────────────────────────────────────────────────────────────────────────────────────────


def tree_files(root: pathlib.Path) -> list[str]:
    """The tree's files as git sees them (tracked and untracked, ignored left out); a directory that is no work tree
    (a test fixture) is walked."""
    if not (root / ".git").exists():
        return sorted(str(p.relative_to(root)) for p in root.rglob("*") if p.is_file())
    out = subprocess.run(["git", "ls-files", "--cached", "--others", "--exclude-standard", "-z"], cwd=root,
                         capture_output=True, text=True, check=True).stdout
    return sorted({f for f in out.split("\0") if f and (root / f).is_file()})


def go_test_timeout(root: pathlib.Path) -> int:
    """The smallest `go test -timeout` of mise's tasks (Go's own default, 10 min, when none is given): every Go wait
    nests under it."""
    p = root / "mise.toml"
    vals = []
    if p.is_file():
        for m in re.finditer(r"-timeout[= ](\d+)([smh])", p.read_text(errors="replace")):
            vals.append(int(m.group(1)) * UNIT_MS[m.group(2)])
    return min(vals) if vals else 600_000


def keyed(sites: list[dict]) -> list[dict]:
    """Each site's stable key: file, function, kind, normalized line, occurrence among equal ones."""
    seen: collections.Counter = collections.Counter()
    for s in sites:
        base = f"{s['file']}::{s['func']}::{s['kind']}::{s['text']}"
        s["key"] = f"{base}#{seen[base]}"
        seen[base] += 1
        s["package"] = s["file"].rsplit("/", 1)[0] if s["lang"] != "gate" else s["file"][:-5]
    return sites


def census(root: pathlib.Path, accounted: dict | None = None, as_real: dict[str, str] | None = None) -> list[dict]:
    """Every site of the tree; `accounted` receives, per scanned file, the lines its sites account for (site lines,
    call spans, linked lines, resolved declarations): every time token of the scope lies on one of them. `as_real`
    maps Go test files to a text read in their place and classified as if it read the real clock: transfer rule T3
    counts a base's tokens that way, to cap what a flipped file may add to the ledger."""
    files = tree_files(root)
    accounted = {} if accounted is None else accounted
    go = go_sites(root, files, accounted, as_real)
    outer = go_test_timeout(root)
    for s in go:
        s["outer_ms"] = outer
        s["nesting"] = s["value_ms"] is not None and s["class"] == "liveness" and s["value_ms"] >= outer
    out = keyed(go + ts_sites(root, files, accounted) + py_sites(root, files, accounted) + gate_sites(root, files))
    for s in out:
        if "relay_of" in s:
            s["relay_of"] = list(s["relay_of"])
    return out


SLICE = {("cost", "go"): "TB1a", ("cost", "vitest"): "TB1b", ("cost", "playwright"): "TB1b",
         ("liveness", "go"): "TB1c", ("liveness", "vitest"): "TB1d", ("liveness", "playwright"): "TB1d",
         ("unattributed", "go"): "TB1c", ("unattributed", "vitest"): "TB1d", ("unattributed", "playwright"): "TB1d",
         ("misuse", "go"): "TB1e", ("misuse", "vitest"): "TB1f", ("misuse", "playwright"): "TB1g",
         ("cost", "py"): "TB2b", ("misuse", "py"): "TB2b", ("liveness", "py"): "TB2c", ("unattributed", "py"): "TB2c"}


def summary(sites: list[dict], root: pathlib.Path | None = None) -> dict:
    by_class = collections.Counter(s["class"] for s in sites if s["lang"] != "gate")
    by_lang = collections.defaultdict(collections.Counter)
    by_pkg = collections.defaultdict(collections.Counter)
    by_kind = collections.defaultdict(collections.Counter)
    by_slice = collections.defaultdict(lambda: [0, set()])
    for s in sites:
        if s["lang"] == "gate":
            continue
        by_lang[s["lang"]][s["class"]] += 1
        by_kind[s["class"]][f"{s['lang']}:{s['kind']}"] += 1
        if s["class"] in CLASSES:
            by_pkg[s["package"]][s["class"]] += 1
            sl = by_slice[SLICE[(s["class"], s["lang"])]]
            sl[0] += 1
            sl[1].add(s["file"])
    gates = [s for s in sites if s["lang"] == "gate"]
    tests = [s for s in sites if s["lang"] != "gate"]
    lit = [s for s in tests if s["class"] == "liveness" and s["value_ms"] is not None]
    return {"classes": {c: by_class[c] for c in CLASSES + NOT_BOUNDS},
            "by_lang": {k: dict(v) for k, v in sorted(by_lang.items())},
            "by_kind": {k: dict(v.most_common()) for k, v in sorted(by_kind.items())},
            "by_slice": {k: {"sites": v[0], "files": len(v[1])} for k, v in sorted(by_slice.items())},
            "by_package": {k: dict(v) for k, v in sorted(by_pkg.items(), key=lambda kv: -sum(kv[1].values()))},
            "liveness_literals": {"sites": len(lit), "values": len({s["value_ms"] for s in lit})},
            "synthetic": sum(s["synthetic"] for s in tests),
            "nesting": sum(s["nesting"] for s in tests),
            "relay_calls": sum(1 for s in tests if s.get("via")),
            "data_markers_on_sites": sum(1 for s in tests if s.get("data_marker")),
            "scope_files": len({s["file"] for s in tests}),
            "gates": {"caps": len(gates), "rehearsed": sum(s["rehearsed"] for s in gates),
                      "open_gate_caps": sum(not s["done"] for s in gates),
                      "files": len({s["file"] for s in gates})}}


def print_summary(sm: dict, top: int) -> None:
    c = sm["classes"]
    print("clock census: " + ", ".join(f"{k} {c[k]}" for k in CLASSES) +
          " | not bounds: " + ", ".join(f"{k} {c[k]}" for k in NOT_BOUNDS))
    for lang, cnt in sm["by_lang"].items():
        print(f"  {lang:10} " + ", ".join(f"{k} {cnt.get(k, 0)}" for k in CLASSES + NOT_BOUNDS))
    print("  by slice: " + ", ".join(f"{k} {v['sites']} in {v['files']} files" for k, v in sm["by_slice"].items()))
    lv = sm["liveness_literals"]
    print(f"  liveness with a value: {lv['sites']} sites, {lv['values']} distinct values; synthetic defaults "
          f"{sm['synthetic']}; nesting violations {sm['nesting']}; relay calls {sm['relay_calls']}")
    g = sm["gates"]
    print(f"  gate caps: {g['caps']} in {g['files']} gates, {g['open_gate_caps']} in gates without a green manifest, "
          f"{g['rehearsed']} rehearsed (FR1)")
    for cls in CLASSES:
        kinds = sm["by_kind"].get(cls, {})
        print(f"  {cls} by kind: " + ", ".join(f"{k} {n}" for k, n in kinds.items()))
    print(f"  top {top} packages (liveness/cost/misuse/unattributed):")
    for pkg, cnt in list(sm["by_package"].items())[:top]:
        print(f"    {pkg:50} " + " ".join(f"{cnt.get(k, 0):4}" for k in CLASSES))


def main(argv: list[str]) -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("--census", action="store_true", required=True, help="list and classify every clock site")
    ap.add_argument("--root", default=str(pathlib.Path(__file__).resolve().parent.parent))
    ap.add_argument("--json", help="write every site and the summary to this file")
    ap.add_argument("--top", type=int, default=25)
    a = ap.parse_args(argv)
    root = pathlib.Path(a.root)
    accounted: dict = {}
    sites = census(root, accounted)
    sm = summary(sites)
    if a.json:
        pathlib.Path(a.json).write_text(json.dumps({"summary": sm, "sites": sites, "accounted": accounted}, indent=1,
                                                   ensure_ascii=False) + "\n")
    print_summary(sm, a.top)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
