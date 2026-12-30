# CL2 freeze

Freeze set: `docs/plans/2026-12-30-cl2-stale-heads-in-place.md`, `gates/CL2.toml`, this file, the CL2 row of
`docs/objectif-en-cours.md`, `frontend/src/editor/changeBefore.test.ts` and the corrected comments of
`frontend/src/ui/history/own-actor.test.ts`. No implementation follows: the suspected
defect is refuted on the base, and the test is the block's regression.

## Caps (G-1)

Three green runs of 2026-12-30 (after the specification review's fixes), each command verbatim with `bash -c` from the
toml, on the tree (main at e6baf43d plus the freeze set). There is no change to make, so the witness is that same tree.
The test criterion is capped as `scripts/heavy.sh --timeout -k 10 N`: the cap starts when the slot is held. Each cap is
above 1.5 × the longest run.

| Criterion | Expect | Cap (s) | Three runs (base and witness), exit 0 |
| --- | --- | --- | --- |
| plan | pass | 20 | 0.0 / 0.0 / 0.0 s |
| vitest | pass | 240 | 14.7 / 20.5 / 20.3 s (after S6; 14.3 / 14.2 / 14.8 s before) |
| fe-check | pass | 60 + 200 | 7.2 / 7.6 / 7.6 s |
| clock-lint | pass | 60 | 6.9 / 6.8 / 6.8 s |
| inventory | after-candidate | 60 | (`scripts/inventory.py`: exit 0) |
| github | after-candidate | 180 | |
| simplify-report | after-candidate | 20 | |

Sum 840 s <= max_minutes 15 (900 s).

## Weakened variants (the regression can fail)

Applied to a copy of `frontend/` outside the tree, one at a time, with `changeBefore.test.ts` (9 tests). X1-X3 put a
write back on `A.changeAt` in place, on the live document. Y1 puts a `throw` before the `fileWins` correction
(`store/merge.ts`).

| Variant | Tests that fail |
| --- | --- |
| X1 `writeAt` writes in place (`store/writeAt.ts`) | CL2-1, the five CL2-2, CL2-3, CL2-4 |
| X2 `integrate` alone writes in place (`store/merge.ts`) | the five CL2-2 |
| X3 `rebaseWaiting` alone writes in place (`editor/amSync.ts`) | CL2-3, CL2-4 |
| Y1 `throw` before the correction of `fileWins` | CL2-2 « fileWins over a conflict » |
