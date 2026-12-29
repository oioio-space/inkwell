# MB4 freeze

Freeze set: `docs/plans/2026-12-29-mb4-release-on-every-exit.md`, `gates/MB4.toml`, this file, the MB4 row of
`docs/objectif-en-cours.md`, and the MB4 and MB5 lines of `PROGRESS.md`. The implementation is test-only: the two
synctest tests of `internal/invite/mb1_test.go`.

## Caps (G-1)

Single runs of
2026-12-29 (go1.27.5, worktree `inkwell-MB4` at 9c61f9f8 plus the freeze set as base, a copy outside the tree with the
fix applied as witness), each command verbatim with `bash -c` from the toml; `lint`, `release`, `named` and
`go-mutants` from the rehearsal of 2026-12-29 18:15 UTC (base / witness: 11.4 / 8.5 s, 4.1 / 42.3 s, 4.8 / 3.3 s,
4.5 / 2.4 s), which found nothing.

| Criterion | Cap (s) | Base | Witness |
| --- | --- | --- | --- |
| plan | 20 | 0 s, exit 0 | 0 s, exit 0 |
| named | 240 | 5.7 s, exit 0 | 3.2 s, exit 0 |
| structure | 20 | 0 s, exit 1, red_because matches | 0 s, exit 0 |
| release | 300 | 4.2 s, exit 1, red_because matches | 44 s, exit 0 (25 fails a site, no panic, no race) |
| go-mutants | 660 | 5.2 s, exit 0 | 2.5 s, exit 0 |
| lint | 600 | 11.4 s, exit 0 | 8.5 s, exit 0 |
| inventory | 60 | 4 s; 0 unfiled | after the candidate |
| github, simplify-report | 180, 20 | after the candidate | |

Sum 2 100 s <= max_minutes 35 (2 100 s). `structure`'s digest: base and fixed file equal; the fixed file with two
assertions removed differs. `lint` cap taken from MB3 (12 s there).
