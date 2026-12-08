# NI2b: no loss between two peers is silent, whichever side sees it (NI2c folded in)

Status: step 1, 2026-12-08: reformalised after two design rounds broke under the model (golden rule: stop, redefine,
reformalise). The model `NoSilentLoss` is checked: every run passes, all 11 mutants are caught, and there are
3 witnesses. It corrected this plan twice (below). Spec written (§5.5, §8.7, §16.3). Vectors are drafted in
`drafts/ni2b/vectors.md`. Gates drafted (`gates/NI2b.toml`, `gates/NI2bn.toml`), with timings in
`drafts/ni2b/gate-timings.md`. Design: architect (Opus). Rigour: **complete** (peer state and wire, concurrency: closed list of
`docs/engineering-principles.md` §0). File name kept; the block is NI2b, and NI2c (sender side) is folded in.

## Why the first two designs failed, and the common root

- **Design 1, « stop reading while restarting ».** Unread bytes hold QUIC's connection credit, so the peer's ACK of our
  new stream could not pass:
  - quic-go v0.64.1 `receive_stream.go:230` and `flow_controller_connection.go:151-159`;
  - go-libp2p v0.51.0 `quicreuse/config.go:12-13`: 10 MiB per stream, 15 MiB per connection.
- **Design 2, « read and hold, reset on give-up ».** The model (`InboundLifecycleRestartLate`) found the FIN hole. Once
  the sender has closed its stream for writing, a reset from the reader tells it nothing: quic-go's `Close` cancels the
  stream's context, and a later STOP_SENDING is a no-op (RFC 9000 §3.5). Two frames were lost, unsaid.
- **The common root.** Rule L, « a loss restarts the sync state », is applied only by the side that sees the loss.
  The state that must restart is the **sender's**: Automerge's `sentHashes` never sends a change twice. The transport
  cannot always tell the sender: a FINed stream, a remote reset (`outLost(resync=false)`, `stream.go:385`), or a
  connection that dies while another lives.

## Mechanism: one end-to-end rule, two parts

The **epoch** of a node toward a peer is the life of its webview's sync state for that peer, from one `PeerUp` to the
next `PeerDown`. Leaving an epoch clears `sentHashes`, because automerge-repo 2.5.6 `beginSync` round-trips the sync
state through `encodeSyncState`/`decodeSyncState` (`DocSynchronizer.js:192`), and Automerge encodes only the shared
heads. The repair therefore lives at the end that holds the state, by the end-to-end argument.
**Evidence** (`frontend/src/net/restart-resends.test.ts`, pinned Automerge 3.5.0 and automerge-repo 2.5.6): the changes
the receiver never got are resent only when the **sender** restarts. A restart of the receiver alone loops bare sync
messages: the sender sends nothing that carries data, and the receiver stays behind. The transport's job is
only to make sure the sender's epoch ends whenever one of its frames may not have reached the peer's application.

**(R) Restart without a gap.** A restart of the session on a connection that stays open is not a departure:
- `ps.up` stays true;
- the node emits `PeerDown` then `PeerUp` **in one step** into the event queue, and frames read before stay before,
  frames read after stay after;
- it detaches the old outbound stream (graceful close, or a reset with RESTART after a failed write);
- a `Send` waits for the new stream's ACK (`outStream`).

This applies to the four triggers: write loss, OB-5, the owed resync, and the RESTART signal below. The receiver
therefore never has a window in which it reads a peer's frames and cannot deliver them. Hold, pause, give-up and
their four holes disappear. On the Go side, `activate` pushes the trust ops and the attestations again
(`wiring.go:585-590`). Presence and P-1 are unchanged, since the first `PeerUp` still follows an ACK. A real departure
(no connection left, or a refusal for membership) still has `ps.up = false`.

**(S) Whoever sees a loss makes the sender restart.** One stream reset code, `RESTART = 0x494B0002`, next to
`SyncNotMemberCode`. It travels in RESET_STREAM and STOP_SENDING on QUIC, and in yamux v5's RST code
(`stream.go:266/437`), exactly as `0x494B0001` does since PQ1d2c5.
- **Sender X** ends its epoch, with a restart (R), when any of these happens to a session stream of its own, current
  or still opening:
  - it ends other than by its own graceful close: a write failure (today's behaviour); lost with its connection while
    another lives (**today `resync=false`**); reset by the peer after the ACK, whatever the code (**today
    `resync=false`**; P-16 still closes the connection for every code but RESTART);
  - it receives RESTART before the ACK.

  A reset X makes itself in a restart carries RESTART, which tells the reader « the writer already restarted ».
- **Retired streams are watched (model finding 1b, `WatchRetired`).** X's watcher (`watchOut`) keeps reading a stream
  it retired after a move, because the FIN closes only X's direction. A reset by Y on that stream, or the loss of its
  connection before Y has closed it, restarts X while the stream belongs to the current epoch. Without this, Y's
  signal can land on a move stream that X swaps and FINs before the signal arrives (mutant `RetiredUnwatched`).
- **Receiver Y** sends RESTART on **every** X stream it has accepted that is still open, never on the stream that
  ended (it may be FINed). Model finding 1a: « the latest » cannot be known, because two openings can overtake each
  other and the ids of two connections are not ordered. A stale opening that reached Y late would take the signal,
  and X would ignore it (mutant `SignalLatestOnly`). Y does this when frames of an X stream did not reach its
  application, or may not have:
  - an X stream that has a successor (X moved, P-6, or reopened) ends by a reset other than X's RESTART, or by the
    loss of its connection;
  - a frame of X cannot be delivered: a real departure, the expectation of R-E3 (`dropQueuedLocked`), or a waiting
    stream given up at `UpWait`. Giving up the order after `ReorderWait` drops nothing, so it sends no signal.

  If Y has no accepted stream of X still open, it sends nothing, and nothing is lost unsaid. X's latest stream has
  then ended at Y, and every end at Y reaches X as an end: a reset is retransmitted until it is acknowledged (QUIC,
  RFC 9000 §3.5; yamux rides TCP, which retransmits), and otherwise the connection dies, which X sees by
  CONNECTION_CLOSE, by QUIC's 30 s idle timeout or by TCP. X then restarts by the sender rule (property
  `SignalOrSenderSees`).

  When X's stream has no successor, X sees the same end on its current stream and restarts by itself. Y never
  read-and-drops: the drop at `inbound.go:215` becomes « reset with RESTART ».
- **Both ends must follow (S): a clean switch to `/inkwell/sync/3.0.0`.** A node from before NI2b still drops frames
  silently as a receiver, so mixing the two versions is not safe. The precedent is §8.7.8: `2.0.0` is no longer served
  or opened, and an old node gets `na` from multistream-select, so it has no session and nothing to lose. Nobody uses
  the application yet (owner, 2026-12-01), so the switch costs nothing. The id changes at `node.go:98`, and the bulk
  protocol is unchanged.
- **Termination.** A restart needs no signal back: (R) loses nothing at Y, and X's own resets carry RESTART. So one
  loss gives at most two restarts, one seen by X and a redundant one from Y. Restarts that a peer forces with RESTART
  are paced at OB-6's cadence (2 s, doubling to 60 s, `node.go:161-166`). They are owed, never dropped.

### Why every known path is closed

| Path | Today | Under (R)/(S) |
|---|---|---|
| Receiver's restart window (`inbound.go:215`) | read and dropped | no window (R) |
| Real departure, park (`inbound.go:215`) | read and dropped | reset with RESTART, so the sender restarts (S) |
| Sender's current stream lost with its connection, another alive; P-15 supersede (`stream.go:385`) | silent reopen | restart (S) |
| Peer resets the sender's stream after its ACK (`stream.go:385`) | P-16 only | restart, plus P-16 unless the code is RESTART |
| Tail of a moved (FINed) stream lost, or a reset that arrives after the FIN (model `RestartLate`) | silent | X's watcher of the retired stream restarts X (`WatchRetired`); Y's signal on every open stream is defence in depth (model finding 2: equivalent mutants) |
| R-E3 drops queued frames (`scope.go:327`) | silent if the stream was not current | Y signals (S) |
| Write failure | restart | unchanged |
| Bulk lane | — | out of scope: the requester's timeouts repair it end to end (§8.1, `BulkIdleTimeout`) |

### Alternatives weighed

- **Close the connection as the signal.** A closed connection says nothing about an epoch carried on another
  connection, such as the direct one after a move. ClosePeer is forbidden by P-16, and it costs DCUtR.
- **An explicit LOST message on the receiver's own stream.** It is queued behind data, it is itself losable, and it
  needs an epoch id on the wire.
- **(S), chosen.** A reset with a code is out of band: it passes before buffered data, QUIC retransmits it until it is
  acknowledged, and it binds to the stream X writes now, so to its current epoch, with no new field.
- **Prior art.**
  - HTTP/3 uses stream error codes to say what the application did with a stream (« treat requests rejected… as though
    they had never been sent », H3_REQUEST_REJECTED, RFC 9114 §4.1.1).
  - Session 2.0 does the same with generations: rule I sends STOP_SENDING on the inbound REPO stream, and the peer
    follows (rule A, §7.3). (S) is its pre-2.0 form, with no preamble.
  - Automerge's `SYNC_RESET` flag (crate 0.9) is not in the pinned 3.5.0.

## Spec changes (written, `docs/protocol/spec.md`; `CHANGES.md` « Bloc NI2b »)

- **§5.5, rule L.** The repair is the sender's, and any loss, whichever side sees it, ends the sender's epoch. This
  cites the Vitest evidence.
- **§8.7.3: new rule P-18 « Aucune perte silencieuse »**, with (R) and (S):
  - « every accepted open stream »;
  - the watched retired stream;
  - termination and pacing;
  - the ACK of the new stream;
  - what is outside the rule (bulk, rule H);
  - the bridge's reading of the `PeerDown`/`PeerUp` pair (Annex A).
- **§8.7.4.**
  - A restart re-announces without waiting for the ACK.
  - P-16: RESTART closes nothing.
  - « Trois sortes de refus » gains RESTART, which is not a refusal.
- **§8.7.5.**
  - New rows: RESTART, a connection lost while another lives, a retired stream of the current epoch, and RESTART on a
    move stream.
  - The P-15 row now restarts.
  - A new receiver table.
- **§8.7.6, §8.7.8, §8.7.9 and the registry.** The pacing bound; `/inkwell/sync/3.0.0` with a clean switch (a 2.0.0
  node gets `na`, so it has no session and nothing to lose); the conformance list.
- **§16.3, OB-6.** Forced restarts follow its cadence.
- **The model's ACK finding goes in §8.7.3, softened.** With fairness, `AckDeliverable` holds even with no margin,
  under strong fairness of the ACK, because quic-go serves streams round-robin. The « + 1 » margin is therefore a
  safety factor and nothing relies on it.
- **No §16 table row changes at the freeze.** `TestLimitsMatchSpecification` pins every row, and a freeze must keep
  `main` green. Two rows change with the code, together with `protocol/testdata/limits.json` and `limits.go`, both
  drafted in `drafts/ni2b/vectors.md`:
  - « flux sync entrants par pair » gains the RESTART code;
  - « accusé de session sync » reads « refus … (P-16), sauf RESTART ».

**The ten points of `docs/protocol/README.md`, for P-18.**
1. Normative text: §8.7.3 P-18, with DOIT / NE DOIT PAS.
2. Versioned id `/inkwell/sync/3.0.0` in the registry, and a `CHANGES.md` entry.
3. Bytes: one stream reset code, `0x494B0002`, with no payload. Any other code keeps its meaning.
4. State machines: the §8.7.5 tables (opener, move, receiver); restart of a connection (P-17 with (R)); crossed
   openings (§8.7.5).
5. Errors and rate:
   - a malformed or unknown code is a refusal (P-16);
   - a mute peer: 15 s (P-16);
   - a flood of RESTART is paced (OB-6), §8.7.6.
6. Security: carried in end-to-end TLS, so a relay cannot forge it. A Byzantine peer gains nothing over empty heads
   (§8.7.6).
7. Interoperability: a clean switch, and a 2.0.0 node gets `na` (§8.7.8).
8. Vectors: the end-of-session-stream decision and the code (`syncack.json`, `syncorder.json`), drafted and landing
   with the code. The decoder `syncack.ReadAck`/`RefusalOf` is already fuzzed; `FuzzEndDecision` is new.
9. Model: `NoSilentLoss` with 11 mutants, plus `PeerUpAck`, `CloseScope` and `InboundLifecycleAck`.
10. The text suffices: a blind reading by a cross-family reviewer of the §8.7 diff, before the freeze.

## Model (formal-modeler; done, results in `docs/protocol/tla/README.md` « NoSilentLoss »)

Results: every run passes, all 11 mutants are caught by their named property, and there are 3 witnesses.
- `NoTailSignal`, `SignalOnlyWithoutSuccessor` and `OrderGiveUpSignals` are equivalent mutants (finding 2). With
  `WatchRetired`, X sees every loss on its own streams of the current epoch, so Y's tail signal is defence in depth,
  with its cost bounded by `RestartsBounded`.
- `InboundLifecycleAck`: `AckDeliverable` needs **strong** fairness on the ACK (quic-go v0.64.1 round-robin), and it
  holds with `ConnMargin = 0`.
- Not modelled: a Byzantine X sending RESTART (it can only touch its own frames) and time. Both are Go tests:
  `TestNSLForcedRestartsPaced` and the 30 s/`UpWait` bounds.

What follows is the plan before the model run, kept for the record.

- **New module `NoSilentLoss.tla`, both sides.** The resets and the data of different streams travel on independent
  channels, so they can be reordered across streams.
  - Sender X: an epoch, streams that are pending, current, retired (FINed) or gone, on two connections.
  - Receiver Y: in-order readers.
  - Faults, each bounded: a connection lost while the other lives; a move whose old stream's tail is stuck until its
    connection is lost (P-15 or the idle timeout), with `ReorderWait` able to expire; a write failure; a Y restart; a
    real departure of Y (park); an R-E3 drop; a Byzantine X that sends RESTART.
- **`NoSilentLoss`, end to end.** Every frame f written in epoch e is delivered to Y's application in order, or X's
  epoch passes e. It is an invariant at quiescent states, together with `<>Quiescent` under bounded faults.
- **The other properties.**
  - `RestartsBounded`: restarts ≤ 2 × losses, plus the ones X asked for itself.
  - `NoGapRestart`: during (R), no frame is read without being queued.
  - `SignalOnOpen`: RESTART is never sent on a FINed stream.
  - `SignalOrSenderSees`: a loss at Y leads to a signal, or else X sees the stream's end.
  - `RestartsBounded` must also hold when resets and data are reordered across streams.
- **Mutants.** Each must break `NoSilentLoss` unless another property is named.
  - `LostNoResync` and `RemoteResetNoResync`: today's `stream.go:385`.
  - `SignalOnEndedStream`: the FIN hole.
  - `NoTailSignal`.
  - `GapRestart`: today's `inbound.go:215`, which is design 1 and design 2's give-up.
  - `ParkDrops`.
  - `OwnResetUnmarked`: breaks `RestartsBounded`; it is a ping-pong.
  - `SignalOnlyWithoutSuccessor`.
  - `OrderGiveUpSignals`: an over-signalling mutant. It must break `RestartsBounded`; if it does not, it is recorded as
    an equivalent mutant.
- **Witnesses.**
  - A move whose tail is stuck, then lost and repaired.
  - A redundant restart under cross-stream reordering.
  - Y with no open stream left, while X sees the end.
- **`InboundLifecycle.tla` keeps its single-side lifecycle and the findings of the round.** It keeps `AckDeliverable`
  under blocked heads, with the « + 1 » margin, and its mutant `PauseStopsReading` as a witness of design 1. The hold,
  pause and give-up additions are removed, and so are their mutants (`HoldUnbounded`, `NoGiveUp`,
  `PausedWaitsForBudget`, `DiscardWhileDown`). Their properties become `NoGapRestart` in `NoSilentLoss`.
- **`PeerUpAck.tla` and `CloseScope.tla`.** A restart leaves `up` unchanged. S1 to S7 and L3 must still hold.

## Vectors and reference (`protocol/syncack`)

The reference gets a decision function for an ended session stream: (the end, the code, was it acknowledged, does it
have a successor, which side) → restart, signal, close the connection, or nothing. It is written as vectors in
`syncack.json` and `syncorder.json`, with the constant `RestartCode` in `limits.json`, and runs through the conformance
runner and gremlins (≥ 95 %). The wire changes are the code's value and the protocol id `/inkwell/sync/3.0.0`, with a
clean switch.

## Tests (Go: `synctest` + `natNet` with real quic-go, plus loopback TCP for yamux; one path each)

Go tests:
- `TestNSLRestartHasNoGap`, with subtests `resync`, `write_loss` and `owed`. A's pair `PeerDown`/`PeerUp` is adjacent
  in the queue, and every frame B wrote is delivered.
- `TestNSLStreamLostWithConnRestartsSender`, with two connections.
- `TestNSLPeerResetAfterAckRestartsSender`: a plain reset, and RESTART, which closes nothing.
- `TestNSLMovedTailLossIsSignalled`: relay to direct, then the relay is cut before the tail is read.
- `TestNSLParkResetsWithRestart`.
- `TestNSLRuleCloseSignals`: R-E3.
- `TestNSLOwnResetNotResignalled`.
- `TestNSLSignalOnEveryOpenStream`: a stale opening reaches Y after a newer one; both get RESTART (finding 1a).
- `TestNSLRetiredStreamWatched`: after a move, a reset by Y on the retired stream restarts X, and so does the loss of
  its connection before Y closed it (finding 1b).
- `TestNSLForcedRestartsPaced`.
- `TestNSLAckUnderBlockedHeads`: the margin, on real QUIC with shrunk windows, and on TCP.

Each test's red mutant is in the gate's catalogue.

Webview (Vitest), the load-bearing assumption:
- `restart-resends.test.ts`, written and green on `main`: « SENDER restarts the receiver's session: dropped changes
  are resent, B does nothing » and « RECEIVER restarts its own session: A does NOT resend (B stays behind) »;
- to write: « a PeerDown then PeerUp in one step reach the repo as a new epoch, unmerged (P-18 (R)) »
  (`WailsNetworkAdapter.test.ts`, with mutant NB1), and on the Go side `TestNSLPairReachesBridgeAdjacent`
  (`internal/app`), through Wiring's `reconcile`.

## Netsim (PC1b)

One fault, scenario 6 with `NETSIM_FAULT=resync-on-frame` (NI2a's tag and file), plus seed 20795 twice and seeds 1
and 2. The Go tests on real transports carry the other paths. The red run must show C2 failing today. If it does not,
the run stays an environment check, and this is recorded before the freeze.

How the hook works (`gates/NI2bn.toml`, to write before that gate's freeze):
- It lives in `internal/transport/p2p`, behind the build tag `netsimfault`.
- The scenario writes the fault's kind into bob's file. Each hook acts only on its own kind, so NI2a's
  `drop-first-attest` and this one never consume each other's file. NI2a's hook gains that check.
- While the file holds `resync-on-frame`, the next sync frame bob reads makes him restart his session to that peer,
  as OB-5 does, and the file is removed.

## Gate and size (≤ 45 min, caps measured on `main` before the freeze)

Final, measured (`drafts/ni2b/gate-timings.md`):
- **`gates/NI2b.toml`**: caps sum to 2315 s (38.6 min ≤ 45), and a green run should take about 22 min. Its criteria
  are lint, pregate, tla, vectors, go-named, ts-named, go-mutants, ts-mutants and regression.
  - The tla criterion holds `^NoSilentLoss` and `^InboundLifecycle`, 33 exact verdicts, measured at 443 s.
  - `^PeerUpAck` (239 s), `^PU1dCloseScope` (199 s) and `^IV1PQMember` (20 s) gain only the Restart action. They run
    in `mise run formal` (step 4 of `done`).
- **`gates/NI2bn.toml`**: netsim, caps 730 s. It is frozen once its hook and its red run exist.

The table below is the estimate from before the measurements.

| Criterion | Estimate |
|---|---|
| lint and pregate | 2 min |
| tla: InboundLifecycle 17 runs and its kept findings; NoSilentLoss about 3 runs, 8 mutants, 2 witnesses; PeerUpAck and CloseScope again | ≈ 14 min |
| vectors and reference | 1 min |
| go-named | 5 min |
| ts-named | 2 min |
| go-mutants | 8 min |
| regression: `./internal/transport/... ./internal/bridge/ ./internal/app/` | 5 min |
| netsim | ≈ 15 min |
| **Total** | **≈ 52 min** |

The total is over the 45 min cap, so the gate is split: **NI2b** without netsim (≈ 37 min) and the companion gate
**NI2bn** for netsim, run right after NI2b merges. If the model run measures more than 20 min, NoSilentLoss gets a gate
of its own, written before the code (method v2, rule 4: re-split, never drop a proof).

## Costs and residual risks

- **More restarts [NI2b].** Each one is one Automerge exchange per shared document, with shared heads kept. Their
  sources are real losses (a connection that dies, a supersede, a lost move tail), and they are paced when a peer
  forces them. The netsim runs of NI2bn count them.
- **Restarts may be redundant [NI2b]**, at most one per loss (X sees the loss and Y signals it). This is accepted: being
  precise would need an epoch id on the wire, which belongs to session 2.0.
- **Bulk stays outside** `NoSilentLoss` [done], repaired by its requester; §8.7.3 P-18 says so. Bulk is
  request-and-response, checked against the content hash: the server keeps no « already sent » state like
  `sentHashes` and answers every `want` again. A lost slice is asked again by the requester's timer
  (`BulkIdleTimeout` 30 s, `BulkRangeFailures` 3, §16.1), so the hazard of rule L does not apply to it.
- **App-level refusals** stay rule H [NI2a], repaired by NI2a's pull. The two blocks meet only in that `activate` pushes the
  attestations again.

## Cross-family review 2 (Nemotron, on the reformalised plan; `.task/ni2b-plan2-review.md`, « needs change »)

1. **Refuted: « RESTART lost, no open stream left ».** Delivering frames of an old epoch is not a loss: Automerge
   applies any change, whatever the sync state. And when Y has no open stream of X, X has seen its stream end and
   restarts, because resets are retransmitted (QUIC, and yamux over TCP) or the connection dies. This is now written
   into (S), with the property `SignalOrSenderSees`.
2. **Partly taken: « reordering of a reset and new data gives a double restart ».** A reset X makes in its own restart
   carries RESTART, which tells Y « the writer restarted », so Y sends nothing back. Only a plain end (the loss of a
   connection) can give the one redundant restart the plan already accepts. Taken into the model: reordering across
   streams, under which `RestartsBounded` must hold.
3. **Refuted as a silent path, taken as a model fault: « a move whose FIN is lost ».** QUIC retransmits a FIN like
   data, so the tail is lost only if the old stream's connection dies. Y sees that loss (P-15 proves the older
   connection, `supersede.go:22`; otherwise the 30 s idle timeout fires) and signals on the successor. `ReorderWait`
   only reorders and drops nothing. The plan's line « give-up of the order » was wrong and is fixed. The model fault
   « move with stuck tail » is added.
4. **Refuted: « honest ping-pong under loss; pace per epoch ».** A restart never signals the peer (R), and only a drop
   does. QUIC recovers lost packets without losing stream data. Restarts therefore follow real end-of-stream events: a
   write stalled for 90 s, or a lost connection, which reconnect back-off bounds. Pacing per epoch would reset the pace
   at every restart and remove the bound against a Byzantine peer, so the pace stays keyed by peer (`node.go:161-166`).
5. **Refuted as an amplification: « a Byzantine peer forces resync work ».**
   - A forced restart costs one Automerge exchange per shared document from the shared heads: a bloom filter and the
     changes the peer lacks. It does not resend the history.
   - OB-6's pace allows about 15 forced restarts per 10 min (2, 4, 8, 16 and 32 s, then 60 s).
   - Any member can already do more, unpaced, by sending a sync message with empty heads: Automerge then clears
     `sentHashes` and sends the whole document (sync.rs, « remote peer has lost all its data »).
6. **Taken, already in the plan: « the bridge contract is unproven ».** The webview test « a restart pair clears
   sentHashes and resends » is being written by another agent (`frontend/src/net/restart-resends.test.ts`, not
   duplicated here). It is a frozen gate criterion, together with « the pair reaches the webview unmerged ». An
   empty-heads round trip gives a fresh state, which is the wanted case.
7. **Taken, by another route: « old peers treat 0x494B0002 as `RefusedOther` and close ».** That reading is right:
   `RefusalOf`, `order.go:141-150`. The review's claim that « Y drops the resend as duplicates » is wrong:
   `sentHashes` filters the sender only, and a receiver applies any change. But an old node still drops frames
   silently as a receiver, so a mixed pair is not safe. Hence the clean switch to `/inkwell/sync/3.0.0`. No one uses
   the application yet, so no capability bit or epoch field is needed.
8. **Faults: taken in part.**
   - Taken: a move with a stuck tail, reordering across streams, and the witness for no open stream left.
   - Bulk is refuted: it has no `sentHashes`-like state, and its requester repairs it (Costs).
   - Old peers are refuted, since the switch to 3.0.0 makes them unable to open a session.
   - The witness for Byzantine pacing is time-based, so it is a Go test (`TestNSLForcedRestartsPaced`).
9. **Refuted: « a yamux RST is not retransmitted ».** yamux runs over TCP, which retransmits; a RST is lost only with
   its connection, which the sender sees.

## Review trail

- **Nemotron, 2026-12-08** (`.task/ni2b-plan-review-nemotron.md`), on design 2.
  - The deadlock as it was written was false: `openOut` reads the ACK, `stream.go:363`.
  - Its real form was QUIC's connection credit, which is now the model's `AckDeliverable` and the « + 1 » margin.
  - Budget and restart spam: (R) removes the holds, and forced restarts are paced.
- **Formal model, same day.** It found the FIN hole and the margin. Both are kept above.
- **Next.** A cross-family review of this plan, then of the gate, before the freeze.

## Sources

- QUIC: [RFC 9000 §2.2, §3.5, §4.1](https://www.rfc-editor.org/rfc/rfc9000.html).
- HTTP/3: [RFC 9114 §4.1.1](https://www.rfc-editor.org/rfc/rfc9114.txt).
- HTTP/2: [RFC 9113 §5.2.2](https://www.rfc-editor.org/rfc/rfc9113.txt).
- libp2p stream error codes: [specs PR 623](https://github.com/libp2p/specs/pull/623) and
  [issue 479](https://github.com/libp2p/specs/issues/479).
- yamux: [spec](https://github.com/hashicorp/yamux/blob/master/spec.md).
- Automerge: [sync.rs](https://raw.githubusercontent.com/automerge/automerge/main/rust/automerge/src/sync.rs) and
  [sync/state.rs](https://docs.rs/crate/automerge/latest/source/src/sync/state.rs).
- [Saltzer, Reed, Clark, End-to-end arguments](https://web.mit.edu/Saltzer/www/publications/endtoend/endtoend.pdf).
- Pinned code:
  - quic-go v0.64.1, `receive_stream.go`, `flow_controller_*.go`;
  - go-yamux v5.1.0, `stream.go:266/437/469`;
  - automerge-repo 2.5.6, `DocSynchronizer.js:168-221`.
