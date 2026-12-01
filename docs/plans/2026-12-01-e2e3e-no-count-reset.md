# E2E3e — the bridge never resets a peer for a queue length (complete tier)

Tier: **complete** (state between peers: an honest peer is cut and refused). Revised after the cross-family review
(DeepSeek via OpenRouter, « Review » below). Keyed presence conflation is the next slice, **E2E3f**.

## Defect and cause (proven 2026-12-01, PROGRESS « E2E3e »; trace scratch `e2e3/pairsync/`)

`Router.enqueue` (`internal/bridge/router.go:283-317`) drops the message and calls `Reset` once 64 messages wait for
a peer (`outboxDepth`), whatever its progress. Per keystroke the webview sends 2 cursor messages per peer
(`frontend/src/editor/presence.ts:87-88`, unthrottled) and at most one sync message per document per 100 ms
(automerge-repo 2.5.6 `DocSynchronizer.js:14,36`): a typing burst fills 64 in ~120 ms while the sender is held (H1, to
confirm by the new overflow log: the stream opening after the join, `stream.go:445-466`). `Node.Reset`
(`internal/transport/p2p/node.go:1042-1069`) then closes the peer and refuses it 2 s doubling to 60 s within 10 min
(`:150-153`, `:774`), an invitation included. Root cause: **a count is read as « does not read »**. The send-path design
removed it (§3.4 « the reset on `outboxDepth` »); sync/1 already has its own progress cut.

**Audit (F10).** `Reset` has one caller, the router (`router.go:313-314`, through `app/wiring.go:682,720-725`). `held`
is written only by `Reset` (`node.go:1054-1058`), cleared by `Want` (`dial.go:115`) and `Drop` (`node.go:1006`), read
by `admitted` (`node.go:774`) and `probeRoles` (`probe.go:517`). No misbehaviour path (GOAWAY, `Drop`, bulk faults)
sets it, so removing the refusal weakens none. The webview's `#scheduleReset` (`WailsNetworkAdapter.ts:360,559,566`,
inbound admission, E2E3b) is another mechanism, untouched.

## Rules (OB-1..OB-6)

- **OB-1, one cut, in the transport.** The router never judges a peer from its queue: no count, no timer. Only the
  transport says « not reading »: sync/1 `frame.WriteProgress`, 90 s without progress per fragment write plus
  `S/FloorRate` (`frame/progress.go:22-29`, `stream.go:517-520`), then rule L in `sendFailed` (`stream.go:553-560`);
  sync/2 SP-4 (ADR 0035:48-51).
- **OB-2, two classes Go can tell apart.** Today it cannot: every webview frame is kind Message
  (`WailsNetworkAdapter.ts:680-685`, `router.go:271-273`), and `Decode` refuses unknown kinds (`protocol/bridge/
  envelope.go:48`, kinds 1-9 and 20 in `kinds.go`). Minimal marker: kind 13 Presence, already in Annex A.1
  (`spec.md:3059`), webview → Go only, payload unchanged (opaque, ADR 0011); `#sendTo` sets it for `ephemeral`.
- **OB-3, presence is lossy.** Per peer ≤ 128 presence messages and ≤ 128 KiB wait, the receiver's burst
  (§16.2 `spec.md:2660`: ≤ 1024 B, 128 in a burst, 64/s): more is wasted at the receiver anyway. One that does not fit
  is dropped and counted, never a resync, never charged to OB-4.
- **OB-4, sync bytes bounded at 16 MiB.** Per peer, Σ(len + 64) of waiting sync messages (queued and the one being
  written), one oversized message excluded, ≤ `W` = **16 MiB** (F4): §16.2's bound of what may wait for one peer
  (`spec.md:2667`, « 16 Mio (impl.) »). In v2 that traffic waits in the webview, behind Go's 4 MiB credit window
  (§10.3 `:2391`, §16.3 `:2674`); in v1 the Go outbox is its only queue, so it inherits §16.2's figure and v1 does
  not resync where v2 would wait. 64 B overhead as `node.go:135-137` (bounds the count too). A message over `W` waits
  alone in the LARGE lane (A.1: one object at a time).
- **OB-5, overflow: keep the prefix, resync after the drain.** A sync message that does not fit (a second oversized
  one included, F3) is dropped; the peer is marked `owed`, and its later sync frames are dropped (they belong to the
  ending epoch). Nothing admitted is canceled: the peer's sender goroutine drains it, then, on finding its queue empty
  with `owed`, calls `Resync(peer)` itself (F9: one goroutine, no concurrent stream replacement). `Resync` is the rule L
  of a failed write (`outLost(…, resync=true)`, `stream.go:352-389`): stream replaced on the open connection, PeerDown
  then PeerUp; `owed` clears at that PeerDown. Never silent (rule L), and it converges: each cycle delivers its whole
  admitted prefix, and Automerge then sends only what the peer still lacks (emptying the queue at once, as today,
  livelocks a join larger than `W`). If the peer stops reading, OB-1's cut comes first.
- **OB-6, a resync is paced, never refused (F2).** `Node` keeps one cadence per peer, spec §7.3 (`spec.md:910-912`,
  rules I and R: once per 2 s, doubling within 10 min up to 60 s; the counter sync/2 will use): a `Resync` asked early
  runs at the cadence's end. `admitted` and `probeRoles` no longer read it, so the peer stays connected and admitted,
  invitations included; only its resync waits. The old `hold` becomes this cadence; `isHeld`, `Node.Reset` and
  `bridge.Resetter` are deleted.
  A transport cut (OB-1) is not paced: each one already costs 90 s without progress (decided at the freeze,
  `gates/E2E3e/REVIEW.md`).

## Prior art, and what we do better

Credit blocks a sender, never cuts it (RFC 9000 §4; yamux's 256 KiB window). NATS cuts a slow consumer at
`max_pending` or a write deadline: fine for at-most-once delivery, not here, where a cut costs a resync, so it is rare
(OB-4), keeps the delivered prefix (OB-5), and is paced, never a refusal (OB-6). Lightstreamer conflates per key for
slow clients; E2E3f does that for presence.

## Model `docs/protocol/tla/BridgeOutbox.tla` (no model covers the bridge: §10.7 « argumentés, non modélisés »)

Peers `{p, q}` behind the webview's FIFO; sync sizes {1, 3}, `W` = 2, presence bound 1; `T_p` = 2 ticks; cadence
1 then 2 ticks. Configurations: `Honest`; `PresenceBurst` (F8: a presence burst beyond its bound on a slow honest
peer); `JoinBurst` (sync beyond `W` at once); `Any` (p stops). Invariants `Bounded`, `NeverWaits`, `NoSilentLoss`,
`HonestNoResync`, `NeverRefused`, `ResyncPaced` (two resyncs of a peer ≥ its cadence apart); liveness
`DeliveredHonest`, `Converges` (JoinBurst: all delivered), `OtherPeerLive` (Any). Mutants, each breaking its property:
`CountReset` (today) and `RouterTimer` → `HonestNoResync`; `PresenceAsSync` (no class) → `HonestNoResync` in
`PresenceBurst`; `EmptyOnOverflow` → `Converges`; `DropSecondLarge` (silent) → `NoSilentLoss`; `UnpacedResync` →
`ResyncPaced`; `RefuseWhileHeld` → `NeverRefused`; `BlockWhenFull` → `NeverWaits`, `OtherPeerLive`.

## Proof

Go, `testing/synctest` with `memnet` and the `gated`/`slowNode` fakes, no real-time wait; payload sizes fixed (F7):
`TestOB1BurstNeverResyncsAnHonestPeer` (10 000 × 100 B = 1.6 MB with overhead, under `W`; peer held 10 min then all
delivered in order; 0 resync; red today), `TestOB1RouterHasNoTimer`, `TestOB3PresenceBurstOnASlowLink` (F6: a
2 KiB/s fake link, 200 presence/s plus one 200 B sync per 100 ms for 60 s: 0 resync, every sync in order, drops
counted), `TestOB4BoundIsBytesPlusOverhead` (exactly `W` fits, one byte more does not),
`TestOB4OversizedWaitsAlone`, `TestOB5OverflowResyncsAfterTheDrain` (prefix delivered, then one PeerDown/PeerUp,
the other peer untouched), `TestOB5SecondLargeIsNeverSilent`, `TestOB6ResyncIsPacedNeverRefused` (p2p `natNet`:
five Resyncs at 2, 4, 8, 16 s spacing on one connection, `SetOpen` invitation admitted meanwhile),
`TestRepoPortForwardsResync`; Vitest: an ephemeral goes out as kind 13; vector `bridge-presence` (Go and TS). The tests
asserting the defect or the refusal (`TestFullQueueResetsThePeer`, `TestLinkResetsCountedOnOverflow`,
`TestResetReconnectsAfterBackoff`, `TestWantAgainClearsResetHold`) are replaced, reasons in `SIMPLIFY.md`. Code
mutants `internal/bridge/outbox.mutants.toml` (E2E3b format) mirror the model's, each killed by its rule's test. E2E:
EX0b1-E1 Chromium and WebKit `--repeat-each=6 --retries=0`, `[WebServer]` lines free of « does not read », overflow
and refusals. Netsim, for the slow real link and arrival through `admitted`: scenario 7 (NI-3) seeds 1-3, « resyncs
0 »; scenario 6 seed 1; scenario 2.

**Spec diff (F5), only what E2E3e makes true:** §16.3 presence row and §19 state v1 (kind 13 webview → Go, OB-3 drop,
OB-4 16 MiB, OB-5, OB-6); A.1 kind 13 « implemented webview → Go »; inventaire R-Reset closed; design §3.4 « removed on
sync/1 too ». Keyed conflation is written by E2E3f.

## Gate `gates/E2E3e.toml` (rule G-1, no nested gate)

formal `^BridgeOutbox` no cache 600 · lint 240 · go-bridge + go-app 600 · go-p2p 600 · protocol 300 · vitest 240 ·
biome 60 · code-mutants 600 · static (`outboxDepth`, « does not read », `isHeld`, `Resetter` absent) 20 · spec 20 ·
e2e 200 + 600 + WebKit 600 · netsim 1500 (`characterize`) · github candidate 300 · inventory + simplify 90: 6570 s,
`max_minutes` = 110.

## Review (DeepSeek via OpenRouter, 2026-12-01)

- F1 presence could resync an honest peer → **applied**: OB-2 kind 13, OB-3 lossy drop; overflow resyncs sync only.
- F2 resync storm without the hold → **applied**: OB-6, §7.3 cadence, delays, never refuses; `ResyncPaced`,
  `UnpacedResync`. A storm could only come from our own production (the peer cannot fill our outbox).
- F3 second LARGE → **applied, differently**: never dropped silently; OB-5 resyncs after the drain, paced by OB-6.
  Queuing behind one was rejected: two 64 MiB messages per peer, and the resync merges them into one anyway.
- F4 bound against §16.2 → **applied**: 16 MiB (OB-4); per-document tracking needs Automerge knowledge in Go
  (ADR 0011) or credits (v2): set aside.
- F5 spec diff → **applied** (above). F7 payload sizes → **applied**. F9 torn replacement → **applied**: OB-5, the
  sender goroutine calls `Resync` with nothing canceled.
- F6 netsim for a presence flood → **set aside for a Go test**: OB-3 is local to the router, a fake link at 2 KiB/s
  under synctest is exact; scenario 7 keeps the real slow link.
- F8 model must fail without classes → **applied**: `PresenceBurst`, `PresenceAsSync`. Keyed conflation (`RingOldest`)
  moves to E2E3f's model.
- F10 isHeld callers → **applied**: audit above; a new « recently problematic » block is set aside: no misbehaviour
  path used the hold, and OB-6 paces the only repeated action.

Sources: RFC 9000 §4 https://www.rfc-editor.org/rfc/rfc9000#section-4 · yamux
https://github.com/hashicorp/yamux/blob/master/spec.md · NATS slow consumers
https://docs.nats.io/running-a-nats-service/nats_admin/slow_consumers, https://www.synadia.com/insights/checks/nats-slow-consumers
· Lightstreamer https://forum.lightstreamer.com/d/873-difference-between-distinct-and-merge-mode · Automerge
https://github.com/automerge/automerge/blob/main/rust/automerge/src/sync.rs · automerge-repo 2.5.6 (`node_modules`).
