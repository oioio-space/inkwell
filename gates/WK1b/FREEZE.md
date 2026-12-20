# WK1b freeze notes

Base: bb6a0d7c (FM1b-4j2b's head, whose chunking triggers the race). Merge-base with `main`: 81e0d057.

## Red before the fix, for the right reason

- **`walk252`.** `scripts/wc1-ci-image.sh` was run on bb6a0d7c in the pinned CI image (WebKitGTK 2.52.6), one walk
  with a cold Go build: 290 s, 12 of 12 subtests failed. Every failure is « timed out waiting for gtk-ready
  page-ready »: the reopened or started app loads `App`'s 47 files and never mounts.
  - **Earlier runs of the same walk** with the scratch harness: the FM1b-4j2b tree failed 22 of 28 cases in two
    walks; `main` 81e0d057 passed 14 of 14; the trial fix (preloads after the root import) passed 14 of 14, in about
    150 to 180 s per green walk.
  - **The page error** (scratch diagnostic build): `unhandledrejection` at `module code@…/setup-*.js`, where
    `remoteCursors.ts` reads `PERSON_COLORS` from the `workspace.svelte` chunk before it is initialised.
- **`structure`.** It fails only on what the fix changes:
  - `main.ts` calls `preloadStartup()` before the root import;
  - `App.svelte:733` and `dialogs.svelte.ts:24/25` import outside `oneAtATime`;
  - the named tests W1–W4 and the mutant catalogue are missing.
- **`vitest` and `code-mutants`.** Both are red: no test is titled WK1b-W*, and there is no catalogue.

## Measures (caps, rule G-1)

| Criterion | Measure | Cap |
| --- | --- | --- |
| vitest related (loader.ts, dialogs.svelte.ts) | 690 passed, 77 files | 240 s (floor 694 = 690 + W1–W4) |
| walk252 | 290 s for one walk red with a cold build; a green walk takes 150 to 180 s | 1200 s for two walks |
| perf-start | 120 s on bb6a0d7c: pass, ratio 0.996, upper bound 1.007, 80 pairs, reference 81e0d057 | 600 s |
| code-mutants | 4 mutants, each with a control run of one test file | 270 s |

The sum of caps is 2700 s, at the limit of max_minutes 45 (`gate.py` deadline_problem: None).

## Review

Blind Opus review, standard tier: round 1 REJECT (2 major, 7 minor), round 2 ACCEPT (`gates/WK1b/REVIEW.md`).
