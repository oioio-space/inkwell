# BR1: bounds on what the webview and a slow peer can make the Go bridge hold

Rigour: standard. Source: findings 5, 6, 7 and 10 of `docs/reviews/2026-11-14-ultrareview-sandbox-bridge.md`
(quoted lines are of `main` 3b516c7). No wire change, so no protocol vector and no change to `protocol/`.

## Causes

- **F5, peer output queue without a byte cap.** Mostly fixed since the review: E2E3e (2026-12-01, spec §16.3 OB-4
  and OB-5) replaced the 64-message queue with byte lanes (`internal/bridge/router.go`, `outbox.admit`): sync
  payload plus 64 o per message ≤ `SyncWindow`, one oversized message alone, presence ≤ 128 messages and 128 KiB.
  What is left: `SyncWindow = 16 << 20` (`router.go`) is a private copy of `protocol.RepoOutputBytesPerPeer`
  (`protocol/limits.go`), against the invariant « no private copy ».
- **F6, state for any peer identifier.** `serveFrames` passes `e.Peer`, chosen by the page, to `Router.enqueue`,
  which creates an outbox, a goroutine and a context for any identifier (`router.go`, `s.out[peer] == nil`).
  `Transport.Send` then fails with `ErrUnknownPeer`, and `sendTo` creates a counter in `r.counts`, which outlives
  the session. Only `PeerDown` stops an outbox, and an unknown peer never has one. A late frame for a departed peer
  starts the same state again. Proved by `br1_peers_test.go` (200 identifiers: 200 queues, 200 counters).
- **F7, one log line per faulty frame.** `StoreServer.Serve` (« dropped request »), `setTree` (« tree entries
  refused ») and `respond` (« request failed », the three sites of the review) call `s.log` directly, as do the
  other store logs; `Router.warn` limits to one line per message per second, the store server has no limiter.
  Proved by `br1_log_test.go` (50 faults, 50 lines).
- **F10, private wire bound.** `internal/bridge/protocol.go`: `const maxWire = 64 << 20`, used only by
  `maxStoreWire` (`storestream.go`), copies `protocol.MaxNetEnvelopeBytes` (spec §16.3, `net` envelope row). The same
  finding covers the presence bound of `router.go`: `PresenceMsgs = 128` is `protocol.EphemeralBurst` and
  `PresenceBytes = 128 << 10` is `protocol.EphemeralBurst * protocol.MaxEphemeralBytes` (`protocol/limits.go`), as its
  own comment says (« the receiver's own burst », spec §16.2).

## Rules

| Rule | Statement |
|---|---|
| BR1-1 | The sync bound of a peer queue is `protocol.RepoOutputBytesPerPeer`: `SyncWindow` is defined by it |
| BR1-2 | A peer that reads nothing holds at most that bound, plus one oversized message (at most one `net` envelope, `protocol.MaxNetEnvelopeBytes`), plus the presence bound; at the cap OB-5 applies |
| BR1-3 | A `Message` or `Presence` frame of the page for a peer that is not in `Transport.Peers()` is dropped with a limited warning: no queue, no sender, no counter |
| BR1-4 | The queue and sender of a peer leave with its `PeerDown`; its failure counters stay |
| BR1-5 | Every log of the store server is limited like the router's: limited per reason, whatever the page sends (one line per reason and second, with the count suppressed) |
| BR1-6 | No private wire bound in `internal/bridge`: the store stream's frame limit is `protocol.MaxNetEnvelopeBytes`, `PresenceMsgs` is `protocol.EphemeralBurst` and `PresenceBytes` is `protocol.EphemeralBurst * protocol.MaxEphemeralBytes` |

## Decisions

| Question | Decision | Why |
|---|---|---|
| F5: at the byte cap | Unchanged: keep the admitted prefix, drop, resync the peer after the drain (OB-4, OB-5) | The spec decides it (§16.3, model `tla/BridgeOutbox.tla`). Only the transport cuts a slow peer (OB-1) |
| F5: the oversized message | Stays outside the 16 MiB | OB-4: it waits alone in the LARGE lane; a hard 16 MiB total would refuse a message the protocol allows |
| F6: who says a peer is legitimate | `Transport.Peers()` | It is the set the page was told `PeerUp` for. In the product it is `Wiring.activePeers`: members admitted by the signed list whose repo channel is open. No new limit number |
| F6: when it is checked | When the queue is created, under `session.omu`, the lock `stopPeer` takes | A transport removes a peer from `Peers()` before it reports `PeerDown` (memnet, `Wiring.deactivate`, `Wiring.refresh`): either the check refuses or `stopPeer` removes the queue. A check outside the lock can leave a queue for a gone peer |
| F6: counters of a departed peer | Kept | `Links.Resets` counts since the router started (spec A.1) and a resync itself causes a `PeerDown`: removing them would reset the figure. With BR1-3 they exist only for peers the transport reported |
| F7: key of the limit | The log message, as `Router.warn` | Same behaviour on both streams; reasons are constants, so the map is bounded |
| F6: proof of the check's place | `TestBR1PeerLeavingDuringTheCheck` | The peer leaves between the `Peers()` snapshot and the queue creation; the test waits for `Run` only if the queue lock is free. A check outside the lock fails it |
| F6: proof on the product's admission | `TestBR1LateFrameForARemovedMemberIsNotSent` (`internal/app`) | A suspended or removed member that had a queue gets no send for a late frame, over `Wiring.activePeers` |

BR1-4 holds for the attached session: `Run` stops the sender of the current one, so the queues of a replaced page last
until its connection ends (existing and bounded). The counters are bounded by the identities a project can have, at
most `protocol.MaxMemberOps`, and a project change restarts the process.

Out of BR1-5: `router.go` (`sendLocked`) and `linksnotice.go` log failures to encode Go's own envelopes without the
limiter; no frame of the page reaches them.

Lock order: `session.omu` then the wiring's mutex (`Peers()`); the wiring calls nothing of the router while holding
it. `Peers()` is read once per new queue, and for each frame of an unknown peer.

## Set aside

- Refuse the newest sync message and close the peer's stream with a reason: OB-1 keeps the only cut in the transport.
  NATS evicts a slow client past `max_pending` (64 MiB by default); here the resync of OB-5 loses nothing.
- A protocol constant for `msgOverhead = 64` (`router.go`): the number is the one of OB-4, but `protocol` has no
  constant for it, and BR1 changes no protocol.
- Drop the oldest: a sync stream is not conflatable without Automerge knowledge in Go (ADR 0011).
- A maximum number of peer queues: a magic number, while `Peers()` is already bounded by the connections.
- A bound on presence barrier entries: one entry per barrier of at least 5 s on a stuck peer, ended by OB-1's cut.

## Durations and caps

Measured on the development machine on 2026-12-31, warm caches: criterion `tests` 5 s (the whole `internal/bridge`
under `-race` and the admission test of `internal/app`), `lint` 1 to 3 s (both packages), `structure` under 1 s,
`clock-lint` 7 s; suite of criterion `suite` 153 s (33 packages selected: no testlog recorded, so every package; 127 s
on 8 packages when testlogs narrow it); `inventory` 5 s. These criteria run on this machine only; the CI runner is read
by the `github` criterion. Caps: tests 180 s and 100 s, suite 500 s, vet 100 s, lint 180 s.

## Sources

- `docs/protocol/spec.md` §16.2, §16.3 (OB-1 to OB-6), A.1; `docs/plans/2026-12-01-e2e3e-no-count-reset.md`;
  ADR 0009 (Streams: bounded backpressure, 64 MB frame), ADR 0011, ADR 0034.
- NATS, slow consumers (byte and message pending limits per client, eviction):
  <https://docs.nats.io/learn/resilient-clients/slow-consumers>, <https://docs.nats.io/reference/config/max_pending.md>
- ActiveMQ, slow consumers (block, drop or discard, per consumer):
  <https://activemq.apache.org/components/classic/documentation/slow-consumers>
