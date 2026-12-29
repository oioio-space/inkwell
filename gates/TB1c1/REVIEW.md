# TB1c1 — blind reviews

## Specification

Two blind reviews of the plan, the gate, the two mutant catalogues and the freeze record before the freeze (Opus,
Orca workers, high effort; briefs and reports in the integrator's scratchpad, `tb1c1-spec-review/brief1-2.md`,
`report1-2.md`; the decisions log records what each round changed, `docs/autonomous-decisions.md`, 2026-12-29,
« TB1c1 … before TB2b » and its follow-ups):

- round 1 (REJECT: 4 must-fix, 8 should, 10 notes): three `red_because` named the wrong base reason (the catalogues
  are in the freeze set); nothing pinned that the package series came from the whole-file run; the image and the
  quota were declared, never proved; the text report of `unittest --durations` rounded to the millisecond and hid
  sub-millisecond times → the `py` runner reads `collectedDurations` in-process (`drive`, a JSON report behind a
  sentinel), refuses a subject skipped, expected-failure or unexpected-success in either context, records what its
  process observes (interpreter, OS release, cgroup quota) and refuses a contradicting `--cpus`; a canned-report test
  pins each series' source; a stub-`podman` test runs `measure` through the real `scripts/ci-image.sh`; `host`
  measures the alone series only; `host-merge` compares `cpus`; the census's `test` requires a module-level
  TestCase; the entry's cap is read before `python3`; TB2c gets a second, process-spawning host subject.
- round 2 (final under method v2 rule 3; REJECT: 3 must-fix, all local, 5 should, 10 notes): the gate empties
  `gates/<lot>/` before its criteria, so the evidence it required there would have been deleted → the evidence
  lives under `testdata/clock-bounds/` (the TB1 plan's examples too); `podman-measure`'s existence check ran outside
  the exclusive lock → inside it; the CI job's container has no cgroup quota → `observed.cpus` (affinity mask) and
  the CI side accepted with 4 CPUs; the stub-podman test asserts the engine's own argument pairs; a skip inside a
  subTest is the test's skip; the plan names the three test classes with imported bases and the file no `test:py`
  entry runs; the lint message names both causes; unreadable `grep -v` exclusions make an entry uncapped. The same
  reviewer verified every fix on the final files (a check of the fixes, not a third round): ACCEPT, the leftovers
  (a header comment, a count, a wording, the `grep -v` hardening with its case and mutant) applied before the freeze.

Frozen: `gates/TB1c1.toml` (plan, harness-tests, harness-mutants, census-py-fields, census-mutants, lint-spec-py,
host-factor, first-row, podman-measure, structure, lint, inventory, github, simplify-report),
`scripts/clock_p99.mutants.toml` (H1-H25), `scripts/clock_bounds_py_outer.mutants.toml` (C1-C12), the plan, the
freeze record and the filing, rehearsed with 0 findings (`gates/TB1c1/REHEARSAL.md`).

Verdict: ACCEPT
Reviewer: Claude Opus (Orca worker, blind, effort high), report2.md with its « Verification of the fixes », 2026-12-29

## Code
