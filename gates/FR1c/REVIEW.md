# FR1c — reviews

## Specification

Reviewer: Codex gpt-6-luna (high), blind, as an Orca worker

Round 1 REVISE: root cause and fix supported, caps and mutant evidence sound, a three-way merge of gate.py with FR1b
clean; but plan § 7 said FR1b does not edit gate.py, and the combined runner test with FR1b was not established.
Re-check: the merge facts are accurate, the combined tree (FR1b tip, FR1c freeze set, witness) passes the runner tests,
FR1c-1 covers declared and synthetic drift, the sidecar network evidence rests on the fetch package tests.

Verdict: ACCEPT

Reviewer: Claude Opus 5.5 (high), blind, as an Orca worker

Round 1 REVISE (replay red on the base for the stated reason; py, mutants 5/5 on the witness): plan § 7 and FREEZE.md
wrong on FR1b and on a PROGRESS.md conflict; FR1c-1 saw only `mise run` steps, so a non-mise step would drift
silently; MB1 fails in three packages (internal/typst too); FR1-10 does not cover the real pnpm step. Re-check: all
seven findings answered; py and runner-tests replayed on the combined tree (109 tests). Two non-blocking nits, applied
in the witness before the rehearsal: `drift()` now also sees `cp`, `tar`, `rsync`, `install`, `node` and `scripts/`
paths outside the chain (each probed: refused), and the `build()` docstring says FR1-10 covers only the set-up loop.

Verdict: ACCEPT

## Code

The implementation is the witness both reviewers replayed (`~/inkwell-scratch/fr1c-spec/witness-impl.patch`, applied
on main after FR1b with a clean three-way merge of `scripts/gate.py`), plus the two nits of the Opus re-check, applied
before the freeze rehearsal (0 findings).

Reviewer: Claude Opus 5.5 (high), blind, as an Orca worker — py, mutants (5/5 killed by a FAIL of the named test),
replay and runner-tests replayed on the witness and on the combined FR1b + FR1c tree; the sidecars come from the base
tree's own pins and the download cache, never the network at run time, never copied from the worktree.

Verdict: ACCEPT

Reviewer: Codex gpt-6-luna (high), blind, as an Orca worker — the witness criteria, the mutant catalogue and the
combined runner tests (109) replayed.

Verdict: ACCEPT
