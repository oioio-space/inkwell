#!/usr/bin/env python3
"""Go packages a gate's suite criterion must test for a diff (block CA1b, docs/plans/2026-12-11-ca1-criterion-cache.md (c)).

    scripts/gate_pkgs.py [--base REF] [--root DIR] [--module DIR] [--cache DIR] [--owners]
    scripts/gate_pkgs.py --record-testlogs [PKG_DIR...]

The diff is REF...HEAD (REF defaults to main) plus the working tree: staged, unstaged and untracked files
(`--head X` replays REF...X alone, for history). Output is
sorted, one package per line, in one of two formats:

- default: `MODULE<TAB>PATTERN`, MODULE being the module directory relative to the root (`.` or `protocol`) and
  PATTERN a package pattern meaningful from that directory (`./internal/transport`, `.` for the module's root package);
- `--module DIR`: only that module's patterns, bare, to be run from DIR:
      scripts/gate_pkgs.py --module . | xargs -r scripts/heavy.sh go test
      cd protocol && ../scripts/gate_pkgs.py --module protocol | xargs -r ../scripts/heavy.sh go test
  `xargs -r` matters: an empty selection must run nothing, not the current directory's package.

The selection is the union of:
 a. the packages of the changed files: every source file `go list` reports (Go, cgo, assembly, ignored by build tags,
    test files), every embedded file (EmbedFiles, TestEmbedFiles, XTestEmbedFiles) and everything under a package's
    `testdata/`; a changed go.mod, go.sum or go.work selects every package;
 b. the reverse closure of (a) over Imports, TestImports and XTestImports (`go list -deps -test -json`, one call per
    module, so the nested module `protocol` and its replace edge from the root module are one graph);
 c. the guard packages, whenever any .go file changes: those whose tests import golang.org/x/tools/go/packages,
    go/parser, go/ast or go/build, so they load other packages' source and can fail for a change anywhere. Derived
    from the test imports, never listed by hand;
 d. for a changed file (a) does not own (a document, a script, a fixture another package reads through `../`), the
    packages whose last testlog (`go test -args -test.testlogfile`) opened or stat'ed it, or opened a directory
    holding it. Testlogs live under --cache (default <root>/.task/gate-pkgs/testlog, ignored by git) and
    `--record-testlogs` refreshes them, running each package's tests through scripts/heavy.sh. If any package has no
    testlog, every package is selected (fail towards running) and stderr says so.
"""
import argparse
import json
import os
import pathlib
import re
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor

GUARD_IMPORTS = {"golang.org/x/tools/go/packages", "go/parser", "go/ast", "go/build"}
FILE_FIELDS = ("GoFiles", "CgoFiles", "CFiles", "CXXFiles", "MFiles", "HFiles", "SFiles", "SwigFiles", "SwigCXXFiles",
               "SysoFiles", "IgnoredGoFiles", "IgnoredOtherFiles", "TestGoFiles", "XTestGoFiles",
               "EmbedFiles", "TestEmbedFiles", "XTestEmbedFiles")
IMPORT_FIELDS = ("Imports", "TestImports", "XTestImports")
WHOLE_MODULE_FILES = {"go.mod", "go.sum", "go.work", "go.work.sum"}
IMPORT_LINE = re.compile(r'^\s*(?:import\s+)?(?:[\w.]+\s+)?"([\w./-]+)"\s*$', re.M)
SCRIPTS = pathlib.Path(__file__).resolve().parent


def run(args, cwd, **kw):
    return subprocess.run(args, cwd=cwd, capture_output=True, text=True, check=True, **kw).stdout


def canon(import_path):
    """`p [p.test]`, `p_test [p.test]` and `p.test` name the package p."""
    path = import_path.split(" ", 1)[0]
    return path.removesuffix(".test").removesuffix("_test")


def modules(root):
    """Directories (relative to root) of the Go modules in the tree."""
    names = run(["git", "ls-files", "--cached", "--others", "--exclude-standard", "--", "go.mod", "*/go.mod"], root)
    return sorted({str(pathlib.PurePosixPath(n).parent) for n in names.splitlines() if (root / n).is_file()})


def go_list(root, module):
    out = run(["go", "list", "-e", "-deps", "-test", "-json", "./..."], root / module)
    decoder, pos, entries = json.JSONDecoder(), 0, []
    while True:
        while pos < len(out) and out[pos].isspace():
            pos += 1
        if pos >= len(out):
            return entries
        entry, pos = decoder.raw_decode(out, pos)
        entries.append(entry)


class Graph:
    """The repository's packages: where they live, what they import, which files they own."""

    def __init__(self, root):
        self.root = root
        self.mods = modules(root)
        self.module_of, self.dir_of, self.edges, self.files, self.guards = {}, {}, {}, {}, set()
        with ThreadPoolExecutor() as pool:
            lists = list(pool.map(lambda m: (m, go_list(root, m)), self.mods))
        for module, entries in lists:
            mod_dir = (root / module).resolve()
            for e in entries:
                owner = e.get("Module", {}).get("Dir")  # absent for the standard library
                if not owner or pathlib.Path(owner).resolve() != mod_dir:
                    continue  # another module's package: that module's own list is authoritative
                self.add(module, e)

    def add(self, module, e):
        pkg, directory = canon(e["ImportPath"]), pathlib.Path(e["Dir"])
        self.module_of[pkg], self.dir_of[pkg] = module, directory
        deps = self.edges.setdefault(pkg, set())
        for field in IMPORT_FIELDS:
            deps.update(canon(i) for i in e.get(field, ()))
        deps.discard(pkg)
        owned = self.files.setdefault(pkg, set())
        for field in FILE_FIELDS:
            owned.update(directory / f for f in e.get(field, ()))
        imported = set(e.get("TestImports", ())) | set(e.get("XTestImports", ()))
        # Test files that build tags exclude here (a native-only perf test) have no import list: read their imports.
        for name in e.get("IgnoredGoFiles", ()):
            if name.endswith("_test.go"):
                imported.update(IMPORT_LINE.findall((directory / name).read_text(errors="replace")))
        if GUARD_IMPORTS & imported:
            self.guards.add(pkg)

    def pattern(self, pkg):
        rel = os.path.relpath(self.dir_of[pkg], self.root / self.module_of[pkg])
        return "." if rel == "." else "./" + rel

    def reverse_closure(self, seeds):
        users = {}
        for pkg, deps in self.edges.items():
            for dep in deps:
                users.setdefault(dep, set()).add(pkg)
        found, todo = set(seeds), list(seeds)
        while todo:
            for user in users.get(todo.pop(), ()):
                if user not in found:
                    found.add(user)
                    todo.append(user)
        return {p for p in found if p in self.dir_of}

    def owners(self, path):
        """Packages that own the file: a source or embed file `go list` names, or anything under their testdata/."""
        found = {p for p, files in self.files.items() if path in files}
        parts = path.relative_to(self.root).parts
        if "testdata" in parts:
            owner = self.root.joinpath(*parts[:parts.index("testdata")])
            found |= {p for p, d in self.dir_of.items() if d == owner}
        if not found and path.suffix == ".go":  # a deleted or renamed-away Go file: `go list` no longer names it
            found = {p for p, d in self.dir_of.items() if d == path.parent}
        return found


def changed_files(root, base, head=None):
    """Files of base...head plus the working tree; with an explicit `head` (a replay of history) the commits only."""
    committed = run(["git", "diff", "--name-only", "--no-renames", f"{base}...{head or 'HEAD'}", "--"], root)
    working = untracked = ""
    if head is None:
        working = run(["git", "diff", "--name-only", "--no-renames", "HEAD", "--"], root)
        untracked = run(["git", "ls-files", "--others", "--exclude-standard"], root)
    return sorted({root / n for n in (committed + working + untracked).splitlines() if n})


def testlog_path(cache, graph, pkg):
    key = os.path.relpath(graph.dir_of[pkg], graph.root).replace(os.sep, "__")
    return cache / (("_root" if key == "." else key) + ".log")


def log_reads(log, start):
    """(files, directories) a testlog shows the test opened or stat'ed, as absolute paths. A stat of a directory does
    not read its content; an open of one does (a walk), so only an open selects what lies under it."""
    files, dirs, pwd = set(), set(), start
    # Paths are bytes on Linux; a test may open a name that is not UTF-8 (2026-12-11: byte 0xe9 in a testlog).
    for line in log.read_text(errors="surrogateescape").splitlines():
        verb, _, arg = line.partition(" ")
        if verb == "chdir":
            pwd = pathlib.Path(os.path.normpath(pwd / arg))
        elif verb in ("open", "stat"):
            path = pathlib.Path(os.path.normpath(pwd / arg))
            files.add(path)
            if verb == "open":
                dirs.add(path)
    return files, dirs


def log_names(reads, path):
    files, dirs = reads
    return path in files or any(d in path.parents for d in dirs)


def compact(log, start, root):
    """Rewrites a testlog to the repository paths it read, absolute, each once (a raw log runs to millions of lines,
    mostly temporary directories: internal/launch's was 142 MB). The selection reads the same format back."""
    files, dirs = log_reads(log, start)
    inside = lambda p: p == root or root in p.parents
    lines = sorted({f"open {p}" for p in dirs if inside(p)} | {f"stat {p}" for p in files - dirs if inside(p)})
    log.write_text("# test log (compacted)\n" + "".join(l + "\n" for l in lines), errors="surrogateescape")


def select(root, base="main", cache=None, graph=None, files=None, head=None, say=lambda m: None,
           owners_only=False):
    """Sorted (module, pattern) pairs a suite criterion must test; with owners_only, only the packages that own a
    changed file (set a), whose own code changed: the set a gate runs under -race, the closure running without."""
    graph = graph or Graph(root)
    cache = cache or root / ".task/gate-pkgs/testlog"
    files = changed_files(root, base, head) if files is None else files
    chosen, orphans, any_go = set(), [], False
    for path in files:
        any_go |= path.suffix == ".go"
        owners = graph.owners(path)
        if path.name in WHOLE_MODULE_FILES:
            owners = set(graph.dir_of)
        chosen |= owners
        if not owners:
            orphans.append(path)
    if owners_only:
        return sorted((graph.module_of[p], graph.pattern(p)) for p in chosen)
    if orphans:
        logs = {p: testlog_path(cache, graph, p) for p in graph.dir_of}
        missing = sorted(str(graph.dir_of[p].relative_to(root)) for p, f in logs.items() if not f.is_file())
        if missing:
            say(f"gate_pkgs: no testlog for {len(missing)} package(s), e.g. {missing[0]} "
                f"(run --record-testlogs); selecting every package")
            chosen = set(graph.dir_of)
        else:
            for pkg, log in logs.items():
                reads = log_reads(log, graph.dir_of[pkg])  # once per log, not once per orphan
                if any(log_names(reads, o) for o in orphans):
                    chosen.add(pkg)
    # The guards join after the closure: a guard runs for what its own tests parse, and a package importing it is not
    # affected by the change (2026-12-11: closing over them pulled 17 extra packages into COH1a3's selection).
    chosen = graph.reverse_closure(chosen)
    if any_go:
        chosen |= graph.guards
    return sorted((graph.module_of[p], graph.pattern(p)) for p in chosen)


def record_testlogs(root, cache, only):
    graph = Graph(root)
    cache.mkdir(parents=True, exist_ok=True)
    failed = 0
    for pkg in sorted(graph.dir_of):
        directory = graph.dir_of[pkg]
        if only and os.path.relpath(directory, root) not in only:
            continue
        log = testlog_path(cache, graph, pkg)
        log.unlink(missing_ok=True)
        cmd = [str(SCRIPTS / "heavy.sh"), "--timeout", "1500", "go", "test", "-count=1", ".",
               "-args", f"-test.testlogfile={log}"]
        print(f"record {os.path.relpath(directory, root)}", flush=True)
        done = subprocess.run(cmd, cwd=directory)
        if not log.is_file():  # a package without tests writes none: an empty log says it was looked at
            log.write_text("# test log\n")
        compact(log, directory, root)
        failed += done.returncode != 0
    return 1 if failed else 0


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("--base", default="main")
    ap.add_argument("--head", help="replay base...HEAD_REF of history, without the working tree")
    ap.add_argument("--root", type=pathlib.Path, default=None)
    ap.add_argument("--module", help="print only this module's patterns, bare (default: MODULE<TAB>PATTERN)")
    ap.add_argument("--cache", type=pathlib.Path, default=None)
    ap.add_argument("--owners", action="store_true", help="only the packages owning a changed file (set a), for -race")
    ap.add_argument("--record-testlogs", nargs="*", metavar="PKG_DIR", default=None)
    args = ap.parse_args(argv)
    root = (args.root or pathlib.Path(run(["git", "rev-parse", "--show-toplevel"], pathlib.Path.cwd()).strip())).resolve()
    cache = args.cache or root / ".task/gate-pkgs/testlog"
    if args.record_testlogs is not None:
        return record_testlogs(root, cache, set(args.record_testlogs))
    try:
        pairs = select(root, args.base, cache, head=args.head, owners_only=args.owners, say=lambda m: print(m, file=sys.stderr))
    except subprocess.CalledProcessError as err:
        print(f"gate_pkgs: {' '.join(err.cmd)} failed: {err.stderr.strip()}", file=sys.stderr)
        return 2
    for module, pattern in pairs:
        if args.module is None:
            print(f"{module}\t{pattern}")
        elif os.path.normpath(args.module) == os.path.normpath(module):
            print(pattern)
    return 0


if __name__ == "__main__":
    sys.exit(main())
