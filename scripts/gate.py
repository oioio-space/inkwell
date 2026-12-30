"""Small sequential gate runner; commands are trusted repository configuration.

Every run first executes the anti-weakening guard from the merge-base's
version of scripts/gate-guard.py (never the working tree's), clears
gates/<lot>/ so stale files are never hashed as evidence, and validates each
deferral against its target lot.

scripts/gate.sh runs this file from the merge-base (see there), isolated
(python3 -I) from a temporary copy; INKWELL_GATE_ROOT then names the checkout
and INKWELL_GATE_RUNNER says which runner ran, recorded in the manifest.

Every run records each finished criterion (gates/<lot>/resume/<id>.json). With
--resume, a criterion whose record still matches the same candidate is re-used
instead of run (docs/plans/2026-11-12-gr-gate-resume.md).

No gate runs another gate (docs/plans/2026-11-12-method-v2.md, rule 6): a gate invoked from inside a criterion
(INKWELL_GATE_PARENT set) runs nothing; the parent records it as a deferred obligation (manifest, and the ledger
gates/deferred.jsonl), closed by the next passing top-level run of that lot. --deferred lists open obligations.

Usage: gate.py [--resume] <lot> | gate.py --base-guard | gate.py --deferred
"""
import hashlib
import importlib.util
import json
import os
import pathlib
import platform
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import time
from datetime import datetime, timezone
import tomllib

# gate.sh runs only a base runner that declares this protocol.
GATE_RUNNER_PROTOCOL = 1
SCRIPTS = pathlib.Path(__file__).resolve().parent
ROOT = pathlib.Path(os.environ.get("INKWELL_GATE_ROOT") or SCRIPTS.parent).resolve()


# The interface walkthrough's captures (skill ux-walkthrough), kept across gate runs.
WALKTHROUGH_DIR = "ux"
# The gate's inputs written before a run: github.json names the GitHub run a `github` criterion checks
# (scripts/gh-verdict.py). They are not evidence, so a reset keeps them (2026-11-17: erasing it made the
# criterion fail on a run that was all green).
GATE_INPUTS = frozenset({"github.json"})


def reset_evidence(out):
    """Empties gates/<lot>/ for a new run: evidence is only what this run produced. The block's
    reports (*.md: SIMPLIFY, reconstructions, reviews) are versioned documents, not evidence, and
    are kept (2026-11-08: an rmtree of the whole folder erased them), and so is ux/, the captures of
    the interface walkthrough, which runs before the gate and is not its evidence (2026-11-14: the 58
    captures of W58a were erased). Symlinks are removed, never followed."""
    out.mkdir(parents=True, exist_ok=True)
    for entry in out.iterdir():
        if entry.suffix == ".md" and entry.is_file() and not entry.is_symlink():
            continue
        if entry.name == WALKTHROUGH_DIR and entry.is_dir() and not entry.is_symlink():
            continue
        if entry.name in GATE_INPUTS and entry.is_file() and not entry.is_symlink():
            continue
        if entry.is_dir() and not entry.is_symlink():
            shutil.rmtree(entry)
        else:
            entry.unlink()


def _load(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


# By path, beside this file: isolated mode (-I) puts no script directory on sys.path.
verify = _load("archive", SCRIPTS / "perf/archive.py").verify
NAME = re.compile(r"[A-Za-z0-9_-]+")
OVERRIDES = "gates/guard-overrides.json"
# The known-lot list: a ```gate-lots block of "LOT: CRITERION …" lines.
KNOWN_LOTS = "docs/objectif-en-cours.md"
# Run a guard source as if it lived at argv[1], so its ROOT is the checkout.
BOOTSTRAP = ("import sys; path = sys.argv[1]; source = sys.stdin.read(); sys.argv = [path, *sys.argv[2:]]; "
             "exec(compile(source, path, 'exec'), {'__name__': '__main__', '__file__': path})")


def version(command):
    try:
        p = subprocess.run(command, shell=True, cwd=ROOT, capture_output=True, text=True)
        return (p.stdout + p.stderr).strip() if p.returncode == 0 else "unavailable: " + (p.stdout + p.stderr).strip()
    except OSError as exc:
        return "unavailable: " + str(exc)


def known_lots(root):
    path = root / KNOWN_LOTS
    match = re.search(r"^```gate-lots\n(.*?)^```", path.read_text(), re.M | re.S) if path.exists() else None
    lots = {}
    for line in (match[1] if match else "").splitlines():
        lot, _, criteria = line.partition(":")
        if lot.strip():
            lots[lot.strip()] = set(criteria.split())
    return lots


def deferral_problem(criterion, lot, root):
    """Why a deferral is invalid, or None; the target lot must re-list the criterion."""
    target = criterion.get("target_lot", "")
    if not NAME.fullmatch(target) or target == lot:
        return "invalid target lot"
    if not criterion.get("reason", "").strip():
        return "missing reason"
    if "command" in criterion:
        return "a deferral cannot hide a command"
    config = root / "gates" / (target + ".toml")
    if config.exists():
        listed = {c["id"] for c in tomllib.loads(config.read_text()).get("criteria", [])}
        return None if criterion["id"] in listed else f"gates/{target}.toml does not list {criterion['id']}"
    lots = known_lots(root)
    if target not in lots:
        return f"unknown target lot {target}: no gates/{target}.toml and not in {KNOWN_LOTS}"
    return None if criterion["id"] in lots[target] else f"known lot {target} in {KNOWN_LOTS} does not list {criterion['id']}"


def base_guard(root, stream, ref="main", base=None):
    """Run the merge-base's guard (or `base`'s, a commit) against the working tree; returns its record."""
    record = {"ref": ref}
    try:
        base = base or subprocess.check_output(["git", "merge-base", "HEAD", ref], cwd=root, text=True).strip()
        source = subprocess.check_output(["git", "show", base + ":scripts/gate-guard.py"], cwd=root)
    except (OSError, subprocess.CalledProcessError) as exc:
        stream.write(f"base guard unavailable: {exc}\n".encode())
        return dict(record, status="fail", reason=str(exc))
    stream.flush()
    # Isolated (-I) and from outside the checkout: nothing in the tree is imported.
    with tempfile.TemporaryDirectory(prefix="gate-guard-") as outside:
        p = subprocess.run([sys.executable, "-I", "-c", BOOTSTRAP, str(root / "scripts/gate-guard.py"), "--base", base],
                           input=source, cwd=outside, stdout=stream, stderr=subprocess.STDOUT)
    return dict(record, base=base, source_sha256=hashlib.sha256(source).hexdigest(),
                exit_code=p.returncode, status="pass" if p.returncode == 0 else "fail")


def exclusive_records(out):
    path = out / "exclusive.jsonl"
    return [json.loads(line) for line in path.read_text().splitlines()] if path.exists() else []


UNLOCKED = "performance measurement ran without the exclusive heavy lock"


def unlocked_measurement(c, records, code):
    """Whether exclusive criterion c measured without the lock: a record without it; with no record, a green exit, or a
    command that never names `heavy.sh --exclusive` (E2E4f2's shape). A red exit (or a deadline) with no record from a
    command that does name it measured nothing: it stands as the criterion's own failure, judged by red_because on a
    base (TY1, 2026-12-30: an expected red stopping before its heavy.sh call)."""
    if not c.get("exclusive"):
        return False
    return not all(r["exclusive"] for r in records) if records \
        else code == 0 or "heavy.sh --exclusive" not in c["command"]


# Per-criterion records, in gates/<lot>/resume/<id>.json, and the fields of their body.
RECORDS = "resume"
RECORD_FIELDS = {"lot", "id", "criterion", "entry", "evidence", "digest", "runner", "tools", "environment"}


def is_report(relative):
    """A block report kept by reset_evidence: a *.md file directly in gates/<lot>/."""
    return "/" not in relative and relative.endswith(".md")


def candidate_digest(root, lot, skip=None):
    """SHA-256 of the candidate: path, executable bit and content of every tracked or untracked non-ignored file,
    except the gate's manifest gates/<lot>.json, the ledger and the paths in `skip` (the runner's other outputs under
    gates/<lot>/ are git-ignored). None outside a git work tree."""
    try:
        listed = subprocess.run(["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"],
                                cwd=root, capture_output=True, check=True).stdout
    except (OSError, subprocess.CalledProcessError):
        return None
    digest = hashlib.sha256()
    for path in sorted({os.fsdecode(p) for p in listed.split(b"\0") if p}):
        # The runner's other outputs under gates/<lot>/ are git-ignored, so ls-files never lists them; a tracked
        # (force-added) file there is an input like any other (CG6: no owner-whole-tree variant left).
        if path in (f"gates/{lot}.json", LEDGER, *(skip or ())):
            continue
        file = root / path
        if file.is_symlink():
            kind, data = "link", os.fsencode(os.readlink(file))
        elif file.is_file():
            kind, data = "x" if file.stat().st_mode & 0o100 else "-", file.read_bytes()
        else:
            kind, data = "missing" if not file.exists() else "other", b""
        digest.update(f"{path}\0{kind}\0{hashlib.sha256(data).hexdigest()}\n".encode("utf-8", "surrogateescape"))
    return digest.hexdigest()


def tool_versions(root):
    versions = {"go": version("go version"), "node": version("node --version"),
                "typst": version("typst --version"), "tinymist": version("tinymist --version"),
                "os": platform.platform()}
    pins_file = root / "internal/sidecar/manifest.json"
    if pins_file.exists():
        versions["embedded_sidecars"] = {
            name: data["version"] for name, data in json.loads(pins_file.read_text())["sidecars"].items()}
    return versions


def resume_context(root):
    """What a record must still match besides the candidate: the runner's content, the tools, the environment
    (INKWELL_GATE_RUNNER names the merge-base, not the runner's content)."""
    runner = {p.name: hashlib.sha256(p.read_bytes()).hexdigest()
              for p in (pathlib.Path(__file__), SCRIPTS / "perf/archive.py")}
    environment = {k: v for k, v in os.environ.items() if k.startswith("INKWELL_") and k != "INKWELL_GATE_RUNNER"}
    return {"runner": runner, "tools": tool_versions(root), "environment": environment}


def _canonical(body):
    return json.dumps(body, sort_keys=True, separators=(",", ":")).encode()


def snapshot(root, out):
    """Evidence files of gates/<lot>/ and their SHA-256 (records, reports and the shared exclusive.jsonl apart)."""
    files = {}
    for p in out.rglob("*"):
        relative = str(p.relative_to(out))
        if p.is_file() and not p.is_symlink() and not is_report(relative) and relative != "exclusive.jsonl" \
                and not relative.startswith(RECORDS + "/"):
            files[str(p.relative_to(root))] = hashlib.sha256(p.read_bytes()).hexdigest()
    return files


def write_record(out, body):
    """Atomically, after the criterion's command exited: an interrupted criterion leaves no record."""
    path = out / RECORDS / (body["id"] + ".json")
    path.parent.mkdir(exist_ok=True)
    temporary = path.with_suffix(".json.tmp")
    temporary.write_text(json.dumps({"body": body, "sha256": hashlib.sha256(_canonical(body)).hexdigest()}, indent=2))
    temporary.replace(path)


def read_record(out, lot, cid):
    """The record's body if it is intact and belongs to this criterion, else None."""
    try:
        record = json.loads((out / RECORDS / (cid + ".json")).read_text())
        body = record["body"]
        intact = record["sha256"] == hashlib.sha256(_canonical(body)).hexdigest() and set(body) == RECORD_FIELDS
        return body if intact and body["lot"] == lot and body["id"] == cid else None
    except (OSError, ValueError, KeyError, TypeError):
        return None


def resume_problem(root, body, criterion, digest, context):
    """Why a record cannot stand for this criterion now, or None."""
    if body is None:
        return "no intact record (missing, interrupted or corrupted)"
    if criterion.get("exclusive") or body["entry"].get("exclusive_steps"):
        return "native performance measurement (exclusive): always re-run"
    if body["criterion"] != criterion:
        return "criterion (command) changed"
    if digest is None or body["digest"] != digest:
        return "candidate digest changed"
    for key, what in (("runner", "runner changed"), ("tools", "tool versions changed"),
                      ("environment", "INKWELL_* environment changed")):
        if body[key] != context[key]:
            return what
    for path, sha in body["evidence"].items():
        file = root / path
        if file.is_symlink() or not file.is_file() or hashlib.sha256(file.read_bytes()).hexdigest() != sha:
            return "evidence missing or changed: " + path
    return None


def keep_for_resume(root, out, keep):
    """Empties gates/<lot>/ but for the reports and the given files (intact records and their evidence)."""
    out.mkdir(parents=True, exist_ok=True)
    for p in sorted(out.rglob("*"), reverse=True):
        relative = str(p.relative_to(out))
        if p.is_dir() and not p.is_symlink():
            continue
        if not is_report(relative) and str(p.relative_to(root)) not in keep:
            p.unlink()


def discard(root, out, cid, body):
    """Removes a re-run criterion's record and its evidence (only ever inside gates/<lot>/)."""
    for path in (body or {}).get("evidence", {}):
        file = root / path
        if out in file.parents and ".." not in pathlib.Path(path).parts:
            file.unlink(missing_ok=True)
    (out / RECORDS / (cid + ".json")).unlink(missing_ok=True)


# A nested gate hands its lot name to the parent through this file of gates/<parent>/, read after each criterion.
NESTED = "nested-deferred.txt"
NESTED_REASON = "no gate runs another gate (docs/plans/2026-11-12-method-v2.md rule 6, user decision 2026-11-12)"
# Deferred obligations, one JSON object per line, tracked; open until a passing top-level run of the lot closes them.
LEDGER = "gates/deferred.jsonl"
OVERDUE_DAYS = 7


def defer_nested(lot, root, parent, parent_out):
    """Hands `lot` to the parent gate as a deferred obligation instead of running it. Refuses when the parent is not
    a gate directory of this checkout (the deferral could not be recorded) or the lot has no gate; the parent
    re-validates every handed line."""
    expected = (root / "gates" / parent).resolve() if NAME.fullmatch(parent) else None
    if expected is None or not parent_out or pathlib.Path(parent_out).resolve() != expected or not expected.is_dir():
        print(f"nested gate {lot} refused: INKWELL_GATE_PARENT_OUT is not gates/{parent} of {root}", flush=True)
        return 1
    with (expected / NESTED).open("a") as handoff:
        handoff.write(lot + "\n")
    if not (root / "gates" / (lot + ".toml")).is_file():
        print(f"nested gate {lot} refused: no gates/{lot}.toml", flush=True)
        return 1
    print(f"nested gate {lot} deferred: no nested gates (method v2, user decision 2026-11-12)", flush=True)
    return 0


def take_nested(root, lot, out):
    """(obligations, problem) handed by nested gates during the last criterion; clears the hand-off. Each valid lot
    once, in order; any invalid line is a problem that fails the criterion, never dropped."""
    path = out / NESTED
    if not path.is_file():
        return [], None
    lines = path.read_text().splitlines()
    path.unlink()
    bad = [line for line in lines
           if not NAME.fullmatch(line) or line == lot or not (root / "gates" / (line + ".toml")).is_file()]
    obligations = [dict(lot=name, reason=NESTED_REASON) for name in dict.fromkeys(lines) if name not in bad]
    return obligations, ("invalid nested deferral: " + ", ".join(map(repr, bad))) if bad else None


# Rule G-1 (docs/plans/2026-11-15-pc1a-take-over.md): a gate has a deadline, max_minutes, that its criteria's
# `timeout` caps fit in; the gates written before the rule are listed, and the list is closed.
LEGACY_NO_DEADLINE = "gates/legacy-no-deadline.txt"
# Both forms count once: the outer `timeout [-k K] N heavy.sh cmd` and heavy.sh's own `heavy.sh --timeout [-k K] N cmd`
# (CA1a: its cap starts when the slot is held); `\b` matches `timeout` after the `--`.
CAP = re.compile(r"\btimeout\s+(?:-k\s+\S+\s+)?(\d+(?:\.\d+)?)([smhd]?)(?=\s)")
UNIT_SECONDS = {"": 1, "s": 1, "m": 60, "h": 3600, "d": 86400}
KILL_GRACE_SECONDS = 10
# The deadline's and the run time's clock, replaced by the tests.
clock = time.monotonic
# The wait file's clock (epoch seconds, as heavy.sh writes it), replaced by the tests.
wall = time.time


def criterion_caps(command):
    """Seconds of every `timeout [-k K] N` or `--timeout [-k K] N` cap in a criterion's command, summed."""
    return sum(float(n) * UNIT_SECONDS[unit] for n, unit in CAP.findall(command))


def legacy_gates(root):
    return listed_gates(root, LEGACY_NO_DEADLINE)


def deadline_problem(lot, config, root):
    """Why the gate may not start (no max_minutes and not legacy, or caps past it), or None."""
    if "max_minutes" not in config:
        return None if lot in legacy_gates(root) else \
            f"gates/{lot}.toml has no max_minutes and is not listed in {LEGACY_NO_DEADLINE}"
    limit = config["max_minutes"] * 60
    caps = sum(criterion_caps(c.get("command", "")) for c in config["criteria"])
    return None if caps <= limit else \
        f"the timeout caps of gates/{lot}.toml sum to {caps:g} s, past max_minutes = {config['max_minutes']} ({limit:g} s)"


# Rule G-2 (block CI3a, 2026-11-24): a gate whose block changes the protocol specification runs the protocol module's
# tests, whose TestLimitsMatchSpecification reads spec.md §16 (PU1d ran only the touched packages and missed it, fixed
# by 64a16dc). The block's changes are the working tree against its merge-base with main. The gates written before the
# rule are listed, and the list is closed.
SPEC = "docs/protocol/spec.md"
LEGACY_SPEC_TESTS = "gates/legacy-no-spec-tests.txt"
PROTOCOL_TESTS = re.compile(r"TestLimitsMatchSpecification"
                            r"|\bcd\s+(?:\./)?protocol\b.*\bgo\s+test\b.*\./\.\.\."
                            r"|\bgo\s+-C\s+(?:\./)?protocol\s+test\b.*\./\.\.\.")


def listed_gates(root, name):
    path = root / name
    lines = path.read_text().splitlines() if path.exists() else []
    return {line.strip() for line in lines if line.strip() and not line.startswith("#")}


def changed_files(root, ref="main"):
    """Paths the block changes: the working tree against its merge-base with `ref`, untracked files included, or None
    when git cannot tell."""
    try:
        base = subprocess.run(["git", "merge-base", "HEAD", ref], cwd=root, capture_output=True, text=True,
                              check=True).stdout.strip()
        # -z and bytes: raw paths, never git's quoted form of a non-ASCII name (decoded as candidate_digest does).
        names = subprocess.run(["git", "diff", "--name-only", "-z", "--no-renames", base, "--"], cwd=root,
                               capture_output=True, check=True).stdout
        # A gate runs on the uncommitted tree: a block's new files are untracked until the integrator commits (CYC1).
        names += subprocess.run(["git", "ls-files", "-z", "--others", "--exclude-standard"], cwd=root,
                                capture_output=True, check=True).stdout
    except (OSError, subprocess.CalledProcessError):
        return None
    return {os.fsdecode(name) for name in names.split(b"\0") if name}


def spec_tests_problem(lot, config, root):
    """Why the gate may not start (its block changes spec.md and no criterion runs the protocol tests), or None."""
    if lot in listed_gates(root, LEGACY_SPEC_TESTS):
        return None
    files = changed_files(root)
    if files is None:
        return f"cannot tell whether the block changes {SPEC}: git merge-base HEAD main failed"
    if SPEC not in files or any(PROTOCOL_TESTS.search(c.get("command", "")) for c in config["criteria"]):
        return None
    return (f"the block changes {SPEC} but no criterion of gates/{lot}.toml runs the protocol module's tests "
            f"(`cd protocol && … go test ./...` or TestLimitsMatchSpecification); see rule G-2 in scripts/gate.py")


# Rule G-3 (block CA1b, 2026-12-11): a suite `go test` criterion (one without `-run`) takes its packages from
# scripts/gate_pkgs.py or from `./...`, never from a list written by hand: a hand-kept list goes stale silently (NC1's
# fix was in internal/transport/p2p, and the architecture test of internal/transport that parses it ran only on the push
# CI). A criterion that names its test with `-run` keeps its package, since the test it names lives there. The gates
# written before the rule are listed, and the list is closed. A `go test -c` only compiles (FM1b-2a's cross-platform
# check): it runs no test, so a command whose every `go test` has `-c` is no suite.
LEGACY_GATE_PKGS = "gates/legacy-no-gate-pkgs.txt"
GO_TEST = re.compile(r"\bgo\s+(?:-C\s+\S+\s+)?test\b")
NAMED_TEST = re.compile(r"\s-{1,2}(?:test\.)?run[\s=]")
COMPILE_ONLY = re.compile(r"\s-c(?=\s|$)")
DERIVED_PACKAGES = re.compile(r"\./\.\.\.|\bgate_pkgs\.py\b")


# The tokens rule G-3 reads (block GI1, rule GI1-4): an escape, a comment, a quoted literal closed on its line or left
# open, any other character.
SHELL_TOKEN = re.compile(r"""\\.|(?P<comment>(?<![^\s;&|(])#.*)"""
                         r"""|(?P<closed>'[^']*'|"(?:\\.|[^"\\])*")|(?P<open>['"].*)|.""")
EVALUATED = re.compile(r"(?:(?<!\S)-[A-Za-z]*c|\beval)\s*$")  # what precedes a literal a shell reads as a command
# `go test` followed by a word a shell would hand it: a flag, a variable, a template or a package path.
GO_TEST_ARGS = re.compile(GO_TEST.pattern + r"""\s+(?:\\?["']?[-${]|\S*(?:/|\.\.\.))""")


def shell_tokens(text):
    """(text, kind) of each token; kind is "comment", "closed", "open" or None."""
    return [(m[0], m.lastgroup) for m in SHELL_TOKEN.finditer(text)]


def uncommented(text):
    return "".join(token for token, kind in shell_tokens(text) if kind != "comment")


def command_text(command):
    """The command as rule G-3 reads it, line by line, a backslash-newline joined first unless a comment holds it
    (one inside an open literal counts): comments dropped, those of a `-c` or `eval` body too, and each quoted literal
    closed on its line emptied unless `-c` or `eval` precedes it or a `go test` with arguments is inside it (the quotes
    stay: an argument is still a word). An unclosed quote keeps the rest of its line, so the rule fires."""
    lines, pending = [], ""
    for line in command.split("\n"):
        line = pending + line
        tokens = shell_tokens(line)
        commented = any(kind == "comment" or kind == "open" and uncommented(token[1:]) != token[1:]
                        for token, kind in tokens)
        if (len(line) - len(line.rstrip("\\"))) % 2 and not commented:
            pending = line[:-1]
            continue
        pending, kept = "", ""
        for token, kind in tokens:
            if kind == "comment":
                continue
            if kind in ("closed", "open") and EVALUATED.search(kept):
                end = token[0] if kind == "closed" else ""
                kept += token[0] + uncommented(token[1:len(token) - len(end)]) + end
            elif kind == "closed" and not GO_TEST_ARGS.search(token):
                kept += token[0] * 2
            else:
                kept += token
        lines.append(kept)
    return "\n".join(lines + [pending])


def hand_named_suite(command):
    """True when the command runs a `go test` suite (no `-run`, not compile-only) that neither derives nor wildcards
    its packages."""
    command = command_text(command)
    if not GO_TEST.search(command) or NAMED_TEST.search(command) or DERIVED_PACKAGES.search(command):
        return False
    starts = [m.start() for m in GO_TEST.finditer(command)] + [len(command)]
    return not all(COMPILE_ONLY.search(command[a:b]) for a, b in zip(starts, starts[1:]))


def gate_pkgs_problem(lot, config, root):
    """Why the gate may not start (a suite criterion names its packages by hand), or None."""
    if lot in listed_gates(root, LEGACY_GATE_PKGS):
        return None
    for c in config["criteria"]:
        if hand_named_suite(c.get("command", "")):
            return (f"criterion {c['id']} of gates/{lot}.toml runs `go test` over hand-named packages: take them from "
                    f"`scripts/gate_pkgs.py` or use `./...`, or name the test with `-run`; see rule G-3 in scripts/gate.py")
    return None


# Rule G-4 (block CYC1, 2026-12-20): a block that changes code merges only after a green candidate run of ci.yml on its
# exact tree. 7 of 40 GitHub runs were red on main, 4 of the 6 reds since 2026-12-16 showed only in the CI environment,
# and the prose rule (CLAUDE.md « Pièges connus ») was applied by judgement. When a changed file is not exempt
# (`classify` below), one criterion's whole command is the checker on this lot. Gates present in CANDIDATE_RULE_BASE,
# main's head when CYC1 was frozen, predate the rule; the constant is code, so moving it is reviewed like any change.
# G-4 needs nothing beside what gate.sh copies, the merge-base's gate.py and perf/archive.py (CYC1r).
CANDIDATE_RULE_BASE = "76c9301985bb1e4b28ba155c93c0cf289e67bd10"
CANDIDATE_CHECK = "timeout -k 10 180 python3 -I scripts/candidate_run.py {lot}"
# Written after the candidate run and read by no test CI runs (only `inventory`, rerun by pregate before every push):
# the integrator's bookkeeping. Every other path is an input of the run, prose included: commands.test.ts reads
# docs/design/spec.md, the package scripts read CHANGELOG.md (CYC1r; plan « Revision (CYC1r) »). The decision log
# joined in CYC1b: decisions are logged between blocks, and no CI test or tool reads it (grep of 2026-12-20).
BOOKKEEPING = ("PROGRESS.md", "docs/exigences.md", "docs/autonomous-decisions.md")


# Rule G-4's one classifier (block CG6, plan docs/plans/2026-12-22-cg6-evidence-classifier.md, « Rule »). Every caller
# names the owner (one lot, or None) and `gated`, the gate files of the reference tree it compares against; nothing is
# implied. Own: the owner's gate file and its evidence grammar, never other code under gates/<owner>/. Evidence (CG4):
# gates/L.json or a report gates/L/<name>.md, L a NAME whose gate file is in the reference tree; .gitignore tracks only
# these shapes. Code: everything else, another lot's gates/L.toml, gates/guard-overrides.json and gates/inventories/*.toml
# included. CI readers of own files and evidence (lint:mutants, codex_guard_test.py in test:py, gitleaks, syft) are
# deterministic and rerun on the pushed tree by pregate and the pre-push ci:core.


def evidence_of(path):
    """The lot L when path is gates/L.json or gates/L/<name>.md with L a NAME, else None."""
    parts = path.split("/")
    if len(parts) == 2 and parts[0] == "gates" and parts[1].endswith(".json"):
        name = parts[1].removesuffix(".json")
    elif len(parts) == 3 and parts[0] == "gates" and is_report(parts[2]):
        name = parts[1]
    else:
        return None
    return name if NAME.fullmatch(name) else None


def classify(path, owner, gated):
    """« bookkeeping », « own », « evidence » or « code » (CG6): the class of a changed path for `owner` (a lot or None)
    against a reference tree whose gate files `gated(L)` reports (None: no other gate's evidence is exempt)."""
    if path in (LEDGER, *BOOKKEEPING):
        return "bookkeeping"
    lot = evidence_of(path)
    if owner is not None and (path == f"gates/{owner}.toml" or lot == owner):
        return "own"
    if lot is not None and gated is not None and gated(lot):
        return "evidence"
    return "code"


def candidate_problem(lot, config, root):
    """Why the gate may not start (its block changes code and no criterion checks the candidate run), or None."""
    check = CANDIDATE_CHECK.format(lot=lot)
    if any(c.get("command", "").strip() == check for c in config["criteria"]):
        return None
    base = CANDIDATE_RULE_BASE
    git = lambda *a: subprocess.run(["git", *a], cwd=root, capture_output=True, text=True).returncode == 0
    if not git("cat-file", "-e", base + "^{commit}"):
        return f"cannot apply rule G-4: commit {base[:12]} (CANDIDATE_RULE_BASE) is missing; fetch main's full history"
    if git("cat-file", "-e", f"{base}:gates/{lot}.toml"):
        return None
    files = changed_files(root)
    merge = subprocess.run(["git", "merge-base", "HEAD", "main"], cwd=root, capture_output=True, text=True)
    if files is None or merge.returncode:
        return "cannot tell whether the block changes code: git merge-base HEAD main failed (rule G-4)"
    # The reference is the merge-base (CG6, D4): the same verdicts as the working tree, one rule for every caller.
    gated = lambda l: git("cat-file", "-e", f"{merge.stdout.strip()}:gates/{l}.toml")
    code = sorted(f for f in files if classify(f, lot, gated) == "code")
    if not code:
        return None
    return (f"the block changes code ({', '.join(code[:3])}{', …' if len(code) > 3 else ''}) but no criterion of "
            f"gates/{lot}.toml is exactly `{check}`; see rule G-4 in scripts/gate.py")


def process_groups(leader):
    """The process groups of `leader`'s tree: its own and those its descendants made (`timeout` makes one)."""
    table = subprocess.run(["ps", "-A", "-o", "pid=,ppid=,pgid="], capture_output=True, text=True).stdout
    rows = [tuple(map(int, line.split())) for line in table.splitlines() if len(line.split()) == 3]
    tree, groups = {leader}, {leader}
    while grown := {pid for pid, ppid, _ in rows if ppid in tree} - tree:
        tree |= grown
    groups.update(pgid for pid, _, pgid in rows if pid in tree)
    return groups


def signal_groups(groups, sig):
    """Signals each group; returns those still present."""
    alive = set()
    for group in groups:
        try:
            os.killpg(group, sig)
            alive.add(group)
        except ProcessLookupError:
            pass
    return alive


def criterion_env(out, cid, lot):
    """A criterion's environment. INKWELL_FORMAL_NO_CACHE and INKWELL_TEST_NO_CACHE: a gate keeps its own full run of
    every formal model and every test check, never a verdict reused from scripts/verdict_cache.py (blocks CI3b, CI3c)."""
    return dict(os.environ, INKWELL_PERF_OUT=str(out), INKWELL_GATE_CRITERION=cid, INKWELL_GATE_PARENT=lot,
                INKWELL_GATE_PARENT_OUT=str(out), INKWELL_FORMAL_NO_CACHE="1",
                INKWELL_TEST_NO_CACHE="1")


def run_until(command, deadline, extension=None, **kwargs):
    """Runs a criterion's shell command; returns its exit code, or None when the deadline (a clock() value) stopped
    it: SIGTERM to the groups of its tree, SIGKILL KILL_GRACE_SECONDS later. Without a deadline (a legacy gate) it
    runs as before, in the runner's group. `extension`, when given, returns the seconds the deadline moves by so far
    (a rehearsal's heavy.sh slot waits, block FR1); it is read again at least every EXTENSION_POLL_SECONDS."""
    p = subprocess.Popen(command, shell=True, start_new_session=deadline is not None, **kwargs)
    end = (lambda: deadline + extension()) if extension else (lambda: deadline)
    try:
        while True:
            try:
                if deadline is None:
                    return p.wait()
                left = max(0, end() - clock())
                return p.wait(min(left, EXTENSION_POLL_SECONDS) if extension else left)
            except subprocess.TimeoutExpired:
                # The time first (block FR1b): end() never decreases as time passes, so an end() read after the time
                # it is compared to is never early; read before, a clock jump between the reads stops a run early.
                if clock() >= end():
                    break
    except BaseException:
        # Ctrl-C or any error of the runner: in its own session the criterion would outlive the runner.
        if deadline is not None:
            stop_tree(p)
        raise
    stop_tree(p)
    return None


def stop_tree(p):
    """SIGTERM to the groups of p's tree, SIGKILL KILL_GRACE_SECONDS later; reaps p."""
    # Taken before the signal: a dying parent's children are re-parented out of reach.
    groups = signal_groups(process_groups(p.pid), signal.SIGTERM)
    grace = time.monotonic() + KILL_GRACE_SECONDS
    while groups and time.monotonic() < grace:
        p.poll()  # reaps the leader, so a zombie does not hold its group
        time.sleep(0.1)
        groups = signal_groups(groups, 0)
    signal_groups(groups, signal.SIGKILL)
    p.wait()


DEADLINE = "deadline"
EXTENSION_POLL_SECONDS = 1.0


def stop_at_deadline(entries, c, **fields):
    entries.append(dict(id=c["id"], command=c.get("command", ""), status=DEADLINE,
                        problem="stopped or not run: the gate reached its max_minutes", **fields))
    print(c["id"], DEADLINE, flush=True)


def _now():
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def _head(root):
    try:
        return subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=root, text=True,
                                       stderr=subprocess.DEVNULL).strip()
    except (OSError, subprocess.CalledProcessError):
        return None


def read_ledger(root):
    path = root / LEDGER
    return [json.loads(line) for line in path.read_text().splitlines() if line.strip()] if path.exists() else []


def ledger_open(root, gate, cid, obligations):
    """Appends each obligation not already open for the same (lot, gate, criterion): the oldest date is kept."""
    open_keys = {(r["lot"], r["from_gate"], r["criterion"]) for r in read_ledger(root) if "closed_commit" not in r}
    rows = [dict(lot=o["lot"], from_gate=gate, criterion=cid, commit=_head(root), date=_now())
            for o in obligations if (o["lot"], gate, cid) not in open_keys]
    if rows:
        with (root / LEDGER).open("a") as ledger:
            ledger.writelines(json.dumps(r, sort_keys=True) + "\n" for r in rows)


def ledger_close(root, lot):
    """A passing top-level run of `lot` closes its open obligations, recording the closing commit."""
    rows = read_ledger(root)
    closing = [r for r in rows if r["lot"] == lot and "closed_commit" not in r]
    if not closing:
        return
    for r in closing:
        r.update(closed_commit=_head(root), closed_date=_now())
    temporary = (root / LEDGER).with_suffix(".jsonl.tmp")
    temporary.write_text("".join(json.dumps(r, sort_keys=True) + "\n" for r in rows))
    temporary.replace(root / LEDGER)


def deferred_report(root, stream):
    """Lists open obligations; 1 if any is older than OVERDUE_DAYS or the ledger is unreadable (fail closed)."""
    try:
        rows = [r for r in read_ledger(root) if "closed_commit" not in r]
        now = datetime.now(timezone.utc)
        overdue = 0
        for r in rows:
            age = (now - datetime.fromisoformat(r["date"])).total_seconds() / 86400
            overdue += age > OVERDUE_DAYS
            stream.write(f"open {r['lot']}: deferred by {r['from_gate']}/{r['criterion']} at {r['commit']}, "
                         f"{r['date']} ({age:.1f} days){' overdue' if age > OVERDUE_DAYS else ''}\n")
    except (OSError, ValueError, KeyError, TypeError) as exc:
        stream.write(f"unreadable ledger {LEDGER}: {exc}\n")
        return 1
    stream.write(f"{len(rows)} open deferred obligation(s), {overdue} overdue (> {OVERDUE_DAYS} days)\n")
    return int(overdue > 0)


def run(lot, root=ROOT, pins=None, guard=True, resume=False):
    if not NAME.fullmatch(lot):
        raise ValueError("invalid lot name")
    if "INKWELL_GATE_PARENT" in os.environ:
        return defer_nested(lot, root, os.environ["INKWELL_GATE_PARENT"], os.environ.get("INKWELL_GATE_PARENT_OUT", ""))
    sealed = verify(root, pins)
    config = tomllib.loads((root / "gates" / (lot + ".toml")).read_text())
    out = root / "gates" / lot
    if out.is_symlink():
        raise ValueError("gates/" + lot + " must not be a symlink")
    ids = [c["id"] for c in config["criteria"]]
    if len(set(ids)) != len(ids) or any(not NAME.fullmatch(i) for i in ids):
        raise ValueError("invalid or duplicate criterion IDs")
    problem = (candidate_problem(lot, config, root) or deadline_problem(lot, config, root)
               or spec_tests_problem(lot, config, root) or gate_pkgs_problem(lot, config, root)
               or freeze_problem(lot, config, root))
    if problem:
        raise ValueError(problem)
    deadline = clock() + config["max_minutes"] * 60 if "max_minutes" in config else None
    context = resume_context(root)
    if resume:
        # Only intact records and their evidence survive; everything else is stale (never hashed as evidence).
        bodies = {c["id"]: read_record(out, lot, c["id"]) for c in config["criteria"] if "command" in c}
        keep = {str(out.relative_to(root) / RECORDS / (cid + ".json")) for cid, b in bodies.items() if b}
        keep.update(path for b in bodies.values() if b for path in b["evidence"])
        keep_for_resume(root, out, keep)
        reused, rerun = [], {}
    else:
        reset_evidence(out)
    entries = []
    guard_record = None
    if guard:
        log = out / "base-guard.log"
        with log.open("wb") as stream:
            guard_record = dict(base_guard(root, stream), log=str(log.relative_to(root)))
        print("base-guard", guard_record["status"], flush=True)
    # A failing base guard means the gate can no longer pass: stop before the criteria (some run for hours)
    # instead of failing at the end. Each criterion is recorded as not run.
    stop = guard_record is not None and guard_record["status"] == "fail"
    for c in config["criteria"]:
        if stop:
            entries.append(dict(id=c["id"], command=c.get("command", ""), status="fail",
                                problem="not run: the base guard failed (see base-guard.log)"))
            print(c["id"], "fail", "not run: base guard failed", flush=True)
            continue
        if deadline is not None and clock() >= deadline:
            stop_at_deadline(entries, c)
            continue
        if c.get("status") == "deferred":
            problem = deferral_problem(c, lot, root)
            entries.append(dict(c, status="fail", problem=problem) if problem else dict(c))
            print(c["id"], entries[-1]["status"], problem or "", flush=True)
            continue
        if c.get("status", "pass") not in ("pass", "fail"):
            raise ValueError("invalid criterion status")
        # Judged when reached: an earlier re-run may have changed this criterion's inputs or evidence.
        digest = candidate_digest(root, lot)
        if resume:
            body = bodies.get(c["id"])
            problem = resume_problem(root, body, c, digest, context)
            if problem is None:
                entries.append(dict(body["entry"], resumed=True))
                reused.append(c["id"])
                print(c["id"], entries[-1]["status"], "resumed", flush=True)
                continue
            rerun[c["id"]] = problem
            discard(root, out, c["id"], body)
        log = out / (c["id"] + ".log")
        before = snapshot(root, out)
        start = time.monotonic()
        with log.open("wb") as stream:
            code = run_until(c["command"], deadline, cwd=root, stdout=stream, stderr=subprocess.STDOUT,
                             env=criterion_env(out, c["id"], lot))
        if code is None:
            # Interrupted: no record, as for any interrupted criterion; the rest is not run.
            stop_at_deadline(entries, c, log=str(log.relative_to(root)), duration_seconds=time.monotonic()-start)
            continue
        entry = dict(id=c["id"], command=c["command"], status="pass" if code == 0 and c.get("status") != "fail" else "fail",
                     exit_code=code, duration_seconds=time.monotonic()-start,
                     log=str(log.relative_to(root)))
        # scripts/heavy.sh --exclusive records each isolated measurement step.
        records = [r for r in exclusive_records(out) if r["criterion"] == c["id"]]
        if records:
            entry["exclusive"] = all(r["exclusive"] for r in records)
            entry["exclusive_steps"] = records
        if unlocked_measurement(c, records, code):
            entry.update(status="fail", problem=UNLOCKED)
        # The criterion keeps its own commands' status; a chained gate is an obligation, never a pass for that lot.
        obligations, problem = take_nested(root, lot, out)
        if obligations:
            entry["deferred_obligations"] = obligations
            ledger_open(root, lot, c["id"], obligations)
        if problem:
            entry.update(status="fail", problem="; ".join(filter(None, (entry.get("problem"), problem))))
        entries.append(entry)
        if digest is not None:
            after = snapshot(root, out)
            evidence = {path: sha for path, sha in after.items() if before.get(path) != sha}
            evidence[str(log.relative_to(root))] = after[str(log.relative_to(root))]
            write_record(out, dict(lot=lot, id=c["id"], criterion=c, entry=entry, evidence=evidence, digest=digest,
                                   **context))
        print(c["id"], entry["status"], entry.get("problem", ""), flush=True)
    if verify(root, pins) != sealed:
        raise ValueError("gate modified immutable archive")
    files = list(out.rglob("*"))
    for pattern in config.get("raw_results", []):
        files.extend(root.glob(pattern))
    hashes = {str(p.relative_to(root)): hashlib.sha256(p.read_bytes()).hexdigest()
              for p in sorted(set(files)) if p.is_file()}
    failed = any(e["status"] in ("fail", DEADLINE) for e in entries) or (guard_record or {}).get("status") == "fail"
    manifest = dict(lot=lot, criteria=entries, versions=context["tools"], sha256=hashes,
        status="fail" if failed else "pass",
        deferrals=[e for e in entries if e["status"] == "deferred"],
        known_failures=config.get("known_failures", []),
        # Chained gates that were not run (rule 6): each runs on its own when needed.
        deferred_obligations=[dict(o, criterion=e["id"]) for e in entries for o in e.get("deferred_obligations", [])])
    if guard_record:
        manifest["base_guard"] = guard_record
    if resume:
        manifest["resume"] = {"reused": reused, "rerun": rerun}
    manifest["runner"] = {"source": os.environ.get("INKWELL_GATE_RUNNER", "direct: " + str(pathlib.Path(__file__))),
                          "sha256": hashlib.sha256(pathlib.Path(__file__).read_bytes()).hexdigest()}
    overrides = root / OVERRIDES
    # Reviewed overrides are part of the evidence, shown in full.
    manifest["guard_overrides"] = json.loads(overrides.read_text())["overrides"] if overrides.exists() else []
    for pattern in config.get("measurement_reports", []):
        report = root / pattern
        manifest.setdefault("measurements", []).append(
            json.loads(report.read_text()) if report.exists() else
            {"status": "unavailable", "reason": "measurement command did not produce " + pattern})
    target = root / "gates" / (lot + ".json")
    temporary = target.with_suffix(".json.tmp")
    temporary.write_text(json.dumps(manifest, indent=2) + "\n")
    temporary.replace(target)
    if not failed:
        ledger_close(root, lot)
    return int(failed)


# Rule G-5 (block FR1, docs/plans/2026-12-21-fr1-freeze-rehearsal.md § 4): a gate is frozen only after the tool
# rehearsed it. The record gates/<lot>/REHEARSAL.md binds the freeze delta D (path -> mode and blob of what the freeze
# commit adds or changes, bookkeeping and own evidence out, gates/<lot>.toml in) to per-criterion results: logs in the git common
# directory, each ending with a trailer the runner appends. G-5 recomputes the verdict from those logs; the record's own
# statuses are never read. It refuses mistakes (a hand-typed record without logs, an edited log, a record copied from
# another freeze delta, a green status over a red log); a forgery written on purpose by a script (logs with valid
# trailers and keys) is outside the trust boundary, like editing this file or `--no-verify` (plan § 4.9).
# Gates present in FREEZE_RULE_BASE predate the rule: FR1's freeze commit as it lands on main; a block frozen on a
# branch before that rehearses with `--rehearse --at <its freeze commit>` (PROGRESS.md).
FREEZE_RULE_BASE = "5cab81e984e02ca1126c183240b2f16c12bddbde"
REHEARSAL = "REHEARSAL.md"
REHEARSE_DIR = "inkwell-rehearse"
# Git-ignored inputs copied from the block worktree into the base tree; nothing is linked, so the base half never
# writes into the worktree (review 2, finding 1).
REHEARSE_INPUTS = ("mise.local.toml",)
# Set-up steps of the base tree: (file that triggers it, directory, command). The base tree holds what
# scripts/worktree-prepare.sh makes in every worktree a gate runs in, by the same tasks (block FR1c,
# docs/plans/2026-12-22-fr1c-rehearsal-sidecars.md; scripts/gate_rehearse_prepare_test.py keeps the two lists equal).
# The frontend is installed from the pnpm store into the base tree itself (0.5 s measured on 2026-12-21), offline: a
# store miss is a set-up problem, never a download that would bypass fe:install's age gate (review 3, finding 3). The
# sidecars are built from the user download cache and verified against the base tree's own pins (14 s measured on
# 2026-12-22); the bindings are generated from its Go code (2.3 s).
REHEARSE_SETUP = (("frontend/pnpm-lock.yaml", "frontend", "mise x -- pnpm install --frozen-lockfile --offline"),
                  ("internal/sidecar/manifest.json", ".", "mise run sidecar:fetch"),
                  ("cmd/inkwell/main.go", ".", "mise run fe:bindings"))
EXPECTS = ("pass", "red", "after-candidate")
WITNESS_FLOOR_SECONDS = 600
CAP_MARGIN = 1.5
KILLED_EXITS = (124, 137)
NOT_RUNNABLE_EXITS = (126, 127)
HARNESS = re.compile(r"^Traceback \(most recent call last\)|No such file or directory|command not found", re.M)
TRAILER = "rehearse-trailer"
TRAILER_LINE = re.compile(r"rehearse-trailer key=([0-9a-f]{64}) phase=(base|witness) id=(\S+) exit=(-?\d+|deadline) "
                          r"seconds=(\d+(?:\.\d+)?) waited=(\d+(?:\.\d+)?) cap=(\d+(?:\.\d+)?) problem=(.*)")
# The file each criterion run gets for heavy.sh's slot waits (scripts/heavy.sh, report_wait): outside the tree, written
# by the outermost heavy.sh only, never read from the criterion's output. Honest for a criterion that is not written on
# purpose to forge it (the trust boundary of plan § 4.9; plan § 4.6).
WAIT_FILE_ENV = "INKWELL_HEAVY_WAIT_FILE"
# A phase whose slot waits pass max_minutes stops on this set-up problem (plan § 4.5.4), never a criterion finding.
STARVED = "slot-starved"
# Checks of the witness tree, run before any criterion, logged and recomputed like criteria; a failed one stops the
# rehearsal there (block GI1, rule GI1-8).
DELTA_CHECK, GUARD_CHECK = "freeze-delta", "gate-guard"
# GI1-10: `lint:yaml` of mise.toml, inside the tool every freeze runs. Its result is recorded apart (`yaml_lint`), so
# that a runner predating it (gate.sh runs the merge-base's) still reads the record, and a record without it stands.
YAML_CHECK = "yaml-lint"
LOGGED_CHECKS = (DELTA_CHECK, GUARD_CHECK, YAML_CHECK)
YAML_LINT_PATHS = (".golangci.yml", ".github/workflows")
PRUNE_DAYS = 30


def _git(root, *args, **kwargs):
    return subprocess.run(["git", *args], cwd=root, capture_output=True, check=True, **kwargs).stdout


def freeze_delta(root, lot, at=None):
    """The freeze delta D: {path: "<mode> <blob>" or "deleted"}, from the index against HEAD, or from commit `at`
    against its parent; every path `classify` puts in bookkeeping or the lot's own evidence is out, gates/<lot>.toml in."""
    raw = _git(root, "diff-tree", "-r", "-z", "--no-renames", at + "^", at) if at else \
        _git(root, "diff-index", "--cached", "-z", "--no-renames", "HEAD")
    fields = raw.split(b"\0")
    delta = {}
    for meta, name in zip(fields[0::2], fields[1::2]):
        _, mode, _, blob, status = meta.decode().lstrip(":").split()
        path = os.fsdecode(name)
        if path == f"gates/{lot}.toml" or classify(path, lot, None) == "code":
            delta[path] = "deleted" if status == "D" else f"{mode} {blob}"
    return delta


def freeze_commit(root, lot):
    """The commit of HEAD's history that added gates/<lot>.toml, or None (not committed yet)."""
    try:
        found = _git(root, "log", "--diff-filter=A", "--format=%H", "-1", "HEAD", "--", f"gates/{lot}.toml", text=True)
    except (OSError, subprocess.CalledProcessError):
        return None
    return found.strip() or None


def delta_sha(delta):
    return hashlib.sha256(_canonical(delta)).hexdigest()


def staged_commit(root, base, delta):
    """The commit B + D (parent B), written without a ref; deterministic for the same B and D."""
    with tempfile.TemporaryDirectory(prefix="rehearse-index-") as scratch:
        env = dict(os.environ, GIT_INDEX_FILE=str(pathlib.Path(scratch) / "index"),
                   GIT_AUTHOR_NAME="gate.py", GIT_AUTHOR_EMAIL="gate@localhost", GIT_AUTHOR_DATE="@0 +0000",
                   GIT_COMMITTER_NAME="gate.py", GIT_COMMITTER_EMAIL="gate@localhost", GIT_COMMITTER_DATE="@0 +0000")
        _git(root, "read-tree", base, env=env)
        info = b"".join((f"0 {'0' * 40}\t" if v == "deleted" else "{} {}\t".format(*v.split())).encode()
                        + os.fsencode(p) + b"\0" for p, v in sorted(delta.items()))
        _git(root, "update-index", "-z", "--index-info", input=info, env=env)
        tree = _git(root, "write-tree", env=env, text=True).strip()
        return _git(root, "commit-tree", tree, "-p", base, "-m", "freeze rehearsal (no ref)", env=env,
                    text=True).strip()


# A build tag a criterion passes (`-tags x`, `-tags=x`, `"-tags=x"` in a Python list; several joined by commas).
GUARD_TAGS = re.compile(r"-tags[= ]([\w,]+)")


def freeze_guard_tags(lot, config):
    """The freeze guards of a lot (block FR1d): the build tags its criteria's commands name with `-tags` that are the
    lot's own, its id in lower case without hyphens and a suffix (`rdv2spec`; `fm1b4j5spec` for FM1b-4j5). A spec test
    that needs code not written yet is frozen behind `//go:build <guard>`, so main still builds and tests; the gate runs
    it with the tag, the implementation drops the line. « Own » is a prefix test: a lot whose id prefixes another's
    (RDV, RDV2) reads that one's tags too, which only its own reviewed gate and delta could use."""
    own = lot.lower().replace("-", "")
    return {tag for c in config.get("criteria", []) for m in GUARD_TAGS.finditer(c.get("command", ""))
            for tag in m[1].split(",") if tag.startswith(own) and tag != own}


def guard_dropped(root, path, value, now, guards):
    """Whether the witness's D path is its frozen content without exactly its first line `//go:build <guard>` and the
    blank line after it (Go: a constraint precedes the package clause and is followed by a blank line), mode unchanged:
    the one change a witness may make to a frozen file (block FR1d)."""
    if not path.endswith("_test.go") or now.split()[0] != value.split()[0]:  # also refuses deleted, missing, present
        return False
    frozen, work = _git(root, "cat-file", "blob", value.split()[1]), (root / path).read_bytes()
    return any(frozen == f"//go:build {guard}\n\n".encode() + work for guard in guards)


def witness_delta_problems(root, delta, guards=frozenset()):
    """The D paths whose mode or content differs in the working tree, but for a freeze guard dropped (guard_dropped)."""
    present = [p for p, v in delta.items() if v != "deleted" and (root / p).is_file() and not (root / p).is_symlink()]
    blobs = dict(zip(present, _git(root, "hash-object", "--stdin-paths", input="\n".join(present) + "\n",
                                   text=True).split())) if present else {}
    problems = []
    for path, value in sorted(delta.items()):
        file = root / path
        if value == "deleted":
            now = "deleted" if not file.exists() and not file.is_symlink() else "present"
        elif path not in blobs:
            now = "missing"
        else:
            now = f"{'100755' if file.stat().st_mode & 0o100 else '100644'} {blobs[path]}"
        if now != value and not guard_dropped(root, path, value, now, guards):
            problems.append(f"{path}: {now} in the witness, {value} in the freeze delta")
    return problems


def rehearse_root(root):
    """<git common dir>/inkwell-rehearse: every lot's rehearsal logs."""
    common = _git(root, "rev-parse", "--git-common-dir", text=True).strip()
    return (root / common).resolve() / REHEARSE_DIR


def rehearse_logs(root, lot):
    return rehearse_root(root) / lot


def rehearse_tree(root, lot):
    """The base tree: on disk, outside every worktree and repository (mise reads parent directories' config)."""
    cache = os.environ.get("XDG_CACHE_HOME") or str(pathlib.Path.home() / ".cache")
    repo = hashlib.sha256(str(rehearse_root(root)).encode()).hexdigest()[:12]
    return pathlib.Path(cache) / "inkwell" / "rehearse" / repo / lot / "base"


def build_base_tree(root, dest, refs, commit, stream, setup=True):
    """A scratch checkout of `commit` (B + D) with `refs` ({ref: commit}, main and origin/main) pinned; with `setup`,
    REHEARSE_SETUP runs there. Returns the set-up problems."""
    if dest.exists():
        shutil.rmtree(dest)
    dest.parent.mkdir(parents=True, exist_ok=True)
    _git(root, "clone", "-q", "--shared", "--no-checkout", str(root), str(dest))
    for ref, target in refs.items():
        _git(dest, "update-ref", ref, target)
    _git(dest, "update-ref", "--no-deref", "HEAD", commit)
    _git(dest, "read-tree", "HEAD")
    archive = subprocess.Popen(["git", "archive", commit], cwd=root, stdout=subprocess.PIPE)
    subprocess.run(["tar", "-x", "-C", str(dest)], stdin=archive.stdout, check=True)
    archive.stdout.close()
    if archive.wait():
        raise ValueError(f"git archive {commit} failed")
    subprocess.run(["git", "update-index", "-q", "--refresh"], cwd=dest, capture_output=True)
    for name in REHEARSE_INPUTS:
        if (root / name).is_file():
            shutil.copy2(root / name, dest / name)
    problems = []
    env = dict(os.environ, MISE_TRUSTED_CONFIG_PATHS=str(dest))
    for trigger, where, command in REHEARSE_SETUP if setup else ():
        if (dest / trigger).is_file():
            stream.flush()
            if subprocess.run(command, shell=True, cwd=dest / where, env=env, stdout=stream,
                              stderr=subprocess.STDOUT).returncode:
                problems.append(f"base tree set-up failed: {command} (in {where})")
    return problems


def witness_obligation(c):
    """none (after-candidate, exclusive: the base half measures it), deferred, or required."""
    if c.get("expect") == "after-candidate" or c.get("exclusive"):
        return "none"
    return "deferred" if c.get("witness") == "deferred" else "required"


def rehearse_keys(lot, config, delta, context, witness_digest):
    """{(phase, id): key}: SHA-256 of the phase, the criterion's id and command, D without the toml, the runner, the
    tools and the INKWELL_* environment (resume_context), and for the witness its candidate digest."""
    shared = dict(delta=delta_sha({p: v for p, v in delta.items() if p != f"gates/{lot}.toml"}), **context)
    key = lambda phase, cid, command: hashlib.sha256(_canonical(dict(
        shared, phase=phase, id=cid, command=hashlib.sha256(command.encode()).hexdigest(),
        witness=witness_digest if phase == "witness" else None))).hexdigest()
    keys = {("witness", check): key("witness", check, check) for check in LOGGED_CHECKS}
    for c in config["criteria"]:
        if "command" in c:
            keys[("base", c["id"])] = key("base", c["id"], c["command"])
            if witness_obligation(c) == "required":
                keys[("witness", c["id"])] = key("witness", c["id"], c["command"])
    return keys


def read_log(path):
    """(body, trailer) of a result log; trailer None when the last line is not a runner trailer."""
    text = path.read_bytes().decode("utf-8", "replace")
    body, _, last = text.rstrip("\n").rpartition("\n")
    m = TRAILER_LINE.fullmatch(last)
    if not m:
        return text, None
    key, phase, cid, code, seconds, waited, cap, problem = m.groups()
    return body, dict(key=key, phase=phase, id=cid, exit=code if code == "deadline" else int(code),
                      seconds=float(seconds), waited=float(waited), cap=float(cap),
                      problem=None if problem == "-" else problem)


def read_wait(path):
    """Seconds a run spent waiting for heavy slots so far, from its wait file: each outermost heavy.sh writes
    `queued <pid> <epoch µs>`, then `<pid> <seconds>`; a wait still open counts up to now. Concurrent waits overlap, so
    the union of the intervals is credited, never their sum. 0 without a file."""
    try:
        lines = path.read_text().splitlines()
    except OSError:
        return 0.0
    began, spans = {}, []
    for line in lines:
        if m := re.fullmatch(r"queued (\d+) (\d+)", line):
            began[m[1]] = int(m[2]) / 1e6
        elif (m := re.fullmatch(r"(\d+) (\d+(?:\.\d+)?)", line)) and m[1] in began:
            start = began.pop(m[1])
            spans.append((start, start + float(m[2])))
    now = wall()
    spans += [(start, max(start, now)) for start in began.values()]
    total, reach = 0.0, float("-inf")
    for start, end in sorted(spans):
        total += max(0.0, end - max(start, reach))
        reach = max(reach, end)
    return total


def write_result(path, key, phase, cid, run, cap):
    """Runs `run(stream, wait_file)` -> (exit or "deadline", problem) into path, with a fresh wait file beside it, then
    appends the trailer (the waits read from that file); atomic."""
    temporary, wait = path.with_suffix(".tmp"), path.with_suffix(".wait")
    wait.unlink(missing_ok=True)
    start = clock()
    with temporary.open("wb") as stream:
        code, problem = run(stream, wait)
    seconds = clock() - start
    body = temporary.read_bytes()
    waited = read_wait(wait)
    wait.unlink(missing_ok=True)
    with temporary.open("ab") as stream:
        if body and not body.endswith(b"\n"):
            stream.write(b"\n")
        stream.write(f"{TRAILER} key={key} phase={phase} id={cid} exit={code} seconds={seconds:.1f} "
                     f"waited={waited:.1f} cap={cap:g} "
                     f"problem={(problem or '-').replace(chr(10), ' ')}\n".encode())
    temporary.replace(path)


def execute(c, tree, lot, deadline, stream, wait, credit=float("inf")):
    """Runs criterion c in tree as run() does, heavy.sh writing its slot waits to `wait`, which also move the
    deadline, by `credit` seconds at most; (exit or "deadline", runner problem or None)."""
    out = tree / "gates" / lot
    env = dict(criterion_env(out, c["id"], lot), MISE_TRUSTED_CONFIG_PATHS=str(tree), **{WAIT_FILE_ENV: str(wait)})
    code = run_until(c["command"], deadline, extension=lambda: min(read_wait(wait), credit), cwd=tree, stdout=stream,
                     stderr=subprocess.STDOUT, env=env)
    records = [r for r in exclusive_records(out) if r["criterion"] == c["id"]]
    take_nested(tree, lot, out)
    return ("deadline" if code is None else code), UNLOCKED if unlocked_measurement(c, records, code) else None


HEAVY_TIMEOUT = re.compile(r"heavy\.sh\s+(?:--exclusive\s+)?--timeout\s+(?:-k\s+\S+\s+)?\d+(?:\.\d+)?[smhd]?(?=\s)")


def queue_free(command):
    """True when every cap of the command is heavy.sh's own `--timeout` (`heavy.sh [--exclusive] --timeout`), which
    starts once the slot is held: its run time leaves out the slot wait. An outer `timeout N … heavy.sh`, or another
    tool's `--timeout`, counts the wait, and so does the check."""
    caps = len(CAP.findall(command))
    return caps > 0 and caps == len(HEAVY_TIMEOUT.findall(command))


def excerpt(body, lines=3):
    """The last non-empty lines of a log, for a finding a person reads."""
    return " | ".join([line for line in body.splitlines() if line.strip()][-lines:])[-400:]


def rehearse_phase(phase, lot, config, tree, keys, logs, stream, wanted, prepare=lambda: None):
    """Runs the phase's criteria in gate order, fail-independent; a result is reused while it has no finding and it
    and every earlier one of the phase kept their key (an earlier criterion's output may feed a later one); `prepare`
    runs before the first criterion that is not reused. The phase deadline (max_minutes) counts work only, as the
    caps do: it starts once `prepare` is done, less the work of the reused results, and moves by the heavy.sh slot
    waits of its runs, up to max_minutes of waits in all: past that the phase stops on a set-up problem (slot-starved),
    a result never reused. Returns {id: reused?}."""
    out = tree / "gates" / lot
    budget = config["max_minutes"] * 60 if "max_minutes" in config else None
    fresh, done, start, used, waited = True, {}, None, 0.0, 0.0
    for c in config["criteria"]:
        if "command" not in c or not wanted(c):
            continue
        key = keys[(phase, c["id"])]
        log = logs / (key + ".log")
        body, trailer = read_log(log) if log.is_file() else ("", None)
        if fresh and (trailer or {}).get("key") == key and not result_findings(c, trailer, body):
            done[c["id"]] = True
            used += trailer["seconds"] - trailer["waited"]
            stream.write(f"{phase} {c['id']} reused\n")
            continue
        if fresh:
            prepare()
            reset_evidence(out)
            start = None if budget is None else clock() + budget - used
        fresh = False
        deadline = None if start is None else start + waited
        credit = float("inf") if budget is None else budget - waited
        write_result(log, key, phase, c["id"], lambda s, w: starved(
            execute(c, tree, lot, deadline, s, w, credit), waited + read_wait(w), budget), criterion_caps(c["command"]))
        trailer = read_log(log)[1]
        waited += trailer["waited"]
        done[c["id"]] = False
        stream.write(f"{phase} {c['id']} exit {trailer['exit']}\n")
        if (trailer["problem"] or "").startswith(STARVED):
            stream.write(f"{phase}: {trailer['problem']}, the phase stops; rehearse again\n")
            break
    return done


def starved(result, waited, budget):
    """The run's (exit, problem), the problem replaced by slot starvation once the phase's waits pass its budget."""
    if budget is not None and waited > budget:
        return result[0], f"{STARVED}: waited {waited:.1f} s for a heavy slot"
    return result


def usable_reason(c):
    """The criterion's red_because when it is a regex that does not match the empty string, else None."""
    try:
        reason = c.get("red_because", "")
        return reason if re.search(reason, "") is None else None
    except re.error:
        return None


def result_findings(c, r, body):
    """The findings one result carries on its own (its phase's expectation, the runner problem, the slot wait, the
    cap): a result with any is never reused."""
    cid, expect, caps, code = c["id"], c.get("expect"), criterion_caps(c["command"]), r["exit"]
    if (r["problem"] or "").startswith(STARVED):
        return [f"set-up ({r['phase']}, at {cid}): {r['problem']}; rehearse again"]
    findings = []
    if r["phase"] == "base":
        killed = code == "deadline" or code in KILLED_EXITS
        reason = usable_reason(c)
        if r["problem"]:
            findings.append(f"{cid}: runner problem on the base: {r['problem']}")
        if expect == "pass" and code != 0:
            findings.append(f"{cid}: expected pass, exit {code} on the base")
        elif expect == "red" and code == 0:
            findings.append(f"{cid}: expected red, green on the base")
        elif expect == "red" and killed:
            findings.append(f"{cid}: expected red, killed at its cap on the base (exit {code})")
        elif expect == "red" and reason is not None and not re.search(reason, body, re.M):
            findings.append(f"{cid}: red on the base, but its log does not match red_because {reason!r}")
        elif expect == "after-candidate" and (killed or code in NOT_RUNNABLE_EXITS or HARNESS.search(body)):
            findings.append(f"{cid}: not executable on the base (exit {code})")
    elif code != 0 or r["problem"]:
        findings.append(f"{cid}: required on the witness, exit {code}: {excerpt(body)}")
    if r["waited"] > r["seconds"]:
        findings.append(f"{cid}: a slot wait of {r['waited']:.1f} s recorded for a {r['seconds']:.1f} s run on the "
                        f"{r['phase']}")
    if code == 0 and not r["problem"]:
        run_time = r["seconds"] - (r["waited"] if queue_free(c["command"]) else 0)
        if caps and run_time > caps / CAP_MARGIN:
            findings.append(f"{cid}: green in {run_time:.1f} s on the {r['phase']}, past cap / {CAP_MARGIN} "
                            f"({caps:g} s)")
    return findings


def rehearsal_findings(lot, config, results, bodies, review, toml_sha):
    """(findings, notes) recomputed from the trailers and log bodies, keyed (phase, id); never from a record."""
    findings, notes = [], []
    # A starved phase stopped: its criteria not run are covered by its set-up problem, not reported one by one.
    stopped = {r["phase"] for r in results.values() if (r["problem"] or "").startswith(STARVED)}
    failed = False
    for check in LOGGED_CHECKS:
        r = results.get(("witness", check))
        if r is None and check == YAML_CHECK:
            continue
        if r is None or r["exit"] != 0:
            failed |= r is not None
            # Whole lines: a guard's finding starts with the id its override needs (GI1-9).
            lines = [line for line in bodies.get(("witness", check), "").splitlines()
                     if line.strip() and not line.startswith("OVERRIDE ")]
            findings.append(f"witness: {check} {'not run' if r is None else 'failed'} ({chr(10).join(lines)})")
    if failed:  # no criterion was run (GI1-8)
        return findings, notes
    for c in config["criteria"]:
        cid, expect = c["id"], c.get("expect")
        if "command" not in c:
            continue
        caps = criterion_caps(c["command"])
        if expect not in EXPECTS:
            findings.append(f"{cid}: expect must be one of {', '.join(EXPECTS)}")
            continue
        reason = c.get("red_because", "")
        if expect == "red":
            try:
                if re.search(reason, "") is not None:
                    findings.append(f"{cid}: red_because {reason!r} matches the empty string")
            except re.error as exc:
                findings.append(f"{cid}: red_because is not a regex: {exc}")
        base, body = results.get(("base", cid)), bodies.get(("base", cid), "")
        if base is None:
            findings += [] if "base" in stopped else [f"{cid}: not rehearsed on the base"]
        else:
            findings += result_findings(c, base, body)
            if expect == "red" and (base["exit"] in NOT_RUNNABLE_EXITS or HARNESS.search(body)):
                notes.append(f"{cid}: harness error class in a red base log, for review")
        obligation, witness = witness_obligation(c), results.get(("witness", cid))
        if c.get("witness", "required") not in ("required", "deferred"):
            findings.append(f"{cid}: witness must be required or deferred")
        if obligation == "deferred":
            if caps <= WITNESS_FLOOR_SECONDS:
                findings.append(f"{cid}: deferred from the witness with caps of {caps:g} s <= {WITNESS_FLOOR_SECONDS} s")
            if not c.get("witness_reason", "").strip():
                findings.append(f"{cid}: deferred from the witness without a witness_reason")
            if toml_sha[:12] not in review or not re.search(rf"(?<![\w-]){re.escape(cid)}(?![\w-])", review):
                findings.append(f"{cid}: deferred, but gates/{lot}/REVIEW.md does not name it with the toml's "
                                f"SHA-256 prefix {toml_sha[:12]}")
        if obligation == "required" and witness is not None:
            findings += result_findings(c, witness, bodies.get(("witness", cid), ""))
        elif obligation == "required" and "witness" not in stopped:
            findings.append(f"{cid}: required on the witness, not run")
        green = [r for r in (base, witness) if r and r["exit"] == 0 and not r["problem"]]
        if not green and expect != "after-candidate":
            notes.append(f"{cid}: unmeasured (green in neither half)")
    return findings, notes


def write_rehearsal(path, record):
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_suffix(".md.tmp")
    temporary.write_text(f"# {record['lot']}: freeze rehearsal\n\nGenerated by `scripts/gate.py --rehearse "
                         f"{record['lot']}`; rule G-5 recomputes it from the logs, never edit it.\n\n```json rehearsal\n"
                         + json.dumps(record, indent=2, sort_keys=True) + "\n```\n")
    temporary.replace(path)


def read_rehearsal(path):
    try:
        m = re.search(r"^```json rehearsal\n(.*?)^```", path.read_text(), re.M | re.S)
        record = json.loads(m[1]) if m else None
    except (OSError, ValueError):
        return None
    keys = {"schema", "lot", "base", "delta", "toml_sha256", "context", "witness_digest", "results"}
    return record if isinstance(record, dict) and keys <= set(record) and record["schema"] == 1 else None


def toml_sha(root, lot):
    return hashlib.sha256((root / "gates" / f"{lot}.toml").read_bytes()).hexdigest()


def recompute(lot, config, root, record):
    """(findings, notes) recomputed from the logs a record names, or (problem, None) when a log is missing, changed,
    or carries a key that does not recompute from the record's inputs and the current toml."""
    logs = rehearse_logs(root, lot)
    keys = rehearse_keys(lot, config, record["delta"], record["context"], record["witness_digest"])
    results, bodies = {}, {}
    for r in record["results"] + ([record["yaml_lint"]] if "yaml_lint" in record else []):
        log = logs / f"{r['key']}.log"
        if not log.is_file():
            return f"rehearsal log {log.name} is missing: rehearse again (gate.py --rehearse {lot})", None
        if hashlib.sha256(log.read_bytes()).hexdigest() != r["log_sha256"]:
            return f"rehearsal log {log.name} changed after the rehearsal", None
        body, trailer = read_log(log)
        where = (r["phase"], r["id"])
        if trailer is None or trailer["key"] != r["key"] or (trailer["phase"], trailer["id"]) != where \
                or keys.get(where) != r["key"]:
            return f"rehearsal result {r['phase']}/{r['id']}: its key does not recompute from the record and gate", None
        results[where], bodies[where] = trailer, body
    review = root / "gates" / lot / "REVIEW.md"
    return rehearsal_findings(lot, config, results, bodies, review.read_text() if review.is_file() else "",
                              toml_sha(root, lot))


def freeze_problem(lot, config, root, logs=True):
    """Why the gate may not start (rule G-5: no rehearsal of this freeze delta, or one with findings), or None.
    Without logs (pregate's clean copy) only the record's shape, D and the toml's SHA-256 are checked."""
    git = lambda *a: subprocess.run(["git", *a], cwd=root, capture_output=True).returncode == 0
    if not git("cat-file", "-e", FREEZE_RULE_BASE + "^{commit}"):
        return f"cannot apply rule G-5: commit {FREEZE_RULE_BASE[:12]} (FREEZE_RULE_BASE) is missing; fetch main"
    if git("cat-file", "-e", f"{FREEZE_RULE_BASE}:gates/{lot}.toml"):
        return None
    record = read_rehearsal(root / "gates" / lot / REHEARSAL)
    if record is None or record["lot"] != lot:
        return (f"gates/{lot}/{REHEARSAL} is missing or unreadable: rehearse the gate before freezing it "
                f"(python3 scripts/gate.py --rehearse {lot}); see rule G-5 in scripts/gate.py")
    try:
        delta = freeze_delta(root, lot, freeze_commit(root, lot))
    except (OSError, subprocess.CalledProcessError) as exc:
        return f"cannot read the freeze delta of {lot}: {exc}"
    if delta != record["delta"]:
        changed = sorted(p for p in delta.keys() | record["delta"].keys() if delta.get(p) != record["delta"].get(p))
        return f"the freeze delta changed since the rehearsal ({', '.join(changed[:3])}): rehearse again"
    if toml_sha(root, lot) != record["toml_sha256"]:
        return f"gates/{lot}.toml changed since the rehearsal: rehearse again"
    if not logs:
        return None
    findings, _ = recompute(lot, config, root, record)
    if isinstance(findings, str):
        return findings
    return f"the rehearsal of {lot} has findings: {'; '.join(findings)}" if findings else None


def preflight_problems(lot, config, root):
    """G-1..G-4 as run() applies them (names looked up at call time)."""
    return [p for p in (rule(lot, config, root) for rule in (
        candidate_problem, deadline_problem, spec_tests_problem, gate_pkgs_problem)) if p]


def rehearse(lot, root=ROOT, at=None, stream=sys.stdout):
    """Rehearses gates/<lot>.toml (plan § 4.5): preflight, the logged checks of the worktree, then, if they pass, the
    base half on B + D outside the worktree and the witness half in the worktree; verdict, record. Returns 1 on any
    finding."""
    if not NAME.fullmatch(lot):
        raise ValueError("invalid lot name")
    config = tomllib.loads((root / "gates" / f"{lot}.toml").read_text())
    preflight = preflight_problems(lot, config, root)
    commit = _git(root, "rev-parse", at + "^{commit}", text=True).strip() if at else None
    base = _git(root, "rev-parse", (commit + "^") if commit else "HEAD", text=True).strip()
    delta = freeze_delta(root, lot, commit)
    if f"gates/{lot}.toml" not in delta:
        raise ValueError(f"gates/{lot}.toml is not in the freeze delta: stage the freeze set (git add) first")
    freeze = staged_commit(root, base, delta)
    context = resume_context(root)
    # The toml is out of the witness digest as out of D's key part: each key carries its own command.
    skip = (f"gates/{lot}/{REHEARSAL}", f"gates/{lot}.toml")
    witness_digest = candidate_digest(root, lot, skip)
    keys = rehearse_keys(lot, config, delta, context, witness_digest)
    logs = rehearse_logs(root, lot)
    logs.mkdir(parents=True, exist_ok=True)
    tree = rehearse_tree(root, lot)
    stream.write(f"base B {base[:12]}, B + D {freeze[:12]}, tree {tree}\n")
    stream.flush()

    def prepare():
        with (logs / "base-tree.log").open("wb") as setup:
            preflight.extend(build_base_tree(root, tree, {"refs/heads/main": base, "refs/remotes/origin/main": base},
                                             freeze, setup))

    def delta_check(s, wait):
        problems = witness_delta_problems(root, delta, freeze_guard_tags(lot, config))
        s.write("".join(p + "\n" for p in problems).encode())
        return int(bool(problems)), None

    def guard_check(s, wait):
        return base_guard(root, s, base=freeze).get("exit_code", 1), None

    def yaml_check(s, wait):
        paths = [p for p in YAML_LINT_PATHS if (root / p).exists()]
        if not paths:
            return 0, None
        tool = shutil.which("yamlfmt")
        if tool is None:
            s.write(b"yamlfmt is not on PATH (mise install)\n")
            return 1, None
        s.flush()
        return subprocess.run([tool, "-lint", *paths], cwd=root, stdout=s, stderr=subprocess.STDOUT).returncode, None
    failed = False
    for check, run in zip(LOGGED_CHECKS, (delta_check, guard_check, yaml_check), strict=True):
        log = logs / f"{keys[('witness', check)]}.log"
        write_result(log, keys[("witness", check)], "witness", check, run, 0)
        failed |= read_log(log)[1]["exit"] != 0
    if not failed:
        rehearse_phase("base", lot, config, tree, keys, logs, stream, lambda c: True, prepare)
        shutil.rmtree(tree, ignore_errors=True)
        rehearse_phase("witness", lot, config, root, keys, logs, stream,
                       lambda c: witness_obligation(c) == "required")
    record = dict(schema=1, lot=lot, base=base, freeze=freeze, delta=delta, toml_sha256=toml_sha(root, lot),
                  context=context, witness_digest=witness_digest, results=[], date=_now(), host=platform.node())
    for (phase, cid), key in keys.items():
        log = logs / f"{key}.log"
        if log.is_file():
            result = dict(phase=phase, id=cid, key=key, log_sha256=hashlib.sha256(log.read_bytes()).hexdigest())
            if (phase, cid) == ("witness", YAML_CHECK):
                record["yaml_lint"] = result
            else:
                record["results"].append(result)
    findings, notes = recompute(lot, config, root, record)
    record.update(findings=preflight + findings, notes=notes)
    write_rehearsal(root / "gates" / lot / REHEARSAL, record)
    for line in [f"preflight: {p}" for p in preflight] + findings:
        stream.write(f"finding: {line}\n")
    for line in notes:
        stream.write(f"note: {line}\n")
    stream.write(f"rehearsal of {lot}: {len(preflight + findings)} finding(s)\n")
    return int(bool(preflight or findings))


# --rehearse-fixtures (plan § 5): historical gates replayed as a rehearsal would, from an inventory (schema 2). Each
# fixture names a gate frozen at `gate_rev` and its runs, each on a tree with `refs` pinned: `preflight` (G-1..G-4),
# `base` (each criterion red, its log matching `red_because`), `witness` (each criterion green). A run's finding keeps
# the criterion's log. A defect fixture is caught when some finding's log (or a preflight problem) matches
# `signature`; a control allows no finding.
FIXTURE_REFS = {"main": "refs/heads/main", "origin/main": "refs/remotes/origin/main"}
FIXTURE_PHASES = ("preflight", "base", "witness")


def fixture_findings(root, f, logs, stream):
    """[(finding, log body)] of one fixture's runs."""
    resolve = lambda rev: _git(root, "rev-parse", rev + "^{commit}", text=True).strip()
    config = tomllib.loads(_git(root, "show", f"{resolve(f['gate_rev'])}:gates/{f['gate']}.toml", text=True))
    by_id = {c["id"]: c for c in config["criteria"]}
    refs = {FIXTURE_REFS[name]: resolve(rev) for name, rev in f["refs"].items()}
    refs.setdefault(FIXTURE_REFS["origin/main"], refs[FIXTURE_REFS["main"]])
    findings = []
    for i, run in enumerate(f["run"]):
        if run["phase"] not in FIXTURE_PHASES:
            raise ValueError(f"run {i}: phase must be one of {', '.join(FIXTURE_PHASES)}")
        tree = rehearse_tree(root, "fixtures").parent / f"{logs.name}-{i}"
        with (logs / f"{i}-tree.log").open("wb") as setup:
            build_base_tree(root, tree, refs, resolve(run["tree"]), setup, setup=False)
        try:
            if run["phase"] == "preflight":
                findings += [(problem, problem) for problem in preflight_problems(f["gate"], config, tree)]
                continue
            budget = config.get("max_minutes", 60) * 60
            start, waited = clock() + budget, 0.0
            for cid in run["criteria"]:
                log = logs / f"{i}-{run['phase']}-{cid}.log"
                wait = log.with_suffix(".wait")
                wait.unlink(missing_ok=True)
                with log.open("wb") as out:
                    code, problem = execute(by_id[cid], tree, f["gate"], start + waited, out, wait, budget - waited)
                waited += read_wait(wait)
                body = log.read_bytes().decode("utf-8", "replace")
                if run["phase"] == "witness" and (code != 0 or problem):
                    findings.append((f"{cid}: required on the witness, exit {code}: {excerpt(body)}", body))
                elif run["phase"] == "base":
                    reason = run["red_because"][cid]
                    if code == 0 or code == "deadline" or code in KILLED_EXITS or not re.search(reason, body, re.M):
                        findings.append((f"{cid}: base exit {code}, red_because {reason!r} unmatched: {excerpt(body)}",
                                         body))
        finally:
            shutil.rmtree(tree, ignore_errors=True)
    return findings


def fixture_problems(root, f, stream):
    """Why a fixture does not behave as declared; empty when it does."""
    logs = rehearse_logs(root, "fixtures") / re.sub(r"[^A-Za-z0-9_-]", "_", f["id"])
    logs.mkdir(parents=True, exist_ok=True)
    findings = fixture_findings(root, f, logs, stream)
    if not f["defect"]:
        return [text for text, _ in findings]
    if any(re.search(f["signature"], body, re.M) for _, body in findings):
        return []
    return [f"defect not caught: no finding whose log matches {f['signature']!r} "
            f"({'; '.join(text for text, _ in findings) or 'no finding'})"]


def rehearse_fixtures(path, root=ROOT, stream=sys.stdout):
    """Replays every fixture of an inventory; 1 when any does not behave as declared."""
    path = pathlib.Path(path) if pathlib.Path(path).is_absolute() else root / path
    inventory = tomllib.loads(path.read_text())
    if inventory.get("schema") != 2:
        raise ValueError(f"{path}: schema must be 2")
    failed = 0
    for f in inventory.get("fixture", []):
        start = time.monotonic()
        try:
            problems = fixture_problems(root, f, stream)
        except (KeyError, TypeError, ValueError, re.error, OSError, subprocess.CalledProcessError) as exc:
            problems = [f"malformed or unreplayable: {exc!r}"]
        stream.write(f"fixture {f.get('id')}: {'FAILED: ' + '; '.join(problems) if problems else 'ok'} "
                     f"({time.monotonic() - start:.1f} s)\n")
        stream.flush()
        failed |= bool(problems)
    stream.write(f"{len(inventory.get('fixture', []))} fixture(s), {'some' if failed else 'none'} failed\n")
    return int(failed)


def gate_lot(path):
    """The lot of a gates/<lot>.toml path, or None."""
    m = re.fullmatch(r"gates/([A-Za-z0-9_-]+)\.toml", path)
    return m and m[1]


def staged_gates(root):
    """Lots whose gates/<lot>.toml the index adds against HEAD."""
    raw = _git(root, "diff-index", "--cached", "--name-only", "--diff-filter=A", "HEAD", "--", "gates/*.toml", text=True)
    return [lot for lot in map(gate_lot, raw.split()) if lot]


def check_freeze(root, stream):
    """The pre-commit check: rule G-5 on every gate the index adds."""
    failed = 0
    for lot in staged_gates(root):
        problem = freeze_problem(lot, tomllib.loads((root / "gates" / f"{lot}.toml").read_text()), root)
        if problem:
            stream.write(f"gate.py --check-freeze: {problem}\n")
            failed = 1
    return failed


def preflight(root, stream):
    """pregate's preflight: G-1..G-5 (G-5 without logs, absent from a clean copy) on every gate the block adds."""
    failed = 0
    for lot in sorted(filter(None, map(gate_lot, changed_files(root) or ()))):
        file = root / "gates" / f"{lot}.toml"
        if not file.is_file():
            continue
        config = tomllib.loads(file.read_text())
        for problem in preflight_problems(lot, config, root) + [freeze_problem(lot, config, root, logs=False)]:
            if problem:
                stream.write(f"preflight {lot}: {problem}\n")
                failed = 1
    return failed


def prune_rehearsals(root, stream, now=None):
    """Drops the rehearsal logs of lots untouched for PRUNE_DAYS days."""
    top = rehearse_root(root)
    limit = (now or time.time()) - PRUNE_DAYS * 86400
    for lot in sorted(top.iterdir()) if top.is_dir() else []:
        if lot.is_dir() and not lot.is_symlink() and max(
                [p.stat().st_mtime for p in lot.iterdir()] + [lot.stat().st_mtime]) < limit:
            shutil.rmtree(lot)
            stream.write(f"pruned the rehearsal logs of {lot.name}\n")
    return 0


def main(argv):
    if argv[:1] == ["--rehearse"] and len(argv) in (2, 4) and (len(argv) == 2 or argv[2] == "--at"):
        return rehearse(argv[1], at=argv[3] if len(argv) == 4 else None)
    if argv[:1] == ["--rehearse-fixtures"] and len(argv) == 2:
        return rehearse_fixtures(argv[1])
    if argv == ["--check-freeze"]:
        return check_freeze(ROOT, sys.stdout)
    if argv == ["--preflight"]:
        return preflight(ROOT, sys.stdout)
    if argv == ["--prune-rehearsals"]:
        return prune_rehearsals(ROOT, sys.stdout)
    if argv == ["--base-guard"]:
        return base_guard(ROOT, sys.stdout.buffer)["status"] != "pass"
    if argv == ["--deferred"]:
        return deferred_report(ROOT, sys.stdout)
    lots = [a for a in argv if a != "--resume"]
    if len(lots) != 1 or len(argv) - len(lots) > 1 or lots[0].startswith("-"):
        return 2
    return run(lots[0], resume=len(argv) == 2)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
