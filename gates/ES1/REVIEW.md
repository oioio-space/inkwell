# ES1 — cross-family reviews

## Specification

Plan `docs/plans/2026-12-17-es1-changeat-replay.md` and gate `gates/ES1.toml`, before the freeze, one round.

Family: OpenAI Codex (gpt-6-luna, effort high, read-only)
Verdict: ACCEPT

| # | Finding (minor) | Taken as |
|---|-----------------|----------|
| 1 | `vitest` accepted any skipped, pending or todo test: an unrelated test turned skipped would pass | only the six tests not run on main e3979afb (benchmarks X04b-B1..3, ED1-B1, FM1a-B1, the EXT-09 todo) may be other than passed |
| 2 | The `fc.commands` model covers `mergeOutside`, not ExternalSync's read loop; the race rests on X1 and X2 | kept: X1 and X2 are named, deterministic and each kills a mutant (`noecho`, `alwaysstop`); the loop is sequential code driven by awaits, a deterministic order covers it |

Codex found the root cause and the design sound on Automerge 3.5.0 (clone with the device's own actor, the clone's new
changes applied once to the live document, a throwing piece leaves the live document untouched), the three callers
covered, the echo suppression unable to hide a different outside write, and the §3 exception to TLA+/Alloy credible.

Before the review, the session removed one criterion from the draft: ES1-B, a real-time ratio (`writeAt` ≤ 1.35 × the
library's chain), which fails under load (rule 16); it is an indicative benchmark (rule 8), with its `perpiece` mutant.

## Code

The implementation (`writeAt`, `writeAtHandle`, the three callers, the echo stop, tests, mutants, Biome rule), after
the `/simplify` pass, one round.

Family: OpenAI Codex (gpt-6-luna, effort high, read-only)
Verdict: ACCEPT

No major finding: the three callers keep their semantics, `writeAt` matches the replay and failure rules, and the echo
stop still loops when the re-read differs from both the merged text and the projection's own write (ES1-X2).

| # | Finding (minor) | Taken as |
|---|-----------------|----------|
| 1 | ES1-P4 (`writeAt.test.ts:245`) would compare the heads with the same snapshot twice | not found in the tree: P4 checks heads, text and actor once each, then that a later change works and saves |
