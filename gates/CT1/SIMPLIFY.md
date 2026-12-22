# CT1 — /simplify

Reviewer: Claude Opus 5.5 (medium), Orca worker, on the whole implementation diff (the "threads" probe fixture),
2026-12-22.

## Applied

- None from the simplify angles; two review nits applied instead (checked barrier init, `return NULL`; REVIEW.md).

## Set aside

- Drop the join loop after the second barrier: it keeps a clean exit at no cost [obsolete: no gain].
- Derive buildProbeFixtures' name list from the switch: pre-existing duplication outside CT1's diff, noted for the
  next change of probe_fixtures_test.go [obsolete: out of scope, one list of five names].
- Count the threads Go-side through /proc/<pid>: reintroduces the cross-process observation CT1 removes
  [obsolete: contradicts the plan].
- Drop the fflush before the blocking barrier: harmless and keeps the output ordered if the parent reads early
  [obsolete: no gain].

## Verified

- one-cpu (TestCloneThreeFallback, taskset -c 0, -count=20) green, mutants criterion exit 0, after the nits
  -count=5 on one CPU green.
