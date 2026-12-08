# NI2br: whoever sees a loss restarts its own session (supersedes NI2b's RESTART design)

Status: step 1, 2026-12-08. The owner's decision of 18:25 (`docs/design/decisions-utilisatrice.md`) replaces the frozen
gate `gates/NI2b.toml` with `gates/NI2br.toml`. The model `NoSilentLoss` is rewritten and checked (README
« NoSilentLoss »: 1 sound run, 11 mutants, 3 witnesses). Spec §5.5 rule L, §8.7.3 P-18, §8.7.4, §8.7.5, §9.3, §16.3 and
`CHANGES.md` « Bloc NI2br » are written. Rigour: **complete** (peer state and concurrency, closed list of
`docs/engineering-principles.md` §0). Design: architect (Opus). File name kept for the links.

## Why the RESTART design was dropped (record)

NI2b assumed that only a **sender** restart makes automerge-repo resend, so a receiver that saw a loss had to make the
sender restart: a stream reset code `RESTART = 0x494B0002` on every open stream of the sender, the sender restarting on
its own stream lost or reset, restarts without a gap (R), and a clean switch to `/inkwell/sync/3.0.0`. The assumption
holds for **bare** automerge-repo (`frontend/src/net/restart-resends.test.ts`), not for the protocol: on `PeerUp` the
webview adapter sends `arrive`, and the other side, when it has the peer announced, runs `#gone` (`peer-disconnected`:
its repo drops its sync state) before answering `welcome` (`WailsNetworkAdapter.ts`, `#acceptHandshake`). The netsim
run of NI2bn (receiver restart on a frame, today's code: C2 passes in 4.8 s) and a test on the real adapters
(`receiver-restart.test.ts`, below) show it. A wire code, a signal on every stream and a protocol bump were not needed.

## The rule (P-18, spec §8.7.3)

**Whoever sees a loss restarts its own session**: `Node.Resync` (PeerDown, the own stream closed with a FIN and
replaced, PeerUp after its ACK; paced and coalesced as OB-6). The handshake restarts the other side: the `arrive` of
the restarted side makes the other run `#gone`, which empties its `sentHashes` (`beginSync` round-trips the sync state
through `encodeSyncState`, which keeps only the shared heads: automerge `sync/state.rs`, automerge-repo 2.5.6
`DocSynchronizer.js:192`), so it sends again what the peer lacks. This is the end-to-end argument (Saltzer, Reed,
Clark): the repair lives at the end that holds the state, and the handshake reaches it with no new byte on the wire.
Yjs reaches the same end differently: its sync protocol keeps no per-peer « already sent » state and every connection
starts with a state-vector exchange (y-protocols `sync`); Automerge keeps that state, so the handshake must reset it on
both sides, which `arrive`/`#gone` does.

| Loss path (model action) | Who sees it | Today | NI2br |
|---|---|---|---|
| Current stream's connection lost while another lives, P-15 supersede (`LoseCur`) | receiver (stream ends without FIN), sender (`watchOut`, `stream.go:385`) | sender reopens silently; receiver nothing | **receiver restarts**; sender unchanged (decision 3) |
| Accepted stream reset after its ACK, by either end (`LoseCur`) | both | sender closes the connection (P-16) | **receiver restarts** (a reset discards unread bytes) |
| Failed write (`LoseCur`) | sender; receiver sees the reset | sender restarts (rule L) | unchanged; the receiver's own restart is the bounded second |
| Unread tail of a FINed (moved) stream lost with its connection (`LoseTail`) | receiver only | silent | **receiver restarts** |
| R-E3 drops queued frames (`scope.go:327`, `RDrop`) | receiver only | silent | **receiver restarts** the peer if it stays connected |
| Frames read while `!ps.up` (`inbound.go`, `deliver`; `Depart` and the restart window) | receiver | dropped | unchanged: the down period ends with the receiver's PeerUp, whose `arrive` ends the sender's epoch |
| An own restart | — | FIN (`retireOut`) | unchanged: the other side reads a FIN and does not restart (`RestartVisible`) |

Webview repairs found by the model:
1. **A late `welcome` restarts too** (finding 1, `WelcomeIgnored`). A kept `arrive` accepted by the 20 s retry after
   the peer's data has drops the held data (admission reset) and its `welcome` is ignored (`:658`). Repair: a `welcome`
   from an announced peer runs `#gone` and announces again, never answered (no ping-pong, `RestartsBounded`: three
   `#gone` per own restart). Cost: two crossed `arrive`s at a fresh connection give each side one more epoch (one
   empty sync round per shared document, about 100 bytes each). Alternative measured and not chosen: « accepting a
   handshake keeps the held messages » (scratch runs with `ResetDropsHeld` false and today's welcome: no error, 187 067
   distinct states with liveness; 22 184 544 with two faults, safety only). It saves that round but rewrites AH-3 (« les messages en attente ne survivent
   jamais à la session de leur pair ») and leaves the two ends in different epochs after a late `arrive`; A keeps
   every `#gone` paired with the other side's, which the indicator (SI1) and coverage assume.
2. **The retry is re-armed while an `arrive` is kept, on a monotonic clock** (finding 2, `RetryEarly`). The timer
   (20 s) and the bucket (1 token per 20 s) meet exactly at the boundary: `performance.now` is coarsened (100 µs
   outside cross-origin isolation, MDN), so the retry may find 0.99999 token and forget the `arrive` for good. Re-arm
   while kept (`RetryRearm == "kept"`, checked with `RetryEarly`) removes that class. The bucket and cooldowns move
   from `Date.now` to `performance.now` (HR-Time: never decreases, not subject to clock adjustments; HTML timers also
   count « current high resolution time »): with `Date.now` a clock stepped back by Δ makes the tokens negative and
   stalls every `arrive` and cooldown for Δ. Coverage deadlines (`Date.now` at `:679`, `:759`) are another clock
   domain, not a cause here: inscribed for COH (consistency block), not changed.

**Decision 3 (equivalent mutants).** Simplest correct design: change nothing the model shows unneeded.
- No sender restart on `watchOut`'s end (`stream.go:385` stays `resync=false`): the receiver sees each such end
  (`SenderNoResync` equivalent); adding it would double the restarts of every such loss.
- The write-failure restart stays: it predates NI2b (rule L, OB tests), and the sender is the only side sure the frame
  never left.
- No gap-free restart (R): the window of `Resync` stays (PeerDown at the retire, PeerUp after the new ACK). What it
  drops is the other side's older epoch, which the restart's own `arrive` ends (`GapRestart` equivalent). The readers
  keep reading in the window, so the new stream's ACK passes under blocked heads (`NI2bInboundAck`, no margin).

## What the gate must prove beyond the model (model assumptions)

Go (`internal/transport/p2p`, natNet with real quic-go under `testing/synctest`; `internal/app`):
- each loss path above makes the **observing** side restart its own session: `TestNI2brConnLostReceiverRestarts`
  (subtests `other_alive`, `supersede`), `TestNI2brResetAfterAckReceiverRestarts` (`by_writer`, `by_reader`),
  `TestNI2brMovedTailLostReceiverRestarts`, `TestNI2brRuleCloseDropRestarts`;
- a frame dropped while `!ps.up` lies inside a down period that ends with PeerUp, and what the peer writes after it is
  delivered: `TestNI2brDropWhileDownEndsInPeerUp`;
- an own restart FINs its stream; the peer reads EOF and does not restart: `TestNI2brOwnRestartFins`;
- receiver-driven restarts follow OB-6's cadence: `TestNI2brReceiverRestartsPaced`;
- the new stream's ACK arrives while the peer floods (QUIC with shrunk windows): `TestNI2brAckUnderBlockedHeads`;
- the pair reaches the webview as PeerDown then PeerUp, never merged: `TestNI2brRestartPairReachesBridge`
  (`internal/app`, Wiring).

One code anchor on the receiver side: `serveInbound` (`inbound.go`) asks `Resync` when an accepted inbound stream of
the **sync** lane ends other than by a FIN at a frame boundary, in `await` or `deliver`; `dropQueuedLocked` asks it for
each peer whose queued frames it dropped. The bulk lane is outside P-18 (its requester repairs, §8.1).

Webview (Vitest, `frontend/src/net/receiver-restart.test.ts`, real adapters on `SimNet`, pinned Automerge 3.5.0 and
automerge-repo 2.5.6; adapted from the scratch test of 2026-12-08): a receiver-only restart makes the sender resend;
its witness with the `arrive` lost; the late welcome; the re-armed retry; the clock stepped back (Vitest's fake
`setSystemTime` moves `Date` but not `performance.now`: checked in the bundled fake-timers, `hrtime` subtracts the
adjustment); no ping-pong. `restart-resends.test.ts` keeps its two tests under honest titles (« bare automerge-repo »).

## Netsim (PC1b)

`gates/NI2bn.toml` (scenario 6, `NETSIM_FAULT=resync-on-frame`, seed 20795 twice, seeds 1 and 2) stays an
**environment check**: it is green on today's code (`drafts/ni2b/gate-timings.md`, « NI2bn red run »), because a
receiver restart already repairs through the handshake. It proves the harness and the hook (C6), not P-18; P-18 is
proven by the Go and Vitest tests and the model.

## Vectors

None (`drafts/ni2b/vectors.md`): the rule lives in the transport's reaction to stream ends and in the webview adapter,
with no byte, code or protocol id of its own; `/inkwell/sync/2.0.0` stays.

## Gate and size

`gates/NI2br.toml`: lint, pregate, spec, tla (18 verdicts), go-named, ts-named, go-mutants, ts-mutants, regression;
caps measured in `drafts/ni2b/gate-timings.md` « NI2br », sum 2035 s ≤ 45 min (rule G-1). The 18th verdict is a
sound run of the code's retry, `NoSilentLossRearm` (`RetryRearm <- Kept`, `RetryEarly <- Early`: re-armed while kept, on
a timer that may fire before its token is back; README's equivalent run, 287 734 states), which formal-modeler
registers in `scripts/tla-check.sh` (`run NoSilentLossRearm mutants/NoSilentLossRearm.cfg mutants/NoSilentLossMutants
sound`, shard 1/3) before the freeze [NI2b].

## Costs and residual risks

- More restarts [NI2b]: a loss seen by both ends gives two restarts (the second is the sender's write-failure one or
  the receiver's), each one Automerge exchange per shared document from the shared heads, paced by OB-6.
- One extra epoch per fresh connection (repair 1) [NI2b], measured by the netsim runs of NI2bn.
- PeerUpAck and CloseScope still carry NI2b's `Restart` action (« the peer stays up »), which no code will have:
  formal-modeler reverts it before the freeze [NI2b].
- A Byzantine peer that resets its streams forces paced restarts of ours only; it gains nothing over empty heads (§5.5) [NI2b].

## Sources

- Automerge: [sync/state.rs](https://docs.rs/crate/automerge/latest/source/src/sync/state.rs) (`encode` keeps
  `shared_heads`; `decode` empties `sent_hashes`); automerge-repo 2.5.6 `DocSynchronizer.js:168-221`.
- [HR-Time](https://w3c.github.io/hr-time/) §2.1 (monotonic clock); [MDN performance.now](https://developer.mozilla.org/en-US/docs/Web/API/Performance/now)
  (coarsening, sleep); [HTML timers](https://html.spec.whatwg.org/multipage/timers-and-user-prompts.html) (« run steps
  after a timeout »).
- Vitest fake timers: [config](https://vitest.dev/config/faketimers); [@sinonjs/fake-timers](https://github.com/sinonjs/fake-timers).
- Yjs: [y-protocols](https://github.com/yjs/y-protocols) (sync steps 1 and 2).
- [Saltzer, Reed, Clark, End-to-end arguments](https://web.mit.edu/Saltzer/www/publications/endtoend/endtoend.pdf).
- Pinned code: quic-go v0.64.1; go-libp2p v0.51.0; `WailsNetworkAdapter.ts`, `admission.ts`, `inbound.go`,
  `stream.go`, `scope.go`, `node.go` at 255ac27.
