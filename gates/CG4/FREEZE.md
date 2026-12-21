# CG4 — freeze notes

Base: `c53d3cd4` (main, WC1gr merged). Plan: `docs/plans/2026-12-21-cg4-g4-gate-evidence.md`. CG4, not COH-G4: block
ids need a digit before any hyphen (inventory).

## Red on the base, for the right reason

Every criterion was run verbatim on the base, and on a prototype outside the repository carrying the plan's sketch and
the tests CG4-1 to CG4-3:

| Criterion | Base | Reason | Prototype |
| --- | --- | --- | --- |
| py | 1 | `missing CG4-1` | 0, 22 tests |
| mutants | 1 | `missing CG4-1`: the guard runs first, so « no tests ran » cannot pass | 0, mutants A to E killed, each by its named test and subtest path |
| runner-tests | 0 | 108 tests (regression guard) | — |
| structure | 1 | gate.py does not name CG4 or the evidence rule; the skill and `docs/pitfalls.md` lack CG4 | 0 |
| inventory | 0 | guard | — |
| github | 1 | no candidate `run:` line (rule G-4) | — |
| simplify-report | 1 | no /simplify evidence yet | — |

G-1 to G-4: no problem. Caps 970 s within `max_minutes = 20`.

## Drafting and reviews

Drafted by an Orca worker (Claude Opus); three review rounds in `REVIEW.md`.
