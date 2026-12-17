#!/usr/bin/env python3
"""Every code mutant catalogue stays replayable (block FM1b-4a; docs/plans/2026-12-17-fm1b4-split.md).

A catalogue is a tracked `*.mutants.toml` of `[[mutant]]` tables (id, file, anchor, replacement), read by its block's
gate. The check refuses, in every catalogue: a file that does not parse; an entry without its four fields (an empty
replacement is a deletion mutant); an id twice; a file that is not a file inside the repository; an anchor not found
exactly once, or a replacement equal to it; unless the entry is `retired = "<reason>"`, whose anchor must then no
longer be found once (a retirement never hides a live mutant). Against each base of scripts/guard-bases.sh (the one
rule of the shrink-only lists: the merge-base with main, and on main its parent too), an id deleted rather than
retired, the whole catalogue included, is refused too (the loss PU1 caused in the netsim catalogue, block MT1).

    python3 scripts/code_mutants.py --check

Self-contained (run with `python3 -I`): standard library and git only. Fails closed: a git error, or a base the
helper cannot give, is a problem, never a skipped comparison.
"""
import argparse
import pathlib
import subprocess
import sys
import tomllib

FIELDS = ("id", "file", "anchor", "replacement")
GLOB = "*.mutants.toml"  # a git pathspec: `*` crosses `/`
GUARD_BASES = pathlib.Path(__file__).resolve().parent / "guard-bases.sh"


class GitError(Exception):
    pass


def git(root, *args, ok=(0,)):
    r = subprocess.run(["git", "-C", str(root), *args], capture_output=True, text=True)
    if r.returncode not in ok:
        raise GitError(f"git {' '.join(args)}: {r.stderr.strip() or r.returncode}")
    return r.stdout if r.returncode == 0 else None


def catalogues(root):
    """The tracked catalogues, repository-relative."""
    return sorted(p for p in git(root, "ls-files", "-z", "--", GLOB).split("\0") if p)


def guard_bases(root):
    """The commits deletions are judged at (scripts/guard-bases.sh); raises when it cannot give them."""
    p = subprocess.run(["bash", str(GUARD_BASES)], cwd=root, capture_output=True, text=True, timeout=60)
    if p.returncode != 0:
        raise GitError(p.stderr.strip() or f"scripts/guard-bases.sh exit {p.returncode}")
    return p.stdout.split()


def string_ids(entries):
    return {m["id"] for m in entries if isinstance(m.get("id"), str) and m["id"]}


def inside(root, rel):
    """The resolved path of `rel` when it is inside the repository (symlinks followed), else None."""
    if pathlib.PurePath(rel).is_absolute():
        return None
    p = (root / rel).resolve()
    return p if p.is_relative_to(root) else None


def check_catalogue(root, rel, text, read):
    """(kind, message) problems of the catalogue `rel` holding `text`, and its ids (None when it does not parse).
    `read(path)` gives a source file's text (cached: many entries share a file)."""
    try:
        entries = tomllib.loads(text).get("mutant", [])
    except tomllib.TOMLDecodeError as e:
        return [("parse", f"{rel}: does not parse ({e})")], None
    bad, seen = [], set()
    for n, m in enumerate(entries, 1):
        i = m.get("id")
        if isinstance(i, str) and i:
            if i in seen:
                bad.append(("id", f"{rel}: id {i} twice"))
            seen.add(i)
        missing = [f for f in FIELDS if not isinstance(m.get(f), str) or (f != "replacement" and not m[f])]
        if missing:
            bad.append(("field", f"{rel} entry {n}: lacks {', '.join(missing)}"))
            continue
        where, retired = f"{rel} {i}", "retired" in m
        if retired and (not isinstance(m["retired"], str) or not m["retired"].strip()):
            bad.append(("field", f"{where}: retired needs its reason (a non-empty text)"))
            continue
        path = inside(root, m["file"])
        if path is None:
            bad.append(("file", f"{where}: file {m['file']} is outside the repository"))
            continue
        found = read(path).count(m["anchor"]) if path.is_file() else None
        if retired:
            if found == 1:
                bad.append(("stale", f"{where}: retired but its anchor is still found once in {m['file']}"))
        elif found is None:
            bad.append(("file", f"{where}: file {m['file']} is not a file"))
        elif found != 1:
            bad.append(("stale", f"{where}: anchor found {found} times in {m['file']}"))
        elif m["replacement"] == m["anchor"]:
            bad.append(("field", f"{where}: replacement equals its anchor"))
    return bad, seen


def deleted(root, base, now):
    """(kind, message) for each id a catalogue held at `base` and no longer holds (`now`: path -> ids, None when it
    does not parse). Only the catalogues git sees changed since `base` are read, deleted ones included."""
    bad = []
    for rel in sorted(p for p in git(root, "diff", "--name-only", "-z", base, "--", GLOB).split("\0") if p):
        if rel in now and now[rel] is None:
            continue  # reported as not parsing
        old = git(root, "show", f"{base}:{rel}", ok=(0, 128))
        if old is None:
            continue  # new since the base
        try:
            before = string_ids(tomllib.loads(old).get("mutant", []))
        except tomllib.TOMLDecodeError:
            continue
        bad += [("deleted", f"{rel}: id {i} deleted since {base[:12]} (retire it with its reason instead)")
                for i in sorted(before - (now.get(rel) or set()))]
    return bad


def problems(root, bases=()):
    """Every (kind, message) problem of the tracked catalogues under `root`, deletions judged at each of `bases`."""
    root = pathlib.Path(root).resolve()
    texts = {}

    def read(path):
        if path not in texts:
            texts[path] = path.read_text(errors="replace")
        return texts[path]

    bad, now = [], {}
    for rel in catalogues(root):
        found, now[rel] = check_catalogue(root, rel, (root / rel).read_text(), read)
        bad += found
    for base in bases:
        bad += deleted(root, base, now)
    return bad, len(now)


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--check", action="store_true", required=True)
    ap.parse_args()
    try:
        root = pathlib.Path(git(".", "rev-parse", "--show-toplevel").strip()).resolve()
        bad, count = problems(root, guard_bases(root))
    except GitError as e:
        sys.exit(f"code mutants: {e}")
    for _, message in bad:
        print(message)
    stale = sum(kind == "stale" for kind, _ in bad)
    print(f"code mutants: {count} catalogues, {len(bad)} problems, {stale} stale")
    sys.exit(1 if bad or count == 0 else 0)


if __name__ == "__main__":
    main()
