# TB1c1 — freeze record

Block TB1c1: the clock-bound measurement harness on the pinned CI image, Python runner first (first sub-block of TB1c,
brought before TB2b on 2026-12-29; plan `docs/plans/2026-12-29-tb1c1-clock-harness.md`). Gate `gates/TB1c1.toml`,
frozen before the code, after the blind specification review recorded in `gates/TB1c1/REVIEW.md`.

## Freeze set (delta D)

- `docs/plans/2026-12-29-tb1c1-clock-harness.md` (new), `gates/TB1c1.toml` (new), `gates/TB1c1/FREEZE.md`,
  `gates/TB1c1/REHEARSAL.md`, `gates/TB1c1/REVIEW.md` (specification section);
- `scripts/clock_p99.mutants.toml` (new, H1-H25) and `scripts/clock_bounds_py_outer.mutants.toml` (new, C1-C12),
  each mutant named with the test that must kill it;
- the filing: `PROGRESS.md` (the TB1c1 entry, TB1c and TB2b reworded, « Travaux en cours »), the TB1 plan
  (« Slices »: TB1c1, TB1c2), `docs/objectif-en-cours.md` (TB1c1 row), `docs/autonomous-decisions.md` (the reorder
  and the step-2 choices).

## Implementation (the witness, outside D)

- `scripts/clock_p99.py` (new): `run`, `measure`, `host`, `host-merge`, and `drive` (the `py` runner's in-process
  driver: one unittest run, `collectedDurations` as a JSON report); `scripts/clock_p99_test.py` (new, 31 cases, no
  clock site of its own; one runs the real `scripts/ci-image.sh` with a stub `podman`);
- `scripts/ci-image.sh` (new): the one `podman run` of the CI image; `scripts/wc1-ci-image.sh` calls it with the
  walk's powers and mounts;
- `scripts/clock_bounds.py`: `py_test_caps` (the entry's cap before `python3`), `py_test_cases` (the module-level
  TestCases, through module-level bases) and each Python site's `test` (`Class.method`) and `outer_ms`;
  `scripts/clock_bounds_test.py`: two PyCensus cases; `scripts/clock_lint.py`: `py` in `RUNNERS`, the Python
  « nesting unproven » message; `scripts/clock_lint_test.py`: class `PyRunner` (three cases);
- `mise.toml`: the perf and scripts entries of `test:py` capped (600 s, 1800 s; 120 s and 600 s at the freeze, see
  the measurement section), `scripts/clock_p99_test.py` run;
  `.github/workflows/ci.yml`: the host step and its artifact in the `checks` job, before the tests;
- `testdata/clock-bounds.json`: `factors.host.py` and the row `py-qpush-stub-run`; `testdata/clock-bounds/host-py.json`
  and `testdata/clock-bounds/py-qpush-stub-run.json`: their evidence (under `testdata/`, never under `gates/TB1c1/`,
  which a gate run empties of everything but its reports: round-2 review, M1); `scripts/metrics_hooks_test.py`: the two markers;
  `testdata/clock-bounds-legacy.json`: rewritten by `clock_lint.py --write-ledger` (digest; the group `timeout-arg
  30` of that file at count 2; T2 reasons kept);
- `gates/guard-overrides.json`: the overrides for the frozen gates whose dependencies this block changes
  (`scripts/clock_bounds.py`, `scripts/clock_lint.py`: TB1r and TB2a; `scripts/wc1-ci-image.sh`: WK1b; `mise.toml`
  `test:py`), recomputed at the witness commit since their ids follow the files' content.

## The host factor's CI series: two commits after the freeze

The lint accepts a `py` row only with `factors.host.py`, whose evidence needs the subject's series measured in a CI run
(`clock_p99.py host --ci`, the first step of the `checks` job). So `host-factor` and `first-row` are `after-candidate`
criteria: the witness commit carries the harness, the census, the lint, the caps, the CI step and the evidence of the
row's durations (`testdata/clock-bounds/py-qpush-stub-run.json`, measured before the witness), with the lint green and the table
untouched; the block's first candidate run yields the `clock-host-py` artifact; the evidence commit merges it
(`host-merge`, `testdata/clock-bounds/host-py.json` naming that run), writes `factors.host.py` and the row, puts the two markers
on `scripts/metrics_hooks_test.py` and rewrites the ledger; the second candidate run is the `github` criterion's, and
the gate runs on that commit. (A probe commit pushed before the freeze was considered and dropped: the pre-push hook
rehearses every gate of the tree, and a probe run would have given the evidence a run id that is not the block's.)

## Measurements before the freeze (2026-12-29, this machine, idle)

Each criterion run verbatim (`bash -c <command>`) on the base tree (main b4e0dbef + D, the implementation stashed
away) and three times on the witness tree (D + implementation). Caps follow FR1 § 4.6 (≥ 1.5 × the longest run,
rounded up to the gate's usual steps).

| Criterion | Base | Witness (3 runs) | Cap |
| --- | --- | --- | --- |
| plan | pass, 0 s | pass, 0 / 0 / 0 s | 20 s |
| harness-tests | red: « scripts/clock_p99.py is missing », 0 s | pass (OK, 30 cases at the freeze, 31 at the witness), 2.2 / 2.0 / 2.1 s | 20 + 90 s |
| harness-mutants | red: « scripts/clock_p99.py is missing », 0 s | pass, control OK, 25/25 killed, 5.8 / 5.7 / 5.8 s | 180 s |
| census-py-fields | red: « fields [scripts/a_test.py:7: (None, None, False), want … » (20 sites without `test`/`outer_ms`), 0.1 s | pass, 20 sites, 0.1 / 0.1 / 0.1 s | 60 s |
| census-mutants | red: « C1: anchor found 0 times » (the frozen catalogue anchors code the base census lacks), 0.9 s | pass, 12/12 killed, 1.0 / 1.0 / 1.0 s | 60 s |
| lint-spec-py | red: « 5 of 7 cases wrong » (`py` not a runner), 0.1 s | pass, 7 cases, 0.1 / 0.1 / 0.1 s | 60 s |
| host-factor | after-candidate: « testdata/clock-bounds/host-py.json is missing », 0 s | (after the evidence commit) | 20 + 30 s |
| first-row | after-candidate: « no row py-qpush-stub-run », 0 s | (after the evidence commit) | 30 + 30 s |
| podman-measure | red: « scripts/clock_p99.py is missing », 0 s, under the exclusive lock (the base half holds it; FR1-4) | (after the evidence commit; the 21-run host path alone: see below) | 540 + 20 s |
| structure | red: « ['scripts/ci-image.sh is missing', … » , 0 s | pass, 0 / 0 / 0 s | 20 s |
| lint | pass | pass (TB2a: 4 s) | 600 s |
| inventory, github, simplify-report | after the candidate run | — | 60 + 180 + 20 s |

Sum of caps as `gate.py` counts them: 2 040 s ≤ 2 160 s (`max_minutes = 36`).

The row's evidence, `testdata/clock-bounds/py-qpush-stub-run.json`: `clock_p99.py measure` under `heavy.sh --exclusive`, 99
runs alone and 99 in the file on the pinned image with `--cpus 4`, by the final driver harness (unrounded
durations, the observed fields with `observed.cpus`), after the freeze commit: 2026-12-29 11:59-12:07, `observed`
{'python': '3.12.3', 'os': 'ubuntu 24.04', 'cpu_quota': 4.0, 'cpus': 20}: alone min 12.0, median 13.7, max 15.0 ms;
in the file min 12.1, median 13.7, max 15.5 ms; U 34.3 ms (Cantelli over 99 runs, the larger of both contexts); the
whole run about eight minutes. Two earlier measurements were discarded with the harness that made them: by the
text-report harness (10:53-11:02: alone median 14 ms, U 34.9 ms; in the file U 32.0 ms) and by the driver harness
before `observed.cpus` (11:32-11:41: alone median 13.8 ms, U 33.0 ms; in the file U 29.3 ms). The two `test:py`
entries' caps: perf 5 s, scripts 130 s measured (`mise run test:py` entry by entry on this machine), caps 120 s and
600 s at the freeze — wrong where they run: on the shared 4-vCPU runner of the `ci` job the same entries take
91-100 s and 538-710 s (main runs 52445482912 and 52487693141, 2026-12-29), and the first candidate run
(52512447493) killed the scripts entry at exactly 600 s (exit 124); the evidence commit sets 600 s and 1800 s from
those CI figures (decision in `docs/autonomous-decisions.md`, 2026-12-29).

The host factor `py`, `testdata/clock-bounds/host-py.json`: the local side `clock_p99.py host` in the image under
`heavy.sh --exclusive` (21 alone runs of
`scripts/clock_bounds_test.py::PyCensus.test_the_code_review_shapes_classify_without_a_crash`, 2026-12-29 12:38,
median 22.4 ms, `observed` quota 4.0); the CI side the `host --ci` step of run 52512447493 (same subject, 21 runs,
median 49.1 ms, `observed` no quota and 4 CPUs; the step took 3 s, 11:42:05-11:42:08 UTC, artifact `clock-host-py`);
`host-merge` gives h = 2.20, the table's `factors.host.py.value`. The row `py-qpush-stub-run`: value 30 000 ms,
floor ⌈34.3 × 2.2 × 2⌉ = 152 ms from the row evidence above, 99 runs, the two `timeout=30` sites of the subject test
marked, the ledger rewritten (its two `timeout-arg 30` entries of that file migrated).
