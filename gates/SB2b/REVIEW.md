# SB2b — blind reviews

Reviewers: dispatched Orca workers, Claude Opus, blind, 2026-12-30. Each review was read-only on the repository. The
code of step 2 was written by Claude Sonnet workers; decisions are the integrator's. Reports, in the integrator's
scratch directory outside the repository, are named below.

| Round | Report | Verdict | Must-fix | Should | Notes |
| --- | --- | --- | --- | --- | --- |
| specification 1 | `SB2b-spec-review-report.md` | REJECT | 4 | 5 | 5 |
| specification 2 | `SB2b-spec-review2-report.md` | REJECT (SB2B-9 only) | 2 | 3 | 3 |
| specification 3 | `SB2b-spec-review3-report.md` | REJECT (one point) | 1 | 3 | 2 |
| final check | `SB2b-spec-check4-report.md` | ACCEPT | 0 | 0 | 3 |
| Go diff | `SB2b-go-review-report.md` | ACCEPT | 0 | 0 | 4 |
| Python and shell diff | `SB2b-py-review-report.md` | ACCEPT | 0 | 2 | 4 |
| `/simplify` | `gates/SB2b/SIMPLIFY.md` | quality pass, no verdict | — | — | 13 findings |

## Specification

Reviewed: the plan `docs/plans/2026-12-30-sb2b-sandbox-rest.md`, the gate `gates/SB2b.toml` and `PROBE.md`.

- Round 1. M1, the new tests would have turned `clock-lint` red: they now wait with `waitLine`, no new clock site. M2,
  nothing proved that the polled bound kills: `TestPolledBoundKills` and mutant WD3. M3, false `setrlimit` and
  `prlimit64` sentences survived the gate: listed and checked by `docs` and `constants`. M4, the order froze before the
  witness: FR1 order and a table of files per red criterion. S1 to S5 and N1 to N5 applied (N2 finished in round 2).
- Round 2, on the new rule SB2B-9. M5, the place of the `stock-window` hang was stated as a fact: both places named and
  bounded, one watchdog over the recording. M6, nothing proved « facts before the kill » or the kill: the `ps` stub
  records whether the hung process lives. S6 to S8 and N6 to N8 applied (mutant `PL1` renamed `PRL1`).
- Round 3. M7, a hung purge was recorded then forgiven: any tripped bound fails the step (`hang.txt`, `EXIT` trap, the
  checker refuses). S9 to S11 and N9, N10 applied.
- Final check: ACCEPT, ready to freeze. N11 (the probe tests had run in the CI image) applied to the plan and
  `PROBE.md`. N12 (the static test would accept a later `timeout "$n"`) and N13 (the comment of `probe-bound` does not
  say « fails the step ») are not applied.

## Go diff

Code by a Claude Sonnet 5.6 worker (medium). Reviewer: Opus, medium. ACCEPT, no fix required first. The reviewer
replayed the mutants (7 caught) and checked that HS1 to HS3 are each caught by their own subtest.

- N1, three opens allowed a slow poll in mount mode: the bound is at most 2.
- N4, HS1 to HS3 shared one expected text: it now ends with the subtest's name (applied with `/simplify`).
- N2 (inotify does not see `stat`) and N3 (the fixed `{1000, 100000}` limit) are set aside: no verdict changes.

## Python and shell diff

Code by Claude Sonnet workers. Reviewer: Opus. ACCEPT, the two S to fix before the freeze. Both, and N1 and N2, were
applied by the `/simplify` worker (Claude Opus 5.6, medium), each with its red seen:

- S1, no test proved that `--verify` renders the tables: `test_refuses_tables_behind_the_list`.
- S2, a red QMP test hung instead of failing: `server.shutdown` before the join.
- N1, `--verify` compared text, not bytes: fixed, `test_refuses_other_line_ends`.
- N2, the VM-G window was not tied to the PID: fixed.
- N3 (the comment on the 3 s wait in `vm-desktop.sh`) is not applied. N4 (two stale sentences) is applied.

## `/simplify`

Claude Opus 5.6, medium, on the whole uncommitted diff: `gates/SB2b/SIMPLIFY.md`. Applied: the review fixes above and
simplifications 1 to 5; findings 6 to 13 set aside with reasons. `stock-window-probe.sh` is unchanged by it
(SHA-256 `c90ca1a9…`). The changes this pass made to code were not given a further blind review.

## Replays and limits

- Specification: the main claim (the real-target `prlimit64` tests proved nothing) replayed with overlays; every
  criterion run verbatim in rounds 1 and 2; prototypes of the new tests and of the probe mutated.
- Final check: 19 of 19 probe mutants red; the M8 fragment in a real `ubuntu:24.04` container; the ten probe tests in
  the pinned CI image as user 1001 and as root.
- Not run by any review: a VM, a GitHub job, a real `sudo` hang, arm64.
