# FR1b — reviews

## Specification

Reviewer: Claude Opus 5.5 (high), blind, as an Orca worker

Round 1 REVISE: the virtual clock created a new race, `run_until` checked `end() <= clock()` and a tick landing between
the two reads stopped `a` early (test_fail_independent failed 12/300 at rest, 3/60 under a 20 % quota, every failure
that stale pair); ten Python tests with the same real-time shape had no block; the TB1 citation and the wall-real
description were wrong. Re-check 1 REVISE: the clock-first fix held, but the fixture applied a held advance on any read
during TimeoutExpired, so the forced window was not guaranteed (deadline-before-clock escaped the witness half 4 times
in 48). Re-check 2: the advance applies only at the first read of a check; deadline-before-clock killed 40/40 in both
halves, clock mutants 4/4, FR1-7 100/100 at rest, the 20 tests passing.

Verdict: ACCEPT

Reviewer: Codex gpt-6-luna (high), blind, as an Orca worker

Round 1 REVISE: the rewritten tests, run on the tree whose `gate.py` has no seam, failed test_caps and
test_fail_independent; the witness evidence needed a reproducible replay; candidate_run_test.py and heavy_cap_test.py
assert elapsed time too. Re-check: the base-red criteria are named with their reason, plan § 6 replays the witness
exactly (20 tests OK), the other real-time tests are block TB2.
Re-check 2 (revision 2, the first-read rule of the fixture): plan § 6 replay, 20 tests OK in 8.6 s, the four seam
mutants killed, deadline-before-clock included.

Verdict: ACCEPT

## Code

The implementation is the witness both reviewers replayed (plan § 6 patch, `cmp` identical to
`~/inkwell-scratch/fr1b-witness/tree/scripts/gate.py`): the `wall` seam read by `read_wait`, `write_result` timed by
`clock`, and `run_until`'s check `clock() >= end()`.

Reviewer: Claude Opus 5.5 (high), blind, as an Orca worker — the seams are behaviour-neutral by default (`time.time`,
`time.monotonic`); the clock-first order holds in every interleaving; FR1's 33 mutants and the seam mutants killed.

Verdict: ACCEPT

Reviewer: Codex gpt-6-luna (high), blind, as an Orca worker — the patched runner matches the witness; 20 tests pass,
the four seam mutants die.

Verdict: ACCEPT
