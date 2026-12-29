# LOB1 — /simplify review

Diff reviewed: the freeze commit's spec test and catalogue, then the implementation (`internal/transport/p2p/node.go`,
`internal/transport/p2p/lobby.go`, two production edits) and the PROGRESS.md entries, against `gates/LOB1.toml`
(frozen) and the plan `docs/plans/2026-12-29-lob1-lobby-stream-bound.md`.

## Applied

- **Reuse**: the node reads the protocol's `LobbyStreams` instead of a private copy; `maxLobbyStreams` is deleted
  rather than set to 4 (one source of truth, the gate's `structure` criterion).
- **Simplification of the test**: `remoteResetCode` replaces three inline `errors.AsType` checks; `refused`, `hold`
  and `answered` carry the two rounds, so the bound, the bound + 1 and the recovery read as three statements; the
  handler's round is the request's first byte instead of a second handler or a mutex-guarded channel swap.
- **Altitude**: the fix is the bound itself, not a retry in `CallLobby`, a wait in the test, or an earlier close in
  `serveLobby` (plan, « Rejected alternatives »).

## Set aside

- `remoteResetCode` (package `p2p_test`) repeats the tail of `resetCode` (`scope_test.go`, package `p2p`): the two
  test packages cannot share an unexported helper, and exporting one for tests only is not worth a production symbol.
- The lobby's other private copies named by P6 (`MaxLobbyRequest`, `lobbyReadTimeout`, `lobbyHandleTimeout`) stay:
  their values equal the protocol's today and COH1a moves every limit at once → COH1a.
- A separate release test polling the node's stream count: dropped before the freeze (an undeclared TB1 liveness
  bound); the second round of `TestLobbyStreamBound` proves the recovery without a clock.

## Verified

- `go vet`, `gofmt`, `scripts/lint.sh --staged`, `mise run lint:clock` (0 problems), `scripts/gate-guard.py`,
  `scripts/inventory.py` (0 open items) on the staged freeze set and on the witness.
- `TestLobbyStreamBound`: red on the base (third exchange reset with 0x1002), 30 passes under `-race` with
  `-cpu=1,2,8` and 10 under a concurrent `go build` on the witness; mutants L1 and L2 killed (rehearsal, witness
  `go-mutants`).
- Five rehearsals of the gate, the last on the frozen files: 0 findings.

Reviewer: Claude Fable 5.1 (integrator), with the blind Opus specification review (four rounds), 2026-12-29
