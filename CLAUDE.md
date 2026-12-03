# inkwell — consignes du projet

État, ce qui reste et la suite : `PROGRESS.md` (seul état courant) ; où se trouve chaque information :
`docs/README.md` (une seule place par information, à tenir à jour). L'outillage est géré par **mise** : tout se lance par
`mise run …`. Les autres IA (Codex, Gemini, opencode) entrent par `AGENTS.md` (carte en anglais qui renvoie ici, sans
recopier les règles ; `GEMINI.md` y renvoie). Garde-fous automatiques :
- hooks git (`.githooks/pre-commit`) : nettoyage → secrets (gitleaks) → vulnérabilités (gosec,
  govulncheck) → Biome des fichiers frontend indexés (`fe:check:staged`) → style Go → **attestation `/simplify`** (marqueur `$GIT_DIR/claude-simplify-ok`, lié au
  diff indexé exact ; voir « Définition de fini », étape 3) ; `--no-verify` en urgence seulement ;
- hooks Claude (`.claude/settings.json`) : `pre-commit-simplify.sh` (bloque le commit sans revue
  attestée), `heavy-guard.sh` (refuse un test non plafonné, voir « Mémoire »), `long-task-monitor.sh` (rappelle
  la surveillance de toute commande lancée en arrière-plan, voir « Tâches longues »), `gate-freeze.sh`
  (refuse de modifier une porte `gates/<bloc>.toml` déjà commitée), `post-edit-check.sh` (après chaque
  édition : gofmt et go vet pour un `.go`, Biome pour le frontend, `lint:claude-md` pour les fichiers
  IA ; un problème revient aussitôt à Claude), `research-grounding.sh` (rappel research-first à
  l'écriture d'un plan ou d'une ADR, là où une décision s'écrit).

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

Module `github.com/oioio-space/inkwell` — éditeur de bureau collaboratif Typst/Markdown,
**sans serveur** (Wails v3 + CodeMirror 6 + Automerge + go-libp2p). Finalité :
`docs/conception.pdf` ; feuille de route : `PROGRESS.md` (étapes 0→6, critère de sortie par étape).
Détail : `docs/architecture.md` (paquets, règles de dépendance), `docs/adr/` (décisions — les lire
avant de remettre une frontière en cause), `docs/glossary.md`, `docs/ux-principles.md`,
`docs/open-questions.md`. Docs des briques : skill `inkwell-stack` (Wails v3
`https://v3.wails.io/llms.txt`, Automerge `https://automerge.org/llms.txt`, Go via le MCP gopls de
`.mcp.json` : `go_workspace`, `go_package_api`, `go_diagnostics` après chaque édition).

**Règle : conception moderne, modulaire, performante et sécurisée, « en béton armé » partout.** Chaque
principe a sa preuve (porte, test, revue) dans `docs/engineering-principles.md` (§ 0 pour toute fonction) — le lire avant de concevoir ou de revoir
quoi que ce soit ; une exception exige une ADR.

**Invariants — ne jamais les violer sans nouvelle ADR :**

- Le CRDT vit dans la webview ; Go ne transporte que des **octets opaques**. Aucun code Go
  n'importe Automerge (ADR 0011) ; la convergence se teste en TypeScript.
- La synchronisation entre pairs passe par l'interface `Transport` de `internal/transport` ; seuls
  `internal/transport/p2p` et le module `protocol/libp2p` (étape 4 de l'ADR 0034) importent libp2p.
  Le rendez-vous d'invitation Wormhole est un canal séparé, limité à `internal/invite` (ADR 0032).
- Le protocole est spécifié publiquement dans `docs/protocol/` (ADR 0034), chaque partie selon les dix
  points de `docs/protocol/README.md`. Le module `protocol` (cœur pur, sans E/S) n'importe rien
  d'inkwell ; inkwell importe `protocol` et n'a aucune copie privée de ses codecs.
- Une seule source de vérité par chose : texte → Automerge, binaires → magasin BLAKE3,
  membres → liste signée, versions → go-git (projection).
- Tout octet venu d'un pair est vérifié (signature, rôle) et son décodeur est fuzzé.
- Pont webview ↔ Go = Streams Wails (aucun port local, ADR 0009). Autres serveurs locaux :
  `127.0.0.1`, port éphémère, jeton comparé en temps constant, jamais logué.
- Une seule instance par profil : verrou noyau par profil et transfert par socket local privé au même utilisateur, jamais la « single instance » de Wails ni un port (ADR 0037).
- Typst : jamais de téléchargement à l'exécution. `typst` et `tinymist` sont épinglés
  (`internal/sidecar/manifest.json`), récupérés à la construction, embarqués et revérifiés (SHA-256)
  avant chaque lancement ; paquets `@preview` fournis ou dans `.typstdeps/` (ADR 0024).
- cgo est requis par Wails (Linux GTK4/WebKitGTK 6.0, macOS) ; builds natifs par OS en CI (ADR 0003).
- « pair » dans le code, « personne » dans l'UI ; zéro jargon dans l'interface (glossaire).
- Un paquet = un rôle, créé à l'étape qui en a besoin — pas de paquet vide « pour plus tard ».

## Processus

**Par étape :** recherche en ligne (« Research-first ») → `superpowers:brainstorming` → plan dans
`docs/plans/` → chaque bloc suit la définition de « fini » ci-dessous → démontrer le critère de sortie.

**Méthode v2 — aller vite sans perte de qualité (2026-11-12, accord de deux familles de modèles) :** source
unique et métriques : `docs/plans/2026-11-12-method-v2.md` (règles 1-16, « When Codex is absent », « When Claude is absent ») ; résumé
opératoire :
- **Travail en cours :** un bloc en implémentation, un candidat en vérification ; un worktree par bloc ; un bloc
  est commité avant que le suivant commence (deux blocs mêlés ne se vérifient plus séparément).
- **Rigueur selon le risque**, choisie d'abord : « complet » (modèles avec mutants, acceptation statistique)
  seulement pour la liste fermée — fil et état entre pairs, confiance et admission, frontière du bac à sable, octets
  venus d'un pair, trois acteurs concurrents ou plus sur un état durable (dont toute écriture automatique de l'application sur plusieurs appareils) ; sinon « standard » (tests nommés, porte
  ≤ 45 min, plan ≤ 2 pages) ou « léger » (outillage, docs). Un plafond dépassé fait redécouper, jamais retirer
  une preuve indispensable.
- **Revue d'une autre famille** sur la spécification et la porte **avant le gel**, puis une sur le code
  après le smoke ; deux tours au plus, un constat majeur au troisième appelle une décision de conception, pas une
  rustine. Codex n'est plus disponible (plus de crédit, 2026-11-24) : l'autre famille est Gemini (`agy`), puis
  OpenRouter payant (≤ 0,50 $ par point de revue, 1 $ de réserve, alerte sous 2 $ de crédit) ; un bloc complet
  l'attend toujours ; standard et léger : relecture Opus à l'aveugle avec liste de contrôle, plus Gemini quand son
  quota gratuit le permet.
- **Boucle :** boucle interne en minutes (tests des paquets touchés et de leurs consommateurs, tests nommés du
  défaut, `mutants.py --check`, le mutant Go concerné), smoke de 20 à 30 min, puis la porte figée **une seule
  fois** sur le candidat final.
- **Aucune porte n'en lance une autre :** un `gate -- X` imbriqué est une obligation différée, inscrite dans
  `gates/deferred.jsonl` et close par une exécution de X à part ; `python3 scripts/gate.py --deferred` (audit
  hebdomadaire) échoue au-delà de 7 jours, et la release est bloquée tant qu'une obligation reste ouverte.
- **Acceptation** (règle de l'utilisatrice, 2026-11-12) : les critères propres de la porte, le smoke et les tests
  des paquets touchés, sur l'arbre exact ; les chaînes héritées tournent ensuite comme preuve.
- **Qualité des tests avant quantité :** chaque assertion à la couche la moins chère qui garde sa classe de
  défaut (règles en tests purs et vecteurs, statistiques en simulation à graines multiples, cycle de vie en
  intégration Go à temps contrôlé, netsim réel seulement pour les hypothèses d'environnement) ; les heures et le
  nombre de tests sont des coûts, pas des preuves ; un test en temps réel qui échoue sous charge est refait sur un
  temps contrôlé.
- **Micro-benchmarks** indicatifs, sauf paquet dans les entrées du bloc et ralentissement reproduit en mesure
  appariée et entrelacée ; **outillage** seulement sur gain démontré (faux verdict mesuré, ou ≥ 2 h par
  semaine gagnées), ≤ 20 % des commits de la semaine.

**Définition de « fini » d'un bloc (règle unique, vaut quel que soit le modèle) :** un bloc = un lot, une étape du
protocole ou un lot d'outillage. Il suit cet ordre, et `mise run done -- <bloc>` (`scripts/block_done.py`) vérifie
les étapes 1 à 8 dans le même ordre :
1. **Spécifier d'abord, en exécutable** : vecteurs (`protocol/vectors`), modèles TLA+ (`docs/protocol/tla`)
   et Alloy (`docs/protocol/alloy`) avec mutants, tests à modèle, selon le niveau de rigueur ; puis la porte figée
   `gates/<bloc>.toml`, commitée **avant** le code puis gelée, une fois chacune de ses commandes lancée, rouge pour
   la bonne raison et capable de passer avec les vrais outils (où ils écrivent, ce qu'ils produisent)
   (méthode : `docs/plans/2026-11-08-spec-executable.md` ; gabarit : skill `new-gate` ; modèles : agent
   `formal-modeler` ; niveaux : `docs/engineering-principles.md` § 0).
2. **Implémenter** jusqu'à ce que la porte passe, en TDD (`superpowers:test-driven-development`), dans le worktree
   du bloc ; un agent délégué ne commite ni ne stashe jamais, et aucune de ses affirmations (« déjà cassé »,
   « instable ») n'est crue sans preuve rejouée, par exemple sur un arbre d'avant le changement.
3. **`/simplify`** sur tout le diff du bloc (réutilisation, simplification, efficacité, altitude),
   dans le respect des invariants, des portes et des exigences ; constats, appliqué et écarté dans
   `gates/<bloc>/SIMPLIFY.md`. Il passe **avant** les vérifications, qui portent ainsi sur le code
   final. Listes de contrôle : skills `go-style-guide`, `vuln-guard`, `secret-guard`, `simplify`,
   `helper-ergonomics`. C'est cette revue qu'atteste le marqueur du hook pre-commit — ne jamais
   l'armer sans l'avoir faite.
4. Vérifications rapides : lint, `fe:check`, `lint:env`, `lint:claude-md` ; puis `mise run formal`
   (TLA+, Alloy, mutants) ; puis les tests (Go, frontend, `test:py`) ; toute modification d'interface
   passe en plus par le skill `ux-walkthrough` (agent `ux-tester`), avant fusion et avant release, et toute
   fonction visible par une courte séance avec l'utilisatrice devant l'application (SEQ consigné, R14) ; elle
   reste la seule testeuse (décision du 2026-11-24) : les séances se groupent par vague, une séance en attente
   bloque R1, pas `main` (le bloc fusionne et sa séance est inscrite à la ligne R1 de `PROGRESS.md`).
5. **Mutation** (gremlins) sur les paquets `protocol/*` touchés : efficacité ≥ 95 %, ou survivants
   justifiés comme équivalents dans `SIMPLIFY.md` (« mutation <paquet> »). Un test nomme la règle de
   la spec qu'il prouve ; l'utilité se mesure à la mutation, pas à la couverture.
6. **Porte complète** (`mise run gate -- <bloc>`, mesure native comprise, portes imbriquées différées), en
   dernier car la plus longue, seule sur la machine, lancée dès qu'elle est libre ; après un incident,
   `mise run gate -- --resume <bloc>` ne refait que les critères inachevés.
7. Documents : `PROGRESS.md` (la liste courante unique) et `docs/exigences.md` à jour.
8. **Seule la session intégratrice commite** (la session Claude quand il y en a une ; sinon l'intégrateur nommé
   selon « When Claude is absent » de la méthode v2, qui dit aussi qui relit et comment l'attestation `/simplify` est
   produite), après relecture du diff, sans lien de session dans le message ni dans une PR (ni ligne
   `Claude-Session:` ni URL de conversation ; règle de l'utilisatrice, 2026-10-31) ; le push relance `mise run ci`. On pousse
   après chaque bloc commité (hors mesure en cours) : la CI part d'une copie propre et attrape ce qu'un
   arbre de travail chargé de blocs non commités masque (un test dépendant de fichiers non commités est
   resté rouge sur `main` le 2026-11-12).

**Registre des exigences :** chaque demande de l'utilisatrice est dans `docs/exigences.md` (date, où,
état) — l'y ajouter dès qu'elle arrive ; une ligne est stable (sa demande et sa date ne se réécrivent pas),
seuls son « où » et son état suivent chaque fusion. Elle reçoit aussitôt **sa place
dans le plan global** : un lot de `docs/architecture/coherence.md` §5 (et sa place dans la liste ordonnée de `PROGRESS.md`),
rattachée à un écran ou un mécanisme existant — jamais une tâche isolée ni une « verrue » (voir « Cohérence de
l'interface »). Il en va de même de **tout point ouvert, où qu'il soit** (exigence non faite ; résiduel, report ou
suite d'un `SIMPLIFY.md`, d'un `WITNESSES.md` ou d'un plan, marqué « → ID » ou « [ID] » ; test `fixme` ou sauté en
attente ; ADR « proposed » depuis plus de 14 jours ; branche non fusionnée ; worktree non commité ; CI de `main` non
verte ; obligation différée échue) : il porte l'identifiant d'un bloc de la liste ordonnée de `PROGRESS.md` (« Cap à
long terme » ; branches et worktrees dans sa section « Travaux en cours »). `mise run inventory` le vérifie (dans
`pregate`), `mise run inventory -- --report` en donne la liste ; raisons et seuils :
`docs/plans/2026-11-17-inv1-inventory.md`.

**Cohérence de ce fichier (règle) :** toute modification de `CLAUDE.md` le garde cohérent :
- une règle vit à un seul endroit — on complète la règle existante, on n'en écrit pas une seconde ;
- tout ce qui est cité existe (tâches, chemins, agents, skills, hooks) ; un chemin à venir porte son
  échéance « (étape N) » ; `mise run lint:claude-md` le vérifie et fait partie de `ci` ;
- ce qui est nouvellement écrit dans le projet (code, nouveaux docs, commits, rapports) est en anglais ;
  les docs existantes restent en français (pas de traduction), et ce qu'on y ajoute (une ligne de
  `docs/exigences.md`, un paragraphe) suit la langue du document ; les messages à l'utilisatrice sont en français ;
- retirer une règle : sa raison et la date restent en une ligne là où elle vivait, chacune de ses citations est
  retirée (`grep` sur le dépôt, puis `mise run lint:claude-md`), et la mémoire de l'intégratrice est mise à jour ;
- après la modification, relire le fichier entier pour les contradictions ; audit périodique avec
  `/claude-md-management:claude-md-improver`.

## Règles de travail

**Autonomie (règle, 2026-11-12, bornée le 2026-11-24) :** avancer sans s'arrêter, en préférant toujours le choix d'ingénierie pérenne à la vitesse (ce qui évite de perdre du temps ou de créer des difficultés ensuite), en faisant soi-même les choix les plus pertinents dans les orientations déjà prises par le projet (règle d'or, définition de « fini », invariants) ; trancher soi-même tous les choix, produit compris, hors la liste fermée ci-dessous, et consigner chacun dans `docs/autonomous-decisions.md` (date, choix, raison, alternatives ; seule place des choix tranchés seule, ceux de l'utilisatrice elle-même allant dans `docs/design/decisions-utilisatrice.md`) pour le lui présenter quand elle demande où on en est ; elle réoriente à ce moment-là ; enchaîner aussitôt sur le bloc suivant. Elle seule décide, liste fermée (2026-11-24) : un acte irréversible ou public (étiquette publique, publication, push vers un dépôt extérieur au projet, texte envoyé en amont), une dépense d'argent au-delà des budgets déjà accordés (méthode v2), le retrait d'une garantie promise ; on le lui demande, en attendant on avance sur le reste.

**Research-first :** fonder toute réponse technique non triviale sur des sources externes actuelles
(WebSearch/WebFetch pour l'état de l'art, GitHub via `scripts/ghx.sh` pour l'existant, docs
officielles), **puis aller au-delà** : critiquer l'existant, chercher mieux, envisager des approches
neuves ; comparer, recommander la meilleure (même peu courante), citer. Toute décision technique nouvelle
s'écrit avec ses sources dans `docs/plans/` ou `docs/adr/` (le hook `research-grounding.sh` le rappelle à
l'écriture ; la revue après le smoke vérifie qu'aucune décision du diff n'y manque) ; inutile pour une demande
triviale.

**Go moderne (règle) :** toujours la dernière version stable de Go (`go.mod` des deux modules et
`mise.toml` alignés sur https://go.dev/dl, montée à chaque version) et ses capacités nouvelles quand
elles sont cohérentes avec le code. Le skill `use-modern-go` porte une section par version, mise à
jour depuis les notes officielles (`https://go.dev/doc/go1.N`) à chaque montée ; `go fix ./...` applique les modernisations et le linter `modernize`
(`.golangci.yml`) refuse les idiomes dépassés.

**Discipline de modification (d'après andrej-karpathy-skills, MIT) :**
- énoncer ses hypothèses avant d'agir ; en cas de doute, vérifier dans le code (on ne demande que ce que la liste fermée d'« Autonomie » réserve à l'utilisatrice) ;
- modifications chirurgicales : chaque ligne changée se rattache à une exigence ou à une porte, pas de
  nettoyage opportuniste hors du périmètre (le `/simplify` porte sur le diff du lot) ;
- critère de réussite vérifiable par une machine avant d'écrire du code (porte du lot, test) ;
- ne jamais affaiblir un test, un seuil ou un délai pour faire passer une porte ;
- **règle d'or** : on traite chaque problème à la racine, clairement et simplement, une fois et bien ; quand
  un problème devient trop difficile ou que les correctifs s'enchaînent, on s'arrête, on redéfinit le problème,
  on remet à plat, on reformalise (spec, modèle, mutants, nouvelle porte), puis on fait bien ; jamais de
  rustine ni de bidouille au coup par coup (2026-11-09, précisée le 2026-11-10). Obligatoire, sans exception
  (rappel de l'utilisatrice, 2026-11-22, après un correctif qui faisait taire une erreur) : avant d'écrire un
  correctif, nommer la cause racine avec sa preuve et dire pourquoi le correctif la supprime (dans le message de
  commit) ; faire taire un symptôme (option qui ignore l'erreur, nouvel essai, délai ou plafond relevé, test sauté
  ou assoupli) n'est pas un correctif ; quand des échecs se suivent, chercher d'abord leur cause commune.

**Cohérence de l'interface :** une fonctionnalité nouvelle s'intègre à l'existant, jamais en « verrue ».
Elle doit :
- réutiliser les composants, jetons et motifs Adwaita déjà présents (barre d'en-tête, panneaux à
  onglets, bannières, toasts, popovers) ;
- reprendre le même vocabulaire et les mêmes raccourcis ;
- trouver sa place dans un panneau ou un menu existant avant d'en créer un ;
- passer la revue de cohérence visuelle avant la fusion (règle K-3 de `docs/design/spec.md`, vérifiée par
  UF-26 de `docs/engineering-principles.md` §5, à écrire en UX1-0) ;
- respecter les règles de `docs/ux-principles.md` et leurs preuves exécutables (jetons Adwaita,
  accessibilité, cliquabilité, effort par tâche, parcours en machines à états) : `docs/engineering-principles.md` §5.

**Performance mesurée :** tout changement qui touche la performance d'un paquet du chemin critique se
prouve avec benchstat, jamais au jugé (skill `go-benchmark`) : `mise run bench:baseline` → changement →
`mise run bench:compare` (`-count` ≥ 10, `-benchmem`) ; on ne garde le changement que sur un gain
statistiquement significatif sans régression d'allocations ni de débit. Ces paquets portent des tests
`Benchmark…` ; la ligne ci-dessous les liste (lue par `scripts/perf/regression.py` — garder
le préfixe exact `HOT_PATHS:`) :

HOT_PATHS: internal/blob internal/transport/frame internal/transport/mux internal/app

**Tâches longues (règle) :** toute tâche longue (plus de 2 minutes ou lancée en arrière-plan :
`done`, `gate`, `ci`, tests complets, mutation, fuzz, mesure native, agent) est **toujours surveillée**,
jamais attendue à l'aveugle ni sondée à coups de `sleep` :
- sa sortie va dans un journal du scratchpad (`cmd > LOG 2>&1; echo "exit $?" >> LOG`) ;
- un Monitor est armé aussitôt avec `scripts/watch-log.sh LOG [secondes]` : il remonte la progression
  (étapes, scores par paquet, compte de mutants), **toute** signature d'échec (ERROR, FAIL, panic,
  OOM, 137, expirations, mesure nulle), le silence prolongé (« stalled ») et la fin ; réarmé à chaque
  expiration jusqu'à la fin ;
- les scripts longs écrivent leur progression ligne à ligne, sans la retenir (`block_done.py` diffuse la
  sortie de gremlins) ; un code de sortie non nul est toujours rapporté, jamais avalé ;
- l'utilisatrice est tenue au courant **au fur et à mesure** : chaque étape franchie, chaque résultat, et,
  quand une étape longue reste silencieuse, un point de progression toutes les 5 minutes (ce qui tourne,
  depuis combien de temps, dernier résultat) ; un échec est traité dès qu'il remonte ;
- une tâche qui peut durer plus que la session (porte complète, `done`) est lancée détachée
  (`setsid nohup bash -c "cmd > LOG 2>&1; echo \"exit \$?\" >> LOG" & disown`) ;
- un échantillonneur ou une surveillance s'arrête de lui-même quand ce qu'il observe disparaît, et les processus restés actifs de la séance sont relevés à chaque point d'étape (un échantillonneur orphelin a tourné 34 h à 37 % d'un cœur, 2026-11-16) ;
- sa vie se vérifie avec `rtk proxy pgrep -af …` (le filtre rtk peut masquer des processus) ; un journal
  silencieux n'est pas une preuve de mort, et une seconde exécution n'est jamais lancée dans le même
  arbre avant que la première soit prouvée morte (deux portes C5S concurrentes, 2026-11-12).
Le hook `long-task-monitor.sh` le rappelle à chaque lancement en arrière-plan.

**Mémoire (règle) :** tout travail lourd (tests Go, Python et frontend, couverture, bout en bout,
netsim, mutation testing gremlins et Stryker) passe par `scripts/heavy.sh` :
- au plus 2 tâches lourdes en même temps sur la machine, chacune dans son cgroup, plafonnée à 8 Go
  sans swap : un dépassement tue la tâche seule, pas la session ;
- les tâches mise `test`, `test:ci`, `test:py`, `fe:check`, `cover`, `e2e*` et `mutate:go` l'appellent
  déjà ; toute autre commande de test, à la main ou par un agent, passe par `heavy.sh` (ou
  `systemd-run --user --scope -p MemoryMax=…`) avec un `timeout` ;
- le hook `heavy-guard.sh` refuse toute commande de test non plafonnée (Claude et ses sous-agents ;
  Codex et opencode n'y sont pas soumis, d'où les tâches mise plafonnées) ;
- pas plus de 4 agents en parallèle ; mutation testing limité à 4 workers et à un paquet à la fois ;
- une mesure (perf native, netsim, porte complète) a la machine à elle : `scripts/heavy.sh --exclusive` prend tous
  les créneaux et attend une machine au repos, et aucun agent ne lance de travail lourd pendant une porte complète
  (un modèle chronométré a expiré sous la charge, 2026-11-12) ; pas de placement par `taskset` sur les cœurs P et E
  (arrêté par la méthode v2, « Removed or changed ») ;
- origine : deux plantages globaux le 2026-10-26 (mutant à 8,7 Go, Chrome à 3,4 Go), un troisième le
  2026-11-08 (test Python non plafonné à 21 Go, voir « Pièges connus »).

## Routage des modèles et économie de tokens

**Règle :** pour chaque tâche (agent, sous-tâche, skill, revue, audit), le modèle le moins cher et
l'effort le plus bas qui gardent la qualité, choisis explicitement à chaque lancement (`model:` +
`effort:`). Chaque agent de `.claude/agents/` fixe son niveau dans son en-tête.

| Tâche | Exécutant | Modèle / effort |
|-------|-----------|-----------------|
| Brouillon de message de commit, tri de longs journaux, brouillon de traduction i18n | `scripts/llm.sh` (ordre : Groq → Cloudflare Workers AI → OpenRouter gratuit → OpenRouter payant ZDR ; traduction et rédaction : OpenRouter payant seul — ADR 0013 ; quotas : `mise run quotas`) ; texte mécanique seulement, jamais secret, sécurité, conception ni revue de code ; code de sortie 3 → Haiku | open-weight hébergé |
| Revue adverse avant commit, revue de spécification ou de porte avant le gel, débat d'une décision de conception, second avis (sans tokens Claude) | Gemini : `agy -p … --output-format text` ; quota épuisé : `scripts/review-or.py` (OpenRouter payant, appel unique sur un dossier préparé, bloc complet ou décision qui le touche seulement) | Gemini gratuit (petit quota : une revue par diff final) ; OpenRouter ≤ 0,50 $ par point |
| Implémentation guidée par une porte, sans crédit | `mise x -- bash scripts/opencode-free.sh -m <modèle> < consigne.md` (modèles gratuits OpenRouter ou Zen ; rtk injecté) | gratuit ; jamais de sécurité ; ne commite jamais |
| Relecture critique d'une spécification de sécurité ou d'une ADR (crédit compté) | Gemini, puis `scripts/review-or.py` (≤ 0,50 $ par point, méthode v2) ; jamais Opus seul pour un bloc complet | un seul appel ciblé chacun |
| Lancer les vérifications (lint, tests, ci, scans), corrections de format triviales | `quality-runner` | Haiku / low |
| Docs, `PROGRESS.md`, messages de commit | `scribe` | Haiku / low |
| Recherche de code ou de fichiers, « où est X » | `explorer` (ou `Explore` intégré) | Haiku / low |
| Écrire du Go et ses tests, refactorisations | `go-dev` | Sonnet / medium ; relu par Opus avant fusion |
| Relire un diff Go | `go-reviewer` en premier passage seulement ; la revue qui fait foi : session Opus | Sonnet / medium, puis Opus / medium |
| Parcours d'interface comme une personne | `ux-tester` | Sonnet / medium (comme simplify) |
| Algorithme nouveau, architecture | `architect` | Opus / high |
| Modèles TLA+ et Alloy, mutants (étape 1 d'un bloc) | `formal-modeler` | Opus / high |
| Audit de sécurité approfondi | `security-auditor` | Opus / high (xhigh seulement pour l'audit final de release) |

**OpenRouter, même règle :** une revue passe par `scripts/review-or.py` (jamais `scripts/claude-or.sh`, qui rend
un résultat vide en revue), tout autre appel `scripts/claude-or.sh` choisit son niveau (`-t`) et se mesure en coût réel avant et après (`openrouter.ai/api/v1/credits`).

**Sonnet ne fait pas foi (règle de l'utilisatrice, 2026-11-03) :** tout code écrit par Sonnet est relu par Opus
avant fusion, et une revue qui compte pour une fusion ou une porte est faite par Opus (ou une autre famille forte),
jamais par Sonnet seul ; Sonnet et Haiku restent pour l'exécution mécanique (vérifications, format, recherche). Lancement de chaque exécutant hors Claude Code (OpenRouter, opencode, Gemini), prérequis hors dépôt et pièges : `docs/executors.md`.

**Boucle principale (Opus) :**
- elle orchestre ; elle ne débogue pas, ne lit pas de journaux et ne résout pas de gros conflits : tout
  cela va à un agent Sonnet ou Haiku ;
- lire peu : jamais un fichier déjà en contexte ; journaux via `rtk` ; code via gopls ;
  `grep`, `head` ou `tail` ciblés plutôt qu'un fichier entier ;
- briefs d'agent courts, rapports de 10 lignes au plus, tâches indépendantes en parallèle ;
- réponses à l'utilisatrice brèves, en français (le reste en anglais), et chacune compréhensible seule (elle ne suit pas en
  continu ni n'a les documents sous les yeux) : quelle tâche et pourquoi, où on en est, ce qui reste ;
  pousser avec `scripts/qpush.sh` (verdict seul) ;
- ne jamais écrire le mot-clé de commit de git dans une commande qui n'en est pas une : les hooks se
  déclencheraient.

## Pièges connus

- La mesure native échoue si la machine est chargée (CI en parallèle : « cadence slower than
  nominal ») : la relancer au repos, ne pas conclure.
- `gates/guard-overrides.json` est indexé par empreinte de contenu : modifier un fichier couvert exige
  une nouvelle entrée justifiée.
- Les tests qui fabriquent des messages entre pairs utilisent `encodeCBOR` de `@inkwell/protocol`,
  jamais `cbor-x` (étiquettes refusées par le profil) ; `targetId` partout.
- gremlins marque « non couvertes » les conditions de `case` : vérifier par une mutation manuelle
  avant d'écrire un test. Son délai est un multiple de la mesure de couverture : sans
  `GOFLAGS=-count=1` (posé par `mutate:go` et `done`), le cache de tests la rend instantanée et tous
  les mutants finissent « timed out » ; coefficient de délai 10 ; chaque binaire de test plafonné à
  1,8 Go par `memcap.sh` (4 workers sous les 8 Go de `heavy.sh` : un mutant qui alloue sans fin échoue
  seul au lieu de faire tuer la mesure entière) ; `done` refuse une mesure où plus de
  10 % des mutants expirent (ils sortent du score et peuvent cacher des survivants). Le module
  `protocol` se mute depuis `protocol/` (`mutate:go` depuis la racine ne le voit pas ; `done` le fait).
- Avant de supprimer un worktree ou un dossier, lister aussi les fichiers ignorés
  (`git status --porcelain --ignored`) : « ignoré » ne veut pas dire « régénérable ». Les rapports de
  porte de L3 et P2, alors ignorés, ont été perdus ainsi le 2026-11-08 ; les rapports `gates/*/*.md`
  sont désormais versionnés, seuls les journaux bruts restent ignorés. Une porte (`gate.py`) ne vide que
  les preuves de `gates/<lot>/` et garde ses `*.md` : son ancien `rmtree` avait effacé un rapport.
- Les worktrees oubliés coûtent cher : 16 worktrees, dont 10 de séances anciennes, ont porté le démon d'indexation gortex à 14 Go et fait tuer des processus par le noyau (OOM global, 2026-11-12 ; gortex retiré le 2026-11-13, mais chaque worktree garde ses dépendances et ses binaires, environ 1 Go). Le worktree d'un bloc est retiré dès le bloc fusionné (règle ci-dessus d'abord, modifications non commitées archivées hors du dépôt) ; au plus un worktree par bloc actif, soit environ trois checkouts en tout (méthode v2, règle 1). Un worktree de bloc se crée avec `scripts/worktree.sh <bloc> [base]` (mise.toml approuvé, `mise.local.toml` lié, sidecars récupérés).
- Simuler un flux d'E/S avec `io.BytesIO`, jamais un `MagicMock` dont `read()` rend toujours la même
  valeur : `shutil.copyfileobj` boucle sans fin (21 Go le 2026-11-08 ; `/tmp` est un tmpfs, donc en RAM).
- Lancer l'application pour un test ou un parcours d'interface exige `INKWELL_DOCS` et les dossiers de profil (`INKWELL_HOME`, où vivent aussi les statistiques locales d'OBS1) pointés vers des dossiers temporaires, vérifiés non vides avant chaque lancement : une variable vide retombe sur les vrais documents (une reprise a été confirmée sur un document réel de l'utilisatrice le 2026-11-15, restaurée depuis l'archive) ; `scripts/scratch.sh --app <nom> <commande>` les crée sur disque, les vérifie et les retire à la fin, jamais un `mkdtemp` sous `/tmp` ni dans le scratchpad (RAM : 9,4 Go de profils, clones et sorties oubliés l'ont rempli le 2026-11-29, `docs/plans/2026-11-29-tmp1-temp-leak.md`).
- Une porte a une échéance (`max_minutes`, règle G-1 de `scripts/gate.py`) : la somme des plafonds `timeout` de ses critères doit y tenir, et un critère « toute la suite » n'y tient pas (`fe:check` prend 307 s seul) ; les anciennes portes sont listées dans `gates/legacy-no-deadline.txt`, liste fermée.
- Au début de chaque session, regarder l'état de la CI GitHub de `main` (`gh run list --workflow ci.yml --branch main --limit 5`) : un `main` rouge passe avant tout bloc (le scénario 8 de la simulation de réseau a échoué 8 fois sur 15 pendant un jour sans être relevé, 2026-11-15) ; le cap et l'ordre des blocs sont dans `PROGRESS.md`, « Cap à long terme ».
- Un échec n'est jamais attribué à la charge de la machine sans une reproduction au repos (`scripts/heavy.sh --exclusive`) : deux échecs ainsi classés le 2026-11-15 étaient de vrais défauts (le trafic de « claim », puis l'arrivée d'un appareil sous réseau dégradé).
- La porte d'un bloc qui touche l'arrivée d'un appareil, l'invitation ou la synchronisation contient le scénario de simulation de réseau concerné (`e2e:netsim:impaired`, `NETSIM_SCENARIOS`) : PC1b a passé sa porte et cassé un scénario que seule la CI du push a vu.
- Un bloc qui dépend du système (bac à sable, paquets, architecture) n'est fusionné qu'après une exécution GitHub verte de sa branche candidate (`scripts/candidate.sh <bloc> [commit] [N]` : une branche par exécution, car `ci.yml` annule les exécutions lancées sur une même branche) : la machine locale ne montre ni AppArmor, ni arm64, ni les variables d'environnement des machines de CI (quatre exécutions pour SB2a1, chacune avec un écart réel).
- Un commit lancé depuis un worktree est refusé par `pre-commit-simplify.sh`, qui lit l'arbre principal : porter l'arbre du worktree dans `main` avec `scripts/port-worktree.sh <worktree>` : le patch est pris contre la base du worktree, jamais contre un commit de `main` (un tel diff annule les commits de `main` faits depuis : W80 et W81 perdus le 2026-11-24), appliqué en `--3way`, sans les icônes que `app:build` régénère.
- `testdata/rapid/` contient des cas d'échec **versionnés**, rejoués comme tests de non-régression : ne jamais supprimer le dossier ; ne retirer que les fichiers non suivis qu'une exécution rouge vient de créer (`git clean -n -- <dossier>` d'abord). Quatre cas de `protocol/trust` ont été supprimés ainsi puis restaurés le 2026-11-16.
- Une exécution rouge de `main` fait échouer `inventory`, donc `pregate` et tout push, y compris celui du correctif : l'inscrire dans « Travaux en cours » de `PROGRESS.md` (`run <id>` … → bloc), puis retirer la ligne une fois `main` vert.
- `gate -- --resume` peut relancer plus que le critère manquant : toute porte, reprise ou non, se lance détachée (voir « Tâches longues »), jamais sous un `timeout` au premier plan ; après un arrêt, `rtk proxy pgrep -af 'go test|[.]test'` puis arrêt par PID (2026-12-03).
- Des tests réécrits par un agent peuvent perdre une vérification sans qu'aucun test ne rougisse : la relecture Opus rejoue contre la nouvelle suite les mutants que l'ancienne tuait (E2E3g, 2026-12-03).
- Pièges d'Automerge et d'automerge-repo (acteurs dérivés, `source` toujours « change ») : skill `inkwell-stack`.
