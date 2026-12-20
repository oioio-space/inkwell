# CYC1 — freeze notes

Base: `76c93019` (main, FM1b-4j4 merged). Plan: `docs/plans/2026-12-20-cyc1-candidate-before-merge.md`.
`CANDIDATE_RULE_BASE` will be this commit: it holds every gate written before rule G-4, and not `gates/CYC1.toml`.

## Red on the base, for the right reason

| Criterion | Exit | Time | Reason |
| --- | --- | --- | --- |
| py | 1 | 0 s | `scripts/candidate_run_test.py` does not exist |
| gate-tests | 0 | 3 s | 52 tests of G-2, G-3, resume and nested gates, green before the change (they must stay green with G-4 on) |
| structure | 1 | 0 s | no `candidate_problem` call, no « Rule G-4 », test:py lacks the new files, no `CANDIDATE_RULE_BASE`, `changed_files` ignores untracked files, CLAUDE.md, new-gate and executors say nothing |
| claude-md | 0 | 0 s | the project's usual check |
| inventory | 0 | 4 s | the project's usual check |
| github | 2 | 0 s | `scripts/candidate_run.py` does not exist |
| simplify-report | 1 | 0 s | no reports yet |

## Caps

Every measured time is under 5 s; the caps (300, 300, 20, 60, 60, 180, 20 s) leave room for CI-loaded machines and
the GitHub API. Sum 940 s ≤ `max_minutes` 20.
