# GE1 — freeze notes

Base: `d4dd9b44` (main, CG4 merged). Plan: `docs/plans/2026-12-21-ge1-git-env-isolation.md`. Born on 2026-12-21 from a
scratch runner that exported `GIT_DIR`, through which `scripts/perf/refbuild_test.py` overwrote the main tree's index.

## Red on the base, for the right reason

Every criterion was run verbatim in this worktree (base plus `scripts/heavy_git_env_test.py`, the freeze state), and on
a prototype outside the repository (Opus confirmation review, replayed):

| Criterion | Freeze state | Reason | Prototype |
| --- | --- | --- | --- |
| py | 1 | 77 failures, all right reasons: GE1-1 « GIT_… reached the job » (outer, `--timeout`, `--exclusive`), GE1-5 refused forms admitted, GE1-2 to GE1-4 a trap or the repository touched | 0 |
| mutants | 1 | the named tests fail first (guard), so « no test ran » cannot pass | 0, A-L each killed by its named test and subtest |
| suite | 0 | `test:py` green: the new test file joins it with the code, so `main` stays green after the freeze | 0 |
| structure | 1 | 21 right reasons (test:py, guard substring admit and blind spots, gotest-caged.sh, skill lines 87/97, CLAUDE.md « Mémoire », heavy.sh block, refbuild.py ×6, selftest.sh, pitfalls) | 0 |
| inventory | 0 | guard | — |
| github | 1 | no candidate `run:` line (rule G-4) | — |
| simplify-report | 1 | no /simplify evidence yet | — |

G-1 to G-4: no problem. Caps 2 110 s within `max_minutes`.

## Drafting and reviews

Drafted by an Orca worker (Claude Opus), three revisions; reviews in `REVIEW.md`.
