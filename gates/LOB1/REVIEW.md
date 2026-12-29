# LOB1 reviews

Blind reviews by an Orca worker (Claude Opus, effort high for the specification), read-only, from bundles of copies;
reports in the integrator's scratchpad (`lob1-spec-review/report.md` … `report4.md`).

## Specification

Plan `docs/plans/2026-12-29-lob1-lobby-stream-bound.md`, gate `gates/LOB1.toml`, `FREEZE.md`, the spec test
`internal/transport/p2p/lobby_bound_test.go` and the catalogue `internal/transport/p2p/lob1.mutants.toml`, before
the freeze. Four rounds:

- Round 1, REJECT (2 MUST-FIX, 7 SHOULD, 7 NOTE): the plan said inkwell never sends 0x1002 (false: `SyncBusyCode` on
  sync and bulk streams, never on a lobby stream) and read « Tenu » of §16.1 as a status (it is the « Reprise »
  column, the held-off state of §11.1); the release point is « closed and handler returned », not `Close`; the
  sequential failure is inferred from the two experiments; the `go-mutants` comment claimed a `-race` build; P6 and
  COH1a already recorded the mismatch; the test proved no recovery. All applied; the test gained a recovery step.
- Round 2, ACCEPT (2 SHOULD): the recovery step proved one place back, not all; the row's « Reprise » cell does not
  say the places come back (§16's introduction does). Applied: a second round of `LobbyStreams` held exchanges.
- Round 3, REJECT (1 MUST-FIX): the second round reused the first round's closed release channel and held nothing.
  Applied: one release channel per round, named by the request's first byte (the reviewer's proposal).
- Round 4, ACCEPT (3 wording SHOULD, applied: the `hold` comment, the round named by the plan, « the recovery is
  the reset itself » corrected in the plan and in the COH1a entry of PROGRESS.md). The gate commands were never
  changed; the test's hang, wrong-pass and wrong-failure cases were checked by the reviewer.

Verdict: ACCEPT
Reviewer: Claude Opus (Orca worker, blind, effort high), 2026-12-29

## Code

The implementation diff after the freeze (`node.go`, `lobby.go`, the COH1a entry of PROGRESS.md) and `SIMPLIFY.md`,
one round: ACCEPT, no MUST-FIX; one SHOULD applied (the private copies left to COH1a were tagged « [done] » in
SIMPLIFY.md; now « → COH1a »); three notes (the diff's line count; `newNodeAdmission`'s doc comment predates the
block; the bulk row differs from `BulkStreams` on purpose, for COH1a). The reviewer checked the diff against the
plan's « Fix », the other `ProtocolPeer` rows and the resource manager's use of `Streams`, and grepped the tree for
any remaining lobby bound of 2.

Verdict: ACCEPT
Reviewer: Claude Opus (Orca worker, blind, effort medium), 2026-12-29
