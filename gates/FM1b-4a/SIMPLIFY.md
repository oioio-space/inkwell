# FM1b-4a — /simplify report

Reviewer: Claude Opus 5.5 (integrating session), on the findings of two parallel review passes (reuse and altitude;
simplification and efficiency; Sonnet, read-only) over the whole diff of the block (vs 8667cb0d, the frozen gate). The
catalogue edits are data (each re-pointing proven by the gate's go-mutants and ts-mutants criteria); the review
bore on `scripts/code_mutants.py`, its tests and `mise.toml`.

## Applied

- Fails closed: a git error (`ls-files`, `rev-parse`, a base) raises and the check exits non-zero; zero catalogues is
  a failure too. Before, a broken `ls-files` gave « 0 catalogues, 0 problems » and a green pregate. [done]
- The deletion rule reads its bases from `scripts/guard-bases.sh`, the one rule of the shrink-only lists (local main
  first, origin/main otherwise; on main its parent too; a shallow clone or a missing ref fails closed), instead of a
  merge-base of its own that was a no-op on main and in a CI checkout without local main. [done]
- A whole catalogue removed (or renamed) is seen: the deletion pass reads every catalogue `git diff --name-only`
  reports changed since the base, deleted ones included, and only those (two git calls on a quiet tree instead of
  one `git show` per catalogue). [done]
- Problems carry their kind; « stale » counts both stale kinds (anchor not found once, retired but still found), not
  a substring of one message. [done]
- Only string ids are compared (an unhashable id in an old catalogue no longer crashes the pass). [done]
- Each source file is read once (a cache over the 599 entries); the retired / missing-file branching is one chain;
  the redundant second pathspec is gone (git's `*` crosses `/`). [done]
- The docstring no longer credits the deletion rule to `scripts/netsim/mutants.py` (it has none); it names the PU1
  loss as its reason. [done]

## Set aside

- One shared module for the netsim check, `go_mutants.check` and this one (altitude 5): the netsim entries have
  blocks, edit lists and gate cross-references, the code catalogues flat entries; what they share is a count of an
  anchor. A kernel would couple two formats for three lines. [obsolete: the shared part is one line]
- The netsim catalogue's « retired » skips the anchor, this one requires it gone (altitude 4): the netsim entries
  carry several edits whose anchors a retired entry may legitimately keep (MT1's form); a code entry has one anchor,
  and a retired one still found would hide a live mutant. [obsolete: different entry shapes]
- `go_mutants`' allow-list of Go roots for the file (reuse 6): the code catalogues hold TypeScript files too; the
  path jail (inside the repository, symlinks followed) is the general rule. [obsolete: TS catalogues]
- The test's own git helper and `Repo` wrapper (simplification 8, reuse 7): the tests need a commit identity and
  `check=True`, which the module's helper must not set. [obsolete: different needs]

## Verified

- `python3 -m unittest -v scripts/code_mutants_test.py`: CM1 to CM7 ok (CM7 now covers a whole catalogue removed,
  the last commit on main, and the failure outside a repository).
- `python3 -I scripts/code_mutants.py --check`: 54 catalogues, 0 problems, 0 stale.
- Before the changes: the gate's go-mutants (13 killed, R1 on its subtest after a green control run) and
  ts-mutants (4 killed) criteria passed; they do not read the script. The full gate runs on the final tree.
