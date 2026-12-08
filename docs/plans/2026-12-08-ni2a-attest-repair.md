# NI2a — repair of a lost attestation (rigour: complete)

Status: plan, 2026-12-08, before the model and the gate. Design: architect (Opus), from the NI-2 netsim failure of
`main` run 47957365779 (traces kept in `../inkwell-artifacts/ni2-47957365779/`). Cross-family review of this plan and
of the gate comes before the freeze (method v2, rule 3).

## Defect and root cause

After a 25 s blackout during a large paste, Bob's webview dropped Alice's resent paste as uncovered: 66 « sync message
dropped » lines from `#enforce` (`frontend/src/net/WailsNetworkAdapter.ts`) through `Coverage.filter`
(`frontend/src/net/coverage.ts`). Automerge never resends a change it has sent (`sentHashes`; « assumes a reliable
in-order stream »), so the two texts never converged.

**Root cause.** The receiver drops for good any change that no attestation covers. Attestations are pushed once, with
no delivery feedback, and the receiver can lose one silently in several places:
- `deliver` while the session is restarting (`internal/transport/p2p/inbound.go`, `!ps.up`);
- `w.held` cleared on `PeerDown` (`internal/app/wiring.go`);
- `onAttest` while the peer is not in `w.up` (`internal/app/attest.go`);
- `Verify` refusing a signer that the receiver's list does not hold yet.

The published spec already closes this class, and the code implements none of it: §9.4 step 3 (bounded wait), §6.2
`ATTEST_WANT`, rule H. This is open item N-14 of `docs/protocol/inventaire.md` (major, review 02-fable).

The exact loss path of the CI run is not proven: the Go logs are at INFO, and the trace shows a real connection loss
(`-3→-4`, « no recent network activity »). The fix therefore does not depend on which path lost the attestation.

## Rule (spec text to add to §8.7; no new protocol rule)

« Jusqu'à la session 2.0, ATTEST_WANT(doc) voyage sur le flux sync existant, canal 0x04, corps = doc (1–64 octets,
§5.2) ; un pair sans ce canal l'ignore (§1.4.2) et l'attente du demandeur finit à son expiration. Une modification non
couverte attend dans la file d'AH-3 (mêmes bornes, ordre AH-4), rejugée à chaque attestation reçue ; à 30 s, refus
(règle H). »

Limits:
- a want is sent at the hold, then every 15 s;
- at most 64 wants per peer per 15 s, in both directions (`protocol.AttestWantSentPerPeriod`,
  `AttestWantServedPerPeriod`);
- holds are bounded at 4 per document and 8 MiB;
- a held change expires at 30 s.

Traffic flows only on a miss, one document per request. This is the reviewed C12 decision. It is also the practice of
Byzantine-tolerant CRDTs: hold an update until its dependencies arrive, and re-request the missing ones
([Kleppmann–Howard, Byzantine Eventual Consistency](https://arxiv.org/pdf/2012.00472);
[Jacob et al.](https://arxiv.org/pdf/2109.10554);
[Kleppmann, BFT CRDTs](https://martin.kleppmann.com/papers/bft-crdt-papoc22.pdf);
[Keyhive notebook 05](https://www.inkandswitch.com/keyhive/notebook/05/);
[automerge sync.rs](https://raw.githubusercontent.com/automerge/automerge/main/rust/automerge/src/sync.rs)).

Rejected:
- **Pull of every attestation on session start.** Every document and signer at each restart, which a Byzantine peer
  can loop; and it misses losses in mid-session and while the list lags.
- **Re-attest on every handshake.** One hybrid signature per document fanned out to every peer, and it re-signs only
  the sender's own heads, never relayed ones.
- **A session-restart signal.** A new wire event that fixes only the transport's down window.
- **A hold without a want.** It fixes reordering, not loss.

## Code

- **Webview** (`frontend/src/net/`):
  - `coverage.ts`: `Coverage.filter` returns « uncovered (heads) » instead of rejecting, and rejects only at expiry.
  - `admission.ts`: `hold` gets the cause « uncovered », with a 30 s deadline and the same AH-3 bounds.
  - `WailsNetworkAdapter.ts`: `#deliver`/`#enforce` hold the message and want at once, then every 15 s.
    `#receiveAttested` re-judges the document. Expiry takes today's strip path and is counted.
- **Bridge.** A new internal `AttestWant` envelope (Annex A), with its vectors.
- **Go:**
  - `internal/app/wiring.go`: `chanAttestWant = 0x04` in `mux.Split`, read in `control`. Unknown channels are already
    dropped (`internal/transport/mux`).
  - `internal/app/attest.go`: `AttestWant`, sending capped; `onAttestWant`, serving capped, answered from
    `attestStore.forDoc`.
  - Codecs and limits live in the `protocol` module; inkwell imports them without a private copy.

## Model (step 1, formal-modeler)

Extend `docs/protocol/tla/AdmissionHold.tla`, which already models `sentHashes`, the asymmetric overflow and the
bounded hold. Add attestation frames, a lost attestation, the want and its answer, expiry, and a Byzantine phantom head.

Properties:
- no uncovered change is delivered;
- the hold is bounded;
- wants are capped;
- convergence once the attestation can arrive.

Mutants:
- drop on uncovered (it must reproduce the NI-2 counterexample);
- no want;
- release before covered;
- no expiry;
- serving uncapped;
- out-of-order release (AH-4).

## Tests

TypeScript, on fake timers:
- « uncovered change waits and lands on its attestation (§9.4.3) »;
- « want at hold then every 15 s, ≤ 64/15 s (§6.2) »;
- « expiry refuses at 30 s, counted »;
- « hold bounds 4/doc 8 MiB (AH-3) »;
- « phantom head refused, no loop ».

Go:
- `TestAttestWantAnswersHeldAttestations`;
- `TestAttestWantServedCap`;
- `TestAttestWantIgnoredByOldPeer`.

The diagnostic `flapNode` test is dropped. It proves only that Go never re-pushes an attestation, which stays true
after this fix, because the repair is pulled by the webview.

Mutants in `scripts/netsim/mutants.py` and in the Go and TS catalogues: hold reverted to drop, want skipped, caps
removed.

## Netsim criterion (environment assumptions only, rule 16)

Scenario 6, C2 strict (Bob has the whole paste within 35 s of the restore):
- seed 20795 five times, plus seeds 1–3, with zero failures;
- Bob's trace has zero « sync message dropped » and zero expiries.

Red for the right reason: a hook under a netsim build tag discards Bob's first attestation from Alice. C2 must fail
before the fix and pass after it.

## Out of this block

NI2b: the transport hardening P-18, a new rule in §8.7.3. While a node restarts a peer's session, it stops reading the
peer's inbound streams and discards nothing from them. Reading resumes at the same session's next announcement;
otherwise the stream is reset. This removes one trigger at its source, and models it in `InboundLifecycle.tla`.

## Cross-family review of this plan (DeepSeek V4 Pro, Orca worker, 2026-12-08)

Verdict: sound enough to model and implement; nothing blocking. Root cause and repair confirmed. The Byzantine vectors
are bounded: phantom heads, want floods, hold exhaustion, answer amplification, mute peers, replays. Two points taken
into the plan:
- **Revocation re-judges the hold at once.** When the coverage store revokes a signer (`coverage.ts`), the held messages
  of its documents are re-judged in the same step and refused, rather than waiting for the 30 s expiry. Test:
  « revocation refuses held changes at once »; model: a `Revoke` action, with the hold drained in the same step.
- **The transitional carrier is said exactly.** Channel 0x04 of the mux on the current sync stream carries the raw
  document id (1–64 bytes, §5.2), not a session 2.0 CONTROL frame. Opcode 0x0A stays reserved for session 2.0. The
  §8.7 paragraph says so, and names the mux rule that drops an unknown channel (`internal/transport/mux`).
