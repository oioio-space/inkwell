# Principes d'ingénierie — moderne, modulaire, performant, sécurisé

**Règle du projet, non négociable.** Chaque principe ci-dessous a une **preuve** : un gate,
un test ou une revue. Un principe sans preuve n'est qu'un vœu. Une exception exige une ADR.

## 0. Béton armé, pour toute l'application (2026-11-09)

**Le but** (demande de l'utilisatrice) : que tout soit reproductible par d'autres, très clair et très performant, et
qu'on découvre les problèmes *avant* de les coder, jamais par des correctifs hasardeux. Cette section dit **ce
qu'une fonction, un mécanisme ou un écran doit avoir** pour être accepté. Elle ne redit pas les règles qui vivent
ailleurs ; elle y renvoie :

| Ce qu'il faut | Où c'est appliqué (source unique) |
|---|---|
| Un comportement écrit et sans ambiguïté avant le code (table de décision, machine à états ou règle normative, cas limites compris), puis une porte figée | `CLAUDE.md`, définition de « fini », étape 1 |
| Un modèle formel avec mutants dès qu'il y a un état, de la concurrence ou un parcours à plus de trois états | même étape ; pour l'interface : § 5 (UF-3) ; pour le protocole : `docs/protocol/README.md`, point 9 |
| Des entrées bornées, chaque valeur hors plage traitée, chaque erreur dite avec une action | § 4 (octets venus d'un pair) ; `docs/ux-principles.md`, règle 5 |
| Des tests qui prouvent la règle, pas la couverture | `CLAUDE.md`, étapes 2 et 5 (TDD, mutation) |
| Des budgets de performance chiffrés avant le code, puis mesurés | § 3 ; `CLAUDE.md`, « Performance mesurée » |
| Sécurité et confidentialité pensées pour chaque fonction | § 4 ; agent `security-auditor` |
| Ce qui arrive est observable : événements, santé visible, mesures et état de débogage par module | W44, `docs/plans/2026-11-09-diagnostics.md` ; W86, `docs/plans/2026-11-24-obs1-observability.md` (OBS1) |
| Le texte suffit pour que quelqu'un d'autre le refasse (liste vide de « ce qu'il faudrait deviner ») | pour le protocole : `docs/protocol/README.md`, point 10 ; pour le reste : la relecture du plan à l'étape 1 |
| Quand ça devient difficile : on s'arrête, on reformalise, jamais de rustine | `CLAUDE.md`, « Discipline de modification » |

Ce qui existe déjà est audité au regard de ce tableau : le protocole (bloc PA), puis le reste de l'application,
écran par écran et paquet par paquet (bloc AA).

**Proportion (décision du 2026-11-09).** Le tableau s'applique selon le risque, choisi au début du bloc et écrit
dans sa porte :

- **léger** (documentation, petit outillage sans état) : relecture, vérifications rapides ;
- **standard** (fonction sans état complexe) : table de décision, tests nommés, walkthrough si l'interface change ;
- **complet** (état, concurrence, protocole, sécurité, données venues d'un pair) : tout le tableau, modèle formel avec
  mutants et relecture indépendante (une autre famille de modèles quand elle est disponible).

Les relectures indépendantes sont faites par des agents neufs, jamais par l'utilisatrice ; elle décide (ADR, choix
de portée) et teste l'usage lors d'une courte séance devant l'application.

Le niveau « complet » est réservé à une liste fermée : protocole et état entre pairs, confiance et admission, frontière du bac à sable, octets venus d'un pair, et trois acteurs concurrents ou plus sur un état durable partagé — ce qui comprend toute écriture automatique faite par l'application sur plusieurs appareils dans un document partagé (correction, fusion, rattachement), même entre deux personnes (règle de l'utilisatrice, 2026-12-03, après X04b) ; toute autre exception nomme l'invariant et une défaillance concrète, revue avant le gel. En cas de doute : « standard » plus une revue du plan (méthode v2, `docs/plans/2026-11-12-method-v2.md`, règle 4, avec ses plafonds de taille de plan et de durée de porte).

**Bien faire du premier coup (décision du 2026-11-10).** Ce n'est pas le nombre de relectures qui fait la qualité :
une relecture doit confirmer, pas découvrir. Avant toute relecture, l'auteur d'une spécification a :

1. parti du besoin de la personne (ce qu'elle voit et fait), avant toute précision technique ;
2. vérifié que chaque DOIT est réalisable sur la pile épinglée, en lisant le code des bibliothèques (versions de
   `go.mod`, `package.json`) ;
3. réimplémenté sa spécification à partir du seul texte, puis muté cette réimplémentation contre les vecteurs : toute
   règle dont le mutant survit reçoit un vecteur ;
4. fondé tout chiffre sur plusieurs graines, avec un intervalle de confiance.
5. donné à chaque exigence au moins un test qui passe par le vrai chemin de l'application (le vrai branchement, le vrai magasin, les vrais événements), jamais par un double du chemin testé ni par un appel direct à la fonction seule ; une attente d'absence se prouve sur un signal explicite, jamais sur un silence chronométré (règle de l'utilisatrice, 2026-12-03 : X04 n'a jamais tourné dans l'application alors que son test passait ; audit de l'existant : bloc WIRE1).
6. vérifié la cohérence avec toute l'application — ce qui est fait ET ce qui est prévu (blocs de la liste ordonnée de `PROGRESS.md`, plan UX1, `docs/architecture/`, ADR acceptées ou proposées) —, pas seulement avec le bloc : une conception nouvelle nomme les fonctions à venir qu'elle touche et montre qu'elle ne les contredit pas ni ne les rend plus difficiles ; un même concept (document partagé, auteur, écriture, attente, fichier, droit, signal) a une seule mise en œuvre et un seul vocabulaire partout ; un doublon, un cas spécial ou une règle contradictoire trouvés ailleurs sont soit corrigés dans le bloc quand ils en sont la cause, soit inscrits dans un bloc de cohérence (COH…) de `PROGRESS.md`, jamais laissés ; la référence est la carte de `docs/architecture/coherence.md` §7 (chaque notion, son seul responsable) : un plan de bloc commence par sa place sur la carte (notions touchées et leur responsable), et une notion nouvelle ou un changement de responsable modifie d'abord la carte ; le `/simplify` de chaque bloc le vérifie sur le diff et ses voisins (règle de l'utilisatrice, 2026-12-03 : « toujours cohérent avec l'ensemble et dans TOUTE l'application » ; audit de l'existant : bloc COH1 ; carte d'ensemble exigée avant toute fusion, 2026-12-03 20:03).

## 1. Moderne

| Règle | Preuve |
|---|---|
| Dernière version mineure de Go avec correctifs de sécurité ; idiomes récents (`min`/`max`, `range` sur entiers, itérateurs, `errors.Join`, `slog`, `testing/synctest`) | `mise.toml` épinglé ; skill `use-modern-go` ; `go fix` (modernizers) sans diff |
| API standard avant dépendance : `os.Root`, `crypto/*`, `log/slog`, `net/http`, `embed` | revue ; toute nouvelle dépendance justifiée dans la PR |
| Frontend TypeScript `strict`, ES modules, Vite ; aucune dépendance non maintenue | `tsc --noEmit`, lint frontend en CI (étape 1) |
| Docs des briques lues à jour, jamais de mémoire | skill `inkwell-stack`, règle research-first |

## 2. Modulaire

| Règle | Preuve |
|---|---|
| Un paquet = un rôle, sous `internal/` ; API exportée minimale et documentée | revue GoDoc (pre-commit) |
| Interfaces **petites, définies chez le consommateur** ; on accepte des interfaces, on renvoie des structs | revue ; assertion de conformité `var _ I = (*T)(nil)` |
| Dépendances orientées vers le cœur : `transport`, `trust`, `identity` n'importent rien d'applicatif ; seul `internal/app` câble tout | test d'architecture (`go list -deps`) en CI dès l'étape 1 |
| Aucune variable globale mutable, aucun `init()` à effet de bord ; injection explicite par constructeur | lint + revue |
| Chaque couche remplaçable derrière une interface (Transport, stockage, sidecar, pont) | une implémentation de test par interface (`memnet`, magasin en mémoire…) |

## 3. Performant

| Règle | Preuve |
|---|---|
| Une régression de performance se juge par comparaison appariée, entrelacée et aléatoire à la référence validée (merge-base), borne exacte unilatérale ; un budget absolu se certifie par statistique d'ordre ; une erreur d'environnement rend la mesure invalide et rejouée, jamais réussie ni régressée (ADR 0038) | bloc PB : `scripts/perf/paired.py`, `pbmodel_test.py`, porte `gates/PB.toml` |
| Mesurer avant d'optimiser ; toute optimisation est prouvée par `benchstat` (`-count ≥ 10`) | `mise run bench:compare` ; paquets listés dans `HOT_PATHS:` (CLAUDE.md) |
| Budgets explicites : frappe → affichage distant < 100 ms en LAN ; aperçu Typst < 300 ms après la dernière frappe ; démarrage jusqu'à un éditeur utilisable : médiane ≤ 350 ms et p95 ≤ 400 ms (décision de l'utilisatrice du 2026-11-11, ADR 0038 point 4 ; seule place de ce budget, resserré par ST1) ; document de 50 000 opérations ouvert < 2 s | tests de charge et e2e (étapes 1, 3, 5) |
| Pas d'allocation dans les boucles chaudes (relais d'updates, hachage de blobs) ; flux plutôt que `ReadAll` | `-benchmem` ; revue |
| Concurrence bornée : chaque goroutine a une condition de sortie et un propriétaire ; `context` partout | skill `goroutine-leak-check` ; `go test -race` |
| PGO (`default.pgo`) sur le binaire une fois un profil réel disponible | étape 6 |

## 4. Sécurisé (sécurité par défaut)

| Règle | Preuve |
|---|---|
| **Tout octet venu d'un pair est hostile** : taille bornée, décodage strict, signature et rôle vérifiés **avant** usage | fuzz natif de chaque décodeur (`go test -fuzz`) ; tests de rejet |
| **Frontière de confiance (règle de l'utilisatrice, 2026-11-14, W64)** : inkwell reste un éditeur de texte et ne protège pas tout. L'adversaire est un **pair** (réseau, invitation, octets reçus, contenu reçu puis compilé) ; les fichiers déjà présents sur la machine (dossier du projet, profil) sont ceux de la personne : qui peut les lire, les écrire, les copier ou les remplacer relève d'elle et de son système d'exploitation. Aucune défense contre un dossier local fabriqué, substitué ou rejoué ; on garde la robustesse (jamais de plantage ni de perte silencieuse sur un fichier abîmé) et des messages clairs | revue : un constat qui suppose un attaquant ayant déjà accès en écriture aux fichiers locaux est classé hors périmètre, avec renvoi à cette ligne (ADR 0043) |
| E/S fichier du projet uniquement via **`os.Root`** (anti-traversée `..` / liens) ; `--root` pour typst et tinymist | revue ; test d'évasion par lien symbolique |
| Crypto standard uniquement (`crypto/ed25519`, `crypto/rand`, TLS 1.3 de libp2p) ; comparaisons de secrets en temps constant | `gosec` (gate pre-commit) |
| Serveurs locaux : `127.0.0.1`, port éphémère, jeton aléatoire, jamais logué | revue ; test d'accès sans jeton → refus |
| Webview : CSP stricte (`default-src 'self'`, styles par **nonce par lancement** — `internal/app/csp.go` + `EditorView.cspNonce`, jamais `'unsafe-inline'` en production ; seul `'wasm-unsafe-eval'` pour Automerge), aucun contenu distant, aucun `eval` ; chaque message du pont validé et typé côté Go | test du pont ; inspiration [checklist sécurité Electron](https://www.electronjs.org/docs/latest/tutorial/security) |
| Sidecars : hachage SHA-256 vérifié avant chaque lancement, timeouts, mort avec le parent | test d'altération du binaire → refus |
| Moindre privilège : fichiers `0o600`/`0o700`, aucune élévation, aucune donnée de document dans les logs ou rapports de bug | revue ; `gosec` |
| Chaque partie du protocole est publique, complète et réutilisable par d'autres (les dix points de `docs/protocol/README.md`) | vecteurs en fichiers de données, décodeur fuzzé, modèle formel avec mutants, liste vide de « ce qu'il faudrait deviner » ; audit des parties existantes (bloc PA) |
| Chaîne d'approvisionnement : versions exactes, `govulncheck`, SBOM + `grype`, `gitleaks`, Dependabot sans auto-merge | gates `mise run ci` (ADR 0008) |

Bornes d'horloge des tests : table `testdata/clock-bounds.json`, plan `docs/plans/2026-12-22-tb1-clock-bounds.md` (témoin).

## 5. Interface (W39, W40, 2026-11-09)

| Règle | Preuve |
|---|---|
| Ce que l'interface affiche comme vrai (« Synchronisé », rôles, états) suit un modèle d'état formel | modèle TLA+ et test fast-check à modèle, mutants (`docs/plans/2026-11-09-ui-formal.md`, bloc SI1) |
| Accessibilité WCAG 2.2 AA dans **chaque** spec Playwright, dialogues et popovers compris (UF-1) | fixture axe-core commune ; violation semée ⇒ rouge (bloc UX1, UX1-0 ; reprise de UF1 le 2026-11-24) |
| Ce qui doit être cliquable l'est : chaque élément interactif visible est la cible de son centre (UF-2) | invariant `elementFromPoint` dans la fixture ; mutant de recouvrement attrapé (bloc UX1, UX1-0 ; reprise de UF1 le 2026-11-24) |
| Un parcours de plus de trois états est une machine XState v5, ses tests Playwright en sont générés (UF-3) | `xstate/graph` chemins les plus courts, assertions par état, mutant par machine (blocs UF2…) |
| Composants Adwaita, jetons sémantiques seuls, aucune valeur brute (UF-4) | lint dans `fe:check` ; couleur brute semée ⇒ rouge (bloc UX1, UX1-C ; reprise de UF1 le 2026-11-24) |
| Effort borné pour les cinq tâches (créer, partager, relire, présenter, exporter) (UF-5) | comptes d'opérateurs et temps KLM par tâche, budgets figés ; étape ajoutée ⇒ rouge (bloc UF2) |
| Simple à voir, rien d'inaccessible : budget de commandes visibles par vue ; chaque commande dans la palette et à deux pas au plus d'un menu (UF-6) | énumération du registre de commandes |
| Annuler plutôt que confirmer (UF-7) | toute transition destructive d'une machine a son « Annuler » |
| L'apparence ne dérive pas, et **un design décidé est tenu ensuite** (UF-8 ; règle de l'utilisatrice, 2026-11-14, W66) : chaque design qu'elle a retenu a sa référence versionnée dans `docs/design/reference/` (maquette, mesures chiffrées, remarques) ; un bloc d'interface part de cette référence et ne s'en écarte que par une décision consignée | captures de référence par vue, clair et sombre (bloc UF1) ; invariants mesurés tirés de la référence (hauteurs, libellés sur une ligne, présence et ordre des commandes) dans les tests du bloc ; le parcours `ux-walkthrough` compare ses captures à la référence et nomme tout écart ; UF-4 interdit les valeurs brutes |
| Tout geste qui lance une action a un retour visible en moins de 100 ms (UF-9) | invariant de la fixture ; mutant de toast retardé attrapé |
| Chaque mode d'un parcours a son propre arbre d'accessibilité ; chaque vue a son instantané ARIA (UF-10, UF-11) | `toMatchAriaSnapshot` par état ; bouton renommé ⇒ rouge |
| Chaque widget suit le contrat clavier de l'APG WAI-ARIA (UF-12) | tests générés par type de widget ; Échap cassé ⇒ rouge |
| Chaque élément a sa fiche d'inspection, et aucune ne manque ni ne survit à son élément ; chaque `data-el` littéral est vu à l'exécution ou dit pourquoi EL-1 (UF-13) | contrôle 8 « ui-elements » de `scripts/inventory.py` dans `pregate`, moitié d'exécution dans les specs ; fiche manquante semée ⇒ rouge (UX1-0a, plan `docs/plans/2026-11-29-ux10-harness.md`, H-5, H-6) |
| Une commande, un contrôle visible par état ; un fait, une seule place EL-2 (UF-14) | `elements.spec.ts` : doublon de `data-cmd` ou de `data-state-of` semé ⇒ rouge (UX1-0c) |
| Le nom accessible commence par le libellé visible ; une commande garde son nom, son icône et son raccourci sur une surface EL-3 (UF-15) | `elements.spec.ts` (le libellé dans le nom : UX1-0a, H-9 ; l'identité sur la surface : UX1-0c) |
| Géométrie : proximité, alignement, largeurs égales, mesure de lecture, et sous les pseudo-langues : ni texte coupé, ni chevauchement, ni débordement à 640 px, ni texte codé en dur EL-4 (UF-16) | `elements.spec.ts` (UX1-0c ; « clipped », « overlap », « overflow », « unmarked » sous PL-1…PL-3 et RS-* : UX1-0b) |
| Budgets par vue : une action suggérée ou destructive au plus, trois tailles de texte, menus de 3 à 12 entrées EL-5 (UF-17) | `elements.spec.ts` et test unitaire du registre (UX1-0c) |
| Pas de popover dans un popover, de dialogue sur un dialogue, ni de dialogue ouvert plus d'une seconde après la dernière saisie EL-6 (UF-18) | sonde de l'hôte des surcouches, dans chaque spec par la fixture commune (UX1-0c) |
| Lints de source : mots bannis, champ sans libellé, bouton icône hors barre ou hors liste universelle, couleur hors de son rôle EL-7 (UF-19) | `fe:check` (UX1-0c) |
| Stabilité : pas de saut de mise en page au redimensionnement ni au passage du curseur ; ce qui paraît au survol paraît au focus EL-8 (UF-20) | `elements.spec.ts`, `PerformanceObserver('layout-shift')` (UX1-0c) |
| Même fonction, même identité partout : libellé, icône, raccourci et infobulle tirés du registre EL-9 (UF-21) | `elements.spec.ts`, `fe:check` (UX1-0c) |
| Un concept, un mot, dans toutes les chaînes des catalogues EL-10 (UF-22) | `fe:check`, `docs/ux/vocabulary.toml` (UX1-0c) |
| Un rôle, un composant EL-11 (UF-23) | `fe:check` et `elements.spec.ts`, `docs/ux/components.toml` (UX1-0c) |
| Une seule échelle : chaque valeur calculée vient des jetons, un même rôle a les mêmes valeurs partout EL-12 (UF-24) | `elements.spec.ts` (UX1-0c) |
| Une même grammaire d'écran : régions aux mêmes places sur chaque écran principal EL-13 (UF-25) | `elements.spec.ts`, avec la moitié mesurée des gardes G2 et G3 de W65 (UX1-0c) |
| Chaque surface relue à côté de ses voisines, clair et sombre EL-14 (UF-26) | planche de captures de `elements.spec.ts`, verdict `coherence` exigé par EL-1 (UX1-0c) |
| Chaque élément de chaque état est mesuré, clair et sombre, à 1280 et 640 px : contraste sur les pixels (1.4.3, 1.4.11), cible A-7, nom et libellé dans le nom, focus visible (anneau de 2 px à 3:1, non masqué), axe-core WCAG 2.2 AA et `elementFromPoint` (UF-27) | `elements.spec.ts` et `harness.spec.ts` : chaque défaut semé S1…S19 ⇒ rouge, mutants UA1…UA15 ; les constats acceptés dans `docs/ux/elements/findings.json`, liste fermée qui ne fait que rétrécir (UX1-0a, plan `docs/plans/2026-11-29-ux10-harness.md`, H-7…H-12) |
| L'utilisabilité se mesure, ne se prouve pas | skill `ux-walkthrough` (agent `ux-tester`), captures clair et sombre ; en personne à chaque version : SEQ par tâche, SUS et UEQ-S (jamais bloquant en CI) |

## Sources

[Go security best practices](https://go.dev/security/best-practices) ·
[os.Root (Go blog)](https://go.dev/blog/osroot) ·
[Electron security checklist](https://www.electronjs.org/docs/latest/tutorial/security) ·
[Go Code Review Comments — interfaces](https://go.dev/wiki/CodeReviewComments#interfaces)
