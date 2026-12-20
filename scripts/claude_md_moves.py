#!/usr/bin/env python3
"""Account for every unit a CLAUDE.md trim removes (block CMD1, 2026-12-20; plan docs/plans/2026-12-20-cmd1-claude-md-trim.md).

Usage: python3 -I scripts/claude_md_moves.py --base <commit> --table gates/<lot>/MOVES.md [--list]

A unit is a paragraph, a list item with its nested children and continuation lines, a table row (not the separator)
or a fenced block; headings are not units. Its id is the first 8 hex digits of the SHA-256 of its whitespace-normalised
text. Every unit of CLAUDE.md at --base that equals no unit of the current CLAUDE.md needs a row of the table:

    | <id> | <excerpt> | <target> | <anchor> |

where <target> is `path:line` (inside the repository, not the table itself; `CLAUDE.md:line` is the current file) whose line, or
one of the two lines around it, holds <anchor> verbatim (four words or more), or `retired: <reason>, <YYYY-MM-DD>`
with an empty anchor. A row whose id matches no removed unit is stale and fails. --list prints the removed units.
"""
import argparse
import datetime
import hashlib
import pathlib
import re
import subprocess
import sys

TARGET = re.compile(r"^([^:\s]+):(\d+)$")
UID = re.compile(r"[0-9a-f]{8}")
ITEM = re.compile(r"^(\s*)(?:[-*+]|\d+[.)])\s")
HEADING = re.compile(r"#{1,6}(?:\s|$)")  # `#123` at the start of a line is text, not a heading
FENCE = re.compile(r"(`{3,}|~{3,})")
SEP = re.compile(r"\|[\s|:-]*")  # a table's separator row carries no rule
ROW_START = re.compile(r"\| \S+ \| ")  # the shape the gate's own row regex expects


def norm(lines):
    return " ".join(" ".join(lines).split())


def units(text):
    """The units of a markdown text, each as its whitespace-normalised string, in order."""
    out, cur, item, fence = [], [], None, None  # item: indent of the open list item; fence: its opening run

    def flush():
        nonlocal cur, item
        if cur:
            out.append(norm(cur))
        cur, item = [], None

    for line in text.splitlines():
        stripped = line.strip()
        indent = len(line) - len(line.lstrip())
        inside = item is not None and indent > item  # a nested child or continuation of the open item
        if fence:
            cur.append(line)
            if re.fullmatch(rf"{re.escape(fence[0])}{{{len(fence)},}}", stripped):
                fence = None
                if item is None:
                    flush()
            continue
        if m := FENCE.match(stripped):
            if not inside:
                flush()
            fence = m.group(1)
            cur.append(line)
            continue
        if not stripped:
            flush()
        elif not inside and indent == 0 and HEADING.match(stripped):
            flush()
        elif stripped.startswith("|") and not inside:
            flush()
            if not SEP.fullmatch(stripped):
                out.append(norm([stripped]))
        else:
            m = ITEM.match(line)
            if (m and not inside) or (item is not None and not inside):
                flush()
                if m:
                    item = indent
            cur.append(line)
    flush()
    return out


def uid(unit):
    return hashlib.sha256(unit.encode()).hexdigest()[:8]


def removed(base_text, text):
    """({id: unit} for every unit of base_text equal to no unit of text, problems): two distinct removed units that
    share an id are a problem, never a silent merge."""
    kept = set(units(text))
    gone, bad = {}, []
    for u in units(base_text):
        if u in kept:
            continue
        i = uid(u)
        if gone.get(i, u) != u:
            bad.append(f"units {i} collide: two removed units share this id")
        gone[i] = u
    return gone, bad


def table_rows(table):
    """([(id, excerpt, target, anchor)], problems) from the table's `|` lines, header and separator left out."""
    rows, bad = [], []
    for n, line in enumerate(table.splitlines(), 1):
        if not line.lstrip().startswith("|") or SEP.fullmatch(line.strip()):
            continue
        cells = [c.strip() for c in line.strip().strip("|").split("|")]
        if cells[0] == "id":
            continue
        if len(cells) != 4 or not ROW_START.match(line):
            bad.append(f"table line {n}: not « | id | excerpt | target | anchor | » (no | inside a cell)")
            continue
        rows.append(tuple(cells))
    return rows, bad


def retired_problem(target):
    """Why a `retired:` target is malformed, or None: it needs a reason (a word) and a real date."""
    reason, _, day = target[len("retired:"):].strip().rpartition(", ")
    try:
        if not re.fullmatch(r"\d{4}-\d{2}-\d{2}", day):
            raise ValueError(day)  # fromisoformat also takes 20261220 since Python 3.11
        datetime.date.fromisoformat(day)
    except ValueError:
        return f"« {target} » needs « retired: <reason>, <YYYY-MM-DD> » with a real date"
    return None if re.search(r"\w", reason) else f"« {target} » has no reason"


def check(root, gone, table, table_path=None):
    """Problems with the table, as a list (empty: every removed unit is accounted for)."""
    rows, bad = table_rows(table)
    seen = set()
    top = root.resolve()
    for rid, _excerpt, target, anchor in rows:
        if not UID.fullmatch(rid):
            bad.append(f"row {rid!r}: the id is not 8 lowercase hex digits")
            continue
        if rid in seen:
            bad.append(f"row {rid}: a second row for the same id")
            continue
        if rid not in gone:
            bad.append(f"row {rid}: stale, no removed unit has this id")
            continue
        seen.add(rid)
        if target.startswith("retired:"):
            problem = retired_problem(target)
            if problem or anchor:
                bad.append(f"row {rid}: {problem or 'a retired row has no anchor'}")
            continue
        m = TARGET.match(target)
        if not m:
            bad.append(f"row {rid}: target « {target} » is neither path:line nor retired:")
            continue
        path, line = (root / m.group(1)).resolve(), int(m.group(2))
        if not path.is_relative_to(top) or (table_path is not None and path == table_path.resolve()):
            bad.append(f"row {rid}: target {m.group(1)} is outside the repository or is the table itself")
        elif not path.is_file():
            bad.append(f"row {rid}: {m.group(1)} does not exist")
        elif not 1 <= line <= len(lines := path.read_text().splitlines()):
            bad.append(f"row {rid}: {m.group(1)} has no line {line}")
        elif len(anchor.split()) < 4:
            bad.append(f"row {rid}: anchor « {anchor} » has fewer than four words")
        elif not any(anchor in l for l in lines[max(0, line - 3):line + 2]):
            bad.append(f"row {rid}: anchor « {anchor} » is not at {target} (±2 lines)")
    bad += [f"unit {i} removed without a row: « {gone[i][:100]} »" for i in gone if i not in seen]
    return bad


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--base", required=True)
    ap.add_argument("--table", required=True)
    ap.add_argument("--list", action="store_true", help="print the removed units and exit 0")
    args = ap.parse_args(argv)
    top = subprocess.run(["git", "rev-parse", "--show-toplevel"], capture_output=True, text=True)
    root = pathlib.Path(top.stdout.strip() if top.returncode == 0 else ".")
    shown = subprocess.run(["git", "show", f"{args.base}:CLAUDE.md"], cwd=root, capture_output=True, text=True)
    if shown.returncode:
        print(f"claude_md_moves: git show {args.base}:CLAUDE.md: {shown.stderr.strip()}", file=sys.stderr)
        return 2
    gone, collisions = removed(shown.stdout, (root / "CLAUDE.md").read_text())
    if args.list:
        for i, u in gone.items():
            print(f"{i} {u[:100]}")
        return 0
    table = pathlib.Path(args.table)
    bad = collisions + check(root, gone, table.read_text() if table.is_file() else "", table)
    for b in bad:
        print(f"claude_md_moves: {b}", file=sys.stderr)
    if not bad:
        print(f"claude_md_moves: {len(gone)} removed unit(s), each accounted for")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
