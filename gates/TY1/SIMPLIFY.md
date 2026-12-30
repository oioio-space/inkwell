# TY1 — /simplify

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=medium`), on the witness over the freeze commit
5b3ff082 (`git diff HEAD` plus `frontend/e2e/typing-deadline.spec.ts`, `frontend/src/editor/typing-deadline.mutants.toml`
and `frontend/src/editor/typingDeadline.test.ts`); the four angles (reuse, simplification, efficiency, altitude) worked
through in turn, without subagents.

## Findings

11 findings: 4 applied, 7 set aside. The shape is right: one yield after paint with one deadline, two callers, one
predicate for the runner's two sites.

- Reuse: N1, N2, N3 set aside.
- Simplification: A1, A2, A3 applied; N4 set aside.
- Efficiency: N5, N6 set aside.
- Altitude: A4 applied; N7 set aside.

## Applied

- A1 Simplification (`frontend/src/ui/afterPaint.ts:58`): the same task was queued in two forms, a closure for a hidden
  page and `setTimeout(go, 0, "paint")` after a frame; the second form in both.
- A2 Simplification (`frontend/src/ui/afterPaint.ts:52`): the type of the winner was spelled out twice in one function;
  `go` takes the type of `run`.
- A3 Simplification (`frontend/src/editor/amSync.ts:27-30`): the counter and its reader carried the same comment twice;
  one, on the exported reader.
- A4 Altitude (`frontend/src/ui/history/own-actor.test.ts`, E2E3d-R1, T2, T2b): `PAUSE - 50`, `PAUSE + 50` and
  `2 * PAUSE + 50` hid that they are the deadline's arithmetic. They derive from `PAINT_DEADLINE_MS` as `TYPED` and
  `WRITTEN`, with the same values (1 950 and 2 050 ms), so no assertion moves.

No measured effect: these are readability changes. Every mutant anchor is unchanged.

## Set aside

- N1 The typed-character helper (CodeMirror's `inputHandler` path) of `typingDeadline.test.ts:47` also exists in
  `amSync.test.ts`, `extension.test.ts`, `heading-watch.test.ts` and `own-actor.test.ts`: the copies differ (where the
  key lands, the user event) and three of the files are outside the diff. A shared testkit suits a coherence block.
- N2 The held-frames queue of `typingDeadline.test.ts`, `afterPaint.test.ts` and `own-actor.test.ts` (also
  `heading-watch.test.ts`): about four lines each; a shared file would be as long as what it removes. Same block as N1.
- N3 `openEmpty` in the e2e spec repeats part of `open` (`frontend/e2e/helpers.ts`): the clock and the init script must
  be installed before the page loads, which `open` does not allow. A hook there would change a helper every spec uses,
  without an e2e run in this review to prove it.
- N4 The two gates of `test_nothing_measured` (`scripts/gate_rehearse_test.py`) could be one loop: the expected
  outcomes are opposite, and two plain steps read better.
- N5 `cancel` does not call `cancelAnimationFrame`, so while a window is stalled each batch leaves one small callback
  until the next frame. Removing it would need a third state beside the flag, which must stay (the frame's task may be
  queued already: T4b, M5).
- N6 `flush` cancels a call that has just run: one `clearTimeout` of a cleared timer per batch, against a second path.
- N7 `observeTypedWrites` repeats the `globalThis` cast of its neighbours: the pattern of the whole file, which is
  not this block's to change.

`scripts/gate.py` and its two tests need no change. No `protocol/*` package is touched, so there is no mutation run.

## Verified

After the fixes, on the final code, the criteria of `gates/TY1.toml`, verbatim:

- `once`: exit 0.
- `vitest`: exit 0 (19 s).
- `code-mutants`: exit 0 (18 s), 9 of 9 killed.
- `fe-check`: exit 0 (7 s); Biome prints 25 warnings.
- `clock-lint`: exit 0 (6 s).
- Not run by this review: `e2e` (it needs the exclusive slot, and the machine must stay free of exclusive jobs); the
  guard and the rehearsal, which must see the final diff. The runner's tests were not replayed, their files being
  untouched by this review.

## After the blind code review (2026-12-30)

Applied from the blind code review of TY1:

- M1 `scripts/gate.py` (`unlocked_measurement`): with no record, a runner problem when the exit is green or the command
  never names `heavy.sh --exclusive`; test FR1-4c, FR1-4b and `stopped` updated. This replaces « `scripts/gate.py` and
  its two tests need no change » above.
- S1 `frontend/src/ui/afterPaint.ts`: `setTimeout(() => go("paint"), 0)` in both places, so the winner's name is
  type-checked. This undoes the form chosen by A1.
- S2 `frontend/e2e/typing-deadline.spec.ts`: E2 throws when `__inkwellSaveNow` is absent.
- N1 E2's title now says what it checks; its line is wrapped as Biome formats it.

Replayed on the final code, all exit 0: `once`, `vitest`, `code-mutants` (9 of 9 killed), `fe-check` (25 Biome
warnings), `gate_rehearse_test.py` (22 tests), `gate_resume_test.py` (22), `gate-selftest.py`, `lint:clock`. Not run:
`e2e`; the guard and the rehearsal, which must see this final diff.

Confirmation round (2026-12-30, integrator): S3 applied in `scripts/gate_rehearse_test.py` (FR1-4) and
`scripts/gate_resume_test.py` (`silent`): both commands now name `heavy.sh --exclusive` without reaching it, so the
green-exit half of `unlocked_measurement` is held by a test again (the mutant removing `code == 0 or` fails
`test_runner_problem` and `test_unlocked_measurement`; with the real code both files pass, 22 tests each).
