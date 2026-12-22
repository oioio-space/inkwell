#!/usr/bin/env python3
"""What the pre-push hook runs (block MQ2; plan docs/plans/2026-12-22-mq2-skip-proven-prepush.md).

Usage: python3 -I scripts/prepush_plan.py < git's pre-push stdin   (.githooks/pre-push, from the checkout's root)

Exit 0 and one line on stdout, `<task> <reason>`, the task one of `ci`, `ci:core`, `ci:publish`; exit 1 when rule G-4
refuses the push (the problems on stderr); exit 2 on any other failure, an exception at import time included (Python's
own exit code for one, 1, would read as a refusal). The hook refuses a push to main on any outcome but exit 0 with a
known task, and runs the full CI for any other push.
"""
import os
import pathlib
import sys
import traceback
from collections.abc import Mapping


def _crashed(kind, value, tb):
    """Any uncaught exception, the project imports' included (a bad INKWELL_CANDIDATE_RUN_BUDGET), exits 2;
    Ctrl-C keeps Python's own handling, so it aborts the push instead of starting the full CI."""
    if issubclass(kind, KeyboardInterrupt):
        sys.__excepthook__(kind, value, tb)
        os._exit(130)
    traceback.print_exception(kind, value, tb)
    sys.stderr.flush()
    os._exit(2)


sys.excepthook = _crashed
HERE = pathlib.Path(__file__).resolve().parent
# `python3 -I` puts no script folder on sys.path.
sys.path[:0] = [str(HERE), str(HERE / "netsim")]
import affected  # noqa: E402 — the netsim selector (CI1), the key the skip trusts
import candidate_run  # noqa: E402 — rule G-4 (CYC1b)

CANDIDATE = "refs/heads/candidate/"


class Refused(Exception):
    """Rule G-4 refuses the push; args[0] lists the problems."""


def plan(root: pathlib.Path, lines: list[str], env: Mapping[str, str]) -> tuple[str, str]:
    """MQ2's decision table: (task, reason) for git's pre-push `lines`, or Refused. G-4 first, its exceptions not
    caught; then the full-CI switch; then a push to main proven by green candidate runs runs `ci:core` (the runs ran
    the netsim on their heads, and the selector calls head..tip inert); a candidate push runs `ci:publish`; anything
    else, or an error in the tree comparison or the selector, runs the full CI."""
    sending = [f for f in (line.split() for line in lines) if len(f) == 4 and not candidate_run.is_null(f[1])]
    problems, runs = [], {}
    for _, local, ref, remote in sending:
        if ref == candidate_run.MAIN:
            bad, proved = candidate_run.push_verdict(root, local, remote)
            problems += bad
            runs.update(proved)
    if problems:
        raise Refused(problems)
    if env.get("INKWELL_PREPUSH_FULL") == "1":
        return "ci", "INKWELL_PREPUSH_FULL=1"
    if not sending:
        return "ci", "no code-sending line read"
    if all(f[2].startswith(CANDIDATE) for f in sending):
        return "ci:publish", "candidate push: GitHub's run is the CI"
    if len(sending) != 1 or sending[0][2] != candidate_run.MAIN or not runs:
        return "ci", "not a single push to main proven by a candidate run"
    tip = sending[0][1]
    try:
        moved = candidate_run.tree_paths(root, tip)
        if moved:
            return "ci", f"the working tree differs from {tip[:12]} in {moved[0]}"
        # One decision (one `go list`) on every head..tip path: runs dispatched on one branch share their head.
        heads = list(dict.fromkeys(runs.values()))
        code, line = affected.decide([p for h in heads for p in affected.changed_paths(str(root), h, tip)], str(root))
        if code != affected.SKIP:
            return "ci", f"the runs' heads ..{tip[:12]}: {line}"
    except Exception as e:  # fail closed: the full CI
        return "ci", f"cannot compare the tip with its runs: {e}"
    spans = ", ".join(f"{h[:12]}..{tip[:12]}" for h in heads)
    return "ci:core", f"proven by run {', '.join(runs)}; netsim: skip on {spans}"


def main():
    try:
        task, reason = plan(pathlib.Path.cwd(), sys.stdin.read().splitlines(), os.environ)
    except Refused as e:
        for p in e.args[0]:
            print(f"prepush_plan: {p}", file=sys.stderr)
        print("prepush_plan: push to main refused (rule G-4, block CYC1b; --no-verify in an emergency only)",
              file=sys.stderr)
        return 1
    print(task, " ".join(reason.split()))  # one line: the hook reads `<task> <reason>`
    return 0


if __name__ == "__main__":
    sys.exit(main())
