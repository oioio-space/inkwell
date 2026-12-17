# FM1b-4f2 — review of plan and gate before the freeze

Reviewer: Claude Opus (blind, standard tier), two rounds.

## Round 1 — REJECT (3 major, 7 minor), all taken

| # | Finding | Taken as |
|---|---------|----------|
| 1 | `--owners` leaves out `internal/bridge` and `internal/app` | both appended to the go-test packages |
| 2 | Split plan promised `fm1a`/`fm1b2a` mutants and fuzz unchanged | FM1a's eleven replayed; fm1b2a and fuzz set aside with reasons (plan §2) |
| 3 | Caps unmeasured | measured, `FREEZE.md` |
| 4 | code-mutants inner caps over the outer | inner 60 s, outer 450 s, one control per filter |
| 5 | D must compare with `fact.plain`; resync clears both | plan §1 D |
| 6 | No mutant on `resync`, `#place` | `resynckeep` (FM1a-T6i); `#place` hangs, → FM1b-4f3 |
| 7 | Vector vocabulary ambiguous | seven setup booleans, expected refusal derived from Go's order, `.md` paths |
| 8 | Other impossible setups | refused by the gate, stated in the plan |
| 9 | `r.plain` regex easy to dodge | any `path === r.plain` forbidden |
| 10 | Log text changes | stated in the plan |

## Round 2 — ACCEPT (2 minor), both taken

- go-mutants outer cap below the sum of inner caps: 1 080 s.
- vitest cap 300 s: measured 50 s (FREEZE.md); the test count floor set to 850 (879 on the base).
