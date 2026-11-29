# IV1 — the lobby's admission survives a lost Welcome, a refusal changes nothing, a request ends with its reply

2026-11-28 · block IV1 · tier **complete** (peer wire and state between peers, admission, bytes from a stranger) ·
step 1 (specify in executable form) · spec §8.2 (rules IV-1 to IV-9) · [ADR 0046](../adr/0046-idempotent-lobby-admission.md) ·
model [Invitation.tla](../protocol/tla/Invitation.tla) · vectors `protocol/vectors/invite.json` · gate `gates/IV1.toml`.

## 1. What IV1 fixes

| # | Defect | Source |
|---|---|---|
| D1 | NS8. During an invitation the joiner's circuit closes and the host's signed Welcome is lost; the arrival fails | GitHub run 44067599148, netsim scenario 8, seed 20774; [ns8 plan](2026-11-21-ns8-scenario8.md) |
| D2 | The joiner's join window (2 min) ends before the host's 2 min answer wait; a joiner nobody answers sees « connection closed », not « declined » | `PROGRESS.md`, IV1 (2026-11-23) |
| D3 | `admit` signs and broadcasts the Add before checking the Welcome's size; `redeem` consumes the ticket before signing | [review 2026-11-14](../reviews/2026-11-14-ultrareview-admission-invite.md), finding 1 |
| D4 | An Ask stays acceptable after its window or its stream ended | same review, finding 2 |
| D5 | (asked) Whether the Welcome should carry the document's root, lifting F1 of PC1b | `PROGRESS.md`, IV1 |

## 2. Root cause of D1, with its proof

**Cause: the lobby's admission commits on the host before its result is delivered, and is not repeatable.** The
host commits (consumes the ticket, signs and broadcasts the Add) and only then writes the Welcome, once, on the
stream. Nothing lets the same device get that result again: after any loss of the reply, the retry is refused.

- **The code.** `Host.redeem` (`internal/invite/flow.go:334-347`) calls `take` (`:351-368`), which deletes the
  ticket, then `admit` (`:428-444`), which calls `Issue` (sign, apply, broadcast) and builds the Welcome. The p2p
  handler then writes it once (`internal/transport/p2p/lobby.go:79-87`); a failed write resets the stream and is
  forgotten. A second Redeem of the same secret finds no ticket and gets `ReasonInvalid` (`:339-341`), whoever
  sends it. The joiner makes one attempt (`internal/app/invites.go:353-355`), and on any error drops the host
  (`:387-390`).
- **The CI evidence.** On run 44067599148, Bob's lobby read failed: « connection closed locally, yamux code 0 », and
  the binding answered HTTP 422 after 48.3 ms. Afterwards Alice and Carol both logged `transport: unknown peer` for
  Bob's PeerID, so Carol had signed Bob's Add and it had reached Alice, while Bob never held the project. This is the
  commit-before-delivery state, observed.
- **The witness.** The out-of-tree Go test (`~/.cache/inkwell/ns8-evidence/lost-welcome-test.txt`) runs the real
  host and joiner on a fake clock and drops only the first Welcome after the host signed. The same device then
  retries with the same, still-fresh ticket. Replayed on this tree (`018ecbc`, overlay, `-race -count=10`), it fails
  **10/10** with `invite: the invitation is not valid` (`gates/IV1/WITNESSES.md`).
- **The trigger is not the cause.** Which local call closed Bob's connection is still unknown: 51 local replays,
  with CI's identities and `GOMAXPROCS=4`, never reproduced it (ns8 plan). It does not matter for the remedy. A
  relayed circuit can close for many reasons: the relay's limits, a NAT rebinding, HP1's superseded connection
  (P-15), a crash. Since the commit makes Bob a wanted member at Carol, Carol's own connection management can start
  on that link while the Welcome is in flight. A protocol whose last message can be lost must make its effect
  repeatable. Pinning the trigger stays an open question (§9), not a precondition.

## 3. Root cause of D2, with its proof

**Cause: the joiner's window is a fixed duration counted from before its connection, while the host's wait counts
from its own read.**

- `openForJoin` sets `joinUntil = now + 2 min` (`internal/app/invites.go:202-206`) before `Connect` (`:383-384`).
- The host starts `AskTimeout` (2 min) only when it reads the Ask (`internal/invite/flow.go:388`).
- At `joinUntil`, `SetOpen`'s timer runs `sweep` (`internal/transport/p2p/node.go:799-800`), which closes every peer
  that `Admit` refuses (`:818-821`). The host is still a stranger to the joiner, so its connection goes, with the
  waiting lobby stream.

So the joiner's sweep fires at t0 + 120 s, and the host's Declined is written at t0 + connect + one-way + 120 s,
which is later. The joiner's own context (`AskTimeout + redeemTimeout`, `:369`) would wait until 150 s, but its node
closes the link at 120 s. This is deterministic, not a race. A related host-side gap: when « visible » ends by
itself (`Visible()` is only a comparison, `flow.go:233-238`), no waiting Ask is declined (D4). Its sweep also closes
the stranger before any reply.

## 4. Remedies compared

| Option | Safety (double Add, admission without the secret or a person, replay) | Liveness under circuit loss | Public protocol | Verdict |
|---|---|---|---|---|
| **A. Idempotent by membership + joiner's retry** (chosen) | A member's request signs nothing; a ticket admits one device; another key's replay gets Invalid | Recovers after any loss, the ticket's expiry or a host restart: membership is durable | No wire change; `/inkwell/lobby/1.0.0` kept; behaviour only | **chosen** |
| B. Idempotent by an in-memory record of the ticket | The same | Lost at a restart and when the ticket would expire; the Add outlives it (model mutant MI15) | No wire change | rejected |
| C. Two phases: provisional Welcome, ack, sign, final Welcome (TLS Finished, Noise completion, Wormhole `ack: ok`) | Fewer ghost members if the joiner leaves before the ack | The final Welcome can still be lost: it needs A anyway; two round trips on the failing circuit | A new message, a new version with negotiation, unsigned provisional state | rejected |
| D. The joiner's retry alone | — | Fails: the ticket is consumed and the retry gets Invalid (the witness) | — | rejected |

Sources and reasoning are in [ADR 0046](../adr/0046-idempotent-lobby-admission.md).
- RFC 8446 §8: TLS makes replay safety the application's duty.
- RFC 9750 §3.7 and §5.2.3: MLS does not assume a Welcome arrived, and relies on a delivery service that we do not
  have.
- The IETF Idempotency-Key draft-07: the general pattern.
- Liskov, Shrira and Wroclawski: the at-most-once table, which option B is.
- Magic Wormhole's file-transfer protocol: its final ack, with no defined failure semantics.

Beyond the prior art, the key is the identity the transport already authenticates (Noise or TLS 1.3 bind the
PeerID). It is durable by construction, so the idempotence costs neither state nor a new field.

## 5. Rules (spec §8.2) and their proofs

| Rule | Text (short) | Model property (mutant) | Vectors | Go test (step 2) |
|---|---|---|---|---|
| IV-1 | a Redeem admits only with an outstanding ticket, one device per ticket | `OneTicketOneDevice`, `AddJustified` (MI4, MI18) | `lobby-redeem-*` | `TestReplayFromOtherDeviceRefused` |
| IV-2 | a member's Redeem or Ask gets the Welcome and changes nothing, visible or not; past 262 144 bytes, TooLarge (review C1) | `CommittedJoins` (MI1, MI2, MI15), `WelcomeFits` (MI19) | `lobby-redeem-member-*`, `lobby-ask-member-*`, `lobby-answer-accept-member-too-large` | `TestRedeemAfterLostWelcome` (the NS8 witness), `TestRedeemRetryAfterExpiry`, `TestRedeemRetryAfterHostRestart`, `TestMemberAskOutsideWindow`, `TestMemberWelcomeTooLarge` |
| IV-3 | one decision at a time, in order; a refusal changes nothing; `D_dec` 10 s; a newer request supersedes an undecided one | `AddOnce`, `RefusalChangesNothing`, `NoGhost` (MI4-MI6, MI16, MI17) | `lobby-redeem-too-large`, `-sign-fails`, `-slow-decision`, `lobby-answer-accept-*` | `TestRefusalChangesNothing`, `TestDecisionDeadline`, `TestNewerRequestSupersedes` |
| IV-4 | an Ask ends by accept, decline, `T_ask`, the window's end (Declined) or its stream's end (withdrawn) | `NoLateAccept`, `AskEnds` (MI7, MI8, MI14) | `lobby-answer-*` | `TestAskEndsWithWindow`, `TestAskEndsWithStream` |
| IV-5 | the joiner reconnects and resends after a transport failure: 2, 4, 8 s, 4 attempts, each starting within 30 s or 150 s of the first send and waiting its own deadline | `CommittedJoins`, `JoinEnds` (MI3, MI13) | `lobby-retry-*` | `TestJoinRetriesAfterLostWelcome` (real nodes) |
| IV-6 | no window's end closes a connection carrying a lobby exchange in progress | `HeardNotClosed` (MI11) | — | `TestSweepSparesLobbyExchange` |
| IV-7 | the joiner's window lasts until its request ends; its Ask deadline is `T_ask` + 30 s from the first send | `HeardNotClosed`, `CommittedJoins` (MI9, MI10, MI12) | — | `TestJoinWindowLastsTheRequest` (D2) |
| IV-8 | one Welcome per peer every 2 s, among the Welcomes a member asks again (an admission's own is given once, and a retry right after its loss is answered; amended at step 2) | — (time bound) | `lobby-redeem-member-welcome-*` | `TestWelcomeRate` |
| IV-9 | no wire change; old and new peers interoperate as before | — | the existing `lobby.json` unchanged | the existing lobby tests |

Spec §16's « salon » row is pinned by `protocol/limits_test.go` to the constants of `protocol/limits.go`. So it
changes at step 2, with `protocol/testdata/limits.json` and the new constants, to exactly this text (the gate's
`docs` criterion):

`| salon | requête 4096 o / 10 s ; réponse 262 144 o ; traitement 3 min ; décision signée en 10 s au plus ; Ask : réponse en 120 s ; un Welcome par pair toutes les 2 s ; reprise : 4 essais, après 2, 4 puis 8 s, dans 30 s (Redeem) ou 150 s (Ask) depuis le premier envoi | par pair | flux fermé ; débit : réinitialisé sans réponse | nouvelle requête ; reprise (IV-5) |`

## 6. Model

`Invitation.tla` (README « Invitation »): an honest joiner, a Byzantine device holding the ticket's text, two streams
each, circuit loss, host restart, a signature failure, an oversize Welcome, ticket expiry, both flows. S1-S7 and
L1-L3 under weak fairness of the joiner, the host's handlers and time, and S8 for review C1 (the list's size against
the Welcome's room, with outside growth). Two sound runs (largest 86,848 distinct states, 19 s), twenty mutants and ten
witnesses: 32 runs, 84 s, all as expected. Two wider configurations passed once and were left out of the suite: 7.7 min
for no rule (README « Invitation »).

The first draft of the rules failed `CommittedJoins` in both flows, which added two rules to IV-3:
- **Supersede.** An older Redeem handler whose stream died signed after the joiner's retry had been refused Failed.
  Now a newer request supersedes an undecided one (MI16).
- **`D_dec`.** The joiner gave up while the host was still deciding an accepted Ask. Now the decision is bounded
  under the joiner's margin (MI17).

## 7. Vectors

`protocol/vectors/invite.json`, generated by `protocol/cmd/vectors/invite.go` from the rules' text. It holds 33
`lobby_decide` cases (the host's decision: reply, reason, Add signed, ticket consumed) and 12 `lobby_retry` cases (the
joiner's next step). They are `proposed`, with scope `transport`, and are not enforced at step 1 so that `main` stays
green. At step 2, the reference (`protocol/invite`) and the conformance decoders are written, and `enforce` becomes
`step-3` with the cases unchanged (the gate pins their digest). The wire vectors (`lobby.json`) do not change (IV-9).

## 8. Step 2: what the code must do

- `protocol/invite`: a pure decision (`Decide`) and retry rule (`NextAttempt`) that pass the vectors; conformance
  decoders `lobby_decide` and `lobby_retry`; the generator sets `enforce: step-3`.
- `protocol/limits.go` gets the new bounds (`D_dec`, `T_ask`, the Welcome interval, the retry schedule and the
  deadlines); the §16 row as §5; `testdata/limits.json`.
- `internal/invite`:
  - `Host` decides through `Decide`, under one admission lock, in IV-3's order, and supersedes per device;
  - waiting Asks end at the window's natural end and with their stream's context;
  - a member's Ask is served outside the window;
  - IV-8.
- `internal/transport/p2p`:
  - the lobby handler's context ends when its stream ends (the read half's EOF or reset);
  - `sweep` spares a peer with a lobby exchange in progress, in either direction, and closes it when the exchange
    ends.
- `internal/app`:
  - `enter` retries by `NextAttempt`, reconnecting between attempts;
  - the join window lasts until `enter` returns (no fixed `joinWindow`);
  - each attempt waits until its own deadline (30 s or 150 s from its send); a retry starts only within the start
    budget of the same value, counted from the first send.
- Go mutants MG1-MG6 in `scripts/netsim/mutants.toml`, with the tuples frozen in the gate.

## 9. Open questions and residuals

- **The trigger of NS8.** Still unknown which local close cut Bob's lobby. Candidates are Carol's connection
  management once Bob is wanted (HP1, P-15) and the relay's own limits. → IV1 records it as a residual; it does not
  block the remedy. The netsim criterion keeps scenario 8 seed 20774 as regression evidence only. Statistically,
  zero failures in 51 + 12 runs says nothing about a one-in-many race.
- **Ghost member.** An admission whose device never returns: inherent (§8.2.6); an admin removes it. The UI could
  show « invited, never connected » → UX1.
- **D5 (the root in the Welcome): not taken.** The ns8 plan does not show it needed. Bob failed before any
  announcement, and once the Welcome arrives the 51 local replays converge. PC1b's scenario failures were traced to
  HP1, not F1 (`PROGRESS.md`, handoff of 2026-11-15). A root stated by the host and absent from the genesis would be
  an unsigned trust input in the Welcome; the signed root belongs to TR1 → TR1.
- **Shard balance.** IV1's 32 runs join TLA shard 2/3 (86 to 118 runs): 84 s here, about 2.5 min hosted at the
  measured ratio of 1.8 (SendPath 44 s here, 79.9 s in CI2's table). Its cold peak over the last 54 runs is 16.6 min,
  so about 19 min of 45. Shard 3/3 (cold peak 32.5 min, 72 %) is the one nearest its cap, and IV1 does not touch it; its margin is watched → CI3.
- **The 15 s pending deadline (RF-4).** It frees a stranger's ledger place, not its connection. A 2 min Ask is
  therefore unaffected; the step 2 tests must confirm it on the real node → IV1.
