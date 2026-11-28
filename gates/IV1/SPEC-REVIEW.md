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
