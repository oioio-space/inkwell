---
status: accepted
date: 2026-11-28
decision-makers: [Mathieu]
---

# A lobby admission is idempotent for the admitted device, and the joiner retries a request lost in transport

## Context and problem

In the lobby (`/inkwell/lobby/1.0.0`, spec §8.2), the host consumes the ticket and signs the joiner's Add, and only
then writes the Welcome on the stream. If that stream or its circuit closes after the signature, the Welcome is lost.
The same device's retry is then refused `1 Invalid`, because the ticket is gone. So the device is a signed member that
never received its project. This was seen on GitHub (NS8: netsim scenario 8, seed 20774, run 44067599148): Alice and
Carol logged `transport: unknown peer` for Bob, whose Add Carol had signed, while Bob's page stayed « Seul ». The
recovery gap is proven independently of the close's origin by a Go witness that drops the first Welcome: it fails
10/10 with `invite: the invitation is not valid`. The plan is
[docs/plans/2026-11-21-ns8-scenario8.md](../plans/2026-11-21-ns8-scenario8.md).

In the same exchange, two review findings
([2026-11-14 review](../reviews/2026-11-14-ultrareview-admission-invite.md), findings 1 and 2) and one defect come
from the same missing rule:
- a refusal after a state change: `admit` signs before checking the Welcome's size, and `redeem` consumes the ticket
  before signing;
- an Ask that outlives its window or its stream;
- the joiner's 2 min window, which ends before the host's 2 min answer wait, so « connection closed » replaces
  « declined ».

## Decision drivers

- Liveness under circuit loss: a relayed circuit can close at any moment, for reasons outside the lobby (a relay's
  limits, a NAT rebinding, HP1's superseded connection).
- Safety under full Byzantine writers and strangers: no double Add, no admission without an outstanding ticket or a
  person's accept, and a replay from another key refused.
- No change of the public wire and no new protocol identifier, if the rules allow it (ADR 0034, versioning).
- No new durable state on the host.

## Considered options

- **A. Idempotent admission keyed by the authenticated device key, plus the joiner's retry.** A request from a
  device that is already a member gets the Welcome of the current list and changes nothing, whatever the secret. On
  a transport failure, the joiner reconnects and resends the same request, within a deadline. This is the
  [IETF Idempotency-Key](https://datatracker.ietf.org/doc/draft-ietf-httpapi-idempotency-key-header/) pattern
  (draft-07, expired 2026-04), but with a natural key the transport already authenticates. The membership is
  durable (spec §14), so the key needs no table and survives the ticket's expiry and a host restart.
- **B. Idempotent admission keyed by the invitation.** The host keeps an in-memory record (consumed ticket →
  admitted key) until the ticket would have expired, and answers a replay from that key only. This is the classic
  at-most-once table of Liskov, Shrira and Wroclawski
  ([Efficient at-most-once messages based on synchronized clocks](https://scholarworks.brandeis.edu/esploro/outputs/journalArticle/Efficient-at-most-once-messages-based-on-synchronized/9923957908801921)).
  The record is lost at a restart, and it dies with the ticket's 15 minutes, while the Add it protects lives on.
  The model's mutant MI15 shows the loss: `CommittedJoins` is violated after a restart.
- **C. Admission with an acknowledgement (two phases).** The host sends a provisional Welcome; the joiner
  acknowledges; only then does the host sign and send the final Welcome. This is the pattern of TLS 1.3's Finished
  (key confirmation, [RFC 8446 §4.4.4](https://www.rfc-editor.org/rfc/rfc8446.html)), Noise's handshake completion
  ([noiseprotocol.org](https://noiseprotocol.org/noise.html)) and Magic Wormhole's final `ack: ok` with a SHA-256
  ([file-transfer protocol](https://magic-wormhole.readthedocs.io/en/latest/file-transfer-protocol.html)).
  - None of them removes the uncertainty of the last message. Wormhole's documentation leaves a failure before the
    ack undefined. MLS states that members « cannot assume that the client is a member » until it has proven
    receipt of its Welcome, and relies on a Delivery Service for delivery
    ([RFC 9750 §3.7, §5.2.3](https://www.rfc-editor.org/rfc/rfc9750.html)).
  - With no server, the final Welcome here can be lost exactly as today, so option C still needs A's idempotent
    replay. It also adds a message kind and a second round trip on the very circuit whose loss is the problem.
  - The joiner must hold its Add in the Welcome to verify it (spec §8.2). Signing after the ack means an unsigned
    provisional state on both sides, and a new version of the lobby with negotiation (old joiners never acknowledge).
- **D. The joiner's retry alone.** It does not work: the ticket is consumed and the retry gets `1 Invalid`, which is
  the NS8 witness.

## Decision

Option A, with the rules that make it safe (spec §8.2, IV-1 to IV-9). A member's Welcome obeys the 262 144-byte
bound like any other; past it, the answer is TooLarge and nothing changes (review C1). A refusal changes nothing (IV-3): one decision
at a time, in a fixed order, the ticket consumed with the signature. A decision is bounded by `D_dec` = 10 s, and a
device's newer request supersedes its undecided older one. An Ask ends with its window, its timer and its stream
(IV-4). A received request ends with its reply: neither window's end nor the joiner's deadline cuts it (IV-6, IV-7).
Each attempt's deadline covers the host's read (10 s), `T_ask` and `D_dec`.
The size and the deadline are checked again where the list's changes are serialized, right before the signature, so a list grown meanwhile refuses with nothing signed (IV-3). A device declined by a person or by `T_ask` is declined again for `T_ask` without asking anew, so a lost Declined does not repeat the question (IV-4). One Welcome per peer every 2 s among the Welcomes a member asks again (IV-8); an admission's own Welcome is not counted, since it comes once per admission and a retry right after its loss must not go unanswered. No wire change (IV-9).

Option A gives exactly-once *effect* from at-least-once *delivery*, the property TLS 1.3 asks of anything that may be
replayed: clients « MUST only send early data which they deem safe to be replayed », and the retry attack « MUST be
dealt with by any application » ([RFC 8446 §8](https://www.rfc-editor.org/rfc/rfc8446.html)). It beats B because its
key is durable and costs no state. It beats C because no acknowledgement can be the last message, and C would still
need A.

### Consequences

- Good: a lost Welcome, a lost circuit or a host restart after the signature no longer leaves a device outside. The
  model checks this (`CommittedJoins`, `NoGhost`) under every interleaving of its bounds.
- Good: findings 1 and 2 and the join-window defect are closed by the same rules, and none adds a message.
- Less good: a member can now ask any host for the Welcome at any time. It learns nothing it is not already owed by
  SET (§6.1), and IV-8 bounds the rate.
- Residual: an admitted device whose Welcome was lost, and whose list then outgrew 262 144 bytes, gets TooLarge on
  its retry. That is the invitation's existing bound; a paged Welcome would lift it.
- Residual: an admission whose device never comes back (it gives up, or cannot reach the host before its deadline)
  leaves a member that never connected. The host had agreed to admit it, and no acknowledgement protocol removes this
  case. An admin can remove it.
- Not decided here: making the Welcome carry the document's root when the genesis has none (F1 of PC1b). The ns8
  plan shows no need for it: the failure is before any announcement. An unsigned root stated by the host would be a
  new trust input; the signed root belongs to TR1.

### Confirmation

- Model: [docs/protocol/tla/Invitation.tla](../protocol/tla/Invitation.tla), S1-S8 and L1-L3, mutants MI1-MI19,
  ten witnesses, in `mise run formal`.
- Vectors: `protocol/vectors/invite.json` (`lobby_decide`, `lobby_retry`).
- Gate: `gates/IV1.toml`. It runs the Go witness of the lost Welcome, the join-window test, netsim scenario 8 with
  seed 20774 repeated, and mutation of `protocol/invite`.

## More information

- Plan: [docs/plans/2026-11-28-iv1-invitation.md](../plans/2026-11-28-iv1-invitation.md).
- Review this once a third-party implementation needs to tell « already a member » from « admitted now » (a new
  Welcome flag would then be an additive change).
