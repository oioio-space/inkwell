# LOB1 freeze

Freeze set: `docs/plans/2026-12-29-lob1-lobby-stream-bound.md`, `gates/LOB1.toml`, this file, the spec test
`internal/transport/p2p/lobby_bound_test.go` (it compiles and fails on the base), the mutant catalogue
`internal/transport/p2p/lob1.mutants.toml` (its anchor is the fixed `node.go` line, absent from the base) and the LOB1
row of `docs/objectif-en-cours.md`. The implementation is two production lines: `node.go`'s `ProtocolLobbyV2` limits
read `wire.LobbyStreams`, `lobby.go` loses `maxLobbyStreams`.

Revision 1 (2026-12-29, after the blind Opus review, round 1: REJECT, M1 and M2, text only): the plan no longer
says inkwell never sends 0x1002 (it does, for sync and bulk, never on a lobby stream) nor reads « Tenu » of §16.1 as
a status (it is the « Reprise » column); the release point is « closed and handler returned »; the sequential
failure is stated as inferred; P6 and COH1a are cited; `TestLobbyStreamBound` gains the clock-free « Reprise » step
(served again once the held exchanges ended) and names the inherited 10 s read deadline; the `go-mutants` comment no
longer claims a `-race` build. No gate command changed.

Revision 2 (2026-12-29, round 2: ACCEPT, two SHOULD applied): the recovery step holds `LobbyStreams` exchanges at
once again (every place comes back, not one), and the plan and test cite §16's rule for the table (« la borne, la
borne + 1 et la reprise ») instead of the row's « Reprise » cell. No gate command changed.

Revision 3 (2026-12-29, round 3: REJECT, M1): the second round of hold used the first round's closed release
channel and held nothing; one release channel per round, named by the request's first byte. The plan says how a lost
place fails the test and files the §16.1 row gap under COH1a. No gate command changed.

## Caps (G-1)

| Criterion | Cap (s) | Measured, 2026-12-29 (worktree `inkwell-LOB1` at main 862a4e66 + freeze set, idle machine) |
| --- | --- | --- |
| plan | 20 | 0 s, exit 0 (base and witness) |
| named | 300 | 1 s red on the base (warm cache; a cold `-race` build of the package is about 60-90 s), 6 s green on the witness (« LOB1 named passed: TestLobbyRoundTrip TestLobbyStreamBound ») |
| repeat | 300 | 4 s for 30 runs under `-race` (base and witness), exit 0 (« LOB1 repeat: 30 passes ») |
| structure | 20 | 0 s; exit 1 on the base, 0 on the witness |
| go-mutants | 420 | 0 s red on the base (anchors absent, no run); witness 4 s (« L1 killed by TestLobbyStreamBound », « L2 killed by TestLobbyStreamBound »), exit 0 |
| lint | 600 | 11 s on the base, 7 s on the witness, exit 0 |
| inventory, github, simplify-report | 60, 180, 20 | after the candidate |

Sum 1 920 s <= max_minutes 33 (1 980 s).

## Red on the base, for the right reason

- named, exit 1: `LOB1 named: exit 1, passed ['TestLobbyRoundTrip'], failed ['TestLobbyStreamBound']` — the third
  concurrent exchange is reset by the node's resource manager (`lobby_bound_test.go: LOB1 bound: lobby exchange 3 of
  one peer ended before being served (0 bytes, … stream reset (remote): code: 0x1002 …); want 4 served at once`) —
  matches `red_because`.
- structure, exit 1: `LOB1 structure: ['lobby.go still declares maxLobbyStreams', 'node.go still reads
  maxLobbyStreams', 'node.go: the ProtocolLobbyV2 limits do not read wire.LobbyStreams (inbound, outbound, and twice
  for both)']` — matches `red_because`.
- go-mutants, exit 1: `LOB1 go-mutants: ['L1: anchor found 0 times in internal/transport/p2p/node.go, want exactly
  once', 'L2: anchor found 0 times in internal/transport/p2p/node.go, want exactly once']` — matches `red_because`
  (the catalogue checks its anchors before any run).

Each command was run verbatim with `bash -c` from the gate's toml (G-1..G-4 checked: `deadline_problem`,
`spec_tests_problem`, `gate_pkgs_problem`, `candidate_problem` all None). The rehearsal (`scripts/gate.py --rehearse
LOB1`) runs on the staged freeze set with the implementation in the tree, before the freeze commit; its record is
`gates/LOB1/REHEARSAL.md`.
