# NI5 — /simplify

Reviewer: four Sonnet cleanup reviewers, read-only and run in parallel, one per angle (reuse, simplification,
efficiency, altitude). Each read the block's Go diff (`internal/`, the new test files included). The Opus session
triaged their findings, checked each one in the code, and applied the fixes (2026-12-14).

## Applied

- [done] **One abandon log** (simplification 2, efficiency 3, 4, altitude 7). `moveOut` had two near-identical
  `p2p: move abandoned` calls. It now has one, in the deferred `!moved` branch that every abandon goes through. It
  carries `reason`: `injected`, `refusal <code>: <error>` or `swap`. `peer` is passed as `ps.id`, so it is formatted
  only when the handler is enabled.
- **Diagnosis-only logs dropped** (simplification 1, 7; efficiency 1, 2, 7, 8; altitude 7). These were
  `p2p: move skipped`, `p2p: move started`, `p2p: upgrade call` and `p2p: upgrade result`. No rule needs them, and
  they cost Info lines and allocations on every trigger and DCUtR call. `upgrade.go` is back to `main`. H-21 needs
  only the abandon log.
- **`discardLog` removed** (reuse 1, simplification 8). The internal test uses the package's `discard`
  (`export_test.go`). With the logs above gone, the hand-built nodes of `hp1_lifecycle_test.go` no longer need a
  logger, so that file is back to `main` (its three tests pass).
- **`collect` / `moveEvents` replaced** (reuse 3). The tests use `watchEvents` / `eventLog`
  (`upgrade_late_sim_test.go`). `kinds` and `messages` became methods of `eventLog`.
- **`waitBothDirect`** (reuse 4, simplification 9). The copy-pasted "both sides hold a direct connection" loop is now
  one helper, used by `relayedWithDirect` and `TestMoveRelayDiesAfterRetries`.
- **One `first` closure** (simplification 10) in `TestMoveRelayDiesAfterRetries`.
- The comment on the netsim logger in `linklog_server.go` no longer says "NI5 diagnosis". Routing the node's own
  lines to the instance log stays on purpose: run 49176054304 had none.

## Set aside

- **The timer callback's `n.closed` check** (simplification 5, efficiency 6, altitude 3). `maybeUpgrade` asks the host
  for the peer's connections before it takes the lock, so a callback after `Close` would touch a closed host. Review
  round 1, finding 3 asked for this check.
- **`Timer.Reset` instead of `Stop` + `AfterFunc`** (reuse 6, efficiency 5). An abandon is at most one every 1 to 30 s
  per peer, so the allocation does not matter. `AfterFunc` plus `Stop` keeps "no timer" as `nil`, which the reset and
  the tests read. The repo's other timers (`node.go`) follow the same pattern.
- **A shared `backoff(k, base, cap)` helper** (altitude 4). It would have one caller. `jitter` (`dial.go`) is already
  reused.
- **A single `setOutLocked` that resets on every `ps.out` change** (altitude 1). The one assignment it does not cover,
  `ps.out = nil` when the stream is lost, leaves nothing to move: `maybeUpgrade` returns while `ps.out` is nil, and
  the next `openOut` resets. A setter would change three `main` call sites for no behaviour.
- **Arm a retry when `maybeUpgrade` skips** (altitude 2). A skip happens only while a move is in flight, and its
  abandon arms the retry, or while a retirement runs, and its end calls `maybeUpgrade`. The model proves both
  (`CircuitNoRetry`, `NoRetireTrigger`).
- **One `failMove(direct bool)` hook instead of `failUpgrade` + `failCircuitMove`** (altitude 6). `failUpgrade`
  predates the block and other tests use it. Merging the hooks would touch them for no behaviour.
- **`peerConn` vs `idConn` / `ni2brConn`** (reuse 2). Neither carries a multiaddr, and the internal test needs a
  direct and a circuit address on a named peer. `peerConn` is the five-line wrapper over `lifecycleConn` that does
  this.
- **Reuse `relayedWithDirect` in `TestMoveRelayDiesAfterRetries`** (reuse 5). That test also needs the circuit-move
  hook and five seconds for two circuits to form. A parameter for that one caller would make the shared helper harder
  to read than the inline setup.
- **Real-time sleeps in the tests** (efficiency 9): a false positive. `forSeeds` runs each simulation under
  `synctest`, with controlled time.

## Verified

After the changes, on the candidate tree:
- `go vet` and `golangci-lint run ./internal/transport/p2p/... ./internal/app/...`: 0 issues.
- The gate's `go-named` criterion passes in 57 s.
- `go-mutants`: G1 to G4, each killed by its tests, in 13 s.
- The three `hp1_lifecycle_test.go` tests pass on the file as it is on `main`.
