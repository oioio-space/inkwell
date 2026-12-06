# Modèles Alloy

Modèles structurels (relations, droits) vérifiés par Alloy 6.2 (`mise run alloy`, jar épinglé par
SHA-256, outil de développement jamais livré). Chaque `check` doit être sans contre-exemple, chaque
`run` satisfiable, et chaque **mutant** listé dans `scripts/alloy_check.py` doit faire tomber son
assertion (preuve que l'assertion contraint la règle).

| Modèle | Source | Propriétés vérifiées (portée 6) |
|---|---|---|
| `Decisions.als` | ADR 0030 §2 (A4, D1) | `NoEscalation` : une clé jamais promue admin ne fait tenir aucune décision ; `AntedatedStaysDead` : un admin retiré qui antidate reste mort ; `SeenByRevokerStands` : ce que le révocateur avait vu tient ; `RevocationEffective` : une coupe connue empêche toute nouvelle décision de la clé coupée ; `MutualCut` (exploration) : deux admins qui se coupent en même temps |
| `Registry.als` | ADR 0030 §2 (D2) | `RefusalWins` (gardé > corbeille > purgé) ; `FromFrontier` ; `LaterDecisionWins` : une décision qui a vu toutes les autres tranche seule ; `PurgeNeverBeatsConcurrent` ; `ContestedMeansDisagreement` ; `ConcurrentKeepAndPurge` (exploration) |
| `DirectUpgradeRoles.als` | HP1 plan §3.4, rule H-3 (who initiates DCUtR) | scope 3 circuits, 4-bit Int: `SomeEligibleAccepted`, for every circuit set and every `NewStream` pick with equal stream counts at both ends, some eligible side's stream is accepted (mutants: « lower PeerID only », pick the oldest, no handshake delay); `PunchNeedsInbound` (mutant: the outbound side punches); `AcceptedIsEligible`, the rule never forbids a side that would succeed (mutant: lower only); `CrossedWithoutSameCounts`, `BothAccepted` (explorations) |
| `KeyBinding.als` | ADR 0048 ; spec §4.11.3 (R-0, K-1, K-2, clé liée sur les admissions debout), bloc PQ1c | portée 5, adversaire quantique facultatif, admins qui peuvent inscrire n'importe quelle clé, retraits : `NoImpersonation` (mutants « K-1 retiré », ancre `and (o not in Genesis implies one boundIn[o.past, o.author] and o.signedPQ = boundIn[o.past, o.author])  -- K-1`, et « R-0 retiré ») ; `NoClassical` (mutant « R-0 retiré », ancre `    and (no o.signedPQ implies some none)                                  -- R-0: no classical path (v1/v2 refused)`) ; `OneKeyPerDevice` (mutant « K-2 retiré », ancre `      and (o in Add implies no boundIn[o.past, o.subject] - o.carried))))  -- K-2`) ; `RemovedAdminBindsNothing` (mutant « clé liée sur toutes les admissions stockées », ancre `  {a: Admission & s \| a.subject = k and stands[a, s]`) ; explorations `MisboundKeySigns`, `ConflictRefused`, `ReadmittedWithNewKey`, `HonestFlow` |
| `Tree.als` | ADR 0023, matérialisation ; ED1 (plan 2026-12-03, ED-1, ED-14) | sur tout index, même hostile : `OneParent`, `Acyclic`, `Rooted`, `UniqueVisibleNames` (homonymes renommés), `NoNeedlessMove` ; `TwoCyclesAndHomonyms` (exploration). ED1 : `OneNodePerFile`, un même couple (chemin, contenu) donne un seul nœud (mutant : un acteur de genèse par appareil) ; `DistinctFilesDistinctPaths`, des couples distincts gardent des chemins visibles distincts (mutants : suffixe au seul nom du membre, comme l'écrit ADR 0023 ; aucun suffixe) ; `TwoSuffixedByOneMember` (exploration) |

Abstraction : le pli de la liste de membres (ADR 0017) est réduit à « promu et non coupé à la
frontière » ; il est vérifié ailleurs (vecteurs `fold.json`). Ce modèle vérifie l'interaction entre
décisions et révocations concurrentes. À venir : suppression sur accord (ADR 0023) et liaison modèle ↔ code (vecteurs tirés des instances
Alloy, rejoués par les implémentations Go et TypeScript de l'arborescence et du registre).
