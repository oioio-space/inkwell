#!/usr/bin/env python3
"""Move a block's gate-guard overrides to the ids the guard computes now (block TB1c1's retrospective, 2026-12-29).

An override's id is sha256(finding + old + new) of the file it covers: every later edit of that file (a /simplify
pass, a review fix, a marker) stales it, and the stale id is only found when a guard run fails — in the worktree
(`scripts/gate.py --base-guard`, base = the merge-base with main), in the pre-push pregate, or in the gate
rehearsal's witness half and on the merged main, whose base is the block's freeze commit (there the block's gate
exists, so the block's NEW scripts are gate dependencies too). This script runs the guard on each base, and for
each failing finding whose (file, finding kind) already has an override naming `decision`, moves that override to
the new id; a finding with no such override is printed and left (write its override by hand: the reason is a
human's). The verdict is the guard's exit code after the moves, on every base; nothing is filtered.

Usage: python3 -I scripts/guard_reid.py <decision> [--freeze COMMIT] [--check]
  <decision>  the decision document the block's overrides name (gates/guard-overrides.json, `decision`)
  --freeze    the block's freeze commit: the guard also runs with it as base
  --check     move nothing, report only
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


def kind(text: str) -> str:
    """A finding's kind: its leading lower-case words (`gate dependency changed`, `timeout increased`, …), the part a
    reason repeats after the file name."""
    m = re.match(r"[a-z ]+", text)
    return m.group(0).strip() if m else text


def findings(output: str) -> list[tuple[str, str, str]]:
    """(id, file, finding) of each failing line of a guard's output."""
    return FINDING.findall(output)


def reassign(overrides: list[dict], found: list[tuple[str, str, str]], decision: str) -> tuple[list[str], list[str]]:
    """Moves each override of `decision` whose (file, kind) matches a finding to the finding's id; returns the moves
    and the findings no override of `decision` covers."""
    by_key = {}
    for o in overrides:
        if o.get("decision") == decision:
            file, _, rest = str(o.get("reason", "")).partition(": ")
            by_key[(file, kind(rest))] = o
    moves, uncovered = [], []
    for ident, file, finding in found:
        o = by_key.get((file, kind(finding)))
        if o is None:
            uncovered.append(f"{file}: {finding}")
        elif o["id"] != ident:
            moves.append(f"{file} ({kind(finding)}): {o['id'][:12]} -> {ident[:12]}")
            o["id"] = ident
    return moves, uncovered


def guard(args: list[str], root: pathlib.Path) -> tuple[int, str]:
    r = subprocess.run([sys.executable, "-I", *args], cwd=root, capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def main(argv: list[str], root: pathlib.Path = ROOT) -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("decision")
    ap.add_argument("--freeze", help="the block's freeze commit, a second base for the guard")
    ap.add_argument("--check", action="store_true", help="report only, move nothing")
    a = ap.parse_args(argv)
    bases = [("main", ["scripts/gate.py", "--base-guard"])]
    if a.freeze:
        bases.append((f"freeze {a.freeze}", ["scripts/gate-guard.py", "--base", a.freeze]))
    path = root / OVERRIDES
    for label, cmd in bases:
        data = json.loads(path.read_text())
        _, out = guard(cmd, root)
        moves, uncovered = reassign(data["overrides"], findings(out), a.decision)
        for line in moves:
            print(f"{label}: {'would move' if a.check else 'moved'} {line}")
        for line in uncovered:
            print(f"{label}: no override of {a.decision} for {line[:160]}")
        if moves and not a.check:
            path.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n")
    worst = 0
    for label, cmd in bases:
        code, out = guard(cmd, root)
        print(f"guard, base {label}: {'pass' if code == 0 else 'FAIL'}")
        if code:
            print("\n".join(l for l in out.splitlines() if not l.startswith("OVERRIDE "))[-2000:])
        worst = max(worst, code)
    return worst


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
