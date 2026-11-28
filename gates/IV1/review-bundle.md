# Cross-family review: block IV1 (inkwell), specification and gate, before the freeze

You are reviewing, adversarially, a protocol change of a serverless collaborative editor (libp2p, Ed25519 identities,
a signed member list). You have no tools: everything you need is below. Cite file and line (or section and rule
number) for every finding. Answer in English.

Threat model: every member, including a writing device or a removed admin, may be fully Byzantine; strangers speak
only to the lobby during an invitation window; sitting admins are trusted. Connections are authenticated (TLS 1.3 or
Noise bind each connection to the peer's Ed25519 key).

What changed: the lobby (`/inkwell/lobby/1.0.0`, one request and one reply per stream) keeps its wire format. Its
decisions change (spec §8.2, rules IV-1 to IV-9). A member's Redeem or Ask gets the Welcome and changes nothing
(idempotence keyed by the authenticated device key). The joiner retries a request lost in transport. A refusal changes
nothing. An Ask ends with its window, timer and stream. A received request ends with its reply. One Welcome per peer
every 2 s.

Please answer each question, then list any other finding. Give each a severity (critical, major, minor) and a
verdict for the whole: « accept », « accept with corrections », or « revise ».

1. Root cause. Does §2 of the plan prove the cause of NS8 (commit before delivery, not repeatable), or only a
   possible one? Is anything in the CI evidence inconsistent with it?
2. Safety of IV-2. Can a Byzantine member or a stranger use « a member's request gets the Welcome whatever the
   secret » to learn something, to cause a signature, or to amplify traffic beyond IV-8? Does IV-2 break the coarse
   refusal of §8.2 (an oracle on ticket validity or on membership for anyone but the requester)?
3. IV-3's order and atomicity. Is the decision order complete: member, ticket or accept, size, signature, consume? Is
   « the ticket consumed in the same step as the Add » implementable when `Issue` writes to disk and broadcasts? Is
   superseding a device's older undecided request safe against a Byzantine device that floods its own requests?
4. `D_dec` = 10 s against the joiner's 30 s margin. Is the timing argument behind « the joiner gives up only after
   every host decision about it has ended » sound with a slow disk, or with a host under load?
5. IV-4 and IV-6. Can a stranger hold a connection longer than intended by keeping a lobby exchange open (3 min at
   the host, the deadline at the joiner)? Does IV-6 interact badly with RF1's pending-connection quotas (spec §16.1,
   RF-3, RF-4: 15 s, 48 in all)?
6. IV-5 and IV-7. Are the retry schedule and deadlines consistent (2, 4, 8 s; 4 attempts; 30 s and 150 s from the
   first send)? Is there a case where an honest joiner shows « connection closed » with no fault?
7. Compatibility (IV-9). Is « no wire change, same protocol identifier » correct, given that a new host now answers
   a member's Ask outside the window, and Redeem from a member with a Welcome?
8. The model (Invitation.tla). Does its abstraction of time by order hide a real interleaving? The abstractions are
   `DeadlineBeforeAnswer` FALSE, `DecisionBounded`, the immediate stream-end detection, and one ticket. Are the
   fairness assumptions too strong? Is any property vacuous despite its witness? Is any mutant caught for the wrong
   reason?
9. The vectors. Do the 41 cases pin every rule they claim? Is any expected value wrong against the spec text?
10. The gate. Can each criterion pass with the defect still present, or fail for a reason outside IV1? Is anything
    indispensable missing (e.g. a test on the real relay circuit, a TypeScript side, the person-ticket path)?
11. The rejected options (an in-memory record keyed by the invitation; a two-phase admission with an acknowledgement;
    the joiner's retry alone). Is the rejection right, or is there a better design the plan missed?
12. D5: the Welcome does not state a root the genesis lacks. Is the reason (an unsigned trust input; the signed root
    belongs to TR1) right?



---

## File: docs/plans/2026-11-28-iv1-invitation.md

```markdown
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
| IV-2 | a member's Redeem or Ask gets the Welcome and changes nothing, visible or not | `CommittedJoins` (MI1, MI2, MI15) | `lobby-redeem-member-*`, `lobby-ask-member-not-visible` | `TestRedeemAfterLostWelcome` (the NS8 witness), `TestRedeemRetryAfterExpiry`, `TestRedeemRetryAfterHostRestart`, `TestMemberAskOutsideWindow` |
| IV-3 | one decision at a time, in order; a refusal changes nothing; `D_dec` 10 s; a newer request supersedes an undecided one | `AddOnce`, `RefusalChangesNothing`, `NoGhost` (MI4-MI6, MI16, MI17) | `lobby-redeem-too-large`, `-sign-fails`, `-slow-decision`, `lobby-answer-accept-*` | `TestRefusalChangesNothing`, `TestDecisionDeadline`, `TestNewerRequestSupersedes` |
| IV-4 | an Ask ends by accept, decline, `T_ask`, the window's end (Declined) or its stream's end (withdrawn) | `NoLateAccept`, `AskEnds` (MI7, MI8, MI14) | `lobby-answer-*` | `TestAskEndsWithWindow`, `TestAskEndsWithStream` |
| IV-5 | the joiner reconnects and resends after a transport failure: 2, 4, 8 s, 4 attempts, each starting within 30 s or 150 s of the first send and waiting its own deadline | `CommittedJoins`, `JoinEnds` (MI3, MI13) | `lobby-retry-*` | `TestJoinRetriesAfterLostWelcome` (real nodes) |
| IV-6 | no window's end closes a connection carrying a lobby exchange in progress | `HeardNotClosed` (MI11) | — | `TestSweepSparesLobbyExchange` |
| IV-7 | the joiner's window lasts until its request ends; its Ask deadline is `T_ask` + 30 s from the first send | `HeardNotClosed`, `CommittedJoins` (MI9, MI10, MI12) | — | `TestJoinWindowLastsTheRequest` (D2) |
| IV-8 | one Welcome per peer every 2 s | — (time bound) | `lobby-redeem-member-welcome-*` | `TestWelcomeRate` |
| IV-9 | no wire change; old and new peers interoperate as before | — | the existing `lobby.json` unchanged | the existing lobby tests |

Spec §16's « salon » row is pinned by `protocol/limits_test.go` to the constants of `protocol/limits.go`. So it
changes at step 2, with `protocol/testdata/limits.json` and the new constants, to exactly this text (the gate's
`docs` criterion):

`| salon | requête 4096 o / 10 s ; réponse 262 144 o ; traitement 3 min ; décision signée en 10 s au plus ; Ask : réponse en 120 s ; un Welcome par pair toutes les 2 s ; reprise : 4 essais, après 2, 4 puis 8 s, dans 30 s (Redeem) ou 150 s (Ask) depuis le premier envoi | par pair | flux fermé ; débit : réinitialisé sans réponse | nouvelle requête ; reprise (IV-5) |`

## 6. Model

`Invitation.tla` (README « Invitation »): an honest joiner, a Byzantine device holding the ticket's text, two streams
each, circuit loss, host restart, a signature failure, an oversize Welcome, ticket expiry, both flows. S1-S7 and
L1-L3 under weak fairness of the joiner, the host's handlers and time. Four sound runs (largest 359,533 distinct
states, 66 s), nineteen mutants, nine witnesses: 32 runs, all as expected (`mise run formal`, 2026-11-28).

The first draft of the rules failed `CommittedJoins` in both flows, which added two rules to IV-3:
- **Supersede.** An older Redeem handler whose stream died signed after the joiner's retry had been refused Failed.
  Now a newer request supersedes an undecided one (MI16).
- **`D_dec`.** The joiner gave up while the host was still deciding an accepted Ask. Now the decision is bounded
  under the joiner's margin (MI17).

## 7. Vectors

`protocol/vectors/invite.json`, generated by `protocol/cmd/vectors/invite.go` from the rules' text. It holds 29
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
  an unsigned trust input in the Welcome; the signed root belongs to TR1.
- **Shard balance.** The IV1 runs join TLA shard 2/3 (about 2 min); check the CI2 plan's headroom at the first CI run.
- **The 15 s pending deadline (RF-4).** It frees a stranger's ledger place, not its connection. A 2 min Ask is
  therefore unaffected; the step 2 tests must confirm it on the real node.

```


---

## Spec: docs/protocol/spec.md §8.2 (as changed by IV1)

```markdown
### 8.2 `/inkwell/lobby/1.0.0` (*existant*)

Un flux **bidirectionnel** ouvert par l'inconnu : une trame requête (≤ 4096 octets, lue en
moins de 10 s), puis une trame réponse (≤ 262 144 octets) ; le traitement côté hôte dure au
plus 3 min (il peut attendre une personne).

```
requête  { kind u8 : 1 Hello | 2 Ask (name str8) | 3 Redeem (project [32] ; secret [16] ; name str8) }
réponse  { kind u8 : 1 Hello (machine str8 ; title str8)
                   | 2 Welcome (root_url str16 ≤ 512 ; n u16 ≤ 1024 ; n × (len u32 ; op))
                   | 3 Refused (reason u8, registre §20.7) }
```

- Hello et Ask d'un inconnu ne sont servis que pendant que l'hôte est visible ; Ask attend l'accord
  d'une personne. Redeem présente le secret d'un ticket ; l'hôte le compare **en temps constant**,
  ne l'accepte qu'une fois et avant expiration, puis signe l'ajout du nouvel appareil (règles
  IV-1 à IV-4 ci-dessous).
- Welcome porte la liste dans l'ordre d'application. Le nouvel appareil **DOIT** vérifier la
  chaîne depuis la genèse, chaque clé (§3.2), et que l'empreinte de la genèse est le
  `project` de son ticket. `root_url` est celui de la genèse, rien d'autre (une racine que la
  genèse n'a pas reste à l'annonce de l'inviteur, §8.2.6).
- Un refus est volontairement grossier : ticket faux, utilisé, expiré ou d'un autre projet
  donnent toujours `1 Invalid`.

Les règles IV-1 à IV-9 (bloc IV1, [ADR 0046]) font de l'admission une opération qu'on peut
**rejouer** sans risque : la perte d'une réponse, d'un flux ou d'un circuit n'y laisse jamais un
appareil signé dehors, et une demande reçue finit par sa réponse. Modèle :
[tla/Invitation.tla](tla/Invitation.tla) ; vecteurs : `invite.json` (`lobby_decide`, `lobby_retry`).

#### 8.2.1 Décision de l'hôte (IV-1 à IV-3)

« Membre » veut dire : rôle non nul au pli de la liste (§4.9, règle 5), suspendu ou non. La clé
du demandeur est celle que la connexion authentifie (§17) ; rien d'autre ne l'identifie.

- **IV-1 (secret).** Un Redeem n'ajoute un appareil que si son secret désigne un ticket **en
  cours** de l'hôte, pour ce `project`, avant son expiration ; un ticket admet **un seul**
  appareil. Hors IV-2, tout autre secret donne `1 Invalid` et ne change rien. Redeem est servi
  que l'hôte soit visible ou non.
- **IV-2 (une demande d'un membre ne change rien).** Un Redeem ou un Ask dont le demandeur est
  **déjà membre** **DOIT** recevoir un Welcome construit sur la liste actuelle, sans rien signer
  et sans toucher aux tickets, quel que soit le secret présenté et que l'hôte soit visible ou
  non. La clé d'idempotence de l'admission est donc la clé authentifiée de l'appareil, dont
  l'appartenance est durable (§14) : la reprise survit à l'expiration du ticket et au redémarrage
  de l'hôte. Hello n'est pas concerné (servi seulement pendant la fenêtre « visible »).
- **IV-3 (une décision, dans l'ordre ; un refus ne change rien).** L'hôte décide les Redeem et
  les Ask acceptés **un à la fois** (un verrou d'admission pour toutes les demandes), en lisant
  l'état au moment où il décide, dans cet ordre, et s'arrête au premier échec :
  1. le demandeur est-il membre ? → IV-2 ;
  2. Redeem : le ticket est-il en cours (IV-1) ? sinon `1 Invalid` ; Ask : une personne l'a-t-elle
     accepté ? sinon IV-4 ;
  3. le Welcome, liste actuelle plus l'ajout (un op d'au plus 4096 octets, §16, plus sa longueur sur 4 octets), tient-il
     dans 262 144 octets ? sinon `5 TooLarge` ;
  4. signer et appliquer l'ajout (§4) ; un échec de signature, d'application ou d'écriture donne
     `4 Failed` ;
  5. consommer le ticket (Redeem), **dans la même étape** que l'ajout.

  Un refus, à toute étape, laisse la liste et les tickets **exactement** comme avant. Une
  décision qui n'a pas signé dans `D_dec` = 10 s après la lecture de sa requête (Ask : après
  l'accord) ne signe plus et répond `4 Failed`. Une requête nouvelle d'un appareil **remplace**
  sa requête précédente que l'hôte n'a pas encore commencé à décider : celle-ci finit sans
  réponse (flux réinitialisé) et ne signe jamais. Cela vaut pour Redeem ; un Ask d'un pair dont
  un Ask attend déjà reçoit `3 Busy` (le premier finit par IV-4).

#### 8.2.2 Fin d'une demande Ask (IV-4)

- **IV-4.** Une demande Ask en attente finit par la première de ces causes :
  - une personne l'accepte : décision IV-3 ;
  - une personne la refuse : `2 Declined` ;
  - `T_ask` = 120 s depuis sa lecture sans réponse : `2 Declined` ;
  - la fin de la fenêtre « visible », d'elle-même ou fermée par une personne : `2 Declined`, pour
    chaque demande en attente ;
  - la fin de son flux (réinitialisé, connexion fermée) : la demande est **retirée**, sans
    réponse ni signature, et disparaît de la liste que voit la personne.

  Une réponse d'une personne à une demande finie est refusée localement ; elle ne signe rien.

#### 8.2.3 Côté de l'appareil qui rejoint (IV-5, IV-7)

- **IV-5 (reprise).** Quand un Redeem ou un Ask échoue **en transport** (flux réinitialisé, pas de
  réponse, connexion fermée), l'appareil qui rejoint se reconnecte à l'hôte (aux adresses du
  ticket, ou à celles de l'appareil vu sur le réseau local) et renvoie **la même requête**,
  après 2 s, puis 4 s, puis 8 s : 4 essais au plus, et un essai ne part que dans le **budget de
  départ** : Redeem 30 s, Ask `T_ask` + 30 s = 150 s, comptés depuis le **premier envoi** (la
  connexion avant le premier envoi n'est pas comptée). Chaque essai parti attend sa réponse
  jusqu'à **son propre délai**, de même valeur (30 s ou 150 s depuis son envoi), sauf échec de
  transport. Un `Refused`, ou une réponse mal formée ou qui ne se vérifie pas (§8.2), finit la
  demande sans nouvel essai. Quand plus aucun essai n'est possible, la personne voit « connexion
  perdue ».
- **IV-7 (fenêtre de celui qui rejoint).** L'appareil qui rejoint laisse l'hôte, qui lui est
  inconnu, se connecter jusqu'à la **fin de sa demande** (Welcome vérifié, refus, délai, ou
  annulation par la personne), jamais pendant une durée fixe comptée avant elle. Le délai d'un
  essai couvre tout ce que l'hôte peut encore faire de sa requête : lecture en 10 s au plus
  (§8.2), puis `T_ask` (Ask) et `D_dec` : 10 + 120 + 10 = 140 s < 150 s, et 10 + 10 = 20 s < 30 s
  pour un Redeem. Un `Declined` de l'hôte arrive donc toujours avant ce délai, et une décision
  commencée finit avant que l'appareil abandonne l'essai.

#### 8.2.4 Connexions et débit (IV-6, IV-8)

- **IV-6.** Aucun appareil ne ferme, à la fin de sa fenêtre d'inconnus, la connexion d'un inconnu
  qui porte un **échange de salon en cours** (côté hôte : requête lue, réponse pas encore écrite ;
  côté de celui qui rejoint : requête envoyée, réponse pas encore lue). Il la ferme quand
  l'échange finit. L'échange reste borné : 3 min de traitement chez l'hôte, le délai IV-5 chez
  l'autre.
- **IV-8 (débit).** Un hôte envoie au plus **un Welcome par pair toutes les 2 s** ; une requête
  qui en demanderait un plus tôt est réinitialisée sans réponse. Les reprises IV-5 (2 s au
  moins) ne la rencontrent jamais ; un membre byzantin ne tire ainsi pas plus de 128 Kio/s de
  liste d'un hôte par le salon.

#### 8.2.5 Machines à états

```
hôte, par requête :   lue ──► (Redeem) décision IV-3 ──► Welcome | Refused
                       │
                       └──► (Ask d'un inconnu, visible) en attente ──► accord ──► décision IV-3
                                     │                        refus, T_ask, fin de fenêtre ──► Declined
                                     └── fin du flux ──► retirée (sans réponse)
rejoint :  envoi ──► attente ──► Welcome vérifié ──► fini
                       │   └──► Refused / réponse fausse ──► fini (sans reprise)
                       └── échec de transport ──► reconnexion + renvoi (IV-5) ──► attente
                                                 └── plus d'essai possible ──► « connexion perdue »
```

#### 8.2.6 Sécurité, compatibilité (IV-9)

- **Rejeu.** Une requête rejouée par **le même** appareil est sans effet (IV-2) ; par un autre
  appareil, elle se heurte à IV-1 (`1 Invalid`, ticket consommé). Le flux de salon est chiffré et
  authentifié par la connexion (§17) : un tiers ne rejoue rien. Un membre ne gagne rien à IV-2 :
  la liste lui est déjà due par SET (§6.1), et IV-8 en borne le débit.
- **Résiduel.** Une admission signée dont l'appareil ne revient jamais (il abandonne, ou ne
  retrouve plus l'hôte avant son délai) laisse un membre qui ne s'est jamais connecté, que l'hôte
  avait accepté de faire entrer (ticket ou accord d'une personne). Aucun protocole à accusé ne
  supprime ce cas (la dernière réponse peut toujours se perdre) ; IV-5 et IV-7 le réduisent à une
  coupure qui dure plus que le délai. Un admin peut retirer ce membre (§4).
- **Racine.** Le Welcome ne porte que la racine de la genèse (§8.2) : faire énoncer par l'hôte
  une racine que la genèse n'a pas ajouterait une donnée non signée ; la racine signée relève du
  bloc TR1.
- **IV-9 (compatibilité).** Le format ne change pas et `/inkwell/lobby/1.0.0` garde son
  identifiant : IV-1 à IV-8 ne changent que des décisions. Un appareil qui rejoint sans IV-5
  devant un hôte IV1 : comme avant, sans reprise. Un appareil IV1 devant un hôte sans IV-2 : sa
  reprise après un Welcome perdu reçoit `1 Invalid`, comme avant IV1, et la personne voit
  « invitation non valable ».

```


---

## Spec diff outside §8.2

```diff
@@ -2503,5 +2623,6 @@ de `protocol` ; un test par ligne vérifie la borne, la borne + 1 et la reprise.
   admin retiré, peut être malveillant ; il ne doit jamais gêner les autres. Les inconnus ne
   parlent qu'au salon, pendant une fenêtre d'invitation. Les admins en place sont de confiance
-  ([ADR 0017], résiduel R7 de l'[ADR 0031]).
+  ([ADR 0017], résiduel R7 de l'[ADR 0031]). Une admission par le salon se rejoue sans effet par
+  l'appareil admis et se refuse à tout autre (§8.2, IV-1 à IV-3).
 - **Authentification** : TLS 1.3 (QUIC) ou Noise (TCP) lie chaque connexion à une clé
   Ed25519 ; le relais voit qui parle à qui et combien, jamais le contenu. Sans la validation
@@ -2845,4 +2966,5 @@ déterministe envisagé (→ validité de [RFC 8949 §5.3.1]).
 [ADR 0036]: ../adr/0036-link-probe.md
 [ADR 0045]: ../adr/0045-direct-upgrade-retry.md
+[ADR 0046]: ../adr/0046-idempotent-lobby-admission.md
 
 ## Annexe A — Pont interne Go ↔ webview (hors contrat public)
```


---

## File: docs/adr/0046-idempotent-lobby-admission.md

```markdown
---
status: proposed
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

Option A, with the rules that make it safe (spec §8.2, IV-1 to IV-9). A refusal changes nothing (IV-3): one decision
at a time, in a fixed order, the ticket consumed with the signature. A decision is bounded by `D_dec` = 10 s, and a
device's newer request supersedes its undecided older one. An Ask ends with its window, its timer and its stream
(IV-4). A received request ends with its reply: neither window's end nor the joiner's deadline cuts it (IV-6, IV-7).
Each attempt's deadline covers the host's read (10 s), `T_ask` and `D_dec`.
One Welcome per peer every 2 s (IV-8). No wire change (IV-9).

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
- Residual: an admission whose device never comes back (it gives up, or cannot reach the host before its deadline)
  leaves a member that never connected. The host had agreed to admit it, and no acknowledgement protocol removes this
  case. An admin can remove it.
- Not decided here: making the Welcome carry the document's root when the genesis has none (F1 of PC1b). The ns8
  plan shows no need for it: the failure is before any announcement. An unsigned root stated by the host would be a
  new trust input; the signed root belongs to TR1.

### Confirmation

- Model: [docs/protocol/tla/Invitation.tla](../protocol/tla/Invitation.tla), S1-S7 and L1-L3, mutants MI1-MI18,
  nine witnesses, in `mise run formal`.
- Vectors: `protocol/vectors/invite.json` (`lobby_decide`, `lobby_retry`).
- Gate: `gates/IV1.toml`. It runs the Go witness of the lost Welcome, the join-window test, netsim scenario 8 with
  seed 20774 repeated, and mutation of `protocol/invite`.

## More information

- Plan: [docs/plans/2026-11-28-iv1-invitation.md](../plans/2026-11-28-iv1-invitation.md).
- Review this once a third-party implementation needs to tell « already a member » from « admitted now » (a new
  Welcome flag would then be an additive change).

```


---

## docs/protocol/CHANGES.md, IV1 entry

```markdown
# Bloc IV1 : une admission par le salon se rejoue, un refus ne change rien (2026-11-28, proposé)

Constats : NS8 (scénario 8 de la simulation de réseau, graine 20774, sur GitHub) : pendant une invitation, le circuit
de celui qui rejoint se ferme après que l'hôte a signé son ajout ; le Welcome est perdu, et la reprise du même appareil
reçoit `1 Invalid` (témoin Go 10/10, `docs/plans/2026-11-21-ns8-scenario8.md`). Revue du 2026-11-14 (constats 1 et 2,
`docs/reviews/2026-11-14-ultrareview-admission-invite.md`). Fenêtre de 2 min de celui qui rejoint plus courte que
l'attente de 2 min de l'hôte (2026-11-23). Plan : [2026-11-28-iv1-invitation.md](../plans/2026-11-28-iv1-invitation.md) ;
décision : [ADR 0046](../adr/0046-idempotent-lobby-admission.md).

| Constat | Changement | Où |
|---|---|---|
| L'hôte consomme le ticket et signe l'ajout avant d'écrire le Welcome ; un Welcome perdu laisse l'appareil signé dehors, sa reprise est refusée | une demande d'un membre reçoit le Welcome de la liste actuelle, sans rien signer ni toucher aux tickets, Redeem ou Ask, visible ou non : la clé d'idempotence est la clé authentifiée de l'appareil (IV-2) ; celui qui rejoint se reconnecte et renvoie la même requête après un échec de transport, 4 essais, 2, 4 puis 8 s, dans son délai (IV-5) | §8.2.1, §8.2.3 |
| `admit` signe avant de vérifier la taille du Welcome ; `redeem` consomme le ticket avant de signer (constat 1) | une décision à la fois, dans l'ordre membre → ticket ou accord → taille → signature → ticket consommé dans la même étape ; un refus ne change rien ; décision signée en 10 s au plus ; une requête nouvelle d'un appareil remplace la précédente non décidée (IV-3) | §8.2.1 |
| Un Ask reste acceptable après sa fenêtre ou son flux (constat 2) | un Ask finit par l'accord, le refus, `T_ask`, la fin de la fenêtre (Declined) ou la fin de son flux (retiré, sans réponse) (IV-4) | §8.2.2 |
| La fenêtre de 2 min de celui qui rejoint finit avant le `Declined` de l'hôte | la fenêtre dure jusqu'à la fin de la demande ; délai Ask 150 s depuis le premier envoi (IV-7) ; aucune fenêtre qui finit ne ferme un échange de salon en cours (IV-6) | §8.2.3, §8.2.4 |
| Un membre pourrait tirer la liste sans fin par le salon | un Welcome par pair toutes les 2 s (IV-8) | §8.2.4 |
| Compatibilité | aucun changement de format, `/inkwell/lobby/1.0.0` gardé (IV-9) | §8.2.6 |
| Racine dans le Welcome (F1 de PC1b) | **non retenu** : le Welcome garde la racine de la genèse ; une racine énoncée par l'hôte serait une donnée non signée ; la racine signée relève de TR1 | §8.2, §8.2.6 |
| Preuves | modèle `Invitation` (S1-S7, L1-L3 ; mutants MI1-MI18 ; neuf témoins) ; vecteurs `invite.json` (`lobby_decide`, `lobby_retry`, proposés) | §8.2, `tla/Invitation.tla`, `protocol/vectors/invite.json` |
```


---

## File: docs/protocol/tla/Invitation.tla

```tla
------------------------------ MODULE Invitation ------------------------------
(***************************************************************************)
(* Block IV1, spec §8.2 (rules IV-1 to IV-9), ADR 0046, plan               *)
(* docs/plans/2026-11-28-iv1-invitation.md.                                *)
(*                                                                         *)
(* A host H admits a device by the lobby (/inkwell/lobby/1.0.0): a Redeem  *)
(* of a ticket's secret, or an Ask that a person of the project answers.   *)
(* The honest joiner j wants in. The other device x is Byzantine: it holds *)
(* a copy of the ticket's text (Redeem flow) or asks too (Ask flow), opens *)
(* streams at will and is never fair. Each device has up to |Slots| lobby  *)
(* streams at once.                                                        *)
(*                                                                         *)
(* Faults: j's circuit closes (relay, NAT, a superseded connection: any    *)
(* cause), the host restarts (tickets, records and waiting asks are in     *)
(* memory, the member list is durable), its signature fails once, the     *)
(* Welcome with one more op may not fit, a ticket expires.                 *)
(*                                                                         *)
(* Time is abstracted by order: the host's answer wait (T_ask) is shorter  *)
(* than the joiner's request deadline (IV-7), so the deadline never ends a *)
(* request the host still holds (DeadlineBeforeAnswer is FALSE); the       *)
(* host's own windows end at any moment (WindowEnd, TicketExpire).         *)
(*                                                                         *)
(* The host notices the end of an Ask's stream at once (StreamWithdraws):  *)
(* the code watches the stream; a person's accept that lands inside the    *)
(* detection latency is the lost-Welcome case, which IV-2 recovers.        *)
(*                                                                         *)
(* Rule operators (overridden by mutants/InvitationMutants.tla): Idem,     *)
(* MemberAskServed, RetryOnLoss, View, SizeFirst, TakeAtSign,              *)
(* WindowDeclines, StreamWithdraws, JWinMayEnd, JSpares, HostSpares,       *)
(* DeadlineBeforeAnswer, GiveUpOK, AskTimerOn.                             *)
(***************************************************************************)
EXTENDS Naturals, FiniteSets

CONSTANTS
  Flow,        \* "redeem" or "ask"
  Slots,       \* lobby streams per device at once
  MaxLoss,     \* closes of j's circuit
  MaxXReq,     \* requests of the Byzantine device x
  FitsInit,    \* whether the Welcome with one more op fits in 262 144 bytes
  MayFail,     \* the host's signature (Issue) may fail once
  MaxRestart,  \* host restarts
  MaxTries     \* the joiner's attempts (IV-5)

Dev == {"j", "x"}
Replies == {"none", "welcome", "invalid", "declined", "busy", "failed", "toolarge"}
Outcomes == {"pending", "joined", "badproject", "closed"} \cup (Replies \ {"none", "welcome"})

VARIABLES
  members,     \* devices with a standing Add signed by the host (durable)
  adds,        \* ghost: Adds signed per device
  ticket,      \* the one ticket: "out" (outstanding), "used", "gone" (expired, lost at a restart, or none)
  holder,      \* ghost: the device whose Redeem consumed the ticket
  record,      \* in-memory record of the consumed ticket (only the rejected remedy reads it, mutant MI14)
  visible,     \* the host's window "visible to join" (Ask flow)
  asks,        \* the host's request of each device: none, waiting, accepted, declined
  conn,        \* the connection between a device and the host
  dev,         \* a device's view of each stream: idle, wait
  reqf,        \* a request in flight on the stream
  repf,        \* a reply in flight on the stream
  hst,         \* the host's handler of the stream: none, check (Redeem read, to decide), ask (waiting for an answer)
  snap,        \* what the handler read at check (only the unlocked mutant MI4 decides on it)
  alive,       \* the stream is intact
  jout,        \* the joiner's outcome
  jtries,      \* the joiner's attempts
  jwin,        \* the joiner's stranger window (it lets the host, a stranger to it, connect)
  jheard,      \* ghost: the host received one of j's requests
  xreq,        \* requests x made
  fits,        \* the Welcome with one more op fits
  failed,      \* the one signature failure has happened (or none may)
  losses, restarts,
  acceptLate,      \* ghost: a person accepted an Ask whose window or stream had ended
  refusedChanged,  \* ghost: a refusal went with a signature or a consumed ticket
  lostWelcome,     \* ghost: a Welcome to j was lost after the host signed
  spared           \* ghost: a host window ended while j's exchange was in progress

vars == <<members, adds, ticket, holder, record, visible, asks, conn, dev, reqf, repf, hst, snap, alive,
          jout, jtries, jwin, jheard, xreq, fits, failed, losses, restarts,
          acceptLate, refusedChanged, lostWelcome, spared>>

--------------------------------------------------------------------------------
(* Rule operators: each is a rule of spec §8.2; the mutants override them.    *)

HostDeciding(d) == \E s \in Slots : hst[d][s] = "check" \/ (hst[d][s] = "ask" /\ asks[d] = "accepted")

\* IV-3: the decision reads the state under the admission lock, at the moment it signs.
View(d, s) == [member |-> d \in members, ticket |-> ticket = "out"]
\* IV-2: a request from a member is answered with the Welcome and changes nothing (the admission's idempotence key
\* is the authenticated device key, whose membership is durable).
Idem(d, s) == View(d, s).member
\* IV-2: a member's Ask is served whatever the host's visibility.
MemberAskServed(d) == d \in members
\* IV-5: the joiner retries a request lost in transport, within its attempts.
RetryOnLoss == jtries < MaxTries
\* IV-3: a device's newer request supersedes its older one not yet decided, which then never signs.
Supersedes == TRUE
\* IV-3: the host decides a request it read (a Redeem, or an accepted Ask) within D_dec (10 s), below the joiner's
\* margin (30 s, IV-7): the joiner gives up only once no decision about it is in progress.
DecisionBounded == ~HostDeciding("j")
\* IV-3: the size of the Welcome with one more op is checked before signing.
SizeFirst == TRUE
\* IV-3: the ticket is consumed in the step that signs, never before.
TakeAtSign == TRUE
\* IV-4: a window that ends declines the requests that wait.
WindowDeclines == TRUE
\* IV-4: an Ask whose stream ends is withdrawn.
StreamWithdraws == TRUE
\* IV-7: the joiner's stranger window lasts until its join ends.
JWinMayEnd == jout # "pending"
\* IV-6: a node never closes, at the end of its window, a stranger's connection that carries a lobby exchange.
JSpares == TRUE
HostSpares == TRUE
\* IV-7: the joiner's deadline (T_ask + 30 s from the send) never ends a request the host still holds.
DeadlineBeforeAnswer(s) == FALSE
\* IV-5: a joiner that can neither retry nor reconnect stops, with « connection closed ».
GiveUpOK == TRUE
\* IV-4: a waiting Ask is declined at T_ask.
AskTimerOn == TRUE

--------------------------------------------------------------------------------
Admits(d) == d \in members \/ ticket = "out" \/ visible
HostExchange(d) == \E s \in Slots : hst[d][s] # "none" \/ repf[d][s] # "none"
JWaits == \E s \in Slots : dev["j"][s] = "wait"
Free(d, s) == dev[d][s] = "idle" /\ hst[d][s] = "none" /\ repf[d][s] = "none" /\ ~reqf[d][s]

\* The streams in P (a set of <<device, slot>>) die; a waiting Ask on one is withdrawn (IV-4) from the asks a.
Kill(P, a) ==
  LET dead(d, s) == <<d, s>> \in P
      withdraw(d, s) == dead(d, s) /\ StreamWithdraws /\ hst[d][s] = "ask" /\ a[d] = "waiting"
  IN /\ alive' = [d \in Dev |-> [s \in Slots |-> alive[d][s] /\ ~dead(d, s)]]
     /\ reqf' = [d \in Dev |-> [s \in Slots |-> reqf[d][s] /\ ~dead(d, s)]]
     /\ repf' = [d \in Dev |-> [s \in Slots |-> IF dead(d, s) THEN "none" ELSE repf[d][s]]]
     /\ hst' = [d \in Dev |-> [s \in Slots |-> IF withdraw(d, s) THEN "none" ELSE hst[d][s]]]
     /\ asks' = [d \in Dev |-> IF \E s \in Slots : withdraw(d, s) THEN "none" ELSE a[d]]
     /\ lostWelcome' = (lostWelcome \/ \E s \in Slots : dead("j", s) /\ repf["j"][s] = "welcome")

AllOf(d) == {d} \X Slots

\* The host's handler of (d, s) ends with reply r, written if the stream lives.
Reply(d, s, r) ==
  /\ repf' = [repf EXCEPT ![d][s] = IF alive[d][s] THEN r ELSE "none"]
  /\ hst' = [hst EXCEPT ![d][s] = "none"]
  /\ lostWelcome' = (lostWelcome \/ (d = "j" /\ r = "welcome" /\ ~alive[d][s]))

Sign(d) == /\ members' = members \cup {d}
           /\ adds' = [adds EXCEPT ![d] = @ + 1]
Consume(d) == /\ ticket' = "used"
              /\ holder' = d
              /\ record' = TRUE

--------------------------------------------------------------------------------
Init ==
  /\ members = {}
  /\ adds = [d \in Dev |-> 0]
  /\ ticket = IF Flow = "redeem" THEN "out" ELSE "gone"
  /\ holder = "none"
  /\ record = FALSE
  /\ visible = (Flow = "ask")
  /\ asks = [d \in Dev |-> "none"]
  /\ conn = [d \in Dev |-> TRUE]
  /\ dev = [d \in Dev |-> [s \in Slots |-> "idle"]]
  /\ reqf = [d \in Dev |-> [s \in Slots |-> FALSE]]
  /\ repf = [d \in Dev |-> [s \in Slots |-> "none"]]
  /\ hst = [d \in Dev |-> [s \in Slots |-> "none"]]
  /\ snap = [d \in Dev |-> [s \in Slots |-> [member |-> FALSE, ticket |-> FALSE]]]
  /\ alive = [d \in Dev |-> [s \in Slots |-> FALSE]]
  /\ jout = "pending"
  /\ jtries = 0
  /\ jwin = TRUE
  /\ jheard = FALSE
  /\ xreq = 0
  /\ fits \in FitsInit
  /\ failed = ~MayFail
  /\ losses = 0
  /\ restarts = 0
  /\ acceptLate = FALSE
  /\ refusedChanged = FALSE
  /\ lostWelcome = FALSE
  /\ spared = FALSE

--------------------------------------------------------------------------------
(* The honest joiner j: one request at a time.                                *)

JSend(s) ==
  /\ jout = "pending" /\ conn["j"] /\ jtries < MaxTries
  /\ ~JWaits /\ Free("j", s)
  /\ dev' = [dev EXCEPT !["j"][s] = "wait"]
  /\ reqf' = [reqf EXCEPT !["j"][s] = TRUE]
  /\ alive' = [alive EXCEPT !["j"][s] = TRUE]
  /\ jtries' = jtries + 1
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, repf, hst, snap, jout, jwin, jheard,
                 xreq, fits, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* j reads a reply. A Welcome is verified (spec §8.2): the list must make j a member.
JRecv(s) ==
  /\ dev["j"][s] = "wait" /\ alive["j"][s] /\ repf["j"][s] # "none"
  /\ jout' = IF repf["j"][s] = "welcome" THEN (IF "j" \in members THEN "joined" ELSE "badproject")
             ELSE repf["j"][s]
  /\ dev' = [dev EXCEPT !["j"][s] = "idle"]
  /\ repf' = [repf EXCEPT !["j"][s] = "none"]
  /\ alive' = [alive EXCEPT !["j"][s] = FALSE]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, reqf, hst, snap, jtries, jwin, jheard,
                 xreq, fits, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* j sees its stream fail (reset, no answer, connection closed): it retries (IV-5) or stops.
JLost(s) ==
  /\ dev["j"][s] = "wait" /\ ~alive["j"][s]
  /\ dev' = [dev EXCEPT !["j"][s] = "idle"]
  /\ jout' = IF RetryOnLoss THEN jout ELSE "closed"
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, reqf, repf, hst, snap, alive, jtries,
                 jwin, jheard, xreq, fits, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* j's request deadline ends a live request (only when IV-7's timing order is broken: mutant MI11); j resets it.
JDeadline(s) ==
  /\ dev["j"][s] = "wait" /\ alive["j"][s] /\ DeadlineBeforeAnswer(s)
  /\ jout' = "closed"
  /\ dev' = [dev EXCEPT !["j"][s] = "idle"]
  /\ Kill({<<"j", s>>}, asks)
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, conn, snap, jtries, jwin, jheard, xreq, fits, failed,
                 losses, restarts, acceptLate, refusedChanged, spared>>

JReconnect ==
  /\ ~conn["j"] /\ jout = "pending" /\ jwin /\ Admits("j")
  /\ conn' = [conn EXCEPT !["j"] = TRUE]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, fits, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

JGiveUp ==
  /\ jout = "pending" /\ GiveUpOK /\ ~JWaits /\ DecisionBounded
  /\ \/ jtries = MaxTries
     \/ ~conn["j"] /\ ~(jwin /\ Admits("j"))
  /\ jout' = "closed"
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, dev, reqf, repf, hst, snap, alive, jtries,
                 jwin, jheard, xreq, fits, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* j's stranger window ends; j's node closes the host's connection unless j joined or (IV-6) an exchange is under way.
JWindowEnd ==
  /\ jwin /\ JWinMayEnd
  /\ jwin' = FALSE
  /\ IF jout # "joined" /\ conn["j"] /\ ~(JSpares /\ JWaits)
     THEN /\ conn' = [conn EXCEPT !["j"] = FALSE]
          /\ Kill(AllOf("j"), asks)
     ELSE UNCHANGED <<conn, alive, reqf, repf, hst, asks, lostWelcome>>
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, dev, snap, jout, jtries, jheard, xreq, fits, failed,
                 losses, restarts, acceptLate, refusedChanged, spared>>

--------------------------------------------------------------------------------
(* The Byzantine device x: any request of the flow, on any free stream.       *)

XConnect ==
  /\ ~conn["x"] /\ Admits("x")
  /\ conn' = [conn EXCEPT !["x"] = TRUE]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, fits, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

XSend(s) ==
  /\ conn["x"] /\ xreq < MaxXReq /\ Free("x", s)
  /\ dev' = [dev EXCEPT !["x"][s] = "wait"]
  /\ reqf' = [reqf EXCEPT !["x"][s] = TRUE]
  /\ alive' = [alive EXCEPT !["x"][s] = TRUE]
  /\ xreq' = xreq + 1
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, repf, hst, snap, jout, jtries, jwin,
                 jheard, fits, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

XDone(s) ==
  /\ dev["x"][s] = "wait" /\ (repf["x"][s] # "none" \/ ~alive["x"][s])
  /\ dev' = [dev EXCEPT !["x"][s] = "idle"]
  /\ repf' = [repf EXCEPT !["x"][s] = "none"]
  /\ alive' = [alive EXCEPT !["x"][s] = FALSE]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, reqf, hst, snap, jout, jtries, jwin,
                 jheard, xreq, fits, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

--------------------------------------------------------------------------------
(* The host.                                                                   *)

\* The host reads a request (spec §8.2, IV-1, IV-2). A Redeem is served whatever the visibility; Hello is not modelled.
\* A request waits for the admission lock while the same device's admission is being decided (IV-3): an Ask from d is
\* read only once d's earlier answered Ask has replied.
HostRecv(d, s) ==
  /\ reqf[d][s] /\ alive[d][s] /\ hst[d][s] = "none"
  /\ asks[d] \in {"none", "waiting"}
  /\ reqf' = [reqf EXCEPT ![d][s] = FALSE]
  /\ IF Flow = "redeem"
     THEN LET old(t) == t # s /\ Supersedes /\ hst[d][t] = "check"
          IN /\ hst' = [hst EXCEPT ![d] = [t \in Slots |-> IF t = s THEN "check" ELSE IF old(t) THEN "none" ELSE hst[d][t]]]
             /\ alive' = [alive EXCEPT ![d] = [t \in Slots |-> alive[d][t] /\ ~old(t)]]
             /\ snap' = [snap EXCEPT ![d][s] = [member |-> d \in members, ticket |-> ticket = "out"]]
             /\ jheard' = (jheard \/ d = "j")
             /\ UNCHANGED <<asks, repf, lostWelcome>>
     ELSE IF MemberAskServed(d)
     THEN /\ Reply(d, s, "welcome")
          /\ jheard' = (jheard \/ d = "j")
          /\ UNCHANGED <<asks, snap, alive>>
     ELSE IF ~visible
     THEN \* not visible: no answer at all, the stream is reset (a stranger learns nothing)
          /\ alive' = [alive EXCEPT ![d][s] = FALSE]
          /\ UNCHANGED <<asks, repf, hst, snap, jheard, lostWelcome>>
     ELSE IF asks[d] # "none"
     THEN /\ Reply(d, s, "busy")
          /\ jheard' = (jheard \/ d = "j")
          /\ UNCHANGED <<asks, snap, alive>>
     ELSE /\ asks' = [asks EXCEPT ![d] = "waiting"]
          /\ hst' = [hst EXCEPT ![d][s] = "ask"]
          /\ jheard' = (jheard \/ d = "j")
          /\ UNCHANGED <<repf, snap, alive, lostWelcome>>
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, conn, dev, jout, jtries, jwin, xreq, fits, failed,
                 losses, restarts, acceptLate, refusedChanged, spared>>

\* The host decides a Redeem and acts, under the admission lock (IV-3); it runs even if the stream died meanwhile.
HostCommit(d, s) ==
  /\ hst[d][s] = "check"
  /\ IF Idem(d, s)
     THEN /\ Reply(d, s, "welcome")
          /\ UNCHANGED <<members, adds, ticket, holder, record, failed, refusedChanged>>
     ELSE IF ~View(d, s).ticket
     THEN /\ Reply(d, s, "invalid")
          /\ UNCHANGED <<members, adds, ticket, holder, record, failed, refusedChanged>>
     ELSE IF ~fits
     THEN /\ Reply(d, s, "toolarge")
          /\ IF SizeFirst
             THEN UNCHANGED <<members, adds, ticket, holder, record, refusedChanged>>
             ELSE /\ Sign(d) /\ Consume(d) /\ refusedChanged' = TRUE
          /\ UNCHANGED failed
     ELSE \/ /\ ~failed
             /\ failed' = TRUE
             /\ Reply(d, s, "failed")
             /\ IF TakeAtSign
                THEN UNCHANGED <<ticket, holder, record, refusedChanged>>
                ELSE /\ Consume(d) /\ refusedChanged' = TRUE
             /\ UNCHANGED <<members, adds>>
          \/ /\ Sign(d) /\ Consume(d)
             /\ Reply(d, s, "welcome")
             /\ UNCHANGED <<failed, refusedChanged>>
  /\ UNCHANGED <<visible, asks, conn, dev, reqf, snap, alive, jout, jtries, jwin, jheard, xreq, fits, losses, restarts,
                 acceptLate, spared>>

\* A person of the project answers a waiting request: accepts j only (fingerprints compared aloud), declines anyone.
HostAnswer(d) ==
  /\ Flow = "ask" /\ asks[d] = "waiting"
  /\ \/ /\ d = "j"
        /\ asks' = [asks EXCEPT ![d] = "accepted"]
        /\ acceptLate' = (acceptLate \/ ~visible \/ \E s \in Slots : hst[d][s] = "ask" /\ ~alive[d][s])
     \/ /\ asks' = [asks EXCEPT ![d] = "declined"]
        /\ UNCHANGED acceptLate
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, conn, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, fits, failed, losses, restarts, refusedChanged, lostWelcome, spared>>

\* T_ask (IV-4): a request nobody answered is declined.
AskTimer(d) ==
  /\ AskTimerOn /\ asks[d] = "waiting"
  /\ asks' = [asks EXCEPT ![d] = "declined"]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, conn, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, fits, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* The handler of an answered Ask replies, under the admission lock (IV-3).
HostAskDone(d, s) ==
  /\ hst[d][s] = "ask" /\ asks[d] \in {"accepted", "declined"}
  /\ asks' = [asks EXCEPT ![d] = "none"]
  /\ IF asks[d] = "declined"
     THEN /\ Reply(d, s, "declined")
          /\ UNCHANGED <<members, adds, failed, refusedChanged>>
     ELSE IF d \in members
     THEN /\ Reply(d, s, "welcome")
          /\ UNCHANGED <<members, adds, failed, refusedChanged>>
     ELSE IF ~fits
     THEN /\ Reply(d, s, "toolarge")
          /\ IF SizeFirst THEN UNCHANGED <<members, adds, refusedChanged>>
             ELSE /\ Sign(d) /\ refusedChanged' = TRUE
          /\ UNCHANGED failed
     ELSE \/ /\ ~failed
             /\ failed' = TRUE
             /\ Reply(d, s, "failed")
             /\ UNCHANGED <<members, adds, refusedChanged>>
          \/ /\ Sign(d)
             /\ Reply(d, s, "welcome")
             /\ UNCHANGED <<failed, refusedChanged>>
  /\ UNCHANGED <<ticket, holder, record, visible, conn, dev, reqf, snap, alive, jout, jtries, jwin, jheard, xreq, fits,
                 losses, restarts, acceptLate, spared>>

\* The host's window "visible to join" ends (time passes); the waiting requests are declined (IV-4).
WindowEnd ==
  /\ visible
  /\ visible' = FALSE
  /\ asks' = IF WindowDeclines THEN [d \in Dev |-> IF asks[d] = "waiting" THEN "declined" ELSE asks[d]] ELSE asks
  /\ spared' = (spared \/ ("j" \notin members /\ HostExchange("j")))
  /\ UNCHANGED <<members, adds, ticket, holder, record, conn, dev, reqf, repf, hst, snap, alive, jout, jtries, jwin,
                 jheard, xreq, fits, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome>>

\* The host closes the connection of a device it no longer admits, sparing (IV-6) one that carries an exchange.
PostSweep(d) ==
  /\ conn[d] /\ ~Admits(d) /\ ~(HostSpares /\ HostExchange(d))
  /\ conn' = [conn EXCEPT ![d] = FALSE]
  /\ Kill(AllOf(d), asks)
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, dev, snap, jout, jtries, jwin, jheard, xreq, fits,
                 failed, losses, restarts, acceptLate, refusedChanged, spared>>

TicketExpire ==
  /\ ticket = "out"
  /\ ticket' = "gone"
  /\ spared' = (spared \/ ("j" \notin members /\ HostExchange("j")))
  /\ UNCHANGED <<members, adds, holder, record, visible, asks, conn, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, fits, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome>>

\* The in-memory record of a consumed ticket lives as long as the ticket would have (15 min).
RecordExpire ==
  /\ record /\ ticket # "out"
  /\ record' = FALSE
  /\ UNCHANGED <<members, adds, ticket, holder, visible, asks, conn, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, fits, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* The host restarts: its tickets, records, window and handlers are lost, its member list is durable.
HostRestart ==
  /\ restarts < MaxRestart
  /\ restarts' = restarts + 1
  /\ ticket' = IF ticket = "out" THEN "gone" ELSE ticket
  /\ record' = FALSE
  /\ visible' = FALSE
  /\ asks' = [d \in Dev |-> "none"]
  /\ conn' = [d \in Dev |-> FALSE]
  /\ alive' = [d \in Dev |-> [s \in Slots |-> FALSE]]
  /\ reqf' = [d \in Dev |-> [s \in Slots |-> FALSE]]
  /\ repf' = [d \in Dev |-> [s \in Slots |-> "none"]]
  /\ hst' = [d \in Dev |-> [s \in Slots |-> "none"]]
  /\ lostWelcome' = (lostWelcome \/ \E s \in Slots : repf["j"][s] = "welcome")
  /\ UNCHANGED <<members, adds, holder, dev, snap, jout, jtries, jwin, jheard, xreq, fits, failed, losses,
                 acceptLate, refusedChanged, spared>>

\* j's circuit closes, for any reason: every stream on it dies.
CircuitClose ==
  /\ conn["j"] /\ losses < MaxLoss
  /\ losses' = losses + 1
  /\ conn' = [conn EXCEPT !["j"] = FALSE]
  /\ Kill(AllOf("j"), asks)
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, dev, snap, jout, jtries, jwin, jheard, xreq, fits,
                 failed, restarts, acceptLate, refusedChanged, spared>>

--------------------------------------------------------------------------------
JNext == (\E s \in Slots : JSend(s) \/ JRecv(s) \/ JLost(s) \/ JDeadline(s)) \/ JReconnect \/ JGiveUp \/ JWindowEnd
XNext == XConnect \/ \E s \in Slots : XSend(s) \/ XDone(s)
HNext == \/ \E d \in Dev, s \in Slots : HostRecv(d, s) \/ HostCommit(d, s) \/ HostAskDone(d, s)
         \/ \E d \in Dev : HostAnswer(d) \/ AskTimer(d) \/ PostSweep(d)
         \/ WindowEnd \/ TicketExpire \/ RecordExpire
FNext == HostRestart \/ CircuitClose

Next == JNext \/ XNext \/ HNext \/ FNext

\* Fairness: the joiner and the host's handlers progress, time passes (windows, timers); a person's answer, the
\* Byzantine device, the faults and the ticket's expiry have none.
Fairness ==
  /\ \A s \in Slots : WF_vars(JSend(s)) /\ WF_vars(JRecv(s)) /\ WF_vars(JLost(s)) /\ WF_vars(JDeadline(s))
  /\ WF_vars(JReconnect) /\ WF_vars(JGiveUp) /\ WF_vars(JWindowEnd)
  /\ \A d \in Dev, s \in Slots : WF_vars(HostRecv(d, s)) /\ WF_vars(HostCommit(d, s)) /\ WF_vars(HostAskDone(d, s))
  /\ \A d \in Dev : WF_vars(AskTimer(d)) /\ WF_vars(PostSweep(d))
  /\ WF_vars(WindowEnd)

Spec == Init /\ [][Next]_vars /\ Fairness

--------------------------------------------------------------------------------
(* Properties.                                                                 *)

TypeOK ==
  /\ members \subseteq Dev
  /\ adds \in [Dev -> 0..3]
  /\ ticket \in {"out", "used", "gone"}
  /\ holder \in Dev \cup {"none"}
  /\ asks \in [Dev -> {"none", "waiting", "accepted", "declined"}]
  /\ dev \in [Dev -> [Slots -> {"idle", "wait"}]]
  /\ repf \in [Dev -> [Slots -> Replies]]
  /\ hst \in [Dev -> [Slots -> {"none", "check", "ask"}]]
  /\ jout \in Outcomes
  /\ jtries \in 0..MaxTries

\* S1 (IV-3): one Add at most per device, whatever the concurrent requests of the same key.
AddOnce == \A d \in Dev : adds[d] <= 1
\* S2 (IV-1, IV-3): a ticket admits one device at most, and replaying its secret from another key admits nobody.
OneTicketOneDevice == Flow = "redeem" => Cardinality(members) <= 1
\* S3 (IV-1): every member was admitted by the ticket it consumed, or by a person's accept (only j's).
AddJustified == \A d \in members : IF Flow = "redeem" THEN holder = d ELSE d = "j"
\* S4 (IV-3): a refusal changes no state: nothing signed, no ticket consumed.
RefusalChangesNothing == ~refusedChanged
\* S5 (IV-4): a person's accept never applies to an Ask whose window or stream had ended.
NoLateAccept == ~acceptLate
\* S6 (IV-6, IV-7): with no fault, a request the host received ends with its reply, never « connection closed »:
\* neither window's end nor the joiner's deadline cuts it.
HeardNotClosed == (losses = 0 /\ restarts = 0 /\ jheard /\ jout # "pending") => jout # "closed"

\* S7 (IV-3, IV-5): the joiner never ends without the project once the host signed it in (no ghost member).
NoGhost == jout \notin {"pending", "joined"} => "j" \notin members

\* L1 (IV-2, IV-5): once the host signed j's admission, j ends with the project, whatever was lost.
CommittedJoins == ("j" \in members) ~> (jout = "joined")
\* L2 (IV-5): every join ends.
JoinEnds == <>(jout # "pending")
\* L3 (IV-4): every Ask ends: answered, declined at T_ask or at the window's end, or withdrawn.
AskEnds == \A d \in Dev : (asks[d] = "waiting") ~> (asks[d] # "waiting")
================================================================================

```


---

## File: docs/protocol/tla/mutants/InvitationMutants.tla

```tla
-------------------------- MODULE InvitationMutants --------------------------
(* Block IV1, README "Invitation": definition overrides of Invitation's rule operators (MI1-MI18), and the        *)
(* witnesses (invariants the sound model must violate: the states the properties speak of are reached).          *)
EXTENDS Invitation

On == TRUE
Off == FALSE

\* MI1 (IV-2 off, today's code: Host.redeem takes the ticket first): a member's Redeem is checked against the ticket,
\* so the retry after a lost Welcome finds it consumed and gets Invalid (the NS8 witness, 10/10).
IdemTicketOnly(d, s) == FALSE
\* MI2 (IV-2 off for Ask, today's code: Serve answers Ask only while visible): a member's Ask after the window gets
\* no answer.
MemberAskVisibleOnly(d) == d \in members /\ visible
\* MI3 (IV-5 off, today's app: enter drops the host on the first error): RetryOnLoss <- Off.
\* MI4 (IV-3's lock off): the decision acts on what the handler read before another decision signed.
ViewSnapshot(d, s) == snap[d][s]
\* MI5 (IV-3 off, review finding 1, today's admit): SizeFirst <- Off, signed and consumed before the size check.
\* MI6 (IV-3 off, today's redeem: take, then Issue): TakeAtSign <- Off, the ticket consumed when the signature fails.
\* MI7 (IV-4 off, review finding 2, today's natural end of the window): WindowDeclines <- Off.
\* MI8 (IV-4 off, review finding 2: the handler's context is the node's, not the stream's): StreamWithdraws <- Off.
\* MI9 (defect 2, today's app: the joiner's window is a fixed 2 min and its sweep closes the exchange):
\* JWinMayEnd <- On, JSpares <- Off.
\* MI10 (IV-7 off, IV-6 kept: a fixed window that spares the exchange): JWinMayEnd <- On.
\* MI11 (IV-6 off on the host: its sweep closes a stranger whose Ask was declined before the reply is written):
\* HostSpares <- Off.
\* MI12 (IV-7's timing off: the joiner's 150 s run from before its connection, the host's 120 s from the read):
DeadlineWhileHeld(s) == hst["j"][s] = "ask"
\* MI13 (IV-5: a joiner that can neither retry nor reconnect never stops): GiveUpOK <- Off.
\* MI14 (IV-4 off: no T_ask and the window keeps its requests): AskTimerOn <- Off, WindowDeclines <- Off.
\* MI15 (the rejected remedy: the replay keyed by an in-memory record of the consumed ticket, not by membership; lost
\* at a restart and when the ticket would have expired):
IdemRecord(d, s) == View(d, s).member /\ holder = d /\ record
\* MI16 (IV-3's supersede off: the older undecided handler of a dead stream signs after the retry was refused):
\* Supersedes <- Off.
\* MI17 (IV-3's decision bound off: the joiner gives up while the host still decides an accepted Ask):
\* DecisionBounded <- On.
\* MI18 (IV-1 off: the secret is accepted again once used or expired):
ViewAnyTicket(d, s) == [member |-> d \in members, ticket |-> TRUE]

\* Witnesses.
NoLostWelcome == ~lostWelcome
NoRecovered == ~(lostWelcome /\ jout = "joined")
NoConcurrent == ~\E s, t \in Slots : hst["j"][s] = "check" /\ hst["x"][t] = "check"
NoReplayRefused == ~(\E s \in Slots : repf["x"][s] = "invalid" /\ "j" \in members)
NoDeclined == jout # "declined"
NoSpared == ~spared
NoTooLarge == jout # "toolarge"
NoFailedKept == ~(jout = "failed" /\ ticket = "out")
=============================================================================

```


---

## File: docs/protocol/tla/InvitationRedeem.cfg

```text
\* Block IV1, README "Invitation": the Redeem flow. j and the Byzantine x hold the same ticket's text; j's circuit
\* closes once, the host restarts once, its signature may fail once, the Welcome may not fit, the ticket may expire.
\* S1-S7; liveness L1-L3.
SPECIFICATION Spec
CONSTANTS
  Flow = "redeem"
  Slots = {1, 2}
  MaxLoss = 1
  MaxXReq = 1
  FitsInit = {TRUE, FALSE}
  MayFail = TRUE
  MaxRestart = 1
  MaxTries = 3
INVARIANTS
  TypeOK
  AddOnce
  OneTicketOneDevice
  AddJustified
  RefusalChangesNothing
  NoLateAccept
  HeardNotClosed
  NoGhost
PROPERTIES
  CommittedJoins
  JoinEnds
  AskEnds
CHECK_DEADLOCK FALSE

```


---

## docs/protocol/tla/README.md, Invitation section

```markdown
## Invitation (block IV1, spec §8.2: an admission by the lobby survives a lost Welcome, a refusal changes nothing, a received request ends with its reply; rules IV-1 to IV-9)

Model: [Invitation.tla](Invitation.tla); plan [2026-11-28-iv1-invitation.md](../../plans/2026-11-28-iv1-invitation.md);
[ADR 0046](../../adr/0046-idempotent-lobby-admission.md).

One host admits devices by the lobby, in one of two flows (constant `Flow`): a Redeem of one ticket's secret, or an
Ask that a person of the project answers while the host is visible.

- **The joiner `j`, honest.** One request at a time (`JSend`), on any of its `Slots` streams whose host handler has
  ended. It reads a reply and verifies a Welcome (`JRecv`: the list must make it a member). On a transport failure it
  retries within `MaxTries` (`JLost`, `JReconnect`; IV-5). It gives up only when it can neither retry nor reconnect,
  and only once no decision about it is in progress (`JGiveUp`; IV-3's `D_dec`, below the joiner's 30 s margin). Its
  stranger window lasts until its join ends (`JWindowEnd`; IV-7).
- **The device `x`, Byzantine.** It holds a copy of the ticket's text (Redeem) or asks too (Ask). It sends up to
  `MaxXReq` requests on any free stream, at once if it likes, and is never fair.
- **The host.** It reads a request (`HostRecv`). A Redeem is decided (`HostCommit`) under the admission lock, in IV-3's
  order: member (IV-2), outstanding ticket (IV-1), the Welcome's size, the signature (it may fail once, `MayFail`),
  and the ticket consumed in the same step. A newer request of a device supersedes its older undecided one. An Ask
  from a stranger waits (`HostRecv` while visible), ends by a person's answer (`HostAnswer`, which accepts `j` only:
  the fingerprints were compared aloud), by `T_ask` (`AskTimer`), by the window's end (`WindowEnd`), or by its
  stream's end (`Kill`; IV-4). The answered handler replies (`HostAskDone`). The host closes a device it no longer
  admits, but spares one whose exchange is under way (`PostSweep`; IV-6).
- **Faults, never fair.** `j`'s circuit closes `MaxLoss` times, for any cause (`CircuitClose`). The host restarts
  `MaxRestart` times (`HostRestart`): tickets, records, window and handlers are lost, members are durable. The ticket
  expires (`TicketExpire`). The Welcome with one more op may not fit (`FitsInit`).

Time is abstracted by order. The joiner's request deadline (T_ask + 30 s from the send) never ends a request the host
still holds, so `DeadlineBeforeAnswer` is `FALSE`. The host's decision ends within `D_dec` (10 s), so `JGiveUp` waits
for it (`DecisionBounded`). The host notices the end of an Ask's stream at once (`StreamWithdraws`). The code watches
the stream; a person's accept that lands inside the detection latency is a lost-Welcome case, which IV-2 recovers.

Fairness: weak fairness on every action of `j` and on the host's handlers, timers and windows (time passes). A
person's answer, `x`, the faults and the ticket's expiry have none.

Rule operators (overridden by the mutants): `View(d, s)` (the decision reads the state under the lock), `Idem(d, s)`,
`MemberAskServed(d)`, `RetryOnLoss`, `Supersedes`, `DecisionBounded`, `SizeFirst`, `TakeAtSign`, `WindowDeclines`,
`StreamWithdraws`, `JWinMayEnd`, `JSpares`, `HostSpares`, `DeadlineBeforeAnswer(s)`, `GiveUpOK`, `AskTimerOn`.

| Property | Meaning |
|---|---|
| `AddOnce` (S1, IV-3) | one Add at most per device, whatever its concurrent requests |
| `OneTicketOneDevice` (S2, IV-1, IV-3) | a ticket admits one device at most; its secret replayed from another key admits nobody |
| `AddJustified` (S3, IV-1) | every member was admitted by the ticket it consumed, or by a person's accept |
| `RefusalChangesNothing` (S4, IV-3) | a refusal goes with no signature and no consumed ticket |
| `NoLateAccept` (S5, IV-4) | a person's accept never applies to an Ask whose window or stream had ended |
| `HeardNotClosed` (S6, IV-6, IV-7) | with no fault, a request the host received ends with its reply, never « connection closed » (defect 2) |
| `NoGhost` (S7, IV-3, IV-5) | the joiner never ends without the project once the host signed it in |
| `CommittedJoins` (L1, IV-2, IV-5) | once the host signed `j`'s admission, `j` ends with the project, whatever was lost (defect 1, NS8) |
| `JoinEnds` (L2, IV-5) | every join ends |
| `AskEnds` (L3, IV-4) | every Ask ends |

`TypeOK` is checked in every sound run.

| Configuration | Run | What it covers | Result (TLC 1.8.0, 2 workers, 2026-11-28, `heavy.sh`) |
|---|---|---|---|
| `InvitationRedeem.cfg` | `IV1Redeem` | Redeem; `j` and `x` hold the ticket; 2 streams each; one circuit loss, one restart, one signature failure, the Welcome may not fit, the ticket may expire; `MaxTries` 3; S1-S7, L1-L3 | **exhaustive, no error**: 66,450 states, 23,802 distinct, depth 21, liveness included, 4 s |
| `InvitationAsk.cfg` | `IV1Ask` | Ask; `x` asks too; the same faults, the window ends at any moment | **exhaustive, no error**: 40,394 states, 11,096 distinct, depth 22, liveness included, 2 s |
| `InvitationRedeemWide.cfg` | `IV1RedeemWide` | Redeem with two circuit losses, two requests of `x`, `MaxTries` 4 | **exhaustive, no error**: 1,333,139 states, 359,533 distinct, depth 28, liveness included, 66 s |
| `InvitationAskWide.cfg` | `IV1AskWide` | Ask with the same | **exhaustive, no error**: 418,186 states, 91,745 distinct, depth 28, liveness included, 23 s |

| Mutant (mutants/InvitationMutants.tla) | Override | Caught by (trace length) |
|---|---|---|
| `IV1TicketOnly` (MI1, IV-2 off, today's code: `Host.redeem` takes the ticket first, so the retry finds it consumed; the NS8 witness) | `Idem <- IdemTicketOnly` | `CommittedJoins` (Redeem, 18) |
| `IV1AskVisibleOnly` (MI2, IV-2 off for Ask, today's `Serve`: Ask answered only while visible) | `MemberAskServed <- MemberAskVisibleOnly` | `CommittedJoins` (Ask, 22) |
| `IV1NoRetry` (MI3, IV-5 off, today's app: `enter` drops the host at the first error) | `RetryOnLoss <- Off` | `CommittedJoins` (Redeem, 12) |
| `IV1NoLock` (MI4, IV-3's lock off: the decision acts on what its handler read earlier) | `View <- ViewSnapshot` | `OneTicketOneDevice` (Redeem, 7: `j` and `x` both admitted by one ticket) |
| `IV1NoLockSame` (MI4 with MI16) | `View <- ViewSnapshot`, `Supersedes <- Off` | `AddOnce` (Redeem, 10: two handlers of `j` both sign) |
| `IV1SignBeforeSize` (MI5, review finding 1, today's `admit`) | `SizeFirst <- Off` | `RefusalChangesNothing` (Redeem, 4) |
| `IV1TakeFirst` (MI6, today's `redeem`: `take`, then `Issue`) | `TakeAtSign <- Off` | `RefusalChangesNothing` (Redeem, 4: Failed with the ticket consumed) |
| `IV1WindowKeepsAsk` (MI7, review finding 2, today's natural end of the window) | `WindowDeclines <- Off` | `NoLateAccept` (Ask, 5) |
| `IV1StreamKeepsAsk` (MI8, review finding 2: the handler's context is the node's, not the stream's) | `StreamWithdraws <- Off` | `NoLateAccept` (Ask, 5) |
| `IV1FixedJoinWindow` (MI9, defect 2, today's app: a fixed 2 min window whose sweep closes the exchange) | `JWinMayEnd <- On`, `JSpares <- Off` | `HeardNotClosed` (Ask, 6) |
| `IV1FixedWindowSpared` (MI10, IV-7 off, IV-6 kept) | `JWinMayEnd <- On` | `CommittedJoins` (Ask, 16: after a lost Welcome the window has ended and `j` cannot reconnect) |
| `IV1HostSweepsAll` (MI11, IV-6 off on the host) | `HostSpares <- Off` | `HeardNotClosed` (Ask, 7: the declined Ask is cut before its reply) |
| `IV1ShortDeadline` (MI12, IV-7's timing off: the joiner's 150 s run from before its connection) | `DeadlineBeforeAnswer <- DeadlineWhileHeld` | `HeardNotClosed` (Ask, 4) |
| `IV1NoGiveUp` (MI13) | `GiveUpOK <- Off` | `JoinEnds` (Ask, 9) |
| `IV1NoAskEnd` (MI14, no `T_ask` and the window keeps its requests) | `AskTimerOn <- Off`, `WindowDeclines <- Off` | `AskEnds` (Ask, 10) |
| `IV1InvitationKeyed` (MI15, the rejected remedy: replay keyed by an in-memory record of the consumed ticket) | `Idem <- IdemRecord` | `CommittedJoins` (Redeem, 18: the record is lost at a restart) |
| `IV1NoSupersede` (MI16) | `Supersedes <- Off` | `NoGhost` (Redeem, 11: the retry is refused Failed, then the older handler of the dead stream signs) |
| `IV1SlowDecision` (MI17, `D_dec` off) | `DecisionBounded <- On` | `NoGhost` (Ask, 9: `j` gives up while the accepted Ask is still being decided) |
| `IV1AnySecret` (MI18, IV-1 off: a used secret admits again) | `View <- ViewAnyTicket` | `AddJustified` (Redeem, 7) |
| `IV1WitnessLostWelcome` (witness) | — | `NoLostWelcome`: a Welcome to `j` is lost after the host signed (L1 is not vacuous) |
| `IV1WitnessRecovered` (witness) | — | `NoRecovered`: `j` joins after a lost Welcome (Redeem) |
| `IV1WitnessRecoveredAsk` (witness) | — | `NoRecovered`: the same for Ask |
| `IV1WitnessConcurrent` (witness) | — | `NoConcurrent`: `j`'s and `x`'s Redeems are read at once (the lock decides) |
| `IV1WitnessReplayRefused` (witness) | — | `NoReplayRefused`: `x` replays the consumed secret and is refused Invalid |
| `IV1WitnessDeclined` (witness) | — | `NoDeclined`: nobody accepts and `j` reads Declined (S6 is not vacuous) |
| `IV1WitnessSpared` (witness) | — | `NoSpared`: the host's window ends while `j`'s exchange is under way |
| `IV1WitnessTooLarge` (witness) | — | `NoTooLarge`: the Welcome would not fit and `j` reads TooLarge |
| `IV1WitnessFailedKept` (witness) | — | `NoFailedKept`: the signature fails, `j` reads Failed and the ticket stays outstanding |

The model found two defects of the first draft of the rules, both now rules of IV-3. First, an older Redeem handler
whose stream died could sign after the joiner's retry had been refused Failed. That left a member that believes it
was refused, so a newer request now supersedes an older undecided one (MI16). Second, the joiner could give up while
the host was still deciding an accepted Ask, so the decision is now bounded by `D_dec` (MI17).

Thirty-two runs (`INKWELL_TLA_ONLY='^IV1'`): 4 sound, 19 mutants, 9 witnesses.

Not covered: Hello (no state), the person-ticket's check (the joiner's verification, `protocol/invite` tests), the
rate rule IV-8 (a time bound, Go tests), more than one ticket, the Byzantine host (the joiner's verification of the
chain, §8.2, and `protocol/trust`).
```


---

## File: protocol/cmd/vectors/invite.go

```go
// SPDX-License-Identifier: MPL-2.0

package main

// The lobby's decisions (spec §8.2.1-§8.2.4, block IV1, rules IV-1 to IV-8; model docs/protocol/tla/Invitation.tla).
// Written from the text of the spec, not from any implementation. Status proposed, scope transport (the lobby is
// served by the libp2p layer, never by the webview). Step 2 of IV1 writes the reference decisions and sets
// `enforce` to step-3; the cases themselves do not change.

// ldIn is the host's view of one lobby request at the moment it decides (decoder lobby_decide): the request's kind
// (hello, ask, redeem; answer: a waiting Ask that ends), whether the requester is a member (role > 0, §4.9), whether
// the host is visible, the ticket the secret names (outstanding, or none: unknown, used, cancelled, expired or of
// another project, §8.2), whether the Welcome with one more op fits (262 144 bytes), the peer's waiting requests
// (none, same_peer, full), how a waiting Ask ended, whether the signature succeeds, the time since the request was
// read (or accepted), and the time since this peer's last Welcome (-1: none).
type ldIn struct {
	kind, ticket, waiting, end string
	member, visible, fits      bool
	signOK                     bool
	elapsedMs, sinceWelcomeMs  int
}

// ld is a stranger's Redeem of an outstanding ticket, on a host not visible, that fits and signs: the case every
// other varies.
func ld() ldIn {
	return ldIn{kind: "redeem", ticket: "outstanding", waiting: "none", end: "none", fits: true, signOK: true, sinceWelcomeMs: -1}
}

// ldCase is one decision: the reply (hello, welcome, refused, wait: registered for a person's answer, none: no answer,
// the stream is reset), the reason of a refusal (§20.7), and its effects: an Add signed, the ticket consumed.
func ldCase(id, desc string, in ldIn, reply string, reason int, sign, consume bool) vector {
	return vector{
		ID: id, Status: "proposed", Desc: desc, Decoder: "lobby_decide", Verdict: "accept", Scope: "transport",
		Context: map[string]any{
			"kind": in.kind, "member": in.member, "visible": in.visible, "ticket": in.ticket, "fits": in.fits,
			"waiting": in.waiting, "end": in.end, "sign_ok": in.signOK, "elapsed_ms": in.elapsedMs,
			"since_welcome_ms": in.sinceWelcomeMs,
		},
		Expect: map[string]any{"reply": reply, "reason": reason, "sign": sign, "consume": consume},
	}
}

// lrCase is the joiner's next step after one attempt (decoder lobby_retry, rule IV-5): the request (redeem, ask), the
// attempt's result (welcome: verified; refused, with its reason; transport: reset, no answer or connection closed;
// invalid_reply: malformed or not verified), the attempts made and the time since the first send. Expect: done,
// retry after after_ms (the next attempt must start within the start budget: 30 s for Redeem, 150 s for Ask, from the
// first send), or stop with the outcome shown (closed, refused, invalid_reply). Each attempt sent then waits for its
// own deadline of the same value from its send; that wait is not a case here.
func lrCase(id, desc, request, result string, reason, attempts, elapsedMs int, action string, afterMs int, outcome string) vector {
	return vector{
		ID: id, Status: "proposed", Desc: desc, Decoder: "lobby_retry", Verdict: "accept", Scope: "transport",
		Context: map[string]any{"request": request, "result": result, "reason": reason, "attempts": attempts, "elapsed_ms": elapsedMs},
		Expect:  map[string]any{"action": action, "after_ms": afterMs, "outcome": outcome},
	}
}

func inviteVectors() []vector {
	with := func(f func(*ldIn)) ldIn { in := ld(); f(&in); return in }
	answer := func(end string, f func(*ldIn)) ldIn {
		return with(func(in *ldIn) { in.kind, in.ticket, in.visible, in.end = "answer", "none", true, end; f(in) })
	}
	return []vector{
		// IV-1: a Redeem admits only with an outstanding ticket, whatever the visibility; the ticket is consumed with the
		// signature.
		ldCase("lobby-redeem-stranger-outstanding", "IV-1 : un inconnu présente le secret d'un ticket en cours : l'ajout est signé, le ticket consommé, Welcome.",
			ld(), "welcome", 0, true, true),
		ldCase("lobby-redeem-stranger-no-ticket", "IV-1 : un inconnu présente un secret faux, utilisé, expiré ou d'un autre projet : Invalid, rien ne change.",
			with(func(in *ldIn) { in.ticket = "none" }), "refused", 1, false, false),
		ldCase("lobby-redeem-visible", "IV-1 : la visibilité ne change rien à un Redeem.",
			with(func(in *ldIn) { in.visible = true }), "welcome", 0, true, true),
		// IV-2: a member's request is answered by the Welcome and changes nothing (the NS8 retry).
		ldCase("lobby-redeem-member-ticket-used", "IV-2 : l'appareil admis par ce ticket redemande après la perte du Welcome : Welcome de la liste actuelle, rien de signé, aucun ticket touché (NS8).",
			with(func(in *ldIn) { in.member, in.ticket = true, "none" }), "welcome", 0, false, false),
		ldCase("lobby-redeem-member-ticket-outstanding", "IV-2 : un membre présente un ticket en cours : Welcome, le ticket reste en cours pour la personne invitée.",
			with(func(in *ldIn) { in.member = true }), "welcome", 0, false, false),
		ldCase("lobby-ask-member-not-visible", "IV-2 : un membre redemande par Ask après la fin de la fenêtre : Welcome, rien de signé.",
			with(func(in *ldIn) { in.kind, in.member, in.ticket = "ask", true, "none" }), "welcome", 0, false, false),
		// IV-3: in order, a refusal changes nothing; the decision is bounded in time.
		ldCase("lobby-redeem-too-large", "IV-3 : le Welcome avec un op de plus ne tiendrait pas : TooLarge, rien de signé, le ticket reste en cours.",
			with(func(in *ldIn) { in.fits = false }), "refused", 5, false, false),
		ldCase("lobby-redeem-sign-fails", "IV-3 : la signature (ou son écriture) échoue : Failed, le ticket reste en cours.",
			with(func(in *ldIn) { in.signOK = false }), "refused", 4, false, false),
		ldCase("lobby-redeem-slow-decision", "IV-3 : 10 s après la lecture, la décision n'a pas signé : elle ne signe plus, Failed, le ticket reste en cours.",
			with(func(in *ldIn) { in.elapsedMs = 10000 }), "refused", 4, false, false),
		ldCase("lobby-redeem-just-in-time", "IV-3 : 9,999 s après la lecture, la décision signe encore.",
			with(func(in *ldIn) { in.elapsedMs = 9999 }), "welcome", 0, true, true),
		ldCase("lobby-redeem-no-ticket-too-large", "IV-3 : l'ordre : le ticket est vérifié avant la taille : Invalid.",
			with(func(in *ldIn) { in.ticket, in.fits = "none", false }), "refused", 1, false, false),
		// IV-8: at most one Welcome per peer every 2 s.
		ldCase("lobby-redeem-member-welcome-too-soon", "IV-8 : un Welcome à ce pair il y a 1,999 s : pas de réponse, le flux est réinitialisé.",
			with(func(in *ldIn) { in.member, in.ticket, in.sinceWelcomeMs = true, "none", 1999 }), "none", 0, false, false),
		ldCase("lobby-redeem-member-welcome-after-2s", "IV-8 : un Welcome à ce pair il y a 2 s : Welcome.",
			with(func(in *ldIn) { in.member, in.ticket, in.sinceWelcomeMs = true, "none", 2000 }), "welcome", 0, false, false),
		// Hello and Ask of a stranger: served only while visible (unchanged).
		ldCase("lobby-hello-visible", "Hello pendant que l'hôte est visible : Hello.",
			with(func(in *ldIn) { in.kind, in.ticket, in.visible = "hello", "none", true }), "hello", 0, false, false),
		ldCase("lobby-hello-not-visible", "Hello quand l'hôte n'est pas visible : aucune réponse (un inconnu n'apprend rien).",
			with(func(in *ldIn) { in.kind, in.ticket = "hello", "none" }), "none", 0, false, false),
		ldCase("lobby-hello-member-not-visible", "IV-2 ne touche pas Hello : un membre qui dit Hello hors fenêtre n'a pas de réponse.",
			with(func(in *ldIn) { in.kind, in.ticket, in.member = "hello", "none", true }), "none", 0, false, false),
		ldCase("lobby-ask-stranger-visible", "Ask d'un inconnu pendant la fenêtre : la demande attend une personne.",
			with(func(in *ldIn) { in.kind, in.ticket, in.visible = "ask", "none", true }), "wait", 0, false, false),
		ldCase("lobby-ask-stranger-not-visible", "Ask d'un inconnu hors fenêtre : aucune réponse.",
			with(func(in *ldIn) { in.kind, in.ticket = "ask", "none" }), "none", 0, false, false),
		ldCase("lobby-ask-same-peer-waiting", "Ask d'un pair qui a déjà une demande en attente : Busy.",
			with(func(in *ldIn) { in.kind, in.ticket, in.visible, in.waiting = "ask", "none", true, "same_peer" }), "refused", 3, false, false),
		ldCase("lobby-ask-full", "Ask quand 8 demandes attendent : Busy.",
			with(func(in *ldIn) { in.kind, in.ticket, in.visible, in.waiting = "ask", "none", true, "full" }), "refused", 3, false, false),
		// IV-3 and IV-4: the end of a waiting Ask.
		ldCase("lobby-answer-accept", "Une personne accepte : l'ajout est signé, Welcome.",
			answer("accept", func(*ldIn) {}), "welcome", 0, true, false),
		ldCase("lobby-answer-accept-member", "IV-2 : accepté, mais l'appareil est devenu membre entre-temps : Welcome, rien de signé.",
			answer("accept", func(in *ldIn) { in.member = true }), "welcome", 0, false, false),
		ldCase("lobby-answer-accept-too-large", "IV-3 : accepté, mais le Welcome ne tiendrait pas : TooLarge, rien de signé.",
			answer("accept", func(in *ldIn) { in.fits = false }), "refused", 5, false, false),
		ldCase("lobby-answer-accept-sign-fails", "IV-3 : accepté, la signature échoue : Failed.",
			answer("accept", func(in *ldIn) { in.signOK = false }), "refused", 4, false, false),
		ldCase("lobby-answer-accept-slow", "IV-3 : accepté, 10 s sans signer : Failed, rien de signé.",
			answer("accept", func(in *ldIn) { in.elapsedMs = 10000 }), "refused", 4, false, false),
		ldCase("lobby-answer-decline", "Une personne refuse : Declined.",
			answer("decline", func(*ldIn) {}), "refused", 2, false, false),
		ldCase("lobby-answer-timeout", "IV-4 : personne n'a répondu en T_ask (120 s) : Declined.",
			answer("timeout", func(*ldIn) {}), "refused", 2, false, false),
		ldCase("lobby-answer-window", "IV-4 : la fenêtre « visible » finit, d'elle-même ou fermée : Declined pour chaque demande en attente.",
			answer("window", func(in *ldIn) { in.visible = false }), "refused", 2, false, false),
		ldCase("lobby-answer-stream", "IV-4 : le flux de la demande a fini : elle est retirée, sans réponse, rien de signé.",
			answer("stream", func(*ldIn) {}), "none", 0, false, false),

		// IV-5: the joiner's retry.
		lrCase("lobby-retry-redeem-first-loss", "IV-5 : premier essai perdu en route : nouvel essai après 2 s.",
			"redeem", "transport", 0, 1, 300, "retry", 2000, ""),
		lrCase("lobby-retry-redeem-second-loss", "IV-5 : deuxième essai perdu : nouvel essai après 4 s.",
			"redeem", "transport", 0, 2, 2500, "retry", 4000, ""),
		lrCase("lobby-retry-redeem-third-loss", "IV-5 : troisième essai perdu à 7 s : nouvel essai après 8 s (15 s < 30 s).",
			"redeem", "transport", 0, 3, 7000, "retry", 8000, ""),
		lrCase("lobby-retry-redeem-fourth-loss", "IV-5 : quatre essais faits : arrêt, « connexion perdue ».",
			"redeem", "transport", 0, 4, 15500, "stop", 0, "closed"),
		lrCase("lobby-retry-redeem-deadline", "IV-5 : le nouvel essai partirait à 30 s, hors du budget de départ de 30 s : arrêt.",
			"redeem", "transport", 0, 2, 26000, "stop", 0, "closed"),
		lrCase("lobby-retry-redeem-deadline-edge", "IV-5 : 25,999 s + 4 s < 30 s, dans le budget de départ : nouvel essai.",
			"redeem", "transport", 0, 2, 25999, "retry", 4000, ""),
		lrCase("lobby-retry-redeem-refused", "IV-5 : un refus finit la demande, sans nouvel essai.",
			"redeem", "refused", 1, 2, 2500, "stop", 0, "refused"),
		lrCase("lobby-retry-redeem-welcome", "Welcome vérifié : la demande est finie.",
			"redeem", "welcome", 0, 2, 2500, "done", 0, ""),
		lrCase("lobby-retry-redeem-invalid-reply", "IV-5 : une réponse mal formée ou qui ne se vérifie pas finit la demande, sans nouvel essai.",
			"redeem", "invalid_reply", 0, 1, 300, "stop", 0, "invalid_reply"),
		lrCase("lobby-retry-ask-loss-after-wait", "IV-5 : Ask perdu après 125 s d'attente : nouvel essai après 2 s (budget de départ 150 s).",
			"ask", "transport", 0, 1, 125000, "retry", 2000, ""),
		lrCase("lobby-retry-ask-deadline", "IV-5 : Ask perdu à 148 s : 148 + 2 = 150 s, hors du budget de départ : arrêt.",
			"ask", "transport", 0, 1, 148000, "stop", 0, "closed"),
		lrCase("lobby-retry-ask-declined", "Declined finit la demande, sans nouvel essai.",
			"ask", "refused", 2, 1, 120050, "stop", 0, "refused"),
	}
}

```


---

## File: gates/IV1.toml

```toml
# DRAFT - NOT FROZEN. Written 2026-11-28 at step 1, before any IV1 code; waits for the cross-family review of the spec
# and the gate (bundle gates/IV1/review-bundle.md, scripts/review-or.py), then freezes. Block IV1 (complete: the peer
# wire and the state between peers, admission, bytes from a stranger). Spec §8.2, rules IV-1 to IV-9; ADR 0046; plan
# docs/plans/2026-11-28-iv1-invitation.md; model docs/protocol/tla/Invitation.tla; vectors protocol/vectors/invite.json.
# Why:
# - NS8: the host signs the joiner's Add, then writes the Welcome once; a lost Welcome leaves the device signed
#   outside, and its retry gets Invalid (Go witness 10/10, gates/IV1/WITNESSES.md);
# - the joiner's fixed 2 min window closes the Ask before the host's Declined;
# - review 2026-11-14, findings 1 and 2.
# Go mutants (scripts/netsim/mutants.toml, block IV1): MG1-MG6 are frozen here by their tuple and text only. Their
# anchors are step 2's code, so the entries are added at step 2 with exactly the tuples of criterion `mutants`; step 2
# adjusts anchors only, never a test or its text.
# No gate runs another. Wall-clock criteria take the machine with `heavy.sh --exclusive`.
# Caps (rule G-1): 30 + (360 + 30) + 180 + (180 + 60 + 60 + 30) + 240 + 420 + (30 + 30 + 600) + 300 + (420 + 180)
# + (300 + 120) + 180 + (240 + 2400) = 6390 s <= 6420 s (max_minutes 107). The netsim leg is 41 % of it.
max_minutes = 107
raw_results = ["docs/plans/2026-11-28-iv1-invitation.md", "docs/protocol/tla/Invitation.tla", "gates/IV1/*"]

[[criteria]]
# The documents:
# - spec §8.2 has rules IV-1 to IV-9 and its subsections;
# - §16's « salon » row carries the new bounds (plan §5), with protocol/testdata/limits.json (step 2);
# - the TLA README has the Invitation section (S1-S7, L1-L3, MI1-MI18);
# - CHANGES.md has the IV1 entry;
# - ADR 0046 is accepted and listed.
# Red at step 1: the §16 row waits for its constants (step 2) and ADR 0046 is proposed until the review.
id = "docs"
command = '''timeout -k 10 30 python3 -I - <<'PY'
import pathlib, sys
bad = []
spec = pathlib.Path("docs/protocol/spec.md").read_text()
i = spec.find("\n### 8.2 ")
j = spec.find("\n### 8.3 ", i)
s82 = " ".join(spec[i:j].split()) if i >= 0 and j > i else ""
for w in ["#### 8.2.1 Décision de l'hôte (IV-1 à IV-3)", "**IV-1 (secret).**", "**IV-2 (une demande d'un membre ne change rien).**", "La clé d'idempotence de l'admission est donc la clé authentifiée de l'appareil", "**IV-3 (une décision, dans l'ordre ; un refus ne change rien).**", "`D_dec` = 10 s", "Une requête nouvelle d'un appareil **remplace** sa requête précédente", "#### 8.2.2 Fin d'une demande Ask (IV-4)", "**IV-5 (reprise).**", "après 2 s, puis 4 s, puis 8 s : 4 essais au plus", "**budget de départ**", "jusqu'à **son propre délai**", "**IV-7 (fenêtre de celui qui rejoint).**", "**IV-6.**", "**IV-8 (débit).**", "un Welcome par pair toutes les 2 s", "**IV-9 (compatibilité).**", "`root_url` est celui de la genèse, rien d'autre"]:
    if " ".join(w.split()) not in s82:
        bad.append(f"spec §8.2 lacks {w!r}")
row = "| salon | requête 4096 o / 10 s ; réponse 262 144 o ; traitement 3 min ; décision signée en 10 s au plus ; Ask : réponse en 120 s ; un Welcome par pair toutes les 2 s ; reprise : 4 essais, après 2, 4 puis 8 s, dans 30 s (Redeem) ou 150 s (Ask) depuis le premier envoi | par pair | flux fermé ; débit : réinitialisé sans réponse | nouvelle requête ; reprise (IV-5) |"
if row not in spec.splitlines():
    bad.append("spec §16 lacks the IV1 « salon » row of plan §5")
if row not in pathlib.Path("protocol/testdata/limits.json").read_text():
    bad.append("protocol/testdata/limits.json lacks the IV1 « salon » row")
readme = " ".join(pathlib.Path("docs/protocol/tla/README.md").read_text().split())
for w in ["## Invitation (block IV1", "`CommittedJoins` (L1, IV-2, IV-5)", "`NoGhost` (S7, IV-3, IV-5)", "`HeardNotClosed` (S6, IV-6, IV-7)", "`IV1TicketOnly` (MI1", "`IV1InvitationKeyed` (MI15", "`IV1FixedJoinWindow` (MI9"]:
    if w not in readme:
        bad.append(f"tla README lacks {w!r}")
if "# Bloc IV1" not in pathlib.Path("docs/protocol/CHANGES.md").read_text():
    bad.append("docs/protocol/CHANGES.md lacks the IV1 entry")
adr = pathlib.Path("docs/adr/0046-idempotent-lobby-admission.md")
if not adr.exists() or "\nstatus: accepted\n" not in adr.read_text():
    bad.append("ADR 0046 is not accepted")
if "(0046-idempotent-lobby-admission.md)" not in pathlib.Path("docs/adr/README.md").read_text():
    bad.append("docs/adr/README.md does not list ADR 0046")
sys.exit(f"IV1 docs: {bad}" if bad else 0)
PY'''

[[criteria]]
# The model (README "Invitation"): 4 sound runs, exhaustive with liveness. Redeem and Ask, then each with more faults:
# two circuit losses, two Byzantine requests, four attempts. 19 mutant runs each caught by its named property, and 9
# witnesses reached: exactly 32 ✓, no ✗. Measured 2026-11-28: 32 runs in about 2 min (RedeemWide 66 s). Structure: the
# sound rule operators are the ones the mutants override.
id = "tla"
command = '''out=$(INKWELL_TLA_ONLY='^IV1' INKWELL_PERF_LOAD_WAIT=120 timeout -k 10 360 ./scripts/heavy.sh --exclusive ./scripts/tla-check.sh 2>&1) || { echo "$out" | tail -40; exit 1; }
[ "$(echo "$out" | grep -c '✓')" -eq 32 ] || { echo "want 32 ✓, got $(echo "$out" | grep -c '✓')"; echo "$out" | tail -20; exit 1; }
! echo "$out" | grep -q '✗' || { echo "$out" | grep '✗'; exit 1; }
for n in IV1Redeem IV1Ask IV1RedeemWide IV1AskWide; do
  echo "$out" | grep -qxF -- "✓ $n: no error (exhaustive, liveness checked)" || { echo "sound run missing or failing: $n"; exit 1; }
done
while read -r m p; do
  echo "$out" | grep -qxF -- "✓ IV1$m: violation detected ($p)" || { echo "mutant or witness not caught by its named property: $m ($p)"; exit 1; }
done <<'M'
TicketOnly CommittedJoins
AskVisibleOnly CommittedJoins
NoRetry CommittedJoins
NoLock OneTicketOneDevice
NoLockSame AddOnce
SignBeforeSize RefusalChangesNothing
TakeFirst RefusalChangesNothing
WindowKeepsAsk NoLateAccept
StreamKeepsAsk NoLateAccept
FixedJoinWindow HeardNotClosed
FixedWindowSpared CommittedJoins
HostSweepsAll HeardNotClosed
ShortDeadline HeardNotClosed
NoGiveUp JoinEnds
NoAskEnd AskEnds
InvitationKeyed CommittedJoins
NoSupersede NoGhost
SlowDecision NoGhost
AnySecret AddJustified
WitnessLostWelcome NoLostWelcome
WitnessRecovered NoRecovered
WitnessRecoveredAsk NoRecovered
WitnessConcurrent NoConcurrent
WitnessReplayRefused NoReplayRefused
WitnessDeclined NoDeclined
WitnessSpared NoSpared
WitnessTooLarge NoTooLarge
WitnessFailedKept NoFailedKept
M
timeout -k 10 30 python3 -I - <<'PY'
import pathlib, re, sys
t = pathlib.Path("docs/protocol/tla/Invitation.tla").read_text()
want = [r'^View\(d, s\) == \[member \|-> d \\in members, ticket \|-> ticket = "out"\]$', r"^Idem\(d, s\) == View\(d, s\)\.member$", r"^MemberAskServed\(d\) == d \\in members$", r"^RetryOnLoss == jtries < MaxTries$", r"^Supersedes == TRUE$", r'^DecisionBounded == ~HostDeciding\("j"\)$', r"^SizeFirst == TRUE$", r"^TakeAtSign == TRUE$", r"^WindowDeclines == TRUE$", r"^StreamWithdraws == TRUE$", r'^JWinMayEnd == jout # "pending"$', r"^JSpares == TRUE$", r"^HostSpares == TRUE$", r"^DeadlineBeforeAnswer\(s\) == FALSE$", r"^GiveUpOK == TRUE$", r"^AskTimerOn == TRUE$", r"^CommittedJoins ==", r"^NoGhost ==", r"^HeardNotClosed =="]
bad = [w for w in want if not re.search(w, t, re.M)]
sys.exit(f"Invitation structure: {bad}" if bad else 0)
PY'''

[[criteria]]
# The vectors (spec §8.2): invite.json holds exactly step 1's 41 cases (digest of id, decoder, context, expect,
# verdict, scope), every one now enforced at step 3. The wire corpus lobby.json is unchanged (IV-9). The conformance
# runner at CurrentStep (TestCorpus) and the generator (TestGenerateMatchesCommittedCorpus) pass. Red at step 1: no case
# is enforced and the decoders lobby_decide and lobby_retry are missing.
id = "vectors"
command = '''mkdir -p .task && cd protocol && timeout -k 10 180 ../scripts/heavy.sh go test -count=1 -timeout=160s -json -run '^(TestCorpus|TestGenerateMatchesCommittedCorpus)$' ./conformance/ ./cmd/vectors/ > ../.task/iv1-vectors.json 2>&1; a=$?; cd .. && python3 -I - "$a" <<'PY'
import hashlib, json, pathlib, sys
bad = [] if sys.argv[1] == "0" else [f"go test exit {sys.argv[1]}"]
keep = ("id", "decoder", "context", "expect", "verdict", "scope")
d = json.loads(pathlib.Path("protocol/vectors/invite.json").read_text())
canon = json.dumps([{k: v[k] for k in keep if k in v} for v in d["vectors"]], sort_keys=True, ensure_ascii=False, separators=(",", ":"))
got = (len(d["vectors"]), hashlib.sha256(canon.encode()).hexdigest())
if got != (41, "4de5d49e8ede5a8ee666faf68c03e6b5a461bd19361f668c8457a6cdc53b3d42"):
    bad.append(f"invite.json differs from step 1's corpus: {got}")
loose = [v["id"] for v in d["vectors"] if v.get("enforce") != "step-3"]
if loose:
    bad.append(f"{len(loose)} cases not enforced at step-3, first {loose[:3]}")
lobby = hashlib.sha256(pathlib.Path("protocol/vectors/lobby.json").read_bytes()).hexdigest()
if lobby != "3b1fb10f1b1334466be3ff66f0a8e0ee5f358bc86001a9ac972274c7b6db92fb":
    bad.append("lobby.json changed (IV-9: the wire is unchanged)")
evs = []
for line in pathlib.Path(".task/iv1-vectors.json").read_text().splitlines():
    try:
        e = json.loads(line)
    except ValueError:
        continue
    if isinstance(e, dict):
        evs.append(e)
passed = {(e.get("Package", ""), e["Test"]) for e in evs if e.get("Action") == "pass" and e.get("Test")}
for pkg, n in [("github.com/oioio-space/inkwell/protocol/conformance", "TestCorpus"), ("github.com/oioio-space/inkwell/protocol/cmd/vectors", "TestGenerateMatchesCommittedCorpus")]:
    if (pkg, n) not in passed:
        bad.append(f"missing or not passing: {pkg} {n}")
sys.exit(f"IV1 vectors: {bad}" if bad else 0)
PY'''

[[criteria]]
# The pure decision (protocol/invite: no I/O, time injected, nothing of inkwell outside the protocol module, neither
# libp2p), each test failing with its rule's text:
# - TestDecideVectors and TestRetryVectors: invite.json through the reference;
# - TestDecideInvariants: over the whole finite input domain, a refusal or no answer never signs nor consumes, a
#   member's request never signs, consume implies sign and Redeem, sign implies Welcome, the order of IV-3 (« IV-3
#   order »);
# - FuzzDecide (30 s): arbitrary inputs keep those invariants;
# - FuzzLobbyDecode (30 s): the wire decoder, unchanged, stays clean (IV-9).
# Red at step 1: Decide, NextAttempt and their tests are missing.
id = "decide"
command = '''mkdir -p .task && cd protocol && timeout -k 10 180 ../scripts/heavy.sh go test -count=1 -race -timeout=160s -json -run '^(TestDecideVectors|TestRetryVectors|TestDecideInvariants)$' ./invite/ > ../.task/iv1-decide.json 2>&1; a=$?; timeout -k 10 60 ../scripts/heavy.sh go test -count=1 -run '^$' -fuzz '^FuzzDecide$' -fuzztime 30s ./invite/ > ../.task/iv1-fuzz-decide.log 2>&1; f=$?; timeout -k 10 60 ../scripts/heavy.sh go test -count=1 -run '^$' -fuzz '^FuzzLobbyDecode$' -fuzztime 30s ./invite/ > ../.task/iv1-fuzz-lobby.log 2>&1; g=$?; d=$(timeout -k 10 30 go list -deps ./invite/ 2>&1); l=$?; i=$(timeout -k 10 30 go list -f '{{join .Imports " "}}' ./invite/ 2>&1); m=$?; cd .. && python3 -I - "$a" "$f" "$g" "$l" "$d" "$m" "$i" <<'PY'
import json, pathlib, sys
a, f, g, l, deps, m, imports = sys.argv[1:8]
bad = [] if a == "0" else [f"go test exit {a}"]
for name, rc, log in [("FuzzDecide", f, ".task/iv1-fuzz-decide.log"), ("FuzzLobbyDecode", g, ".task/iv1-fuzz-lobby.log")]:
    said = pathlib.Path(log).read_text()
    if rc != "0":
        bad.append(f"{name} exit {rc}: {said[-300:]!r}")
    elif "fuzz: elapsed:" not in said:
        bad.append(f"{name} did not run (go test passes when no fuzz target matches)")
if l != "0" or m != "0":
    bad.append(f"go list exit {l} {m}")
else:
    # Direct imports for I/O (fmt itself reaches os transitively), every dependency for libp2p and inkwell.
    forbidden = [x for x in imports.split() if x in ("net", "os", "os/exec", "syscall", "net/http", "io/fs")]
    forbidden += [x for x in deps.split() if x.startswith("github.com/libp2p/") or (x.startswith("github.com/oioio-space/inkwell/") and not x.startswith("github.com/oioio-space/inkwell/protocol"))]
    if forbidden:
        bad.append(f"protocol/invite imports {forbidden}")
clock = sorted(str(p) for p in pathlib.Path("protocol/invite").glob("*.go") if not p.name.endswith("_test.go") and any(w in p.read_text() for w in ("time.Now(", "time.Since(", "time.After(", "time.Sleep(")))
if clock:
    bad.append(f"protocol/invite reads the clock (time is injected): {clock}")
evs = []
for line in pathlib.Path(".task/iv1-decide.json").read_text().splitlines():
    try:
        e = json.loads(line)
    except ValueError:
        continue
    if isinstance(e, dict):
        evs.append(e)
passed = {e["Test"] for e in evs if e.get("Action") == "pass" and e.get("Test")}
for n in ["TestDecideVectors", "TestRetryVectors", "TestDecideInvariants"]:
    if n not in passed:
        bad.append(f"missing or not passing: {n}")
sys.exit(f"IV1 decide: {bad}" if bad else 0)
PY'''

[[criteria]]
# The host and the joiner in internal/invite, on the fake clock, -race, each failing with its rule's text:
# - TestRedeemAfterLostWelcome: the NS8 witness, the first Welcome dropped after the host signed, the same device's
#   retry gets the Welcome and the list has the same ops (« IV-2 lost Welcome »);
# - TestRedeemRetryAfterExpiry: the same past TicketTTL (« IV-2 membership key »);
# - TestRedeemRetryAfterHostRestart: a new Host on the same list (« IV-2 restart »);
# - TestReplayFromOtherDeviceRefused: another device presenting the consumed secret gets Invalid, the list unchanged
#   (« IV-1 replay »);
# - TestRefusalChangesNothing: an oversize Welcome and a failing Issue are refused, the ticket stays Outstanding and
#   the list is unchanged (« IV-3 refusal changed state »);
# - TestDecisionDeadline: an Issue that ends past 10 s signs nothing and answers Failed (« IV-3 decision deadline »);
# - TestNewerRequestSupersedes: a device's request waiting for the lock is superseded by its newer one, which alone
#   decides (« IV-3 supersede »);
# - TestAskEndsWithWindow: the window's natural end declines a waiting Ask, then Answer returns ErrNoRequest and
#   nothing is signed (« IV-4 window end »);
# - TestAskEndsWithStream: the handler's context ends, the request leaves Pending, Answer returns ErrNoRequest
#   (« IV-4 stream end »);
# - TestMemberAskOutsideWindow: a member's Ask while not visible gets the Welcome, nothing signed (« IV-2 ask »);
# - TestWelcomeRate: a second Welcome to one peer within 2 s gets no answer, after 2 s it does (« IV-8 rate »).
# Red at step 1: the tests are missing; the NS8 witness itself is red on this tree (WITNESSES.md).
id = "invite"
command = '''mkdir -p .task && timeout -k 10 240 ./scripts/heavy.sh go test -count=1 -race -timeout=220s -json -run '^(TestRedeemAfterLostWelcome|TestRedeemRetryAfterExpiry|TestRedeemRetryAfterHostRestart|TestReplayFromOtherDeviceRefused|TestRefusalChangesNothing|TestDecisionDeadline|TestNewerRequestSupersedes|TestAskEndsWithWindow|TestAskEndsWithStream|TestMemberAskOutsideWindow|TestWelcomeRate)$' ./internal/invite/ > .task/iv1-invite.json 2>&1; a=$?; python3 -I - "$a" <<'PY'
import json, pathlib, sys
evs = []
for line in pathlib.Path(".task/iv1-invite.json").read_text().splitlines():
    try:
        e = json.loads(line)
    except ValueError:
        continue
    if isinstance(e, dict):
        evs.append(e)
bad = [] if sys.argv[1] == "0" else [f"go test exit {sys.argv[1]}"]
passed = {e["Test"] for e in evs if e.get("Action") == "pass" and e.get("Test")}
for n in ["TestRedeemAfterLostWelcome", "TestRedeemRetryAfterExpiry", "TestRedeemRetryAfterHostRestart", "TestReplayFromOtherDeviceRefused", "TestRefusalChangesNothing", "TestDecisionDeadline", "TestNewerRequestSupersedes", "TestAskEndsWithWindow", "TestAskEndsWithStream", "TestMemberAskOutsideWindow", "TestWelcomeRate"]:
    if n not in passed:
        bad.append(f"missing or not passing: {n}")
sys.exit(f"IV1 invite: {bad}" if bad else 0)
PY'''

[[criteria]]
# The real stack: libp2p nodes, the lobby on its stream, -race. Each test fails with its rule's text.
# - internal/app TestJoinRetriesAfterLostWelcome: the joiner's node closes its connection to the host right after the
#   first Welcome is read and before it is returned, as a circuit closing would. The joiner reconnects, retries and
#   joins, and the host's list has one Add for it (« IV-5 lost Welcome »).
# - internal/app TestJoinWindowLastsTheRequest (D2): a fake node records every SetOpen. While a request is pending,
#   no window ends before the request does, the window closes once it returns, and each attempt waits until its own
#   deadline from its send (« IV-7 join window »).
# - internal/transport/p2p TestSweepSparesLobbyExchange (testing/synctest, simnet): a window that ends while a lobby
#   exchange is in progress, either side, keeps the connection. The reply arrives (a Declined is read as Declined),
#   then the connection closes (« IV-6 exchange cut »).
# - internal/transport/p2p TestLobbyContextEndsWithStream: the handler's context ends when the stranger resets its
#   stream (« IV-4 stream end »).
# Red at step 1: the tests are missing.
id = "stack"
command = '''mkdir -p .task && timeout -k 10 420 ./scripts/heavy.sh sh -c 'go test -count=1 -race -timeout=200s -json -run "^(TestJoinRetriesAfterLostWelcome|TestJoinWindowLastsTheRequest)$" ./internal/app/ > .task/iv1-app.json 2>&1; a=$?; go test -count=1 -race -timeout=180s -json -run "^(TestSweepSparesLobbyExchange|TestLobbyContextEndsWithStream)$" ./internal/transport/p2p/ > .task/iv1-p2p.json 2>&1; b=$?; echo "$a $b" > .task/iv1-stack.rc'; python3 -I - <<'PY'
import json, pathlib, sys
rc = pathlib.Path(".task/iv1-stack.rc").read_text().split() if pathlib.Path(".task/iv1-stack.rc").exists() else ["?", "?"]
bad = [f"go test exit {c} ({p})" for c, p in zip(rc, ["internal/app", "internal/transport/p2p"]) if c != "0"]
passed = set()
for f in [".task/iv1-app.json", ".task/iv1-p2p.json"]:
    for line in pathlib.Path(f).read_text().splitlines():
        try:
            e = json.loads(line)
        except ValueError:
            continue
        if isinstance(e, dict) and e.get("Action") == "pass" and e.get("Test"):
            passed.add(e["Test"])
for n in ["TestJoinRetriesAfterLostWelcome", "TestJoinWindowLastsTheRequest", "TestSweepSparesLobbyExchange", "TestLobbyContextEndsWithStream"]:
    if n not in passed:
        bad.append(f"missing or not passing: {n}")
sys.exit(f"IV1 stack: {bad}" if bad else 0)
PY'''

[[criteria]]
# The Go mutants of block IV1 are exactly the frozen table (kind, package, test, expect; step 2 adjusts anchors only)
# and their anchors apply once; then each is caught by its named test failing with its text (never a build failure, a
# timeout or another test).
# - MG1: Host.redeem consumes the ticket before checking membership (IV-2 off, today's code).
# - MG2: enter makes one attempt (IV-5 off, today's app).
# - MG3: the Add signed before the size check (IV-3, finding 1).
# - MG4: the lobby handler's context is the node's, not the stream's (IV-4, finding 2).
# - MG5: sweep closes a peer whose lobby exchange is in progress (IV-6).
# - MG6: a fixed 2 min join window counted before the connection (IV-7, D2, today's app).
# No entry exists before step 2: the table check is red until then.
id = "mutants"
command = '''timeout -k 10 30 python3 -I - <<'PY' && timeout -k 10 30 python3 -I scripts/netsim/mutants.py --check IV1 && timeout -k 10 600 ./scripts/heavy.sh python3 -I scripts/netsim/mutants.py IV1 MG1 MG2 MG3 MG4 MG5 MG6
import sys, tomllib
ms = {m["id"]: m for m in tomllib.load(open("scripts/netsim/mutants.toml", "rb"))["mutant"] if m.get("block") == "IV1"}
INV, APP, P2P = "./internal/invite/", "./internal/app/", "./internal/transport/p2p/"
want = {
    "MG1": (INV, "TestRedeemAfterLostWelcome", "IV-2 lost Welcome"),
    "MG2": (APP, "TestJoinRetriesAfterLostWelcome", "IV-5 lost Welcome"),
    "MG3": (INV, "TestRefusalChangesNothing", "IV-3 refusal changed state"),
    "MG4": (P2P, "TestLobbyContextEndsWithStream", "IV-4 stream end"),
    "MG5": (P2P, "TestSweepSparesLobbyExchange", "IV-6 exchange cut"),
    "MG6": (APP, "TestJoinWindowLastsTheRequest", "IV-7 join window"),
}
bad = sorted(set(ms) ^ set(want))
for i, (pkg, test, expect) in want.items():
    m = ms.get(i, {})
    if (m.get("kind"), m.get("pkg"), m.get("test"), m.get("expect")) != ("go", pkg, test, expect) or not m.get("edit"):
        bad.append(i)
sys.exit(f"IV1 mutant entries differ from the frozen table: {sorted(set(bad))}" if bad else 0)
PY'''

[[criteria]]
# Definition of done step 5: gremlins on protocol/invite, the touched pure package, as scripts/block_done.py runs it
# (pinned version, 4 workers, coefficient 10, -count=1, memcap per test binary): a valid measurement (some mutant
# judged, <= 10 % timed out) and an efficacy >= 95 %, or survivors justified as equivalent in a « mutation
# protocol/invite » section of gates/IV1/SIMPLIFY.md. Red at step 1 for the right reason only if below 95 % (measured in
# WITNESSES.md): the package gains Decide and NextAttempt at step 2.
id = "mutation"
command = '''timeout -k 10 300 python3 -I - <<'PY'
import pathlib, sys
sys.path.insert(0, "scripts")
import block_done as bd
if not (bd.ROOT / "protocol" / "invite" / "decide.go").exists():
    sys.exit("IV1 mutation: protocol/invite/decide.go is missing")
rc, out = bd.stream(f"../scripts/heavy.sh {bd.gremlins()} unleash --workers 4 --timeout-coefficient 10 ./invite", bd.ROOT / "protocol", bd.MUTATION_ENV)
if rc != 0:
    sys.exit(f"IV1 mutation: gremlins exited {rc}")
if why := bd.void_measurement(out):
    sys.exit(f"IV1 mutation: void measurement: {why}")
eff = bd.parse_efficacy(out)
rep = pathlib.Path("gates/IV1/SIMPLIFY.md")
justified = rep.exists() and "mutation protocol/invite" in rep.read_text()
print(f"IV1 mutation protocol/invite: {eff:.1f}%{' (survivors justified)' if justified else ''}")
sys.exit(0 if eff >= bd.MIN_EFFICACY or justified else f"IV1 mutation: efficacy {eff:.1f}% < {bd.MIN_EFFICACY}% and no justification")
PY'''

[[criteria]]
# No regression in what IV1 changes and in every test that reads it. First the packages of the invitation and their
# consumers: internal/invite, internal/app (which wires it: TestJoinByTicketText, TestLanAskAndAnswer and PC1b's join
# tests) and internal/transport with internal/transport/p2p (the lobby, the window, the sweep). Then the whole
# protocol module (rule G-2: TestLimitsMatchSpecification reads spec §16; the conformance runner; the generator).
id = "regression"
command = '''timeout -k 10 420 ./scripts/heavy.sh go test -count=1 -timeout=400s ./internal/invite/ ./internal/app/ ./internal/transport/ ./internal/transport/p2p/ && cd protocol && timeout -k 10 180 ../scripts/heavy.sh go test -count=1 -timeout=160s ./...'''

[[criteria]]
# Go lint over the tree (golangci-lint v2, modernize included), then the shell lint (scripts/tla-check.sh gained the
# IV1 runs).
id = "lint"
command = '''timeout -k 10 300 mise run lint && timeout -k 10 120 mise run lint:sh'''

[[criteria]]
# The Python tests of the tooling the block touches: scripts/tla-check.sh assigns the IV1 runs to a CI shard
# (tla_shards_test: every run exactly once across shards), and the verdict cache keys the new model's closure
# (formal_cache_test).
id = "test-py"
command = '''timeout -k 10 180 ./scripts/heavy.sh python3 -m unittest scripts/tla_shards_test.py scripts/formal_cache_test.py'''

[[criteria]]
# The network scenario of the block (CLAUDE.md « Pièges connus »: a block that touches a device's arrival or the
# invitation runs its netsim scenario). Scenario 8, both variants (editor, reader: each runs two invitations over a
# relay circuit), seeds 20772 20773 20774 (NS8's), NETSIM_REPEAT=2. Repeat k draws netem from seed + 100 (k - 1), so
# r1 is seed 20774 itself. That is 12 runs, strict: C1-C5 pass in each, and CJ (each joiner logs its join restart
# exactly once, rule J-7: NS8's failure is a join that never happens).
# Regression evidence only: 51 local replays never reproduced NS8; the proof of the fix is criteria invite and stack.
id = "netsim"
command = '''rm -f .task/netsim/results/8-*-s2077[234]-r[12].json && timeout -k 10 240 ./scripts/heavy.sh mise run e2e:build && { NETSIM_SCENARIOS=8 NETSIM_VARIANTS="editor reader" NETSIM_SEEDS="20772 20773 20774" NETSIM_REPEAT=2 NETSIM_EXPECT=strict INKWELL_E2E_BROWSER=chromium INKWELL_PERF_LOAD_WAIT=120 timeout -k 10 2400 ./scripts/heavy.sh --exclusive ./scripts/netsim/run.sh; rc=$?; python3 -I - "$rc" <<'PY'
import json, pathlib, sys
rc = int(sys.argv[1])
bad = []
for variant in ("editor", "reader"):
    for seed in (20772, 20773, 20774):
        for k in (1, 2):
            p = pathlib.Path(f".task/netsim/results/8-{variant}-s{seed}-r{k}.json")
            if not p.exists():
                bad.append(f"{p.name} missing")
                continue
            r = json.loads(p.read_text())
            ids = {c["id"] for c in r["clauses"]}
            red = [f'{c["id"]} {c["status"]}: {c.get("measured", "")[:80]}' for c in r["clauses"] if c["status"] != "pass"]
            if r.get("expect") != "strict" or not {"C1", "C2", "C3", "C4", "C5", "CJ"} <= ids or red:
                bad.append(f"{p.name}: expect {r.get('expect')}, clauses {sorted(ids)}, red {red}")
if rc or bad:
    sys.exit(f"IV1 netsim: exit {rc}, {bad[:6]}")
PY
}'''

[[criteria]]
# The /simplify review of the diff: the report exists and its « Diff : » line names a real base commit.
id = "simplify-report"
command = "grep -Eq '^Diff : [0-9a-f]{7,}[.][.]' gates/IV1/SIMPLIFY.md"

```


---

## File: gates/IV1/WITNESSES.md

```markdown
# IV1 - red witnesses (draft gate, before the cross-family review)

Recorded on 2026-11-28, at step 1, before any IV1 code.

- **Tree.** Worktree `inkwell-iv1` at `main` `018ecbc`, plus step 1's files:
  - the spec, ADR 0046 and the plan;
  - the model `Invitation.tla`, its mutants and its configurations;
  - the vector generator `protocol/cmd/vectors/invite.go` and `protocol/vectors/invite.json`;
  - the IV1 runs in `scripts/tla-check.sh`;
  - this gate.
- **Runner.** A small runner reads `gates/IV1.toml` and runs each criterion's `command` once, with bash, from the
  worktree (`MISE_TRUSTED_CONFIG_PATHS` set to it, `INKWELL_FORMAL_NO_CACHE=1`).
- **Machine.** At rest. netsim ran alone, under `heavy.sh --exclusive`.
- **Logs.** Raw logs are in the session scratchpad (`crit/*.log`); TLC logs in `~/.cache/inkwell/tla/logs/IV1*.log`.

| Criterion | Cap | Exit | Duration | Reason read in the output | Right reason? |
|---|---|---|---|---|---|
| `docs` | 30 s | 1 | 0 s | « spec §16 lacks the IV1 « salon » row of plan §5 », the same for `protocol/testdata/limits.json`, « ADR 0046 is not accepted ». Every §8.2, README and CHANGES anchor is present | **yes**: the §16 row is pinned to `protocol/limits.go` constants by `TestLimitsMatchSpecification`, so it enters with them at step 2. The ADR is accepted after the review |
| `tla` | 390 s | 0 | 128 s | 32 ✓, no ✗, with no cached verdict. Redeem: 66,450 states, 23,802 distinct, depth 21. Ask: 40,394, 11,096, depth 22. RedeemWide: 1,333,139, 359,533, depth 28, 66 s. AskWide: 418,186, 91,745, depth 28, 23 s. MI1-MI18 each caught by its named property, and the nine witnesses reached. The structure check holds | green as expected: the model is step 1's |
| `vectors` | 180 s | 1 | 0.5 s | « 41 cases not enforced at step-3 ». The digest matches, `lobby.json` is unchanged, `TestCorpus` and `TestGenerateMatchesCommittedCorpus` pass, because the proposed cases are informational until enforced | **yes**: step 2 writes the reference and the decoders `lobby_decide` and `lobby_retry`, and sets `enforce` |
| `decide` | 330 s | 1 | 33 s | « FuzzDecide did not run », and `TestDecideVectors`, `TestRetryVectors`, `TestDecideInvariants` missing. `FuzzLobbyDecode` ran 30 s clean (1.7 M executions). The purity check passes on today's package | **yes**: step 2 |
| `invite` | 240 s | 1 | 2 s | the 11 named tests are missing | **yes**: step 2. The defect itself is reproduced below |
| `stack` | 420 s | 1 | 9 s | the 4 named tests are missing | **yes**: step 2 |
| `mutants` | 660 s | 1 | 0 s | « IV1 mutant entries differ from the frozen table: MG1-MG6 » | **yes**: their anchors are step 2's code |
| `mutation` | 300 s | 1 | 0 s | « protocol/invite/decide.go is missing ». Today's package measured on its own (same gremlins call): efficacy **72.97 %** (54 killed, 20 lived, 11 not covered, no time-out, 4 s) | **yes**. Step 2 must also kill or justify the 20 survivors of today's `lobby.go` and `ticket.go`, since the criterion measures the whole package |
| `regression` | 600 s | 0 | 91 s | `internal/invite` 0.6 s, `internal/app` 33.8 s, `internal/transport` 3.0 s, `internal/transport/p2p` 76.2 s; every package of the protocol module passes (`TestLimitsMatchSpecification` included) | green as expected: the guard. The step 1 files break nothing |
| `lint` | 420 s | 0 | 12 s | `mise run lint` (golangci-lint, cache warm) and `mise run lint:sh` (`scripts/tla-check.sh` included) clean | green as expected |
| `test-py` | 180 s | 0 | 2 s | 17 tests. `tla_shards_test` assigns each run, the 32 IV1 ones included (shard 2/3), exactly once; `formal_cache_test` passes | green as expected |
| `netsim` | 2640 s | 0 | 1702 s | `e2e:build` 5 s (warm), then 12 runs strict, every one PASS with C1-C5 and CJ: editor 126-128 s, reader 143-144 s, seeds 20772 20773 20774, r1 and r2 each; seed 20774 r1 is NS8's seed itself | green as expected: regression evidence only (NS8 never reproduced locally: 51 earlier replays, 12 here). The proof of the fix is `invite` and `stack` |
| `simplify-report` | — | 2 | 0 s | `gates/IV1/SIMPLIFY.md` absent | **yes**: step 3 |

Caps (G-1): 6,390 s ≤ `max_minutes` 107 (6,420 s), checked with `gate.deadline_problem` (None). Rule G-2 holds:
`regression` runs the protocol module's `./...`.

## The whole formal suite (`timeout 900 mise run formal`)

- **Verdict.** 340 TLA+ runs (the 32 IV1 ones included), all ✓, no ✗. The Alloy leg is all `ok`.
- **It took three runs.** This worktree started with no stored TLA verdicts, and the cold sequential suite takes about
  35 min.
  - Runs 1 and 2 reached their 900 s cap, with 138 and then 244 ✓. Their only ✗ was the run in flight at the cut, exit
    143 (SIGTERM), not a verdict.
  - Run 3, reusing the stored verdicts, passed with exit 0 in 699 s.
- **CI.** It shards the suite in three. The IV1 runs join shard 2/3, which grows from 86 to 118 runs (about 2 min
  more).

## Three checks were wrong or too weak, then corrected

- **`decide`, the purity check.** It used `go list -deps` for every forbidden package. `fmt` reaches `os`,
  `syscall` and `io/fs`, so today's package already failed (« protocol/invite imports ['syscall', 'io/fs', 'os'] »),
  and so would a correct implementation. The fix checks I/O packages among the direct imports only, libp2p and
  inkwell among all dependencies, and that no file reads the clock (`time.Now(`, `time.Since(`, `time.After(`,
  `time.Sleep(`): time is injected. Re-measured: red only for the missing tests.
- **`decide`, the fuzzers.** `go test -fuzz '^FuzzDecide$'` printed `PASS` in 0.003 s with no such fuzzer, so a
  missing fuzzer passed. The fix requires `fuzz: elapsed:` in each fuzzer's log. Re-measured: « FuzzDecide did not
  run ».

- **`netsim`, the join clause.** The criterion first checked C1-C5 only, though its comment promised that each
  run's invitations complete. The result files carry CJ: each joiner logs its join restart exactly once (rule J-7),
  and NS8's failure is a join that never happens. CJ is now required. The check was re-evaluated on the same 12 result
  files: exit 0.

## Rule changes found while measuring (spec, before the freeze)

- **Per-attempt deadline (IV-5, IV-7).** One deadline counted from the first send could end a retried Ask that the
  host had just accepted and was still signing: a ghost member. That breaks the model's assumption that the
  deadline never cuts a request the host holds. Now each attempt waits for its own deadline (30 s or 150 s from its
  send). That covers the host's read (10 s), `T_ask` and `D_dec`: 140 s < 150 s and 20 s < 30 s. A retry starts only
  within the start budget, counted from the first send. The `lobby_retry` cases are unchanged; only their wording
  says « budget de départ ». The digest the gate pins is the same.
- **Supersede is for Redeem.** A second Ask from a peer whose Ask waits still gets Busy, as the model has it.

## The defects, reproduced on today's code

- **D1, the lost Welcome (NS8).** The out-of-tree witness (`~/.cache/inkwell/ns8-evidence/lost-welcome-test.txt`,
  `TestDiagnosticRetrySameDeviceAfterLostWelcome`) was added through `go test -overlay` as a new file of
  `internal/invite`; no file of the tree was edited. Run with `-race -count=10`, it is **FAIL 10/10**: « same
  authenticated guest cannot recover its Welcome after the host committed: invite: the invitation is not valid »
  (`lostwelcome_witness_test.go:48`). Step 2's `TestRedeemAfterLostWelcome` is this witness, and must pass.
- **D2, the join window.** It is deterministic from the code (plan §3). `openForJoin` sets a fixed 2 min before
  `Connect` (`internal/app/invites.go:202-206`, `:383-384`). The host's `AskTimeout` starts at its read
  (`internal/invite/flow.go:388`). The window's timer sweeps the host, still a stranger, at t0 + 120 s
  (`internal/transport/p2p/node.go:799-800`, `:818-821`), before the host's Declined at t0 + connect + 120 s. The
  model reproduces it as mutant MI9 (`HeardNotClosed`, 6 steps). Step 2's `TestJoinWindowLastsTheRequest` and Go
  mutant MG6 pin it in code.
- **D3, D4 (review findings 1, 2).** Model mutants MI5 and MI6 (`RefusalChangesNothing`), and MI7 and MI8
  (`NoLateAccept`), are today's code's orderings.

```


---

## Excerpt: internal/invite/flow.go, lines 305,454 (main 018ecbc, before IV1)

```go
305	// Serve answers one lobby request from peer from, for p2p.Node.HandleLobby. It
306	// returns false to give no answer at all (the stream is reset): for a request
307	// that does not decode, for Hello and Ask while the host is not visible, and
308	// when ctx ends while a request waits.
309	func (h *Host) Serve(ctx context.Context, from transport.PeerID, req []byte) ([]byte, bool) {
310		r, err := DecodeRequest(req)
311		if err != nil {
312			return nil, false
313		}
314		switch r.Kind {
315		case KindHello:
316			if !h.Visible() {
317				return nil, false
318			}
319			return Reply{Kind: ReplyHello, Machine: h.cfg.Machine, Title: genesis(h.cfg.List.Since(nil)).Name}.Encode(), true
320		case KindAsk:
321			if !h.Visible() {
322				return nil, false
323			}
324			return h.ask(ctx, from, r.Name)
325		case KindRedeem:
326			return h.redeem(from, r), true
327		}
328		return nil, false
329	}
330	
331	func refuse(why Reason) []byte { return Reply{Kind: ReplyRefused, Reason: why}.Encode() }
332	
333	// redeem handles a Redeem request.
334	func (h *Host) redeem(from transport.PeerID, r Request) []byte {
335		key, err := h.cfg.KeyOf(from)
336		if err != nil || identity.ValidatePublicKey(key) != nil || r.Project != h.cfg.List.Project() {
337			return refuse(ReasonInvalid)
338		}
339		t, ok := h.take(r.Secret)
340		if !ok {
341			return refuse(ReasonInvalid)
342		}
343		// The window may close with the ticket, and closing it drops the strangers
344		// that are not members: that must wait until the requester is one.
345		defer h.opened()
346		return h.admit(key, t.Role, t.Person, r.Name)
347	}
348	
349	// take removes and returns the unexpired ticket whose secret is secret. The
350	// secret is compared with every ticket, in constant time.
351	func (h *Host) take(secret [16]byte) (Ticket, bool) {
352		now := h.cfg.Now()
353		h.mu.Lock()
354		h.purgeLocked(now)
355		found := -1
356		for i, t := range h.tickets {
357			if subtle.ConstantTimeCompare(t.Secret[:], secret[:]) == 1 {
358				found = i
359			}
360		}
361		var t Ticket
362		if found >= 0 {
363			t = h.tickets[found]
364			h.tickets = slices.Delete(h.tickets, found, found+1)
365		}
366		h.mu.Unlock()
367		return t, found >= 0
368	}
369	
370	// ask handles an Ask request: it waits for a person to answer.
371	func (h *Host) ask(ctx context.Context, from transport.PeerID, name string) ([]byte, bool) {
372		key, err := h.cfg.KeyOf(from)
373		if err != nil || identity.ValidatePublicKey(key) != nil {
374			return nil, false
375		}
376		if h.cfg.List.Role(key) > 0 {
377			return h.admit(key, 0, nil, name), true // already a member: just the project
378		}
379		a := h.addAsk(from, key, name)
380		if a == nil {
381			return refuse(ReasonBusy), true
382		}
383		defer func() {
384			h.mu.Lock()
385			delete(h.asks, a.ID)
386			h.mu.Unlock()
387		}()
388		timer := time.NewTimer(AskTimeout)
389		defer timer.Stop()
390		select {
391		case d := <-a.answer:
392			if !d.accept {
393				return refuse(ReasonDeclined), true
394			}
395			return h.admit(key, d.role, nil, name), true
396		case <-timer.C:
397			return refuse(ReasonDeclined), true
398		case <-ctx.Done():
399			return nil, false
400		}
401	}
402	
403	// addAsk registers a waiting request, or returns nil if there are too many or
404	// if from already has one.
405	func (h *Host) addAsk(from transport.PeerID, key ed25519.PublicKey, name string) *pendingAsk {
406		fp := identity.Fingerprint(key, h.cfg.Lang)
407		h.mu.Lock()
408		defer h.mu.Unlock()
409		if len(h.asks) >= maxAsks {
410			return nil
411		}
412		for _, a := range h.asks {
413			if a.Peer == from {
414				return nil
415			}
416		}
417		h.nextID++
418		a := &pendingAsk{
419			ID: h.nextID, Peer: from, Name: identity.CleanName(name), Fingerprint: strings.Join(fp[:], " · "),
420			answer: make(chan decision, 1),
421		}
422		h.asks[a.ID] = a
423		return a
424	}
425	
426	// admit makes key a member with role, unless it already is one, and returns
427	// the Welcome reply.
428	func (h *Host) admit(key ed25519.PublicKey, role trust.Role, person *trust.Hash, name string) []byte {
429		if h.cfg.List.Role(key) == 0 {
430			tmpl := trust.Op{Kind: trust.OpAdd, Subject: key, Role: role, Name: identity.CleanName(name)}
431			if person != nil {
432				tmpl.Person = *person
433			}
434			if _, err := h.cfg.Issue(tmpl); err != nil {
435				return refuse(ReasonFailed)
436			}
437		}
438		ops := h.cfg.List.Since(nil)
439		b := Reply{Kind: ReplyWelcome, RootURL: genesis(ops).RootURL, Ops: ops}.Encode()
440		if len(b) > MaxReply {
441			return refuse(ReasonTooLarge)
442		}
443		return b
444	}
445	
446	// genesis returns the genesis op among ops, or the zero op if there is none.
447	func genesis(ops []trust.Op) trust.Op {
448		if i := slices.IndexFunc(ops, isGenesis); i >= 0 {
449			return ops[i]
450		}
451		return trust.Op{}
452	}
453	
454	func isGenesis(op trust.Op) bool { return op.Kind == trust.OpGenesis }
```


---

## Excerpt: internal/invite/flow.go, lines 503,589 (main 018ecbc, before IV1)

```go
503	// Redeem presents ticket t to its host, which must be connected, and checks
504	// what comes back: the member list must lead from the project's genesis (the
505	// project of the ticket) to a membership of this device, with the host as
506	// admin.
507	func (j Joiner) Redeem(ctx context.Context, t Ticket, now time.Time) (*Joined, error) {
508		if t.Expired(now) {
509			return nil, ErrExpired
510		}
511		rep, err := j.exchange(ctx, t.Host, Request{Kind: KindRedeem, Project: t.Project, Secret: t.Secret, Name: j.Name})
512		if err != nil {
513			return nil, err
514		}
515		return j.verify(rep, t.Host, &t.Project, t.Person)
516	}
517	
518	// Ask asks the connected host to let this device join, and waits for a person
519	// of the project to answer. The project is not known in advance, so it is
520	// only checked to be coherent: the host's own genesis certifies it, and the
521	// person who accepted compared fingerprints.
522	func (j Joiner) Ask(ctx context.Context, host transport.PeerID) (*Joined, error) {
523		rep, err := j.exchange(ctx, host, Request{Kind: KindAsk, Name: j.Name})
524		if err != nil {
525			return nil, err
526		}
527		return j.verify(rep, host, nil, nil)
528	}
529	
530	func (j Joiner) exchange(ctx context.Context, host transport.PeerID, req Request) (Reply, error) {
531		b, err := j.Lobby.AskLobby(ctx, host, req.Encode())
532		if err != nil {
533			return Reply{}, fmt.Errorf("invite: asking %s: %w", host, err)
534		}
535		rep, err := DecodeReply(b)
536		if err != nil {
537			return Reply{}, err
538		}
539		if rep.Kind == ReplyRefused {
540			return Reply{}, &RefusedError{Reason: rep.Reason}
541		}
542		return rep, nil
543	}
544	
545	// verify checks a Welcome and builds the member list from it.
546	func (j Joiner) verify(rep Reply, host transport.PeerID, project *trust.ProjectID, person *trust.Hash) (*Joined, error) {
547		if rep.Kind != ReplyWelcome {
548			return nil, fmt.Errorf("%w: unexpected reply", ErrMalformed)
549		}
550		hostKey, err := j.KeyOf(host)
551		if err != nil {
552			return nil, fmt.Errorf("invite: host key: %w", err)
553		}
554		if err := identity.ValidatePublicKey(hostKey); err != nil {
555			return nil, err
556		}
557		i := slices.IndexFunc(rep.Ops, isGenesis)
558		if i < 0 {
559			return nil, fmt.Errorf("%w: no genesis", ErrBadProject)
560		}
561		genesis := rep.Ops[i]
562		id := trust.ProjectID(genesis.Hash())
563		if project != nil && id != *project {
564			return nil, fmt.Errorf("%w: another project", ErrBadProject)
565		}
566		list := trust.New(id)
567		if _, err := list.ApplyAll(rep.Ops); err != nil {
568			return nil, fmt.Errorf("%w: %w", ErrBadProject, err)
569		}
570		switch {
571		case list.Pending() > 0 || list.Len() != len(rep.Ops):
572			return nil, fmt.Errorf("%w: incomplete or repeated ops", ErrBadProject)
573		case rep.RootURL != genesis.RootURL:
574			return nil, fmt.Errorf("%w: root url", ErrBadProject)
575		case list.Role(hostKey) != trust.RoleAdmin:
576			return nil, fmt.Errorf("%w: the host is not an admin", ErrBadProject)
577		case list.Role(j.Self) == 0:
578			return nil, fmt.Errorf("%w: this device is not a member", ErrBadProject)
579		}
580		if person != nil {
581			ok := slices.ContainsFunc(list.Members(), func(m trust.Member) bool {
582				return m.Person == *person && string(m.Pub) == string(j.Self)
583			})
584			if !ok {
585				return nil, fmt.Errorf("%w: wrong person", ErrBadProject)
586			}
587		}
588		return &Joined{List: list, Host: host, RootURL: genesis.RootURL}, nil
589	}
```


---

## Excerpt: internal/app/invites.go, lines 200,216 (main 018ecbc, before IV1)

```go
200	// openForJoin lets the device it contacts connect, until the returned function
201	// is called. The window also ends by itself after joinWindow.
202	func (inv *invites) openForJoin() (closeWindow func()) {
203		inv.mu.Lock()
204		inv.joins++
205		inv.joinUntil = inv.now().Add(joinWindow)
206		inv.node.SetOpen(inv.windowLocked())
207		inv.mu.Unlock()
208		return func() {
209			inv.mu.Lock()
210			defer inv.mu.Unlock()
211			if inv.joins--; inv.joins == 0 {
212				inv.joinUntil = time.Time{}
213			}
214			inv.node.SetOpen(inv.windowLocked())
215		}
216	}
```


---

## Excerpt: internal/app/invites.go, lines 332,398 (main 018ecbc, before IV1)

```go
332	// join redeems the ticket and holds the project it leads to.
333	func (inv *invites) join(ctx context.Context, codeOrText string) (JoinResult, error) {
334		if inv.ctx.Err() != nil {
335			return JoinResult{}, errLeaving // stopped (see [invites.stop])
336		}
337		t, err := inv.ticket(ctx, codeOrText)
338		if err != nil {
339			return JoinResult{}, err
340		}
341		inv.joining.Lock()
342		defer inv.joining.Unlock()
343		switch {
344		case inv.ctx.Err() != nil:
345			return JoinResult{}, errLeaving
346		case t.Host == inv.node.Local():
347			return JoinResult{}, fmt.Errorf("%w: this is your own invitation", invite.ErrMalformed)
348		case t.Expired(inv.now()):
349			return JoinResult{}, invite.ErrExpired
350		}
351		ctx, cancel := context.WithTimeout(ctx, redeemTimeout)
352		defer cancel()
353		return inv.enter(ctx, t.Host, t.Addrs, func(ctx context.Context) (*invite.Joined, error) {
354			return inv.joiner(identity.MachineName()).Redeem(ctx, t, inv.now())
355		})
356	}
357	
358	// ask asks the nearby device peer, which is visible, to let this one join,
359	// and waits for a person to answer.
360	func (inv *invites) ask(ctx context.Context, peer transport.PeerID, name string) (JoinResult, error) {
361		nearby := inv.node.Nearby()
362		i := slices.IndexFunc(nearby, func(n p2p.Nearby) bool { return n.ID == peer })
363		if i < 0 {
364			return JoinResult{}, errors.New("join: this device is not nearby anymore")
365		}
366		addrs := nearby[i].Addrs
367		inv.joining.Lock()
368		defer inv.joining.Unlock()
369		ctx, cancel := context.WithTimeout(ctx, invite.AskTimeout+redeemTimeout)
370		defer cancel()
371		return inv.enter(ctx, peer, addrs, func(ctx context.Context) (*invite.Joined, error) {
372			return inv.joiner(cmp.Or(identity.CleanName(name), identity.MachineName())).Ask(ctx, peer)
373		})
374	}
375	
376	// enter connects to host, which this device lets in meanwhile, has it admit
377	// this device with admit and holds the project it joined ([invites.hold]). The
378	// connection is dropped if that fails. The caller holds inv.joining.
379	func (inv *invites) enter(ctx context.Context, host transport.PeerID, addrs []string, admit func(context.Context) (*invite.Joined, error)) (JoinResult, error) {
380		if err := inv.chg.leaving(); err != nil {
381			return JoinResult{}, err // a request started while this one waited its turn (rule N-13)
382		}
383		defer inv.openForJoin()()
384		if err := inv.node.Connect(ctx, host, addrs); err != nil {
385			return JoinResult{}, fmt.Errorf("join: %w", err)
386		}
387		joined, err := admit(ctx)
388		if err != nil {
389			inv.node.Drop(host)
390			return JoinResult{}, fmt.Errorf("join: %w", err)
391		}
392		res, err := inv.hold(joined, addrs)
393		if err != nil {
394			inv.node.Drop(host)
395			return JoinResult{}, err
396		}
397		return res, nil
398	}
```


---

## Excerpt: internal/transport/p2p/lobby.go, lines 49,111 (main 018ecbc, before IV1)

```go
49	
50	// handleLobbyStream serves one lobby stream.
51	func (n *Node) handleLobbyStream(s network.Stream) {
52		n.mu.Lock()
53		if n.closed {
54			n.mu.Unlock()
55			_ = s.Reset()
56			return
57		}
58		n.wg.Add(1)
59		n.mu.Unlock()
60		defer n.wg.Done()
61	
62		p := s.Conn().RemotePeer()
63		name, ok := peerName(p)
64		h := n.lobby.Load()
65		if !ok || h == nil || !n.admitted(p) {
66			_ = s.Reset()
67			return
68		}
69		_ = s.SetReadDeadline(time.Now().Add(lobbyReadTimeout))
70		req, err := frame.Read(s, MaxLobbyRequest)
71		if err != nil {
72			_ = s.Reset()
73			return
74		}
75		ctx, cancel := context.WithTimeout(n.ctx, lobbyHandleTimeout)
76		defer cancel()
77		resp, ok := (*h)(ctx, name, req)
78		if !ok || len(resp) > MaxLobbyResponse {
79			_ = s.Reset()
80			return
81		}
82		_ = s.SetWriteDeadline(time.Now().Add(writeTimeout))
83		if err := frame.Write(s, resp); err != nil {
84			_ = s.Reset()
85			return
86		}
87		_ = s.Close()
88	}
89	
90	// AskLobby sends req to the lobby of peer to, which must be connected (see
91	// [Node.Connect]), and returns its response. Canceling ctx abandons the
92	// request. It fails if the peer does not answer: it has no lobby handler, or
93	// its handler gave no answer.
94	func (n *Node) AskLobby(ctx context.Context, to transport.PeerID, req []byte) ([]byte, error) {
95		id, ok := parseID(to)
96		if !ok {
97			return nil, fmt.Errorf("p2p: lobby: %q is not a peer id", to)
98		}
99		if len(req) > MaxLobbyRequest {
100			return nil, transport.ErrFrameTooLarge
101		}
102		if n.isClosed() {
103			return nil, transport.ErrClosed
104		}
105		sctx := network.WithAllowLimitedConn(ctx, "inkwell lobby")
106		sctx = network.WithNoDial(sctx, "the peer is connected")
107		s, err := n.h.NewStream(sctx, id, ProtocolLobby)
108		if err != nil {
109			return nil, fmt.Errorf("p2p: lobby: open stream to %s: %w", to, err)
110		}
111		return exchangeLobby(ctx, s, to, req)
```


---

## Excerpt: internal/transport/p2p/node.go, lines 761,823 (main 018ecbc, before IV1)

```go
761	// admitted reports whether p may connect: Options.Admit accepts it, or the
762	// window opened by [Node.SetOpen] is open.
763	func (n *Node) admitted(p peer.ID) bool {
764		name, ok := peerName(p)
765		if !ok {
766			return false
767		}
768		if n.isHeld(p) {
769			return false
770		}
771		return n.opts.Admit == nil || n.opts.Admit(name) || n.isOpen()
772	}
773	
774	// isOpen reports whether the stranger window is open.
775	func (n *Node) isOpen() bool {
776		n.mu.Lock()
777		defer n.mu.Unlock()
778		return time.Now().Before(n.openUntil)
779	}
780	
781	// SetOpen lets in any authenticated peer, member or not, until the given time,
782	// instead of only the peers [Options.Admit] accepts: the invitation of a new
783	// person needs a stranger to connect and speak to the lobby (see
784	// [Node.HandleLobby]). A zero or past time closes the window, replacing any
785	// earlier one. When it closes, the connections of the peers that
786	// Options.Admit does not accept are closed. Without Options.Admit every peer
787	// is admitted already and the window has no effect.
788	func (n *Node) SetOpen(until time.Time) {
789		n.mu.Lock()
790		if n.closed {
791			n.mu.Unlock()
792			return
793		}
794		if n.openTimer != nil {
795			n.openTimer.Stop()
796			n.openTimer = nil
797		}
798		n.openUntil = until
799		if d := time.Until(until); d > 0 {
800			n.openTimer = time.AfterFunc(d, n.sweep)
801			n.mu.Unlock()
802			return
803		}
804		n.mu.Unlock()
805		n.sweep()
806	}
807	
808	// sweep closes the connections of the peers that are no longer admitted.
809	func (n *Node) sweep() {
810		n.mu.Lock()
811		if n.closed {
812			n.mu.Unlock()
813			return
814		}
815		n.wg.Add(1)
816		n.mu.Unlock()
817		defer n.wg.Done()
818		for _, p := range n.h.Network().Peers() {
819			if _, relay := n.relays[p]; !relay && !n.admitted(p) {
820				_ = n.h.Network().ClosePeer(p)
821			}
822		}
823	}
```


---

## Excerpt: protocol/invite/lobby.go, lines 96,140 (main 018ecbc, before IV1)

```go
96	// ReplyKind says what a [Reply] is.
97	type ReplyKind byte
98	
99	// The replies of a host.
100	const (
101		// ReplyHello tells who the host is.
102		ReplyHello ReplyKind = iota + 1
103		// ReplyWelcome admits the requester and gives it the project.
104		ReplyWelcome
105		// ReplyRefused says no, for one [Reason].
106		ReplyRefused
107	)
108	
109	// Reason tells why a request was refused. It is deliberately coarse: a ticket
110	// that is wrong, used, expired or for another project is always [ReasonInvalid].
111	type Reason byte
112	
113	// The reasons of a [ReplyRefused].
114	const (
115		// ReasonInvalid: the ticket cannot be used.
116		ReasonInvalid Reason = iota + 1
117		// ReasonDeclined: a person of the project said no, or did not answer.
118		ReasonDeclined
119		// ReasonBusy: too many requests are waiting.
120		ReasonBusy
121		// ReasonFailed: the host could not admit the requester.
122		ReasonFailed
123		// ReasonTooLarge: the member list is too large to send.
124		ReasonTooLarge
125	)
126	
127	// Reply is a message from a host to a would-be member.
128	type Reply struct {
129		// Machine and Title describe the host; Hello. They come from another
130		// machine: show them through identity.CleanName.
131		Machine string
132		Title   string
133		// RootURL and Ops are the project; Welcome. Ops are in application order.
134		RootURL string
135		Ops     []trust.Op
136		// Kind says what the reply is.
137		Kind ReplyKind
138		// Reason is set for Refused.
139		Reason Reason
140	}
```
