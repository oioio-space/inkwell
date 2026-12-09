# NI2bw /simplify review

Diff: test code only (`frontend/src/net/testkit.ts`, `one-epoch.test.ts`, `receiver-restart.test.ts`,
`restart-resends.test.ts`); no production behaviour change. Titles, pinned assertions, the NW1-NW6 anchors and the
no-settle anchors of `gates/NI2bw.toml` are untouched.

## Applied

- [done] One home for the duplicated helpers in `testkit.ts`: `scripted(mod = real, over?)`, `Kit.device(mod, net, id,
  over?, tap?)` (the optional `tap` sees each outgoing frame and drops it by returning false), `advance(ms, step)`,
  `heads`, `real` and `Mod`. `mod` is still a parameter, so `withMutant` passes the mutant module in. `one-epoch` and
  `receiver-restart` use them; `receiver-restart` keeps only its drop switch (`out`, via `tap`). Two copies of
  `scripted`, two of `device`, three of `heads` and one of `advance` are gone.
- [done] `handshakeType(data)` and `recordEvents(adapter)`: one frame decoder and one event recorder replace the
  per-helper ones (`device`, `scripted`, `handshakes()`).
- [done] `lateScenario` clears the `hs` and `events` logs at the mark instead of returning `from` offsets; the callers
  read the logs whole (no `slice`).
- [done] `advance(20000, 100)` followed by `untilFake` is one `vi.advanceTimersByTimeAsync(20000)`; the 60 s sweep of
  `checkLateAnswered` is kept. The convergence is still asserted by the checks (`hy.doc().n`, `heads`).
- [done] The orphan "Polls cond every few milliseconds..." comment sits on `until` again.
- [done] A comment at the NW6 case says why `useRealTimers` and `restoreAllMocks` precede the dynamic import of the
  mutant.

## Set aside

- Sharing `lateScenario` between the two frozen tests (#5): the gate pins their titles and NW3's check; small gain.
- `withMutant` slowness (#7): inherent (each case transpiles and imports a copy of the adapter).
- The `overflowed()` `performance.now` spy (#8): needed, the timer must not fire while the clock is skewed.
- The `late` flag of `#acceptHandshake` (#9): the gate pins `if (ends && late && dropped) {`; the shape stays.
- `admission-hold.test.ts` `device`: wires an admitted set, a loader and a scope, not an adapter and a repo; folding it
  into `Kit.device` would need a callback per concern.
- `#schedulePending` hard-codes 20000 while `#scheduleReset` asks `admission.retryAfter` (#10): predates the block,
  production code → COH1c.

## Verified

- Gate criteria run by hand: `ts-named`, `no-settle`, `ts-mutants`, `regression` exit 0 (the whole `src/net`: 22 files,
  354 tests passed).
- `python3 -I scripts/netsim/mutants.py --check`: 443 entries, 0 problems.
- `INKWELL_TEST_NO_CACHE=1 mise run fe:check`: exit 0 (Biome 1014 files, 199 test files passed, 1877 tests, 338 s).
- `mise run pregate`: exit 0 (inventory 0 unfiled, gate guard pass).
