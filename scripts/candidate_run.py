#!/usr/bin/env python3
"""Check a block's candidate CI runs (block CYC1, 2026-12-20; plan docs/plans/2026-12-20-cyc1-candidate-before-merge.md).

Usage: python3 -I scripts/candidate_run.py <lot>   (from the checkout's root, as a gate criterion runs)
       python3 -I scripts/candidate_run.py --pre-push < git's pre-push stdin   (.githooks/pre-push, block CYC1b)

Every « run: <id> » line of gates/<lot>/GITHUB.md (scripts/candidate.sh prints them) must name a first-try green run
of ci.yml dispatched on a candidate branch, whose head equals the gated tree outside the exempt paths: the run tested
the code that merges. Rule G-4 of scripts/gate.py requires this criterion of any gate whose block changes code.

--pre-push holds the same rule at the push to refs/heads/main (plan docs/plans/2026-12-20-cyc1b-push-check.md): the
pushed tip is, outside exempt paths, the head of every run a lot of the range names, and keeps every ci.yml job key.
"""
import importlib.util
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import time

REPO = "oioio-space/inkwell"
WORKFLOW = ".github/workflows/ci.yml"
RUN_LINE = re.compile(r"^run: (\d+)$", re.M)
LOT = re.compile(r"[A-Za-z0-9][A-Za-z0-9._-]*")


def _gate():
    """scripts/gate.py beside this file, loaded by path (`python3 -I` puts no script folder on sys.path)."""
    spec = importlib.util.spec_from_file_location("gate", pathlib.Path(__file__).resolve().parent / "gate.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


# Rule G-4's one classifier (gate.classify, block CG6). Under gate.sh, G-4 itself uses the merge-base's copy; this is the
# branch's, which the base guard watches (any change to scripts/gate*.py needs a justified override).
classify = _gate().classify
# One deadline for the network calls (gh api, git fetch), inside the criterion's `timeout -k 10 180` (CR-7): a call past
# it is a reported problem, not a kill without a message; the local git calls read the disk only. INKWELL_CANDIDATE_RUN_BUDGET may only shorten it (tests).
BUDGET = min(150.0, float(os.environ.get("INKWELL_CANDIDATE_RUN_BUDGET") or 150))
_deadline = time.monotonic() + BUDGET


def remaining(what):
    """Seconds left before the deadline, or RuntimeError naming the call that would start past it."""
    left = _deadline - time.monotonic()
    if left <= 0:
        raise RuntimeError(f"{what}: out of the {BUDGET:.0f} s budget")
    return left


def git(root, *args):
    return subprocess.run(["git", *args], cwd=root, capture_output=True, text=True)


def api(path):
    try:
        out = subprocess.run(["gh", "api", path], capture_output=True, text=True, timeout=remaining(f"gh api {path}"))
    except subprocess.TimeoutExpired as e:
        raise RuntimeError(f"gh api {path}: out of the {BUDGET:.0f} s budget") from e
    except OSError as e:
        raise RuntimeError(f"gh api {path}: {e}") from e
    if out.returncode != 0:
        raise RuntimeError(f"gh api {path}: {out.stderr.strip() or out.returncode}")
    return json.loads(out.stdout)


ZERO = "0" * 40


def is_null(sha):
    """True for git's all-zeros id: a ref that does not exist on one side of a push."""
    return sha == ZERO


def code_paths(root, paths, owner, ref):
    """The paths of `paths` that are code for `owner` (a lot or None) against the gate files of commit `ref` (None: no
    reference, so no other gate's evidence is exempt): the only call of gate.classify here (CG6)."""
    gated = None if ref is None else (lambda l: git(root, "cat-file", "-e", f"{ref}:gates/{l}.toml").returncode == 0)
    return sorted(p for p in paths if classify(p, owner, gated) == "code")


def changed(root, base, tip):
    """Paths that differ between two commits (`base` None: the whole tree of `tip`), read raw (-z) like gate.py."""
    if base is None:
        base = git(root, "hash-object", "-t", "tree", "/dev/null").stdout.strip()
    out = subprocess.run(["git", "diff", "--name-only", "-z", "--no-renames", base, tip, "--"], cwd=root,
                         capture_output=True)
    if out.returncode:
        raise RuntimeError(f"git diff {base[:12]} {tip[:12]}: {os.fsdecode(out.stderr).strip()}")
    return [os.fsdecode(p) for p in out.stdout.split(b"\0") if p]


def tree_paths(root, sha):
    """Paths where the working tree, as a commit would record it (tracked and untracked, not ignored), differs from
    commit `sha`; RuntimeError when git cannot tell."""
    # A copy of the index with every change added (new, modified, deleted; ignored files left out), diffed against the
    # head. A plain `git diff <sha>` reads a file the head has and the index lacks as deleted, even when it sits
    # untracked with the same bytes.
    with tempfile.TemporaryDirectory(prefix="candidate-run-") as tmp:
        index = pathlib.Path(tmp) / "index"
        source = root / git(root, "rev-parse", "--git-path", "index").stdout.strip()
        if source.is_file():
            shutil.copyfile(source, index)
        env = {**os.environ, "GIT_INDEX_FILE": str(index)}
        added = subprocess.run(["git", "add", "-A"], cwd=root, env=env, capture_output=True, text=True)
        names = subprocess.run(["git", "diff", "--cached", "--name-only", "-z", "--no-renames", sha, "--"],
                               cwd=root, env=env, capture_output=True, text=True)
    if added.returncode or names.returncode:
        raise RuntimeError(f"cannot compare the tree with {sha[:12]}: {(added.stderr or names.stderr).strip()}")
    return [p for p in names.stdout.split("\0") if p]


def tree_problems(root, lot, sha, target=None):
    """Code paths where the gated tree (tracked and untracked, not ignored), or with `target` the pushed tip, differs
    from the run's head `sha`. One owner, the checked lot, and one reference, the run's head, in both modes (CG6): the
    same (tree, head, lot) gives the same paths. Range lots exempt nothing: a change to gates/L.toml or gates/L/** no
    longer selects the lot that exempts it (plan docs/plans/2026-12-22-cg6-evidence-classifier.md)."""
    if not re.fullmatch(r"[0-9a-f]{40}", sha):
        return [f"head {sha!r} is not a commit id"]
    if git(root, "cat-file", "-e", sha + "^{commit}").returncode != 0:
        try:
            fetched = subprocess.run(["git", "fetch", "-q", "origin", sha], cwd=root, stdin=subprocess.DEVNULL,
                                     capture_output=True, text=True, timeout=remaining(f"git fetch origin {sha[:12]}"))
        except subprocess.TimeoutExpired as e:
            raise RuntimeError(f"git fetch origin {sha[:12]}: out of the {BUDGET:.0f} s budget") from e
        if git(root, "cat-file", "-e", sha + "^{commit}").returncode != 0:
            return [f"head {sha[:12]} is not available locally (git fetch origin {sha[:12]}: "
                    f"{fetched.stderr.strip() or fetched.returncode})"]
    if target:
        paths, what = changed(root, sha, target), f"the pushed tip {target[:12]}"
    else:
        try:
            paths, what = tree_paths(root, sha), "the tree"
        except RuntimeError as e:
            return [str(e)]
    return [f"{what} differs from the run's head {sha[:12]} in {p}" for p in code_paths(root, paths, lot, sha)]


def run_problems(root, lot, rid, target=None, heads=None):
    """Why run `rid` does not prove this tree, as a list (empty: it does); `heads`, when given, gets rid → head sha."""
    run = api(f"repos/{REPO}/actions/runs/{rid}")
    if heads is not None:
        heads[rid] = str(run.get("head_sha") or "")
    bad = []
    if str(run.get("path", "")).split("@")[0] != WORKFLOW or run.get("event") != "workflow_dispatch":
        bad.append(f"not a workflow_dispatch of {WORKFLOW}")
    if (run.get("repository") or {}).get("full_name") != REPO:
        bad.append(f"not a run of {REPO}")
    if not str(run.get("head_branch") or "").startswith("candidate/"):
        bad.append(f"branch {run.get('head_branch')!r} is not a candidate/ branch")
    if run.get("run_attempt") != 1:
        bad.append(f"run_attempt {run.get('run_attempt')!r}, expected 1 (a re-run is no first-try proof)")
    if run.get("conclusion") != "success":
        bad.append(f"conclusion {run.get('conclusion')!r}")
    jobs = api(f"repos/{REPO}/actions/runs/{rid}/attempts/1/jobs?per_page=100")
    listed = jobs.get("jobs") or []
    if not listed or jobs.get("total_count", 0) > len(listed):
        bad.append(f"{len(listed)} jobs listed of {jobs.get('total_count')!r}")
    # Every job, skipped ones included: a run whose core jobs were skipped proves nothing, and the conclusion alone
    # can read success over a failed job (run 49878648442, desktop-install).
    bad += [f"job {j.get('name')!r} (attempt 1): {j.get('conclusion')!r}" for j in listed
            if j.get("conclusion") != "success"]
    bad += tree_problems(root, lot, str(run.get("head_sha") or ""), target)
    return [f"run {rid}: {b}" for b in bad]


def check(root, lot, target=None, heads=None):
    """Every problem with the lot's candidate runs, as a list (empty: they prove the tree, or commit `target`);
    `heads`, when given, gets each run's id → head sha."""
    if not LOT.fullmatch(lot):
        return [f"invalid lot name {lot!r}"]
    if target:
        shown = git(root, "show", f"{target}:gates/{lot}/GITHUB.md")
        ids = RUN_LINE.findall(shown.stdout) if shown.returncode == 0 else []
    else:
        record = root / "gates" / lot / "GITHUB.md"
        ids = RUN_LINE.findall(record.read_text()) if record.is_file() else []
    if not ids:
        return [f"gates/{lot}/GITHUB.md names no « run: <id> » line (scripts/candidate.sh prints them)"]
    bad = []
    for rid in ids:
        try:
            bad += run_problems(root, lot, rid, target, heads)
        except (RuntimeError, json.JSONDecodeError) as e:
            bad.append(f"run {rid}: {e}")
    return bad


MAIN = "refs/heads/main"
GATE_PATH = re.compile(r"gates/([^/]+)\.(?:toml|json)|gates/([^/]+)/.+")
JOB_KEY = re.compile(r"^  ([A-Za-z0-9_-]+):", re.M)


def job_keys(root, sha):
    """The job keys of ci.yml at `sha`: the two-space keys after the top-level `jobs:` line, up to the next top-level
    key (no YAML library under python3 -I)."""
    shown = git(root, "show", f"{sha}:{WORKFLOW}")
    if shown.returncode:
        return set()
    jobs = re.split(r"^jobs:[ \t]*$", shown.stdout, maxsplit=1, flags=re.M)
    # The block ends at the next top-level key; a column-0 comment or a blank line does not end it.
    return set(JOB_KEY.findall(re.split(r"^[^\s#]", jobs[1], maxsplit=1, flags=re.M)[0])) if len(jobs) == 2 else set()


def range_lots(root, local, paths):
    """The lots of a push whose runs are tried: names L with a changed gates/L.toml, gates/L.json or gates/L/**, and
    gates/L.toml at the pushed tip (so gates/guard-overrides.json makes no lot). A selector only: it exempts nothing
    (CG6)."""
    names = {m.group(1) or m.group(2) for p in paths if (m := GATE_PATH.fullmatch(p))}
    return sorted(lot for lot in names if LOT.fullmatch(lot)
                  and git(root, "cat-file", "-e", f"{local}:gates/{lot}.toml").returncode == 0)


def needs_run(root, paths, lots, base):
    """The push's code paths for the owner that leaves the fewest, one lot of the range at a time (or None when it has
    none), against the base's gate files: empty when no run is needed (CG6, D6: one owner per verdict, as for a run)."""
    return min((code_paths(root, paths, owner, base) for owner in (lots or [None])), key=len)


def push_verdict(root: pathlib.Path, local: str, remote: str) -> tuple[list[str], dict[str, str]]:
    """Rule G-4 for pushing `local` over `remote` (all zeros: a new main) to refs/heads/main: (problems, runs), the
    reasons it breaks the rule and the id → head sha of each run that proved the tip (empty when no run was needed).
    The one G-4 path at the push: pre_push and scripts/prepush_plan.py (block MQ2) call it."""
    if is_null(remote):
        base = git(root, "merge-base", "origin/main", local)
        base = base.stdout.strip() if base.returncode == 0 else None
    elif git(root, "cat-file", "-e", remote + "^{commit}").returncode != 0:
        return [f"main's remote tip {remote[:12]} is not in this clone: git fetch origin, then push again"], {}
    else:
        base = remote
    paths = changed(root, base, local)
    lots = range_lots(root, local, paths)
    bad = []
    if base is not None and WORKFLOW in paths:
        bad += [f"{WORKFLOW} at {local[:12]} drops job {k!r} of {base[:12]} (retire a job with --no-verify and a line "
                f"in the block's plan)" for k in sorted(job_keys(root, base) - job_keys(root, local))]
    code = needs_run(root, paths, lots, base)
    if not code:
        return bad, {}
    tried = []
    for lot in lots:
        heads = {}
        problems = check(root, lot, local, heads)
        if not problems:
            return bad, heads
        tried += problems
    head = f"{len(code)} path(s) outside the exempt list ({', '.join(code[:5])}{', …' if len(code) > 5 else ''})"
    if not lots:
        return bad + [f"{head} and no candidate run: no lot of the range has a gates/<lot>/GITHUB.md "
                      f"(scripts/candidate.sh, then the gate)"], {}
    return bad + [f"{head}; no candidate run of the range's lots tested this tip:"] + tried, {}


def pre_push(root, lines):
    """Check every line of git's pre-push stdin whose remote ref is refs/heads/main and that pushes a commit."""
    bad = []
    for line in lines:
        fields = line.split()
        if len(fields) != 4 or fields[2] != MAIN or is_null(fields[1]):
            continue
        try:
            bad += push_verdict(root, fields[1], fields[3])[0]
        except (RuntimeError, json.JSONDecodeError) as e:
            bad.append(str(e))
    return bad


def main(argv):
    if argv == ["--pre-push"]:
        bad = pre_push(pathlib.Path.cwd(), sys.stdin.read().splitlines())
        for b in bad:
            print(f"candidate_run --pre-push: {b}", file=sys.stderr)
        if bad:
            print("candidate_run --pre-push: push to main refused (rule G-4, block CYC1b; --no-verify in an emergency "
                  "only)", file=sys.stderr)
        return 1 if bad else 0
    if len(argv) != 1:
        print("usage: candidate_run.py <lot> | --pre-push", file=sys.stderr)
        return 2
    bad = check(pathlib.Path.cwd(), argv[0])
    for b in bad:
        print(f"candidate_run {argv[0]}: {b}", file=sys.stderr)
    if not bad:
        print(f"candidate_run {argv[0]}: every candidate run is green on this tree")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
