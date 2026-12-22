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
import collections
import fnmatch
import json
import math
import pathlib
import posixpath
import re
import subprocess
import sys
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
            value = go_ms(expr) if self.lang == "go" else ts_ms(expr)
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
    flip = {"<": ">", ">": "<", "<=": ">=", ">=": "<=", "==": "==", "!=": "!="}
    out = [(m.group(1), m.group(2)) for m in re.finditer(rf"{subj}\s*(?:/\s*[\w.]+\s*)?({GO_CMP})\s*([\w.()*+ -]*)", cond)]
    out += [(flip[m.group(2)], m.group(1)) for m in re.finditer(rf"([\w.()]+)\s*({GO_CMP})\s*{subj}", cond)]
    return out


def elapsed_class(ops: list[tuple[str, str]]) -> tuple[str, str]:
    o = [op for op, _ in ops]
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
    out = keyed(go + ts_sites(root, files, accounted) + gate_sites(root, files))
    for s in out:
        if "relay_of" in s:
            s["relay_of"] = list(s["relay_of"])
    return out


SLICE = {("cost", "go"): "TB1a", ("cost", "vitest"): "TB1b", ("cost", "playwright"): "TB1b",
         ("liveness", "go"): "TB1c", ("liveness", "vitest"): "TB1d", ("liveness", "playwright"): "TB1d",
         ("unattributed", "go"): "TB1c", ("unattributed", "vitest"): "TB1d", ("unattributed", "playwright"): "TB1d",
         ("misuse", "go"): "TB1e", ("misuse", "vitest"): "TB1f", ("misuse", "playwright"): "TB1g"}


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
