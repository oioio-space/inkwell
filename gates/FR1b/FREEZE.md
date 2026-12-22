# FR1b freeze

Plan: `docs/plans/2026-12-22-fr1b-rehearsal-test-clock.md`. Freeze set (D): `gates/FR1b.toml`, the plan,
`scripts/gate_rehearse_test.py` (the spec: FR1-6 and FR1-7 on the virtual clock), this note. The implementation
(four lines of `scripts/gate.py` since revision 1: the `wall` seam, `read_wait` reading it, `write_result` timed by
`clock`, `run_until`'s check `clock() >= end()`) is not in D; its prototype is
`~/inkwell-scratch/fr1b-witness/tree/scripts/gate.py`, its patch `~/inkwell-scratch/fr1b-witness/gate.py.patch`.

Expected on the base (main `508f2a32` plus D, so the new tests with main's `gate.py`, which has none of the four
lines): `structure` red (no `wall` seam, no clock-first check), `py` and `loaded` red (`close` green in 0.1 s of real
time where 90.0 s of virtual time were spent: base `gate.py` times runs with `time.monotonic`; `red_because = "close:
green in 90"`), `fr1-mutants` red (its control run is that red `py`), `clock-mutants` red (the anchors are the seams);
`defect` green on both halves; `runner-tests` green; `inventory`, `github`, `simplify-report` after the candidate.
Running the new tests on the worktree as it stands (D without the implementation) is this base, red for this reason:
what the Codex review saw (its finding 1), not a witness result. The witness replay: plan § 6, « Replay ».

## Runs (first version; superseded by « Revision 1 » below, kept as the record)

Each command run verbatim with `bash -c`, cwd the FR1b worktree, by `~/inkwell-scratch/fr1b-witness/run-criteria.py`
(logs in `~/inkwell-scratch/fr1b-witness/runs/`), 2026-12-22 between 10:07 and 10:17 CET, development machine, other
heavy jobs running (the seconds below include heavy.sh slot waits, which the `--timeout` caps leave out). Base: the
worktree with `main`'s `gate.py` and D. Witness: the same with the prototype's `gate.py` copied in, three rounds, then
`main`'s `gate.py` copied back (`cmp` checked). Not staged, so not rehearsed by `gate.py --rehearse`: the integrator
stages D and rehearses (rule G-5).

| Criterion | Cap (s) | Base exit, s | Witness exits | Witness s (3 runs) | Base log, last lines |
| --- | --- | --- | --- | --- | --- |
| structure | 20 | 1, 0.1 | 0, 0, 0 | 0.0, 0.0, 0.0 | `FR1b structure: ['gate.py has no module-level wall = time.time seam', 'read_wait does not read the wall seam alone', 'write_result is not timed by the clock seam alone']` |
| py | 45 | 1, 37.1 (slot wait) | 0, 0, 0 | 23.3 (slot wait; 8.1 in the tests), 9.1, 8.7 | `FAIL: test_caps … ('^close: green in 90\\.0 s …', [… 'queued: a slot wait of 60.0 s recorded for a 0.1 s run on the base' …])`; `FAIL: test_fail_independent` (`a: a slot wait of 130.0 s recorded for a 0.1 s run`) |
| loaded | 120 | 1, 27.5 | 0, 0, 0 | 29.6, 32.5, 30.6 | same two failures, `close: green in 90` |
| defect | 120 | 0, 5.8 | 0, 0, 0 | 5.9, 5.8, 5.9 | `FR1b defect reproduced: w: green in 0.8 s on the base, past cap / 1.5 (1.2 s)` |
| fr1-mutants | 280 | 1, 7.1 | 0, 0, 0 | 68.9, 75.8, 68.3 | `FR1 mutants: the control run of the unmutated copy is not green (exit 1)`; witness: control passes, 33 of 33 killed by their named test |
| clock-mutants | 120 | 1, 0.1 | 0, 0, 0 | 3.9, 4.4, 3.7 | `FR1b clock-mutants: ['seconds-real: anchor found 0 times', 'wall-real: anchor found 0 times']`; witness: 3 of 3 killed |
| runner-tests | 120 | 0, 11.3 | 0, 0, 0 | 13.4, 12.1, 10.6 | `Ran 89 tests … OK` |
| inventory | 60 | 0, 5.1 | — | — | `inventory: 0 unfiled item(s)` (executable on the base) |
| github | 180 | 1, 0.1 | — | — | `gates/FR1b/GITHUB.md names no « run: <id> » line` (expected before the candidate) |
| simplify-report | 30 | 1, 0.0 | — | — | `FR1b /simplify review evidence is absent` (expected before step 3) |

Every red criterion's base log matches its `red_because` (`grep -c`: `close: green in 90` twice in `py`'s and
`loaded`'s logs; the control-run message once in `fr1-mutants`'s). After the runs, one line of the test file was
wrapped to 120 columns (no change of meaning); the test file was run again on the base copy (2 failures, as above) and
on the witness copy (20 tests, OK, 9.9 s).

Caps (rule FR1 § 4.6, at least 1.5 × the longest of three green runs): every cap is above 1.5 × the longest witness
run (py 13.7, loaded 48.8, defect 8.9, fr1-mutants 113.7, clock-mutants 6.6, runner-tests 20.1); `fr1-mutants` and
`runner-tests` keep FR1's caps with FR1's commands verbatim. Sum 1 095 s <= 1 140 s (max_minutes 19).

G-rules on the toml (`deadline_problem`, `spec_tests_problem`, `gate_pkgs_problem`, `candidate_problem`, called on the
worktree): all None; every `red_because` usable (does not match the empty string).

## Earlier measurements (the defect, before the gate)

- `~/inkwell-scratch/fr1b-witness/margins.py`, n = 30, at rest: `timeout 1.2 sleep 0.7` 0.7045 to 0.7283 s (median
  0.7099), `timeout 1.2 sleep 0.9` 0.9053 to 0.9200 s, the fake heavy.sh's 0.6 s wait plus `sleep 0.4` 1.0053 to
  1.0256 s, `timeout 0.2 true` 1.9 to 3.0 ms; `1.2 / 1.5 = 0.7999999999999999`.
- `main`, `test_fail_independent` and `test_caps` under heavy.sh: at rest 3 of 3 OK; `INKWELL_HEAVY_CPU=25%` 2 of 2
  FAIL (`w: green in 0.8 s on the base, past cap / 1.5 (1.2 s)`); 10 % 2 of 2 FAIL (once with `b: green in 0.2 s on
  the witness, past cap / 1.5 (0.2 s)` too).
- `main`, the whole file: at rest OK (27.7 s), 25 % OK (35.5 s), 10 % FAIL (`w: green in 0.8 s on the witness …`):
  load-dependent, hence the deterministic `defect` criterion (a `sleep` 0.1 s slower: 4 of 4 runs reproduce it, base and witness).
- The prototype's FR1 mutant catalogue run before the gate existed: control green, 33 of 33 killed in about 90 s.

## Revision 1 (answers the two blind reviews of 2026-12-22)

What changed: the witness `run_until` reads the time before the deadline (`if clock() >= end():`, the fourth
implementation line), the fixture forces the stale-pair window on every held wait (`HEAVY_FAKE_HOLD`: the advance is
applied by the test's `now()` inside the poll's `TimeoutExpired`, after it returned the old time), the seam mutant
`deadline-before-clock` restores the old order, `structure` refuses it, and block TB2 holds the Python tests that
still assert real time (plan § 7). Every criterion command was run verbatim again
(`~/inkwell-scratch/fr1b-witness/run-criteria.py`, log `criteria-r1.log`, per-criterion output in `runs/`):

| Criterion | Base (main's gate.py) | Witness 1 | Witness 2 | Witness 3 | Cap |
|---|---|---|---|---|---|
| structure | exit 1, 4 items (the run_until order among them) | 0.0 s | 0.0 s | 0.0 s | 20 |
| py | exit 1, 2 failures, `close: green in 90` absent | 460.2 s (9.8 s of tests, the rest a heavy.sh slot wait) | 7.6 s | 7.7 s | 45 |
| loaded | exit 1, same 2 failures | 28.5 s | 27.9 s | 27.9 s | 120 |
| defect | exit 0, `w: green in 0.8 s on the base, past cap / 1.5 (1.2 s)` | 5.8 s | 5.8 s | 5.8 s | 120 |
| fr1-mutants | exit 1, the control is not green | 46.6 s, 33/33 | 46.7 s, 33/33 | 47.2 s, 33/33 | 280 |
| clock-mutants | exit 1, anchors seconds-real, wall-real, deadline-before-clock absent | 4.6 s, 4/4 | 4.7 s, 4/4 | 4.8 s, 4/4 | 120 |
| runner-tests | exit 0, 89 tests | 10.5 s | 10.9 s | 10.6 s | 120 |
| inventory (after-candidate) | exit 0 | | | | 60 |
| github (after-candidate) | exit 1, no « run: » line | | | | 180 |
| simplify-report (after-candidate) | exit 1, absent | | | | 30 |

Every cap is still at least 1.5 × the longest witness run (the work, slot waits excluded as the gate counts them):
py 9.8, loaded 28.5, defect 5.8, fr1-mutants 47.2, clock-mutants 4.8, runner-tests 10.9; sum 1 095 s <= 1 140 s.
Only comments changed in the toml and the test after these runs; the test file was run again afterwards on the
witness replay (step 2 of plan § 6: 20 tests OK, 7.9 s) and on the base (2 failures, `close: green in 90` absent).

Stability of FR1-7 (`loop.sh`, `test_fail_independent` alone, under heavy.sh): witness 0 failures in 300 runs at
rest (`loop-rest.log`), 0 in 60 under `INKWELL_HEAVY_CPU=20%` (`loop-cpu.log`); the Opus review had measured 12/300
and 3/60 with the old order. `deadline-before-clock` (the old order on the witness, `mut-dbc/`): killed 20 of 20
runs (`mut-dbc-loop.log`, `a: expected pass, exit deadline on the base`); these counts did not tell the halves apart,
and the Opus re-check found the witness half escaping 4 times in 48: see « Revision 2 ».
`wall-real` (`mut-wr/`): killed in part 3 (`slot-starved: waited 797933661.8 s`), part 2 passes.

## Revision 2 (answers the Opus re-check of 2026-12-22)

What changed: only the frozen test file. The fixture's `now()` applies a held advance at the **first** read of a
deadline check, the first read under a given `TimeoutExpired` (it keeps a reference to the last one), never at a later
read of the same check; a `pending` written between a check's two reads waits for the next check's first read.
Revision 1 applied it at any read made during the check, so the check's second read could apply it after returning
the old time (the re-check's trace `dbctr-22.txt`): the old order escaped the witness half 4 times in 48. Comments in
the toml, the test and plan §§ 3 and 5 say so; no criterion command changed, and the witness `gate.py` is unchanged.

Seam mutants, 40 runs each on their named test, each half counted on its own
(`~/inkwell-scratch/fr1b-witness/halves.py`, `halves.log`, one log per run in `halves/<mutant>/`):

| Mutant | Test | Killed | Halves |
|---|---|---|---|
| seconds-real | FR1-6 | 40 of 40 | base and witness every run (`forged: a slot wait of 900.0 s recorded for a 0.0 s run`) |
| wall-real | FR1-7 | 40 of 40 | part 3's base half every run (slot-starved with a wrong wait; the witness half does not run there) |
| open-wait-ignored | FR1-7 | 40 of 40 | base and witness every run (`a` and `b` stopped at the deadline) |
| deadline-before-clock | FR1-7 | 40 of 40 | base and witness every run (`a: expected pass, exit deadline on the base`, `a: required on the witness, exit deadline`) |

Every criterion command run verbatim again (`criteria-r2.log`, output in `runs/`; revision 1's moved to `runs-r1/`):
the base gives the same results as in revision 1 (`structure`, `py` 26.6 s, `loaded` 25.5 s, `fr1-mutants`,
`clock-mutants`, `github`, `simplify-report` red for their stated reasons; `defect` 5.8 s, `runner-tests` 10.5 s,
`inventory` 4.5 s green); the witness, three rounds, all exit 0: `py` 7.7 / 7.8 / 7.8 s, `loaded` 28.8 / 28.3 / 28.4,
`defect` 5.8 ×3, `fr1-mutants` 46.7 / 48.6 / 48.6 (33/33), `clock-mutants` 4.7 / 4.7 / 4.8 (4/4), `runner-tests`
10.8 / 10.5 / 10.4, `structure` 0.0. Every cap stays at least 1.5 × the longest run (fr1-mutants 48.6 × 1.5 = 72.9
<= 280); the worktree's `gate.py` was restored to main's and checked.

Stability of FR1-7 on the witness with the revision-2 fixture (`loop.sh`): 0 failures in 100 runs at rest
(`loop-rest2.log`), 0 in 40 under `INKWELL_HEAVY_CPU=20%` (`loop-cpu2.log`).

## Review

Two blind reviews (2026-12-22), both REVISE; each finding and where it is answered:

- Opus 1 (blocking, stale `end()`/`clock()` pair in `run_until`): the clock-first check, the forced window, the
  `deadline-before-clock` mutant and the loops above; plan § 3.
- Opus 2 and Codex 6 (other Python tests assert real time; `candidate_run_test.py` CR-7, `heavy_cap_test.py`
  `check_cap`): block TB2 in `PROGRESS.md` and `docs/architecture/coherence.md` § 5, ten sites in plan § 7.
- Opus 3 (TB1 citation): plan header.
- Opus 4 (`wall-real` description): plan § 5, the toml comment and the test comment (part 3, not a give-up).
- Opus 5 (`defect` one-sided under extreme load): a note on the `defect` criterion in the toml.
- Codex 1, 3 and 5 (the tree's `gate.py` has no seams, so the new tests fail there): by design; the base column above
  and the toml header name which criteria are red for that reason, with their `red_because`; the witness replay from
  the tree plus `~/inkwell-scratch/fr1b-witness` is in plan § 6 (exact commands, `cmp` against the prototype).
- Codex 2 (evidence not replayed): plan § 6 replays the CI line (`defect`) and the witness on a fresh copy.
- Codex 4 (real-time liveness in `tick`): only `--hold` and `--barrier` give up, after 5 s, as a declared liveness
  bound (rule TB1 rule 1); no verdict reads real time.
- Opus re-check (the fixture applied a held advance at a check's second read too, so the window was not forced on
  every held wait): « Revision 2 » above; plan § 3.
- Codex 5 (`REHEARSAL.md` absent): the G-5 rehearsal runs on the staged freeze set, which only the integrator stages
  (`python3 scripts/gate.py --rehearse FR1b`).
