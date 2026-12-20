# FM1b-4j5 — freeze notes

Base: `a40360d2` (main, CMD1 merged). Plan: `docs/plans/2026-12-20-fm1b4j5-runner-reads-seal.md`.

## Red on the base, for the right reason

Each criterion was run once on the base with the gate's own commands (record in the plan, « Baseline and red-on-base
record »):

| Criterion | Exit | Time | Reason |
| --- | --- | --- | --- |
| structure | 1 | 0.08 s | `gen:` label, `SetRole de A` notes, no `stored` definition, §4.11.8 without rule 4 and the scope clause, no freeze commit; both corpus pins already match |
| go-protocol | 1 | 34.5 s | only the named tests absent on base passed 0 times (`TestHybridVectors/list-sealed`, `TestRefListSealRules` and 2 subtests, `TestRefListStandsFiltersNonStanding` and 5 subtests); nothing failed |
| ref-mutants | 1 | 0.05 s | no Go catalogue yet; the derivation checks were exercised offline (the plan's 9 mutants accepted, degenerate ones refused) |
| vitest-protocol | 1 | 8.7 s | 375 tests pass; `FM1b4j5-C2` absent |
| code-mutants | 1 | 0.05 s | no TypeScript catalogue yet |
| github | 1 | 0.05 s | no candidate `run:` line yet (rule G-4) |
| simplify-report | 1 | 0.04 s | no `SIMPLIFY.md` nor code review yet |

`types` (7.3 s) and `inventory` (5.8 s) are the project's usual checks, green on the base.

## Caps

Sum of caps 1440 s within `max_minutes = 30`. `ref-mutants`: 12 runs (3 controls and 9 mutants) at most 60 s each,
under 300 s; a control run measured 0.25 s cached and 1.18 s with a recompile. `list-sealed` and the new tests are
timed at the smoke, before the full gate; if one measures over its cap, the shape is revisited, the cap is not raised.

## Drafting and reviews

Drafted by Orca workers (Antigravity, then Claude Opus after Antigravity's quota ran out), integrated by the Claude
session; reviews in `REVIEW.md`.
