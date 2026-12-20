# CMD1 — CLAUDE.md trimmed without losing a rule

Tier: light (tooling, docs). Block row: `PROGRESS.md` CMD1. Requirement: W114. Origin: the
`/claude-md-management:claude-md-improver` audit of 2026-12-20 (78/100; conciseness 6/15).

## Need

`CLAUDE.md` holds about 5,400 words (about 9,000 tokens). Every turn of every session, and every subagent that loads
it, reads all of it. Much of it repeats a single source that already exists: the method v2 summary repeats
`docs/plans/2026-11-12-method-v2.md`; the executor details repeat `docs/executors.md`; long pitfall entries repeat
their plans. This breaks the file's own rule (« une règle vit à un seul endroit »). It also dilutes attention: every
line costs a little on every task, relevant or not [ctx].

## Design

- **Target:** `CLAUDE.md` at most 3,200 words, about 40 % less (a section-by-section estimate reaches about 3,050
  without dropping a rule; 3,000 would leave no margin). Every rule stays reachable: either in `CLAUDE.md`,
  condensed, or in one named document that `CLAUDE.md` points to with the condition for reading it (« avant de
  toucher l'interface : … »). This is progressive disclosure, the approach Anthropic now recommends for agent context
  [ctx].
- **What stays in full:** the commands; the invariants; the definition of « fini » (steps named, detail in
  `scripts/block_done.py` and the method); the closed list of the owner's decisions; the golden rule; the routing
  rule and its table; the safety rules that cost a crash or a leak when missed (memory caps, long tasks, worktrees,
  `INKWELL_HOME`). A model must know these before it knows it needs them.
- **What moves:** detail that a pointer can reach at the moment it is needed:
  - the method v2 summary keeps one line per rule number; the text is already in the method;
  - the pitfalls that concern one tool (gremlins, Automerge, netsim, rapid) move to `docs/pitfalls.md`, a new
    English document with one section per tool, linked from `CLAUDE.md` with when to read each section;
  - the interface coherence detail moves to `docs/ux-principles.md`;
  - the executor fallbacks move to `docs/executors.md`.
  Each one is reached through a pointer that states when to read it.
- **Not used:** path-scoped rules (`.claude/rules/*.md` with `paths:`). They load only when a matching file is
  read, but their frontmatter is reported to load silently in some versions [rules]. Codex, Gemini and opencode,
  which enter through `AGENTS.md`, do not read them at all. A rule that silently fails to load is a lost guarantee.
- **The Orca paragraph** is not touched. Whether the practice or the rule moves is ORC2's question.
- `HOT_PATHS:` stays verbatim: `scripts/perf/regression.py` reads it.
- **Section names that others cite stay.** The hooks (`.claude/hooks/*`) and `AGENTS.md` cite these sections by
  name: « Commandes », « Architecture », « Processus », « Définition de « fini » », « Cohérence de ce fichier »,
  « Règles de travail », « Tâches longues », « Mémoire », « Routage des modèles », « Pièges connus ». Each stays a
  heading or a bold label. `AGENTS.md` names `docs/pitfalls.md`, because Codex, Gemini and opencode only follow
  `AGENTS.md` → `CLAUDE.md`.

Section budget, in words: the estimate the review checks against the result.

| Section | Before | After (about) |
|---|---|---|
| header, commands, architecture, invariants | 1,000 | 850 |
| Processus: method v2, Orca, « fini », register, coherence of this file | 1,390 | 700 |
| Règles de travail: autonomy, research, Go, discipline, interface, performance, long tasks, memory | 1,280 | 750 |
| Routage: rule, table, OpenRouter, Sonnet, main loop | 760 | 430 |
| Pièges connus | 920 | 300 |
| total | 5,380 | about 3,050 |

## Proof of no loss

`scripts/claude_md_moves.py` (new, reusable for any later trim):

- It splits a `CLAUDE.md` into units: a paragraph, a list item with its continuation lines, a table row, a fenced
  block. Each unit's id is the first 8 hex digits of the SHA-256 of its whitespace-normalised text.
  - A list item includes its nested children and continuation lines (any more-indented line).
  - A table's header row is a unit; its separator row is not.
  - Headings are not units: their names are checked by the gate's structure criterion.
- `--base <commit>` lists every unit of the base version whose normalised text equals no unit of the current file.
  Units are compared whole, so a short unit cannot hide inside a longer one.
- **The base** is the parent of the block's freeze commit (`git log --grep '^gates(CMD1): freeze'`). That commit
  sits on top of CYC1b, so CYC1b's own lines are in the base and must be accounted for like any other. The gate runs
  only after CYC1b is merged and CMD1 is rebased onto `main`.
- Each listed unit must have a row in `gates/<lot>/MOVES.md` (`| id | excerpt | target | anchor |`). The anchor is
  four or more words of the target, copied verbatim; the script finds it within two lines of the target line, so a
  row that points at the wrong line, or one that drifts after a later edit, fails. The target is one of:
  - `path:line` of an existing line that carries the rule;
  - `CLAUDE.md:line` (the current file) where it was condensed;
  - `retired: <reason>, <date>`, the retirement procedure of « Cohérence de ce fichier ». CMD1 retires none.
- The script fails on a missing row, a target file or line that does not exist, or a row whose id matches no
  removed unit (a stale table).

The script proves that every removed unit is accounted for. That the target carries the same rule is a reading
question, so the cross-family review checks it, row by row.

## Named tests (`scripts/claude_md_moves_test.py`)

- CM-1: an unchanged file lists no removed unit and passes with an empty table.
- CM-2: a removed list item without a row fails and prints its id and excerpt.
- CM-3: a row whose target is `path:line` passes when the line exists, and fails on a missing file or a line past
  the end.
- CM-4: a stale row (an id that matches no removed unit) fails.
- CM-5: units are paragraphs, list items with their continuation lines, table rows and fenced blocks. Rewrapping a
  unit (whitespace only) does not remove it.
- CM-6: `retired:` needs a reason and a date; its anchor column stays empty. An id that is not 8 lowercase hex
  digits fails.
- CM-7: an anchor missing from the target's line (±2) fails, and so does an anchor of fewer than four words.
- CM-8: a removed short unit whose text still sits inside a longer kept unit is listed as removed.

## Review

Light tier. A blind Opus review of the spec and the gate before the freeze. A cross-family review of `MOVES.md`
against the two versions after the trim: Codex, or Gemini through `agy` when Codex is out. That reviewer reads each
row and says whether the target carries the same rule. `REVIEW.md` « ## Moves » gives one line per MOVES id
(`- <id>: ok` or `- <id>: lost <what>`), and its reviewer is Codex, GPT, Gemini or Grok; the gate checks both.

## Sources

- [ctx] Anthropic, « The new rules of context engineering for Claude 5 generation models »
  (https://claude.com/blog/the-new-rules-of-context-engineering-for-claude-5-generation-models): from « put it all
  upfront » to progressive disclosure; reference detailed instructions from CLAUDE.md.
- [mem] Claude Code docs, « Manage Claude's memory » (https://code.claude.com/docs/en/memory): CLAUDE.md loads in
  full at session start; imports and rules files.
- [rules] anthropics/claude-code issue #17204 (https://github.com/anthropics/claude-code/issues/17204):
  `.claude/rules` `paths:` frontmatter reported not to load in several configurations.
