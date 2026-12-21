# CG5 — freeze notes

Base: `a748b7a2` (main, GE1 merged, CG5 filed). Plan: `docs/plans/2026-12-21-cg5-prepush-evidence.md`.

## Red on the base, for the right reason

Every criterion was run verbatim (`bash -c`, from the worktree root) on the base, then on a prototype in the block's
worktree (uncommitted) carrying the plan's rule and the tests CG5-1 to CG5-3:

| Criterion | Base | Reason | Prototype |
| --- | --- | --- | --- |
| py | 1 | `missing CG5-1` | 0, 15 tests |
| mutants | 1 | `missing CG5-1`: the guard runs first, so « no tests ran » cannot pass | 0, A, B, C killed, each by its named test (B, C by the subtest path) |
| replay | 1 | `the pushed tip a5d51dda730a differs from the run's head dfc1dd0148de in gates/ORC2/GITHUB.md`, the refusal of 2026-12-21 | 0 |
| runner-tests | 0 | 118 tests (regression guard) | 0, 118 tests |
| structure | 1 | exempt_for takes no has_gate; tree_problems has two filters; the skill and `docs/pitfalls.md` lack CG5 | 0 |
| inventory | 0 | guard | 0 |
| github | 1 | no candidate `run:` line (rule G-4) | 1, same (no run yet) |
| simplify-report | 1 | no /simplify evidence yet | 1, same |

The CG5 tests on the base code: CG5-1 fails with « run 7: the pushed tip … differs from the run's head … in
gates/ORC2.json » and « … in gates/ORC2/GITHUB.md »; CG5-2 and CG5-3 pass (guards).

Mutant D (« has_gate reads the tip », plan reason 2): every CG5 and PP test passes on it (PP-10 errors only in the
copy, which has no `.githooks/`), so it is equivalent on the verdict (the listed paths may differ: CG5-3) and stays out
of the loop.

G-1 to G-4 (`deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem`, `candidate_problem`): no problem. Caps 940 s
within `max_minutes = 20` (1 200 s).

## Specification review, finding 3 (2026-12-21)

CG5-2 gained the other diff shapes of `--no-renames` (plan, « Named tests »): `gates/ORC2.toml` deleted at the tip
(refused), renamed to `gates/ORC3.toml` (both paths refused), and ORC2's evidence `gates/ORC2/GITHUB.md` or
`gates/ORC2.json` deleted at the tip (passes). The mutants' `want` patterns are unchanged. Criteria rerun verbatim on
the prototype (logs `/home/mathieu/nc-scratch/cg5/proto2/`):

| Criterion | Exit | Seconds | Output |
| --- | --- | --- | --- |
| py | 0 | 3.1 | 15 tests, OK |
| mutants | 0 | 4.9 | A killed (CG5-1), B (CG5-2 `path='gates/N/REPORT.md'`), C (CG5-2 `path='gates/ORC2.toml'`) |
| replay | 0 | 0.1 | the pushed tip a5d51dda matches GE1's run head dfc1dd01 outside exempt paths |
| structure | 0 | 0.0 | no problem |

The CG5 tests on the base code (`candidate_run.py` of `a748b7a2` in a copy of `scripts/`): CG5-1 and the two
`deleted_evidence` subtests fail, each with « differs from the run's head … in » the deleted evidence path; the
deletion and rename subtests of `gates/ORC2.toml` pass (guards).

## Specification review, Opus (2026-12-21)

Review `/home/mathieu/nc-scratch/cg5rev/opus-review.md` (verdict REVISE), applied:
- Finding 2 (mutant E, « has_gate reads the working tree », as `gate.candidate_problem` does, survived): CG5-2 gained
  subtest `untracked_gate='gates/N.toml'` (`main` takes `gates/N/REPORT.md` after the run, `gates/N.toml` untracked in
  the pushing checkout only; refused, the report named), and E joined the `mutants` loop with that subtest as `want`.
  On E only that subtest fails (`FAILED (failures=1)`, plus the copy's PP-10 error). D rerun on the new tests: still
  survives (26 tests, the copy's PP-10 error only).
- Finding 1 (pre-existing: a range lot exempts its own `gates/L.toml` and `gates/L/**` after its run): not fixed here;
  the plan names it as a known residual with the reviewer's reproduction, block CG6.
- Findings 3, 4: CG5-3's text (the refusal names `gates/P.toml` and `gates/P/REPORT.md`) and D's equivalence (on the
  verdict, not the output) corrected in the plan, this file and the gate's header.
- Finding 5: `replay` needs no fetch of its own; it calls `tree_problems`, which fetches a missing head. Precondition:
  `dfc1dd01` local or reachable on `origin` (`candidate/ge1`; `git cat-file -e dfc1dd01` holds in the main repository).
- Finding 7: the new-gate skill's CG5 sentence rewrapped to 120 columns. Finding 6 (`functools.cache` on `at_head`)
  is left to `/simplify` (step 3). Finding 8: caps unchanged, 940 s.

Criteria rerun verbatim on the prototype (logs `/home/mathieu/nc-scratch/cg5/proto3/`):

| Criterion | Exit | Seconds | Output |
| --- | --- | --- | --- |
| py | 0 | 3.4 | 15 tests, OK |
| mutants | 0 | 5.9 | A (CG5-1), B (`path='gates/N/REPORT.md'`), C (`path='gates/ORC2.toml'`), E (`untracked_gate='gates/N.toml'`) killed |
| replay | 0 | 0.2 | the pushed tip a5d51dda matches GE1's run head dfc1dd01 outside exempt paths |
| structure | 0 | 0.0 | no problem |

G-1 to G-4 rerun: no problem.

## Drafting and reviews

Drafted by an Orca worker (Claude Opus 5.5, effort medium). Specification reviews: Codex (applied, finding 3), Opus
5.5 effort high (REVISE, applied above); second round pending.
