# Changements de la révision 2 (2.0.0-brouillon → 2.0.0-brouillon.2)

Chaque constat des revues [01-codex](reviews/01-codex.md) (« revise ») et
[02-fable](reviews/02-fable.md) (« sound with changes »), et chaque exigence arrivée pendant la
révision (N13, N14, N15), avec le changement qui y répond. « Sans objet » : le mécanisme visé
n'existe plus grâce au flux par classe (F2-1).

## Revue 01-codex

| # | Gravité | Constat | Changement | Où |
|---|---|---|---|---|
| C1 | Critique | Admission sans la garde structurelle de l'ADR 0030 ; ChangeSig et historique « réservés » malgré les prérequis d'activation de l'ADR 0031 ; `core/2` seul n'établit pas les garanties byzantines | Chaîne de réception complète et ordonnée (profil → schéma → admission → couverture → garde G1–G12 → `Repo`) ; garde normative ; formats de ChangeSig (AUTHOR), pages d'historique, accusés, annonces, preuves ; **`core/2` contient tout et rien de sécuritaire ne se négocie** ; prérequis de l'ADR 0031 en porte P-ADR31 avant la bascule | spec §4.5–§4.8, §5.4, §9.4, §9.6, §9.7, §12 ; ADR §Confirmation |
| C2 | Critique | REPO_RESET double d'anciens REPO en file ; échos ; livraisons asynchrones sans génération ; pas de barrière ; épuisement du `u32` | Génération **dans le préambule du flux REPO** ; changer de génération = réinitialiser le flux (le transport jette son contenu) ; règle T (génération vérifiée à chaque passage asynchrone, pont compris) ; barrière = préambule ; règle W (fin de session avant dépassement) ; **modèle TLA+ écrit et vérifié** (il a trouvé deux défauts, corrigés : règles B et A ligne 3) | spec §7.3, §7.4, Annexe A.1 ; `tla/` |
| C3 | Critique | Un écrivain occupe les 65 536 clés d'attestation ; des pairs retiennent tout le budget d'objets offerts | **Règle générale des parts réservées** (`⌊C/n⌋`, reprise seulement au-dessus de sa part) appliquée à tous les plafonds partagés ; attestations par signataire ; objets LARGE par pair des deux côtés ; vrac par pair | spec §10.6, §16 |
| C4 | Critique | Migration : activation avant la vérification de REPO_RESET ; pas de portes ; vecteurs proposés qui cassent les fusions intermédiaires ; décisions non consignées | Modèle et portes **avant** la bascule (étapes 3 et 9) ; neuf portes nommées ; champ `enforce` dans chaque vecteur (exigé à partir d'une étape) ; bascule nette et abandon sans condition du débordement/éviction consignés | ADR §Migration, §Confirmation, §Décisions ; spec §21 |
| C5 | Mineur | File REPO pleine : RESET et TRUST derrière, auto-attente possible | **Sans objet** pour le contrôle : CONTROL est un flux séparé, toujours lu ; preuve d'absence d'auto-blocage (graphe d'attente acyclique) ; vérifiée par le modèle à files bornées | spec §10.2, §10.7 |
| C6 | Mineur | Un message hors fenêtre bloque frappe et présence sur le pont | Deux voies de crédit (en ligne, LARGE) ; présence sans crédit | spec §10.3, Annexe A.1 ; `bridge-internal.json#bridge-credit-lane` |
| C7 | Mineur | Vrac : appariement, dernier groupe partiel, taille Bao avant allocation, portée des erreurs, réponses non sollicitées, BUSY | Pour les objets offerts : **sans objet** (plus d'OFFER). Pour les blobs : une demande par (pair, hash), appariement exact, dernier groupe défini, taille vérifiée avant allocation, non sollicité jeté, BUSY compté, délai au progrès, tailles adaptatives, forme fausse = violation partout | spec §8.1, §13 ; `bulk.json#*final-group*`, `#slice-*` |
| C8 | Mineur | Plage + liste noire ≠ décodage (`02 00…00`) ; rechargement | Décodage RFC 8032 §5.1.3, encodage canonique, **sous-groupe d'ordre premier** ; à chaque entrée et au rechargement/import | spec §3.2, §14 ; `crypto.json#off-curve-public-key`, `#noncanonical-public-keys`, `#speccheck-*` |
| C9 | Mineur | CBOR déterministe non défini | **Profil de validité** (refuse exactement ce que deux décodeurs liraient différemment) + politique d'émission (sérialisation préférée recommandée) ; pas de flottant ; justification : messages non signés (voir F2-3) | spec §9.2 ; `repo.json` |
| C10 | Mineur | `targetId` prose/CDDL ; bornes en commentaires ; champs inconnus imbriqués ; profondeur | `targetId` partout (une règle) ; bornes en contrôles CDDL ; maps ouvertes/fermées à toute profondeur ; profondeur ≤ 8 et tailles dans le profil | `cddl/repo.cddl` ; spec §9.2.3 |
| C11 | Mineur | Pas de vecteurs REPO/PRESENCE ; contexte ; traces de réinitialisation ; queues de vrac | `repo.json` (39 vecteurs, positifs et négatifs, avec `context`) ; `session.json` (flux, générations) ; `bulk.json` (dernier groupe) ; traces : le modèle TLA+ (contre-exemples TLC) | `vectors/`, `tla/` |
| C12 | Mineur | Perte d'ATTEST réparée seulement à la reconnexion | **ATTEST_WANT** : réconciliation tirée par le receveur, répétée toutes les 15 s tant qu'une couverture attend, puis règle L | spec §6.2 |
| C13 | Mineur | `ops` ne tient pas 1024 ops ; lots, ordre causal, suite non définis | **SET** : curseur côté répondeur, lots en ordre `≺`, achèvement prouvé, scellé compris ; un seul mécanisme pour les cinq ensembles signés | spec §6.1 |

## Revue 02-fable

| # | Constat | Changement | Où |
|---|---|---|---|
| F2-1 | SIMPLIFIER : OFFER/WANT/Bao réinvente le transport ; un flux par classe, un flux par message > 64 Kio ; reset = nouveau flux ; Bao pour les blobs seulement ; contrôle jamais derrière les données ; pas de crédit pour la présence | **Adopté** : `control`, `repo`, `presence`, `large` ; génération dans le préambule ; OFFER, tirage, minuteries de 120 s, OFFER_EXPIRED, PULL_FAILED, trame REPO_RESET et son renvoi supprimés ; ATTEST et AUTHOR sur le flux REPO avant le message (même effet que l'attestation dans la trame, sans second format) ; présence sans crédit | spec §5, §7 ; ADR option B |
| F2-2a | Parts réservées partout (attestations par signataire, objets par pair, vrac) | voir C3 | spec §10.6 |
| F2-2b | Toute perte de la classe fiable, dont l'éviction d'une modification non couverte (`coverage.ts:105`), DOIT réinitialiser | **Règle L** ; distinction perte / refus (un refus ne réinitialise pas, sinon boucle) | spec §5.5, §9.4, §13 ; inventaire N-14 |
| F2-2c | Réinitialiser seulement sur **zéro progrès**, jamais sur la lenteur ; tailles adaptatives | Plus aucun délai au débit ; seuls l'arrêt complet d'un transfert réservé (60 s) ou d'une demande de vrac (30 s sans octet) échouent ; WANT adaptatif 16 Kio–1 Mio | spec §7.2, §8.1, §10.2 ; inventaire N-15 |
| F2-2d | Interaction renvoi 10 s / cadence ; débordement du `u32` | Renvoi supprimé ; engagements et réessais partagent **un** compteur de cadence ; règle W | spec §7.3 |
| F2-3a | Pli normatif de la liste | §4.9 (repris de `trust/doc.go`) | spec §4.9 |
| F2-3b | Ensemble admis normatif | §4.10 | spec §4.10 |
| F2-3c | Vecteurs REPO/PRESENCE | voir C11 | `repo.json` |
| F2-3d | Dire que les messages non signés n'ont pas besoin de profil déterministe, et ce qu'émet `cbor-x` | §9.2.1–§9.2.2 (et constat N-12 : `encode` sans réglage émet le tag 64) | spec §9.2 |
| F2-3e | `targetId` | voir C10 | |
| F2-3f | Machine à états de l'émetteur | §7.4 | spec §7.4 |
| F2-3g | `docs/protocol/tla/` absent | créé, vérifié par TLC, mutations détectées | `tla/` |
| F2-3h | Mise en page de la tranche Bao dans le texte | §8.1 | spec §8.1 |
| F2-3i | Suite complète de Chalkias | `crypto.json#speccheck-0` … `#speccheck-11`, verdicts calculés par les vrais codecs | `crypto.json` |
| F2-3j | Capacités de sécurité obligatoires côté receveur | `core/2` contient tout ; anciennes capacités retirées | spec §5.4, §20.2 |
| F2-3k | Résiduel CPU/volume de la webview jusqu'au quota N10 | §17 (Majeur jusqu'à N10) | spec §17 |

## Exigences arrivées pendant la révision

| # | Exigence | Changement | Où |
|---|---|---|---|
| N13 | Paquet du protocole réutilisable | Module Go `protocol` (cœur pur, sans E/S) + sous-module `protocol/libp2p` + `@inkwell/protocol` ; vecteurs embarqués, exécuteur de conformité exporté ; inkwell les utilise ; règles de dépendance ; nouvelle formulation de l'invariant libp2p ; licence ; créé à l'étape 1 | spec §1.6, §1.4.7, §21 ; ADR décision 10, étape 1 |
| N14 | Versionné et évolutif | §1.4 : deux sortes de changement ; table de l'inconnu (TLV impair, trames critiques/ignorables, clés `!`, types ignorés, versions d'objet) ; négociation liée (`VERSIONS`, VERSION_DOWNGRADE) ; objets signés lisibles pour toujours, décision `format` pour les changements de pli ; politique de support (N et N−1 pendant 12 mois, message à la personne via identify) ; GREASE à tous les niveaux ; versions des paquets ; **matrice de compatibilité** | spec §1.4, §5.2, §5.3, §9.2.3, §20 ; `compat.json`, `repo.json#compat-*` |
| N15 | Réutiliser les standards | Audit complet (§22) ; remplacés par un standard : OFFER/WANT/Bao et fragments (flux libp2p), REPO_RESET (réinitialisation de flux), octet de classe (multistream-select), délais au débit (ping, inactivité), compteurs de flux (gestionnaire de ressources), profil déterministe (validité RFC 8949 §5.3.1) ; gardés à nous avec raison : objets signés binaires figés (COSE_Sign1 prêt via l'octet `0x84`), liste signée (MLS, Keyhive, p2panda-auth examinés), trames minimales, pages d'historique, ticket | spec §22 |

## Trouvé pendant la révision (hors revues)

| # | Constat | Changement |
|---|---|---|
| R2-1 | Le modèle TLA+ a montré qu'une réactivation répétée pendant que l'autre pair est Bas fait diverger les générations | règle B |
| R2-2 | Le modèle a montré qu'une génération non confirmée rouverte passait pour un doublon | règle A, ligne 3 |
| R2-3 | `cbor-x` sans réglage émet le tag 64 et accepte les clés en double (vérifié) | profil §9.2.1, constat N-12 |
| R2-4 | Les attestations de pairs pas encore actifs (40 000 × 64 pairs) n'avaient pas de total | supprimé : rien n'est lu avant HELLO (constat N-13) |
| R2-5 | « Pas d'ordre petit » laisse passer les clés d'ordre mixte (cas 2 à 9 de Chalkias) | ordre premier (§3.2) |
| R2-6 | Le passage relais → direct exigeait un ordre entre deux connexions | session = connexion (§5.1) |

## Simplifications

Un seul mécanisme par besoin : flux du transport (au lieu de trames + tirage + fragments), une
règle de génération (au lieu d'une machine avec renvoi et minuteries), une règle de parts
réservées (au lieu de bornes au cas par cas), un SET pour cinq ensembles (au lieu de TRUST +
POLICY + …), une capacité `core/2` (au lieu de cinq), une règle d'identité CBOR (`targetId`
partout), aucun flottant, aucun délai au débit. Bilan : 4 mécanismes nommés au lieu de 5 en
révision 1 et 9 aujourd'hui.

## Reste ouvert

- Exploration TLC de la grande configuration (`RepoGen.cfg`) : non exhaustive à ce jour
  (voir `tla/README.md`) ; la petite est exhaustive.
- Formats `final_ack_v1`, `listing_op_v1`, `evidence_v1` et `author_batch` : proposés, sans
  codec ni vecteur (étape 8, avec l'ADR 0031).
- Valeurs « impl. » du §16 à mesurer (bancs) ; R-Reset résiduel si un pair honnête dépasse
  `max(4096, |admis| + 64)` messages en attente de crédit.

---

# Tour 2 : révision 3 (2.0.0-brouillon.2 → 2.0.0-brouillon.3)

Revues [03-codex](reviews/03-codex.md) et [04-fable](reviews/04-fable.md), toutes deux
« revise ». C1, C2, C6, C8, C10, C11, C12 sont confirmés fermés par Codex.

## Revue 04-fable

| # | Gravité | Constat | Changement | Où |
|---|---|---|---|---|
| F4-1 | Critique | Fenêtre de **connexion** QUIC (go-libp2p v0.51.0 : 10 Mio par flux, 15 Mio par connexion) : REPO + LARGE non lus prennent tout, le contrôle cale | **Un seul flux de données peut rester non lu par connexion** : l'ancien REPO est annulé aussitôt (**corrigé au tour 3** : `CancelRead` ne rend le crédit qu'à l'arrivée du RESET_STREAM ou du FIN du pair, quic-go v0.64.1 `receive_stream.go:137-143`, `:410` ; voir F6-1) ; un flux LARGE n'est ouvert qu'après **LARGE_PULL** (réservation faite, lu aussitôt) ; règle normative « connexion ≥ flux + 4 Mio » (vérifiée au démarrage : go-libp2p v0.51.0 n'expose pas d'option pour régler ces fenêtres) ; **modèle `ConnCredit`** : la règle passe, ses deux mutations échouent | spec §5.1, §5.2 (0x0B), §7.2, §10.2, §10.7 ; `tla/ConnCredit.tla` ; ADR P-QUIC |
| F4-2 | Majeur | Les affirmations dépassent le modèle | §7.3 dit **exactement** ce que vérifient `RepoGen` (exhaustif sur la petite configuration) et `ConnCredit`, et ce qui est seulement argumenté ; `RepoGen` reçoit `InboundLost` (réexhaustif, aucune erreur) ; `ConnCredit` couvre crédit de connexion, LARGE et webview arrêtée | spec §7.3, §10.7 ; `tla/` |
| F4-3 | Majeur | Tête fantôme ou relais en lecture : expiration de la couverture → règle L toutes les 30 s entre pairs honnêtes | **Règle H** : expiration, refus et file pleine côté receveur = refus noté, redemandé par `history-request` au plus 1 fois par (pair, document) et par minute ; jamais de règle L ; le magasin garde les attestations d'un (doc, signataire) jusqu'à 256 têtes (la borne de la couverture), et ATTEST_WANT les renvoie toutes | spec §5.5, §6.2, §9.4, §9.6, §13, §16 |
| F4-4 | Majeur | File sortante locale 16 Mio → règle L et LARGE réinitialisé : boucle au démarrage | **Rythme à la source** : entrée progressive des documents (≤ 64 en synchronisation initiale) ; **au plus un message en attente par (pair, document)**, le nouveau remplace l'ancien avec réinitialisation de l'état de synchronisation de ce seul document ; aucune file locale ne déclenche de règle L | spec §7.4, §16.2 |
| F4-5 | Majeur | Passage relais → direct : générations qui repartent de 0, messages tardifs de l'ancienne session acceptés ; limites du gestionnaire de ressources (Codex : nouvelle Critique) | **Époque `(session, génération)`** côté local (PeerUp, Message, Credit, Reset) ; au plus deux sessions par pair, la nouvelle supplante l'ancienne dès qu'elle est Active ; limites réglées à 2 × une session | spec §5.1, §7.3, §11.4, §16.1, Annexe A ; `bridge-internal.json` |
| F4-6 | Majeur (N12) | Vecteurs du pli, des annonces, de G9, des trames et objets | `fold.json` : 7 scénarios (ancienneté, coupe concurrente, révocation contre octroi, dernier admin, sortie, suspension, admin suspendu qui antidate), **calculés par le vrai `trust`**, indépendance de l'ordre vérifiée ; `objects.json` : `author_batch`, `evidence`, `listing_op` (DocId, documentId), `final_ack` (signatures Ed25519 et BLAKE3 réelles), scénarios L3/L4/L5/gel ; `repo.json#g9-*` : 6 vraies modifications Automerge contre R-root/R-nodes ; `session.json` : SET (have, objects, digest), ATTEST_WANT, GOAWAY, LARGE_PULL ; G et R-root/R-nodes écrits dans la spec | `vectors/` ; spec §4.10, §9.7 |
| F4-7a | Mineur | « Les octets signés commencent par l'octet de version » est faux | Texte exact : domaine `/vN` pour tous, octet de version **dans** les octets signés quand il existe, aucun pour `change` | spec §1.4.4 |
| F4-7b | Mineur | 16 trames ignorables par minute trop peu | 256 trames et 256 Kio par minute et par pair ; règle §20.1 pour une extension bavarde (type critique + capacité) | spec §1.4.2, §16.1, §20.1 |
| F4-7c | Mineur | « Suivre » ouvre un flux non compté | Un flux qui suit n'use pas de jeton ; le receveur compte « ≤ 1 + flux que nous avons ouverts dans les 2 s » | spec §7.3 |
| F4-7d | Mineur | Attestation d'un signataire pas encore connu jetée | Gardée en attente comme un orphelin SET (2 périodes, part du livreur), revérifiée à chaque changement de liste | spec §6.2, §16.1 |
| F4-7e | Mineur | WANT « 1 ≤ length » contre multiples de 16 384 | `length = 16 384 × k, 1 ≤ k ≤ 64` | spec §8.1 |
| F4-7f | Mineur | `doc` ≤ 256 contre `document-id` ≤ 64 | Format figé à 256, valable seulement pour un document admis (≤ 64) ; ATTEST_WANT à 1–64 | spec §4.3, §5.2 |
| F4-7g | Mineur | Un ancien nœud cesse de relayer en silence les versions inconnues | Il ne relaie pas ce qu'il ne peut pas vérifier, mais le **dit** à la personne ; `format` empêche ce cas entre nœuds qui l'acceptent | spec §1.4.4 |

## Revue 03-codex (constats partiels et nouveau)

| # | Constat | Changement | Où |
|---|---|---|---|
| C3 | Objet indivisible plus grand que sa part (63 lents × 4 Mio, honnête de 8 Mio) | Admission : sous la part, admis ; au-delà, place libre et **FIFO** ; si un objet attend plus de 60 s, reprise de l'objet en cours le plus lent **et** sous 16 Kio/s (jamais d'un objet qui avance plus vite, jamais quand personne n'attend) | spec §7.2, §10.6, §16.1 |
| C4 | Le `Reset` sur débordement disparaît avant la règle L | Étapes 6 et 7 fusionnées, **derrière `sync2`** ; le retrait du `Reset` se fait dans la même étape que les règles L et H | ADR §Migration |
| C5 | Crédit de connexion | voir F4-1 | |
| C7 | Appariement du dernier SLICE | Exception écrite : la plage qui contient la fin a `length = taille − offset` | spec §8.1 |
| C9 | Doublons détectés par octets (reproduit : `78 04 'type'`) | Comparaison des **clés décodées** dans le générateur et la spec ; vecteur `repo.json#duplicate-key-nonpreferred` (refusé ; l'ancien générateur l'acceptait) | `generate-repo.cjs.txt`, spec §9.2.1 |
| C13 | Un curseur recommencé tous les 15 s affame la fin | Un `have`/`digest` ne recommence pas un curseur actif : il met à jour le filtre, le curseur reprend où il en était | spec §6.1 |
| Nouveau | Passage relais → direct bloqué par la limite d'un flux CONTROL par pair | voir F4-5 | |

## Simplifications de ce tour

La règle L ne couvre plus que le transport (une seule source de réinitialisation) ; tout ce qui
se passe chez le receveur passe par un mécanisme déjà là, les pages d'historique (règle H).
La fenêtre de connexion est protégée par une règle structurelle (un seul flux non lu) plutôt
que par des réglages fins de fenêtres que go-libp2p n'expose pas.

## Reste ouvert après ce tour

- `RepoGen.cfg` (grande configuration) : toujours non exhaustif ; le passage entre sessions
  et les crédits du pont restent argumentés, non modélisés.
- Les scénarios `listing_admit` donnent un verdict tiré du §4.10, pas d'un codec (aucun
  n'existe avant l'étape 8).

---

# Tour 3 : révision 4 (2.0.0-brouillon.3 → 2.0.0-brouillon.4)

Revues [05-codex](reviews/05-codex.md) et [06-fable](reviews/06-fable.md), toutes deux
« revise », convergentes. Codex confirme fermés : C4, C7, C9, C13.

## Divergence à trancher entre les relecteurs

### D1 — admission d'un objet indivisible plus grand qu'une part (Codex C3, Fable F6-3) — *à confirmer par les deux relecteurs*

Constat commun : avec 64 pairs la part `r` vaut 4 Mio ; des pairs qui renouvellent des objets
sous leur part (Codex) ou qui « gouttent » sans jamais finir peuvent priver d'admission un
objet honnête plus grand, et la reprise « sous 16 Kio/s » de la révision 3 est une
réinitialisation au débit qui affame un pair lent honnête (Fable).

| Critère | A — Codex : réservation progressive | B — Fable : page ≤ part, ou reprise au plus une fois | **C — recommandée, appliquée** |
|---|---|---|---|
| Règle | le premier en file accumule toute la place libérée ; personne ne passe devant lui ; pas de reprise | les pages d'historique ne dépassent jamais la part ; un objet repris une fois est ensuite protégé | (1) un receveur ne tire jamais un objet plus grand que sa part (`LARGE_REPLY` 0) et le redemande par pages ≤ `r` (`history-request.max`) — idée de B ; (2) seule reste une modification **indivisible** plus grande que `r` : voie des gros objets de 16 Mio **hors des parts**, un objet à la fois, FIFO avec réservation du premier en file — idée de A ; (3) dans cette voie, le détenteur la garde tant qu'il progresse, et un **quantum** `10 min + taille / 4 Kio/s` seulement si quelqu'un attend |
| Sûreté N7 | renouvellement fermé ; mais des pairs qui gouttent sans finir gardent la place pour toujours | page ≤ part supprime presque tous les gros objets ; mais un objet « protégé » qui goutte garde sa part pour toujours | aucune part n'est jamais reprise ; un pair qui goutte ne retient la voie qu'un quantum ; admission garantie en au plus (rang dans la file × quantum) |
| Vivacité d'un pair lent honnête (ADR 0028) | bonne (jamais repris) | bonne (au plus une reprise) | les objets ≤ part ne sont jamais repris ; dans la voie, un pair à ≥ 4 Kio/s finit toujours dans son quantum ; en dessous, il ne perd son tour que si quelqu'un attend la voie (il faut une modification indivisible > 4 Mio **et** n ≥ 64) |
| Simplicité | moyenne (comptabilité de la réservation accumulée, une seule réserve partagée) | bonne | bonne : le cas normal réutilise les pages d'historique ; une seule petite voie à part |
| Réutilisation | — | pages d'historique | pages d'historique |
| Évolutivité | neutre | neutre | `max` est un champ de `history-request` ; le quantum et la taille de la voie sont des constantes |

Pourquoi C : elle prend à B ce qui supprime le problème (presque aucun objet ne dépasse une
part si le receveur fixe la taille des pages) et à A ce qui garantit l'admission du reste (une
file avec réservation), et elle remplace le seuil de débit par un quantum de partage du temps
qui ne s'applique qu'à une voie rare et seulement quand quelqu'un attend. Ni A ni B seuls ne
résistent à un pair qui goutte sans jamais finir.

## Revue 06-fable

| # | Gravité | Constat | Changement | Où |
|---|---|---|---|---|
| F6-1 | Critique (avec Codex C5) | `CancelRead` ne rend le crédit qu'au RESET_STREAM du pair | Texte corrigé : crédit rendu à l'arrivée du RESET_STREAM ou du FIN (≥ 1 aller-retour, RFC 9000 §3.5/§4.5) ; **un seul flux annulé en attente** par session ; sans RESET_STREAM en **10 s**, GOAWAY PROTOCOL_VIOLATION et fermeture de cette session seule ; exposition bornée : un aller-retour pour un pair honnête (4,5 Mio de marge aux fenêtres maximales ; au tout début d'une connexion le contrôle peut attendre cet aller-retour) ; `ConnCredit` modélise le retour différé et la fermeture : 4 variantes, dont « pair muet sans fermeture » qui échoue | spec §5.1 (c)(d), §7.3, §10.7, §16.1 ; `tla/ConnCredit.tla` |
| F6-2 | Majeur | Deux sessions sans départage : boucle de reconnexion (DCUtR) | `SESSION_NONCE` (`u64`) dans le HELLO ; clé de session = (nonce du plus petit PeerID, nonce de l'autre) ; on garde le direct avant le relayé, puis la plus grande clé : même choix des deux côtés | spec §5.1, §5.3, §20.2 ; `compat.json#nonce-missing` |
| F6-3 | Majeur | Reprise au débit qui affame un pair lent | voir D1 | spec §7.2 |
| F6-4 | Mineur | Règle I « cesser de lire » contre §5.1 « annuler » | Règle I : annuler (STOP_SENDING) le REPO entrant et tout LARGE entrant de l'ancienne génération | spec §7.3 |
| F6-5 | Mineur | 60 s sans progrès sans « après LARGE_REPLY » | Le délai ne court qu'après `LARGE_REPLY` ; attendre sa réponse n'est jamais un échec | spec §7.2, §7.4 |
| F6-6 | Mineur | Destinataire de `history-request` | D'abord le pair qui avait livré le message, puis un autre membre actif qui détient le document, à tour de rôle | spec §5.5 |
| F6-7 | Mineur | Les 64 places de synchronisation initiale sans délai | Une place se libère à la réponse, à un `doc-unavailable`, au refus du document ou après 60 s | spec §7.4 |
| F6-8 | Mineur | 64 + 64 connexions contre 2 par pair | 128 entrantes, 128 sortantes, 2 par pair | spec §16.1 |
| F6-9 | Mineur | CONTROL « toujours lu » et sa file de 512 Kio | Écrit : la lecture ne s'arrête que le temps du traitement local (CPU, disque), jamais à cause du réseau ou de la webview | spec §16.1 |

## Revue 05-codex

| # | Constat | Changement | Où |
|---|---|---|---|
| C3 | Admission d'un objet plus grand qu'une part | voir D1 | spec §7.2, §10.6, §16.1 |
| C5 | Crédit rendu au RESET seulement ; fenêtres **maximales** 10/15 Mio, initiales 512/768 Kio | voir F6-1 ; valeurs effectives écrites (quic-go garde la connexion ≥ 1,5 × tout flux) ; P-QUIC vérifie les **maximums** et la fenêtre initiale | spec §5.1, §16.1 ; ADR P-QUIC |
| Passage | Credit et PeerDown sans session | PeerDown, Credit, Reset et Message portent l'époque `(session, génération)` ; tout message du pont d'une autre époque est ignoré | spec Annexe A ; `bridge-internal.json#bridge-peerdown-epoch` |
| Nouveau, Critique | La règle H ne répare pas une branche concurrente manquante | La réponse contient **toute modification hors du passé causal de `have`**, branches concurrentes comprises ; réponse terminale vide (`changes = []`, `last = true`) ; `history-request.max` | spec §9.6 ; CDDL ; `repo.json#history-request`, `#history-page-terminal`, `#history-page-empty`, `#history-request-no-max` |
| Nouveau | Remplacement par document : régénération ; LARGE > 16 Mio dans une file de 16 Mio | Après réinitialisation de l'état de synchronisation d'un (pair, document), l'adaptateur redemande un message pour ce document, qui prend la place ; la limite de 16 Mio vaut pour la voie en ligne, un LARGE attend seul dans sa voie ; un LARGE annoncé sans réponse est oublié après 10 min ; `LARGE_REPLY` (ex-`LARGE_PULL`) peut refuser | spec §7.2, §7.4, §16 ; `session.json#large-reply-*` |
| Nouveau | Plusieurs attestations gardées contre « seule la plus récente compte » | Règles écrites : acceptation si elle apporte une tête nouvelle, éviction par plus petit `seq` au-delà de 256 têtes, toutes celles gardées comptent ; §4.3 et §17 alignés | spec §4.3, §6.2, §17 |
| Nouveau | Le parseur des vecteurs accepte des clés autour de `__presence` et ignore les clés critiques internes | Enveloppe fermée (une seule clé) et recherche des clés `!` dans le CBOR interne ; vecteurs `repo.json#presence-extra-key`, `#presence-inner-critical` | `generate-repo.cjs.txt` |
| Portes | Garder toutes les portes ; étendre ConnCredit au délai FIN/RESET | Toutes les portes gardées (P-COMPAT comprise) ; P-TLA et P-QUIC précisées ; ConnCredit étendu | ADR §Confirmation |

## Simplifications de ce tour

Presque aucun objet ne dépasse plus une part : le receveur fixe la taille des pages. Le seuil
de débit disparaît ; il ne reste qu'un quantum de partage du temps, sur une voie rare.

## Reste ouvert après ce tour

- D1 à confirmer par les deux relecteurs.
- `RepoGen.cfg` non exhaustif ; passage entre sessions et crédits du pont argumentés, non
  modélisés ; objets proposés sans codec, admission des annonces déclarative (avant bascule,
  étape 8).

---

# Tour 4 : révision 5 (2.0.0-brouillon.4 → 2.0.0-brouillon.5)

Revues [07-codex](reviews/07-codex.md) et [08-fable](reviews/08-fable.md) (« revise », aucune
Critique) et débat [09-debate-D1](reviews/09-debate-D1.md) : **accord** des deux relecteurs.

## D1 — accord, appliqué

« C (pages ≤ part) + tranches Bao reprenables via §8.1 pour les modifications indivisibles plus
grandes qu'une part, tirées par empreinte depuis l'annonce LARGE, mises en attente sur disque
par auteur sous le quota N10, ordonnancées en DRR, sans quantum, sans voie, sans
réinitialisation sur la lenteur. » Appliqué :

| Élément de l'accord | Où |
|---|---|
| `LARGE{id, size, flags (bit indivisible), root = BLAKE3, change, doc}` ; le bit n'est posé qu'en réponse à `history-request` pour une seule modification plus grande que `max` | spec §5.2, §7.2 ; `session.json#large-indivisible`, `#large-indivisible-no-change`, `#large-flags-reserved` |
| tirage par `root` chez l'annonceur puis chez tout détenteur ; règle de service étendue (« ou une modification indivisible annoncée ou détenue », document admis, demandeur membre actif) ; l'annonceur garde la modification indexée par `root` tant qu'une demande est en cours | spec §8.1 |
| liaison document, auteur, empreinte Automerge, taille, racine Bao ; enveloppe CBOR faite localement ; chaîne de réception normale | spec §8.1 |
| attente **sur disque par auteur**, quota N10 ; d'ici là 1 modification ≤ 16 Mio par auteur et par receveur ; LRU dans la part de l'auteur, jamais sur un délai ; reprise persistée ; DRR ; 3 échecs → autre détenteur, puis règle H | spec §8.1, §16.1 |
| **voie des gros objets supprimée** : plus de quantum, de FIFO, de reprise | spec §7.2, §16.1, §10.6 |

Constats devenus sans objet grâce à l'accord : Fable « pas de signal d'éligibilité à la voie »
(le bit indivisible et `doc` sont dans LARGE) ; Fable « oubli à 10 min contre attente dans la
file de la voie » et « fin de file non définie » (plus de voie ni de file ; avec des parts fixes
un receveur honnête répond aussitôt, l'oubli à 10 min ne vise qu'un pair qui ne répond pas) ;
Codex « une modification de 16 Mio plus son enveloppe CBOR dépasse la voie » (plus de voie ;
le vrac transporte la modification brute, l'enveloppe est faite localement) ; Codex « refuser
LARGE ne dit ni le document ni s'il est indivisible » (`doc` et le bit sont dans l'annonce).

## Revue 07-codex

| # | Constat | Changement | Où |
|---|---|---|---|
| C3 | Les parts rétrécissent quand des pairs arrivent, les réservations ne sont jamais reprises : admission non prouvée | **Parts fixes** pour la mémoire réservée d'avance : `r = 256 Mio / 64 = 4 Mio` (64 = maximum de pairs actifs). Preuve : chaque pair a au plus une réservation ≤ `r`, donc la somme ≤ 64 × `r` = 256 Mio ; tout nouvel objet ≤ `r` est admis aussitôt, quelle que soit l'arrivée de pairs ; rien à renégocier. Les parts dynamiques restent pour ce qui est reprenable | spec §10.6, §16.1 |
| C5 | La règle I annule REPO **et** LARGE alors qu'une seule annulation peut être en attente ; ConnCredit ne modélise que REPO | La règle I n'annule plus que REPO ; un LARGE entrant de l'ancienne génération est lu jusqu'au bout et jeté (déjà dans sa réservation), il ne retient jamais de crédit ; ConnCredit est donc juste par construction (dit dans le modèle) | spec §5.1 (c), §7.3 ; `tla/ConnCredit.tla` |
| Nouveau | `LARGE_REPLY` sans génération | `LARGE_REPLY{gen, id, verdict}` ; une réponse d'une autre génération est ignorée | spec §5.2, §7.2 ; `session.json#large-reply-*` |
| Nouveau | Métadonnées de LARGE pour la règle H | voir D1 | |
| Nouveau | Enveloppe CBOR et voie de 16 Mio | sans objet (voir D1) ; `history-request.max` compte l'enveloppe | spec §9.6 |

## Revue 08-fable

| # | Constat | Changement | Où |
|---|---|---|---|
| F8-1 | Pas de signal d'éligibilité à la voie | sans objet (D1) | |
| F8-2 | Oubli à 10 min contre attente FIFO ; fin de file | sans objet (D1) | |
| F8-3 | LARGE annulé non compté | La règle I ne l'annule plus : lu jusqu'au bout et jeté | spec §5.1 (c), §7.3 |
| F8-4 | La marge de 4,5 Mio ne tient que pour une bascule | §5.1 (d) récrit : la vraie garantie est « le contrôle peut attendre jusqu'au RESET_STREAM : ≤ 1 aller-retour avec un pair honnête, ≤ 10 s avant fermeture sinon » | spec §5.1 (d) |
| F8-5 | Départage à clés égales | Puis la session Active la plus ancienne | spec §5.1 |
| F8-6 | Ligne émetteur du §11.2 | États `Annoncé → Demandé → Écrit → Fini`, `Refusé`, `Oublié` ; plus de « reprise de part » | spec §7.4, §11.2 |
| F8-7 | `HonestNoTeardown` vacante | Supprimée ; variante reproductible `tla/ConnCreditHonest.cfg` (pair honnête sans règle de fermeture : aucune erreur) | `tla/` |

## Simplifications de ce tour

La voie des gros objets, son quantum et sa file disparaissent ; les rares modifications
indivisibles réutilisent le vrac (Bao, reprise, DRR) déjà spécifié pour les blobs. Les parts
fixes de la mémoire réservée suppriment toute renégociation.

## Reste ouvert après ce tour

- `RepoGen.cfg` non exhaustif ; passage entre sessions et crédits du pont argumentés, non
  modélisés ; objets proposés sans codec (étape 8).

---

# Tour 5 : révision 6 (2.0.0-brouillon.5 → 2.0.0-brouillon.6)

Revues [10-codex](reviews/10-codex.md) et [11-fable](reviews/11-fable.md) : « revise », aucune
Critique, aucune divergence. Codex confirme fermés : C3, C5, métadonnées de LARGE, liaison de
`LARGE_REPLY`.

## Revue 11-fable

| # | Gravité | Constat | Changement | Où |
|---|---|---|---|---|
| F11-1 | Majeur | Remplacement LRU à l'arrivée : un auteur honnête avec deux modifications indivisibles fait tourner en rond un receveur lent | Un tirage en cours n'est **jamais** remplacé ; la deuxième attend (règle H) ; une entrée ne sort que **finie** ou **plus voulue** (document plus admis, obtenue autrement, principal retiré) ; jamais sur un délai | spec §8.1, §16.1 |
| F11-2 | Majeur (avec Codex) | Attente rangée dans un cache nettoyé à 24 h ; « §14.6 » inexistant | Nouveau §14 point 7 : sous le dossier de données du projet (`.inkwell/staging/<principal>/<root>`), carte des groupes vérifiés écrite atomiquement, pas un cache, sans limite de durée, prime le point 6 ; reprise après plus de 24 h testée (P-BORNES) | spec §8.1, §14 |
| F11-3 | Mineur | La réinitialisation d'un LARGE d'une époque passée compte comme une perte | La règle T vaut aussi pour les **événements** : fin, réinitialisation ou échec d'un flux d'une époque passée sont ignorés ; seul un échec de l'époque courante est une règle L | spec §7.2 (5), §7.3 |
| F11-4 | Mineur | « Garde indexée tant qu'une demande est en cours » non défini | **Index persistant** `root → (document, empreinte)` de toute modification indivisible annoncée, reçue ou obtenue, servi tant que le document est admis : couvre l'attente du premier WANT et les redémarrages | spec §7.2, §8.1 |
| F11-5 | Mineur | Principal provisoire avant les tuples d'auteur | Principal = clé d'auteur du tuple, et d'ici l'étape 8 le pair qui a fait l'annonce | spec §8.1 |
| F11-6 | Mineur | Annonce indivisible > 16 Mio sans issue | Violation (G1), refus définitif jamais redemandé | spec §7.2, §16.1 ; `session.json#large-indivisible-too-big` |
| F11-7 | Mineur | Bornes 67 108 797 alors que r = 4 Mio | Préambule LARGE et `history-request.max` ≤ 4 194 304 ; une annonce ordinaire plus grande n'est qu'un **avis** (l'émetteur ne garde rien, le receveur répond 0 et passe aux pages) | spec §5.1, §7.2, §16.1 ; CDDL ; `session.json#large-preamble-above-share` |
| F11-8 | Mineur | Règle H pendant un tirage | Suspendue pour le document D tant qu'un tirage pour D est en cours | spec §8.1 |
| F11-9 | Mineur | Vecteurs de la liaison indivisible | `repo.json#indivisible-binding-ok`, `#indivisible-hash-mismatch`, `#indivisible-size-mismatch` (vraie modification Automerge de ~70 ko), `#indivisible-serve-unadmitted` (MISSING) | `vectors/` |
| F11-10 | Mineur (avec Codex) | Reliquat « reprise sous contention » dans l'ADR ; ligne receveur du §11.2 | Conséquence récrite (parts fixes, pages, rien n'est repris) ; ligne receveur avec `Refusé` | ADR §Conséquences ; spec §11.2 |
| F11-11 | Remarque | Coût des pages successives | Écrit (`⌈H / 4 Mio⌉`, 50 pages pour 200 Mio) ; deux pages en vol par (pair, document) permises | spec §9.6 |

## Revue 10-codex

| # | Constat | Changement | Où |
|---|---|---|---|
| Enveloppe | Une modification brute ≤ `max` dont la page encodée dépasse `max` n'a pas de route | L'indivisibilité se décide sur la **page singleton encodée** (enveloppe comprise) ; vecteurs de bord `repo.json#page-route-fits` (max = taille encodée → page) et `#page-route-envelope-overflow` (max − 1 → indivisible, alors que la modification brute tient) | spec §7.2, §9.6 |
| D1 / cache 24 h | voir F11-2 | | |
| Reliquat ADR | voir F11-10 | | |

## Reste ouvert après ce tour

- `RepoGen.cfg` non exhaustif ; passage entre sessions et crédits du pont argumentés, non
  modélisés ; codecs `sync2` et objets proposés sans implémentation (étapes 4 et 8).

---

# Tour 6 : révision 7 (2.0.0-brouillon.6 → 2.0.0-brouillon.7)

Revues [12-codex](reviews/12-codex.md) et [13-fable](reviews/13-fable.md) : « revise », aucune
Critique, aucune divergence ; **le même Majeur trouvé indépendamment par les deux** (un annonceur
peut immobiliser l'emplacement d'attente avec une fausse racine). Codex confirme fermés :
enveloppe, attente hors du cache de 24 h, reliquat de l'ADR.

| # | Source | Constat | Changement | Où |
|---|---|---|---|---|
| T6-1 | Fable F13-2, Codex (Majeur) | Fausse racine et « goutte-à-goutte » : la règle H suspendue prive le receveur du document ; après l'étape 8, un relais occupe l'unique emplacement d'un auteur honnête avec son vrai `change` | Tout ce qui n'est pas vérifié est **imputé au pair annonceur**, toujours ; le quota N10 de l'auteur n'est crédité qu'après vérification de `change` ; **suspension de la règle H supprimée** (pages toujours demandables à d'autres détenteurs) ; **dédoublonnage par `root`** ; plus de principal provisoire ni de dépendance à l'étape 8 ; vecteur de rejeu `repo.json#indivisible-tuple-false-root` ; scénarios ajoutés à P-BYZ | spec §8.1, §16.1 ; ADR P-BYZ |
| T6-2 | Codex (PARTIEL) | Plusieurs relais contournent une limite par auteur réel | Borne écrite honnêtement : 1 tirage ≤ 16 Mio par pair annonceur et par receveur, ≤ 1 Gio au total ; rien ne limite *par auteur réel* avant vérification ; dédoublonnage par `root` | spec §8.1 |
| T6-3 | Codex (Majeur) | Index persistant sans borne, imputation ni suppression | Insertion **après vérification et admission** seulement (ou modification produite localement) ; retrait avec le document (désadmis, purgé) ou la modification ; borne : ≤ 1 entrée par 4 Mio d'historique vérifié (une modification indivisible fait plus de 4 Mio encodée), imputée au quota N10 de l'auteur | spec §8.1, §16.1 |
| T6-4 | Fable F13-3 | Deux pages en vol sûres seulement si une page est un préfixe causalement clos | Règle écrite : chaque dépendance d'une modification d'une page est dans le passé de `have` ou plus tôt dans la page | spec §9.6 |
| T6-5 | Fable F13-4 | Un LARGE d'une époque passée peut goutter et garder la réservation | Le délai de 60 s sans progrès s'applique aussi à lui (réinitialisé, réservation libérée) ; seule la règle L est omise ; il ne retient que la part du pair | spec §7.2 (5) |
| T6-6 | Fable F13-5 | Un avis doit franchir le pont pour calculer `root` | Un avis porte `root` et `change` nuls, s'annonce d'après la taille seule, sans passer les octets par le pont (kind 19 `Advice`) ; une annonce ordinaire ≤ `r` doit avoir un `root` non nul ; vecteurs `session.json#large-advice`, `#large-ordinary-zero-root`, `#large-advice-with-root` | spec §7.1, §7.2, Annexe A |

## Simplification de ce tour

Une seule règle d'imputation (le pair annonceur) remplace « principal = auteur, sauf avant
l'étape 8 » ; la suspension de la règle H disparaît.

## Reste ouvert après ce tour

- `RepoGen.cfg` non exhaustif ; passage entre sessions et crédits du pont argumentés, non
  modélisés ; codecs `sync2` et objets proposés sans implémentation (étapes 4 et 8).

---

# Tour 7 : révision 8 (2.0.0-brouillon.7 → 2.0.0-brouillon.8)

Revues [14-codex](reviews/14-codex.md) et [15-fable](reviews/15-fable.md) : « revise », aucune
Critique, aucune divergence ; le même Majeur trouvé par les deux (borne de l'index fausse si
`max` < `r`). Codex confirme fermés : rejeu tuple/racine, principal provisoire.

| # | Source | Constat | Changement | Où |
|---|---|---|---|---|
| T7-1 | Fable F15-2, Codex (Majeur) | L'indivisibilité dépend du `max` du demandeur, l'index et sa borne supposent `max = r` | **`max` fixé à `r` = 4 194 304** (CDDL, spec ; autre valeur refusée, `repo.json#history-request-wrong-max` ; le champ reste pour N14) ; « annoncée ou détenue » remplacé par « présente dans l'index du serveur » ; borne de l'index juste ; vecteurs de bord **à `max = r`** : `#page-route-fits` (modification de 4 194 098 o, page 4 194 304 o → page) et `#page-route-envelope-overflow` (4 194 099 o, page 4 194 305 o → indivisible), octets non recopiés (empreinte SHA-256 et recette de régénération) | spec §7.2, §8.1, §9.6 ; CDDL ; `repo.json` |
| T7-2 | Codex (nouveau Majeur) | 64 pairs actifs ne bornent pas les attentes laissées par des pairs déconnectés | **Plafond global de 1 Gio, pairs absents compris** ; une entrée est active si un détenteur connecté la sert ; au plafond : d'abord les finies ou plus voulues, puis les inactives en LRU ; jamais une active ; un pair connecté obtient toujours son emplacement (actives ≤ 64 × 16 Mio) ; scénario « 65 membres successifs » dans P-BYZ | spec §8.1, §14 (7), §16.1 ; ADR P-BYZ |
| T7-3 | Fable F15-3 | Un relais pressé goutte une plage, le détenteur honnête n'est jamais interrogé | **Plages doublées** : après 30 s, une plage en cours peut être demandée aussi à un autre détenteur ; la première réponse complète gagne ; scénario dans P-BYZ | spec §8.1 ; ADR P-BYZ |
| T7-4 | Fable F15-4 | État de synchronisation après un avis | Réinitialisé pour ce (pair, document), comme un message remplacé | spec §7.2 |
| T7-5 | Fable F15-5 | Attente liée au premier annonceur, perdue à son retrait | Attente indexée **par `root`** avec ses détenteurs ; l'imputation passe à un autre détenteur annonceur | spec §8.1, §14 (7) |
| T7-6 | Fable F15-5 | kind 19 `doc str8` contre kind 4 `doc str16` | `doc str16 (1–64)` ; vecteur `bridge-internal.json#bridge-advice` (Codex) | spec Annexe A |
| T7-7 | Codex (Mineur) | Le vecteur de rejeu tronquait la modification (« not enough data ») | Rejeu avec une **autre modification valide** : l'empreinte reçue est calculée, différente de `change`, imputation à l'annonceur vérifiée | `repo.json#indivisible-tuple-false-root` |

## Reste ouvert après ce tour

- `RepoGen.cfg` non exhaustif ; passage entre sessions et crédits du pont argumentés, non
  modélisés ; codecs `sync2` et objets proposés sans implémentation (étapes 4 et 8).

---

# Tour 8 : révision 9 (2.0.0-brouillon.8 → 2.0.0-brouillon.9)

Revues [16-codex](reviews/16-codex.md) et [17-fable](reviews/17-fable.md) : « revise », **un seul
Majeur, le même** chez les deux, aucune Critique, aucune divergence. Codex confirme fermés :
index (`max = r`), rejeu, vecteur `bridge-advice`.

| # | Source | Constat | Changement | Où |
|---|---|---|---|---|
| T8-1 | Codex, Fable F17-2 (Majeur) | Deux définitions d'« active » : un pair connecté qui sert plusieurs racines laissées par des absents en rend plusieurs actives hors de tout emplacement (Codex : 63 + 1 × 2 → 65 actives, > 1 Gio ; Fable : X met en attente R1…Rn puis part, Y les annonce toutes et goutte) | **Une définition** : chaque pair connecté possède **un** emplacement de 16 Mio ; une entrée est active **si et seulement si** elle occupe l'emplacement d'un pair connecté qui la détient ; seules les actives sont tirées ; une entrée dont les détenteurs connectés ont tous leur emplacement pris est inactive. Attribution (annonce nouvelle, dédoublonnage, départ du pair attribué, redémarrage) **seulement dans un emplacement libre**, avec **réservation atomique** de la taille ; au redémarrage, réattribution une par emplacement. D'où actives ≤ pairs connectés × 16 Mio ≤ 1 Gio, et une réservation dans l'emplacement d'un pair connecté réussit toujours (en retirant les finies, puis les inactives). Les deux contre-exemples sont des scénarios de P-BYZ | spec §8.1, §16.1 ; ADR P-BYZ |
| T8-2 | Fable F17-3 | « Retiré de la liste » ambigu | « Retiré de la liste des membres », distingué de « se déconnecte » ; les deux rendent l'entrée inactive | spec §8.1 |
| T8-3 | Codex (Mineur) | « PEUT doubler » ne garantit pas l'absence de retard | **DOIT** doubler une plage en cours depuis 30 s s'il existe un autre détenteur | spec §8.1 |
| T8-4 | Fable F17-4 | Borne « 1 par 4 Mio » | « ≈ 4 Mio » (plus que `r` moins l'enveloppe) | spec §8.1 |
| T8-5 | Fable F17-4 | §17 ne cite pas le plafond d'attente | Ajouté à « Épuisement » | spec §17 |
| T8-6 | Fable F17-4 | L'ADR cite encore « brouillon.2 » | « brouillon.9 » | ADR §Décision |

## Reste ouvert après ce tour

- `RepoGen.cfg` non exhaustif ; passage entre sessions et crédits du pont argumentés, non
  modélisés ; codecs `sync2` et objets proposés sans implémentation (étapes 4 et 8).

---

# Tour 9 : révision 10 (2.0.0-brouillon.9 → 2.0.0-brouillon.10)

Revues [18-codex](reviews/18-codex.md) (« revise ») et [19-fable](reviews/19-fable.md)
(« **accept** »). La divergence sur l'équité des emplacements a été tranchée par le débat
[20-debate-D2](reviews/20-debate-D2.md) : **accord**, appliqué ici.

## D2 — accord, appliqué

| Élément de l'accord | Où |
|---|---|
| À chaque libération ou disponibilité d'un emplacement (fin ou abandon du tirage, connexion, redémarrage), réservation **atomique** pour l'entrée inactive éligible **de plus petit rang d'attente** (ordre de première annonce), **avant toute nouvelle annonce** | spec §8.1, §16.1 |
| Rang conservé à travers les réannonces (dédoublonnage) et les redémarrages (persisté) | spec §8.1 |
| Aucun transfert actif préempté ; plafonds et règle H inchangés | spec §8.1 |
| Hypothèse de vivacité écrite : au moins un détenteur honnête, connecté et disponible ; borne : entrées de rang plus petit chez ce détenteur × un transfert de 16 Mio | spec §8.1 |
| Scénario « R face à des annonces renouvelées » dans P-BYZ | ADR P-BYZ |
| **À confirmer par les deux relecteurs** : la variante de Fable « plus récemment avancée d'abord » au seul redémarrage n'est pas retenue ; une seule règle, l'ordre d'attente partout | spec §8.1 |

**Éviction des inactives et ordre d'attente** (vérification demandée) : l'éviction au plafond
pouvait retirer une entrée honnête en file avant son tour. Précédence désormais écrite : finies ou
plus voulues, puis inactives **sans détenteur connecté** (LRU), puis seulement les inactives
éligibles, du plus grand rang au plus petit ; et retirer une entrée retire ses **octets**, jamais
son rang (enregistrement de ~100 octets, ≤ 64 par pair). Une entrée en file peut donc perdre ses
octets si le plafond est plein d'actives, mais jamais son tour : la borne d'attente ne change pas
(elle repart de zéro à son tour). Scénario ajouté à P-BYZ.

## Revue 18-codex

| # | Constat | Changement | Où |
|---|---|---|---|
| Vivacité (Majeur) | Une ancienne entrée peut rester inactive si une nouvelle annonce passe toujours devant | voir D2 | spec §8.1 |
| Règle H sans borne (Majeur) | Redemander ne garantit pas l'admission | Borne d'attente établie sous l'hypothèse d'un détenteur honnête connecté ; sans lui, aucune garantie possible, la règle H reste le recours (écrit) | spec §8.1 |

## Revue 19-fable (accept)

| # | Constat | Changement | Où |
|---|---|---|---|
| F19-3 | Pas de déclencheur à la libération ; ordre non défini | voir D2 (FIFO, pas « plus récemment avancée ») | spec §8.1 |
| F19-4 | Un détenteur retiré de la liste des membres doit sortir de la liste des détenteurs | Écrit ; le doublement d'une plage exige un autre détenteur **connecté et membre** | spec §8.1 |
| F19-5 | « ≤ 1 par 4 Mio » contre « ≈ 4 Mio » | §16.1 aligné (« ≈ 4 Mio ») | spec §16.1 |

## Reste ouvert après ce tour

- Confirmation par les deux relecteurs de l'ordre d'attente unique (y compris au redémarrage).
- `RepoGen.cfg` non exhaustif ; passage entre sessions et crédits du pont argumentés, non
  modélisés ; codecs `sync2` et objets proposés sans implémentation (étapes 4 et 8).

## Tour 10 — confirmation (2026-11-01)

Codex (`reviews/21-codex.md`) et Fable (`reviews/22-fable.md`) **acceptent** la révision 10. Seule remarque commune,
mineure : la cellule « modifications indivisibles en attente » du §16.1 résumait l'éviction en « inactives en LRU » ;
elle reprend désormais l'ordre complet du §8.1 (finies ou plus voulues, puis inactives sans détenteur connecté en LRU,
puis éligibles du plus grand rang au plus petit ; octets retirés, rang gardé). Aucun changement de règle.

# Révision 11 (2.0.0-brouillon.10 → 2.0.0-brouillon.11, 2026-11-09) : sonde de lien

Bloc C5S ([ADR 0036](../adr/0036-link-probe.md), docs/plans/2026-11-09-c5-sound.md). Le chiffre de perte
du W33 (Annexe A.1, `lossPermille`) comptait les déclarations de perte de l'émetteur (quic-go v0.64.1
`PacketsLost`, déclarations à tort et marques ECN-CE comprises) sur tous ses paquets envoyés (ACK seuls
compris) : il ne mesurait pas ce que le réseau perd. Il vient désormais de ce que le pair a reçu.

| Changement | Où |
|---|---|
| Protocole autonome `/inkwell/linkprobe/1.0.0` : compteurs `sent(C)` et `received(C)`, flux par connexion, messages PROBE et ECHO, sondeur et répondeur, bornes, erreurs, versions et absence, sécurité et confidentialité | spec §8.5 (nouveau), §2 |
| `quality` : le niveau de la sonde (bon, moyen, mauvais, inconnu), seul montré à la personne ; `lossPermille` et `lossScope` définis par la sonde, `lossPermille` gardé comme diagnostic ; 0xFFFF veut dire inconnu, plus « moins de 50 paquets » | §8.5.5 étape 6, Annexe A.1 |
| Bornes de la sonde | §16.1 |
| Pair byzantin et confidentialité de la sonde | §17, §18 |
| Identifiant de protocole ; registre des types de message de la sonde | §20.6, §20.8 (nouveau) |
| Schéma des vecteurs : `events` (scripts de machines à états) et `scope` (`transport`) ; trois décodeurs | §21, `vectors/linkprobe.json` |
| Modèle TLA+ `LinkProbe` (16 propriétés, 4 configurations, 19 mutants) | §21, `tla/` |

## Revue indépendante 1 de la sonde (2026-11-09) : 17 constats, conception du répondeur revue

| # | Constat | Changement | Où |
|---|---|---|---|
| 1 | Bornes du répondeur par flux, promises par connexion | crédit et refus par connexion, à travers les flux ; refus 60 s des nouveaux flux après une violation du répondeur ; op `stream` des scripts | §8.5.6, §8.5.10, `linkprobe-responder-per-connection`, `-replay`, `linkprobe-host-ban` |
| 2 | Flux de sonde sans limite du gestionnaire de ressources | ligne du §16.1 : 1 entrant (+1 en fermeture), 1 sortant par connexion | §8.5.3, §16.1 |
| 3 | Lecture après la fin du flux : texte, code, vecteur et modèle en désaccord | octets lus après la fin jetés sans effet, partout | §8.5.3, vecteurs `-ended`, TLA+ `SameStream` |
| 4 | Un sondeur honnête bloqué par le réseau déclenchait la règle d'inondation | sondes jetées sans faute (état constant) ; TLA+ : blocage puis rafale, `HonestNoViolation` | §8.5.6, `linkprobe-responder-drops-free`, mutant `FloodLimit` |
| 5 | « Bloquerait » non défini | écrivain d'un message ; PROBE sauté, ECHO jeté sans crédit ; vecteurs `blocked` | §8.5.3, `-blocked`, `-one-message` |
| 6 | GREASE sans débit contre un budget d'ignorables | ignorables sautés sans compte ; au plus un GREASE par flux ; phrase de budget au §20.8 | §8.5.4, §8.5.9, §20.8 |
| 7 | Issue de la négociation ambiguë | négociation menée avant le premier PROBE ; `na` → plus jamais ; vecteurs hôte | §8.5.3, §8.5.5, `linkprobe-host-negotiate`, `-unsupported`, `-open-failed` |
| 8 | MUST sans vecteur ; cas de longueur incomplets | type de script `linkprobe_host` (sans E/S) ; tableau de couverture §8.5.11 ; longueurs et types ajoutés | §8.5.11, §21 |
| 9 | Modèle TLA+ plus étroit que les garanties | crédit par connexion, plusieurs flux, fins et réouverture, blocage, règle après la fin, un sondeur qui inonde (`LinkProbeGreedy`) ; `EchoBound`, `SampleMatches`, `Reopens` ; `FigureInRange` avec données et NMin 2 face à un pair hostile | `tla/LinkProbe.tla` |
| 10 | « À l'établissement de C » non défini | dès le premier paquet de C, Initial compris | §8.5.2 |
| 11 | Espacement absent de l'état | `dernier_envoi` par connexion ; vecteur après fin et réouverture | §8.5.5, `-reopen-spacing` |
| 12 | FIN du sondeur contre la règle de lecture | lit et jette jusqu'à la fin du pair, sans violation | §8.5.3, `linkprobe-host-close` |
| 13 | Troncature puis FIN | verdict `incomplete` ; fin ordinaire, échantillons gardés | §8.5.4, §21, `linkprobe-host-truncated-end` |
| 14 | Relais tiers et invités du salon | table des rôles ; relais dans §8.5.10 | §8.5.1, §8.5.10 |
| 15 | Détails de temps | `max_ack_delay` 25 ms par défaut ; horloge ≤ 1 ms ; premier PROBE à la fin de la négociation ; `r` lu à la délivrance ou après (biais vers moins de perte) ; temps écoulé plafonné avant le crédit | §8.5.2, §8.5.5, §8.5.6 |
| 16 | Le délai de l'écho révèle la charge du répondeur | dit, résiduel accepté | §8.5.10, §18 |
| 17 | Tampons de version | README et vecteurs à 2.0.0-brouillon.11 / 2.0.0-draft.11 | `README.md`, `vectors/*.json` |

## Revue indépendante 2 de la sonde (2026-11-09) : 18 constats ; l'exactitude décidée par les chiffres

| # | Constat | Changement | Où |
|---|---|---|---|
| 4 | L'affirmation d'exactitude était fausse ; rien ne bornait l'erreur | erreur `(C_fin − C_début)/ΔS`, des deux signes ; mesurée (c5model `accuracy`) : 33,0 ‰ au 99,9ᵉ centile quand la sonde attend derrière des données (croisement, et deux échantillons rapprochés par les sondes tardives) ; **priorité la plus haute (DOIT)** : 10,6 ‰ ; **échantillons à au moins W/2 = 15 s l'un de l'autre (DOIT, `LinkProbeMinSpan`)** : 2,7 ‰ ; `received` lu à la délivrance (DOIT) ; N 50 → 200 ; borne énoncée ; TLA+ `Exact` ; règle C5 inchangée (σ_z 0,55-0,64 ≤ 1,14) | §8.5.3, §8.5.5 « Exactitude », §8.5.6, ADR 0036 « Levels » (ex-« Accuracy ») |
| 8 | Tous les échos tardifs sous une liaison montante saturée | mesuré : 0,04 tardif par accepté avec un émetteur cadencé, 4,9 si la sonde attend 300 ms ; le PTO reste la borne (l'élargir laisserait passer une sonde retransmise, qui croise) : chiffre inconnu plutôt que faux (0,20 des fenêtres) | ADR 0036 « Levels » (ex-« Accuracy ») |
| 1 | Inondation sans borne côté lecteur | borne de `seq` insensible aux retards (la négociation précède la première sonde) ; un ignorable par message critique, plus un ; `Decode` sans copie | §8.5.4, §8.5.6, `-seq-bound`, `-stall`, `-ignorable-*`, `linkprobe-host-inbound-flood` |
| 2 | Flux de sonde non lus | « toujours lu », comme le §5.1 (a) | §8.5.3 |
| 3 | Limite du gestionnaire de ressources inexprimable par connexion | 4 entrants et 2 sortants par pair ; l'hôte garde 1 et 1 par connexion | §16.1 |
| 5 | Flux rouvert aussitôt | refus 30 s après toute fin | §8.5.6, `-reopen-gap`, `linkprobe-host-inbound-fin` |
| 6 | Pas de délai pour la négociation ni la fermeture | 10 s ; réinitialisation `B` après le FIN ; un flux à demi fermé existe encore | §8.5.3, §8.5.5, `-negotiation-timeout`, `-closing-timeout` |
| 7 | Formule du PTO sans vecteur, arrondi non dit | vecteurs `linkprobe_pto` ; arrondi vers le haut à la ms | §8.5.5, §21 |
| 9 | Sémantique des scripts d'hôte absente | valeurs par défaut, une lecture par événement, au plus un ECHO par lecture | §8.5.3, §21 |
| 10 | Pas d'identité de flux | identités des flux entrants ; un flux refusé est sans effet | §8.5.3, `linkprobe-host-second-inbound` |
| 11 | Rôles sous-spécifiés | union, évaluation à l'ouverture, réinitialisation au changement ; client de relais défini ; QUIC brut v1 ou v2 | §8.5.1, `-two-roles`, `-roles-change`, `-webtransport` |
| 12 | Couverture incomplète | test d'architecture (porte) ; `-stale-above-sent` ; limite GREASE tenue par le lecteur | §8.5.11 |
| 13 | TLA+ plus étroit que les garanties | refus et réouverture, second flux d'un sondeur qui inonde, réinitialisation vue par le sondeur, borne de débit, `Exact` | `tla/LinkProbe.tla` |
| 14 | Fermeture pendant la négociation ignorée | FIN dès qu'elle réussit | §8.5.3, `-close-negotiating` |
| 15 | `fini` dans l'hôte seulement | par connexion, dans le sondeur | §8.5.5, `TestProberExhaustedForGood` |
| 16 | Le lecteur gardait plus que dit | tampon fixe de 65 octets ; `FuzzHost` | §8.5.4 |
| 17 | Une reconnexion efface refus et crédit | dit, borné par les connexions | §8.5.10 |
| 18 | Échantillons comparés par valeur | par indice | `machines.go` |

## Revue indépendante 3 de la sonde (2026-11-10) : 13 constats ; décision de l'utilisatrice : un niveau, plus de promesse au pour mille

Deux constats graves : la priorité exigée n'est pas réalisable sur go-libp2p v0.51 et quic-go v0.64.1 (et le
modèle supposait son propre résultat), et les 99,9ᵉ centiles reposaient sur une seule graine. Suivant la règle du
projet (quand c'est trop difficile, on redéfinit le problème), l'utilisatrice a changé la promesse : la personne
voit la qualité d'un lien en trois niveaux, bon, moyen ou mauvais, plus inconnu (W33 : simple, sans jargon) ; la
promesse de précision au pour mille est abandonnée ([ADR 0036](../adr/0036-link-probe.md) « Levels »).

| # | Constat | Changement | Où |
|---|---|---|---|
| — | Ce que la personne voit | niveau du §8.5.5 étape 6 : seuils 1 % et 10 % de perte, 500 ms et 2 s d'aller-retour, bandes d'hystérésis 0,5 / 2,5 % et 5 / 15 %, 400 / 625 ms et 1,6 / 2,5 s, tirées du modèle (`c5model.py flicker`) ; `quality` d'Annexe A.1 ; `lossPermille` gardé comme diagnostic, jamais montré comme une qualité ; C5 devient un test de classement (3000 parcours : 0 faux échec, ≤ 1,0e-3 ; puissance ≥ 0,999 contre « toujours bon », « toujours mauvais », niveaux inversés, sans hystérésis, ancien chiffre) | §8.5.5, §8.5.7, §16.1, Annexe A.1, ADR 0036, plan C5S §4 |
| 1 | Priorité irréalisable ; le modèle la supposait | **PEUT** au lieu de DOIT ; le modèle n'en a aucune et fait croiser retransmissions et paquets d'ACK seuls | §8.5.3, `c5model.py` |
| 2 | 99,9ᵉ centiles d'une seule graine | 10 graines × 500 fenêtres, borne supérieure à 95 % ; les tests vérifient chaque graine ; borne prudente `(p₀ + p₁ + 2) / ΔS` et ≤ 15 ‰ dans chaque condition modélisée | §8.5.5 « Exactitude », `c5model.py errors` |
| 3 | `received` « dans l'étape de délivrance » irréalisable (±1) | « aussitôt après l'appel de lecture qui a rendu le PROBE » ; ±1 et lecture tardive modélisés ; test d'intégration du compteur à chaque montée de quic-go (porte C5S) | §8.5.6 |
| 4 | Fermeture : tuyau à déchets | au plus 1024 octets lus et jetés après le FIN, puis réinitialisation | §8.5.3, `-closing-junk` |
| 5 | « Cesser de mesurer » contradictoire | définitif pour la connexion (état `arrêté`), le sondeur répond toujours ; vecteurs corrigés | §8.5.3, §8.5.5, `-close`, `-closing-timeout`, `-close-negotiating` |
| 6 | Borne de `seq` trop stricte (acceptation lente), temps négatif | `ouvert_à` défini (acceptation) ; temps ramené à 0 ; au-dessus de la borne, 20 de marge jetés sans faute, violation au-delà ; TLA+ : retard d'acceptation (`LinkProbeAccept`, mutant `LinkProbeNoDropBand`) | §8.5.6, `-seq-bound`, `-accept-delay`, `TestSeqBoundClampsBeforeOpening` |
| 7 | DOIT sans vecteur | octets sur un flux refusé (`-second-inbound`) ; `attente` vidée à la fin (`-end-clears-pending`) ; `dernier_r` remis à 0 après violation, gardé après une fin (`-violation-forgets-received`, `-end-keeps-received`) ; `r = sent(C)` (`-received-equals-sent`) ; refus de 30 s après un changement de rôle (`-roles-refusal`) ; `dernier_envoi` et `M` inobservables : dits informatifs ; GREASE de l'émetteur : ligne de couverture | §8.5.5, §8.5.11 |
| 8 | Points à deviner | §21 : un vecteur de message porte un seul message, `roles` nul, `pto_ms` par défaut 0, minuteries aux événements ; « 10 s » inclusif ; messages critiques comptés au budget ; ordre épuisé → trop tôt → occupé ; instant d'établissement ; retours de `open` (`already_open`, `exhausted`), d'une fin sans flux, d'une négociation non demandée | §8.5.3 à §8.5.6, §21 |
| 9 | Biais du `min` attribué aux retardataires | dit : le `min` coupe les erreurs négatives | §8.5.5 « Exactitude », ADR 0036 |
| 10 | Chiffres incohérents entre spec, ADR et modèle | une seule source, les commandes de `c5model.py`, avec graines et bornes | ADR 0036 « Levels » |
| 11 | Refus non comptés | résiduel dit (borné par `MAX_STREAMS` et le gestionnaire de ressources) | §8.5.10 |
| 12 | Négociation réussie mais ouverture impossible : flux laissé ouvert | réinitialisé | `host.go` |
| 13 | Limite du gestionnaire de ressources conditionnelle | dite : tant que les portées *peer* et *transient* laissent de la place | §16.1 |

## Revue indépendante 4 de la sonde (2026-11-10) : la règle C5 ne voyait pas un niveau qui ne redescend jamais

Le terme de croisement de la tolérance (P3 ≈ 6,7 ‰, P4 ≈ 13 ‰) dépassait le seuil de descente de 5 ‰ : la règle
permettait toujours de rester « moyen ». Corrigé à la racine : C5 lit chaque pas de l'échantillonneur (niveau et
chiffre), et le niveau doit être **exactement** celui du §8.5.5 étape 6 appliqué aux chiffres montrés (R1) ; le
chiffre, lui, doit suivre la vérité des qdiscs (R2). 3000 parcours : 0 faux échec (≤ 1,0e-3) ; chaque mutant exigé rejeté 3000 fois sur 3000 (≥ 0,999), dont « toujours moyen », collant, entrée au seuil de montée, seuils ×2, M5b et fenêtre de 60 s.

| # | Constat | Changement | Où |
|---|---|---|---|
| 1 | Un niveau qui ne redescend jamais passait C5 | R1 exact ; phase d'entrée P0 (perte indépendante de 1,75 %, trafic triplé) ; trafic de 120 paquets/s ; mutants « toujours moyen », collant, entrée au seuil de montée, seuils ×2 et ×0,5, aller-retour ÷10, M5b, fenêtre de 60 s | plan C5S §4, `c5model.py`, ADR 0036 « Levels » |
| 2 | DOIT sans vecteur | refus `B/2` après une réinitialisation du pair, borne de `seq` depuis l'acceptation, fermeture sans flux, `dernier_seq` avancé par une sonde jetée, budget des ignorables avec sondes jetées et échos périmés, `kGranularity`, crédit exact, table `linkprobe_level` (chaque seuil et un en dessous) ; surdéclarations du §8.5.11 corrigées, équivalents nommés | §8.5.11, §21, `vectors/linkprobe.json` |
| 3 | Points de l'hôte et du sondeur | ordre trop tôt / occupé, rôle changé pendant la négociation ou sur un flux ouvert (`reprise = B`), le niveau avance à chaque nouveau chiffre | §8.5.5, `-spacing`, `-roles-negotiating`, `-roles-open` |
| 4 | Entrée depuis inconnu | milieu gardé ; l'hystérésis survit à moins de `W` d'inconnu, oubliée au-delà | §8.5.5 étape 6, `-level-short-unknown` |
| 5 | Borne de `seq` sensible aux horloges | marge multiplicative de 1/64 | §8.5.6, `-seq-skew` |
| 6 | `ouvert_à` flou | fin de la négociation du répondeur | §8.5.6 |
| 7 | Mise en œuvre go-libp2p, `max_ack_delay`, PMTUD | recette (`Conn.NewStream`, `SelectProtoOrFail`, `SetProtocol`) ; 26 ms par défaut (quic-go) ; biais des sondes PMTUD borné | §8.5.3, §8.5.5 |
| 8 | Niveau d'un lien relayé | `quality = 0` (le premier saut n'est pas le lien) ; `lossPermille` du premier saut en diagnostic | Annexe A.1, §8.5.10 |
| 9 | Aller-retour | médiane basse dans le modèle ; mutant aller-retour ÷10 dans C5 ; vecteurs `linkprobe_level` `rtt` | `c5model.py`, §21 |
| 10 | Incohérences | ADR sur les ignorables (comptés dans un budget) ; « Accuracy » → « Levels » ; 1,75 changement par heure partout ; vecteurs `proposed` ; citation de `sync/1` d'Annexe A.1 ; octets de fermeture exacts (762) | ADR 0036, Annexe A.1, §8.5.3, §21 |

## Réalisation de C5S (2026-11-10) : deux écarts avec la réalité, reformalisés

| Constat | Changement | Où |
|---|---|---|
| quic-go v0.64.1 jette un paquet en retard comme doublon possible avant de le compter (`IgnorePacketsBelow`, `IsPotentiallyDuplicate`) : sans aucune perte du réseau, 20 % de paquets en retard de 30 ms donnaient 5 %, de 60 ms 15 % | `received(C)` compte les paquets que la pile a **acceptés** ; le chiffre est la part des paquets que la pile du pair n'a pas acceptés (l'émetteur les renvoie : une perte pour la personne) ; P4 réordonne désormais dans la tolérance de quic-go (40 ms ± 8 ms par saut) et reste bon ; modèle `_discard_late` | §8.5.2, ADR 0036 « Levels », plan C5S, `c5model.py`, `LinkProbe.tla` (commentaire) |
| Le trafic du modèle (120 paquets/s) est hors de portée du test (frappe : environ 8 paquets/s ; une frappe plus rapide déclenche la réinitialisation « le pair ne lit pas » du pont) | une source de trafic propre à netsim, à débit fixe, dans la seule construction `-tags server` (un flux `/inkwell/netsim-fill/1.0.0` lu et jeté par le pair) ; garanties recalculées | plan C5S §5 |
| L'aller-retour affiché (`rttMs`, celui de quic-go) était biaissé vers le bas de 8 à 15 % dès que le trafic est dense sur un lien qui réordonne : `smoothed_rtt` n'échantillonne que l'acquittement du plus grand paquet ([RFC 9002 §5.1]), donc surtout les paquets qui ont doublé ; C4 de netsim 5 sortait de sa borne (46 ms pour 60) | une seule mesure par lien : `rttMs` et `rttVarMs` viennent des échantillons de la sonde (médiane basse, la même que celle du niveau, et médiane basse des écarts) sur un chemin `lan` ou `direct` dès que son chiffre est connu ; QUIC ou ping sinon (relais compris) ; borne de C4 inchangée | Annexe A.1, `protocol/linkprobe`, `internal/transport/p2p/links.go` |
| Une seule étape de P2>P3 (run 5-s1-r8) lisait 21 ‰ pour une vérité de 2 à 5 ‰ : la plus ancienne sonde de la fenêtre, perdue à la fin de P2 et retransmise sur le chemin de 60 ms, était acceptée parce que `rttvar`, gonflé par la baisse de 300 à 60 ms, portait le PTO vers 0,7 s ; le modèle tirait chaque sonde d'un profil fixe, avec un PTO fixe | règles inchangées ; modèle fidèle aux changements de profil (estimation du RTT de RFC 9002 nourrie par les ACK simulés, PTO à la lecture de l'écho, seuil de temps de quic-go, retransmission sur le profil de son instant, blocage en tête de ligne d'un profil à l'autre) ; tolérance de R2 élargie de `transition_lag / (W − 2)` à un changement de l'aller-retour, déduite du pic du PTO (24 ‰ pour P2>P3) ; exactitude informative : 15,4 ‰ sur un profil fixe, 16,2 ‰ à un changement | §8.5.5 « Exactitude », `c5model.py`, `c5model_test.py` (`Transition`) |

# Bloc PU1 : pair annoncé après son accusé (2026-11-16, proposé)

Constat du bloc HP1r (session 5) et débat avec Codex du 2026-11-16 : `PeerUp` suivait le retour de
l'ouverture du flux sync, que libp2p rend sans aucun octet du pair quand le protocole est déjà connu
(négociation optimiste) ; une connexion fermée aussitôt par le pair donnait `PeerUp` puis
`PeerDown`. Plan : [2026-11-16-pu1-peerup-after-acceptance.md](../plans/2026-11-16-pu1-peerup-after-acceptance.md).

| Constat | Changement | Où |
|---|---|---|
| L'ouverture d'un flux ne prouve pas que le pair l'a accepté (négociation optimiste de go-libp2p) | accusé d'un octet `0x01`, écrit par le répondeur après l'admission et avec la connexion gardée, avant d'attendre sa propre annonce ; `PeerUp` seulement après lui ; délai commun de 15 s | §8.7, §16.1 |
| Le passage au direct pouvait porter la session sur un flux jamais accepté | le remplacement attend l'accusé du nouveau flux ; sinon abandon sans événement | §8.7.4 |
| Changement incompatible du flux existant | `/inkwell/sync/2.0.0` remplace `/inkwell/sync/1.0.0` (bascule nette, aucune version publiée) | §8.7.8, §20.6 |
| Preuves | vecteurs `syncack.json`, modèle `PeerUpAck` (S1–S3, L1–L2, M1–M5, trois témoins), décodeur fuzzé `protocol/syncack` | §8.7.9 |

# Bloc PU1b : ordre des flux sync entrants d'un pair, deux places (2026-11-16, proposé)

Revues du code de PU1 par Codex (deux tours) et décision de conception : une place dans l'ordre des
flux entrants d'un pair était un maillon de chaîne qu'un flux parti avant son tour gardait, sans
borne ; un pair byzantin qui réinitialise ses flux en boucle accumulait places et attentes. Plan :
[2026-11-16-pu1b-inbound-order.md](../plans/2026-11-16-pu1b-inbound-order.md).

| Constat | Changement | Où |
|---|---|---|
| L'ordre des flux entrants n'était ni borné ni retirable | liste dans l'ordre d'arrivée ; deux places par pair (toutes connexions et générations) ; un flux parti sans trame la quitte aussitôt et réveille ses successeurs (P-8, P-9) | §8.7.3, §16.1 |
| Un refus fermait toujours les connexions au pair | refus pour capacité (réinitialisation de code `0x1002`) : l'ouvreur garde sa session et réessaie dans les 15 s ; tout autre refus : `ClosePeer` | §8.7.4, §8.7.5 |
| Preuves | vecteurs `syncorder.json`, modèle `SyncOrder` (Q1–Q4, deux témoins), porte `gates/PU1b.toml` | §8.7.9 |

# Bloc PU1c : cycle de vie d'un flux entrant, voies sync et vrac (2026-11-17, proposé)

Revues du code de PU1b par Codex (trois tours) et de l'ébauche de conception (verdict CHANGE, chaque point appliqué) :
cinq constats d'une seule cause, un traitement qui attend là où la fin de son propre flux ne se voit pas ; la voie vrac
avait les mêmes défauts. Plan : [2026-11-17-pu1c-inbound-lifecycle.md](../plans/2026-11-17-pu1c-inbound-lifecycle.md).

| Constat | Changement | Où |
|---|---|---|
| Un flux en attente pouvait ne plus voir sa fin (veilleur aveugle après un octet, attente du budget sans annulation) | un seul lecteur par flux ; sonde d'un octet au plus toutes les 250 ms au plus, 256 o gardés ; fin sans octet non lu vue aussitôt, réinitialisation en 250 ms, fin derrière des octets à son tour (P-10, P-11) | §8.7.3, §16.1 |
| Les flux en attente prenaient le budget de réception partagé | budget pris seulement à partir du tour ; bloqué : libéré par la place rendue, la perte de sa connexion ou la fermeture du nœud ; limite de ressources assumée pour sa propre réinitialisation (P-12) | §8.7.3, §16.1 |
| Une fin après des trames entières et une trame tronquée pouvait jeter les trames entières | tout préfixe sondé non vide garde la place jusqu'au tour, puis le décodeur livre les trames entières (P-11) | §8.7.3 |
| Sur QUIC, les flux en attente des deux voies pouvaient épuiser le crédit de la connexion avant la tête | fenêtres initiales réglées par le nœud, 128 Kio par flux et 1 Mio par connexion, (places × voies + 1) × 128 Kio ≤ 3/4 × 1 Mio, la fenêtre de connexion réservée au gestionnaire de ressources (128 Mio à 128 connexions) ; contre-pression entre les voies assumée (P-13) | §8.7.3, §16.1 |
| La voie vrac prenait sa place après l'attente de l'annonce et n'avait ni places ni refus | `/inkwell/bulk/2.0.0` : accusé, deux places, ordre et cycle de vie de §8.7.3, refus pour capacité `0x1002`, sans `ClosePeer` (P-14) | §8.1, §8.7.8, §20.6 |
| Preuves | vecteurs `inbound.json`, modèle `InboundLifecycle` (les deux voies à la fois, y compris byzantines ; QC1–QC8, quatre témoins), porte `gates/PU1c.toml` | §8.7.9 |

# Bloc HP1c : circuit d'une ronde et connexion supplantée (2026-11-23, proposé)

Constat du bloc HP1m (porte HP1m échouée, `gates/HP1/SIMPLIFY.md`, « W77 stopped call ») : après le plantage d'un
pair, le relais garde son ancien circuit jusqu'à 30 s d'inactivité QUIC ; libp2p y porte la session et la ronde
automatique de DCUtR, qui tient l'unique appel en cours (H-4). Plan :
[2026-11-23-hp1-reformalize.md](../plans/2026-11-23-hp1-reformalize.md), relu par Gemini (accepté avec trois
changements, appliqués).

| Constat | Changement | Où |
|---|---|---|
| Une ronde DCUtR causée par un circuit neuf s'ouvrait sur la connexion choisie par libp2p, l'ancien circuit mort | chaque ronde initiée s'ouvre sur le circuit qui la cause (H-20) | §8.6 |
| Une connexion supplantée n'était jamais mise à l'épreuve : un circuit mort restait préféré environ 30 s | preuve de vie (ping de 32 o) de chaque connexion plus ancienne, `T_vie` = 5 s ; sans preuve, fermeture une fois un flux sync accusé sur une connexion plus récente, jamais la plus récente ni la seule ; une réponse garde la connexion (P-15) ; la règle des doublons attend la fin des preuves (H-15) | §8.6, §8.7.4, §8.7.5, §16 |
| Revue du code (étape 2) : une défaillance locale de la preuve se lisait comme le silence du pair ; une preuve finie restait « en cours » pour la règle des doublons ; une fermeture décidée restait exécutée après la perte de la connexion plus récente | une preuve qui n'atteint pas le pair ne donne aucun verdict (état `void`) ; une preuve finie sans réponse ne retient plus la règle des doublons et son circuit n'y compte plus ; la fermeture se décide sur les connexions telles qu'elles sont quand elle a lieu (P-15, H-15) | §8.6, §8.7.4 |
| Preuves | vecteurs `supersede.json`, décision `syncack.Supersede` fuzzée ; modèles `DirectUpgrade` (S19, S20, M31, M32, trois témoins) et `Supersede`, qui étend `PeerUpAck` sans le modifier (MS1–MS4, trois témoins) | §8.6, §8.7.9 |

# Bloc PU1d : portée d'un échec d'ouverture (2026-11-24, proposé)

Constat (`PROGRESS.md`, PU1d) : §8.7.4, les vecteurs `close_peer` et le code fermaient toutes les connexions au pair
(`ClosePeer`) sur un refus, une violation ou la fin du délai, quand `tla/PeerUpAck.tla` ne ferme que la connexion de
l'ouverture. Depuis HP1, un pair a souvent deux connexions (circuit et direct, ancienne et nouvelle) : `ClosePeer`
fermait la connexion vivante pour l'échec d'une autre, et défaisait le chemin de repli de P-15. Plan :
[2026-11-24-pu1d-close-scope.md](../plans/2026-11-24-pu1d-close-scope.md).

| Constat | Changement | Où |
|---|---|---|
| Un échec d'ouverture sur une connexion fermait toutes les connexions au pair | la connexion de l'ouverture seule est fermée (P-16) ; seuls `Drop` et la fermeture du nœud ferment tout | §8.7.4, §8.7.5, §8.7.6, §8.7.8, §16 |
| Une connexion qui reste quand celle de la session se ferme n'émet aucun événement | elle ouvre son propre flux, comme une connexion nouvelle (P-17) | §8.7.4, §8.7.5 |
| Preuves | vecteurs `syncack.json`, `syncorder.json` (issue et action `close_conn`) ; modèle `CloseScope`, qui étend `PeerUpAck` sans le modifier (S6, S7, L3, MC1-MC3, trois témoins) ; revue DeepSeek V4 Pro « accepter avec corrections » (`gates/PU1d/SPEC-REVIEW.md`), corrections 1, 2 et 4 appliquées | §8.7.9 |

# Bloc RF1 : membres derrière un même relais ou une même adresse (2026-11-24, proposé)

Constat (`PROGRESS.md`, RF1) : le gestionnaire de ressources de libp2p limite à 8 connexions simultanées par adresse
IPv4 et compte chaque circuit sous l'adresse du relais (go-libp2p #2805) : au-delà de 7 membres derrière un même
relais, le suivant est refusé dans les deux sens, contre les 64 membres du §16.1 ; reproduit le 2026-11-24 sur
`df31531` (7 pairs sur 10). Plan : [2026-11-24-rf1-relay-fanout.md](../plans/2026-11-24-rf1-relay-fanout.md).

| Constat | Changement | Où |
|---|---|---|
| Un circuit est compté sous l'adresse IP de son relais, avec la connexion au relais | avant sa poignée de main, une connexion entrante est comptée à son origine : le relais d'un circuit désigné par son PeerID authentifié, sinon son adresse ; une connexion sortante n'est comptée à aucune origine (RF-1) | §16.1 |
| Les membres restent comptés par adresse après leur poignée de main | la connexion authentifiée d'un membre ou d'un relais configuré sort des comptes par origine (RF-2) ; quotas des connexions non vérifiées : 16 par relais, 8 par adresse, 48 en tout, 15 s au plus, seau de 16 jetons et 1 par 5 s, jeton rendu au membre s'il est encore dû (RF-3 à RF-5) | §16.1 |
| « 128 entrantes, 128 sortantes » promis, 64 par sens dans le code ; un membre byzantin pouvait prendre la place des autres | 128 connexions de membres dans un sens ou l'autre, 2 réservées à chaque membre, une troisième ou une quatrième sur le reste ; 2 par relais configuré, 4 relais ; limites libp2p 184 (RF-6) ; fenêtres QUIC 184 Mio des 256 | §16.1 |
| Relais : 16 circuits par pair, 8 réservations et connexions par adresse | 128 circuits par pair, 64 réservations et connexions par adresse, flux du service 130 par pair et par sens, 8 192 en tout (RF-7) ; avec une liste Allow, un pair absent de la liste est refusé à sa poignée de main | §16.1 |
| Revue du code, tour 1 : un membre ajouté à la liste quand le reste est pris n'avait pas sa part | le nœud ferme, juste assez pour que chaque part tienne, des connexions au-delà de la part propre (le membre le plus au-dessus de la sienne, la plus récente d'abord) ; modèle `AdmitLate`, `RFRGrowth`, mutant `RFRNoShed` | §16.1, `tla/RelayFanout.tla` |
| Preuves | modèle `RelayFanout` (S1-S9, L1, mutants MF1-MF13, sept témoins dont le résiduel) ; simulations des temps de jonction et de reprise (`docs/plans/2026-11-24-rf1/`) ; revues DeepSeek V4 Pro « accepter avec corrections » puis « accepter » (`gates/RF1/SPEC-REVIEW.md`, `gates/RF1/GATE-REVIEW.md`) | §16.1, `tla/RelayFanout.tla` |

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
| Revue croisée, C1 : le Welcome d'un membre n'était pas borné | au-delà de 262 144 octets, `5 TooLarge`, rien ne change (IV-2) ; résiduel nommé | §8.2.1, §8.2.6 |
| Compatibilité | aucun changement de format, `/inkwell/lobby/1.0.0` gardé (IV-9) | §8.2.6 |
| Racine dans le Welcome (F1 de PC1b) | **non retenu** : le Welcome garde la racine de la genèse ; une racine énoncée par l'hôte serait une donnée non signée ; la racine signée relève de TR1 | §8.2, §8.2.6 |
| Preuves | modèle `Invitation` (S1-S8, L1-L3 ; mutants MI1-MI19 ; dix témoins) ; vecteurs `invite.json` (45 cas `lobby_decide`, `lobby_retry`, proposés) ; revue DeepSeek V4 Pro (`gates/IV1/SPEC-REVIEW.md`, `gates/IV1/REVIEW.md`) | §8.2, `tla/Invitation.tla`, `protocol/vectors/invite.json` |
| IV-8 compté sur tous les Welcome : la reprise immédiate d'un appareil dont le Welcome d'admission s'est perdu n'aurait pas de réponse (témoin NS8) | la borne de 2 s ne vaut que pour les Welcome qu'un membre redemande (IV-2) ; le Welcome d'une admission, donné une fois, n'est pas compté (étape 2) | §8.2.4 |
| Un `Declined` perdu : la reprise IV-5 de l'Ask redemandait aux personnes (revue de sécurité de l'étape 2) | un appareil refusé par une personne ou par `T_ask` reçoit `2 Declined` à tout Ask pendant `T_ask`, sans nouvelle question ; au plus 64 appareils retenus | §8.2.2 |
| La taille vérifiée avant la signature, la liste pouvant grandir d'ailleurs entre-temps : `TooLarge` après un ajout signé (revue de sécurité de l'étape 2) | délai et taille vérifiés de nouveau juste avant la signature, là où les changements de la liste sont sérialisés | §8.2.1 |
| Le ticket qu'un membre présente restait en cours (IV-2 « sans toucher aux tickets ») : une invitation déjà servie restait utilisable par un autre appareil pendant 15 min et occupait l'une des 16 places de l'hôte, qui refusait d'en créer d'autres après 16 reprises (SHEET-MU sous WebKit, exécution candidate IV1) | un Redeem d'un membre servi par un Welcome consomme le ticket en cours qu'il présente, sans rien signer ; un refus ou une absence de réponse n'y touche pas (vecteur `lobby-redeem-member-ticket-outstanding`) | §8.2.1 |

# Bloc ED1 : un document par fichier texte, admis par l'index G (2026-12-03, proposé)

Constat : WIRE1, constat A-1 (`docs/plans/2026-12-03-wire1-audit.md`) : tout fichier autre que `main.typ` s'ouvre en
lecture seule ; le tableur et la barre Markdown sont inaccessibles par le vrai chemin. Plan :
[2026-12-03-ed1-edit-any-file.md](../plans/2026-12-03-ed1-edit-any-file.md) ; décision : [ADR 0047](../adr/0047-file-genesis-and-interim-file-admission.md).

| Constat | Changement | Où |
|---|---|---|
| L'ensemble admis ne lit que la racine et ses variantes ; G et les annonces attendent l'étape 8 | ensemble intérimaire racine ∪ G ∪ variantes ∪ 256 premiers nœuds texte de G, par identifiant de nœud ; G calculé dès maintenant (ADR 0030 §3) ; plafond 513 (ED-4, ED-13) | §4.10.1 |
| Deux appareils qui adoptent le même fichier dupliqueraient son texte | genèse déterministe et auto-certifiante (acteur `aF`, `time 0`, identifiant dérivé de son empreinte) ; nœud dérivé de l'identifiant (ED-1) | §4.10.1 |
| Une genèse rivale sous le même identifiant mêlerait deux histoires | ancre : seule la genèse dérivée est acceptée à `deps []`, sinon `#rival-genesis` (ED-5) | §9.4 |
| Un premier message jeté avant la lecture du nœud n'est jamais renvoyé | le receveur demande le document et réévalue le partage (`shareConfigChanged`) quand l'ensemble grandit (ED-6) | §9.4 |
| La file d'AH-3 comptait 4 × 257 | 4 × N, N plafond de l'ensemble admis (513) | §9.4 AH-3 |
| Compatibilité | aucun format de message changé ; un appareil plus ancien n'admet ni G ni les documents de fichier et continue sur la racine | §4.10.1 |
| Preuves | modèle `FileDocs` (10 configurations, 19 mutants, 13 témoins) ; Alloy `Tree.als` ; vecteurs `filegenesis.json` ; revue DeepSeek V4 Pro du 2026-12-03 (verdict « changes », constats repris) | `tla/FileDocs.tla`, `alloy/Tree.als`, `protocol/vectors/filegenesis.json` |

# Bloc PQ1a : liens QUIC à échange de clés hybride X25519MLKEM768 (2026-12-05)

Décision de l'utilisatrice (2026-12-05) : tout échange de clés et toute signature hybrides, dès que possible. Plan :
[2026-12-05-pq1-post-quantum.md](../plans/2026-12-05-pq1-post-quantum.md), tranche PQ1a.

| Constat | Changement | Où |
|---|---|---|
| Un lien QUIC acceptait tout groupe que TLS 1.3 négociait ; `GODEBUG=tlsmlkem=0` retirait X25519MLKEM768 en silence (« enregistrer maintenant, déchiffrer plus tard ») | une connexion QUIC DOIT négocier X25519MLKEM768 (0x11EC, RFC 10024) et DOIT être fermée sinon, entrante ou sortante, relais compris ; une session reprise est refusée | §1.4.3, §2 (L1) |
| Compatibilité | aucun format changé ; un pair dont la pile TLS n'offre pas X25519MLKEM768 (Go antérieur à 1.24, ou `tlsmlkem=0`) n'est plus joignable en QUIC | §1.4.3 |
| Preuves | tests nommés de `internal/transport/p2p` (`pqlink_test.go`), porte `gates/PQ1a.toml` | `internal/transport/p2p` |

# Bloc PQ1b : TCP et circuits de relais sous TLS 1.3 hybride, Noise retiré (2026-12-05)

Suite de PQ1a, même décision et même plan ([2026-12-05-pq1-post-quantum.md](../plans/2026-12-05-pq1-post-quantum.md),
tranche PQ1b). Rupture de format : tout appareil et tout `inkwell-relay` déployé passent ensemble à la nouvelle
version (aucune version publiée).

| Constat | Changement | Où |
|---|---|---|
| Un attaquant actif qui bloque UDP forçait TCP + Noise (X25519 seul, classique) ; un circuit de relais était sécurisé par Noise, donc enregistrable par l'opérateur du relais | TCP et circuits sous TLS 1.3 de libp2p, qui DOIT négocier X25519MLKEM768 comme QUIC ; la vérification s'applique dans la sécurité de flux, à l'entrée comme à la sortie, nœud et relais | §1.4.3, §2 (L1) |
| Noise offert à côté de TLS permettrait de retirer TLS pendant multistream-select | Noise n'est plus offert par aucun nœud ni relais ; une seule option de sécurité, partagée par le nœud et le relais | §1.4.3 |
| Compatibilité | un pair qui n'offre que Noise, ou dont TLS n'offre pas X25519MLKEM768, n'est plus joignable ni en TCP ni par un circuit | §1.4.3, §8.7.7, §17, §22 |
| Preuves | tests nommés de `internal/transport/p2p` (`pqstream_test.go`), porte `gates/PQ1b.toml` | `internal/transport/p2p` |

# Bloc PQ1e : invitation par code v2, ticket scellé sous X-Wing dans magic-wormhole (2026-12-05, proposé)

Suite de PQ1a et PQ1b, même décision et même plan ([2026-12-05-pq1-post-quantum.md](../plans/2026-12-05-pq1-post-quantum.md),
tranche PQ1e, décision D3). Rupture de format : `inkwell.app/invite/v1` est retiré (aucune version publiée). Revue de
sécurité de l'étape 1 (2026-12-05) appliquée : bornes du serveur, minuteries de l'hôte, PSK, bourrage, résiduels.

| Constat | Changement | Où |
|---|---|---|
| Le ticket passait sous SPAKE2 + secretbox seuls : enregistré aujourd'hui, il s'ouvrirait après un cassage du logarithme discret et une recherche hors ligne du code (« enregistrer maintenant, déchiffrer plus tard ») | `AppID` `inkwell.app/invite/v2` ; celui qui rejoint envoie sous `K` une clé X-Wing neuve (Key) ; l'hôte renvoie, sous `K`, le ticket bourré à 1024 octets et scellé par HPKE en mode PSK (KEM `0x647A`, HKDF-SHA256, AES-256-GCM, PSK dérivée de `K`) avec la transcription `T` dans `info` (Sealed) ; Done ou Abort finissent l'échange | §8.4, §20.9 |
| wormhole-william n'envoie qu'un message utile par échange, et son client `rendezvous` garde toute trame (≤ 32 Kio) pour toujours | inkwell déroule lui-même le protocole client de magic-wormhole (SPAKE2, phases, humeurs) avec son propre client du serveur, qui lit le WebSocket sous des bornes (8192 o par trame, 64 trames, 65 536 o par échange), sur `wss://` par défaut ; toujours dans `internal/invite` seul ([ADR 0032], amendée) ; le format vit dans `protocol/invite` | §8.4.1, §8.4.5 |
| Un pair qui fait `pake` puis se tait retenait l'offre jusqu'à l'expiration du ticket | `T_pair` = 30 s chez l'hôte ; celui qui rejoint envoie `version` et Key aussitôt ; après Sealed, l'hôte n'envoie plus rien | §8.4.3 |
| Un code de deux mots donnait une admission devinée sur 65 536 par code dépensé, sans accord d'une personne (Redeem) | codes de **trois mots** (`^[0-9]+(-[a-z]+){3}$`), une chance sur 16 777 216 ; celui qui rejoint refuse toute autre forme (décision D8) | §8.4.1, §8.4.5, §8.4.6 |
| SPAKE2 : gospake2 (2021) encode un élément sur 256 environ sur 31 octets, et n'obtient alors pas la `K` de python-spake2 ; liste de mots non citée | SPAKE2 normatif = python-spake2 0.9, éléments sur 32 octets (`third_party/gospake2` porte le correctif `f4634821` de wormhole-william ; vecteurs `protocol/testdata/spake2-python.json`) ; liste `protocol/invite/pgp-words.txt` (SHA-256 épinglé), vecteurs `invite_v2_code` ; `m[1:]` doit se décoder en point | §8.4.1, §8.4.2, §8.4.6 |
| Messages SPAKE2 et compte des messages | `m[0] = 0x53`, `m` différent du sien ; choix du côté du pair ; format de `side` ; tout message d'un autre côté compte dans les 8 | §8.4.1, §8.4.2 |
| Versions | phase `version` : `app_versions` porte `"inkwell-invite": 2`, lexème canonique ; tout autre contenu donne Update | §8.4.2, §8.4.7 |
| Bornes, erreurs | table §8.4.4, bornes §8.4.5 et §16.1 | §8.4.4, §8.4.5, §16.1 |
| Résiduels | intermédiaire actif qui casse SPAKE2 en temps réel : invisible pendant l'échange, seul un Redeem refusé le montre ; dépense des codes sur le serveur public (une chance sur 16 777 216 par code avec les codes de trois mots, plan D8) ; écart d'interopérabilité de gospake2 | §8.4.6 |
| Preuves | vecteurs `invite.json` (`invite_v2_*`, X-Wing contre draft-11, calendrier contre RFC 9180 `mode_psk`), tests nommés de `protocol/invite`, `internal/invite` et `internal/app`, porte `gates/PQ1e.toml` | §8.4.8 |

# Bloc PQ1c : signatures hybrides, liste des membres hybride dès sa genèse (2026-12-06, proposé)

Suite de PQ1a, PQ1b et PQ1e, même plan ([2026-12-05-pq1-post-quantum.md](../plans/2026-12-05-pq1-post-quantum.md),
tranche PQ1c) ; [ADR 0048](../adr/0048-hybrid-signatures-and-key-binding.md). Troisième tour : après deux tours de revue
croisée sur des listes mêlant ops classiques et hybrides (rétroactivité, gel, inondation, interblocages), l'utilisatrice
a décidé (2026-12-06) : aucun mélange, toute liste hybride dès sa genèse, listes et ops classiques refusées (rupture de
format ; aucune version publiée ne se synchronise). Spécification seule : les codecs viennent avec PQ1d1 et PQ1d2.

| Constat | Changement | Où |
|---|---|---|
| Toute signature est Ed25519 seul : un ordinateur quantique signerait au nom de tout appareil | registre `sigalg` (deuxième octet des objets nouveaux, dans les octets signés) ; `sigalg` 2 = composite ML-DSA-65 + Ed25519 de RFC 10073, contexte `inkwell/<domaine>/v2` | §3.5, §20.4, §20.10 |
| L'identité d'un appareil est sa clé Ed25519 | elle le reste ; sa clé ML-DSA-65 voyage dans l'op qui l'admet (genèse, Add), qui la lie | §4.11.1, §4.11.2 |
| Liste mêlée : règles de passage du classique à l'hybride attaquables | op v3 seulement (R-0) ; chaque op vérifiée sous la clé liée de son auteur (K-1) ; une clé par appareil (K-2) ; pli du §4.9 inchangé | §4.11.3 |
| Compatibilité | ops de membre v1/v2 et attestation v1 refusées et dites (« liste classique : projet à recréer ») ; exception à « Toujours lisible » | §1.4.4, §4.11.7, §4.12 |
| Welcome | la liste entière, op par op, ≤ 16 Mio (`/inkwell/lobby/2.0.0`, PQ1d2) | §4.11.7, §16.1 |
| Tailles | op v3 ≤ 16 384 o (Add ≤ 11 714), attestation v2 ≤ 8192 o | §4.11.1, §4.12, §16.1 |
| Revue du troisième tour | clé liée sur les seules admissions debout (un admin retiré ne lie rien) ; un retrait efface la clé liée (retour possible avec une nouvelle clé) ; signature vérifiée avant toute attente ; op v1/v2 mal formée sur le fil, v3 dans `core/2` ; pas de SetRole sans clé liée ; résiduel de l'hôte du salon authentifié par Ed25519 jusqu'à PQ1d2 et PQ1f | §4.11.2, §4.11.3, §4.11.5, §4.11.6 |
| Preuves | modèle `alloy/KeyBinding.als` (4 propriétés, 4 explorations, 5 mutants pris) ; vecteurs `hybrid.json` (dont l'annexe E de RFC 10073), exécuteur de référence indépendant et ses mutants ; porte `gates/PQ1c.toml` | §4.11.8, §4.11.9 |

# Bloc PQ1d1 : signatures composites dans `protocol/sig`, clé ML-DSA-65 de l'appareil (2026-12-06, proposé)

Première tranche de code après PQ1c ([plan PQ1](../plans/2026-12-05-pq1-post-quantum.md), tranche PQ1d1 ;
[ADR 0048](../adr/0048-hybrid-signatures-and-key-binding.md)). Le texte du §3.5 ne change pas ; la liste v3 et ses
règles (R-0, K-1, K-2) viennent avec PQ1d2.

| Constat | Changement | Où |
|---|---|---|
| Aucun code ne signe ni ne vérifie la signature composite du §3.5 | `protocol/sig` : `SignComposite`, `VerifyComposite` (domaine), `VerifyCompositeContext` (contexte brut, annexe E de RFC 10073), registre `SigalgEd25519` / `SigalgComposite` ; ML-DSA-65 de la bibliothèque standard Go (`crypto/mldsa`), moitié Ed25519 sous le verdict exact du §3.3 ; tailles prises de `protocol/limits.go` | §3.5 |
| Un appareil n'a qu'une clé Ed25519 | `internal/identity` : clé ML-DSA-65 créée une fois par appareil à côté de `device.key` (`device-mldsa.key`, PKCS#8 sous forme de graine, RFC 9881, mode 0600, même installation sans écrasement) ; un appareil existant garde son identité et gagne la clé ; une clé refusée n'est jamais remplacée | §3.5, §4.11.2 |
| Vecteurs proposés seulement | les 14 cas `composite_signature` et `signature` de `hybrid.json` exigés dès l'étape 3 ; exécuteurs Go (`conformance`) et TS (`@noble/post-quantum` 0.7.1, référence de conformité seulement) | §3.5, §21 |
| Preuves | tests nommés de `protocol/sig` et `internal/identity`, fuzz `FuzzVerifyComposite`, mutants S1-S6 et I1-I5, gremlins sur `protocol/sig` ; porte `gates/PQ1d1.toml` | §3.5 |

# Bloc PQ1d2a : op v3 et attestation v2 dans `protocol/trust` (2026-12-06, proposé)

Deuxième tranche de code de la liste hybride ([plan PQ1](../plans/2026-12-05-pq1-post-quantum.md), tranche PQ1d2a ;
[ADR 0048](../adr/0048-hybrid-signatures-and-key-binding.md)). Le module pur seulement, par ajout : l'application garde
ses listes v1 jusqu'à PQ1d2c.

| Constat | Changement | Où |
|---|---|---|
| Aucun code ne lit l'op v3 | `protocol/trust` : décodeur et encodeur de l'op v3 (`sigalg` lu en deuxième, longueurs bornées avant toute allocation, `ErrUnknownSigalg` pour un `sigalg` non attribué), `VerifyV3` ; une liste `NewV3` ne stocke que des ops v3, une liste classique jamais (R-0, `ErrClassical`) | §4.11.1, §4.11.2 |
| Règles de la clé liée | `liée(S, K)` sur les admissions debout de `S` (balayage du §4.9 sur le passé de l'op), K-1 (`ErrUnbound`), K-2 (`ErrKeyConflict`), un retrait debout efface la clé liée, SetRole d'un appareil sans clé refusé ; `BoundKey` ; signature vérifiée sous la clé liée courante avant toute attente, puis de nouveau sur le passé de l'op | §4.11.3, §4.11.5 |
| Attestation | attestation v2 (`sigalg` 2, domaine attest), vérifiée sous `liée(liste stockée, signer)` ; une attestation v1 sur une liste hybride est refusée sans sanction | §4.12 |
| Vecteurs | les 36 cas de `hybrid.json` et les 17 de `attest_v2.json` exigés dès l'étape 3 (exécuteur de conformité Go) | §4.11.8, §4.12 |
| Preuves | tests nommés, deux propriétés rapid (pli inchangé face à la v1 ; propriétés de `KeyBinding.als`), trois cibles de fuzz, mutants T1-T13 et R1-R3, gremlins ; porte `gates/PQ1d2a.toml` | §4.11.9 |

# Bloc PQ1f : preuve de lien hybride (2026-12-06, proposé)

Suite du plan PQ1 ([2026-12-05-pq1-post-quantum.md](../plans/2026-12-05-pq1-post-quantum.md), tranche PQ1f, avancée
avant la moitié inkwell de PQ1d2b) ; [ADR 0049](../adr/0049-link-proof.md).

| Constat | Changement | Où |
|---|---|---|
| Un lien n'est authentifié que par Ed25519 : un adversaire quantique relaie entre deux pairs | chaque bout prouve, sur `/inkwell/linkproof/1.0.0` avant tout autre flux `/inkwell/*`, sa clé ML-DSA-65 et la connexion : signature composite de role ‖ liaison `tls-exporter` (RFC 9266) ‖ id_client ‖ id_serveur, domaine `link-proof` | §8.8 |
| La clé prouvée doit servir | comparée à la clé liée (listes hybrides, PQ1d2c) ou à l'épingle du ticket v2 (hôte du salon, PQ1d2b) ; sinon possession seulement | §8.8.3 |
| Échec | connexion fermée, aucun repli ; 10 s ; 5328 o par preuve | §8.8.4, §16.1 |
| Preuves | modèle `alloy/LinkProof.als` (mutants relais, rejeu, reflet, autre clé) ; vecteurs `linkproof.json` (17 cas, exécuteur indépendant) | §8.8.8, §8.8.9 |

# Bloc PQ1d2b : salon hybride, ticket v2, Welcome en flux (2026-12-06, proposé)

Suite du plan PQ1 ([2026-12-05-pq1-post-quantum.md](../plans/2026-12-05-pq1-post-quantum.md), tranche PQ1d2b, première
moitié PQ1d2b1 : spécification, modèle et vecteurs avant le code) ; [ADR 0048](../adr/0048-hybrid-signatures-and-key-binding.md),
[ADR 0049](../adr/0049-link-proof.md).

| Constat | Changement | Où |
|---|---|---|
| L'appareil qui rejoint ne sait pas authentifier l'hôte en post-quantique | ticket v2 (`"inkwell2:"`) : SHA-256 de la clé ML-DSA-65 de l'hôte, donné comme clé attendue à la preuve de lien de chaque connexion vers lui ; ticket v1 refusé, sans repli | §8.3 |
| La clé ML-DSA du nouvel appareil doit entrer dans son Add | `/inkwell/lobby/2.0.0` : la requête porte `sigalg` et la clé ; l'hôte exige qu'elle soit la clé prouvée sur le lien (et, pour un membre, sa clé liée), sinon flux réinitialisé ; l'Add porte la clé prouvée | §8.9.1, §8.9.2 |
| Un Welcome de liste hybride dépasse 262 144 octets | Welcome en flux : en-tête `n`, `total` ; objets de 16 Kio au plus, 16 Mio en tout ; vérifiés à mesure, arrêt au premier refus, propre clé vérifiée, rien gardé avant la fin | §8.9.3 |
| Un flux peut être retenu | 30 s par objet, corps en 30 s + taille / 2 Kio/s, des deux côtés (forme WB-1/WB-2) | §8.9.5, §16.1 |
| IV-8 compte des Welcome, pas des octets (8 Mio/s à 16 Mio) | IV-8 v2 : seau de 16 Mio par appareil membre, 128 Kio/s, retenu à la décision, non-écrit rendu | §8.9.5, §16.1 |
| Le flux Ask n'a pas d'épingle | empreinte v2 sur (identité, clé ML-DSA prouvée sur le lien) comparée par la personne | §8.9.6 |
| Preuves | `Invitation.tla` : `IV1PQRedeem`, `IV1PQAsk`, `IV1PQByz`, mutants MP1-MP3, MW1-MW3 et six témoins ; vecteurs `lobby2.json` (61 cas, exécuteur indépendant) | §8.9.8, §8.9.9 |

# Bloc PQ1d2b2b : salon 2.0.0 branché sur les listes hybrides, en sommeil jusqu'à PQ1d2c

| Constat | Changement | Où |
|---|---|---|
| L'application ne sert pas encore le salon 2.0.0 aux listes hybrides | l'application sert `/inkwell/lobby/2.0.0` pour les listes hybrides ; aucune liste hybride n'est encore créée, le chemin reste dormant jusqu'à PQ1d2c | §8.9.7 |

# Bloc PQ1f2 : la preuve de lien sur chaque connexion, dans `internal/transport/p2p` (2026-12-06, proposé)

Moitié transport de la tranche PQ1f ([ADR 0049](../adr/0049-link-proof.md)) ; le codec pur `protocol/linkproof` vient
de PQ1f1. Rien ne change dans le format : la spécification §8.8 est appliquée.

| Constat | Changement | Où |
|---|---|---|
| Aucune connexion ne porte de preuve | chaque connexion entre deux nœuds (QUIC, TCP, circuit ; jamais vers un relais serveur) échange les preuves sur `/inkwell/linkproof/1.0.0`, ouvert par le client TLS ; signature par `internal/identity` (`Device.LinkProof`, `linkproof.Sign` : la clé ML-DSA ne quitte pas l'identité), vérification par `linkproof.Verify` ; la clé prouvée reste attachée à la connexion | §8.8.1 à §8.8.3 |
| L'exportateur et le rôle TLS ne sont pas lisibles partout | exportateur RFC 9266 lu une seule fois (`channelBinding`) ; sur TCP et circuit, le multiplexeur garde le rôle et l'exportateur de la connexion TLS qu'il reçoit (`boundMuxer`) ; sur QUIC, le rôle serveur se lit au contexte que le serveur QUIC dérive de `ConnContext`, jamais au sens libp2p (après une montée en direct, les deux bouts ont appelé) | §8.8.1 |
| Un flux `/inkwell/*` peut précéder la preuve | aucun flux `/inkwell/*` ouvert avant la vérification (la connexion est nommée avant l'attente) ; un flux reçu avant est tenu sans lecture, servi ou réinitialisé selon le verdict | §8.8.2 |
| Échec | connexion fermée sans repli, raison dite (« link not proven ») ; « na » ferme aussitôt ; `D_proof` = `protocol.LinkProofTimeout` ; second flux réinitialisé ; octet en trop et flux ouvert par le serveur TLS : violations | §8.8.4 |
| Preuves | tests nommés (QUIC, TCP, circuit, montée en direct, relais actif à deux exportateurs, flux tenus), fuzz `FuzzReadLinkProof`, mutants P1-P10 (`pq1f2.mutants.toml`) ; porte `gates/PQ1f2.toml` | §8.8.8 |

# Bloc PQ1d2b2 : le salon hybride dans l'application, en sommeil jusqu'à PQ1d2c (2026-12-06, proposé)

Seconde moitié de la tranche PQ1d2b ([plan](../plans/2026-12-05-pq1-post-quantum.md), tranches PQ1d2b2a puis
PQ1d2b2b) : l'application parle `/inkwell/lobby/2.0.0` aux listes hybrides, qu'elle ne crée pas encore (PQ1d2c).

| Constat | Changement | Où |
|---|---|---|
| Un ticket v2 ne passe pas par un code court | le clair scellé du Wormhole peut être un texte `"inkwell2:"`, l'épingle voyage avec lui | §8.4.2 |
| L'hôte d'un salon peut être aussi un membre lié | la clé prouvée doit satisfaire la clé liée **et** l'épingle | §8.8.3 |
| Rejoindre ne doit casser à aucun commit | transition : un nœud sert la seule version de sa liste ; le ticket choisit la version, sans repli ; sans ticket, `2.0.0` puis `1.0.0` proposés à multistream-select ; résiduel borné, retiré par PQ1d2c | §8.9.7 |

# Bloc PQ1d2c2b : plus aucun format classique (2026-12-07, proposé)

Dernière tranche de PQ1d2c ([plan](../plans/2026-12-07-pq1d2c-switch.md)) : le protocole n'a plus qu'un format d'op de
membre, d'attestation, de salon et de ticket. Décision de l'utilisatrice (2026-12-07) : aucune version n'est publiée,
aucun projet classique n'est à conserver, aucune migration, aucun message dédié.

| Constat | Changement | Où |
|---|---|---|
| Les formats classiques (op v1/v2, attestation v1, salon `1.0.0`, ticket `inkwell1:`) vivaient encore à côté du format hybride | retirés du code (`protocol/trust`, `protocol/invite`, `internal/*`, frontend), des vecteurs (`lobby.json` et `attest.json` supprimés ; les cas de refus vivent dans `hybrid.json#op-v1-refused` et `attest_v2.json`) et des deux exécuteurs de conformité ; la spec ne décrit plus qu'un format | §4.1 à §4.3, §8.2, §8.3, §8.9.7 |
| Que faire des octets classiques d'un pair ou d'un dossier ? | une seule règle, au §1.4.2 (ligne de l'ère classique) : malformés comme tout octet malformé (sur le fil, violation d'un pair actif ; ailleurs, refus), rien n'est lu au-delà, rien n'est appliqué, aucun repli, aucun message particulier ; les §4.1, §4.3, §4.11.5, §4.12, §8.3 et §16 y renvoient | §1.4.2, §4.11.7 |
| Le salon avait deux identifiants et deux bornes de réponse | `/inkwell/lobby/2.0.0` seul ; la réponse est le Welcome en flux (16 Mio), le débit IV-8 est un budget d'octets par membre ; un identifiant autre reçoit `na` | §8.2, §8.9.5, §8.9.7 |
| La version inconnue d'un objet était dite de deux façons (§4.1/§4.3 : malformée ; §1.4.2 et `compat.json#object-version-unknown` : ignorée) | une règle : versions classiques (op 1 et 2, attestation 1) malformées, pair écarté ; version supérieure ignorée sans sanction. Le décodeur refuse l'une et l'autre en `ErrMalformed` ; `ErrUnknownVersion` (jointe à `ErrMalformed` pour une version supérieure) et `Sanctioned` disent à la liaison de ne pas écarter le pair ; l'attestation d'un sigalg non attribué n'écarte plus le pair non plus | §1.4.2, §4.1, §4.3 |
| Les règles de chaque `kind` d'op renvoyaient de §4.11.1 à §4.1 et inversement | §4.11.1 les énonce (rôle, personne, nom, auteur ≠ sujet) ; `seq` et `doc` de l'attestation aussi | §4.11.1, §4.12 |
| La décision de l'hôte gardait la taille du Welcome 1.0.0 (262 144 octets, `5 TooLarge`) et l'intervalle de 2 s par pair | supprimés : le Welcome 2.0.0 tient toujours dans sa borne, IV-8 n'est que le budget d'octets ; l'étape de taille d'IV-3 disparaît (étapes renumérotées), `5` est réservé (refusé au décodage), 9 cas `lobby_decide` retirés | §8.2.1, §8.2.6, §20.7, §16 |
| Le modèle de l'invitation nommait le salon `1.0.0` et bornait le Welcome | `Invitation.tla` parle `/inkwell/lobby/2.0.0` ; `room`, `grown`, `oversize`, `Grow`, `TooLarge` et S8 retirés, trois mutants (MI5, MI19, MI21) et deux témoins retirés | `tla/Invitation.tla`, `tla/README.md` |
| Le référentiel TypeScript décodait les ops classiques | `@inkwell/protocol` décode l'op v3 et vérifie chaque op sous la clé liée dans son passé (K-1, balayage des ops qui tiennent dans ce passé) ; son pli applique la règle 4 aux seules ops qui tiennent (hors coupes de l'exception de la règle 2), comme `fold.go` (vecteurs `fold-dead-cut-does-not-compete`, `fold-readmitted-key-binds-by-past`) ; il ne reprend pas toutes les règles de `fold.go` (référence de conformité, pas une seconde implémentation) | `frontend/packages/protocol/reference.ts` |

# Bloc PQ1d2c4a : mise en mots de l'empreinte v2 (2026-12-07, proposé)

Première tranche de PQ1d2c4 ([plan](../plans/2026-12-07-pq1d2c-switch.md)) : les quatre mots que comparent les
personnes dans le flux Ask deviennent normatifs, pour que deux implémentations montrent les mêmes.

| Constat | Changement | Où |
|---|---|---|
| Le condensé de l'empreinte v2 était normatif, sa mise en mots « celle de l'application » : deux implémentations, ou deux langues d'interface, pouvaient montrer des mots différents pour la même clé | Argon2id (t = 1, 64 Mio, p = 1, sel `inkwell-fp-v2`, 8 octets), 44 bits de poids fort, 4 × 11 bits, liste anglaise de BIP-39 épinglée par son SHA-256, en anglais des deux côtés quelle que soit l'interface (W105 : sans accent, lisibles sur tout clavier) ; la liste française ne sert plus à la comparaison | §8.9.6 |
| Aucun vecteur ne fixait les mots | `fingerprint.json` (`fingerprint_v2`, `fingerprint_indices`, `fingerprint_wordlist`), engendré par OpenSSL (`node:crypto`), indépendant du code Go | §8.9.8 |


# Bloc NI2br : aucune perte silencieuse entre deux pairs ; qui voit une perte redémarre sa propre session (2026-12-08, proposé)

Remplace la proposition du bloc NI2b (même jour, jamais codée), retirée sur décision de l'utilisatrice (18:25) : le
code de réinitialisation `RESTART` (`0x494B0002`), son envoi sur chaque flux ouvert de l'émetteur et le passage à
`/inkwell/sync/3.0.0` ne sont pas adoptés ; l'identifiant reste `/inkwell/sync/2.0.0`, aucun octet ne change. Raison :
la poignée de main de la webview fait déjà redémarrer l'autre côté (un `arrive` d'un pair annoncé termine son époque),
ce que la simulation de réseau et un test sur les vrais adaptateurs montrent. Échec netsim NI-2 du `main` (bloc NI2a).
Plan : [2026-12-08-ni2b-inbound-pause.md](../plans/2026-12-08-ni2b-inbound-pause.md).

| Constat | Changement | Où |
|---|---|---|
| Une perte vue par le seul receveur (fin non lue d'un flux déplacé, connexion perdue alors qu'une autre vit, trames jetées par R-E3) restait silencieuse | règle P-18 : qui voit une perte redémarre sa propre session ; la poignée de main fait redémarrer l'autre côté | §5.5, §8.7.3, §8.7.5 |
| « Un redémarrage du seul receveur ne fait rien renvoyer » : vrai pour automerge-repo nu, faux pour ce protocole | règle L précisée : l'`arrive` du receveur termine l'époque de l'émetteur | §5.5 |
| Un `arrive` gardé, accepté tard par la relance, jetait des données du pair arrivées après lui, et son `welcome` était ignoré (modèle) | un `welcome` d'un pair annoncé termine aussi l'époque, sans réponse | §9.3 |
| La relance d'un `arrive` gardé pouvait l'oublier (horloge murale, borne exacte du seau) | relance réarmée tant qu'un `arrive` est gardé ; budget et pauses sur une horloge monotone | §9.3 |
| Redémarrages provoqués par un pair | cadencés comme OB-6 | §8.7.6, §16.3 |
| Preuves | modèle `NoSilentLoss` (11 mutants, 3 témoins), `InboundLifecycleAck` ; tests Go et Vitest nommés ; aucun vecteur ; porte `gates/NI2br.toml`, réseau `gates/NI2bn.toml` (contrôle d'environnement) | §8.7.9 |

# Bloc PQ1d2c4c : le salon nomme la personne, et un Ask dit comment il a fini (2026-12-08, proposé)

Constats UX-ASK-4 et UX-ASK-3 du parcours du 2026-12-07 (`gates/PQ1d2c4br/SIMPLIFY.md`). Plan :
[2026-12-08-pq1d2c4c-lobby-name-and-reason.md](../plans/2026-12-08-pq1d2c4c-lobby-name-and-reason.md).
**Amendé sur place, sans changer de version** : `/inkwell/lobby/2.0.0` garde son identifiant, la spec garde sa
version. Raison : le §8.9 est « proposé », aucune version publiée n'a servi le salon et personne n'utilise encore
l'application (décision de l'utilisatrice, 2026-12-07) ; un nouvel identifiant n'aurait aucun appareil à servir. Un
appareil du brouillon précédent lit le Hello à trois chaînes et la raison `6` comme des réponses mal formées : il n'est
pas pris en charge (§8.9.7).

| Constat | Changement | Où |
|---|---|---|
| Celui qui cherche un document à proximité lisait « Rapport — fedora.home » : le nom de la machine, que la personne n'a pas choisi | la réponse Hello devient `{machine str8 ; title str8 ; name str8}` : `name` est le nom que la personne a choisi dans l'application (vide sinon), pris à l'ouverture de la fenêtre ; celui qui rejoint montre `name`, ou `machine` s'il est vide ; un Hello tient en 769 octets | §8.2, §8.9.1 |
| Le nettoyage des noms venus d'un autre appareil n'était écrit que dans le code | règle normative « Nettoyage d'un nom » (lettres, chiffres, espace et `-_.[]`, 40 points de code), pour les trois chaînes du Hello et le nom d'un Ask ou d'un Redeem ; nouveau décodeur de conformité `lobby_reply_v2` | §8.9.1, §8.9.8 |
| Un hôte absent : après 2 min, l'appareil qui rejoint lisait « n'a pas accepté » et croyait à un refus. Refus d'une personne, `T_ask` et fin de la fenêtre répondaient tous `2 Declined` | nouvelle raison `6 NoAnswer` : `T_ask` et la fin de la fenêtre répondent `NoAnswer`, seul le refus d'une personne répond `Declined` ; la fin du flux ne répond rien ; l'appareil qui rejoint ne présente jamais `NoAnswer` comme un refus et ne déduit pas la raison de son horloge (une minuterie chez lui se tromperait sur les reprises IV-5, la mémoire des refus et la latence ; essai retiré en PQ1d2c4br) | §8.2.2, §8.2.5, §20.7 |
| La mémoire des refus répondait `Declined` quelle que soit la raison donnée | elle garde et rejoue la raison qu'elle a répondue (`Declined` après un refus, `NoAnswer` après `T_ask`), pendant la fenêtre seulement, avant le compte des demandes en attente ; la fin de la fenêtre et celle d'un flux ne sont jamais retenues | §8.2.2 |
| Ce que révèle le nom | servi à tout appareil du réseau local **seulement** pendant la fenêtre « visible » de 10 min ouverte par la personne (modèle : « Tout le monde pendant 10 minutes » d'AirDrop, iOS 16.2), jamais dans mDNS (RFC 8882 §3.2.2, RFC 6763 §6) ; `NoAnswer` ne dit que ce que le temps d'attente disait déjà | §8.9.6, §18 |
| Preuves | modèle `AskReason.tla` (`AskReason`, `AskReasonEvict` ; R1-R7, L1-L2 ; mutants MR1-MR14 ; cinq témoins) ; vecteurs `lobby_reply_v2` (24 cas), `lobby_decide` (2 changés, 5 ajoutés, contexte `remembered`), `lobby_retry` (1 ajouté), en brouillon jusqu'au code (`docs/plans/drafts/pq1d2c4c/vectors.md`) | §8.9.8, §8.9.9, `tla/AskReason.tla` |

# Bloc NI2bw : une époque par connexion ; un `welcome` ne termine plus d'époque (2026-12-08, proposé)

Corrige une règle du bloc NI2br (même jour). **Aucun changement de version** : `/inkwell/sync/2.0.0` garde son
identifiant, aucun octet, champ, code ni identifiant ne change ; seuls changent ce que termine un `welcome` et ce que fait
le côté qui accepte tard un `arrive` gardé. Aucune version n'a été publiée (décision de l'utilisatrice,
2026-12-07). Plan : [2026-12-08-ni2bw-one-epoch.md](../plans/2026-12-08-ni2bw-one-epoch.md).

| Constat | Changement | Où |
|---|---|---|
| Deux pairs qui se connectent en même temps vivaient chacun une seconde époque : le `welcome` qui répond à son propre `arrive` trouvait le pair annoncé par l'`arrive` croisé et terminait l'époque ; une demande de document en cours finissait « unavailable » | un `welcome` ne termine jamais d'époque ; seul un `arrive` termine celle du pair qui le reçoit | §9.3 |
| Le `welcome` tardif (NI2br) était le seul signal après un `arrive` gardé, accepté tard par la relance, qui jette des données du pair | ce côté, qui a jeté, ne répond pas `welcome` : il redémarre sa propre session (P-18 : fin de l'époque, son propre `arrive`) ; le pair termine son époque et renvoie | §9.3 |
| Candidat écarté : attendre le `welcome` de son propre `arrive` avant d'annoncer le pair | bloquerait pour toujours si cet `arrive` était perdu et que seul l'autre côté redémarrait (modèle) ; un `arrive` accepté annonce donc le pair | §9.3 |
| Revue croisée (premier tour) : avec une file d'attente des deux côtés, le minuteur de fin de pause (AH-3) envoyait un `arrive` depuis une époque vivante (pair annoncé de nouveau par une poignée de main acceptée après la pause) ; le pair jetait nos données retenues et son `welcome` ne terminait plus rien | tout `arrive` part d'un côté dont l'époque est terminée : la fin d'une pause n'envoie pas d'`arrive` si le pair est de nouveau annoncé ; « en a jeté » se lit sur la file d'attente du pair, non vide à l'acceptation | §9.3 |
| Borne des `#gone` | au plus deux par redémarrage, le sien et celui que termine son `arrive` (trois avec la règle NI2br), prouvée par redémarrage et non plus seulement en somme | §8.7.3 |
| Preuves | modèle `NoSilentLoss` : propriétés `OneEpochPerOpen` et `Answered`, imputation de chaque `#gone` dans `RestartsBounded`, configuration symétrique `NoSilentLossSym`, six mutants (`WelcomeResets`, `WelcomeResetsBound`, `ResetBare`, `AnnounceOnSend`, `LostWelcomeNoRetry`, `AwaitNoCross`), trois témoins ; aucun vecteur (aucun octet propre) ; tests Vitest nommés (`docs/plans/drafts/ni2bw/tests.md`) | §8.7.9 |

# Bloc PQ1d2c6 : l'appareil qui rejoint vérifie aussi l'hôte (2026-12-09, proposé)

Décision de l'utilisatrice du 2026-12-07 (W104) : la vérification va dans les deux sens, contre un faux hôte du réseau
local qui montrerait le même titre. Plan : [2026-12-09-pq1d2c6-mutual-words.md](../plans/2026-12-09-pq1d2c6-mutual-words.md).
**Aucun octet du fil ne change** : `/inkwell/lobby/2.0.0` garde son identifiant ; un hôte sert la vérification sans le
savoir. Changent ce que fait l'appareil qui rejoint avant d'écrire un Ask, et une étape de la vérification du Welcome.

| Constat | Changement | Où |
|---|---|---|
| Dans un Ask, rien ne prouvait l'hôte à l'appareil qui rejoint : un sosie du réseau local, répondant au Hello avec le titre et le nom de l'hôte, pouvait l'admettre dans un projet à lui ; seule la personne de l'hôte comparait des mots | AV-1 : avant d'écrire un Ask sur un flux, l'appareil qui rejoint compare les quatre mots de l'identité TLS et de la clé prouvée de **cette** connexion à ceux que sa personne a saisis ; différents, il n'écrit rien et la demande finit sans nouvel essai ; chaque essai IV-5 compare de nouveau | §8.2.3 (IV-5), §8.9.4, §8.9.6 |
| Comparer à l'œil laisse passer une part des attaques (Tan 2017 : de 6 % à 72 % selon la présentation) | AV-2 : la personne qui rejoint **saisit** les mots de l'hôte et son appareil compare ; il ne montre jamais les mots d'une clé reçue ; règle normative « Saisie des mots » (quatre premières lettres, propriété de BIP-39) ; AV-4 : l'hôte montre ses propres mots pendant la fenêtre « visible » | §8.9.6 |
| Un hôte dont les mots correspondent pouvait servir une liste qui lie son identité à une autre clé : le projet gardé n'était pas celui de l'appareil vérifié | étape 8 du §8.9.3 (Ask seulement) : l'hôte est admin de la liste reçue et `liée(liste, hôte)` est la clé dont les mots ont été vérifiés | §8.9.3 |
| Le résiduel des quatre mots n'était chiffré pour aucun sens | 44 bits, 2^44 évaluations d'Argon2id contre un appareil visé, au moins une dizaine d'années-GPU H100 (borne du débit mémoire, estimation) ; une chaîne de session avec engagement (ZRTP, Bluetooth, Matrix) écartée : mots stables par appareil (W104) | §8.9.6 |
| Preuves | modèle `AskMutual.tla` (`AskMutual`, `AskMutualHonest` ; mutants MA1-MA10, quatre témoins) ; vecteurs `fingerprint_entry`, `lobby_ask_check`, `lobby_welcome_v2` (étape 8), en brouillon jusqu'au code (`docs/plans/drafts/pq1d2c6/vectors.md`) | §8.9.8, §8.9.9, `tla/AskMutual.tla` |

# Bloc PQ1d2c4d : le Hello sert le nom actuel (2026-12-10, proposé)

Constat UX-ASK-7 du parcours du 2026-12-09 (`docs/ux/walkthrough-2026-12-09-pq1d2c4c-lobby.md`). Plan :
[2026-12-10-pq1d2c4d-ask-ux.md](../plans/2026-12-10-pq1d2c4d-ask-ux.md). **Aucun octet du fil ne change** :
`/inkwell/lobby/2.0.0` garde son identifiant ; change le moment où l'hôte prend le `name` qu'il sert.

| Constat | Changement | Où |
|---|---|---|
| Un nom choisi pendant la fenêtre « visible » n'était servi qu'à la fenêtre suivante : celui qui cherchait lisait encore le nom de la machine ; et un nom effacé pendant la fenêtre restait servi jusqu'à sa fin (10 min) | l'hôte sert dans chaque Hello le nom choisi au moment où il l'écrit ; changer de nom n'ouvre ni ne prolonge la fenêtre ; un nom changé fenêtre fermée n'est servi qu'à son ouverture | §8.9.1, §8.9.6, §8.9.7 |
| Après un refus ou une absence de réponse, redemander aussitôt recevait la raison retenue par la mémoire des refus, que l'appareil qui rejoint ne distingue pas d'une réponse nouvelle | conseil côté de l'appareil qui rejoint : attendre `T_ask` depuis la lecture avant de redemander à cet hôte, et en dire l'heure | §8.2.2 |
| Preuves | modèle `AskName.tla` (`AskName` ; N1-N4, L1 ; mutants MN1-MN5 ; trois témoins) | §8.9.9, `tla/AskName.tla` |

# Bloc FM1a : fichiers trouvés dans le dossier, partagés d'office (2026-12-12, proposé)

Constat : SHEET-MU-01 et 01b échouent lancés seuls ; un chapitre inclus que personne n'a modifié est « introuvable »
chez l'autre personne (UX-1-1, UX-4-1) : ED1 ne publie un fichier qu'à sa première modification. Plan :
[2026-12-12-fm1a-discovered-files.md](../plans/2026-12-12-fm1a-discovered-files.md) ; décision :
[ADR 0050](../adr/0050-discovered-files-shared-by-default.md), qui amende l'ADR 0047 (conséquences).

| Constat | Changement | Où |
|---|---|---|
| Un fichier que personne ne modifie n'entre jamais dans G : aucun pair ne l'admet, ne le liste ni ne le projette | deux déclencheurs, première modification et découverte, une seule séquence (revendication, nœud, attestation) ; découvrable défini (FD-1) ; écrivains seulement, sans élection (FD-2) ; passes sur événement, une à la fois, un seul changement de G par passe (FD-3) | §4.10.1 |
| Un fichier projeté lu avant l'enregistrement de sa propriété serait publié une seconde fois, sous une autre genèse ; une exclusion posée pendant une passe laisserait publier le fichier | revendication libre : Go refuse, sous `p.mu`, un chemin qu'il possède ou que son registre d'exclusion couvre (une seule opération atomique) ; échec sans copie orpheline, reprise au `Listed` suivant (FD-4) | §4.10.1 |
| Reprendre après une panne tout chemin possédé sans nœud republierait un fichier retiré (nœud effacé de G) | seule une publication interrompue est reprise : Go garde toute revendication de la séquence « en attente » jusqu'à l'attestation ; une revendication réglée sans nœud est un retrait, jamais republié (FD-4) | §4.10.1 |
| Modèle `FileDocs` : reprendre « si aucun nœud de G ne nomme le chemin » réécrit un nœud effacé pendant l'interruption (`ResumeByPresence`) ; seule la revendication libre « en attente » laisse une première modification coupée par une panne jamais publiée (`PendingFreeOnly`) | la reprise suit l'identité de la genèse revendiquée et n'écrit son nœud que si G ne l'a jamais tenu ; toute revendication (première modification ou découverte) reste « en attente » jusqu'à `SettleClaim` (FD-4) | §4.10.1 |
| Modèle `FileDocs` : « Resynchroniser » importait le fichier comme nouveau, contre la condition 9 de FD-1, et montrait un document deux fois (`ResyncKeepsCopy`) ; une vue de fichier exclu était un document, celui du nœud d'un pair aux mêmes octets (`EditsOptOut`) ; FD-7 ne disait pas où va une règle du chemin d'origine | « Resynchroniser » retire la règle seulement, puis les règles ordinaires (adoption en place, la copie suffixée retirée ; homonyme d'ED-14 ; découverte) ; aucun document derrière un fichier exclu, sa vue lit le disque ; la règle suit le fichier mis de côté (IG-5) (FD-6, FD-7) | §4.10.1 |
| Partager d'office exige de pouvoir garder un fichier pour soi | exclusion par appareil, couche personnelle d'IG-2, jamais envoyée ; lignes gitignore ancrées (IG-3) ; exclusions intégrées d'IG-4, dossiers de sortie déclarés compris, marquées `cloud-off` ; fichiers cachés ni listés ni partagés ; transitions d'IG-5 ; fichier utilisé par la compilation non excluable (IG-4) ; dossier : les fichiers déjà partagés continuent, aperçu « N fichiers concernés » avant la règle (FD-6) ; mise de côté d'ED-14 exclue (FD-7) | §4.10.1 |
| Un fichier exclu aux octets de la genèse d'un nœud serait adopté en place (ED-14), donc partagé | la confidentialité l'emporte : jamais adopté en place, le nœud est projeté suffixé ; seule exception à `NoDuplicateCopy`, portée par le modèle (FD-6) | §4.10.1 |
| Un fichier non partagé ne doit jamais disparaître en silence | l'ordre de la liste choisit ce que cet appareil publie, jusqu'aux bornes d'ED-13, sans réserve ; l'admission entre appareils reste celle d'ED-4 ; un bandeau liste chaque fichier non partagé et sa raison ; aucune marque de ligne hors exclusion (FD-8) | §4.10.1 |
| La surveillance de Go ne voyait que les fichiers possédés et s'arrêtait à la première erreur, débordement compris | notification `Listed` des changements de la liste, jamais d'un contenu ; débordement ou dossier au-delà de `MaxWatchedDirs` (borne locale d'`internal/project`, hors §16, mesurée à l'étape de la porte) : une passe complète, jamais l'arrêt (FD-12) | §4.10.1 |
| Confidentialité | « un fichier seulement ouvert ne quitte jamais l'appareil » devient « un fichier caché, exclu (« Ne pas synchroniser ») ou mis de côté ne quitte jamais l'appareil ; ouvrir n'ajoute rien » (FD-11) | §4.10.1 (Sécurité) |
| Compatibilité | aucun format de message changé ; un nœud découvert est un nœud ordinaire ; un appareil sans FM1a reçoit les fichiers découverts et ne publie les siens qu'à leur première modification | §4.10.1 |
| Revue 1 (Opus 1, Gemini 2) : une exclusion pendant une découverte en cours, ou après un plantage, laissait dans le dépôt le document non publié et ses frappes ; le nœud d'un pair aux mêmes octets l'aurait fait admettre et partager | l'exclusion attend la publication en cours sans l'interrompre (refusée si elle publie) ; sinon, avant la règle, le texte des documents non publiés du fichier va dans le fichier, puis ils quittent le dépôt ; de même pour toute publication abandonnée ou refusée (FD-4, FD-6 ; mutants `OptOutNoWait`, `OptOutKeepsDoc`) | §4.10.1 |
| Revue 1 (Opus 2) : un fichier enregistré sur place après la lecture de la passe restait non partagé (aucun `Listed`) | `Listed` aussi sur un changement de taille ou de date d'un fichier non possédé, et quand Go cesse de posséder un fichier laissé sur le disque ; une passe aussi quand un nœud quitte G et au redémarrage (FD-3, FD-12 ; `NoMetaListed`) | §4.10.1 |
| Revue 1 (Opus 3) : le nœud d'un pair pouvait être projeté, donc possédé, au chemin d'un fichier exclu momentanément absent | sous `p.mu`, `ApplyTree` ne matérialise jamais un nœud à un chemin couvert : nom suffixé ; « couvert » au sens gitignore, les fichiers déjà possédés continuent (FD-6 ; `TreeIgnoresOptOut`) | §4.10.1 |
| Revue 1 (Opus 4, 5) : l'identité revendiquée vivait dans le point de synchronisation, que chaque projection réécrit ; la reprise lisait l'historique de G, dont un plantage peut perdre la fin | champ durable `claimedDoc` ; marque « nœud écrit » avant l'écriture du nœud ; une revendication marquée n'est jamais réécrite ; réglée sans nœud, le chemin est libéré (retrait connu) ou retiré, ses octets consignés (FD-4 ; `ResumeByPresence`, `ClaimIgnoresRetired`) | §4.10.1 |
| Revue 1 (Gemini 4) : un fichier laissé par un retrait pouvait être redécouvert et republier le nœud | la condition 9 exclut la genèse d'un nœud retiré ; l'écriture du nœud revérifie G ; un fichier modifié depuis est un nouveau fichier (FD-1, FD-4 ; `RediscoverRemoved`, `WriteIgnoresRemoval`) | §4.10.1 |
| Revue 1 (Opus 6, 7 ; Gemini 1) : règles comparées à la casse près, séparateurs non normalisés, exclusions intégrées hors de la vérification de Go | séparateurs `/` puis pliage `CollisionKey` des deux côtés ; un seul prédicat `excluded` (registre et IG-4) pour `List`, la revendication libre et `ApplyTree` ; FD-11 « tant qu'il garde son chemin », dit par le toast ; aucun dossier de sortie n'est déclaré aujourd'hui | §4.10.1 |
| Revue 1 (Opus 8 ; Gemini 3, 5) : cas non dits | une revendication dépassée par la croissance de G se règle, son nœud suit ED-13, le bandeau la liste ; « Resynchroniser » : étapes de l'adoption en place ; `SetAside` porte sur un fichier jamais adopté | §4.10.1 |
| Revue 2 (Opus 1) : « le texte va d'abord dans le fichier » écrasait un enregistrement fait entre-temps dans l'éditeur ; FD-4 interdisait toute fusion, contre ED1 | retour au fichier : un document qui ne porte que sa genèse est retiré sans écriture ; sinon les octets du disque y sont fusionnés (ED-8), le résultat est écrit sous le contrôle d'empreinte d'ED-7, de nouveau si le fichier a changé ; « aucun nouvel essai par fusion » vaut pour la découverte seule ; les frappes laissées par un plantage repartent comme première modification, ou reviennent au fichier ; « Prendre la leur » attend la revendication en cours (FD-4, FD-5, FD-7 ; `FlushOverwrites`, `NoRecover`, `SwapInFlight`) | §4.10.1 |
| Revue 2 (Opus 2) : sous une règle de dossier, le nom suffixé d'un nœud était à la fois exigé et interdit | aucun nom libre : le nœud reste dans G sans fichier sur cet appareil, le bandeau de FD-8 le liste « dans un dossier non synchronisé », avec « Resynchroniser » (FD-6, FD-8 ; `FolderSuffixed`) | §4.10.1 |
| Revue 2 (Opus 3) : l'ordre d'un retrait et d'une revendication décidait de la suppression d'un fichier jamais partagé | seul un nœud que cet appareil a écrit fait libérer le chemin ; sinon il est retiré et le fichier reste (FD-4 ; `ReleaseUnwritten`) | §4.10.1 |
| Preuves | extension du modèle `FileDocs` (onze configurations, vingt-huit mutants, treize témoins, revues 1 et 2 comprises) ; à venir (plan FM1a §6 et §7) : tests FM1a-T1 à T12 et FM1a-P1, porte `gates/FM1a.toml` | `tla/FileDocs.tla`, `tla/README.md` |


Résolutions de l'intégratrice (2026-12-12) des points relevés à l'étape 1 : lignes FM1a de
`docs/autonomous-decisions.md`. Reste ouvert (→ FM1a) : la valeur de `MaxWatchedDirs`, mesurée à l'étape de la porte.

# Bloc NI5 : une session relayée rejoint la connexion directe ouverte, quel que soit le nombre de passages abandonnés (2026-12-14, proposé)

Trouvé sur l'exécution rouge 49176054304 de `main` (scénario netsim 8, variante lecteur) : la connexion directe
d'Alice et Carol existait, mais aucune des deux sessions n'y passait, pendant 140 s, jusqu'à la panne du relais. Plan :
[2026-12-14-ni5-session-move-liveness.md](../plans/2026-12-14-ni5-session-move-liveness.md). **Aucun octet du fil ne
change** : un passage reste l'ouverture d'un flux `/inkwell/sync/2.0.0` accusé ; seul son rythme change.

| Constat | Changement | Où |
|---|---|---|
| Avec deux circuits vers le pair, personne n'appelle DCUtR (H-3, H-15) et la résolution du doublon laisse le passage au direct à l'arrivée de la connexion directe, évènement unique : un passage abandonné ou écarté (un passage vers le circuit gardé en cours) laissait les deux sessions sur leurs circuits jusqu'à leur mort, puis un redémarrage (règle L) | H-21 : tant que la session passe par un circuit et qu'une connexion directe au pair est ouverte, le nœud retente le passage après chaque abandon (vers le direct ou vers le circuit gardé de H-15), 1 s · 2^(k−1) après le k-ième, plafond 30 s, ± 25 % ; remise à zéro à une nouvelle connexion directe ou un nouveau flux de session ; un passage à la fois ; aucun jeton DCUtR | §8.6 (H-21), §8.7.4, §8.7.5 |
| Avec un seul circuit, le passage n'était retenté qu'après un appel DCUtR réussi (relance unique de H-13), donc aux dépens du budget d'appels (12 par heure) et de l'activité de l'application (H-17) | H-13 renvoie à H-21 après sa relance immédiate | §8.6 |
| L'erreur d'un passage abandonné n'était consignée nulle part | le nœud consigne chaque passage abandonné avec sa classe | §8.6 (H-21) |
| Un nœud fermé ou un pair oublié pouvait garder un essai armé ; un pair qui commet une violation à chaque passage obtenait un flux à chaque relance | H-21 : plus d'essai armé pour un nœud fermé ou un pair oublié ; le plafond de 30 s borne aussi un tel pair | §8.6 (H-21) |
| Preuves | modèle `SessionMove` (deux configurations, huit mutants, dont le passage H-15 sans relance et la fin de retrait sans passage) ; tests Go `TestMoveRetriesUntilDirect`, `TestMovePaced`, `TestMoveRelayDiesAfterRetries` (20 graines de latence chacun), `TestMoveResetOnNewDirect`, `TestMoveRetryAfterAbandon` (tests internes), mutants G1 à G4 ; porte `gates/NI5.toml` | `tla/SessionMove.tla`, `tla/README.md` |

# Bloc FM1b : les fichiers binaires arrivent chez celui qui rejoint (2026-12-14, proposé)

Constat : un appareil qui rejoint reçoit les textes, jamais les octets d'un png, d'un pdf ou d'un csv gardé en octets :
G n'a ni empreinte ni taille de blob, rien n'appelle `PutBlob` ni n'envoie `Referenced`, et la découverte écarte tout
type blob (FD-1, condition 6). Le chemin des octets existe déjà côté Go (`internal/blob`, §8.1). Plan :
[2026-12-14-fm1b-blobs-on-join.md](../plans/2026-12-14-fm1b-blobs-on-join.md).

| Constat | Changement | Où |
|---|---|---|
| ADR 0023 prévoyait `hash?` et `size?` séparés : Automerge résout clé par clé, deux remplacements concurrents pourraient apparier l'empreinte de l'un et la taille de l'autre, une fausse faute permanente | un seul scalaire `content = "blake3:<64 hex minuscules>:<taille décimale>"`, écrit dans la même modification que le type ; identifiant versionné `inkwell/blob-node/v1` dérivé de (ProjectID, empreinte, taille, chemin) ; décodage strict, un nœud mal formé est ignoré (BN-1 à BN-4) | §4.10.2 |
| Deux remplacements concurrents d'un même fichier | la valeur gagnante est la même partout ; le perdant garde son fichier (jamais écrasé) et le bandeau d'ED-14 : « Garder le mien » republie, « Prendre la leur » met de côté (BN-5) | §4.10.2 |
| Un fichier de type blob n'était jamais partagé | FD-1, condition 6 : découvrable, publié par `PutBlob` puis le nœud, puis `Referenced` dérivé de G ; trop gros ou au-delà du quota : bandeau de FD-8 ; au plus 1024 nœuds blob par modification de G (BN-3, BN-6 ; FM1b-1) | §4.10.1, §4.10.2 |
| Aucun ordre des détenteurs ; `Service.Fetch` ne compare pas la taille d'un blob déjà dans le magasin (trouvé par le modèle `BlobArrival`) | l'auteur du `content` d'abord, puis les autres pairs connectés ; machine à états de l'arrivée (vu, voulu, en cours, vérifié, visible ; attente d'un détenteur, faute de taille, trop gros, tenu) ; taille forgée prouvée = faute du nœud, jamais du détenteur ; copie visible une fois par chemin, seulement depuis le magasin vérifié, jamais par-dessus une modification extérieure ni le fichier de la personne (BN-7 à BN-10 ; FM1b-2) | §4.10.2 |
| Le bandeau d'ED-14 n'était décrit que pour deux nœuds texte | une seule règle : tout nœud dont la projection écraserait un fichier qu'Inkwell ne possède pas passe par le bandeau d'ED-14 ; « Garder le mien » et « Prendre la leur » y sont définis une fois, dont la republication pour un nœud unique (blob) | §4.10.1 |
| Compatibilité | aucun message ni flux ne change ; un appareil sans FM1b garde le nœud blob dans l'arborescence sans le demander ni le servir | §4.10.2 |
| Revue 1 (DeepSeek 2) : le contrôle d'empreinte précède la copie des octets, puis le renommage écrase une modification faite entre-temps ; la fenêtre existe pour toute écriture de projection, texte compris | règle unique d'écriture de projection : nouveau contrôle juste avant la publication, puis échange qui garde le fichier remplacé, gardé sous un nom local s'il n'est pas celui d'Inkwell ; aucun octet de la personne détruit ; une seule primitive pour les textes et les blobs (FM1b-2) ; BN-10 y renvoie (`NeverOverOutsideEdit`, `OutsideEditNeverLost`) | §14 (point 8), §4.10.2 |
| Revue 1 (DeepSeek 3) : un chemin tenu restait compté fait (`done[h]`), la copie jamais écrite après « Prendre la leur » ; le modèle, lui-même pris en défaut (copie adoptée, modifiée hors d'Inkwell, puis « Prendre la leur »), le confirme | tenu n'est pas fait : la décision rend la copie due ; « Prendre la leur » sert aussi une modification extérieure d'une copie visible ; `SetAside` d'un blob revendiqué à FM1b-2 (BN-5, BN-8 ; `DueAgain`) | §4.10.2 |
| Revue 1 (DeepSeek 4, 5, 6, 7) : aucun vecteur d'identifiant mal formé ; une taille forgée rangée parmi les refus de décodage ; `Claim` en BN-3 contre la revendication libre de BN-6 ; identifiant jamais vérifié | six vecteurs `blob_node_id` refusés ; taille forgée : décodée (`accept`), faute du nœud ; revendication libre de FD-4 pour les deux déclencheurs, en attente jusqu'au nœud, reprise par l'identifiant ; l'identifiant sert la convergence, un lecteur ne le recalcule pas (BN-2, BN-3, BN-4) | §4.10.2 |
| Preuves | modèle `BlobArrival` (trois configurations, seize mutants, cinq témoins, vivacité `HolderYields`) ; vecteurs `blobnode.json` en brouillon (`docs/plans/drafts/fm1b/`) jusqu'à leurs décodeurs (FM1b-1), qui les exécutent en Go et en TypeScript | `tla/BlobArrival.tla`, `tla/README.md` |

# Bloc FM1b-1 : un fichier binaire trouvé dans le dossier est publié (2026-12-14, proposé)

Première moitié de FM1b (publication ; l'arrivée est FM1b-2, avec laquelle ce bloc fusionne). Gate :
`gates/FM1b-1.toml` ; plan : [2026-12-14-fm1b-blobs-on-join.md](../plans/2026-12-14-fm1b-blobs-on-join.md) §7.

| Constat | Changement | Où |
|---|---|---|
| Les vecteurs `blobnode.json` n'étaient qu'un brouillon : aucun décodeur ne les exécutait | déplacés sans changement dans `protocol/vectors/` ; décodeurs `blob_content` et `blob_node_id` en Go (`protocol/blob`, `protocol/conformance`, fuzzés : `FuzzParseContent`) et en TypeScript (`@inkwell/protocol`) ; générateur `protocol/cmd/repo-vectors/blobnode.mjs` | §4.10.2, « Preuves » |
| `Project.Claim` ne vérifiait que les octets : ni la revendication libre de FD-4 (chemin possédé, exclu, retiré), ni l'attente jusqu'au nœud | `Project.ClaimBlob` : exclu, puis revendication en attente de la même identité (reprise) ou d'une autre (`ErrClaimInFlight`), puis possédé, absent, octets changés, retiré ; l'identité est `<identifiant du nœud>\|<content>` dans `claimedDoc` (au plus 121 octets) ; un `claimedDoc` à `\|` mal formé est refusé à la lecture de l'enregistrement ; la reprise se fait par l'identifiant du nœud (BN-3) | §4.10.2 |
| Un blob servable restait référencé une heure même sans nœud | `SettleClaim` d'un blob sans nœud (retiré, libéré) retire le service ; seul `Referenced`, dérivé de G, garde ensuite | §4.10.2 (BN-3) |
| Un projet au-delà de son quota n'avait aucun statut propre sur le flux `store` | `RefusedQuota` (octet 7) ; quatre vecteurs de fil (`storestream_fm1a.json`) : le refus de quota, et une identité de blob dans `MarkNodeWritten`, `SettleClaim` et `PendingClaims` | `internal/bridge/storestream.go` |
| FD-3 : « tous ses nœuds dans **une** modification de G » ne tient pas pour des centaines de blobs | les nœuds texte dans une modification, les nœuds blob dans des modifications d'au plus 1024 nœuds, la première portant aussi les nœuds texte | §4.10.1 (FD-3), §4.10.2 (BN-6) |

# Bloc FM1b-2a : une seule écriture de projection, qui ne détruit aucun octet de la personne (2026-12-14, proposé)

Première partie de FM1b-2 (l'arrivée des binaires est FM1b-2b). Gate : `gates/FM1b-2a.toml` ; plan :
[2026-12-14-fm1b-blobs-on-join.md](../plans/2026-12-14-fm1b-blobs-on-join.md) §8.2 ; modèle :
`tla/ProjectionWrite.tla`.

| Constat | Changement | Où |
|---|---|---|
| Le point 8 contrôlait l'empreinte, puis renommait par-dessus : une modification de la personne arrivée entre les deux était écrasée ; « ailleurs, un renommage sous un nom temporaire » vérifiait puis renommait, la même course | une seule primitive pour `WriteProjectionAt`, `WriteBack` et `WriteBlob` : temporaire dans `.inkwell/swap/`, marque d'échange consignée avant la publication, nouveau contrôle, échange qui garde le fichier remplacé (`RENAME_EXCHANGE`, `RENAME_SWAP`, `ReplaceFileW` avec un nom de sauvegarde) ou deux renommages sans remplacement ; sans renommage sûr, rien n'est publié (`ErrNoSafeReplace`, jamais une modification extérieure) | §14 (point 8) |
| Le fichier remplacé était comparé en suivant les liens | jugé sans suivre de lien (`Lstat`, `O_NOFOLLOW`, même fichier) ; tout ce qui n'est pas l'ancien fichier d'Inkwell est gardé sous un nom suffixé, à défaut `inkwell-kept-<8 aléatoires><extension>`, exclu (FD-7), signalé | §14 (point 8) |
| Une panne au milieu d'une écriture n'était pas soldée | reprise à l'ouverture et avant toute écriture d'un chemin marqué ; la marque est effacée en dernier, une fois chaque fichier remis, supprimé ou gardé sous un nom visible | §14 (point 8), « Reprise après une panne » |
| Deux processus (deux profils) pouvaient ouvrir un même projet et écrire ses enregistrements | bail `.inkwell/lease` sous verrou noyau exclusif, vérifié comme le fichier du chemin, gardé jusqu'à la fermeture ; un second ouvreur est refusé sans rien lire ni écrire (`ErrProjectBusy`), un système de fichiers sans verrous refuse l'ouverture ; un bail remplacé arrête toute écriture (`ErrLeaseLost`) | §14 (point 8), « Un seul processus par projet » |
| Le fichier gardé n'avait pas de chemin jusqu'à la page | `StatusDisplaced` (statut 12, poussé avec l'identifiant 0 : chemin, un octet nul, nom gardé), renvoyé à chaque connexion jusqu'à `OpAckDisplaced` (opération 26) ; la page lève le bandeau « déplacé » et accuse réception quand le fichier gardé quitte la liste ; deux vecteurs de fil (`storestream.json`) | `internal/bridge/storestream.go`, §4.10.1 |

# Bloc FM1b-2b : l'arrivée des fichiers binaires, et le bandeau d'un nœud blob (2026-12-15, proposé)

Deuxième partie de FM1b-2 (après l'écriture unique de FM1b-2a ; le bout en bout est FM1b-2c). Gate :
`gates/FM1b-2b.toml` ; plan : [2026-12-14-fm1b-blobs-on-join.md](../plans/2026-12-14-fm1b-blobs-on-join.md) §8.3 ;
modèle : `tla/BlobArrival.tla`.

| Constat | Changement | Où |
|---|---|---|
| Les détenteurs étaient demandés dans l'ordre des fautes, l'auteur du `content` jamais en premier | la page nomme l'auteur du `content` de chaque nœud blob (opération gagnante, `DeviceClaim`) ; l'entrée de l'arbre porte un auteur facultatif (drapeau `1 << 1`, puis un PeerID préfixé par sa longueur, fuzzé) ; `Service.pick` demande d'abord les auteurs éligibles des nœuds de cette empreinte, puis les autres (BN-7) | §4.10.2 (BN-7), `internal/bridge/tree.go` |
| `Service.Fetch` rendait un blob stocké sans comparer sa longueur à la taille du nœud ; une faute de taille repartait toutes les cinq minutes | comparaison avec `Store.Size` avant de rendre, `ErrSizeMismatch` (faute du nœud, jamais du détenteur) ; la version fautive n'est plus demandée ni écrite, listée dans `BlobStatus.SizeFaults`, une ligne de sécurité nomme l'auteur (BN-9) | §4.10.2 (BN-9) |
| Un chemin tenu (fichier revendiqué, ou copie modifiée hors d'Inkwell) comptait comme écrit, ou était réessayé à chaque réveil | `Files` suit chaque chemin et sa version : écrit, tenu ou dangereux ; un chemin tenu n'est réessayé qu'après sa libération (« Prendre la leur », nouvelle version ou nouveau chemin) et il est annoncé une fois par `NotifyExternal` (BN-8) | §4.10.2 (BN-8) |
| Le bandeau d'ED-14 n'existait pas pour un nœud blob | opération `BlobState` (27) : état (aucun, absent, visible, tenu, dangereux) et SHA-256 des octets ; « Prendre la leur » met de côté sans décodage contre cette empreinte (la propriété du chemin passe au nœud) ; « Garder le mien » : `PutBlob` avec remplacement (drapeau 1 puis l'identifiant du nœud), revendication de remplacement gardée dans l'enregistrement (reprise après redémarrage), puis `content` seul, `Referenced`, règlement ; quatre vecteurs de fil | §4.10.2 (BN-5), `internal/bridge/storestream.go` |
| `ErrNoSafeReplace` répondait `CodeInternal` à la page, et l'arrivée le réessayait toutes les cinq minutes | code `unsafe-folder` (catalogue fr et en) et bandeau du fichier ; à l'arrivée, le chemin est dangereux pour sa version (`BlobState` le dit), annoncé une fois, jamais réessayé avant une nouvelle version, un nouveau chemin ou un redémarrage | §14 (point 8) |
| Deux avis « déplacé » d'un même chemin avant l'accusé : le second remplaçait le premier, et un accusé tardif pouvait finir un avis neuf au même nom gardé | chaque avis porte un numéro (u32, jamais 0) avant le chemin ; `OpAckDisplaced` porte ce numéro dans Data (4 octets) ; la page tient un bandeau par nom gardé et accuse chacun par son numéro | §14 (point 8), `internal/bridge/storestream.go` |

# Bloc FM1b-2d : un binaire remplacé hors d'Inkwell est publié, sauf divergence (2026-12-15, proposé)

Revue d'interface du 2026-12-15 (`docs/ux/walkthrough-2026-12-15-fm1b-blobs.md`, défauts majeurs UX-FM1b-1, 2 et 6).
Gate : `gates/FM1b-2d.toml` ; plan : [2026-12-15-fm1b2d-outside-replace.md](../plans/2026-12-15-fm1b2d-outside-replace.md) ;
modèle : `tla/BlobArrival.tla`.

| Constat | Changement | Où |
|---|---|---|
| Un binaire modifié hors d'Inkwell était toujours tenu, si bien que la personne qui seule l'avait changé recevait une question sans rien à choisir (le texte, lui, est fusionné sans question) | **base** d'un chemin blob (le `content` que l'appareil y a écrit ou publié en dernier), consignée avec l'enregistrement ; un fichier modifié dont le nœud est encore à la base est publié comme un remplacement (BN-3), avec un toast « Annuler » ; tenu seulement s'il y a divergence ou sur un appareil qui ne peut pas écrire | §4.10.2 BN-11, §4.10.1 (bandeau d'ED-14), BN-8 |
| Une version arrivée entre `PutBlob` et l'écriture de G serait écrasée sans que personne le voie (modèle, témoin `LostRace`) | le contrôle « encore à la base » est refait dans la même étape que l'écriture du nœud | BN-11 |
| « Annuler » après la version d'un autre écraserait celle-ci (mutant `UndoOverOther`) | l'action n'existe que tant que sa version est le `content` | BN-11 |
| Un fichier tenu dont le nœud revient à sa base gardait une question devenue fausse (mutant `KeepHeld`) | un fichier tenu est jugé de nouveau à chaque nouvelle version | BN-11 |
| Le libellé de la question ne disait pas qu'un clic partage le fichier avec tous | « Garder le mien (le partager avec tout le monde) », « Garder celui reçu (le mien est mis de côté) », aucun en style principal ; un lecteur n'a qu'une action | §4.10.1 |
| Deux remplacements concurrents : une fois la revendication du perdant réglée, son fichier était « à Inkwell » et la version gagnante, arrivée ensuite, l'écrasait sans question (trouvé en codant FM1b-2d ; mutant `SettledIsOwned`) | BN-5a : la page lit toutes les valeurs de `content` ; une valeur perdante écrite par cet appareil est envoyée à Go dans l'entrée de l'arborescence, et un fichier qui la porte est tenu sous le bandeau d'ED-14 ; aucune valeur de l'appareil restante = version plus récente, écrite sans question ; le règlement d'une revendication consigne sa version comme base sauf si l'arborescence connue montre une troisième version, et le chemin reste revendiqué jusqu'à l'adoption | §4.10.2 BN-5a |

# Bloc FM1b-5 : les versions d'un binaire à l'écran, et l'avis à qui a été remplacé (2026-12-15, proposé)

Revue d'interface du 2026-12-15 (`docs/ux/walkthrough-2026-12-15-fm1b2d.md`, défaut majeur UX-FM1b2d-1, et
UX-FM1b2d-2). Gates : `gates/FM1b-5a.toml`, `gates/FM1b-5a2.toml`, `gates/FM1b-5b.toml` ; plan :
[2026-12-15-fm1b5-blob-versions.md](../plans/2026-12-15-fm1b5-blob-versions.md) ; modèle : `tla/BlobArrival.tla`,
configuration `BlobArrivalRestore`.

| Constat | Changement | Où |
|---|---|---|
| Après les 10 s du toast « Annuler », aucun écran ne ramenait la version précédente d'une image ou d'un PDF ; ses octets restaient pourtant dans le magasin et dans l'historique de G | versions d'un nœud blob dérivées de l'historique de G (ordre des opérations, 256 au plus), montrées dans Relire › Historique ; « Revenir à cette version » | §4.10.2 BN-12, BN-13 ; spec de conception TO-1 |
| Revenir à une version par une écriture aveugle écraserait une version plus récente, nommerait des octets que le magasin vient de jeter, ou republierait une taille forgée lue dans l'historique | octets d'abord (le blob est confirmé et tenu référencé), puis une écriture de G seulement si la gagnante est encore celle montrée, taille prise au magasin (mutants `RestoreOverOther`, `RestoreUnrevived`, `RestoreHistoricSize`) | BN-13 |
| La personne dont la version publiée était remplacée par un autre (« Garder le mien ») n'en savait rien | une ligne « Activité » pour tout remplacement par un autre appareil ; un toast pour sa propre version remplacée, avec « Versions précédentes » | BN-14 |
| « Annuler » (BN-11) pouvait republier une base que le magasin venait de jeter ; un « Annuler » encore offert après un retour à une version mettait de côté la copie d'Inkwell (trouvés en modélisant, `UndoUnheld`, `RestoreKeepsUndo`) | « Annuler » ranime d'abord la base ; revenir à une version met fin à l'« Annuler » en attente | BN-11, BN-13 |
| Des octets publiés dont l'écriture du nœud avait perdu restaient en question même quand le `content` revenait à leur base (FM1b-2d, atteint par le modèle à deux remplacements ; un retour à une version le rend courant) | ils sont jugés de nouveau à chaque version, comme tout fichier tenu (`KeepUnwrittenAsked`) | BN-11 |

# Bloc FM1b-4c : un binaire relayé arrive quelques secondes après que son relais l'a (2026-12-17)

Résiduel de FM1b-2c (`gates/FM1b-2c/SIMPLIFY.md`). Gate : `gates/FM1b-4c.toml` ; plan :
[2026-12-17-fm1b4c-holder-wait.md](../plans/2026-12-17-fm1b4c-holder-wait.md). Aucun changement de message ni de
modèle (`tla/BlobArrival.tla` n'exige qu'un nouvel essai, `RetryNoPeer`, sans durée).

| Constat | Changement | Où |
|---|---|---|
| Un binaire demandé au relais avant qu'il ne l'ait attendait 30 s fixes (scénario 8 `blobs` : Carol l'a en 1,0 s, Bob en 31,2 s, sur quatre graines) | BN-8 : l'attente « en attente d'un détenteur » vaut le temps déjà attendu depuis le premier `missing`, au moins 1 s, au plus 30 s, tirée dans [w/2, w] ; elle repart de zéro quand un pair se connecte ou part | `spec.md` §4.10.2 BN-8 ; `internal/app/files.go` |

# Bloc FM1b-4f4 : une seule grammaire d'URL de document (2026-12-17)

Résiduels de FM1b-4e (`gates/FM1b-4e/SIMPLIFY.md`, `gates/FM1b-4e/REVIEW.md`). Gate : `gates/FM1b-4f4.toml` ; plan :
[2026-12-17-fm1b4f4-admission-bounds.md](../plans/2026-12-17-fm1b4f4-admission-bounds.md). Vecteurs : `vectors/docurl.json`
(décodeur `document_url`) et cinq poignées de main `project-url-*` de `vectors/repo.json`.

| Constat | Changement | Où |
|---|---|---|
| D1 : une racine `automerge:<id>#<tête>` passait l'admission de l'application, que le CDDL et les deux références refusaient ; G et la racine différaient alors d'un appareil à l'autre, et la jonction réessayait sans fin | DU-1 : une URL de document est `automerge:` suivi du bs58check d'exactement 16 octets, 31 à 38 caractères, rien d'autre ; `projectUrl`, `root_url` pris comme racine et racine enregistrée sont DU-1 | §9.2.4, §9.3, §4.10 ; `cddl/repo.cddl` |
| D2 : un identifiant de 46 ou 47 octets passait la poignée de main, mais tout message le nommant était refusé | DU-1 fixe la taille (16 octets, ce que tout producteur écrit, §4.6) ; `MaxProjectURLBytes = 80` cède la place à `DocumentIDPayloadBytes`, `MinDocumentURLBytes`, `MaxDocumentURLBytes`, `MaxNodeURLBytes` | §9.2.4, §16.2 |
| D3 : Go et l'interface jugeaient différemment la même racine (somme de contrôle, taille), d'où une attente sans fin pendant une jonction | DU-3 : une `root_url` hors DU-1 ne nomme aucune racine, l'annonce de l'invitant fait foi ; une racine enregistrée hors DU-1 n'est pas une racine ; DU-4 : Go et l'interface appellent le même analyseur | §9.2.4, §4.10 |
| D4 : les références acceptaient des identifiants sans somme de contrôle et refusaient des têtes que l'application acceptait | DU-4 : une seule implémentation par langue dans le module `protocol` (`ParseDocumentURL`, `ParseNodeURL` ; `parseDocumentUrl`, `parseNodeUrl`), que les références et l'application appellent | §9.2.4 |
| D5 : l'historique listait des variantes que l'ensemble admis n'admet jamais | DU-2 : une URL de nœud ou de variante est une URL DU-1 suivie de têtes de 32 octets, au plus 160 caractères ; l'historique ne liste que celles-là | §9.2.4, §4.10.1 ED-4 |
| D6 : une URL de nœud de 64 000 caractères coûtait ≈ 9 s de décodage base58 à chaque lecture | DU-2 : la longueur est testée avant tout décodage | §9.2.4 |

Pas de modèle TLA+ ni Alloy : grammaire sans état ; modèle exécutable par différentiel de parseurs (Go, générateur
Node, relecture Python de la porte ; propriétés fast-check contre l'analyseur d'automerge-repo 2.5.6 ; fuzzing Go),
[ADR 0051](../adr/0051-document-url-parser-differential.md) (point 9).

# Bloc FM1b-4f3b : un seul état par chemin blob dans l'arrivée (2026-12-20, proposé)

Résiduel R9 de `gates/FM1b-2b/SIMPLIFY.md`, détaché de FM1b-4f3. Gate : `gates/FM1b-4f3b.toml` ; plan :
[2026-12-20-fm1b4f3b-blob-path-state.md](../plans/2026-12-20-fm1b4f3b-blob-path-state.md) ; modèle :
`tla/BlobArrival.tla`, configuration `BlobArrivalRemove`.

| Constat | Changement | Où |
|---|---|---|
| D1 : un chemin à la fois écrit et tenu pour une même version restait absent après que la personne eut retiré son fichier, jusqu'à une nouvelle version ou un redémarrage | BN-8 : un chemin a un seul état par version ; à la lecture de l'état du chemin (`BlobState`, après un avis du magasin), un chemin tenu lu absent redevient **vérifié** (copie due), lu visible (les octets du nœud) devient **visible** (adopté) : deux lignes que Go faisait déjà sans que le tableau les dise (modèle : `ReleaseHeld`, propriété `HeldReleasedOnRead`, mutants `HeldGoneKeepsHeld`, `HeldVisibleKeepsHeld`) ; une lecture ne libère jamais un chemin que le dossier a refusé, et toute nouvelle arborescence efface la marque d'une version absente de l'arborescence | §4.10.2 BN-8 |
| D2 : une copie visible supprimée hors d'Inkwell n'était réécrite qu'au redémarrage (le comportement dépendait de la durée de la session) | BN-8 : **visible**, fichier supprimé hors d'Inkwell lu absent → **vérifié**, la copie est due de nouveau ; BN-10 : réécrite dès que son absence est lue, pour la copie d'Inkwell et un chemin tenu, non pour son fichier revendiqué, une modification pas encore jugée ou un fichier qu'« Annuler » peut encore mettre de côté (modèle : `RemoveOutside`, `Release` ; mutant `ReleaseKeepsDone`) | §4.10.2 BN-8, BN-10 |
| D4 : un chemin déjà écrit était réessayé quand un autre chemin de la même version devenait dû (seconde écriture sans libération) | BN-10 : une fois par chemin et par version, **tant que le chemin n'est pas libéré** (mutant `RewriteUnreleased`) | §4.10.2 BN-10 |
| Le modèle publiait un chemin absent au nouveau contrôle par un échange, si bien qu'un fichier qu'elle crée dans la dernière fenêtre, là où elle avait supprimé la copie, était écarté sans être publié (trouvé en modélisant la suppression) | le modèle suit `publishAbsentLocked` : un chemin absent au nouveau contrôle est publié par un renommage sans remplacement, et un fichier apparu entre-temps reste (mutant `AbsentExchanged`) ; aucun changement de la spec ni du code | `tla/BlobArrival.tla` (§14 point 8) |

# Bloc FM1b-4j1 : un seul décodeur des messages de dépôt, la présence nomme le fichier par son nœud (2026-12-20, proposé)

Constats 3 et 9 de `docs/reviews/2026-11-14-ultrareview-admission-invite.md` (bloc AD1). Plan :
[2026-12-20-fm1b4j-one-repo-decoder.md](../plans/2026-12-20-fm1b4j-one-repo-decoder.md) ; gate : `gates/FM1b-4j1.toml`
(à geler) ; vecteurs (brouillon jusqu'au code) : `docs/plans/drafts/fm1b4j1/vectors.md`.

| Constat | Changement | Où |
|---|---|---|
| D1, D2 : toute présence d'inkwell porte `file` dans chaque `snapshot` (quatre clés), que le `snapshot-state` fermé de la spec et les deux références refusaient : une personne arrivée plus tard ne voyait ni nom ni lieu | `file` entre dans la spec comme **identifiant du nœud de G** du fichier montré (PF-1), jamais un chemin ; `snapshot-state` fermé, au plus quatre clés ; `channel-pair` gagne `file` | §9.5 ; `cddl/repo.cddl` (`node-id`) |
| E1 : un chemin long faisait dépasser la borne de `data` et cachait toute la personne, nom compris | un identifiant de nœud fait 32 octets : un état plein tient en moins de 400 octets | §9.5 |
| E4 : le lieu d'un fichier non partagé (exclu) partait chez tous les pairs | PF-2 : un fichier sans nœud dans G n'est pas annoncé ; PF-3 : un nœud inconnu montre la personne sans lieu | §9.5 |
| D4, E2, E3 : nom compté en unités UTF-16 dans l'application, en octets UTF-8 dans les références ; `\p{Cf}` refusait le ZWJ des émoji et dépendait des tables Unicode du moteur | longueurs en octets UTF-8 ; PF-4 : H = `Cc` ∪ `Default_Ignorable_Code_Point` ∪ commandes bidirectionnelles − {ZWNJ, ZWJ, U+FE0E, U+FE0F} (sélecteurs de présentation des émoji ordinaires ; les autres sélecteurs, vecteurs de données cachées, restent refusés ; exactement cette définition, pas « tout `Cf` »), figé sur Unicode 16.0.0, calculé par `protocol/cmd/presence-h/main.py` depuis les fichiers de l'UCD épinglés par SHA-256 ; liste normative `protocol/testdata/presence-h.json` (20 plages, 4 235 points de code), imprimée en §9.5 ; l'émetteur retire H de son nom (`presenceName`) | §9.5 ; `cddl/repo.cddl` |
| Revue Codex avant gel, tour 1 : `heartbeat`, `goodbye`, `update` et `snapshot` étaient ouverts dans le CDDL, fermés dans le texte ; une liste H écrite à la main omettait des ignorables par défaut ; toutes les fautes de présence avaient la même raison | les quatre messages de présence sont des maps fermées (texte et CDDL) ; H tiré mécaniquement de l'UCD ; PF-5 : table de raisons stables `presence.*` | §9.2.3, §9.5 ; `cddl/repo.cddl` |
| D3 : une clé fautive était retirée et la map réencodée, puis transmise | PF-5 : toute violation d'une map fermée refuse le message entier | §9.5 (rappel de §9.2.3) |
| D10 : l'application gardait aussi une `history-page` indécidable | AH-1 précisé : `sync`, `request` et `doc-unavailable` sont les seuls types indécidables ; `history-request` et `history-page` pour un document non admis sont refusés | §9.4 AH-1 |

Pas de modèle TLA+ ni Alloy : décodeur sans état ; modèle exécutable par différentiel de décodeurs (Go, générateur
Node, référence TS ; fast-check ; fuzzing Go ; mutants), [ADR 0052](../adr/0052-repo-message-parser-differential.md)
(point 9), qui étend l'ADR 0051. `AdmissionHold.tla` ne distingue pas les types : moins de types gardés est un
sous-ensemble de ses comportements. Compatibilité : un appareil d'une révision antérieure refuse les `snapshot` qui
portent `file` (brouillon avant R1, constaté, non atténué).

# Bloc RDV2 : le texte d'une erreur du rendez-vous ne porte aucun octet du serveur ; l'hôte vérifie le *nameplate* (2026-12-22, proposé)

Reste de RDV1. Plan : [2026-12-22-rdv2-handshake-error-text.md](../plans/2026-12-22-rdv2-handshake-error-text.md) ;
porte : `gates/RDV2.toml` (à geler, après MB1) ; vecteurs (brouillon jusqu'au code) : `docs/plans/drafts/rdv2/vectors.md`.

| Constat | Changement | Où |
|---|---|---|
| L'hôte faisait un code de n'importe quel *nameplate* alloué : un serveur hostile choisissait le « code » (ses octets, vide, 31 chiffres qu'aucun appareil qui rejoint n'accepte) | l'hôte **DOIT** refuser, avant `claim`, un *nameplate* qui n'est pas de 1 à 30 chiffres ASCII ; la borne se déduit de la liste de mots ; décodeur `invite_v2_nameplate` (13 vecteurs) | §8.4.1, §8.4.4, §8.4.8 |
| Le texte d'une ErrRendezvous citait les octets du serveur (en-têtes de la poignée de main, `Location`, raison d'une fermeture, trame `error`, noms d'un certificat) jusque dans les journaux | texte du client seul : étape et classe d'une liste close, tirée du type de l'erreur ; aucun octet du serveur, ni dans le texte ni dans la chaîne | §8.4.4 |
| Une ErrMalformed citait le nom d'un membre JSON répété, choisi par le pair | refus sans le nom | §8.4.4 |
| Une ErrMalformed citait une phase numérique hors §8.4.2, nombre choisi par le pair (jusqu'à la taille d'une trame) | refus sans le nombre | §8.4.4 |

Pas de modèle TLA+ ni Alloy (point 9) : un prédicat sans état sur une chaîne, avant tout état de §8.4.3 ; le modèle
`InvitationCode` donne déjà tout pouvoir au serveur sur les messages et n'a pas de transition ici. Modèle exécutable :
deux lectures indépendantes du texte (référence de conformité, coureur indépendant qui déduit la borne de la liste),
le fuzzing contre l'expression de la spec et l'aller-retour `NewCode`/`ParseCode`, et les mutants, comme les ADR 0051
et 0052 pour les décodeurs sans état. Compatibilité : un serveur qui alloue les *nameplates* de magic-wormhole (des
chiffres, courts) n'est pas touché ; aucun appareil qui rejoint ne voit de code refusé, l'hôte n'en fait pas.

# Bloc RDV4 : adresse du ticket bornée, raisons connues de la trame `error` (2026-12-23, proposé)

Né de la relecture de la spécification de RDV2 (« Out of scope ») ; plan
`docs/plans/2026-12-23-rdv4-ticket-address-and-known-reasons.md` ; porte : `gates/RDV4.toml` (à geler) ; mutants
(brouillon jusqu'au code) : `docs/plans/drafts/rdv4/go-mutants.toml`.

| Constat | Changement | Où |
|---|---|---|
| Une erreur de connexion du transport citait l'adresse brute du ticket (choisie par l'hôte), directement et par les textes de la bibliothèque (erreur de parse qui répète l'entrée, `DialError` qui liste les adresses — et une valeur `dns*`, `sni` ou `ip6zone` admet tout octet sauf `/`, donc une adresse qui se parse porte un saut de ligne), jusqu'aux journaux (CWE-117) | l'adresse (et tout octet choisi par le ticket, id de pair compris) n'entre dans un texte que si elle est de 1 à 255 octets, chacun de 0x21 à 0x7E, échappée entre guillemets ; sinon un substitut qui ne nomme que la longueur ; la cause d'une connexion échouée n'est dite que par une classe d'une liste close tirée du type de l'erreur ; la cause typée reste accessible au programme mais son texte n'est jamais écrit ni montré | §8.4.4 |
| La trame `error` finissait l'échange sur une constante unique : le journal ne distinguait pas « crowded » (un troisième côté rapporté sur la plaque, le cas qui demande un nouveau code) | une raison connue se reconnaît par égalité exacte, après décodage JSON, avec une liste close et se dit dans les mots d'inkwell, comme un rapport du serveur ; une raison qui n'est pas une chaîne est inconnue, le membre est ignoré sur toute autre trame, et sa valeur n'entre jamais dans un texte ni ne fonde une décision de sécurité | §8.4.4 |

Pas de modèle TLA+ ni Alloy (point 9) : deux règles sans état sur des chaînes (une borne de forme, une égalité
exacte), sans transition ; les mutants et les tests gelés (RDV4-1 à RDV4-8) sont le modèle exécutable, comme RDV2.
Compatibilité : aucun octet de protocole ne change ; seuls des textes d'erreur du client sont bornés ou précisés.

# Bloc MB2 : l'Ask d'un membre attend le verrou d'admission (2026-12-23, proposé)

Né de la relecture de la spécification de MB1 (« Open points » du plan
`docs/plans/2026-12-22-mb1-member-budget-test.md`) ; porte : `gates/MB2.toml` (à geler).

| Constat | Changement | Où |
|---|---|---|
| La phrase de remplacement d'IV-3 disait « Cela vaut pour Redeem », alors que l'hôte remplace aussi l'Ask d'un membre qui attend le verrou d'admission (`Host.ask` → `decide`, sans `addAsk` ; ADR 0046), et `Invitation.tla` n'appliquait `Supersedes` qu'à la branche Redeem (l'Ask d'un membre y était servi dans le pas qui le lit) | la phrase donne le critère (les requêtes d'un même appareil qui attendent le verrou d'admission : Redeem, Ask d'un membre décidé sans demander à personne par IV-2, Ask qu'une personne a accepté ; l'Ask d'un inconnu n'y entre qu'à l'accord), l'ouverture d'IV-3 et la machine à états de §8.2.5 nomment l'Ask d'un membre ; le modèle fait passer l'Ask d'un membre par le verrou (`Enqueue`, puis la branche IV-2 de `HostCommit`), avec l'invariant S13 (`SupersededSilent` : une requête remplacée n'est jamais décidée) et le mutant MI22 (`IV1MemberAskNoSupersede`) que S13 attrape | §8.2.1 ; `docs/protocol/tla/Invitation.tla` |

# Bloc FM1a5 : « Resynchroniser » lève la règle d'un dossier (2026-12-30, proposé)

Constat du 2026-12-30 (`docs/ux/2026-12-31-r1-owner-session-plan.md`) ; plan
`docs/plans/2026-12-30-fm1a5-folder-rule-resync.md` ; porte : `gates/FM1a5.toml` (gelée, gel du 2026-12-30).

| Constat | Changement | Où |
|---|---|---|
| Le bouton d'un fichier gardé privé par la règle de son dossier ne levait que la règle au nom du fichier, qui n'existe pas : le fichier restait privé, sans message, et un sous-dossier d'un dossier réglé se disait resynchronisé à tort | « Resynchroniser » retire toutes les règles de cet appareil qui couvrent le chemin, la sienne et celles des dossiers au-dessus ; une règle qui ne le couvre pas reste | FD-6 |

Pas de nouveau modèle : `FileDocs.tla` `Resync` lève déjà toute la règle `Rule(d, q)` ; aucun message entre pairs ne
change (la liste de fichiers et `OpLiftPreview` sont internes au pont).

# Bloc FM1c-1 : l'arrivée des fichiers se voit (2026-12-31, proposé)

Constat (N5, UX-FM1b-3, UX-FM1b6b-2) : Go compte les fichiers (`BlobStatus`) et attend `ConfirmBlobs`, rien dans la page
n'appelle ni l'un ni l'autre ; un fichier absent n'a aucune ligne et l'en-tête dit « Synchronisé » avant qu'il arrive.
Plan : `docs/plans/2026-12-31-fm1c-files-split.md`, FM1c-1 ; porte : `gates/FM1c-1.toml` (à geler).

| Constat | Changement | Où |
|---|---|---|
| L'affichage des états de BN-8 et de BN-9 était renvoyé à FM1c | règles AR-1 à AR-10 : état d'arrivée par chemin poussé par Go (au plus une fois par 250 ms), progression monotone, attente d'un détenteur dite, « Synchronisé » seulement sans fichier attendu, question du quota, fichier refusé dit (AR-10) | §4.10.2 ; design §4.16.1 |
| Une demande sans réponse n'avait aucun effet à l'écran, et un débit faible n'était pas borné | « en attente » après 30 s sans tranche vérifiée, le délai d'une demande : tenu dès 137 Kio/s à 4 tirages | design §4.16.1 (AR-4) |
| BN-9 listait la faute de taille dans le bandeau de FD-8 | elle est dite sur la ligne du fichier et dans la barre d'état (AR-10) | §4.10.2 (BN-9) |

Aucun message entre pairs ne change, aucun modèle : ni nouvel échange ni nouvel état de protocole (BN-8 inchangé).

# Bloc FM1c-2a1 : l'identité d'un fichier survit à un renommage (2026-12-31, proposé)

Constat (plan `docs/plans/2026-12-31-fm1c-files-split.md`, § 2, constats 8 et 9, décision D4) : l'identifiant d'un
fichier trouvé est une fonction de son chemin et de son contenu. Dès qu'un nœud est renommé, un fichier remis à son
ancien chemin avec les mêmes octets porte l'identifiant de ce nœud. Porte : `gates/FM1c-2a1.toml` (à geler).

| Constat | Changement | Où |
|---|---|---|
| Un fichier aux octets et à l'ancien chemin d'un nœud renommé n'est pas partagé, et le bandeau ne le dit pas : la revendication est attestée pour un nœud qui n'est pas le sien | un rang entre dans la dérivation : clé `salt` de la genèse d'un texte, forme `…/v2` d'un dossier ou d'un blob ; le rang 1 garde les octets d'aujourd'hui ; une seule fonction le cherche, bornée (257 ou 10 000 rangs, 10 s) | §4.10.3, FO-1 à FO-3 ; §4.10.1 (ED-1, FD-1) ; §4.10.2 (BN-2) |
| L'ouvrir le prend pour le nœud renommé, dont la copie est alors supprimée (constat 8) | l'adoption exige que le nœud soit à ce chemin, jamais la seule égalité des genèses ; elle n'a jamais lieu sous une vue ouverte | §4.10.3, FO-4 |
| Fermer un fichier non partagé que Go n'a pas pu prendre remplace sa copie stockée par un document vide : les frappes sont perdues | fermer une vue n'efface jamais une telle copie | §4.10.3, FO-4 |
| La page qui part écrit ses frappes au rang 1, donc parfois dans le fichier renommé | elle ne choisit plus aucun document : une copie de sûreté, dans l'enregistrement des retours au fichier et dans la session de l'onglet, rendue au fichier au démarrage suivant | §4.10.1 (FD-4, « Copie de sûreté ») ; §4.10.3, FO-3 |
| Un retour au fichier écrit sous un document partagé, ou sous une revendication en attente : la projection du document remplace ce qui vient d'être rendu, ou les frappes vont dans un autre fichier qui a pris le chemin | le retour d'un fichier partagé vise son document, nommé dans l'enregistrement, jamais un chemin ; il attend le droit d'y écrire ; la revendication est réglée d'abord | §4.10.1 (FD-4) |
| Une publication est dite « attestée », ou la marque d'une copie retirée, avant que G soit stocké : après un plantage, un autre nœud à ce chemin écrase le fichier, ou plus rien ne désigne le document et ses frappes sont perdues | G est stocké d'abord | §4.10.1 (FD-4) |
| Adoptée trop tôt ou deux fois : un fichier changé depuis le jugement, un second document pour un fichier déjà partagé, la copie suffixée du nœud laissée après un redémarrage ou un chemin refusé | jugé de nouveau, dans la file des réconciliations ; un seul document par fichier ; la copie suffixée est reprise, et le refus tombe | §4.10.3, FO-4 |
| Le dossier d'un nouveau nœud se cherche par son identifiant dérivé : après le renommage d'un dossier, un fichier trouvé à l'ancien chemin apparaissait dans le dossier renommé | le dossier se cherche par son chemin | §4.10.3, FO-5 |
| `PutBlob` range et revendique en une requête, sous le rang 1 : Go ne connaît pas G | deux requêtes, `StoreBlob` (32) puis `ClaimBlob` (33), qui nomme le nœud choisi par la webview ; `PutBlob` sans donnée est retiré | §4.10.3, FO-6 ; §4.10.2 (BN-3) |
| La reprise d'une revendication ne recalcule que le rang 1 : un fichier d'un autre rang, coupé par un plantage, serait dit « retiré du projet » | un texte est recherché rang par rang, un blob repris sous l'identifiant que sa revendication porte ; faute de temps, elle reste en attente, et le fichier est listé ; un fichier changé depuis est reconnu avant tout calcul | §4.10.3, FO-7 ; §4.10.1 (FD-4) |
| Entre le rang retenu et l'écriture du nœud, ou avant une reprise, G peut recevoir un nœud à cet identifiant, ailleurs ou au même chemin mais pour un autre fichier : la revendication était attestée pour lui | `id(r)` est jugé de nouveau juste avant l'écriture et à chaque reprise ; pris, la revendication se termine par une quatrième issue de `SettleClaim`, « pris » (octet 4), sans trace « retiré », et la recherche reprend | §4.10.3, FO-10 ; §4.10.1 (FD-4) ; §4.10.2 (BN-3) |
| Un fichier ouvert et pas encore partagé peut devenir le document d'un nœud renommé ailleurs : ce qu'elle tape part sous un autre nom, sans un mot | la vue suit le nœud, et un bandeau dit où est le texte | §4.10.3, FO-9 ; §4.10.1 (FD-4) |
| Un cycle de dossiers est coupé là où chaque parcours commence : un arbre différent par nœud (constat 9) | une seule coupe par cycle, au plus petit identifiant, comme ADR 0023 et `Tree.als` | §4.10.3, FO-8 |
| La webview ouvre un fichier par son chemin : un renommage reçu ferme la vue | `open(nodeId)` : la vue suit le nœud | §4.10.3, FO-9 |

Aucun message entre pairs ne change. Modèles : `Tree.als` (rangs, dossiers cherchés par chemin, suffixe aligné sur
ADR 0023), `FileDocs.tla` et `BlobArrival.tla` (revendications avec un rang, plantage à chaque étape, identifiant pris
à tout moment).

# Bloc FM1b-4k : taper pendant qu'un fichier refusé revient (2027-01-01, proposé)

Constat (trouvé en spécifiant FM1c-2a1) : quand une première modification finit sans nœud, son texte retourne au fichier
pendant que la vue reste sur l'ancien document. Note : `docs/plans/2027-01-01-fm1b-4k-late-keystrokes.md` ; porte :
`gates/FM1b-4k.toml` (à geler).

| Constat | Changement | Où |
|---|---|---|
| Ce qui est tapé entre la dernière lecture du document et la fermeture de la vue n'est dans aucun fichier ; un écrivain hostile choisit le moment en prenant la clé (FO-10) | la vue quitte le document dans l'appel qui le lit pour la dernière fois, et garde le texte en attente ; une seule règle pour toutes les fins, qui vise la vue **tenant** le document, montrée ou non ; un repère porte le numéro de son document et est refusé dans un autre | §4.10.1 (FD-4, « Quitter le document ») ; §4.10.3, FO-10 et « Sécurité » |
| Un lecteur dont le texte attend le droit d'écrire n'en sait rien | un bandeau par fichier le dit, tant que G place ce document et jusqu'à ce que le texte y soit ; fichier retiré : rien avant FM1c-6a ; fichier pas encore partagé : FM1b-4m | §4.10.1 (FD-4, « Attente ») |
| Taper dans un fichier aux octets d'un fichier retiré écrivait dans le document du nœud retiré, toujours admis et que plus aucun nœud n'écrit sur le disque | une seule recherche, pour un fichier ouvert et pour le nœud d'ici pas encore chargé, passe les rangs retirés : ce qu'elle tape fait un nouveau fichier, ou va dans celui qu'un autre a déjà remis ; la découverte ne change pas | §4.10.3, FO-2 et FO-4 |

Aucun message entre pairs, aucune opération du pont et aucun format stocké ne change. Modèle : `FileDocs.tla`, frappe
pendant le retour (configurations `FileDocsReturn`, `FileDocsReturnCrash` et `FileDocsReturnRemovedCrash`).

# Bloc FM1b-4m1 : un geste ou un droit qui change, sur un fichier ouvert (2027-01-01, proposé)

Constat : revue et parcours de FM1b-4k. Note : `docs/plans/2027-01-01-fm1b-4m1-open-file-gestures.md` ; porte :
`gates/FM1b-4m1.toml` (à geler).

| Constat | Changement | Où |
|---|---|---|
| Un droit d'écrire retiré puis rendu : ce qui a été refusé entre-temps n'arrive plus avant un redémarrage | au retour du droit, chaque membre oublie ses refus et redémarre sa session avec les pairs dont il a refusé une modification, même de mémoire ; l'appareil concerné atteste de nouveau ses têtes et redémarre ses sessions s'il a modifié sans en avoir le droit | §5.5 (règle L) ; §9.4, « Droit rendu » |
| Une première modification dont le droit part avant la publication ne part plus, et rien ne le dit | le bandeau d'attente la couvre ; elle est publiée au retour du droit | §4.10.1 (FD-4, « Attente ») |
| « Prendre la leur » : un arrêt entre le déplacement et le retour du texte fusionne ses frappes privées dans le fichier partagé de l'autre | le texte retourne dans son fichier avant le déplacement ; pas de déplacement tant qu'une vue a été lue sur d'autres octets que ceux du fichier | §4.10.1 (bandeau d'ED-14) |
| Un texte gardé (retour, copie de sûreté, copie marquée) nomme un chemin ; si son fichier l'a quitté et qu'un autre est partagé là, ses frappes privées y partent | un document au chemin n'est son fichier que s'il y a été fondé sur ces octets ou par cet appareil ; sinon le texte va au fichier mis de côté, ou attend | §4.10.1 (« À son fichier seul ») |
| Un fichier exclu ouvert avant que la page ait lu qu'il l'est reste modifiable sous un bandeau qui le dit non synchronisé, jusqu'à la première frappe | la lecture qui montre l'exclusion rend le texte à son fichier et rouvre la vue, en lecture seule | §4.10.1 (FD-6, « Une vue montre ce que son fichier est ») |
| « Prendre la leur » juste après une frappe ne fait rien et ne dit rien | les dernières frappes sont écrites d'abord ; un refus est dit sur le bandeau | §4.10.1 (bandeau d'ED-14) |

Aucun message entre pairs, aucune opération du pont et aucun format stocké ne change (un enregistrement gardé d'avant ce bloc est
jugé comme les autres, sur son chemin et son texte lu) : un pair d'avant ce bloc répond au
redémarrage comme à tout autre. Modèle : `CoverageHold.tla`, configuration `CoverageHoldRegain`, mutant
`CoverageHoldRegainNoRestart`.

# Bloc FM1c-4a : ce que la liste des membres dit à une décision (2027-01-01, proposé)

Constat (plan `docs/plans/2026-12-31-fm1c-files-split.md`, D1) : retirer un admin ferait tomber toutes ses décisions,
car aucune op émise ne dit ce que son auteur avait vu du journal, et les quatre questions de l'ADR 0030 n'existent pas.
Note : `docs/plans/2027-01-01-fm1c-4a-member-list-queries.md` ; porte : `gates/FM1c-4a.toml` (à geler).

| Constat | Changement | Où |
|---|---|---|
| `seen` existe dans l'op v3 et personne ne le remplit ; le §4.11.1 exigeait une liste « non vide », impossible sans décision | l'émetteur y met la frontière de son journal, pour tout `kind`, d'une seule source ; vide tant que le journal l'est ; au-delà de 64 têtes, d'abord celles qui couvrent les décisions du sujet | §4.2 (SV-1, SV-2) ; §4.11.1 |
| L'ADR 0030 nomme `AdminAt`, `EverAdmin`, `CutsOn` et `InPast` sans dire ce qu'elles répondent pour une op inconnue, en attente ou annulée | une réponse pour chaque cas ; une frontière se juge entière ou pas du tout | §4.2 (SV-3 à SV-7) |
| « admin dans la liste pliée sur `past(Members)` » laisserait un admin retiré décider par une clé promue dans une op antidatée | les ops debout sont celles de la liste entière | §4.2 (SV-5) |
| Demander pour chaque décision et chaque coupe si l'une a vu l'autre coûte un million de questions sur une liste hostile | `CutsOn` reçoit la frontière de la décision et répond en un seul parcours | §4.2 (SV-6) |
| « aucune sortie de y » (ADR 0030, D1(b)) : la « sortie » du §4.9, ou tout départ ? | toute coupe de soi debout | §4.2 (SV-6) ; §4.4 renvoie à ces règles |

Aucun message entre pairs, aucun octet de l'op v3 et aucun format stocké ne change ; sans source, une op a exactement
les octets d'aujourd'hui. Modèle : `Decisions.als` (émetteur honnête, ancienneté, règle 4 entre deux coupes, mutants
`SeenEmpty`, `SubjectLast`, `FrontierAlone`, `VoidedCuts`). Vecteurs : `trustquery.json`.

# Blocs FM1c-4b1 à FM1c-4b3 : une décision signée, ce qu'elle dit d'un fichier (2027-01-02, proposé)

Constat (plan `docs/plans/2026-12-31-fm1c-files-split.md`, D1 et D2) : le §4.4 décrivait une décision à signature
classique, faite d'entrées de texte ; aucun code ne l'a jamais émise. Note :
`docs/plans/2027-01-02-fm1c-4b-signed-decisions.md`. Trois lots, l'un après l'autre : **4b1**, la décision et son
admission (PD-1 à PD-8, attente ; porte `gates/FM1c-4b1.toml`) ; **4b2**, ce que dit le journal et l'émission (PD-9 à
PD-14) ; **4b3**, les vecteurs partagés et la référence TypeScript. Chaque règle du §4.4 nomme le sien.

| Constat | Changement | Où |
|---|---|---|
| Signature Ed25519 seule, alors qu'un objet neuf naît hybride | `sigalg` au deuxième octet, signature composite, clé liée à l'auteur dans le passé de `members` | §4.4 (PD-2, PD-6) ; §3.5 |
| 81 octets par fichier en texte : cinq dossiers de 10 000 fichiers épuisent un admin | identifiants de 16 octets, un geste et son total ; 292 fichiers par décision, 146 avec leurs demandes ; une seule forme | §4.4 (PD-1) ; §20.5 |
| Restaurer un dossier demandait de tout renommer, et ramenait ce qu'un geste plus ancien avait supprimé | `restore` nomme un geste : ce qu'il a mis à la corbeille, arrivé ou non, et rien d'autre ; une décision que l'auteur de la restauration savait morte n'y ajoute rien | §4.4 (PD-10) |
| Une valeur inconnue d'une version plus récente était malformée, et toutes les décisions suivantes perdues | un `kind` inconnu se garde et se relaie, sans effet, même quand son corps est hors forme pour qui le connaît | §4.4 (PD-3) ; §1.4.2 |
| « 1024 par auteur » compté à l'arrivée sépare les journaux si un auteur signe deux chaînes | compté dans le passé de la décision | §4.4 (PD-8) ; §6.1 ; §16.1 |
| « ≺-dernière en cas de conflit » contredisait l'ADR 0030 (le refus gagne) | les décisions qu'aucune autre n'a vue ; garder l'emporte | §4.4 (PD-11) |
| Une décision sur un dossier valait pour ce qu'il contient | aucun héritage | §4.4 (PD-11) ; ADR 0030 §3 |
| Rien ne disait quand refuser de signer | le geste est compté avant ; 992 suppressions par auteur, puis 32 refus ou restaurations ; seule une suppression que trop de refus concurrents empêcheraient n'est pas signée | §4.4 (PD-13, PD-14) |
| Aucun ordre des contrôles, et rien sur ce que coûte une réponse : deux appareils pouvaient répondre différemment à la même décision | les contrôles ont un ordre, le scellement en dernier ; seule une décision malformée est une violation | §4.4 (Admission) |
| Les autres clés de texte du registre (`mode`, `main`, `quota`…) | elles gardent leur nom ; leur bloc leur donnera un `kind` | §20.5 |

Aucun projet n'a de journal : rien à migrer. Le transport, les débits par pair et le stockage sont à FM1c-5. Modèle :
`Decisions.als` (registre et geste ; mutants `LastWriterWins`, `NeverReplaced`, `AntedatedAccepted`, `RestoreByFolder`,
`RestoreSeenOnly`, `RestoreWidened`, `RestoreKnownDead`, `RestoreFallsWithIt`). Octets exacts d'une décision de chaque
forme : `protocol/policy/testdata/records.json` (4b1). Vecteurs : `policy.json`, régénéré (4b3).

# Bloc FM1b-4n1 : un fichier changé hors d'Inkwell n'égare aucun mot (2027-01-02, proposé)

Constat : parcours de FM1b-4m1 (`docs/ux/walkthrough-2027-01-01-fm1b4m1.md`, UX-FM1b4m1-1). Note :
`docs/plans/2027-01-02-fm1b-4n-outside-rename.md` ; porte : `gates/FM1b-4n1.toml`.

| Bloc | Constat | Changement | Où |
|---|---|---|---|
| n1 | Le fichier ouvert renommé ou supprimé hors de l'application laisse la place à `main.typ`, clavier compris : la suite de sa phrase part dans le document partagé | la vue reste sur son fichier : sur son document s'il est partagé, sinon en lecture seule, jugé à chaque regard | §4.10.3 (FO-9) ; design §5.7, GF-4 |
| n1 | Un retour au fichier recréait sous l'ancien nom un fichier qu'elle venait de renommer ou de supprimer | son texte attend ce fichier, jamais un autre du même nom, même partagé par cet appareil ; un bandeau le dit jusqu'à ce qu'il y retourne, qu'elle recrée le fichier ou qu'elle oublie ce texte | §4.10.1 (FD-4, « Fichier parti ») |

Aucun message entre pairs ne change, ni aucun format stocké de Go. Le serveur de fichiers local répond 404 d'un fichier
qui n'existe pas, 503 de toute autre erreur : une erreur n'est pas un départ.
