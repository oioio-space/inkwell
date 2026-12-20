# CMD1 — where each removed unit of CLAUDE.md went

Every unit of `CLAUDE.md` at `9cd9516f^` that the CMD1 trim removed or reworded, with the line that now holds its rule
(checked by `scripts/claude_md_moves.py`; plan `docs/plans/2026-12-20-cmd1-claude-md-trim.md`).

| id | excerpt | target | anchor |
|---|---|---|---|
| 0b4e2a4d | État courant, reste et suite : `PROGRESS.md` (seul état … | CLAUDE.md:4 | Tout se lance par `mise run …` |
| e82fed1a | - hooks git (`.githooks/pre-commit`) : nettoyage → secrets (gitleaks) … | CLAUDE.md:7 | liée au diff indexé exact |
| 31d909c1 | - hooks Claude (`.claude/settings.json`) : `pre-commit-simplify.sh` (bloque le commit … | CLAUDE.md:9 | `heavy-guard.sh`, `route-guard.sh`, `long-task-monitor.sh`, `gate-freeze.sh`, `gate-intact.sh`, |
| 3b6170ab | - hooks Codex (`.codex/hooks.json`, lus dans l'arbre principal, aussi … | CLAUDE.md:12 | `heavy-guard.sh`, `gate-freeze.sh`, `gate-intact.sh`, `post-edit-check.sh` |
| 9f3b382d | ```bash mise run setup # installe l'outillage et branche … | CLAUDE.md:18 | mise run setup           # outillage et hooks git |
| d2b61f01 | Module `github.com/oioio-space/inkwell` : éditeur de bureau collaboratif Typst/Markdown **sans … | CLAUDE.md:43 | Éditeur de bureau collaboratif Typst/Markdown |
| f88c1b2f | **Règle : conception moderne, modulaire, performante et sécurisée, « … | CLAUDE.md:49 | lu avant de concevoir ou de revoir |
| e15aeffb | - La synchronisation entre pairs passe par l'interface `Transport` … | CLAUDE.md:56 | `internal/transport/p2p` et `protocol/libp2p` (étape 4 de l'ADR 0034) importent libp2p |
| e01ae45c | - Le protocole est spécifié publiquement dans `docs/protocol/` (ADR … | CLAUDE.md:58 | Protocole public dans `docs/protocol/` (ADR 0034) |
| 7b77365e | - Pont webview ↔ Go = Streams Wails (aucun … | CLAUDE.md:63 | Pont webview ↔ Go = Streams Wails |
| 30c5b585 | - Une instance par profil : verrou noyau par … | CLAUDE.md:65 | verrou noyau et transfert par socket local privé |
| a2ef0d1c | **Méthode v2 (2026-11-12) :** source unique, détail et métriques … | CLAUDE.md:79 | seule source, `docs/plans/2026-11-12-method-v2.md` (règles 1-16 |
| 0b79f929 | - **Travail en cours** (règle 1) : un bloc … | docs/plans/2026-11-12-method-v2.md:15 | A block is committed before the next |
| 6470a121 | - **Rigueur selon le risque**, choisie d'abord : « … | docs/plans/2026-11-12-method-v2.md:24 | **Rigour by risk.** "Complete" (models with mutants, statistical acceptance) |
| 4763f4bd | - **Revue d'une autre famille** (règle 3) sur la … | docs/plans/2026-11-12-method-v2.md:19 | **Review before freeze, then after the smoke.** |
| bb229770 | - **Boucle** (règle 5) : interne en minutes (tests … | docs/plans/2026-11-12-method-v2.md:32 | **Iteration loop:** inner loop in minutes (the tests of the touched packages |
| 0bb1e129 | - **Aucune porte n'en lance une autre** (règle 6) … | docs/plans/2026-11-12-method-v2.md:41 | **No gate runs another gate** (user decision |
| 1c79d60a | - **Acceptation** (règle de l'utilisatrice, 2026-11-12) : critères propres … | CLAUDE.md:80 | sur l'arbre exact : critères propres de la porte |
| cb3a0779 | - **Qualité des tests avant quantité** (règle 16) : … | docs/plans/2026-11-12-method-v2.md:83 | **Test quality before quantity** |
| 072568db | - **Micro-benchmarks** indicatifs, sauf paquet dans les entrées du … | docs/plans/2026-11-12-method-v2.md:57 | A micro-benchmark guard blocks only if |
| a050c60a | **Définition de « fini » d'un bloc (règle unique, … | CLAUDE.md:87 | vérifié par `mise run done -- <bloc>` (`scripts/block_done.py`) |
| cf2e9390 | 1. **Spécifier d'abord, en exécutable**, selon le niveau de … | CLAUDE.md:88 | **Spécifier d'abord, en exécutable**, selon le niveau de rigueur |
| 7718ca57 | 2. **Implémenter** en TDD (`superpowers:test-driven-development`) jusqu'à ce que la … | CLAUDE.md:94 | un agent délégué ne commite ni ne stashe jamais |
| ec7e4595 | 3. **`/simplify`** sur tout le diff du bloc (réutilisation, … | CLAUDE.md:96 | sur tout le diff (réutilisation, simplification, efficacité, altitude) |
| c5438221 | 4. Vérifications rapides (lint, `fe:check`, `lint:env`, `lint:claude-md`), puis `mise … | CLAUDE.md:102 | fonction visible : courte séance avec l'utilisatrice |
| 349ca2c7 | 5. **Mutation** (gremlins) des paquets `protocol/*` touchés : efficacité … | CLAUDE.md:104 | **Mutation** (gremlins) des paquets `protocol/*` touchés |
| 6b994a35 | 6. **Porte complète** (`mise run gate -- <bloc>`, mesure … | CLAUDE.md:108 | seule sur la machine, dès qu'elle est libre |
| d778a9b7 | 8. **Seule la session intégratrice commite** (la session Claude … | CLAUDE.md:110 | **Seule la session intégratrice commite** |
| 4ec05572 | **Registre des exigences et points ouverts :** … | CLAUDE.md:115 | **Registre des exigences et points ouverts :** |
| e87a50d6 | - chaque demande de l'utilisatrice entre dans `docs/exigences.md` (date, … | CLAUDE.md:116 | seuls « où » et état changent, à chaque fusion |
| 207e9615 | - elle reçoit aussitôt **sa place dans le plan … | CLAUDE.md:118 | rattaché à un écran ou un mécanisme existant |
| b3981a01 | - **tout point ouvert, où qu'il soit** (exigence non … | CLAUDE.md:119 | porte l'identifiant d'un bloc de cette liste |
| 78411111 | **Cohérence de ce fichier (règle) :** toute modification de … | CLAUDE.md:122 | **Cohérence de ce fichier (règle) :** |
| d3bba8d4 | - une règle vit à un seul endroit : … | CLAUDE.md:122 | une règle vit à un seul endroit |
| ed93bbea | - tout ce qui est cité existe (tâches, chemins, … | CLAUDE.md:123 | tout ce qui est cité existe (`mise run lint:claude-md`, dans `ci`) |
| 8cc7faff | - tout ce qui est nouvellement écrit dans le … | CLAUDE.md:124 | les docs existantes restent en français, un ajout suit la langue du |
| 417d27a6 | - retirer une règle : sa raison et la … | CLAUDE.md:125 | retirer une règle : raison et date restent en une ligne |
| 8dd88285 | - après la modification, relire le fichier entier pour … | CLAUDE.md:126 | relire tout le fichier pour les contradictions |
| 9f877d6b | - avancer sans s'arrêter et enchaîner aussitôt sur le … | CLAUDE.md:132 | avancer sans s'arrêter, enchaîner sur le bloc suivant |
| 2d90949f | - trancher soi-même tous les choix, produit compris, hors … | CLAUDE.md:134 | trancher soi-même tous les choix, produit compris |
| a32a9147 | **Research-first :** toute réponse technique non triviale se fonde … | CLAUDE.md:141 | toute réponse technique non triviale se fonde sur des sources externes actuelles |
| a455809f | **Go moderne (règle) :** toujours la dernière version stable … | CLAUDE.md:147 | dernière version stable de Go |
| 308594eb | - énoncer ses hypothèses avant d'agir ; dans le … | CLAUDE.md:152 | énoncer ses hypothèses avant d'agir |
| b10c5a2c | - modifications chirurgicales : chaque ligne changée se rattache … | CLAUDE.md:153 | modifications chirurgicales, chacune rattachée à une exigence ou une porte |
| dcf1b53f | **Cohérence de l'interface :** une fonctionnalité nouvelle s'intègre à … | docs/ux-principles.md:159 | s'intègre à l'existant, jamais en |
| 60bb673d | - mêmes composants, jetons et motifs Adwaita (barre d'en-tête, … | docs/ux-principles.md:160 | mêmes composants, jetons et motifs Adwaita |
| 0304d79f | - place dans un panneau ou un menu existant … | docs/ux-principles.md:162 | place dans un panneau ou un menu existant avant d'en créer un |
| cb8a4539 | - revue de cohérence visuelle avant la fusion (règle … | docs/ux-principles.md:163 | revue de cohérence visuelle avant la fusion |
| 659faccb | - règles de `docs/ux-principles.md` et leurs preuves exécutables (jetons … | docs/ux-principles.md:165 | règles de ce document et leurs preuves exécutables |
| 234208c1 | **Performance mesurée :** tout changement touchant la performance d'un … | CLAUDE.md:169 | se prouve avec benchstat |
| 4b16d772 | **Tâches longues (règle) :** toute tâche de plus de … | CLAUDE.md:175 | toute tâche de plus de 2 minutes ou en arrière-plan |
| 55ebb146 | - sortie dans un journal du scratchpad (`cmd > … | CLAUDE.md:178 | sortie dans un journal du scratchpad |
| b5e12dca | - Monitor armé aussitôt avec `scripts/watch-log.sh LOG [secondes]`, réarmé … | CLAUDE.md:179 | `scripts/watch-log.sh LOG [secondes]`, réarmé jusqu'à la fin |
| 65b8f6cf | - les scripts longs écrivent leur progression ligne à … | CLAUDE.md:181 | un script long écrit sa progression ligne à ligne |
| 2c6e805c | - l'utilisatrice est tenue au courant **au fur et … | CLAUDE.md:183 | toutes les 5 minutes : ce qui tourne |
| 12d8fb5e | - un échantillonneur ou une surveillance s'arrête seul quand … | CLAUDE.md:186 | une surveillance s'arrête seule quand ce qu'elle observe disparaît |
| a90cbd72 | - la vie d'une tâche se vérifie avec `rtk … | CLAUDE.md:188 | la vie d'une tâche se vérifie avec `rtk proxy pgrep -af …` |
| 04c58db0 | - au plus 2 tâches lourdes à la fois, … | CLAUDE.md:194 | chacune dans un cgroup plafonné à 8 Go sans swap |
| 49e87f4f | - les tâches mise `test`, `test:ci`, `test:py`, `fe:check`, `cover`, … | CLAUDE.md:196 | `fe:check`, `cover`, `e2e*` et `mutate:go` l'appellent |
| 063cbb87 | - le hook `heavy-guard.sh` refuse toute commande de test … | CLAUDE.md:198 | `heavy-guard.sh` refuse toute commande de test non plafonnée |
| 81170c83 | - une mesure (perf native, netsim, porte complète) a … | CLAUDE.md:201 | a la machine à elle |
| 2c8ecab0 | **Règle :** pour chaque tâche (agent, sous-tâche, skill, revue, … | CLAUDE.md:207 | le modèle le moins cher et l'effort le plus bas |
| 9913b153 | / Brouillons (message de commit, traduction i18n), tri de … | docs/executors.md:96 | Groq → Cloudflare Workers AI → free OpenRouter → paid OpenRouter |
| becf4914 | / Revue adverse avant commit, de spécification ou de … | docs/executors.md:105 | an Orca Grok worker (`--agent grok`, subscription, 2026-12-13) |
| 571fb53e | / Implémentation guidée par une porte, sans crédit / … | CLAUDE.md:219 | worker Orca opencode (`scripts/opencode-free.sh`) |
| d3173cd7 | / Relire un diff Go / `go-reviewer` (premier passage), … | CLAUDE.md:225 | `go-reviewer`, puis la session Opus |
| 301a3165 | **OpenRouter, même règle :** une revue passe par `scripts/review-or.py` … | CLAUDE.md:231 | revue par `scripts/review-or.py`, jamais `scripts/claude-or.sh` |
| 03761d89 | **Sonnet ne fait pas foi (règle de l'utilisatrice, 2026-11-03) … | CLAUDE.md:234 | code de Sonnet relu par Opus avant fusion |
| 3e26a54c | **Boucle principale (Opus) :** … | CLAUDE.md:238 | **Boucle principale (Opus) :** elle orchestre et lit peu |
| 9ac7a36b | - elle orchestre ; débogage, lecture de journaux et … | docs/executors.md:30 | it orchestrates; debugging, log reading and large conflicts |
| 0723aa68 | - lire peu : jamais un fichier déjà en … | docs/executors.md:31 | it reads little: never a file already in context |
| f7081c19 | - briefs d'agent courts, rapports de 10 lignes au … | docs/executors.md:33 | agent briefs are short, reports at most 10 lines |
| e0ee80b2 | - réponses à l'utilisatrice brèves, en français (le reste … | CLAUDE.md:240 | réponses à l'utilisatrice brèves, en français, chacune compréhensible seule |
| 16a08b8d | - jamais le mot-clé de commit de git dans … | docs/executors.md:35 | never the git commit keyword in a command |
| fbf45d89 | - Mesure native sur machine chargée (CI en parallèle … | docs/pitfalls.md:11 | A native measurement on a loaded machine |
| 1fb32f87 | - `gates/guard-overrides.json` est indexé par empreinte de contenu : … | docs/pitfalls.md:39 | `gates/guard-overrides.json` is indexed by content hash |
| d727d5e2 | - Messages entre pairs fabriqués en test : `encodeCBOR` … | docs/pitfalls.md:92 | Peer messages built in a test: `encodeCBOR` |
| b652ea9a | - gremlins : - il marque « non couvertes … | docs/pitfalls.md:19 | gremlins marks the conditions of a `case` |
| 102f97b1 | - Avant de supprimer un worktree ou un dossier, … | CLAUDE.md:251 | avant de supprimer un worktree ou un dossier, lister aussi les ignorés |
| 07bb1308 | - Worktrees (≈ 1 Go chacun ; OOM global, … | CLAUDE.md:250 | au plus un par bloc actif, créé par `scripts/worktree.sh <bloc> [base]` |
| a58a1152 | - Un bloc se commite sur sa branche dans … | docs/pitfalls.md:69 | A block is committed on its branch in its worktree |
| 6d2ee2c9 | - Flux d'E/S simulé : `io.BytesIO`, jamais un `MagicMock` … | docs/pitfalls.md:90 | Simulated I/O stream: `io.BytesIO` |
| 14138e98 | - Lancer l'application (test, parcours d'interface) exige `INKWELL_DOCS` et … | CLAUDE.md:253 | Lancer l'application (test, parcours d'interface) exige `INKWELL_DOCS` |
| 302d7e7b | - Une porte a une échéance (`max_minutes`, règle G-1 … | docs/pitfalls.md:33 | A gate has a deadline (`max_minutes` |
| a9733a42 | - La porte d'un bloc qui touche l'arrivée d'un … | docs/pitfalls.md:77 | That gate contains the network-simulation scenario |
| 88db55a9 | - En début de session, regarder la CI GitHub … | CLAUDE.md:247 | En début de session, regarder la CI de `main` |
| 16957aa9 | - Tout bloc qui change un chemin hors de … | docs/pitfalls.md:47 | A block that changes a path outside the closed list `exempt()` |
| 90e374dc | - `testdata/rapid/` contient des cas d'échec **versionnés**, rejoués en … | docs/pitfalls.md:83 | `testdata/rapid/` holds **versioned** failure cases |
| 49f9e6e8 | - Des tests réécrits par un agent peuvent perdre … | docs/pitfalls.md:94 | Tests rewritten by an agent can lose a check |
| 9e5b5b22 | - Pièges d'Automerge et d'automerge-repo (acteurs dérivés, `source` toujours … | docs/pitfalls.md:101 | Traps of Automerge and automerge-repo |
