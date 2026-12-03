# E2E3d /simplify review

Reviewer: Opus (code review 2026-12-03), findings applied

Diff: `frontend/src/history/log.ts` (`authorActor`, `stepsOf`, `personOfMine`), `people.ts` (`authorBook`),
`frontend/src/editor/amSync.ts` (`typingWaits`), `frontend/src/ui/history/history.svelte.ts` (`#wroteHere`, `#settle`,
`#claim`, `#owedFrom`), tests (`log.test.ts`, `own-actor.test.ts`, `amSync.test.ts`), `own-actor.mutants.toml`.

## Applied

- One pure function carries OA-1 (`authorActor`, one regex plus a level-zero check); the rule lives in its one doc
  comment, OA-2 and OA-3 in the one doc comment of `#settle`. No format knowledge anywhere else.
- Authorship is mapped once, at the source: `stepsOf` gives `Step.actor` already mapped, so `sessionsOf`, `claimsOf`,
  the margin, filters and every screen need no change. Only the comparisons with this device's own actors map their own
  side (`personOfMine` and `authorBook` build the mapped set once, `#wroteHere`, `#owedFrom`, `#claim`).
- `typingWaits` and `whenWritten` share one private `waitingEditor` lookup (the plan: `whenWritten` reuses it).
- OA-3 is one line (`flushTyped(handle)` in `#claim`, after the guards, so a claim that writes nothing flushes nothing),
  not a second flush in each of the three callers.
- OA-2 is one early return in `#settle`, restarting the pause with the existing `#armClaim`; the key's own write
  re-arms it through the existing `#wroteHere` path, so no new timer or state exists.
- Opus findings: (1) T7 states plainly that the clone path is a robustness case the app does not reach today (the app
  isolates in place, where `before` is stale and the event also reports the device's own latest change, so a raw
  comparison already re-arms); M4 guards a future path; a new T7b covers the in-place write (claim at that change's
  time + CLAIM_PAUSE_MS). (2) T4 asserts an eleven-byte level and a two-byte zero level return their input, and a
  100 000-character base completes in under 200 ms. (3) T9 takes the key's change as the one in the current heads
  written by this actor, not by deps or maxOp.
- The history import line of `log` merged into one (`authorActor, DeviceClaim, Session, textAt`).

## Set aside

- Mapping the actor in `authorBook` and `sessionsOf` as well as in `stepsOf`: steps are already mapped, a second map
  would only hide a missing one (M3 proves `stepsOf` is the place).
- Storing `myActors` already mapped in `visit.ts`: the raw ids are what the device wrote under and what the
  localStorage already holds; mapping on read keeps stored data unchanged.
- A flush before every claim in the pause path: at the pause nothing waits (OA-2), so it would be dead code.
- Not touched, filed in the plan: `watchHeadings` in `normalize.ts` compares raw actors (→ X04b); a visible window that
  stops painting (→ TY1).
- T7 writes on a clone, a robustness case the app does not reach today (see Applied); the in-place write is T7b.

## Verified

Red first, on the code before the change (each test run alone, then the set):
- D1 and T9 are green on the old code by design: D1 pins Automerge 3.5.0's derivation, T9 pins OA-4 (kept behaviour).
- T4, P1: red with `authorActor` the identity (`expected '13b2230901aa01…' to be 'aa01…'`), green with the function.
- T5, T6: red with the function in place and `stepsOf` raw (`expected Set{ X, derived } to equal Set{ X }`; three
  visible sessions instead of one), green after `stepsOf`.
- R1: red for the right reason with `typingWaits` real and the history unchanged: the document holds
  `13b2230901…` besides the device's actor (`no actor but this device's`), the claim written at the pause.
- T2, T2b: red on the old `#settle` (the claim is written at the pause: the key waited no more, the precondition
  `typingWaits` was false right after the pause, the key lost in T2b).
- T3: red on the old `#claim` (`detach: no isolated actor`; `pagehide` passes with the history after the editor, as
  predicted, fails with the history before it), green with `flushTyped`.
- T7: red on the old `#wroteHere` (`expected [ 2000 ] to deeply equal []`: the claim at the first pause, not re-armed).

After the change: `vitest run src/history src/ui/history src/editor/amSync.test.ts`: 139 passed, 0 failed (10 files;
the gate's JSON check: the 11 named tests passed); `svelte-check --threshold error`: 0 errors; `biome check` of the touched
files: clean; gate `code-mutants` command run from the worktree root: M1..M8 all killed, each by its own rule's tests
(M1 T4/P1/T5/T6, M2 T4/P1, M3 T5/T6, M4 T7, M5 R1/T2, M6 T2b, M7 T3, M8 R1/T2).
Not run by this draft (the integrator runs them): `e2e-webkit`, `netsim`, `inventory`, the gate itself.
