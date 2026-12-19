# MR2 — freeze (draft)

Gate `gates/MR2.toml`, drafted on main 4fe43264 (worktree `inkwell-MR2`: main plus the PROGRESS rows of MR2 and MR2b
and the plan), machine otherwise idle (no other heavy job, checked with `pgrep`).

## Caps measured on the base

| Criterion | Measured | Cap |
|-----------|----------|-----|
| structure | < 1 s | 20 s |
| i18n | < 1 s | 20 s |
| vitest (`vitest related` on the changed sources and the i18n suites: 79 files, 695 tests) | 18 s | 300 + 20 s |
| code-mutants (control + nine mutants, one test file each, each run capped at 90 s) | not measurable before the code (no catalogue); FM1b-4f3's runs of one file: 12–90 s | 900 s |
| e2e-variants: B2 `--repeat-each` (a B2 run: 8.2–14.6 s; 3 repeats 43 s wall, builds cached) | ≈ 20 × 15 s + 15 s ≈ 315 s estimated | 600 s |
| e2e-variants: whole `history.spec.ts` (6 tests, 70.5 s of test time) | 83 s wall | 300 + 10 s |
| types (Biome, svelte-check) | 7 s | 120 s |
| inventory | 5 s | 60 s |
| simplify-report | < 1 s | 20 s |

Sum of caps 2 370 s ≤ 2 700 s (G-1), after review round 1 (`gates/MR2/REVIEW.md`). G-1, G-2 and G-3 checked with `scripts/gate.py` (`deadline_problem`,
`spec_tests_problem`, `gate_pkgs_problem`): `None` three times. No nested gate.

The `vitest` floor of 695 tests is the count measured today: the block adds ten, so a suite silently dropped by
`vitest related` fails the criterion.

## Red on the base, for the right reasons

- `e2e-variants`: `mise run e2e:webkit -- e2e/history.spec.ts -g 'B2 variants' --repeat-each 3 --retries=0
  --workers=1 --reporter=json` → 1 passed, 2 failed, both on the strict-mode violation (two rows « Variante
  « procédure courte » »: the first run's variant, kept by the shared instances). Same with `--repeat-each 2` earlier
  today (`~/inkwell-archive/2026-12-19/mr2-repeat2-main.log`). The whole spec once: 6 of 6 passed (one run of B2 meets
  no earlier variant), so the repeat is what makes the criterion red.
- `structure`: « the variant name is a fixed literal », « a row is matched by a fixed regular expression », no
  `test.info()`, `repeatEachIndex` or `retry`, « the variant name is not filled from a variable »; green on a
  synthetic body that fills a variable built from `test.info()` and matches the « fusionnée » row by it.
- `i18n`: `history.merging`, `history.merge.already` and `history.merge.unavailable` absent from `fr.json`, `en.json` and `messages.d.ts`.
- `code-mutants`: `frontend/src/ui/history/mr2.mutants.toml` absent (ids `[]`, expected exactly `clearonfail`,
  `detachclear`, `disable`, `earlyexit`, `guardnotice`, `once`, `refreshkeeps`, `rejectclean`, `syncnotice`).
- `vitest`: MR2-1 to MR2-10 absent (no `history.mr2.test.ts`); the 695 present tests pass.
- `simplify-report`: no report.
- `types` green. `inventory` was red at the first draft on one item outside this block (the unmerged remote branch
  `origin/candidate/e2e4a2-3`); the integrating session then deleted every `origin/candidate/*` branch (bundled), and
  `inventory` is green.

The product defect itself (a merge that shows nothing) is not reproducible locally (207 runs, plan §1); its proof is
at the unit layer (MR2-1 to MR2-10, rule 16: the cheapest layer that keeps the class of defect), with a mutant per
point.

Raw measures: `~/inkwell-archive/scratch/mr2/measure/` (`spec.json`, `rep3.json`, `vitest.json`, logs).
