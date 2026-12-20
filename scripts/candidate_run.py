#!/usr/bin/env python3
"""Check a block's candidate CI runs (block CYC1, 2026-12-20; plan docs/plans/2026-12-20-cyc1-candidate-before-merge.md).

Usage: python3 -I scripts/candidate_run.py <lot>   (from the checkout's root, as a gate criterion runs)

Every « run: <id> » line of gates/<lot>/GITHUB.md (scripts/candidate.sh prints them) must name a first-try green run
of ci.yml dispatched on a candidate branch, whose head equals the gated tree outside the exempt paths: the run tested
the code that merges. Rule G-4 of scripts/gate.py requires this criterion of any gate whose block changes code.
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


# The closed exempt list of rule G-4 (gate.exempt). Under gate.sh, G-4 itself uses the merge-base's copy; this is the
# branch's, which the base guard watches (any change to scripts/gate*.py needs a justified override).
exempt = _gate().exempt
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


def tree_problems(root, lot, sha):
    """Non-exempt paths where the gated tree (tracked and untracked, not ignored) differs from commit `sha`."""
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
    # The tree as a commit would record it: a copy of the index with every change added (new, modified, deleted;
    # ignored files left out), diffed against the head. A plain `git diff <sha>` reads a file the head has and the
    # index lacks as deleted, even when it sits untracked with the same bytes.
    with tempfile.TemporaryDirectory(prefix="candidate-run-") as tmp:
        index = pathlib.Path(tmp) / "index"
        source = root / git(root, "rev-parse", "--git-path", "index").stdout.strip()
        if source.is_file():
            shutil.copyfile(source, index)
        env = {**os.environ, "GIT_INDEX_FILE": str(index)}
        added = subprocess.run(["git", "add", "-A"], cwd=root, env=env, capture_output=True, text=True)
        names = subprocess.run(["git", "diff", "--cached", "--name-only", "-z", "--no-renames", sha, "--"], cwd=root,
                               env=env, capture_output=True, text=True)
    if added.returncode or names.returncode:
        return [f"cannot compare the tree with {sha[:12]}: {(added.stderr or names.stderr).strip()}"]
    differ = {p for p in names.stdout.split("\0") if p and not exempt(p, lot)}
    return [f"the tree differs from the run's head {sha[:12]} in {p}" for p in sorted(differ)]


def run_problems(root, lot, rid):
    """Why run `rid` does not prove this tree, as a list (empty: it does)."""
    run = api(f"repos/{REPO}/actions/runs/{rid}")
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
    bad += tree_problems(root, lot, str(run.get("head_sha") or ""))
    return [f"run {rid}: {b}" for b in bad]


def check(root, lot):
    """Every problem with the lot's candidate runs, as a list (empty: they prove the tree)."""
    if not LOT.fullmatch(lot):
        return [f"invalid lot name {lot!r}"]
    record = root / "gates" / lot / "GITHUB.md"
    ids = RUN_LINE.findall(record.read_text()) if record.is_file() else []
    if not ids:
        return [f"gates/{lot}/GITHUB.md names no « run: <id> » line (scripts/candidate.sh prints them)"]
    bad = []
    for rid in ids:
        try:
            bad += run_problems(root, lot, rid)
        except (RuntimeError, json.JSONDecodeError) as e:
            bad.append(f"run {rid}: {e}")
    return bad


def main(argv):
    if len(argv) != 1:
        print("usage: candidate_run.py <lot>", file=sys.stderr)
        return 2
    bad = check(pathlib.Path.cwd(), argv[0])
    for b in bad:
        print(f"candidate_run {argv[0]}: {b}", file=sys.stderr)
    if not bad:
        print(f"candidate_run {argv[0]}: every candidate run is green on this tree")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
