# E2E3j /simplify review

Reviewer: Opus (review 2026-12-03), findings 1-5 applied

Diff: `frontend/src/history/log.ts`, `graph.ts`, `log.test.ts`, `versions.test.ts`, `testdata/e2e3j-trace.json`,
`claim-session.mutants.toml`, `frontend/e2e/history.spec.ts`.

## Applied

- One early `continue` in `sessionsOf` carries the claim; no second pass, no second data structure. `to`, `last` and
  `carried` are the only new session state, and the rules CS-1..CS-6 sit in the one doc comment of `sessionsOf`.
- `lastHash` became `lastOwn` (the last step that is the session's own): the visit check of CS-4 needs nothing more.
- `sessionsBefore` skips the carried indices with a moving pointer into `carried` (sorted), no `Set` per session.
- `graph.ts` reads `s.last` (two lines); no other consumer of a session's range exists (checked: the others read
  `before` / `after` / `id`).
- The properties build their steps and their oracle in the test itself; P2's reference grouping is a second,
  differently-shaped implementation (drop, then group), so it cannot share a defect with `sessionsOf`.
- Opus findings: (1) P1: a non-carried claim takes the time of its latest dependency (BASE if none), so a dependent's
  skew matches the `stripped` oracle; the counterexample (bob action, alice claim not carried, bob edit back 2 on the
  claim) is a fast-check `examples` entry. (2) E2E3j-E1 reads `startedAt` after Bob's first keystroke and requires the
  claim at or before `endedAt - 400` (two keystrokes after it). (3) Bob types at the document start, out of reach of
  Alice's text. (4) This file. (5) The plan's E2E paragraph matches the test.

## Set aside

- Carrying by position inside `joins` (one condition) instead of an early `continue`: the carried claim must skip the
  skew and `end` updates, so the early exit is the smaller code.
- Treating every claim's time as "latest of its dependencies" (also for a claim that is not carried): changes the
  skew of a person's own claims, which is out of scope (CS-6: own claim unchanged); P1 gives non-carried claims the time of their latest
  dependency (0 if none) instead, so they cannot look backward.
- A shared `Step` factory in `testkit.ts`: used by this file's tests only; the local `chain` helper stays there.
- E2E3j-E1: neither side clears the document (a clear is a change that would write the claim too early); the Bob
  entries of earlier runs are counted first and subtracted.

## Verified

- vitest `src/history src/ui/history`: all green; the 15 named E2E3j tests pass, T1/R1/T4/T5/T6/T7/T8/T9/P1/P2 were
  red on the code before the change (T2, T3, T4b, D1 describe behaviour that was already right and stay green).
- Code mutants M1..M10 each killed by their listed test (criterion `code-mutants`, run locally).
- E2E3j-E1 on WebKit, five repeats, no retry: 5/5 passed twice on the final spec (`.task/e2e3j/e2e-webkit-e1-pass1.log`,
  `.task/e2e3j/e2e-webkit-e1.log`, `exit 0`). Three earlier runs of the draft spec failed 1/5 (always the first, cold
  repeat; Alice's first claim was written 3-6 s before Bob typed): the claim that lands in Bob's typing is now Alice's
  rename claim, written at a moment the test chooses.
- Code mutants M1..M10 each killed (`.task/e2e3j/mutants-final.log`, exit 0); vitest `src/history src/ui/history`
  98/98 (`.task/e2e3j/vitest-final.log`); P1 at numRuns 20000, three seeds, green (`.task/e2e3j/p1-many-{1,2,3}.log`).
- T5/T6 were red before the change only because the `carried` field did not exist.
