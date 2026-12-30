# inkwell — consignes du projet

État courant, reste et suite : `PROGRESS.md` (seul état courant) ; place de chaque information, une seule :
`docs/README.md`. Tout se lance par `mise run …`. Codex, Gemini et opencode entrent par `AGENTS.md` (et
`GEMINI.md`), carte qui renvoie ici sans recopier les règles. Garde-fous automatiques :
- hooks git (`.githooks/pre-commit`) : nettoyage → secrets → vulnérabilités → Biome (`fe:check:staged`) → style Go
  → **attestation `/simplify`** liée au diff indexé exact (« fini », étape 3) ; `--no-verify` en urgence seulement,
  par la personne (un agent : refusé par `git-guard.sh`) ;
- hooks Claude (`.claude/settings.json` ; rôle en tête de chaque script) : `pre-commit-simplify.sh`,
  `git-guard.sh`, `heavy-guard.sh`, `route-guard.sh`, `long-task-monitor.sh`, `gate-freeze.sh`, `gate-intact.sh`,
  `post-edit-check.sh`, `research-grounding.sh`, `worktree-guard.sh` ;
- hooks Codex (`.codex/hooks.json`, lus dans l'arbre principal, aussi pour un worktree) : `pre-commit-simplify.sh`,
  `git-guard.sh`, `heavy-guard.sh`, `gate-freeze.sh`, `gate-intact.sh`, `post-edit-check.sh`, `worktree-guard.sh`,
  appliqués par `.codex/hooks/codex-guard.sh`.

## Commandes (toutes via mise)

```bash
mise run setup           # outillage et hooks git
mise run test            # tests unitaires Go | mise run test:watch (TDD)
mise run sidecar:fetch   # typst + tinymist (SHA-256 épinglés, à la construction) ; -- -target all
mise run lint            # golangci-lint v2 | mise run fmt
mise run cover:check     # couverture (COVER_MIN=85)
mise run ci
mise run bench:baseline  # puis changement, puis mise run bench:compare (benchstat)
mise run scan:code       # gosec + govulncheck | scan:secrets | scan:sbom (grype)
mise run clean
mise run mutate:go -- ./internal/trust   # mutation (gremlins), mémoire plafonnée
INKWELL_GOFLAGS=-exec=$PWD/scripts/memcap.sh mise run mutate:go -- ./internal/trust  # + plafond par test (INKWELL_AS_LIMIT)
mise run done -- <bloc>  # « fini », dans l'ordre ; --skip-gate = boucle rapide
mise run gate -- <lot>   # porte figée gates/<lot>.toml ; mesure native : INKWELL_NATIVE_PERF_RUN=1, machine au repos
mise run gate -- --resume <lot>  # même candidat : critères finis réutilisés, échec gardé, mesure native relancée
mise run formal          # TLA+ + Alloy, mutants compris ; Java ≥ 17
mise run pregate         # contrôles rapides (≈ 20 s) avant toute porte, `done` ou push ; lancé par `scripts/qpush.sh`
mise run lint:env        # toute variable lue est déclarée dans .env.reference
mise run lint:claude-md
mise run test:py         # tests Python de l'outillage | mise run fe:check (Biome, svelte-check, Vitest)
cd protocol && ../scripts/heavy.sh go test ./...   # module imbriqué : `go test ./protocol/...` depuis la racine échoue
INKWELL_PROTOCOL_STEP=N  # étape de conformité imposée (défaut : conformance.CurrentStep, relevé à chaque étape)
```

## Architecture

Éditeur de bureau collaboratif Typst/Markdown **sans serveur** (Wails v3, CodeMirror 6, Automerge, go-libp2p).
Finalité : `docs/conception.pdf` ; détail : `docs/architecture.md`, `docs/adr/` (à
lire avant de remettre une frontière en cause) ; briques : skill `inkwell-stack` ; Go : MCP gopls de `.mcp.json`
(`go_diagnostics` après chaque édition).

**Règle : conception moderne, modulaire, performante et sécurisée, « en béton armé » partout.** Preuve de chaque
principe : `docs/engineering-principles.md` (§ 0 pour toute fonction), lu avant de concevoir ou de revoir ; une
exception exige une ADR.

**Invariants — jamais violés sans nouvelle ADR :**
- Le CRDT vit dans la webview ; Go ne transporte que des **octets opaques** et n'importe jamais Automerge (ADR 0011) ;
  la convergence se teste en TypeScript.
- La synchronisation entre pairs passe par l'interface `Transport` de `internal/transport` ; seuls
  `internal/transport/p2p` et `protocol/libp2p` (étape 4 de l'ADR 0034) importent libp2p ; le rendez-vous
  d'invitation Wormhole est un canal séparé, limité à `internal/invite` (ADR 0032).
- Protocole public dans `docs/protocol/` (ADR 0034), chaque partie selon les dix points de `docs/protocol/README.md` ;
  le module `protocol` (cœur pur, sans E/S) n'importe rien d'inkwell, qui l'importe sans copie privée de ses codecs.
- Une source de vérité par chose : texte → Automerge, binaires → magasin BLAKE3, membres → liste signée, versions →
  go-git (projection).
- Tout octet venu d'un pair est vérifié (signature, rôle) et son décodeur est fuzzé.
- Pont webview ↔ Go = Streams Wails (aucun port local, ADR 0009) ; autres serveurs locaux : `127.0.0.1`, port
  éphémère, jeton comparé en temps constant, jamais logué.
- Une instance par profil : verrou noyau et transfert par socket local privé au même utilisateur, jamais la « single
  instance » de Wails ni un port (ADR 0037).
- Typst : jamais de téléchargement à l'exécution ; `typst` et `tinymist` épinglés (`internal/sidecar/manifest.json`),
  récupérés à la construction, embarqués, revérifiés (SHA-256) avant chaque lancement ; paquets `@preview` fournis ou
  dans `.typstdeps/` (ADR 0024).
- cgo est requis par Wails (Linux GTK4/WebKitGTK 6.0, macOS) ; builds natifs par OS en CI (ADR 0003).
- « pair » dans le code, « personne » dans l'UI ; zéro jargon dans l'interface (glossaire).
- Un paquet = un rôle, créé à l'étape qui en a besoin, jamais vide « pour plus tard ».

## Processus

**Par étape :** recherche en ligne (« Research-first ») → `superpowers:brainstorming` → plan dans `docs/plans/` →
chaque bloc selon la définition de « fini » → démontrer le critère de sortie.

**Méthode v2 :** seule source, `docs/plans/2026-11-12-method-v2.md` (règles 1-16, absence de Codex ou de Claude) ;
**Acceptation** (règle 7) sur l'arbre exact : critères propres de la porte, smoke, tests des paquets touchés.

**Orca (décision de l'utilisatrice, 2026-12-07) :** blocs, agents et vérifications passent par Orca (Run par bloc,
workers, worktrees créés par `scripts/worktree.sh`, automatisations à précondition), sans changer aucune règle de ce
fichier : correspondance et bilan dans `docs/plans/2026-12-07-orc1-orca-method.md`.

**Définition de « fini » d'un bloc (règle unique, quel que soit le modèle) :** bloc = lot, étape du protocole ou lot
d'outillage ; dans cet ordre, vérifié par `mise run done -- <bloc>` (`scripts/block_done.py`) :
1. **Spécifier d'abord, en exécutable**, selon le niveau de rigueur (`docs/engineering-principles.md` § 0) : vecteurs
   (`protocol/vectors`), modèles TLA+ (`docs/protocol/tla`) et Alloy (`docs/protocol/alloy`) avec mutants (agent
   `formal-modeler`), tests à modèle ; puis la porte `gates/<bloc>.toml` (skill `new-gate` ;
   `docs/plans/2026-11-08-spec-executable.md`), commitée **avant** le code, gelée une fois chaque commande lancée,
   rouge pour la bonne raison, capable de passer avec les vrais outils (où ils écrivent, ce qu'ils produisent).
2. **Implémenter** en TDD (`superpowers:test-driven-development`) dans le worktree du bloc jusqu'à ce que la porte
   passe ; un agent délégué ne commite ni ne stashe jamais ; aucune de ses affirmations (« déjà cassé »,
   « instable ») n'est crue sans preuve rejouée (par exemple sur un arbre d'avant le changement).
3. **`/simplify`** sur tout le diff (réutilisation, simplification, efficacité, altitude), dans le respect des
   invariants, portes et exigences, avant les vérifications (qui portent sur le code final) ; constats, appliqué et
   écarté dans `gates/<bloc>/SIMPLIFY.md` ; skills `go-style-guide`, `vuln-guard`, `secret-guard`, `simplify`,
   `helper-ergonomics` ; le marqueur du hook pre-commit atteste cette revue, jamais armé sans elle.
4. Vérifications rapides (lint, `fe:check`, `lint:env`, `lint:claude-md`), `mise run formal`, puis les tests (Go,
   frontend, `test:py`). Interface modifiée : skill `ux-walkthrough` (agent `ux-tester`) avant fusion et release ;
   fonction visible : courte séance avec l'utilisatrice, seule testeuse (SEQ consigné, R14), groupée par vague ; une
   séance en attente bloque R1 (ligne R1 de `PROGRESS.md`), pas `main`.
5. **Mutation** (gremlins) des paquets `protocol/*` touchés : efficacité ≥ 95 %, ou survivants équivalents justifiés
   dans `SIMPLIFY.md` (« mutation <paquet> ») ; un test nomme la règle de la spec qu'il prouve ; l'utilité se mesure
   à la mutation, pas à la couverture.
6. **Porte complète** (`mise run gate -- <bloc>`, mesure native comprise, portes imbriquées différées) en dernier,
   seule sur la machine, dès qu'elle est libre ; après un incident, `--resume` ne refait que l'inachevé.
7. Documents : `PROGRESS.md` (liste courante unique) et `docs/exigences.md` à jour.
8. **Seule la session intégratrice commite** (Claude s'il y en a une ; sinon « When Claude is absent » de la méthode
   v2, qui dit qui relit et atteste `/simplify`), après relecture du diff, sans lien de session (ni `Claude-Session:`
   ni URL de conversation, ni dans une PR ; règle de l'utilisatrice, 2026-10-31). Pousser chaque bloc commité (hors
   mesure en cours) : le push relance localement les contrôles dont le verdict peut changer (`ci:core`, le netsim
   étant prouvé par l'exécution GitHub) ; la copie propre est l'exécution GitHub, qui voit ce qu'un arbre chargé
   masque.

**Registre des exigences et points ouverts :** chaque demande de l'utilisatrice entre dès son arrivée dans
`docs/exigences.md` (date, où, état ; seuls « où » et état changent, à chaque fusion) et reçoit aussitôt **sa place
dans le plan global** (un lot de `docs/architecture/coherence.md` §5 et de la liste ordonnée de `PROGRESS.md`,
rattaché à un écran ou un mécanisme existant, jamais une « verrue »). **Tout point ouvert, où qu'il soit** (sept
sortes : `docs/plans/2026-11-17-inv1-inventory.md` § 3) porte l'identifiant d'un bloc de cette liste (branches et
worktrees dans « Travaux en cours ») ; `mise run inventory` le vérifie (dans `pregate`), `-- --report` les liste.

**Cohérence de ce fichier (règle) :** une règle vit à un seul endroit (compléter l'existante, jamais une seconde) ;
tout ce qui est cité existe (`mise run lint:claude-md`, dans `ci`) ; tout ce qui est nouvellement écrit (code,
nouveaux docs, commits, rapports) est en anglais, les docs existantes restent en français, un ajout suit la langue du
document ; retirer une règle : raison et date restent en une ligne là où elle vivait, ses citations sont retirées
(`grep`, lint), la mémoire de l'intégratrice est mise à jour ; ensuite, relire tout le fichier pour les contradictions
; audit périodique : `/claude-md-management:claude-md-improver`.

## Règles de travail

**Autonomie (règle, 2026-11-12, bornée le 2026-11-24) :**
- avancer sans s'arrêter, enchaîner sur le bloc suivant, le choix d'ingénierie pérenne avant la vitesse, dans les
  orientations du projet (règle d'or, « fini », invariants) ;
- trancher soi-même tous les choix, produit compris, hors la liste fermée, chacun consigné dans
  `docs/autonomous-decisions.md` (date, choix, raison, alternatives) pour les lui présenter quand elle demande où on
  en est ; elle réoriente alors ;
- elle seule décide (liste fermée, 2026-11-24) : un acte irréversible ou public (étiquette publique, publication, push
  vers un dépôt extérieur au projet, texte envoyé en amont), une dépense au-delà des budgets déjà accordés (méthode
  v2), le retrait d'une garantie promise ; on le lui demande et on avance sur le reste.

**Amélioration continue, du programme et du processus (règle de l'utilisatrice, 2026-12-22, précisée le
2026-12-29 ; W117) :** en autonomie et au fil de l'eau, dès qu'une amélioration juste et performante se présente,
l'intégratrice l'applique sans attendre qu'on la lui demande, qu'elle touche le programme (conception, performance,
sécurité, interface, dette) ou la façon de concevoir (méthode, portes, scripts, hooks, briefs, routage, sa propre
mémoire) ; au juste besoin démontré (une mesure, un écart constaté, une source), jamais une cérémonie de plus, et
jamais au prix d'une preuve ou d'une garantie. Mécanique : à chaque fusion, une rétrospective courte du bloc
(durées des étapes, écarts, attentes) ; chaque écart réel devient un script, un contrôle, un gabarit de brief, une
règle ou une mémoire, et corrige rétroactivement ce qui en découlait ; une amélioration du programme hors du bloc
en cours entre dans la liste de `PROGRESS.md` (bloc de cohérence) ou se fait sur-le-champ si elle en est la cause
racine ; le tout consigné dans `docs/autonomous-decisions.md` et dit en une ligne à l'utilisatrice.

**Research-first :** toute réponse technique non triviale se fonde sur des sources externes actuelles (web, GitHub via
`scripts/ghx.sh`, docs officielles), **puis va au-delà** (critiquer, envisager du neuf, comparer, recommander le
meilleur, citer) ; toute décision technique nouvelle s'écrit avec ses sources dans `docs/plans/` ou `docs/adr/` ; de
même pour un correctif, cause racine prouvée (solution reconnue d'abord ; retenu et écarté dans le commit ;
2026-12-04), et pour l'outillage : gagner du temps sans retirer de preuve.

**Go moderne (règle) :** dernière version stable de Go (`go.mod` des deux modules, `mise.toml`), montée à chaque
version, et ses nouveautés (skill `use-modern-go`) ; `go fix ./...` et le linter `modernize` chassent les idiomes
dépassés.

**Discipline de modification (d'après andrej-karpathy-skills, MIT) :**
- énoncer ses hypothèses avant d'agir ; dans le doute, vérifier dans le code ;
- modifications chirurgicales, chacune rattachée à une exigence ou une porte, sans nettoyage hors du périmètre ; mais
  cohérentes avec toute l'application : un doublon ou un cas spécial trouvé ailleurs est corrigé s'il est la cause,
  sinon inscrit en bloc de cohérence (règle 6 de `docs/engineering-principles.md` § 0) ;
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
`docs/ux-principles.md`, « Cohérence d'une fonctionnalité nouvelle ».

**Performance mesurée :** un changement de performance d'un paquet du chemin critique se prouve avec benchstat (skill
`go-benchmark` ; `-count` ≥ 10, `-benchmem`), gardé sur un gain significatif sans régression d'allocations ni de
débit ; ces paquets (ligne lue par `scripts/perf/regression.py`) :

HOT_PATHS: internal/blob internal/transport/frame internal/transport/mux internal/app

**Tâches longues (règle) :** toute tâche de plus de 2 minutes ou en arrière-plan (`done`, `gate`, `ci`, tests
complets, mutation, fuzz, mesure native, agent) est **toujours surveillée**, jamais attendue à l'aveugle ni sondée à
coups de `sleep` :
- sortie dans un journal du scratchpad (`cmd > LOG 2>&1; echo "exit $?" >> LOG`), Monitor armé aussitôt avec
  `scripts/watch-log.sh LOG [secondes]`, réarmé jusqu'à la fin : progression, **toute** signature d'échec (ERROR,
  FAIL, panic, OOM, 137, expirations, mesure nulle), silence (« stalled »), fin ;
- un script long écrit sa progression ligne à ligne ; un code de sortie non nul est toujours rapporté ;
- l'utilisatrice est tenue au courant **au fur et à mesure** (chaque étape, chaque résultat ; pendant une étape
  silencieuse, toutes les 5 minutes : ce qui tourne, depuis quand, dernier résultat) ; un échec est traité aussitôt ;
- ce qui peut durer plus que la session (porte complète, `done`) est lancé détaché
  (`setsid nohup bash -c "cmd > LOG 2>&1; echo \"exit \$?\" >> LOG" & disown`) ;
- une surveillance s'arrête seule quand ce qu'elle observe disparaît ; les processus restés actifs sont relevés à
  chaque point d'étape ;
- un rythme observé qui ne correspond pas à ce que le code prédit (durée par passage, charge, compte) est une
  anomalie : l'expliquer dans le code avant de réarmer une surveillance ou d'« attendre » (2026-12-29 : une mesure
  de 99 passages à 1 min chacun pour un fichier de tests de 2 s, réarmée au lieu d'être examinée ; cause : un
  `sleep` orphelin tenant les tuyaux capturés) ;
- la vie d'une tâche se vérifie avec `rtk proxy pgrep -af …` (le filtre rtk peut masquer des processus) ; un journal
  silencieux ne prouve pas la mort ; jamais de seconde exécution dans le même arbre avant la mort prouvée de la
  première.

**Mémoire (règle ; plantages globaux des 2026-10-26 et 2026-11-08) :** tout travail lourd (tests Go, Python et
frontend, couverture, bout en bout, netsim, mutation gremlins et Stryker) passe par `scripts/heavy.sh` :
- au plus 2 tâches lourdes à la fois, chacune dans un cgroup plafonné à 8 Go sans swap (un dépassement tue la tâche
  seule, pas la session) ;
- les tâches mise `test`, `test:ci`, `test:py`, `fe:check`, `cover`, `e2e*` et `mutate:go` l'appellent ; toute autre
  commande de test, à la main ou par un agent, passe par `heavy.sh` avec un `timeout` (seule voie depuis GE1,
  2026-12-21 : il retire aussi les `GIT_*` hérités ; `systemd-run` seul n'y suffit plus) ; `heavy-guard.sh` refuse
  toute commande de test non plafonnée (Claude, ses sous-agents, et Codex par `codex-guard.sh` ; opencode y échappe,
  d'où les tâches mise plafonnées) ;
- au plus 4 agents en parallèle ; mutation limitée à 4 workers et à un paquet à la fois ;
- une mesure (perf native, netsim, porte complète) a la machine à elle : `scripts/heavy.sh --exclusive` prend tous les
  créneaux et attend une machine au repos ; aucun agent ne lance de travail lourd pendant une porte complète ; pas de
  `taskset` sur les cœurs P et E.

## Routage des modèles et économie de tokens

**Règle :** pour chaque tâche (agent, sous-tâche, skill, revue, audit), le modèle le moins cher et l'effort le plus bas
qui gardent la qualité, choisis explicitement à chaque lancement (`model:` + `effort:` ; worker Orca : `--model` et
`--effort`, opencode `--model` seul ; sinon `route-guard.sh` refuse) ; chaque agent de `.claude/agents/` fixe son
niveau en en-tête. Ordre de coût (2026-12-07) : gratuit (OpenRouter `:free`, Gemini par clé, Groq), puis quota
d'abonnement déjà payé (Codex, Grok, Gemini `agy`) en worker Orca, puis Claude (Opus pour l'orchestration, la
sécurité et les relectures qui font foi), OpenRouter payant en dernier. Un modèle moins cher qui échoue à la porte ou
à la relecture rend la tâche au niveau au-dessus, jamais un critère assoupli.

| Tâche | Exécutant | Modèle / effort |
|-------|-----------|-----------------|
| Brouillons (commit, traduction i18n), tri de longs journaux | `scripts/llm.sh` : texte mécanique seulement, jamais secret, sécurité, conception ni revue de code | open-weight hébergé |
| Revue d'une autre famille, débat de conception, second avis | worker Orca Codex, puis Grok, Gemini `agy`, `scripts/review-or.py` ; jamais Opus seul pour un bloc complet | Gemini gratuit (une revue par diff final) ; OpenRouter ≤ 0,50 $ par point, un seul appel ciblé, si nécessaire |
| Implémentation guidée par une porte, sans crédit | worker Orca opencode (`scripts/opencode-free.sh`) | gratuit ; jamais de sécurité ; ne commite jamais |
| Implémentation difficile, diagnostic, catalogue de mutants | worker Orca Codex (`--model gpt-6-luna`, effort `medium`, `high` seulement pour un raisonnement de correction) | quota d'abonnement ; relu par Opus ; ne commite jamais |
| Vérifications (lint, tests, ci, scans), format trivial | `quality-runner` | Haiku / low |
| Docs, `PROGRESS.md`, messages de commit | `scribe` | Haiku / low |
| Recherche de code ou de fichiers | `explorer` (ou `Explore` intégré) | Haiku / low |
| Go et ses tests, refactorisations | `go-dev` | Sonnet / medium |
| Relire un diff Go | `go-reviewer`, puis la session Opus | Sonnet / medium, puis Opus / medium |
| Parcours d'interface comme une personne | `ux-tester` | Sonnet / medium |
| Algorithme nouveau, architecture | `architect` | Opus / high |
| Modèles TLA+ et Alloy, mutants (étape 1) | `formal-modeler` | Opus / high |
| Audit de sécurité approfondi | `security-auditor` | Opus / high (xhigh : audit final de release seulement) |

**OpenRouter, même règle :** revue par `scripts/review-or.py`, jamais `scripts/claude-or.sh` ; exécutants hors
Claude Code (lancement, ordre de repli) : `docs/executors.md`.

**Sonnet ne fait pas foi (règle de l'utilisatrice, 2026-11-03) :** code de Sonnet relu par Opus avant fusion, y
compris le correctif qu'un worker applique après une revue REJECT : relecture aveugle Opus du diff du correctif avant
le commit témoin (SB2p, 2026-12-30 : elle a trouvé un `--check` qui pendait encore 60 s) ; une revue qui compte pour
une fusion ou une porte est faite par Opus ou une autre famille forte, jamais par Sonnet seul ; Sonnet et Haiku
restent à l'exécution mécanique (vérifications, format, recherche).

**Boucle principale (Opus) :** elle orchestre et lit peu (`docs/executors.md`, « Claude Code ») ; elle pousse avec
`scripts/qpush.sh` ; jamais le mot-clé de commit de git dans une commande qui n'en est pas une (les hooks se
déclencheraient) ; réponses à l'utilisatrice brèves, en français, chacune compréhensible seule : quelle tâche et
pourquoi, où on en est, ce qui reste.

## Pièges connus

Avant de toucher un outil (mesure native, mutation, porte, fusion ou push vers `main`, worktree, netsim,
`testdata/rapid/`, tests, Automerge) : sa section de `docs/pitfalls.md`. Toujours valables :
- En début de session, regarder la CI de `main` (`gh run list --workflow ci.yml --branch main --limit 5`) : un `main`
  rouge passe avant tout bloc ; l'inscrire dans « Travaux en cours » de `PROGRESS.md` (`run <id>` … → bloc) jusqu'au
  vert, car `inventory` fait échouer `pregate` et tout push, même celui du correctif.
- Worktrees : au plus un par bloc actif, créé verrouillé par `scripts/worktree.sh <bloc> [base]`, retiré dès le bloc
  fusionné par l'intégratrice seule, avec `scripts/worktree.sh --remove <bloc>` (archive, puis retrait ; ORC2) ;
  avant de supprimer tout autre dossier, lister aussi les ignorés (`git status --porcelain --ignored`) et archiver
  hors du dépôt les modifications non commitées.
- Lancer l'application (test, parcours d'interface) exige `INKWELL_DOCS` et les dossiers de profil (`INKWELL_HOME`,
  avec les statistiques locales d'OBS1) pointés vers des dossiers temporaires vérifiés non vides avant chaque
  lancement : une variable vide retombe sur les vrais documents. `scripts/scratch.sh --app <nom> <commande>` les crée
  sur disque, les vérifie et les retire ; jamais de `mkdtemp` sous `/tmp` ni dans le scratchpad (en RAM).
