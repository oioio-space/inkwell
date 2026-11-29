# IV1 — cross-family code review bundle (after the smoke, before the merge)

Block IV1 (tier complete): the lobby's admission is repeatable by the admitted device, a refusal changes nothing, a
request ends with its reply. Base `main` 7b1e34f; the diff below is the working tree of step 2 (code and tests; the
generated vectors `protocol/vectors/invite.json` and the TLA+ files are left out, they are step 1's and frozen).
Results on this tree: every criterion of `gates/IV1.toml` passes (netsim 12/12 strict); mutation of `protocol/invite`
94.38 %, five survivors argued equivalent (below); the out-of-tree NS8 witness passes 10/10 with `-race`.

## Questions (answer each, then list any other finding with file:line and severity)

1. **Idempotence keyed by the device key.** `internal/invite/flow.go` `decide`: a member's request (IV-2) gets the
   Welcome of the current list and signs nothing, whatever secret it presents. Is the authenticated key (via `KeyOf`,
   the PeerID bound by Noise/TLS) the right and only key? Any path where a non-member reaches the member branch?
2. **Replay and double admission.** Can two requests (same device, or two devices with one secret) ever both sign an
   Add? Consider the admission lock (`lock`, a one-token channel), the ticket peek then `consume` after `Issue`, and
   `Cancel` or expiry racing them.
3. **The size cap.** `Fits` (current Welcome + 4 + `MaxOpSize` ≤ 262 144) and `FitsNow`, the skip of the encoding for
   a stranger's Redeem without a ticket, and the guard in `reply` against outside growth. Can an oversize Welcome be
   sent, or an Add signed whose Welcome then cannot be sent?
4. **Retry timing.** `internal/app/invites.go` `attempts`: 2, 4, 8 s, 4 attempts, each starting within 30 s / 150 s of
   the first send and waiting its own deadline; a failed reconnection left to the next attempt. Does it match IV-5 and
   IV-7 exactly, and can the join window (`untilClosed` while `joins > 0`) outlive the request?
5. **Supersede.** `lock` keeps the newest request number per key; an older one that wins the lock afterwards releases
   it and gets no answer. Is « not yet started deciding » honoured, and can a superseded request still sign?
6. **The 10 s decision.** `D_dec` is checked before `Issue` (`Elapsed`) and inside it (`ErrLate` from
   `Wiring.IssueIf`, on the wiring goroutine, before the signature). Is a late commit impossible, and is Failed the
   only answer then?
7. **Purity of the protocol module.** `protocol/invite/decide.go`: no I/O, no clock, nothing from inkwell. Is any rule
   left in `internal/invite` that should be in `Decide` or `NextAttempt`?
8. **Equivalence arguments.** Are the five mutation survivors below really equivalent (same verdict on every input)?
9. **J-2 behaviour change.** After « Annuler », the same invitation text now works again for the same device (it is a
   member, IV-2); `TestJoinCancelledInvitationIsUsed` was changed accordingly. Is that safe and coherent with the
   page's « Invitation annulée… demandez une nouvelle invitation »?
10. **IV-8.** The 2 s spacing counts only the Welcomes a member asks again; an admission's own Welcome is not counted
    (it comes once per admission, and the frozen NS8 witness retries at once). Does that keep the bound's purpose
    (128 KiB/s per Byzantine member) and open no amplification?

## Existing tests changed

- `internal/invite/helpers_test.go`: `HostConfig.Issue` takes the deadline `before` (IV-3); the helper honours it on
  the test clock and gains `beforeIssue` and `issued` hooks.
- `internal/app/join_test.go` `TestJoinCancelledInvitationIsUsed`: it asserted that the same text after « Annuler »
  is refused as Invalid (the ticket taken before the admission, today's code). Under IV-2 the device is a member and
  gets the Welcome again with nothing signed; the test asserts that, and that another device is refused (at the
  connection: the spent ticket closed the host's window).

## Mutation survivors of protocol/invite, argued equivalent
| Survivor | Mutant | Why equivalent |
|---|---|---|
| `lobby.go:74` `len(b) > MaxRequest` → `>=` | refuses a request of exactly 4096 bytes as too long | the longest valid request is a Redeem of 1 + 32 + 16 + 1 + 255 = 305 bytes: a 4096-byte input is refused by the decoder anyway, with `ErrMalformed` in both |
| `lobby.go:215` `len(s) > maxFieldLen` → `>=` | cuts a 255-byte string to 255 bytes | `s[:255]` of a 255-byte valid string is `s` |
| `lobby.go:249` `v > MaxReply` → `>=` | an op length of exactly 262 144 is « length » | after the reply's header fewer than 262 144 bytes remain, so the original's `take` fails « truncated »: `ErrMalformed` in both |
| `lobby.go:250` `r.err == nil` → `!=` | an oversize op length no longer sets the error | it returns 0, so the next op decodes from 0 bytes and `trust.Decode` fails: `DecodeReply` returns `ErrMalformed` in both |
| `ticket.go:123` `len(s) < len(textPrefix)` → `<=` | the bare prefix « inkwell1: » is « not an invitation » | the original decodes an empty body and fails on the version byte, truncated: `ErrMalformed` in both |

## Spec §8.2 (docs/protocol/spec.md, IV-8 as amended at step 2)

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
  de l'hôte. Ce Welcome est soumis à la même borne que tout autre : s'il dépasse 262 144 octets
  (la liste a grandi depuis l'admission), la réponse est `5 TooLarge` et rien ne change (§8.2.6,
  résiduel). Hello n'est pas concerné (servi seulement pendant la fenêtre « visible »).
- **IV-3 (une décision, dans l'ordre ; un refus ne change rien).** L'hôte décide les Redeem et
  les Ask acceptés **un à la fois** (un verrou d'admission pour toutes les demandes), en lisant
  l'état au moment où il décide, dans cet ordre, et s'arrête au premier échec :
  1. le demandeur est-il membre ? → IV-2 : Welcome de la liste actuelle si elle tient dans 262 144
     octets, sinon `5 TooLarge` ;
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
  commencée finit avant que l'appareil abandonne l'essai, tant que la réponse met moins de 10 s
  à arriver. Une réponse plus lente est, pour l'appareil, un échec de transport : il reprend
  (IV-5), ce que IV-2 rend sans effet.

#### 8.2.4 Connexions et débit (IV-6, IV-8)

- **IV-6.** Aucun appareil ne ferme, à la fin de sa fenêtre d'inconnus, la connexion d'un inconnu
  qui porte un **échange de salon en cours** (côté hôte : requête lue, réponse pas encore écrite ;
  côté de celui qui rejoint : requête envoyée, réponse pas encore lue). Il la ferme quand
  l'échange finit. L'échange reste borné : 3 min de traitement chez l'hôte, le délai IV-5 chez
  l'autre.
- **IV-8 (débit).** Un hôte envoie au plus **un Welcome par pair toutes les 2 s** parmi les
  Welcome qu'un membre redemande (IV-2) ; une requête qui en demanderait un plus tôt est
  réinitialisée sans réponse. Le Welcome d'une admission (celui qui suit la signature de l'ajout)
  n'est pas compté : il n'est donné qu'une fois par admission, et la première reprise d'un
  appareil dont ce Welcome s'est perdu, même aussitôt, doit avoir sa réponse. Les reprises IV-5
  (2 s au moins) ne rencontrent pas la borne ; un membre byzantin ne tire ainsi pas plus de
  128 Kio/s de liste d'un hôte par le salon, plus un Welcome par admission qu'un admin a voulue.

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
  coupure qui dure plus que le délai. Un admin peut retirer ce membre (§4). De même, un appareil
  admis dont le Welcome s'est perdu et dont la liste a, entre-temps, dépassé 262 144 octets reçoit
  `5 TooLarge` à sa reprise (IV-2) : il est membre sans pouvoir rejoindre par invitation ; c'est la
  borne de toujours d'une invitation, à lever par un Welcome paginé si elle gêne.
- **Racine.** Le Welcome ne porte que la racine de la genèse (§8.2) : faire énoncer par l'hôte
  une racine que la genèse n'a pas ajouterait une donnée non signée ; la racine signée relève du
  bloc TR1.
- **IV-9 (compatibilité).** Le format ne change pas et `/inkwell/lobby/1.0.0` garde son
  identifiant : IV-1 à IV-8 ne changent que des décisions. Un appareil qui rejoint sans IV-5
  devant un hôte IV1 : comme avant, sans reprise. Un appareil IV1 devant un hôte sans IV-2 : sa
  reprise après un Welcome perdu reçoit `1 Invalid`, comme avant IV1, et la personne voit
  « invitation non valable » ; son Ask de reprise hors de la fenêtre n'a pas de réponse (reprises
  IV-5, puis « connexion perdue »).


## The diff

```diff
diff --git a/docs/adr/0046-idempotent-lobby-admission.md b/docs/adr/0046-idempotent-lobby-admission.md
index 7d63ba8..4b39bb3 100644
--- a/docs/adr/0046-idempotent-lobby-admission.md
+++ b/docs/adr/0046-idempotent-lobby-admission.md
@@ -1,5 +1,5 @@
 ---
-status: proposed
+status: accepted
 date: 2026-11-28
 decision-makers: [Mathieu]
 ---
@@ -73,7 +73,7 @@ at a time, in a fixed order, the ticket consumed with the signature. A decision
 device's newer request supersedes its undecided older one. An Ask ends with its window, its timer and its stream
 (IV-4). A received request ends with its reply: neither window's end nor the joiner's deadline cuts it (IV-6, IV-7).
 Each attempt's deadline covers the host's read (10 s), `T_ask` and `D_dec`.
-One Welcome per peer every 2 s (IV-8). No wire change (IV-9).
+One Welcome per peer every 2 s among the Welcomes a member asks again (IV-8); an admission's own Welcome is not counted, since it comes once per admission and a retry right after its loss must not go unanswered. No wire change (IV-9).
 
 Option A gives exactly-once *effect* from at-least-once *delivery*, the property TLS 1.3 asks of anything that may be
 replayed: clients « MUST only send early data which they deem safe to be replayed », and the retry attack « MUST be
diff --git a/docs/adr/README.md b/docs/adr/README.md
index ee4f625..5e9a044 100644
--- a/docs/adr/README.md
+++ b/docs/adr/README.md
@@ -41,4 +41,4 @@ connaître la raison — pas pour le reste. Modèle : [`template.md`](template.m
 | [0037](0037-single-instance.md) | One Inkwell per profile: a kernel lock and a private local socket, not Wails' single instance | acceptée |
 | [0038](0038-paired-performance.md) | Performance criteria are paired and interleaved, and judged as non-inferiority bounds | acceptée |
 | [0042](0042-sandbox-memory-scope-and-no-core-helper.md) | The sandboxed sidecar gets its memory limit from a transient systemd user scope, and never reaches a crash helper | acceptée |
-| [0046](0046-idempotent-lobby-admission.md) | A lobby admission is idempotent for the admitted device, and the joiner retries a request lost in transport (block IV1) | proposée |
+| [0046](0046-idempotent-lobby-admission.md) | A lobby admission is idempotent for the admitted device, and the joiner retries a request lost in transport (block IV1) | acceptée |
diff --git a/docs/plans/2026-11-28-iv1-invitation.md b/docs/plans/2026-11-28-iv1-invitation.md
index 6754842..7415554 100644
--- a/docs/plans/2026-11-28-iv1-invitation.md
+++ b/docs/plans/2026-11-28-iv1-invitation.md
@@ -89,7 +89,7 @@ PeerID). It is durable by construction, so the idempotence costs neither state n
 | IV-5 | the joiner reconnects and resends after a transport failure: 2, 4, 8 s, 4 attempts, each starting within 30 s or 150 s of the first send and waiting its own deadline | `CommittedJoins`, `JoinEnds` (MI3, MI13) | `lobby-retry-*` | `TestJoinRetriesAfterLostWelcome` (real nodes) |
 | IV-6 | no window's end closes a connection carrying a lobby exchange in progress | `HeardNotClosed` (MI11) | — | `TestSweepSparesLobbyExchange` |
 | IV-7 | the joiner's window lasts until its request ends; its Ask deadline is `T_ask` + 30 s from the first send | `HeardNotClosed`, `CommittedJoins` (MI9, MI10, MI12) | — | `TestJoinWindowLastsTheRequest` (D2) |
-| IV-8 | one Welcome per peer every 2 s | — (time bound) | `lobby-redeem-member-welcome-*` | `TestWelcomeRate` |
+| IV-8 | one Welcome per peer every 2 s, among the Welcomes a member asks again (an admission's own is given once, and a retry right after its loss is answered; amended at step 2) | — (time bound) | `lobby-redeem-member-welcome-*` | `TestWelcomeRate` |
 | IV-9 | no wire change; old and new peers interoperate as before | — | the existing `lobby.json` unchanged | the existing lobby tests |
 
 Spec §16's « salon » row is pinned by `protocol/limits_test.go` to the constants of `protocol/limits.go`. So it
diff --git a/docs/protocol/CHANGES.md b/docs/protocol/CHANGES.md
index 8e5573c..73ad00f 100644
--- a/docs/protocol/CHANGES.md
+++ b/docs/protocol/CHANGES.md
@@ -653,3 +653,4 @@ décision : [ADR 0046](../adr/0046-idempotent-lobby-admission.md).
 | Compatibilité | aucun changement de format, `/inkwell/lobby/1.0.0` gardé (IV-9) | §8.2.6 |
 | Racine dans le Welcome (F1 de PC1b) | **non retenu** : le Welcome garde la racine de la genèse ; une racine énoncée par l'hôte serait une donnée non signée ; la racine signée relève de TR1 | §8.2, §8.2.6 |
 | Preuves | modèle `Invitation` (S1-S8, L1-L3 ; mutants MI1-MI19 ; dix témoins) ; vecteurs `invite.json` (45 cas `lobby_decide`, `lobby_retry`, proposés) ; revue DeepSeek V4 Pro (`gates/IV1/SPEC-REVIEW.md`, `gates/IV1/REVIEW.md`) | §8.2, `tla/Invitation.tla`, `protocol/vectors/invite.json` |
+| IV-8 compté sur tous les Welcome : la reprise immédiate d'un appareil dont le Welcome d'admission s'est perdu n'aurait pas de réponse (témoin NS8) | la borne de 2 s ne vaut que pour les Welcome qu'un membre redemande (IV-2) ; le Welcome d'une admission, donné une fois, n'est pas compté (étape 2) | §8.2.4 |
diff --git a/docs/protocol/spec.md b/docs/protocol/spec.md
index 0c7bb35..8cd9a2e 100644
--- a/docs/protocol/spec.md
+++ b/docs/protocol/spec.md
@@ -1219,10 +1219,13 @@ du demandeur est celle que la connexion authentifie (§17) ; rien d'autre ne l'i
   côté de celui qui rejoint : requête envoyée, réponse pas encore lue). Il la ferme quand
   l'échange finit. L'échange reste borné : 3 min de traitement chez l'hôte, le délai IV-5 chez
   l'autre.
-- **IV-8 (débit).** Un hôte envoie au plus **un Welcome par pair toutes les 2 s** ; une requête
-  qui en demanderait un plus tôt est réinitialisée sans réponse. Les reprises IV-5 (2 s au
-  moins) ne la rencontrent jamais ; un membre byzantin ne tire ainsi pas plus de 128 Kio/s de
-  liste d'un hôte par le salon.
+- **IV-8 (débit).** Un hôte envoie au plus **un Welcome par pair toutes les 2 s** parmi les
+  Welcome qu'un membre redemande (IV-2) ; une requête qui en demanderait un plus tôt est
+  réinitialisée sans réponse. Le Welcome d'une admission (celui qui suit la signature de l'ajout)
+  n'est pas compté : il n'est donné qu'une fois par admission, et la première reprise d'un
+  appareil dont ce Welcome s'est perdu, même aussitôt, doit avoir sa réponse. Les reprises IV-5
+  (2 s au moins) ne rencontrent pas la borne ; un membre byzantin ne tire ainsi pas plus de
+  128 Kio/s de liste d'un hôte par le salon, plus un Welcome par admission qu'un admin a voulue.
 
 #### 8.2.5 Machines à états
 
@@ -2561,7 +2564,7 @@ de `protocol` ; un test par ligne vérifie la borne, la borne + 1 et la reprise.
 | accusé de session sync (§8.7) | 1 octet `0x01` ; ouverture et accusé en 15 s ; écriture de l'accusé en 15 s | par flux | refus, violation ou délai : flux réinitialisé, sa connexion fermée, elle seule (P-16), aucun événement | autre connexion utilisable (P-17), ou nouvelle connexion |
 | connexion supplantée (§8.7.4, P-15) | preuve de vie : un ping de 32 o (`/ipfs/ping/1.0.0`) sur chaque connexion plus ancienne, au plus une preuve en cours par connexion ; réponse attendue en 5 s (`T_vie`, deux fois l'aller-retour « mauvais » de §8.5.7) | par connexion | sans preuve : fermée à l'accusé d'un flux sync sur une connexion plus récente, jamais la plus récente ni la seule ; ses flux finissent comme perdus avec elle, sans `ClosePeer` ni événement | nouvelle connexion |
 | trame vrac | 1 065 005 o | — | violation | Tenu |
-| salon | requête 4096 o / 10 s ; réponse 262 144 o ; traitement 3 min | — | flux fermé | nouvelle requête |
+| salon | requête 4096 o / 10 s ; réponse 262 144 o ; traitement 3 min ; décision signée en 10 s au plus ; Ask : réponse en 120 s ; un Welcome par pair toutes les 2 s ; reprise : 4 essais, après 2, 4 puis 8 s, dans 30 s (Redeem) ou 150 s (Ask) depuis le premier envoi | par pair | flux fermé ; débit : réinitialisé sans réponse | nouvelle requête ; reprise (IV-5) |
 | HELLO | 1024 o ; 10 s | — | GOAWAY | Tenu |
 | file d'entrée REPO d'un pair | 4 Mio et 1024 trames (impl.) | par pair | lecture du flux suspendue | dès que la webview consomme |
 | file d'entrée CONTROL d'un pair | 512 Kio (impl.) | par pair | lecture suspendue **seulement** le temps que l'acteur `Wiring` traite (CPU et disque locaux) ; jamais à cause du réseau ni de la webview — « toujours lu » au sens de §5.1 (a) | immédiate |
diff --git a/gates/IV1/SIMPLIFY.md b/gates/IV1/SIMPLIFY.md
new file mode 100644
index 0000000..a5e8892
--- /dev/null
+++ b/gates/IV1/SIMPLIFY.md
@@ -0,0 +1,56 @@
+# IV1 — /simplify review (step 3)
+
+Diff : 7b1e34f..working tree (worktree `inkwell-iv1`, block IV1, step 2), Go and `scripts/netsim/mutants.toml`.
+Four read-only reviews (reuse, simplification, efficiency, altitude) ran on the whole diff; the findings were deduplicated
+and each was applied or dismissed below. After the fixes the touched packages pass with `-race`, MG1-MG7 are caught
+(anchors of MG3, MG5 and MG7 moved with the code, tuples unchanged) and the out-of-tree NS8 witness passes 10/10.
+
+## Applied
+
+| Finding | Change |
+|---|---|
+| Vector decoding written twice (`protocol/invite/decide_test.go` and `protocol/conformance/invite.go`) | `TestDecideVectors` and `TestRetryVectors` run `invite.json` through `conformance.Reference`, as `protocol/admit` and `protocol/directup` do; one table of names |
+| The first-send time held twice (`join`'s closure and `attempts`) | `attempts` owns it and passes it to the attempt (`admitFunc`) |
+| A failed reconnection decided by a second `NextAttempt` call | the failure is logged and left to the next attempt, which fails in transport at once: `NextAttempt` is the one decider; the reconnection's deadline is the start budget, not a fresh 30 or 150 s |
+| Hand-written timer and `select` in the retry loop | local `sleep(ctx, d)` |
+| The whole member list encoded under the admission lock for a stranger's Redeem without a ticket | the Welcome is encoded only when the size can matter (`Decide` answers Invalid first, IV-3 order, proved by `TestDecideInvariants`); one `welcome()` helper for both encodings |
+| `addAsk` collected the waiting Asks into a slice on each Ask | a plain loop |
+| The close rule of a stranger written twice (`sweep`, end of an exchange) | `Node.closeStranger`, one rule for both (IV-6) |
+| One-byte read buffer allocated per stream | a stack array |
+
+## Dismissed
+
+| Finding | Why |
+|---|---|
+| `Host.waiting` is read only by a test hook | it is the observable of « waits for the admission lock » that `TestNewerRequestSupersedes` needs to order its two requests without sleeping; one int |
+| `invites.lobby` exists for a test | the lossy lobby must wrap the real node after the runtime started; injecting through `newInvites` would mean a second runtime constructor |
+| `Fits`/`FitsNow` could be one size field | the `Situation` mirrors the frozen vectors' context (`fits`, `fits_now`) |
+| Re-exported constants in `internal/invite` | the package forwards the protocol's API to the application (`protocol.go`), as for every other name |
+| A shared `peerCounter` for `connecting` and `lobbying`, a counted window `OpenWhile` on the node | wider refactors of `node.go` and of the `lobbyNode` interface than the block needs; the sentinel window is local to `invites` |
+| The retry loop belongs in `invite.Joiner` | plan §8 puts it in `internal/app` (`enter`), which owns the reconnection |
+| `IssueIf` takes a callback | the deadline is the lobby's clock (`inv.now`), not the trust list's; one user, kept narrow |
+| `welcomed` purge on each Welcome, one lock per peer in `sweep` | bounded by the members answered in 2 s, and by the connected peers; not on a hot path |
+| `pickName` not used by the other decoders of `conformance` | outside the diff |
+| `addsOf` written in two test packages | two packages, three lines |
+
+## Decision taken at step 2 (recorded in `docs/autonomous-decisions.md`)
+
+- IV-8 counts the Welcomes a member asks again (IV-2). An admission's own Welcome is not counted, so a member's first
+  request right after its admission is answered: the frozen NS8 witness retries at once on its fake clock.
+- `TestJoinCancelledInvitationIsUsed` (PC1b, J-2) asserted today's « the same text after « Annuler » is Invalid ». Under
+  IV-2 the same device is a member and gets the Welcome again with nothing signed; the test now asserts that, and that
+  another device is refused.
+
+## mutation protocol/invite
+
+gremlins on `./invite` from `protocol/` (4 workers, coefficient 10, `-count=1`, memcap): before IV1 72.97 % (20 lived).
+After IV1, with the tests of `bounds_test.go` and `decide_test.go`: **94.38 %**, 84 killed, 5 lived, none timed out.
+Each of the 5 survivors is equivalent: the mutated program gives the same verdict on every input.
+
+| Survivor | Mutant | Why equivalent |
+|---|---|---|
+| `lobby.go:74` `len(b) > MaxRequest` → `>=` | refuses a request of exactly 4096 bytes as too long | the longest valid request is a Redeem of 1 + 32 + 16 + 1 + 255 = 305 bytes: a 4096-byte input is refused by the decoder anyway, with `ErrMalformed` in both |
+| `lobby.go:215` `len(s) > maxFieldLen` → `>=` | cuts a 255-byte string to 255 bytes | `s[:255]` of a 255-byte valid string is `s` |
+| `lobby.go:249` `v > MaxReply` → `>=` | an op length of exactly 262 144 is « length » | after the reply's header fewer than 262 144 bytes remain, so the original's `take` fails « truncated »: `ErrMalformed` in both |
+| `lobby.go:250` `r.err == nil` → `!=` | an oversize op length no longer sets the error | it returns 0, so the next op decodes from 0 bytes and `trust.Decode` fails: `DecodeReply` returns `ErrMalformed` in both |
+| `ticket.go:123` `len(s) < len(textPrefix)` → `<=` | the bare prefix « inkwell1: » is « not an invitation » | the original decodes an empty body and fails on the version byte, truncated: `ErrMalformed` in both |
diff --git a/internal/app/invites.go b/internal/app/invites.go
index 5b578eb..f708a69 100644
--- a/internal/app/invites.go
+++ b/internal/app/invites.go
@@ -20,11 +20,6 @@ import (
 )
 
 const (
-	// joinWindow bounds how long this device lets a stranger connect while it
-	// joins: the host it contacts is a stranger to it until it is admitted.
-	joinWindow = 2 * time.Minute
-	// redeemTimeout bounds redeeming a ticket, from the connection to the Welcome.
-	redeemTimeout = 30 * time.Second
 	// codeSetupTimeout bounds how long Invite waits for a Wormhole code.
 	codeSetupTimeout = 8 * time.Second
 	// fetchTimeout bounds how long Join waits for a ticket behind a code.
@@ -106,7 +101,9 @@ type JoinRequest struct {
 // changes: a join into another one is held, then written while the runtime
 // closes (see [invites.hold]).
 type invites struct {
-	node    lobbyNode
+	node lobbyNode
+	// lobby is how a join talks to its host: node, but a test may put a lossy one in its place before a join.
+	lobby   invite.Lobby
 	wiring  *Wiring
 	dev     *identity.Device
 	carrier carrier
@@ -140,7 +137,7 @@ type invites struct {
 func newInvites(ctx context.Context, node lobbyNode, w *Wiring, dev *identity.Device, list *trust.List, store *opStore, c carrier, log *slog.Logger) *invites {
 	ctx, cancel := context.WithCancel(ctx)
 	inv := &invites{
-		node: node, wiring: w, dev: dev, carrier: c, log: log,
+		node: node, lobby: node, wiring: w, dev: dev, carrier: c, log: log,
 		ctx: ctx, cancel: cancel, now: time.Now, store: store, list: list,
 		machine: identity.MachineName(),
 	}
@@ -152,7 +149,7 @@ func newInvites(ctx context.Context, node lobbyNode, w *Wiring, dev *identity.De
 func (inv *invites) newHost(list *trust.List) *invite.Host {
 	return invite.NewHost(invite.HostConfig{
 		List:    list,
-		Issue:   inv.wiring.IssueWith,
+		Issue:   inv.issueBefore,
 		KeyOf:   p2p.KeyFromID,
 		Addrs:   inv.addrs,
 		OnOpen:  inv.hostOpen,
@@ -164,6 +161,16 @@ func (inv *invites) newHost(list *trust.List) *invite.Host {
 	})
 }
 
+// issueBefore signs and sends tmpl unless the time is at or past before when the wiring's turn comes (rule IV-3).
+func (inv *invites) issueBefore(tmpl trust.Op, before time.Time) (trust.Op, error) {
+	return inv.wiring.IssueIf(tmpl, func() error {
+		if !inv.now().Before(before) {
+			return invite.ErrLate
+		}
+		return nil
+	})
+}
+
 func (inv *invites) currentHost() *invite.Host {
 	inv.mu.Lock()
 	defer inv.mu.Unlock()
@@ -197,12 +204,17 @@ func (inv *invites) windowLocked() time.Time {
 	return inv.joinUntil
 }
 
+// untilClosed is the end of a window that lasts until it is closed: the join's
+// own deadlines bound it (rule IV-7).
+var untilClosed = time.Unix(1<<40, 0)
+
 // openForJoin lets the device it contacts connect, until the returned function
-// is called. The window also ends by itself after joinWindow.
+// is called (rule IV-7): never for a fixed time counted before the request,
+// which would close the host's connection while it still decides.
 func (inv *invites) openForJoin() (closeWindow func()) {
 	inv.mu.Lock()
 	inv.joins++
-	inv.joinUntil = inv.now().Add(joinWindow)
+	inv.joinUntil = untilClosed
 	inv.node.SetOpen(inv.windowLocked())
 	inv.mu.Unlock()
 	return func() {
@@ -348,10 +360,8 @@ func (inv *invites) join(ctx context.Context, codeOrText string) (JoinResult, er
 	case t.Expired(inv.now()):
 		return JoinResult{}, invite.ErrExpired
 	}
-	ctx, cancel := context.WithTimeout(ctx, redeemTimeout)
-	defer cancel()
-	return inv.enter(ctx, t.Host, t.Addrs, func(ctx context.Context) (*invite.Joined, error) {
-		return inv.joiner(identity.MachineName()).Redeem(ctx, t, inv.now())
+	return inv.enter(ctx, t.Host, t.Addrs, invite.KindRedeem, func(ctx context.Context, first time.Time) (*invite.Joined, error) {
+		return inv.joiner(identity.MachineName()).Redeem(ctx, t, first) // a retry resends the first request (IV-5)
 	})
 }
 
@@ -366,17 +376,18 @@ func (inv *invites) ask(ctx context.Context, peer transport.PeerID, name string)
 	addrs := nearby[i].Addrs
 	inv.joining.Lock()
 	defer inv.joining.Unlock()
-	ctx, cancel := context.WithTimeout(ctx, invite.AskTimeout+redeemTimeout)
-	defer cancel()
-	return inv.enter(ctx, peer, addrs, func(ctx context.Context) (*invite.Joined, error) {
+	return inv.enter(ctx, peer, addrs, invite.KindAsk, func(ctx context.Context, _ time.Time) (*invite.Joined, error) {
 		return inv.joiner(cmp.Or(identity.CleanName(name), identity.MachineName())).Ask(ctx, peer)
 	})
 }
 
-// enter connects to host, which this device lets in meanwhile, has it admit
-// this device with admit and holds the project it joined ([invites.hold]). The
+// enter connects to host, which this device lets in until it returns (rule
+// IV-7), has it admit this device with admit, a request of kind, and holds the
+// project it joined ([invites.hold]). After a transport failure it reconnects
+// and sends the request again, as [invite.NextAttempt] says (rule IV-5); each
+// attempt waits for its reply until [invite.Deadline] after its send. The
 // connection is dropped if that fails. The caller holds inv.joining.
-func (inv *invites) enter(ctx context.Context, host transport.PeerID, addrs []string, admit func(context.Context) (*invite.Joined, error)) (JoinResult, error) {
+func (inv *invites) enter(ctx context.Context, host transport.PeerID, addrs []string, kind invite.RequestKind, admit admitFunc) (JoinResult, error) {
 	if err := inv.chg.leaving(); err != nil {
 		return JoinResult{}, err // a request started while this one waited its turn (rule N-13)
 	}
@@ -384,7 +395,7 @@ func (inv *invites) enter(ctx context.Context, host transport.PeerID, addrs []st
 	if err := inv.node.Connect(ctx, host, addrs); err != nil {
 		return JoinResult{}, fmt.Errorf("join: %w", err)
 	}
-	joined, err := admit(ctx)
+	joined, err := inv.attempts(ctx, host, addrs, kind, admit)
 	if err != nil {
 		inv.node.Drop(host)
 		return JoinResult{}, fmt.Errorf("join: %w", err)
@@ -397,8 +408,68 @@ func (inv *invites) enter(ctx context.Context, host transport.PeerID, addrs []st
 	return res, nil
 }
 
+// admitFunc sends one attempt of a join's request; first is the time of its first send.
+type admitFunc func(ctx context.Context, first time.Time) (*invite.Joined, error)
+
+// attempts sends the request of admit to the connected host, and again after each transport failure, by
+// [invite.NextAttempt] (rule IV-5). The start budget counts from the first send; the connection before it is not
+// counted. A failed reconnection is left to the next attempt, which then fails in transport at once.
+func (inv *invites) attempts(ctx context.Context, host transport.PeerID, addrs []string, kind invite.RequestKind, admit admitFunc) (*invite.Joined, error) {
+	first := inv.now()
+	for n := 1; ; n++ {
+		actx, cancel := context.WithTimeout(ctx, invite.Deadline(kind)) // this attempt's own deadline (IV-7)
+		joined, err := admit(actx, first)
+		cancel()
+		if ctx.Err() != nil {
+			return nil, ctx.Err() // the person cancelled
+		}
+		next := invite.NextAttempt(kind, resultOf(err), n, inv.now().Sub(first))
+		switch next.Action {
+		case invite.ActionDone:
+			return joined, nil
+		case invite.ActionStop:
+			return nil, err
+		}
+		inv.log.Info("join: no answer, trying again", "attempt", n, "after", next.After, "err", err)
+		if err := sleep(ctx, next.After); err != nil {
+			return nil, err
+		}
+		cctx, cancel := context.WithDeadline(ctx, first.Add(invite.Deadline(kind))) // within the start budget
+		if err := inv.node.Connect(cctx, host, addrs); err != nil {                 // the same connection if it still stands
+			inv.log.Info("join: reconnect failed", "err", err)
+		}
+		cancel()
+	}
+}
+
+// sleep waits for d, or until ctx ends.
+func sleep(ctx context.Context, d time.Duration) error {
+	timer := time.NewTimer(d)
+	defer timer.Stop()
+	select {
+	case <-timer.C:
+		return nil
+	case <-ctx.Done():
+		return ctx.Err()
+	}
+}
+
+// resultOf is what an attempt that returned err gave (rule IV-5).
+func resultOf(err error) invite.Result {
+	switch {
+	case err == nil:
+		return invite.ResultWelcome
+	case errors.Is(err, invite.ErrNoAnswer):
+		return invite.ResultTransport
+	}
+	if _, ok := errors.AsType[*invite.RefusedError](err); ok {
+		return invite.ResultRefused
+	}
+	return invite.ResultInvalidReply
+}
+
 func (inv *invites) joiner(name string) invite.Joiner {
-	return invite.Joiner{Lobby: inv.node, KeyOf: p2p.KeyFromID, Name: name, Self: inv.dev.Public()}
+	return invite.Joiner{Lobby: inv.lobby, KeyOf: p2p.KeyFromID, Name: name, Self: inv.dev.Public()}
 }
 
 // refusal returns the key of why this device cannot invite, or "" if it can.
diff --git a/internal/app/join_retry_test.go b/internal/app/join_retry_test.go
new file mode 100644
index 0000000..48d3956
--- /dev/null
+++ b/internal/app/join_retry_test.go
@@ -0,0 +1,156 @@
+package app
+
+import (
+	"context"
+	"errors"
+	"log/slog"
+	"os"
+	"sync"
+	"testing"
+	"testing/synctest"
+	"time"
+
+	"github.com/oioio-space/inkwell/internal/identity"
+	"github.com/oioio-space/inkwell/internal/invite"
+	"github.com/oioio-space/inkwell/internal/transport"
+	"github.com/oioio-space/inkwell/internal/transport/p2p"
+	"github.com/oioio-space/inkwell/internal/trust"
+)
+
+// The joiner's side of block IV1 (spec §8.2.3, rules IV-5 and IV-7).
+
+// lossyLobby closes the connection to the host right after the first reply is read and before it is returned, as a
+// relayed circuit closing would (NS8).
+type lossyLobby struct {
+	node *p2p.Node
+	mu   sync.Mutex
+	lost bool
+}
+
+func (l *lossyLobby) AskLobby(ctx context.Context, to transport.PeerID, req []byte) ([]byte, error) {
+	b, err := l.node.AskLobby(ctx, to, req)
+	l.mu.Lock()
+	defer l.mu.Unlock()
+	if err != nil || l.lost {
+		return b, err
+	}
+	l.lost = true
+	l.node.Hangup(to)
+	return nil, errors.New("connection closed before the Welcome was returned")
+}
+
+// TestJoinRetriesAfterLostWelcome: the joiner whose Welcome was lost reconnects, sends its Redeem again and joins,
+// and the host signed one Add for it.
+func TestJoinRetriesAfterLostWelcome(t *testing.T) {
+	host, _ := startRuntime(t, nil, false)
+	guest, _ := startRuntime(t, nil, false)
+	lossy := &lossyLobby{node: guest.Node}
+	guest.inv.lobby = lossy // before the join: nothing else reads it
+	res, err := guest.Session.Join(t.Context(), invitation(t, host))
+	if err != nil || !res.Restart {
+		t.Fatalf("IV-5 lost Welcome: the join after its Welcome was lost = %+v, %v; want joined", res, err)
+	}
+	lossy.mu.Lock()
+	lost := lossy.lost
+	lossy.mu.Unlock()
+	if !lost {
+		t.Fatal("IV-5 lost Welcome: no reply was lost, the test proves nothing")
+	}
+	adds := 0
+	for _, op := range host.inv.currentList().Since(nil) {
+		if op.Kind == trust.OpAdd && op.Subject.Equal(guest.inv.dev.Public()) {
+			adds++
+		}
+	}
+	if adds != 1 || host.role(guest) != trust.RoleWriter {
+		t.Errorf("IV-5 lost Welcome: the host signed %d Adds for the joiner, role %v; want one, writer", adds, host.role(guest))
+	}
+}
+
+// windowNode is a lobby node that records each window and each lobby attempt. Its first attempt fails at once as a
+// reset stream; the next ones get no answer.
+type windowNode struct {
+	mu       sync.Mutex
+	windows  []openWindow
+	attempts []attempt
+}
+
+type openWindow struct{ at, until time.Time }
+
+type attempt struct{ sent, deadline time.Time }
+
+func (f *windowNode) Local() transport.PeerID { return "joiner" }
+func (f *windowNode) Addrs() []string         { return nil }
+func (f *windowNode) Connect(context.Context, transport.PeerID, []string) error {
+	return nil
+}
+func (f *windowNode) Peers() []transport.PeerID    { return nil }
+func (f *windowNode) HandleLobby(p2p.LobbyHandler) {}
+func (f *windowNode) Nearby() []p2p.Nearby         { return nil }
+func (f *windowNode) Drop(transport.PeerID)        {}
+func (f *windowNode) Hangup(transport.PeerID)      {}
+
+func (f *windowNode) SetOpen(until time.Time) {
+	f.mu.Lock()
+	defer f.mu.Unlock()
+	f.windows = append(f.windows, openWindow{time.Now(), until})
+}
+
+func (f *windowNode) AskLobby(ctx context.Context, _ transport.PeerID, _ []byte) ([]byte, error) {
+	deadline, _ := ctx.Deadline()
+	f.mu.Lock()
+	f.attempts = append(f.attempts, attempt{time.Now(), deadline})
+	first := len(f.attempts) == 1
+	f.mu.Unlock()
+	if first {
+		time.Sleep(time.Second)
+		return nil, errors.New("stream reset")
+	}
+	<-ctx.Done()
+	return nil, ctx.Err()
+}
+
+// TestJoinWindowLastsTheRequest (D2): while an Ask is pending no window ends before it does, the window closes once
+// it returns, and each attempt waits for its own deadline from its send.
+func TestJoinWindowLastsTheRequest(t *testing.T) {
+	synctest.Test(t, func(t *testing.T) {
+		root, err := os.OpenRoot(t.TempDir())
+		if err != nil {
+			t.Fatal(err)
+		}
+		defer func() { _ = root.Close() }()
+		dev, err := identity.LoadOrCreate(root)
+		if err != nil {
+			t.Fatal(err)
+		}
+		node := &windowNode{}
+		inv := &invites{node: node, lobby: node, dev: dev, log: slog.New(slog.DiscardHandler), now: time.Now, chg: &change{}}
+		start := time.Now()
+		_, err = inv.enter(t.Context(), "host", nil, invite.KindAsk, func(ctx context.Context, _ time.Time) (*invite.Joined, error) {
+			return inv.joiner("Zoé").Ask(ctx, "host")
+		})
+		ended := time.Now()
+		if !errors.Is(err, invite.ErrNoAnswer) {
+			t.Fatalf("enter() = %v, want no answer from the host", err)
+		}
+		node.mu.Lock()
+		defer node.mu.Unlock()
+		for _, w := range node.windows[:len(node.windows)-1] {
+			if w.until.Before(ended) {
+				t.Errorf("IV-7 join window: at %v a window was set to end at %v, before the request ended at %v",
+					w.at.Sub(start), w.until.Sub(start), ended.Sub(start))
+			}
+		}
+		if last := node.windows[len(node.windows)-1]; !last.until.IsZero() || last.at.Before(ended) {
+			t.Errorf("IV-7 join window: the last window = %+v, want closed once the request ended", last)
+		}
+		if len(node.attempts) != 2 {
+			t.Fatalf("IV-5: %d attempts, want 2 (the second starts at 3 s, a third would start past 150 s)", len(node.attempts))
+		}
+		for i, a := range node.attempts {
+			if got := a.deadline.Sub(a.sent); got != invite.Deadline(invite.KindAsk) {
+				t.Errorf("IV-7 join window: attempt %d waits %v from its send, want its own deadline %v", i+1, got, invite.Deadline(invite.KindAsk))
+			}
+		}
+	})
+}
diff --git a/internal/app/join_test.go b/internal/app/join_test.go
index f7dd4a1..8532d23 100644
--- a/internal/app/join_test.go
+++ b/internal/app/join_test.go
@@ -674,9 +674,10 @@ func TestFinishJoinConsumesTheDesktopApproval(t *testing.T) {
 	}
 }
 
-// TestJoinCancelledInvitationIsUsed: an invitation is used once. The host takes the ticket before it
-// admits ([invite.Host]), so after « Annuler » the same text is refused as not valid and nothing
-// is held; the page says so and asks for a new one (rule J-2), which works (rule J-4).
+// TestJoinCancelledInvitationIsUsed: an invitation admits one device (rule J-2, IV-1). After « Annuler » the guest is
+// a member of the host's list already (the host admitted it before the Welcome), so the same text gets the Welcome
+// again with nothing more signed (rule IV-2, ADR 0046); another device is refused, and a new invitation from the same
+// person works (rule J-4).
 func TestJoinCancelledInvitationIsUsed(t *testing.T) {
 	host, _ := startRuntime(t, nil, false)
 	guest, _ := startRuntime(t, nil, false)
@@ -685,11 +686,20 @@ func TestJoinCancelledInvitationIsUsed(t *testing.T) {
 		t.Fatalf("J-1 a join into another project answers restart: Join = %+v, %v", res, err)
 	}
 	guest.Session.CancelChange()
-	_, err := guest.Session.Join(t.Context(), text)
-	if refused, ok := errors.AsType[*invite.RefusedError](err); !ok || refused.Reason != invite.ReasonInvalid {
-		t.Errorf("J-2 an invitation is used once: the same text after « Annuler » = %v, want refused as not valid", err)
+	ops := host.inv.currentList().Len()
+	if res, err := guest.Session.Join(t.Context(), text); err != nil || !res.Restart {
+		t.Errorf("IV-2 a member's request gets the Welcome: the same text after « Annuler » = %+v, %v; want the Welcome again", res, err)
 	}
-	if err := guest.Session.FinishJoin(t.Context()); !errors.Is(err, errNoWelcome) {
+	if got := host.inv.currentList().Len(); got != ops {
+		t.Errorf("IV-2 a member's request changes nothing: the host's list went from %d to %d ops", ops, got)
+	}
+	guest.Session.CancelChange()
+	other, _ := startRuntime(t, nil, false)
+	// The spent ticket closed the host's window: another device is not even let in (IV-1 refuses it otherwise).
+	if _, err := other.Session.Join(t.Context(), text); err == nil || host.role(other) != 0 {
+		t.Errorf("J-2 an invitation is used once: the same text from another device = %v, role %v; want refused", err, host.role(other))
+	}
+	if err := other.Session.FinishJoin(t.Context()); !errors.Is(err, errNoWelcome) {
 		t.Errorf("J-2 a refused invitation holds nothing: FinishJoin = %v, want refused", err)
 	}
 	holdJoin(t, guest, host) // a new invitation from the same person works
diff --git a/internal/app/wiring.go b/internal/app/wiring.go
index ceb6e73..95a21d3 100644
--- a/internal/app/wiring.go
+++ b/internal/app/wiring.go
@@ -273,11 +273,21 @@ func (w *Wiring) Issue(k trust.OpKind, subject ed25519.PublicKey, r trust.Role,
 // IssueWith is like [Wiring.Issue] with the fields of the op taken from tmpl
 // (see [trust.List.IssueWith]); it can admit another device of a person.
 func (w *Wiring) IssueWith(tmpl trust.Op) (trust.Op, error) {
+	return w.IssueIf(tmpl, func() error { return nil })
+}
+
+// IssueIf is like [Wiring.IssueWith] once ok, run on the goroutine of the
+// wiring right before the signature, returns nil; otherwise it signs nothing
+// and returns ok's error. The lobby passes its decision deadline (rule IV-3).
+func (w *Wiring) IssueIf(tmpl trust.Op, ok func() error) (trust.Op, error) {
 	var (
 		op  trust.Op
 		err error
 	)
 	if derr := w.do(func() {
+		if err = ok(); err != nil {
+			return
+		}
 		if op, err = w.list().IssueWith(w.signer, tmpl); err != nil {
 			return
 		}
diff --git a/internal/invite/admission_test.go b/internal/invite/admission_test.go
new file mode 100644
index 0000000..efdfe21
--- /dev/null
+++ b/internal/invite/admission_test.go
@@ -0,0 +1,415 @@
+package invite_test
+
+import (
+	"context"
+	"crypto/ed25519"
+	"errors"
+	"strings"
+	"testing"
+	"testing/synctest"
+	"time"
+
+	"github.com/oioio-space/inkwell/internal/identity"
+	"github.com/oioio-space/inkwell/internal/invite"
+	"github.com/oioio-space/inkwell/internal/transport"
+	"github.com/oioio-space/inkwell/internal/trust"
+)
+
+// The repeatable admission of block IV1 (spec §8.2.1-§8.2.4, rules IV-1 to IV-4 and IV-8; ADR 0046). Each test fails
+// with the text of the rule it proves.
+
+// loseFirstReply is a Lobby that loses the first reply after the host produced it, as a circuit closing would.
+type loseFirstReply struct {
+	invite.Lobby
+	lost bool
+}
+
+var errReplyLost = errors.New("connection closed before the Welcome arrived")
+
+func (l *loseFirstReply) AskLobby(ctx context.Context, to transport.PeerID, req []byte) ([]byte, error) {
+	b, err := l.Lobby.AskLobby(ctx, to, req)
+	if err != nil || l.lost {
+		return b, err
+	}
+	l.lost = true
+	return nil, errReplyLost
+}
+
+// admittedThenLost redeems a new ticket as dev, losing its Welcome after the host signed, and returns the ticket, the
+// joiner and the time of the first send.
+func admittedThenLost(t *testing.T, p *project, dev *identity.Device) (invite.Ticket, invite.Joiner, time.Time) {
+	t.Helper()
+	ticket, err := p.host.Invite(trust.RoleWriter, nil)
+	if err != nil {
+		t.Fatal(err)
+	}
+	j := p.joiner(dev, "Bob")
+	j.Lobby = &loseFirstReply{Lobby: j.Lobby}
+	sent := p.clock.Now()
+	if _, err := j.Redeem(t.Context(), ticket, sent); !errors.Is(err, errReplyLost) {
+		t.Fatalf("the first Redeem must lose only its reply: %v", err)
+	}
+	if p.list.Role(dev.Public()) != trust.RoleWriter {
+		t.Fatal("the host did not sign the admission before the loss")
+	}
+	return ticket, j, sent
+}
+
+// addsOf counts the Adds of key in list.
+func addsOf(list *trust.List, key ed25519.PublicKey) int {
+	n := 0
+	for _, op := range list.Since(nil) {
+		if op.Kind == trust.OpAdd && op.Subject.Equal(key) {
+			n++
+		}
+	}
+	return n
+}
+
+// welcomeSize is the size of the Welcome of list.
+func welcomeSize(list *trust.List) int {
+	return len(invite.Reply{Kind: invite.ReplyWelcome, RootURL: "automerge:root", Ops: list.Since(nil)}.Encode())
+}
+
+// grow adds members to p's list, outside the lobby, until its Welcome is at least size bytes.
+func grow(t *testing.T, p *project, size int) {
+	t.Helper()
+	name := strings.Repeat("n", trust.MaxName)
+	for welcomeSize(p.list) < size {
+		var batch []trust.Op
+		for range 32 {
+			pub, _, err := ed25519.GenerateKey(nil)
+			if err != nil {
+				t.Fatal(err)
+			}
+			batch = append(batch, trust.Op{Kind: trust.OpAdd, Subject: pub, Role: trust.RoleReader, Name: name})
+		}
+		if _, err := p.list.IssueBatch(p.admin, batch); err != nil {
+			t.Fatal(err)
+		}
+	}
+}
+
+func serve(t *testing.T, p *project, dev *identity.Device, req invite.Request) (invite.Reply, bool) {
+	t.Helper()
+	b, ok := p.host.Serve(t.Context(), peerOf(dev), req.Encode())
+	if !ok {
+		return invite.Reply{}, false
+	}
+	rep, err := invite.DecodeReply(b)
+	if err != nil {
+		t.Fatal(err)
+	}
+	return rep, true
+}
+
+func redeemOf(t invite.Ticket) invite.Request {
+	return invite.Request{Kind: invite.KindRedeem, Project: t.Project, Secret: t.Secret, Name: "Bob"}
+}
+
+// TestRedeemAfterLostWelcome is the NS8 witness: the host signs Bob's Add, the Welcome is lost, and the same device's
+// retry gets the Welcome with nothing more signed.
+func TestRedeemAfterLostWelcome(t *testing.T) {
+	p := newProject(t)
+	bob := testDevice(t)
+	ticket, j, sent := admittedThenLost(t, p, bob)
+	n := p.list.Len()
+	joined, err := j.Redeem(t.Context(), ticket, sent)
+	if err != nil {
+		t.Fatalf("IV-2 lost Welcome: the same device's retry after the host signed = %v, want the Welcome", err)
+	}
+	if joined.List.Project() != p.list.Project() || p.list.Len() != n || addsOf(p.list, bob.Public()) != 1 {
+		t.Fatalf("IV-2 lost Welcome: the retry changed the list (%d ops, want %d) or gave another project", p.list.Len(), n)
+	}
+}
+
+// TestRedeemRetryAfterExpiry: the key of the admission is the device's membership, which outlives the ticket.
+func TestRedeemRetryAfterExpiry(t *testing.T) {
+	p := newProject(t)
+	bob := testDevice(t)
+	ticket, j, sent := admittedThenLost(t, p, bob)
+	n := p.list.Len()
+	p.clock.Advance(invite.TicketTTL + time.Minute)
+	if _, err := j.Redeem(t.Context(), ticket, sent); err != nil {
+		t.Fatalf("IV-2 membership key: the retry past the ticket's expiry = %v, want the Welcome", err)
+	}
+	if p.list.Len() != n {
+		t.Fatalf("IV-2 membership key: the retry signed (%d ops, want %d)", p.list.Len(), n)
+	}
+}
+
+// TestRedeemRetryAfterHostRestart: a new host on the same list, with no ticket in memory, still welcomes Bob.
+func TestRedeemRetryAfterHostRestart(t *testing.T) {
+	p := newProject(t)
+	bob := testDevice(t)
+	ticket, _, sent := admittedThenLost(t, p, bob)
+	n := p.list.Len()
+	restarted := projectOf(t, p.admin, p.list)
+	if _, err := restarted.joiner(bob, "Bob").Redeem(t.Context(), ticket, sent); err != nil {
+		t.Fatalf("IV-2 restart: the retry to a restarted host = %v, want the Welcome", err)
+	}
+	if p.list.Len() != n {
+		t.Fatalf("IV-2 restart: the retry signed (%d ops, want %d)", p.list.Len(), n)
+	}
+}
+
+// TestReplayFromOtherDeviceRefused: the consumed secret presented by another device is Invalid and changes nothing.
+func TestReplayFromOtherDeviceRefused(t *testing.T) {
+	p := newProject(t)
+	bob, eve := testDevice(t), testDevice(t)
+	ticket, err := p.host.Invite(trust.RoleWriter, nil)
+	if err != nil {
+		t.Fatal(err)
+	}
+	if _, err := p.joiner(bob, "Bob").Redeem(t.Context(), ticket, p.clock.Now()); err != nil {
+		t.Fatal(err)
+	}
+	n := p.list.Len()
+	_, err = p.joiner(eve, "Eve").Redeem(t.Context(), ticket, p.clock.Now())
+	if re, ok := errors.AsType[*invite.RefusedError](err); !ok || re.Reason != invite.ReasonInvalid {
+		t.Fatalf("IV-1 replay: another device presenting the consumed secret = %v, want Invalid", err)
+	}
+	if p.list.Len() != n || p.list.Role(eve.Public()) != 0 {
+		t.Fatal("IV-1 replay: another device's replay changed the list")
+	}
+}
+
+// TestRefusalChangesNothing: a Welcome that would not fit and a signature that fails are refused before anything
+// changes, and the ticket stays outstanding.
+func TestRefusalChangesNothing(t *testing.T) {
+	p := newProject(t)
+	bob := testDevice(t)
+	ticket, err := p.host.Invite(trust.RoleWriter, nil)
+	if err != nil {
+		t.Fatal(err)
+	}
+	check := func(what string, want invite.Reason) {
+		t.Helper()
+		n := p.list.Len()
+		rep, ok := serve(t, p, bob, redeemOf(ticket))
+		if !ok || rep.Kind != invite.ReplyRefused || rep.Reason != want {
+			t.Errorf("IV-3 refusal changed state: %s answered %+v (%v), want reason %d", what, rep, ok, want)
+		}
+		if p.list.Len() != n || p.list.Role(bob.Public()) != 0 || !p.host.Outstanding(ticket) {
+			t.Errorf("IV-3 refusal changed state: %s: %d ops (want %d), Bob's role %v, ticket outstanding %v",
+				what, p.list.Len(), n, p.list.Role(bob.Public()), p.host.Outstanding(ticket))
+		}
+	}
+	p.beforeIssue = func(trust.Op) error { return errors.New("the disk is full") }
+	check("a failing signature", invite.ReasonFailed)
+	p.beforeIssue = nil
+	grow(t, p, invite.MaxReply-4-trust.MaxOpSize+1)
+	check("a Welcome that would not fit with the Add", invite.ReasonTooLarge)
+}
+
+// TestDecisionDeadline: a signature that would come 10 s after the read signs nothing and answers Failed.
+func TestDecisionDeadline(t *testing.T) {
+	p := newProject(t)
+	bob := testDevice(t)
+	ticket, err := p.host.Invite(trust.RoleWriter, nil)
+	if err != nil {
+		t.Fatal(err)
+	}
+	p.beforeIssue = func(trust.Op) error { p.clock.Advance(invite.DecisionTimeout); return nil }
+	rep, ok := serve(t, p, bob, redeemOf(ticket))
+	if !ok || rep.Kind != invite.ReplyRefused || rep.Reason != invite.ReasonFailed {
+		t.Fatalf("IV-3 decision deadline: a signature at 10 s answered %+v (%v), want Failed", rep, ok)
+	}
+	if p.issued.Load() != 0 || p.list.Role(bob.Public()) != 0 || !p.host.Outstanding(ticket) {
+		t.Fatal("IV-3 decision deadline: a late decision signed or consumed the ticket")
+	}
+}
+
+// TestNewerRequestSupersedes: Bob's request that waits for the admission lock is superseded by his newer one, which
+// alone decides.
+func TestNewerRequestSupersedes(t *testing.T) {
+	p := newProject(t)
+	bob, carol := testDevice(t), testDevice(t)
+	forCarol, err := p.host.Invite(trust.RoleWriter, nil)
+	if err != nil {
+		t.Fatal(err)
+	}
+	forBob, err := p.host.Invite(trust.RoleWriter, nil)
+	if err != nil {
+		t.Fatal(err)
+	}
+	holding, release := make(chan struct{}), make(chan struct{})
+	bobSigned := 0
+	p.beforeIssue = func(op trust.Op) error {
+		if op.Subject.Equal(carol.Public()) {
+			close(holding)
+			<-release
+		} else {
+			bobSigned++
+		}
+		return nil
+	}
+	carolDone := make(chan bool, 1)
+	go func() {
+		_, ok := p.host.Serve(t.Context(), peerOf(carol), redeemOf(forCarol).Encode())
+		carolDone <- ok
+	}()
+	<-holding
+	type result struct {
+		b  []byte
+		ok bool
+	}
+	send := func() chan result {
+		c := make(chan result, 1)
+		go func() { b, ok := p.host.Serve(t.Context(), peerOf(bob), redeemOf(forBob).Encode()); c <- result{b, ok} }()
+		return c
+	}
+	waitFor := func(n int) {
+		t.Helper()
+		for deadline := time.Now().Add(10 * time.Second); invite.DecisionsWaiting(p.host) != n; {
+			if time.Now().After(deadline) {
+				t.Fatalf("%d requests never waited for the admission lock", n)
+			}
+			time.Sleep(time.Millisecond)
+		}
+	}
+	older := send()
+	waitFor(1)
+	newer := send()
+	waitFor(2)
+	close(release)
+	if !<-carolDone {
+		t.Fatal("Carol's admission got no answer")
+	}
+	if r := <-older; r.ok {
+		t.Errorf("IV-3 supersede: the older request was answered (%d bytes), want no answer", len(r.b))
+	}
+	r := <-newer
+	rep, err := invite.DecodeReply(r.b)
+	if !r.ok || err != nil || rep.Kind != invite.ReplyWelcome {
+		t.Errorf("IV-3 supersede: the newer request = %+v, %v, %v; want the Welcome", rep, r.ok, err)
+	}
+	if bobSigned != 1 || addsOf(p.list, bob.Public()) != 1 {
+		t.Errorf("IV-3 supersede: Bob signed %d times, %d Adds; want once", bobSigned, addsOf(p.list, bob.Public()))
+	}
+}
+
+// TestAskEndsWithWindow: the window « visible » ending by itself declines the waiting Ask, which is then gone.
+func TestAskEndsWithWindow(t *testing.T) {
+	synctest.Test(t, func(t *testing.T) {
+		p := newProject(t)
+		cfg := p.config()
+		cfg.Now = time.Now
+		p.host = invite.NewHost(cfg)
+		zoe := testDevice(t)
+		p.host.SetVisible(true)
+		time.Sleep(invite.VisibleFor - time.Minute) // the window ends before T_ask
+		n := p.list.Len()
+		done := make(chan invite.Reply, 1)
+		go func() {
+			rep, ok := serve(t, p, zoe, invite.Request{Kind: invite.KindAsk, Name: "Zoé"})
+			if !ok {
+				t.Error("IV-4 window end: the Ask got no answer, want Declined")
+			}
+			done <- rep
+		}()
+		synctest.Wait()
+		pend := p.host.Pending()
+		if len(pend) != 1 {
+			t.Fatalf("Pending() = %v, want Zoé's request", pend)
+		}
+		time.Sleep(time.Minute)
+		synctest.Wait()
+		if rep := <-done; rep.Kind != invite.ReplyRefused || rep.Reason != invite.ReasonDeclined {
+			t.Errorf("IV-4 window end: the Ask answered %+v, want Declined", rep)
+		}
+		if err := p.host.Answer(pend[0].ID, true, trust.RoleWriter); !errors.Is(err, invite.ErrNoRequest) {
+			t.Errorf("IV-4 window end: Answer(ended request) = %v, want ErrNoRequest", err)
+		}
+		if p.list.Len() != n || len(p.host.Pending()) != 0 {
+			t.Error("IV-4 window end: the ended Ask signed or stayed pending")
+		}
+	})
+}
+
+// TestAskEndsWithStream: the end of the stream withdraws the waiting Ask, with no answer.
+func TestAskEndsWithStream(t *testing.T) {
+	p := newProject(t)
+	zoe := testDevice(t)
+	p.host.SetVisible(true)
+	ctx, cancel := context.WithCancel(t.Context())
+	done := make(chan bool, 1)
+	go func() {
+		_, ok := p.host.Serve(ctx, peerOf(zoe), invite.Request{Kind: invite.KindAsk, Name: "Zoé"}.Encode())
+		done <- ok
+	}()
+	pend := waitPending(t, p.host, 1)
+	cancel()
+	if <-done {
+		t.Error("IV-4 stream end: a withdrawn Ask was answered")
+	}
+	if len(p.host.Pending()) != 0 {
+		t.Error("IV-4 stream end: the withdrawn Ask stays pending")
+	}
+	if err := p.host.Answer(pend[0].ID, true, trust.RoleWriter); !errors.Is(err, invite.ErrNoRequest) {
+		t.Errorf("IV-4 stream end: Answer(withdrawn request) = %v, want ErrNoRequest", err)
+	}
+	if p.list.Role(zoe.Public()) != 0 {
+		t.Error("IV-4 stream end: a withdrawn Ask signed")
+	}
+}
+
+// TestMemberAskOutsideWindow: a member's Ask is answered by the Welcome while the host is not visible, nothing signed.
+func TestMemberAskOutsideWindow(t *testing.T) {
+	p := newProject(t)
+	bob := testDevice(t)
+	if _, err := p.list.Issue(p.admin, trust.OpAdd, bob.Public(), trust.RoleWriter, "Bob"); err != nil {
+		t.Fatal(err)
+	}
+	n := p.list.Len()
+	joined, err := p.joiner(bob, "Bob").Ask(t.Context(), peerOf(p.admin))
+	if err != nil {
+		t.Fatalf("IV-2 ask: a member's Ask while not visible = %v, want the Welcome", err)
+	}
+	if p.issued.Load() != 0 || p.list.Len() != n || joined.List.Len() != n {
+		t.Fatal("IV-2 ask: a member's Ask signed")
+	}
+}
+
+// TestWelcomeRate: one Welcome per peer every 2 s; a request for one sooner gets no answer.
+func TestWelcomeRate(t *testing.T) {
+	p := newProject(t)
+	bob := testDevice(t)
+	if _, err := p.list.Issue(p.admin, trust.OpAdd, bob.Public(), trust.RoleWriter, "Bob"); err != nil {
+		t.Fatal(err)
+	}
+	ask := invite.Request{Kind: invite.KindAsk, Name: "Bob"}
+	if rep, ok := serve(t, p, bob, ask); !ok || rep.Kind != invite.ReplyWelcome {
+		t.Fatalf("IV-8 rate: the first Welcome = %+v, %v", rep, ok)
+	}
+	p.clock.Advance(invite.WelcomeInterval - time.Millisecond)
+	if rep, ok := serve(t, p, bob, ask); ok {
+		t.Errorf("IV-8 rate: a second Welcome within 2 s = %+v, want no answer", rep)
+	}
+	p.clock.Advance(time.Millisecond)
+	if rep, ok := serve(t, p, bob, ask); !ok || rep.Kind != invite.ReplyWelcome {
+		t.Errorf("IV-8 rate: a Welcome 2 s after the last = %+v, %v; want the Welcome", rep, ok)
+	}
+}
+
+// TestMemberWelcomeTooLarge (review C1): a member whose list outgrew 262 144 bytes since its admission gets TooLarge,
+// with nothing signed or consumed.
+func TestMemberWelcomeTooLarge(t *testing.T) {
+	p := newProject(t)
+	bob := testDevice(t)
+	_, _, _ = admittedThenLost(t, p, bob)
+	grow(t, p, invite.MaxReply+1)
+	other, err := p.host.Invite(trust.RoleWriter, nil)
+	if err != nil {
+		t.Fatal(err)
+	}
+	n, signed := p.list.Len(), p.issued.Load()
+	b, ok := p.host.Serve(t.Context(), peerOf(bob), redeemOf(other).Encode())
+	rep, err := invite.DecodeReply(b)
+	if !ok || err != nil || rep.Kind != invite.ReplyRefused || rep.Reason != invite.ReasonTooLarge {
+		t.Fatalf("IV-2 member too large: a member's retry over 262 144 bytes = %d bytes %+v, %v, %v; want TooLarge", len(b), rep.Kind, ok, err)
+	}
+	if p.list.Len() != n || p.issued.Load() != signed || !p.host.Outstanding(other) {
+		t.Fatal("IV-2 member too large: the refusal signed or consumed a ticket")
+	}
+}
diff --git a/internal/invite/export_test.go b/internal/invite/export_test.go
new file mode 100644
index 0000000..5d33a1b
--- /dev/null
+++ b/internal/invite/export_test.go
@@ -0,0 +1,8 @@
+package invite
+
+// DecisionsWaiting returns how many requests of h wait for its admission lock, for the tests of rule IV-3.
+func DecisionsWaiting(h *Host) int {
+	h.mu.Lock()
+	defer h.mu.Unlock()
+	return h.waiting
+}
diff --git a/internal/invite/flow.go b/internal/invite/flow.go
index 6d955ee..3f4cd1b 100644
--- a/internal/invite/flow.go
+++ b/internal/invite/flow.go
@@ -16,14 +16,20 @@ import (
 	"github.com/oioio-space/inkwell/internal/identity"
 	"github.com/oioio-space/inkwell/internal/transport"
 	"github.com/oioio-space/inkwell/internal/trust"
+	p "github.com/oioio-space/inkwell/protocol/invite"
 )
 
 const (
 	// VisibleFor is how long "visible to join" lasts, in the manner of
 	// AirDrop's "Everyone for 10 minutes".
 	VisibleFor = 10 * time.Minute
-	// AskTimeout is how long a request to join waits for an answer.
-	AskTimeout = 2 * time.Minute
+	// AskTimeout is how long a request to join waits for an answer (T_ask, rule IV-4).
+	AskTimeout = p.AskTimeout
+	// DecisionTimeout bounds a decision from the read of its request (an Ask: from its acceptance) to its signature
+	// (D_dec, rule IV-3).
+	DecisionTimeout = p.DecisionTimeout
+	// WelcomeInterval is the least time between two Welcomes of a member's request to one peer (rule IV-8).
+	WelcomeInterval = p.WelcomeInterval
 
 	maxTickets = 16
 	maxAsks    = 8
@@ -45,6 +51,11 @@ var (
 	// ErrBadProject is returned when what a host sends is not a valid
 	// project, or not the one the ticket is for.
 	ErrBadProject = errors.New("invite: the host sent an invalid project")
+	// ErrNoAnswer is returned when the host's reply did not arrive: the stream was reset, or closed, or the
+	// connection ended (a transport failure, rule IV-5). The request may be sent again.
+	ErrNoAnswer = errors.New("invite: no answer from the host")
+	// ErrLate is what [HostConfig.Issue] returns for a signature that would come at or past its deadline (rule IV-3).
+	ErrLate = errors.New("invite: the decision came past its deadline")
 )
 
 // RefusedError is returned to a would-be member whose request was refused.
@@ -79,13 +90,14 @@ type Pending struct {
 	ID int
 }
 
-type decision struct {
-	accept bool
-	role   trust.Role
+// answer is how a waiting Ask ended for a person: accepted with role, refused, or its window closed.
+type answer struct {
+	end  p.End
+	role trust.Role
 }
 
 type pendingAsk struct {
-	answer chan decision
+	answer chan answer
 	Pending
 }
 
@@ -94,8 +106,9 @@ type pendingAsk struct {
 type HostConfig struct {
 	// List is the member list of the project.
 	List *trust.List
-	// Issue signs and applies an op for this device (an Add, for the host).
-	Issue func(trust.Op) (trust.Op, error)
+	// Issue signs and applies an op for this device (an Add, for the host), unless the time is at or past before:
+	// then it signs nothing and returns [ErrLate] (rule IV-3).
+	Issue func(tmpl trust.Op, before time.Time) (trust.Op, error)
 	// KeyOf returns the key of a peer identity.
 	KeyOf func(transport.PeerID) (ed25519.PublicKey, error)
 	// Addrs returns the addresses where this device can be reached.
@@ -120,15 +133,29 @@ type HostConfig struct {
 //
 // A ticket is single-use and expires after [TicketTTL]; the secret is compared
 // in constant time and nothing about a failed attempt is kept or logged.
-// While the host is not visible only [KindRedeem] is served: any other request
-// gets no answer at all.
+// While the host is not visible only [KindRedeem], and a member's [KindAsk],
+// are served: any other request gets no answer at all.
+//
+// The admission is repeatable (spec §8.2.1, ADR 0046): the requests are
+// decided one at a time by [p.Decide], and a member's request is answered by
+// the Welcome of the current list and changes nothing, so a device whose
+// Welcome was lost gets it again by sending its request again.
 type Host struct {
 	cfg     HostConfig
 	asks    map[int]*pendingAsk
 	tickets []Ticket
 	visible time.Time
 	nextID  int
-	mu      sync.Mutex
+	// deciding is the admission lock (rule IV-3): it holds one token while a request is decided.
+	deciding chan struct{}
+	// queued is, per device key, the number of its newest request to decide; an older one is superseded.
+	queued map[string]uint64
+	// waiting counts the requests that wait for the admission lock.
+	waiting int
+	seq     uint64
+	// welcomed is, per device key, when it was last sent a Welcome (rule IV-8).
+	welcomed map[string]time.Time
+	mu       sync.Mutex
 }
 
 // NewHost returns the host of the project of cfg.List.
@@ -136,7 +163,10 @@ func NewHost(cfg HostConfig) *Host {
 	if cfg.Now == nil {
 		cfg.Now = time.Now
 	}
-	return &Host{cfg: cfg, asks: make(map[int]*pendingAsk)}
+	return &Host{
+		cfg: cfg, asks: make(map[int]*pendingAsk), deciding: make(chan struct{}, 1),
+		queued: make(map[string]uint64), welcomed: make(map[string]time.Time),
+	}
 }
 
 // Invite issues a ticket for the role, valid for [TicketTTL]. A non-nil person
@@ -209,24 +239,22 @@ func (h *Host) Outstanding(t Ticket) bool {
 }
 
 // SetVisible opens or closes the window "visible to join": for [VisibleFor],
-// the host answers Hello and takes requests to join. Closing it declines the
-// requests that wait.
+// the host answers Hello and takes requests to join. Its end, by itself or by
+// this call, declines the requests that wait (rule IV-4).
 func (h *Host) SetVisible(on bool) {
-	var declined []*pendingAsk
 	h.mu.Lock()
 	if on {
 		h.visible = h.cfg.Now().Add(VisibleFor)
 	} else {
 		h.visible = time.Time{}
-		declined = slices.Collect(maps.Values(h.asks))
-	}
-	h.mu.Unlock()
-	for _, a := range declined {
-		select {
-		case a.answer <- decision{}:
-		default: // already answered
+		for _, a := range h.asks {
+			select {
+			case a.answer <- answer{end: p.EndWindow}:
+			default: // already answered
+			}
 		}
 	}
+	h.mu.Unlock()
 	h.opened()
 }
 
@@ -262,14 +290,18 @@ func (h *Host) Answer(id int, accept bool, role trust.Role) error {
 	if accept && !role.Valid() {
 		return fmt.Errorf("invite: role %d: %w", role, ErrMalformed)
 	}
+	end := p.EndDecline
+	if accept {
+		end = p.EndAccept
+	}
 	h.mu.Lock()
+	defer h.mu.Unlock()
 	a, ok := h.asks[id]
-	h.mu.Unlock()
 	if !ok {
-		return ErrNoRequest
+		return ErrNoRequest // ended (rule IV-4)
 	}
 	select {
-	case a.answer <- decision{accept: accept, role: role}:
+	case a.answer <- answer{end: end, role: role}:
 		return nil
 	default:
 		return ErrNoRequest // already answered
@@ -302,55 +334,66 @@ func (h *Host) purgeLocked(now time.Time) {
 	h.tickets = slices.DeleteFunc(h.tickets, func(t Ticket) bool { return t.Expired(now) })
 }
 
-// Serve answers one lobby request from peer from, for p2p.Node.HandleLobby. It
-// returns false to give no answer at all (the stream is reset): for a request
-// that does not decode, for Hello and Ask while the host is not visible, and
-// when ctx ends while a request waits.
+// Serve answers one lobby request from peer from, for p2p.Node.HandleLobby, by
+// the rules of spec §8.2 ([p.Decide]). It returns false to give no answer at
+// all (the stream is reset): for a request that does not decode, for Hello and
+// a stranger's Ask while the host is not visible, for a request superseded by
+// a newer one of the same device, for a second Welcome to one peer within
+// [p.WelcomeInterval], and when ctx (the stream) ends while a request waits.
 func (h *Host) Serve(ctx context.Context, from transport.PeerID, req []byte) ([]byte, bool) {
 	r, err := DecodeRequest(req)
 	if err != nil {
 		return nil, false
 	}
+	read := h.cfg.Now()
 	switch r.Kind {
 	case KindHello:
-		if !h.Visible() {
+		if p.Decide(p.Situation{Stage: p.StageHello, Visible: h.Visible()}).Answer != p.AnswerHello {
 			return nil, false
 		}
 		return Reply{Kind: ReplyHello, Machine: h.cfg.Machine, Title: genesis(h.cfg.List.Since(nil)).Name}.Encode(), true
 	case KindAsk:
-		if !h.Visible() {
-			return nil, false
-		}
-		return h.ask(ctx, from, r.Name)
+		return h.ask(ctx, from, r.Name, read)
 	case KindRedeem:
-		return h.redeem(from, r), true
+		return h.redeem(ctx, from, r, read)
 	}
 	return nil, false
 }
 
 func refuse(why Reason) []byte { return Reply{Kind: ReplyRefused, Reason: why}.Encode() }
 
-// redeem handles a Redeem request.
-func (h *Host) redeem(from transport.PeerID, r Request) []byte {
+// requester returns the authenticated key of from, if it is a valid one.
+func (h *Host) requester(from transport.PeerID) (ed25519.PublicKey, bool) {
 	key, err := h.cfg.KeyOf(from)
-	if err != nil || identity.ValidatePublicKey(key) != nil || r.Project != h.cfg.List.Project() {
-		return refuse(ReasonInvalid)
-	}
-	t, ok := h.take(r.Secret)
+	return key, err == nil && identity.ValidatePublicKey(key) == nil
+}
+
+// redeem handles a Redeem request read at read.
+func (h *Host) redeem(ctx context.Context, from transport.PeerID, r Request, read time.Time) ([]byte, bool) {
+	key, ok := h.requester(from)
 	if !ok {
-		return refuse(ReasonInvalid)
+		return refuse(ReasonInvalid), true
+	}
+	return h.decide(ctx, key, p.StageRedeem, read, func(s *p.Situation) (trust.Op, *Ticket) {
+		t, held := h.ticket(r.Project, r.Secret)
+		s.Ticket = held
+		return trust.Op{Kind: trust.OpAdd, Subject: key, Role: t.Role, Name: identity.CleanName(r.Name), Person: personOf(t.Person)}, &t
+	})
+}
+
+func personOf(h *trust.Hash) trust.Hash {
+	if h == nil {
+		return trust.Hash{}
 	}
-	// The window may close with the ticket, and closing it drops the strangers
-	// that are not members: that must wait until the requester is one.
-	defer h.opened()
-	return h.admit(key, t.Role, t.Person, r.Name)
+	return *h
 }
 
-// take removes and returns the unexpired ticket whose secret is secret. The
+// ticket returns the outstanding ticket of project whose secret is secret. The
 // secret is compared with every ticket, in constant time.
-func (h *Host) take(secret [16]byte) (Ticket, bool) {
+func (h *Host) ticket(project trust.ProjectID, secret [16]byte) (Ticket, bool) {
 	now := h.cfg.Now()
 	h.mu.Lock()
+	defer h.mu.Unlock()
 	h.purgeLocked(now)
 	found := -1
 	for i, t := range h.tickets {
@@ -358,89 +401,212 @@ func (h *Host) take(secret [16]byte) (Ticket, bool) {
 			found = i
 		}
 	}
-	var t Ticket
-	if found >= 0 {
-		t = h.tickets[found]
-		h.tickets = slices.Delete(h.tickets, found, found+1)
+	if found < 0 || h.tickets[found].Project != project {
+		return Ticket{}, false
 	}
+	return h.tickets[found], true
+}
+
+// consume removes the ticket whose secret is secret.
+func (h *Host) consume(secret [16]byte) {
+	h.mu.Lock()
+	h.tickets = slices.DeleteFunc(h.tickets, func(o Ticket) bool {
+		return subtle.ConstantTimeCompare(o.Secret[:], secret[:]) == 1
+	})
 	h.mu.Unlock()
-	return t, found >= 0
 }
 
-// ask handles an Ask request: it waits for a person to answer.
-func (h *Host) ask(ctx context.Context, from transport.PeerID, name string) ([]byte, bool) {
-	key, err := h.cfg.KeyOf(from)
-	if err != nil || identity.ValidatePublicKey(key) != nil {
+// ask handles an Ask request read at read: a member's is decided at once (IV-2), a stranger's waits for a person.
+func (h *Host) ask(ctx context.Context, from transport.PeerID, name string, read time.Time) ([]byte, bool) {
+	key, ok := h.requester(from)
+	if !ok {
 		return nil, false
 	}
+	add := trust.Op{Kind: trust.OpAdd, Subject: key, Name: identity.CleanName(name)}
 	if h.cfg.List.Role(key) > 0 {
-		return h.admit(key, 0, nil, name), true // already a member: just the project
+		return h.decide(ctx, key, p.StageAsk, read, func(*p.Situation) (trust.Op, *Ticket) { return add, nil })
 	}
-	a := h.addAsk(from, key, name)
+	a, d := h.addAsk(from, key, name)
 	if a == nil {
-		return refuse(ReasonBusy), true
+		return h.reply(key, d, nil)
+	}
+	ans := h.await(ctx, a)
+	if ans.end != p.EndAccept {
+		return h.reply(key, p.Decide(p.Situation{Stage: p.StageAnswer, End: ans.end}), nil)
 	}
-	defer func() {
+	return h.decide(ctx, key, p.StageAnswer, h.cfg.Now(), func(s *p.Situation) (trust.Op, *Ticket) {
+		s.End = p.EndAccept
+		op := add
+		op.Role = ans.role
+		return op, nil
+	})
+}
+
+// await waits for the end of the waiting Ask a (rule IV-4): a person's answer, [AskTimeout], the end of the window
+// « visible », or the end of ctx (its stream). On return a is no longer pending.
+func (h *Host) await(ctx context.Context, a *pendingAsk) answer {
+	deadline := h.cfg.Now().Add(AskTimeout)
+	for {
 		h.mu.Lock()
-		delete(h.asks, a.ID)
+		end, visible := deadline, h.visible
 		h.mu.Unlock()
-	}()
-	timer := time.NewTimer(AskTimeout)
-	defer timer.Stop()
-	select {
-	case d := <-a.answer:
-		if !d.accept {
-			return refuse(ReasonDeclined), true
+		if visible.Before(end) {
+			end = visible
 		}
-		return h.admit(key, d.role, nil, name), true
-	case <-timer.C:
-		return refuse(ReasonDeclined), true
-	case <-ctx.Done():
-		return nil, false
+		timer := time.NewTimer(end.Sub(h.cfg.Now()))
+		var ans answer
+		select {
+		case ans = <-a.answer:
+		case <-timer.C:
+			switch now := h.cfg.Now(); {
+			case !now.Before(deadline):
+				ans.end = p.EndTimeout
+			case !h.Visible():
+				ans.end = p.EndWindow
+			default:
+				continue // the window was extended
+			}
+		case <-ctx.Done():
+			ans.end = p.EndStream
+		}
+		timer.Stop()
+		h.mu.Lock()
+		delete(h.asks, a.ID)
+		select {
+		case first := <-a.answer: // a person answered before the timer or the stream: that came first
+			ans = first
+		default:
+		}
+		h.mu.Unlock()
+		return ans
 	}
 }
 
-// addAsk registers a waiting request, or returns nil if there are too many or
-// if from already has one.
-func (h *Host) addAsk(from transport.PeerID, key ed25519.PublicKey, name string) *pendingAsk {
+// addAsk registers a stranger's waiting request when [p.Decide] says so, and
+// returns it; otherwise it returns nil and the decision.
+func (h *Host) addAsk(from transport.PeerID, key ed25519.PublicKey, name string) (*pendingAsk, p.Decision) {
 	fp := identity.Fingerprint(key, h.cfg.Lang)
 	h.mu.Lock()
 	defer h.mu.Unlock()
-	if len(h.asks) >= maxAsks {
-		return nil
-	}
-	for _, a := range h.asks {
-		if a.Peer == from {
-			return nil
+	s := p.Situation{Stage: p.StageAsk, Visible: h.cfg.Now().Before(h.visible)}
+	switch {
+	case len(h.asks) >= maxAsks:
+		s.Waiting = p.WaitingFull
+	default:
+		for _, a := range h.asks {
+			if a.Peer == from {
+				s.Waiting = p.WaitingSamePeer
+			}
 		}
 	}
+	d := p.Decide(s)
+	if d.Answer != p.AnswerWait {
+		return nil, d
+	}
 	h.nextID++
 	a := &pendingAsk{
 		ID: h.nextID, Peer: from, Name: identity.CleanName(name), Fingerprint: strings.Join(fp[:], " · "),
-		answer: make(chan decision, 1),
+		answer: make(chan answer, 1),
 	}
 	h.asks[a.ID] = a
-	return a
+	return a, d
 }
 
-// admit makes key a member with role, unless it already is one, and returns
-// the Welcome reply.
-func (h *Host) admit(key ed25519.PublicKey, role trust.Role, person *trust.Hash, name string) []byte {
-	if h.cfg.List.Role(key) == 0 {
-		tmpl := trust.Op{Kind: trust.OpAdd, Subject: key, Role: role, Name: identity.CleanName(name)}
-		if person != nil {
-			tmpl.Person = *person
-		}
-		if _, err := h.cfg.Issue(tmpl); err != nil {
-			return refuse(ReasonFailed)
+// decide decides, under the admission lock, the request of key at stage, read (an Ask: accepted) at since (rule
+// IV-3). prepare completes the situation (the ticket) and returns the Add to sign and the ticket it consumes.
+func (h *Host) decide(ctx context.Context, key ed25519.PublicKey, stage p.Stage, since time.Time, prepare func(*p.Situation) (trust.Op, *Ticket)) ([]byte, bool) {
+	release, ok := h.lock(ctx, key)
+	if !ok {
+		return nil, false // superseded, or the stream ended first
+	}
+	defer release()
+	now := h.cfg.Now()
+	s := p.Situation{
+		Stage: stage, Member: h.cfg.List.Role(key) > 0, Visible: h.Visible(), SignOK: true,
+		Elapsed: now.Sub(since), SinceWelcome: -1,
+	}
+	h.mu.Lock()
+	if last, ok := h.welcomed[string(key)]; ok {
+		s.SinceWelcome = now.Sub(last)
+	}
+	h.mu.Unlock()
+	tmpl, t := prepare(&s)
+	var welcome []byte
+	if s.Member || s.Stage != p.StageRedeem || s.Ticket { // a stranger's Redeem without a ticket is Invalid, whatever its size
+		welcome = h.welcome()
+		s.FitsNow, s.Fits = len(welcome) <= MaxReply, len(welcome)+4+trust.MaxOpSize <= MaxReply
+	}
+	d := p.Decide(s)
+	if d.Sign {
+		if _, err := h.cfg.Issue(tmpl, since.Add(DecisionTimeout)); err != nil {
+			s.SignOK = false
+			d = p.Decide(s)
+		} else {
+			if d.Consume {
+				h.consume(t.Secret)
+				// The window may close with the ticket, and closing it drops the strangers that are not members:
+				// the requester is one now.
+				defer h.opened()
+			}
+			welcome = h.welcome()
 		}
 	}
+	return h.reply(key, d, welcome)
+}
+
+// welcome returns the Welcome of the current list.
+func (h *Host) welcome() []byte {
 	ops := h.cfg.List.Since(nil)
-	b := Reply{Kind: ReplyWelcome, RootURL: genesis(ops).RootURL, Ops: ops}.Encode()
-	if len(b) > MaxReply {
-		return refuse(ReasonTooLarge)
+	return Reply{Kind: ReplyWelcome, RootURL: genesis(ops).RootURL, Ops: ops}.Encode()
+}
+
+// lock takes the admission lock for a request of key. It fails when ctx ends first, or when a newer request of key
+// arrived meanwhile (it supersedes this one, rule IV-3).
+func (h *Host) lock(ctx context.Context, key ed25519.PublicKey) (release func(), ok bool) {
+	h.mu.Lock()
+	h.seq++
+	mine := h.seq
+	h.queued[string(key)] = mine
+	h.waiting++
+	h.mu.Unlock()
+	select {
+	case h.deciding <- struct{}{}:
+		ok = true
+	case <-ctx.Done():
+	}
+	h.mu.Lock()
+	defer h.mu.Unlock()
+	h.waiting--
+	newest := h.queued[string(key)] == mine
+	if newest {
+		delete(h.queued, string(key))
+	}
+	if ok && !newest {
+		<-h.deciding
+		ok = false
+	}
+	return func() { <-h.deciding }, ok
+}
+
+// reply encodes the answer of d to key; welcome is the Welcome of the current list.
+func (h *Host) reply(key ed25519.PublicKey, d p.Decision, welcome []byte) ([]byte, bool) {
+	switch d.Answer {
+	case p.AnswerRefused:
+		return refuse(d.Reason), true
+	case p.AnswerWelcome:
+		if len(welcome) > MaxReply { // the list grew while this request was decided: never send an oversize Welcome
+			return refuse(ReasonTooLarge), true
+		}
+		if !d.Sign { // IV-8 bounds the Welcomes a member can ask again; an admission's is given once
+			now := h.cfg.Now()
+			h.mu.Lock()
+			maps.DeleteFunc(h.welcomed, func(_ string, at time.Time) bool { return now.Sub(at) >= WelcomeInterval })
+			h.welcomed[string(key)] = now
+			h.mu.Unlock()
+		}
+		return welcome, true
 	}
-	return b
+	return nil, false
 }
 
 // genesis returns the genesis op among ops, or the zero op if there is none.
@@ -503,7 +669,9 @@ func (j Joiner) Hello(ctx context.Context, host transport.PeerID) (Hello, error)
 // Redeem presents ticket t to its host, which must be connected, and checks
 // what comes back: the member list must lead from the project's genesis (the
 // project of the ticket) to a membership of this device, with the host as
-// admin.
+// admin. now is when the request was first sent: a retry (rule IV-5) sends the
+// same request, which the host answers even past the ticket's expiry once this
+// device is a member (rule IV-2).
 func (j Joiner) Redeem(ctx context.Context, t Ticket, now time.Time) (*Joined, error) {
 	if t.Expired(now) {
 		return nil, ErrExpired
@@ -530,7 +698,7 @@ func (j Joiner) Ask(ctx context.Context, host transport.PeerID) (*Joined, error)
 func (j Joiner) exchange(ctx context.Context, host transport.PeerID, req Request) (Reply, error) {
 	b, err := j.Lobby.AskLobby(ctx, host, req.Encode())
 	if err != nil {
-		return Reply{}, fmt.Errorf("invite: asking %s: %w", host, err)
+		return Reply{}, fmt.Errorf("invite: asking %s: %w: %w", host, ErrNoAnswer, err)
 	}
 	rep, err := DecodeReply(b)
 	if err != nil {
diff --git a/internal/invite/helpers_test.go b/internal/invite/helpers_test.go
index 30d04e9..bf4ba4b 100644
--- a/internal/invite/helpers_test.go
+++ b/internal/invite/helpers_test.go
@@ -7,6 +7,7 @@ import (
 	"errors"
 	"os"
 	"sync"
+	"sync/atomic"
 	"testing"
 	"time"
 
@@ -75,6 +76,10 @@ type project struct {
 	list  *trust.List
 	host  *invite.Host
 	clock *clock
+	// beforeIssue, if set, runs before each signature; an error fails it.
+	beforeIssue func(trust.Op) error
+	// issued counts the signatures.
+	issued atomic.Int32
 	// opened records the last window the host announced.
 	opened struct {
 		until time.Time
@@ -106,9 +111,28 @@ func projectOf(t testing.TB, dev *identity.Device, list *trust.List) *project {
 		}
 	}
 	p := &project{admin: dev, list: list, clock: newClock()}
-	p.host = invite.NewHost(invite.HostConfig{
-		List:    list,
-		Issue:   func(tmpl trust.Op) (trust.Op, error) { return list.IssueWith(dev, tmpl) },
+	p.host = invite.NewHost(p.config())
+	return p
+}
+
+// config is the host configuration of p, on its clock. Its Issue honours the deadline as the application's does,
+// after p.beforeIssue, if set, ran.
+func (p *project) config() invite.HostConfig {
+	dev, list := p.admin, p.list
+	return invite.HostConfig{
+		List: list,
+		Issue: func(tmpl trust.Op, before time.Time) (trust.Op, error) {
+			if f := p.beforeIssue; f != nil {
+				if err := f(tmpl); err != nil {
+					return trust.Op{}, err
+				}
+			}
+			if !p.clock.Now().Before(before) {
+				return trust.Op{}, invite.ErrLate
+			}
+			p.issued.Add(1)
+			return list.IssueWith(dev, tmpl)
+		},
 		KeyOf:   keyOf,
 		Addrs:   func() []string { return []string{"/ip4/127.0.0.1/udp/1/quic-v1/p2p/" + string(peerOf(dev))} },
 		OnOpen:  func(until time.Time) { p.opened.mu.Lock(); p.opened.until = until; p.opened.mu.Unlock() },
@@ -117,8 +141,7 @@ func projectOf(t testing.TB, dev *identity.Device, list *trust.List) *project {
 		SelfKey: dev.Public(),
 		Machine: "portable",
 		Lang:    "fr",
-	})
-	return p
+	}
 }
 
 // direct is a Lobby that calls a host's Serve in-process, as the network would.
diff --git a/internal/invite/protocol.go b/internal/invite/protocol.go
index 790cabb..d8825e1 100644
--- a/internal/invite/protocol.go
+++ b/internal/invite/protocol.go
@@ -79,3 +79,33 @@ type Ticket = p.Ticket
 
 // ParseText forwards to the protocol.
 var ParseText = p.ParseText
+
+// Result is the protocol type (rule IV-5).
+type Result = p.Result
+
+// The results of an attempt, defined by the protocol.
+const (
+	ResultWelcome      = p.ResultWelcome
+	ResultRefused      = p.ResultRefused
+	ResultTransport    = p.ResultTransport
+	ResultInvalidReply = p.ResultInvalidReply
+)
+
+// Action is the protocol type (rule IV-5).
+type Action = p.Action
+
+// The joiner's next steps, defined by the protocol.
+const (
+	ActionDone  = p.ActionDone
+	ActionRetry = p.ActionRetry
+	ActionStop  = p.ActionStop
+)
+
+// Next is the protocol type (rule IV-5).
+type Next = p.Next
+
+// NextAttempt forwards to the protocol.
+var NextAttempt = p.NextAttempt
+
+// Deadline forwards to the protocol.
+var Deadline = p.Deadline
diff --git a/internal/transport/p2p/lobby.go b/internal/transport/p2p/lobby.go
index e4e4ebb..c1445fe 100644
--- a/internal/transport/p2p/lobby.go
+++ b/internal/transport/p2p/lobby.go
@@ -6,6 +6,7 @@ import (
 	"time"
 
 	"github.com/libp2p/go-libp2p/core/network"
+	"github.com/libp2p/go-libp2p/core/peer"
 
 	"github.com/oioio-space/inkwell/internal/transport"
 	"github.com/oioio-space/inkwell/internal/transport/frame"
@@ -33,8 +34,9 @@ const (
 
 // LobbyHandler answers one lobby request from a peer that is connected but may
 // not be a member. It returns ok = false to give no answer at all: the stream
-// is reset, which tells a stranger nothing. ctx ends with the node or after
-// three minutes.
+// is reset, which tells a stranger nothing. ctx ends with the node, after
+// three minutes, or when the stream ends: the stranger reset or closed it, or
+// the connection went (rule IV-4).
 type LobbyHandler func(ctx context.Context, from transport.PeerID, req []byte) (resp []byte, ok bool)
 
 // HandleLobby sets the handler of lobby requests; nil removes it, and the
@@ -72,19 +74,78 @@ func (n *Node) handleLobbyStream(s network.Stream) {
 		_ = s.Reset()
 		return
 	}
+	_ = s.SetReadDeadline(time.Time{})
+	defer n.exchanging(p)() // the request is read: the exchange is in progress until the reply is delivered (IV-6)
 	ctx, cancel := context.WithTimeout(n.ctx, lobbyHandleTimeout)
 	defer cancel()
+	// The request is the stream's only frame: the read half's end (EOF, reset, the connection gone) is the
+	// stream's, and it ends the handler's context (IV-4). It also tells, once the reply is written, that the
+	// stranger read it and closed its side.
+	ended := make(chan struct{})
+	go func() {
+		defer close(ended)
+		var b [1]byte
+		_, _ = s.Read(b[:])
+		cancel() // the stream ended: so does the request
+	}()
 	resp, ok := (*h)(ctx, name, req)
 	if !ok || len(resp) > MaxLobbyResponse {
 		_ = s.Reset()
+		<-ended
 		return
 	}
 	_ = s.SetWriteDeadline(time.Now().Add(writeTimeout))
 	if err := frame.Write(s, resp); err != nil {
 		_ = s.Reset()
+		<-ended
 		return
 	}
-	_ = s.Close()
+	_ = s.CloseWrite()
+	linger := time.NewTimer(writeTimeout)
+	defer linger.Stop()
+	select {
+	case <-ended: // the stranger read the reply and closed its side
+		_ = s.Close()
+	case <-linger.C:
+		_ = s.Reset()
+		<-ended
+	}
+}
+
+// exchanging marks a lobby exchange with p in progress (rule IV-6): the end of a stranger window spares p's
+// connections meanwhile. It returns the exchange's end, which closes them if p is no longer admitted then.
+func (n *Node) exchanging(p peer.ID) (end func()) {
+	n.mu.Lock()
+	n.lobbying[p]++
+	n.mu.Unlock()
+	return func() {
+		n.mu.Lock()
+		n.lobbying[p]--
+		idle := n.lobbying[p] == 0
+		if idle {
+			delete(n.lobbying, p)
+		}
+		closed := n.closed
+		n.mu.Unlock()
+		if idle && !closed {
+			n.closeStranger(p)
+		}
+	}
+}
+
+// closeStranger closes the connections of p if it is no longer admitted, is not a relay and has no lobby exchange
+// in progress (rule IV-6): the one rule of [Node.sweep] and of the end of an exchange.
+func (n *Node) closeStranger(p peer.ID) {
+	if _, relay := n.relays[p]; !relay && !n.inLobby(p) && !n.admitted(p) {
+		_ = n.h.Network().ClosePeer(p)
+	}
+}
+
+// inLobby reports whether a lobby exchange with p is in progress.
+func (n *Node) inLobby(p peer.ID) bool {
+	n.mu.Lock()
+	defer n.mu.Unlock()
+	return n.lobbying[p] > 0
 }
 
 // AskLobby sends req to the lobby of peer to, which must be connected (see
@@ -104,6 +165,7 @@ func (n *Node) AskLobby(ctx context.Context, to transport.PeerID, req []byte) ([
 	}
 	sctx := network.WithAllowLimitedConn(ctx, "inkwell lobby")
 	sctx = network.WithNoDial(sctx, "the peer is connected")
+	defer n.exchanging(id)() // the request is sent until the reply is read (IV-6)
 	s, err := n.h.NewStream(sctx, id, ProtocolLobby)
 	if err != nil {
 		return nil, fmt.Errorf("p2p: lobby: open stream to %s: %w", to, err)
diff --git a/internal/transport/p2p/lobby_iv1_test.go b/internal/transport/p2p/lobby_iv1_test.go
new file mode 100644
index 0000000..20228b7
--- /dev/null
+++ b/internal/transport/p2p/lobby_iv1_test.go
@@ -0,0 +1,95 @@
+package p2p_test
+
+import (
+	"context"
+	"testing"
+	"testing/synctest"
+	"time"
+
+	"github.com/oioio-space/inkwell/internal/invite"
+	"github.com/oioio-space/inkwell/internal/transport"
+	"github.com/oioio-space/inkwell/internal/transport/p2p"
+)
+
+// TestSweepSparesLobbyExchange (rule IV-6): the end of a stranger window spares a connection that carries a lobby
+// exchange in progress, on the host's side (request read, reply not written) and on the joiner's (request sent,
+// reply not read). The reply arrives, then the connection closes.
+func TestSweepSparesLobbyExchange(t *testing.T) {
+	stranger := func(transport.PeerID) bool { return false }
+	declined := invite.Reply{Kind: invite.ReplyRefused, Reason: invite.ReasonDeclined}.Encode()
+	for _, side := range []string{"host", "joiner"} {
+		t.Run(side, func(t *testing.T) {
+			synctest.Test(t, func(t *testing.T) {
+				s := newSimNet(t)
+				host := s.node(t, 1, "1.0.0.1", p2p.Options{Admit: stranger})
+				joiner := s.node(t, 2, "1.0.0.2", p2p.Options{Admit: stranger})
+				host.SetOpen(time.Now().Add(time.Hour))
+				joiner.SetOpen(time.Now().Add(time.Hour))
+				read, answer := make(chan struct{}), make(chan struct{})
+				host.HandleLobby(func(context.Context, transport.PeerID, []byte) ([]byte, bool) {
+					close(read)
+					<-answer
+					return declined, true
+				})
+				s.connect(t, joiner, host)
+				expectUp(t, host, joiner) // the sync session stands, as long before a window ends in a real join
+				type result struct {
+					b   []byte
+					err error
+				}
+				got := make(chan result, 1)
+				go func() {
+					b, err := joiner.AskLobby(t.Context(), host.Local(), invite.Request{Kind: invite.KindAsk, Name: "Zoé"}.Encode())
+					got <- result{b, err}
+				}()
+				<-read
+				closing := map[string]*p2p.Node{"host": host, "joiner": joiner}[side]
+				closing.SetOpen(time.Time{}) // the window ends while the exchange is in progress
+				time.Sleep(time.Second)
+				synctest.Wait()
+				if !connected(host, joiner) || !connected(joiner, host) {
+					t.Errorf("IV-6 exchange cut: the %s's window end closed the connection of a lobby exchange in progress", side)
+				}
+				close(answer)
+				r := <-got
+				rep, err := invite.DecodeReply(r.b)
+				if r.err != nil || err != nil || rep.Kind != invite.ReplyRefused || rep.Reason != invite.ReasonDeclined {
+					t.Fatalf("IV-6 exchange cut: the reply after the %s's window end = %+v, %v, %v; want Declined", side, rep, r.err, err)
+				}
+				time.Sleep(time.Second)
+				synctest.Wait()
+				if connected(host, joiner) || connected(joiner, host) {
+					t.Errorf("IV-6 exchange cut: the exchange ended and the %s's window is closed, but the connection stays", side)
+				}
+			})
+		})
+	}
+}
+
+// TestLobbyContextEndsWithStream (rule IV-4): the handler's context ends when the stranger resets its stream.
+func TestLobbyContextEndsWithStream(t *testing.T) {
+	a, b := lobbyPair(t, nil)
+	read, ended := make(chan struct{}), make(chan struct{})
+	a.HandleLobby(func(ctx context.Context, _ transport.PeerID, _ []byte) ([]byte, bool) {
+		close(read)
+		<-ctx.Done()
+		close(ended)
+		return nil, false
+	})
+	if err := connect(t, b, a); err != nil {
+		t.Fatal(err)
+	}
+	ctx, cancel := context.WithCancel(t.Context())
+	done := make(chan error, 1)
+	go func() { _, err := b.AskLobby(ctx, a.Local(), []byte("ask")); done <- err }()
+	<-read
+	cancel() // the stranger resets its stream
+	if err := <-done; err == nil {
+		t.Error("AskLobby() after its context ended = nil, want an error")
+	}
+	select {
+	case <-ended:
+	case <-time.After(wait):
+		t.Fatal("IV-4 stream end: the stranger reset its stream, and the handler's context did not end")
+	}
+}
diff --git a/internal/transport/p2p/node.go b/internal/transport/p2p/node.go
index ce044a1..788af73 100644
--- a/internal/transport/p2p/node.go
+++ b/internal/transport/p2p/node.go
@@ -361,7 +361,9 @@ type Node struct {
 	// connecting counts, per peer, the calls of Connect in flight: a reason to keep an outbound direct
 	// connection (H-19, see lateLink). Under mu.
 	connecting map[peer.ID]int
-	kick       chan struct{}
+	// lobbying counts, per peer, the lobby exchanges in progress, either way (rule IV-6). Under mu.
+	lobbying map[peer.ID]int
+	kick     chan struct{}
 
 	lanErr    error
 	openUntil time.Time // under mu
@@ -469,6 +471,7 @@ func New(ctx context.Context, key ed25519.PrivateKey, o Options) (*Node, error)
 		ups:        make(map[peer.ID]*upgrader),
 		mup:        make(map[peer.ID]*memberDrive),
 		connecting: make(map[peer.ID]int),
+		lobbying:   make(map[peer.ID]int),
 		proofs:     newProofSet(),
 		held:       make(map[peer.ID]hold),
 		found:      make(map[peer.ID]nearbyEntry),
@@ -805,7 +808,8 @@ func (n *Node) SetOpen(until time.Time) {
 	n.sweep()
 }
 
-// sweep closes the connections of the peers that are no longer admitted.
+// sweep closes the connections of the peers that are no longer admitted, but
+// those with a lobby exchange in progress: its end closes them (rule IV-6).
 func (n *Node) sweep() {
 	n.mu.Lock()
 	if n.closed {
@@ -816,9 +820,7 @@ func (n *Node) sweep() {
 	n.mu.Unlock()
 	defer n.wg.Done()
 	for _, p := range n.h.Network().Peers() {
-		if _, relay := n.relays[p]; !relay && !n.admitted(p) {
-			_ = n.h.Network().ClosePeer(p)
-		}
+		n.closeStranger(p)
 	}
 }
 
diff --git a/protocol/cmd/vectors/invite.go b/protocol/cmd/vectors/invite.go
index 0cd9af7..2916bd0 100644
--- a/protocol/cmd/vectors/invite.go
+++ b/protocol/cmd/vectors/invite.go
@@ -4,8 +4,8 @@ package main
 
 // The lobby's decisions (spec §8.2.1-§8.2.4, block IV1, rules IV-1 to IV-8; model docs/protocol/tla/Invitation.tla).
 // Written from the text of the spec, not from any implementation. Status proposed, scope transport (the lobby is
-// served by the libp2p layer, never by the webview). Step 2 of IV1 writes the reference decisions and sets
-// `enforce` to step-3; the cases themselves do not change.
+// served by the libp2p layer, never by the webview). Enforced from step 3: the reference is protocol/invite (Decide,
+// NextAttempt), through the conformance decoders lobby_decide and lobby_retry; the cases are step 1's, unchanged.
 
 // ldIn is the host's view of one lobby request at the moment it decides (decoder lobby_decide): the request's kind
 // (hello, ask, redeem; answer: a waiting Ask that ends), whether the requester is a member (role > 0, §4.9), whether
@@ -32,7 +32,7 @@ func ld() ldIn {
 // the stream is reset), the reason of a refusal (§20.7), and its effects: an Add signed, the ticket consumed.
 func ldCase(id, desc string, in ldIn, reply string, reason int, sign, consume bool) vector {
 	return vector{
-		ID: id, Status: "proposed", Desc: desc, Decoder: "lobby_decide", Verdict: "accept", Scope: "transport",
+		ID: id, Status: "proposed", Enforce: "step-3", Desc: desc, Decoder: "lobby_decide", Verdict: "accept", Scope: "transport",
 		Context: map[string]any{
 			"kind": in.kind, "member": in.member, "visible": in.visible, "ticket": in.ticket, "fits": in.fits, "fits_now": in.fitsNow,
 			"waiting": in.waiting, "end": in.end, "sign_ok": in.signOK, "elapsed_ms": in.elapsedMs,
@@ -50,7 +50,7 @@ func ldCase(id, desc string, in ldIn, reply string, reason int, sign, consume bo
 // own deadline of the same value from its send; that wait is not a case here.
 func lrCase(id, desc, request, result string, reason, attempts, elapsedMs int, action string, afterMs int, outcome string) vector {
 	return vector{
-		ID: id, Status: "proposed", Desc: desc, Decoder: "lobby_retry", Verdict: "accept", Scope: "transport",
+		ID: id, Status: "proposed", Enforce: "step-3", Desc: desc, Decoder: "lobby_retry", Verdict: "accept", Scope: "transport",
 		Context: map[string]any{"request": request, "result": result, "reason": reason, "attempts": attempts, "elapsed_ms": elapsedMs},
 		Expect:  map[string]any{"action": action, "after_ms": afterMs, "outcome": outcome},
 	}
diff --git a/protocol/conformance/invite.go b/protocol/conformance/invite.go
new file mode 100644
index 0000000..f5f382c
--- /dev/null
+++ b/protocol/conformance/invite.go
@@ -0,0 +1,127 @@
+// SPDX-License-Identifier: MPL-2.0
+
+package conformance
+
+import (
+	"encoding/json"
+	"fmt"
+
+	"github.com/oioio-space/inkwell/protocol/invite"
+)
+
+func init() {
+	decoderTable["lobby_decide"] = decoderSpec{check: (*referenceCase).lobbyDecide}
+	decoderTable["lobby_retry"] = decoderSpec{check: (*referenceCase).lobbyRetry}
+}
+
+// pickName returns the value names maps name to, or an error naming the field.
+func pickName[T any](field, name string, names map[string]T) (T, error) {
+	v, ok := names[name]
+	if !ok {
+		var zero T
+		return zero, fmt.Errorf("context: %s %q", field, name)
+	}
+	return v, nil
+}
+
+// lobbyDecide checks the host's decision on one lobby request (spec §8.2.1-§8.2.4, rules IV-1 to IV-4 and IV-8).
+func (c *referenceCase) lobbyDecide() error {
+	var in struct {
+		Kind           string `json:"kind"`
+		Ticket         string `json:"ticket"`
+		Waiting        string `json:"waiting"`
+		End            string `json:"end"`
+		Member         bool   `json:"member"`
+		Visible        bool   `json:"visible"`
+		Fits           bool   `json:"fits"`
+		FitsNow        bool   `json:"fits_now"`
+		SignOK         bool   `json:"sign_ok"`
+		ElapsedMs      int64  `json:"elapsed_ms"`
+		SinceWelcomeMs int64  `json:"since_welcome_ms"`
+	}
+	if err := c.vector.Decode("context", &in); err != nil {
+		return fmt.Errorf("context: %w", err)
+	}
+	s := invite.Situation{
+		Member: in.Member, Visible: in.Visible, Fits: in.Fits, FitsNow: in.FitsNow, SignOK: in.SignOK,
+		Elapsed: ms(in.ElapsedMs), SinceWelcome: ms(in.SinceWelcomeMs),
+	}
+	var err error
+	if s.Stage, err = pickName("kind", in.Kind, map[string]invite.Stage{
+		"hello": invite.StageHello, "ask": invite.StageAsk, "redeem": invite.StageRedeem, "answer": invite.StageAnswer,
+	}); err != nil {
+		return err
+	}
+	if s.Ticket, err = pickName("ticket", in.Ticket, map[string]bool{"outstanding": true, "none": false}); err != nil {
+		return err
+	}
+	if s.Waiting, err = pickName("waiting", in.Waiting, map[string]invite.Waiting{
+		"none": invite.WaitingNone, "same_peer": invite.WaitingSamePeer, "full": invite.WaitingFull,
+	}); err != nil {
+		return err
+	}
+	if s.End, err = pickName("end", in.End, map[string]invite.End{
+		"none": invite.EndNone, "accept": invite.EndAccept, "decline": invite.EndDecline,
+		"timeout": invite.EndTimeout, "window": invite.EndWindow, "stream": invite.EndStream,
+	}); err != nil {
+		return err
+	}
+	d := invite.Decide(s)
+	if err := c.verdictIs(true); err != nil { // a decision is always accepted
+		return err
+	}
+	answers := map[invite.Answer]string{
+		invite.AnswerNone: "none", invite.AnswerHello: "hello", invite.AnswerWelcome: "welcome",
+		invite.AnswerRefused: "refused", invite.AnswerWait: "wait",
+	}
+	if err := c.matchExpect(map[string]any{"reply": answers[d.Answer], "sign": d.Sign, "consume": d.Consume}); err != nil {
+		return err
+	}
+	// matchExpect leaves "reason" out, a text elsewhere; here it is the registered reason of §20.7 (0: none).
+	var reason int
+	if err := json.Unmarshal(c.expect["reason"], &reason); err != nil {
+		return fmt.Errorf("expectation reason: %w", err)
+	}
+	if reason != int(d.Reason) {
+		return fmt.Errorf("expectation reason: got %d, want %d", d.Reason, reason)
+	}
+	return nil
+}
+
+// lobbyRetry checks the joiner's next step after one attempt (spec §8.2.3, rule IV-5).
+func (c *referenceCase) lobbyRetry() error {
+	var in struct {
+		Request   string `json:"request"`
+		Result    string `json:"result"`
+		Reason    int    `json:"reason"`
+		Attempts  int    `json:"attempts"`
+		ElapsedMs int64  `json:"elapsed_ms"`
+	}
+	if err := c.vector.Decode("context", &in); err != nil {
+		return fmt.Errorf("context: %w", err)
+	}
+	kind, err := pickName("request", in.Request, map[string]invite.RequestKind{"redeem": invite.KindRedeem, "ask": invite.KindAsk})
+	if err != nil {
+		return err
+	}
+	result, err := pickName("result", in.Result, map[string]invite.Result{
+		"welcome": invite.ResultWelcome, "refused": invite.ResultRefused,
+		"transport": invite.ResultTransport, "invalid_reply": invite.ResultInvalidReply,
+	})
+	if err != nil {
+		return err
+	}
+	if (result == invite.ResultRefused) != (in.Reason != 0) {
+		return fmt.Errorf("context: reason %d with result %s", in.Reason, in.Result)
+	}
+	n := invite.NextAttempt(kind, result, in.Attempts, ms(in.ElapsedMs))
+	if err := c.verdictIs(true); err != nil {
+		return err
+	}
+	actions := map[invite.Action]string{invite.ActionDone: "done", invite.ActionRetry: "retry", invite.ActionStop: "stop"}
+	outcomes := map[invite.Outcome]string{
+		invite.OutcomeNone: "", invite.OutcomeClosed: "closed", invite.OutcomeRefused: "refused",
+		invite.OutcomeInvalidReply: "invalid_reply",
+	}
+	return c.matchExpect(map[string]any{"action": actions[n.Action], "after_ms": n.After.Milliseconds(), "outcome": outcomes[n.Outcome]})
+}
diff --git a/protocol/invite/bounds_test.go b/protocol/invite/bounds_test.go
new file mode 100644
index 0000000..c13d0f8
--- /dev/null
+++ b/protocol/invite/bounds_test.go
@@ -0,0 +1,194 @@
+// SPDX-License-Identifier: MPL-2.0
+
+package invite_test
+
+import (
+	"encoding/base32"
+	"strings"
+	"testing"
+	"time"
+
+	"github.com/oioio-space/inkwell/protocol/invite"
+	"github.com/oioio-space/inkwell/protocol/trust"
+)
+
+// The bounds of the ticket text (spec §8.3) and of the lobby messages (spec §8.2), each tested at its edge: the
+// largest value accepted is accepted, the next one refused.
+
+// maxRaw is the largest ticket encoding whose text fits in MaxTextLen (spec §8.3).
+const maxRaw = (invite.MaxTextLen - len("inkwell1:")) * 5 / 8
+
+func rawLen(t *testing.T, text string) int {
+	t.Helper()
+	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(text[len("inkwell1:"):]))
+	if err != nil {
+		t.Fatal(err)
+	}
+	return len(raw)
+}
+
+func addr(short string) string { return short + "/p2p/" + string(testHost) }
+
+// TestTicketTextKeepsWhatFits: every address that fits is kept, in order, up to the text's bound, and the first
+// one left out would not have fitted.
+func TestTicketTextKeepsWhatFits(t *testing.T) {
+	exact := false
+	for last := 1; last <= 255; last++ {
+		tk := sampleTicket()
+		tk.Addrs = []string{addr("/" + strings.Repeat("a", 254)), addr("/" + strings.Repeat("b", last-1))}
+		text := tk.Text()
+		if len(text) > invite.MaxTextLen {
+			t.Fatalf("last %d: Text() is %d bytes, want <= %d", last, len(text), invite.MaxTextLen)
+		}
+		got, err := invite.ParseText(text)
+		if err != nil {
+			t.Fatalf("last %d: ParseText(Text()) = %v", last, err)
+		}
+		exact = exact || len(text) == invite.MaxTextLen
+		if n := len(got.Addrs); n < len(tk.Addrs) {
+			dropped := len(tk.Addrs[n]) - len("/p2p/"+string(testHost))
+			if rawLen(t, text)+1+dropped <= maxRaw {
+				t.Errorf("last %d: an address of %d bytes left out though %d bytes of room remain", last, dropped, maxRaw-rawLen(t, text))
+			}
+		}
+	}
+	if !exact {
+		t.Error("no ticket text reached MaxTextLen exactly: the edge is not tested")
+	}
+}
+
+// TestTicketTextLongestAddress: an address of 255 bytes, the longest, is kept.
+func TestTicketTextLongestAddress(t *testing.T) {
+	tk := sampleTicket()
+	tk.Addrs = []string{addr("/" + strings.Repeat("a", 254))}
+	got, err := invite.ParseText(tk.Text())
+	if err != nil || len(got.Addrs) != 1 || got.Addrs[0] != tk.Addrs[0] {
+		t.Errorf("ParseText(Text()) with a 255-byte address = %v, %v; want it kept", got.Addrs, err)
+	}
+}
+
+// TestTicketTextSixteenAddresses: 16 addresses, the most, are kept and parsed.
+func TestTicketTextSixteenAddresses(t *testing.T) {
+	tk := sampleTicket()
+	tk.Addrs = nil
+	for i := range 17 {
+		tk.Addrs = append(tk.Addrs, addr("/ip4/10.0.0."+strings.Repeat("1", i%3+1)))
+	}
+	got, err := invite.ParseText(tk.Text())
+	if err != nil || len(got.Addrs) != 16 {
+		t.Errorf("ParseText(Text()) of 17 addresses = %d addresses, %v; want 16", len(got.Addrs), err)
+	}
+}
+
+// TestTicketTextAddressCharacters: an address is printable ASCII: '~' is, a space is not.
+func TestTicketTextAddressCharacters(t *testing.T) {
+	tk := sampleTicket()
+	tk.Addrs = []string{addr("/dns/a~b")}
+	if got, err := invite.ParseText(tk.Text()); err != nil || len(got.Addrs) != 1 {
+		t.Errorf("ParseText(an address with ~) = %v, %v; want it kept", got.Addrs, err)
+	}
+	tk.Addrs = []string{addr("/dns/a b")}
+	if _, err := invite.ParseText(tk.Text()); err == nil {
+		t.Error("ParseText(an address with a space) = nil, want an error")
+	}
+}
+
+// TestParseTextLengths: a text of exactly MaxTextLen parses, and so does one padded with spaces to twice that.
+func TestParseTextLengths(t *testing.T) {
+	var text string
+	for last := 1; last <= 255 && len(text) != invite.MaxTextLen; last++ {
+		tk := sampleTicket()
+		tk.Addrs = []string{addr("/" + strings.Repeat("a", 254)), addr("/" + strings.Repeat("b", last-1))}
+		text = tk.Text()
+	}
+	if len(text) != invite.MaxTextLen {
+		t.Fatal("no ticket text of exactly MaxTextLen")
+	}
+	if _, err := invite.ParseText(text); err != nil {
+		t.Errorf("ParseText(a text of MaxTextLen) = %v", err)
+	}
+	padded := text + strings.Repeat(" ", invite.MaxTextLen)
+	if _, err := invite.ParseText(padded); err != nil {
+		t.Errorf("ParseText(a text padded to twice MaxTextLen) = %v", err)
+	}
+	if _, err := invite.ParseText(padded + " "); err == nil {
+		t.Error("ParseText(longer than twice MaxTextLen) = nil, want an error")
+	}
+}
+
+// TestTicketLatestExpiry: the latest expiry the text takes, 2^62 s, is accepted.
+func TestTicketLatestExpiry(t *testing.T) {
+	tk := sampleTicket()
+	tk.Expires = time.Unix(1<<62, 0).UTC()
+	if got, err := invite.ParseText(tk.Text()); err != nil || !got.Expires.Equal(tk.Expires) {
+		t.Errorf("ParseText(expiry 2^62 s) = %v, %v; want accepted", got.Expires, err)
+	}
+	tk.Expires = time.Unix(1<<62+1, 0).UTC()
+	if _, err := invite.ParseText(tk.Text()); err == nil {
+		t.Error("ParseText(expiry 2^62 + 1 s) = nil, want an error")
+	}
+}
+
+// TestReplyBounds: a Welcome of exactly MaxReply bytes, of 1024 ops and with a 512-byte root decodes; every
+// registered reason decodes, and only those.
+func TestReplyBounds(t *testing.T) {
+	g, _ := trust.Genesis(testDevice(t), "book", "automerge:x")
+	// Large genesis ops (a long name and root), their count and the Welcome's root chosen to end on MaxReply.
+	var big trust.Op
+	n, rest := 0, -1
+	for name := 1; name <= trust.MaxName && (rest < 0 || rest > trust.MaxRootURL); name++ {
+		big, _ = trust.Genesis(testDevice(t), strings.Repeat("n", name), strings.Repeat("r", trust.MaxRootURL))
+		each := 4 + len(trust.Encode(big))
+		n = (invite.MaxReply - 5) / each
+		rest = invite.MaxReply - 5 - n*each
+	}
+	if rest > trust.MaxRootURL || n > 1024 {
+		t.Fatalf("cannot build a Welcome of exactly MaxReply: %d ops, root of %d bytes", n, rest)
+	}
+	url := strings.Repeat("u", rest)
+	ops := make([]trust.Op, n)
+	for i := range ops {
+		ops[i] = big
+	}
+	b := invite.Reply{Kind: invite.ReplyWelcome, RootURL: url, Ops: ops}.Encode()
+	if len(b) != invite.MaxReply {
+		t.Fatalf("built a Welcome of %d bytes, want %d", len(b), invite.MaxReply)
+	}
+	if _, err := invite.DecodeReply(b); err != nil {
+		t.Errorf("DecodeReply(a Welcome of MaxReply bytes) = %v", err)
+	}
+	long := invite.Reply{Kind: invite.ReplyWelcome, RootURL: strings.Repeat("u", trust.MaxRootURL), Ops: ops[:1]}.Encode()
+	if _, err := invite.DecodeReply(long); err != nil {
+		t.Errorf("DecodeReply(a root of 512 bytes) = %v", err)
+	}
+	most := make([]trust.Op, 1024)
+	for i := range most {
+		most[i] = g
+	}
+	if len(invite.Reply{Kind: invite.ReplyWelcome, Ops: most}.Encode()) <= invite.MaxReply {
+		if _, err := invite.DecodeReply(invite.Reply{Kind: invite.ReplyWelcome, Ops: most}.Encode()); err != nil {
+			t.Errorf("DecodeReply(1024 ops) = %v", err)
+		}
+	} else {
+		t.Fatal("1024 genesis ops do not fit in a reply: the edge is not tested")
+	}
+	for r := range invite.ReasonTooLarge + 2 {
+		_, err := invite.DecodeReply([]byte{byte(invite.ReplyRefused), byte(r)})
+		if valid := r >= invite.ReasonInvalid && r <= invite.ReasonTooLarge; (err == nil) != valid {
+			t.Errorf("DecodeReply(Refused %d) = %v, want valid %v", r, err, valid)
+		}
+	}
+}
+
+// TestRetryAttemptsBound: a fourth attempt is the last, even with time left (an Ask), and no attempt is not one.
+func TestRetryAttemptsBound(t *testing.T) {
+	if n := invite.NextAttempt(invite.KindAsk, invite.ResultTransport, invite.RetryAttempts, 0); n.Action != invite.ActionStop {
+		t.Errorf("IV-5: NextAttempt after the 4th attempt of an Ask at 0 s = %+v, want stop", n)
+	}
+	if n := invite.NextAttempt(invite.KindAsk, invite.ResultTransport, invite.RetryAttempts-1, 0); n.Action != invite.ActionRetry {
+		t.Errorf("IV-5: NextAttempt after the 3rd attempt of an Ask at 0 s = %+v, want a retry", n)
+	}
+	if n := invite.NextAttempt(invite.KindAsk, invite.ResultTransport, 0, 0); n.Action != invite.ActionStop {
+		t.Errorf("IV-5: NextAttempt after no attempt = %+v, want stop", n)
+	}
+}
diff --git a/protocol/invite/decide.go b/protocol/invite/decide.go
new file mode 100644
index 0000000..f8795d3
--- /dev/null
+++ b/protocol/invite/decide.go
@@ -0,0 +1,271 @@
+// SPDX-License-Identifier: MPL-2.0
+
+package invite
+
+import (
+	"time"
+
+	transport "github.com/oioio-space/inkwell/protocol"
+)
+
+// The lobby's decisions (spec §8.2.1-§8.2.4, rules IV-1 to IV-8; model docs/protocol/tla/Invitation.tla). They are
+// pure: the host gathers what it sees at the moment it decides into a [Situation], and the joiner what an attempt
+// gave; time is passed in, never read.
+const (
+	// DecisionTimeout is D_dec (rule IV-3).
+	DecisionTimeout = transport.LobbyDecisionTimeout
+	// AskTimeout is T_ask (rule IV-4).
+	AskTimeout = transport.LobbyAskTimeout
+	// WelcomeInterval is the least time between two Welcomes to one peer (rule IV-8).
+	WelcomeInterval = transport.LobbyWelcomeInterval
+	// RetryAttempts bounds the attempts of one request, the first included (rule IV-5).
+	RetryAttempts = transport.LobbyRetryAttempts
+	// RetryDelay is the wait before the first retry, doubled before each next one (rule IV-5).
+	RetryDelay = transport.LobbyRetryDelay
+)
+
+// Stage says what the host decides on.
+type Stage byte
+
+// The stages of a lobby request at the host.
+const (
+	// StageHello is a Hello just read.
+	StageHello Stage = iota + 1
+	// StageAsk is an Ask just read.
+	StageAsk
+	// StageRedeem is a Redeem just read.
+	StageRedeem
+	// StageAnswer is a waiting Ask that ends, by [Situation.End].
+	StageAnswer
+)
+
+// Waiting is what already waits for a person when an Ask arrives.
+type Waiting byte
+
+// The waiting states of [Situation.Waiting].
+const (
+	// WaitingNone: room for this peer's Ask.
+	WaitingNone Waiting = iota
+	// WaitingSamePeer: an Ask of this peer already waits.
+	WaitingSamePeer
+	// WaitingFull: as many Asks wait as the host takes.
+	WaitingFull
+)
+
+// End is how a waiting Ask ended (rule IV-4).
+type End byte
+
+// The ends of a waiting Ask.
+const (
+	// EndNone: it has not ended.
+	EndNone End = iota
+	// EndAccept: a person accepted it; the decision of IV-3 follows.
+	EndAccept
+	// EndDecline: a person refused it.
+	EndDecline
+	// EndTimeout: nobody answered within [AskTimeout].
+	EndTimeout
+	// EndWindow: the window « visible » ended, by itself or closed by a person.
+	EndWindow
+	// EndStream: its stream ended; the request is withdrawn.
+	EndStream
+)
+
+// Situation is the host's view of one request at the moment it decides.
+type Situation struct {
+	// Elapsed is the time since the request was read (an Ask: since its acceptance).
+	Elapsed time.Duration
+	// SinceWelcome is the time since this peer's last Welcome; negative when there was none.
+	SinceWelcome time.Duration
+	// Stage says what is decided.
+	Stage Stage
+	// Waiting is what waits already (StageAsk).
+	Waiting Waiting
+	// End is how the Ask ended (StageAnswer).
+	End End
+	// Member: the requester's authenticated key has a role in the list (§4.9), suspended or not.
+	Member bool
+	// Visible: the window « visible » is open.
+	Visible bool
+	// Ticket: the secret names an outstanding ticket of the host, for this project, before its expiry (StageRedeem).
+	Ticket bool
+	// Fits: the Welcome of the current list plus one Add (at most [trust.MaxOpSize] bytes and its 4-byte length)
+	// fits in [MaxReply].
+	Fits bool
+	// FitsNow: the Welcome of the current list fits in [MaxReply]. Fits implies FitsNow.
+	FitsNow bool
+	// SignOK: signing, applying and writing the Add succeeds. A host decides with true, and decides again with
+	// false when its signature failed.
+	SignOK bool
+}
+
+// Answer is what the host sends back.
+type Answer byte
+
+// The answers of a [Decision].
+const (
+	// AnswerNone: no answer, the stream is reset.
+	AnswerNone Answer = iota
+	// AnswerHello: the host says who it is.
+	AnswerHello
+	// AnswerWelcome: the Welcome of the list.
+	AnswerWelcome
+	// AnswerRefused: a Refused with [Decision.Reason].
+	AnswerRefused
+	// AnswerWait: the Ask is registered and waits for a person.
+	AnswerWait
+)
+
+// Decision is the host's decision on a [Situation].
+type Decision struct {
+	// Answer is what is sent back.
+	Answer Answer
+	// Reason is set for [AnswerRefused].
+	Reason Reason
+	// Sign: an Add of the requester is signed and applied before the Welcome.
+	Sign bool
+	// Consume: the ticket is consumed, in the same step as the Add.
+	Consume bool
+}
+
+func refused(r Reason) Decision { return Decision{Answer: AnswerRefused, Reason: r} }
+
+// Decide returns the host's decision on s (rules IV-1 to IV-4 and IV-8). A refusal and no answer change nothing: only
+// a stranger's Redeem of an outstanding ticket or an accepted Ask signs, and only a Redeem consumes.
+func Decide(s Situation) Decision {
+	switch s.Stage {
+	case StageHello:
+		if s.Visible {
+			return Decision{Answer: AnswerHello}
+		}
+		return Decision{}
+	case StageAsk:
+		if !s.Member {
+			switch {
+			case !s.Visible:
+				return Decision{}
+			case s.Waiting != WaitingNone:
+				return refused(ReasonBusy)
+			}
+			return Decision{Answer: AnswerWait}
+		}
+	case StageAnswer:
+		switch s.End {
+		case EndAccept:
+		case EndDecline, EndTimeout, EndWindow:
+			return refused(ReasonDeclined)
+		default:
+			return Decision{} // withdrawn with its stream (IV-4)
+		}
+	case StageRedeem:
+	default:
+		return Decision{}
+	}
+	// IV-3, in order; IV-8 bounds the Welcomes.
+	tooSoon := s.SinceWelcome >= 0 && s.SinceWelcome < WelcomeInterval
+	if s.Member { // IV-2: the Welcome of the current list, nothing signed
+		switch {
+		case tooSoon:
+			return Decision{}
+		case !s.FitsNow:
+			return refused(ReasonTooLarge)
+		}
+		return Decision{Answer: AnswerWelcome}
+	}
+	switch {
+	case s.Stage == StageRedeem && !s.Ticket:
+		return refused(ReasonInvalid)
+	case !s.Fits:
+		return refused(ReasonTooLarge)
+	case s.Elapsed >= DecisionTimeout || !s.SignOK:
+		return refused(ReasonFailed)
+	case tooSoon:
+		return Decision{}
+	}
+	return Decision{Answer: AnswerWelcome, Sign: true, Consume: s.Stage == StageRedeem}
+}
+
+// Result is what one attempt of the joiner gave.
+type Result byte
+
+// The results of an attempt.
+const (
+	// ResultWelcome: a Welcome that verifies.
+	ResultWelcome Result = iota + 1
+	// ResultRefused: a Refused.
+	ResultRefused
+	// ResultTransport: the stream reset, no answer before the attempt's deadline, or the connection closed.
+	ResultTransport
+	// ResultInvalidReply: a reply that is malformed or does not verify.
+	ResultInvalidReply
+)
+
+// Action is the joiner's next step.
+type Action byte
+
+// The actions of a [Next].
+const (
+	// ActionDone: joined.
+	ActionDone Action = iota + 1
+	// ActionRetry: reconnect and send the same request again after [Next.After].
+	ActionRetry
+	// ActionStop: the request ends with [Next.Outcome].
+	ActionStop
+)
+
+// Outcome is what the person sees when a request stops.
+type Outcome byte
+
+// The outcomes of a stopped request.
+const (
+	// OutcomeNone: not stopped.
+	OutcomeNone Outcome = iota
+	// OutcomeClosed: no attempt is possible any more, « connexion perdue ».
+	OutcomeClosed
+	// OutcomeRefused: the host refused.
+	OutcomeRefused
+	// OutcomeInvalidReply: the host's reply is malformed or does not verify.
+	OutcomeInvalidReply
+)
+
+// Next is the joiner's next step after an attempt.
+type Next struct {
+	// After is the wait before the retry (ActionRetry).
+	After time.Duration
+	// Action is the step.
+	Action Action
+	// Outcome is set for ActionStop.
+	Outcome Outcome
+}
+
+// Deadline returns the start budget of a request of kind, from its first send, which is also each attempt's own
+// deadline from its send (rules IV-5, IV-7): 30 s for a Redeem, 150 s for an Ask. Any other kind has no retry.
+func Deadline(kind RequestKind) time.Duration {
+	if kind == KindAsk {
+		return transport.LobbyAskDeadline
+	}
+	return transport.LobbyRedeemDeadline
+}
+
+// NextAttempt returns the joiner's next step (rule IV-5) after its attempts-th attempt of a request of kind gave
+// result, elapsed after the first send. Only a transport failure is retried, after 2, 4 then 8 s, at most
+// [RetryAttempts] attempts in all, each starting within [Deadline] of the first send.
+func NextAttempt(kind RequestKind, result Result, attempts int, elapsed time.Duration) Next {
+	switch result {
+	case ResultWelcome:
+		return Next{Action: ActionDone}
+	case ResultRefused:
+		return Next{Action: ActionStop, Outcome: OutcomeRefused}
+	case ResultTransport:
+	default:
+		return Next{Action: ActionStop, Outcome: OutcomeInvalidReply}
+	}
+	if attempts < 1 || attempts >= RetryAttempts {
+		return Next{Action: ActionStop, Outcome: OutcomeClosed}
+	}
+	after := RetryDelay << (attempts - 1)
+	if elapsed+after >= Deadline(kind) {
+		return Next{Action: ActionStop, Outcome: OutcomeClosed}
+	}
+	return Next{Action: ActionRetry, After: after}
+}
diff --git a/protocol/invite/decide_test.go b/protocol/invite/decide_test.go
new file mode 100644
index 0000000..047f50f
--- /dev/null
+++ b/protocol/invite/decide_test.go
@@ -0,0 +1,160 @@
+// SPDX-License-Identifier: MPL-2.0
+
+package invite_test
+
+import (
+	"testing"
+	"time"
+
+	"github.com/oioio-space/inkwell/protocol/conformance"
+	"github.com/oioio-space/inkwell/protocol/invite"
+)
+
+// runCorpus runs the cases of decoder in vectors/invite.json through the reference (Decide, NextAttempt, by
+// protocol/conformance), here as well as in protocol/conformance, so that mutation testing of this package sees them.
+func runCorpus(t *testing.T, decoder string) {
+	t.Helper()
+	mine := func(v conformance.Vector) bool { return v.File == "invite.json" && v.Decoder == decoder }
+	results, err := conformance.Run(conformance.StepFromEnv(), func(v conformance.Vector) error {
+		if !mine(v) {
+			return nil
+		}
+		return conformance.Reference(v)
+	})
+	if err != nil {
+		t.Fatal(err)
+	}
+	n := 0
+	for _, r := range results {
+		if !mine(r.Vector) {
+			continue
+		}
+		n++
+		if !r.Passed {
+			var desc string
+			_ = r.Vector.Decode("description", &desc)
+			t.Errorf("%s: %s\n%v", r.Vector.ID, desc, r.Err)
+		}
+	}
+	if n == 0 {
+		t.Fatalf("invite.json has no %s case", decoder)
+	}
+}
+
+// TestDecideVectors runs every lobby_decide case of invite.json through Decide (spec §8.2.1-§8.2.4).
+func TestDecideVectors(t *testing.T) { runCorpus(t, "lobby_decide") }
+
+// TestRetryVectors runs every lobby_retry case of invite.json through NextAttempt (spec §8.2.3, rule IV-5).
+func TestRetryVectors(t *testing.T) { runCorpus(t, "lobby_retry") }
+
+// checkDecision returns the first rule s and d break: what any decision must keep (rules IV-1 to IV-4, IV-8).
+func checkDecision(s invite.Situation, d invite.Decision) string {
+	tooSoon := s.SinceWelcome >= 0 && s.SinceWelcome < invite.WelcomeInterval
+	decides := s.Stage == invite.StageRedeem || (s.Stage == invite.StageAnswer && s.End == invite.EndAccept) ||
+		(s.Stage == invite.StageAsk && s.Member)
+	admissible := s.Fits && s.SignOK && s.Elapsed < invite.DecisionTimeout && !tooSoon && decides &&
+		(s.Stage != invite.StageRedeem || s.Ticket)
+	switch {
+	case d.Answer != invite.AnswerWelcome && (d.Sign || d.Consume):
+		return "IV-3 refusal changed state: a refusal or no answer signed or consumed"
+	case (d.Answer == invite.AnswerRefused) != (d.Reason != 0):
+		return "IV-3: a reason without a refusal, or a refusal without a reason"
+	case s.Member && d.Sign:
+		return "IV-2: a member's request signed"
+	case d.Consume && (!d.Sign || s.Stage != invite.StageRedeem):
+		return "IV-3: a ticket consumed without the Add of a Redeem"
+	case d.Sign && !admissible:
+		return "IV-3 order: an Add signed though a step before it failed"
+	case d.Answer == invite.AnswerWelcome && !decides:
+		return "IV-2: a Welcome to a request that does not decide (Hello, a stranger's Ask, an Ask that ended)"
+	case d.Answer == invite.AnswerWelcome && tooSoon:
+		return "IV-8: a second Welcome to one peer within 2 s"
+	case d.Answer == invite.AnswerWelcome && !s.FitsNow:
+		return "IV-2: a Welcome over 262 144 bytes"
+	case decides && s.Member && !tooSoon && d.Answer != pick(s.FitsNow, invite.AnswerWelcome, invite.AnswerRefused):
+		return "IV-3 order: a member's request is answered by its Welcome, or TooLarge"
+	case decides && !s.Member && s.Stage == invite.StageRedeem && !s.Ticket && d.Reason != invite.ReasonInvalid:
+		return "IV-3 order: a stranger's Redeem without an outstanding ticket is Invalid, whatever follows"
+	case decides && !s.Member && (s.Stage != invite.StageRedeem || s.Ticket) && !s.Fits && d.Reason != invite.ReasonTooLarge:
+		return "IV-3 order: a stranger's Welcome that would not fit is TooLarge, before the signature"
+	case decides && !s.Member && (s.Stage != invite.StageRedeem || s.Ticket) && s.Fits && (!s.SignOK || s.Elapsed >= invite.DecisionTimeout) &&
+		d.Reason != invite.ReasonFailed:
+		return "IV-3 decision deadline: a signature that fails or comes past 10 s is Failed"
+	case decides && !s.Member && (s.Stage != invite.StageRedeem || s.Ticket) && s.Fits && s.SignOK && s.Elapsed < invite.DecisionTimeout &&
+		!tooSoon && !d.Sign:
+		return "IV-1: an admissible stranger is not admitted"
+	}
+	return ""
+}
+
+func pick[T any](c bool, a, b T) T {
+	if c {
+		return a
+	}
+	return b
+}
+
+// TestDecideInvariants checks every decision over the whole finite domain of a Situation (rules IV-1 to IV-4, IV-8).
+func TestDecideInvariants(t *testing.T) {
+	bools := []bool{false, true}
+	n := 0
+	for stage := invite.StageHello; stage <= invite.StageAnswer; stage++ {
+		for waiting := invite.WaitingNone; waiting <= invite.WaitingFull; waiting++ {
+			for end := invite.EndNone; end <= invite.EndStream; end++ {
+				for _, elapsed := range []time.Duration{0, invite.DecisionTimeout - time.Millisecond, invite.DecisionTimeout} {
+					for _, since := range []time.Duration{-time.Millisecond, 0, invite.WelcomeInterval - time.Millisecond, invite.WelcomeInterval} {
+						for flags := range 1 << 6 {
+							b := func(i int) bool { return bools[flags>>i&1] }
+							s := invite.Situation{
+								Stage: stage, Waiting: waiting, End: end, Elapsed: elapsed, SinceWelcome: since,
+								Member: b(0), Visible: b(1), Ticket: b(2), Fits: b(3), FitsNow: b(3) || b(4), SignOK: b(5),
+							}
+							if why := checkDecision(s, invite.Decide(s)); why != "" {
+								t.Fatalf("%s\nDecide(%+v) = %+v", why, s, invite.Decide(s))
+							}
+							n++
+						}
+					}
+				}
+			}
+		}
+	}
+	t.Logf("%d situations", n)
+}
+
+// FuzzDecide checks the invariants of Decide and NextAttempt on arbitrary inputs, out-of-range ones included.
+func FuzzDecide(f *testing.F) {
+	f.Add(byte(invite.StageRedeem), byte(0), byte(0), byte(0b101100), int64(0), int64(-1), byte(invite.ResultTransport), 1)
+	f.Add(byte(invite.StageAnswer), byte(0), byte(invite.EndAccept), byte(0b111001), int64(9999), int64(1999), byte(invite.ResultRefused), 4)
+	f.Fuzz(func(t *testing.T, stage, waiting, end, flags byte, elapsedMs, sinceMs int64, result byte, attempts int) {
+		b := func(i int) bool { return flags>>i&1 == 1 }
+		s := invite.Situation{
+			Stage: invite.Stage(stage), Waiting: invite.Waiting(waiting), End: invite.End(end),
+			Elapsed: time.Duration(elapsedMs), SinceWelcome: time.Duration(sinceMs),
+			Member: b(0), Visible: b(1), Ticket: b(2), Fits: b(3), FitsNow: b(3) || b(4), SignOK: b(5),
+		}
+		d := invite.Decide(s)
+		if invite.Stage(stage) < invite.StageHello || invite.Stage(stage) > invite.StageAnswer {
+			if d != (invite.Decision{}) {
+				t.Fatalf("Decide(unknown stage %d) = %+v, want no answer", stage, d)
+			}
+			return
+		}
+		if why := checkDecision(s, d); why != "" {
+			t.Fatalf("%s\nDecide(%+v) = %+v", why, s, d)
+		}
+		for _, kind := range []invite.RequestKind{invite.KindRedeem, invite.KindAsk} {
+			n := invite.NextAttempt(kind, invite.Result(result), attempts, time.Duration(elapsedMs))
+			switch {
+			case n.Action == invite.ActionRetry && (invite.Result(result) != invite.ResultTransport || attempts < 1 ||
+				attempts >= invite.RetryAttempts || time.Duration(elapsedMs)+n.After >= invite.Deadline(kind) ||
+				n.After != invite.RetryDelay<<(attempts-1)):
+				t.Fatalf("IV-5: NextAttempt(%d, %d, %d, %d) = %+v: a retry out of the schedule", kind, result, attempts, elapsedMs, n)
+			case (n.Action == invite.ActionStop) != (n.Outcome != invite.OutcomeNone):
+				t.Fatalf("IV-5: NextAttempt(%d, %d, %d, %d) = %+v: a stop without an outcome", kind, result, attempts, elapsedMs, n)
+			case n.Action == invite.ActionDone && invite.Result(result) != invite.ResultWelcome:
+				t.Fatalf("IV-5: NextAttempt(%d, %d, %d, %d) = %+v: done without a Welcome", kind, result, attempts, elapsedMs, n)
+			}
+		}
+	})
+}
diff --git a/protocol/limits.go b/protocol/limits.go
index c51a60b..7f35f38 100644
--- a/protocol/limits.go
+++ b/protocol/limits.go
@@ -113,6 +113,23 @@ const (
 	MaxLobbyReply = 262144
 	// LobbyProcessingTimeout is the time allowed to process a lobby request (§16, lobby row).
 	LobbyProcessingTimeout = 3 * time.Minute
+	// LobbyDecisionTimeout is D_dec: a decision that has not signed this long after its request was read (an Ask:
+	// after its acceptance) no longer signs and answers Failed (§16, lobby row; §8.2.1, rule IV-3).
+	LobbyDecisionTimeout = 10 * time.Second
+	// LobbyAskTimeout is T_ask: how long a stranger's Ask waits for a person's answer (§16, lobby row; rule IV-4).
+	LobbyAskTimeout = 2 * time.Minute
+	// LobbyWelcomeInterval is the least time between two Welcomes to one peer (§16, lobby row; rule IV-8).
+	LobbyWelcomeInterval = 2 * time.Second
+	// LobbyRetryAttempts is how many times a joiner sends one request, the first included (§16, lobby row; IV-5).
+	LobbyRetryAttempts = 4
+	// LobbyRetryDelay is the wait before the joiner's first retry, doubled before each next one: 2, 4 then 8 s (§16,
+	// lobby row; rule IV-5).
+	LobbyRetryDelay = 2 * time.Second
+	// LobbyRedeemDeadline is a Redeem's start budget from its first send, and each attempt's own deadline from its
+	// send (§16, lobby row; rules IV-5, IV-7).
+	LobbyRedeemDeadline = 30 * time.Second
+	// LobbyAskDeadline is an Ask's start budget and each attempt's deadline: T_ask + 30 s (§16, lobby row; IV-5, IV-7).
+	LobbyAskDeadline = LobbyAskTimeout + LobbyRedeemDeadline
 	// MaxHello is the maximum size of a HELLO message, in bytes (§16, HELLO row).
 	MaxHello = 1024
 	// HelloTimeout is the time allowed to complete the HELLO exchange (§16, HELLO row).
diff --git a/protocol/testdata/limits.json b/protocol/testdata/limits.json
index 73fd5e2..67622df 100644
--- a/protocol/testdata/limits.json
+++ b/protocol/testdata/limits.json
@@ -115,12 +115,19 @@
     }
   },
   {
-    "row": "| salon | requête 4096 o / 10 s ; réponse 262 144 o ; traitement 3 min | — | flux fermé | nouvelle requête |",
+    "row": "| salon | requête 4096 o / 10 s ; réponse 262 144 o ; traitement 3 min ; décision signée en 10 s au plus ; Ask : réponse en 120 s ; un Welcome par pair toutes les 2 s ; reprise : 4 essais, après 2, 4 puis 8 s, dans 30 s (Redeem) ou 150 s (Ask) depuis le premier envoi | par pair | flux fermé ; débit : réinitialisé sans réponse | nouvelle requête ; reprise (IV-5) |",
     "constants": {
       "MaxLobbyRequest": "4096",
       "LobbyRequestTimeout": "10000000000",
       "MaxLobbyReply": "262144",
-      "LobbyProcessingTimeout": "180000000000"
+      "LobbyProcessingTimeout": "180000000000",
+      "LobbyDecisionTimeout": "10000000000",
+      "LobbyAskTimeout": "120000000000",
+      "LobbyWelcomeInterval": "2000000000",
+      "LobbyRetryAttempts": "4",
+      "LobbyRetryDelay": "2000000000",
+      "LobbyRedeemDeadline": "30000000000",
+      "LobbyAskDeadline": "150000000000"
     }
   },
   {
diff --git a/scripts/netsim/mutants.toml b/scripts/netsim/mutants.toml
index 87d6e61..31d1011 100644
--- a/scripts/netsim/mutants.toml
+++ b/scripts/netsim/mutants.toml
@@ -5040,3 +5040,107 @@ why = "a menu item that no location gives sits in the Insert menu"
 file = "frontend/src/ui/command/InsertMenu.svelte"
 before = "      {#if lang.note}"
 after = "      <button type=\"button\" class=\"mi\" role=\"menuitem\">x</button>\n      {#if lang.note}"
+
+# Block IV1 (spec §8.2, rules IV-1 to IV-9; ADR 0046; plan docs/plans/2026-11-28-iv1-invitation.md): the Go mutants of
+# gates/IV1.toml, criterion `mutants`, with the frozen tuples (kind, pkg, test, expect); only the anchors are step 2's.
+[[mutant]]
+id = "MG1"
+block = "IV1"
+kind = "go"
+pkg = "./internal/invite/"
+test = "TestRedeemAfterLostWelcome"
+expect = "IV-2 lost Welcome"
+clause = "IV-2 lost Welcome"
+why = "a Redeem is decided as a stranger's even when the device is a member: the ticket its admission consumed refuses the retry (today's code)"
+[[mutant.edit]]
+file = "internal/invite/flow.go"
+before = "Stage: stage, Member: h.cfg.List.Role(key) > 0,"
+after = "Stage: stage, Member: h.cfg.List.Role(key) > 0 && stage != p.StageRedeem,"
+
+[[mutant]]
+id = "MG2"
+block = "IV1"
+kind = "go"
+pkg = "./internal/app/"
+test = "TestJoinRetriesAfterLostWelcome"
+expect = "IV-5 lost Welcome"
+clause = "IV-5 lost Welcome"
+why = "enter makes one attempt: a transport failure ends the join (today's app)"
+[[mutant.edit]]
+file = "internal/app/invites.go"
+before = "\t\tcase invite.ActionStop:\n\t\t\treturn nil, err\n\t\t}"
+after = "\t\tdefault:\n\t\t\treturn nil, err\n\t\t}"
+
+[[mutant]]
+id = "MG3"
+block = "IV1"
+kind = "go"
+pkg = "./internal/invite/"
+test = "TestRefusalChangesNothing"
+expect = "IV-3 refusal changed state"
+clause = "IV-3 refusal changed state"
+why = "the Add is signed before the size check (review 2026-11-14, finding 1)"
+[[mutant.edit]]
+file = "internal/invite/flow.go"
+before = "s.FitsNow, s.Fits = len(welcome) <= MaxReply, len(welcome)+4+trust.MaxOpSize <= MaxReply"
+after = "s.FitsNow, s.Fits = true, true"
+
+[[mutant]]
+id = "MG4"
+block = "IV1"
+kind = "go"
+pkg = "./internal/transport/p2p/"
+test = "TestLobbyContextEndsWithStream"
+expect = "IV-4 stream end"
+clause = "IV-4 stream end"
+why = "the lobby handler's context is the node's, not the stream's: a withdrawn Ask stays acceptable (review 2026-11-14, finding 2)"
+[[mutant.edit]]
+file = "internal/transport/p2p/lobby.go"
+before = "\t\tcancel() // the stream ended: so does the request\n"
+after = "\n"
+
+[[mutant]]
+id = "MG5"
+block = "IV1"
+kind = "go"
+pkg = "./internal/transport/p2p/"
+test = "TestSweepSparesLobbyExchange"
+expect = "IV-6 exchange cut"
+clause = "IV-6 exchange cut"
+why = "the end of a stranger window closes a connection whose lobby exchange is in progress"
+[[mutant.edit]]
+file = "internal/transport/p2p/lobby.go"
+before = "!relay && !n.inLobby(p) && !n.admitted(p)"
+after = "!relay && !n.admitted(p)"
+
+[[mutant]]
+id = "MG6"
+block = "IV1"
+kind = "go"
+pkg = "./internal/app/"
+test = "TestJoinWindowLastsTheRequest"
+expect = "IV-7 join window"
+clause = "IV-7 join window"
+why = "a fixed 2 min join window counted before the connection: it closes the host's link before its Declined (D2, today's app)"
+[[mutant.edit]]
+file = "internal/app/invites.go"
+before = "\tinv.joinUntil = untilClosed\n"
+after = "\tinv.joinUntil = inv.now().Add(2 * time.Minute)\n"
+
+[[mutant]]
+id = "MG7"
+block = "IV1"
+kind = "go"
+pkg = "./internal/invite/"
+test = "TestMemberWelcomeTooLarge"
+expect = "IV-2 member too large"
+clause = "IV-2 member too large"
+why = "a member's Welcome is sent without the size check: the list grew past 262 144 bytes since its admission (review C1)"
+[[mutant.edit]]
+file = "internal/invite/flow.go"
+before = "s.FitsNow, s.Fits = len(welcome) <= MaxReply,"
+after = "s.FitsNow, s.Fits = true,"
+[[mutant.edit]]
+file = "internal/invite/flow.go"
+before = "\t\tif len(welcome) > MaxReply { // the list grew while this request was decided: never send an oversize Welcome\n\t\t\treturn refuse(ReasonTooLarge), true\n\t\t}\n"
+after = ""
```
