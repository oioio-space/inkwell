# P2PT1 — /simplify

Reviewer: Opus (2026-12-02), on the Sonnet implementation: full diff and new files read, `launch` checked, scene
checks mutated by hand.

## Applied

- One production seam only: `Options.directDial`, read in `launch` beside the existing `punch` seam, set only by
  `SetDirectDial` in `export_test.go`. Nil by default: `launch` then calls `n.dialDirect` exactly as before (the
  `switch` keeps the old two branches; production behaviour unchanged).
- One scene (`circuitScene`) shared by the arm (seed 8), the negative control and the 120-seed test: the staging
  and the check are written once; the check takes a `testing.TB`, so the control runs it on a recording TB.
- The scene removes a's ways to open the link: a's one-shot off (`SetNoAutoPunch`), its upgrader Punch and Dial
  stubbed (`SetPuncher`, `SetDirectDial`); the DCUtR answer side is removed at its cause (b's one-shot off and its
  puncher stubbed, so no round reaches a) and guarded (`SetOnAnswerDial` on a fails the scene).
- Opus review: the landing check now takes the last call b started before the landing (one call at a time, H-14)
  and requires it to be a dial started after the duplicate's close and after `b.Want(nil)`. Before, any dial in the
  window passed, even if an earlier one was the lander.
- Opus review: messages fixed (« registered » direct connections, not « holds », since closed ones count; the
  Direction message says what Inbound means; `circuitLife` prints « open » instead of a negative duration).
- The duplicate's close time is read from the connection log (the swarm's own notification), not from a polling
  loop.
- Reused `waitCircuits`, `watchConns`, `relayAddrs`, `waitRelayAddr` and `conns`; new helpers only
  `openPinhole`, `circuits` and the recorder.

## Set aside

- Moving the `directDial` override into `dialDirect` (as `punch` does): `dialDirect` would then also stub any other
  caller, wider than the upgrader's Dial the plan names; kept in `launch`.
- Seeded jitter on the race: not a seam, not needed once the scene removes the other winner.
- A `t.Parallel` seed sweep: the 120 seeds run in 22 s with `-race`, serial, inside the gate's cap.
- Stubbing b's dial in the arm: b's dial must stay real, it is the late landing H-19 keeps.

## Verified

- `-race` arm, control and seeds 1-120 pass (22 s, 120/120); sweep `-count=4`: 480/480 passed, 0 failed.
- Mutation, Direction check (`false && dir != DirOutbound`, accepts Inbound): the negative control fails with « the
  scene check did not reject a's landing at b » (only « a registered 1 outbound direct connections » was reported).
  Restored.
- Mutation, landing timing (`!last.at.Before(closedAt)`): the arm fails with « scene: no dial of b started after the
  duplicate's close … [dial@00.530] … wantNil 196ms … Inbound …..430.958517ms ». Restored.
- `RED.md`: every line of its three trace blocks is present verbatim in the scratchpad's `fails1.log` (55_1) and
  `fails3.log` (44_1, 108_2), under the matching `--- FAIL` headers.
- `go vet`, `gofmt`, `mise run lint`, the static seam rule (only `export_test.go:414` sets `directDial`). The full
  p2p package `-race` is left to the gate (another candidate's CI held the machine).
