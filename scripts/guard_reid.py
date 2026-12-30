#!/usr/bin/env python3
"""Cover a block's gate-guard findings with the ids the guard computes now (block TB1c1's retrospective, 2026-12-29;
TB2b: one override per base).

An override's id is sha256(finding + old + new) of the file it covers: every later edit of that file (a /simplify
pass, a review fix, a marker) stales it, and the stale id is only found when a guard run fails — in the worktree
(`scripts/gate.py --base-guard`, base = the merge-base with main), in the pre-push pregate, or in the gate
rehearsal's witness half and on the merged main, whose base is the block's freeze commit (there the block's gate
exists, so the block's NEW scripts are gate dependencies too, and a dependency finding names other tasks: the two
bases give one file two ids). This script runs the guard on each base, and for each failing finding whose (file,
finding kind) already has an override naming `decision`, ADDS an override with the new id and the same reason (never
moves one: the other base's id stays valid) — for a whole-file kind only (`gate dependency changed`, `gate machinery
changed`); a line-level kind (a timeout, a threshold) names a line the reason's author may never have seen, so it is
printed and left, like any finding with no override (write its override by hand: the reason is a human's). The verdict is the guard's exit code after the additions, on every
base; nothing is filtered.

With --new (block GI1, rule GI1-7), a `gate dependency changed` finding of a file that the freeze commit does not
hold also gets an override, with a fixed reason: the block creates that file, and its frozen gate names it. No other
kind: a new `scripts/gate*.py` or `scripts/perf/*` file (machinery, named by no gate) stays with a human.

Usage: python3 -I scripts/guard_reid.py <decision> [--freeze COMMIT [--new]] [--check]
  <decision>  the decision document the block's overrides name (gates/guard-overrides.json, `decision`)
  --freeze    the block's freeze commit: the guard also runs with it as base
  --new       cover the dependency findings of the files the block creates (needs --freeze)
  --check     add nothing, report only
"""
import argparse
import json
import pathlib
import re
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
OVERRIDES = "gates/guard-overrides.json"
FINDING = re.compile(r"^([0-9a-f]{64}): (\S+): (.+)$", re.M)
WHOLE_FILE = ("gate dependency changed", "gate machinery changed")  # kinds about the file, not one of its lines


def kind(text: str) -> str:
    """A finding's kind: its leading lower-case words (`gate dependency changed`, `timeout increased`, …), the part a
    reason repeats after the file name."""
    m = re.match(r"[a-z ]+", text)
    return m.group(0).strip() if m else text


def findings(output: str) -> list[tuple[str, str, str]]:
    """(id, file, finding) of each failing line of a guard's output."""
    return FINDING.findall(output)


def cover(overrides: list[dict], found: list[tuple[str, str, str]], decision: str,
          new=None) -> tuple[list[str], list[str]]:
    """Adds, for each whole-file finding no override covers, an override at the finding's id: a copy of the one of
    `decision` with the same (file, kind), else, for a dependency finding of a file `new` accepts, one with the fixed
    reason of --new. Returns the additions and the findings left (neither applies, or a line-level kind). Nothing is
    moved or removed: an id valid for another base (main, the freeze commit) keeps covering it."""
    by_key: dict[tuple[str, str], dict] = {}
    for o in overrides:
        if o.get("decision") == decision:
            file, _, rest = str(o.get("reason", "")).partition(": ")
            by_key.setdefault((file, kind(rest)), o)
    ids = {o["id"] for o in overrides}
    added, uncovered = [], []
    for ident, file, finding in found:
        if ident in ids:
            continue
        what = kind(finding)
        o = by_key.get((file, what))
        # A whole-file kind says the file changed, which the human's reason already explains; a line-level kind (a
        # timeout, a threshold) names a line the human may never have seen: left for a reason of its own.
        if what in WHOLE_FILE and o is not None:
            reason = o["reason"]
        elif what == WHOLE_FILE[0] and new and new(file):
            reason = f"{file}: {what}: new file of the block, named by its frozen gate"
        else:
            uncovered.append(f"{file}: {finding}")
            continue
        overrides.append({"id": ident, "reason": reason, "decision": decision})
        ids.add(ident)
        added.append(f"{file} ({what}): + {ident[:12]}")
    return added, uncovered


def guard(args: list[str], root: pathlib.Path) -> tuple[int, str]:
    r = subprocess.run([sys.executable, "-I", *args], cwd=root, capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def main(argv: list[str], root: pathlib.Path = ROOT) -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("decision")
    ap.add_argument("--freeze", help="the block's freeze commit, a second base for the guard")
    ap.add_argument("--new", action="store_true", help="cover the files the block creates (needs --freeze)")
    ap.add_argument("--check", action="store_true", help="report only, add nothing")
    a = ap.parse_args(argv)
    if a.new and not a.freeze:
        ap.error("--new needs --freeze: a new file is one the freeze commit does not hold")

    def absent_at_freeze(file):
        cmd = ["git", "cat-file", "-e", f"{a.freeze}:{file}"]
        return subprocess.run(cmd, cwd=root, capture_output=True).returncode != 0

    bases = [("main", ["scripts/gate.py", "--base-guard"])]
    if a.freeze:
        bases.append((f"freeze {a.freeze}", ["scripts/gate-guard.py", "--base", a.freeze]))
    path = root / OVERRIDES
    runs, written = {}, False
    for label, cmd in bases:
        data = json.loads(path.read_text())
        runs[label] = guard(cmd, root)
        added, uncovered = cover(data["overrides"], findings(runs[label][1]), a.decision,
                                 new=absent_at_freeze if a.new and label != "main" else None)
        for line in added:
            print(f"{label}: {'would add' if a.check else 'added'} {line}")
        for line in uncovered:
            print(f"{label}: no override of {a.decision} for {line[:160]}")
        if added and not a.check:
            path.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n")
            written = True
    worst = 0
    for label, cmd in bases:
        code, out = guard(cmd, root) if written else runs[label]  # the verdict is a run on the written file
        print(f"guard, base {label}: {'pass' if code == 0 else 'FAIL'}")
        if code:
            print("\n".join(l for l in out.splitlines() if not l.startswith("OVERRIDE ")))
        worst = max(worst, code)
    return worst


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
