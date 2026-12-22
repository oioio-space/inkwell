# CG6 freeze

Gate `gates/CG6.toml`, plan `docs/plans/2026-12-22-cg6-evidence-classifier.md` (revision 1, after the blind reviews of
Codex and Opus). Rule G-5 format: each criterion has `expect` (and `red_because` when red).

Freeze set (uncommitted, worktree CG6 at `main` 508f2a32): the plan, the gate, this note, `.env.reference`
(`INKWELL_CG6_SEEDS`) and `docs/autonomous-decisions.md` (D2, PP-12 flipped). Each criterion's command run verbatim
with `bash -c` from the tree's root (scratch runner reading `gates/CG6.toml`, sequential), 2026-12-22, development
machine shared with other workers' heavy jobs (netsim, MB1, RDV2, `go test -race`), so `heavy.sh` slot waits appear in
the wall times below.

## Base (the worktree: base plus the freeze set)

Runs at 09:49 and 10:03 CET (Task 1's runs at 08:40-08:50 gave the same exits).

| Criterion | Expect | Cap (s) | Exit | Seconds | Result |
| --- | --- | --- | --- | --- | --- |
| probe | red | 90 | 1, 1 | 1.1, 1.4 | 6 cases not refused: pre-push (a) `gates/ORC2.toml`, (b) `gates/ORC2/x.py`, (c) `gates/Q.toml` + `gates/Q/x.py`, (own) `gates/GE1/x.py`, gate mode (own), lot-free `gates/.toml` + `gates/.json`. Matches `red_because`. |
| py | red | 120 | 1, 1 | 0.0 | `missing CG6-1`. |
| mutants | red | 540 + 60 | 1, 1 | 0.0 | `missing CG6-1`. |
| replay | pass | 60 | 0, 0 | 0.2, 0.2 | 11 real pushes match their run's head with the lot as the only owner. |
| runner-tests | pass | 180 | 0 | 33.0 (Task 1: 33.6, 33.8, 34.3) | 125 tests OK. |
| structure | red | 20 | 1, 1 | 0.1 | `CG6 structure: [...]`, every item missing (one `classify` definition, `exempt` still defined and called, callers, signatures, docs). |
| inventory | after-candidate | 60 | 0 | 5.4 | 0 unfiled items. The 09:49 run found 7 untagged open items in the revised plan; tagged (`→ CG6`, `[obsolete: …]`) or reworded, then 0. |
| github | after-candidate | 180 | 1 | 0.1 | `gates/CG6/GITHUB.md names no « run: <id> » line`. |
| simplify-report | after-candidate | 20 | 1 | 0.1 | SIMPLIFY.md and REVIEW.md absent. |

G-rules on this tree: `deadline_problem` None (caps 1 330 s <= 1 380 s, `max_minutes = 23`), `spec_tests_problem`
None, `gate_pkgs_problem` None, `candidate_problem` None; `freeze_problem` asks only for `gates/CG6/REHEARSAL.md`.

## Witness (a prototype of the code and the named tests)

`~/inkwell-scratch/cg6-witness`: a clone of the worktree at 508f2a32 plus the freeze set, a prototype of
`scripts/gate.py` (`classify`, `exempt` removed, `candidate_problem` at the merge-base, `freeze_delta`,
`candidate_digest`) and `scripts/candidate_run.py` (`code_paths`, `tree_paths`, `needs_run`, `tree_problems` and
`check` without `lots`), the named tests (CG6-1 and CG6-3 in `candidate_push_test.py` with PP-12 rewritten, CG6-2 in
`candidate_run_test.py`, CG6-4/5/6 in the new `evidence_classifier_test.py`), `mise.toml` `test:py`, and one line in the
skill and `docs/pitfalls.md`. Two full passes at 09:50 and 10:01 CET.

| Criterion | Exit | Seconds (pass 1, pass 2) | Result |
| --- | --- | --- | --- |
| probe | 0, 0 | 567.4, 65.8 | every case refused; the wall time is a `heavy.sh` slot wait (the cap starts once the slot is held) |
| py | 0, 0 | 21.1, 16.3 | 43 tests OK |
| mutants | 0, 0 | 11.1, 9.4 | A-H each killed by its named test, matching `want` |
| replay | 0, 0 | 0.1, 0.1 | 11 pairs |
| runner-tests | 0, 0 | 33.1, 31.6 | 125 tests OK |
| structure | 0, 0 | 0.1, 0.1 | no item |
| inventory | 1, 1 | 1.9, 1.5 | artefacts of the clone only: its `origin` is the worktree, so the worktree's local branches NC1, ux10 and one Orca branch read as unmerged `origin/*` branches, and `gh run list` finds no GitHub remote; the worktree itself gives 0 |
| github | 1, 1 | 0.0 | no candidate run (after-candidate) |
| simplify-report | 1, 1 | 0.0 | no review yet (after-candidate) |

## Caps, measured on the witness

- `py`: the four files, 43 tests, three dedicated runs `Ran 43 tests in` 16.1, 16.2, 16.3 s, and 17.4 s and 36.2 s on a
  loaded machine (the mutant-isolation runs below). Cap 120 s: rule G-5's cap / 1.5 = 80 s, over twice the slowest.
- `mutants`, per mutant (`heavy.sh --timeout 60`, one test with `-k`): `Ran 1 test in` A 0.30, B 1.08, C 0.54, D 2.26,
  E 1.06, F 0.49, G 3.80 (the old G), H 0.07 s. Whole loop 9.4 and 11.1 s without slot waits; 61 s in a run where
  mutant A waited 50 s for a slot. Outer cap 540 s = 8 x 60 + 60 for the copies.
- The outer `timeout -k 10 540` of `mutants` counts `heavy.sh` slot waits (each inner cap does not): under the full
  gate, alone on the machine, there is none; in a rehearsal or `done` on a machine whose two heavy slots stay taken for
  more than about eight minutes it can expire. The rehearsal credits slot waits to the run (`INKWELL_HEAVY_WAIT_FILE`),
  so run it with the slots free.

## Mutant isolation (review item: a mutant that only P1 kills)

Each candidate run against all four test files (scratch `only_mut.sh`, a copy of `scripts/` with the mutant inserted):
- the first G, « the gate mode enumerates with `git diff <head>` plus untracked files », failed CG6-5 (35 seeds) but
  also CR-4 (`test_cr4_untracked_file_equal_to_the_head_is_accepted_and_deletions_are_refused`): dropped;
- the frozen G, « the gate mode reads `gated` in the working tree », fails CG6-5 only (14 of 40 seeds; 36.2 s on a
  loaded machine).

PP-10 errored in both runs. The cause is the copy, not the mutant: the copy has no `.githooks/pre-push`. Confirmed on an
unmutated copy: the same `FileNotFoundError`. The `mutants` criterion never runs PP-10 (each mutant runs `-k` its named
test).

## Not done here

The worker may not stage files, so the integrator, after staging the freeze set:
- runs `python3 scripts/gate.py --rehearse CG6` (rule G-5), with the heavy slots free;
- adds `gates/CG6/REHEARSAL.md`.
