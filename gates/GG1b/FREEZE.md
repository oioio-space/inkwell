# GG1b — freeze notes

Base: `c53d3cd4` (main, WC1g merged). Plan: `docs/plans/2026-12-21-gg1b-script-ref-boundary.md`. GG1b, not GG1: GG1 is
a finished block with a frozen gate.

## Red on the base, for the right reason

Every criterion was run verbatim on the base, and on a scratch tree carrying a draft fix (all exit 0 there):

| Criterion | Base | Reason |
| --- | --- | --- |
| cases | 1 | the guard functions `gg1b_boundary_test` and `gg1b_unresolved_test` and their calls are missing from `self_test()` |
| discriminates | 1 | `SCRIPT_REF` is still c53d3cd4's pattern |
| self-test | 0 | regression guard |
| boundary | 1 | every data path (`.json`, `.js.map`, `.sh.bak`, …) is truncated to a script; `unresolved` reports `x.js` |
| same-refs | 0 | 244 gates, 631 distinct gate-script pairs, per-gate closures identical (guard) |
| inventory | 0 | guard |
| github | 1 | no candidate `run:` line (rule G-4) |
| simplify-report | 1 | no /simplify evidence yet |

G-1 to G-4: no problem. Caps 550 s within `max_minutes = 10`.

## Drafting and reviews

Drafted by an Orca worker (Claude Opus); reviews in `REVIEW.md`.
