# Méthode : tout spécifier en exécutable, puis implémenter avec des modèles légers

Date : 2026-11-08. Décision de l'utilisatrice : « définir tous les trucs comme des vecteurs ou du TLA
pour que même des modèles simples y arrivent ; bien spécifier, être sûr que ça va fonctionner ; ensuite
l'implémentation peut être faite par des modèles plus légers ». Crédit OpenRouter : ~9,40 $, sans
recharge ; à n'utiliser qu'à très bon escient.

## Constat qui fonde la méthode

Les étapes 2 et 3 d'ADR 0034 ont été implémentées par des modèles gratuits (DeepSeek V4.1 Flash,
Nemotron Ultra) et validées, parce que tout y était **exécutable** : vecteurs étagés, modèle TLA+, porte
figée. Les erreurs vues ailleurs (agent qui n'écrit rien, test affaibli `innerText` → `textContent`,
retouches hors périmètre, affirmations non vérifiées) ont toutes été arrêtées par une machine ou par la
relecture du diff. La concurrence (6 courses trouvées dans `amSync` par Opus alors que tous les tests
passaient) est ce qu'un modèle léger ne voit pas : elle doit devenir exécutable avant le code.

## Les quatre formes de spécification exécutable

1. **Vecteurs** (`protocol/vectors/*.json`, étagés par `enforce`) : entrée → verdict, lus par les deux
   exécuteurs (Go `protocol/conformance`, TS `@inkwell/protocol`).
2. **Modèles TLA+** (`docs/protocol/tla/`) vérifiés par `mise run tla`, avec des **mutants** qui doivent
   échouer (preuve que le modèle mord).
3. **Traces de modèle → vecteurs** : TLC produit des comportements (suites d'états et d'actions) ; un
   générateur les écrit en vecteurs, rejoués sur l'automate Go pur. Le code est ainsi vérifié contre le
   modèle formel lui-même, pas seulement contre des exemples choisis.
4. **Tests à modèle** (`rapid` `StateMachine`, fast-check `commands`) : un modèle de référence pur et
   minuscule ; l'implémentation doit produire les mêmes observations sur des suites d'opérations
   aléatoires, avec rétrécissement des contre-exemples.

## Trous à combler, étape par étape (avant leur implémentation)

| Étape | Déjà exécutable | À écrire d'abord |
|---|---|---|
| 4 `sync2`, règles I/B/A/R/T/W | 47 vecteurs de codec (`compat.json`, `session.json`) ; TLA+ `RepoGen` | générateur de traces `RepoGen` → vecteurs `rule_trace` ; automate Go pur des règles qui les rejoue |
| 5 boucles non bloquantes, vrac | 2 vecteurs (`bulk+expect`) | tests à modèle : P3 non-blocage (un pair lent n'arrête personne), persistance avant diffusion, P8 parts réservées ; vecteurs de tailles adaptatives |
| 6 pont, crédits, règles L/H, LARGE | 5 vecteurs (`bridge_envelope`) ; TLA+ `ConnCredit` | modèle du crédit A.1 (TLA+ ou `rapid`) et ses traces ; règles L/H ; objet LARGE §11.2 (P6 : exactement `size` octets, réservés avant lecture) |
| 8 SET et objets ADR 0031 | 25 vecteurs d'objets | modèle du curseur SET (convergence, bornes) ; propriété P7 (pli identique dans tout ordre) |

## Répartition des modèles

| Travail | Qui | Pourquoi |
|---|---|---|
| Écrire les spécifications exécutables (vecteurs, TLA+, modèles de référence, générateurs de traces) | Claude Opus (session principale) | jugement, sécurité, concurrence |
| Relecture adversariale d'une **spécification** de sécurité ou de concurrence | Opus 5.5 via OpenRouter, un seul appel ciblé (< 1 $) | seul contrôle non mécanisable ; budget compté |
| Implémentation jusqu'à ce que la porte passe | modèles gratuits via `scripts/opencode-free.sh` (Nemotron Ultra, North Mini Code ; DeepSeek Zen si quota) | tout est tranché par la porte |
| Travail mécanique (format, docs, recherche dans le code) | sous-agents Haiku, ou modèle gratuit | coût minimal |
| Vérification de chaque diff | Claude (session principale) | périmètre, tests intacts, affirmations vraies |

## Règles de vérification d'un diff produit par un modèle léger

1. Périmètre : aucun fichier hors de ceux que nomme le plan de l'étape (sinon justifié ou retiré).
2. Tests : aucune assertion existante affaiblie (`innerText` → `textContent`, seuil élargi, `skip`,
   tolérance ajoutée) ; les nouveaux tests échouent sur l'ancien code.
3. Affirmations du résumé : chacune revérifiée par une commande (« test instable », « déjà fait »…).
4. Porte complète relancée par Claude avec la commande officielle, régressions comprises.

## Budget OpenRouter (~9,40 $)

Uniquement des relectures en un appel d'Opus 5.5 sur une spécification (pas sur du code généré, que
les portes jugent) : sécurité (étapes 4 et 6 : préambules, crédits, règles L/H), et la spec du SET.
Estimation : 4 à 6 relectures, ~1 $ chacune ; le reste en réserve. Jamais d'agent payant en boucle.

## Outils formels retenus (accord de l'utilisatrice, 2026-11-08)

Rappel : une méthode formelle prouve le **modèle** dans les bornes choisies ; l'écart avec le code se
ferme en rejouant les traces du modèle sur le code, ou en prouvant le code lui-même.

| Partie | Outil | Garantie |
|---|---|---|
| Concurrence réseau (générations, crédits, sessions) | TLA+ / TLC + traces rejouées sur l'automate Go | invariants dans l'espace exploré ; code conforme au modèle |
| Confiance, rôles, admission, arborescence, suppression sur accord (ADR 0023, 0030, 0031) | Alloy 6 | pas de contre-exemple jusqu'à la borne (élévation de privilège, cycle, homonyme) |
| Go pur et critique (`protocol/sig`, codecs, bornes §16) | Gobra (essai) | preuve sur le code : pas de panique, de débordement, de course ; contrats |
| Formats du fil | CDDL + vecteurs | conformité à la grammaire |
| Automates de l'interface (S13) | statecharts XState + tests générés depuis le modèle | tout état et toute transition exercés |
| Convergence CRDT | propriétés (fast-check) sur notre usage d'Automerge | convergence sur les suites aléatoires |

Ordre : Alloy (confiance et arborescence) → traces TLA+ (étapes 4–6) → essai Gobra → XState (S13).
Outils de développement uniquement (Java pour TLC, Alloy, Gobra), épinglés par SHA-256, jamais livrés.

## Usage garanti (2026-11-08)

- `mise run formal` (TLA+ et Alloy, mutants compris) et `mise run lint:env` sont dans `mise run ci`,
  donc dans chaque push et dans la CI GitHub (Java 17 du runner).
- Chaque porte d'étape du protocole (P4 et suivantes) contient : les vecteurs à l'étape courante en Go
  et en TS ; `mise run formal` ; un critère de mutation (gremlins) sur les paquets `protocol/*`
  touchés, efficacité ≥ 95 %, survivants justifiés comme équivalents dans le résumé.
- La conformité de la CI tourne à l'**étape courante** (constante partagée Go/TS, relevée à chaque
  étape), plus seulement dans les portes : une régression d'une étape passée échoue à la CI.
- `CLAUDE.md` porte la règle pour tous les agents (Claude, Codex, opencode).

## Couverture formelle : existant et à venir (état au 2026-11-08)

Constat : les modèles formels écrits jusqu'ici décrivent surtout du **futur** ; le code déjà livré n'est
presque pas formalisé. Deux listes, chacune avec son lien modèle ↔ code (instances ou traces du modèle
→ vecteurs que le vrai code doit reproduire), ajouté à `mise run formal` donc à la CI.

**Déjà produit (formalisation rétroactive, par risque) :**

| Ordre | Brique livrée | Modèle à écrire | Lien au code |
|---|---|---|---|
| 1 | Liste de membres et rôles (ADR 0017, `protocol/trust`) | Alloy : règles 1–5, S1–S3, scellement | instances → vecteurs de pli, en plus de `fold.json` |
| 2 | Admission et couverture (ADR 0031, `frontend/src/net`) | Alloy ou TLA+ selon la concurrence | traces → tests de `admission.ts` / `coverage.ts` |
| 3 | Écriture différée Automerge (`amSync`, L3) | test à modèle fast-check contre une référence Automerge directe | suites d'éditions concurrentes, pairs compris → QA1 |
| 4 | Arborescence par chemins (`internal/project` `checkTree`, `ApplyTree`) | Alloy : collisions, profondeur, propriété des fichiers | instances → vecteurs de `checkTree` |
| 5 | Bac à sable tinymist (L1 : Landlock, seccomp) | table de politique vérifiée | chaque appel et chaque chemin testé autorisé/refusé |
| 6 | Magasin BLAKE3 et Bao (`internal/blob`) | propriétés | une tranche falsifiée est toujours rejetée |

**À produire (le modèle d'abord, puis le code) :**

| Lot | Modèle | État |
|---|---|---|
| Protocole étapes 4–6 | TLA+ `RepoGen`, `ConnCredit` + traces → vecteurs | modèles prêts, traces à générer |
| Protocole étape 8 (SET) | modèle du curseur SET | à écrire |
| G-0b (index par nœuds, ADR 0023) | Alloy `Tree.als` (prêt), `Registry.als` (prêt) → vecteurs de la porte G-0b | à relier au code quand il sera écrit |
| Décisions d'administration (ADR 0030) | Alloy `Decisions.als` (prêt) | code à venir |
| S13 (interface) | statecharts XState | à écrire |
- Chaque porte de bloc contient le critère `simplify-report` :
  `test -s gates/<bloc>/SIMPLIFY.md` (rapport `/simplify` versionné : constats, appliqué, écarté).
- Seule la session Claude commite ; `scripts/opencode-free.sh` injecte « ne jamais commiter ni
  stasher » dans chaque consigne déléguée.

## Iteration loop and gate shape (2026-11-12)

- **Inner loop, every iteration (minutes):** the tests of the changed packages and their direct consumers, the
  defect's named tests, `scripts/netsim/mutants.py --check <block>` and the relevant Go mutant.
- **Smoke before any full gate (20–30 min):** the block's slowest acceptance at minimum size (e.g. netsim
  scenario 5 strict, seeds 1 2 3, one repeat each). The full gate runs only on the final candidate, alone on the
  machine (night queue).
- **New gates:** criteria ordered fail-fast (structure and named tests, Go mutants → model → integration → long
  repeats and native perf); blocks split on real boundaries (spec/model, pure module, product wiring, UI,
  network acceptance); `regression` names only the maximal gates of its closure (a gate already chained by
  another is not named again). Frozen gates are never rewritten for this.


## Freeze rehearsal and two method lines (block FR1, 2026-12-22)

A gate is rehearsed by the machine before its freeze: `python3 scripts/gate.py --rehearse <lot>` runs every criterion
verbatim on the base plus the freeze delta (each `red` criterion red for its declared reason, outside the worktree)
and on the witness (each required criterion green), then writes `gates/<lot>/REHEARSAL.md`; rule G-5 recomputes that
verdict from the logs at pre-commit (`--check-freeze`), at `pregate` (`--preflight`) and at gate start
(`docs/plans/2026-12-21-fr1-freeze-rehearsal.md` § 4.5). Two method lines go with it (FR1 § 4.6):

- **Shape:** a criterion has one expectation. A regression run green on the base is its own `expect = "pass"`
  criterion, never a step behind a `set -e` red step.
- **Caps:** every cap is at least 1.5 x the longest green run of that criterion measured three times (base or witness,
  through heavy.sh as the gate runs it, the heavy.sh slot wait left out); a criterion green in neither half is
  `unmeasured` in REHEARSAL.md, and its first gate run above cap / 1.5 re-splits the block, a cap is never raised.
