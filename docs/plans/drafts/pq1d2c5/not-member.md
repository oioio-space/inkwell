# PQ1d2c5 — refusal for membership (draft, under cross-family review)

Status: proposed 2026-12-08 (architect, Opus), before any code. Changes published rules (§8.7.3, §8.7.4 P-16), so a
review by another model family comes first (method v2, rule 3).

## Problem

Draft R-E1 makes a project stream (sync, bulk) need P to be a member *now*, enforced at the transport (an Opus security
finding: a key-matching non-member's sync frames were ACK'd, queued, and delivered as P's after admission). In a
cross-project join, the host admits the guest at redeem and opens sync at once; the guest holds the Welcome until the
restart (`join.go` `hold`, N-11), so it has no member record for the host and refuses. The host applies published
P-16 (any refusal closes the opening's connection): every join breaks (`TestPrePinLinkToHostKeptWithoutRedial`, named
in the frozen gate, and about ten `internal/app` join tests). On `HEAD` the guest ACK'd because `admitted()` also
counted `Allow`.

## Rule

- **R-E1, last sentence, replaced.** A refusal for the key closes c. A refusal for membership is sent only on a
  connection whose key passed: the stream is reset with code `NotMember` (`0x494B0001`) and nothing is closed. The
  opener that reads that code parks the opening: it closes nothing, starts no timer, and announces `PeerDown` if no
  acknowledged session remains. It opens again only when (a) `E(P)` changes (R-E4), (b) it accepts a project stream
  from P, or (c) a new connection to P arrives (P-17).
- **§8.7.3 step (2).** « réinitialiser avec le code `0x494B0001`, sans rien écrire, si le pair n'est pas membre ; la clé
  est déjà jugée (§8.8.10) ».
- **§8.7.4, « Trois sortes de refus ».** « une réinitialisation portant `0x494B0001` est un **refus pour adhésion** : le
  nœud ne ferme rien, n'attend rien et ne réessaie pas de lui-même ; l'ouverture reste en attente jusqu'à (a) un
  changement d'attente chez lui (R-E4), (b) un flux de projet de ce pair accepté, (c) une nouvelle connexion (P-17) ;
  `PeerDown` s'il était annoncé et n'a plus de session accusée. » P-16's « un refus dû au pair lui-même … » then covers
  only refusals without that code.

## Code

- `protocol/limits.go`: `SyncNotMemberCode`. `protocol/syncack/order.go` `OnRefusal`: a refusal kind and `ParkAction`
  (a move is abandoned, a bulk send fails, neither closes). New `sync_refusal` cases in `syncorder.json`.
- `internal/transport/p2p`: `linkproof.go` `held` resets `errScopeMember` with `ResetWithError(code)`, key refusals stay a
  plain reset plus close; `stream.go` `isNotMember` beside `isBusy`; `openOut` sets `ps.parked` and calls
  `announceDownLocked` when the peer was announced (`settleLocked` returns early when `ps.connected`).
- Re-arm: `startOpenLocked` refuses while `ps.parked` except from `scope.go` `offerOpenings`, `inbound.go` after
  `acceptInbound` writes the ACK (`handleStream`, `handleBulkStream`), and the new-connection path (P-17).
  `internal/app` is unchanged.

## Model

- LinkEligibility: `FarOpen(s)` (H opens a project stream on a proven `s` while `bound = None`), reaction operator
  `FarRefusalCloses`, `FALSE` in the sound model (a stutter: the frozen gate's 22 verdicts are unchanged). Mutant M18
  (`TRUE`, a `Down(s)` not counted in `lost`) violates `JoinerServed`; `MaxLoss` hid the unbounded refuse-and-close
  loop.
- CloseScope: `RecvResetMember` parks; `Stranded` gains `admit[Other(n)]`; mutant « parked, never re-armed » violates
  `NeverStranded`.
- These mutant runs use names outside the frozen `tla` criterion's pattern `^IV1PQ(Link[A-Za-z]+|Ask|Redeem)$` (it
  requires exactly 22 verdict lines); `mise run formal` runs them at done step 4.

## Tests (controlled time)

`TestMemberRefusalKeepsConnection` (c and the lobby stream kept, one opening, no dial, past 15 s),
`TestMemberRefusalRearmedByInbound` (B admits A later, both reach `PeerUp` on the same c, 0 dials),
`TestKeyRefusalNeverCarriesCode`, `TestParkedPeerAnnouncedDown`, `TestStrangerRefusalGrantsNoTenure` (closes at the
window's end, IV-6), `TestRefuserNoRetryStorm` (openings equal re-arm events); syncack vectors; mutation of
`protocol/syncack` ≥ 95 %.

## Byzantine analysis

- A non-member: only the opener's reaction changes. An honest node opens project streams only to peers it holds as
  members, so a non-member never gets our opening; a non-member that opens gets the code and nothing more. The
  refuser keeps or closes c by its own connection rule (Admit, open window or `Allow` with IV-6/IV-7, `Drop`); the
  refusal neither extends nor resets it.
- A member that always refuses keeps one idle connection, which membership already grants; no retries: (b) needs an
  accepted stream (membership, bounded by the resource manager's 4 streams and 2 places), (c) is bounded by RF-1..5.
- The code is sent after the key check, inside TLS end to end: a relay cannot forge it. If it is lost (delivery is best
  effort), the opener falls back to today's P-16 close, which is safe.

## Prior art and rejected options

- Stream-level refusal keeping the connection: [RFC 9113 §8.7](https://www.rfc-editor.org/rfc/rfc9113.html#section-8.7)
  `REFUSED_STREAM`, [RFC 9114 §8.1](https://www.rfc-editor.org/rfc/rfc9114.html#section-8.1) `H3_REQUEST_REJECTED`.
- libp2p error codes ([specs PR 623](https://github.com/libp2p/specs/pull/623), open): 0–0xFFFF reserved to libp2p,
  delivery best effort; `StreamGated` 0x1008 means « blacklisted », so not reused. Upstream registration of
  `0x494B0001` is not requested (a public act, the owner's decision).
- [gossipsub v1.1 PRUNE backoff](https://github.com/libp2p/specs/blob/master/pubsub/gossipsub/gossipsub-v1.1.md#prune-backoff-and-peer-exchange)
  waits a timed backoff; here the refuser's own opening is the signal: no idle retries, no added delay.
- Rejected: a « ticket host » status in `E(P)` (ACKs another project's sync, the finding in reverse, and guest→host
  still fails); deferring the host's open (breaks R-E4, M6 `TestAdmittedWhileConnectedGetsSession`, deadlocks if both
  defer); the `na` answer (handlers are global, §8.7.8 reads `na` as « old version, close »); a refusal byte instead of
  the ACK (P-4, P-7 would force `/inkwell/sync/3.0.0`).

## Review round 1 (DeepSeek V4 Pro, Orca worker, 2026-12-08) and answers

- **Deadlocks (both parked in a cross join; a second connection left idle; no timer).** Not held, with the evidence:
  a cross-project join ends in a *process* restart on the joined folder (`internal/app/join.go`, `hold` and the
  package comment: « the process restarts on that folder »). The connection that carried the refusal dies with the
  old process; the new process dials (trigger (c) at the host) and, its list now naming the host, opens sync itself
  (trigger (a) at the guest, (b) at the host). A parked opening therefore never outlives its connection, so it needs
  no timer of its own: rule added below. `ps.parked` is per peer; every re-arm offers on every kept connection
  (`offerOpenings` walks `connsLocked(p)`), so a second connection is never left aside.
- **Parked lifetime, stated.** Added to R-E1: « A parked opening ends when its connection closes or when it is re-armed;
  it holds nothing else. » The model states it as a liveness property, not by narrowing `Stranded`: in CloseScope,
  under weak fairness of `Close` and of the re-arm actions, `Parked ~> (Open \/ ConnGone)`; the mutant « never
  re-armed » violates it.
- **PeerDown/PeerUp churn.** In a join the host has no acknowledged session with the guest before the guest's first
  accepted opening, so it never announced it: no `PeerDown` is emitted. `PeerDown` on a refusal applies only to a peer
  that was announced and has just lost its last acknowledged session (a member that stopped recognising us), which is
  a real loss of sync.
- **P-16 contradiction.** Intended: this proposal is the change to P-16 and §8.7.3, published in `docs/protocol/spec.md`
  with the block, after this review (the ADR 0034 process for a protocol change is a reviewed spec edit with its
  vectors and models).
- **Early `Node.Expect` at redeem (the reviewer's simpler alternative).** Rejected for confidentiality: before the
  restart the guest's runtime is its *current* project X. Marking the host a member there would make the guest open
  and accept X's sync with H, who is not a member of X: X's documents would flow to H. The held Welcome (N-11) exists
  precisely so that nothing of Y is adopted, and nothing of X shared, before the switch.
- **Model wording (M18).** M18 is a LinkEligibility mutant (`FarRefusalCloses` = `TRUE`); the CloseScope mutant is
  separate. Neither verdict joins the frozen `tla` criterion's 22 lines; both run under `mise run formal`.
- **Code range.** `0x494B0001` is above libp2p's reserved `0–0xFFFF` (specs PR 623), in the application range; a byte
  after multistream-select would need a new protocol version (P-4, P-7), as noted.
