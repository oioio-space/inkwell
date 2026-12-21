# NC2b — reviews

## Specification

Reviewer: Claude Opus (blind, separate Orca worker, effort high) and Codex gpt-6-luna (cross-family, Orca worker,
effort high)

Round 1, both REVISE: Opus F1-F14 (mutant patches leaking between model jobs, crossing excess measured against the
wrong bound, the short set and unknown sets of the fixture not pinned, guard overrides, phase-aware truth, reducer
carrying partial events, structure checked by name only, and wording); Codex on unqualified exactness claims and
criterion gaps. All applied or rebutted on the code (report, Revision 1).

Round 2: Codex ACCEPT; Opus REVISE, measured on the prototype: N1, mutant M3 (no window replay) refused 0 of 240
stalled runs, so `model` could not kill it; M3 moved to `replay`, killed on a loss burst inside the fixture gap. N2,
unknowns accepted without bound: a « silent » refusal added. N3, the stale-known proof now uses the previous step's
time (`links.go:381` evaluates before logging). N4, a vacuous sweep branch removed.

Round 3: Opus ACCEPT with N5 (state that `unknown_allowed` does not go through `replay_windows`, `short` does); Codex
REVISE: the « silent » refusal could reject an honest history (fewer than two samples, span under W/2 or fewer than N
sent keep the figure unknown without any logged figure for W). Integrator decision: refuse an unknown only when the
qlog proves step 5's conditions. The drafter showed the qlogs carry no hand-over or read instants, so that proof is
impossible: the « silent » refusal was dropped, stale-known kept, the power cost filed as LPO1, and `replay` now
requires a dead prober to pass, so a reintroduced silence rule is killed. M4 also runs at the CI magnitude.

Round 4: both ACCEPT. Opus replayed `replay` verbatim on the prototype and on the round-3 shim (killed only by the
dead-prober check) and confirmed M4 deterministic (per-job seeds, ordered map). Text edits R4-1 and R4-3 applied;
R4-2 (C4 would catch an early dead prober) refuted on the code by the drafter and checked by the integrator
(`links.go:297-303` falls back to QUIC's RTT).

Verdict: ACCEPT
