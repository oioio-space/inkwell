# TY1 freeze

Freeze set: `docs/plans/2026-12-03-ty1-write-deadline.md` (revised 2026-12-30), `gates/TY1.toml`, this file and the TY1
row of `docs/objectif-en-cours.md`. The implementation: `frontend/src/ui/afterPaint.ts` (`afterNextPaint`,
`PAINT_DEADLINE_MS`), `editor/amSync.ts` (`typedWrites`), `workspace/observe.ts` and `App.svelte`
(`observeTypedWrites`), the tests of the plan (`editor/typingDeadline.test.ts`, `ui/afterPaint.test.ts`,
`ui/history/own-actor.test.ts`), `editor/typing-deadline.mutants.toml`, `e2e/typing-deadline.spec.ts`.

## Caps (G-1)

Single runs of 2026-12-30 (after the round 2 spec-review fixes), each command verbatim with `bash -c` from the toml.
Base: the `inkwell-TY1` tree (main at 444e7270 plus the freeze set). Witness: a copy of the repository outside the tree
with a minimal implementation, its tests and its catalogue (`~/.cache/ty1-witness`). The test criteria are capped as
`scripts/heavy.sh [--exclusive] --timeout -k 10 N`: the cap starts when the slot is held.

| Criterion | Expect | Cap (s) | Base | Witness |
| --- | --- | --- | --- | --- |
| plan | pass | 20 | 0 s, exit 0 | 0 s, exit 0 |
| once | red | 20 | 0 s, exit 1, red_because matches | 0 s, exit 0 |
| vitest | red | 240 | 34 s, exit 1, red_because matches | 20-33 s (35-36 s in the variant runs), exit 0 |
| code-mutants | red | 400 (45 per mutant) | 0 s, exit 1, red_because matches | 19-20 s, exit 0 (M1-M9 killed) |
| e2e | red | 600 | 0 s, exit 1, red_because matches | 27 s, exit 0 (E1, E2) |
| fe-check | pass | 60 + 200 | 8 s, exit 0 | 8 s, exit 0 |
| clock-lint | pass | 60 | 7 s, exit 0 | 8 s, exit 0 (see below) |
| inventory | after-candidate | 60 | | |
| github | after-candidate | 180 | | |
| simplify-report | after-candidate | 20 | | |

Sum 1 860 s <= max_minutes 32 (1 920 s). `clock-lint` on the witness ran `scripts/clock_lint.py --check --root <copy>
--base-ledger none` (the copy is no git tree); the new tests need no row in `testdata/clock-bounds.json`.

## Weakened variants (each fails the criterion that names it)

| Variant | Criterion | Result |
| --- | --- | --- |
| X1 amSync keeps a frame callback of its own | once | exit 1 |
| X2 a second constant `FALLBACK_MS` | once | exit 1 |
| X3 the deadline at 1 000 ms | once | exit 1 |
| X4 a named test removed (T2) | vitest | exit 1, « absent » |
| X5 a named test skipped (T4b) | vitest | exit 1, « skipped » |
| X6 a kept `afterPaint` test broken | vitest | exit 1 |
| X7 the catalogue lacks M8 | code-mutants | exit 1 |
| X8 a mutant that survives (M7 made equivalent) | code-mutants | exit 1, « M7 survived » |
| X9 a rule missing from the plan | plan | exit 1 |
| X10 a 100 ms `waitForTimeout` in the new spec | clock-lint | exit 1 |
| X11 an unformatted line | fe-check | exit 1 |
| X12 the composition test removed (T7) | vitest | exit 1, « absent » |
| X13 the catalogue lacks M9 | code-mutants | exit 1 |
| M6 no deadline, on the real stack | e2e | E1 red (Bob keeps « Bonjour »), E2 green |
| M4 the deadline at 0, on the real stack | e2e | E2 red (`paint` 0), E1 green |

The witness spec ran 2/2 before and after M6 and M4, the helper restored byte for byte.
M6 and M4 on the real stack date from round 1: round 2 removed only the composition branch of `amSync`, which neither
scenario reaches.

## Known risk, outside TY1

`store/fileIndex.blob.test.ts` FM1b1-T6b (untouched by TY1, run by `vitest`) failed during some variant runs, here (X12)
and in the reviewer's (N11); alone it passes (553 ms, 3/3). Cause not looked for. It can turn `vitest` red.
