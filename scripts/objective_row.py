#!/usr/bin/env python3
"""A block's mention in docs/objectif-en-cours.md (block GI1, rules GI1-3 and GI1-3b): the one test of the definition of
done and of the candidate push, so that a missing row fails before the long steps and before a GitHub run. Neither is
named here by path: ci_image_test.py follows such paths as calls.

Usage: python3 -I scripts/objective_row.py <commit>
Exit 1 when a gate the commit adds since its merge-base with origin/main (else main) has no mention of its block in the
commit's own objective document.
"""
import pathlib
import re
import subprocess
import sys

DOCUMENT = "docs/objectif-en-cours.md"


def mentions(text, block):
    """The block id stands alone: `FM1b-2a` does not mention FM1b."""
    return re.search(rf"(?<![\w-]){re.escape(block)}(?![\w-])", text) is not None


def git(*args):
    return subprocess.run(["git", *args], capture_output=True, text=True)


def main(commit):
    for ref in ("origin/main", "main"):
        base = git("merge-base", ref, commit)
        if base.returncode == 0:
            break
    else:
        print(f"objective-row: no merge-base of {commit} with origin/main or main", file=sys.stderr)
        return 1
    added = git("diff", "--no-renames", "--name-only", "--diff-filter=A", base.stdout.strip(), commit, "--",
                ":(glob)gates/*.toml")
    if added.returncode:
        print(added.stderr, end="", file=sys.stderr)
        return 1
    blocks = [pathlib.PurePosixPath(path).stem for path in added.stdout.splitlines()]
    text = git("show", f"{commit}:{DOCUMENT}").stdout  # absent: no block is mentioned
    missing = [b for b in blocks if not mentions(text, b)]
    for block in missing:
        print(f"objective-row: {DOCUMENT} of {commit[:12]} does not mention {block}: add its row before the candidate "
              "push", file=sys.stderr)
    return int(bool(missing))


if __name__ == "__main__":
    sys.exit(main(sys.argv[1]))
