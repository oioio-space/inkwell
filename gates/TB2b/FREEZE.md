# TB2b — freeze record

Block TB2b: the Python tooling tests wait on signals, never on the clock (second slice of TB2, after TB2a and TB1c1;
plan `docs/plans/2026-12-29-tb2b-python-waits-on-signals.md`). Gate `gates/TB2b.toml`, frozen before the code, after
the blind specification review recorded in `gates/TB2b/REVIEW.md`.

## Freeze set (delta D)

- `docs/plans/2026-12-29-tb2b-python-waits-on-signals.md` (new), `gates/TB2b.toml` (new), `gates/TB2b/FREEZE.md`,
  `gates/TB2b/REHEARSAL.md`, `gates/TB2b/REVIEW.md` (specification section);
- `scripts/testwait.mutants.toml` (new, W1-W14) and `scripts/tb2b-tools.mutants.toml` (new, T1-T6), each mutant named
  with the test that must kill it;
- the filing: `PROGRESS.md` (the TB2b entry, « Travaux en cours »), `docs/pitfalls.md` (« Candidate runs », the
  retrospective fix), `docs/autonomous-decisions.md` (the wait module's own bounds; the retrospective commit on
  TB2b's run).

## Implementation (the witness, outside D)

- `scripts/testwait.py` (new): `pidfd`, `wait_exit`, `open_fifo`, `wait_fifo`, `wait_event`; `scripts/testwait_test.py`
  (new): its tests, every bound `timeout=10` under the row `py-testwait-signal`, the expiry path through a fake
  `select`;
- the eight converted files: `scripts/candidate_run_test.py`, `scripts/gate-selftest.py`, `scripts/gate_deadline_test.py`,
  `scripts/heavy_cap_test.py`, `scripts/heavy_scope_test.py`, `scripts/metrics_hooks_test.py`,
  `scripts/perf/refbuild_test.py`, `scripts/scratch_test.py`;
- `scripts/clock_lint.py`: `--reason` for the groups `--write-ledger` adds; `scripts/clock_lint_test.py`: its case
  (`Ledger.test_write_ledger_reason_applies_to_the_groups_the_rewrite_adds`);
- `scripts/clock_p99.py`: a driver process that outlives its tests' durations by more than `HELD_MS` is a problem
  naming the held pipes (the first measurement of this block: one minute per run, a `sleep` left behind the shell);
  `scripts/clock_p99_test.py`: its case (`Measure.test_a_run_that_outlives_its_tests_is_a_problem_naming_the_held_pipes`);
- `mise.toml`: `test:py` runs `scripts/testwait_test.py`;
- `testdata/clock-bounds.json`: the row `py-testwait-signal`; `testdata/clock-bounds/py-testwait-signal.json`: its
  evidence (99 runs on the pinned image, `--cpus 4`, measured on the final test file under `heavy.sh --exclusive`);
  `testdata/clock-bounds-legacy.json`: rewritten by `clock_lint.py --write-ledger --reason "T1: …"`;
- `gates/guard-overrides.json`: the overrides for the frozen gates whose dependencies this block changes (the
  converted test files, `mise.toml` `test:py`, the new module and its tests), one per base (main and the freeze
  commit) with `scripts/guard_reid.py`, which this block makes add a copy per base instead of moving one override
  between bases (the first rehearsal showed the two bases give `mise.toml` two ids; `scripts/guard_reid_test.py`).

## Measurements before the freeze (2026-12-29, this machine, idle)

Each criterion run verbatim (`bash -c <command>`, scratch script `timecrit.py`) on the base tree (main 8b8b4e19 +
c4b97fd3 + D, the implementation stashed away: logs `base.log`) and three times on the witness tree (D +
implementation: `witness.log`), after the measurement of the row. Caps follow FR1 § 4.6 (≥ 1.5 × the longest run,
rounded up to the gate's usual steps).

| Criterion | Base | Witness (3 runs) | Cap |
| --- | --- | --- | --- |
| plan | pass, 0 s | pass, 0 / 0 / 0 s | 20 s |
| census | red: « 14 Python cost or misuse sites remain: ['scripts/candidate_run_test.py:270 cost upper-elapsed', … », 6.4 s | pass, 102 Python sites, 0 of class cost or misuse, 6.3 / 6.2 / 6.4 s | 80 s |
| ledger | red: « 12 Python cost or misuse entries remain: ['scripts/candidate_run_test.py cost upper-elapsed 15 x2', … », 6.4 s | pass, 54 Python entries, each with its reason, row `py-testwait-signal` declared, 6.3 / 6.4 / 6.4 s | 80 s |
| py-tests | red: « scripts/testwait.py is missing », 0 s | pass, three green runs each (19 + 88 + 19 tests and gate-selftest, ×3), 155.6 / 155.3 / 155.5 s | 900 s |
| testwait-mutants | red: « the unmutated control did not pass » (no module to import), 0.1 s | pass, control OK, 14/14 killed, 21.0 / 20.9 / 20.9 s | 180 s |
| tool-mutants | pass, 6/6 killed (the original tests, with the clock), 88.0 s | pass, 6/6 killed (the converted tests, without it), 105.3 / 105.2 / 105.2 s | 900 s |
| structure | red: « ['scripts/testwait.py: missing /os\.pidfd_open\(pid\)/', … », 0 s | pass, 0 / 0 / 0 s | 20 s |
| lint | pass, 3.7 s | pass, 11.3 / 3.8 / 3.9 s | 600 s |
| inventory, github, simplify-report | after the candidate run | — | 60 + 180 + 20 s |

Sum of caps as `gate.py` counts them: 3 040 s ≤ 3 300 s (`max_minutes = 55`).

The row's evidence, `testdata/clock-bounds/py-testwait-signal.json` (sha256 `8b5b2e2297b4b2d1…864a2cc6`):
`clock_p99.py measure --runner py --subject scripts/testwait_test.py --runs 99 --cpus 4` under `heavy.sh --exclusive`
on the pinned image, 2026-12-29 15:33-15:34, `observed` {python 3.12.3, ubuntu 24.04, quota 4.0}, on the final test
file (sha256 `0bd805a5d3f717ae…6b57b4df`): fourteen subjects, U from 0.1 ms
(`WaitExit.test_an_invalid_pid_is_an_error_not_a_gone_process`) to 9.6 ms
(`WaitExit.test_works_on_a_process_that_is_not_a_child`), floors ⌈U × 2.2 × 2⌉ from 1 to 43 ms; the row takes the
largest, 43 ms, against `value_ms` 10 000. A first measurement (15:21-15:31, 40 of 99 runs) was discarded: it took
a minute per run for a two-second file, because `test_returns_what_the_command_writes` left a `sleep 30` holding
the driver's captured pipes; the test now `exec`s the sleep and the harness refuses such a run (`HELD_MS`).
