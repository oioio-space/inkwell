# inkwell — consignes du projet

État courant, reste et suite : `PROGRESS.md` (seul état courant) ; place de chaque information : `docs/README.md` (une
seule par information, tenue à jour). Outillage par **mise** : tout se lance par `mise run …`. Les autres IA (Codex,
Gemini, opencode) entrent par `AGENTS.md` (carte en anglais qui renvoie ici sans recopier les règles ; `GEMINI.md` y
renvoie). Garde-fous automatiques :
- hooks git (`.githooks/pre-commit`) : nettoyage → secrets (gitleaks) → vulnérabilités (gosec, govulncheck) → Biome
  des fichiers frontend indexés (`fe:check:staged`) → style Go → **attestation `/simplify`** (marqueur
  `$GIT_DIR/claude-simplify-ok`, lié au diff indexé exact ; « fini », étape 3) ; `--no-verify` en urgence seulement ;
- hooks Claude (`.claude/settings.json`) : `pre-commit-simplify.sh` (bloque le commit sans revue attestée),
  `heavy-guard.sh` (« Mémoire »), `route-guard.sh` (un sous-agent sans modèle explicite ou un worker Orca sans
  `--model` et `--effort` est refusé ; opencode, dont Orca ne règle pas l'effort, `--model` seul ; « Routage des
  modèles »), `long-task-monitor.sh` (« Tâches longues »),
  `gate-freeze.sh` (refuse de modifier une porte `gates/<bloc>.toml` commitée), `gate-intact.sh` (après chaque
  commande ou édition, une porte commitée doit rester égale à `HEAD`, quel que soit le moyen d'écriture),
  `post-edit-check.sh` (après chaque édition : gofmt et go vet pour un `.go`, Biome pour le frontend,
  `lint:claude-md` pour les fichiers IA ; tout problème revient aussitôt à Claude), `research-grounding.sh` (rappel
  research-first à l'écriture d'un plan ou d'une ADR) ;
- hooks Codex (`.codex/hooks.json`, lus dans l'arbre principal, aussi pour un worktree) : les mêmes gardes
  (`pre-commit-simplify.sh`, `heavy-guard.sh`, `gate-freeze.sh`, `gate-intact.sh`, `post-edit-check.sh`) appliquées
  aux workers Codex par `.codex/hooks/codex-guard.sh`.

## Commandes (toutes via mise)

```bash
mise run setup           # installe l'outillage et branche les hooks git
mise run test            # tests unitaires Go  | mise run test:watch (TDD)
mise run sidecar:fetch   # typst + tinymist (SHA-256 épinglés, à la construction) ; -- -target all
mise run lint            # golangci-lint v2    | mise run fmt
mise run cover:check     # porte de couverture (COVER_MIN=85)
mise run ci              # porte complète = ce que lance la CI (lint, tests, scans, formal, lint:env, test:py)
mise run bench:baseline  # puis modifier le code, puis : mise run bench:compare (benchstat)
mise run scan:code       # gosec + govulncheck | scan:secrets | scan:sbom (grype)
mise run clean           # supprime les artefacts régénérables
mise run mutate:go -- ./internal/trust   # mutation testing (gremlins), mémoire plafonnée
INKWELL_GOFLAGS=-exec=$PWD/scripts/memcap.sh mise run mutate:go -- ./internal/trust  # + plafond par test (INKWELL_AS_LIMIT)
mise run done -- <bloc>  # définition de « fini », dans l'ordre ; --skip-gate = boucle rapide
mise run gate -- <lot>   # porte figée gates/<lot>.toml ; mesure native : INKWELL_NATIVE_PERF_RUN=1, machine au repos
mise run gate -- --resume <lot>  # reprise sur le même candidat : critères finis réutilisés, échec gardé, mesure native relancée
mise run formal          # TLA+ (tla) + Alloy (alloy), mutants compris ; Java ≥ 17 (outil de dev)
mise run pregate         # contrôles rapides (≈ 20 s, sans test) avant toute porte, `done` ou push ; `scripts/qpush.sh` le lance d'abord
mise run lint:env        # toute variable lue est déclarée dans .env.reference
mise run lint:claude-md  # tout ce que cite ce fichier existe (tâches, chemins, agents, skills, hooks)
mise run test:py         # tests Python de l'outillage | mise run fe:check (Biome, svelte-check, Vitest)
cd protocol && ../scripts/heavy.sh go test ./...   # module imbriqué : `go test ./protocol/...` depuis la racine échoue
INKWELL_PROTOCOL_STEP=N  # étape de conformité imposée (défaut : conformance.CurrentStep, à relever à chaque étape)
```

## Architecture

Module `github.com/oioio-space/inkwell` : éditeur de bureau collaboratif Typst/Markdown **sans serveur** (Wails v3 +
CodeMirror 6 + Automerge + go-libp2p). Finalité : `docs/conception.pdf` ; feuille de route : `PROGRESS.md` (étapes
0→6, critère de sortie par étape). Détail : `docs/architecture.md` (paquets, dépendances), `docs/adr/` (à lire avant
de remettre une frontière en cause), `docs/glossary.md`, `docs/ux-principles.md`, `docs/open-questions.md`. Docs des
briques : skill `inkwell-stack` (Wails v3 `https://v3.wails.io/llms.txt`, Automerge `https://automerge.org/llms.txt`,
Go via le MCP gopls de `.mcp.json` : `go_workspace`, `go_package_api`, `go_diagnostics` après chaque édition).

**Règle : conception moderne, modulaire, performante et sécurisée, « en béton armé » partout.** Chaque principe a sa
preuve (porte, test, revue) dans `docs/engineering-principles.md` (§ 0 pour toute fonction), à lire avant de concevoir
ou de revoir quoi que ce soit ; une exception exige une ADR.

**Invariants — jamais violés sans nouvelle ADR :**
- Le CRDT vit dans la webview ; Go ne transporte que des **octets opaques** et n'importe jamais Automerge (ADR 0011) ;
  la convergence se teste en TypeScript.
- La synchronisation entre pairs passe par l'interface `Transport` de `internal/transport` ; seuls
  `internal/transport/p2p` et le module `protocol/libp2p` (étape 4 de l'ADR 0034) importent libp2p. Le rendez-vous
  d'invitation Wormhole est un canal séparé, limité à `internal/invite` (ADR 0032).
- Le protocole est spécifié publiquement dans `docs/protocol/` (ADR 0034), chaque partie selon les dix points de
  `docs/protocol/README.md`. Le module `protocol` (cœur pur, sans E/S) n'importe rien d'inkwell ; inkwell l'importe
  sans copie privée de ses codecs.
- Une source de vérité par chose : texte → Automerge, binaires → magasin BLAKE3, membres → liste signée, versions →
  go-git (projection).
- Tout octet venu d'un pair est vérifié (signature, rôle) et son décodeur est fuzzé.
- Pont webview ↔ Go = Streams Wails (aucun port local, ADR 0009). Autres serveurs locaux : `127.0.0.1`, port
  éphémère, jeton comparé en temps constant, jamais logué.
- Une instance par profil : verrou noyau par profil et transfert par socket local privé au même utilisateur, jamais
  la « single instance » de Wails ni un port (ADR 0037).
- Typst : jamais de téléchargement à l'exécution ; `typst` et `tinymist` épinglés (`internal/sidecar/manifest.json`),
  récupérés à la construction, embarqués, revérifiés (SHA-256) avant chaque lancement ; paquets `@preview` fournis ou
  dans `.typstdeps/` (ADR 0024).
- cgo est requis par Wails (Linux GTK4/WebKitGTK 6.0, macOS) ; builds natifs par OS en CI (ADR 0003).
- « pair » dans le code, « personne » dans l'UI ; zéro jargon dans l'interface (glossaire).
- Un paquet = un rôle, créé à l'étape qui en a besoin, jamais vide « pour plus tard ».

## Processus

**Par étape :** recherche en ligne (« Research-first ») → `superpowers:brainstorming` → plan dans `docs/plans/` →
chaque bloc selon la définition de « fini » → démontrer le critère de sortie.

**Méthode v2 (2026-11-12) :** source unique, détail et métriques : `docs/plans/2026-11-12-method-v2.md` (règles 1-16,
« When Codex is absent », « When Claude is absent ») ; résumé :
- **Travail en cours** (règle 1) : un bloc en implémentation, un candidat en vérification, un worktree par bloc ; un
  bloc est commité avant que le suivant commence.
- **Rigueur selon le risque**, choisie d'abord : « complet » (modèles avec mutants, acceptation statistique) pour la
  seule liste fermée (règle 4 ; `docs/engineering-principles.md` § 0), dont toute écriture automatique de
  l'application sur plusieurs appareils (2026-12-03) ; sinon « standard » (tests nommés, porte ≤ 45 min, plan
  ≤ 2 pages) ou « léger » (outillage, docs) ; un plafond dépassé fait redécouper, jamais retirer une preuve
  indispensable.
- **Revue d'une autre famille** (règle 3) sur la spécification et la porte **avant le gel**, puis sur le code après le
  smoke ; deux tours au plus, un constat majeur au troisième appelle une décision de conception, pas une rustine. Sans
  Codex (2026-11-24) : Gemini (`agy`), puis OpenRouter payant (≤ 0,50 $ par point de revue, d'ordinaire quelques
  centimes, seulement si les quotas d'abonnement sont épuisés et qu'un modèle gratuit ne convient pas ; méthode v2),
  qu'un bloc complet attend toujours ; standard et léger : relecture Opus à l'aveugle avec liste de contrôle, plus
  Gemini si son quota gratuit le permet.
- **Boucle** (règle 5) : interne en minutes (tests des paquets touchés et de leurs consommateurs, tests nommés du
  défaut, `mutants.py --check`, le mutant Go concerné), smoke de 20 à 30 min, puis la porte figée **une seule fois**
  sur le candidat final.
- **Aucune porte n'en lance une autre** (règle 6) : un `gate -- X` imbriqué devient une obligation différée inscrite
  dans `gates/deferred.jsonl`, close par une exécution de X à part ; `python3 scripts/gate.py --deferred` (audit
  hebdomadaire) échoue au-delà de 7 jours ; une obligation ouverte bloque la release.
- **Acceptation** (règle de l'utilisatrice, 2026-11-12) : critères propres de la porte, smoke et tests des paquets
  touchés, sur l'arbre exact ; les chaînes héritées tournent ensuite comme preuve.
- **Qualité des tests avant quantité** (règle 16) : chaque assertion à la couche la moins chère qui garde sa classe de
  défaut (règles : tests purs et vecteurs ; statistiques : simulation à graines multiples ; cycle de vie : intégration
  Go à temps contrôlé ; netsim réel : hypothèses d'environnement seulement) ; heures et nombre de tests sont des coûts, pas des
  preuves ; un test en temps réel qui échoue sous charge est refait sur un temps contrôlé.
- **Micro-benchmarks** indicatifs, sauf paquet dans les entrées du bloc et ralentissement reproduit en mesure appariée
  et entrelacée (règle 8) ; **outillage** sur gain démontré seulement (faux verdict mesuré, ou ≥ 2 h par semaine
  gagnées), ≤ 20 % des commits de la semaine (règle 12).

**Orca (décision de l'utilisatrice, 2026-12-07) :** blocs, agents et vérifications passent par Orca (Run par bloc,
workers, worktrees préparés par `orca.yaml`, automatisations à précondition), sans changer aucune règle de ce
fichier : correspondance et bilan dans `docs/plans/2026-12-07-orc1-orca-method.md`.

**Définition de « fini » d'un bloc (règle unique, quel que soit le modèle) :** bloc = lot, étape du protocole ou lot
d'outillage ; dans cet ordre, que `mise run done -- <bloc>` (`scripts/block_done.py`) vérifie (étapes 1 à 8) :
1. **Spécifier d'abord, en exécutable**, selon le niveau de rigueur : vecteurs (`protocol/vectors`), modèles TLA+
   (`docs/protocol/tla`) et Alloy (`docs/protocol/alloy`) avec mutants, tests à modèle ; puis la porte
   `gates/<bloc>.toml`, commitée **avant** le code et gelée une fois chaque commande lancée, rouge pour la bonne raison
   et capable de passer avec les vrais outils (où ils écrivent, ce qu'ils produisent). Méthode :
   `docs/plans/2026-11-08-spec-executable.md` ; gabarit : skill `new-gate` ; modèles : agent `formal-modeler` ;
   niveaux : `docs/engineering-principles.md` § 0.
2. **Implémenter** en TDD (`superpowers:test-driven-development`) jusqu'à ce que la porte passe, dans le worktree du
   bloc ; un agent délégué ne commite ni ne stashe jamais, et aucune de ses affirmations (« déjà cassé »,
   « instable ») n'est crue sans preuve rejouée (par exemple sur un arbre d'avant le changement).
3. **`/simplify`** sur tout le diff du bloc (réutilisation, simplification, efficacité, altitude), dans le respect des
   invariants, portes et exigences ; constats, appliqué et écarté dans `gates/<bloc>/SIMPLIFY.md` ; avant les
   vérifications, qui portent ainsi sur le code final. Listes de contrôle : skills `go-style-guide`, `vuln-guard`,
   `secret-guard`, `simplify`, `helper-ergonomics`. Le marqueur du hook pre-commit atteste cette revue : ne jamais
   l'armer sans l'avoir faite.
4. Vérifications rapides (lint, `fe:check`, `lint:env`, `lint:claude-md`), puis `mise run formal` (TLA+, Alloy,
   mutants), puis les tests (Go, frontend, `test:py`). Toute modification d'interface passe aussi par le skill
   `ux-walkthrough` (agent `ux-tester`) avant fusion et avant release ; toute fonction visible, par une courte séance
   avec l'utilisatrice devant l'application (SEQ consigné, R14). Seule testeuse (2026-11-24) : séances groupées par
   vague ; une séance en attente bloque R1, pas `main` (le bloc fusionne, sa séance est inscrite à la ligne R1 de
   `PROGRESS.md`).
5. **Mutation** (gremlins) des paquets `protocol/*` touchés : efficacité ≥ 95 %, ou survivants justifiés équivalents
   dans `SIMPLIFY.md` (« mutation <paquet> »). Un test nomme la règle de la spec qu'il prouve ; l'utilité se mesure à
   la mutation, pas à la couverture.
6. **Porte complète** (`mise run gate -- <bloc>`, mesure native comprise, portes imbriquées différées) en dernier, seule
   sur la machine, dès qu'elle est libre ; après un incident, `mise run gate -- --resume <bloc>` ne refait que les
   critères inachevés.
7. Documents : `PROGRESS.md` (liste courante unique) et `docs/exigences.md` à jour.
8. **Seule la session intégratrice commite** (la session Claude s'il y en a une ; sinon l'intégrateur nommé par
   « When Claude is absent » de la méthode v2, qui dit aussi qui relit et comment l'attestation `/simplify` est
   produite), après relecture du diff, sans lien de session dans le message ni dans une PR (ni ligne
   `Claude-Session:` ni URL de conversation ; règle de l'utilisatrice, 2026-10-31). Pousser après chaque bloc commité
   (hors mesure en cours) : le push relance `mise run ci` sur une copie propre, qui voit ce qu'un arbre chargé de
   blocs non commités masque (2026-11-12).

**Registre des exigences et points ouverts :**
- chaque demande de l'utilisatrice entre dans `docs/exigences.md` (date, où, état) dès son arrivée ; une ligne est
  stable (demande et date ne se réécrivent pas), seuls son « où » et son état suivent chaque fusion ;
- elle reçoit aussitôt **sa place dans le plan global** : un lot de `docs/architecture/coherence.md` §5 (et sa place
  dans la liste ordonnée de `PROGRESS.md`), rattaché à un écran ou un mécanisme existant, jamais une tâche isolée ni
  une « verrue » ;
- **tout point ouvert, où qu'il soit** (exigence non faite ; résiduel, report ou suite d'un `SIMPLIFY.md`, d'un
  `WITNESSES.md` ou d'un plan, marqué « → ID » ou « [ID] » ; test `fixme` ou sauté en attente ; ADR « proposed »
  depuis plus de 14 jours ; branche non fusionnée ; worktree non commité ; CI de `main` non verte ; obligation
  différée échue) porte l'identifiant d'un bloc de la liste ordonnée de `PROGRESS.md` (« Cap à long terme » ;
  branches et worktrees dans « Travaux en cours ») ; `mise run inventory` le vérifie (dans `pregate`),
  `mise run inventory -- --report` les liste ; raisons et seuils : `docs/plans/2026-11-17-inv1-inventory.md`.

**Cohérence de ce fichier (règle) :** toute modification de `CLAUDE.md` le garde cohérent :
- une règle vit à un seul endroit : compléter l'existante, jamais en écrire une seconde ;
- tout ce qui est cité existe (tâches, chemins, agents, skills, hooks) ; un chemin à venir porte son échéance
  « (étape N) » ; `mise run lint:claude-md` le vérifie et fait partie de `ci` ;
- tout ce qui est nouvellement écrit dans le projet (code, nouveaux docs, commits, rapports) est en anglais ; les docs
  existantes restent en français (sans traduction) et un ajout (ligne de `docs/exigences.md`, paragraphe) suit la
  langue du document ; les messages à l'utilisatrice sont en français ;
- retirer une règle : sa raison et la date restent en une ligne là où elle vivait, chacune de ses citations est
  retirée (`grep` sur le dépôt, puis `mise run lint:claude-md`), et la mémoire de l'intégratrice est mise à jour ;
- après la modification, relire le fichier entier pour les contradictions ; audit périodique avec
  `/claude-md-management:claude-md-improver`.

## Règles de travail

**Autonomie (règle, 2026-11-12, bornée le 2026-11-24) :**
- avancer sans s'arrêter et enchaîner aussitôt sur le bloc suivant, en préférant toujours le choix d'ingénierie
  pérenne à la vitesse, dans les orientations du projet (règle d'or, définition de « fini », invariants) ;
- trancher soi-même tous les choix, produit compris, hors la liste fermée ci-dessous, et consigner chacun dans
  `docs/autonomous-decisions.md` (date, choix, raison, alternatives ; seule place des choix tranchés seule, ceux de
  l'utilisatrice allant dans `docs/design/decisions-utilisatrice.md`) pour les lui présenter quand elle demande où on
  en est ; elle réoriente alors ;
- elle seule décide (liste fermée, 2026-11-24) : un acte irréversible ou public (étiquette publique, publication, push
  vers un dépôt extérieur au projet, texte envoyé en amont), une dépense au-delà des budgets déjà accordés (méthode
  v2), le retrait d'une garantie promise ; on le lui demande et on avance sur le reste.

**Research-first :** toute réponse technique non triviale se fonde sur des sources externes actuelles
(WebSearch/WebFetch pour l'état de l'art, GitHub via `scripts/ghx.sh` pour l'existant, docs officielles), **puis va
au-delà** : critiquer l'existant, chercher mieux, envisager du neuf ; comparer, recommander le meilleur (même peu
courant), citer. Toute décision technique nouvelle s'écrit avec ses sources dans `docs/plans/` ou `docs/adr/` (rappel
du hook `research-grounding.sh` ; la revue après le smoke vérifie qu'aucune décision du diff n'y manque). Elle vaut
aussi (2026-12-04) pour chaque correctif, une fois sa cause racine prouvée : chercher la solution reconnue et
l'existant (bibliothèque, motif, algorithme) avant d'écrire la sienne, et le message de commit dit ce qui a été retenu
ou écarté ; et pour l'outillage et la méthode : chercher ce qui fait gagner du temps sans retirer de preuve (par
exemple réutiliser un résultat de test dont l'empreinte des entrées n'a pas changé).

**Go moderne (règle) :** toujours la dernière version stable de Go (`go.mod` des deux modules et `mise.toml` alignés
sur https://go.dev/dl, montée à chaque version) et ses nouveautés quand elles vont avec le code. Le skill
`use-modern-go` a une section par version, tenue d'après `https://go.dev/doc/go1.N` à chaque montée ; `go fix ./...`
modernise et le linter `modernize` (`.golangci.yml`) refuse les idiomes dépassés.

**Discipline de modification (d'après andrej-karpathy-skills, MIT) :**
- énoncer ses hypothèses avant d'agir ; dans le doute, vérifier dans le code (ne demander que ce que la liste fermée
  d'« Autonomie » réserve à l'utilisatrice) ;
- modifications chirurgicales : chaque ligne changée se rattache à une exigence ou une porte, sans nettoyage
  opportuniste hors du périmètre (le `/simplify` porte sur le diff du lot) ; mais toujours cohérent avec toute
  l'application : un doublon ou un cas spécial trouvé ailleurs est corrigé s'il est la cause, sinon inscrit en bloc de
  cohérence (règle 6 de `docs/engineering-principles.md` § 0, décision de l'utilisatrice du 2026-12-03) ;
- critère de réussite vérifiable par une machine avant d'écrire du code (porte du lot, test) ;
- ne jamais affaiblir un test, un seuil ou un délai pour faire passer une porte ;
- **règle d'or** (2026-11-09, précisée les 2026-11-10 et 2026-11-22) : traiter chaque problème à la racine,
  clairement et simplement, une fois et bien ; quand il devient trop difficile ou que les correctifs s'enchaînent,
  s'arrêter, redéfinir, remettre à plat, reformaliser (spec, modèle, mutants, nouvelle porte), puis bien faire ;
  jamais de rustine. Sans exception : avant un correctif, nommer la cause racine avec sa preuve et dire pourquoi le
  correctif la supprime (dans le message de commit) ; faire taire un symptôme (option qui ignore l'erreur, nouvel
  essai, délai ou plafond relevé, test sauté ou assoupli) n'est pas un correctif ; quand des échecs se suivent,
  chercher d'abord leur cause commune.

**Cohérence de l'interface :** une fonctionnalité nouvelle s'intègre à l'existant, jamais en « verrue » :
- mêmes composants, jetons et motifs Adwaita (barre d'en-tête, panneaux à onglets, bannières, toasts, popovers), même
  vocabulaire, mêmes raccourcis ;
- place dans un panneau ou un menu existant avant d'en créer un ;
- revue de cohérence visuelle avant la fusion (règle K-3 de `docs/design/spec.md`, vérifiée par UF-26 de
  `docs/engineering-principles.md` §5, à écrire en UX1-0) ;
- règles de `docs/ux-principles.md` et leurs preuves exécutables (jetons Adwaita, accessibilité, cliquabilité, effort
  par tâche, parcours en machines à états) : `docs/engineering-principles.md` §5.

**Performance mesurée :** tout changement touchant la performance d'un paquet du chemin critique se prouve avec
benchstat, jamais au jugé (skill `go-benchmark`) : `mise run bench:baseline` → changement → `mise run bench:compare`
(`-count` ≥ 10, `-benchmem`) ; on ne le garde que sur un gain statistiquement significatif sans régression
d'allocations ni de débit. Ces paquets portent des tests `Benchmark…` et sont listés ci-dessous (lu par
`scripts/perf/regression.py` — garder le préfixe exact `HOT_PATHS:`) :

HOT_PATHS: internal/blob internal/transport/frame internal/transport/mux internal/app

**Tâches longues (règle) :** toute tâche de plus de 2 minutes ou en arrière-plan (`done`, `gate`, `ci`, tests
complets, mutation, fuzz, mesure native, agent) est **toujours surveillée**, jamais attendue à l'aveugle ni sondée à
coups de `sleep` ; le hook `long-task-monitor.sh` le rappelle à chaque lancement en arrière-plan :
- sortie dans un journal du scratchpad (`cmd > LOG 2>&1; echo "exit $?" >> LOG`) ;
- Monitor armé aussitôt avec `scripts/watch-log.sh LOG [secondes]`, réarmé à chaque expiration jusqu'à la fin : il
  remonte la progression (étapes, scores par paquet, compte de mutants), **toute** signature d'échec (ERROR, FAIL,
  panic, OOM, 137, expirations, mesure nulle), le silence prolongé (« stalled ») et la fin ;
- les scripts longs écrivent leur progression ligne à ligne, sans la retenir (`block_done.py` diffuse la sortie de
  gremlins) ; un code de sortie non nul est toujours rapporté, jamais avalé ;
- l'utilisatrice est tenue au courant **au fur et à mesure** (chaque étape, chaque résultat ; pendant une étape longue
  silencieuse, un point toutes les 5 minutes : ce qui tourne, depuis quand, dernier résultat) ; un échec est traité
  dès qu'il remonte ;
- ce qui peut durer plus que la session (porte complète, `done`) est lancé détaché
  (`setsid nohup bash -c "cmd > LOG 2>&1; echo \"exit \$?\" >> LOG" & disown`) ;
- un échantillonneur ou une surveillance s'arrête seul quand ce qu'il observe disparaît ; les processus restés actifs
  de la séance sont relevés à chaque point d'étape (2026-11-16) ;
- la vie d'une tâche se vérifie avec `rtk proxy pgrep -af …` (le filtre rtk peut masquer des processus) ; un journal
  silencieux ne prouve pas la mort ; jamais de seconde exécution dans le même arbre avant la mort prouvée de la
  première (2026-11-12).

**Mémoire (règle ; plantages globaux des 2026-10-26 et 2026-11-08) :** tout travail lourd (tests Go, Python et
frontend, couverture, bout en bout, netsim, mutation gremlins et Stryker) passe par `scripts/heavy.sh` :
- au plus 2 tâches lourdes à la fois, chacune dans son cgroup plafonné à 8 Go sans swap (un dépassement tue la tâche
  seule, pas la session) ;
- les tâches mise `test`, `test:ci`, `test:py`, `fe:check`, `cover`, `e2e*` et `mutate:go` l'appellent déjà ; toute
  autre commande de test, à la main ou par un agent, passe par `heavy.sh` (ou
  `systemd-run --user --scope -p MemoryMax=…`) avec un `timeout` ;
- le hook `heavy-guard.sh` refuse toute commande de test non plafonnée (Claude et ses sous-agents ; Codex et opencode
  y échappent, d'où les tâches mise plafonnées) ;
- au plus 4 agents en parallèle ; mutation limitée à 4 workers et à un paquet à la fois ;
- une mesure (perf native, netsim, porte complète) a la machine à elle : `scripts/heavy.sh --exclusive` prend tous les
  créneaux et attend une machine au repos ; aucun agent ne lance de travail lourd pendant une porte complète
  (2026-11-12) ; pas de placement `taskset` sur les cœurs P et E (méthode v2, « Removed or changed »).

## Routage des modèles et économie de tokens

**Règle :** pour chaque tâche (agent, sous-tâche, skill, revue, audit), le modèle le moins cher et l'effort le plus bas
qui gardent la qualité, choisis explicitement à chaque lancement (`model:` + `effort:`) ; chaque agent de
`.claude/agents/` fixe son niveau dans son en-tête. Ordre de coût (2026-12-07) : d'abord ce qui ne coûte rien de plus,
gratuit (OpenRouter `:free`, Gemini par clé, Groq) puis quota d'abonnement déjà payé (Codex, Grok, Gemini `agy`), en
worker Orca ; Claude ensuite, Opus réservé à l'orchestration, à la sécurité et aux relectures qui font foi ; OpenRouter
payant en dernier. Qualité constante : un modèle moins cher qui échoue à la porte ou à la relecture rend la tâche au
niveau au-dessus, jamais un critère assoupli.

| Tâche | Exécutant | Modèle / effort |
|-------|-----------|-----------------|
| Brouillons (message de commit, traduction i18n), tri de longs journaux | `scripts/llm.sh` (Groq → Cloudflare Workers AI → OpenRouter gratuit → OpenRouter payant ZDR ; traduction et rédaction : OpenRouter payant seul, ADR 0013 ; quotas : `mise run quotas`) ; texte mécanique seulement, jamais secret, sécurité, conception ni revue de code ; sortie 3 → Haiku | open-weight hébergé |
| Revue adverse avant commit, de spécification ou de porte avant le gel, relecture d'une spec de sécurité ou d'une ADR, débat de conception, second avis | worker Orca Codex (quota d'abonnement) ; quota épuisé : worker Orca Grok (`--agent grok`, abonnement, 2026-12-13) ou Gemini `agy -p … --output-format text` ; quota épuisé : `scripts/review-or.py` (appel unique sur un dossier préparé, bloc complet ou décision qui le touche seulement) ; jamais Opus seul pour un bloc complet | Gemini gratuit (une revue par diff final) ; OpenRouter ≤ 0,50 $ par point, un seul appel ciblé, seulement si nécessaire |
| Implémentation guidée par une porte, sans crédit | worker Orca opencode (défaut gratuit, liste mesurée dans `scripts/opencode-free.sh`) ou `mise x -- bash scripts/opencode-free.sh -m <modèle> < consigne.md` | gratuit ; jamais de sécurité ; ne commite jamais |
| Implémentation difficile, diagnostic, catalogue de mutants | worker Orca Codex (`--model gpt-6-luna`, effort `medium`, `high` seulement pour un raisonnement de correction) | quota d'abonnement ; relu par Opus ; ne commite jamais |
| Vérifications (lint, tests, ci, scans), format trivial | `quality-runner` | Haiku / low |
| Docs, `PROGRESS.md`, messages de commit | `scribe` | Haiku / low |
| Recherche de code ou de fichiers | `explorer` (ou `Explore` intégré) | Haiku / low |
| Go et ses tests, refactorisations | `go-dev` | Sonnet / medium |
| Relire un diff Go | `go-reviewer` (premier passage), puis la session Opus | Sonnet / medium, puis Opus / medium |
| Parcours d'interface comme une personne | `ux-tester` | Sonnet / medium |
| Algorithme nouveau, architecture | `architect` | Opus / high |
| Modèles TLA+ et Alloy, mutants (étape 1) | `formal-modeler` | Opus / high |
| Audit de sécurité approfondi | `security-auditor` | Opus / high (xhigh : audit final de release seulement) |

**OpenRouter, même règle :** une revue passe par `scripts/review-or.py` (jamais `scripts/claude-or.sh`, qui rend un
résultat vide en revue) ; tout autre appel `scripts/claude-or.sh` choisit son niveau (`-t`) et se mesure en coût réel
avant et après (`openrouter.ai/api/v1/credits`).

**Sonnet ne fait pas foi (règle de l'utilisatrice, 2026-11-03) :** tout code écrit par Sonnet est relu par Opus avant
fusion ; une revue qui compte pour une fusion ou une porte est faite par Opus (ou une autre famille forte), jamais par
Sonnet seul ; Sonnet et Haiku restent à l'exécution mécanique (vérifications, format, recherche). Exécutants hors
Claude Code (OpenRouter, opencode, Gemini, Grok) : lancement, prérequis hors dépôt et pièges dans `docs/executors.md`.

**Boucle principale (Opus) :**
- elle orchestre ; débogage, lecture de journaux et gros conflits vont à un agent Sonnet ou Haiku ;
- lire peu : jamais un fichier déjà en contexte ; journaux via `rtk` ; code via gopls ; `grep`, `head` ou `tail`
  ciblés plutôt qu'un fichier entier ;
- briefs d'agent courts, rapports de 10 lignes au plus, tâches indépendantes en parallèle ;
- réponses à l'utilisatrice brèves, en français (le reste en anglais), chacune compréhensible seule (elle ne suit pas
  en continu, sans les documents sous les yeux) : quelle tâche et pourquoi, où on en est, ce qui reste ; pousser avec
  `scripts/qpush.sh` (verdict seul) ;
- jamais le mot-clé de commit de git dans une commande qui n'en est pas une (les hooks se déclencheraient).

## Pièges connus

- Mesure native sur machine chargée (CI en parallèle : « cadence slower than nominal ») : relancer au repos, ne pas
  conclure ; plus généralement, jamais attribuer un échec à la charge sans reproduction au repos
  (`scripts/heavy.sh --exclusive`) (2026-11-15).
- `gates/guard-overrides.json` est indexé par empreinte de contenu : modifier un fichier couvert exige une nouvelle
  entrée justifiée.
- Messages entre pairs fabriqués en test : `encodeCBOR` de `@inkwell/protocol`, jamais `cbor-x` (étiquettes refusées
  par le profil) ; `targetId` partout.
- gremlins :
  - il marque « non couvertes » les conditions de `case` : vérifier par une mutation manuelle avant d'écrire un test ;
  - son délai est un multiple de la mesure de couverture : sans `GOFLAGS=-count=1` (posé par `mutate:go` et `done`),
    le cache de tests la rend instantanée et tous les mutants finissent « timed out » ; coefficient de délai 10 ;
  - chaque binaire de test est plafonné à 1,8 Go par `memcap.sh` (4 workers sous les 8 Go de `heavy.sh` : un mutant
    qui alloue sans fin échoue seul) ; `done` refuse une mesure où plus de 10 % des mutants expirent (ils sortent du
    score et peuvent cacher des survivants) ;
  - le module `protocol` se mute depuis `protocol/` (`mutate:go` depuis la racine ne le voit pas ; `done` le fait).
- Avant de supprimer un worktree ou un dossier, lister aussi les ignorés (`git status --porcelain --ignored`) :
  « ignoré » ne veut pas dire « régénérable » (2026-11-08). Les rapports `gates/*/*.md` sont versionnés, seuls les
  journaux bruts restent ignorés ; une porte (`gate.py`) ne vide que les preuves de `gates/<lot>/` et garde ses `*.md`.
- Worktrees (≈ 1 Go chacun ; OOM global, 2026-11-12) : retirer celui d'un bloc dès le bloc fusionné (piège ci-dessus
  d'abord, modifications non commitées archivées hors du dépôt) ; au plus un par bloc actif, environ trois checkouts
  en tout (méthode v2, règle 1) ; créer avec `scripts/worktree.sh <bloc> [base]` (mise.toml approuvé,
  `mise.local.toml` lié, sidecars récupérés).
- Un bloc se commite sur sa branche dans son worktree (`pre-commit-simplify.sh` juge le dépôt visé par `git -C` ou
  `cd`), rebasé sur `main`, puis fusionné par `git merge --ff-only` depuis l'arbre principal (CA1c, 2026-12-11) ;
  `port-worktree.sh` est retiré : son patch en `--3way` a perdu W80/W81.
- Flux d'E/S simulé : `io.BytesIO`, jamais un `MagicMock` dont `read()` rend toujours la même valeur
  (`shutil.copyfileobj` boucle sans fin ; `/tmp` est un tmpfs, donc en RAM ; 2026-11-08).
- Lancer l'application (test, parcours d'interface) exige `INKWELL_DOCS` et les dossiers de profil (`INKWELL_HOME`, où
  vivent aussi les statistiques locales d'OBS1) pointés vers des dossiers temporaires vérifiés non vides avant chaque
  lancement : une variable vide retombe sur les vrais documents (2026-11-15).
  `scripts/scratch.sh --app <nom> <commande>` les crée sur disque, les vérifie et les retire à la fin ; jamais de
  `mkdtemp` sous `/tmp` ni dans le scratchpad (en RAM ; 2026-11-29, `docs/plans/2026-11-29-tmp1-temp-leak.md`).
- Une porte a une échéance (`max_minutes`, règle G-1 de `scripts/gate.py`) : la somme des plafonds `timeout` de ses
  critères doit y tenir, ce qu'un critère « toute la suite » ne fait pas (`fe:check` prend 307 s seul) ; les anciennes
  portes sont dans `gates/legacy-no-deadline.txt`, liste fermée. `gate -- --resume` peut relancer plus que le critère
  manquant : toute porte, reprise ou non, se lance détachée (« Tâches longues »), jamais sous un `timeout` au premier
  plan ; après un arrêt, `rtk proxy pgrep -af 'go test|[.]test'` puis arrêt par PID (2026-12-03).
- La porte d'un bloc qui touche l'arrivée d'un appareil, l'invitation ou la synchronisation contient le scénario de
  simulation de réseau concerné (`e2e:netsim:impaired`, `NETSIM_SCENARIOS`) (PC1b).
- En début de session, regarder la CI GitHub de `main` (`gh run list --workflow ci.yml --branch main --limit 5`) :
  un `main` rouge passe avant tout bloc (2026-11-15) ; cap et ordre des blocs : `PROGRESS.md`, « Cap à long terme ».
  Il fait échouer `inventory`, donc `pregate` et tout push, y compris celui du correctif : l'inscrire dans « Travaux en
  cours » de `PROGRESS.md` (`run <id>` … → bloc), retirer la ligne une fois `main` vert.
- Tout bloc qui change un chemin hors de la liste fermée `exempt()` de `scripts/gate.py` (fichiers de sa propre porte,
  registre des obligations différées, `PROGRESS.md`, `docs/exigences.md`, `docs/autonomous-decisions.md` ; la prose
  compte, des tests en lisent) ne fusionne qu'après une exécution GitHub verte au premier essai de sa branche
  candidate, sur l'arbre exact (`scripts/candidate.sh <bloc> [commit] [N]` ; une branche par exécution jusqu'à CA1a,
  quand `ci.yml` annulait les exécutions d'une même branche ; puis le critère `scripts/candidate_run.py <bloc>` ;
  règle G-4 de `scripts/gate.py`, CYC1 et CYC1r) ; le crochet pre-push la revérifie au push vers `main`
  (`candidate_run.py --pre-push`, CYC1b) : `main` ne prend qu'un sommet testé tel quel, donc un plan ou un correctif
  d'un bloc va sur sa branche avant son exécution candidate ; la machine locale ne montre ni AppArmor, ni arm64, ni le
  WebKit et les machines de la CI (SB2a1 ; 4 des 6 échecs de `main` du 16 au 20 décembre 2026).
- `testdata/rapid/` contient des cas d'échec **versionnés**, rejoués en non-régression : ne jamais supprimer le
  dossier ; n'en retirer que les fichiers non suivis qu'une exécution rouge vient de créer (`git clean -n -- <dossier>`
  d'abord) (2026-11-16).
- Des tests réécrits par un agent peuvent perdre une vérification sans qu'aucun test ne rougisse : la relecture Opus
  rejoue contre la nouvelle suite les mutants que l'ancienne tuait (E2E3g, 2026-12-03).
- Pièges d'Automerge et d'automerge-repo (acteurs dérivés, `source` toujours « change ») : skill `inkwell-stack`.
