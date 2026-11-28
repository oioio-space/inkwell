# IV1 second review round: C1 only, and a final verdict

You reviewed this block's spec in round 1 (your answer is below, cut at its end). Finding C1 (major: no size check on a member's request, IV-2) was applied. Review ONLY: (1) whether the C1 fix is correct and complete (rule, model property WelcomeFits, mutant MI19, vectors, the named test), (2) whether the side effect on MI4/MI18 (raising the list limit to 2 ops) is sound, (3) a final verdict on the whole spec: freeze, freeze after fixes (list them), or redesign. Answer in at most 40 lines.

## Round 1 answer
**1. Root cause (§2 du plan)**  
Le §2 démontre la cause : le commit (consommation du ticket et signature de l’Add) survient **avant** la livraison du Welcome, et l’opération n’est pas rejouable.  
- Le code de `Host.redeem` (`internal/invite/flow.go:334-347`) appelle `take` (`:351-368`) qui **détruit** le ticket, puis `admit` (`:428-444`) qui signe et diffuse l’ajout avant d’écrire le Welcome une seule fois (`internal/transport/p2p/lobby.go:79-87`). Un second Redeem du même secret trouve le ticket absent et reçoit `ReasonInvalid` (`:339-341`).  
- Les preuves CI (run 44067599148) montrent exactement l’état résultant : Bob est signé (Alice et Carol voient son Add), mais lui n’a jamais reçu le projet.  
- Le témoin Go reproduit ce défaut 10/10 en ne perdant que le premier Welcome après la signature.  

Le déclencheur exact de la fermeture du circuit de Bob reste inconnu, mais cela ne change rien à la cause racine. Aucun élément des preuves CI n’est incohérent avec cette cause.

**2. Sûreté de IV-2**  
Un membre byzantin ne peut rien apprendre de nouveau (la liste lui est déjà due par SET, §6.1), ni provoquer une signature (IV-2 ne signe rien). Un inconnu ne peut pas utiliser IV-2 car la règle ne s’applique qu’aux membres.  
- L’amplification de trafic est bornée par IV-8 (un Welcome par pair toutes les 2 s).  
- IV-2 ne casse pas le refus grossier : pour un inconnu, tout secret donne `1 Invalid`. Pour le demandeur lui‑même, il sait déjà s’il est membre ; il n’y a donc pas d’oracle accessible à autrui.  

**3. Ordre et atomicité de IV-3**  
L’ordre est complet : membre → ticket ou accord → taille → signature → consommation du ticket (dans la même étape).  
- L’atomicité « ticket consommé dans la même étape que l’Add » est implémentable sous un verrou ; si une écriture disque échoue, le ticket (en mémoire) peut être consommé juste après la signature réussie. Un crash après signature mais avant consommation fait perdre le ticket (volatil) sans danger.  
- La supersession d’une requête non décidée d’un même appareil est sûre face à un appareil byzantin qui inonde ses propres requêtes : une seule décision peut aboutir, les autres sont écartées sans effet.

**4. Marge de `D_dec` = 10 s face au délai de 30 s du joiner**  
L’argument est solide :  
- L’hôte **abandonne** la signature si `D_dec` est dépassé et répond `4 Failed`. Le temps maximal de traitement côté hôte (lecture 10 s + décision 10 s = 20 s) reste inférieur aux 30 s de budget du joiner.  
- Pour Ask, 10 s (lecture) + 120 s (attente) + 10 s (décision) = 140 s < 150 s.  
- Même avec un disque lent ou une charge élevée, l’hôte est tenu de ne pas dépasser `D_dec` ; s’il le dépassait, il répondrait Failed au lieu de laisser le joiner en attente. Donc le joiner ne rend jamais la main avant que toute décision le concernant soit terminée.

**5. IV-4 et IV-6 face aux quotas de connexions en attente (RF-4)**  
- Un inconnu ne peut pas maintenir une connexion au‑delà des bornes du protocole : l’échange salon dure au maximum ~140 s (traitement hôte + attente personne). La fin de fenêtre ne ferme pas la connexion tant que l’échange est en cours (IV-6), mais dès que l’échange se termine, la connexion est coupée.  
- La question du quota de 15 s (RF-4) porte sur les places comptable, pas sur la connexion elle‑même. Le plan indique explicitement que l’Ask de 2 min n’est pas affecté. Les tests de l’étape 2 sont prévus pour le confirmer sur nœud réel.

**6. Cohérence du calendrier de reprise (IV-5, IV-7)**  
- Les délais entre essais (2, 4, 8 s) et le budget de départ (30 s Redeem, 150 s Ask) sont cohérents : les quatre essais tiennent dans le budget si les échecs surviennent rapidement. Chaque essai attend son propre délai (30 s ou 150 s) ; si un essai expire, le suivant ne partira que si le budget restant le permet.  
- Un joiner honnête ne voit « connection closed » **qu’en cas de faute** (panne transport, dépassement de budget). La propriété `HeardNotClosed` du modèle garantit qu’en l’absence de perte de circuit, une requête reçue par l’hôte aboutit à une réponse, jamais à « closed ». Les bornes temporelles assurent que l’hôte répond avant l’expiration du joiner.

**7. Compatibilité (IV-9)**  
L’affirmation « aucun changement de format, même identifiant de protocole » est techniquement correcte car le format binaire et la machine à états fondamentale restent les mêmes.  
Cependant, le changement de comportement peut créer un cas limite : un nouveau joiner (membre) envoyant un Ask hors fenêtre à un **ancien** hôte (sans IV-2) n’obtient **aucune réponse** (au lieu du Welcome attendu). Le joiner interprète cela comme un échec transport et retente, puis finit par abandonner. Ce scénario est improbable (un membre utilise normalement SET) et ne casse pas l’interopérabilité de base, mais il peut surprendre. Nuance mineure de compatibilité.

**8. Modèle (Invitation.tla)**  
- **Abstraction du temps** : le modèle suppose que le délai du joiner ne se déclenche jamais pendant que l’hôte détient la requête (`DeadlineBeforeAnswer == FALSE`). Ceci est justifié par les bornes temporelles de la spécification (délai hôte < délai joiner). La latence réseau réelle pourrait toutefois faire expirer le joiner alors que la réponse est en vol. Le modèle ne capture pas cette éventualité, mais elle est sans danger pour la sûreté (reprise possible).  
- **Autres abstractions** : `DecisionBounded`, détection immédiate de fin de flux, ticket unique. Elles sont valides pour les propriétés vérifiées. L’absence de tickets multiples ne cache pas de combinaison dangereuse car les règles sont indépendantes du nombre de tickets et le verrou d’admission sérialise les décisions.  
- **Équité** : équité faible sur les actions du joiner et de l’hôte, pas sur l’intrus ni sur les pannes ; standard et suffisant.  
- **Propriétés** : aucune n’est vide (les témoins sont atteints). Les mutants sont pris par la propriété attendue, pas pour une mauvaise raison.

**9. Vecteurs**  
Les 41 cas couvrent bien les règles énoncées. Les valeurs attendues sont conformes au texte de la spécification (ex. la limite de budget est traitée de manière exclusive, cohérente avec la formulation « dans les 30 s »).  
Un cas n’est pas couvert par les vecteurs : la demande d’un membre lorsque le Welcome ne tiendrait pas dans la taille maximale (cf. autre constat plus bas). Les vecteurs ne testent que `fits: true` pour les membres. Ce n’est pas une erreur des vecteurs eux-mêmes, mais le reflet de la lacune de IV-2.

**10. La porte (gates/IV1.toml)**  
Chaque critère teste une couche spécifique : décision pure (`decide`), invitations avec horloge (`invite`), pile réelle (`stack`), scénario réseau complet (`netsim`). Les mutants Go assurent que les tests sont sensibles aux régressions.  
- La porte détecterait le défaut NS8 (D1) via `TestRedeemAfterLostWelcome`, la fenêtre de jointure (D2) via `TestJoinWindowLastsTheRequest`, etc.  
- Rien d’indispensable ne manque : le circuit relais est testé par `netsim`, le chemin personne‑ticket par les tests applicatifs existants (`TestLanAskAndAnswer`). Aucun changement TypeScript n’est requis.  
- Un critère ne peut passer avec le défaut encore présent sans que la porte ne le révèle (les tests ciblés échoueraient).

**11. Options rejetées**  
Le rejet est correct.  
- Option B (enregistrement en mémoire) : perdu au redémarrage, laisse un Add sans rejeu (MI15 le démontre).  
- Option C (acquittement en deux phases) : le dernier message peut toujours se perdre, donc nécessite quand même l’idempotence. Ajoute complexité et versionnage sans résoudre le problème racine.  
- Option D (reprise seule) : échoue car le ticket est déjà consommé.  
L’option A (clé d’idempotence = clé authentifiée du pair) est durable, ne coûte aucun état supplémentaire et s’appuie sur une propriété déjà existante. Aucune meilleure conception n’a été omise.

**12. D5 (racine dans le Welcome)**  
La justification est correcte : énoncer une racine que la genèse ne porte pas serait une donnée non signée, donc non fiable. La racine signée relève du bloc TR1. Le Welcome se contente de la racine de la genèse déjà présente dans la liste signée. Aucun besoin démontré pour le scénario NS8.

---

### Autres constats

**C1. Absence de vérification de taille pour les requêtes d’un membre (IV-2)** – Sévérité **majeure**  
- La règle IV-2 impose de répondre par un Welcome à toute requête d’un membre, **sans** vérifier si la réponse tiendrait dans la limite de 262 144 octets (spéc. §8.2).  
- L’ordre de décision IV-3 court-circuite le contrôle de taille quand le demandeur est membre. Si la liste courante excède la taille maximale d’une trame, l’hôte ne peut pas envoyer un Welcome valide sans violer le format du protocole.  
- Ni la spécification ni le modèle ne traitent ce cas. Les vecteurs ne couvrent que `fits: true` pour les membres.  
- **Correction recommandée** : ajouter dans IV-2 (ou dans l’ordre de décision) une clause indiquant que si le Welcome ne tient pas dans la taille maximale, la requête est refusée (par exemple `5 TooLarge`) ou le flux est réinitialisé. Le membre peut toujours obtenir la liste par SET.

**C2. Modèle : absence de la latence réseau** – Sévérité **mineure**  
- L’hypothèse `DeadlineBeforeAnswer == FALSE` suppose que la réponse arrive avant le délai du joiner. En pratique, une latence réseau élevée peut faire que la réponse parvienne après l’expiration du joiner, même si l’hôte a fini dans les temps. Cela peut entraîner des reprises inutiles jusqu’à épuisement du budget.  
- Il ne s’agit pas d’un défaut de sûreté mais d’une limitation de vivacité non modélisée. Les paramètres de délai pourraient être ajustés si le réseau l’exige, mais la spécification actuelle ne l’envisage pas

## Dispositions (gates/IV1/REVIEW.md)
# IV1 — disposition of the cross-family review of the spec and the gate (round 1)

- **Review.** `gates/IV1/SPEC-REVIEW.md`: DeepSeek V4 Pro through `scripts/review-or.py`, $0.055, 2026-11-28, on the
  bundle `gates/IV1/review-bundle.md`.
- **Cut.** The answer was cut at `max_tokens` after the twelve questions, C1 and the beginning of C2. It is not rerun
  (coordinator's decision). The cut part of C2 is read from what was written: a slow network.
- **Verdict.** None was given; the twelve answers accept the design.

| Finding | Severity | Disposition | Where |
|---|---|---|---|
| Q1 root cause proven; CI evidence consistent | — | agreed, no change | — |
| Q2 IV-2 gives no oracle and no signature; IV-8 bounds the traffic | — | agreed, no change | — |
| Q3 order complete; a crash after the signature and before the ticket is consumed loses an in-memory ticket, with no danger | — | agreed, no change (the ticket is volatile by design, §8.3) | — |
| Q4 `D_dec` against the joiner's margin is sound | — | agreed, no change | — |
| Q5 IV-6 bounded; RF-4 counts places, not connections | — | agreed; the step 2 tests on the real node confirm it (plan §9) | — |
| Q6 retry schedule consistent; « connection closed » only on a fault | — | agreed, no change | — |
| Q7 a new member's Ask outside the window, to an **old** host (no IV-2), gets no answer, then retries, then « connexion perdue »: a compatibility nuance | minor | **accepted**: IV-9 now says it | spec §8.2.6 (IV-9) |
| Q8 the model's abstractions and fairness are valid; no vacuous property; mutants caught for the right reason | — | agreed. Re-checked after C1: three mutants (MI4, MI4 with MI16, MI18) had become uncatchable, because with a room of at most one op the size check masked a second admission. The room is now 0 to 2, and each is caught again by its named property | `tla/Invitation*.cfg` |
| Q9 no vector for a member whose Welcome would not fit | — | **accepted**, with C1 | `invite.json` |
| Q10 nothing indispensable missing from the gate | — | agreed, no change | — |
| Q11 the rejected options are rightly rejected | — | agreed, no change | — |
| Q12 D5 (no root in the Welcome) rightly not taken | — | agreed, no change | — |
| **C1** IV-2 answers a member with a Welcome without checking that it fits in 262 144 bytes; the list can have grown since the admission | **major** | **accepted.** See « C1 » below | spec IV-2, IV-3 step 1, §8.2.6; model; vectors; gate; ADR |
| **C2** (cut) a reply slower than the joiner's deadline: needless retries, a liveness limit the model does not show | minor | **accepted for the spec, rejected for the model.** See « C2 » below | spec IV-7 |

## C1

- **Rule.** IV-2: a member's Welcome obeys the same bound as any other. If it would exceed 262 144 bytes, the answer
  is `5 TooLarge` and nothing changes. IV-3 step 1 says the same. §8.2.6 names the residual: an admitted device whose
  Welcome was lost, and whose list then outgrew the bound, cannot join by invitation. That is the invitation's
  existing limit (`ReasonTooLarge`), to lift with a paged Welcome if it ever matters.
- **Model.**
  - The list's size is now a counter: the ops signed here plus `Grow`, the ops other admins add outside the lobby,
    never fair, bounded by `MaxGrow`. It is measured against the Welcome's `room` (0 to 2 ops, chosen at the start).
  - New rule operator `MemberSized`; new property `WelcomeFits` (S8): no Welcome over the bound is ever sent, a
    member's included.
  - `NoGhost` and `CommittedJoins` now accept TooLarge as an admitted device's outcome. That is the residual above,
    not a silent loss.
  - The old constant `fits` let the list grow without bound under a fixed answer. It was replaced, because it hid C1.
- **Mutant.** MI19 `IV1MemberNoSize` (`MemberSized <- Off`) is caught by `WelcomeFits` in 11 steps: `j` is signed in,
  its Welcome is lost, the list grows, and the retry would send an oversize Welcome. The witness
  `IV1WitnessMemberTooLarge` shows the residual is reached.
- **Vectors.**
  - Every `lobby_decide` case now has `fits_now` (the current list's Welcome fits; `fits` implies it).
  - There are four new cases: `lobby-redeem-member-too-large`, `lobby-ask-member-too-large`,
    `lobby-answer-accept-member-too-large`, and `lobby-redeem-member-too-soon-too-large` (IV-8's rate is decided
    before the size).
  - 45 cases in all.
- **Gate.**
  - `tla`: 34 runs, with `WelcomeFits`, MI19 and the witness.
  - `vectors`: the digest of the 45 cases.
  - `docs`: the IV-2 anchor.
  - `invite`: a new named test, `TestMemberWelcomeTooLarge` (« IV-2 member too large »).
  - `mutants`: Go mutant MG7, the member's Welcome sent without the size check.
- **ADR 0046.** Updated: its decision and its consequences list the bound.

## C2

- **Spec, accepted.** IV-7's margins hold only if the reply takes less than 10 s to arrive; the spec now states it.
  A slower reply is, for the joiner, a transport failure: it retries (IV-5), and IV-2 makes the retry harmless.
- **Model, rejected.** A reply that arrives after the joiner's deadline is, for every property, the same event as a
  reply lost on its way. The model already has that event: `CircuitClose` kills a reply in flight, and the
  `lostWelcome` witness reaches it. A separate « late » action would add states and no behaviour. Liveness under
  repeated slowness is bounded like liveness under repeated loss: by the attempts (IV-5), with the residual of §8.2.6.

## The formal runtime (coordinator's point 2, not a review finding)

- **Hosted cold times.** Over the last 54 CI runs of `main` (`gh run view`), the cold peaks are 21.3 min for TLA
  shard 1/3, 16.6 min for 2/3 and 32.5 min for 3/3, against a cap of 45 min each (`.github/workflows/ci.yml`,
  `timeout-minutes: 45`).
- **Ratio.** Measured here the same day: `SendPath` takes 44 s here and 79.9 s on GitHub (CI2's table), a ratio of 1.8.
- **IV1 as drafted (34 runs).** After C1, its two Wide configurations alone took 7.7 min here, about 14 min hosted:
  shard 2/3 would reach about 33 min, the level of 3/3.
- **Reduced, with evidence.** Every mutant and witness is caught on the two base configurations, and a second loss
  only repeats the first retry path. So the Wide runs are dropped from the suite; their one-off results are in the
  README. IV1 is now 32 runs, 84 s here, about 2.5 min hosted, so shard 2/3's cold peak goes from 16.6 to about
  19 min (42 %).
- **No rebalance, no cap raised.** 3/3 stays the nearest to its cap (72 %) and IV1 does not touch it.
- **Locally,** the cold sequential suite (about 35 min before IV1) is what needs several 900 s passes; IV1 adds 84 s
  to it.

## Spec section 8.2 (current)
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


## Invitation.tla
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
(* Welcome with one more op may not fit, other admins grow the list (a   *)
(* member's Welcome may then outgrow its bound: review C1), a ticket      *)
(* expires.                                                                *)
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
  RoomInit,    \* how many ops beyond the start the Welcome's 262 144 bytes still hold (one chosen at the start)
  MaxGrow,     \* ops other admins add to the list meanwhile (the list grows outside the lobby)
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
  room,        \* how many ops beyond the start the Welcome still holds (fixed for the run)
  grown,       \* ops added by other admins (Grow)
  oversize,    \* ghost: a Welcome was sent that does not fit
  failed,      \* the one signature failure has happened (or none may)
  losses, restarts,
  acceptLate,      \* ghost: a person accepted an Ask whose window or stream had ended
  refusedChanged,  \* ghost: a refusal went with a signature or a consumed ticket
  lostWelcome,     \* ghost: a Welcome to j was lost after the host signed
  spared           \* ghost: a host window ended while j's exchange was in progress

vars == <<members, adds, ticket, holder, record, visible, asks, conn, dev, reqf, repf, hst, snap, alive,
          jout, jtries, jwin, jheard, xreq, room, failed, losses, restarts,
          acceptLate, refusedChanged, lostWelcome, spared, grown, oversize>>

--------------------------------------------------------------------------------
(* Rule operators: each is a rule of spec §8.2; the mutants override them.    *)

HostDeciding(d) == \E s \in Slots : hst[d][s] = "check" \/ (hst[d][s] = "ask" /\ asks[d] = "accepted")
\* The list's size: ops signed here plus ops other admins added; a Welcome of the current list fits while it is
\* within room, and the Welcome of an admission (one more op) while one more still is.
Ops == adds["j"] + adds["x"] + grown
FitsNow == Ops <= room
FitsOne == Ops + 1 <= room

\* IV-3: the decision reads the state under the admission lock, at the moment it signs.
View(d, s) == [member |-> d \in members, ticket |-> ticket = "out"]
\* IV-2: a request from a member is answered with the Welcome and changes nothing (the admission's idempotence key
\* is the authenticated device key, whose membership is durable).
Idem(d, s) == View(d, s).member
\* IV-2 (review C1): a member's Welcome is sent only if the current list fits; otherwise TooLarge, nothing changes.
MemberSized == TRUE
MemberReply == IF MemberSized /\ ~FitsNow THEN "toolarge" ELSE "welcome"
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
  /\ room \in RoomInit
  /\ grown = 0
  /\ oversize = FALSE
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
                 xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* j reads a reply. A Welcome is verified (spec §8.2): the list must make j a member.
JRecv(s) ==
  /\ dev["j"][s] = "wait" /\ alive["j"][s] /\ repf["j"][s] # "none"
  /\ jout' = IF repf["j"][s] = "welcome" THEN (IF "j" \in members THEN "joined" ELSE "badproject")
             ELSE repf["j"][s]
  /\ dev' = [dev EXCEPT !["j"][s] = "idle"]
  /\ repf' = [repf EXCEPT !["j"][s] = "none"]
  /\ alive' = [alive EXCEPT !["j"][s] = FALSE]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, reqf, hst, snap, jtries, jwin, jheard,
                 xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* j sees its stream fail (reset, no answer, connection closed): it retries (IV-5) or stops.
JLost(s) ==
  /\ dev["j"][s] = "wait" /\ ~alive["j"][s]
  /\ dev' = [dev EXCEPT !["j"][s] = "idle"]
  /\ jout' = IF RetryOnLoss THEN jout ELSE "closed"
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, reqf, repf, hst, snap, alive, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* j's request deadline ends a live request (only when IV-7's timing order is broken: mutant MI11); j resets it.
JDeadline(s) ==
  /\ dev["j"][s] = "wait" /\ alive["j"][s] /\ DeadlineBeforeAnswer(s)
  /\ jout' = "closed"
  /\ dev' = [dev EXCEPT !["j"][s] = "idle"]
  /\ Kill({<<"j", s>>}, asks)
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, conn, snap, jtries, jwin, jheard, xreq, room, failed,
                 losses, restarts, acceptLate, refusedChanged, spared>>

JReconnect ==
  /\ ~conn["j"] /\ jout = "pending" /\ jwin /\ Admits("j")
  /\ conn' = [conn EXCEPT !["j"] = TRUE]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

JGiveUp ==
  /\ jout = "pending" /\ GiveUpOK /\ ~JWaits /\ DecisionBounded
  /\ \/ jtries = MaxTries
     \/ ~conn["j"] /\ ~(jwin /\ Admits("j"))
  /\ jout' = "closed"
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, dev, reqf, repf, hst, snap, alive, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* j's stranger window ends; j's node closes the host's connection unless j joined or (IV-6) an exchange is under way.
JWindowEnd ==
  /\ jwin /\ JWinMayEnd
  /\ jwin' = FALSE
  /\ IF jout # "joined" /\ conn["j"] /\ ~(JSpares /\ JWaits)
     THEN /\ conn' = [conn EXCEPT !["j"] = FALSE]
          /\ Kill(AllOf("j"), asks)
     ELSE UNCHANGED <<conn, alive, reqf, repf, hst, asks, lostWelcome>>
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, dev, snap, jout, jtries, jheard, xreq, room, failed,
                 losses, restarts, acceptLate, refusedChanged, spared>>

--------------------------------------------------------------------------------
(* The Byzantine device x: any request of the flow, on any free stream.       *)

XConnect ==
  /\ ~conn["x"] /\ Admits("x")
  /\ conn' = [conn EXCEPT !["x"] = TRUE]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

XSend(s) ==
  /\ conn["x"] /\ xreq < MaxXReq /\ Free("x", s)
  /\ dev' = [dev EXCEPT !["x"][s] = "wait"]
  /\ reqf' = [reqf EXCEPT !["x"][s] = TRUE]
  /\ alive' = [alive EXCEPT !["x"][s] = TRUE]
  /\ xreq' = xreq + 1
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, repf, hst, snap, jout, jtries, jwin,
                 jheard, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

XDone(s) ==
  /\ dev["x"][s] = "wait" /\ (repf["x"][s] # "none" \/ ~alive["x"][s])
  /\ dev' = [dev EXCEPT !["x"][s] = "idle"]
  /\ repf' = [repf EXCEPT !["x"][s] = "none"]
  /\ alive' = [alive EXCEPT !["x"][s] = FALSE]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, reqf, hst, snap, jout, jtries, jwin,
                 jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

--------------------------------------------------------------------------------
(* The host.                                                                   *)

\* The host reads a request (spec §8.2, IV-1, IV-2). A Redeem is served whatever the visibility; Hello is not modelled.
\* A request waits for the admission lock while the same device's admission is being decided (IV-3): an Ask from d is
\* read only once d's earlier answered Ask has replied.
HostRecv(d, s) ==
  /\ reqf[d][s] /\ alive[d][s] /\ hst[d][s] = "none"
  /\ asks[d] \in {"none", "waiting"}
  /\ reqf' = [reqf EXCEPT ![d][s] = FALSE]
  /\ oversize' = (oversize \/ (Flow = "ask" /\ MemberAskServed(d) /\ MemberReply = "welcome" /\ ~FitsNow))
  /\ IF Flow = "redeem"
     THEN LET old(t) == t # s /\ Supersedes /\ hst[d][t] = "check"
          IN /\ hst' = [hst EXCEPT ![d] = [t \in Slots |-> IF t = s THEN "check" ELSE IF old(t) THEN "none" ELSE hst[d][t]]]
             /\ alive' = [alive EXCEPT ![d] = [t \in Slots |-> alive[d][t] /\ ~old(t)]]
             /\ snap' = [snap EXCEPT ![d][s] = [member |-> d \in members, ticket |-> ticket = "out"]]
             /\ jheard' = (jheard \/ d = "j")
             /\ UNCHANGED <<asks, repf, lostWelcome>>
     ELSE IF MemberAskServed(d)
     THEN /\ Reply(d, s, MemberReply)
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
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, conn, dev, jout, jtries, jwin, xreq, room, failed,
                 losses, restarts, acceptLate, refusedChanged, spared>>

\* The host decides a Redeem and acts, under the admission lock (IV-3); it runs even if the stream died meanwhile.
HostCommit(d, s) ==
  /\ hst[d][s] = "check"
  /\ oversize' = (oversize \/ (Idem(d, s) /\ MemberReply = "welcome" /\ ~FitsNow))
  /\ IF Idem(d, s)
     THEN /\ Reply(d, s, MemberReply)
          /\ UNCHANGED <<members, adds, ticket, holder, record, failed, refusedChanged>>
     ELSE IF ~View(d, s).ticket
     THEN /\ Reply(d, s, "invalid")
          /\ UNCHANGED <<members, adds, ticket, holder, record, failed, refusedChanged>>
     ELSE IF ~FitsOne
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
  /\ UNCHANGED <<visible, asks, conn, dev, reqf, snap, alive, jout, jtries, jwin, jheard, xreq, room, losses, restarts,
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
                 jwin, jheard, xreq, room, failed, losses, restarts, refusedChanged, lostWelcome, spared>>

\* T_ask (IV-4): a request nobody answered is declined.
AskTimer(d) ==
  /\ AskTimerOn /\ asks[d] = "waiting"
  /\ asks' = [asks EXCEPT ![d] = "declined"]
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, conn, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

\* The handler of an answered Ask replies, under the admission lock (IV-3).
HostAskDone(d, s) ==
  /\ hst[d][s] = "ask" /\ asks[d] \in {"accepted", "declined"}
  /\ asks' = [asks EXCEPT ![d] = "none"]
  /\ oversize' = (oversize \/ (asks[d] = "accepted" /\ d \in members /\ MemberReply = "welcome" /\ ~FitsNow))
  /\ IF asks[d] = "declined"
     THEN /\ Reply(d, s, "declined")
          /\ UNCHANGED <<members, adds, failed, refusedChanged>>
     ELSE IF d \in members
     THEN /\ Reply(d, s, MemberReply)
          /\ UNCHANGED <<members, adds, failed, refusedChanged>>
     ELSE IF ~FitsOne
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
  /\ UNCHANGED <<ticket, holder, record, visible, conn, dev, reqf, snap, alive, jout, jtries, jwin, jheard, xreq, room,
                 losses, restarts, acceptLate, spared>>

\* The host's window "visible to join" ends (time passes); the waiting requests are declined (IV-4).
WindowEnd ==
  /\ visible
  /\ visible' = FALSE
  /\ asks' = IF WindowDeclines THEN [d \in Dev |-> IF asks[d] = "waiting" THEN "declined" ELSE asks[d]] ELSE asks
  /\ spared' = (spared \/ ("j" \notin members /\ HostExchange("j")))
  /\ UNCHANGED <<members, adds, ticket, holder, record, conn, dev, reqf, repf, hst, snap, alive, jout, jtries, jwin,
                 jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome>>

\* The host closes the connection of a device it no longer admits, sparing (IV-6) one that carries an exchange.
PostSweep(d) ==
  /\ conn[d] /\ ~Admits(d) /\ ~(HostSpares /\ HostExchange(d))
  /\ conn' = [conn EXCEPT ![d] = FALSE]
  /\ Kill(AllOf(d), asks)
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, dev, snap, jout, jtries, jwin, jheard, xreq, room,
                 failed, losses, restarts, acceptLate, refusedChanged, spared>>

TicketExpire ==
  /\ ticket = "out"
  /\ ticket' = "gone"
  /\ spared' = (spared \/ ("j" \notin members /\ HostExchange("j")))
  /\ UNCHANGED <<members, adds, holder, record, visible, asks, conn, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome>>

\* The in-memory record of a consumed ticket lives as long as the ticket would have (15 min).
RecordExpire ==
  /\ record /\ ticket # "out"
  /\ record' = FALSE
  /\ UNCHANGED <<members, adds, ticket, holder, visible, asks, conn, dev, reqf, repf, hst, snap, alive, jout, jtries,
                 jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome, spared>>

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
  /\ UNCHANGED <<members, adds, holder, dev, snap, jout, jtries, jwin, jheard, xreq, room, failed, losses,
                 acceptLate, refusedChanged, spared>>

\* j's circuit closes, for any reason: every stream on it dies.
CircuitClose ==
  /\ conn["j"] /\ losses < MaxLoss
  /\ losses' = losses + 1
  /\ conn' = [conn EXCEPT !["j"] = FALSE]
  /\ Kill(AllOf("j"), asks)
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, dev, snap, jout, jtries, jwin, jheard, xreq, room,
                 failed, restarts, acceptLate, refusedChanged, spared>>

--------------------------------------------------------------------------------
JNext == (\E s \in Slots : JSend(s) \/ JRecv(s) \/ JLost(s) \/ JDeadline(s)) \/ JReconnect \/ JGiveUp \/ JWindowEnd
XNext == XConnect \/ \E s \in Slots : XSend(s) \/ XDone(s)
\* The host's decisions set the oversize ghost; every other action leaves it and the outside growth alone.
HDecide == \E d \in Dev, s \in Slots : HostRecv(d, s) \/ HostCommit(d, s) \/ HostAskDone(d, s)
HOther == \/ \E d \in Dev : HostAnswer(d) \/ AskTimer(d) \/ PostSweep(d)
          \/ WindowEnd \/ TicketExpire \/ RecordExpire
FNext == HostRestart \/ CircuitClose

\* Other admins add an op to the list (never fair).
Grow ==
  /\ grown < MaxGrow
  /\ grown' = grown + 1
  /\ UNCHANGED <<members, adds, ticket, holder, record, visible, asks, conn, dev, reqf, repf, hst, snap, alive, jout,
                 jtries, jwin, jheard, xreq, room, failed, losses, restarts, acceptLate, refusedChanged, lostWelcome,
                 spared, oversize>>

\* K(A): an action of Next that leaves the outside growth and the oversize ghost; G(A): a decision, which sets the ghost.
K(A) == A /\ UNCHANGED <<grown, oversize>>
G(A) == A /\ UNCHANGED grown

Next == \/ (JNext \/ XNext \/ HOther \/ FNext) /\ UNCHANGED <<grown, oversize>>
        \/ HDecide /\ UNCHANGED grown
        \/ Grow

\* Fairness: the joiner and the host's handlers progress, time passes (windows, timers); a person's answer, the
\* Byzantine device, the faults and the ticket's expiry have none.
Fairness ==
  /\ \A s \in Slots : WF_vars(K(JSend(s))) /\ WF_vars(K(JRecv(s))) /\ WF_vars(K(JLost(s))) /\ WF_vars(K(JDeadline(s)))
  /\ WF_vars(K(JReconnect)) /\ WF_vars(K(JGiveUp)) /\ WF_vars(K(JWindowEnd))
  /\ \A d \in Dev, s \in Slots : WF_vars(G(HostRecv(d, s))) /\ WF_vars(G(HostCommit(d, s))) /\ WF_vars(G(HostAskDone(d, s)))
  /\ \A d \in Dev : WF_vars(K(AskTimer(d))) /\ WF_vars(K(PostSweep(d)))
  /\ WF_vars(K(WindowEnd))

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
  /\ grown \in 0..MaxGrow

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
NoGhost == jout \notin {"pending", "joined", "toolarge"} => "j" \notin members
\* S8 (IV-2, IV-3, review C1): no Welcome larger than 262 144 bytes is ever sent, a member's included.
WelcomeFits == ~oversize

\* L1 (IV-2, IV-5): once the host signed j's admission, j ends with the project, whatever was lost.
\* (TooLarge: the list outgrew the Welcome after the admission; the residual of spec §8.2.6.)
CommittedJoins == ("j" \in members) ~> (jout \in {"joined", "toolarge"})
\* L2 (IV-5): every join ends.
JoinEnds == <>(jout # "pending")
\* L3 (IV-4): every Ask ends: answered, declined at T_ask or at the window's end, or withdrawn.
AskEnds == \A d \in Dev : (asks[d] = "waiting") ~> (asks[d] # "waiting")
================================================================================
