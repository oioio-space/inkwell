# Modèles TLA+ (spec.md §5.1, §7.3, §10.7)

Deux modèles, chacun avec ce qu'il couvre **et ce qu'il ne couvre pas** (spec §7.3) :
`RepoGen` (générations, deux pairs, une session) et `ConnCredit` (un sens d'une connexion
QUIC, fenêtre de connexion partagée).

## RepoGen

`RepoGen.tla` modélise deux pairs, un flux REPO sortant par génération (génération dans le
préambule), des flux **non ordonnés entre eux**, des files d'entrée bornées, une livraison
asynchrone à la webview avec contrôle de génération (règle T), des pertes locales (règle L),
des demandes de la webview, des suspensions (Restreint), la perte du flux entrant
(`InboundLost`) ou sortant (`StreamLost`), et les règles I, B, A, R. Non couverts : plus de
deux pairs, le passage entre deux sessions (époques distinctes, argumenté), les crédits du pont
(la livraison n'attend que la place dans la file).

| Propriété | Sens |
|---|---|
| `NoViolation` | deux pairs honnêtes ne déclenchent jamais la règle A (h > gen + 1) ni un trou dans une génération |
| `GenGap` | `|gen_A − gen_B| ≤ 1` |
| `SyncedAgree` | deux côtés en Synchro ont la même génération |
| `QueueBound` | files bornées |
| `Prefix` | ce qui est livré dans une génération est un préfixe de ce qui y a été envoyé |
| `NoSilentLoss` | à l'arrêt en Synchro, tout ce qui a été envoyé a été livré |
| `Converges` (vivacité, équité faible) | avec un nombre fini de pertes et de suspensions, les deux côtés finissent en Synchro dans la même génération (ou à la borne explorée) |

## Résultats (TLC 1.8.0, `tla2tools.jar` SHA-256 `011267fca25d0752cf18894dd585cd28b96960c112ea8a20b823ea770e7e10cd`)

| Constantes | Résultat |
|---|---|
| `RepoGenSmall.cfg` : MaxGen 3, MaxMsg 1, QMax 1, MaxLoss 1, MaxRestrict 1 | **exhaustif, aucune erreur** : 123 905 états, 47 830 distincts, profondeur 32, vivacité comprise (révision 3, avec `InboundLost`) |
| `RepoGen.cfg` : MaxGen 4, MaxMsg 2, QMax 1, MaxLoss 2, MaxRestrict 1 | **non exhaustif** : plus de 39 millions d'états distincts (104 millions engendrés, profondeur ≥ 35) explorés en 25 min sur 4 cœurs sans aucune violation de sûreté ni de vivacité sur la partie explorée ; à finir sur la CI nocturne (porte P-TLA) |

Le modèle a trouvé deux défauts de la première rédaction, corrigés dans la spec :
1. réactiver plusieurs fois pendant que l'autre pair est Bas faisait monter `gen` sans
   confirmation (`GenGap` violé) → **règle B** : seule une génération confirmée est dépassée ;
2. un pair qui rouvre une génération non confirmée était pris pour un doublon (violation)
   → **règle A, ligne 3** : le flux rouvert remplace l'entrant, qui n'a porté aucune donnée.

Contre-épreuve (mutations, chacune détectée sur la petite configuration) : perte sans
changement de génération → `NoSilentLoss` violé ; livraison sans contrôle de génération →
`NoViolation` (trou) ; règle B retirée → `GenGap`.

## ConnCredit

Un sens d'une connexion QUIC : flux CONTROL, REPO (peut rester non lu), LARGE ; crédit de
connexion partagé `Wc = 3`, fenêtre de flux `Ws = 2` ; la webview peut s'arrêter **pour
toujours** ; deux changements de génération. **L'annulation d'un flux ne rend pas son crédit
tout de suite** (révision 4, revues 05-codex et 06-fable) : le crédit de l'ancien flux reste
pris (`pending`) jusqu'au RESET_STREAM du pair (`ResetArrives`, équité faible pour un pair
honnête) ; un seul flux annulé en attente ; un pair qui ne répond pas déclenche la fermeture
de la session (`Teardown`, 10 s). Seul le flux REPO est annulé : un flux LARGE entrant de
l'ancienne génération est lu jusqu'au bout et jeté (spec §5.1 c), il ne retient pas de crédit ;
`Switch` ne touche donc que REPO, par construction. Propriété : `ControlLive` (toute trame de contrôle voulue
finit par être lue, ou la session est fermée). Résultats (TLC exhaustif, 2026-11-01) :

| Variante | Résultat |
|---|---|
| règles de la spec (`PullLarge`, `Honest`, `TeardownRule` vrais) | aucune erreur (36 683 états, 10 882 distincts) |
| pair honnête **sans** règle de fermeture (`ConnCreditHonest.cfg`) | aucune erreur : le contrôle attend au plus le RESET_STREAM, jamais de fermeture nécessaire |
| pair qui n'envoie jamais RESET_STREAM, avec la règle de fermeture | aucune erreur : la session est fermée |
| pair qui n'envoie jamais RESET_STREAM, **sans** règle de fermeture | `ControlLive` violée : le crédit reste pris pour toujours |
| LARGE ouvert sans LARGE_REPLY (`PullLarge = FALSE`) | `ControlLive` violée : REPO et LARGE non lus prennent tout le crédit |

Non couverts : les valeurs réelles des fenêtres (règle « maximum de connexion ≥ maximum de flux
+ fenêtre initiale de flux + 1 Mio », vérifiée par un test au démarrage contre les versions
épinglées de go-libp2p et quic-go : 15 ≥ 10 + 0,5 + 1 Mio), la croissance automatique des
fenêtres, yamux (sans fenêtre de connexion, le cas facile).

## Lancer

```
java -cp tla2tools.jar tlc2.TLC -workers 4 -config RepoGenSmall.cfg RepoGen   # exhaustif, ~5 s
java -cp tla2tools.jar tlc2.TLC -workers 4 RepoGen                             # RepoGen.cfg, long
java -cp tla2tools.jar tlc2.TLC -workers 2 ConnCredit                          # exhaustif, ~1 s
```

`mise run tla` (ADR 0034, étape 3) récupère `tla2tools.jar` épinglé par SHA-256 et lance les
deux configurations ; c'est une porte avant la bascule.

## SyncIndicator (W33, honest sync indicator)

Rule: `docs/plans/2026-11-08-netsim-impaired-plan.md`, section "Honest sync indicator: executable
specification". When may the header of this device (`Me`) say « Synchronisé », per peer and
globally? `SyncIndicator.tla` models `Me` and its peers running the automerge-repo sync protocol
over one ordered stream per direction: a document is a causally closed set of changes; a sync
message carries the sender's heads and the changes the sender believes the receiver lacks, minus
those already sent (Automerge `sentHashes`, so a lost change is never resent until the sync state is
reset, plan R1); a change is applied only once its dependencies are present. The environment edits
(online or offline), loses messages (each loss owes spec §5.5 rule L: PeerDown then PeerUp, both
repos reset their sync state), drops and restores connections, and publishes the coalesced Links
notification (`pendingMsgs`, stale between samples). The indicator is a pure function of what the
webview observes: `up[p]` (peer-candidate / peer-disconnected), the heads of the last sync message
received from `p`, my own heads, and `snap[p]` (Links `pendingMsgs`). The properties are checked
against the ground truth (the peer's real document), which the indicator never reads.

Not covered: several documents (the rule is applied per document and joined per peer, see the plan),
peers that sync with each other directly (`Me` is the hub; a change of `p1` reaches `p2` through
`Me`), Automerge's bloom-filter `have`/`need` rounds (changes are sent at once), a reset that is not
atomic on both sides, Byzantine peers lying about their heads (it only hurts their own indicator),
a peer that loses its history (heads only grow), presence and other ephemeral messages.

| Property | Rule | Meaning |
|---|---|---|
| `PeerHonest` | W33 per peer | « Synchronisé » for `p` only if `p` is connected, really holds every change of mine, has been heard since the (re)connection, and every change it reported is in my document |
| `GlobalHonest` | W33 global | « Synchronisé » in the header only with at least one connected member, and then the above for every connected member |
| `TheirSound` | lemma | what a device heard another has, that one has |
| `EventuallySynced` (weak fairness on sending, receiving, rule L resync, reconnection, Links samples) | W33 liveness, spec §5.5 rule L | with finitely many edits, losses and outages, the header ends at « Synchronisé » and stays there |

| Configuration | Result |
|---|---|
| `SyncIndicator.cfg`: one peer, MaxEdits 2, MaxLoss 1, MaxDown 1, QMax 2 | **exhaustive, no error**: 469 897 states, 118 301 distinct, depth 23, liveness included, 11 s |
| `SyncIndicatorMesh.cfg`: two peers, MaxEdits 1, MaxLoss 0, MaxDown 1, QMax 1 | **exhaustive, no error**: 2 671 195 states, 530 696 distinct, depth 28, liveness included, 60 s (losses are covered by the one-peer configuration; with MaxLoss 1 it exceeds 1.1 million distinct states) |

Mutants (`mutants/SyncIndicatorMutants.tla`, each config overrides one definition of the sound
model, anchor = the override line in the config; the sound module is never edited):

| Mutant | Anchor (config line) | Broken rule | Caught by |
|---|---|---|---|
| `SyncIndicatorPeerCount` | `PeerState <- PeerCountState` | today's `statusOf`: « Synchronisé » as soon as a person is connected | `PeerHonest` |
| `SyncIndicatorIgnoreRemote` | `PeerState <- IgnoreRemoteState` | the peer's reported heads are ignored (a known remote change is missing after a lost message) | `PeerHonest` |
| `SyncIndicatorSentIsAcked` | `PeerState <- SentIsAckedState` | what I sent counts as acknowledged (`lastSentHeads` instead of the peer's heads) | `PeerHonest` |
| `SyncIndicatorQueueOnly` | `PeerState <- QueueOnlyState` | my side read from the Links `pendingMsgs = 0` | `PeerHonest` |
| `SyncIndicatorEveryVacuous` | `Global <- EveryGlobal` | `peers.every(synced)`, true when nobody is connected | `GlobalHonest` |
| `SyncIndicatorAnyPeer` | `Global <- AnyGlobal` | `peers.some(synced)`: one synced member is enough (mesh config) | `GlobalHonest` |
| `SyncIndicatorNoRuleL` | `Resync <- NoResync` | a transport loss raises no PeerDown/PeerUp (sync/1 before RL1) | `EventuallySynced` |

```
java -cp tla2tools.jar tlc2.TLC -workers 2 -config SyncIndicator.cfg SyncIndicator
java -cp tla2tools.jar tlc2.TLC -workers 2 -config mutants/SyncIndicatorPeerCount.cfg mutants/SyncIndicatorMutants
```

## AdmissionHold (block E2E3b, a message whose admission is not yet decidable)

Defect (PROGRESS.md, E2E3, « Class A proven », trace of run 46593596911): at a join the guest's admitted set
(`net/scope.ts`) holds the root at once but adds the root's variants only after the root is loaded and read
(`workspace.svelte.ts`, `open()`: `setRoot`, `repo.find`, `refresh`). The host's first sync for a variant both
already hold with equal heads arrives in that window; `parsePeerMessage` (`admission.ts`) rejects it as « invalid
peer message » for good (`WailsNetworkAdapter.ts`, `#receiveMessage`). The guest's own sync then marks the variant
« nothing heard » (`#shared`), and the host never answers: its Automerge sync state has its heads unchanged, a reply
already given, and the guest's heads equal to its own with nothing to send, so `generate_sync_message` returns no
message ([automerge `sync.rs`](https://github.com/automerge/automerge/blob/main/rust/automerge/src/sync.rs)). The
guest shows « Vérification… » forever, the host « Synchronisé ». Spec §5.5 rule H does not cure it: a history page
carries no heads and does not touch the sync state (§9.6), so with equal heads nothing is ever heard.

Candidate rule (amends spec §9.4 step 2; block E2E3b; AH-5 and AH-6 and the bounds of AH-3 follow the cross-family
review `gates/E2E3b/REVIEW.md`, findings 1, 2, 5, 6, 7 and 10):

- **Held types**: `sync`, `request` and `doc-unavailable` (a message for a document: the model's `"sync"` frames);
  `ephemeral` is never held (dropped when its document is not admitted and ready), nor are handshakes;
- **AH-1** a message for a document absent from the admitted set while that set is still loading (root set, its
  variants not yet read) is **undecided**: it is held, not refused;
- **AH-2** once the set is known, every held message is judged: admitted and ready → delivered to the `Repo`;
  admitted, not ready → kept (the existing hold, `load` asked); never admitted → dropped without answer
  (`#not-admitted`);
- **AH-3** the hold is bounded per peer and document (4), per peer in count (4 × 257 = 1028, whatever the number of
  document ids a peer invents) and per peer in bytes (8 MiB), each held message charged at least a floor (1 KiB) so a
  zero-byte `doc-unavailable` or empty sync still costs; an overflow empties the queue, `G`'s repo drops the peer and
  `G` enters the doubling cooldown, discarding every frame from it, while the peer keeps its state and sends on; when
  the cooldown ends `G` re-arrives and both sync states start over;
- **AH-4** while a (peer, document) pair has a held message, no frame for that document is delivered directly. The
  rule the code follows (`#receiveMessage`): on a frame for a pair that has held messages, first judge, in the same
  task and in order, the pair's held messages that are decidable (`known` and either not admitted or admitted and
  ready): deliver or refuse each; then deliver the new frame only if none of the pair's messages is left held, else
  hold it behind them. The model states the same thing: `ReceiveG` never takes a frame while its pair has a due
  held message (`Admit`'s guard `~(Behind(m) /\ DueFor(m.d))`; `Judge` runs first), and a frame for a pair still held
  queues behind it. Draining only from the scope listener and the loader is not enough: readiness comes later than
  `known`, from `BootstrapLoader`, in another task, and frames arriving before that task runs would fill the pair's
  four slots and overflow an honest peer (round 2, finding 2). The scope listener and the loader drain as well;
- **AH-5** a root that cannot be loaded (`repo.find` rejects) settles the set as known with the root only, so held
  messages are judged (refused), never held forever;
- **AH-6** an epoch change (`setRoot` to a new root, `scopeChanged`) clears the queues and restarts the sync session
  with every announced peer, as a re-arrival (`#gone`, then `arrive`; the peer's `welcome` opens the new session).

`AdmissionHold.tla` models the host `H` and the guest `G` over one ordered stream per direction and four document ids
(`R` the root, `V` a variant `R` lists, `X` a document no root of `G` lists, which `H` still syncs from an old
project, `Y` an id a Byzantine `H` fabricates: no document behind it, a zero-byte or a full-size message), `G` holding
or lacking `R` and `V` at the start. The Automerge sync state per (sender, receiver, document) follows `sync.rs`: a
first message carries heads and no change, changes go once the peer's heads are known, minus `sent_hashes`; no
message when the heads are unchanged since the last sent, a reply was given, and either the peer's heads equal mine
with nothing to send or a message is in flight. `G`'s admitted set loads in two phases (`RootLoad`: `repo.find(root)`
resolves once `G` holds `R`; `Refresh`: the variants are read) or settles on a failed load (`RootFail`, AH-5); `V`'s
handle becomes ready after the refresh, in its own step (`LoadVariant`). Overflow is asymmetric (AH-3): `G` resets its
side and enters a cooldown (`cool`) in which `ReceiveG` discards every frame; `CooldownEnd` sends `arrive` on `G`'s
stream; `H` resets its side on it and answers `welcome`, and `G` drops `H`'s frames until that `welcome` (old
session). `EpochChange` (AH-6) returns the set to loading, clears the hold and re-arrives; `V`'s handle stays ready
or becomes not ready (a new root that brings `V` unloaded, round 2 finding 6), so `LoadVariant` and the wait for
readiness are explored after an epoch change too. Sizes are in units of the
floor; a message's size is its number of changes (honest) or 0 or the byte bound (forged). The indicator is
`syncIndicator.ts` `peerSyncState` over the adapter's `#heard` map (documents delivered from the peer, and documents
sent to it within the scope as « nothing heard »), « offline » while `G` has `H` unannounced. Weak fairness on
sending, receiving, judging, the loading steps, readiness, the cooldown's end and reconnection; edits, outages,
forgeries, root failures and epoch changes are bounded and unfair.

Abstracted, with the reason: several variants (one stands for all; the bounds per document are per document, the
count bound is exercised by `V`, `X` and `Y`); the new root of an epoch change lists the same documents `R` and `V`
(the worst case of finding 6: both already hold them with equal heads); the root's own readiness (always ready: its
find starts at `setRoot`; a not-ready root takes `V`'s path); the window before the first `setRoot` (the model starts
at it, see the residuals below); the adapter's `#heard` is the repo's `their_heads` (they differ only under
`scopeChanged`, which AH-6 resets with the session); `arrive`'s rate limit and `#schedulePending` (an `arrive` is
accepted, later at worst, see the residuals below); the doubling of the cooldown and its length (one cooldown, of any length); the
single-frame limit (64 MiB; a lone held message may exceed the byte bound); Automerge's bloom-filter rounds; transport
losses (rule L: SyncIndicator); presence and ephemeral messages (never held).

Outside the model, settled by the code or left as residuals (round 2, findings 1 and 7):

- **Before the first `setRoot`, and start exits that open no root** (finding 1): `start()` connects the `Repo` and
  the adapter before `openStart()` has read the pending join and the current project, so frames can arrive while
  `G`'s set has no root yet; and `openStart()` can end without calling `open()` (a pending join, a project not
  present, a root to replace that throws, a superseded start), or `open()` can fail after a newer `open()` started.
  The model starts at `setRoot` and has one epoch at a time, so it does not show these. The code must settle them
  (plan `2026-12-01-e2e3b-admission-hold.md`, AH-5; proven by the block's unit tests, mutant M6 of
  `gates/E2E3b.toml`): the set starts not known (frames are held, AH-1); every
  start exit that opens no root, and `stop()`, call `settle(epoch)` (known with the root only, or empty), so held
  messages are judged (AH-5, the model's `RootFail`); a late failure of an older `open()` calls `settle` with its own
  epoch, which is a no-op once a newer epoch has started, so it never settles the newer root before its variants are
  read.
- **`arrive`'s rate limit spent by epoch changes** (finding 7, residual → E2E3): `H` accepts `arrive` from a peer at
  3 in a burst and then 1 per 20 s (`admission.ts`, `Admission.arrive`). Each epoch change re-arrives (AH-6) after
  `G` has already dropped `H` (`#gone`); if a connection, the start's `setRoot` and two more epoch changes or
  reconnections fall within 20 s, `H` defers the fourth `arrive` (`#schedulePending`), and `G` shows `H` offline, or
  alone, until it is accepted, at most about 20 s later. The stall is bounded and ends by itself (the model's
  « accepted, later at worst »); only a user who changes project repeatedly can cause it, never a peer (no message
  from a peer calls `setRoot`). E2E3 measures it and decides whether `scopeChanged()` should send a dedicated
  « new epoch » handshake outside the `arrive` bucket.

| Property | Rule | Meaning |
|---|---|---|
| `SyncedHonest` | W33 (plan 2026-11-08-netsim-impaired-plan.md, honest sync indicator), E2E3b | « Synchronisé » only with the link up, at least one tracked document, and for each heads heard, equal to mine, and mine held by the other |
| `NeverForeign` | §4.10, §9.4 step 2 (`#not-admitted`), AH-2 | a document `G` never admits, real (`X`) or fabricated (`Y`), never reaches `G`'s repo |
| `HoldBounded` | §9.4 (4 per document and peer, 8 MiB per peer), AH-3 (1028 per peer, 1 KiB floor) | the hold is bounded per document, in count, and in bytes as the spec measures them (each message at least the floor) |
| `PairOrder` | AH-4 | a held message is never older than what `G` already took from `H` for that document (no newer message of a pair overtakes a held one) |
| `TheirSound` | lemma | heads heard from a device are heads that device has |
| `EventuallySynced` (fairness above) | W33 liveness, §5.5 (a held message is not a silent loss), AH-1, AH-2, AH-3, AH-4, AH-6 | with finitely many edits, outages, forgeries and epoch changes, both indicators end at « Synchronisé » and stay there, unless `G`'s root could not be loaded |
| `HeldJudged` | AH-2, AH-5 | every held message is eventually judged |

Constants common to the configurations: `MaxEdits 1`, `HoldPerDoc 1`, `HoldCount 2`, `HoldBytes 3`, `Floor 1`,
`QMax 1` (Wide: `QMax 2`, `HoldPerDoc 2`, `HoldCount 3`, `HoldBytes 4`).

| Configuration | Result (TLC 2 workers) |
|---|---|
| `AdmissionHold.cfg`: honest `H`, `MaxDown 1`, `MaxFail 1` | **exhaustive, no error**: 415 970 states, 125 151 distinct, depth 44, liveness included, 20 s |
| `AdmissionHoldEpoch.cfg`: `MaxEpoch 1` | **exhaustive, no error**: 533 469 states, 178 408 distinct, depth 45, liveness included, 26 s |
| `AdmissionHoldByz.cfg`: `MaxForge 1` | **exhaustive, no error**: 933 970 states, 278 594 distinct, depth 48, liveness included, 52 s |
| `AdmissionHoldWide.cfg`: every event at once (`MaxForge 1`, `MaxFail 1`, `MaxEpoch 1`), invariants only | **exhaustive, no error**: 17 134 602 states, 4 368 121 distinct, depth 55, 1 min 58 s |

Mutants (`mutants/AdmissionHoldMutants.tla`, each config overrides one definition of the sound model, anchor = the
override line in the config; the sound module is never edited; each uses the constants of the configuration named).
Witnesses and the residual use the sound definitions and name an invariant or property the sound model must violate
(anti-vacuity, and no claim the design does not give).

| Mutant | Config | Anchor (config line) | Broken rule | Caught by (TLC) |
|---|---|---|---|---|
| `AdmissionHoldDropUndecided` | main | `Undecided <- NeverUndecided` | today's rule: dropped at once while the set loads (the proven class A trace: `G` « checking », `H` quiet) | `EventuallySynced`, 79 927 distinct, 20 s |
| `AdmissionHoldJudgeEarly` | main | `CanJudge <- JudgeAtRootLoad` | judged when `repo.find(root)` resolves (the loader's drain), before the variants are read | `EventuallySynced`, 136 067 distinct, 33 s |
| `AdmissionHoldNeverJudge` | main | `CanJudge <- NoJudge` | held for good | `HeldJudged`, 14-state trace, 3 s |
| `AdmissionHoldDirectDeliver` | main | `Behind <- NeverBehind` | finding 2: the receive path checks only `ready`; once `V`'s handle is ready a newer frame for `V` is delivered before the held older one the drain has not reached | `PairOrder`, 9-state trace, 2 s |
| `AdmissionHoldHoldUnbounded` | main | `Fits <- AlwaysFits` | no bound | `HoldBounded`, 6-state trace, 1 s |
| `AdmissionHoldNoCountBound` | Byz | `RoomFor <- AlwaysRoom` | finding 1: no per-peer count; `V`, `X` and a zero-byte `Y` exceed it | `HoldBounded`, 7-state trace, 1 s |
| `AdmissionHoldNoByteFloor` | Byz | `Charge <- PayloadOnly` | finding 1: no floor; `H`'s heads-only `V` (zero bytes, charged nothing), then a full-size `Y`, exceed the bytes as the spec measures them | `HoldBounded`, 5-state trace, 1 s |
| `AdmissionHoldFailNeverSettles` | main | `FailPhase <- StillLoading` | finding 5: a failed root load leaves the set loading; held messages wait for ever | `HeldJudged`, 11-state trace, 3 s |
| `AdmissionHoldEpochNoRestart` | Epoch | `RestartOnEpoch <- NoRestart` | finding 6: the epoch change drops a held `V` and keeps the session; `H`'s sync state has equal heads and never resends (`G` « checking ») | `EventuallySynced`, 401 817 distinct, 1 min 6 s |
| `AdmissionHoldJudgeAdmitsAll` | main | `Admits <- AdmitsAll` | a held message is delivered whatever its document | `NeverForeign`, 5-state trace, 1 s |
| `AdmissionHoldSkipUnheard` | main | `PeerState <- SkipUnheardState` | the symptom silenced: a document « nothing heard » no longer keeps « checking » | `SyncedHonest`, 4-state trace, 1 s |
| `AdmissionHoldWitnessEqualHeld` | main | `NoEqualHeld` | witness: `H`'s sync for `V` with `G`'s own heads waits in the hold (the defect's scenario is reached) | violated, 3-state trace |
| `AdmissionHoldWitnessReadyWait` | main | `NoReadyWait` | witness: `V` admitted, its handle not ready, a message for it held (finding 2's window) | violated, 5-state trace |
| `AdmissionHoldWitnessEpochReadyWait` | Epoch | `NoEpochReadyWait` | witness: after an epoch change, the new root's `V` admitted, its handle not ready, a message for it held (round 2, finding 6) | violated, 8-state trace |
| `AdmissionHoldWitnessOverflow` | main | `NoOverflow` | witness: the bound is reached and the overflow path taken | violated, 6-state trace |
| `AdmissionHoldWitnessCooldownDrop` | main | `NoCooldownDrop` | witness: `G` in cooldown while `H`'s sync frames are on the way (they are discarded) | violated, 7-state trace |
| `AdmissionHoldWitnessFailHeld` | main | `NoFailHeld` | witness: a root load fails while a message is held | violated, 4-state trace |
| `AdmissionHoldWitnessForgedHeld` | Byz | `NoForgedHeld` | witness: a fabricated id reaches the hold | violated, 3-state trace |
| `AdmissionHoldResidualTight` | main | `HoldCount = 1` | residual: a per-peer count below the documents a peer syncs before the root lands livelocks (hold `V`, `X` overflows, cooldown, re-arrive, again) | `EventuallySynced`, 171 208 distinct, 32 s |

The two byte rules are each binding in some regime, which is why each mutant is caught: with zero-byte messages the
count binds (no count: three held at cost 3 ≤ `HoldBytes`); with one full-size message the floor binds (no floor: the
full one plus a zero-byte one pass a payload sum of 3, cost 4). With the real values (1028 × 1 KiB = 1 MiB < 8 MiB),
a flood of zero-byte messages meets the count first; the floor keeps the byte bound true to memory when large and
empty messages mix.

The residual is why AH-3's per-peer count must exceed what an honest peer sends before the guest's set is known: one
first message per shared document (heads only, no change), and a peer shares at most its own 257 admitted documents
(`AdmittedSet`, `shareAdmitted`); 1028 leaves a factor 4. A Byzantine member can still force resets, each followed by
the doubling cooldown; with finitely many forgeries the honest traffic still converges (`AdmissionHoldByz.cfg`).

```
java -cp tla2tools.jar tlc2.TLC -workers 2 -config AdmissionHold.cfg AdmissionHold
java -cp tla2tools.jar tlc2.TLC -workers 2 -config mutants/AdmissionHoldDirectDeliver.cfg mutants/AdmissionHoldMutants
```

## CoverageHold (block NI2a, an uncovered change waits and its attestation is pulled)

Defect (netsim NI-2, `main` run 47957365779; plan `docs/plans/2026-12-08-ni2a-attest-repair.md`; open item N-14 of
`docs/protocol/inventaire.md`): after a 25 s blackout during a large paste, the receiver's webview stripped the
sender's resent paste as uncovered (`coverage.ts`, `Coverage.filter`; 66 « sync message dropped »). Attestations are
pushed once with no delivery feedback and the Go side can lose one silently (`deliver` while the session restarts,
`w.held` cleared on `PeerDown`, `onAttest` while the peer is not up, `Verify` before the list holds the signer);
Automerge never resends a change it has sent (`sync.rs`: changes are filtered by `sent_hashes`, cleared only by a reset
or a peer that reports empty heads; « assumes a reliable in-order stream »,
[automerge `sync.rs`](https://github.com/automerge/automerge/blob/main/rust/automerge/src/sync.rs)). The texts never
converge.

Rule (spec §9.4 step 3, §6.2 « Réconciliation », rule H of §5.5; the plan's text for §8.7, its review point 1, and the
two changes the model forced, below): an uncovered change waits in the hold of AH-3 (4 per (peer, document), 8 MiB,
order AH-4), re-judged at each attestation received; `ATTEST_WANT(doc)` goes to the peer that delivered it at the hold
and every 15 s; at most 64 wants per peer per 15 s sent and 128 served; at 30 s the wait ends in a refusal (covered
changes delivered, the rest stripped), the refusal is noted, and a `history-request` goes to the peer that delivered
the message, again every 60 s until it answers; a revocation refuses at once, in the same step, the held changes only
the revoked signer could cover.

`CoverageHold.tla` is a sibling of `AdmissionHold.tla`, not an extension, so that AdmissionHold's runs, state counts and
cached verdicts stay unchanged (the scope loading, the readiness and the indicator are its subject). It models `A`, an
honest writer that sends the receiver `B` its own changes and relays one change of a second writer `W` with `W`'s
attestation (§6.2 « Avant les données »: the attestations of the heads it sends and relays, not yet pushed to `B`,
precede the sync message on the stream); `Z`, a Byzantine member that sends phantom heads (changes no writer ever
attests) and floods `B` with `ATTEST_WANT`; and `B`. `A`'s sync state is `sent_hashes`: a sync message carries every
change not yet sent and none again, except after an AH-3 overflow (the peer is reset, the Go side pushes no
attestation again) or a `history-request`. `A` answers a `history-request` at once with every change outside `B`'s
heads, preceded by the attestations that cover it, as one page that is also the terminal page (§9.6: a page always
answers, even empty); its sync state starts again from `B`'s heads. `Lose` drops, on the Go side, a pushed or answered
attestation, a want or a `history-request`, bounded (a history page rides REPO, whose loss is rule L's, RepoGen).
Coverage (§9.4.3): a change is covered when a non-revoked signer attested it or a descendant; each signer's changes form
a chain and the chains of `A` and `W` are concurrent (worst case: an attestation of `A` never covers `W`'s change).
Time follows Lamport's discrete timers
([Real Time is Really Simple](https://lamport.azurewebsites.net/pubs/charme2005.pdf);
[modelling time, TLA+ wiki](https://docs.tlapl.us/learning:faq:modeling_time)): `TickB` ends one 15 s period of `B`
(each held message ages one step, a want is due again for every pair still waiting, `B`'s caps refill, the 60 s
history-request bound counts down by one; age 2 is the 30 s expiry), `TickA` one period of `A` (its serving cap
refills); equal periods with an arbitrary offset, so the two ticks alternate. Upper bound on an honest round trip:
`TickB` waits until both honest streams are empty and every sendable want and history-request has gone (frames are
lost by `Lose`, never late). A message's period count is a lower bound on its real age, so the model gives a held
message at most as many wants as the code (two) and never more time: conservative for convergence.

Fairness: weak on sending, receiving, wanting, the history-request and both ticks; edits, relays, losses, `Z`'s frames
and revocations are bounded and unfair, so the losses eventually stop. Weak fairness is the honest assumption and is
enough: each of these steps, once enabled, stays enabled until taken, and only a loss can disable a delivery, which
finitely many losses do finitely often. Strong fairness would be needed only for a fair-lossy link with unbounded
losses (a delivery enabled infinitely often, disabled by a loss infinitely often).

Abstracted, with the reason: the byte bound of the hold (8 MiB, its floor and the per-peer count are AdmissionHold's,
same queue); the attestation store's eviction beyond 256 heads (§6.2 « Garde »: a covering head is always kept); the
pending attestations of a signer not yet in the list (a loss until the list catches up, which `Lose` covers); `Z`'s
own attestations (a forged one fails `Verify`; a replayed valid one only covers real heads); the answer `B` sends `Z`
(`Z`'s side is outside the model); the cooldown of an AH-3 reset (AdmissionHold); cross-signer ancestry (concurrent
chains, the worst case for coverage); the paging of a long history (one page, §9.6 covers the rest); rule H's
fallback to another member (one honest holder, `A`).

| Property | Rule | Meaning |
|---|---|---|
| `NoUncovered` | §9.4 step 3 | no change reaches `B`'s `Repo` before an attestation covers it |
| `HoldBounded` | §9.4 step 3, AH-3 | at most `HoldPerDoc` held messages per (peer, document) (bytes: AdmissionHold) |
| `WantCapped` | §6.2 « Réconciliation » | `B` sends at most `WantCap` wants per peer per period |
| `ServeCapped` | §6.2 « Réconciliation » | a node serves at most `ServeCap` wants per peer per period, whatever a Byzantine peer sends |
| `HonestServed` | §6.2, §16.1 (served = 2 × sent) | a want of an honest requester within its own cap is never ignored by the server |
| `RepairedInTime` | §6.2 (« une attestation perdue revient en au plus 15 s + un aller-retour ») | a message of `A` reaches the expiry only after three losses (the attestation and the answers to both wants), while `A`'s documents held at once stay within two periods of wants |
| `NoWantLoop` | §6.2, §9.4 step 3, rule H | a held message is wanted at the hold and once 15 s later, never more: a phantom head never loops |
| `HistoryCapped` | rule H, §16.1 (« refus notés ») | at most one `history-request` per (peer, document) per 60 s: a phantom head costs a bounded rate of requests |
| `RevokedNotHeld` | §6.2 (revocation), plan review point 1 | no held change waits on a revoked signer: the revocation refuses it in the same step |
| `PairOrder` | AH-4 | no newer message of a (peer, document) pair is delivered while an older one is held |
| `JudgedAtOnce` | §6.2 « Réconciliation » (re-judged at each attestation) | the oldest held message of a pair is never one that could already be released |
| `Converges` (fairness above) | §9.4 step 3, §6.2, rule H, N-14 | with `A` honest and answering, not revoked, and finitely many losses, `B` ends up holding every change `A` holds |
| `HoldEnds` (fairness above) | §9.4 step 3, rule H | every wait ends; a phantom head's ends in a refusal at 30 s |

Constants common to the configurations: `MaxEdits 2` (`Phantom`, `Revoke`, `Cap`: 1), `QMax 3`, `WantCap 1`,
`ServeCap 2` (served = 2 × sent, §16.1).

| Configuration (run) | Result (TLC 2 workers) |
|---|---|
| `CoverageHoldHonest.cfg` (`NI2aHonest`): honest `A`, a relay, `MaxLoss 2`, `HoldPerDoc 2` | **exhaustive, no error**: 11 251 states, 5 108 distinct, depth 22, 2 s, liveness included |
| `CoverageHoldLossy.cfg` (`NI2aLossy`): Honest with `MaxLoss 5`: the change expires, the history-request (lost too) is repeated until answered | **exhaustive, no error**: 122 552 states, 53 046 distinct, depth 50, 10 s, liveness included |
| `CoverageHoldPhantom.cfg` (`NI2aPhantom`): `MaxPhantom 2`, `MaxByzWant 3`, `MaxLoss 1`, `HoldPerDoc 1` | **exhaustive, no error**: 126 177 states, 37 500 distinct, depth 33, 10 s, liveness included |
| `CoverageHoldRevoke.cfg` (`NI2aRevoke`): `MaxRevoke 1` (of `A`, `W` or `Z`), a relay, a phantom, `MaxLoss 1` | **exhaustive, no error**: 52 486 states, 18 265 distinct, depth 28, 5 s, liveness included |
| `CoverageHoldRegain.cfg` (`NI2aRegain`, FM1b-4m1, §9.4 « Droit rendu »): Revoke, the right given back at any moment; until then the signer's attestations are dropped. The model gives it back to both sides at once, restarts always and allows one revocation: neither the free order of arrival nor a right that flaps is proved here, only by the tests (FM1b4m1-N1, N5, N7, N9) | **exhaustive, no error**: 258 803 states, 93 084 distinct, depth 34, 28 s, liveness included |
| `CoverageHoldCap.cfg` (`NI2aCap`): two documents, `MaxLoss 2`, `HoldPerDoc 1`: the want cap binds | **exhaustive, no error**: 1 042 states, 501 distinct, depth 18, 1 s, liveness included |
| `CoverageHoldAll.cfg` (`NI2aAll`): every event at once on one document (`MaxEdits 2`, a relay, `MaxLoss 2`, a phantom, a want of `Z`, a revocation), invariants only | **exhaustive, no error**: 5 148 780 states, 1 391 976 distinct, depth 38, 34 s (with liveness, checked once by hand: 1 391 976 distinct, no error, 6 min 49 s) |

Mutants (`mutants/CoverageHoldMutants.tla`, each config overrides one definition of the sound model, anchor = the
override line in the config; the sound module is never edited; each uses the constants of the configuration named,
with the changes listed). Witnesses use the sound definitions and name an invariant the sound model must violate
(anti-vacuity).

| Mutant (run `NI2a…`) | Config | Anchor (config line) | Broken rule | Caught by (TLC) |
|---|---|---|---|---|
| `DropUncovered` | Honest, `MaxLoss 1`, `MaxRelay 0` | `Holds <- DropsInstead` | today's code: an uncovered change stripped at once (no wait, so no expiry and no history-request); one lost attestation, no resend (`sent_hashes`): the NI-2 counterexample | `Converges`, 10-state lasso (edit, send, the attestation lost, the change stripped, then nothing), 58 distinct, 1 s |
| `NoWant` | Honest, `MaxLoss 1` | `WantOn <- NoWantOn` | a hold without a want: one lost attestation waits until the expiry (rule H still converges, a minute later) | `RepairedInTime`, 8-state trace, 1 s |
| `ReleaseEarly` | Honest | `Releasable <- ReleaseAny` | a held message released before it is covered | `NoUncovered`, 8-state trace, 1 s |
| `NoExpiry` | Phantom | `Expired <- NeverExpired` | no 30 s expiry: a phantom head is wanted every 15 s for ever | `NoWantLoop`, 9-state trace, 1 s |
| `NoExpiryLive` | Phantom, `NoWantLoop` left out | `Expired <- NeverExpired` | the same: the phantom head waits for ever | `HoldEnds`, 14-state lasso, 8 604 distinct, 3 s |
| `ServeUncapped` | Phantom | `ServeOK <- ServeAlways` | every want served: `Z`'s flood | `ServeCapped`, 7-state trace, 1 s |
| `WantUncapped` | Cap | `WantOK <- WantAlways` | every due want sent | `WantCapped`, 11-state trace, 1 s |
| `OutOfOrder` | Honest | `QueueBehind <- NeverBehind` | AH-4 broken: `W`'s covered change delivered past `A`'s older held one | `PairOrder`, 9-state trace, 1 s |
| `HoldUnbounded` | Phantom | `Fits <- AlwaysFits` | no bound | `HoldBounded`, 5-state trace, 1 s |
| `RevokeLeavesHold` | Revoke | `RevokeRefuses <- KeepsHold` | revocation leaves the hold until the expiry (review point 1) | `RevokedNotHeld`, 4-state trace (a phantom held, `Z` revoked, still held), 1 s |
| `RegainNoRestart` | Regain | `RestartsOnRegain <- NoRestartOnRegain` | a right given back starts no session again: what was refused stays in `sent_hashes` (FM1b-4m1). The model restarts at every return, the code only with a peer whose change it refused (test FM1b4m1-N3); the memory of refusals is outside the model (N1) | `Converges`, 9-state trace (`A`'s change refused, its right back, nothing sent any more), 3 s |
| `NoRejudge` | Honest | `RejudgeOnAttest <- NoRejudgeOnAttest` | an attestation kept, the hold judged only at the next period | `JudgedAtOnce`, 8-state trace, 1 s |
| `NoHistoryRequest` | Lossy | `HistoryOnExpiry <- NoHistoryOnExpiry` | an expiry sends no history-request: past three losses in one wait the change is never sent again | `Converges`, 19-state lasso, 11 451 distinct, 3 s |
| `HistoryUncapped` | Phantom | `HreqOK <- HreqAlways` | a history-request at every expiry, whatever the last one's age | `HistoryCapped`, 8-state trace, 1 s |
| `EqualCaps` | Honest | `ServeOK <- ServeAtWantCap` | served = sent (64 and 64): the server's period overlaps two of the requester's, an honest want is ignored | `HonestServed`, 11-state trace (the second want falls in the server's same period), 1 s |
| `WitnessHold` | Honest | `NoHeld` | witness: an honest change waits in the hold | violated, 5-state trace |
| `WitnessWant` | Honest | `NoWantSent` | witness: an `ATTEST_WANT` is sent | violated, 6-state trace |
| `WitnessRepair` | Honest | `NoRepair` | witness: a held message released once its want is answered | violated, 8-state trace |
| `WitnessExpiry` | Phantom | `NoExpired` | witness: a phantom head refused at 30 s | violated, 6-state trace |
| `WitnessRevoke` | Revoke | `NoRevokeRefused` | witness: a revocation refuses a held change at once | violated, 4-state trace |
| `WitnessCapDefer` | Cap | `NoCapDefer` | witness: a due want waits for the cap | violated, 10-state trace |
| `WitnessOverflow` | Phantom | `NoOverflow` | witness: the hold bound reached, the overflow path taken | violated, 5-state trace |
| `WitnessHistory` | Lossy | `NoHistoryRequest` | witness: an expiry sends a history-request | violated, 13-state trace |

Two rule changes came from the model (decided for NI2a, 2026-12-08):

- **Rule H's trigger for « uncovered »** (first draft: residual `ResidualThreeLosses`, `Converges` violated). Three
  losses within one wait (the pushed attestation and the answers to both wants) let the hold expire, and nothing
  brought the change back: `A`'s `sent_hashes` holds it, and rule H sent `history-request` only « quand la cause peut
  avoir disparu (nouvelle attestation … reçue) », which never happens when the missing thing is the lost attestation.
  The same holds for more uncovered documents per peer than two periods of wants (2 × 64) can reach before they
  expire. Now an expiry notes the refusal and sends a `history-request` to the peer that delivered the message. One
  request was not enough: the model found the request itself lost and nothing left to repeat it (five losses,
  `Converges` violated); the request is repeated every 60 s while the refusal stays noted, until that peer answers
  (a page, terminal or not). Toward a peer that never answers (`Z`), that is one request per minute per document,
  the cost rule H already states.
- **Served = 2 × sent** (first draft: residual `ResidualEqualCaps`). With fixed periods of equal length on each node and
  an arbitrary offset, the server's 15 s period overlaps two of the requester's, so an honest requester can send it
  twice its cap in one of its periods; with « 64 sent, 64 served » the excess is ignored, and two losses (the
  attestation, one answer) already reached the expiry. With rule H's history-request this no longer breaks
  convergence, only timeliness (`RepairedInTime` with `HonestServed` left out is violated too); `AttestWantServedPerPeriod`
  = 2 × `AttestWantSentPerPeriod` (128 against 64) closes it.

```
java -cp tla2tools.jar tlc2.TLC -workers 2 -config CoverageHoldLossy.cfg CoverageHold
java -cp tla2tools.jar tlc2.TLC -workers 2 -config mutants/CoverageHoldNoHistoryRequest.cfg mutants/CoverageHoldMutants
```

## WriteBudget (block WB, sync/1 write budget)

**Superseded by SendPath** (design W38, RC6): this model has no transport window and no reverse path, so the
sender sees progress at the reader's rate on every tick, which is not true on a relayed circuit. It stays as
the record of block WB; its rule WB-2 is checked again, on the windowed path, by the SP1 configurations of
`SendPath`.

Rule: `docs/plans/2026-11-08-netsim-impaired-plan.md`, section "Block WB: executable specification". It has two
parts, WB-1 and WB-2, and refines spec §5.5 rule L's « flux … sans progrès » for sync/1.

`WriteBudget.tla` models one large message sent to one peer: `mux.sendFragmented` over `frame.WriteProgress`.

- **Time** is a variable advanced by `Tick`, with upper-bound timers (Lamport, "Real Time is Really Simple"):
  `Tick` is disabled once a deadline has expired, so the cut happens before time can pass it.
- **Rule L:** a failed write loses the message, which is resent from its first byte.
- **The rule:**
  - WB-1: fail after `Idle` ticks without progress;
  - WB-2: fail once elapsed ≥ `Idle + S / Floor`, `Floor` being `FloorRate`.
- **Scale-free:** one tick = `WriteIdle / Idle`, and one unit = `Floor` × one tick.
- **An honest link** is a token bucket at `Floor` (slack `Burst ≤ Floor · Idle`) that never stalls for `Idle`
  ticks.
- **Any other reader** takes 0..`MaxRate` units per tick, and may stop for good:
  - `Stop` has no fairness, as ConnCredit's `Stall`;
  - weak fairness on `Tick` is fairness on time, never a promise that such a reader reads again.

Not covered:

- the interactive frames between fragments: the mux guarantees fragments one frame in four, and `FloorRate`
  accounts for it;
- the rule I cadence: it delays a resend, never prevents one;
- several peers: there is one sender per peer, each with its own budget;
- the v2 LARGE lane.

| Property | Rule | Meaning |
|---|---|---|
| `Delivered` (weak fairness on `Tick`, `Fail`, `Deliver`) | WB-2, §5.5 rule L | no resend loop: on a link with sustained progress ≥ `Floor`, every message is eventually delivered |
| `StopCut` | WB-1 | a reader that stops reading is cut within `Idle` ticks |
| `HoldBound` | WB-2 | whatever the reader does, one attempt holds the sender at most `HoldMax = Idle + S / Floor` |
| `CutEventually` | WB-1, WB-2 | whatever the reader does, every started attempt ends (delivered or cut) |

| Configuration | Result |
|---|---|
| `WriteBudget.cfg`: honest; S 8, Idle 2, Floor 1, MaxRate 4, Burst 1, MaxMsg 1 | **exhaustive, no error**: 295 states, 68 distinct, depth 10, liveness included, < 1 s |
| `WriteBudgetAny.cfg`: any reader, constants of `WriteBudget.cfg` | **exhaustive, no error**: 700 states, 290 distinct, depth 12, liveness (`CutEventually`) included, < 1 s |

Reachability witnesses were checked once, outside the task: an idle cut and a hold of exactly `HoldMax` are
reachable, so the properties are not vacuous.

Mutants (`mutants/WriteBudgetMutants.tla`, each config overrides one definition of the sound model, anchor = the
override line in the config; the sound module is never edited):

| Mutant | Anchor (config line) | Broken rule | Caught by |
|---|---|---|---|
| `WriteBudgetFixedFloor` | `Limit <- FixedLimit` | today's `WriteIdle + S / MinRate`, with the link at half of `MinRate` (NI-3: 8 vs 16 KiB/s) | `Delivered` (fail, resend, fail: a lasso) |
| `WriteBudgetIdleOnly` | `Expired <- IdleOnlyExpired` | no total bound (nginx `send_timeout` style): a drip-feed holds the write | `HoldBound` |
| `WriteBudgetTotalOnly` | `Expired <- TotalOnlyExpired` | no idle bound: a reader that stops is cut only at the total deadline | `StopCut` |
| `WriteBudgetNoCut` | `Expired <- NeverExpired` | neither bound (a plain blocking write) | `CutEventually` |

```
java -cp tla2tools.jar tlc2.TLC -workers 2 -config WriteBudget.cfg WriteBudget
java -cp tla2tools.jar tlc2.TLC -workers 2 -config mutants/WriteBudgetFixedFloor.cfg mutants/WriteBudgetMutants
```

## SendPath (W38, the send path end to end; rules SP-1..SP-9)

Rule: `docs/plans/2026-11-09-send-path-design.md`, §3.3 (SP-1..SP-8), §4, and the section "SP1: executable
specification" (rule SP-9, block SP1). One module checks two rule sets on the **same path**: the v2 target
(LARGE lane with receiver credit) and the v1 interim of block SP1 (sync/1). The rule set is chosen by constants.

**The path** (one unit = C = 8 KiB; one tick = C / the link rate, so the floor F = 2 KiB/s gives 4 s ticks and
NI-3's 8 KiB/s gives 1 s ticks):

- the object's **stream window** `Wt`, reopened by the reader's window updates in quanta `Uq` (yamux: `Wt/2`);
- the **session queue** (yamux `sendCh`): a `Write` returns once its frames are queued;
- the **hop** Alice → relay: the relay's receive window `H` on her circuit stream, reopened in quanta `Uh`;
- the relay's **forward buffer** (RC3's bufferbloat), then the **bottleneck queue** of `Qn` data units (netem),
  **shared by both directions**: Bob's window updates, credits and pongs wait in it behind Alice's data. Its
  delay when full, `Qn` ticks, is the contract's `D`;
- small frames (typed units, RST, announce, updates, credits, pings) cost no service time but keep their place;
- the **muxer's liveness timers**, each its own cut of the whole session (every stream, the typing lane
  included): the write valve (`ConnectionWriteTimeout`: the send loop blocked on the hop for `Tw`) and the
  keepalive (every `Ka`, a ping put at the head of the session queue, flushed and then answered, each within
  `Tk`; go-yamux uses `ConnectionWriteTimeout` for both). The keepalive starts in any phase;
- rule L (§5.5): a cut or a lost session changes the epoch and tells the webview; the next epoch announces the
  object again and the reader answers with its offset (SP-5; v1: 0);
- time: Lamport upper-bound timers, as in `WriteBudget`: `Tick` is disabled while an urgent step is enabled;
- the reader: honest (reads at once, tells the truth) or any (drips, stops for good with no fairness, forges one
  credit, states any offset up to what it holds);
- v1 only: the reader's partial-message timer (`partialTTL`, `Tpart`), and one silence of the bottleneck
  (`Blk`: NI-2's blackout plus QUIC's probe backoff).

**Not covered:** the receiver-side SP-4 timer (a writer that drips); several objects or lanes on one session
(bulk, REPO bursts: SP-3's hop margin must count every lane's credit); rate changes and cross traffic (the honest
link is the contract's worst case, rate exactly F, queue full to D; a faster link only brings credit sooner,
argued, not checked); yamux window auto-tuning (`Wt` is the window in effect; the grown case is a configuration);
QUIC's own loss recovery; Byzantine window updates; Bob's own keepalive (symmetric: his pong to Alice queues
behind her data); the rule I cadence; CONTROL (`ConnCredit`'s `ControlLive`, reused with its two mutants).

| Property | Rule (design §3.3, spec) | Meaning |
|---|---|---|
| `NoFalseCut` | SP-4 derivation, SP-6 | an honest link inside the contract is never cut |
| `NoSessionLoss` | SP-3 (hop), SP-9 | an honest link never loses its session to the muxer's write valve or keepalive |
| `WindowNeverBinds` | SP-3 | the object's `Write` is never blocked by the transport window |
| `InteractiveBound` | SP-7 | a typed unit reaches the reader within `Lmax` ticks |
| `StopCut` | SP-4 | a reader that stops is cut within `T_p` + `D` of its last report |
| `HoldBound` | SP-4 (v1: WB-2) | any reader holds the lane at most `(S/P + 1)·T_p` (v1: the WB-2 total) |
| `BoundedWaste` | SP-5, SP-6 | units sent ≤ `S` + (lost attempts) × `Win` |
| `CreditSane` | SP-8 | the sender never believes more was consumed than it sent |
| `NoSilentLoss` | §5.5 rule L | every lost attempt changed the epoch and told the webview |
| `NoSilentDrop` | §5.5 rule L (v1) | the reader never drops a partial message that its sender goes on writing |
| `DeliveredHonest` (weak fairness on time and every urgent step) | SP-6 | honest link ⇒ delivered, in one attempt per lost session |
| `CutEventually` (same fairness) | SP-4 | whatever the reader does, every open attempt ends |

**Rule SP-3, measured on the model.** In units, the stream never binds while `Win ≤ Wt − Uq + 1`, and the hop never
fills while `Win ≤ H − Uh + Qn` (the reader's updates lag its reads by less than one quantum; the bottleneck holds
`Qn` units downstream of the relay). The design's `(1 − θ)·Wt` is the byte form, with one byte of slack instead of
one unit; `SendPathCapAboveWindow` uses the first binding value in units, 5.

| Configuration (sound) | Constants | Result (TLC 1.8.0, 2 workers) |
|---|---|---|
| `SendPathHonest.cfg` | rules SP-1..SP-9; S 8, Wt 6 / Uq 3, hop 8 / 2, Qn 2, Win 2, P 4, T_p 10, Tk 10, Ka 7, one loss, one typed unit | **exhaustive, no error**: 233 153 states, 89 858 distinct, depth 78, liveness included, 04s |
| `SendPathHop.cfg` | as above, hop 2 / 1 (smaller than the window), Win = Wmax = 3 | **exhaustive, no error**: 709 393 states, 259 015 distinct, depth 81, liveness included, 12s |
| `SendPathAny.cfg` | any reader; S 4, Wt 4 / Uq 2, Qn 1, Win 2, P 2, T_p 4, one forged credit, keepalive off | **exhaustive, no error**: 227 022 states, 97 031 distinct, depth 76, liveness included, 04s |

Smallest safe values, found by bisection on the sound configurations (the value below each one fails): `T_p`
6 ticks (24 s at the floor; the design's 40 s keeps 16 s of margin); ping timeout 3 ticks with Win 2 and 5 ticks
with Win 3 (12 s and 20 s: today's 10 s is too short even on v2, hence SP-9).

Mutants (`mutants/SendPathMutants.tla` holds the overrides; the other mutants change rule-set constants; anchor =
the changed config line):

| Mutant | Anchor (config line) | Broken rule | Caught by |
|---|---|---|---|
| `SendPathWriteReturn` | `Measure = "write"` (with `Credit = FALSE`, `Tp = 4`) | progress = « the `Write` returned », idle below `U/R` + delay: scenario 7 | `NoFalseCut` |
| `SendPathFixedFloor` | `Total = 6` | a size-dependent total timer above the link's rate | `DeliveredHonest` |
| `SendPathNoCap` | `Win = 6` | no cap on the credit window | `InteractiveBound` |
| `SendPathCapAboveWindow` | `Win = 5` | `Wmax` above `(1 − θ)·Wt` | `WindowNeverBinds` |
| `SendPathSharedWriter` | `Shared = TRUE` (with v1 progress, no credit) | v1's single stream: the typed unit waits for the bulk `Write` | `InteractiveBound` |
| `SendPathFromZero` | `Resume = FALSE` | the reader's offset ignored (no SP-5) | `BoundedWaste` |
| `SendPathStackedWindows` | `Win = 4` (hop configuration) | the credit sized against the stream window only: the hop below it binds by accident | `NoSessionLoss` (write valve) |
| `SendPathMuxWriteTimeout` | `Tw = 2` (no credit, window 8 over a hop of 4) | today's 10 s write valve on a stream paced by its transport window (E1) | `NoSessionLoss` (write valve) |
| `SendPathKeepaliveBehindData` | `Tk = 2` (hop configuration) | today's 10 s ping timeouts: the ping queues behind data (E1b) | `NoSessionLoss` (keepalive) |
| `SendPathSilentAbandon` | `RuleL <- NoRuleL` | a cut without rule L | `NoSilentLoss` |
| `SendPathNoCut` | `Expired <- NeverExpired` | no progress timer | `StopCut` |
| `SendPathNoCutLive` | `Expired <- NeverExpired` | the same, liveness form | `CutEventually` |
| `SendPathZeroOnly` | `Quantum <- UnitQuantum` | the timer re-armed by every unit | `HoldBound` |
| `SendPathTrustCredit` | `CreditOK <- TrustAll` | a credit beyond what was sent is believed | `CreditSane` |
| (`ControlLive`) | the `ConnCredit` mutants | CONTROL waits behind data | `ControlLive` |

## SP1 (block SP1: the v1 sync/1 interim, on the SendPath model)

Rule: the design doc's sections "SP1: executable specification" and "SP1 decisions". sync/1 as it is (no credit,
progress = a 32 KiB fragment `Write` returned, one stream, resend from byte 0), with the decided constants:
`WriteIdle` 90 s, the WB-2 total `WriteIdle + S / 2 KiB/s`, `partialTTL` 120 s, the yamux stream window pinned at
256 KiB (`Wt` = 32, update 128 KiB), and the muxer's `ConnectionWriteTimeout` stated at 120 s, keepalive every 30 s.
The 879 KiB paste is `S` = 110 units. The relay hop is a **hypothesis fitted to E1** (128 KiB, reopened in 64 KiB
quanta: 10.7 s at 6 KiB/s against E1's 10.0 s block before the session closed). Rounding is conservative: timers
down, delays up.

How the muxer's one constant becomes model timers (go-yamux v5.1.0 `session.go`):

- the **write valve** `Tw` is the earliest firing, `ConnectionWriteTimeout` / 2 = 60 s of blocking on one frame
  (`sendLoop` extends the conn deadline to now + 120 s only once less than 60 s remains, so a blocked frame write
  fails after 60 to 120 s): 60 ticks at 8 KiB/s, 45 at 6 KiB/s, 15 at the floor;
- the **ping timeouts** `Tk` get the full 120 s each (`Ping`: one timer for the flush, reset for the answer): 120,
  90 and 30 ticks; the keepalive interval `Ka` 30 s is rounded down (28 s at the floor).

| Configuration (sound) | Link | Result (TLC 1.8.0, 2 workers) |
|---|---|---|
| `SP1Relay.cfg` | NI-3: 8 KiB/s, queue 6 s (E1's first-stall excess 5.8 s), one typed unit, `Lmax` 36 s | **exhaustive, no error**: 1 100 747 states, 410 949 distinct, depth 590, liveness included, 22s |
| `SP1Floor.cfg` | F = 2 KiB/s, D = 5 s (queue 8 s), `Lmax` 36 ticks (144 s) | **exhaustive, no error**: 286 975 states, 140 354 distinct, depth 590, liveness included, 06s |
| `SP1RelayKeepalive.cfg` | SP1Relay with the keepalive (30 s, any phase) | **exhaustive, no error**: 1 716 522 states, 620 782 distinct, depth 600, liveness included, 35s |
| `SP1FloorKeepalive.cfg` | SP1Floor with the keepalive (28 s) | **exhaustive, no error**: 221 814 states, 95 344 distinct, depth 614, liveness included, 04s |
| `SP1Hop.cfg` | 6 KiB/s, window 256 KiB, hop 128 KiB, keepalive on | **exhaustive, no error**: 607 469 states, 251 064 distinct, depth 604, liveness included, 12s |
| `SP1Grown90.cfg` | 6 KiB/s, stream window grown to 512 KiB, hop 512 KiB, keepalive off (a margin beyond the pin) | **exhaustive, no error**: 56 099 states, 20 495 distinct, depth 582, liveness included, 01s |
| `SP1GrownKeepalive.cfg` | SP1Grown90 with the keepalive (a residual at 90 s, closed by 120 s) | **exhaustive, no error**: 4 150 710 states, 1 460 463 distinct, depth 596, liveness included, 01min 34s |
| `SP1Blackout.cfg` | SP1Relay plus one 50 s silence during the paste (keepalive off: NI-2 is direct QUIC, no yamux) | **exhaustive, no error**: 134 560 states, 45 191 distinct, depth 636, liveness included, 03s |
| `SP1Silence.cfg` | one silence as long as `WriteIdle` (90 s), no write valve (direct QUIC), `NoSilentDrop` and `CutEventually` only (such a silence may cut the sender) | **exhaustive, no error**: 129 574 states, 42 745 distinct, depth 676, liveness included, 03s |
| `SP1Any.cfg` | any reader, small sizes (S 6, Wt 2, idle 3, total 9) | **exhaustive, no error**: 17 854 states, 9 486 distinct, depth 88, liveness included, 00s |

**What SP1 guarantees (proved on these configurations):**

- an honest link at 8 KiB/s or at the 2 KiB/s floor is never cut by `WriteIdle` and delivers the paste in one
  attempt: no resend loop (NI-3 C1, and C3's « resyncs 0 ») (`NoFalseCut`, `DeliveredHonest`; SP1-1, SP1-2);
- the session survives the muxer's timers at 120 s: at 8 KiB/s, at 6 KiB/s through the E1 hop, at the floor through
  a 128 KiB hop (`NoSessionLoss`; SP1-4, SP1-5);
- a 50 s silence (NI-2) during the paste neither cuts it nor makes the reader drop it, and no silence as long as
  `WriteIdle` makes the reader drop a message its sender still writes (`NoSilentDrop`; SP1-3);
- a stopped reader is cut within `WriteIdle` + D, a drip within the WB-2 total (`StopCut`, `HoldBound`,
  `CutEventually`; SP1-1, SP1-2).

Smallest safe values found by bisection (invariants only; the value below each one fails): `WriteIdle` 22 s at
8 KiB/s (E1's first stall is 21.8 s) and 76 s at the floor, so 90 s keeps 14 s of margin there; the write valve 9 s
of blocking at 8 KiB/s and 36 s at the floor (so `ConnectionWriteTimeout` ≥ 72 s; 120 s gives a valve of 60 s at
its earliest); the ping timeouts 28 s at 8 KiB/s and 80 s at the floor (120 s); `partialTTL` 91 s against a 90 s
silence (`SP1Silence`). The model has no reverse propagation delay, so the last bound has no margin: the design keeps
`WriteIdle` + 2D + 10 s = 120 s.

**What SP1 does not guarantee (residual witnesses, which must violate):**

- typing latency on the relay: the path alone holds a typed frame up to **36 s at 8 KiB/s** (smallest bound by
  bisection; 144 s at the floor): it waits for the blocked fragment `Write`, then behind a stream window in the
  relay. NI-3 C2 (10 s) stays a declared known failure until ADR 0034 step 6 (`SP1TypingResidual`);
- the keepalive when the relay buffers a whole 256 KiB window at the floor: the ping then needs 140 s (35 ticks;
  34 fail), above the decided 120 s (`SP1FloorKeepaliveBigHop`). E1b did not measure a relay buffering that much,
  and did not run at 2 KiB/s; the gate's NI-3 runs at 8 KiB/s;
- resent bytes: a lost session still resends the whole message (v1 has no SP-5);
- a silence of 60 s or more while the session's send loop is blocked closes the session (the valve at its
  earliest): that is outside the contract (D = 5 s) and goes through rule L, never silently.

| Mutant | Anchor (config line) | Broken rule | Caught by |
|---|---|---|---|
| `SP1Idle20` | `Tp = 20` | `WriteIdle` back to 20 s: scenario 7's false cut (first stall 16 + 5 s) | `NoFalseCut` |
| `SP1FixedFloor` | `Total = 36` | the WB-2 total at the old 16 KiB/s | `DeliveredHonest` |
| `SP1FloorGrown` | `Wt = 64` | window auto-tuning (512 KiB): the quantum doubles and 90 s is short at the floor | `NoFalseCut` |
| `SP1HopValve10` | `Tw = 7` | yamux 10 s: today's write valve, hop 128 KiB at 6 KiB/s (E1's session close) | `NoSessionLoss` |
| `SP1KeepaliveBehindData` | `Tk = 10` | yamux 10 s: today's ping timeouts at 8 KiB/s (E1b's keepalive timeout) | `NoSessionLoss` |
| `SP1PartialTTL30` | `Tpart = 30` | today's `partialTTL` under `WriteIdle` 90 s: a silent loss after a 50 s silence | `NoSilentDrop` |
| `SP1PartialTTLAtIdle` | `Tpart = 90` | `partialTTL` = `WriteIdle`: the reader's timer and the sender's re-arming meet at the end of a 90 s silence | `NoSilentDrop` |
| `SP1NoTotal` | `TotalBound <- NoTotal` | no WB-2 total | `HoldBound` |
| `SP1NoCut` | `Expired <- NeverExpired` | neither bound | `StopCut` |
| `SP1TypingResidual` | `Lmax = 10` | residual witness: NI-3 C2's 10 s | `InteractiveBound` |
| `SP1FloorKeepaliveBigHop` | `H = 64` | residual witness: a relay that buffers a whole window | `NoSessionLoss` |

The whole `mise run formal` (TLA+: every model of this directory, 62 runs; then Alloy) took 320 s on 2 workers
(2026-11-09, after the SP1 decisions); every sound configuration above held and every mutant and residual witness
was caught.

```
java -cp tla2tools.jar tlc2.TLC -workers 2 -config SendPathHonest.cfg SendPath
java -cp tla2tools.jar tlc2.TLC -workers 2 -config mutants/SP1Idle20.cfg mutants/SendPathMutants
```

## LinkProbe (spec §8.5, ADR 0036: `/inkwell/linkprobe/1.0.0`)

`LinkProbe.tla` models one direction of one QUIC connection over several probe streams: the prober P sends data
packets and PROBEs on its stream; the responder R counts **every** packet of P it receives (the PROBE's own
included), answers PROBEs from a credit kept **per connection**, bounds the PROBE rate by the stream's age, holds
at most one inbound stream and refuses a new one for `Gap` (B/2) after any end and `B` after a violation, and may
accept a stream up to `AccDelay` ticks after P opened it (PROBEs above the rate bound by at most `DropMax` are
then dropped, not a fault: review 3, F6); P keeps
outstanding PROBEs and accepted samples and computes the figure from two samples at least `W/2` apart. Each rule
of §8.5.5 and §8.5.6 is a named operator, so that a mutant overrides exactly one (16 properties, 19 mutants,
4 configurations; revised for reviews 2 and 3 of the probe). An honest configuration needs `MaxOut` above the round
trip in intervals (`O = 8` against `PTO / I` in the spec): with `MaxOut = 1`, TLC finds echoes that always
arrive after the next PROBE and a figure that never becomes known.

- **Time** is ages in ticks (one tick = E = 500 ms, the cost of one echo and the fastest PROBE rate). Each age is
  capped where nothing distinguishes larger values (an in-flight item at `D`, an outstanding PROBE at `PTO + 1`,
  a sample at `2W + 1`, a stream's age at `MaxProbes + 2`, the elapsed time at `MaxStreams × MaxProbes`), so the
  state space is finite while time is unbounded. `Tick` is disabled while the prober's timer is due (a PROBE per
  interval, a stream as soon as it may open, a reset to see) and, on an honest network out of a stall, while an
  item has been in flight `D` ticks (Lamport's upper-bound timer).
- **Honest = TRUE:** R answers truthfully from its credit (refilled one echo per tick, at most `CreditMax`),
  drops a PROBE without credit and without fault, resets the stream on a seq not increasing or above the rate
  bound; data packets may be lost or overtake PROBEs (a ghost records each crossing); the network may **stall**
  (holds everything, then delivers in a burst); the transport may end a stream; the connection may restart
  (bounded by `MaxRestarts`).
- **Greedy = TRUE:** the prober ignores the spacing and the backoff, reopens at once and opens a second stream
  while one is open (a flooding peer, honest otherwise): the credit, the rate bound, the single inbound stream
  and the refusal must still hold (`CreditMax = 1`, so that the credit, not the rate bound, bounds the echoes;
  `DropMax = 0`, so that three PROBEs at once exceed the bound).
- **Honest = FALSE:** R is Byzantine: for each PROBE it answers the right seq, the one before or the one after,
  with a count of 0, the truth or more than was ever sent, or does not answer; the network has no deadline.
- **Streams:** a stream ends by a violation either side detects (P's samples cleared on its own), by a reset R
  raised, or by the transport (samples kept); P reopens after `B` ticks; whatever was in flight on an ended stream
  has no effect when it arrives (§8.5.3).

Not covered (corpus `linkprobe.json` instead): the negotiation and `na`, the transport and role table, the
one-message writer, ignorable messages and their budget, bytes read in chunks, the 10 s negotiation and closing
timeouts, the 1024 bytes read after the FIN, the 1/64 clock margin of the rate bound (it only widens the bound), the responder's stack discarding a late packet (it is `LoseData`: never counted, spec §8.5.2), the level of §8.5.5 step 6 (pure arithmetic: vectors and
`TestStepBoundaries`). The size of the figure's error under crossings is statistical (`scripts/netsim/c5model.py
errors`, ADR 0036 « Levels »); the model proves its zero point (`Exact`).

| Property | Rule | Meaning |
|---|---|---|
| `Bounded` | §8.5.7 | at most `MaxOut` outstanding PROBEs and `MaxSamples` samples |
| `SampleBounded` | §8.5.5 step 3 | no accepted count exceeds what P sent, whatever R says |
| `NoLateSample` | §8.5.5 step 3 | no ECHO more than one PTO after its PROBE becomes a sample |
| `Monotone` | §8.5.5 step 3 | samples never go backwards in sent or received counts |
| `CurrentConnection` | §8.5.5, restart | every sample belongs to the current connection |
| `FigureInRange` | §8.5.5 step 5 | a known figure is in 0..1000 ‰, against a hostile responder with data packets (Any) and when a data packet overtakes a PROBE (Honest) |
| `SampleMatches` | §8.5.3, post-end rule | (honest) a sample pairs an ECHO with the very PROBE it answers, never one of an ended stream |
| `HonestNoViolation` | §8.5.6 steps 1, 3, 4, 5, §8.5.8 | an honest responder and an honest prober never raise a violation and the prober is never refused, a stall and its burst included, and an acceptance delay (`LinkProbeAccept`) |
| `EchoBound` | §8.5.6 step 3, §8.5.10 | (honest responder, flooding prober included) at most `CreditMax + t` echoes in `t` ticks on a connection, across its streams |
| `Exact` | §8.5.5 « Exactitude », §8.5.6 | (honest) with no loss and no packet crossing a PROBE (delivered or still in flight), a known figure is exactly 0 |
| `OneInbound` | §8.5.6 step 1 | (any responder, flooding prober) R never holds two inbound streams |
| `BanHolds` | §8.5.6 steps 1, 5 | R never accepts a stream while it is refusing |
| `RateBound` | §8.5.6 step 3 | (honest) R never reads a seq more than `DropMax` above `age / E + 2` on its stream (a flood is cut) |
| `Live` (weak fairness on opening, sending, delivery, `Tick`, seeing a reset, the end of a stall) | §8.5.5 | (honest) once no stall, stream end or restart remains and a fresh stream is open, the figure becomes known |
| `Reopens` | §8.5.5 step 7 | (honest) a stream that ended reopens |
| `NeverBlocked` | §8.5.5 step 2 | (any responder) an open stream sends all its PROBEs or ends: P never waits on R |

| Configuration | Result |
|---|---|
| `LinkProbeHonest.cfg`: honest; 3 PROBEs per stream, 2 streams, 1 data packet, MaxOut 2, MaxSamples 2, PTO 2, W 3, NMin 1, D 1, B 1, Gap 1, AccDelay 0, DropMax 1, CreditMax 2, 1 stall, 1 transport end, no restart (checked in the Byzantine configuration) | **exhaustive, no error**: 3 605 582 states, 1 677 688 distinct, depth 40, liveness (`Live`, `Reopens`) included, 95 s (2 workers) |
| `LinkProbeGreedy.cfg`: honest responder, **flooding prober**; 3 PROBEs per stream, 2 streams, no data, CreditMax 1, DropMax 0, 1 transport end | **exhaustive, no error**: 8 127 states, 4 588 distinct, depth 22, `NeverBlocked` included, 1 s |
| `LinkProbeAny.cfg`: Byzantine responder, untimed network; 2 PROBEs per stream, 2 streams, 1 data packet, MaxOut 1, NMin 2, 1 restart, no stall and no transport end (checked in the honest configuration) | **exhaustive, no error**: 1 997 816 states, 546 786 distinct, depth 27, liveness (`NeverBlocked`) included, 26 s |
| `LinkProbeAccept.cfg`: honest; the responder accepts the stream up to 2 ticks after the prober opened it (AccDelay 2, DropMax 1); 4 PROBEs, 1 stream, no data, no stall (`Live` is checked by the honest configuration: here all 4 PROBEs may go to the delay) | **exhaustive, no error**: 1 530 states, 1 024 distinct, depth 24, `NeverBlocked` included, 1 s |

Mutants (`mutants/LinkProbeMutants.tla`, each config overrides one rule of the sound model with the constants of
the configuration named, anchor = the override line in the config):

| Mutant | Anchor (config line) | Broken rule | Configuration | Caught by |
|---|---|---|---|---|
| `LinkProbeAcceptLate` | `LateOK <- AcceptLate` | no late rule: the count of a held PROBE is taken | Any | `NoLateSample` |
| `LinkProbeZeroPTO` | `LateOK <- NeverOnTime` | a late bound too small for the path: every echo is late | Honest | `Live` |
| `LinkProbeNoSentBound` | `SentOK <- NoSentBound` | a forged count above what was sent is taken | Any | `SampleBounded` |
| `LinkProbeStrictSentBound` | `SentOK <- StrictSentBound` | `r < sent` instead of `r ≤ sent`: a peer that received everything is a violation | Honest | `HonestNoViolation` |
| `LinkProbeNoMonotone` | `MonoOK <- NoMonotone` | a forged decreasing count is taken | Any | `Monotone` |
| `LinkProbeNoClamp` | `Clamp <- NoClamp` | the loss without `min(ΔR, ΔS)`: negative when a data packet overtakes a PROBE | Honest | `FigureInRange` |
| `LinkProbeNoPendingBound` | `KeepPending <- NoPendingBound` | outstanding PROBEs never forgotten | Any | `Bounded` |
| `LinkProbeKeepAcrossRestart` | `RestartSamples <- KeepAcrossRestart` | samples survive a new connection (state keyed by peer, not by connection) | Any | `CurrentConnection` |
| `LinkProbeNoReopen` | `MayOpen <- OpenOnce` | a stream that ended never reopens | Honest | `Reopens` |
| `LinkProbeStopAndWait` | `MayProbe <- StopAndWait` | a PROBE waits for the ECHO of the previous one: a silent responder stops the prober | Any | `NeverBlocked` |
| `LinkProbeNoStreamCheck` | `SameStream <- AnyStream` | an ECHO of an ended stream is taken against the new stream's PROBE | Honest | `SampleMatches` |
| `LinkProbeFloodLimit` | `DropFault <- AnyDropFault` | a dropped PROBE is a fault (review 1, finding 4): a stall's burst resets the stream | Honest | `HonestNoViolation` |
| `LinkProbeNoCredit` | `CreditOK <- UnlimitedCredit` | no credit: every PROBE is echoed (replaces review 1's per-stream bucket, equivalent once the refusal holds) | Greedy | `EchoBound` |
| `LinkProbeNoRefusal` | `Accepts <- NoRefusal` | a new stream is accepted during the refusal (review 2) | Greedy | `BanHolds` |
| `LinkProbeAcceptSecond` | `Accepts <- AnyCount` | a second stream is accepted while one is open (review 2) | Greedy | `OneInbound` |
| `LinkProbeLongRefusal` | `EndRefusal <- LongRefusal` | the refusal after an ordinary end outlasts the prober's backoff: an honest prober is refused (review 2) | Honest | `HonestNoViolation` |
| `LinkProbeNoSeqBound` | `SeqOK <- NoSeqBound` | no bound on the PROBE rate: a flood is processed (review 2, finding 1) | Greedy | `RateBound` |
| `LinkProbeDataOnly` | `Counted <- DataOnly` | the responder counts data packets only, not the PROBE's own packet (review 2) | Honest | `Exact` |
| `LinkProbeNoDropBand` | `SeqOK <- NoDropBand` | every PROBE above the rate bound is a fault: an honest prober behind a slow accept is reset (review 3, F6) | Accept | `HonestNoViolation` |

```
java -cp tla2tools.jar tlc2.TLC -workers 2 -config LinkProbeHonest.cfg LinkProbe
java -cp tla2tools.jar tlc2.TLC -workers 2 -config mutants/LinkProbeFloodLimit.cfg mutants/LinkProbeMutants
```

## OISingleInstance (W41, block OI, ADR 0037: one Inkwell per profile and the hand-off)

`OISingleInstance.tla` models several launches of Inkwell on one profile folder (not a peer protocol: a local
interface, kept here because `scripts/tla-check.sh`, `mise run tla`, `formal` and `done` check this directory).
Each launch is a process: it tries the profile lock (`flock` or `LockFileEx`: released by the kernel when its holder
dies); the holder (primary) removes any leftover socket file, binds, then opens the identity, serves, and on closing
answers « closing » until it closes the identity and exits; a launch that does not get the lock dials the socket,
waits for the acknowledgement, and exits 0, or backs off and tries the lock again. A request is acknowledged once a
primary ready to show it (identity, project and network up) has received and queued it; from then on the primary owns
the outcome (contract simplified 2026-11-12 after three review rounds; a crash of the primary in between loses the
request: accepted residual). The open stream between Go and the window has one owner at a time, by generation
(rule D-OWNER, 2026-11-13): the window connects (`Connect`), may connect again (`Reconnect`, not fair: a new
generation supersedes the old one, whose undelivered work goes back to Go's queue, and the window starts afresh), and
the superseded stream's handler returns later (`EndStream`: it gives back only what it held). Go sends a queued
request to the current window (`Send`) and keeps it until the window reports it handled (`Apply`: shown, or its
toast up, reported with its generation; `Deliver`: Go accepts a report only from the generation holding the request).
Closing stops the acknowledgements, the window keeps handling during « closing », and the process closes once Go's
queue is empty, or once the bounded wait (2 s) gave up on a window that cannot answer (`Stuck`, a fault: the
residual). `MaxGen` bounds the connections of one primary: 1 in the configurations with a crash, 2 (one
reconnection) in `OISingleInstanceReconnect.cfg` and the stream mutants. A failed start is a `Crash` here: nothing was
queued. Faults: `Crash` (any process, any
time, bounded by `MaxCrashes`), `Hang` (a primary stops answering and keeps the lock). Time is abstract: a per-try
timeout is always allowed while no reply came; giving up (the 5 s deadline) is allowed only while the lock holder is
hung. The initial socket file is absent or stale (a crash of a previous run).

Fairness: three terms per launch, none on `CloseStart` (the person decides), `Hang` or `Crash` (faults). Each is an
assumption on the real system, and each strong term is shown necessary (weakened to `WF`, the sound model violates
`Settles`, measured 2026-11-12):

| Term | Assumes | Why this strength |
|---|---|---|
| A1 `WF_vars(Step(p))`, `Step` = the launch's own steps (`TryLock` … `Backoff`) | the OS keeps running every live process that is not hung | the steps are enabled in disjoint control states and stay enabled until the launch moves, so weak fairness on the disjunction is weak fairness on each step |
| A2 `SF_vars(Answered(p))`, `Answered(q)` = `\E p : Accept(p, q) \/ ReplyClosing(p, q)` | a primary that keeps answering answers a client that keeps reconnecting | the client's per-try `Timeout` disables the answer between tries; with `WF`, a launch times out forever against a serving primary |
| A3 `SF_vars(GiveUp(p))` | a client whose retries keep meeting a hung lock holder reaches its 5 s deadline | each retry (`Backoff`) disables it; with `WF`, a launch retries forever against a hung holder (`OISingleInstanceHang.cfg`) |

A2 is implied by strong fairness on every `Accept(p, q)` and `ReplyClosing(p, q)` (SF(A) /\ SF(B) implies SF(A \/ B)),
so the grouped form admits more behaviours and proves at least as much. Why grouped (measured): TLC puts
`Fairness /\ ~Property` in disjunctive normal form, and each SF term (`<>[]~ENABLED A \/ []<>A`) doubles it. The first
draft had one SF per pair and per `GiveUp`, 21 SF terms for 3 launches, i.e. 2^21 disjuncts per branch: TLC ran out
of heap (2–6 GB) in `LNConj.toDNF` (`Liveness.processLiveness`) before exploring a state; with 2 launches (10 SF
terms) it finished in 2 s. Six SF terms now (2^6). No `SYMMETRY` (unsound with liveness in TLC).

Not covered (named tests instead, plan section 9): the wire format and its decoder (`FuzzDecodeRequest`, vectors),
the socket path rule and its fallback (`TestSocketPathFallback`), peer credentials (`TestHandoffPeerCheck`), the
bounds (queue, connections, sizes), the 15 s closing budget as a duration, what the window does with a request
(`internal/launch`).

| Property | Rule | Meaning |
|---|---|---|
| `MutualExclusion` (S1) | D-LOCK, D-ORDER | at most one process has the identity open (the defect this block removes) |
| `IdentityNeedsLock` (S2) | D-ORDER | the identity is open only by the lock holder |
| `OnlyHolderListens` (S3) | D-UNLINK | a live socket belongs to the lock holder |
| `ExitOkImpliesQueued` (S4) | D-ACK | a launch that exits 0 was received and queued by a primary |
| `GaveUpJustified` (S5) | D-CLOSING | a launch gives up only on a hung holder, never on « closing » |
| `Settles` (L1) | D-KERNEL, D-RETRY | every launch eventually serves, hands off, gives up on a hung holder, or crashed |
| `AckedApplied` (L2) | D-ACK, D-DRAIN | a request a primary received is eventually handled by its window (shown, or said why not) unless that primary crashes, hangs, or its window stops answering (`Stuck`: the bounded wait at close gives up); no escape for a primary that closes (it drains first) |
| `SlotsAgree` (S6) | D-OWNER | whatever the current window holds, Go holds as delivered to that window's generation: Go's in-flight count is the window's, nothing is sent twice to one window |
| `RemovedWasShown` (S7) | D-OWNER | Go removes a request only once a window showed it (or said why not) |
| `NoStrandedSlot` (L3) | D-OWNER, D-DRAIN | every request a primary received leaves Go's queue, whatever the reconnections, unless that primary crashes, hangs, or its window stops answering |

| Configuration | Result |
|---|---|
| `OISingleInstance.cfg`: 3 launches, 1 crash, no hang, `MaxGen = 1` | no error, liveness included: 66,002 states generated, 23,418 distinct; 1 min 31 s (2 workers, 2 GB heap, 2026-11-13: one owner by generation, reports delivered as their own step) |
| `OISingleInstanceHang.cfg`: as above, a primary may hang | no error, liveness included: 87,977 states generated, 31,374 distinct; 2 min 9 s |
| `OISingleInstanceReconnect.cfg`: 3 launches, no crash, no hang, `MaxGen = 2` | no error, invariants (S1-S7) only: 214,727 states generated, 70,171 distinct; 2 s (with liveness: no error, 7 min 31 s, measured 2026-11-13, too long for every run) |
| `OISingleInstanceReconnectLive.cfg`: 2 launches, no crash, no hang, `MaxGen = 2` | no error, liveness included: 3,402 states generated, 1,484 distinct; 3 s |

Every mutant below is caught by its listed property and every witness is violated (the 23 OI runs of
`scripts/tla-check.sh` take about 5 min 20 s, 2026-11-13). A launch reads « closing » in the step that sends it
(`ReplyClosing`), and a reply is forgotten once read; the `AckedApplied` counterexample of NoDrain ends with a primary serving forever
with an acknowledged request queued and never applied; the three `Settles` counterexamples end in a fair cycle: launches retrying against a
lock held by a crashed process (CrashKeepsLock), a launch redialling a stale socket with the lock free (NoRetryLock),
a launch looping on an absent socket while the primary it unlinked serves (SecondUnlinks).

Mutants (`mutants/OISingleInstanceMutants.tla`, each config overrides one rule of the sound model with the constants of
`OISingleInstance.cfg`, anchor = the override line in the config) and witnesses (anti-vacuity: the sound model must
violate them):

| Mutant | Anchor (config line) | Broken rule | Caught by |
|---|---|---|---|
| `OISingleInstanceNoLock` | `MayLead <- NoLockLead` | primary = « no socket answers » (the socket-only design) | `MutualExclusion` |
| `OISingleInstanceEarlyIdentity` | `IdentityAtStart <- EarlyIdentity` | identity opened before the lock (today's order) | `MutualExclusion` |
| `OISingleInstanceAckNoQueue` | `Enqueue <- AckNoQueue` | acknowledged without being queued | `ExitOkImpliesQueued` |
| `OISingleInstanceFireAndForget` | `WaitsForReply <- FireAndForget` | exit 0 after sending, no acknowledgement (Wails macOS) | `ExitOkImpliesQueued` |
| `OISingleInstanceLockReleasedEarly` | `ReleaseOnClose <- ReleaseEarly` | lock released when closing starts | `MutualExclusion` |
| `OISingleInstanceCrashKeepsLock` | `ReleaseOnCrash <- KeepLockOnCrash` | pid file or `O_EXCL` file left by a crash | `Settles` |
| `OISingleInstanceGiveUpOnClosing` | `GiveUpOnClosing <- GiveUpClosing` | « closing » read as « already running » | `GaveUpJustified` |
| `OISingleInstanceSecondUnlinks` | `UnlinksStale <- SecondUnlinksStale` | a second launch removes a « stale » socket (it may be the new primary's) | `Settles` |
| `OISingleInstanceNoRetryLock` | `AfterBackoff <- DialAgain` | retries reconnect without retrying the lock | `Settles` |
| `OISingleInstanceNoDrain` | `ToApply <- NoDrain` | requests queued, never read by the window (D-DRAIN) | `AckedApplied` |
| `OISingleInstanceAckDropOnClose` | `DrainedBeforeClose <- CloseAnyTime`, `MaxCrashes = 0` | the window closes without applying what it acknowledged: a clean shutdown loses it; no crash, so only the shutdown can | `AckedApplied` |
| `OISingleInstanceEarlyDequeue` | `DrainedBeforeClose <- QueueEmpty`, `MaxCrashes = 0` | the process closes once every request was sent to the window instead of once the window reported them handled | `AckedApplied` |
| `OISingleInstanceStaleReportAccepted` | `AcceptsReport <- StaleReport`, `MaxGen = 2` | a report of a superseded stream frees a request the new stream holds (Go then counts one less in flight than the window holds) | `SlotsAgree` |
| `OISingleInstanceResetAllOnDisconnect` | `EndGiveBack <- ResetAll`, `MaxGen = 2` | the late end of a superseded stream gives back every request, the new stream's too (sent twice) | `SlotsAgree` |
| `OISingleInstanceWitnessHandoff` | invariant `NoHandoff` | witness: some launch exits 0 | (must violate) |
| `OISingleInstanceWitnessGiveUp` | invariant `NoGiveUp`, `Hangs = TRUE` | witness: some launch gives up on a hung holder | (must violate) |
| `OISingleInstanceWitnessTakeover` | invariant `NoTakeover` | witness: a launch serves after a primary that served crashed | (must violate) |
| `OISingleInstanceWitnessHandover` | invariant `NoHandover` | witness: a launch serves after a primary closed normally | (must violate) |
| `OISingleInstanceWitnessStaleReport` | invariant `NoStaleReport`, `MaxGen = 2` | witness: a report of a superseded stream is on its way while the new stream holds the same request | (must violate) |

```
java -cp tla2tools.jar tlc2.TLC -workers 2 -config OISingleInstance.cfg OISingleInstance
java -cp tla2tools.jar tlc2.TLC -workers 2 -config mutants/OISingleInstanceNoLock.cfg mutants/OISingleInstanceMutants
```

## SandboxScope (W49, block SB1b, ADR 0042 amendment A1-A4, A8 and A9: the sandbox's memory scope)

`SandboxScope.tla` models one app session running the sandboxed launches of `Runs` (compiles, tinymist starts, possibly
concurrent). Like OISingleInstance it is a local mechanism, not a peer protocol, kept here because `scripts/tla-check.sh`,
`mise run tla`, `formal` and `done` check this directory. The rows are those of
`docs/plans/2026-11-11-sandbox-crash-reports.md`, section "Gate SB1b" (S, R, M, F, H). The app sets up a delegated
session scope and its holder lazily, under a mutex (S1-S9, one atomic step whose outcomes are the fallback rows F1-F7,
F10, F11; at most `MaxSessions` setups); per run it checks the holder's pidfd (H1), then in one step makes `run-<n>`,
writes and reads back its limits and starts the outer launcher with `CLONE_INTO_CGROUP` (R1-R5: the race the design
must survive, a holder dying between its check and `clone3`, H2, stays in the model), whose first statement checks its
own cgroup (R6); right after `Wait` it reads the counters (R7), then `cgroup.kill` and `rmdir` (R8). Kernel facts are kept apart from what the app believes:
`sc` (the scope as it really is: slice, inherited bound, memory delegated and enabled), `rcg` (the run cgroup absent,
present without its limits, or with them in force), `loc` (where the workload really is), `truth` (what really ended
it). A placement error or a failed write is the fallback (`mode` = `rlimit`, the reported `Output.Containment`).

The memory cause (A4, A8) is computed at R7 from an abstract timeline: how the first local `oom_kill` rise was seen (in
the same read as an `oom` rise, within W = 1 s of a non-fatal `oom` event, later, or with no `oom` rise), whether a
non-fatal event came first, whether the `/proc/vmstat` delta exceeds the run's own (a kill elsewhere, another run's
included: concurrent runs make the attribution conservative, never wrong), whether an ancestor's local `oom` rose,
and whether the watch overflowed or a read failed. These flags only grow during the watch and are read once, so each
is chosen at the event that sets it (a kill) or at R7 (overflow, failed read, a kill elsewhere): the same outcomes as
separate events, with far fewer interleavings. Likewise a run that ended (`done`, or `lost` when the app died) keeps
only the fields later properties read (`Ended`): every invariant on its cause, counters and order was checked in the
state before, where those values are final. Measured: with separate events and full end records, `SandboxScopeFaults`
passed 2.3 million distinct states at depth 20 with 750,000 left on its queue; with both, it ends at 845,384 (before A9; 457,948 after).

`Faults` = TRUE adds every environment fault: any setup step fails (F1-F7, F11, including a job `done` with the holder
not moved, F4), a limit write refused or silently ignored (F8, F9), the app outside the user manager (F10), a launch
path that places the bootstrap outside its run cgroup (the code defect R6 exists for), the holder killed at any point
(H1-H3; systemd then collects the empty scope and its run cgroups), the app SIGKILLed (H4), global and ancestor OOMs
with or without an earlier non-fatal local `oom` (M3, M6, M8), OOM kills elsewhere (M7), watch overflows and unreadable
counters (M9), fallback runs without a PID namespace (every cgroup run has one, A9). The document's own behaviour (reaching the
resident limit, mapping past `RLIMIT_AS`, forking, exiting, running until the timeout) is never a fault.

Fairness: four weak terms, one per process, none on the target, the kernel's OOM decisions or faults. Every fair
action can occur only finitely often (each run passes once, setups are bounded, each holder reaps once, each scope is
collected once), so weak fairness on a group's disjunction forces each of its actions that stays enabled. Grouped WF
terms keep TLC's liveness problem small (the OISingleInstance section explains the blow-up with one term per action).

| Term | Assumes |
|---|---|
| F1 `WF_vars(Setup \/ \E r : AppStep(r))` | the app keeps running while alive: its steps for every run, the timeout included, and the session setup |
| F2 `WF_vars(\E r : BootStep(r))` | the trusted bootstrap (outer launcher, namespace init, second launcher) of a live run keeps running |
| F3 `WF_vars(\E v : HolderReap(v))` | a holder that read EOF and is not killed finishes its cleanup (bounded at 5 s in the design) |
| F4 `WF_vars(\E v : Collect(v))` | systemd collects a scope with no process left (`CollectMode` inactive-or-failed) |

| Property | Rule | Meaning |
|---|---|---|
| `ConfinedFromBirth` (S1) | A1, A3, R3, R6, H2 | every instruction after the membership check (bootstrap, untrusted target, descendants) runs in its run cgroup with its limits in force, or the run reports `rlimit` |
| `AddressBudget` (S2) | A2 | no process maps past `MemoryLimit`: `RLIMIT_AS` is never raised |
| `SessionBounded` (S3) | A3, A8 (aggregate bound) | a workload in a run cgroup sits in a scope inside the app's own slice with the app's leaf bound in force |
| `CountersBeforeCleanup` (S4) | A4, R7, R8 | the app never kills or removes a run cgroup before reading its counters |
| `UnreadNeverZero` (S5) | A4, M9 | a failed read or a watch overflow is `unknown`, never zero |
| `LimitIsLocal` (S6) | A4, A8, M1, M3, M6-M8 | `local-limit` only when the run's own limit killed it, up to residual RS4 (a global OOM that kills only this run within W of a non-fatal local `oom`, indistinguishable by design) |
| `FailureFallsBack` (S7) | A3, F1-F11, H2 | a setup or placement failure is the fallback, never an error |
| `NoOrphan` (L1) | A8, A9, H4-H7 | after the app dies, no process remains in a run cgroup, whatever happened to the holder (the init's Pdeathsig and the PID namespace of every cgroup run) |
| `RunsEnd` (L2) | A3 | every run ends (in its cgroup, in the fallback, or refused by R6), or the app died |
| `NoStaleScope` (L3) | A8, A9, H5, H8 | after the app dies, every session scope and every run cgroup is eventually gone (the holder's cleanup, then systemd's collection) |

| Configuration | Result |
|---|---|
| `SandboxScope.cfg`: 2 runs, at most 2 sessions, no fault | no error, liveness included: 1,323 states generated, 554 distinct, depth 14, 5 temporal branches over 2,770 behaviour-graph nodes; 1 s (2 workers, 2 GB heap, 2026-11-12, after A9) |
| `SandboxScopeFaults.cfg`: as above, every fault | no error, liveness included: 2,452,912 states generated, 457,948 distinct, depth 21, 5 temporal branches over 2,289,740 behaviour-graph nodes; 4 min 13 s (CPUs 12-19, nice 19, machine loaded) |

The 25 SandboxScope runs of `scripts/tla-check.sh` take about 5 min of TLC time on that machine, 253 s of it
`SandboxScopeFaults` (before A9, with a PID namespace chosen per cgroup run, 845,384 distinct states and 6 min 10 s);
every mutant is caught by its listed property (TLC's own message names it) and every witness is violated. The four
liveness mutants are found by TLC's periodic check in 3 s each: OrphanAfterAppKill ends with the app SIGKILLed and the
holder alive and idle, so its scope is never collected; NoPdeathsig and NoPidNamespace end with a holder killed, then the
app SIGKILLed, and the workload (or a descendant) stuttering in `run-<n>`; WaitForScope ends with both setups failed and
the runs stuttering in `need`. HolderDeathEscapes is the H2 race itself: the holder dies
after its pidfd check, systemd collects the empty scope, and the placement error's retry runs in the app's cgroup.

Found by the model and decided in ADR 0042 A9:
- Closed: a holder killed while one of its session's runs keeps the scope alive (H3), then the app SIGKILLed, left that
  run's descendant (no PID namespace) alive in the stale `run-<n>`, since only the holder reaped. A9 makes the kill the
  kernel's: the namespace init's `PR_SET_PDEATHSIG(SIGKILL)` and a PID namespace on every cgroup launch path (H6, H7);
  `NoOrphan` now holds with no exception, and the mutants `NoPdeathsig` and `NoPidNamespace` bring the double fault back.
  The sweep of stale `run-<n>` at the next app start (H9) is not modelled: the model has one app session.
- Residual RS6, shown reachable by `SandboxScopeResidualCollected` (it must violate, like `SP1TypingResidual`): the same
  holder death lets systemd collect the scope once its last process is gone, run cgroups included (A8's own H2
  assumption), so a run whose target already exited can lose its cgroup before R7; its read fails and its cause is
  `unknown` (never zero). `CountersBeforeCleanup` is about the app's own order, which holds.

Not covered (named tests instead, plan section "Gate SB1b"): the D-Bus calls and the job matching (`TestCgroupSessionScopeDelegated`),
the exact read-back values (`TestCgroupRunLimitsVerifiedBeforeStart`), the backoff durations, the descriptors (rows D),
the accounting of the bootstrap's own memory, the 5 s bounds as durations, the process-group kill of the fallback after
the app dies (the fallback makes no cleanup claim when the app is SIGKILLed), the journal evidence (rows J).

Mutants (`mutants/SandboxScopeMutants.tla`, each config overrides one rule of the sound model, anchor = the override
line in the config) and witnesses (anti-vacuity: the sound model must violate them). Each config uses the constants of
`SandboxScope.cfg` when no fault is needed to show it (NotBornInside, CleanupBeforeCounters, SessionUnbounded,
RaiseAddressLimit, WitnessLocalLimit, WitnessAddressLimit), else those of `SandboxScopeFaults.cfg`; its first comment
line names which.

| Mutant | Anchor (config line) | Broken rule | Caught by |
|---|---|---|---|
| `SandboxScopeNotBornInside` | `BornInside <- NotBorn` | PIDs of a running launcher handed to systemd: its bootstrap works in the app's cgroup before the move (ADR point 1; SB1b-10) | `ConfinedFromBirth` |
| `SandboxScopeExecBeforeCheck` | `CheckFirst <- NoFirstCheck` | the bootstrap works before checking its own cgroup: a misplaced launch runs outside (R6; SB1b-11, SB1b-12) | `ConfinedFromBirth` |
| `SandboxScopeCleanupBeforeCounters` | `CleanFirst <- EarlyCleanup` | `cgroup.kill` and `rmdir` before the counters are read (R8 before R7; SB1b-17) | `CountersBeforeCleanup` |
| `SandboxScopeUnreadAsZero` | `CauseOf <- UnreadZero` | an unreadable counter or a watch overflow taken as zero (M9; SB1b-18) | `UnreadNeverZero` |
| `SandboxScopeVictimAsLimit` | `CauseOf <- KillIsLimit` | any local `oom_kill` is the limit, local `oom` not checked (M3; SB1b-19) | `LimitIsLocal` |
| `SandboxScopeMixedHistoryAsLimit` | `CauseOf <- CountersOnly` | the cause from counters alone (`oom >= 1`, `oom_kill >= 1`), the window W ignored (M6, A8; SB1b-25) | `LimitIsLocal` |
| `SandboxScopeContinueAfterPartialSetup` | `RunOnFail <- ContinueOnFail` | a refused or silently ignored limit write (F8, F9) not acted on: the run starts in a cgroup without its limits (SB1b-13 to SB1b-16) | `ConfinedFromBirth` |
| `SandboxScopeSessionUnbounded` | `ScopeSlice <- OtherSlice` | the session scope created outside the app's slice: S5 compares with the requested slice and passes, the slice's limit no longer bounds app plus sandbox (A8; SB1b-28) | `SessionBounded` |
| `SandboxScopeJobDoneIsConfined` | `Verified <- JobDone` | the job result `done` taken as confinement, S5-S9 not read back: a scope without its inherited bound (F7) is used (A3; SB1b-22, SB1b-23) | `SessionBounded` |
| `SandboxScopeRaiseAddressLimit` | `AddressLimit <- Raised` | `RLIMIT_AS` raised above `MemoryLimit` when a cgroup is active (ADR point 2, A2; SB1b-20) | `AddressBudget` |
| `SandboxScopeHolderDeathEscapes` | `PlacementRetry <- KeepContainment` | after the holder dies between its pidfd check and `clone3` and the scope is collected (ENOENT, ENODEV), the retry runs in the app's cgroup but keeps Containment `cgroup` (H2) | `ConfinedFromBirth` |
| `SandboxScopeOrphanAfterAppKill` | `ReapOnEOF <- NoReap` | the holder ignores EOF: after the app is SIGKILLed its scope and run cgroups stay (H5, H8; SB1b-29); the processes themselves die by A9 | `NoStaleScope` |
| `SandboxScopeNoPdeathsig` | `InitPdeathsig <- NoPdeathsig` | the namespace init does not die with the app: with its holder killed, the workload lives on in `run-<n>` (A9, H6) | `NoOrphan` |
| `SandboxScopeNoPidNamespace` | `CgroupPidNs <- NoCgroupPidNs` | a cgroup launch path without PID namespace: with its holder killed, a descendant outlives the app in `run-<n>` (A9, H7) | `NoOrphan` |
| `SandboxScopeErrorOnFallback` | `PlacementRetry <- ErrorRetry` | a placement error returns an error instead of the fallback (F10, H2; SB1b-21, SB1b-30) | `FailureFallsBack` |
| `SandboxScopeWaitForScope` | `OnSetupFailed <- WaitScope` | after a failed setup, runs wait for a session instead of using the fallback (A3) | `RunsEnd` |
| `SandboxScopeWitnessLocalLimit` | invariant `NoLocalLimit` | witness: a run ends attributed `local-limit` (M1), with no fault | (must violate) |
| `SandboxScopeWitnessAddressLimit` | invariant `NoAddressDeath` | witness: a run dies at the address budget (M2), with no fault | (must violate) |
| `SandboxScopeWitnessFallback` | invariant `NoFallback` | witness: a run ends in the fallback, Containment `rlimit` (F rows) | (must violate) |
| `SandboxScopeWitnessVictim` | invariant `NoVictim` | witness: a run ends attributed `victim` (M3, M7, M8) | (must violate) |
| `SandboxScopeWitnessMixedHistory` | invariant `NoMixedHistory` | witness: a non-fatal local `oom`, then a kill by someone else, read as `victim` (M6) | (must violate) |
| `SandboxScopeWitnessHolderDeath` | invariant `NoHolderDeath` | witness: a run ends confined in its cgroup although its holder was killed meanwhile (H3) | (must violate) |
| `SandboxScopeResidualCollected` | invariant `NoCollectedBeforeRead` | residual: a run waits for R7 while its cgroup is gone with its collected scope (its cause is `unknown`) | (must violate) |

```
java -cp tla2tools.jar tlc2.TLC -workers 2 -config SandboxScopeFaults.cfg SandboxScope
java -cp tla2tools.jar tlc2.TLC -workers 2 -config mutants/SandboxScopeNotBornInside.cfg mutants/SandboxScopeMutants
```

## ProjectChange (block PC1, ADR 0043 part 2: the project changes by a restart, never live)

Rule: `docs/plans/2026-11-14-pc1-project-change-by-restart.md`, rules N-5..N-14 (the take-over and the restart) and
J-1..J-5 (the join). Like OISingleInstance it is a local mechanism, kept here because `scripts/tla-check.sh`,
`mise run tla`, `formal` and `done` check this directory. `ProjectChange.tla` models the process images of one
profile on one folder:

- **The Go runtime of each image**: the wiring with its event buffer, the trust store, the invitation host. A
  request (take-over or join) is held in memory; the shutdown closes the wiring, writes (a join: the pending-join
  record in `project.json`, then `opStore.replace`: stage, set aside, install, clean up), returns from `stopAll`,
  passes the termination barrier (no child alive), then restarts. The next image recovers the list (`recoverSwap`),
  loads it, drops the record of a join that did not install, chooses its notice from what loaded and reads
  `INKWELL_AFTER_TAKEOVER` once; the record of a join that installed is consumed once the joined root document is
  held (one atomic rewrite of `project.json`: `rootUrl` set, record removed), never before, so no start can replace
  that root by a fresh document.
- **The page**: coverage, automerge-repo's pending continuations, the root it opened, the startup id it loaded
  with. It is the server build's page, a browser tab that outlives the process; the desktop webview, which ends
  with the process, is the case where the reload is immediate.
- **The restart**, by `Platform`: `exec` (Linux: the same process becomes the next image; every thread and its memory
  end; the profile lock goes with close-on-exec) or `spawn` (macOS and Windows, N35: a new process that claims the
  profile lock like any launch, ADR 0037, while the old one exits holding it to the end). One module, so a port is
  a new implementation of the same rules, not a new design.
- **Durable versus memory**: `trust`, `prev`, `next` (each rename is followed by a directory sync, so each step is
  one durable step), `pj` (the record), `root` (`rootUrl`) survive a crash and a restart; everything else is lost
  (Raft's `Restart`: "it loses everything but" stable storage). A crash may hit any process at any step; a write step
  or the execution may fail (a failed rollback included). Projects are `old` and `new`; roots `R0` (the folder's
  document) and `R1` (the inviter's).
- **The bridge** (N-16): the page's `store` and `net` streams to Go. One storage write of the page per behaviour;
  on a request (or a quit) Go closes both streams for good, refuses a write not yet taken (the page says so) and
  waits for the handler in flight; the member-list write and `stopAll` start only once drained.
- **Environment**: one peer that attests under whatever project the wiring runs, the person (request, quit,
  relaunch), a member of the new project that gives the root document after a join (and announces its URL when the
  genesis carries none), children, faults.

Not covered (named tests instead, plan rows): the archive copy (N-5, N-7: `TestTakeOverArchivesOldList`, MW3, MW6), the
genesis contents and the member's no-op (N-8), the tree hash of the folder (N-6), argv and environment rebuilt
(`TestRestartArgvAndEnvRebuilt`), the descriptors (N-14, `TestRestartBarrier`), another launch taking the lock between
the release and the re-acquisition (R-7: OISingleInstance proves the hand-off), several requests in one behaviour (one
per behaviour; a second request is a new behaviour from the state the first left), the network handshake of the join
(an invitation that fails before the Welcome changes nothing), a Byzantine member announcing another root.

Fairness: three weak terms, grouped as in SandboxScope. F1 `WF_vars(GoStep)`: every live process keeps running its
own steps (the steps of one image are sequential and finite, so weak fairness on the group forces each). F2
`WF_vars(PageStep)`: a waiting page keeps polling the startup id and reloads. F3 `WF_vars(RootStep)`: a member of the
new project is eventually online (an assumption; with every member gone for good the record waits, J-2). None on the
person, the peer, children or faults.

| Property | Rule | Meaning |
|---|---|---|
| `NoOldStateAfterChange` | N-11, N-13, N-14, J-1 | a page bound to an image holds coverage and continuations of that image's project only and opens that project's root; no change authorised under one project reaches an image running another; no op of the old project lands in the installed new list; no child of an older image runs beside a newer one |
| `NewStateSurvives` | N-7, J-4 | once installed, the new list stays the list (crash, `errCommitted`, recovery); a joined root, once recorded, stays |
| `RestartOnce` | N-12 | at most one restart per request: no restart loop |
| `OpensAfterCrash` | N-7, J-1, J-4 | in every state a complete list is recoverable, and with no record left the recorded root is the loaded project's root (never the old text under the new list) |
| `WriteBeforeRestart` | N-12, N-13 | history: no restart ever cut a write short (the restart follows `stopAll`, which follows the write) |
| `JoinOnce` | J-1, J-2 | the pending-join record is consumed at most once and « joined » shows at most once |
| `OneImage` | N-12, N35, ADR 0037 | one process works on the profile at a time: a restarted image starts its work only when the previous one has ended |
| `NoticeMatchesStanding` | N-12, J-2 | the notice tells what loaded: the three outcomes of the write, `errCommitted` included |
| `NoLostWrite` | N-16 | a storage write of the page is never lost silently (while pending, its image still runs, shuts down or crashed) and never lands once the member-list write began |
| `ChangeCompletes` (F1-F3) | N-9, N-12, J-2 | a request ends in a running image of the new project, the page reloaded on it with the project's root and the notice, unless a crash, a failed step or a quit interrupted it |

| Configuration | Result (TLC 1.8.0, 2 workers, 2026-11-15, with the bridge drain N-16) |
|---|---|
| `ProjectChange.cfg`: exec; take-over or join (root in the genesis or announced); 3 images, 1 crash, 1 failed step | **exhaustive, no error**: 174,908 states generated, 81,790 distinct, depth 36, liveness included, 4 s |
| `ProjectChangeSpawn.cfg`: spawn, as above | **exhaustive, no error**: 198,115 states, 93,657 distinct, depth 36, liveness included, 4 s |
| `ProjectChangeFaults.cfg`: exec; 4 images, 2 crashes, 2 failed steps | **exhaustive, no error**: 2,238,681 states, 998,929 distinct, depth 46, liveness included, 51 s |
| `ProjectChangeSpawnFaults.cfg`: spawn, as above | **exhaustive, no error**: 2,567,171 states, 1,155,209 distinct, depth 45, liveness included, 59 s |

Mutants (`mutants/ProjectChangeMutants.tla`, each config overrides one rule of the sound model with the constants of
`ProjectChange.cfg`, `SpawnNoWait` and `WitnessJoinAnnounced` those of `ProjectChangeSpawn.cfg`; anchor = the override
line in the config). `scripts/tla-check.sh` checks that TLC's message names the property of the row, not only that
something is violated.

| Mutant | Anchor (config line) | Broken rule | Caught by |
|---|---|---|---|
| `ProjectChangeLiveAdopt` | `LiveChange <- Yes` | the rejected design: the project adopted in the running session, the adapter reset at the reply; a buffered `Attested` of the old project reaches the new coverage (4 states) | `NoOldStateAfterChange` |
| `ProjectChangeRestartBeforeDurable` | `StoppedOK <- AfterWiring` | the restart before `stopAll` returned (MW8): the write is cut short | `WriteBeforeRestart` |
| `ProjectChangeRestartTwice` | `RestartWanted <- AfterChangeToo` | the restarted image restarts again when the person quits (`INKWELL_AFTER_TAKEOVER` taken as a request) | `RestartOnce` |
| `ProjectChangeRequestBeforeNavigation` | `DiscardContext <- No` | N-15: the request is sent while the page's JavaScript context lives (no navigation to the restart page first); a continuation authorised under the old project persists through the new image | `NoOldStateAfterChange` |
| `ProjectChangeJoinNoRestart` | `RestartWanted <- TakeOverOnly` | N-12: a join is written but only a take-over restarts (constants of `ProjectChange.cfg`, `Kinds = {"join"}`); the image exits and the change never completes | `ChangeCompletes` |
| `ProjectChangeJoinTwice` | `ClearRecord <- KeepRecord` | consuming the pending-join record leaves it in `project.json`; the next start consumes it again | `JoinOnce` |
| `ProjectChangeWriteBeforeWiringStopped` | `WriteOK <- Anytime` | the write starts while the wiring runs (MW10): an op of the old project lands in the new list | `NoOldStateAfterChange` |
| `ProjectChangeWriteBeforeDrain` | `WriteOK <- WriteBeforeDrain` | N-16: the member-list write starts once the wiring stopped but before Go drained the store and net streams: a storage write of the page still in its handler lands after the write began | `NoLostWrite` |
| `ProjectChangeNoBarrier` | `BarrierOK <- NoBarrier` | no termination barrier (MW11): a child of the old image runs beside the new one | `NoOldStateAfterChange` |
| `ProjectChangeSpawnNoWait` | `MayStart <- NoWait` | N35: the spawned image starts its work without claiming the profile lock, while the old one is still exiting | `OneImage` |
| `ProjectChangeJoinRecordAfterInstall` | `StepsOf <- RecordLast` | the new list installed before the pending-join record: a crash between them leaves the new list with the old root | `OpensAfterCrash` |
| `ProjectChangeRecoverPrefersAside` | `RecoveredTrust <- PreferAside` | recovery at open prefers the set-aside list: after the install rename the old list comes back | `NewStateSurvives` |
| `ProjectChangeCarriedOutcome` | `NoticeOf <- AlwaysDone` | the notice follows the request, not what loaded: a write that failed before the install says « maintenant le vôtre » | `NoticeMatchesStanding` |
| `ProjectChangePageNeverReloads` | `ReloadOn <- SameId` | the page reloads only on the startup id it knows: it waits forever (N-9's in-test mutant) | `ChangeCompletes` |
| `ProjectChangeWitnessTakeOver` | invariant `NoTakeOverDone` | witness: a take-over ends with « Ce document est maintenant le vôtre » | (must violate) |
| `ProjectChangeWitnessJoinAnnounced` | invariant `NoJoinAnnounced` | witness (spawn): a join whose genesis has no root ends with the root announced and held after the restart | (must violate) |
| `ProjectChangeWitnessCrashAfterInstall` | invariant `NoCrashAfterInstall` | witness: a crash after the install, then a manual launch loads the new list | (must violate) |
| `ProjectChangeWitnessFailedWrite` | invariant `NoFailedNotice` | witness: a write that fails before the install restarts on the old list and says so | (must violate) |
| `ProjectChangeWitnessWriteRefused` | invariant `NoRefusedWrite` | witness: a storage write the page sent just before the request is refused by the drain (N-16) | (must violate) |

```
java -cp tla2tools.jar tlc2.TLC -workers 2 -config ProjectChange.cfg ProjectChange
java -cp tla2tools.jar tlc2.TLC -workers 2 -config mutants/ProjectChangeLiveAdopt.cfg mutants/ProjectChangeMutants
INKWELL_TLA_ONLY='^ProjectChange' ./scripts/tla-check.sh    # the 23 ProjectChange runs only, about 130 s (measured 132 s)
```

## DirectUpgrade (block HP1: a relayed link to a wanted peer keeps trying to become direct)

Rule: `docs/plans/2026-11-16-hp1-direct-upgrade.md`, rules H-1..H-17 and H-19, section 6, revised after the Codex debate
(D1-D6) and the freeze review (B1-B6). `DirectUpgrade.tla` models two nodes. L is modelled in full: its upgrader (the policy of
`protocol/directup`: Off, NotReady = `idle`, Scheduled, InFlight, Direct; ladders; epochs; the attempt bucket; the
app's activity), its calls (Punch = the fork's cancellable `DirectConnectContext`, with the direct dial libp2p makes
first to every peerstore address once one is public; Dial = a forced direct dial), libp2p's one-shot on a new inbound
circuit (`Auto`, which holds libp2p's per-peer lock: our call is then Busy), and the answerer side of R's exchanges.
Every round, whatever its origin, passes L's two choke points: the address filter (the gate: wanted, round bucket,
FIFO admission to a node-wide slot with a lease, one ticket per peer, none for a peer not wanted; a round that gives
up waiting keeps its ticket's place and a grant to it is held for its peer) and the connection gater (wanted, a bucket
of non-relay destinations, and only under a held grant, within its allowance: for libp2p's first direct dial of its
one-shot, R holding no grant, the gater asks one once through the FIFO, `AutoPre`'s `AskGranted` branch, and
otherwise refuses the dial and keeps the ticket). R is honest (its upgrader under the same role rule, paced by time, and its one-shot; its
exchanges run concurrently with L's) or Byzantine (starts exchanges at will, reconnects, toggles `/libp2p/dcutr`,
refuses or stalls as answerer). Other peers ask for slots and may keep them until their lease ends.

- **Circuits and picks**: circuits are named by their dialler (`LR`: L dialled). A DCUtR stream rides the circuit its
  sender's `NewStream` picks (`chL`, `chR`); the answerer resets a stream that arrives on its inbound circuit. Any pair
  of picks may last for ever (Alloy `BothAccepted`: both ends on their own inbound circuit, two exchanges at once);
  only « both outbound » is left by a fair step (`Settle`), because it needs unequal stream counts (Alloy
  `SomeEligibleAccepted`), which last only while an opening is in flight.
- **Overlap**: `crossed` records that the pair's two punch phases overlapped; with `CrossCancel`, such punches may
  both fail. Whether they do on libp2p is unknown; `TwoCircuits` assumes they may and checks the adopted rule H-15
  (with two circuits nobody initiates, the circuit the higher PeerID dialled is closed: `Resolve`).
- **Epochs**: a new circuit (E7) marks the call in flight `stale` and cancels it (D1) unless it is already punching.
- **Time**: `Tick` is one unit; due times and leases count down, `since` is the time since the last call started
  (capped), buckets refill on one free-running clock. `Tick` waits while R's slot is at its last unit and the pair has
  work at L that libp2p's own deadlines end within the lease (an upper-bound timer); a lease that ends cancels what is
  left. Ladders and caps are scaled (fast 1, slow 1 then 2, `Off` 1, leases 2).
- **Budgets** are checked against **reference buckets** driven only by the clock and what really happens: rounds
  (S5), non-Busy calls (S10), non-relay destinations (S12), node-wide admissions (S15). A run stays within a (σ, ρ)
  bound in every window iff its reference never goes negative; a Busy charged shows as a real bucket below its
  reference (S11).
- **Liveness** assumptions (weak fairness): `Tick`, every step of a running call, one-shot or exchange, L's actor,
  identify (E2, E3), both handlers registering, an honest R starting exchanges, `Settle`, `Resolve`, the app waking
  (`<>[]active`, idle periods bounded), the queue (joining, leaving, the semaphore handing a freed slot to the head),
  and `Open` (`<>[]punchable`, closes bounded). No fairness on dials, restarts, losses, wanted flips, closes, pick
  changes, idling, other peers asking for, using or giving back a slot, a round giving up its wait in the
  filter (it keeps its ticket), or a Byzantine R. An honest R that gave up comes back within the hold of its grant
  (`Tick` waits for it at the lease's last unit: its fast ladder is shorter than the 75 s lease).

Not covered (named tests or vectors instead): Settling and the nudge of `maybeUpgrade` (H-13, Go sim); E8 (H-9, pure);
jitter and the real ladder values (H-8, pure); the three address kinds and the ≤ 3 per round (H-12, vectors: one
destination unit per punch here); classification from libp2p errors (H-7, vectors); the filter's 20 s wait bound
(Go sim); whether overlapping punches cancel (Go measurement); more than one other peer.

| Property | Rule | Meaning |
|---|---|---|
| `OneCall` (S1) | H-4 | at most one of L's calls for R is in flight, a cancelled one included |
| `NoLaunchUnwanted` (S2) | H-1, H-14 | no live call for a peer that is not wanted |
| `NoLaunchDirect` (S3) | H-14 | no live call while the session is direct |
| `RoleOK` (S4) | H-3 | a live Punch holds an inbound circuit; a live Dial holds an outbound circuit only, to a public peer |
| `RoundBudget` (S5) | H-12 | rounds through the gate, every origin, stay within (RCap, RPeriod) |
| `NoRoundUnwanted` (S6) | H-12 | zero rounds with a peer that is not wanted |
| `NoLaunchUnready` (S7) | H-2 | no live call before our handler is registered |
| `StaleIgnored` (S8) | H-6 | a result of an older epoch changes neither the ladders, the due time nor the state |
| `GlobalCap` (S9) | H-5 | at most K slots held on the node, every origin |
| `AttemptBudget` (S10) | H-11 | non-Busy calls stay within (ACap, APeriod), across epochs, reconnections and un-want |
| `BusyFree` (S11) | H-7 | a Busy call is never charged |
| `DestBudget` (S12) | H-12 | non-relay destinations, every origin (DirectConnect's first direct dial included), stay within (DCap, RPeriod) |
| `NoDialUnwanted` (S13) | H-12 | no non-relay dial to a peer that is not wanted: a stranger has no direct path |
| `NoLadderCallIdle` (S14) | H-17 | no ladder-driven call while the app is idle |
| `AdmissionBudget` (S15) | H-16 | node-wide slot grants stay within (NCap, APeriod) |
| `NoUnallowedDial` (S16) | H-16 | every non-relay destination, every origin (other peers' rounds sharing a grant, libp2p's first direct dial), is drawn from a held grant's allowance: with S15, node-wide destinations ≤ allowance × admissions |
| `NoTicketUnwanted` (S17) | H-1, H-5 | a peer that is not wanted never takes a ticket nor a grant |
| `LinkBound` (S18) | H-19 | no direct connection is kept that landed after the last circuit was gone (ghost `lateLand`, set by every landing: L's call, its first direct dial, the one-shot, the answerer); `LandOK` (a circuit held) guards every landing branch, a landing without it is the attempt's failure (the late connection closed). Want and Connect, the rule's other reasons, are outside the model: the conservative case |
| `Upgrades` (L1) | H-2, H-3, H-6, H-8, H-10, H-17 | `wanted ∧ relayed ~> direct ∨ ¬wanted ∨ no circuit` |
| `BusyEnds` (L2) | H-4, H-5, H-7 | waiting for a slot or Busy does not repeat forever, even with another peer asking without end and never giving its slot back |
| `DupResolves` (L3) | H-15 | two circuits do not last: the one the higher PeerID dialled is closed |

| Configuration | Result (TLC 1.8.0, 2 workers, 2026-11-16, `heavy.sh --exclusive`, S1-S17 in every one) |
|---|---|
| `DirectUpgradeHonest.cfg`: one circuit at a time in either direction, R public or not (DirectConnect's first direct dial); R restarts once, 2 new circuits, the direct connection lost once; K = 2 | **exhaustive, no error**: 692,918 states, 170,697 distinct, depth 32, liveness included, 44s |
| `DirectUpgradeSilent.cfg`: one circuit R dialled (L is the only initiator); the direct path closes and opens with no event; the app idles once | **exhaustive, no error**: 38,300 states, 10,324 distinct, depth 25, liveness included, 04s |
| `DirectUpgradeTwoCircuits.cfg`: circuits both ways, any durable picks, both PeerID orders, rounds and destinations buckets of 2, overlaps may cancel, H-15 | **exhaustive, no error**: 629,210 states, 152,846 distinct, depth 40, liveness included, 52s |
| `DirectUpgradeTwoPeers.cfg`: one circuit R dialled, redialled once; one slot (K = 1), granted FIFO, another peer asking for ever, dialling within its grants and never giving them back | **exhaustive, no error**: 328,870 states, 69,688 distinct, depth 31, liveness included, 23s |
| `DirectUpgradeAnswerer.cfg`: one circuit L dialled, R not public: R is the only initiator; its rounds wait in L's filter, give up and come back; one slot shared with a peer asking for ever | **exhaustive, no error**: 23,244 states, 5,400 distinct, depth 23, liveness included, 02s |
| `DirectUpgradeLostPush.cfg`: one circuit R dialled (L is the only initiator); R's push after its handler registers may be lost; the poll calls (`remoteReady` a trigger) | **exhaustive, no error**: 20,788 states, 6,914 distinct, depth 24, liveness included, 02s |
| `DirectUpgradeByzantine.cfg`: Byzantine R, one circuit at a time, 2 new circuits, wanted flips once, R public or not, leases and node bucket of 2 (liveness: the honest configurations) | **exhaustive, no error**: 6,854,792 states, 994,752 distinct, depth 29, invariants, 18s |
| `DirectUpgradeLinkLost.cfg` (run `HP1rLinkLost`, block HP1r): Honest's constants and the relay drops every circuit once (a Drop seen from the dropped side: R still reachable, the path open), so the one-shot, a punch phase or the answerer's dial outlives the circuit it started on | **exhaustive, no error**: 1,200,294 states, 263,386 distinct, depth 34, liveness included, 1 min 17 s |

Scope of H-19 here (block HP1r): S18 `LinkBound` covers a landing without a circuit. That an upgraded session survives
its circuit's closure is checked by no property: no action closes a direct connection on a circuit's loss (`RelayLost`
and `Resolve` leave `direct` unchanged; only `DirectLost` and `RRestart` set it FALSE), so it holds by construction; an
invariant would be vacuous, so the witness `HP1rWitnessSurvives` only shows the state is reached, and the Go arm
`kept_upgrade_outbound_circuit_closed` of `TestUpgradeLateLinkClosed` checks the product.

Block HP1c (rules H-20 and P-15, plan `docs/plans/2026-11-23-hp1-reformalize.md` §2): R may crash (`RCrash`). Its
process dies without closing anything, so every circuit L holds stays open at L and is dead (a **ghost**, `cr.ghost`):
L sees it (`Sees("L")`) and nothing it carries arrives. R comes back on a new circuit in the same direction (R dials
again) or the other (L does), a new epoch (E7) that starts libp2p's one-shot at L as `Dial` does. H-20 is the rule
operator `RoundGhost` (FALSE: L's rounds open on their cause circuit, which is live); P-15 proves every older circuit
when a new one registers (`cr.pl` for a live one, `cr.pg` for a ghost): a live one answers and stays
(`ProveAnswered`, rule operator `KeepAnswered`), a ghost is closed (`ProveClose`; the newer circuit's sync ACK, outside
this model, comes since R is honest). H-15's `Resolve` waits for the proofs, so a ghost is never taken for a duplicate.
Modelling bounds: P-15 is modelled only when `ProveOlder` (required by a crash; with no ghost every proof is answered
and changes nothing but H-15's wait, a stutter, so the 47 HP1 and HP1r runs keep their state spaces); a crash happens only while the pair
has no exchange in progress (a crash during one ends it as `CanFail` does) and with the session relayed (a dead
direct connection is `Supersede`'s case); a crash run has no honest restart. The connection-level rule (T_vie, the
ACK wait, the sole connection) is checked by `Supersede` below.

| Property | Rule | Meaning |
|---|---|---|
| `RoundOnLive` (S19) | H-20 | no round of L (a call's or the one-shot's) starts on a ghost |
| `ProofKeepsLive` (S20) | P-15 | an older live circuit that answers its proof is never closed; crossed live dials still settle by H-15 (`DupResolves`) |
| `ResolveKeepsLive` (S21) | H-15, P-15 | H-15 never closes L's live circuit in favour of a ghost: L settles a duplicate only once the P-15 proofs are done (`ResolveWaits`), so a crossed crash is settled by P-15 closing the ghost |

| Configuration | Result (TLC 1.8.0, 2 workers, 2026-11-23, `heavy.sh`, S1-S21) |
|---|---|
| `DirectUpgradeCrash.cfg` (run `HP1cCrash`): Honest's constants with one dial, no honest restart nor direct loss, one crash with a new circuit in either direction (the same: H-20; the other: H-15 waits for P-15) | **exhaustive, no error**: 317,878 states, 80,974 distinct, depth 30, liveness included, 26 s |
| `DirectUpgradeProofTwoCircuits.cfg` (run `HP1cProofTwoCircuits`): TwoCircuits' constants with aligned picks, an always open path, no overlap cancel and buckets of 1; P-15 modelled, no crash (crossed live dials: the older answers, H-15 settles after the proofs) | **exhaustive, no error**: 155,160 states, 42,140 distinct, depth 26, liveness included, 14 s |

Mutants (`mutants/DirectUpgradeMutants.tla`, each config overrides one rule of the sound model with the constants of
the configuration named; anchor = the override line in the config). `scripts/tla-check.sh` checks that TLC's message
names the property of the row.

| Mutant | Anchor (config line) | Broken rule | Configuration | Caught by |
|---|---|---|---|---|
| `DirectUpgradeNoRetry` (M1) | `Retry <- NoRetry` | no retry, libp2p's one-shot only (H-8) | Silent | `Upgrades` |
| `DirectUpgradeStaleApplied` (M2) | `ApplyStale <- StaleApplied` | a result of an older epoch is applied (H-6) | Byzantine | `StaleIgnored` |
| `DirectUpgradeStaleAppliedLive` (M2) | `ApplyStale <- StaleApplied` | the same: a stale Success taken after a fallback stops the upgrader | Honest | `Upgrades` |
| `DirectUpgradeBusyTakesToken` (M3) | `BusyCharge <- BusyTakesToken` | Busy takes an attempt token (H-7) | Honest | `BusyFree` |
| `DirectUpgradeAnyPeer` (M4) | `WantedOK <- AnyPeer` | no wanted check (H-1) | Byzantine | `NoLaunchUnwanted` |
| `DirectUpgradeOutboundPunch` (M5) | `HasRole <- AnyCircuit` | the side that only dialled punches (H-3) | Honest | `RoleOK` |
| `DirectUpgradeLowerOnly` (M6) | `TieOK <- LowerOnly` | « lower PeerID only » (§3.4): both ends pick the lower side's outbound circuit, the higher side, whose stream would be accepted, never initiates | TwoCircuits | `Upgrades` |
| `DirectUpgradeEpochRefills` (M7) | `EpochRounds <- RefillRounds` (and `EpochAtt <- RefillAttempts`) | a new circuit refills the buckets (H-9) | Byzantine | `RoundBudget` |
| `DirectUpgradeSchedulerOnly` (M8) | `GateBudget <- SchedulerOnly` | the round budget in the scheduler only (H-12) | Byzantine | `RoundBudget` |
| `DirectUpgradeNoLocalReady` (M9) | `LReadyOK <- NoLocalReady` | a call before our handler is registered (H-2) | Honest | `NoLaunchUnready` |
| `DirectUpgradeStopAtCap` (M10) | `StopAfter <- StopAtCap` | a terminal hopeless state (H-10) | Silent | `Upgrades` |
| `DirectUpgradeNoCap` (M11) | `SlotFree <- NoCap` | no node-wide cap (H-5) | TwoPeers | `GlobalCap` |
| `DirectUpgradeWhileDirect` (M12) | `NotDirect <- IgnoreDirect` | a call while the session is direct (H-14) | Honest | `NoLaunchDirect` |
| `DirectUpgradeWhileInFlight` (M13) | `OneCallOK <- AnyTime` | a new call after E7 before the cancelled call returned (H-4) | Honest | `OneCall` |
| `DirectUpgradeGateAnyPeer` (M14) | `GateWanted <- GateAnyPeer` | the gate gives addresses to a peer not wanted (H-12) | Byzantine | `NoRoundUnwanted` |
| `DirectUpgradeNoDeadline` (M15) | `Expire <- Never` | no lease deadline: a holder that never gives its slot back keeps it (H-5, D3) | TwoPeers | `BusyEnds` |
| `DirectUpgradeEpochRefillsAttempts` (M16) | `EpochAtt <- RefillAttempts` | a new circuit refills the attempt bucket (H-11) | Byzantine | `AttemptBudget` |
| `DirectUpgradeRemoteGuard` (M17) | `RemoteGuard <- GuardOn` | the old guard: Punch waits for `remoteReady`; a lost push leaves the only initiator NotReady (scenario 8) | LostPush | `Upgrades` |
| `DirectUpgradeAnyOrder` (M18) | `GrantOrder <- AnyOrder` | slots granted in any order: the other peer retakes every freed slot | TwoPeers | `BusyEnds` |
| `DirectUpgradePreDialFree` (M19) | `GaterBudget <- PreDialFree` | DirectConnect's first direct dial passes the gater without spending (D2) | Byzantine | `DestBudget` |
| `DirectUpgradeGaterAnyPeer` (M20) | `GaterWanted <- GaterAnyPeer` | the gater lets a peer not wanted be dialled: libp2p's one-shot to a stranger (D2) | Byzantine | `NoDialUnwanted` |
| `DirectUpgradeIdleIgnored` (M21) | `ActiveOK <- AlwaysActive` | the ladders call while idle (D4) | Silent | `NoLadderCallIdle` |
| `DirectUpgradeStaySuspended` (M22) | `ActiveOK <- StaySuspended` | no resume once the app is active again (D4) | Silent | `Upgrades` |
| `DirectUpgradeGrantFree` (M23) | `NodeTokOK <- NoNodeBudget` | a slot granted without a node-wide admission token (D4) | TwoPeers | `AdmissionBudget` |
| `DirectUpgradeH15Off` (M24) | `CloseDup <- Disabled` | H-15 off: both sides eligible with two circuits; overlapping punches that cancel repeat for ever (B1) | TwoCircuits | `Upgrades` |
| `DirectUpgradeNoClose` (M25) | `ResolveOK <- Disabled` | the duplicate circuit is never closed (B1) | TwoCircuits | `DupResolves` |
| `DirectUpgradeNoAllowance` (M26) | `OAllowOK <- AnyAllow` | another peer's rounds sharing one grant dial beyond its allowance (B3) | TwoPeers | `NoUnallowedDial` |
| `DirectUpgradeGaterNoLease` (M27) | `GaterLease <- NoLeaseNeeded` | a destination without a grant: libp2p's first direct dial (B3) | Honest | `NoUnallowedDial` |
| `DirectUpgradeTicketAny` (M28) | `TicketOK <- AnyTicket` | a peer that is not wanted takes a ticket (B4) | Byzantine | `NoTicketUnwanted` |
| `DirectUpgradePlaceLost` (M29) | `DropTicket <- AbandonDrops` | a round that gave up waiting loses its ticket's place and re-registers at the tail: R starves behind a peer asking for ever (B6) | Answerer | `Upgrades` |
| `HP1rLateLand` (M30, file `mutants/DirectUpgradeLateLand.cfg`) | `LandOK <- LandAny` | a direct connection that lands after the last circuit is gone is kept (H-19): libp2p's one-shot started on a circuit the relay then dropped | LinkLost | `LinkBound` |
| `HP1rWitnessSurvives` (file `mutants/DirectUpgradeWitnessSurvives.cfg`) | invariant `NoDirectAfterRelayLost` | witness: a session that became direct is still direct after the relay dropped its circuit | LinkLost | (must violate) |
| `HP1cRoundAnyConn` (M31, file `mutants/DirectUpgradeRoundAnyConn.cfg`) | `RoundGhost <- RoundAnyConn` | L's rounds ride the connection libp2p picks, the older circuit, a ghost after R's crash (H-20) | Crash | `RoundOnLive` |
| `HP1cCloseOnTimer` (M32, file `mutants/DirectUpgradeCloseOnTimer.cfg`) | `KeepAnswered <- CloseOnTimer` | the proof's timer closes the older circuit whatever the answer (P-15) | ProofTwoCircuits | `ProofKeepsLive` |
| `HP1cResolveNoWait` (M33, file `mutants/DirectUpgradeResolveNoWait.cfg`) | `ResolveWaits <- ResolveNoWait` | H-15 does not wait for the P-15 proofs: after a crossed crash L takes the ghost for one of two circuits and keeps it, closing the live one (counterexample: Dial(LR), RCrash(RL), Resolve) | Crash | `ResolveKeepsLive` |
| `HP1cWitnessGhost` (file `mutants/DirectUpgradeWitnessGhost.cfg`) | invariant `NoRoundBesideGhost` | witness: a round of L starts while a ghost shares its direction (S19 is not vacuous) | Crash | (must violate) |
| `HP1cWitnessAnswered` (file `mutants/DirectUpgradeWitnessAnswered.cfg`) | invariant `NoProofAnswered` | witness: an older live circuit answers its proof (S20 is not vacuous) | ProofTwoCircuits | (must violate) |
| `HP1cWitnessProofClose` (file `mutants/DirectUpgradeWitnessProofClose.cfg`) | invariant `NoProofClose` | witness: P-15 closes a ghost | Crash | (must violate) |
| `DirectUpgradeWitnessDirect` | invariant `NoDirect` | witness: a link becomes direct | Honest | (must violate) |
| `DirectUpgradeWitnessStale` | invariant `NoStaleResult` | witness: a result of an older epoch arrives | Honest | (must violate) |
| `DirectUpgradeWitnessBusy` | invariant `NoBusy` | witness: a call is Busy | Honest | (must violate) |
| `DirectUpgradeWitnessSlow` | invariant `NoSlowStep` | witness: a Spent call moves the slow ladder | Silent | (must violate) |
| `DirectUpgradeWitnessGateRefusal` | invariant `NoGateRefusal` | witness: a Byzantine flood empties the round bucket | Byzantine | (must violate) |
| `DirectUpgradeWitnessWaitBehind` | invariant `NoWaitBehind` | witness: L waits for a slot another peer holds | TwoPeers | (must violate) |
| `DirectUpgradeWitnessCross` | invariant `NoCross` | witness: the pair's two punch phases overlap | TwoCircuits | (must violate) |

M3 is caught by `BusyFree`, not by `Upgrades`: refills are timers under fairness, so a charged Busy only delays.
M11, M16 and the overlap need buckets or leases of 2: with 1, the node bucket or a frozen clock hides them. The
model's allowance of 2 stands for the plan's 12 (one destination unit per step).

```
java -cp tla2tools.jar tlc2.TLC -workers 2 -config DirectUpgradeHonest.cfg DirectUpgrade
java -cp tla2tools.jar tlc2.TLC -workers 2 -config mutants/DirectUpgradeLowerOnly.cfg mutants/DirectUpgradeMutants
INKWELL_TLA_ONLY='^DirectUpgrade' ./scripts/tla-check.sh    # the 44 DirectUpgrade runs only, 273 s (heavy.sh --exclusive)
INKWELL_TLA_ONLY='^HP1r' ./scripts/tla-check.sh             # block HP1r's two runs (H-19), named outside ^DirectUpgrade so HP1's count stays 44
INKWELL_TLA_ONLY='^HP1c' ./scripts/tla-check.sh             # block HP1c's 17 runs (H-20, P-15: DirectUpgrade and Supersede), 194 s; CI3n puts the seven DirectUpgrade ones (`HP1c[!S]*`) on shard 4/6, the ten `HP1cSupersede*` on 5/6
```

## PeerUpAck (block PU1, spec §8.7: a peer is announced only after its acceptance ACK of this stream)

Model: [PeerUpAck.tla](PeerUpAck.tla); plan
[2026-11-16-pu1-peerup-after-acceptance.md](../../plans/2026-11-16-pu1-peerup-after-acceptance.md). Two symmetric
nodes; connections created on the wire and registered by each side on its own time, a side may close one at its
registration (a late link it does not keep, Admit refusing it) while the other registers it before it learns of the
close (the trace found in block HP1r, reproducible on main); one outbound stream per node carrying the session (`out`)
and, while up, a move to another connection (`nxt`, the relay-to-direct upgrade of `stream.go`); libp2p's lazy path
when the peer's protocol is cached (`cached`: NewStream returns at once, no byte of the peer); a silent responder
(libp2p echoes, the handler never answers); a responder stuck in its handler (`StuckNodes`: it accepts and never
decides, and fairness never forces it); Drop (admission off, every connection closed) and re-admission. Messages are
a set; a stream's echo precedes its ACK or reset (`EchoGone`); bytes of an abandoned stream are stale.

Time (P-5): each opening stream has a clock (`age`, `tot`: ticks since the open, NewStream and the ACK together); the
deadline fires at `age = D` **whatever is in flight**. `HonestTiming = TRUE` is the environment assumption « the
deadline is longer than any honest exchange » (the clock runs only while the stream is silent), used for the honest
liveness; `HonestTiming = FALSE` lets the clock run at any moment (slow negotiation, late ACK, stuck handler), used
for every safety run and for Stuck. `TickFair` makes time pass. Acceptance is remembered per connection **and** stream.

Rule operators (overridden by the mutants): `AckReady(m, c) == admit[m] /\ Usable(m, c)` (P-2, P-3: no wait for the
responder's own PeerUp), `ReturnOpens == FALSE` (P-1), `MoveAtReturn == FALSE` (P-6), `AckMatches(st, m) == st.s = m.s`
(P-4: an ACK counts for its own stream), `TimeoutReady(n, st) == st.age = D` (P-5: unconditional), `ResetOnReturn ==
FALSE` (P-5: one budget).

| Property | Meaning |
|---|---|
| `UpAfterAccept` (S1) | a PeerUp is backed by the peer's sound ACK (admitted, connection held) of the very stream that announced it |
| `SessionOnAccepted` (S2) | the session's stream is only ever a stream the peer accepted, moves included |
| `NoUpOnRefused` (S3) | « no PeerUp on either side »: a connection the peer closed at registration, or has not registered, never announces it |
| `Budget` (S4) | an opening stream, NewStream and ACK together, never outlives the deadline (`tot ≤ D`) |
| `NoUpFromStuck` (S5) | a responder stuck in its handler never gets its opener announced |
| `BothUp` (L1, Honest only) | both sides come up: nobody waits for the other's PeerUp |
| `OpenResolves`, `MoveResolves` (L2) | an opening stream always resolves (ACK, reset, connection lost, deadline) |

| Configuration | Run | What it covers |
|---|---|---|
| `PeerUpAckHonest.cfg` | `PeerUpAckHonest` | one connection, both paths, honest timing; S1-S4, L1, L2 |
| `PeerUpAckLate.cfg` | `PeerUpAckLate` (safety) | two connections, the second refusable at registration, protocol cached, a close at will, a Drop/re-admission, the move, any timing; S1-S4 |
| `PeerUpAckLateLive.cfg` | `PeerUpAckLateLive` | the same with one stream per node and honest timing; S1-S4, L2 |
| `PeerUpAckSilent.cfg` | `PeerUpAckSilent` | a silent responder on one connection, both paths; S1-S4, L2 (the deadline) |
| `PeerUpAckStuck.cfg` | `PeerUpAckStuck` | b's handler never decides, any timing, time passes, D = 2, both paths; S1-S5, L2 |
| `PeerUpAckByzantine.cfg` | `PeerUpAckByzantine` (safety) | silent responder, either connection refusable by either side, admission on or off at start and flipped once, both paths, honest timing (any timing is covered by Late, Stuck and Reuse); S1-S4 |
| `PeerUpAckReuse.cfg` | `PeerUpAckReuse` (safety) | three streams per node on two connections, any timing: a move abandoned at its deadline while its ACK is in flight, then another on the same connection; S1-S4 |

| Mutant (mutants/PeerUpAckMutants.tla) | Override | Caught by |
|---|---|---|
| `PeerUpAckUpOnReturn` (M1, P-1 off: today's code) | `ReturnOpens <- ReturnOpensMut` | `NoUpOnRefused` (Late) |
| `PeerUpAckBeforeAdmit` (M2, P-2 off) | `AckReady <- AckAlways` | `UpAfterAccept` (Byzantine) |
| `PeerUpAckAfterOwnUp` (M3, P-3 off) | `AckReady <- AckAfterUp` | `BothUp` (Honest): the deadlock |
| `PeerUpAckMoveNoAck` (M4, P-6 off) | `MoveAtReturn <- MoveAtReturnMut` | `SessionOnAccepted` (Late) |
| `PeerUpAckNoRetention` (M5, P-2's connection check off) | `AckReady <- AckAdmittedOnly` | `UpAfterAccept` (Late) |
| `PeerUpAckTimeoutGuarded` (M6, P-5: the deadline waits for silence) | `TimeoutReady <- TimeoutWhenSilent` | `OpenResolves` (Stuck) |
| `PeerUpAckAckByConn` (M7, P-4: acceptance by connection only) | `AckMatches <- AckSameConn` | `SessionOnAccepted` (Reuse) |
| `PeerUpAckBudgetPerPhase` (M8, P-5: the clock restarts at NewStream's return) | `ResetOnReturn <- ResetOnReturnMut` | `Budget` (Stuck) |
| `PeerUpAckWitnessLazyLate` (witness) | — | `NotLazyLate`: an opener awaits on a connection its peer refused (S3 is not vacuous) |
| `PeerUpAckWitnessBothUp` (witness) | — | `NotBothUp`: both up in Late |
| `PeerUpAckWitnessMove` (witness) | — | `NoMove`: a move completes (S2 covers it) |
| `PeerUpAckWitnessLateFire` (witness) | — | `NoLateFire`: a deadline fires while the stream's bytes are in flight or its handler is deciding (Stuck) |

Not modelled: frames and their order across a move (NI0's `TestRelayThenDirect`, `move_waits_for_ack`), the bulk
lane (opened after PeerUp), real timings (the Go test `TestPeerUpLatency`, netsim). Results: gates/PU1/WITNESSES.md.

## Supersede (block HP1c, spec §8.7.4: a superseded connection proves that it lives, rule P-15)

Model: [Supersede.tla](Supersede.tla); plan [2026-11-23-hp1-reformalize.md](../../plans/2026-11-23-hp1-reformalize.md)
§2. It EXTENDS `PeerUpAck` and leaves it byte for byte as frozen by `gates/PU1c.toml`: every action of PeerUpAck runs
unchanged (`Keep(A) == A /\ UNCHANGED supv`), the registration is wrapped (`RegisterS`) and P-15's steps are added.
PeerUpAck already has the half-open state: a side closes a connection (`Close`, here the peer's crash) and the other
learns it only later (`LearnClose`, the 30 s idle timeout), while its session stays on the dead connection. A kept
registration ranks the connection newest and proves every older usable one with no proof in progress
(`proof[n][c]`: pending, then answered or silent; an answered one is proved again by a later newer connection). The
peer answers (`ProveAnswer`) while it still holds the connection; `ProveExpire` is T_vie passing with no byte, under
`HonestTiming` only if the peer no longer holds it (T_vie is twice a bad round trip), at any time otherwise (a slow
relay). `ProofAcked` latches that a newer connection carries an acknowledged sync stream, either direction (the
node read its ACK, `out`, or wrote one, `acc`); `ProveClose` closes a silent connection after that, never the newest
nor the only one; its streams end by PeerUpAck's own `StreamLost`, no ClosePeer, no event. `ProofEnd` drops a proof
when no newer connection is left. `LearnFair = FALSE` drops the idle timeout's fairness: P-15 alone must take a session
off a dead connection. Bounds that keep the runs small: `Moves = FALSE` (PeerUpAck's relay-to-direct move is not
explored: after a crash the session changes connection by reopening, `StartOpen`; moves stay PU1's runs), and
`CrashBy` names the nodes whose side may close at will (both for safety; b only for the liveness, a's view of b's
crash, the other side being the same by symmetry).

Rule operators (overridden by the mutants): `StartsProof == TRUE`, `Closable(n, c) == proof[n][c].st = "silent"`,
`AckWaitOK(n, c) == proof[n][c].ack`, `SoleOK(n, c) == NewerUsable(n, c)`.

| Property | Meaning |
|---|---|
| `SupersededBounded` (P15-1) | a usable connection with a newer usable one is under proof (or answered since): its life is bounded by T_vie and the newer's ACK, not by the idle timeout |
| `LiveKept` (P15-2, `HonestTiming`) | a connection the peer still holds is never closed by a proof |
| `FallbackKept` (P15-3) | no proof closes a connection unless, when it closes, a newer one still judged alive (its proof not silent) carries an acknowledged sync stream (the newer opening may still fail: the fallback; review 3b: a dead acknowledged middle connection does not count) |
| `NeverCloseSole` (P15-4) | no proof closes the newest connection nor the only one |
| `SessionLeavesDead` (P15-5, liveness) | a session on a dead connection under proof leaves it, unless no newer connection is left, with no idle timeout assumed |

PeerUpAck's `TypeOK`, `UpAfterAccept`, `SessionOnAccepted`, `NoUpOnRefused` and `Budget` are checked in both safety
runs: the proofs break none of PU1's guarantees.

| Configuration | Run | What it covers | Result (TLC 1.8.0, 2 workers, 2026-11-23, `heavy.sh`) |
|---|---|---|---|
| `SupersedeHonest.cfg` | `HP1cSupersede` (safety) | two connections, either side closes one without the other knowing (the crash), lazy path, no move, honest timing; PU1's S1-S4, P15-1..P15-4 | **exhaustive, no error**: 3,231,721 states, 755,680 distinct, depth 31, invariants, 19 s |
| `SupersedeAnyTiming.cfg` | `HP1cSupersedeAnyTiming` (safety) | one close at will, no move, any timing (a deadline may close the newer connection after its ACK); PU1's S1-S4, P15-1, P15-3, P15-4 | **exhaustive, no error**: 6,611,059 states, 1,273,276 distinct, depth 27, invariants, 29 s |
| `SupersedeThree.cfg` | `HP1cSupersedeThree` (simulation, block HP1c2) | AnyTiming's constants with three connections (review 3b: a dead acknowledged middle connection); P15-1, P15-3, P15-4 | **TLC simulation, no error**: seed 20771, depth 60, 100,000 traces per worker (200,000, 5,979,513 states, 52 s). Not exhaustive: Honest and AnyTiming on three, even with one crashing side or no close, exceed 300 s with their queues still growing (residual → HP1). The same simulation catches `HP1cSupersedeBackwardAck` in 3 s |
| `SupersedeLive.cfg` | `HP1cSupersedeLive` | Honest's constants, only b's side may close, no idle timeout assumed; P15-1, P15-2, liveness P15-5 | **exhaustive, no error**: 1,624,745 states, 380,888 distinct, depth 31, liveness included, 1 min 31 s |

| Mutant (mutants/SupersedeMutants.tla) | Override | Caught by |
|---|---|---|
| `HP1cSupersedeNoProof` (MS1, P-15 off) | `StartsProof <- NoProofMut` | `SupersededBounded` (Honest) |
| `HP1cSupersedeCloseOnTimer` (MS2: the timer closes whatever the answer) | `Closable <- CloseOnTimerMut` | `LiveKept` (Honest) |
| `HP1cSupersedeIgnoreAckWait` (MS3: no wait for the newer's ACK) | `AckWaitOK <- IgnoreAckWaitMut` | `FallbackKept` (Honest) |
| `HP1cSupersedeProveSole` (MS4: the newest or only connection closed; since HP1c2 as MP2, the newest judged like the older ones, its own ACK counting) | `SoleOK <- ProveSoleMut`, `AckWaitOK <- OwnAckMut` | `NeverCloseSole` (AnyTiming: the newer connection closes after its ACK). With `SoleOK` alone it is equivalent since review 3b: the close re-checks a newer usable connection judged alive and acknowledged, so `FallbackKept` implies `NeverCloseSole` |
| `HP1cSupersedeBackwardAck` (MS5, review 3b: any newer acknowledged connection, a silent one included, lifts the exemption) | `AckWaitOK <- BackwardAckMut` | `FallbackKept` (AnyTiming's constants with three connections, its own configuration `mutants/SupersedeBackwardAck.cfg`: the oldest closes while the newest awaits its first ACK; the vector `supersede_dead_middle_acked_keeps_older`), 32 s |
| `HP1cSupersedeWitnessProofClose` (witness) | — | `NoProofClose`: a proof closes a dead connection (Honest) |
| `HP1cSupersedeWitnessAnswer` (witness) | — | `NoAnswer`: a live older connection answers its proof (Honest) |
| `HP1cSupersedeWitnessFallback` (witness) | — | `NoFallbackWait`: a silent proof waits while the newer connection's opening awaits its ACK (Honest; the vector `supersede_newer_unacked_keeps_older`) |

Not modelled: the ping's bytes and T_vie's value (vectors `supersede.json`, `protocol/syncack.Supersede`), an
exhaustive check of the sound rule on three connections or more (only `HP1cSupersedeThree`'s seeded simulation, and the
vectors `supersede_middle_acked`, `supersede_dead_middle_acked_keeps_older`, `supersede_answered_reproved`,
`supersede_loop`; residual → HP1), a Byzantine peer
that answers on a connection it no longer uses (it keeps only its own connection open), real timings (the Go tests of
plan §2).

## CloseScope (block PU1d, spec §8.7.4: a failed opening closes only the connection it names, rules P-16 and P-17)

Model: [CloseScope.tla](CloseScope.tla); plan [2026-11-24-pu1d-close-scope.md](../../plans/2026-11-24-pu1d-close-scope.md).
It EXTENDS `PeerUpAck` and leaves it byte for byte as frozen by `gates/PU1b.toml` and `gates/PU1c.toml`, as Supersede
does. PeerUpAck already closes only the connection a failed session opening ran on (`CloseC` in `RecvReset` and
`Timeout`; their comments still say « ClosePeer », written before PU1d) and already lets any usable connection start an
opening (`StartOpen`), on a connection it picks. This module restates the two session-stream failure branches with
`CloseNamed` (`RecvResetSession`, `TimeoutSession`: the named connection closed by `FailClose`, or, unnamed, all of
them by `CloseAll`, the code before PU1d; the other branches are PeerUpAck's own, selected by
`out' = out`), guards `StartOpen` with `OpenGuard`, and runs every other action unchanged (`Keep`). `evt[n]` abstracts
libp2p's connectedness event: raised on the edge from no usable connection to one, dropped with the last, consumed by an
opening; it is kept until consumed, kinder to MC2 than libp2p (an event that finds an opening in progress is lost in
inkwell's `onConnected`). `Moves = FALSE` (a move's failure closes nothing either way: PU1's runs), `CrashBy` as in
Supersede. Violations (a wrong byte, a byte after the ACK) are not modelled: same rule, carried by the vectors.

Rule operators (overridden by the mutants): `FailClose(n, c) == CloseC(n, c)` (P-16), `Names(st) == st.c` (P-16: the
opening names the connection it runs on from its start, `network.Conn.NewStream`), `OpenGuard(n) == TRUE` (P-17),
`Rearm == TRUE` and `RearmInFlight == TRUE` (block PQ1d2c5, below).

**Refusal for membership (block PQ1d2c5, R-E1 last sentence, §8.7.3 step 2, §8.7.4).** PeerUpAck's responder resets
only when it does not admit the peer (`Decide`), so every reset here is a refusal for membership (a key refusal closes
the connection at the responder: LinkEligibility). `RecvResetMember` reads it with the code `0x494B0001`: the opening
is **parked** on its connection (`park[n]`), nothing is closed, no timer runs, and `StartOpenS` opens nothing while
`Parked(n)` (parked on a connection n does not know closed). The code's delivery is best effort, so
`RecvResetSession` (P-16's close) stays enabled for the same reset. Re-arm events (`Rearming`): (a) n's own
expectation changes (`DropS`, `ReadmitS`), (b) n acknowledges a stream of its peer (`DecideS`), (c) n registers a new
connection (`RegisterS`). **Finding (2026-12-08, TLC):** with the rule as first drafted, a re-arm event that comes
while n's own opening is still in flight finds nothing parked and is lost; the refusal read after it parks n for good
on the connection both keep (b's refused opening in flight, a re-admits b and opens, b ACKs it, then reads the reset:
mutant MP2). The sound model remembers such an event (`woke[n]`, set by a re-arm while `out[n]` is opening, cleared by
`StartOpenS`): the refusal that ends that opening does not park it. `Settle` resets `woke` and a park on a connection
known closed wherever they can no longer matter (no opening in flight, or no refusal can reach n any more: `MayRefuse`),
so the runs without refusals keep their PU1d state counts exactly. The PeerDown of a parked opening whose peer has no
acknowledged session left is not modelled (Go test `TestParkedPeerAnnouncedDown`).

| Property | Meaning |
|---|---|
| `CrossedIndependent` (S6, P-16) | a failed session opening never closes another connection that carries the peer's acknowledged session (§8.7.5: two crossed openings are independent) |
| `OpeningNamed` (S7, P-16) | an opening in flight, NewStream not returned included, always names the connection it runs on (review finding 1) |
| `NeverStranded` (L3, P-17) | a node that admits its peer, holds a usable connection and has no session stream and none opening does not stay so |
| `ParkEnds` (L4, PQ1d2c5, R-E1 « a parked opening ends when its connection closes or when it is re-armed ») | once the peer admits n for good (`<>[]admit[Other(n)]`), an opening parked on c ends with a session stream the peer acknowledged, or with c known closed |

`ParkEnds` runs under `SpecS`'s fairness, which already covers the re-arm actions that are n's own (`RegisterS`,
`DecideS`), with none on `Close`: it holds without leaning on a crash. The peer's expectation change is the
environment, hence the antecedent rather than a fairness: a peer that never admits n again keeps n parked for as long as
the connection lives, by design (no timer, no retry), and L3 `NeverStranded` then fails, which the witness
`IV1PQMemberWitnessRefuserStrands` checks instead of narrowing `Stranded`. L3 keeps its meaning for a peer that
admits (`CloseScopeLive`).

PeerUpAck's `TypeOK`, `UpAfterAccept`, `SessionOnAccepted`, `NoUpOnRefused` and `Budget`, and `TypeS`, are checked in
both runs.

| Configuration | Run | What it covers | Result (TLC 1.8.0, 2 workers, 2026-11-24, `heavy.sh`) |
|---|---|---|---|
| `CloseScopeAny.cfg` | `PU1dCloseScopeAny` (safety) | two connections both sides keep, lazy path, a Drop/re-admission, no move, any timing (a deadline on an honest exchange: a stalled relay, a dead link); S1-S4, S6, S7 | **exhaustive, no error**: 7,407,601 states, 1,345,391 distinct, depth 34, 33-41 s |
| `CloseScopeNegotiated.cfg` | `PU1dCloseScopeNegotiated` (safety) | two connections, the negotiated path (protocol not cached: NewStream returns after the echo, a deadline may fire before), two openings per node, no Drop, no move, any timing; S1-S4, S6, S7 | **exhaustive, no error**: 17,257,071 states, 2,484,923 distinct, depth 37, 1 min 23 s (with Any's Drop: 116,425,537 states, 14,766,859 distinct, depth 38, 9 min, no error, run once) |
| `CloseScopeLive.cfg` | `PU1dCloseScopeLive` | b's side of one connection may close without a knowing (a crash), honest timing, time passes; S1-S4, S6, S7, L3, L2 `OpenResolves` | **exhaustive, no error**: 63,469 states, 19,957 distinct, depth 28, liveness included, 11 s |
| `CloseScopePark.cfg` (PQ1d2c5) | `IV1PQMemberPark` | the refusal for membership: either side may start without admitting the other (a cross-project join), two expectation changes, one connection, no close at will, honest timing, time passes, two openings per node; S1-S4, S6, S7, L4 `ParkEnds`, L2 | **exhaustive, no error**: 14,260 states, 4,301 distinct, depth 21, liveness included, 2 s (2026-12-08) |

After PQ1d2c5 (2026-12-08, `heavy.sh`): Any 9,584,453 states, 1,679,037 distinct (the refusals after its Drop now park
too), depth 34, 54 s; Negotiated and Live unchanged (no refusal: `Settle` keeps `park` and `woke` constant), 1 min and
9 s.

| Mutant (mutants/CloseScopeMutants.tla) | Override | Caught by |
|---|---|---|
| `PU1dCloseScopeClosePeer` (MC1, P-16 off: `ClosePeer` on a refusal or the deadline, spec and code before PU1d) | `FailClose <- FailClosePeer` | `CrossedIndependent` (Any: a's opening on a connection b has not registered yet times out, and ClosePeer closes the one carrying b's acknowledged session; depth 13) |
| `PU1dCloseScopeOnEventOnly` (MC2, P-17 off: an opening starts only on a connectedness event, inkwell before the lobby fix of 2026-11-23) | `OpenGuard <- OpenOnEvent` | `NeverStranded` (Live: the session's connection is lost, the remaining one emits no event, both nodes stay with no stream; depth 16) |
| `PU1dCloseScopeUnnamedOpen` (MC3, review finding 1: the connection named only when NewStream returns, host.NewStream as in today's code) | `Names <- NamesAtReturn` | `OpeningNamed` (Negotiated; depth 4) |
| `PU1dCloseScopeUnnamedCollateral` (MC3's consequence) | `Names <- NamesAtReturn` | `CrossedIndependent` (Negotiated: a deadline before the return names no connection, so the node closes them all, the peer's session one included; depth 14) |
| `PU1dCloseScopeWitnessBeside` (witness) | — | `NoFailBeside`: a session opening fails while the peer's acknowledged session runs on another connection (Any; S6 is not vacuous) |
| `PU1dCloseScopeWitnessQuiet` (witness) | — | `NoQuietOpen`: an opening starts with no connectedness event pending (Live; the state MC2 strands) |
| `PU1dCloseScopeWitnessNeg` (witness) | — | `NoUnreturnedFail`: a session opening fails before NewStream returns (Negotiated; S7 is not vacuous) |
| `IV1PQMemberNeverRearmed` (MP1, PQ1d2c5 review round 1: « parked, never re-armed ») | `Rearm <- NoRearm` | `ParkEnds` (Park: a is refused and parks, b re-admits a and opens, a ACKs it, a stays parked on the connection both keep; 15 states, 4,323 distinct) |
| `IV1PQMemberLostRearm` (MP2, PQ1d2c5: the rule as first drafted, a re-arm during the opening is lost) | `RearmInFlight <- NoRearmInFlight` | `ParkEnds` (Park: a's refused opening is in flight, b re-admits a and opens, a ACKs it, then reads the reset and parks for good; 15 states, 3,963 distinct) |
| `IV1PQMemberWitnessPark` (witness, PQ1d2c5) | — | `NoPark`: a refusal for membership parks an opening (Park; L4 is not vacuous; 8 states) |
| `IV1PQMemberWitnessRefuserStrands` (witness, PQ1d2c5) | — | `NeverStranded` (Park: b admits a, a never admits b again, b is refused and parks for good on the connection both keep, no retry: L3 holds only for a peer that admits; 10 states) |

Not modelled: the responder's reset on a connection it is closing (§8.7.3 step 3; PeerUpAck sends nothing then), whose
race with the close made a closing connection's reset read as a refusal: under P-16 the two readings close the same
connection (review finding 2; Go test `TestResetBeforeConnCloseKeepsOther`, step 2); the reopening's real timings (Go
tests of the plan). Ten runs (`INKWELL_TLA_ONLY='^PU1d'`): 139 s with `heavy.sh` (2026-11-24). PQ1d2c5's five CloseScope
runs are named `IV1PQMember*`, outside `^PU1d` (the frozen count of `gates/PU1d.toml`, 10) and outside the frozen
`tla` criterion of `gates/PQ1d2c5.toml`; with M18 and its witness, `INKWELL_TLA_ONLY='^(PU1d|IV1PQMember)'` runs
seventeen in 180 s with `heavy.sh` (2026-12-08).

## WindowClose (WC1)

[WC1 window-close contract](../../plans/2026-11-21-wc1-window-close.md) refines the close aspect
of OISingleInstance's D-DRAIN. One attempt coordinates a single editor or a parallel drain of
both on quit. Model checking bounds edit prefixes and attempt IDs. `InputFrozen` preserves the
captured cut. `AckIsDurable` compares the cut to the durable prefix at save ACK. Normal close
requires that prefix, the current completion ACK and the presence handoff. Group authorization
requires all targets to be ready before any permit may pass the hook. `OnlyWithConsent`
checks that forced authorization and release have a matching explicit choice from the
abort notice, recorded independently of permit issuance.

`WindowClose` explores failures, retries and permit consumption. The first close event for
an approved window consumes its permit regardless of event origin. Revocation clears any
remaining permits before input resumes. Its fair clock can reach the shared deadline,
after which Expire aborts the attempt. `WindowCloseHealthy`
requests quit with healthy participants and assumes the prerequisites can complete within the
time budget. Weak fairness covers Prepare, Write, SaveAck, launch handling, Goodbye, Ack and
authorization/consumption. `HealthyCloseSucceeds` requires normal closes for all targets.
`WindowCloseCrashed` starts with absent renderers and a fair request and explicit force choice.
`ForceClosesCrashedWindow` requires native teardown in that environment. Since WC1h the model also
records the failure notice as the native view presents it (`view`, set by a weakly fair `Render` once the attempt
failed, cleared by the steps that leave the notice), and only the presented notice is left: a retry (`Request` from
`notice`) and the choice to force (`ChooseForce`) both need it, as the coordinator vetoes every other close request
while a failed attempt is current. Each window's hold starts its own write (`pending`) and still awaits an earlier
attempt's write that no abort cancelled (`stale`, its state `staleState`). A stale write's failure is decided only once
the hold's own save of the same document, the later save, has settled: excused once it has succeeded, never while it
is in flight; the later save may stall for good (`WriteHangs`, `hung`), and the hold then ends at its deadline
(`StaleDecided`, WC1h's fix of H2; the fault `staleHoldFails` fails the hold on any stale failure, the pre-WC1h
design). `ExcusedOnlyWhenSuperseded` and `StaleFailsOnlyUnsuperseded`, action properties, state that rule. `cause` is what the notice reports: the
aborting step and the attempt whose work failed, for a save failure the attempt of the failing write. `NoticePresented` requires every failed attempt's notice to be presented (W-6);
`NoticeSeenBeforeLeft`, an action property, requires a notice to be presented before it is left, an obligation that
outlives the notice; `FailureFromCurrentHold` requires a save failure to come from a write this attempt started: on the
pre-WC1h design TLC violates it, the proof of H2's design flaw. The crashed configuration checks the two notice
properties too. They take the state space from 0.82 M on `main` to the figure in `gates/WC1h/FREEZE.md`. Go and native tests
cover clock bounds in seconds, notice actions, transport barriers and OS quit routing.
The WC1 gate runs these models through `scripts/wc1-tla.sh` using the shared pinned TLC
distribution; `--timeout N` gives a suite a TLC budget that excludes `heavy.sh`'s slot waits (WC1h's gate), and
the logs go to a folder per worktree.

| TLC run | Counterexample |
|---|---|
| `WindowCloseSkipWait` | `NoAcknowledgedKeystrokeLost`: destroy with buffered edits |
| `WindowCloseTimeoutCloses` | `NoAcknowledgedKeystrokeLost`: the timer destroys before the write |
| `WindowCloseNoGoodbye` | `GoodbyeBeforeClose`: the save ACK authorizes close without presence |
| `WindowCloseStaleAck` | `CloseWaitedForAck`: a previous attempt's ACK authorizes a retry |
| `WindowCloseTypeWhileHeld` | `InputFrozen`: accept a keystroke after capturing the cut |
| `WindowCloseAckBeforeWrite` | `AckIsDurable`: acknowledge the cut before committing it |
| `WindowClosePartialQuit` | `GroupWaitedForAll`: authorize one editor while the other is still draining |
| `WindowCloseNoWrite` | `HealthyCloseSucceeds`: a healthy request stalls on a dirty cut |
| `WindowCloseForceNeedsLive` | `ForceClosesCrashedWindow`: an unavailable renderer prevents explicit force |
| `WindowCloseForceWithoutConsent` | `OnlyWithConsent`: issue a forced permit straight from the abort notice |
| `WindowCloseAbortWithoutNotice` | `NoticePresented`: no render for a retry's notice; a non-vacuity check of the property, not a reproduction of a run (WC1h) |
| `WindowCloseStaleHoldFails` | `FailureFromCurrentHold`: the pre-WC1h design, where attempt 1's write still in flight fails attempt 2 although attempt 2's own save supersedes it (H2, WC1h) |
| `WindowCloseRetryWithoutNotice` | `NoticeSeenBeforeLeft`: a retry starts from a notice never presented (WC1h) |
| `WindowCloseForceWithoutNotice` | `NoticeSeenBeforeLeft`: the choice to force is taken on a notice never presented (WC1h) |
| `WindowCloseExcuseInFlight` | `ExcusedOnlyWhenSuperseded`: a stale save's failure is excused while the later save of its document is still in flight (WC1h) |
| `WindowCloseFailAtOnce` | `StaleFailsOnlyUnsuperseded`: a stale save's failure fails the hold while the later save of its document is still in flight (WC1h) |
| `WindowCloseHungNoExpire` | `CloseResolves`: with no deadline for a stalled save, the hold waits for ever; the deadline is what ends it (WC1h) |

## SyncOrder (block PU1b, spec §8.7.3-§8.7.4: the order of a peer's inbound sync streams, two places)

Model: [SyncOrder.tla](SyncOrder.tla); plan
[2026-11-16-pu1b-inbound-order.md](../../plans/2026-11-16-pu1b-inbound-order.md). One responder, one peer's inbound
sync streams: each takes a place in the peer's order on arrival, before its ACK; at most `Cap` places, shared by the
peer's connections and generations; a stream reads only once nobody ahead of it holds a place (`waitFor = 0`); a
stream leaves when it ends — at once, wherever it stands, if it delivered nothing (reset, or closed for writing with
nothing to read), and its successor then waits for
the stream ahead of it (the wake) — or, having delivered frames, once read to its end. Openers: honest (one session
stream, the move relay → direct that swaps after the ACK and closes the old stream for writing, the direct connection
dropping, the reopen on the relay: drain + replacement + reconnect, where a third place is asked for and refused for
capacity, then retried) or Byzantine (opens, writes, ends, resets and holds any stream at will). `Stall` lets a
waiting stream give the order up (`reorderWait`). Time: an opening has a clock (`spent`, ticks since its first open,
retries included); a retry after a capacity refusal needs a tick first (`wait` → `due`: the backoff); at `spent = D`
the budget is out: a session opening closes the peer (`closedBy = "budget"`, every stream of the peer reset), a move
is abandoned. `HonestTiming` (time passes only while neither the responder nor a due retry can act) is the honest
liveness assumption; `SyncOrderAnyTiming` drops it. Its runs are named `SyncOrder*`, outside PU1's `^PeerUpAck` set.

Rule operators (overridden by the mutants): `PlaceFree == Len(list) < Cap` (P-8), `EarlyOK(s) == TRUE` (P-9: a
stream that delivered nothing leaves at once), `Ended(s) == rstd[s] \/ (fin[s] /\ buf[s] = <<>>)` (P-9: a reset or an
end of writing with nothing to read), `Rewire(s) == waitFor[s]` (P-9: the wake), `OnBusyKill == FALSE` (P-8: a
capacity refusal never closes the peer).

| Property | Meaning |
|---|---|
| `Places` | at most two streams of the peer hold a place |
| `Order` (Honest) | the frames are delivered in the order the opener wrote them, across the move and the reconnect |
| `SessionKept` (Honest, AnyTiming) | a capacity refusal never closes the peer (only the budget's end does) |
| `Budget` (Honest, AnyTiming) | an opening, retries included, never outlives its budget |
| `EmptyLeaves` | a stream that ended (reset, or closed for writing with nothing to read) without delivering a frame does not keep its place (fair responder) |
| `AllDelivered` (Honest) | every frame still in a stream is eventually delivered |
| `SessionResumes` (Honest) | after the drop, the session comes back (the capacity refusal is retried) |

| Configuration | Run | What it covers |
|---|---|---|
| `SyncOrderHonest.cfg` | `SyncOrderHonest` | honest opener, three streams, a move, a drop of the direct connection, a reopen, honest timing, D = 3; all properties |
| `SyncOrderAnyTiming.cfg` | `SyncOrderAnyTiming` (safety) | the same under any timing, D = 2: the budget may run out during a capacity refusal; invariants |
| `SyncOrderByzantine.cfg` | `SyncOrderByzantine` | Byzantine opener, three streams, a waiting stream may give the order up; `Places`, `EmptyLeaves` |

| Mutant (mutants/SyncOrderMutants.tla) | Override | Caught by |
|---|---|---|
| `SyncOrderNoWake` (Q1, P-9: no wake) | `Rewire <- RewireStale` | `AllDelivered` (Honest): the successor of a drained stream waits for it for ever |
| `SyncOrderKeepEmpty` (Q2, P-9: the place kept) | `EarlyOK <- EarlyAtTurn` | `EmptyLeaves` (Byzantine): a stream reset behind a head held open keeps its place |
| `SyncOrderClosePeerOnBusy` (Q3, P-8: ClosePeer on capacity) | `OnBusyKill <- OnBusyKillMut` | `SessionKept` (Honest) |
| `SyncOrderBound3` (Q4, P-8: three places) | `PlaceFree <- PlaceFree3` | `Places` (Byzantine) |
| `SyncOrderEofKeeps` (Q5, P-9: an empty end of writing keeps its place) | `Ended <- EndedByReset` | `EmptyLeaves` (Byzantine) |
| `SyncOrderWitnessBusy` (witness) | — | `NoBusy`: an honest opener meets a capacity refusal (drain + replacement + reconnect) |
| `SyncOrderWitnessRemoveWaiting` (witness) | — | `NoRemovalWhileWaiting`: a stream leaves while its successor waits for it |
| `SyncOrderWitnessEmptyEof` (witness) | — | `NoEmptyEof`: a waiting stream closed by its opener without a frame leaves the order (Byzantine) |
| `SyncOrderWitnessBudgetOut` (witness) | — | `NoBudgetOut`: the budget runs out during a capacity refusal and the session opening closes the peer (AnyTiming) |

Not modelled: the exact waits (50 ms doubled to 1 s: the vectors), the bytes of the ACK (PeerUpAck), real timings. Results: gates/PU1b/WITNESSES.md.

## InboundLifecycle (block PU1c, spec §8.1, §8.7.3, §16.1: one lifecycle for the inbound streams of both ordered lanes)

Model: [InboundLifecycle.tla](InboundLifecycle.tla); plan
[2026-11-17-pu1c-inbound-lifecycle.md](../../plans/2026-11-17-pu1c-inbound-lifecycle.md). One peer's inbound streams
on **both** ordered lanes at once (sync and bulk), each lane with its order (`Cap` places), its receive budget and its
consumer, all on **one** QUIC connection whose credit (`ConnWindow` units) they share; a stream holds at most `Win`
units of it, its unread units plus, until its turn, the units its probe took (no window update below a quarter of a
window). Each stream has one reader: `arrived` → `refused` | `accepting` (the ACK, both lanes) → `waiting` → `kept`
| `delivering` ⇄ `blocked` → `gone`. Waiting, the reader probes: a reset is seen (it wins over unread units); else a
unit is taken (at most `ProbeMax`); else an end with nothing unread is seen: an empty prefix leaves at once, a
non-empty one is kept to its turn and given to the decoder, which delivers whole frames and drops a truncated last
one. The turn needs no stream ahead (or the order given up, `Stall`) and the peer up. Delivering charges each whole
frame to the lane's budget; a full budget blocks; a blocked reader is freed by room or by the loss of its connection,
never by its own reset. Openers: honest per lane (session stream, a reopen that swaps after the new stream's ACK,
streams arriving before PeerUp: the late handler, the session's end), Byzantine per lane (opens, whole and partial
frames, FIN, reset, RESET_STREAM_AT, holds), Greedy streams filled to their window by any opener. Its runs are named
`InboundLifecycle*`, outside PU1's `^PeerUpAck` and PU1b's `^SyncOrder` sets; `SyncOrder.tla` and `PeerUpAck.tla` are
untouched.

Rule operators (overridden by the mutants): `PlaceAtArrival(l) == TRUE` (P-6, P-14), `EarlyOK(s) == TRUE` (P-9),
`ProbeOK(s) == TRUE` (P-11), `WaitCharges == FALSE` (P-12), `KeepPrefix(s) == TRUE` (P-11), `CancelOnLoss == TRUE`
(P-12), `ConnWindow == Cap * 2 * Win` (P-13: the streams not read besides a head are at most `Cap * 2 - 1`; the
spec's inequality adds one arriving or refused stream and divides by 1 − θ).

**Block NI2b (rule P-18 (R), spec §8.7.3, §16.1; plan [2026-12-08-ni2b-inbound-pause.md](../../plans/2026-12-08-ni2b-inbound-pause.md)).**
The node restarts the peer's session on the live connection without a gap (`Restart`, at most `MaxRestarts` times:
the peer stays up, no `PeerDown` window; the loss side is `NoSilentLoss.tla`'s); its new outbound stream waits for
the peer's ACK (`ackDue`), which comes back on the same connection and needs one unit of its credit (`PeerAck`,
`AckRoom == SumQ(S) < ConnWindow + ConnMargin`, `ConnRoom` unchanged). `ConnMargin` is 0 in every configuration: the
ACK is checked without the « + 1 » stream window of §16.1's inequality (`ConnMargin = Win` replays it with that window
kept for the ACK). `HeadWin`: a stream's window from its turn, auto-tuned up
(`= Win` in PU1c's configurations). Rule operator `ReadDuringRestart == TRUE`: readers keep reading while the
restart waits for its ACK. `PeerAck` is strongly fair: the ACK competes with the readers for the connection's credit,
which they refill between reads, and quic-go v0.64.1 serves streams round-robin (streams are incremental by default,
`send_stream.go`; the framer's incremental queue is round-robin, `framer.go`), so a stream enabled infinitely often
is served. Model finding: with that fairness, `AckDeliverable` holds in `InboundLifecycleAck` without the margin (and
with it): under (R) the margin is a safety factor, not load-bearing; the plan's first statement that the ACK needs it
came from the PeerDown window of the paused design.

| Property | Meaning |
|---|---|
| `Places` | at most two places per lane |
| `Order` (Honest) | each honest lane's frames reach its consumer in the order written, across late handlers and reopens |
| `WaitNoBudget` | a stream holds budget only from its turn |
| `ArrivingHoldsNothing` (Honest, Credit) | on an honest peer's connection a stream arriving, accepting or refused holds no credit (its opener writes after the ACK): the « + 1 » of P-13's inequality is a margin; a refused stream's units are released by a step of their own (`Release`, the reset processed) |
| `ReservationsReturned` | a stream that left holds no reservation |
| `FinFramesDelivered` | a stream that ended without an abrupt reset and left delivered every whole frame written on it |
| `EmptyLeaves` | a stream that ended before its turn with nothing to read (nothing unread, nothing probed) leaves its place (fair reader) |
| `NoBlindWait` | an accepting or waiting stream whose stream was reset (or whose connection was lost) leaves that state, even after its probe took units |
| `BlockedFreed` (Byzantine) | a reader blocked on the budget is freed by its connection's loss |
| `AllDelivered` (Honest), `HeadProgresses` (Credit) | every frame of an honest lane is delivered; in Credit, with three other streams of both lanes holding their windows and the bulk head blocked |
| `AckDeliverable` (Ack; P-18 (R), §16.1) | the peer's ACK of our restarted stream arrives while every head is filled by a greedy peer: `ackDue ~> (¬ackDue ∨ ¬alive)` |

| Configuration | Run | What it covers |
|---|---|---|
| `InboundLifecycleHonest.cfg` | `InboundLifecycleHonest` | both lanes honest, late handlers, a reopen per lane, the sessions end; consumers fair; all safety, `AllDelivered`, `EmptyLeaves`, `NoBlindWait` |
| `InboundLifecycleByzantine.cfg` | `InboundLifecycleByzantine` | a Byzantine opener on a head and a waiting stream of one lane — an over-approximation of two Byzantine lanes on one credit (plan §6, « Composition of the two lanes »: the other lane acts only by holding credit, which only disables this lane's writes, and those are unfair choices already) —, every end kind in every state, a stalled consumer, `Stall`, a connection loss; safety, `EmptyLeaves`, `NoBlindWait`, `BlockedFreed` |
| `InboundLifecycleByzantineSafety.cfg` | `InboundLifecycleByzantineSafety` (safety) | the same on three streams (a third place refused), a probe keeping two units (a whole and a truncated frame); invariants |
| `InboundLifecycleCredit.cfg` | `InboundLifecycleCredit` | the sync head honest; a second sync stream and both bulk streams filled to their window before the head writes; the bulk consumer stalled; `HeadProgresses` |
| `InboundLifecycleAck.cfg` | `InboundLifecycleAck` | P-18 (R) and §16.1: a sync head and two bulk streams, all filled by a greedy peer, the heads' windows grown (`HeadWin = 2 Win`), consumers fair, one restart, `ConnMargin = 0`; invariants and `AckDeliverable` |

| Mutant (mutants/InboundLifecycleMutants.tla) | Override | Caught by |
|---|---|---|
| `InboundLifecyclePlaceSyncLate` (QC1, finding 1: the place after the up-wait) | `PlaceAtArrival <- PlaceSyncLate` | `Order` (Honest) |
| `InboundLifecycleFailedWaits` (QC2, finding 2: a failed stream waits for its predecessor) | `EarlyOK <- EarlyAtTurn` | `EmptyLeaves` (Byzantine) |
| `InboundLifecycleProbeOnce` (QC3, finding 3: the probe blind after a byte) | `ProbeOK <- ProbeOnce` | `NoBlindWait` (Byzantine) |
| `InboundLifecycleWaitCharges` (QC4, finding 5: a waiting stream charges the budget) | `WaitCharges <- WaitChargesMut` | `WaitNoBudget` (Honest) |
| `InboundLifecycleKeepWholeOnly` (QC5, review: a prefix with a truncated tail dropped) | `KeepPrefix <- KeepWholeOnly` | `FinFramesDelivered` (ByzantineSafety) |
| `InboundLifecycleNoCancel` (QC6, review: the budget wait blind to the connection's loss) | `CancelOnLoss <- CancelOnLossMut` | `BlockedFreed` (Byzantine) |
| `InboundLifecycleBulkTail` (QC7, `bulkTail`: bulk place after the up-wait, failed bulk stream waits) | `PlaceAtArrival <- PlaceBulkLate`, `EarlyOK <- EarlyBulkAtTurn` | `Order` (Honest) |
| `InboundLifecycleSmallWindow` (QC8, P-13 off: the connection window too small) | `ConnWindow <- ConnWindowSmall` | `HeadProgresses` (Credit) |
| `InboundLifecyclePauseStopsReading` (QC9, witness of the plan's design 1: readers stop while the restart waits) | `ReadDuringRestart <- StopsReading` | `AckDeliverable` (Ack): the full heads keep the connection's credit, the ACK starves |
| `InboundLifecycleWitnessKept` (witness) | — | `NoKept`: an end after a probed prefix keeps the place |
| `InboundLifecycleWitnessBlocked` (witness) | — | `NoBlocked`: a reader blocks on a full budget |
| `InboundLifecycleWitnessTruncatedTail` (witness, ByzantineSafety) | — | `NoTruncatedTail`: whole frames delivered, then a truncated last one dropped |
| `InboundLifecycleWitnessExhausted` (witness) | — | `NoCreditExhaustedFirst`: the other streams hold all but the head's share before the head writes |

Not modelled: real times — the temporal properties prove « eventually »; every bound (T = 250 ms, at once, 60 s, 30 s) is proved by Go arms on controlled time (`probe_period`, `wake_within_bound`, `immediate_when_first_and_up`, `interrupt_during_transition`, `matrix/*`) and by the vectors —, byte sizes (units), the auto-tuning of
windows (the stated limit of P-13), the opener's retries (SyncOrder). Results: gates/PU1c/WITNESSES.md.

## NoSilentLoss (blocks NI2br and NI2bw, rule P-18 « Aucune perte silencieuse », rule L §5.5, §9.3: no loss between two peers is silent, one epoch per connection)

Model: [NoSilentLoss.tla](NoSilentLoss.tla). It supersedes block NI2b's design (the side that sees a loss forces the
sender to restart with a stream code RESTART): the webview adapter already restarts the other side in band. **Rule:
whoever sees a loss restarts its own session** with (R) (PeerDown and PeerUp in one step, the connection kept; paced
and coalesced by `Node.Resync`); on PeerUp it sends `arrive` (`WailsNetworkAdapter.ts`); the other side, when the peer
is announced, runs `#gone` (its repo drops its sync state, Automerge's `sentHashes` included), answers `welcome` and
announces it again (`beginSync`). Since block NI2bw (plan `docs/plans/2026-12-08-ni2bw-one-epoch.md`) a `welcome` ends
no epoch (`WelcomeRestarts == FALSE`), and a retried `arrive` whose acceptance dropped held data of the peer is not
answered: the dropper restarts its own session (`LateAnswer == "restart"`: `#gone`, the peer unannounced, its own
`arrive`); the end of a cooldown sends no `arrive` when the peer is announced again (`ResetSkipsAnnounced`, review
round 1 of NI2bw: every `arrive` leaves a side whose epoch has ended). Two peers X and Y, two FIFO lanes (both carry
the handshake). The peers in `Writers` send changes, those in `Holders` may hold the other's data back (AH): X writes
and Y holds in `NoSilentLoss.cfg`, both do both in `NoSilentLossSym.cfg`. A writer's epoch (`ep`) is the life of its
sync state: `#gone` clears its `sent`, and the writer, once announced, sends every change again. Loss paths (one fault over the run) and who restarts: `LoseCur`
(the current stream's unread frames: a connection lost while another lives, P-15 supersede, a reset after the ACK;
`stream.go` `outLost`): the receiver only (a stream ended without its FIN; the sender's restart there is dropped,
decision 3 of the plan); `WriteFail` (the same frames, a failed write): the sender (rule L) and the receiver (the
reset); `LoseTail` (a moved stream's unread tail, FINed by the sender): the receiver only; `RDrop` (R-E3's
`dropQueuedLocked`) while the peer stays connected: the receiver only (when the closed connection was the last one,
it is `Depart`); `Depart` (every connection lost; frames read while down dropped: park, the window of `inbound.go`
deliver): both, by their PeerUp; `HoldOverflow` (AH-3): the holder's `#gone`, a cooldown, then `arrive` (a fault
enabled whenever the hold is not empty, so it stands for any capacity of the queue). The webview drops that
no transport sees are modelled as such: data from an unannounced peer (`admission.ts:172`), everything during a
cooldown, what a peer held when it accepts a handshake (admission reset). The `arrive` budget (`admission.ts`:
`Budget` tokens, refilled with time) keeps a refused `arrive` and retries it by a timer that fires after a refill
(`#schedulePending`, 20 s; re-armed while the `arrive` is kept, the adopted repair), in a timer slot shared with
`#scheduleReset`. Rule operators (overridden by the mutants):
`GoneOnArrive`, `SenderSeesLost`, `ReceiverSeesAbrupt`, `DropRestarts`, `StorePending` (TRUE), `RetryEarly`,
`GapOnRestart`, `RestartVisible`, `WelcomeRestarts`, `SupersedeKept`, `AnnounceOnSend` (FALSE),
`RearriveWhileAwaiting`, `ResetSkipsAnnounced` (TRUE), `RetryRearm == "kept"`, `Answer == "welcome"`, `LateAnswer == "restart"`,
`AwaitMode == "none"` (`"strict"`, `"keep"`: the rejected candidates of NI2bw). `await[p]`: p's own `arrive` is not
answered yet by an accepted handshake (the candidates keep it across a crossing `arrive`); ghost `fresh[p]`: the same
wait under the adopted rule, whatever `AwaitMode` (an `arrive` accepted then crosses p's own); ghost `starts[p]`: epochs
p started in the current handshake round (since its own last restart, or since the last `arrive` of the other that did
not cross its own).
`own` counts the restarts a side starts itself (an owed `Node.Resync`, a departure's PeerDown, a hold overflow, which
the adapter runs without `Node.Resync`, hence without `owed`); each ends in at most one `arrive`. Ghost `gc` charges each
`#gone` to an own restart or to an accepted `arrive` (a `welcome`'s is charged to neither); ghost `lateAt`: the sides
that made a late restart.

**Model findings (2026-12-08).**
1. A retried `arrive` is accepted out of its order with the peer's data, and today it loses a frame
   (`WelcomeIgnored`, 18 states): after a departure Y welcomes X's first `arrive`; X restarts once more while still
   unannounced, its second `arrive` finds Y's budget empty and is kept; X receives the first `welcome`, announces Y
   and sends its two changes; Y delivers one and holds the other (AH); 20 s later the retry accepts the kept `arrive`:
   Y's admission reset drops the held frame, Y runs `#gone` and answers `welcome`, which X ignores (it has Y
   announced, `WailsNetworkAdapter.ts:658`), so X never sends the change again. Repair modelled (`WelcomeRestarts`): a
   `welcome` from an announced peer runs `#gone` too (never answered: no ping-pong; at most three `#gone` per own
   restart). Without the hold the same order loses nothing (whole state space). **Superseded by NI2bw** (finding 4).
2. Neither the sender's restart on `LoseCur` (`stream.go:385` with resync) nor the absence of a window (R) carries
   any load: the receiver sees every such loss, and what a window drops is the other side's older epoch, which the
   restart's own `arrive` ends (equivalent mutants below). Both were dropped from the design; the model's `LoseCur`
   restarts the receiver only, and even the sender's restart on a failed write is redundant (`SenderNoResync`).
3. `admission.ts` keys its bucket on `Date.now`, a wall clock: if it steps back while `setTimeout`'s 20 s run, the
   retry finds no token, `pending()` fails and the kept `arrive` is never retried; Y waits for a `welcome` for good
   (`RetryEarly`). Repairs (both adopted): a monotonic clock (`performance.now`), and the timer re-armed while an
   `arrive` is kept (the base model's `RetryRearm == "kept"`; run `NoSilentLossRearm`: every property holds with
   `RetryEarly` too).
4. (NI2bw, 2026-12-08) The repair of finding 1 gave two peers that connect at once a second epoch each: each announces
   the other on its crossing `arrive`, then reads the `welcome` to its own `arrive` from an announced peer
   (`WelcomeResets`, today's rule: `OneEpochPerOpen` violated); in the webview a `repo.find` in flight then ends
   « unavailable ». A `welcome` cannot tell that crossing from finding 1's late acceptance; the welcomer can (it
   dropped held data or not). Repair: a `welcome` ends no epoch, and the side whose late acceptance dropped held data
   restarts its own session instead of answering. Announcing the peer when one's own `arrive` is sent
   (`AnnounceOnSend`) loses nothing but gives two epochs in a round (the crossing `arrive` ends the first). The brief's
   candidate (`AwaitNoCross`: announce only on the `welcome` to one's own `arrive`) deadlocks when that `arrive` is lost
   and only the other side restarts (depth 9, with every other rule as adopted).
5. (NI2bw review round 1, 2026-12-09) With a hold on both sides (`NoSilentLossSym`), finding 4's repair loses a change
   (`ResetBare`, depth 18): X's hold overflows (its `#gone`, a cooldown); after the cooldown, before `#scheduleReset`'s
   timer fires, X accepts Y's `arrive`, announces Y and sends a change, which Y holds; the timer then sends X's
   `arrive` from that live epoch; Y drops the held change on accepting it and answers `welcome`, which ends nothing, so
   X never sends it again (NI2br's `welcome` rule hid this: the `welcome` ended X's epoch). The one-writer model cannot
   reach it (the side that cools down never writes). Repair: the end of a cooldown sends no `arrive` when the peer is
   announced again (the handshake accepted since began an epoch after everything X dropped), so every `arrive` leaves a
   side whose epoch has ended, the premise of « only an `arrive` ends an epoch ». The symmetric run also reaches late
   restarts on both sides in one run (`WitnessLateBoth`) and keeps every property, `RestartsBounded` included.

| Property | Rule | Meaning |
|---|---|---|
| `NoSilentLoss` | P-18, rule L | at every quiescent state (no protocol step enabled) each peer holds every change of the other and each side has the other announced |
| `Quiesces` | P-18 (termination) | the run comes to rest (faults bounded; protocol steps weakly fair) |
| `LossRestartsSender` | P-18 | a frame of a writer lost in its epoch e leads to its epoch passing e (its `sentHashes` cleared) |
| `RestartsBounded` | P-18 (bounded restarts) | own restarts ≤ 2 × losses + restarts asked without a loss + late restarts; late restarts ≤ half the own restarts; `#gone` runs ≤ 2 × own restarts, and per restart (§8.7.3): every `#gone` is charged to an own restart (≤ 1 each) or to an accepted `arrive` (≤ 1 each; ≤ 1 `arrive` per restart by `NoPingPong`), none to a `welcome` (NI2br's third) |
| `NoPingPong` | P-18 (termination) | every `arrive` comes from an own restart (a PeerUp, the end of a cooldown, a late acceptance that dropped held data), never as the answer to a handshake |
| `OneEpochPerOpen` | §9.3 (NI2bw) | in a handshake round (from an own restart of either side), simultaneous open included, each side starts at most one epoch with the other |
| `Answered` | §9.3 (NI2bw, liveness) | every own `arrive` is eventually answered by an accepted handshake of the other |

| Configuration | Run | What it covers |
|---|---|---|
| `NoSilentLoss.cfg` | `NoSilentLoss` | two changes of X, one fault of any kind, one restart asked without a loss, one `arrive` token, Y's hold; all invariants (`OneEpochPerOpen` included), `Quiesces`, `LossRestartsSender`, `Answered`; 201 886 distinct states, depth 30, 95 s on 8 workers (NI2bw review round 1, 2026-12-09) |
| `NoSilentLossSym.cfg` | `NoSilentLossSym` | both peers write one change and may hold the other's data (late answers, overflows and cooldowns on either side, in alternation); one fault, one restart asked without a loss, one token; every property; 493 077 distinct states, depth 39, 433 s on 8 workers (2026-12-09) |
| `mutants/NoSilentLossRearm.cfg` | `NoSilentLossRearm` (sound) | the same on a clock that may fire the retry before a token is back (`RetryEarly <- Early`): the adopted re-arm holds whatever the budget's clock; every property |

| Mutant (mutants/NoSilentLossMutants.tla) | Override | Caught by |
|---|---|---|
| `NoSilentLossNoGoneOnArrive` (an `arrive` from an announced peer answered without `#gone`) | `GoneOnArrive <- NoGone` | `NoSilentLoss` |
| `NoSilentLossNoGoneOnArriveSender` (the same) | `GoneOnArrive <- NoGone` | `LossRestartsSender` |
| `NoSilentLossTailNoRestart` (a loss path not restarting: the receiver ignores a stream ended without its FIN) | `ReceiverSeesAbrupt <- NoAbrupt` | `NoSilentLoss` |
| `NoSilentLossDropNoRestart` (a loss path not restarting: R-E3's drop, `scope.go:327`) | `DropRestarts <- NoDropRestart` | `NoSilentLoss` |
| `NoSilentLossRetryForgotten` (a refused `arrive` not kept) | `StorePending <- NoStore` | `NoSilentLoss` |
| `NoSilentLossRetryEarly` (finding 3, today's code: the retry fires before a token is back and is not re-armed) | `RetryEarly <- Early`, `RetryRearm <- Never` | `NoSilentLoss` |
| `NoSilentLossRetrySpins` (the retry as an interval never cleared) | `RetryRearm <- Spin` | `Quiesces` |
| `NoSilentLossArriveAnswersArrive` (an `arrive` answered by an `arrive`) | `Answer <- AnswerArrive` | `NoPingPong` |
| `NoSilentLossArriveAnswersArriveBound` (the same) | `Answer <- AnswerArrive` | `RestartsBounded` |
| `NoSilentLossRestartVisible` (an own restart resets its replaced stream, seen as a loss) | `RestartVisible <- Visible` | `RestartsBounded` |
| `NoSilentLossWelcomeIgnored` (finding 1, NI2bw form: a late retried `arrive` that dropped held data answered by a `welcome`, which ends nothing, instead of the dropper's own restart) | `LateAnswer <- WelcomeAnswer` | `NoSilentLoss` |
| `NoSilentLossWelcomeResets` (finding 4, today's code: NI2br's rule) | `WelcomeRestarts <- Restarts`, `LateAnswer <- WelcomeAnswer` | `OneEpochPerOpen` |
| `NoSilentLossWelcomeResetsBound` (the same: a `welcome`'s `#gone`, a third per restart, §8.7.3; the sum bound alone does not see it) | `WelcomeRestarts <- Restarts`, `LateAnswer <- WelcomeAnswer` | `RestartsBounded` |
| `NoSilentLossResetBare` (finding 5, today's code: the end of a cooldown sends `arrive` from a live epoch; constants of `NoSilentLossSym.cfg`) | `ResetSkipsAnnounced <- Bare` | `NoSilentLoss` |
| `NoSilentLossAnnounceOnSend` (the peer announced when one's own `arrive` is sent; safe for `NoSilentLoss`) | `AnnounceOnSend <- Eager` | `OneEpochPerOpen` |
| `NoSilentLossLostWelcomeNoRetry` (no new `arrive` while one is unanswered) | `RearriveWhileAwaiting <- NoRearrive` | `Answered` |
| `NoSilentLossAwaitNoCross` (NI2bw's rejected candidate: announce only on the `welcome` to one's own `arrive`; every other rule as adopted) | `AwaitMode <- Strict` | `NoSilentLoss` |
| `NoSilentLossWitnessTail` (witness) | — | `NoTailRepaired`: a moved stream's tail carrying data is lost, and the run comes to rest repaired |
| `NoSilentLossWitnessRetry` (witness) | — | `NoRetryAccepted`: a refused `arrive` is accepted by the retry |
| `NoSilentLossWitnessSharedSlot` (witness) | — | `NoSharedSlot`: an `arrive` passes while `#scheduleReset`'s timer holds the slot (`#schedulePending` is then a no-op; the reset's own `arrive` repairs) |
| `NoSilentLossWitnessCross` (witness) | — | `NoCross`: two `arrive`s cross (a simultaneous open) |
| `NoSilentLossWitnessLateArrive` (witness) | — | `NoLateArrive`: a late acceptance that dropped held data restarts the dropper's own session |
| `NoSilentLossWitnessLateBoth` (witness, constants of `NoSilentLossSym.cfg`) | — | `NoLateBoth`: both sides make a late restart in one run (late answers on alternate sides) |

Equivalent mutants (not run; replay with the override in a copy of `NoSilentLoss.cfg`), whole state space without a
violation of any property: `SenderNoResync` (`SenderSeesLost <- NoSender`: no sender restart on any loss of the
current stream, failed write included; 97 377 distinct states on the NI2bw model after review round 1, 2026-12-09),
`GapRestart` (`GapOnRestart <- Gap`, 231 697), and, on the NI2br model (2026-12-08), finding 1 without the hold (`Hold = FALSE`,
`WelcomeRestarts <- Ignored`, 122 174). Rejected candidates of NI2bw (scratch runs, 2026-12-09, every property):
`AwaitKeep` (`AwaitMode <- Keep`, `WelcomeRestarts <- Restarts`, `LateAnswer <- WelcomeAnswer`) violates
`NoSilentLoss` (depth 21); with `SupersedeKept <- Supersede` it keeps `NoSilentLoss` (226 122 states) but violates
`OneEpochPerOpen` (depth 12: a side that restarts twice within a round trip ends the epoch on the second `welcome`).
A deeper run of the NI2bw model (review round 1, finding M5: the budget scaled from 3 tokens to 1), safety only, two
tokens and two restarts asked without a loss (`Budget = 2`, `MaxSelf = 2`): no error, 3 574 462 distinct states, depth
37, 30 s on 8 workers, and the late path is reached (`NoLateArrive` violated, depth 18); not in CI. One deeper run, safety only, two
faults (`MaxLoss = 2`), on the NI2br model: no error, 51 488 907 distinct states, depth 41, 490 s on 4 workers (not in CI). Not modelled:
time beyond the token refill and the 20 s timer (`Node.Resync`'s pacing, 2 s doubling to 60 s: Go tests); the
Automerge exchange inside one epoch (assumed to converge on a loss-free epoch); stream-level order (the lanes are
FIFO, a loss removes a prefix or a suffix of what is in flight; cross-stream reordering is `InboundLifecycle`'s); that
each loss path is seen by the side named above (Go tests of the paths); a Byzantine peer (its `arrive`s are
rate-limited, what it forces is bounded in time).

## RelayFanout (block RF1, spec §16.1: members are never refused because others share their relay or their address; rules RF-1 to RF-6)

Model: [RelayFanout.tla](RelayFanout.tla); plan [2026-11-24-rf1-relay-fanout.md](../../plans/2026-11-24-rf1-relay-fanout.md)
(revision 2, after review round 1: the token bucket modelled, the member share added).

The model has one node and the admission layer around its resource manager. An origin is what a pending inbound
connection is charged to: a relay named by its authenticated PeerID (RF-1), or an IP subnet. The model treats both
alike; the Go tests check how the origin is derived from an endpoint.

- **Honest members.** A member opens inbound connections from its origin (`MemberOpen`). Each stays pending until its
  handshake (`MemberAuth`), which makes it a member connection out of every pending count and removes its token
  debt if still unpaid (RF-2, RF-5). A passage ends (`Settle`), and member connections close finitely often (`Close`).
- **The node.** It dials its members (`XDial`). An outbound connection is a member connection from its start (RF-2).
- **A Byzantine member.** It opens and closes authenticated connections at will, never fair (`ByzOpen`, `ByzClose`).
- **A stranger.** Any number of PeerIDs behind each flooded origin, never fair, open pending connections (`AttOpen`).
  Each one ends within the handshake deadline (`AttExpire`, weakly fair: RF-4).

Quotas and capacity:
- `P` pending connections per origin and `Q` in all (RF-3).
- A token bucket of burst `B` per origin, one period at a time (`Refill`, weakly fair: time passes). The bucket is
  kept as debts: unpaid stranger admissions `sd`, pending members' tokens `held`, and tokens never given back `od`.
  A period pays any one debt, so every payment order is explored (RF-5). Ghost `g`, the strangers' admissions minus
  the periods from its lowest point, gives `RateBound` as « at most `B + k` stranger admissions in any `k` periods ».
- `MemberCap` member connections, of which 2 are each member's share. A member's third or fourth connection
  (`PerCap`) only uses the surplus, never another member's unused share (RF-6).
- The node's capacity is `MemberCap + Q`.

`ev` records the last refusal, with the reasons the truth gives at that moment (`Why`). The truth operators are
never overridden.

Rule operators (overridden by the mutants):
- `OriginLoad(o) == PendOn(o)` and `GlobalLoad == Pending`;
- `Room(m)` (the share, then the surplus), `OutOK(m)` and `AuthOK(m)`;
- `SysCap == MemberCap + Q`;
- `RefillStep(o)` (one debt paid per period) and `RefundStep(m)` (only the member's own unpaid debt);
- the switches `Expires`, `UseOrigin` and `UseToken`, all `TRUE`.

| Property | Meaning |
|---|---|
| `OriginBound` (S1, RF-3) | one origin's strangers and pending members hold at most `P` places (the threat model: a flood through one relay) |
| `GlobalBound` (S2, RF-3) | pending connections hold at most `Q` places |
| `RateBound` (S3, RF-5) | at most `B + k` stranger admissions per origin in any `k` periods |
| `MembersSpendNoRate` (S4, RF-5) | no member token stays missing after its handshake |
| `MemberCapBound` (S5, RF-6) | member connections stay within `MemberCap` |
| `InJustified` (S6, RF-1, RF-2) | a member's inbound opening is refused only for a reason the truth gives (load on its origin or in all, the rate, the member capacity), never because other members already hold connections through the same relay or address |
| `OutNeverRefused` (S7, RF-2, RF-6) | the node's dial to an honest member is never refused: neither a stranger nor a Byzantine member can starve it |
| `AuthNeverRefused` (S8, RF-6) | an honest member's authenticated handshake is never refused |
| `SharesKept` (S9, RF-6) | every roster member's unused share stays free: a Byzantine member's surplus never takes it, and when the roster grows the node sheds surplus until it holds again |
| `MembersEventuallyUp` (L1, RF-2, RF-4) | every honest member ends with a connection to the node and keeps one |

`TypeOK` (the bucket between 0 and `B` included) is checked in every sound run.

| Configuration | Run | What it covers | Result (TLC 1.8.0, 2 workers, 2026-11-24, `heavy.sh`) |
|---|---|---|---|
| `RelayFanoutFlood.cfg` | `RF1Flood` | three honest members behind origin 1, a Byzantine member, a stranger flooding origins 1 and 2 forever, the node dials; `P` 2, `Q` 3, `B` 2, `MemberCap` 9, `PerCap` 4; S1-S9, L1 | **exhaustive, no error**: 1,657,395 states, 163,866 distinct, depth 25, liveness included, 35 s |
| `RelayFanoutInbound.cfg` | `RF1Inbound` | three members behind origin 1, inbound only, a stranger that opens two connections and stops; `MemberCap` 6; S1-S9, L1 | **exhaustive, no error**: 9,331 states, 2,108 distinct, depth 16, under 1 s |
| `RelayFanoutGrowth.cfg` | `RFRGrowth` (review round, outside the gate's 26) | roster growth: member 3 joins the membership after the Byzantine member 4 took the surplus (`MemberCap` 8, three shares), no stranger; the node sheds what members hold above their own (`AdmitLate`, `ShedStep`: any such choice, the code's among them); S1-S9, L1 | **exhaustive, no error**: 25,453 states, 3,010 distinct, depth 16, liveness included, 1 s |
| `RelayFanoutMixed.cfg` | `RF1Mixed` | four members, two behind a relay and two behind a home router, a stranger flooding the relay forever, the node dials; `Q` 4, `MemberCap` 9; S1-S9, L1 | **exhaustive, no error**: 406,549 states, 44,100 distinct, depth 20, 11 s |

| Mutant (mutants/RelayFanoutMutants.tla) | Override | Caught by (trace length) |
|---|---|---|
| `RF1PerIPCount` (MF1, libp2p before RF1: every connection counted under its origin for its whole life, outbound ones and circuits under the relay's address) | `OriginLoad <- OriginLoadLibp2p`, `OutOK <- OutOKLibp2p` | `InJustified` (Flood, 4) |
| `RF1PerIPCountLive` (MF1) | the same | `MembersEventuallyUp` (Inbound, 12: beyond `P` members behind one origin, the next never connects) |
| `RF1OutboundCharged` (MF2, an outbound opening charged to the pending quota until its handshake) | `OutOK <- OutOKCharged` | `OutNeverRefused` (Flood, 5) |
| `RF1OutboundStarved` (MF2) | the same | `MembersEventuallyUp` (Flood, 25: the stranger keeps the quota full) |
| `RF1NoDeadline` (MF3, RF-4 off) | `Expires <- Off` | `MembersEventuallyUp` (Inbound, 13) |
| `RF1NoOriginQuota` (MF4) | `UseOrigin <- Off` | `OriginBound` (Flood, 5) |
| `RF1NoGlobalQuota` (MF5) | `UseGlobal <- Off` | `GlobalBound` (Flood, 5) |
| `RF1NoToken` (MF6, RF-5 off) | `UseToken <- Off` | `RateBound` (Flood, 5) |
| `RF1NoRefund` (MF7, a member's handshake keeps its token) | `RefundStep <- RefundNone` | `MembersSpendNoRate` (Flood, 3) |
| `RF1SharedCap` (MF8, one capacity for members and pending connections, the product's 128 before RF1) | `SysCap <- SharedSysCap` | `OutNeverRefused` (Flood, 12) |
| `RF1AuthShared` (MF9, a handshake checked against every connection, pending ones included) | `AuthOK <- AuthOKShared` | `AuthNeverRefused` (Flood, 13) |
| `RF1NoShare` (MF10, a third or fourth connection checked against the total only) | `Room <- RoomNoShare` | `SharesKept` (Flood, 5: the Byzantine member takes an honest member's share) |
| `RF1NoMemberCap` (MF11) | `Room <- RoomNoCap` | `MemberCapBound` (Flood, 14) |
| `RF1RefundUnheld` (MF12, blind refund `tokens = min(B, tokens + 1)`: a token a period already paid is given back again) | `RefundStep <- RefundUnheld` | `RateBound` (Flood, 8) |
| `RF1WindowRefill` (MF13, round 1's fixed window: a period refills the whole bucket) | `RefillStep <- RefillWindow` | `RateBound` (Flood, 8: up to `2B` across a boundary) |
| `RFRNoShed` (MFR1, review round: no shed at a roster growth) | `ShedStep <- ShedNone` | `SharesKept` (Growth, 5: member 3 joins while the Byzantine member holds the surplus, and 3's share is not there) |
| `RF1WitnessInRefused` (witness) | — | `NoInRefusal`: a member's inbound opening is refused under the flood (S6 is not vacuous) |
| `RF1WitnessRateRefused` (witness) | — | `NoRateRefusal`: the stranger drains the members' bucket and a member is refused for the rate (review item 1's case; L1 holds through the node's dials) |
| `RF1WitnessQuotaFull` (witness) | — | `NoFullQuota`: the stranger fills the pending quota |
| `RF1WitnessPassage` (witness) | — | `NoPassage`: a member holds two connections |
| `RF1WitnessSurplus` (witness) | — | `NoSurplus`: the Byzantine member uses the surplus |
| `RF1WitnessByzRefused` (witness) | — | `NoByzRefusal`: the Byzantine member is refused once only shares are left (S9 bites) |
| `RF1WitnessPaidPending` (witness) | — | `NoPaidPending`: a period pays a pending member's token before its handshake (MF12's state) |
| `RF1WitnessResidual` (witness of the plan's residual → RLY1, its own constants: Inbound's with the stranger never stopping) | — | `MembersEventuallyUp`: inbound only and an endless flood on the members' origin deny them (L1 relies on the node's dials) |

Twenty-six runs (`INKWELL_TLA_ONLY='^RF1'`): 77 s with the Alloy leg of `mise run formal` (2026-11-24, `heavy.sh`).
The code review's round added two (`INKWELL_TLA_ONLY='^RFR'`, kept apart from the 26 that `gates/RF1.toml` froze):
`RFRGrowth` and `RFRNoShed`. The constant `Late` (`{}` in every other configuration) and the variable `admitted` (the
roster: `Owed` and `SharesKept` count its members only) model the membership growing.

Not modelled:
- how an origin is derived from an endpoint (a circuit's `/p2p/<relay>/p2p-circuit`, a /32 or /56): Go test
  `TestCircuitOriginIsRelayPeer`, mutant MG1;
- the remote end's own admission of the node's dial: each node runs the same rules (plan §4);
- invitees admitted by the invitation window: they stay pending until closed, like a stranger;
- a Byzantine member's own pending phase: it authenticates at once and gains nothing from it;
- the relay's bounds (RF-7): Go tests at the bound;
- real times (15 s, 5 s per token, the join and recovery times of plan §4): Go tests on controlled time and the
  simulations `docs/plans/2026-11-24-rf1/rf1_wave.py` and `rf1_recover.py`.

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
  and the ticket consumed in the same step. A newer request of a device supersedes its older undecided one. A member's
  Ask waits for the same lock and is superseded alike (`Enqueue`; MB2), then `HostCommit` serves it (IV-2). An Ask
  from a stranger waits (`HostRecv` while visible), ends by a person's answer (`HostAnswer`, which accepts `j` only:
  the fingerprints were compared aloud), by `T_ask` (`AskTimer`), by the window's end (`WindowEnd`), or by its
  stream's end (`Kill`; IV-4). The answered handler replies (`HostAskDone`). The host closes a device it no longer
  admits, but spares one whose exchange is under way (`PostSweep`; IV-6).
- **Faults, never fair.** `j`'s circuit closes `MaxLoss` times, for any cause (`CircuitClose`). The host restarts
  `MaxRestart` times (`HostRestart`): tickets, records, window and handlers are lost, members are durable. The ticket
  expires (`TicketExpire`). (Until PQ1d2c2b the model also let other admins grow the list against the 1.0.0
  Welcome's 262 144 bytes, with a `TooLarge` refusal; the 2.0.0 Welcome has no size refusal, §8.2.1, so `Grow`, `room`
  and `TooLarge` are gone.)
- **Re-invitations (2026-11-29, SHEET-MU).** A person may invite the member `j` again (`HostReinvite`, never fair), up
  to `MaxReinvite` times, while fewer than `MaxOpen` tickets are open: the host's ticket table is bounded
  (`maxTickets`, 16 in the code). `j` holds every text it was given and presents any of them (`pres`, chosen at
  `JSend`). `x` holds the first ticket's text only, so a re-invitation is read on IV-2's member path. A re-invitation
  expires (`ReinviteExpire`, never fair) and is lost at a restart. `MaxReinvite = 0` is the model before that date,
  state for state (`IV1Redeem` and `IV1Ask` kept their counts exactly).

Time is abstracted by order. The joiner's request deadline (T_ask + 30 s from the send) never ends a request the host
still holds, so `DeadlineBeforeAnswer` is `FALSE`. The host's decision ends within `D_dec` (10 s), so `JGiveUp` waits
for it (`DecisionBounded`). The host notices the end of an Ask's stream at once (`StreamWithdraws`). The code watches
the stream; a person's accept that lands inside the detection latency is a lost-Welcome case, which IV-2 recovers.

Fairness: weak fairness on every action of `j` and on the host's handlers, timers and windows (time passes). A
person's answer, `x`, the faults and the ticket's expiry have none.

Rule operators (overridden by the mutants): `View(d, s)` (the decision reads the state under the lock), `Idem(d, s)`,
`MemberAskServed(d)`, `RetryOnLoss`, `Supersedes`, `DecisionBounded`, `TakeAtSign`, `WindowDeclines`,
`StreamWithdraws`, `JWinMayEnd`, `JSpares`, `HostSpares`, `DeadlineBeforeAnswer(s)`, `GiveUpOK`, `AskTimerOn`,
`MemberSpends` (a member's Redeem answered with the Welcome spends the open ticket it presents).

| Property | Meaning |
|---|---|
| `AddOnce` (S1, IV-3) | one Add at most per device, whatever its concurrent requests |
| `OneTicketOneDevice` (S2, IV-1, IV-3) | a ticket admits one device at most; its secret replayed from another key admits nobody |
| `AddJustified` (S3, IV-1) | every member was admitted by the ticket it consumed, or by a person's accept |
| `RefusalChangesNothing` (S4, IV-3) | a refusal goes with no signature and no consumed ticket |
| `NoLateAccept` (S5, IV-4) | a person's accept never applies to an Ask whose window or stream had ended |
| `HeardNotClosed` (S6, IV-6, IV-7) | with no fault, a request the host received ends with its reply, never « connection closed » (defect 2) |
| `NoGhost` (S7, IV-3, IV-5) | the joiner never ends without the project once the host signed it in |
| S8 | retired 2026-12-07 (PQ1d2c2b): the 2.0.0 Welcome has no size refusal |
| `ServedSpent` (S9, IV-2, §8.2.1; SHEET-MU) | a ticket a Redeem was answered with the Welcome for is spent, a member's included: an invitation serves once, and a ticket that served never holds a place of the host's bounded table |
| `SupersededSilent` (S13, IV-3; MB2) | a request superseded by a newer one of its device while it waited for the admission lock, a Redeem or a member's Ask, is never decided nor answered |
| `CommittedJoins` (L1, IV-2, IV-5) | once the host signed `j`'s admission, `j` ends with the project, whatever was lost (defect 1, NS8) |
| `JoinEnds` (L2, IV-5) | every join ends |
| `AskEnds` (L3, IV-4) | every Ask ends |

`TypeOK` is checked in every sound run; it includes the bound on open tickets (`NOpen <= MaxOpen`).

| Configuration | Run | What it covers | Result (TLC 1.8.0, 2 workers, 2026-11-28, `heavy.sh`) |
|---|---|---|---|
| `InvitationRedeem.cfg` | `IV1Redeem` | Redeem; `j` and `x` hold the ticket; 2 streams each; one circuit loss, one restart, one signature failure, the ticket may expire; `MaxTries` 3; S1-S7, S9, S13, L1-L3 | **exhaustive, no error**: 45,931 states, 16,821 distinct, depth 21, liveness included, 7 s (2026-12-23, MB2) |
| `InvitationAsk.cfg` | `IV1Ask` | Ask; `x` asks too; the same faults, the window ends at any moment | **exhaustive, no error**: 26,191 states, 7,506 distinct, depth 23, liveness included, 5 s (2026-12-23, MB2) |
| `InvitationReinvite.cfg` | `IV1Reinvite` | Redeem with re-invitations (2026-11-29): `j` signed in by the first ticket, one circuit loss, two re-invitations of `j` with at most one open ticket, `x` with the first ticket's text; no restart nor signature failure (`IV1Redeem` has them); S1-S9, S13, L1-L3 | **exhaustive, no error**: 62,087 states, 20,757 distinct, depth 22, liveness included, 9 s (2026-12-23, MB2) |

Checked once and not kept in the suite (2026-11-28, after review C1): the same two flows with two circuit losses, two
requests of `x` and `MaxTries` 4. Redeem: 5,703,226 states, 1,369,543 distinct, depth 29, 6 min 5 s, no error. Ask:
1,555,767 states, 310,997 distinct, depth 29, 1 min 35 s, no error. Every mutant and witness is caught on the two
configurations above, and a second loss only repeats the retry path the first one already takes. So the two wider runs
would cost about 14 min of a GitHub shard (5.5 times the rest of the family) for no rule.

| Mutant (mutants/InvitationMutants.tla) | Override | Caught by (trace length) |
|---|---|---|
| `IV1TicketOnly` (MI1, IV-2 off, today's code: `Host.redeem` takes the ticket first, so the retry finds it consumed; the NS8 witness) | `Idem <- IdemTicketOnly` | `CommittedJoins` (Redeem, 18) |
| `IV1AskVisibleOnly` (MI2, IV-2 off for Ask, today's `Serve`: Ask answered only while visible) | `MemberAskServed <- MemberAskVisibleOnly` | `CommittedJoins` (Ask, 22) |
| `IV1NoRetry` (MI3, IV-5 off, today's app: `enter` drops the host at the first error) | `RetryOnLoss <- Off` | `CommittedJoins` (Redeem, 12) |
| `IV1NoLock` (MI4, IV-3's lock off: the decision acts on what its handler read earlier) | `View <- ViewSnapshot` | `OneTicketOneDevice` (Redeem, 7: `j` and `x` both admitted by one ticket) |
| `IV1NoLockSame` (MI4 with MI16) | `View <- ViewSnapshot`, `Supersedes <- Off` | `AddOnce` (Redeem, 10: two handlers of `j` both sign) |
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
| `IV1MemberAskNoSupersede` (MI22, IV-3 for a member's Ask, ADR 0046; MB2) | `Supersedes <- Off` | `SupersededSilent` (Ask, 16: `j`'s Welcome is lost at a restart, its second Ask, a member's, waits for the lock when the circuit closes, its third is read, then the host decides the second) |
| `IV1SlowDecision` (MI17, `D_dec` off) | `DecisionBounded <- On` | `NoGhost` (Ask, 9: `j` gives up while the accepted Ask is still being decided) |
| `IV1AnySecret` (MI18, IV-1 off: a used secret admits again) | `View <- ViewAnyTicket` | `AddJustified` (Redeem, 7) |
| `IV1MemberKeeps` (MI20, IV-2 before 2026-11-29: a member's Welcome « without touching tickets »; SHEET-MU) | `MemberSpends <- Off` | `ServedSpent` (Reinvite, 11: `j` signed in, its Welcome lost, `j` re-invited, its retry presents the re-invitation and gets the Welcome, the ticket stays open and fills the table) |
| `IV1WitnessLostWelcome` (witness) | — | `NoLostWelcome`: a Welcome to `j` is lost after the host signed (L1 is not vacuous) |
| `IV1WitnessRecovered` (witness) | — | `NoRecovered`: `j` joins after a lost Welcome (Redeem) |
| `IV1WitnessRecoveredAsk` (witness) | — | `NoRecovered`: the same for Ask |
| `IV1WitnessConcurrent` (witness) | — | `NoConcurrent`: `j`'s and `x`'s Redeems are read at once (the lock decides) |
| `IV1WitnessReplayRefused` (witness) | — | `NoReplayRefused`: `x` replays the consumed secret and is refused Invalid |
| `IV1WitnessDeclined` (witness) | — | `NoDeclined`: nobody accepts and `j` reads Declined (S6 is not vacuous) |
| `IV1WitnessSpared` (witness) | — | `NoSpared`: the host's window ends while `j`'s exchange is under way |
| `IV1WitnessFailedKept` (witness) | — | `NoFailedKept`: the signature fails, `j` reads Failed and the ticket stays outstanding |
| `IV1WitnessMemberServed` (witness) | — | `NoMemberServed`: a member presents an open re-invitation and its Welcome spends it (Reinvite, 11: the case MI20 breaks is reached) |
| `IV1WitnessInviteAfterSpend` (witness) | — | `NoInviteAfterSpend`: with the table full, a member's Welcome spends the open ticket and a person invites again (Reinvite, 12: the place is given back) |

The model found two defects of the first draft of the rules, both now rules of IV-3. First, an older Redeem handler
whose stream died could sign after the joiner's retry had been refused Failed. That left a member that believes it
was refused, so a newer request now supersedes an older undecided one (MI16). Second, the joiner could give up while
the host was still deciding an accepted Ask, so the decision is now bounded by `D_dec` (MI17).

Thirty-two runs (`INKWELL_TLA_ONLY='^IV1'`): 2 sound, 20 mutants, 10 witnesses, 84 s (TLA shard 2/3).

**Re-formalized 2026-11-29 (SHEET-MU).** The rule « a member's request changes nothing, without touching tickets »
passed every run above, yet a member re-invited 16 times within 15 min filled the host's table of 16 open tickets and
the host could no longer invite anyone (e2e SHEET-MU, the IV1 candidate run). The model had one ticket and no member
presenting an open one, so IV-2's member path never met an open ticket. IV-2 now spends the open ticket a member's
Welcome answers (spec §8.2.1); the model gained the re-invitations, `ServedSpent` (S9), MI20 (the old rule), MI21 and
two witnesses. Thirty-seven runs: 3 sound, 22 mutants, 12 witnesses, 101 s here without the cache (2026-11-29,
`heavy.sh`), about 3 min hosted at CI2's ratio of 1.8, so TLA shard 2/3's cold peak stays about 19.5 min of its 45.

**A member's Ask at the admission lock (2026-12-23, block MB2).** The code decides a member's Ask under the admission
lock, where a newer request of the device supersedes it (`Host.ask`, `Host.lock`), but the model answered it in the
step that read it. It now takes the Redeem's path (`Enqueue`, `HostCommit`), checked by `SupersededSilent` (S13) and
MI22. S13's two ghosts add no state to a sound run. Counts before and after (exhaustive, no error, liveness included,
2 workers): `IV1Ask` 25,029 states, 6,986 distinct, depth 22, then 26,191, 7,506, depth 23, 5 s; `IV1PQAsk` 406,228,
129,016, depth 29, then 458,488, 152,424, depth 30, about 1 min. Unchanged: `IV1Redeem` 45,931, 16,821 distinct;
`IV1Reinvite` 62,087, 20,757; `IV1PQRedeem` 345,655, 124,216; `IV1PQByz` 4,038, 1,313. Not covered: two Asks of one
member on streams both alive (`j` sends one request at a time and `x` is never admitted by Ask), so MI22's superseded
Ask has a dead stream and S13 judges the host's decision, not bytes read by the device; the live case is proved
in Go by `TestMB1_1SupersededAskNotCharged` (mutant F1).

(Review C1's size bound on the 1.0.0 Welcome, and the room it needed, left the model with PQ1d2c2b.)

Not covered: Hello (no state; served only while visible: `AskReason`), the reason of a Refused (one `declined` reply
for IV-4's three causes: `AskReason` separates them), the person-ticket's check (the joiner's verification, `protocol/invite` tests), the
rate rule IV-8 (a time bound, Go tests), a stranger presenting a re-invitation (a second ticket admitting a second
device is IV-1's ordinary case; `x` holds the first ticket's text only; a served ticket refused to another device is
`TestMemberRedeemSpendsTicket`), more than one open ticket at once (`MaxOpen` = 1: the bound's 16 places behave
alike), a re-invited member's new join after it joined (its retry within the same join reaches the same decision), the
Byzantine host (the joiner's verification of the chain, §8.2, and `protocol/trust`).

### Post-quantum lobby (block PQ1d2b, spec §8.3, §8.8.3, §8.9, §4.11.7; 2026-12-06)

The same module, with `PQ = TRUE` (constants `MaxMitm`, `WLen`, `HostByz`; `PQ = FALSE`, `MaxMitm = 0`, `WLen = 0`,
`HostByz = FALSE` is the model above, state for state: `IV1Redeem`, `IV1Ask` and `IV1Reinvite` kept their counts).

- **Keys.** Every device proves its ML-DSA-65 key on each link (§8.8): `j` holds `kj`, `x` holds `kx`. The host sees,
  for each request, the key proven on its link (`pk`) and the request's key field (`rk`); `x` may name `j`'s public key.
- **The quantum relay `q`.** It forges any Ed25519 identity but holds only `kq`. Up to `MaxMitm` times (never fair) it
  intercepts `j`'s connection to the host (at the start or at a reconnection): it shows the host's identity to `j` and
  `j`'s to the host, proves `kq` on both legs, forwards `j`'s request with the key field kept or swapped to `kq`, and
  relays the reply. Once `j` is a member under `kj`, the host's own link check (§8.8.3 rule 3) refuses `q`'s leg. A
  connection through `q` ends with its request (IV-5's retry reconnects), so an interception costs one attempt, as a
  circuit loss does; holding `j`'s leg open to fail every retry is the denial of service of any on-path adversary,
  outside the liveness properties.
- **The rules.** The Redeem joiner accepts the host's link only under the pinned key (`PinCheck`; `JPinRefuse` closes a
  link through `q`). The Ask flow has no ticket: a person accepts `j` only if the fingerprint over (identity, key
  proven on the waiting Ask's link) matches `j`'s (`FPMatch`). The host serves a request only if its key field is the
  link's proven key and, for a member, that key is its bound key; otherwise the stream is reset and nothing changes
  (`KeyOK`); an Add carries the proven key (`BindKey`).
- **The Welcome stream.** A Welcome to `j` is `WLen` objects read one by one (`JRecv` starts, `JReadObj`, `JFinish`). An
  honest host streams its list; with `HostByz` the host chooses, per Welcome, the first refused object (or none), the
  key of `j`'s Add in it, and where it stops. `j` stops at the first refused object (`AbortOnRefused`: the request ends,
  no retry), keeps the list only if its Add carries `kj` (`OwnKeyChecked`), and cuts a stream that stops
  (`ObjectDeadline`: `JStall`, a transport failure, so IV-5 retries). Weak fairness on these steps of `j`; none on `q`
  or on the Byzantine host's choices.

Abstracted, with the reason: the content of the objects (one refused index and one key stand for every §4.11.3 verdict,
which `lobby2.json` and `protocol/trust` check byte for byte); time (the per-object deadline and the total bound are
order: a stopped stream is cut, a flowing one is not; their values are `lobby2.json`'s `lobby_welcome_timing` cases);
IV-8's byte budget (a time and byte rule, `lobby2.json`'s `lobby_welcome_budget` scripts); the fingerprint's words (a
match is equality of the proven key); a Byzantine host together with `q` (`IV1PQByz` checks the joiner's own checks
alone, with no relay and no `x`).

| Property | Meaning |
|---|---|
| `NoMisbinding` (S10, §8.3, §8.9.2, §8.9.6) | `j`'s Add in the host's list carries `kj`, whatever `q` does: `j` is never admitted under the relay's key |
| `BindsProvenKey` (S11, §8.8.3 rule 3, §8.9.2) | every Add carries the key proven on the link its request came on, never a key field alone |
| `JoinVerified` (S12, §4.11.7, §8.9.3) | `j` joins only on a Welcome whose every object it verified and whose Add of `j` carries `kj`, whatever the host streams |

| Configuration | Run | What it covers | Result (TLC 1.8.0, 2 workers, 2026-12-06, `heavy.sh`) |
|---|---|---|---|
| `InvitationPQRedeem.cfg` | `IV1PQRedeem` | Redeem; `q` intercepts once; `x` holds the ticket and may name `kj`; 2 streams each; one circuit loss, one restart, one signature failure; `MaxTries` 4; Welcome of 2 objects; S1-S13, L1-L3 | **exhaustive, no error**: 345,655 states, 124,216 distinct, depth 26, liveness included, 40 s |
| `InvitationPQAsk.cfg` | `IV1PQAsk` | Ask; the same, `x` asks too | **exhaustive, no error**: 458,488 states, 152,424 distinct, depth 30, liveness included, about 1 min (2026-12-23, MB2) |
| `InvitationPQByz.cfg` | `IV1PQByz` | Redeem; the host streams any Welcome (refused object anywhere, `j`'s Add under `kq`, a stop); no `q`, no `x`; `MaxTries` 2; S12, L2 | **exhaustive, no error**: 4,038 states, 1,313 distinct, depth 17, liveness included, 0 s |

The first draft of the rules failed `IV1PQAsk` (two-stream configuration) on `NoGhost`: a link proven under `kq` before
`j`'s admission carried `j`'s retry after it, and a key mismatch answered `Invalid` ended the request of a device the
host had just signed in. Two rules of §8.9.2 came from it: a member is served only on a link proven under its bound key,
and a key mismatch resets the stream (an IV-5 retry, on a new connection that the host's link check now judges against
`kj`) instead of answering `Invalid`.

| Mutant (mutants/InvitationMutants.tla) | Config | Anchor (config line) | Broken rule | Caught by (trace length) |
|---|---|---|---|---|
| `IV1PQPinUnchecked` (MP1) | PQRedeem | `PinCheck <- Off` | §8.3: the joiner accepts the host's link under any key | `NoMisbinding` (4: `q` forwards the Redeem with `kq`, coherent with its own proof; the host binds `kq`) |
| `IV1PQFingerprintEdOnly` (MP2, the joiner's key swapped by a relay) | PQAsk | `FPMatch <- FPEdOnly` | §8.9.6: the fingerprint compared aloud covers the identity alone | `NoMisbinding` (5: `q` swaps `j`'s key in the Ask, the words match, a person accepts) |
| `IV1PQBindRequestKey` (MP3) | PQRedeem | `KeyOK <- AnyKey`, `BindKey <- RequestKey` | §8.9.2: the Add takes the request's key field, unchecked against the link | `BindsProvenKey` (4: `x` names `kj` and is bound to it) |
| `IV1PQAcceptAfterRefused` (MW1) | PQByz | `AbortOnRefused <- Off` | §8.9.3: the joiner reads on past a refused object | `JoinVerified` (8) |
| `IV1PQOwnKeyUnchecked` (MW2) | PQByz | `OwnKeyChecked <- Off` | §8.9.3: the joiner keeps a list whose Add of it carries another key | `JoinVerified` (8) |
| `IV1PQNoObjectDeadline` (MW3) | PQByz | `ObjectDeadline <- Off` | §8.9.5: no per-object deadline | `JoinEnds` (8: a stopped stream holds the joiner for ever) |
| `IV1PQWitnessPinRefused` (witness) | PQRedeem | — | `NoPinRefusedJoin`: `j`'s connection was intercepted, the pin refused it, and `j` joined on a direct one | violated, 10 |
| `IV1PQWitnessMitmDeclined` (witness) | PQAsk | — | `NoMitmDeclined`: `q`'s Ask under `j`'s identity is declined (fingerprints differ) | violated, 6 |
| `IV1PQWitnessKeyReset` (witness) | PQRedeem | — | `NoKeyReset`: the host resets a request for its key | violated, 4 |
| `IV1PQWitnessAbort` (witness) | PQByz | — | `NoAbort`: `j` stops a Welcome at a refused object | violated, 6 |
| `IV1PQWitnessBadKey` (witness) | PQByz | — | `NoBadKey`: `j` refuses a Welcome whose Add of it carries another key | violated, 8 |
| `IV1PQWitnessStallCut` (witness) | PQByz | — | `NoStallCut`: `j` cuts a Welcome that stopped | violated, 6 |

Equivalent in the model, kept as a rule: the key-field check alone (`KeyOK` reduced to the member condition) with the
Add still taking the proven key, since what is bound is the proven key either way; the check makes the joiner's
statement and its link agree, so that a request carried by another connection than the one that proved the key (a
transport defect) is refused instead of bound. Not covered by this model: the person's own fingerprint words and their
collision bound (`internal/identity`), the joiner's ticket parsing (`lobby2.json`, `ticket_v2`), and a quantum adversary
that holds the ticket's text (it is a bearer token, §8.3: it joins as a device of its own, under whatever identity it
shows, residual of §8.9.6).

Forty-eight runs of the Invitation family (6 sound, 26 mutants, 16 witnesses; `INKWELL_TLA_ONLY='^IV1'` also selects `IV1Code*`, `IV1PQLink*` and `IV1PQMember*`, 101 runs in all);
the three PQ sound runs add about 90 s here, so TLA shard 2/3's cold peak stays near 22 min of its 45.

## AskReason (block PQ1d2c4c, spec §8.2.2 IV-4 and the decline memory, §20.7, §8.9.1, §18: an Ask's joiner reads the host's cause)

Model: [AskReason.tla](AskReason.tla); plan [2026-12-08-pq1d2c4c-lobby-name-and-reason.md](../../plans/2026-12-08-pq1d2c4c-lobby-name-and-reason.md);
drafts `docs/plans/drafts/pq1d2c4c/` (`vectors.md`, `tests-and-mutants.md`). Until this block a person's refusal,
`T_ask` and the window's end all answered `2 Declined`, so a joiner whose host was away read a refusal. Now a person's
refusal answers `2 Declined`, `T_ask` and the window's end answer `6 NoAnswer`, the stream's end answers nothing, and
the decline memory keeps and replays the reason it answered. A module of its own, not `Invitation.tla`: the reason is
independent of tickets, signatures, keys and the Welcome stream, and it needs what `Invitation` lacks (the decline
memory with its bound, a window that opens again, Hello). `Invitation` keeps one `declined` reply for IV-4's three
causes, an abstraction this model refines.

- **The joiner `j`, honest.** One Ask at a time (`JSend`); it reads one reply (`JRecv`: a Welcome joins it, a Refused
  ends the request, IV-5); a stream that fails without a reply is sent again (`JLost`, then `JSend`) within
  `MaxTries`; with no attempt left it stops (`JGiveUp`). Its stream may be lost `MaxLoss` times with the reply in
  flight (`Drop("j")`): the lost-answer case that the memory serves.
- **The stranger `x`.** It asks or says Hello up to `MaxXReq` times (`XSend`), reads its reply (`XRead`) and drops its
  stream at will (`Drop("x")`); never fair. Its judgements fill the memory (eviction at `Cap`).
- **The host.** It reads a request (`HostRecv`): Hello only while visible; a member's Ask gets the Welcome (IV-2); a
  stranger's Ask, while visible, gets the remembered reason at once if the memory holds the device, else waits for a
  person; outside the window a stranger's stream is reset with no reply. A waiting Ask ends by a person (`HostAnswer`:
  accepts `j` only, refuses anyone), by `T_ask` (`AskTimer`), by the window's end (`WindowEnd`, then each handler's
  `WindowReply`, as the code's handlers each read `EndWindow`), or by its stream's end (`Drop`: withdrawn, no reply).
  Each end writes its reply and updates the memory in one step (`EndAsk`, `Remember`).
- **The memory.** A sequence of `<<device, reason>>`, oldest first, at most `Cap` entries (64 in the spec): a new
  judgement replaces the device's entry and, at `Cap`, forgets the oldest (`Put`, a rule; `Evicted`, the spec's
  order, is a ghost no mutant overrides). `MemExpire` forgets a device at any
  moment (`T_ask` after its judgement; never fair: forgetting earlier than the spec only adds behaviours).
- **Ghosts.** Each reply carries the cause it comes from (`rep[d].c`) and whether it is a replay (`rep[d].r`);
  `judged` is each device's last judgement (a person's refusal or `T_ask`, the spec's definition, set whatever the
  memory does); `fresh` the judged devices the host has not forgotten (by expiry or eviction); `jread` the reply `j`
  read. The spec's table `Expected(c)` is fixed and never overridden: the properties read it, the rules use
  `ReasonOf(c)`.

Time is abstracted by order: `T_ask`, the window's end, its reopening (`WindowOpen`, `MaxOpens` times, never fair) and
the memory's expiry happen at any moment. Fairness: weak fairness on `j`'s actions, the host's handlers, `T_ask` and
the window's end; none on a person's answer, `x`, the losses, a new window and the memory's expiry.

Rule operators (overridden by the mutants): `ReasonOf(c)`, `Kept(c)`, `Replayed(k)`, `Put(m, d, k)`, `ReplayNeedsWindow`,
`HelloNeedsWindow`, `AskTimerOn`, `WindowAnswers`, `GiveUpOK`.

| Property | Meaning |
|---|---|
| `ReasonIsCause` (R1, §8.2.2 IV-4, §20.7) | the reason a Refused carries is that of the host's cause (refusal: Declined; `T_ask`, the window's end: NoAnswer), and the reason `j` reads is that of the cause its reply came from |
| `ReplayIsJudgement` (R2, §8.2.2 decline memory) | an answer given from the memory replays a judgement of that device (a person's refusal or `T_ask`), never the window's end, a stream's end or nothing |
| `MemoryIsLastJudgement` (R3, §8.2.2 decline memory) | the memory holds, for each device it keeps, the reason of that device's last judgement |
| `UnansweredReadsNoAnswer` (R4, §8.2.2 IV-4; the plan's « Léa ») | with no loss, an Ask the host registered and no person answered ends, for `j`, with NoAnswer: never a refusal, never « connexion perdue » |
| `NoReask` (R5, §8.2.2 decline memory) | a device judged less than `T_ask` ago is not put to the people again, unless the memory forgot it to make room |
| `NothingOutsideWindow` (R6, §8.2, §8.9.1, §18) | a stranger gets nothing, Hello (with the name) or a remembered answer, while the window is closed |
| `OldestForgottenFirst` (R7, §8.2.2 decline memory: « les plus anciens oubliés d'abord ») | the memory holds exactly the devices judged and not forgotten, a device being forgotten by its expiry or, to make room, the oldest first (`Evicted`): a full memory never keeps an older judgement in place of a newer one |
| `AskEnds` (L1, IV-4) | every Ask ends |
| `JoinEnds` (L2, IV-5) | `j`'s request ends |

`TypeOK` (the memory's bound, one entry per device) is checked in every sound run.

| Configuration | Run | What it covers | Result (TLC 1.8.0, 2 workers, 2026-12-08, `heavy.sh`) |
|---|---|---|---|
| `AskReason.cfg` | `AskReason` | `j` and `x`; `Cap` 2 (no eviction); one loss of `j`'s stream; `MaxTries` 3; the window opens again once; `x` sends 2 requests; R1-R7, L1-L2 | **exhaustive, no error**: 180,435 states, 40,644 distinct, depth 27, liveness included, 28 s |
| `AskReasonEvict.cfg` | `AskReasonEvict` | the same with `Cap` 1: a judgement of `x` forgets `j` | **exhaustive, no error**: 195,519 states, 47,624 distinct, depth 27, liveness included, 29 s |

| Mutant (mutants/AskReasonMutants.tla) | Config | Anchor (config line) | Broken rule | Caught by (trace length) |
|---|---|---|---|---|
| `AskReasonExpiryDeclined` (MR1, plan: « expiry answers Declined ») | AskReason | `ReasonOf <- ReasonExpiryDeclined` | §8.2.2: `T_ask` answers Declined | `ReasonIsCause` (5) |
| `AskReasonRefuseNoAnswer` (MR2, plan: « refusal answers NoAnswer ») | AskReason | `ReasonOf <- ReasonRefuseNoAnswer` | §8.2.2: a person's refusal answers NoAnswer | `ReasonIsCause` (4) |
| `AskReasonWindowDeclined` (MR3) | AskReason | `ReasonOf <- ReasonWindowDeclined` | §8.2.2: the window's end answers Declined | `UnansweredReadsNoAnswer` (6) |
| `AskReasonAllDeclined` (MR4, today's `decide.go`) | AskReason | `ReasonOf <- ReasonAllDeclined` | §8.2.2 before this block: every end answers Declined | `UnansweredReadsNoAnswer` (5) |
| `AskReasonReplaySwapped` (MR5, plan: « memory replays the other reason ») | AskReason | `Replayed <- ReplaySwapped` | §8.2.2: the memory answers the other reason | `ReasonIsCause` (7) |
| `AskReasonReplayDeclined` (MR6, today's `addAsk`) | AskReason | `Replayed <- ReplayDeclined` | §8.2.2: the memory always answers Declined | `ReasonIsCause` (7) |
| `AskReasonWindowKept` (MR7, plan: « window end remembered ») | AskReason | `Kept <- KeptWithWindow` | §8.2.2: the window's end is remembered | `ReplayIsJudgement` (9: `x`'s Ask ends with the window, which opens again, and `x`'s next Ask is answered NoAnswer at once) |
| `AskReasonStreamKept` (MR8) | AskReason | `Kept <- KeptWithStream` | §8.2.2: a stream's end is remembered | `MemoryIsLastJudgement` (4) |
| `AskReasonTimeoutForgotten` (MR9) | AskReason | `Kept <- KeptRefuseOnly` | §8.2.2: `T_ask` is not remembered, a lost NoAnswer asks the people again | `NoReask` (8) |
| `AskReasonEvictNewest` (MR14, review finding 8) | AskReasonEvict | `Put <- PutNewestForgotten` | §8.2.2 « les plus anciens oubliés d'abord »: a full memory forgets the newest judgement (the one just made) and keeps the oldest | `OldestForgottenFirst` (7: a person refuses `j`, then `x`; the memory keeps `j` and forgets `x`) |
| `AskReasonReplayHidden` (MR10) | AskReason | `ReplayNeedsWindow <- Off` | §8.2: the memory answers a stranger outside the window | `NothingOutsideWindow` (8) |
| `AskReasonHelloHidden` (MR11) | AskReason | `HelloNeedsWindow <- Off` | §8.2, §18: Hello, with the name, answered outside the window | `NothingOutsideWindow` (4) |
| `AskReasonNoAskEnd` (MR12, as `IV1NoAskEnd`) | AskReason | `AskTimerOn <- Off`, `WindowAnswers <- Off` | IV-4: no `T_ask`, the window keeps its requests | `AskEnds` (11) |
| `AskReasonNoGiveUp` (MR13) | AskReason | `GiveUpOK <- Off` | IV-5: a joiner with no attempt left never stops | `JoinEnds` (12) |
| `AskReasonWitnessReplayNoAnswer` (witness) | AskReason | — | `NoReplayNoAnswer`: `j`'s NoAnswer is lost with its stream, its retry reads NoAnswer from the memory | violated, 9 |
| `AskReasonWitnessReplayDeclined` (witness) | AskReason | — | `NoReplayDeclined`: the same for a person's refusal | violated, 9 |
| `AskReasonWitnessAskAfterWindow` (witness) | AskReason | — | `NoAskAfterWindow`: an Ask ended by the window waits for the people in the next one | violated, 9 |
| `AskReasonWitnessEvict` (witness) | AskReasonEvict | — | `NoEvict`: the memory forgets a device to make room | violated, 7 |
| `AskReasonWitnessAskAfterEvict` (witness) | AskReasonEvict | — | `NoAskAfterEvict`: `j`, forgotten to make room, is put to the people again (R5's exception is reached) | violated, 11 |

Twenty-one runs (`INKWELL_TLA_ONLY='^AskReason'`): 2 sound, 14 mutants, 5 witnesses, TLA shard 2/3; with the five
`IV1` runs of the gate's selector, 53 s without the cache (2026-12-08, 4 workers, `heavy.sh`). With two devices and
`Cap` 1, evicting the newest entry other than the judged device's is the oldest one, so MR14 drops the judgement just
made: the newest-first eviction this state space can tell apart.

Abstracted, with the reason: Busy (a second Ask of a device that waits, IV-3; `Invitation` covers it); the Welcome,
signatures and keys (`Invitation`); the host's restart, which empties the memory (in memory only: after it, a retry
waits for the people again, the case of an expiry); the order of the memory's expiries (any device may be forgotten
first, which only adds behaviours); the values of `T_ask` (120 s), of the memory's span (`T_ask`) and bound (64): the
`lobby_decide` cases and Go tests (`docs/plans/drafts/pq1d2c4c/`) fix them; the joiner's text for each reason (the
webview's catalogs, Vitest and the walkthrough).

## AskName (block PQ1d2c4d, spec §8.9.1 Hello, §8.9.6 Confidentialité, §18: every Hello carries the name chosen when it is written)

Model: [AskName.tla](AskName.tla); plan [2026-12-10-pq1d2c4d-ask-ux.md](../../plans/2026-12-10-pq1d2c4d-ask-ux.md);
drafts `docs/plans/drafts/pq1d2c4d/`. Until this block the host took the name when the window « visible » opened and
served it to the window's end (UX-ASK-7: a name chosen while visible reached nobody before the next window, and a name
cleared while visible stayed on the LAN for up to 10 min). Now every Hello carries the name chosen when the host writes
it, a change of name neither opens nor extends the window, and nothing is served outside it. A module of its own, not
`AskReason.tla`: the name is independent of the reason and of the decline memory, and needs what `AskReason` lacks
(the window's length in ticks, the person's changes of name, the joiner's row). `AskReason`'s Hello carries no name.

- **The person and time.** `Open` (at most `MaxOpens`): the host takes the name chosen now. `Close` (the person) and
  `Expire` (its `W` ticks are over, `Tick`) end the window and clear the host's name. `Rename(n)` (at most
  `MaxRenames`): while open, the host serves `n` from the next Hello and the window's end does not move; while closed,
  nothing changes on the host. None of these is fair: the window may stay open as long as a behaviour needs.
- **The joiner `j`.** It searches again and again (`JSend`, one Hello per search, as `Session.Nearby`); the host
  writes Hello with the name it holds while visible, else resets the stream (`HostHello`); `j`'s row shows the name of
  the last Hello read, no row after a reset (`JRead`). Weakly fair.
- **Ghosts.** `epoch` counts changes of name and stamps each Hello; `openE` is the epoch at the window's opening (a
  Hello of a later epoch follows a change made while open); `opened` says the window open now was opened by `Open`;
  `elapsed` counts ticks since then; `leak` and `stale` record a Hello written while closed, or with a name other than
  the one chosen at that moment. A Hello written before a change and read after it is not stale: `CurrentName` judges
  the name when the Hello is written (§8.9.1: « un Hello déjà écrit garde le nom qu'il porte »).

Rule operators (overridden by the mutants): `RenameServes`, `RenameKeepsWindow`, `RenameMayOpen`, `HelloNeedsWindow`,
`JoinerUpdates`.

| Property | Meaning |
|---|---|
| `NothingOutsideWindow` (N1, §8.2, §8.9.1, §8.9.6, §18) | no Hello, so no name, is written while the window is closed |
| `CurrentName` (N2, §8.9.1) | every Hello carries the name chosen when it is written: a new name from the next Hello, a cleared name no longer |
| `WindowNotExtended` (N3, §8.9.1) | a change of name never moves the window's end: it ends `W` ticks after the person opened it |
| `OpenOnlyByPerson` (N4, §8.9.6, §18: « la fenêtre qu'elle a ouverte ») | the window is open only because the person opened it |
| `JoinerSeesName` (L1, §8.9.1, UX-ASK-7) | while the window stays open and the name stays the same, a joiner that searches again ends up showing that name |

`TypeOK` is checked in the sound run.

| Configuration | Run | What it covers | Result (TLC 1.8.0, 4 workers, 2026-12-10, `heavy.sh`) |
|---|---|---|---|
| `AskName.cfg` | `AskName` | three names (none, A, B), `W` 2, two openings, two changes of name, the joiner searching; N1-N4, L1 | **exhaustive, no error**: 5,400 states, 1,728 distinct, depth 15, liveness included, 1 s |

| Mutant (mutants/AskNameMutants.tla) | Config | Anchor (config line) | Broken rule | Caught by (trace length) |
|---|---|---|---|---|
| `AskNameNameAtOpening` (MN1, the rule of PQ1d2c4c) | AskName | `RenameServes <- Off` | §8.9.1: the name taken when the window opens, served to its end | `CurrentName` (5) |
| `AskNameRenameRestarts` (MN2) | AskName | `RenameKeepsWindow <- Off` | §8.9.1: the new name given by reopening the window (`SetVisible(true, name)` restarts its ten minutes) | `WindowNotExtended` (4) |
| `AskNameRenameOpens` (MN3) | AskName | `RenameMayOpen <- On` | §8.9.6: the same pitfall while closed: a change of name opens a window nobody opened | `OpenOnlyByPerson` (2) |
| `AskNameHelloHidden` (MN4, as `AskReasonHelloHidden`) | AskName | `HelloNeedsWindow <- Off` | §8.9.1, §18: Hello, with the name, answered outside the window | `NothingOutsideWindow` (3) |
| `AskNameJoinerKeepsFirst` (MN5) | AskName | `JoinerUpdates <- Off` | §8.9.1: the joiner's row keeps the first name it read | `JoinerSeesName` (12, a lasso) |
| `AskNameWitnessRenameShown` (witness) | AskName | — | `NoRenameShown`: a name chosen while visible reaches the joiner's row in the same window | violated, 6 |
| `AskNameWitnessClearShown` (witness) | AskName | — | `NoClearShown`: a name cleared while visible, the joiner's next search shows the machine | violated, 6 |
| `AskNameWitnessStaleInFlight` (witness) | AskName | — | `NoStaleInFlight`: a Hello written before a change of name is read after it (allowed) | violated, 5 |

Nine runs (`INKWELL_TLA_ONLY='^AskName'`): 1 sound, 5 mutants, 3 witnesses, TLA shard 6/6. Abstracted, with the
reason: the window's ten minutes and the clock (`W` ticks; the gate's Go tests fix the values with the fake clock);
the cleaning of a name (§8.9.1, vectors `lobby_reply_v2` and `TestCleanNameRule`); the Ask, the reason and the decline
memory (`AskReason`); the person's words (`AskMutual`); the path from the application's name field to the host (one
atomic step here; the webview gives every change to Go, `S10n` in the drafts). Liveness is checked with no fairness on
time, so behaviours where the window stays open exist; its end is the safety properties' business.

## AskMutual (block PQ1d2c6, spec §8.9.6 AV-1 to AV-4 and §8.9.3 step 8: the joiner of an Ask verifies the host before it sends anything)

Model: [AskMutual.tla](AskMutual.tla); plan [2026-12-09-pq1d2c6-mutual-words.md](../../plans/2026-12-09-pq1d2c6-mutual-words.md);
drafts `docs/plans/drafts/pq1d2c6/` (`vectors.md`, `tests-and-mutants.md`). Until this block only the host's person
compared four words (the joiner's, proven on the link, §8.9.2): nothing proved the host to the joiner, and a
look-alike on the LAN answering Hello with the host's title and name could admit the joiner into a project of its own
(owner's decision 2026-12-07, W104). Now the person enters the four words the host's screen shows, and the joiner
writes its Ask on a connection only if that connection's identity and proven key have those words. A module of its
own, not `Invitation.tla`: the question is the order of the joiner's comparison against the connection that carries
the Ask, under adversaries `Invitation` does not have (a look-alike with its own identity, a forger answering under
the host's identity on a retry); `Invitation` keeps the host's side (`FPMatch`, `NoMisbinding`), restated here in one
action (`HostAdmit`) so that both directions are in one property (`MutualAdmission`).

- **Devices.** The host `H` (`IH`, `KH`), the joiner `J` (`IJ`, `KJ`), a look-alike `F` (its own `IF`, `KF`), a
  quantum forger `Q` that presents `IH` (or `IJ` to the host) under its own `KQ`. A connection is the identity TLS
  authenticated and the key proven on it (§8.8.3), as the joiner sees them, plus its true end (`ep`, a ghost).
- **The person** (`Choose`) picks a row (a Hello from any device present: the rows look alike) and enters the words the
  host's screen shows, or mistypes them (`Typo`).
- **The joiner.** `Connect` reaches the row's identity (whoever answers it); `Check` compares the words of that
  connection's identity and proven key with the entry and writes the Ask only on a match, else stops; after a loss
  (`Lose`, never fair) it tries again within `MaxTries`, comparing again; `Welcome` keeps a list only if it binds the
  host's identity to the compared key (step 8, on the ghost `ckey`: the key compared on the current attempt); an
  adversary that withholds its answer is cut (`Cut`).
- **No interval between the comparison and the write.** A connection is a constant record: its identity is the
  Ed25519 key its TLS 1.3 handshake authenticated (TLS 1.3 has no renegotiation, RFC 8446 §4.1.2; the libp2p TLS
  handshake binds the peer id to the certificate), and its proven key is set once, when its link proof ends (§8.8.3).
  The Ask is written on a stream of the connection compared (`WriteConn`), so the only way the key written to can
  differ from the key compared is a write on another connection under the same identity: mutant MA10.
- **The host.** It reads `J`'s request when `J` wrote it on a connection to `H`, and any adversary's (`AdvAsk`: its own
  identity, or `IJ` forged under `KQ`); its person admits a request only on the words `J`'s screen shows (`HostAdmit`).
  With `HByz` the host whose words matched may serve a list binding `IH` to any key.

Words are injective (`<<id, key>>`): a 44-bit collision is §8.9.6's residual. Fairness: weak fairness on the person's
choice, the joiner's steps, the host's admission, the Welcome, the cut and the give-up; none on losses and adversaries.

Rule operators (overridden by the mutants): `Words`, `CheckOn`, `StopOnMismatch`, `RecheckOnRetry`, `WriteFirst`,
`Step8On`, `HostCompares`, `WordsConn(c, h)`, `KeyUsed(c)`, `WriteConn(c)`.

| Property | Meaning |
|---|---|
| `AskOnlyToHost` (AV-1) | the joiner's Ask (its name and key) is written only on connections whose true end is the host |
| `MismatchWritesNothing` (AV-1) | an entry that is not the host's words writes nothing, on any connection |
| `KeptFromHost` (AV-1, AV-3) | a kept list was served by the host, after the person entered its words |
| `KeptBindsCompared` (§8.9.3 step 8) | the kept list binds the host's identity to `ckey`, the key whose words were compared on the attempt that led to the Welcome (the spec's rule itself, and the key `Receive` checks since review round 2; its first form, « the current connection's key », passed MA10: 1,140 distinct states, no error) |
| `HostAdmitsJoinerOnly` (§8.9.6, host's side) | the host admits only `J`, under its own key, whatever the adversaries ask |
| `MutualAdmission` (both ways) | a kept list means the host admitted `J` on `J`'s words and `J` verified the host |
| `JoinEnds` (IV-5) | every Ask ends, kept or stopped |
| `HonestJoins` (honest configuration) | without adversary or typo, the joiner joins: the checks never stop an honest Ask |

| Configuration | Run | What it covers | Result (TLC 1.8.0, 2 workers, 2026-12-09, `heavy.sh`) |
|---|---|---|---|
| `AskMutual.cfg` | `AskMutual` | `F` and `Q`, typos, `HByz`, `MaxTries` 4 (= `RetryAttempts`), `MaxLoss` 3; all safety properties, `JoinEnds` | **exhaustive, no error**: 1,021 states, 420 distinct, depth 17, liveness included, < 1 s |
| `AskMutualHonest.cfg` | `AskMutualHonest` | no adversary, no typo, honest host, `MaxTries` 4, up to three losses; `JoinEnds`, `HonestJoins` | **exhaustive, no error**: 36 states, 27 distinct, depth 15, liveness included, < 1 s |

| Mutant (mutants/AskMutualMutants.tla) | Anchor (config line) | Broken rule | Caught by (trace length) |
|---|---|---|---|
| `AskMutualNoCheck` (MA1, plan: « joiner admitted without comparing ») | `CheckOn <- Off` | AV-1: no comparison | `AskOnlyToHost` (4: the look-alike's row, its connection, the Ask written) |
| `AskMutualClaimedKey` (MA2, plan: « words derived from an unproved key ») | `KeyUsed <- KeyClaimed` | AV-1: the words of a key a message claims | `AskOnlyToHost` (4) |
| `AskMutualHelloWords` (MA3, plan: « host's words from Hello ») | `WordsConn <- WordsOfHello` | AV-1: the words of the Hello's connection, not the Ask's | `AskOnlyToHost` (4: Hello from `H`, the Ask's connection answered by `Q`) |
| `AskMutualNoStop` (MA4, plan: « mismatch not stopping ») | `StopOnMismatch <- Off` | AV-1: a mismatch goes on | `MismatchWritesNothing` (4) |
| `AskMutualNoRecheck` (MA5) | `RecheckOnRetry <- Off` | AV-1: only the first attempt compares | `AskOnlyToHost` (7: the host's connection matched, was lost, the retry reached `Q`) |
| `AskMutualNoStep8` (MA6) | `Step8On <- Off` | §8.9.3 step 8 absent | `KeptBindsCompared` (6) |
| `AskMutualIdOnly` (MA7) | `Words <- WordsIdOnly` | §8.9.6: words on the identity alone | `AskOnlyToHost` (4: `Q` under `IH`) |
| `AskMutualHostNoCompare` (MA8) | `HostCompares <- Off` | §8.9.6: the host's person admits without comparing | `HostAdmitsJoinerOnly` (4) |
| `AskMutualWriteFirst` (MA9) | `WriteFirst <- On` | AV-1: the Ask is written, then the words compared | `AskOnlyToHost` (4) |
| `AskMutualWriteOther` (MA10, review round 1) | `WriteConn <- WriteOther` | AV-1: the words of one connection compared, the Ask written on another under the same identity | `AskOnlyToHost` (4: compared on `H`'s connection, the Ask written on `Q`'s); with step 8 on `ckey` (round 2), `Q`'s list is kept only if it binds `KH`, so `KeptBindsCompared` no longer sees it and `KeptFromHost` does |
| `AskMutualWitnessImpostor` (witness) | — | `NoImpostorReached`: a look-alike or a forger holds the joiner's connection | violated, 3 |
| `AskMutualWitnessRetryForger` (witness) | — | `NoRetryOnForger`: a retry lands on `Q` after the host's attempt, and stops | violated, 7 |
| `AskMutualWitnessStep8` (witness) | — | `NoStep8Stop`: step 8 stops a verified host's list that binds another key | violated, 6 |
| `AskMutualWitnessTypo` (witness) | — | `NoTypoStop`: a mistyped entry stops the Ask | violated, 4 |

Sixteen runs (`INKWELL_TLA_ONLY='^AskMutual'`): 2 sound, 10 mutants, 4 witnesses, TLA shard 2/3, 10 s without the
cache (2026-12-09).

Abstracted, with the reason: the words' derivation (`fingerprint.json`), the entry's parsing (`fingerprint_entry`
vectors) and the comparison's inputs (`lobby_ask_check` vectors); a 44-bit collision (§8.9.6 residual); the Welcome's
own verification (`Invitation`, `JoinVerified`); the host's IV-1 to IV-4 (`Invitation`, `AskReason`); the person
starting again after a stop (a new Ask, the same model from `Init`); what the screens show (Vitest, walkthrough).

## LinkEligibility (block PQ1d2c5, spec §8.8.3 rule 3, §8.9.2 and the proposed §8.8.10: a scoped stream runs only on a connection proven under the key now expected)

Model: [LinkEligibility.tla](LinkEligibility.tla); drafts `docs/plans/drafts/pq1d2c5/` (`spec.md`: rules R-E1 to R-E6,
`vectors.md`, `tests-and-mutants.md`); plan [2026-12-07-pq1d2c-switch.md](../../plans/2026-12-07-pq1d2c-switch.md),
« PQ1d2c5 ». It closes the PQ1d2b residual « a connection made before a pinned join is not re-proven »: libp2p reuses
any open connection to a PeerID (`Swarm.NewStream` takes `bestConnToPeer`, `BasicHost.Connect` returns at once when
connected), and today's code reads the expected key once, at the start of each connection's proof
(`Options.ExpectKey` in `runProof`), so a connection proven while the peer was a stranger, or before a ticket pinned
it, keeps carrying streams after the expectation appeared.

One local node, one peer identity P, connection slots to P: `hd` (H direct), `hr` (H through a circuit), `ar` (the
quantum adversary A through a circuit, presenting P's identity), `rs` (a configured relay server whose PeerID is P's:
its connection needs no proof, §8.8.2, so nothing authenticates its end beyond P's Ed25519 identity, which A forges; it
comes up as `noproof`, R-E6). A proof's key is its real end's
([alloy/LinkProof.als](../alloy/LinkProof.als) `NoImpersonation` is the abstraction this model stands on: a proof
accepted on a connection was made by that connection's real end). The expectation `Req` is the bound key (`bound`,
host side) and the pin (`pin`, joiner side), both when both apply. A proof reads the expectation at its start
(`sp`) and may end after it changed. Streams are `lobby` (a request to a stranger or to a pinned host) and `project`
(sync, bulk, fill: to a member only). A stream the far end opens during the proof is **held** (`held`, `Arrive`)
and judged when it is served (`Serve`); `Deliver` reads a byte from an open stream and sets the ghost `bad` when the
expectation of that moment refuses the stream.

**Requirement the safety properties rest on (R-E3).** `Change` updates the expectation and re-judges P's proven
connections in **one** step: in the code, one lock covers `Node.Expect`, the proven keys and every gate, which reads
the expectation at serve time. Mutant M9 splits the step (`Change` updates, `RunRejudge` closes later, every gate
already reading the new expectation): a stream opened before the change still delivers in between, and
`DeliveredBound` and `StreamBound` fail. Go test `TestRejudgeAtomicWithGates` proves the code keeps the one step.

Rule operators (overridden by the mutants): `Gate` and `InGate` (R-E1, R-E2: every scoped stream, outbound or
inbound, on a proven connection whose own key matches the current expectation), `HeldGate` (R-E2: the same gate
for a held stream when it is served), `SplitRejudge` (R-E3's one step), `KeyOn`
(the key of the connection itself), `KeyOK` (key compared, not PeerID), `Keeps` and `ShutConn` (R-E3: an expectation
change closes every proven connection whose key no longer matches, with its streams, in the same step), `Retrigger`
(R-E4: it owes every kept connection an opening), `SkipProof` (R-E5: every connection proves itself), `AfterProof`
and `Fresh` (the key decides once proven; the plan's literal « reprove » is mutant M7). R-E6 is in `Gate` itself (a
`noproof` connection is not proven) and in `Bound` (a connection without a key is never bound, whatever the
expectation): M15 removes the first; removing it alone would be masked by the second, which Go test
`TestNilProvenKeyNeverBound` and Go mutant M16 keep.

**Refusal for membership (block PQ1d2c5, R-E1 last sentence, §8.7.3 step 2, §8.7.4).** `FarOpen(s)`: H opens a project
stream on a proven `s` whose key passed (`FarOpenable`) while P is not a member here (`bound = None`: the guest of a
cross-project join holds the host's ticket, not its member record, N-11); the local node resets it with the code
`0x494B0001` and keeps `s`. H's reaction is the rule operator `FarRefusalCloses`, `FALSE` (H parks its opening and
closes nothing: the action is a stutter, so the distinct state counts below are unchanged and only « states » grew).
Mutant M18 (`TRUE`, published P-16 before PQ1d2c5: any refusal closes the connection) closes `s` by a `Down(s)` that
`MaxLoss` does not count, and breaks `JoinerServed`: the bound on H's losses had hidden that unbounded
refuse-close-redial loop. The opener's side of the park (what re-arms it) is CloseScope's (L4 `ParkEnds`).

Fairness: weak, on H's redial, on the ends of H's proofs, and on the local node's openings on H's connections; none on
A, on losses (H's bounded by `MaxLoss`), on expectation changes (bounded by `MaxChanges`), nor on the far end's
openings: the local rule must not lean on them.

| Property | Meaning |
|---|---|
| `StreamBound` (S1, R-E1, R-E3, R-E6; the plan's exit proof) | in every state, every scoped stream runs on a proven connection whose own proven key matches the current expectation for P, and a project stream only to a member |
| `HolderExpected` (S2, R-E5) | the real far end of every scoped stream holds the key now expected for P (S1 is what a node can check; S2 is what it is for) |
| `DeliveredBound` (S3, R-E3 « same step ») | no byte is ever delivered from a stream that the expectation in force at that moment refuses (implied by S1, since `Deliver` reads a stream S1 would refuse; it is the observable consequence, and not vacuous: witness `Refusable` reaches its pre-state, M9 breaks it) |
| `HonestServed` (L1, R-E4) | once P stays a member under H's key, H ends up with a project session for good, even when it was connected before its admission |
| `JoinerServed` (L2, R-E3) | once the ticket pins H's key and stays so, the joiner ends up with its lobby stream to H for good, whatever connection it had before the pin |

| Configuration | Run | What it covers | Result (TLC 1.8.0, 2 workers, 2026-12-08, `heavy.sh`) |
|---|---|---|---|
| `LinkEligibilityHost.cfg` | `IV1PQLinkHost` | host side: P admitted, removed, re-admitted under KA (3 changes); `hd`, `ar`, `rs`; H's link lost once; S1-S3, L1 | **exhaustive, no error**: 1,232,945 states, 153,256 distinct, depth 23, liveness included, 7 s (with `FarOpen`'s stutter; 1,195,313 states before it) |
| `LinkEligibilityJoiner.cfg` | `IV1PQLinkJoiner` | joiner side, the PQ1d2b residual: the pin set and dropped (2 changes) while connections may predate it; `hd`, `ar`, `rs`; S1-S3, L2 | **exhaustive, no error**: 266,913 states, 33,762 distinct, depth 21, liveness included, 2 s (241,761 states before `FarOpen`) |
| `LinkEligibilityWide.cfg` | `IV1PQLinkWide` (safety) | both expectations at once (a member that is also the pinned host), `hd`, `hr`, `ar`, 2 changes; S1-S3 (with liveness: 1,370,793 distinct, 143 s, no error, run once, 2026-12-07) | **exhaustive, no error**: 14,426,203 states, 1,370,793 distinct, depth 25, 31 s (13,723,515 states before `FarOpen`) |
| `LinkEligibilityRebind.cfg` | `IV1PQLinkRebind` (safety) | two connections of H by one key (`hd`, `hr`: a circuit and its direct upgrade, vector A8), bounds None/KH/KA, 3 changes: both kept at a matching change, both closed at a re-admission under KA or a removal; S1-S3 | **exhaustive, no error**: 379,801 states, 54,036 distinct, depth 21, 1 s (362,329 states before `FarOpen`) |

| Mutant (mutants/LinkEligibilityMutants.tla) | Config | Override | Broken rule | Caught by (trace length) |
|---|---|---|---|---|
| `IV1PQLinkRetainVerdict` (M1, plan « retain a pre-admission link »; today's code) | Joiner | `Gate <- GateRetained`, `Keeps <- KeepAll` | R-E1, R-E3: a connection's verdict is its proof's, kept whatever the expectation becomes | `StreamBound` (5: A's connection, proven before the pin, carries the lobby stream after it) |
| `IV1PQLinkRelayProofReuse` (M2, plan « reuse relay proof under another key ») | Host | `KeyOn <- PeerKey` | R-E1: the key compared is the peer's best connection's, not the stream's own | `HolderExpected` (7: A's circuit rides on H's direct proof once P is admitted under KH) |
| `IV1PQLinkStreamBeforeCompare` (M3, plan « allow project stream before comparison ») | Host | `InGate <- InGateNoCompare` | R-E2: an inbound or held stream is served once the proof ends, before the comparison | `StreamBound` (5: A's proof read the expectation before the admission and ends after it) |
| `IV1PQLinkSkipProofOnReconnect` (M4, plan « skip proof on reconnect ») | Host | `SkipProof <- SkipSeen` | R-E5: a new connection of an identity proven once takes that proof | `HolderExpected` (6; `StreamBound` holds: the inherited key matches, checked once on 2026-12-07, before `rs`: 253,326 states, 36,668 distinct, no error) |
| `IV1PQLinkPeerIdOnly` (M5, plan « check only PeerID ») | Host | `KeyOK <- PeerIdOnly` | R-E1: an admitted PeerID is enough, no key is compared | `StreamBound` (5) |
| `IV1PQLinkNoRetrigger` (M6, liveness) | Host | `Retrigger <- NoRetrigger` | R-E4: a peer admitted while connected spent its opening before its admission (today's `onConnected`) | `HonestServed` (7, then a cycle of A's `rs` connection coming and going; liveness traces vary with the workers) |
| `IV1PQLinkReproveNoClose` (M7, liveness; the plan's literal « must reconnect ») | Joiner | `AfterProof <- KeepSnap`, `Fresh <- SnapCurrent`, `Keeps <- KeepsFresh`, `ShutConn <- NoShutConn` | R-E3: a connection proven before the current expectation is refused but kept: nothing makes H redial (`Connect` returns the open connection) | `JoinerServed` (7, then a cycle) |
| `IV1PQLinkHeldUnchecked` (M8, review 2026-12-07) | Host | `HeldGate <- HeldNoCompare` | R-E2: a stream held behind the proof is served once the proof ends, without the comparison | `StreamBound` (6: a stream held during a proof that read the expectation before it changed is served) |
| `IV1PQLinkSplitRejudge` (M9, review 2026-12-07) | Host | `SplitRejudge <- SplitOn` | R-E3: the expectation update and the re-judgement are two steps; every gate reads the new expectation | `DeliveredBound` (6: a lobby stream open before the change delivers a byte before the close; `StreamBound` fails one state earlier, 5, ad-hoc run 2026-12-08) |
| `IV1PQLinkRelayServerProven` (M15, review 2026-12-08 B3; Go M15) | Host | `Gate <- GateNoProofAdmits` | R-E6: « needs no proof » reads as « proven » (today's `linkProven`): the gate lets a relay server's connection through, membership only | `StreamBound` (3: A, at the end of `rs`, gets a lobby stream while P is a stranger) |
| `IV1PQLinkRejudgeOneLink` (M17, review 2026-12-08 B2; Go M17) | Rebind | `Keeps <- KeepsBestOnly` | R-E3: an expectation change re-judges only the connection libp2p would pick (`bestConnToPeer`), not every connection of P | `StreamBound` (7: P admitted under KA while H's direct link and its circuit are proven under KH; the direct one is closed, the circuit keeps its stream) |
| `IV1PQLinkWitnessStale` (witness) | Host | — | `NoStale`: a proof ends under an expectation that changed since it started, and its key no longer matches (the state M3 exploits) | violated, 4 |
| `IV1PQLinkWitnessKept` (witness) | Joiner | — | `NoKept`: H's connection proven before the pin is kept once the pin is set (the residual's honest case, no reconnect) | violated, 4 |
| `IV1PQLinkWitnessShut` (witness) | Host | — | `NoShut`: an expectation change closes a proven connection whose key no longer matches | violated, 4 |
| `IV1PQLinkWitnessRefusable` (witness, review B1) | Host | — | `NoRefusable`: a stream is open on a proven connection that an enabled change would refuse (S3's pre-state: `DeliveredBound` holds because the change closes it in the same step) | violated, 4 |
| `IV1PQLinkWitnessTwoLinks` (witness, review B2) | Wide | — | `NoTwoLinks`: H's direct connection and its circuit both proven under KH, both carrying a project stream (vector A8 in Wide) | violated, 8 |
| `IV1PQMemberFarRefusalCloses` (M18, block PQ1d2c5; published P-16 before it) | Joiner | `FarRefusalCloses <- FarCloses` | R-E1 (last sentence), §8.7.4: a refusal for membership closes the connection like any refusal | `JoinerServed` (13, then a cycle back to state 9: H proves, the joiner opens its lobby stream, H opens sync, is refused, closes, redials; 41,572 distinct, 2 s) |
| `IV1PQMemberWitnessFarRefusal` (witness, block PQ1d2c5) | Joiner | — | `NoFarRefusal`: H may open a project stream on a proven connection whose key passed while P is not a member (`FarOpen` enabled: the sound stutter is not vacuous) | violated, 3 |

Abstracted, with the reason: the proof's cryptography (LinkProof.als: a proof is its real end's); time (D_proof and
IV-5's delays are order here: a proof ends or the connection is lost); the stream contents and the lobby's rules
(Invitation.tla, `IV1PQ*`, which assume what this model proves: a request runs on a link proven under the key now
expected); several identities (each peer identity has its own expectation and connections, independent of the
others); the link probe (a Go test and vector A9: it passes the key comparison, not the member condition). Twenty runs
(`INKWELL_TLA_ONLY='^IV1PQLink'`): 51 s with `heavy.sh` (2026-12-08, Wide 25 s of it); they come on top of the
fifty-two `IV1` runs above, in TLA shard 2/3. M18 and its witness are named `IV1PQMember*`, outside the frozen
`tla` criterion of `gates/PQ1d2c5.toml` (`^IV1PQ(Link[A-Za-z]+|Ask|Redeem)$`, exactly 22 verdict lines), in shard 2/3
by their `IV1` prefix (a new prefix would edit `run()`, whose source keys the verdict cache: every verdict rerun);
`mise run formal` runs them.

## InvitationCode (block PQ1e, spec §8.4: the invitation by code, v2, delivers the ticket only to the key holder of this exchange)

Model: [InvitationCode.tla](InvitationCode.tla); mutants and witnesses:
[mutants/InvitationCodeMutants.tla](mutants/InvitationCodeMutants.tla); plan
[2026-12-05-pq1-post-quantum.md](../../plans/2026-12-05-pq1-post-quantum.md) (slice PQ1e); spec §8.4.9.

**Why a separate module, not new variables in `Invitation.tla`.** The code channel ends where the joiner holds a
ticket's text; the lobby (§8.2) starts there. `Invitation.tla` already gives the Byzantine device `x` a copy of that
text (worst case), so its properties hold whatever this channel leaks, and this model proves what the channel leaks
(assume-guarantee). Merging them would multiply two state spaces for no rule; `IV1Redeem`, `IV1Ask` and
`IV1Reinvite` keep their counts.

- **Sessions and seats.** `NS` sessions run at once, each a host offering ticket `s` under a code. After a failed
  exchange the person may offer again (`HReoffer`, never fair, up to `Offers`): a new code. The joiner seat (`Seats`)
  types the current code once (`JType`). It holds a v2 device, a v1 client (a plain magic-wormhole client: another
  version, expects the ticket in the clear, sends no Key) or a vx client (another version that still sends a Key).
- **The two state machines** (§8.4.3): host `wpake → wver → wkey → wdone → recv`, joiner `wpake → wver → wsealed →
  done`. Every error ends in `err`: scary (version does not open), errory before K, or an Abort at the device's next
  phase (host `"0"`, joiner `"1"`). A numbered phase that arrives early is kept and read at its turn. A second body
  for a phase already read is malformed (§8.4.4). Timers: the joiner's 30 s, and the host's (30 s after the peer's
  pake for version and Key, and after Sealed for Done or Abort: `T_pair`, audit a; the offer's 15 min) end the exchange as
  an error does. After Sealed the host sends nothing more (audit b).
- **Symbolic cryptography** (Dolev-Yao, perfect primitives). A pake message is a fresh symbol per run, and
  `K = [code, m_host, m_joiner]`: equal on both sides iff same code and each read the other's message. An outer body
  opens iff its key is `<<K, sender role, phase>>` (magic-wormhole's `Kp(side, phase)`). A Sealed opens iff it was
  sealed to the reader's key, with the reader's `T` as info and its `K` as psk (`Binds`; audit c: HPKE `mode_psk`).
  Sides are folded into the fresh pake symbols (both unique per exchange). The cryptographic strength of HPKE and
  X-Wing is not TLC's: see the CryptoVerif analysis of HPKE (Alwen et al., Eurocrypt 2021,
  https://eprint.iacr.org/2020/1499) and draft-connolly-cfrg-xwing-kem.
- **The attacker is the rendezvous server and the network**, within `MaxAdv` moves of the kinds in `Moves`: its own
  pake (an online guess, always wrong: the 1/16 777 216 of §8.4.5 is not TLC's), junk bodies, copies of any message into
  any mailbox (replays and swaps across offers and sessions), withholding a message from a reader (drops), and, at
  `Level = "now"`, inner messages under any K. Under `"later"` the outer layer holds during the exchange and is broken
  afterwards (record now, decrypt later): the attacker reads every inner plaintext (worst case) and writes none. Under
  `"now"` SPAKE2 is broken during the exchange: the residual of §8.4.6. An exact replay is the same element of a
  mailbox set: §8.4.4's « same body is ignored » makes it a no-op, and its code is checked by
  `TestWormholeV2RefusesReplayedPhase` and Go mutant M7.
- **Time by order.** With `Eager` a timer may fire in any waiting state (safety); without it, only when nothing else
  can happen in the session (delays shorter than the timers: the liveness of an honest exchange).

Rule operators (overridden by the mutants): `Code`, `Compatible`, `ClearOnVersion`, `HKeyStates`, `Binds`,
`LateAbort`, `HAbortEnds`, `JAbortEnds`, `KeepEarly`, `JTimerOn`.

| Property | Rule | Meaning |
|---|---|---|
| `TicketOnlyToKeyHolder` (C1) | §8.4.2 Sealed and T, §8.4.6 | a ticket is held only by a joiner whose key the host sealed it to; the attacker never learns one, even reading every inner plaintext afterwards (`later` only: `now` is the residual) |
| `NoTicketAfterAbort` (C2) | §8.4.3, §8.4.4 | the host seals nothing once it aborted; the joiner yields no ticket once it sent or read an Abort |
| `NoTicketToOtherVersion` (C3) | §8.4.2 V, §8.4.7 | a v1 or vx client never gets the ticket |
| `OneTicketPerCode` (C4) | §8.4.1 | at most one ticket leaves a host per code, sealed or not |
| `OneExchangePerCode` (C5) | §8.4.1, §8.4.5 | one SPAKE2 run of a host per code: one guess per code |
| `OneBodyPerPhase` (C6) | §8.4.4, audit b | an honest device sends one body per phase: no Abort from the host after its Sealed |
| `OpenedOwnHost` (C7) | §8.4.2 T, audit c, §8.4.6 « Liaison » | a host's Sealed is opened only in that host's exchange, even when the attacker writes under K |
| `ExchangeEnds` (L1) | §8.4.3 timers | every exchange ends on both sides, whatever the attacker does |
| `HonestSucceeds` (L2) | §8.4.3 | with no attacker and fair delivery in any order, the joiner gets the ticket and the host « reçu » |

| Configuration | Run | What it covers | Result (TLC 1.8.0, 2 workers, 2026-12-05, `heavy.sh`) |
|---|---|---|---|
| `InvitationCodeHonest.cfg` | `IV1CodeHonest` | one session, v2, no attacker, timers when stuck; C1-C7, L1, L2 | **exhaustive, no error**: 15 states, 12 distinct, depth 9, liveness included, 0 s |
| `InvitationCodeActive.cfg` | `IV1CodeActive` | one session, one offer, seat v2, v1 or vx; 2 moves of pake, junk, block; `later`; timers at any moment; C1-C7, L1 | **exhaustive, no error**: 76,097 states, 25,071 distinct, depth 11, liveness included, 2 s |
| `InvitationCodeReoffer.cfg` | `IV1CodeReoffer` | one session, two offers in turn, a v2 seat; 1 move of pake, junk, copy across the offers, block; `later`; C1-C7, L1 | **exhaustive, no error**: 10,602 states, 4,220 distinct, depth 13, liveness included, 0 s |
| `InvitationCodeTwo.cfg` | `IV1CodeTwo` | two concurrent sessions, two seats; 1 copy across them; `later`; C1-C7, L1 | **exhaustive, no error**: 122,517 states, 33,007 distinct, depth 18, liveness included, 7 s |
| `InvitationCodeNowOne.cfg` | `IV1CodeNowOne` | one session; `now`: 5 moves of pake and inner writes; C2-C7 (C1 is the residual) | **exhaustive, no error**: 4,630 states, 2,191 distinct, depth 14, 0 s |
| `InvitationCodeNow.cfg` | `IV1CodeNow` | two sessions, the second without an honest joiner (the attacker joins it); `now`, 4 moves; C2-C7 | **exhaustive, no error**: 34,586 states, 11,192 distinct, depth 17, 1 s |

Checked once and not kept in the suite (2026-12-05): Active and Reoffer as one configuration (two offers, seat v2, v1
or vx, 2 moves of pake, junk, copy, block): 571,723 states, 178,503 distinct, depth 14, liveness included, 15 s, no
error; `InvitationCodeTwo.cfg` with 2 moves of pake, copy and block:
1,123,237 states, 261,570 distinct, depth 19, 1 min 12 s, no error; `InvitationCodeNow.cfg` with both seats and 5
moves: 5,766,253 states, 1,520,129 distinct, depth 22, 1 min 48 s, no error (with Done and Abort among the inner
writes and timers at any moment it passed 1.38 million distinct states in 100 s, stopped). Every mutant and witness is
caught on the kept configurations.

Mutants: anchor = the override line in the mutant's config; the sound module is never edited.

| Mutant (mutants/InvitationCodeMutants.tla) | Anchor (config line) | Broken rule | Caught by (trace length) |
|---|---|---|---|
| `IV1CodeAcceptV1` (MC1) | `Compatible <- CompatibleV1` | §8.4.2 V: version 1 accepted and served as v1 was, the ticket in the clear | `NoTicketToOtherVersion` (Active, 7) |
| `IV1CodeAnySession` (MC2, « accept a Sealed from another session ») | `Binds <- BindsKeyOnly` | §8.4.2 T and psk: the joiner checks only its key | `OpenedOwnHost` (Now, 13: the attacker joins session 2 with joiner 1's key, carries host 2's Sealed into session 1, joiner 1 holds ticket 2) |
| `IV1CodeTicketBeforeKey` (MC3) | `ClearOnVersion <- On` | §8.4.2: the ticket leaves in the clear under K before Key | `TicketOnlyToKeyHolder` (Active, 5: read once K is broken) |
| `IV1CodeReuseNameplate` (MC4) | `Code <- CodeReused` | §8.4.1: a new offer keeps the first code | `OneExchangePerCode` (Reoffer, 6: a second SPAKE2 run, a second guess) |
| `IV1CodeSealBeforeVersion` (MC5) | `HKeyStates <- KeyEarly` | §8.4.3: sealed before V_r is accepted | `NoTicketToOtherVersion` (Active, 7: a vx client gets the ticket) |
| `IV1CodeReadAfterAbort` (MC6) | `JAbortEnds <- Off` | §8.4.3: the joiner reads on after its Abort | `NoTicketAfterAbort` (Active, 9) |
| `IV1CodeSealAfterAbort` (MC7) | `HAbortEnds <- Off` | §8.4.3, audit a: the host reads on after its Abort (its 30 s timer among others) | `NoTicketAfterAbort` (Active, 7) |
| `IV1CodeLateAbort` (MC8, the text before audit b) | `LateAbort <- On` | the host's Abort at `"0"` after its Sealed | `OneBodyPerPhase` (Active, 7) |
| `IV1CodeSealAgain` (MC9) | `HKeyStates <- KeyAgain` | §8.4.4: a second Key is sealed to, not refused | `OneTicketPerCode` (NowOne, 8) |
| `IV1CodeNoJoinerTimer` (MC10) | `JTimerOn <- Off` | §8.4.3: the joiner never gives up | `ExchangeEnds` (Active, 7) |
| `IV1CodeDropEarly` (MC11) | `KeepEarly <- Off` | §8.4.3: an early numbered phase is dropped | `HonestSucceeds` (Honest, 11) |
| `IV1CodeWitnessMitm` (residual, audit d) | — | `NoUndetectedMitm`: SPAKE2 broken live; the attacker's Key reaches the host first, the attacker opens the ticket and reseals it under the joiner's own T and psk; the joiner ends « done » and notices nothing (NowOne, 10) |
| `IV1CodeWitnessForeignSealed` (witness) | — | `NoForeignSealed`: another session's Sealed for this joiner's key reaches it (C7 is not vacuous; Now, 12) |
| `IV1CodeWitnessV1Refused` (witness) | — | `NoV1Refused`: a v1 client is refused (Active, 4) |
| `IV1CodeWitnessGuessFailed` (witness) | — | `NoGuessFailed`: the attacker's own pake fails at the host (Active, 4) |
| `IV1CodeWitnessSealedAfterAbort` (witness) | — | `NoSealedAfterJoinerAbort`: a Sealed for the joiner exists after its Abort (C2 is not vacuous; Active, 7) |

**Equivalent in the symbolic model, checked to hold (safety runs, not mutants).** `IV1CodeEquivNoPk` and
`IV1CodeEquivNoPkOne` (`Transcript <- TranscriptNoPk`, « drop the key from T »): the Sealed is sealed to the joiner's
key, so a T without it changes nothing a perfect KEM would allow. Its guard is the vector layer (`invite_v2_transcript`
fixes T's bytes, pk included; Go mutant M1), where the defect class lives: T's pk is defence in depth for a KEM
weaker than its proof (key binding: Cremers, Dax, Medinger, « Keeping Up with the KEMs », CCS 2024,
https://eprint.iacr.org/2023/1933; ML-KEM is not MAL-BIND-K-PK, Schmieg, https://eprint.iacr.org/2024/523). `IV1CodeEquivNoPsk` and
`IV1CodeEquivNoPskOne` (`Binds <- BindsNoPsk`, the text before audit c): T alone binds the exchange (it names the
nameplate and both pake messages), so the psk is defence in depth too; dropping both (MC2) is caught. Both hold on
`Now` and `NowOne`, where the attacker writes under K.

Twenty-six runs (`INKWELL_TLA_ONLY='^IV1Code'`): 6 sound, 4 equivalent, 11 mutants, 5 witnesses, 36 s without the
cache (2026-12-05, `heavy.sh`), TLA shard 2/3 (gate PQ1e, criterion `formal`, cap 85 s).

Not covered: the code's allocation (8 s) and the server's own protocol (`claim`, `crowded`: a third side is not
modelled; the server's frame bounds), relabelled sides or phases (they change `Kp`, so they behave as junk; a
reflected pake, refused by §8.4.2, ends in « mauvais code » here), the bound of 8 messages per exchange (`MaxAdv`
bounds the attacker instead), a phase beyond §8.4.2's, a malformed
X-Wing key (`NewPublicKey`, vectors `invite_v2_key`), the ticket's §8.3 decoding (vectors), the probability of a
right guess (§8.4.5), the 30 s and 15 min values (order only), the lobby after the ticket (`Invitation.tla`).

## BridgeOutbox (block E2E3e, the bridge never resets a peer for a queue length)

Rules OB-1 to OB-6: plan `docs/plans/2026-12-01-e2e3e-no-count-reset.md` (defect, audit, review). Until now no model
covered the bridge (spec §10.7, « argumentés, non modélisés »). Defect: `Router.enqueue` (`internal/bridge/router.go`)
drops the message and calls `Reset` once 64 messages wait for a peer, whatever its progress. A typing burst to a peer
whose stream opening is held fills 64 in about 120 ms, and `Node.Reset` closes the honest peer and refuses it for 2 s,
doubling to 60 s, an invitation included. The root cause is that a count is read as « does not read ».

`BridgeOutbox.tla` models the webview's one ordered stream to Go (`fifo`, `FifoMax` frames), the router, and two peers
`P` and `Q`, each with its outbox (`q[x]`, head first, the head being the message in writing) and its outbound stream.
The webview sends each peer, in a fixed (causal) order, the units it lacks, one per sync message. A unit's message has
size 1 or `Large` = 3 > `W` = 2 (the oversized messages are the units in `Big`). It also sends `P` a burst of
`MaxPres` presence messages. A resync (rule L, PeerDown then PeerUp: `Down`) replaces the stream, which must open
again, and the webview sends again what the peer still lacks (`wsent := got`, Automerge's sync state reset). The
router takes the FIFO head and never waits (OB-1). Presence (kind 13, OB-2) fits under `PresBound` = 1, else it is
dropped (OB-3). A sync message fits if the small ones' sizes plus its own stay ≤ `W`, or, if it is oversized, if no
other oversized one waits (OB-4). Otherwise it is dropped, the peer is marked `owed`, and its later sync frames are
dropped. The peer's sender drains what was admitted, then calls `Resync`, which runs at the cadence's end (OB-5). The
cadence is 1 tick after the first resync, then 2 (OB-6, §7.3 rules I and R). The stream opening is never refused for
it. The transport cuts a write after `Tp` = 2 ticks without progress (OB-1, sync/1 `frame.WriteProgress`), and the
cut is rule L. Time is a variable (`Tick`, Lamport's upper-bound timers, as WriteBudget). An honest peer whose stream
is open never lets `Tp` ticks pass without progress, but its stream opening may be held for any finite time (H1, the
opening after a join). A peer in `Stoppable` (`Any`) is any peer: it may stop reading for good, and nothing that
concerns it is fair, its cut included.

Fairness: weak on the router, time, and, for every peer not in `Stoppable`, its stream opening, reading, cut and
resync. It is strong on the webview's sync sends, because the FIFO they share with the other peer may be full each
time a send is due: the webview's `#sendTo` hands each frame to its socket (`socket.send`), which buffers it and never
refuses it. Presence and the mutants'
`RouterReset` have no fairness.

Abstracted, with the reason. The 64 B overhead per message (it bounds the count, `node.go`) is left out: sizes are in
units, the overhead only scales `W`. A write is one step, and OB-1's total bound `S/FloorRate` is WriteBudget's. The
cadence never decays: §7.3's 10 min memory lies beyond the model's horizon. Several documents are not modelled: one
FIFO order stands for Automerge's per-document messages, and OB-4 is per peer. Invitations are represented only by the
guard `Admitted` on the stream opening (`TestOB6ResyncIsPacedNeverRefused` covers them). E2E3f's keyed conflation is
out of scope. The cut's rule L is not paced: `sendFailed` does not go through OB-6's cadence, so `ResyncPaced` is about
the router's `Resync` (open question below).

| Property | Rule | Meaning |
|---|---|---|
| `Bounded` | OB-3, OB-4, §16.2 | what waits for a peer: small sync bytes ≤ `W`, at most one oversized message, presence ≤ `PresBound` |
| `NeverWaits` | OB-1 | the router can always take the FIFO head: it never waits on a peer |
| `NoSilentLoss` | OB-5, §5.5 rule L | a unit sent in this session is delivered, still on its way, or the peer is owed a resync |
| `HonestNoResync` | OB-1 to OB-4 | a peer that is not `Stoppable`, whose sync fits OB-4, is never resynced, reset or cut |
| `NeverRefused` | OB-6 | a peer is never refused, its resync waiting or not |
| `ResyncPaced` | OB-6, §7.3 rules I and R | two resyncs of a peer are at least its cadence apart |
| `DeliveredHonest` (fairness above) | OB-1 to OB-5 | every unit reaches every peer (Honest, PresenceBurst) |
| `Converges` | OB-5 | a join beyond `W` ends with everything delivered and no resync owed (JoinBurst) |
| `OtherPeerLive` | OB-1 | whatever `P` does, and whether or not it is ever cut, `Q` gets everything (Any) |

Constants common to the configurations: `W 2`, `Large 3`, `PresBound 1`, `Tp 2`.

| Configuration | Result (TLC 2 workers) |
|---|---|
| `BridgeOutboxHonest.cfg`: `NP 3` (unit 1 oversized, then `W` of small ones), `NQ 2`, `FifoMax 3`; `DeliveredHonest` | **exhaustive, no error**: 6 138 states, 1 636 distinct, liveness included, < 1 s |
| `BridgeOutboxPresenceBurst.cfg` (review F8): `NP 1`, `NQ 1`, `MaxPres 3` to the slow `P`, `FifoMax 3`; `DeliveredHonest` | **exhaustive, no error**: 9 953 states, 2 604 distinct, liveness included, < 1 s |
| `BridgeOutboxJoinBurst.cfg`: `NP 5` (three small, then two oversized: both overflow kinds), `NQ 2`, `FifoMax 3`; `Converges` (not `HonestNoResync`: beyond `W` a resync is the design) | **exhaustive, no error**: 276 687 states, 72 304 distinct, depth 48, liveness included, 4 s |
| `BridgeOutboxAny.cfg`: `Stoppable {P}`, `NP 3`, `NQ 1`, `FifoMax 2`; `OtherPeerLive` (`FifoMax 3`: 852 808 distinct, 35 s, no new class) | **exhaustive, no error**: 1 285 670 states, 306 254 distinct, depth 80, liveness included, 12 s |

Mutants (`mutants/BridgeOutboxMutants.tla`). Each config overrides definitions of the sound model, and the anchor is
the override line in the config. The sound module is never edited. Each mutant uses the constants of the
configuration named and lists only the property that must catch it. A witness uses the sound definitions and names an
invariant the sound model must violate (anti-vacuity).

| Mutant | Config | Anchor (config line) | Broken rule | Caught by (TLC) |
|---|---|---|---|---|
| `BridgeOutboxCountReset` | Honest | `SyncFits <- CountFits`, `OnSyncFull <- ResetAtOnce` | today: a count bound (64, here 1) whatever the bytes, then Reset at once | `HonestNoResync`, 5-state trace |
| `BridgeOutboxRouterTimer` | Honest | `RouterCuts <- TimerCuts` | the router judges from time: a head that waited a tick behind a held opening resets the peer | `HonestNoResync`, 5-state trace |
| `BridgeOutboxRouterTimerLive` | Honest | `RouterCuts <- TimerCuts` | the same: reset again at each opening, the honest peer never gets its units | `DeliveredHonest`, 886 587 distinct, 66 s |
| `BridgeOutboxPresenceAsSync` | PresenceBurst | `IsPresence <- NoClass` | review F8: no class, presence charged to OB-4, its overflow resyncs a slow honest peer | `HonestNoResync`, 11-state trace |
| `BridgeOutboxUnbounded` | JoinBurst | `SyncFits <- AlwaysFits` | OB-4 off | `Bounded`, 7-state trace |
| `BridgeOutboxPresenceUnbounded` | PresenceBurst | `PresFits <- AlwaysPresFits` | OB-3's bound off | `Bounded`, 5-state trace |
| `BridgeOutboxEmptyOnOverflow` | JoinBurst | `OnSyncFull <- EmptyAndOwe` | the overflow also cancels the admitted prefix (as today): each resync sends the whole join again, which overflows again | `Converges`, 946 379 distinct, 50 s |
| `BridgeOutboxDropSecondLarge` | JoinBurst | `OnSyncFull <- DropLargeSilently` | review F3: a second oversized message dropped without `owed` | `NoSilentLoss`, 13-state trace |
| `BridgeOutboxUnpacedResync` | JoinBurst | `Paced <- Unpaced` | review F2: the hold removed and nothing in its place | `ResyncPaced`, 18-state trace (two resyncs 0 ticks apart) |
| `BridgeOutboxRefuseWhileHeld` | JoinBurst | `Admitted <- NotInCadence` | today's `isHeld` read by `admitted`: refused within the cadence | `NeverRefused`, 11-state trace |
| `BridgeOutboxBlockWhenFull` | Any | `CanRoute <- RouteWhenRoom` | the router waits for room in a full outbox | `NeverWaits`, 6-state trace |
| `BridgeOutboxBlockWhenFullLive` | Any | `CanRoute <- RouteWhenRoom` | the same: `Q`'s frame waits behind `P`'s for as long as `P` is not cut | `OtherPeerLive`, 77 006 distinct, 3 s |
| `BridgeOutboxWitnessOverflow` | JoinBurst | — | witness: OB-5's path is taken | `NoOverflow`, 7-state trace |
| `BridgeOutboxWitnessPresenceDrop` | PresenceBurst | — | witness: OB-3's drop is reached | `NoPresenceDrop`, 4-state trace |
| `BridgeOutboxWitnessSecondLarge` | JoinBurst | — | witness: a second oversized message meets the first (F3) | `NoSecondLarge`, 12-state trace |
| `BridgeOutboxWitnessPacedWait` | JoinBurst | — | witness: a resync waits for its cadence (OB-6 binds) | `NoPacedWait`, 17-state trace |
| `BridgeOutboxWitnessHeldOpen` | Honest | — | witness: an honest peer's queue waits a tick behind a held opening (H1) | `NoHeldOpen`, 4-state trace |
| `BridgeOutboxWitnessCut` | Any | — | witness: OB-1's transport cut is reached | `NoCut`, 7-state trace |
| `BridgeOutboxWitnessFullStopped` | Any | — | witness: `P` stopped, owed, with a queue it never drains | `NoFullStopped`, 8-state trace |

`BlockWhenFull` breaks `OtherPeerLive` only because `Any` assumes no fairness for `P`'s cut. With a fair cut, `Q`'s
stall is bounded by `Tp` for each of `P`'s messages (90 s each in the product), so the liveness holds and only
`NeverWaits` catches it. The property therefore states that `Q`'s progress needs nothing from `P`'s side, not even
OB-1's cut. `NeverWaits` and `NeverRefused` hold by definition on the sound model, since they pin rules that are
definitions (`CanRoute`, `Admitted`). Their teeth are the mutants and the liveness each mutant also breaks.

Open modelling questions. First, whether the cut's rule L should go through OB-6's cadence as well. The plan has
`Node` keep « one cadence per peer » and calls `Resync` « the rule L of a failed write ». The model paces only
`Resync`, as `sendFailed` does today. Second, the honest precondition of `HonestNoResync`: at most one oversized
message waiting per peer. Two oversized messages in one session resync by design (F3), so `Honest` sends one.

Twenty-three runs (`INKWELL_TLA_ONLY='^BridgeOutbox'`): 4 sound, 12 mutants, 7 witnesses, 2 min 33 s here without the
cache (2026-12-01, `heavy.sh`, 2 workers; TLA shard 1/3).

## FileDocs (block ED1, a person edits any text file of the project)

Rules ED-1 to ED-17: plan `docs/plans/2026-12-03-ed1-edit-any-file.md` (§4, §5, §7 « Decided by the integrator »).
Each text file gets its own Automerge document with a deterministic genesis (ED-1): one change of the actor `aF`,
seq 1, time 0, deps `[]`, holding the file's text; its `documentId` is a hash of that change. Opening imports the
genesis locally and shares nothing (ED-2). The first change publishes it: `ClaimText`, then the node in `G`, then the
document goes out (ED-3). The admitted set is root ∪ `G` ∪ the text nodes of `G` (ED-4). The trap the plan names
(ED-6) is AH-2's: a receiver whose admitted set is already known drops (`#not-admitted`) a sync for a file document
whose node it has not read yet. The sender's first message for a document carries heads and no change, and the
sender then stays silent while its heads are unchanged ([automerge `sync.rs`](https://github.com/automerge/automerge/blob/main/rust/automerge/src/sync.rs),
`generate_sync_message`). So the receiver must pull when its set grows. For a handle it already holds (an opened
genesis), `find` returns the cached handle and starts no sync; automerge-repo 2.5.6's `repo.shareConfigChanged()`
(`CollectionSynchronizer.reevaluateDocumentShare`) does.

`FileDocs.tla` models three devices `A`, `B`, `C` (two where a rule is local to a device, said per configuration).
Each has its person's disk at the file's path `P` and the homonym's suffixed path `P2` (ADR 0023), Go's ownership of
a path and the content it recorded there (the disk hash of ED-7), the index `G` it has read, and its file documents.
There is one ordered stream per direction. A hostile writer `Z` (a member who writes) sends `B` forged frames: a rival
genesis of the file (deps `[]`, its own text) and a document no node names. Text is a set of atoms (what a person wrote,
in the editor or on disk), and a merge is a union, so « no byte lost » is « no atom vanishes ». The homonym rule is
ADR 0023's (the smallest id keeps the name) with decision 6 of the plan: the person's own file keeps `P` (her claimed
document, or her file not adopted), and a node suffixed because of it raises the banner. A node whose genesis is her own
unchanged file is that document: it is adopted in place (ED-15), then claimed.

Fairness: weak on the streams, the index's arrival with the pull, the transfer of an open session, adoption in place,
the claim, the node's write, and Go's work (bind, rename, projection, outside-edit merge). Opening, typing, outside
edits and forgeries are bounded and unfair.

Abstracted, with the reason:
- The index `G` is always admitted. Its own sync converges (AdmissionHold, SyncOrder), so a node read by one device
  reaches another in one step (`Gossip`), in any order with file frames. The pull (ED-6) runs in the same step: the
  scope listener of `G`'s change. A frame accepted between the two is admitted already.
- The root is admitted and the set is known from the start: AdmissionHold covers the undecided window (AH-1).
- Automerge's sync is reduced to what ED-6 depends on; the full `sync.rs` state machine is AdmissionHold's. A first
  message carries heads only. The sender then waits, silent until its heads change (then heads only again). Once the
  receiver accepts a message, the session is open both ways, and data between two peers that admit the document is
  one atomic `Transfer`: no frame of an admitted document is lost (reliable streams, admission only grows). Without
  this reduction, the base configuration alone has 783 737 distinct states (5 min).
- Go's first projection write is in `Bind`: the path is free, so no outside edit can come between.
- ED-9 (format per device), ED-10 (saving), ED-12 (opening rules), ED-13 (bounds) and ED-16 are not concurrency
  rules: vectors and tests (plan §6). Attestation (ED-3 step 3, coverage §9.4) is per document already and not
  modelled. Deletions are not modelled: no text is removed, by a person or by a merge.
- An outside edit is modelled only on a file Go owns or that the person has opened. An edit before any opening is a
  different initial content, which `Homonym` covers.
- ED-13 scope: every run stays within the bounds (`ASSUME Cardinality(Files) <= 256`; text sizes are abstract, an atom
  being any amount of text). Past a bound the file opens read-only with a banner saying why; vitest `ED-ADM-*` tests
  that behaviour, the model does not.

ED-17 and the role change. A reader may edit a projected file outside the app (`ReaderOutside`). The edit is never
merged (`MergeOK`: a writer, and not a diverged file) and never overwritten (ED-7's hash check); the file is marked
diverged. The banner is answered, weakly fair, by « Restaurer la version partagée » (`Restore`: her edit dropped by
her choice, the document projected again) or « Garder la mienne (non partagée) » (`Keep`: the path stops following
its document). A reader may become a writer (`Promote`); what she kept as a reader is then shared only by her choice
(`Share`, unfair). ED-14's « Prendre la leur » (`TakeTheirs`) swaps her claimed file (to `P3`) and the winning node
(to `P`) by two Go renames, under the hash check on both paths (`SwapOK`). On her file never adopted
(`TakeTheirsLocal`, integrator's decision of 2026-12-03: never shared, never destroyed), Go moves her file aside to a
local, unshared suffixed name (`P3`, not owned), then the winning node's file from `P2` to `P` under the hash check;
her open view of that file closes with the move. Without that, her next change starts a publication of a path that
is no longer hers and `Converges` fails (found by the model).

| Property | Rule | Meaning |
|---|---|---|
| `NeverUnadmitted` | ED-4, §4.10, §9.4 step 2 | no document is accepted from a peer unless its node is in the receiver's `G`; the fabricated id never lands |
| `AnchorOnly` | ED-5 | the only change with deps `[]` in a file's document is its genesis |
| `OpenSharesNothing` | ED-2 | a node is in `G` only for a document someone changed; no device sends a frame for a document it has not published or admitted |
| `OneDocPerFile` | ED-1, §5 « adoption is deterministic » | one published document per (path, content) |
| `UniqueSeq` | ED-1 | no two changes of a document share an (actor, seq), which Automerge would refuse: the genesis actor never writes again |
| `PublishedIsClaimed` | ED-3 | a device wrote a node only after its claim succeeded |
| `NoClobber` | ED-7, ED-8, ED-15, §5 « no write clobbers an unacknowledged outside edit » | what a device's person wrote is on her disk or in her documents |
| `UserFileKept` | ED-14, decision 6 | her own file's bytes stay on her disk |
| `ToldWhenSuffixed` | ED-14, decision 6 | a node suffixed because her own file holds `P` raised the banner |
| `NoDuplicateCopy` | ED-15, plan §3.2 | a device never shows a document beside its own unadopted copy of that document |
| `ProjectionComplete` | ED-7, ED-3 | a projected file always holds at least its document's genesis, never a partial document |
| `ReaderNeverPublishes` | ED-11 | a reader writes no node and none of its atoms reaches a document |
| `ReaderEditKept` | ED-17 | a reader's outside edit stays on her disk unless she chose « Restaurer » |
| `ReaderEditNotShared` | ED-17, ED-11, role change | what she wrote outside the app as a reader is in no document on any device, unless she chose to share it once a writer |
| `Converges` (fairness above) | ED-3, ED-6, ED-7, ED-8, plan §5 liveness | `G`, every document and every owned disk path converge to the text (but a path she chose to keep, ED-17), and every change typed in an editor is published |

| Configuration | Result (TLC 4 workers) |
|---|---|
| `FileDocs.cfg` (base): only `A`'s disk holds the file, `A` types once, `B` and `C` receive (with `A`'s outside edit: 598 492 distinct, 2 min 33 s, hence `Outside`) | **exhaustive, no error**: 168 064 states, 41 511 distinct, depth 24, liveness included, 11 s |
| `FileDocsOutside.cfg`: two devices, `A` and `B` each type once and edit outside the app once (three devices: more than 727 670 distinct after 3 min) | **exhaustive, no error**: 8 861 states, 3 173 distinct, depth 23, liveness included, < 1 s |
| `FileDocsSame.cfg`: two devices whose disks hold the same file; each may type and publish | **exhaustive, no error**: 7 289 states, 2 522 distinct, depth 17, liveness included, < 1 s |
| `FileDocsHomonym.cfg`: two devices, `A` holds content I1 and `B` I2 at the same path; each may type and publish | **exhaustive, no error**: 15 575 states, 4 933 distinct, depth 27, 2 s, liveness included (FM1a round 2; ED1: 15 735 states, 4 981 distinct) |
| `FileDocsHomonymThree.cfg`: `Homonym` with `C`, which holds no file: `C` renames when a smaller id arrives; `A` and `B` reach each other only through `C` (`LinkAB FALSE`; fully connected: more than 3.5 million distinct after 2 min) (invariants; liveness: `Homonym`) | **exhaustive, no error**: 15 235 217 states, 3 015 185 distinct, depth 42, 5 min 38 s (FM1a round 2; ED1: 15 240 209 states, 3 016 337 distinct, 4 min 19 s) |
| `FileDocsByz.cfg`: two devices, `Z` forges twice to `B` (three devices: 454 065 distinct, 2 min 10 s) | **exhaustive, no error**: 1 678 states, 605 distinct, depth 17, liveness included, < 1 s |
| `FileDocsReaderOutside.cfg`: two devices (the rule is local to the reader's device); `A` publishes, `B` is a reader and edits the projected file outside the app (ED-17) | **exhaustive, no error**: 178 states, 95 distinct, depth 15, liveness included, < 1 s |
| `FileDocsPromote.cfg`: `ReaderOutside`, and `B` may become a writer | **exhaustive, no error**: 2 234 states, 934 distinct, depth 20, liveness included, < 1 s |
| `FileDocsTakeTheirs.cfg`: two devices, homonyms as in `Homonym`, `A` edits its own file outside the app, « Prendre la leur » on a claimed file and on a file never adopted (ED-14) | **exhaustive, no error**: 126 327 states, 34 516 distinct, depth 31, 13 s, liveness included (FM1a round 2; ED1: 127 729 states, 34 876 distinct) |
| `FileDocsReader.cfg`: `C` is a reader (the same graph as the base, where `C` never types; `ReaderNeverPublishes` bites here) | **exhaustive, no error**: 168 064 states, 41 511 distinct, depth 24, liveness included, 11 s |

Mutants (`mutants/FileDocsMutants.tla`). Each config overrides definitions of the sound model; the anchor is the
override line in the config. The sound module is never edited. Each mutant uses the constants of the configuration
named and lists only the property that must catch it. The first eight are the plan's §5 list. A witness uses the sound
definitions and names an invariant the sound model must violate (anti-vacuity).

| Mutant | Config | Anchor (config line) | Broken rule | Caught by (TLC) |
|---|---|---|---|---|
| `FileDocsAdmitBeforeNode` | base | `Admitted <- AdmitsAny` | ED-4: a file document admitted before its node is in `G` | `NeverUnadmitted`, 7-state trace |
| `FileDocsPublishOnOpen` | base | `OnOpen <- PublishAtOpen` | ED-2: opening writes the node and announces the document | `OpenSharesNothing`, 2-state trace |
| `FileDocsRandomGenesisActor` | Same | `GenActor <- DeviceGenActor` | ED-1: each device builds the genesis with its own actor | `OneDocPerFile`, 9-state trace |
| `FileDocsNoHashCheck` | Outside | `HashOK <- AnyHash` | ED-7: Go writes an owned path whatever its disk content | `NoClobber`, 6-state trace |
| `FileDocsNoPull` | base | `PullOnGrowth <- NoPullOnGrowth` | ED-6: no pull when the admitted set grows | `Converges`, 17-state trace: `A`'s and `C`'s first frames reach `B` before its node, both dropped, `B` never asks; 2 109 distinct, 1 s |
| `FileDocsNoAnchor` | Byz | `AnchorOK <- AnyAnchor` | ED-5: a change with deps `[]` accepted whatever it is | `AnchorOnly`, 8-state trace |
| `FileDocsGenesisActorReused` | Same | `EdActor <- GenesisEdActor` | ED-1: the changes after the genesis keep `aF`; two devices write (`aF`, 2) | `UniqueSeq`, 5-state trace |
| `FileDocsTreeBeforeDoc` | base | `Complete <- AlwaysComplete` | ED-7, ED-3: the tree reaches Go before the document is loaded; an empty file is written | `ProjectionComplete`, 7-state trace |
| `FileDocsNodeBeforeClaim` | base | `NodeDue <- NodeAnyTime` | ED-3: the node written before `ClaimText` succeeded | `PublishedIsClaimed`, 4-state trace |
| `FileDocsClaimNoCheck` | Outside | `ClaimOK <- AlwaysClaims` | ED-3, ED-15: the claim takes a file changed since it was read; the projection overwrites the change | `NoClobber`, 6-state trace |
| `FileDocsOverwriteOwn` | Homonym | `Keeper <- PureKeeper`, `Free <- OwnedFree` | ED-14, decision 6: the smallest id takes the plain name over her own file | `UserFileKept`, 10-state trace |
| `FileDocsSilentSuffix` | Homonym | `Tell <- NeverTell` | ED-14, decision 6: suffixed because of her own file, no banner | `ToldWhenSuffixed`, 10-state trace |
| `FileDocsSuffixSameBytes` | Same | `InPlace <- NeverInPlace` | ED-14 read without ED-15: the node of her own unchanged file is suffixed, one document shown twice | `NoDuplicateCopy`, 10-state trace |
| `FileDocsReaderOverwritten` | ReaderOutside | `HashOK <- ReaderSkipsHash` | ED-17: the hash check skipped for a reader's file | `ReaderEditKept`, 12-state trace |
| `FileDocsReaderShares` | ReaderOutside | `MergeOK <- MergeAny` | ED-17: the outside-edit merge runs for a reader | `ReaderEditNotShared`, 12-state trace |
| `FileDocsPromoteShares` | Promote | `MergeOK <- MergeIgnoresDiverged` | role change: once promoted, her kept file is merged without her choice | `ReaderEditNotShared`, 13-state trace |
| `FileDocsTakeTheirsNoCheck` | TakeTheirs | `SwapOK <- AnySwap`, `SwapMove <- SwapRewrite` | ED-14: the swap rewrites both paths without the hash check, an unmerged outside edit is lost | `NoClobber`, 15-state trace |
| `FileDocsTakeTheirsDestroys` | TakeTheirs | `LocalMove <- DestroyMove` | ED-14: the shared version written over her file never adopted, not moved aside | `UserFileKept`, 11-state trace |
| `FileDocsReaderWrites` | Reader | `CanWrite <- AnyWrite` | ED-11: a reader's view is editable | `ReaderNeverPublishes`, 11-state trace |
| `FileDocsWitnessTrap` | base | — | witness: ED-6's trap, a file frame dropped before its node is read | `NoTrap`, 7-state trace |
| `FileDocsWitnessClaimFail` | Outside | — | witness: a claim fails, the file is re-read as an outside edit (ED-3) | `NoClaimFail`, 5-state trace |
| `FileDocsWitnessHashWait` | Outside | — | witness: a document change waits behind an unmerged outside edit (ED-7 binds) | `NoHashWait`, 5-state trace |
| `FileDocsWitnessInPlace` | Same | — | witness: a device adopts in place a document another published (ED-15) | `NoInPlace`, 8-state trace |
| `FileDocsWitnessRename` | HomonymThree | — | witness: `C` moves a node's file to the suffixed name when a smaller id arrives | `NoRename`, 16-state trace |
| `FileDocsWitnessSuffixOwn` | Homonym | — | witness: a node suffixed because of her own file, banner raised | `NoSuffixOwn`, 10-state trace |
| `FileDocsWitnessDiverged` | ReaderOutside | — | witness: a reader's file diverges (ED-17) | `NoDiverged`, 11-state trace |
| `FileDocsWitnessRestore` | ReaderOutside | — | witness: she restores the shared version | `NoRestore`, 12-state trace |
| `FileDocsWitnessKept` | ReaderOutside | — | witness: she keeps hers | `NoKept`, 12-state trace |
| `FileDocsWitnessKeptPromoted` | Promote | — | witness: she keeps hers, then becomes a writer | `NoKeptPromoted`, 13-state trace |
| `FileDocsWitnessTook` | TakeTheirs | — | witness: « Prendre la leur » is done | `NoTook`, 14-state trace |
| `FileDocsWitnessTookLocal` | TakeTheirs | — | witness: « Prendre la leur » on a file never adopted | `NoTookLocal`, 11-state trace |
| `FileDocsWitnessRivalRefused` | Byz | — | witness: `Z`'s rival genesis reaches an admitted document and is refused | `NoRivalRefused`, 8-state trace |

What the models showed in the plan (corrected in ED-14, 2026-12-03). First, ED-14 read alone suffixes the node of the
person's own unchanged file, a second copy of one document (`SuffixSameBytes`): same path and same bytes must be
re-adopted in place (ED-15). Second, ADR 0023's suffix, the member's name alone, gives two homonyms of one member the
same visible path (Alloy `Tree.als`, `DistinctFilesDistinctPaths`): the suffix carries the id's hex as well.

Decided after the first model (plan §7): the pull also calls `repo.shareConfigChanged()` (an opened handle is
not synced by `find`); ED-17 covers a reader's outside edit; ED-14 names the third device's rename and the
« Prendre la leur » branch, all modelled above.

Forty-two runs for ED1 (10 sound, 19 mutants, 13 witnesses), 5 min 51 s here without the cache (2026-12-03, `heavy.sh`, 4 workers; TLA shard 2/3). With FM1a below (2026-12-12), ED1's configurations keep the counts above except `Homonym`, `HomonymThree` and `TakeTheirs`, whose rows now give FM1a's counts: « Prendre la leur » on a claimed file waits until its claim settles (FM1a review round 2), which prunes interleavings; every ED1 property still holds.

### FileDocs, block FM1a (files found in the folder, spec §4.10.1 FD-1 to FD-12, ADR 0050)

Plan `docs/plans/2026-12-12-fm1a-discovered-files.md` §5. A writer's pass publishes every file of its folder that it
can share (`Discover`, FD-1 to FD-3): her file, listed, not owned as the listing shows it, not opted out on this
device, text, not the genesis of a node its `G` removed, and not the nominal path of a node of its `G` (FD-1
conditions 2, 4 and 9, FD-9). The pass examines a path only when it is due (`due`): at the start, after a crash, and
after an event of FD-3 and FD-12 (a new name, a size or date change of a file Go does not own, a released path, a lifted
rule). It builds the genesis (ED-1) and runs ED-3's one sequence with a **free** claim (`ClaimFree`, FD-4): under
`p.mu`, Go refuses a path it owns, a path its opt-out store covers, a path it retired whose bytes are unchanged
(`RetiredOK`), and a file changed since it was read. A refused claim publishes and imports nothing. Then Go marks the
node written before it goes to `G` (`Mark`, write-ahead, review round 1 item 5), then `WriteNode`, then `Attest`: the
webview reports the attestation and Go settles the claim (`SettleClaim`). Until then the claim is in flight (`cl`:
« pending », then « written »). An open, unpublished view of that file becomes the published document; a view whose
file changed outside the app reloads first (FD-5). Readers never discover (FD-2).

« Ne pas synchroniser » (`OptOut`, FD-6) is recorded by Go under `p.mu`, refused for a path Go owns (IG-5), and waits
for a publication of that file in flight, free or first change: both go through FileDocs' queue (`OptOutWaitsFor`,
property `OptOutWaits`, integrator's G2). In the same job, before the rule, her unpublished documents of that file go
to her file, then leave the repo, and a view open on one of them closes (`DropsDocs`, decision 1); an abandoned or
refused publication does the same (`Abandon`). Each claim refuses an opted-out path, so the opt-out and the claim are
atomic in both directions. An opted-out file is never adopted in place (`InPlace` gains « not opted out », ADR 0050's
one exception to ED-15), and the tree never materializes a node at a path the store covers, even while her file is away
(`TreeAvoids`, `DeleteOwn`, decision 3): the peer's node of the same bytes is shown suffixed, with the banner. An
opted-out file is never bound to a document (`ViewDoc`), and a view open on a file being opted out leaves its document
(`Unbind`, fair): her view is read-only (decision 2). « Prendre la leur » on a file never adopted opts the aside name
out in the same Go operation (`AsideRule`, FD-7). The rule follows her file, as IG-5's « un renommage applique la
règle au nouveau chemin ». « Resynchroniser » (`Resync`, once per run) only lifts the rule and makes the path due; the
ordinary rules then apply. A node bound suffixed beside her file of its bytes is adopted in place, and Go removes that
copy under ED-7's hash check (`Claim`). The ghost `exc` excuses the duplicate until then, and `Converges` requires it
to go.

Every unpublished document that an abandoned or refused publication, an opt-out or a set-aside leaves behind a file
goes back to it (`Flushed`, review round 2 item 1): one holding only its genesis is dropped with nothing written;
otherwise the disk's current bytes are merged in first and the merged text is written. A discovery claim refused for a
change is not retried by a merge (the next pass reads the disk); a first edit keeps ED1's merge and retry. A folder rule
(`FolderDevs`: a rule on `P` also covers `P2`) can leave a node no free name on this device: it stays in `G` with no
file, listed in FD-8's banner (`Want` is `NoPath`, round 2 item 2).

A webview crash (`Crash`) loses the publication's volatile state, and also what `G` knew of the removal of a node this
device wrote (`rmk`: `G`'s saves are debounced). Go's records (`cl`, `rec`), the disk and the repo's documents are
durable. Every claim of the sequence, first change or discovery, stays in flight until attested (`EdClaim`). The pass
then resumes a claim in flight (`Resume`), and only one in flight, by the claimed genesis's identity (`at[d][f]`,
Go's durable `claimedDoc`), never by the path: never marked written, it writes the node; marked and in `G`, it attests;
marked and gone from `G`, the claim ends (`EndClaim`), and `G`'s history is never read (`NodeWritable`). A claim whose
node left `G` releases its path only when this device wrote the node and then saw it removed (`ReleaseOK`, round 2
item 3); otherwise Go retires the path
(`cl` = « retired »): it no longer owns it, keeps the bytes it recorded, and refuses to claim it again while those
bytes stay (`RetiredOK`). Her text goes to her file first. An unpublished document holding keystrokes that a crash
left (no claim reached Go) is taken up at the restart (`Recover`): its publication starts again as a first edit if the
file is hers, not owned and not opted out, and otherwise it goes back to her file; the pass waits for it. Go refuses
« Prendre la leur » on her claimed file while its claim is in flight (`SwapSettled`).

Abstracted, with the reason:
- Paths: a discovered file lives at `P` (her file) or `P3` (her file set aside). The listing may show a file Go just
  projected at a suffixed name before its record, and a path she just opted out before its rule (`stale`), because
  `Project.List` reads without `p.mu` (`internal/project/files.go`), while `WriteProjectionAt` and the opt-out write,
  then record under `p.mu`. `ListRefresh` (fair) catches up. At `P`, FD-1 condition 9 already covers a projection.
- The genesis's `origin` is not modelled: in every configuration a text lives at one path only, so it never tells two
  documents apart. Every node's nominal path is `P`. A discovered text is an initial text, or, on a device that edits
  its file outside the app (`OutsideEdit`, any file of a discovering device), that text and its one outside change
  (`GenTexts`, integrator's G5: the abstraction is lifted for one outside edit). A file whose bytes are none of these
  is out of the model's reach, and `Settled` does not ask for its discovery.
- A pass that skips a path (not discoverable at that moment) and then needs an event once it becomes discoverable is
  not modelled: a path stays due until the pass starts on it. A claim refused for a change consumes it; only an event
  makes it due again (the case FD-12's metadata `Listed` covers, `MetaListed`, decision 2).
- Folder prefixes, hidden files and built-in exclusions are not modelled. A hidden file is never listed: it is an
  opt-out set before the start, which `OptOut` as the first step covers. The separator canonicalization (G1) and the
  one `excluded` predicate (decision 7) are Go's (FM1a Go tests); FD-8's bounds are ED-13's (vitest FM1a-T8), and
  FD-12's watcher is Go's (FM1a Go tests).
- `Remove` is FM1c's removal, as this model assumes it until FM1c specifies it: one step that reaches every device's
  `G`, after which each Go releases the node's path (except a claim in flight, which its own steps end), deletes the
  file if unchanged since Go wrote it and leaves it otherwise; the freed paths are due. A removal and a publication that
  cross stay Automerge's concurrent `put`.
- Going back to her file is one step: Go reads the bytes, the webview merges them, Go writes under ED-7's hash check
  and repeats if her editor saved in between, so the loop ends with the last bytes merged. A merge is a union of
  atoms: the model cannot tell « merge then write » from a lossless write, which is why the mutant that skips the merge
  writes the document's text alone (`FlushOverwrites`). Bytes a flush makes (keystrokes in her file) are out of
  `GenTexts`: the model does not rediscover them.
- A folder rule is a rule on `P` that also covers `P2`; it is set only while Go owns neither (a folder rule over a file
  already shared leaves that file syncing, IG-5's case, not modelled). FD-8's banner is derived (`G` minus what is
  projected), so no ghost stands for it; `WitnessHidden` shows the case is reached.
- A crash resets the webview only. The sync sessions are other models' concern (AdmissionHold, InboundLifecycle).
- Reduction: without a crash (`CrashDevs = {}`), Go's mark, the node write and the attestation of one publication are
  one step (`AttestNow`). The mark and the attestation write only `stage[d]` and the record `cl[d][q]` of a claim in
  flight, which only `Resume` reads, and `Resume` needs a crash. Every other action that reads `stage[d]` is disabled
  in « node », « write » and « attest » and enabled in « idle », or does not tell them apart: the later steps are
  left movers, and doing them at once never disables another step (Lipton's reduction, Cohen and Lamport 1998). A
  removal between the write and the attestation is the case `EndClaim` covers in both forms. With a crash possible,
  the three are separate steps.

| Property | Rule | Meaning |
|---|---|---|
| `OpenSharesNothing` (changed) | ED-2, FD-11 « ouvrir n'ajoute rien » | a node is in `G` only for a document someone changed **or a writer discovered** (`found`); no frame for a document its sender has not published or admitted (or that was removed after it sent the frame) |
| `PublishedIsClaimed` (changed) | ED-3, FD-4 | every node a device wrote is its claimed document, or was removed since |
| `UserFileKept` (changed) | ED-7, FD-6, FD-4 | her file's bytes stay on her disk, unless she deleted them (`DeleteOwn`) or they belong to a removed node this device's `G` held when it was removed (FM1c; `hg`, round 2 item 3) |
| `NoDuplicateCopy` (changed) | ED-15, FD-6, ADR 0050 | a device never shows a document beside its own unadopted copy of it, **unless that copy was opted out when the node was bound** (the one exception, `exc`); `Converges` requires the copy to go once « Resynchroniser » lifts the rule |
| `OptOutNotShared` | FD-6, FD-4 | a path opted out on `d` is never claimed by `d` (no record, or retired) and never owned by its Go |
| `PrivateStays` | FD-11, FD-6, FD-7 | what only an opted-out or set-aside file of `d` held, what she typed in an unpublished document of that file, and what she wrote in it outside the app, is in no document of any other device |
| `AsideOptedOut` | FD-7 | a file set aside by « Prendre la leur » (never adopted, not owned) is opted out, until she lifts that rule herself |
| `DiscoveredWasHers` | FD-1 to FD-4 | every document a writer published by discovery is the genesis of her own file's bytes (initial, or changed by her outside the app), never a file Go projected |
| `NoAutoHomonym` | FD-9, FD-1 condition 9 | a pass never starts publishing a path that is the nominal path of a node of its `G` |
| `RemovalStays` | FD-4, FD-1 condition 9 | a node removed from `G` is never written again, by any trigger |
| `OptOutWaits` | FD-6, G2 | an opt-out never lands while a publication of that file is in flight |
| `Converges` (changed) | FD-3, FD-4, FD-6, FD-12 | as above, and also: no claim stays in flight, every claimed document is in `G` unless removed, every node of `G` is projected unless her rule covers every name it could take, no writer that discovers is left with a discoverable file, no duplicate copy is left, and no view stays bound to an opted-out file |

| Configuration | Result (TLC 2 workers) |
|---|---|
| `FileDocsDiscover.cfg`: only `A`'s disk holds the file, nobody opens or edits it, `A`, `B`, `C` discover (SHEET-MU-01's case) | **exhaustive, no error**: 73 660 states, 20 758 distinct, depth 22, 11 s, liveness included |
| `FileDocsDiscoverSame.cfg`: two devices hold the same file; both discover | **exhaustive, no error**: 619 states, 300 distinct, depth 12, 1 s, liveness included |
| `FileDocsDiscoverHomonym.cfg`: `A` holds I1, `B` I2; both discover | **exhaustive, no error**: 2 991 states, 1 351 distinct, depth 23, 1 s, liveness included |
| `FileDocsDiscoverReader.cfg`: `A` holds I1 and may save it in place once outside the app; `B`, a reader, holds I2 and may become a writer | **exhaustive, no error**: 29 444 states, 9 708 distinct, depth 28, 4 s, liveness included |
| `FileDocsDiscoverOptOut.cfg`: both hold the same file; `A` may opt it out at any time, types once, may crash once, and her opted-out file may go away a moment; both discover | **exhaustive, no error**: 426 089 states, 111 682 distinct, depth 29, 36 s, liveness included |
| `FileDocsDiscoverResync.cfg`: `DiscoverOptOut`, and `A` may choose « Resynchroniser » once (resolution 3) | **exhaustive, no error**: 257 578 states, 73 722 distinct, depth 26, 23 s, liveness included |
| `FileDocsDiscoverTakeTheirs.cfg`: `A` holds I1, `B` I2; both discover; `A` may take `B`'s version over her file, adopted or not; `A`'s webview may crash once (round 2) | **exhaustive, no error**: 85 146 states, 25 272 distinct, depth 31, 9 s, liveness included |
| `FileDocsDiscoverCrash.cfg`: `A` holds the file, discovers it or types once; `A`'s webview may crash once; `B` may remove the node | **exhaustive, no error**: 13 006 states, 5 406 distinct, depth 20, 2 s, liveness included |
| `FileDocsDiscoverRemove.cfg`: both hold the same file and discover; `B` may remove the node; `A` may change her file outside the app once (G4) | **exhaustive, no error**: 77 389 states, 34 339 distinct, depth 29, 9 s, liveness included |
| `FileDocsDiscoverFolder.cfg`: `DiscoverResync`, and `A`'s rule is a folder rule that also covers the suffixed name (round 2 item 2) | **exhaustive, no error**: 61 315 states, 19 611 distinct, depth 23, 6 s, liveness included |
| `FileDocsDiscoverFlush.cfg`: only `A` holds the file; both discover; `A` types once, saves the file once in her editor, may crash once and may opt the file out (round 2 item 1) | **exhaustive, no error**: 54 373 states, 17 851 distinct, depth 23, 6 s, liveness included |

ED1's sound configurations also check the seven new invariants (`DiscDevs = {}`: no discovery, no opt-out, no crash).

Mutants and witnesses (`mutants/FileDocsMutants.tla`), as above: the anchor is the override line in the config. The
rows marked « as first written » restore a rule's text before the integrator's resolutions or review round 1 (below);
each is the evidence of a finding.

| Mutant | Config | Anchor (config line) | Broken rule | Caught by (TLC) |
|---|---|---|---|---|
| `FileDocsNoDiscover` | Discover | `CanDiscover <- NeverDiscover` | FD-1 to FD-3: no discovery (ED1 today); the untouched file never reaches `B` and `C` | `Converges`, 3-state lasso |
| `FileDocsDiscoverByReader` | DiscoverReader | `CanDiscover <- AnyDiscover` | FD-2: a reader's pass publishes its file | `ReaderNeverPublishes`, 2-state trace |
| `FileDocsDiscoverIgnoresOptOut` | DiscoverOptOut | `OptOutSeen <- AnyOptOut`, `OptOutOK <- AnyOptOut` | FD-6: neither the pass nor Go reads the opt-out store | `OptOutNotShared`, 5-state trace |
| `FileDocsClaimIgnoresOptOut` | DiscoverOptOut | `OptOutOK <- AnyOptOut` | FD-4: Go's claim does not check the opt-out under `p.mu`; one set between the pass and the claim is lost | `OptOutNotShared`, 5-state trace |
| `FileDocsOptOutPublished` | DiscoverOptOut | `OptOutAllowed <- AnyOptOutAllowed` | FD-6, IG-5: Go records an opt-out of a path it owns (the screen's check alone) | `OptOutNotShared`, 5-state trace |
| `FileDocsAdoptOptedOut` | DiscoverOptOut | `InPlace <- InPlaceIgnoresOptOut` | FD-6, ADR 0050: an opted-out file of the node's bytes is taken for adoption in place; the claim refuses it and the node is never projected | `Converges`, 16-state lasso |
| `FileDocsDiscoverOwned` | DiscoverHomonym | `FreeOK <- AnyFree` | FD-4: the claim is not free; a projected file the listing showed before its record is published as hers | `DiscoveredWasHers`, 11-state trace |
| `FileDocsDiscoverAtNode` | DiscoverHomonym | `NoNodeAt <- AnyNode` | FD-1 condition 9, FD-9: the pass publishes over a node of its `G` | `NoAutoHomonym`, 6-state trace |
| `FileDocsAsideNoOptOut` | DiscoverTakeTheirs | `AsideRule <- AsideNoRule` | FD-7: her file set aside is not opted out; the next pass shares it | `PrivateStays`, 20-state trace |
| `FileDocsEditsOptOut` | DiscoverOptOut | `EditOK <- AnyEdit` | FD-6, decision 2: a view still bound when its file is opted out is editable; her keystrokes reach `B` through the peer's document of the same bytes | `PrivateStays`, 12-state trace |
| `FileDocsResumeByPresence` | DiscoverCrash | `NodeWritable <- AnyWritable` | FD-4 **as first written** (resolution 1 read `G`, round 1 item 5): no write-ahead mark; a node written, then removed while the crashed webview's `G` forgot it, is written again | `RemovalStays`, 11-state trace |
| `FileDocsNoResume` | DiscoverCrash | `ResumeOK <- NeverResume` | FD-4: a claim in flight is never resumed after a crash | `Converges`, 5-state lasso |
| `FileDocsPendingFreeOnly` | DiscoverCrash | `EdClaim <- EdClaimSettled` | FD-4 **as first written**: only the free claim is pending; a first change's claim cut by a crash is never published | `Converges`, 7-state lasso |
| `FileDocsResyncKeepsCopy` | DiscoverResync | `AdoptOK <- AdoptUnbound` | FD-6 « Resynchroniser » **as first written**: a node already bound suffixed is never adopted in place, one document shown twice | `Converges`, 13-state lasso |
| `FileDocsOptOutNoWait` | DiscoverOptOut | `OptOutWaitsFor <- NoWait` | FD-6, G2 **as first written**: the opt-out waits for a first change's claim only, not for a free claim | `OptOutWaits`, 4-state trace |
| `FileDocsOptOutKeepsDoc` | DiscoverOptOut | `DropsDocs <- KeepDocs` | FD-6, FD-4, decision 1 **as first written**: an opt-out, an abandoned or refused publication leaves her unpublished document in the repo; with the opt-out not waiting, the reviewer's trace | `PrivateStays`, 13-state trace |
| `FileDocsTreeIgnoresOptOut` | DiscoverOptOut | `TreeAvoids <- AnyTree` | FD-6, decision 3: while her opted-out file is away, the tree materializes the peer's node at its path | `OptOutNotShared`, 10-state trace |
| `FileDocsViewDocAny` | DiscoverOptOut | `ViewDoc <- AnyView` | FD-6, resolution 4, item 9: an opted-out file opens as a document | `Converges`, 24-state lasso |
| `FileDocsNoUnbind` | DiscoverOptOut | `Unbind <- NeverUnbind` | FD-6, resolution 4, item 9: a view open on a file being opted out keeps its document | `Converges`, 21-state lasso |
| `FileDocsNoMetaListed` | DiscoverReader | `MetaListed <- NoMeta` | FD-12 **as first written**, decision 2: `Listed` fires on a name change only; a file saved in place after the pass read it stays unshared | `Converges`, 6-state lasso |
| `FileDocsClaimIgnoresRetired` | DiscoverCrash | `RetiredOK <- AnyRetired` | FD-4, decision 5: Go keeps no retired record; after a crash lost `G`'s removal, her first change publishes the removed node again | `RemovalStays`, 13-state trace |
| `FileDocsRediscoverRemoved` | DiscoverRemove | `NotRemoved <- AnyRemoved`, `WriteOK <- AnyWriteOK`, `RetiredOK <- AnyRetired` | FD-1 condition 9, G4: nothing checks a removed node's genesis; a file a removal left with its bytes is discovered and the node written again | `RemovalStays`, 8-state trace |
| `FileDocsWriteIgnoresRemoval` | DiscoverRemove | `WriteOK <- AnyWriteOK` | FD-4, G4: the node write does not check `G` again; a removal that arrives after the pass is undone | `RemovalStays`, 8-state trace |
| `FileDocsWitnessDiscovered` | Discover | — | witness: another device projects a file a writer discovered | `NoDiscovered`, 9-state trace |
| `FileDocsWitnessDiscoverBoth` | DiscoverSame | — | witness: two devices discover and publish one document (ED-1) | `NoDiscoverBoth`, 5-state trace |
| `FileDocsWitnessOptOutHomonym` | DiscoverOptOut | — | witness: the node of her opted-out file's bytes shown suffixed beside it | `NoOptOutHomonym`, 9-state trace |
| `FileDocsWitnessOptOutRefused` | DiscoverOptOut | — | witness: an opt-out between the pass and the claim; the claim refused | `NoOptOutRefused`, 5-state trace |
| `FileDocsWitnessOwnedRefused` | DiscoverHomonym | — | witness: the listing shows a projected file before its record; the free claim refuses it | `NoOwnedRefused`, 11-state trace |
| `FileDocsWitnessResumed` | DiscoverCrash | — | witness: a crash between the steps; the claim in flight resumed | `NoResumed`, 6-state trace |
| `FileDocsWitnessRemovedClaim` | DiscoverCrash | — | witness: a removal releases a settled claim's path | `NoRemovedClaim`, 9-state trace |
| `FileDocsWitnessRemovedPending` | DiscoverCrash | — | witness: a claim in flight whose node was removed ends (released or retired) | `NoRemovedPending`, 7-state trace |
| `FileDocsWitnessAsideOptOut` | DiscoverTakeTheirs | — | witness: her file set aside is opted out (FD-7) | `NoAsideOptOut`, 12-state trace |
| `FileDocsWitnessPromotedDiscovers` | DiscoverReader | — | witness: a promoted reader's pass publishes its file (FD-3, « per unlock ») | `NoPromotedDiscovers`, 4-state trace |
| `FileDocsWitnessReadopted` | DiscoverResync | — | witness: after « Resynchroniser », the node bound suffixed is adopted in place and its copy removed | `NoReadopted`, 10-state trace |
| `FileDocsWitnessRediscoveredNew` | DiscoverRemove | — | witness: a file a removal left on disk, changed by her since, is discovered as a new file (G4) | `NoRediscoveredNew`, 8-state trace |
| `FileDocsFlushOverwrites` | DiscoverFlush | `Flushed <- FlushOverwrites` | FD-4, FD-6 **as first written** (round 2 item 1): the unpublished documents' text goes over her file with no merge, genesis-only ones included; a save she made since is lost | `NoClobber`, 4-state trace |
| `FileDocsNoRecover` | DiscoverFlush | `RecoverOK <- NoRecover` | FD-4 (round 2): keystrokes a crash left in an unpublished document are never taken up | `Converges`, 6-state lasso |
| `FileDocsFolderSuffixed` | DiscoverFolder | `TreeAvoids <- PlainOnly` | FD-6 « Projection » **as first written** (round 2 item 2): the tree takes the suffixed name even where her folder rule covers it | `OptOutNotShared`, 8-state trace |
| `FileDocsReleaseUnwritten` | DiscoverRemove | `ReleaseOK <- AnyRelease` | FD-4 « Règlement sans nœud » **as first written** (round 2 item 3): a claim whose node this device never wrote is released, her unchanged file deleted | `UserFileKept`, 8-state trace |
| `FileDocsSwapInFlight` | DiscoverTakeTheirs | `SwapSettled <- SwapInFlight` | ED-14, FD-7 (round 2): « Prendre la leur » while her claim is in flight after a crash; the claim's end retires the aside file, not opted out | `AsideOptedOut`, 16-state trace |
| `FileDocsWitnessHidden` | DiscoverFolder | — | witness: her folder rule leaves a node of `G` no name on her device (FD-6, FD-8) | `NoHidden`, 6-state trace |

The plan's `FileDocsDiscoverDiverged` (`DiscoverFree <- KeptToo`) has no row. A file a reader kept (ED-17) is
projected, so Go owns it, and it sits at the nominal path of its node. FD-1 conditions 2 and 9 both exclude it, and
`FileDocsDiscoverOwned` already shows the ownership check biting. `FileDocsResumeSettled` (a settled claim whose node
was removed published again) is gone with review round 1: Go now marks the node before writing it, so no settled
record lacks its node, and the mutant became equivalent to the sound model.

What the model showed in FD-4, FD-6 and FD-7, and the integrator's resolutions (2026-12-12, spec §4.10.1, plan §4,
ADR 0050, `docs/autonomous-decisions.md`):
1. **Resuming « when no node of `G` names the path »** wrote again a node that `G` held and lost to a removal. In
   that trace the claim is pending, the node is written and synced, the webview crashes before the attestation, a
   peer removes the node, and the pass resumes. Resolution: resume by the claimed genesis's identity, and write its
   node only if `G` never held it (superseded by review round 1, item 5 below).
2. **Only the free claim was pending.** A first change's claim (ED-3) cut by a crash before its node left the file
   owned, unpublished and undiscoverable, with its keystrokes (`FileDocsPendingFreeOnly`). Resolution: every claim of
   the sequence stays pending until `SettleClaim`, and resumption covers both (`EdClaim`).
3. **« Resynchroniser »** imported the file « as a new file », against FD-1 condition 9. With the same bytes the
   device showed one document twice (`FileDocsResyncKeepsCopy`). Resolution: it only lifts the rule, then the ordinary
   rules apply. Same bytes as a node at its path: adopted in place, and the suffixed copy goes under the hash check.
   Different bytes: an ED-14 homonym. No node: the next pass discovers it. Resynchronising the aside name is her
   choice too, which `AsideOptedOut` allows (found by that configuration).
4. **A view of an opted-out file was a document.** At the same bytes, that document is a peer's node's (ED-1's
   deterministic genesis), so an editable view sent her keystrokes out (`FileDocsEditsOptOut`, caught by
   `PrivateStays`). Resolution: an opted-out file is never bound to a document, and its view reads the disk (`ViewDoc`,
   `Unbind`). Privacy is structural, and no invariant changes.
5. **FD-7** did not say where a rule on the plain path goes when the opted-out file is set aside. Resolution: the rule
   moves with the file to its aside name (IG-5, rename), as modelled (`AsideRule`).

Review round 1 (blind Opus, then Gemini; 2026-12-12, same documents). Each trace was first reproduced by the model
(the mutant named, or a configuration without the fix), then fixed:
1. **An opt-out, an abandoned or a refused publication left her unpublished document in the repo**, and the opt-out
   raced a free claim. The reviewer's trace (claim refused by the opt-out, her keystrokes in the orphan document, a
   sync to the peer whose node has the same bytes) fails `PrivateStays` (`FileDocsOptOutKeepsDoc`). Resolution: the
   text goes to her file, then the document leaves the repo and its view closes; the opt-out waits for any publication
   of that file (`FileDocsOptOutNoWait`, `OptOutWaits`). The wait is a conformance property, not the privacy
   argument: once the documents leave, `p.mu` alone keeps the claim and the opt-out atomic.
2. **`Listed` fired on a name change only**: a file saved in place after the pass read it stayed unshared for good
   (`FileDocsNoMetaListed`, on `DiscoverReader` with one outside save). Resolution: FD-12's metadata change.
3. **The tree could materialize a node at an opted-out path** while her file was away (`FileDocsTreeIgnoresOptOut`,
   with `DeleteOwn`). Resolution: never at a covered path; the suffixed name.
4. **Resumption needs the claimed document**: Go's durable `claimedDoc` (spec FD-4; plan §3.4, vector and fuzz case).
   Text only: the model's `at[d][f]` already stood for it.
5. **`G`'s history is not durable**: `G`'s saves are debounced, so a crash may lose a removal of a node this device
   wrote, and resumption by `G` wrote it again (`FileDocsResumeByPresence`); a retired file, reopened and changed,
   published it again too (`FileDocsClaimIgnoresRetired`). Resolution: Go marks the node written before it goes to `G`
   and resumption never writes a marked node; a marked node gone from `G` retires the path, which Go refuses to claim
   while its bytes stay. `hist` is gone from the model.
6. to 8. FD-11 « tant qu'il garde son chemin » and its toast, one Go predicate for every exclusion (output folders:
   none today, `internal/typst/engine.go`, `internal/app/preview.go`), and FD-8's overflow settled with the file named
   in the banner: text and Go tests, nothing modelled.
9. `exc` shrinks when the copy is readopted; the reduction argument is rewritten as a left-mover argument
   (`AttestNow`); `FileDocsViewDocAny` and `FileDocsNoUnbind` now cover `ViewDoc` and `Unbind`.
- G1 (separators) is Go's. G2 is item 1. G3 makes `Resync`'s steps explicit (the path is due). G4: a removed node's
  file left with its bytes is never rediscovered (`FileDocsRediscoverRemoved`, `FileDocsWriteIgnoresRemoval`); changed
  bytes are a new file (`FileDocsWitnessRediscoveredNew`, `DiscoverRemove`). G5: the queue covers the free claim
  (item 1), FD-7 names the aside file as unowned, and `GenTexts` lifts the initial-texts abstraction for one outside
  edit.

Review round 2 (blind Opus, 2026-12-12). Each trace was reproduced first (the mutant named fails the property), then
fixed:
1. **« Text first to her file » overwrote a save made in her editor** (the reviewer's trace: a view open, a save, a
   refused claim or an opt-out). The model could not see it: `Flushed` was a union of atoms and no discovery
   configuration had an outside edit with a view or a leftover. Resolution: back to her file (above); FD-4's « no
   retry by merge » holds for discovery only. `FileDocsFlushOverwrites` writes the document's text alone and fails
   `NoClobber` in `DiscoverFlush`. The coordinator asked for the outside edit in `DiscoverOptOut`: there it grows to
   1 401 666 distinct states (368 s with 4 workers), past `mise run formal`'s budget with its eleven mutants, so
   `DiscoverFlush` carries it (only `A` holds the file). Adding the outside edit showed two more holes, both fixed:
   keystrokes a crash left in a document whose file then changed were taken up by nothing (`Converges`; now
   `Recover`, mutant `FileDocsNoRecover`), and « Prendre la leur » during a claim in flight after a crash let the
   claim's end retire the aside file, not opted out (`AsideOptedOut`; now `SwapSettled`, mutant
   `FileDocsSwapInFlight`, checked by `DiscoverTakeTheirs` with one crash).
2. **A folder rule covering the suffixed name**: FD-6 both required the suffixed name and forbade it. Resolution: no
   free name, the node stays in `G` with no file here, listed by the banner (`DiscoverFolder`;
   `FileDocsFolderSuffixed` fails `OptOutNotShared`; `FileDocsWitnessHidden`).
3. **A race decided whether her file was deleted**: a removal learnt during her claim released the path and deleted
   her unchanged file, never shared, while one learnt before the pass left it. Resolution: release only after this
   device wrote the node; `UserFileKept` now excuses only nodes its `G` held (`FileDocsReleaseUnwritten`).

Ninety-four runs (`INKWELL_TLA_ONLY='^FileDocs'`): 20 sound, 1 safety, 47 mutants, 26 witnesses (FM1a: 11 sound, 28 mutants, 13 witnesses), 12 min 16 s here without the cache inside `timeout 900 mise run formal` (2026-12-12, review round 2, through `heavy.sh`, default 2 workers; every other model's verdict reused; TLA shard 2/6), `FileDocsHomonymThree` alone 5 min 38 s (15 235 217 states, 3 015 185 distinct, depth 42: « Prendre la leur » now waits for the claim to settle). The configuration and mutant rows above are from that run.

### FileDocs, block FM1c-2a1 (spec §4.10.3, rules FO-2, FO-3, FO-4, FO-7, FO-9, FO-10)

A node was renamed before the run, every device knowing it, and a file with that node's first bytes is found at its
first path. `GenAt(d, t, r)` is the genesis at rank `r` (FO-1); `RankOf` is FO-2's one helper; `AdoptGen` is what
opening and adoption take the file for (FO-4); `RanksTried` the ranks a resumption computes again (FO-7);
`ResumeTimeout` a resumption out of time, which changes nothing. They are definitions, not constants: every
configuration written before has `MaxRank` 1 and no renamed node, and keeps its state space.

A rename may also come during the run, once, by the second device (`MoveNode`): the document it published at rank 2 of
the first path moves to the second one while the first device has the same file open, claims it, or is down. `MoveCopy`
moves the copies, `Follow` gives the open view to its node with what was typed (FO-9), `JudgedAgain` is FO-10's one
judgement, at the node's write and at each resumption, and `EndTaken` ends the claim « taken ».

Not covered: two renames during the run; a device that missed the rename of a folder (Vitest F3, `Tree.als`
`MissedRename`); what the page says of a text that moved (Vitest W1 to W5); a node whose document never arrives (Vitest
O3 to O5); FO-3's count and time, which the bound tests measure (Vitest B1 to B4).

| Property | Rule | Meaning |
|---|---|---|
| `MovedStays` | FO-2, FO-4 | a file found with the bytes and the first path of a renamed node never becomes that node, and that node's own file stays where it is |
| `PendingNeverRetired` | FO-3, FO-7 | a pending claim whose node was neither written nor removed is never ended: her file is never « retiré du projet » for having a rank, or for a search out of time |
| `NeverTakenFor` | FO-10 | a claim is never attested as a node that is elsewhere and that another device made |
| `TypedStays` | FO-9 | what she typed in a file not shared stays in the document it was typed in, once a node shows it under another name |
| `RenamedApart` | FO-9, FO-2 | the file left at the old path keeps its bytes and is published again, as a node of its own |
| `OneDocPerFile` (changed) | ED-1, FO-1 | one published document per (path, content, rank); among files not renamed, per (path, content) |

| Configuration | Result (TLC 2 workers) |
|---|---|
| `FileDocsRanked.cfg`: both devices find the file and publish it; `A` may type once | **exhaustive, no error**: 114 774 states, 33 253 distinct, depth 22, 15 s, liveness included |
| `FileDocsRankedCrash.cfg`: only `A` finds it, may type once, and her webview may crash once between the steps | **exhaustive, no error**: 125 209 states, 36 973 distinct, depth 23, 16 s, liveness included |

| `FileDocsRankedLate.cfg`: both devices find the file, and `B` renames its node during the run | **exhaustive, no error**: 112 028 states, 33 536 distinct, depth 30, 16 s, liveness included |
| `FileDocsRankedLateCrash.cfg`: `B` finds it and renames its node; `A` has the same file open, types once, and her webview may crash once | **exhaustive, no error**: 945 852 states, 229 695 distinct, 2 min 7 s with 6 workers, liveness included |

Both devices with the file and the crash together: 428 582 distinct states, no error, 3 min 30 s; split in two for that.
With the rename during the run, both finding the file and typing: 398 979 distinct, no error, 2 min 4 s with 6 workers;
the crash added to that passes 400 000, so `RankedLate` has no keystroke and `RankedLateCrash` one device that finds.
`RenamedApart` excuses a path her own claim retired after a crash between its mark and its node (FD-4), and `TypedStays`
the keystrokes FD-4 sends back to her file at that same end.

| Mutant, witness | Config | Anchor (config line) | Broken rule | Caught by (TLC) |
|---|---|---|---|---|
| `FileDocsAdoptByGenesis` | Ranked | `AdoptGen <- ByGenesis` | FO-4: a file is taken for the renamed node its bytes founded (today's `#make`, finding 8); its copy at the new name is removed | `MovedStays`, 3-state trace |
| `FileDocsRankedClaimRetired` | RankedCrash | `RanksTried <- FirstRankOnly` | FO-7: a resumption computes rank 1 alone (today's `#resume`) | `PendingNeverRetired`, 5-state trace |
| `FileDocsTimedOutClaimRetired` | RankedCrash | `TimeoutEnds <- EndsOnTimeout` | FO-3, FO-7: a resumption out of time ends the claim | `PendingNeverRetired`, 5-state trace |
| `FileDocsWitnessRanked` | Ranked | — | witness: the file is published at rank 2 | `NoRankedPublished`, 4-state trace |
| `FileDocsWitnessRankedResumed` | RankedCrash | — | witness: a claim of rank 2 cut by a crash is resumed | `NoRankedResumed`, 5-state trace |
| `FileDocsAttestsMoved` | RankedLate | `JudgedAgain <- NotJudged` | FO-10: the id is not judged again; the claim is attested as the renamed node's | `NeverTakenFor`, 9-state trace |
| `FileDocsClaimsMoved` | RankedLate | `ClaimsHere <- ClaimsAnywhere` | FO-9, FO-10: an open file is claimed for the node of its document, now elsewhere | `NeverTakenFor`, 8-state trace |
| `FileDocsTypingLeaves` | RankedLateCrash | `FollowKeeps <- TypingLeaves` | FO-9: the view follows its node and what she typed goes back to the file of the old path | `TypedStays`, 11-state trace |
| `FileDocsWitnessFollowed` | RankedLateCrash | — | witness: a view with a keystroke follows a node renamed meanwhile | `NoFollowedTyped`, 11-state trace |
| `FileDocsWitnessTakenEnd` | RankedLate | — | witness: a claim ends « taken » | `NoTakenEnd`, 9-state trace |

One hundred and eight runs of `^FileDocs` since this block: 24 sound, 1 safety, 53 mutants, 30 witnesses.

### FileDocs, block FM1b-4k (spec §4.10.1 FD-4, « Quitter le document »; §4.10.3 FO-2, FO-10)

A return to the file took one step in every configuration above, so nobody could type during it: the model said that
what she typed was safe, and the code lost it. With `LateKeys`, `Abandon` and `EndClaim` only begin the return (stage
`return`); `ReturnEnd` writes the text and drops the document; `TypeLate` is a key typed between the two. `late[d]` is
what the view holds for its next document (`PendingText` in the code), and `LandLate` gives it to the document that the
file has by then, or to the file. `LateKeys` is a definition, FALSE in every earlier configuration, whose state space
does not change. `Starts` says which first change begins a publication: one in a document that no node of G names
**now**. `OpenGen` is the document an open file takes (FO-2): past a renamed node's rank, as before, and past a removed
one's; the configuration has two ranks for that, and with one rank `OpenGen` is what it was.

Found by the first run: with one rank, a file opened again after the removal of its node showed that node's document,
with what had been typed in it, and nothing wrote it to the file (10 states). That is defect 3 of the block; `OpenGen`
followed.

Abstracted: `LandLate` is one step, for an ordinary first edit that the rules above govern; a device has one view, which
leaves with its document, so an editor still on the screen after its file was left is Vitest's (A11 to A17). Not
covered: the exclusion, a removal and a crash in one run (each two of them are); a removal and a crash with liveness;
two returns under way on one device; a return that fails (Vitest A10); « Prendre la leur » during a return (Vitest A8);
the copy's place and time of writing (Vitest A9); anchors, which the model does not have (Vitest P5, G2, G3).

| Property | Rule | Meaning |
|---|---|---|
| `NoClobber` (changed) | FD-4 | what she typed is in a document, in a file, or in the view that will write it (`late`) |
| `TypedOnItsWay` | FD-4, FO-2 | what she typed in the open view of a document G does not name is on its way, to a node or back to her file |
| `Settled` (changed) | FD-4 | at rest no view still holds a key of hers |

| Configuration | Result (TLC 2 workers) |
|---|---|
| `FileDocsReturn.cfg`: `B` finds the file, publishes it and may remove its node; `A` opens the same file, types, types again during the return, and may exclude it | **exhaustive, no error**: 80 178 states, 27 402 distinct, depth 26, 9 s, liveness included |
| `FileDocsReturnCrash.cfg`: the same without the removal, and her webview may crash once between any two steps | **exhaustive, no error**: 253 091 states, 68 422 distinct, depth 26, 27 s, liveness included |
| `FileDocsReturnRemovedCrash.cfg`: the removal and the crash in one run, without the exclusion; safety only | **exhaustive, no error**: 3 703 043 states, 1 036 939 distinct, depth 34, 3 min 35 s, every invariant |

| Mutant, witness | Config | Anchor (config line) | Broken rule | Caught by (TLC) |
|---|---|---|---|---|
| `FileDocsLateInLeftDoc` | Return | `LateKept <- LateInLeftDoc` | FD-4: the view stays on the document for the whole return, and the keys typed meanwhile leave with it (`#abandon` before this block) | `NoClobber`, 11-state trace |
| `FileDocsOpensRemoved` | Return | `OpenGen <- RemovedToo` | FO-2: a file with a removed one's bytes opens on that one's document (`#make` before this block) | `TypedOnItsWay`, 9-state trace |
| `FileDocsWitnessLateKey` | Return | — | witness: she types during a return | `NoLateKey`, 10-state trace |
| `FileDocsWitnessRemovedTyped` | Return | — | witness: she types in a file with a removed one's bytes | `NoRemovedTyped`, 8-state trace |

The other half of defect 3 breaks nothing alone: with `Starts` counting a document G named once as shared
(`isFileDocument` before this block) and `OpenGen` as it is now, no invariant falls (27 402 distinct states). What is
needed is that an open file never takes a removed node's document.

One hundred and fifteen runs of `^FileDocs` since this block: 26 sound, 2 safety, 55 mutants, 32 witnesses.

## SessionMove (block NI5, spec §8.6 rule H-21, §8.7.4-§8.7.5: a relayed session moves to an open direct connection, however many moves are abandoned)

Rule and cause: `docs/plans/2026-12-14-ni5-session-move-liveness.md` §2 and §4. `SessionMove.tla` models one side of
one peer pair, with the direct connections (`nd`), two circuits named by their H-15 role (`cK` kept, `cD` duplicate)
and where the session's stream runs (`sess`: `keep`, `dup`, `direct`, `none`) kept apart, which `DirectUpgrade.tla`
merges. The environment opens and closes direct connections, kills circuits and opens new ones, picks where an
opening lands (P-17), and makes each move (« passage au direct ») succeed or fail:
every abandon class of §8.7.4 (refusal, capacity, membership, 15 s without an ACK, lost connection) is one failure.
With `FailFinite`, only `MaxFails` moves that could succeed fail; without it any number do. Time is a set of
countdown timers (Lamport, [« Real Time is Really Simple »](https://lamport.azurewebsites.net/pubs/charme2005.pdf);
TLA+ FAQ, [modeling time](https://docs.tlapl.us/_export/raw/learning:faq:modeling_time)): `due` is the move timer
(Tick waits while a move is due, so an immediate trigger takes no time), `age` the time of the move in flight (Tick
waits at `Budget`, the open and ACK budget). Scale: `Base` = 1 s, `CapT` = 30 s cap, `Budget` = 15 s. Two kinds of
move share the one in-flight slot: a direct move (`maybeUpgrade`) and the H-15 move off the duplicate onto the kept
circuit (`resolveDuplicate`), which starts only while no direct connection is open; a direct connection arriving
while either is in flight, or while the old stream of a successful move is retired, cannot start its own move (its
trigger is dropped). Triggers of a direct move, all through one entry point with the same guards: a new direct
connection, the end of an opening, the end of a retirement, and the retry timer. The k-th abandon since a reset,
of either kind, arms `Base · 2^(k-1)`, capped, ± 25 % (integer bounds `ceil(0.75 B)..floor(1.25 B)`).
Safety properties are invariants over a ghost set `viol` that records, on each step, an observation that failed (a
history variable never read by the rules), so every one is a state invariant TLC names.

Not covered: the other side (its moves are the environment's successes and failures; its own H-15 move and the
closing of the duplicate are DirectUpgrade's), how long a retirement takes (Tick waits for its end, so
`ResetOnNewDirect`'s bound assumes the old stream closes at once), H-15's 1 s recheck (weakly fair, untimed), which
direct connection a move uses when several are open, DCUtR (DirectUpgrade), the logged abandon class (Go tests).

| Property | Rule | Meaning |
|---|---|---|
| `OneMove` (S1) | H-21 « au plus un passage en cours par pair » | never two moves in flight, direct or H-15 |
| `MoveSilent` (S2) | §8.7.4, §8.7.5 « session inchangée, aucun événement » | a move, abandoned or not, changes no announcement (no PeerDown, no PeerUp) |
| `Paced` (S3) | H-21 backoff | a direct attempt with no reset since the last abandon (of either kind) starts at least `ceil(0.75 · Base · 2^(k-1))` (capped) after it |
| `NoMoveWithoutDirect` (S4) | H-21 « jusqu'à ce que … aucune connexion directe à ce pair ne reste ouverte » | an attempt starts only with the session on a circuit and a direct connection open |
| `ResetOnNewDirect` | H-21 reset of k | after a new direct connection with the session on a circuit, an attempt starts within `Budget + floor(1.25 · Base)` (the move in flight, direct or H-15, ends, then the first backoff or the end of the retirement), unless the session leaves the circuits or no direct connection is left |
| `EventuallyDirect` (L1; weak fairness on Tick, starting or dropping a due move, a move's end, an opening's end) | H-21 | under `FailFinite`, `<>[](nd > 0) => <>[](sess = "direct")`: the circuits may live or die |

| Configuration | Result |
|---|---|
| `SessionMove.cfg`: `FailFinite`, MaxFails 3, InitDirect {0, 1}, InitDup {FALSE, TRUE}, MaxDirect 2, MaxArrivals 2, MaxCloses 2, MaxCircDeaths 1, MaxCircOpens 1, Base 4, CapT 16, Budget 2 | **exhaustive, no error**: 2 003 854 states, 343 950 distinct, liveness included, 9 s |
| `SessionMoveAnyFail.cfg`: the same without `FailFinite` (moves fail without end), invariants only | **exhaustive, no error**: 956 148 states, 144 986 distinct, 1 s |

Mutants (`mutants/SessionMoveMutants.tla`, constants of `SessionMove.cfg`, each config overrides one rule of the sound
model, anchor = the override line in the config; the sound module is never edited):

| Mutant | Anchor (config line) | Broken rule | Caught by |
|---|---|---|---|
| `SessionMoveOneShot` | `RearmOnAbandon <- NoRearm` | no attempt after an abandoned move (the code before NI5) | `EventuallyDirect` |
| `SessionMoveNoBackoff` | `RetryDelays <- AtOnce` | an abandoned move is retried at once | `Paced` |
| `SessionMoveNoReset` | `ArrivalReset <- KeepM` | a new direct connection does not reset k (it arrives while a move is in flight; the next wait is the capped one) | `ResetOnNewDirect` |
| `SessionMoveTwoMoves` | `OneInFlight <- AnyInFlight` | no in-flight guard | `OneMove` |
| `SessionMoveMoveEvent` | `AbandonEmitsDown <- EmitDown` | an abandon emits PeerDown | `MoveSilent` |
| `SessionMoveRetryWithoutDirect` | `TimerRecheck <- NoRecheck` | the retry timer fires after the direct connection closed and still opens | `NoMoveWithoutDirect` |
| `SessionMoveCircuitNoRetry` | `RearmOnCircuitAbandon <- NoCircuitRearm` | an abandoned H-15 move arms no timer: a direct connection that arrived during it is never used (TLC's trace: arrival during the H-15 move, then its abandon) | `EventuallyDirect` |
| `SessionMoveNoRetireTrigger` | `RetireKick <- NoRetireKick` | the end of a retirement triggers no direct move: a trigger dropped during the retirement is lost, and the stream change before it stopped the timer, so the timer does not mask it (TLC's trace: the session's direct connection closes during the retirement after a direct move, the session reopens on a circuit) | `EventuallyDirect` |

Ten runs (`INKWELL_TLA_ONLY='^SessionMove' ./scripts/tla-check.sh`): 1 sound, 1 safety, 8 mutants, 29 s in all
(2026-12-14, through `heavy.sh`, 2 workers; TLA shard 6/6).

## BlobArrival (block FM1b-0, spec §4.10.2 rules BN-5, BN-7 to BN-10: a joiner brings in a blob node's bytes and writes its visible copy; block FM1b-2d, BN-11 and ED-14 amended: a binary file replaced outside Inkwell; block FM1b-5, BN-13: going back to an earlier version; block FM1b-4f3b, BN-8 and BN-10: one state per path, a copy deleted outside Inkwell is due again once read absent)

Plan: `docs/plans/2026-12-14-fm1b-blobs-on-join.md` §2 and §3; FM1b-2d: `docs/plans/2026-12-15-fm1b2d-outside-replace.md`
§2 and §3. `BlobArrival.tla` models one device R and one blob node
of G as R reads it: a path, a content (the blob's hash), whether its declared size is forged (BN-1: one scalar
`blake3:<hex>:<size>`, so hash and size never come from two writers), and the writer of that content (BN-7). Two other
devices (holders) connect and leave, replace the content (after R's own write or concurrently with it, see BN-5 below),
and move the node. Any writer may forge a size (full Byzantine writers, §4.10.1 « Sécurité »):
`Byz` names the holders that misbehave on the bulk lane (forged slices, a false length, `missing` while holding the
bytes, silence), not the writers, so an honest holder may serve the bytes of a node whose size its own writer forged.
The person edits files outside Inkwell (another process: at any step, during a publication too) and answers the ED-14
banner: « Garder le mien » republishes her own replacement that lost, « Prendre la leur » sets her file aside (her
replacement, or a file she changed outside Inkwell) and makes the copy due again. A blob is `NG` groups (16 KiB in
bulk/2.0.0), each `absent`, `good` (verified by Bao) or `bad` (kept only by a mutant); verified groups only go from
absent to present (iroh-blobs DESIGN.md), so a download resumes from any holder. The size is authenticated only by the
slice that reaches the end of the blob (Bao; §8.1, ADR 0023): R settles a disagreement by asking for that last group,
which an honest holder proves (the node lied) and a liar cannot (the holder's fault); this exchange is one step. The
copy is published in three steps with edits allowed between them (BN-10): `WriteStart` (checks, then streams to a
temporary file), `Recheck` (compares the file at the path again; changed: nothing is published), `Publish` (an
exchange that keeps the replaced file when it is not Inkwell's: `renameat2(RENAME_EXCHANGE)`, `renamex_np(RENAME_SWAP)`,
`ReplaceFileW` with a backup name). Safety properties that judge a write are invariants over a ghost set `viol`, set
from the ground truth `Edited(p)` (never a rule, so no mutant blinds it); `kept` and `seenAt` are ghosts too.
Fairness (Lamport, *Specifying Systems* ch. 8; `WF` suffices because each action is continuously enabled once the
environment, bounded, has stopped): weak fairness on G reaching R, on every step of R, and on the honest holders'
answers; none on the person, the Byzantine holders or the rest of the environment.

FM1b-2d (BN-11) extends the same module rather than adding a sibling: the rule changes the outcome of steps the module
already has (the outside edit, the ED-14 answers, the writes that record `rec`), so a sibling would have to override
most of them. R either writes or only reads (`canWrite`, ED-11, fixed at the start). `base[p]` is the content R last
wrote or adopted at `p`, recorded in the same step as `rec` (`Publish`, `Adopt`); a publication from the path becomes
the base when its bytes are adopted (the claim's settle, the one write that also records the SHA-256); setting a file
aside clears both. Her outside bytes, once in the store, are the content `EditHash`, which no peer writes. The FD-3
pass (`Found`) judges a file changed outside Inkwell at the node's path: a writer whose node content is still the base
puts the bytes in the store (`PutBlob`, a free claim); otherwise the file is held and the banner asks (`asked`). The
webview then writes the node (`WriteNode`) only if the content is still the base at that instant: the check and the
write of G are one step of the webview, and a version that arrived between `PutBlob` and that write leaves her claimed
file held (BN-5). A new version clears `asked` (`Rejudge`), so a held file is judged again: if the content came back
to her base, the question goes and her file is published. A move applies ApplyTree: Inkwell's unchanged copy is
renamed to the free new path with its record and its base (`BaseOnRename`), and « Annuler » follows it. « Annuler » (`Undo`) republishes the
base while her version is still the node's content and sets her file aside (`aside`). The ground truth of a
divergence is the ghost `orig[p]`: the version her file at `p` stems from (the file her edit replaced, `None` if she
created it, or the content she published from there), independent of `base`, so a mutant that corrupts `base` is
judged against it. One edit is one content, so the configurations that publish keep `MaxOutside` at 1.

BN-5 amended (FM1b-2d, a gap found by implementation: the settle of her claim made her published version « Inkwell's
copy », so a concurrent winner that arrived later overwrote it silently). Concurrency is causal, read from G, never
inferred from local state: G's `content` key holds, as Automerge does, every value written concurrently until a later
write that saw them supersedes them (`getConflicts` returns the losing values beside the winner, keyed by
`counter@actor`; the winner, by operation ID, is the same everywhere; Automerge, « Conflicts »). `ownVal` is the value of
R's last write of `content` (`WriteNode`, « Garder le mien », « Annuler »), `ownLive` whether that write is still one of
the key's values. A peer's replacement is either sequential (it saw R's write and supersedes it) or concurrent with
R's write, then the current winner (it wins here; R's value stays a losing conflict); a concurrent replacement that
loses to R's changes nothing R projects (the peer's own BN-5) and is not modelled. The claim of a published version
settles (`Settle`: record and base become her version) whatever version came since, as `SettleClaim` does; her settled
file is then judged by `OwnLoss`: R's own write still among the conflicts and not the winner, so the file is not Inkwell's
to write and the banner asks. « Garder le mien » is a write that saw both values (it supersedes the conflict); « Prendre
la leur » sets her file aside and the winner's copy lands. The ground truth `ConcLoss` reads G's causal state
(`ownVal`, `ownLive`), which only actions change, never a rule operator, so a mutant of `OwnLoss` cannot blind it.

BN-13 (FM1b-5, `docs/plans/2026-12-15-fm1b5-blob-versions.md` §2 and §3) extends the same module: going back to an
earlier version writes `content`, which other writers change at the same time. `RestorePick(c, f)` is the click:
ReviveBlob confirms the store holds `c`, one of G's versions (`hist`, BN-12), and marks it recent; `shown` is the winner
the list showed; `f` is the historical value's size flag (any writer may have forged it). `RestoreWrite` is the webview's
change of G: `content` = `c` only if the winner is still `shown` (`onlyIfHash`), with the store's size, never the disk
(BN-10 writes the copy); otherwise nothing is written. `Collect(c)` is the store dropping a version that is neither
current nor revived (`UnreferencedTTL`). `MaxRestores` is a definition (0), set to 1 by `BlobArrivalRestore.cfg`, and
`Collect` and `hist` act only there, so the configurations written before FM1b-5 keep their state spaces. Two rules
the restore made reachable, each with its mutant: « Annuler » (BN-11) also revives the base first and writes nothing
when the store no longer holds it (`UndoHeld`; `UndoUnheld`: G came back to a base whose bytes were collected, her edit
was published, « Annuler » names bytes this device no longer holds); a restore ends a pending « Annuler »
(`RestoreEndsUndo`, its toast replaces the previous one; `RestoreKeepsUndo`: a stale « Annuler » sets Inkwell's copy
aside instead of her bytes). Abstractions: a version whose copy is on disk, or the base « Annuler »
republishes while its toast lives (10 s against 30 days), is not collected; the revive lasts until the write (1 h
against milliseconds). BN-11's re-judgement, extended (a gap of the FM1b-2d model,
reached there with `MaxRepl` 2, by a restore with 1): her bytes the FD-3 pass put whose node write lost
(`WitnessLostRace`; `lost`) are judged again on each new version like any held file, so when G's content comes back to
their base they are published (`JudgeAgain`: the node write is due again, `RejudgeUnwritten`), never kept asked;
mutant `KeepUnwrittenAsked`. `QuestionOnlyOnDivergence` also counts R's own write that lost to a concurrent one and
that her file holds (`ConcLoss`) as a divergence by construction, whatever `orig` says: `orig` follows her edits, not
the copies of R's own writes (« Annuler », a restore), so it is stale under such a copy.

FM1b-4f3b (`docs/plans/2026-12-20-fm1b4f3b-blob-path-state.md` §1 and §2) extends the same module, as the
integrator chose: the defects (a path written and held for one version, a deleted copy rewritten only at a restart)
live in steps the module already has. `RemoveOutside(p)` is the person deleting, outside Inkwell, Inkwell's copy or
her edit held under the banner; `GiveBack(p)` is her putting the node's bytes back over that held edit (the copy
Inkwell wrote there: the model names her edits `Outside` and judges no other version on disk). Both share the budget
`MaxRemoves`, a definition at 0 like `MaxRestores`, set to 2 by `BlobArrivalRemove.cfg`. Her claimed file, an edit not
yet judged and a file « Annuler » can still act on are left out, since deleting them withdraws her own publication
(BN-11), not a copy (spec BN-10 says so). `Release(p)` is R reading absent a done
path whose record survives (the watcher reports a deleted owned file, `BlobState` reads it; weakly fair): the copy is
due again (`Released`), so `WrittenOncePerPath` counts a rewrite after the release as a new write. A file Inkwell set
aside or moved has no record, so `Release` never stands in for « Prendre la leur » (`DueAgain`, mutant
`HeldLatches`). Two consequences the deletion made reachable, each found by TLC on `BlobArrivalRemove.cfg`: the base
outlives the deletion, so a file she then writes at the path stems from the deleted copy (the ghost `orig` reads the
surviving record, else `PublishOnlyUnmoved` would flag a legitimate publication); and a path absent at the recheck is
published as `Project.publishAbsentLocked` does, by a rename without replacement (`wr` = `"absent"`,
`AbsentNoReplace`, `NoReplace`): a file she creates in the last window stays, where the exchange the model used for
every path moved it away and her edit never reached G (`EditReachesAll`, mutant `AbsentExchanged`). The second is a
model correction, not a rule change: Go already does it. It changes the state counts of every configuration (a write
over an absent path keeps its recheck's outcome in `wr`) and needs `BlobArrivalPlainRename` to run with one
replacement (the edit lands on a copy being replaced). A held path (`asked`) read gone or holding the node's bytes is
held no more (`ReleaseHeld`: `HeldGoneReleased`, `HeldVisibleReleased`; no record required, since « Prendre la leur »
clears `asked` itself), and `Adopt` then records a file holding the node's bytes as the copy; `HeldReleasedOnRead`
says the banner never keeps asking about a file that left or that is the node's version. `ReleaseHeld` runs in every
configuration (`asked` and an absent file also meet after « Annuler »); it adds transitions, and of the distinct
states only `BlobArrivalRestore`'s (567 562 to 567 652).

BN-8's table, row by row (spec §4.10.2), and the actions that take it:

| From | Event (spec) | To | Model |
|---|---|---|---|
| vu | blob already in the store | size check, then vérifié or faute de taille | `HaveIt` |
| vu | over the file bound | trop gros | not covered (header) |
| vu | otherwise | voulu | `Want` (`idle` → `fetching`) |
| voulu | a holder can be asked | en cours | `Ask` (`AuthorRule`) |
| voulu | project quota | confirmation | not covered (header) |
| en cours | verified slice | en cours | `Slice` |
| en cours | holder leaves, silent, `missing`, fault | next holder, from the verified groups; none: en attente | `Lost`, `Timeout`, `Missing`, `BadSlice`, `LieSize`, `NewRound`, `NoPeer` |
| en cours | size contradicted and proven | faute de taille | `Slice` (`SizeChecked`) |
| en cours | every group present, whole hash checked | vérifié | `Finish` |
| en attente d'un détenteur | a peer joins or leaves, or the wait | voulu | `Want` after `NoPeer` (`RetryNoPeer`; the wait's length is not modelled) |
| vérifié | path free or Inkwell's | visible (written once) | `WriteStart`, `Recheck`, `Publish` (`NoReplace` when her file appeared on an absent path) |
| vérifié | the file has these bytes | visible (adopted) | `Adopt` |
| vérifié | changed outside Inkwell from another base, or hers | tenu | `Found` (`asked`), `Question` (claimed, `OwnLoss`) |
| tenu | « Prendre la leur » | vérifié, due again | `TakeTheirs` (`DueAgain`) |
| tenu | « Garder le mien » | vu (new version) | `KeepMine` |
| tenu | read absent | vérifié, due again | `ReleaseHeld` (`HeldGoneReleased`, `Released`) |
| tenu | read visible (the node's bytes) | visible (adopted) | `ReleaseHeld` (`HeldVisibleReleased`), then `Adopt` |
| visible | changed outside, content = base, writer | published, vu | `Found`, `WriteNode` |
| visible | changed outside, reader | tenu | `Found` (`asked`) |
| visible | deleted outside Inkwell, read absent | vérifié, due again | `RemoveOutside`, then `Release` (`Released`) |
| visible, faute de taille, trop gros | new version or new path | vu | `Replace`, `Move`, `KeepMine`, `Undo`, `WriteNode`, `RestoreWrite` (`Reset`, or `done' = {}`) |

Not covered, and how `NeverOverOutsideEdit` relates to FileDocs' `NoClobber` and `UserFileKept`: the model's header
(`BlobArrival.tla`), the one place it is written.

| Property | Rule | Meaning |
|---|---|---|
| `VisibleOnlyVerified` | BN-10 | every visible copy Inkwell wrote holds a stored, verified, whole blob of a node with a true size |
| `OnlyVerifiedKept` | BN-8, BN-10 | the partial store keeps only verified groups (a resumed download trusts them) |
| `NeverOverOutsideEdit` | BN-10, BN-5 (ED-14) | no copy is published over the person's file (changed outside Inkwell, created by her at a path only G reserved, or her own replacement that lost) present when the publication is rechecked |
| `OutsideEditNeverLost` | BN-10 | bytes the person wrote are never destroyed, even by an edit in the last window before the exchange: the replaced file is kept |
| `WrittenOncePerPath` | BN-10 | a path is written once per node version until it is released (« Prendre la leur », its file read absent: FM1b-4f3b), never over the bytes it already holds (a file that has them is adopted) |
| `ForgedSizeIsFault` | BN-9 | a node with a forged size is never stored as arrived nor made visible, and no honest holder is blamed |
| `NoFalseSizeFault` | BN-9 | only a proven mismatch makes a size fault: a lying holder cannot fault an honest node |
| `ResumesFromOtherHolder` | BN-8 | a verified group stays verified whoever leaves: the fetch resumes elsewhere, never restarts |
| `AuthorFirst` | BN-7 | each round of a fetch asks the writer of the content first when it can be asked |
| `HeldReleasedOnRead` (liveness, FM1b-4f3b) | BN-8 | `<>[](\A p : p \in asked => disk[p] \notin {None, hash})`: a held path read gone or holding the node's bytes is held no more; the banner never keeps asking about a file that left or that is the node's version (`BlobArrivalRemove.cfg` only) |
| `HolderYields` (liveness) | BN-8 | `<>[]Supplied => <>[](Visible \/ Held)`: once G is read, the size is true and an honest holder of the bytes stays connected (or R stores them), the visible copy ends at the node's path, unless the person's own file or an outside edit holds that path (the ED-14 banner); after « Prendre la leur » it is due again, and after a deletion outside Inkwell once read absent (FM1b-4f3b, `BlobArrivalRemove`) |
| `QuestionOnlyOnDivergence` | BN-11, ED-14 amended, BN-5 | the banner (at the node's path, where « Garder le mien » and « Prendre la leur » act; since FM1b-2d her file left at a path the node moved away from is ApplyTree's, not covered) asks a writer only on a divergence: the node's content is not the version her file stems from (`orig`); her claimed file whose replacement lost (BN-5) is one by construction, and so is R's own write that lost to a concurrent one and that her file holds (`ConcLoss`, FM1b-5); her own published version that a later version superseded (it saw hers: sequential) is not one (FM1b-2d); her bytes whose node write lost are judged again when G comes back to their base, never kept asked (FM1b-5) |
| `PublishOnlyUnmoved` | BN-11 | a file changed outside Inkwell is published only while the node's content is still the version it replaced, and « Annuler » never republishes the base over a version that came after hers |
| `ReaderNeverPublishes` | ED-11, BN-3, BN-11 | a reader never publishes: no found file, no « Garder le mien », no undo |
| `UndoLosesNothing` | BN-11 | after « Annuler », her edited bytes are set aside (or still in a file) |
| `ConcurrentLoserAsked` | BN-5 (ED-14), FM1b-2d | when R's own published version lost to a concurrent replacement (`ConcLoss`: still a losing conflict of `content`) and her file holds it, no copy is published over it and, at the node's path, the banner asks, whether her claim has settled or not; her answer resolves it (« Garder le mien » supersedes the conflict, « Prendre la leur »: `HolderYields`) |
| `OwnWriteHeld` | BN-13, BN-3 (FM1b-5) | every value R writes in G (going back to a version, « Annuler », the node write of a found file) is in its store at that write, so G never names bytes nobody holds |
| `OwnWriteTrueSize` | BN-13, BN-9 (FM1b-5) | a content R wrote carries the blob's length, the store's, never a historical size string: no size fault is counted against R's own write |
| `EditReachesAll` (liveness) | BN-11 | `EditOnUnmoved(p) ~> (hash = EditHash \/ path # p \/ orig[p] # hash)`: a writer's edit outside Inkwell on an unmoved node becomes the node's content in G (the one every device projects), unless another version comes first (then the banner) or the node moves away from her file |

| Configuration | Result |
|---|---|
| `BlobArrival.cfg`: honest holders `h1` (writer) and `h2`, contents `ca` `cb` `ce` (`EditHash`), paths `p` `q`, `NG` 2, true sizes, R a writer, `OwnRepl` {FALSE, TRUE}, 1 replacement, 1 move, 2 flaps, 1 outside edit | **exhaustive, no error**: 6 049 366 states, 1 871 886 distinct, depth 36, liveness included, 154 s with 4 workers since FM1b-4f3b (FM1b-5: 1 935 354 distinct, 159 s; BN-5: 1 890 326 distinct, 3 min; BN-11: 953 337 distinct, 1 min 30 s; FM1b-0: 969 570 states, 8 s) |
| `BlobArrivalByz.cfg`: the writer `h1` is Byzantine, sizes may be forged (at the start and in the replacement), R a writer, no move, no outside edit | **exhaustive, no error**: 141 078 states, 50 344 distinct, depth 26, liveness included, 5 s |
| `BlobArrivalByzHolder.cfg`: the writer `h1` honest, `h2` Byzantine, true sizes (forged ones are `BlobArrivalByz`), R a writer, her own replacement, 1 replacement, 1 move, 1 outside edit | **exhaustive, no error**: 11 841 593 states, 3 690 157 distinct, depth 37, liveness included, 333 s with 4 workers since FM1b-4f3b (FM1b-5: 3 814 639 distinct, 325 s; BN-5: 3 722 241 distinct, 7 min; BN-11: 1 891 380 distinct, 2 min 53 s; FM1b-0: 1 968 204 states, 16 s); TLA shard 4/6 since FM1b-2d |
| `BlobArrivalReader.cfg` (FM1b-2d): `BlobArrival.cfg` with R a reader, no own replacement | **exhaustive, no error**: 400 351 states, 139 003 distinct, depth 32, liveness included, 11 s since FM1b-4f3b (146 419 distinct before) |
| `BlobArrivalRestore.cfg` (FM1b-5): one honest holder `h1`, path `p` (no move: a restore reads the path only for the banner), `NG` 1, true sizes at the start, a replacement's size may be forged, R a writer, `OwnRepl` {FALSE, TRUE}, 2 replacements (G comes back to the base of her unwritten bytes: the FM1b-2d gap), 1 flap, 1 outside edit, `MaxRestores` 1, the store collects; every property, plus `OwnWriteHeld` and `OwnWriteTrueSize` | **exhaustive, no error**: 2 109 007 states, 567 652 distinct, depth 40, liveness included, 34 s (4 workers) since FM1b-4f3b (574 745 distinct before) |
| `BlobArrivalRemove.cfg` (FM1b-4f3b): one honest holder `h1`, path `p` (no move), `NG` 1, true sizes, R a writer or a reader (`CanWrite` {FALSE, TRUE}), `OwnRepl` {FALSE, TRUE}, 1 replacement, 1 flap, 1 outside edit, `MaxRemoves` 2 (a deleted copy, her held edit deleted or given back: written and held for one version, a second deletion of the rewritten copy); every property, `HeldReleasedOnRead` included | **exhaustive, no error**: 75 594 states, 34 969 distinct, depth 33, liveness included, 2 s (4 workers) |

Mutants (`mutants/BlobArrivalMutants.tla`; each config overrides one rule of the sound model, anchor = the override
line in the config; the sound module is never edited). Each runs on the smallest constants its counterexample needs:
one honest holder `h1` (the writer), contents `ca` `cb` `ce` (`EditHash` = `ce`), path `p`, `NG` 1, true sizes, R a
writer, nothing else, plus what the « Constants » column adds:

| Mutant | Anchor (config line) | Constants | Broken rule | Caught by |
|---|---|---|---|---|
| `BlobArrivalAnyFirst` | `AuthorRule <- AnyFirst` | `h2` | any holder is asked first, not the writer of the content (today's `Service.pick`; TLC's trace: R asks `h2` first while the writer is connected) | `AuthorFirst` |
| `BlobArrivalKeepBad` | `BadSliceKept <- KeepBad` | `h1` Byzantine | a slice is kept without its Bao check | `OnlyVerifiedKept` |
| `BlobArrivalSizeUnchecked` | `SizeChecked <- NoSizeCheck` | forged at the start | a slice's length is not compared with the declared size | `ForgedSizeIsFault` |
| `BlobArrivalStoredSizeUnchecked` | `StoredSizeChecked <- NoSizeCheck` | 1 replacement, forged | a blob already in the store is taken whatever the declared size (today `Service.Fetch` returns at once on `Has`; TLC's trace: R fetches `ca`, the writer replaces the content with `ca` at a forged size, R takes its stored copy) | `ForgedSizeIsFault` |
| `BlobArrivalBlameHolder` | `SizeBlame <- Blame` | forged at the start | the honest holder that proves a size mismatch is blamed for it | `ForgedSizeIsFault` |
| `BlobArrivalTrustClaim` | `ClaimProves <- Proves` | `h1` Byzantine | a holder's unproven length claim is taken as proof against the node | `NoFalseSizeFault` |
| `BlobArrivalRestartOnLeave` | `OnLeave <- DropAll` | 1 flap | a holder leaving mid-transfer discards the verified groups | `ResumesFromOtherHolder` |
| `BlobArrivalWaitForHolder` | `LeaveFrees <- NoFree` | `h2`, 1 flap | a fetch whose holder left waits for that holder only (TLC's trace: the writer leaves after it was asked, `h2` holds the bytes and stays) | `HolderYields` |
| `BlobArrivalNoRetry` | `RetryNoPeer <- NoRetry` | 2 flaps | a fetch that found no holder never starts again (TLC's trace: the only holder leaves, then comes back) | `HolderYields` |
| `BlobArrivalWriteEarly` | `WriteReady <- Early` | `NG` 2 | the visible copy is written as groups arrive, before the whole blob is verified | `VisibleOnlyVerified` |
| `BlobArrivalRewriteSame` | `Fresh <- AnyFresh` | none | a path is written again for the same version, over the bytes it holds | `WrittenOncePerPath` |
| `BlobArrivalOverwriteOutside` | `Unchanged <- AnyDisk` | 1 outside edit | the file at the path is never compared with what Inkwell last wrote (TLC's trace: an edit before the fetch is overwritten) | `NeverOverOutsideEdit` |
| `BlobArrivalReplaceHers` | `NotHers <- AnyOwner` | her own replacement | the winning content replaces the person's own replacement that lost (ED-14) | `NeverOverOutsideEdit` |
| `BlobArrivalNoRecheck` | `DoRecheck <- NoRecheckRule` | 1 outside edit | no comparison after the bytes are streamed (today's `WriteBlob`; TLC's trace: an edit lands while the bytes stream) | `NeverOverOutsideEdit` |
| `BlobArrivalPlainRename` | `KeepReplaced <- Discard` | 1 replacement, 1 outside edit (since FM1b-4f3b: a path absent at the recheck takes no exchange, so the edit lands on a copy being replaced) | the publication is a plain rename (today's `store.Write`): an edit after the recheck is destroyed | `OutsideEditNeverLost` |
| `BlobArrivalHeldLatches` | `DueAgain <- KeepDone` | 1 outside edit, R a reader (since FM1b-2d a writer's edit of a written copy is published) | the path stays settled after « Prendre la leur » (today `done[h]` in `internal/app/files.go`; TLC's trace: the copy is written, the reader edits it outside, it is held, she takes the project's version, nothing is written again) | `HolderYields` |
| `BlobArrivalPublishOnDivergence` | `StillBase <- AnyBase` | 1 replacement, 1 outside edit | a file changed outside Inkwell is published whatever version came since the base (TLC's trace: she creates the file before any copy lands, it is published over `ca`, which she never had) | `PublishOnlyUnmoved` |
| `BlobArrivalHoldWithoutDivergence` | `PublishFound <- NeverPublish` | 1 outside edit | every file changed outside Inkwell is held and the banner asks (today's `judgeBlobLocked`; TLC's trace: the copy is written, she edits it, the banner asks) | `QuestionOnlyOnDivergence` |
| `BlobArrivalBaseNotUpdated` | `BaseOnWrite <- BaseKept` | 1 outside edit | the base is not recorded when the copy is written (TLC's trace: her edit of the written copy is taken for a divergence and asked) | `QuestionOnlyOnDivergence` |
| `BlobArrivalBaseEarly` | `BaseAtStream <- BaseStreamed` | 1 outside edit | the base is recorded when the bytes start streaming (TLC's trace: she creates the file while they stream, the write is dropped at the recheck, her file is published over a version she never had) | `PublishOnlyUnmoved` |
| `BlobArrivalUndoDrop` | `UndoAside <- DropAside` | 1 outside edit | « Annuler » removes her edited file without setting it aside | `UndoLosesNothing` |
| `BlobArrivalReaderPublishes` | `CanPublish <- AnyRole` | 1 outside edit, R a reader | a reader publishes (TLC's trace: her file is held, « Garder le mien » is offered and taken) | `ReaderNeverPublishes` |
| `BlobArrivalPutOnly` | `WritesNode <- NoNodeWrite` | 1 outside edit | the pass puts her bytes in the store and never writes the node | `EditReachesAll` |
| `BlobArrivalKeepHeld` | `Rejudge <- KeepHeld` | her own replacement, 1 replacement, 1 outside edit | a held file stays under the banner whatever version comes (TLC's trace: her lost replacement `cb`, edited outside, is held; `h1` writes `cb`; the question stays though nothing diverges) | `QuestionOnlyOnDivergence` |
| `BlobArrivalBaseLeftBehind` | `BaseOnRename <- BaseLeft` | paths `p` `q`, 1 move, 1 outside edit | ApplyTree renames the copy and its record, not its base (TLC's trace: the copy is written, the node moves, the copy is renamed, her edit of it is asked) | `QuestionOnlyOnDivergence` |
| `BlobArrivalSettledIsOwned` | `OwnLoss <- NoOwnLoss` | 1 replacement, 1 outside edit | once her claim settles, her file is Inkwell's copy, so a concurrent winner overwrites it (today's `judgeBlobLocked`: « file == record, node changed »; TLC's trace: she creates the file, it is held, « Garder le mien » publishes `ce`, `h1` writes `ca` concurrently and wins, the claim settles, the banner goes) | `ConcurrentLoserAsked` |
| `BlobArrivalAskOnSequential` | `OwnLoss <- AnyOwnLoss` | 1 replacement, 1 outside edit | every version R published is hers: the banner asks even when a later version that saw hers superseded it (the « always ask » fix) | `QuestionOnlyOnDivergence` |
| `BlobArrivalUndoOverOther` | `UndoReady <- UndoAnyTime` | 1 replacement, 1 outside edit | « Annuler » acts after another version came (TLC's trace: her edit is published, `h1` writes `cb`, « Annuler » republishes `ca` over it) | `PublishOnlyUnmoved` |
| `BlobArrivalRestoreOverOther` | `RestoreGuard <- AnyWinner` | 1 replacement, 1 outside edit, `MaxRestores` 1 | the write goes back to a version without checking that the winner is still the one the list showed (TLC's trace: she picks `ca` while `cb` wins, her held edit is published by « Garder le mien », the restore writes `ca` over it) | `PublishOnlyUnmoved` |
| `BlobArrivalRestoreUnrevived` | `Revived <- NoRevive` | 1 replacement, `MaxRestores` 1 | the pick does not revive the version (TLC's trace: she picks `ca`, the store collects it, G names `ca`, which this device no longer holds) | `OwnWriteHeld` |
| `BlobArrivalRestoreByReader` | `CanRestore <- AnyRole` | 1 replacement, R a reader, `MaxRestores` 1 | a reader goes back to a version | `ReaderNeverPublishes` |
| `BlobArrivalRestoreHistoricSize` | `RestoreForged <- HistoricSize` | 1 replacement, `MaxRestores` 1 | the size is copied from the historical content string, which its writer forged | `OwnWriteTrueSize` |
| `BlobArrivalRestoreWritesDisk` | `RestoreDisk <- DiskDirect` | 1 replacement, 1 outside edit, `MaxRestores` 1 | the restore writes the visible copy itself (TLC's trace: she edits the file outside Inkwell, picks `ca`, the restore overwrites her edit before the FD-3 pass sees it) | `NeverOverOutsideEdit` |
| `BlobArrivalUndoUnheld` | `UndoHeld <- AnyHeld` | her own replacement, 1 replacement, 1 outside edit, `MaxRestores` 1 (the store collects) | « Annuler » republishes the base without reviving it (TLC's trace: she edits her replacement `cb` outside, the store collects `cb`, `h1` writes `cb`, her edit is published, « Annuler » writes `cb`, which this device no longer holds) | `OwnWriteHeld` |
| `BlobArrivalRestoreKeepsUndo` | `RestoreEndsUndo <- KeepUndo` | her own replacement, 1 replacement, 1 outside edit, `MaxRestores` 1 | a pending « Annuler » still acts after a restore (TLC's trace: her edit `ce` is published, `h1` writes `cb` and its copy lands, she goes back to `ce`, the old toast's « Annuler » sets Inkwell's copy `cb` aside and her bytes are nowhere) | `UndoLosesNothing` |
| `BlobArrivalKeepUnwrittenAsked` | `RejudgeUnwritten <- NoRejudge` | her own replacement, 2 replacements, 1 outside edit | her bytes whose node write lost stay under the banner whatever version comes (the FM1b-2d model's trace: « Garder le mien » publishes her `cb`, she edits it, the pass puts her bytes, `h1` writes `ca` before the node write, then `cb` again: the banner asks though nothing diverges) | `QuestionOnlyOnDivergence` |
| `BlobArrivalReleaseKeepsDone` | `Released <- KeepDone` | `MaxRemoves` 1 | a copy read absent stays done (today's `Files`: only a tree change revokes `written`; TLC's trace: the copy is written, she deletes it, R reads it absent, nothing is written again) | `HolderYields` |
| `BlobArrivalRewriteUnreleased` | `Fresh <- FreshUnreleased` | `MaxRemoves` 1 | a done path whose file is absent is written again before its release (today's `materialize` retries a written path another path of its version makes due) | `WrittenOncePerPath` |
| `BlobArrivalAbsentExchanged` | `AbsentNoReplace <- AbsentExchanged` | `MaxRemoves` 1, 1 outside edit | a path absent at the recheck is published by an exchange (TLC's trace: the copy is written, she deletes it, it is rewritten, she creates a file between the recheck and the publication, the exchange moves it away and her edit never reaches G) | `EditReachesAll` |
| `BlobArrivalHeldGoneKeepsHeld` | `HeldGoneReleased <- KeepAsked` | R a reader, `MaxRemoves` 1, 1 outside edit | a held path read gone stays held (TLC's trace: she edits the file, the reader's edit is held, she deletes it, the question stays) | `HeldReleasedOnRead` |
| `BlobArrivalHeldVisibleKeepsHeld` | `HeldVisibleReleased <- KeepAsked` | R a reader, `MaxRemoves` 1, 1 outside edit | a held path read holding the node's bytes stays held (TLC's trace: her held edit is deleted, the copy is written again, the question stays over the node's own version) | `HeldReleasedOnRead` |

Witnesses (the sound model with its constants, no override; each must violate its reachability invariant, so the
configurations reach what the properties are about):

| Witness | Constants | Invariant violated | Reached |
|---|---|---|---|
| `BlobArrivalWitnessVisible` | sound | `NoVisible` | a visible copy is written |
| `BlobArrivalWitnessHeld` | sound | `NoHeld` | a stored blob waits on the person's own file or an outside edit |
| `BlobArrivalWitnessResume` | sound | `NoResume` | a fetch whose holder left goes on with verified groups kept |
| `BlobArrivalWitnessSizeFault` | Byz | `NoSizeFault` | a forged size is proven and counted against the node |
| `BlobArrivalWitnessWindowKept` | sound | `NoWindowKept` | an edit lands after the recheck, before the exchange (the exchange keeps it) |
| `BlobArrivalWitnessFoundPublished` | sound | `NoFoundPublished` | a writer's edit outside Inkwell on an unmoved node is published (BN-11) |
| `BlobArrivalWitnessUndo` | sound | `NoUndo` | « Annuler » republishes the base and sets her file aside |
| `BlobArrivalWitnessQuestion` | sound | `NoWriterQuestion` | a writer's edit outside Inkwell after another version came is held and asked |
| `BlobArrivalWitnessLostRace` | sound | `NoLostRace` | a version arrives between `PutBlob` and the node write: the write is not done, her claimed file is held (BN-5) |
| `BlobArrivalWitnessReaderHeld` | Reader | `NoReaderHeld` | a reader's edit outside Inkwell is held |
| `BlobArrivalWitnessRename` | sound | `NoRename` | ApplyTree renames the copy of a moved node with its record and base |
| `BlobArrivalWitnessConcurrentLoss` | sound | `NoConcurrentLoss` | her published outside edit lost to a concurrent replacement after its claim settled: her file is kept and the banner asks (BN-5) |
| `BlobArrivalWitnessSequentialOverwrite` | sound | `NoSequentialOverwrite` | her published outside edit is superseded by a version that saw it: its copy replaces her file and nothing is asked (BN-5) |

Block FM1c-2a1 (spec §4.10.3, FO-2, FO-6, FO-7, FO-10): the file `nw`, put with the node's first bytes at its first path
once the node moved. Its publication has two requests: `StoreNew` claims nothing, `ClaimNew` names the node id of the
rank picked from G, then the mark, the node and the settlement; the webview crashes once at any step, the file changes
at any step before the mark, and a hostile writer may hold rank 2 from the start or take it at any step (`OccupyNew`),
between the choice and the claim, the claim and the node, or during a crash; taken on the way, its node is elsewhere,
or at the file's own path and no blob node (`oh`). `nw` is that file's alone: the moved node's
state never meets it, so `NewFile` (FALSE elsewhere) leaves the other configurations' state spaces as they were. Not
covered: two devices that find it (FileDocs `Ranked`, same rank for all), and FO-3's bounds (Vitest). The same case for
a text, a node at its path that names another document, is not in FileDocs, where a node is its document: the Vitest
test `FM1c2a1-K6` proves it.

| Property | Rule | Meaning |
|---|---|---|
| `NewFileOwnNode` | FO-2, FO-6 | the file settles as a node of its own, never as the moved node nor as another writer's |
| `RankedClaimKept` | FO-7, FO-10 | a claim cut before its mark is retired only when the file changed, never because its id was taken |
| `ClaimedIsStored` | FO-6 | a claim takes only the bytes the store holds |
| `NewFileShared` (liveness) | FO-6, FO-7, FO-10 | the file ends published, or as another file (it changed), or its claim ends as FD-4 says, or it is a homonym of a node at its path that is not its own |

| Configuration, mutant, witness | Anchor (config line) | Rule | Result |
|---|---|---|---|
| `BlobArrivalRanked.cfg` | — | sound: one honest holder, paths `p` `q`, 1 move, R a writer, the new file | **exhaustive, no error**: 9 274 states, 2 868 distinct, depth 19, 1 s, liveness included |
| `BlobArrivalRankAfterClaim` | `ClaimRank <- RankOneFirst` | FO-6: rank 1 is claimed, then corrected (today's one request); a crash between the two settles the claim as the moved node's | `NewFileOwnNode`, 8-state trace |
| `BlobArrivalRankedBlobRetired` | `ResumesRank <- RankOneOnly` | FO-7: a resumption computes the id of rank 1 alone (today's `#resumeBlob`) | `RankedClaimKept`, 8-state trace |
| `BlobArrivalChangedClaimed` | `ClaimChecks <- NoClaimCheck` | FO-6: Go claims a file changed between the two requests | `ClaimedIsStored`, 7-state trace |
| `BlobArrivalNewNotResumed` | `NewRun <- RunWithoutResume` | FO-7: a claim cut by a crash is never resumed | `NewFileShared`, 10-state trace, then nothing |
| `BlobArrivalAnyNodeAtWrite` | `TakenAtWrite <- NeverTaken` | FO-10: the id is not judged again just before the node is written | `NewFileOwnNode`, 10-state trace |
| `BlobArrivalAnyNodeAtResume` | `TakenAtResume <- NeverTaken` | FO-10: a resumption attests whatever node has the id | `NewFileOwnNode`, 9-state trace |
| `BlobArrivalKeyHereEnough` | `TakenAtWrite`, `TakenAtResume <- TakenElsewhere` | FO-10: a node at the image's path is taken for the image's, whatever its type | `NewFileOwnNode`, 9-state trace |
| `BlobArrivalTakenRetired` | `TakenEnds <- EndsRetired` | FO-10: the « taken » end records the bytes as retired, so they are never shared | `RankedClaimKept`, 9-state trace |
| `BlobArrivalWitnessRankedNode` | — | witness: the file is published at rank 3, rank 2 held by another writer | `NoRankedNode`, 8-state trace |
| `BlobArrivalWitnessRankedResume` | — | witness: a claim of rank 2 cut by a crash is resumed to its node | `NoRankedResume`, 10-state trace |

Seventy-one runs since FM1c-2a1: 7 sound, 49 mutants, 15 witnesses.

Sixty runs since FM1b-4f3b: 6 sound, 41 mutants, 13 witnesses (up to 488 391 distinct states,
`WitnessWindowKept`); 598 s without the cache through `mise run tla` (`heavy.sh`), 4 workers (2026-12-20):
`BlobArrivalByzHolder` 333 s, `BlobArrival` 154 s, `BlobArrivalRestore` 34 s, `BlobArrivalReader` 11 s,
`BlobArrivalByz` 5 s, `BlobArrivalRemove` 2 s, the 54 others about 59 s. The rename without replacement of a path
absent at the recheck lowers every sound configuration's count (an edit in the last window over an absent path no
longer reaches the exchange). Before: fifty-four runs since BN-13 (FM1b-5): 5 sound, 36 mutants, 13 witnesses; 581 s without the cache through `heavy.sh`,
4 workers, the machine not idle (load about 3; 2026-12-16): `BlobArrivalByzHolder` 325 s, `BlobArrival` 159 s,
`BlobArrivalRestore` 34 s, its eight mutants (up to 18 988 distinct states, `RestoreKeepsUndo`) about 5 s. The
re-judgement of her unwritten bytes (`lost`, `JudgeAgain`) grows `BlobArrival` to 1 935 354 distinct states (from
1 890 326) and `BlobArrivalByzHolder` to 3 814 639 (from 3 722 241); `BlobArrivalByz` and `BlobArrivalReader` keep
theirs. Before:
forty-five runs (`INKWELL_TLA_ONLY='^BlobArrival'`) since BN-5's causal conflicts (FM1b-2d): 4 sound, 28 mutants (up to
732 states each; `SettledIsOwned` 147, `AskOnSequential` 147), 13 witnesses (up to 687 185 states,
`WitnessSequentialOverwrite`), about 11 min without the cache through `heavy.sh`, 2 workers (2026-12-15):
`BlobArrivalByzHolder` 7 min, `BlobArrival` 3 min, `BlobArrivalReader` 12 s, `BlobArrivalByz` 5 s, the 41 others about
40 s. Before (BN-11 alone): forty-one runs, 327 s.
`BlobArrivalByzHolder` runs in TLA shard 4/6, the others in 6/6 (`shard_of()` in `scripts/tla-check.sh`). FM1b-0's 24
runs took 43 s.

## ProjectionWrite (block FM1b-2a, spec §14 point 8, BN-10, ED-7: one primitive writes every projection while her editor writes the path and the application may crash)

Plan: `docs/plans/2026-12-14-fm1b-blobs-on-join.md` §8.2 (« Order of operations », « Settlement of a mark », « Model »)
and the spec draft of §8.6. `ProjectionWrite.tla` models one path `rel`, two names in Inkwell's swap folder
(`.inkwell/swap/`: `T`, the temporary and, after an exchange, the displaced file; `A`, the fallback's displaced file and
`ReplaceFileW`'s backup), the files kept at visible names beside `rel`, and `rel`'s owned record with its swap mark.
The model has one Inkwell process per project folder; the project lease enforces it (FM1b-2a, `.inkwell/lease`): a
second opener is refused before reading any record or settling any mark.
Every file is a version: Inkwell's bytes of its k-th write, or her bytes (each edit makes new ones). The write is
check (then the temporary), mark (only when `rel` exists; atomic, fsynced), recheck, publish (an absent `rel`: a
rename without replacement; a present one: the exchange, the fallback through `A`, `ReplaceFileW`'s documented
outcomes on Windows, or `ErrNoSafeReplace` with nothing moved), judge, record. A displaced file of hers is always kept
at a visible name (a suffixed one, else a short fallback name that always fits, retried on collision: review round 2's
rule), and the mark is cleared only once no swap file is left; an I/O error leaves it under the mark, settled at the
next open or before the next write of `rel`. Her editor (bounded, unfair) writes `rel`, deletes it, or writes in place
into a displaced file she still holds open; the application crashes at any step (bounded) and is opened again; a rename
may fail with an I/O error (bounded); `ErrExist` comes only from her editor taking the path. Bytes at `rel` that neither
the record nor a mark names after a crash (a publish to an absent path, which has no mark, before its record write)
are hers from then on: refused by the next write as an outside edit, never lost. Fairness (Lamport, *Specifying
Systems* ch. 8): weak fairness on the application's steps, the reopening after a crash included; none on a write being
asked, on her editor, on crashes. Abstractions and what is not covered: the model's header, the one place it is
written.

| Property | Rule | Meaning |
|---|---|---|
| `OutsideEditNeverLost` | §14 point 8 (« Aucun octet de la personne n'est ainsi détruit »), BN-10, ED-7 | every version of hers that her own editor did not overwrite is at `rel`, at a visible kept name, or in the swap folder under a mark (reachable from the records alone after a crash) |
| `RecordIsInkwells` | §14 point 8, « Reprise après une panne » (« et aucun autre ») | the record only ever holds Inkwell's bytes: a settlement rolls forward only to the mark's hash |
| `SettledAfterOpen` (liveness) | §14 point 8, « Reprise après une panne » | `(pc = "open") ~> (pc = "idle" /\ (Settled \/ stuck))`: every open ends with no mark and an empty swap folder, unless a rename that very settlement attempted failed (`stuck`). Not vacuous: `stuck` is set only by the failure branch of an attempted put-back or keep, consumes the bounded failure budget, and is reset at each open; a settlement that attempts nothing (`NoSettle`) never sets it |

| Configuration | Result |
|---|---|
| `ProjectionWrite.cfg`: Linux and macOS, the exchange present or not, the no-replace rename present or not (the exchange implies it), `rel` present or absent at the start, 3 writes, 3 crashes, 3 edits, 2 failing renames | **exhaustive, no error**: 440 212 states, 197 177 distinct, depth 40, liveness included, < 1 s of search |
| `ProjectionWriteWin.cfg`: Windows, `ReplaceFileW` (success; nothing moved for 1175, 1176, 32, 5, other codes, and 2 or 3 with `rel` present; 1177; the fallback for 1 and 50), `MoveFileEx` without replacement, same bounds | **exhaustive, no error**: 338 121 states, 142 250 distinct, depth 37, liveness included, < 1 s of search |

Mutants (`mutants/ProjectionWriteMutants.tla`; each config overrides one rule of the sound model, anchor = the
override line in the config; the sound module is never edited). Each runs on the smallest constants its counterexample
needs: Linux with the exchange, `rel` present, one write, one edit, no crash, no failing rename, plus what the
« Constants » column adds:

| Mutant | Anchor (config line) | Constants | Broken rule | Caught by |
|---|---|---|---|---|
| `ProjectionWriteNoRecheck` | `RecheckOK <- NoRecheckRule` | `rel` absent | no recheck (TLC's trace: `rel` absent at the check, so no mark; she creates it; the exchange puts her file in the swap folder under no mark) | `OutsideEditNeverLost` |
| `ProjectionWritePlainRename` | `KeepReplaced <- Discard` | none | the publication is a plain rename: her edit after the recheck is unlinked | `OutsideEditNeverLost` |
| `ProjectionWriteRemoveUnjudged` | `IsInkwells <- Unjudged` | none | the displaced file is removed without being judged | `OutsideEditNeverLost` |
| `ProjectionWriteReplacingFallback` | `FallbackNoReplace <- Replacing` | no exchange | the fallback's second rename replaces `rel`: her file created after the first rename is unlinked | `OutsideEditNeverLost` |
| `ProjectionWriteJudgeOnExistOnly` | `RecoverOn <- ExistOnly` | no exchange, 1 failing rename | only `ErrExist` on the fallback's second rename recovers the old file: an I/O error leaves her file in the swap folder and clears the mark | `OutsideEditNeverLost` |
| `ProjectionWriteNoMark` | `MarkFirst <- MarkAfter` | none | the mark is saved after the exchange: her displaced file sits in the swap folder under no mark | `OutsideEditNeverLost` |
| `ProjectionWriteExchangeBeforeMarkDurable` | `MarkDurable <- MarkVolatile` | 1 crash | the mark is fsynced only after the exchange (TLC's trace: her edit after the recheck, the exchange, a crash loses the mark) | `OutsideEditNeverLost` |
| `ProjectionWriteSettleRemovesHers` | `SettleKeepsHers <- RemoveHers` | 1 crash | the settlement takes every swap file for Inkwell's (TLC's trace: a crash after the exchange, her write into the displaced file she holds open, the open removes it) | `OutsideEditNeverLost` |
| `ProjectionWriteBlindRollForward` | `RollForward <- Blind` | 1 crash | the settlement records whatever bytes `rel` holds (TLC's trace: her edit, a crash after the mark, the open records her bytes) | `RecordIsInkwells` |
| `ProjectionWriteNoSettle` | `SettleAtOpen <- NoSettleRule` | 1 crash, no edit | open does not settle the marks (TLC's trace: a crash after the mark; the open ends idle with the mark and the temporary, forever) | `SettledAfterOpen` |
| `ProjectionWriteWin1177NothingMoved` | `Recover1177 <- NothingMoved` | Windows | 1177 read as « nothing moved »: her file at the backup name, the temporary removed, the mark cleared | `OutsideEditNeverLost` |
| `ProjectionWriteClearMarkBeforeKept` | `MarkClearable <- AlwaysClear` | 1 failing rename | the mark is cleared while her displaced file is still in the swap folder (its keep failed): the loss review round 2 found | `OutsideEditNeverLost` |

Witnesses (the sound model with its constants, no override; each must violate its reachability invariant):

| Witness | Constants | Invariant violated | Reached |
|---|---|---|---|
| `ProjectionWriteWitnessCrashAfterExchange` | sound | `NoCrashAfterExchange` | a crash after the exchange, before the judge |
| `ProjectionWriteWitnessKeptByJudge` | sound | `NoKeptByJudge` | the judge keeps her displaced file at a visible name |
| `ProjectionWriteWitnessKeptBySettle` | sound | `NoKeptBySettle` | the settlement at open keeps her displaced file at a visible name |
| `ProjectionWriteWitnessPutBack` | sound | `NoPutBack` | a displaced file is put back at an empty `rel` (the fallback's recovery or a settlement) |
| `ProjectionWriteWitnessCrashAfterAbsentPublish` | sound | `NoCrashAfterAbsentPublish` | a crash after a publish to an absent path, before the record write (the bytes become hers, never lost) |

Nineteen runs (`INKWELL_TLA_ONLY='^ProjectionWrite'`): 2 sound, 12 mutants (21 to 254 states each), 5 witnesses,
18 s without the cache through `heavy.sh`, 4 workers (2026-12-14; TLA shard 6/6).
