#!/usr/bin/env python3
"""Content keyed verdict cache for the frontend check suite (CI3l)."""
import argparse
import hashlib
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import time

ROOT = pathlib.Path(__file__).resolve().parent.parent
SELF = pathlib.Path(__file__).resolve()
SCHEMA = "inkwell-suite-verdict/1"
EXCLUDES = {"node_modules", "dist", "test-results"}
EXCLUDE_PREFIXES = (".bindings-tmp-",)
FE_COMMAND = ["../scripts/heavy.sh", "pnpm", "--config.verifyDepsBeforeRun=false", "run", "check"]


def sha256(data):
    return hashlib.sha256(data).hexdigest()


# Folders outside frontend/ that Vitest suites read whole (conformance vectors, shared Go/TS test vectors, the Typst
# perf fixtures), by reading file:line (measured with CI3lr's `reuse` procedure):
#   protocol/vectors/                  packages/protocol/conformance.test.ts:9 (dir), composite.test.ts:14, fingerprint.test.ts:14
#   internal/bridge/testdata/          src/net/envelope.test.ts:2-3, src/store/files.test.ts:2
#   internal/project/testdata/         src/store/names.test.ts:2-4, src/store/suffix.test.ts:10
#   testdata/perf/lsp/                 src/editor/highlight.testkit.ts:30 (every .typ in the folder)
SHARED_FOLDERS = ("protocol/vectors", "internal/bridge/testdata", "internal/project/testdata", "testdata/perf/lsp")
# Single files: the fingerprint word list (packages/protocol/fingerprint.test.ts:16), the design spec
# (src/extensions/commands.test.ts:550).
SHARED_FILES = ("protocol/fingerprint/wordlist/en.txt", "docs/design/spec.md",
                # No suite reads it: the Orca desktop app opens it about every minute, even idle (measured with
                # inotify), which the gate's watch cannot tell from the suite. Declared so completeness stays checkable.
                "orca.yaml")
# The documents the highlighting test parses, one repository path per line (src/editor/highlight.testkit.ts:43-47).
CORPUS = "frontend/src/editor/testdata/highlight/markdown-corpus.txt"


def corpus_paths(text):
    return [line.strip() for line in text.splitlines() if line.strip() and not line.lstrip().startswith("#")]


def declared_inputs():
    files = set()
    for folder in SHARED_FOLDERS:
        base = ROOT / folder
        if base.exists():
            files.update(p.relative_to(ROOT).as_posix() for p in base.rglob("*") if p.is_file())
    files.update(SHARED_FILES)
    corpus = ROOT / CORPUS
    if corpus.is_file():
        files.update(corpus_paths(corpus.read_text()))
    front = ROOT / "frontend"
    for path in front.rglob("*"):
        parts = path.relative_to(front).parts
        if not path.is_file() or EXCLUDES.intersection(parts) or parts[0].startswith(EXCLUDE_PREFIXES):
            continue
        files.add(path.relative_to(ROOT).as_posix())
    # check:elements traverses these UX specifications and compares their contents.
    ux = ROOT / "docs/ux"
    if ux.exists():
        files.update(p.relative_to(ROOT).as_posix() for p in ux.rglob("*") if p.is_file())
    files.update(("scripts/ux_elements.mjs", "scripts/guard-bases.sh", "scripts/suite_cache.py"))
    # Biome reads the root .gitignore (vcs.useIgnoreFile); mise defines the task and its environment; heavy.sh wraps it.
    files.update((".gitignore", "mise.toml", "mise.lock", "mise.local.toml",
                  "scripts/heavy.sh", "scripts/scratch-lib.sh", "scripts/tmp-usage.sh"))
    return sorted(files)


def input_hashes():
    result = {}
    for rel in declared_inputs():
        path = ROOT / rel
        if path.is_file():
            result[rel] = sha256(path.read_bytes())
    return result


def base_state():
    """What check:elements judges pending.json against: the base commits' copies of it (by content, so a new commit
    that leaves the file alone is still a hit) or the reason there is no base."""
    r = subprocess.run(["bash", str(ROOT / "scripts/guard-bases.sh")], cwd=ROOT, capture_output=True, text=True)
    if r.returncode:
        return {"bases": "failed: " + r.stderr.strip()}
    out = []
    for c in r.stdout.split():
        s = subprocess.run(["git", "show", f"{c}:docs/ux/elements/pending.json"], cwd=ROOT, capture_output=True)
        out.append(sha256(s.stdout) if s.returncode == 0 else "absent")
    return {"bases": sorted(out)}


def version(tool):
    return subprocess.check_output([tool, "--version"], text=True, stderr=subprocess.STDOUT).strip()


def key(command):
    material = {"schema": SCHEMA, "files": input_hashes(), "node": version("node"), "pnpm": version("pnpm"),
                "git": base_state(), "self": sha256(SELF.read_bytes()), "command": command}
    return sha256(json.dumps(material, sort_keys=True, separators=(",", ":")).encode())


def cache_dir():
    explicit = os.environ.get("INKWELL_SUITE_CACHE_DIR")
    if explicit:
        return pathlib.Path(explicit).expanduser()
    base = os.environ.get("XDG_CACHE_HOME") or pathlib.Path.home() / ".cache"
    return pathlib.Path(base) / "inkwell/suite-verdicts"


def disabled():
    return os.environ.get("INKWELL_TEST_NO_CACHE", "") not in ("", "0")


def ttl_seconds():
    return 7 * 86400


def get(k):
    try:
        entry = json.loads((cache_dir() / f"{k}.json").read_text())
        if entry.get("key") != k or time.time() - float(entry.get("stored", 0)) > ttl_seconds():
            return False
        return True
    except (OSError, ValueError, TypeError):
        return False


def put(k, name):
    d = cache_dir()
    d.mkdir(parents=True, exist_ok=True)
    fd, tmp = tempfile.mkstemp(dir=d, prefix=".tmp-")
    with os.fdopen(fd, "w") as f:
        json.dump({"key": k, "name": name, "stored": time.time()}, f)
    os.replace(tmp, d / f"{k}.json")


def main(argv=None):
    p = argparse.ArgumentParser()
    sub = p.add_subparsers(dest="action", required=True)
    for name in ("inputs", "lookup"):
        q = sub.add_parser(name); q.add_argument("name")
    run = sub.add_parser("run"); run.add_argument("name"); run.add_argument("command", nargs=argparse.REMAINDER)
    a = p.parse_args(argv)
    if a.action == "inputs":
        print("\n".join(declared_inputs())); return 0
    if a.action == "lookup":
        return 1 if disabled() else (0 if get(key(FE_COMMAND)) else 1)
    command = a.command[1:] if a.command[:1] == ["--"] else a.command
    if not command:
        p.error("run requires -- CMD...")
    if not disabled():
        k = key(command)
        if get(k):
            print(f"fe:check: verdict reused ({k})")
            return 0
    else:
        k = None
    result = subprocess.run(command)
    # Stored only if the inputs are the same after the run as before it: an edit made while the suite ran was not
    # judged, so storing the earlier key would vouch for content no run saw.
    if result.returncode == 0 and k is not None and key(command) == k:
        put(k, a.name)
    return result.returncode


if __name__ == "__main__":
    sys.exit(main())
