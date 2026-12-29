#!/usr/bin/env python3
"""Fail closed on weakening relative to main, including unstaged/untracked work.

Threat model: this guard protects against an agent weakening a gate by
CONVENIENCE or by MISTAKE (a skipped test, a raised timeout, a relaxed
command, an edited runner), not against a deliberately malicious agent, which
could always hide a weakening somewhere the guard does not look. It stays
proportionate on purpose: explicit, reviewable rules and a reviewed override
file, no attempt to sandbox the repository.

What is flagged:
- a removed criterion, and ANY change to a criterion's command, status or
  target_lot in gates/*.toml; a new criterion that starts out deferred;
- any change to the gate machinery (scripts/gate*.py, scripts/gate*.sh,
  scripts/perf/**, scripts/heavy.sh whose --exclusive mode isolates
  measurements) and to the immutable baseline archive (docs/perf/baseline/**);
- any change to what gate criteria call: the mise tasks named by a criterion
  command (closed over `depends` and nested `mise run`), every scripts/* file
  those commands and tasks name (closed over scripts naming scripts), and the
  tool configurations they read (CONFIGS), all as of the merge-base;
- a test file deleted or renamed away;
- weakened numeric thresholds, removed or raised timeouts;
- added test skips on any receiver (Go `.Skip(`, `.Skipf(`, `.SkipNow(`,
  `testing.Short()`, build constraints added to existing tests; JS/TS `it|test|describe….skip|
  only|todo|fixme|skipIf|runIf`, `xit(`, `fit(`…), including ones split across
  lines (`t.\nSkip(`): the number of skips in a file may not grow.

The gate runs this guard from the merge-base's version (scripts/gate.py
base_guard), so a lot cannot rewrite the guard that judges it.

Overrides: gates/guard-overrides.json, {"overrides":[{"id": SHA256,
"reason": "...", "decision": "docs/..."}]}. IDs bind the exact finding and the
exact old and new file contents. This file and its decision documents must be
listed in the lot raw_results; the gate copies the file into its manifest.
Review overrides before merge; never generate them just to turn a gate green.
"""
import argparse
import collections
import contextlib
import difflib
import fnmatch
import hashlib
import io
import json
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import tomllib

ROOT = pathlib.Path(__file__).resolve().parent.parent
SKIP_GO = re.compile(r'\.\s*Skip(?:f|Now)?\b|\btesting\s*\.\s*Short\s*\(')
BUILD_GO = re.compile(r'^\s*//\s*(?:go:build|\+build)\b')
SKIP_JS = re.compile(r'\b(?:it|test|describe|suite|bench|context)(?:\s*\.\s*\w+)*?\s*\.\s*'
                     r'(?:skip|skipIf|runIf|only|todo|fixme)\b|\b(?:xit|xtest|xdescribe|fit|fdescribe)\s*\(')
JS = (".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs", ".svelte")
TIMEOUT = re.compile(r'timeout|WithDeadline|Set(?:Read|Write)?Deadline|time\.(?:After|AfterFunc|NewTimer)', re.I)
MACHINERY = ("scripts/gate*.py", "scripts/gate*.sh", "scripts/perf/*", "scripts/heavy.sh")
BASELINE = "docs/perf/baseline/*"
# Fields compared as a whole: any change at all is a finding.
CRITERION_FIELDS = ("command", "status", "target_lot")
# Configurations the criteria's tools read implicitly (golangci-lint, Vite and
# Vitest, Playwright, Svelte): no command names them, so they are listed.
CONFIGS = (".golangci.yml", "frontend/vite.config.ts", "frontend/playwright.config.ts",
           "frontend/playwright.netsim.config.ts", "frontend/svelte.config.js")
SCRIPT_REF = re.compile(r'(?<![\w/])(?:\.{1,2}/)*(scripts/[\w./-]+\.(?:sh|py|cjs|mjs|js))(?!\.?[\w/-])')
TASK_REF = re.compile(r'\bmise\s+run\s+(?:--?[\w-]+\s+)*([\w:.][\w:.-]*)')  # skip flags such as --skip-deps
TEST_FILE = re.compile(r'(?:_test\.go|\.(?:test|spec)\.[cm]?[jt]sx?)$')
Dependencies = collections.namedtuple("Dependencies", "tasks files")
# Local mise configuration that mise merges over mise.toml (often gitignored),
# so it can silently replace a gate task. A local TOML file is a finding only when
# it touches tasks (an env-only file, e.g. holding a personal API key, is not);
# file tasks under a tasks directory always are.
MISE_OVERRIDES = ("mise.local.toml", ".mise.toml", ".mise.local.toml", "mise.*.toml", ".mise.*.toml",
                  ".config/mise*.toml", ".config/mise/**/*", "mise/**/*", ".mise/**/*",
                  "mise-tasks/**/*", ".mise-tasks/**/*")
TASK_KEYS = {"tasks", "task_config"}


def overrides_tasks(path):
    if path.suffix != ".toml":
        return True
    try:
        return bool(TASK_KEYS & tomllib.loads(path.read_text()).keys())
    except (OSError, tomllib.TOMLDecodeError, UnicodeDecodeError):
        return True  # unreadable: assume it may replace tasks


def mise_overrides(root):
    found = {p for pattern in MISE_OVERRIDES for p in root.glob(pattern) if p.is_file() or p.is_symlink()}
    return sorted(str(p.relative_to(root)) for p in found if overrides_tasks(p))
IGNORED = re.compile(r'^(?:frontend/node_modules|frontend/bindings)/|^gates/[^/]+/')


def numeric_changes(old, new, path=""):
    """Unknown changes to a protected threshold fail closed."""
    if isinstance(old, dict) and isinstance(new, dict):
        return [issue for key in old for issue in
                numeric_changes(old[key], new.get(key), path + "." + key)]
    if old == new:
        return []
    if isinstance(old, (int, float)) and not isinstance(old, bool) and isinstance(new, (int, float)):
        # Lower bounds (coverage, minimum throughput) have the inverse direction.
        minimum = bool(re.search(r'(^|[._-])(min|minimum|floor|coverage|p_less_than|confidence|samples?|throughput|fps)([._-]|$)', path, re.I))
        maximum = bool(re.search(r'(^|[._-])(max|maximum|limit|ceiling|delta|multiplier|p95|latency|duration|timeout|budget|ms|bytes)([._-]|$)', path, re.I))
        if minimum and new >= old or not minimum and maximum and new <= old:
            return []
    return [f"threshold {path}: {old!r} -> {new!r}"]


def timeout_values(text):
    result = collections.defaultdict(list)
    for line in text.splitlines():
        if not TIMEOUT.search(line):
            continue
        # Keep the expression structure: a change of units or expression cannot
        # silently pass. Numeric increases fail; unknown rewrites fail closed.
        key = re.sub(r'\d+(?:\.\d+)?', '#', line.strip())
        result[key].append(tuple(float(n) for n in re.findall(r'\d+(?:\.\d+)?', line)))
    return result


def gate_toml(old, new):
    issues = []
    a, b = tomllib.loads(old) if old else {}, tomllib.loads(new) if new else {}
    previous = {c["id"]: c for c in a.get("criteria", [])}
    current = {c["id"]: c for c in b.get("criteria", [])}
    for ident, criterion in previous.items():
        if ident not in current:
            issues.append("removed criterion " + ident)
            continue
        for key in CRITERION_FIELDS:
            if criterion.get(key) != current[ident].get(key):
                issues.append(f"criterion {ident} {key} changed: {criterion.get(key)!r} -> {current[ident].get(key)!r}")
        for key in criterion:
            if key not in ("id", "reason", "target_lot_name", *CRITERION_FIELDS):
                issues += numeric_changes(criterion[key], current[ident].get(key), ident + "." + key)
    for ident, criterion in current.items():
        if ident not in previous and criterion.get("status") == "deferred":
            issues.append("new criterion starts deferred " + ident)
    # Thresholds may be nested anywhere in a gate, including criteria.
    for key in a:
        if key not in ("criteria", "measurement_reports"):
            # Report locations are evidence paths, not acceptance thresholds.
            issues += numeric_changes(a[key], b.get(key), key)
    return issues


def dependencies(read, gate_files):
    """The mise tasks and files gate criteria run, read through read(name)."""
    tasks = tomllib.loads(read("mise.toml") or "").get("tasks", {})
    seen, files = set(), set(CONFIGS)
    pending = ["mise run gate"] + [c.get("command", "") for name in gate_files
                                   for c in tomllib.loads(read(name) or "").get("criteria", [])]
    direct = set(pending)
    while pending:
        command = pending.pop()
        for task in TASK_REF.findall(command):
            if task in seen or task not in tasks:
                continue
            seen.add(task)
            run = tasks[task].get("run", [])
            pending += [run] if isinstance(run, str) else list(run)
            pending += ["mise run " + d for d in tasks[task].get("depends", [])]
        own_tree = "tempfile" in command  # a criterion writing fixtures under its own temporary tree (TB2a census-py)
        for script in SCRIPT_REF.findall(command):
            # A path only named in a script's text (a test fixture, a message) that is no file cannot
            # change what a gate runs; a criterion naming a missing script is caught by the self-test,
            # unless the criterion names it inside a string as a fixture of its own temporary tree.
            fixture = own_tree and not (ROOT / script).is_file() and in_strings_only(script, command)
            if script not in files and not fixture and (command in direct or (ROOT / script).is_file()):
                files.add(script)
                # Comments name tasks and scripts that the script does not run.
                pending.append("\n".join(line for line in (read(script) or "").splitlines()
                                          if not line.lstrip().startswith(("#", "//"))))
    return Dependencies(frozenset(seen), frozenset(files))


def skip_count(name, content):
    if name.endswith(".go"):
        return len(SKIP_GO.findall(content))
    return len(SKIP_JS.findall(content)) if name.endswith(JS) else 0


def added_lines(old, new):
    return [line[2:] for line in difflib.ndiff(old.splitlines(), new.splitlines()) if line.startswith("+ ")]


def inspect(name, old, new, deps=Dependencies(frozenset(), frozenset())):
    issues = []
    if name in deps.files and old != new:
        issues.append("gate dependency changed")
    if TEST_FILE.search(name) and old and not new:
        issues.append("test file deleted or renamed away")
    if fnmatch.fnmatchcase(name, BASELINE) and old != new:
        issues.append("immutable baseline archive changed")
    if any(fnmatch.fnmatchcase(name, p) for p in MACHINERY) and old != new:
        issues.append("gate machinery changed")
    if name == "mise.toml":
        tasks = lambda text: tomllib.loads(text).get("tasks", {}) if text else {}
        for task in sorted(deps.tasks | {"gate"}):
            if tasks(old).get(task) != tasks(new).get(task):
                issues.append("gate dependency changed: mise task " + task)
    if name.startswith("gates/") and name.endswith(".toml") and "/" not in name[len("gates/"):]:
        issues += gate_toml(old, new)
    if name.startswith("docs/perf/") and name.endswith("/thresholds.json"):
        issues += numeric_changes(json.loads(old), json.loads(new or "null")) if old else []
    if name.endswith(".go"):
        added = added_lines(old, new)
        if any(SKIP_GO.search(line) for line in added):
            issues.append("added test skip")
        # A constraint added to an existing test file can exclude its tests.
        if name.endswith("_test.go") and old and any(BUILD_GO.search(line) for line in added):
            issues.append("added build constraint to a test file")
    if name.endswith(JS) and any(SKIP_JS.search(line) for line in added_lines(old, new)):
        issues.append("added test skip")
    # A skip split across lines escapes the per-line check, not the count.
    if skip_count(name, new) > skip_count(name, old) and "added test skip" not in issues:
        issues.append("added test skip")
    # Check timeout settings in tests, configs and commands alike. Markdown is prose: nothing reads a
    # bound from it (GG-1, docs/plans/2026-12-03-gg1-guard-prose.md); a .md that ever holds one joins CONFIGS.
    before, after = ({}, {}) if name.lower().endswith(".md") else (timeout_values(old), timeout_values(new))
    for key, values in before.items():
        if key not in after:
            if any(TIMEOUT.search(line) for line in new.splitlines()):
                issues.append("timeout expression removed or rewritten: " + key)
            else:
                issues.append("timeout removed: " + key)
        elif len(values) != len(after[key]) or any(
                len(a) != len(b) or any(y > x for x, y in zip(a, b))
                for a, b in zip(values, after[key])):
            issues.append("timeout increased: " + key)
    return issues


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT, stderr=subprocess.PIPE)


def text(data):
    # Binary files are compared too: surrogateescape keeps every byte.
    return data.decode("utf-8", "surrogateescape")


def load_overrides():
    overrides_path = ROOT / "gates/guard-overrides.json"
    overrides = {}
    listed = set()
    for manifest in (ROOT / "gates").glob("*.toml"):
        listed.update(tomllib.loads(manifest.read_text()).get("raw_results", []))
    if overrides_path.exists():
        if "gates/guard-overrides.json" not in listed:
            raise ValueError("override file must be listed in manifest raw_results")
        for item in json.loads(overrides_path.read_text())["overrides"]:
            decision = pathlib.PurePosixPath(item.get("decision", ""))
            if not decision.parts or decision.parts[0] != "docs" or ".." in decision.parts:
                raise ValueError("override decision must be a repository docs path")
            if not item.get("reason", "").strip() or not (ROOT / decision).is_file():
                raise ValueError("override requires reason and existing decision document")
            if item["decision"] not in listed:
                raise ValueError("override decision must be listed in manifest raw_results")
            overrides[item["id"]] = item
    return overrides


def run(base):
    git("rev-parse", "--verify", base)
    # --no-renames: a renamed file is a deletion plus an addition, so
    # `git mv x_test.go x.go` still shows the test file removed.
    names = set(git("diff", "--no-renames", "--name-only", base, "--").decode().splitlines())
    names.update(git("ls-files", "--others", "--exclude-standard").decode().splitlines())
    overrides = load_overrides()

    def read(name):
        try:
            return text(git("show", f"{base}:{name}"))
        except subprocess.CalledProcessError:
            return ""
    gate_files = [n for n in git("ls-tree", "--name-only", base, "gates/").decode().splitlines() if n.endswith(".toml")]
    deps = dependencies(read, gate_files)
    failed = []
    for name in mise_overrides(ROOT):
        failed.append(f"{name}: mise override present; it can replace gate tasks (remove or rename it, then rerun)")
    for name in sorted(names):
        if IGNORED.match(name):
            continue
        try:
            old = text(git("show", f"{base}:{name}"))
        except subprocess.CalledProcessError:
            old = ""
        path = ROOT / name
        if path.is_symlink():
            new = "symlink -> " + os.readlink(path)
        elif path.is_dir():
            continue
        else:
            new = text(path.read_bytes()) if path.exists() else ""
        for issue in inspect(name, old, new, deps):
            finding = f"{name}: {issue}"
            ident = hashlib.sha256((finding + "\n" + old + "\n" + new).encode("utf-8", "surrogateescape")).hexdigest()
            if ident not in overrides:
                failed.append(f"{ident}: {finding}")
            else:
                print("OVERRIDE", ident, overrides[ident]["reason"])
    print("\n".join(failed) if failed else "gate guard: pass")
    return bool(failed)


RETIRED = "gates/retired.txt"
RETIRED_LINE = re.compile(r"^\s*([\w.-]+)\s*(?:#\s*([\w.-]+):.*)?$")  # « LOT  # BLOCK: reason », BLOCK removed LOT's subject


def retired_lots(read):
    """gates/retired.txt as {lot: the block that retired it, or ""}: gates whose subject a later block removed (a closed
    list, one lot per line, « LOT  # BLOCK: reason »)."""
    lots = {}
    for line in (read(RETIRED) or "").splitlines():
        if line.split("#", 1)[0].strip() and (m := RETIRED_LINE.match(line)):
            lots[m.group(1)] = m.group(2) or ""
    return lots


def quoted_literal_only(script, command):
    """Every mention of script in command is a whole quoted literal, "script" or 'script': data, not a call."""
    mentions = [m for m in SCRIPT_REF.finditer(command) if m.group(1) == script]
    return bool(mentions) and all(
        m.start() == m.start(1) and m.start() > 0 and command[m.start() - 1] in "'\"" and command[m.end():m.end() + 1] == command[m.start() - 1]
        for m in mentions)


def in_strings_only(script, command):
    """Every mention of script in command sits inside a quoted string of its line (an odd number of `"` or `'` before
    it: `"scripts/a_test.py:5"`, `"!scripts/tool.py"`, `"CHANGED:scripts/x.py scripts/a_test.py"`), never bare as a
    command word."""
    mentions = [m for m in SCRIPT_REF.finditer(command) if m.group(1) == script]

    def quoted(m):
        prefix = command[command.rfind("\n", 0, m.start()) + 1:m.start()]
        return prefix.count('"') % 2 == 1 or prefix.count("'") % 2 == 1
    return bool(mentions) and all(quoted(m) for m in mentions)


def designed_absences(gate_files, retired, read):
    """The (gate, script) pairs where a missing script is expected: the gate is the block that retired a lot (its name in
    gates/retired.txt), the script is one the retired lot's gate names, and the gate names it only as a quoted literal,
    the form of an assertion that it is gone (CI4b's `removed`). A call, another gate, or another script is not exempt."""
    removed = {}
    for lot, block in retired.items():
        for criterion in tomllib.loads(read(f"gates/{lot}.toml") or "").get("criteria", []):
            for f in SCRIPT_REF.findall(criterion.get("command", "")):
                removed.setdefault(f"gates/{block}.toml", set()).add(f)
    # A gate that supersedes the block's gate (its first line « <lot> supersedes gates/<block>.toml », as CI4br does
    # CI4b) is the same block's gate: it carries the same absence assertions.
    for name in gate_files:
        first = (read(name) or "").split("\n", 1)[0]
        m = re.match(r"#\s*\S+ supersedes (gates/\S+\.toml)\b", first)
        if m and m.group(1) in removed:
            removed.setdefault(name, set()).update(removed[m.group(1)])
    pairs = set()
    for name in gate_files:
        for criterion in tomllib.loads(read(name) or "").get("criteria", []) if name in removed else []:
            command = criterion.get("command", "")
            pairs |= {(name, f) for f in removed[name] if quoted_literal_only(f, command)}
    return pairs


def unresolved(gate_files, retired, read, is_file, tasks, deps):
    """What the criteria of the gates name and does not exist: a task, a script, or a retired lot's own gate file.
    A retired gate's criteria are not resolved: their subject was removed on purpose, by the block that retired it; that
    block's gate may assert the removed scripts' absence (designed_absences)."""
    problems = [f"retired lot {lot} has no gates/{lot}.toml" for lot in sorted(retired) if f"gates/{lot}.toml" not in gate_files]
    absences = designed_absences(gate_files, retired, read)
    for name in gate_files:
        if pathlib.Path(name).stem in retired:
            continue
        for criterion in tomllib.loads(read(name) or "").get("criteria", []):
            command = criterion.get("command", "")
            problems += [f"{name} {criterion['id']}: task {t}" for t in TASK_REF.findall(command) if t not in tasks or t not in deps.tasks]
            # A command that builds its own temporary tree (`tempfile`) names the fixtures it writes there as quoted
            # strings (TB2a's census-py: scripts/a_test.py …): data of the command, not a script of the repository.
            own_tree = "tempfile" in command
            for f in dict.fromkeys(SCRIPT_REF.findall(command)):
                fixture = own_tree and in_strings_only(f, command)
                if not is_file(f) and (fixture or (name, f) in absences):
                    continue
                if not is_file(f) or f not in deps.files:
                    problems.append(f"{name} {criterion['id']}: script {f}")
    return problems


def prose_timeout_test():
    def timed(issues):
        return any(i.startswith("timeout") for i in issues)

    line = "- **E2E3** ... (30 s test timeout) on candidate run 1\n"
    assert not inspect("PROGRESS.md", line, line.replace("run 1", "run 2")), "GG-1 prose"
    assert not inspect("docs/X.MD", line, line.replace("run 1", "run 2")), "GG-1 prose"
    assert not inspect("PROGRESS.md", line, ""), "GG-1 prose"
    deps = Dependencies(frozenset(), frozenset({"docs/x.md"}))
    assert inspect("docs/x.md", line, line.replace("run 1", "run 2"), deps) == ["gate dependency changed"], \
        "GG-2 dependency"
    assert inspect("docs/perf/baseline/x/README.md", "timeout: 10\n", "timeout: 20\n"), "GG-2 baseline"
    crit = '[[criteria]]\nid="a"\ncommand="timeout -k 10 60 go test ./..."\n'
    for name, old, new in (("x.ts", "timeout: 100", "timeout: 200"),
                           ("x.go", "WithTimeout(ctx, 2*time.Second)", "WithTimeout(ctx, 3*time.Second)"),
                           ("gates/Z.toml", crit, crit.replace(" 60 ", " 120 ")),
                           (".github/workflows/x.yml", "    timeout-minutes: 30\n", "    timeout-minutes: 60\n"),
                           ("protocol/limits.go", "HelloTimeout = 10 * time.Second", "HelloTimeout = 20 * time.Second"),
                           ("notes.txt", "timeout 30", "timeout 60")):
        assert timed(inspect(name, old, new)), "GG-3 code: " + name
    for name in ("x.md.ts", "README.mdx"):
        assert timed(inspect(name, "timeout: 100", "timeout: 200")), "GG-3 near-miss: " + name


def retired_gates_test():
    """A listed gate naming a missing script passes, an unlisted one fails, a listed gate whose file is absent fails."""
    gate = '[[criteria]]\nid="a"\ncommand="scripts/gone.sh"\n'
    read = {"gates/X.toml": gate, "gates/retired.txt": "# why\nX  # CI4b: its script went\n\n"}.get
    deps = Dependencies(frozenset(), frozenset())
    none = lambda f: False
    assert retired_lots(lambda n: read(n, "")) == {"X": "CI4b"}
    assert unresolved(["gates/X.toml"], {"X": "CI4b"}, lambda n: read(n, ""), none, {}, deps) == []
    assert unresolved(["gates/X.toml"], {}, lambda n: read(n, ""), none, {}, deps) == ["gates/X.toml a: script scripts/gone.sh"]
    assert unresolved(["gates/X.toml"], {"Y": "CI4b"}, lambda n: read(n, ""), none, {}, deps) == [
        "retired lot Y has no gates/Y.toml", "gates/X.toml a: script scripts/gone.sh"]
    print("retired gates: pass")


def absence_assertions_test():
    """The block that retired X may assert, as a quoted literal, that a script X's gate named is gone; a quoted missing
    script anywhere else, a call, or a script X never named still fails."""
    deps = Dependencies(frozenset(), frozenset())
    none = lambda f: False
    retired = {"X": "B"}
    asserts = '[[criteria]]\nid="removed"\ncommand="""python3 -c \'import os; assert not os.path.exists("scripts/gone.sh")\'"""\n'
    files = {"gates/X.toml": '[[criteria]]\nid="a"\ncommand="scripts/gone.sh"\n', "gates/B.toml": asserts}

    def check(**gates):
        texts = dict(files, **{f"gates/{k}.toml": v for k, v in gates.items()})
        return unresolved(sorted(texts), retired, lambda n: texts.get(n, ""), none, {}, deps)
    assert check() == [], "the retiring block asserts the absence of the retired gate's script"
    assert check(C=asserts) == ["gates/C.toml removed: script scripts/gone.sh"], "a quoted missing script in another gate"
    assert check(Br="# Br supersedes gates/B.toml: one criterion changed.\n" + asserts) == [], "a gate superseding B is B's"
    assert check(Cr="# Cr supersedes gates/C.toml: one criterion changed.\n" + asserts) == [
        "gates/Cr.toml removed: script scripts/gone.sh"], "superseding a gate that is not the retiring block's"
    assert check(D="# see gates/B.toml\n" + asserts) == ["gates/D.toml removed: script scripts/gone.sh"], "a mention is no supersession"
    called = '[[criteria]]\nid="removed"\ncommand="bash scripts/gone.sh"\n'
    assert check(B=called) == ["gates/B.toml removed: script scripts/gone.sh"], "the retiring block calls it"
    both = asserts.replace('"""\n', '; bash scripts/gone.sh"""\n')
    assert check(B=both) == ["gates/B.toml removed: script scripts/gone.sh"], "quoted once, called once"
    other = asserts.replace("scripts/gone.sh", "scripts/other.sh")
    assert check(B=other) == ["gates/B.toml removed: script scripts/other.sh"], "a script the retired gate never named"
    prefixed = asserts.replace('"scripts/gone.sh"', '"./scripts/gone.sh"')
    assert check(B=prefixed) == ["gates/B.toml removed: script scripts/gone.sh"], "not the literal path"
    assert unresolved(sorted(files), {"X": ""}, lambda n: files.get(n, ""), none, {}, deps) == [
        "gates/B.toml removed: script scripts/gone.sh"], "a retired line that names no block exempts no gate"
    # TB2a: a command writing fixtures under its own temporary tree names them as quoted literals: data, not scripts.
    fixture = ('[[criteria]]\nid="census"\ncommand="""python3 - <<\'PY\'\nimport tempfile\nA = "scripts/a_test.py"\n'
               'root = tempfile.mkdtemp(); open(f"{root}/{A}", "w")\nPY"""\n')
    assert check(C=fixture) == [], "a fixture written under a temporary tree"
    assert check(C=fixture.replace("tempfile", "os")) == ["gates/C.toml census: script scripts/a_test.py"], \
        "a quoted missing script with no temporary tree"
    assert check(C=fixture.replace('"w")', '"w"); import subprocess; subprocess.run(["python3", "scripts/a_test.py"])')) == [], \
        "quoted twice is still data"
    assert check(C=fixture.replace("PY\"\"\"", "python3 scripts/a_test.py\nPY\"\"\"")) == [
        "gates/C.toml census: script scripts/a_test.py"], "a call beside the literal"
    print("absence assertions: pass")


def self_test():
    assert inspect("gates/X.toml", '[[criteria]]\nid="a"\n', "") == ["removed criterion a"]
    assert inspect("docs/perf/x/thresholds.json", '{"max":10}', '{"max":11}')
    assert not inspect("docs/perf/x/thresholds.json", '{"max":10}', '{"max":9}')
    assert inspect("docs/perf/x/thresholds.json", '{"min_coverage":85}', '{"min_coverage":84}')
    assert inspect("x_test.go", "", 't.Skip("oops")')
    assert inspect("x.spec.ts", "", 'test.skip("oops", () => {})')
    assert inspect("x_test.go", 'WithTimeout(ctx, 2*time.Second)', 'WithTimeout(ctx, 3*time.Second)')
    assert inspect("x.ts", 'timeout: 100', 'timeout: 200')
    assert not inspect("x.ts", 'timeout: 200', 'timeout: 100')
    assert inspect("x.ts", 'timeout: 100', '')
    assert inspect("x_test.go", 'time.After(2*time.Second)', 'time.After(3*time.Second)')
    assert inspect("x.ts", 'timeout: 100', 'timeout: limit')
    assert inspect("x.go", 'WithTimeout(ctx, time.Second)', 'WithTimeout(ctx, time.Minute)')
    assert not inspect("x.go", "ordinary()", "ordinary()")
    assert inspect("x_test.go", 't.Skip("old")', 't.Skip("new")')
    assert inspect("docs/perf/x/thresholds.json", '{"max":10}', '{}')
    assert inspect("docs/perf/x/thresholds.json", '{"p_less_than":0.05}', '{"p_less_than":0.01}')
    assert inspect("docs/perf/x/thresholds.json", '{"samples":30}', '{"samples":20}')
    assert inspect("docs/perf/x/thresholds.json", '{"unknown":30}', '{"unknown":20}')
    assert inspect("gates/X.toml", '[[criteria]]\nid="a"\ncommand="true"\n', '[[criteria]]\nid="a"\nstatus="deferred"\n')

    # Review finding 1: every bypass named by the review is flagged.
    crit = '[[criteria]]\nid="a"\ncommand="go test ./..."\n'
    assert inspect("gates/X.toml", crit, crit.replace("go test ./...", "true")), "command replaced by true"
    assert inspect("gates/X.toml", crit, crit + 'status="fail"\n'), "status change"
    moved = '[[criteria]]\nid="a"\nstatus="deferred"\ntarget_lot="%s"\nreason="r"\n'
    assert inspect("gates/X.toml", moved % "L2", moved % "L9"), "deferral moved to another lot"
    assert not inspect("gates/X.toml", moved % "L2", (moved % "L2").replace('reason="r"', 'reason="clearer"'))
    assert inspect("gates/X.toml", crit, crit + moved.replace('"a"', '"b"') % "L2") == ["new criterion starts deferred b"]
    assert not inspect("gates/X.toml", crit, crit + '[[criteria]]\nid="b"\ncommand="true"\n'), "new enforced criterion"
    for line in ('tb.Skip("x")', 's.T().Skip("x")', 'b.SkipNow()', 'f.Skipf("%d", 1)', 'skip := t.Skip',
                 'if testing.Short() {'):
        assert inspect("x_test.go", "", line), line
    assert inspect("x_test.go", "package x\n", "//go:build ignore\npackage x\n")
    assert not inspect("race_test.go", "", "//go:build race\npackage x\n"), "new constrained test file"
    for line in ('it.skip("x", f)', 'describe.only("x", f)', 'test.describe.skip("x", f)', 'test.fixme()',
                 'it.todo("x")', 'test.skipIf(cond)("x", f)', 'xit("x", f)', 'fdescribe("x", f)'):
        assert inspect("x.test.ts", "", line), line
    assert not inspect("x.ts", "", "if (opts.skip?.(range)) return"), "ordinary skip option"
    assert inspect("scripts/perf/regression.py", "return delta > 5", "return delta > 50"), "threshold in code"
    for name in ("scripts/gate-guard.py", "scripts/gate.py", "scripts/gate.sh", "scripts/gate-selftest.py",
                 "scripts/perf/bench.sh", "scripts/perf/archive.py", "scripts/heavy.sh"):
        assert "gate machinery changed" in inspect(name, "a", "b"), name
        assert "gate machinery changed" in inspect(name, "a", ""), name + " deleted"
    assert inspect("mise.toml", '[tasks.gate]\nrun = "./scripts/gate.sh"\n', '[tasks.gate]\nrun = "true"\n')
    assert not inspect("mise.toml", '[tasks.gate]\nrun = "x"\n', '[tasks.gate]\nrun = "x"\n[tasks.y]\nrun = "y"\n')
    # Review finding 2: the archive changes only with an override, binary files included.
    assert inspect("docs/perf/baseline/2026-11-02/README.md", "a", "b")
    assert inspect("docs/perf/baseline/2026-11-02/browser.png", text(b"\x89PNG\xff"), text(b"\x89PNG\xfe"))
    assert inspect("docs/perf/baseline/2026-12-01/new.json", "", "{}"), "new archive"
    # Review 2: what criteria call is protected; every criterion resolves to it.
    def read(name):
        path = ROOT / name
        return path.read_text() if path.is_file() else ""
    gate_files = sorted(str(p.relative_to(ROOT)) for p in (ROOT / "gates").glob("*.toml"))
    retired = retired_lots(read)
    deps = dependencies(read, [n for n in gate_files if pathlib.Path(n).stem not in retired])
    tasks = tomllib.loads(read("mise.toml"))["tasks"]
    problems = unresolved(gate_files, retired, read, lambda f: (ROOT / f).is_file(), tasks, deps)
    assert not problems, problems
    retired_gates_test()
    absence_assertions_test()
    prose_timeout_test()
    assert {"arch", "test", "lint", "gate", "sidecar:fetch"} <= deps.tasks, deps.tasks
    assert {".golangci.yml", "frontend/vite.config.ts", "scripts/lint.sh", "scripts/arch-check.sh",
            "scripts/arch-exec-check.sh", "scripts/heavy.sh", "scripts/rtkx.sh", "scripts/gate.sh",
            "scripts/sidecar-no-tools.sh", "scripts/perf/baseline.py", "scripts/perf/automerge.cjs"} <= deps.files, deps.files
    # Every dependency exists, but a script whose absence the retiring block's gate asserts (designed_absences).
    absent = {f for _, f in designed_absences(gate_files, retired, read)}
    assert all((ROOT / f).is_file() or f in absent for f in deps.files), [f for f in deps.files if not (ROOT / f).is_file()]
    # A fixture path inside a dependency's text is not a dependency (scripts/netsim/affected_test.py names
    # scripts/perf/p.py as test data, 2026-11-11).
    assert "scripts/perf/p.py" not in deps.files
    assert "scripts/a_test.py" not in deps.files, "TB2a's census-py fixture, written under a temporary tree"
    assert inspect(".golangci.yml", "a", "b", deps) == ["gate dependency changed"]
    assert inspect("scripts/lint.sh", "a", "b", deps) == ["gate dependency changed"]
    lint = '[tasks.lint]\nrun = "./scripts/lint.sh"\n'
    assert inspect("mise.toml", lint, lint.replace("./scripts/lint.sh", "true"), deps) == ["gate dependency changed: mise task lint"]
    assert not inspect("mise.toml", lint, lint + '[tasks.unrelated]\nrun = "x"\n', deps)
    # Review 7: skips split across lines, and test files deleted or renamed away.
    assert inspect("x_test.go", "package x\n", 'package x\nfunc T(t *testing.T) { t.\nSkip("x") }\n')
    assert inspect("x.test.ts", "", "it\n  .skip('x', f)\n")
    assert inspect("x_test.go", "package x\n", "") == ["test file deleted or renamed away"]
    assert inspect("e2e/files.spec.ts", "test('a', f)\n", "") == ["test file deleted or renamed away"]
    assert not inspect("x.go", "package x\n", "")
    gg1b_boundary_test()
    gg1b_unresolved_test()
    end_to_end_test()
    print("gate guard self-tests: pass")


# GG1b: a script reference ends with its extension. Paths are built at run time: written whole, they would be
# references of this file's text.
def gg1b_boundary_test():
    s = "scripts" + "/"
    for data in ("netsim/testdata/x.json", "a.js.map", "a.sh-old", "a.py.orig", "a.pyc", "a.py/b"):
        assert not SCRIPT_REF.findall(s + data), ("GG1b boundary", data)
    for ref, want in (("run {}a.py.", "a.py"), ('"{}a.py"', "a.py"), ("'{}a.py'", "a.py"), ("{}a.py:12", "a.py"),
                      ("({}b.sh)", "b.sh"), ("{}h.sh>log", "h.sh"), ("`{}h.sh`", "h.sh")):
        assert SCRIPT_REF.findall(ref.format(s)) == [s + want], ("GG1b boundary", ref)


def gg1b_unresolved_test():
    gate = "gates/Z.toml"
    files = {gate: f'[[criteria]]\nid = "a"\ncommand = "jq . {"scripts"}/netsim/testdata/x.json"\n'}
    read = lambda name: files.get(name, "")
    problems = unresolved([gate], {}, read, lambda f: f in files, {}, dependencies(read, [gate]))
    assert not problems, ("GG1b unresolved", problems)


def end_to_end_test():
    """run() in a temporary repository: a `git mv` of a test file, a mise override."""
    global ROOT
    with tempfile.TemporaryDirectory() as tmp:
        root = pathlib.Path(tmp)
        sh = lambda *args: subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", *args],
                                          cwd=root, check=True, capture_output=True)
        sh("init", "-q", "-b", "main")
        (root / "gates").mkdir()
        (root / "x_test.go").write_text("package x\n\nfunc TestX(t *testing.T) {}\n")
        (root / "mise.toml").write_text('[tasks.gate]\nrun = "./scripts/gate.sh"\n')
        sh("add", ".")
        sh("commit", "-q", "-m", "base")
        sh("checkout", "-q", "-b", "lot")
        saved, ROOT = ROOT, root
        try:
            def guard():
                out = io.StringIO()
                with contextlib.redirect_stdout(out):
                    failed = run("main")
                return failed, out.getvalue()
            assert guard() == (False, "gate guard: pass\n")
            sh("mv", "x_test.go", "x.go")
            sh("commit", "-q", "-m", "rename the test away")
            failed, log = guard()
            assert failed and "x_test.go: test file deleted or renamed away" in log, log
            sh("mv", "x.go", "x_test.go")
            sh("commit", "-q", "-m", "restore")
            assert guard() == (False, "gate guard: pass\n")
            for name in ("mise.local.toml", ".config/mise/conf.d/x.toml", "mise-tasks/gate"):
                (root / name).parent.mkdir(parents=True, exist_ok=True)
                (root / name).write_text('[tasks.gate]\nrun = "true"\n')
                failed, log = guard()
                assert failed and name + ": mise override present" in log, (name, log)
                (root / name).unlink()
            # An env-only local file (personal settings, API keys) replaces no task.
            (root / "mise.local.toml").write_text('[env]\nSOME_KEY = "x"\n')
            assert guard() == (False, "gate guard: pass\n"), "env-only mise.local.toml must pass"
            (root / "mise.local.toml").unlink()
        finally:
            ROOT = saved


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--base", default="main")
    parser.add_argument("--self-test", action="store_true")
    args = parser.parse_args()
    if args.self_test:
        self_test()
    else:
        sys.exit(run(args.base))
