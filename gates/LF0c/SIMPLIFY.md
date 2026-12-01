# Diff: working tree of the LF0c worktree (on `79f84f1`, the gate's freeze)

Reviewer: Opus 5.5 (block session), `/simplify` checklist (reuse, simplification, efficiency, altitude) on
`frontend/patches/@lezer__markdown@1.8.1.patch` (the new hunk in both builds), `frontend/pnpm-lock.yaml`,
`frontend/src/editor/{lf0c.test.ts,lf0c-upstream.mjs}`, `frontend/src/editor/testdata/commonmark-lists.json`.
Standard tier; plan and gate reviewed blind by Opus before the freeze (7 points, all applied, `gates/LF0c/REVIEW.md`).

## Applied

- Reuse: the fix is one more hunk of the project's existing patch of `@lezer/markdown`, regenerated with
  `pnpm patch` / `pnpm patch-commit` (no file of the shared store edited in place); the lockfile's patch hash follows.
- Simplification: the item's emptiness is its own flag (`blankFirstLine`, cleared on the first non-blank content line
  that passes the indent check) instead of a count of children whose value depends on fragment reuse.
- The check script resolves `@lezer/*` from `frontend/` (`module.registerHooks`), so the unpatched and the patched
  packages share one `@lezer/common`, the condition of a fair comparison.

## Set aside

- Whitespace edits in LF0c-2: deleting a space at a line start exposes a second, separate defect of the same library
  (`FragmentCursor.moveTo` reuses a fragment starting exactly at the changed line) → LF0d, which puts them back.
- The library's own test suite: not shipped in its npm package; the vendored CommonMark examples and the project's
  equivalence corpus stand in for it.
- Reporting the defect upstream: public, the user's call (→ LF1).

## Verified

- LF0c-1 red before the hunk (the fresh parse gave an empty item and a top-level paragraph), green after; the minimal
  case's divergence is at offset 32 (the plan's draft said 38; every offset was scanned, 32 is the only one).
- LF0c-2: the 74 examples of « List items » and « Lists », more than 400 edits, green.
- `patch-applied` by hand: integrity matches the lockfile, both builds byte-equal to the installed ones, the
  unpatched package « differs », the patched one « equal »; `pnpm install --frozen-lockfile` passes.
- The highlight equivalence suite: 13 of 13 in 285 s; Biome clean on `src/editor` (two pre-existing warnings in
  `setup.ts`).
