# CMD1 simplify

Reviewer: Claude Opus (integrating session), with three parallel cleanup reviewers (reuse and simplification, and
efficiency, on Sonnet; altitude with the blind code review, on Opus), on the block diff: scripts/claude_md_moves.py,
its tests, mise.toml, AGENTS.md, docs/README.md, and the CLAUDE.md trim.

## Applied

- `units()` has one branch per line kind and no dead condition. A shared `SEP` regex is the one definition of a
  table separator, and nested fences and tables stay in their list item.
- `table_rows()` splits cells instead of a three-group lazy regex, and reports malformed rows instead of skipping
  them. A skipped row would otherwise show up as a misleading « removed without a row ».
- `retired_problem()` uses `rpartition` and `date.fromisoformat` instead of a double-lookahead regex.
- `check()` drops the `None` sentinel. Each row is one flat `if/elif` chain.
- Tests: a `HEADER` constant replaces five literals, and CM-3 runs the script once per result instead of twice.
- CLAUDE.md, after the cross-family review:
  - the Codex hook list is explicit again, with « aussi pour un worktree »;
  - two rules used at every push are back in « Boucle principale » (`scripts/qpush.sh`; never git's commit keyword in
    a command that is not a commit);
  - the « Mémoire » rule now matches `.codex/hooks/codex-guard.sh`: Codex is capped by `heavy-guard.sh`, only
    opencode escapes it. The old text contradicted the header.

## Set aside

- Reuse an existing markdown splitter, row parser or git-show helper: none fits (`inventory._items` parses
  requirement lines), and importing a sibling under `python3 -I` costs more than the four lines it would save.
- Cache target file reads, or run the tests in-process: a few milliseconds per gate and about one second per
  `test:py`. Not worth the extra code.
- Compare the excerpt column with the unit: it is a reader aid, and the id is the key the check relies on.
- `--ids` for the gate to read: the gate is frozen with its own row regex. The script now refuses any row that
  regex would not see (`ROW_START`), so both see the same rows.
- Path-scoped `.claude/rules`: see the plan (silent loading failures reported; invisible to Codex, Gemini and
  opencode).

## Verified

- CLAUDE.md: 5,377 → 3,200 words. All 90 removed units are accounted for (`claude_md_moves.py`, exit 0). Codex
  judged every row ok (REVIEW.md « Moves »).
- `lint:claude-md` passes, as does the gate's structure criterion (labels cited by the hooks and AGENTS.md,
  HOT_PATHS, pointers).
- scripts/claude_md_moves_test.py: 9 tests OK. Manual mutants: 13 of 13 killed (heading rule, confinement, fence
  length, item nesting, id collision, duplicate row, row shape, retired reason, retired date, anchor length,
  whole-unit match, separator, id format).
- After the rebase on main (CYC1b merged): `git range-diff` shows the code commit unchanged (`=`); the freeze commit
  differs only in its PROGRESS « Travaux en cours » line (the CYC1b worktree line dropped). The one later change,
  `gates/guard-overrides.json`, rekeys the two `mise.toml` overrides because the base-guard hash now excludes
  CYC1b's `test:py` edit. A word diff against main shows `scripts/claude_md_moves_test.py` as the only addition, and
  the reasons are unchanged. Nothing in this delta was left for `/simplify` to act on.
