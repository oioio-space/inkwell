# LOB1 — the node holds the lobby stream bound the specification promises

Block LOB1 (light, one constant and a test; filed on 2026-12-23 from a red `main` run). Gate: `gates/LOB1.toml`.

## Need

`TestLobbyRoundTrip` (`internal/transport/p2p/lobby_test.go`) failed once on GitHub (run 51327829327, 2026-12-23):
`askLobby(big answer)` got « stream reset (remote) … canceled by remote with error code 4098 » (as recorded in
PROGRESS.md; the run's log is no longer served by GitHub) instead of the 1 048 576-byte answer, on the fifth exchange
in a row; the same tree was green on its candidate run (51321062389) and on the rerun. A joiner of the real application
opens the same stream, so a lobby exchange refused by the node is a product defect, not only a flaky test. The mismatch
itself was already on record: the protocol audit of 2026-11-14 (`docs/reviews/2026-11-14-protocol-audit.md`, P6:
« The lobby stream limit is 4 in the spec and in protocol.LobbyStreams, but 2 in a private copy in p2p ») and
`gates/PQ1f2/SIMPLIFY.md`, which filed it under COH1a (limits read from one place); the red run made it urgent.

## Cause, with evidence

1. **The code.** 4098 = `0x1002` = `network.StreamResourceLimitExceeded` (go-libp2p, `core/network/mux.go`). inkwell
   sends that very code itself, as `protocol.SyncBusyCode`, but only for a sync or bulk stream refused for capacity
   (`internal/transport/p2p/inbound.go`, `serveInbound`); on a lobby stream the node sends only a plain reset (code 0)
   or `syncack.NotMemberCode` (`held` in `linkproof.go`, `serveLobby` in `lobby.go`). So on this path the code is
   libp2p's: the resource manager refusing the stream, sent by `basic_host.go` when `SetProtocol` fails after the
   negotiation or by `swarm_conn.go` when the inbound stream's scope is refused — before any byte of the answer (the
   investigation note of 2026-12-29 recorded 0 bytes; PROGRESS.md does not). Both forms of the message (with or without the client's « negotiate with … » prefix) come from the same
   refusal, read before or after the negotiation's answer.
2. **Which limit.** In a two-node test only one limit is reachable: `OpenStream` checks stream counts against the
   transient, peer and system scopes (at least 128 inbound, 256 and 1024: libp2p's base values, scaled up by the
   node's memory), `SetProtocol` against the protocol scope (at least 512) and the
   protocol-peer scope; the protocol-peer limit of `ProtocolLobbyV2` is 2 (`newNodeAdmission`,
   `internal/transport/p2p/node.go`: `Streams, StreamsInbound, StreamsOutbound = maxLobbyStreams`, a private constant of
   `lobby.go`, since commit 291f2808). The specification says 4: `docs/protocol/spec.md` §16.1, row « flux par pair et
   par sens (gestionnaire de ressources libp2p, portées *protocol* × *peer*) », « Borne: … salon 4 », « À la borne:
   salon : réinitialisé »; §8.8 (« Borne des flux tenus ») repeats « salon 4 ». The module `protocol` publishes it:
   `protocol/limits.go`, `LobbyStreams = 4` (« §16, streams row »), which the node ignores — two sources of truth for
   one thing (CLAUDE.md, « Une source de vérité par chose »).
3. **The mechanism, two scratch experiments** [done] (2026-12-29, worktree `inkwell-LOB1` at main 862a4e66, scratch tests, idle machine). (a) Three
   concurrent exchanges of one peer, the handler holding each: exchanges 1 and 2 are served, exchange 3 ends with
   `p2p: lobby: negotiate with …: stream reset (remote): code: 0x1002: transport error: stream 20 canceled by remote
   with error code 4098`. (b) After a sequential exchange returns to the caller, the node can still hold the stream:
   at most 1 seen, released within 1.2 ms. The place comes back when the node's `Close` has run **and** the stream
   handler has returned (go-libp2p `swarm_stream.go`, `closeAndRemoveStream`: `removeStream`, which releases the
   scope, runs only once `acceptStreamGoroutineCompleted`); `serveLobby` closes once the caller's close reached it
   (`ended`) and returns after its deferred calls. The caller's next `CallLobby` waits for none of that.
4. **The sequential failure is inferred from (a) and (b), not reproduced**: the run's exchange was refused with the
   resource manager's code (a), a place can still be held when the next exchange opens (b), and five exchanges in a
   row leave room for two earlier places to be held when the next opens if the node's goroutines are scheduled late
   against the caller's next negotiation, which a loaded runner can do. Under the bound of 2 that is enough for a
   refusal; under the promised 4 the next exchange is refused only if all four earlier places are still held.

## Fix

- `internal/transport/p2p/node.go`: the `ProtocolLobbyV2` limits read `wire.LobbyStreams` (`StreamsInbound` and
  `StreamsOutbound`), `Streams: 2 * wire.LobbyStreams` as the other protocol rows do (the directions do not share
  it); `lobby.go` loses `maxLobbyStreams`. No other production line changes. The lobby's other private copies named
  by P6 (`MaxLobbyRequest`, `lobbyReadTimeout`, `lobbyHandleTimeout`, equal to the protocol's values today) stay for
  COH1a, which reads every limit from one place.
- Spec test, frozen with the gate (`internal/transport/p2p/lobby_bound_test.go`): `TestLobbyStreamBound` — a peer
  holds `LobbyStreams` exchanges at once, all served; one more is reset by the node with `StreamResourceLimitExceeded`
  before any answer (§16.1, « À la borne: salon : réinitialisé »); then, the held exchanges ended, the peer holds
  `LobbyStreams` exchanges at once again, so every place came back (§16's rule for the table: « un test par ligne
  vérifie la borne, la borne + 1 et la reprise »; the row's « Reprise » cell names only the held-off state, the
  lobby's recovery — a place given back when an exchange ends — being unwritten: a small gap of the table, filed
  under COH1a in PROGRESS.md). Each round
  has its own release channel (the request's first byte names the round). While the first round's places come back
  an exchange may still be refused with the code and is asked again; a lost place fails the test, at `askLobby`'s
  read deadline (an exchange held in the second round ends with its error) or, all four lost, at `go test`'s
  timeout. The test adds no clock of its own (TB1: a new liveness bound would need a measured declaration):
  the handler reports each exchange the node serves on a channel and a refused exchange ends by itself with its
  error, so the test fails at once on the base (« exchange 3 … ended before being served »). It inherits `askLobby`'s
  10 s read deadline (`lobby_test.go`, already in TB1's ledger): a held exchange must be released within it, which the
  test does as soon as the refusal is observed.
- `TestLobbyRoundTrip` is unchanged; its five exchanges in a row exceed the bound of 4, so a place kept on every
  exchange would refuse the fifth. A separate release test polling the node's stream count under `wait` was written
  first and dropped: its deadline is exactly the undeclared liveness bound TB1 refuses, and the clock-free second
  round above proves the release instead.
- §16.1 is unchanged (it already says 4); the node now holds it.

### Rejected alternatives

- **Keep 2 and make the test wait for the release between exchanges**: it hides a product defect behind the test
  (a peer refused its third and fourth concurrent exchanges, P6's scenario) and weakens the test; the rule forbids
  both.
- **Make the caller wait for the node's close before `CallLobby` returns**: a round trip added to every exchange for
  a lag the specified bound absorbs, and the caller cannot see the handler's return anyway.
- **Close the node's stream without waiting for the caller's close** (release the place sooner): drops the signal
  « the peer read the answer » (`serveLobby`) for a lag the specified bound already absorbs.
- **A bound above 4**: the specification and `protocol/limits.go` say 4; widening a published limit is the owner's
  decision and nothing needs it.
- **Retry on 0x1002 in `CallLobby`**: a retry on a symptom (rule « jamais de rustine »); IV-5's resumption (retries
  at 2, 4 and 8 s) covers a failed attempt at the protocol level, not a node that refuses what it promises.

## Mutants

Catalogue `internal/transport/p2p/lob1.mutants.toml`, applied through `go test -overlay` (`scripts/go_mutants.py`,
without `-race`), on the `StreamsInbound` line of `node.go` (the inbound limit binds first: `Streams` is 8):
- **L1**: `wire.LobbyStreams - 1` — `TestLobbyStreamBound` fails (the fourth exchange is refused).
- **L2**: `wire.LobbyStreams + 1` — `TestLobbyStreamBound` fails (the fifth exchange is served).

## Sources

- go-libp2p as built (the fork `go.mod` names): resource manager README (`p2p/host/resource-manager/README.md`,
  « Protocol Scopes », « Peer Scopes », « Stream Scopes »): a stream's limits apply in the transient scope until
  `SetProtocol`, then in the peer and protocol-peer scopes; `core/network/mux.go`: `StreamResourceLimitExceeded =
  0x1002`; `p2p/host/basic/basic_host.go` (`SetProtocol` failure) and `p2p/net/swarm/swarm_conn.go` (scope refused on
  accept): where the code is sent; `p2p/net/swarm/swarm_stream.go` (`closeAndRemoveStream`) and `swarm_conn.go`
  (`addStream`, `completeAcceptStreamGoroutine`): the scope is released once the stream is closed and its handler
  returned.
- `docs/protocol/spec.md` §16.1 (limits table: « Borne », « À la borne », « Reprise ») and §8.8 (« Borne des flux
  tenus »); `protocol/limits.go`; `docs/reviews/2026-11-14-protocol-audit.md` (P6); `gates/PQ1f2/SIMPLIFY.md` (COH1a).
- PROGRESS.md, LOB1 entry; the red run 51327829327 and its green candidate run 51321062389.
