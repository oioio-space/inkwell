# TB2a — freeze record

Block TB2a: the clock census and lint cover the Python tooling tests (first slice of TB2; plan
`docs/plans/2026-12-29-tb2a-clock-census-python.md`). Gate `gates/TB2a.toml`, frozen before the code, after the
blind specification reviews recorded in `gates/TB2a/REVIEW.md`; the second round turned the scanner from a line
reader into a syntax-tree reader, the third into one walk over the whole tree, the fourth made every never-refused
class a positive proof over the loads of a plain local name, the fifth widened each proof to every store and load of
the name's whole scope, the sixth to every binder of the grammar and to arithmetic-only elapsed reads, the
seventh accepted it and its SHOULD findings were applied before the freeze (`docs/autonomous-decisions.md`,
2026-12-29).

## Freeze set (delta D)

- `docs/plans/2026-12-29-tb2a-clock-census-python.md` (new), `gates/TB2a.toml` (new), `gates/TB2a/FREEZE.md`,
  `gates/TB2a/REHEARSAL.md`, `gates/TB2a/REVIEW.md` (specification section);
- `scripts/clock_bounds_py.mutants.toml` (new): mutants P1-P91 of the Python scanner, each named with the PyCensus
  test that must kill it;
- the filing of the slices: `PROGRESS.md` (the TB2 entry becomes TB2a, TB2b, TB2c; TB2b names the sites the
  census does not reach or cannot judge), the TB1 plan (« Python tooling tests » no longer « filed elsewhere »),
  `docs/architecture/coherence.md` § 5, `docs/objectif-en-cours.md` (TB2a row), `docs/autonomous-decisions.md` (the
  three-slice decision).

## Implementation (the witness, outside D)

- `scripts/clock_bounds.py`: the Python scanner (`PyScan`, `py_sites`, `py_scope`, `py_ms`, `py_comments`), the `py` entries of
  `SLICE`;
- `scripts/clock_bounds_test.py`: class `PyCensus` (twenty-three cases) and its `py()` helper;
- `testdata/clock-bounds-legacy.json`: rewritten by `clock_lint.py --write-ledger`; the reason « T2: the census scans
  the Python tooling tests since TB2a » is then set on every `py` entry by a JSON load and dump in the tool's own
  format (`indent=1`), since `--write-ledger` only keeps reasons that already exist;
- `gates/guard-overrides.json`: two overrides, `scripts/clock_bounds.py` and `scripts/clock_bounds_test.py` being
  dependencies of the frozen TB1r gate (their ids follow the files' content and are recomputed at the witness commit).

No scanned Python test file changes in this block except `scripts/clock_bounds_test.py`, which holds no clock site
(T2 refuses growth in a changed file); FR1b's sites are named by the ledger, or by TB2b's explicit exit criteria.

## Measurements before the freeze (2026-12-29, this machine, idle)

Each criterion run verbatim (`bash -c <command>`) on the base tree (main 7c06d8f6 + D, the four implementation files
stashed) and three times on the witness tree (D + implementation), after the seventh review's SHOULD findings were
applied (log `TB2a-measure10.log` in the scratchpad: one base run, then three witness runs). Caps follow FR1
§ 4.6 (≥ 1.5 × the longest run, rounded up to the gate's usual steps).

| Criterion | Base | Witness (3 runs) | Cap |
| --- | --- | --- | --- |
| plan | pass, 0 s | pass, 0 / 0 / 0 s | 20 s |
| census-py | red: « the fixtures classify as [] » (no Python scanner), 0 s | pass, 217 fixture sites, 0 / 0 / 0 s | 60 s |
| tree-census | red: « files not scanned [...] » (80 files), 6 s | pass, 80 files, 90 sites, 7 / 7 / 7 s | 60 s |
| py-tests | red: « PyCensus has 0 tests, want >= 20 », 0 s | pass (OK, 23 cases), 0 / 0 / 0 s | 90 s |
| lint-spec-py | red: « 9 of 12 cases wrong » (Python sites neither refused nor covered), 0 s | pass, 12 cases, 1 / 1 / 0 s | 120 s |
| repo-check | pass, 6 s | pass, 0 problem(s), 7 / 7 / 7 s | 30 s |
| ledger | red: « no py entries », 0 s | pass, 82 sites in 60 entries, 6 / 7 / 6 s | 30 s |
| structure | red: « SLICE py entries {} », 0 s | pass, 0 / 0 / 0 s | 20 s |
| mutants | red: « the unmutated control did not pass PyCensus » (no PyCensus), 0 s | pass, control OK, 91/91 killed, 8 / 8 / 8 s | 120 s |
| lint | pass, 4 s | pass, 4 / 4 / 4 s | 600 s |
| inventory, github, simplify-report | after the candidate run | — | 60 + 180 + 20 s |

Sum of caps: 1 410 s ≤ 1 440 s (`max_minutes = 24`); `py-tests` may use its 20 s check and its 90 s run, 1 430 s
in the worst case.

The census of the witness tree, Python scope: 90 sites in 80 files (34 of them with a clock site, 9 reading the
clock itself, 3 only sleeping) — liveness 63 (timeout-arg 54, count-poll 4, deadline 3, alarm 1, one `def` default
used off-site), cost 7 (five upper, one lower elapsed, one appended elapsed asserted by a median:
`scripts/metrics_hooks_test.py:149`, a cost `elapsed-use` at the append since the fourth review; the fifth, sixth and seventh left
every site unchanged), misuse 7 (sleeps),
unattributed 5 (four `time.time` stamps, one clock read inside a lambda handed to a tool), data 6 (five `def`
defaults, one `alarm(0)`), interval 2; the ledger holds the 82 refused-class sites (60 entries, blocks TB2b: 14 sites
in 12 entries, TB2c: 68 sites in 48 entries), each with its T2 reason; `clock_lint.py --check` reports 0 problems.
