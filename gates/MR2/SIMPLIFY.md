# MR2 /simplify review

Reviewer: four angles — Sonnet (reuse, simplification, efficiency), Opus (altitude); integrator Opus

Diff: `frontend/src/ui/history/history.svelte.ts` (`merging`, `mergePending`, the per-merge token `#pending`,
`merge` returning its promise, `detach` ending the pending merge's view, module helpers `findVariant`, `writeNotice`,
`mergeNotice`), `frontend/src/ui/history/HistoryPanel.svelte` (« Fusionner » and « Abandonner » disabled while a
merge is pending), `frontend/src/history/versions.ts` (`Merged.why`), `frontend/src/i18n/{fr,en}.json` and
`messages.d.ts` (`history.merging`, `history.merge.already`, `history.merge.unavailable`), tests
(`history.mr2.test.ts` MR2-1..10, `versions.test.ts` HIS-12), `mr2.mutants.toml`, `frontend/e2e/history.spec.ts`
(B2 names its variant from `test.info()`: `repeatEachIndex` and `retry`).

## Applied

1. [done] One pure module-level `writeNotice(write)` (held → `history.held`, `TooBig` → `history.refused`, others
   rethrown, otherwise empty); `#try` and the merge path both use it, no second copy of the mapping. `#try` still
   clears the notice before the write, so an unexpected error leaves no stale notice (unchanged behaviour).
2. [done] `mergeVariant` returns why it wrote nothing: `Merged.why` is `"merged"` (entry merged) or `"missing"` (a
   document not loaded, or no entry); the merge notice maps it to `history.merge.already` or
   `history.variant.missing` without re-reading the document. HIS-12 asserts both values.
3. [done] One predicate, the getter `mergePending`: while any merge is pending, every variant's « Fusionner » and
   « Abandonner » are disabled, `merge` starts nothing and `abandon` refuses, the « Fusion… » status staying (MR2-5
   checks the refused abandon).
4. [done] The handle-identity check is replaced by a per-merge token (`#pending`): `detach` clears it with `merging`
   and the « Fusion… » notice. Fixes A → B → A, where the first merge's end cleared a second merge's guard; MR2-9
   now covers it (red under the old check, verified by a temporary edit).
5. [done] `Promise.withResolvers` checked: the frontend tsconfig targets ES2023 with the default lib (no ES2024), so
   the test's small deferred helper is kept.

## Set aside

- Efficiency: the explicit `refresh()` after a merge predates MR2 (a change already schedules one) → HA1.
- Altitude 3: one history-action mechanism (status, guard, still-here check) shared by merge, `editVariant` and
  `compareVariant` → HA1.
- Altitude 6, reuse 4 and 5: one e2e document per test on the shared instances, a shared variant-row helper and
  regular-expression escape for the specs → E2E5.
- Reuse 6: shared access-mock helpers for the history tests [obsolete: `vi.hoisted` must stay per file; two files
  only].
- Simplification 4: collapse the two early exits of `merge` [obsolete: two `if`s, each with its own reason, read
  better; the `earlyexit` anchor is kept].
- The residual of the plan (which of (a) or (b) caused the silent merge on CI, and the 1-CPU pairing failure)
  → MR2b.

## Verified

Run by hand from the worktree, after the fixes above:

- `structure`: pass. `i18n`: pass. `vitest`: pass, 705 tests (MR2-1..10, HIS-09, i18n parity).
- `code-mutants`: control green; all nine killed by their named test — `syncnotice` MR2-1, `clearonfail` MR2-3,
  `once` MR2-4, `disable` MR2-5, `guardnotice` MR2-6, `earlyexit` MR2-7, `rejectclean` MR2-8, `detachclear` MR2-9,
  `refreshkeeps` MR2-10.
- `e2e-variants` (pinned CI WebKit): B2 20 of 20 runs passed without retry, then the whole `history.spec.ts` 6 of 6;
  both commands exited 0.
- `types` (Biome, svelte-check): pass, 0 errors. `inventory`: pass, 0 unfiled. Biome on the changed files: clean.
- `versions.test.ts` and `history.test.ts`: pass.
