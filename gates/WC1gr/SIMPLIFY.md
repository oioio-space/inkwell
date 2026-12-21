# WC1g /simplify

Reviewer: Claude Opus (session), with four Sonnet cleanup reviewers (reuse, simplification, efficiency, altitude)

Scope: `git diff HEAD` of the block:
- `cmd/inkwell/wc1_native_test.go`;
- `cmd/inkwell/wc1_walkwait_test.go` (new);
- `frontend/src/editor/sharedPresence.ts`;
- `frontend/src/workspace/nativeCloseProbe.ts`;
- `scripts/wc1-webkit.sh`;
- the plan.

## Applied

- **Incremental transcript read.** `wait` reads only the new bytes of `events.jsonl` (`readNew`: byte offset plus a
  pending partial line). It used to re-read and split the whole file on every 5 ms poll. With a 240 s budget, a
  state loop that keeps answering would have made this quadratic on the contended runner.
- **One poll loop.** `pollUntil(t, p, what, cond)` owns the deadline, a 20 ms sleep and the expiry message.
  `awaitNative`, `waitSelection`, `renderersGone`, `awaitProjection`, `joinRestarting` and `cleanExit` use it, where
  there used to be five hand-written loops. `awaitNative` and `waitSelection` used to spin without a sleep.
  `walkSpan.late()` and `walkSpan.remaining()` write the elapsed-time text and the time left once.
- **`walkWindow`.** One `LoadOrStore`, and the entry is deleted in `t.Cleanup`.
- **Bounded read record.** The last events read are kept in a fixed 20-entry ring, `readRing`, instead of an
  unbounded slice.
- **`projectionDiff` returns `error`.** `assertProjection` checks once and `awaitProjection` polls.
- **Unit-test helpers.** `spanFor` takes one clock read. `transcriptProcess` returns the process only. The late
  event is sent after a plain `time.Sleep`.
- **Goodbye cause.** A stale goodbye can no longer satisfy the check. `sharedPresence.ts` exposes
  `peerRemovals()`, which returns `{count, last}`, and the probe reports both. `SHEET-MU-01b` reads the count before
  the close, then requires it to have grown and the last cause to be `goodbye` (altitude reviewer).

## Set aside

- **Duration literals in `wc1_walkwait_test.go`.** These durations are written as text and parsed by
  `time.ParseDuration` (`testDuration`). The altitude reviewer called this a loophole in the frozen `bounds` scan.
  Its alternative was to derive the test deadlines from `walkBudget` fractions; that hides the value the same way
  and reads worse.
  - These are deadlines of the helper's own unit tests, not waits of the walk on the app. The rule the scan stands
    for is about the walk's waits, but it is line-based and cannot tell the two apart.
  - The helper's comment says why it uses text. A gate change (an allowed `testDuration` form) would need a
    superseding gate for no gain in proof.
- **Probe-owned subscription instead of the module-level observation in `sharedPresence.ts`.** The probe cannot reach
  the presence lease, which is taken in `editor/presence.ts`. A callback threaded through the lease would touch more
  product code than one observation-only counter. The plan's tier line says so.
- **Inlining `testEnd` in `walkWindow`.** `gofmt` would split the `if` across lines, and the frozen `bounds` check
  needs `Deadline()` and `.Add(-30 * time.Second)` on one line. Also, `min` does not accept `time.Time`.
- **A shared `newNativeProcess` constructor** for the unit tests and `nativeProcessStart`. It is optional: the fake
  process sets the fields `wait` reads, and the mutants below show that the tests observe them.

## Verified

- `gofmt -l cmd/inkwell` is clean, and `go vet -tags wc1native ./cmd/inkwell` exits 0.
- The gate's `bounds` and `lost` commands pass verbatim. `lost` matches the `-run` pattern of `wc1-webkit.sh`
  against the four names.
- Helper mutants were replayed against the rewritten tests, and all three are caught:
  - the deadline is ignored: the test hangs and is killed by its timeout;
  - the first event read is returned: `TestWalkWaitLost` and `TestWalkWaitLate` fail;
  - the expiry message drops the events seen: `TestWalkWaitLost` fails.
- `biome check` passes on the two TS files, and vitest `src/editor/sharedPresence*` passes 10 of 10.
- One unconstrained native walk passes every subtest: Close 18.7 s, Recovery 51.3 s, and `SHEET-MU-01b` with a new
  goodbye.
- After the code review (gates/WC1g/REVIEW.md, « Code »):
  - Removals are counted separately as goodbyes and prunings. `SHEET-MU-01b` polls until a new goodbye arrives with
    no new pruning, instead of checking the cause once.
  - `wait` scans the transcript once more before it declares an expiry.
  - The span starts in `nativeProcessStart`.
  - A `-timeout` that leaves no budget fails with an explicit message.
  - The three helper mutants were replayed again and are still caught. Vitest `sharedPresence` passes 10 of 10
    after biome's formatting. The unconstrained walk into `impl3` passes every subtest.
- Scope, fixed after the cross-family review (Codex): page-wide counts let another document's goodbye (the root's)
  stand for the sheet's, while an update cleared the sheet's cells. Removals are now counted per `Presence` entry and
  the probe reads the shown document's (`peerRemovals(workspace.file.handle)`); the wrong document reads zero and the
  walk fails. Vitest « WC1g removals are counted per document » passes and fails on a one-shared-counter mutant.
- Cross-family review (Antigravity), applied: `wait` scans once more when the app exits, so an error written just
  before the exit is reported; TestWC1NativeRecovery checks the projection through the reopened process. Set aside:
  the EndSession select bounded by `closeDeadline` is the W-4 contract the gate freezes (GNOMELogout passed 8/8,
  including at 25 % CPU).
- Delta after this report, reviewed: `frontend/src/editor/sharedPresence.fm1b4j2b.test.ts` binds each document handle
  separately instead of destructuring a tuple (svelte-check, `noUncheckedIndexedAccess`); same assertions, typing only;
  `fe:check` 0 errors, 2,691 tests pass.
