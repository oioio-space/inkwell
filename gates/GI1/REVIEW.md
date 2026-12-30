# GI1 — blind reviews

Reviewers: dispatched Orca workers, Claude Opus, blind, 2026-12-30. Each review left the repository unedited. The code
of step 2 was written by Claude Sonnet workers; decisions are the integrator's. Reports, in the integrator's scratch
directory outside the repository, are named below.

| Round | Report | Verdict | Must-fix | Should | Notes |
| --- | --- | --- | --- | --- | --- |
| specification 1 | `GI1-spec-review-report.md` | REJECT | 5 | 7 | 5 |
| specification 2 | `GI1-spec-review2-report.md` | ACCEPT | 0 | 2 | 5 |
| code 1 | `GI1-code-review-report.md` | REJECT | 2 | 3 | 5 |
| code 2 | `GI1-code-rereview-report.md` | ACCEPT | 0 | 1 | 3 |
| `/simplify` | `gates/GI1/SIMPLIFY.md` | quality pass, no verdict | — | — | 16 findings |

## Specification

Reviewed: the plan `docs/plans/2026-12-30-gi1-freeze-guard-hygiene.md`, the gate `gates/GI1.toml` and `PROBE.md`.

- Round 1. M1, GI1-6 let an old reason cover a larger bound or a new skipped test. M2, quoted refspecs and flags passed
  GI1-2. M3, GI1-2b could not refuse the deletion of `main` where the plan put it. M4, two existing tests turned red and
  13 legacy lots stayed listed, undeclared. M5, GI1-4 stopped refusing suites in a quoted string. All applied, with S1
  to S7 and N1 to N5 (`GI1-spec-fix-report.md`).
- Integrator decisions, before round 2 (`GI1-spec-fix2-report.md`): see below.
- Round 2: ACCEPT, ready to freeze. S1 (`--` read as an abbreviation) and S2 (creation of `main`) applied, with N1 to
  N5 (`GI1-spec-fix3-report.md`); the reviewer asked for no third read.

## Code

- Prototype (`GI1-impl-report.md`): `record["yaml_lint"]` stored apart from `results`, and one fixture line of
  `scripts/ci_image_test.py`; both written into the plan.
- Round 1. M1, a quoted `-C` directory hid a suite from G-3. M2, `$'…'`, `$"…"` and `bash -euo pipefail -c` passed the
  guard. Applied with S1 to S3 and N5 (`GI1-code-fix-report.md`); N3 was applied later by `/simplify` (finding 4).
- The fix report listed forms that HEAD's G-3 refused and the new rule accepted, as limits. The integrator refused them
  as limits: they were restored (`GI1-code-fix2-report.md`). What remains weaker than HEAD is stated in the plan's
  « Not confirmed ».
- Round 2: ACCEPT. S1 (the new line join let a comment swallow a suite) applied by the `/simplify` worker, with N1 for
  the `-o` bundle; `bash --rcfile f -c`, N2 and N3 are limits in the plan.

## `/simplify`

Claude Opus 5.6, medium, on the whole uncommitted diff: `gates/GI1/SIMPLIFY.md`. Applied: the code re-review fix and
findings 1 to 9; findings 10 to 16 set aside with reasons. The changes of this pass to code were not given a further
blind review.

## Integrator decisions

- GI1-6 is shrunk: only whole-file kinds are copied to a new identifier, every line-level finding stays with a human.
- Item 5 (two guard bases) is closed without code: not reproduced as filed.
- Item 7 (formal cache expiry) is filed as block FC1.

## Replays and limits

- Specification: existing tests of the same kind run, GI1-4 prototyped over all gates, GI1-8 to GI1-10 and GI1-2b
  prototyped in round 2.
- Code: mutants replayed (34 wrong implementations in round 1, one reverted fix at a time in round 2); census of the 282
  committed gates, no verdict changed. After `/simplify`, the mutants after the former `-o` one were not replayed.
- Not run by any review: `lint`, `pregate`, `done`, `gate`, `--rehearse`, any GitHub job.
