# FR1b — the rehearsal tests on a virtual clock (2026-12-22)

Block FR1b (standard, test of the tooling). Gate: `gates/FR1b.toml`; measurements before the freeze:
`gates/FR1b/FREEZE.md`. Parent: FR1 (`docs/plans/2026-12-21-fr1-freeze-rehearsal.md`, the rehearsal and its tests).
Rule applied: TB1 (`docs/plans/2026-12-22-tb1-clock-bounds.md` as frozen in commit `a60e4b9e`, branch `TB1-old`; the
TB1r rebuild under way in the `inkwell-TB1` worktree keeps the rule; neither is on `main`), rules 2 and 3: a cost is
asserted by counts or a fake clock, and real time is never a synchronization. TB1 leaves Python tooling tests out of its
census (« filed elsewhere »); they are block TB2 (§ 7).

Revision 1 (2026-12-22, after the blind reviews of Opus and Codex): the deadline check reads the time first (§ 3), the
fixture forces the worst interleaving on every held wait, a fourth seam mutant, block TB2, the replay commands (§ 6).
Revision 2 (2026-12-22, after the Opus re-check): the fixture applies a held advance only at the **first** read of a
deadline check (§ 3); revision 1 applied it at any read made during the check, so an advance left pending between a
check's two reads landed at its second read and the window was missed.

## 1. Defect

GitHub run 51009442302 (DC1's candidate, head `d9e9f0ae`, a diff that does not touch the rehearsal) failed `test:py`
in `scripts/gate_rehearse_test.py`, `test_fail_independent` (FR1-7), second part:

```
self.freeze(criterion("w", "timeout 1.2 sleep 0.7") + queued("a", 1.3) + queued("b", 0.4), minutes=0.03)
self.rehearse()
self.assert_no_finding()
AssertionError: ['w: green in 0.8 s on the base, past cap / 1.5 (1.2 s)'] is not false
```

The test file in that run is byte-identical to `main`'s (last changed by `d6623b3a`, FR1's implementation).

## 2. Root cause, with evidence

**Cause (one for every timed assertion of FR1-6 and FR1-7).** These tests assert properties of durations — a run's
`seconds`, its heavy.sh slot `waited`, the phase deadline — that the runner measures with real clocks the tests do not
control (`write_result`'s `time.monotonic`, `read_wait`'s `time.time`; only the deadline's `clock` was a seam, and the
tests did not replace it), and that the tests produce with real `sleep`s and a fake heavy.sh that sleeps and reads
`date`. Each assertion then holds only while the runner's own overhead (fork, exec, shell start, scheduler latency)
stays inside a margin of tens of milliseconds. A loaded runner spends that margin: the assertion fails for a reason
outside the code under test.

**The margin that broke.** `result_findings` flags a green run when `run_time > caps / CAP_MARGIN`. The trailer keeps
`seconds` rounded to 0.1 s (`seconds={seconds:.1f}`), and `1.2 / 1.5` is `0.7999999999999999` in binary floating
point. So `w` is flagged as soon as it takes 0.75 s of real time (recorded `0.8`), not 0.8 s. Measured
(`~/inkwell-scratch/fr1b-witness/margins.py`, `subprocess.run(…, shell=True)` timed as `write_result` times it,
n = 30, machine at rest): `timeout 1.2 sleep 0.7` takes 0.7045 to 0.7283 s, median 0.7099 s: **22 to 45 ms** of
margin.

**Reproduced.** On `main`, `test_fail_independent` and `test_caps` run under `heavy.sh` with `INKWELL_HEAVY_CPU=25%`
failed 2 runs of 2 with CI's exact message; the whole file at 10 % failed with `w: green in 0.8 s on the witness, past
cap / 1.5 (1.2 s)`, once also with `b: green in 0.2 s on the witness, past cap / 1.5 (0.2 s)`; the whole file at rest
and at 25 % passed once each: the failure depends on load, as on CI. Deterministically: the pre-FR1b test file under a
`sleep` that takes 0.1 s longer than asked (gate criterion `defect`) gives CI's finding on every run (FREEZE.md).

**Every place where real time decides an assertion** (old test file; margin = how much extra real time, or how much
less, flips the verdict; measured at rest unless noted):

| Test, criterion | Assertion | Real-time condition | Margin |
|---|---|---|---|
| FR1-7 part 2, `w` (`timeout 1.2 sleep 0.7`) | no finding | run < 0.75 s (rounding, above) | 22–45 ms (**broke on CI**) |
| FR1-7 part 2, `a`, `b` (`heavy.sh --timeout 0.2 true`, waits 1.3 and 0.4) | no finding | work beyond the fake wait (shell, `date`, `sleep` overshoot, `timeout true`) < 0.15 s (cap 0.2 / 1.5, rounded) | fake heavy.sh overhead 5–26 ms: ≈ 125 ms (broke at 10 % CPU) |
| FR1-7 part 2, `a`, `b` | no finding | `timeout 0.2 true` not killed | ≈ 0.2 s |
| FR1-7 part 2, phase | no finding | total work < 1.8 s (`minutes=0.03`) | ≈ 1 s |
| FR1-7 part 3, `a` (wait 0.8 s, budget `minutes=0.005` = 0.3 s) | payload never runs | the runner kills `a` before its real 0.8 s sleep ends | ≈ 0.5 s |
| FR1-7 part 3 | `waited 0\.\d s` | the open wait read at the kill < 0.95 s | ≈ 0.6 s |
| FR1-6 `close` (`timeout 1.2 sleep 0.9`) | `green in 0\.9\d* s` | run in [0.85, 0.95) s | 0.9053–0.9200 s: 30 ms above, 55 below |
| FR1-6 `outer` (`timeout 1.2 heavy.sh sleep 0.4`) | `green in 1\.\d s` | run in [0.95, 1.2) s, else killed | 1.005–1.026 s: ≈ 0.17 s above |
| FR1-6 `queued` | no finding | run − 0.6 s wait < 0.85 s | ≈ 0.4 s |
| FR1-6 `mixed`, `foreign` | finding, `(0\.9\|1\.\d)` | inner `timeout 0.6 sleep 0.3` not killed; `timeout 0.3 true` not killed | ≈ 0.3 s |
| FR1-6 `output` | finding | inner `timeout 1.2 … sleep 0.9` not killed | ≈ 0.3 s |
| FR1-6 `forged` | `for a 0\.\d s run` | run < 0.95 s | ≈ 0.9 s |
| FR1-6 `parallel` | no finding; kills `wait-sum-overlap` | the two waits overlap (the second heavy.sh queues within 0.6 s of the first) | ≈ 0.6 s, for the mutant's kill only |
| FR1-1 (`timeout 0.2 sleep 3`), FR1-3 (`timeout 1 sleep 5`) | killed at the cap | a real kill of a longer sleep | none: one-sided, a slower machine only makes the kill surer |
| every other criterion (`timeout 20 …`) | no cap finding | run < 13.3 s | a liveness bound of 13 s |

The last two rows are not defects: a `timeout N` kill of a longer `sleep` is exactly what FR1-1 and FR1-3 test, and
only a run longer than 13 s on a `timeout 20` command (a liveness bound) can flip the others.

**Not the fix: the rounding.** `0.8 > 0.7999999999999999` makes the effective threshold 0.75 s instead of 0.8 s. With
the 0.1 s resolution of the trailer this is a ±0.05 s artefact; on real gates (caps of tens to hundreds of seconds) it
is immaterial, and changing it would only move the test's margin from 22 to 72 ms: still a race. Left as is.

## 3. Fix

**Production, four lines in `scripts/gate.py`** (no behaviour change: the seams default to the clocks used today):

- `wall = time.time`, beside `clock = time.monotonic`: the wait file's clock (epoch seconds, as heavy.sh writes it);
  `read_wait` reads `wall()` for an open wait instead of `time.time()`;
- `write_result` times a run with `clock()` instead of `time.monotonic()`: the run time and the deadline share one
  clock, as their comparison assumes;
- `run_until`'s deadline check reads the time before the deadline: `if clock() >= end():` instead of
  `if end() <= clock():`. **Invariant:** `end()` (the deadline plus `min(read_wait(), credit)`) never decreases as time
  passes, since an open wait only grows and a closed one keeps its length. So an `end()` read after the time it is
  compared to is at least the deadline that held at that time: a clock jump between the two reads can delay a stop by
  one poll, never cause an early one. Read in the old order, `end()` can be the deadline of an earlier time compared
  with a later time: under the virtual clock, whose `tick` jumps from another process, that stopped `a` early in 12
  of 300 runs at rest and 3 of 60 under a 20 % quota (Opus review, finding 1; every failure that stale pair). Under
  `time.monotonic` the two reads are microseconds apart, so the change does not alter production; it removes the
  same latent hazard there (a scheduler pause between the reads). The wait computed before polling
  (`left = max(0, end() - clock())`) keeps its order: a stale `end()` there only shortens one poll.

**Tests, `scripts/gate_rehearse_test.py` (the frozen spec):**

- a **virtual clock** in a file outside both trees (`$FAKE_CLOCK/vclock`, integer µs), installed as `gate.clock` and
  `gate.wall` for every test; nothing advances it but criteria;
- `tick S [--from US] [--hold]` (on `PATH`): advances the clock to `max(now, from + S)`, under `flock`, and never
  sleeps. A criterion's run time is exactly the sum of its ticks, whatever the load;
- the **fake heavy.sh** writes `queued <pid> <virtual µs>`, ticks its wait from that time, writes `<pid> <seconds>`,
  then runs its command; it never sleeps nor reads `date`;
- **`HEAVY_FAKE_HOLD=1`, the worst interleaving on every run.** A held wait does not advance the clock itself: `tick
  --hold` writes the target to `$FAKE_CLOCK/pending`. The fixture's clock applies it at the runner's next deadline
  check, recognised as a read made while `run_until` handles its poll's `TimeoutExpired` (`sys.exc_info()`), and **just
  after that check's first read**: the check's first read returns the old time, its second read the new one. That is the
  window the Opus review found by rate (a jump between the two reads), now forced at every held wait in FR1-7: with
  `clock() >= end()` the check compares the old time with a deadline at least as late, and passes; with the old order,
  `end()` is the old deadline and `clock()` the new time, and `a` is stopped (mutant `deadline-before-clock`, killed in
  both halves, base and witness, in 40 of 40 runs, revision 2). The first read of a check is the first read under a
  given `TimeoutExpired` object (each poll raises a new one; the fixture keeps a reference to the last, so its identity
  is never reused); a `pending` written between a check's two reads waits for the next check's first read. Applying it
  at any read of the check (revision 1) let the second read apply it after returning the old time: both reads old, the
  window missed (Opus re-check: the old order escaped the witness half 4 times in 48, traced to the check's `clock()`
  applying the advance). The wait then stays open until the runner has read `gate.clock` three more times: `run_until`
  reads `clock()` once per (`clock`, `end`) pair, and its pairs alternate between computing the wait and checking the
  deadline, so the first two reads start two whole pairs on the advanced time, one of them a check, which may stop the
  run; the third read starts after that check. This is a handshake on events (the check happened, the runner looked
  again), the shape of `testing/synctest`'s rule that virtual time moves only once everything is durably blocked, not a
  timed wait;
- **`HEAVY_FAKE_PEERS=n`**: each fake heavy.sh starts its wait once n have queued (a barrier on the wait file's lines),
  so concurrent waits overlap by construction and `parallel` kills `wait-sum-overlap` on every run;
- the tests set `gate.EXTENSION_POLL_SECONDS = 0.01`: how often the runner looks, never what it decides;
- the timed scenarios are scaled ×100 (virtual seconds cost nothing), so every **real** `timeout` left in a criterion
  is a liveness bound of 20 s or more, and the two waits of the fixture (`--hold`, `--barrier`) give up after 5 s,
  a declared liveness bound (TB1 rule 1): a runner that never checks its deadline during a slot wait fails there.

**The assertions keep their meaning, with exact values** (no cap raised, no regex loosened; every regex is anchored
and exact now):

| Old | New |
|---|---|
| `close: green in 0\.9\d* s … \(1\.2 s\)` | `^close: green in 90\.0 s on the base, past cap / 1\.5 \(120 s\)$` |
| `outer: green in 1\.\d s … \(1\.2 s\)` | `^outer: green in 100\.0 s … \(120 s\)$` |
| `mixed`/`foreign`: `(0\.9\|1\.\d)\d* s … \(0\.9 s\)` | `90\.0 s … \(90 s\)$` |
| `output: (0\.9\|1\.\d)\d* s … \(1\.2 s\)` | `90\.0 s … \(120 s\)$` (its forged `heavy-wait=500` ignored) |
| `forged: … 9\.0 s … for a 0\.\d s run` | `900\.0 s … for a 0\.0 s run$` |
| FR1-7 part 2: 1.8 s, `w` 0.7 s, `a` waits 1.3 s, `b` 0.4 s | 180 s, `w` 70 s, `a` 130 s and `b` 40 s held, each advance landing inside a check |
| FR1-7 part 3: 0.3 s, `a` waits 0.8 s, `waited 0\.\d s` | 30 s, `a` 80 s held, `waited 80\.0 s … rehearse again$` |

The prototype (`~/inkwell-scratch/fr1b-witness/tree`): the 20 tests pass in about 9 s (27.7 s before: the real
sleeps are gone), under a 20 % CPU quota with a `sleep` one second slower too (criterion `loaded`), and kill FR1's 33
mutants plus the four below. FR1-7 alone, revision 1: 0 failures in 300 runs at rest and 0 in 60 under a 20 % quota
(gates/FR1b/FREEZE.md, « Revision 1 »).

**On a tree whose `gate.py` has no seam (main's), the new tests fail, by design.** The frozen test file is the
spec, `gate.py`'s four lines the implementation: the base of the rehearsal is exactly that tree, and the criteria that
run the new tests are declared `red` there (`py` and `loaded`, `red_because = "close: green in 90"`: `close` measured
in 0.1 s of real time where 90.0 s of virtual time were spent, and `a`, `b`, `queued`… carry a 60 to 130 s slot wait
for a 0.1 s run; `fr1-mutants`, whose control run is that red `py`; `clock-mutants` and `structure`, whose anchors
and checks are the seams). The Codex review ran the tests on the worktree, which holds the spec but not the
implementation: it saw that base, red for that reason. The witness is the same tree with the prototype's `gate.py`
(§ 6, replay).

## 4. Alternatives

- **Raise the caps or loosen the regexes** (`timeout 2 sleep 0.7`, `0\.\d+`): moves the race, does not remove it, and
  is what the golden rule and TB1 rule 6 forbid. Rejected.
- **Unit tests of `result_findings` and `run_until` with hand-made trailers**: exact, but drops the end-to-end path
  FR1 chose on purpose (the wait file passed through the environment, written by heavy.sh, read by `read_wait`, the
  trailer recomputed by G-5). Rejected as a replacement; the virtual clock keeps that path whole.
- **A skewed clock (real time plus a virtual offset)**: simple, but real overhead still adds to every duration; it
  only widens the margins by scaling. Rejected: still a margin.
- **libfaketime** (`LD_PRELOAD`, `FAKETIME`): fakes time for subprocesses too, but each child gets its own instance
  (speed-ups do not carry across children), `CLOCK_MONOTONIC` and `sleep` handling are build- and version-dependent,
  statically linked tools escape it, and it is a new system dependency on the CI image. Rejected.
- **In-process time patching** (`unittest.mock` on `time`, `time-machine`): does not reach the shell criteria and
  the fake heavy.sh, which are separate processes. Rejected; the file-backed clock is the cross-process equivalent.
- **A full discrete-event scheduler** (advance virtual time only when every process is blocked, as `synctest` does
  inside one Go process): the general solution, but it needs to know when every process of a criterion's tree is
  blocked. The tests need it at one point only (a slot wait across a deadline check), which the hold handshake covers.
  Kept as the reference model, not built.

## 5. Mutants the tests must still kill

FR1's catalogue, `scripts/gate_rehearse.mutants.toml`, unchanged (33; gate criterion `fr1-mutants`, FR1's command
verbatim): on the prototype all 33 are killed by a failure of their named test, those of FR1-6 (`cap-ignored`,
`wait-not-subtracted`, `wait-subtracted-outer`, `wait-any-cap`, `wait-from-output`, `wait-sum-overlap`,
`foreign-timeout-trusted`) and FR1-7 (`stops-at-first`, `deadline-counts-wait`, `deadline-counts-own-wait`,
`wait-extension-unbounded`) included. `deadline-counts-own-wait` (no extension: `run_until` waits `left` seconds of
real time and never reads the clock) is killed through the hold's 5 s liveness bound: no deadline check reads the
clock, the held advance is never applied, `a`'s hold gives up, `a` fails, a finding.

New, on the seams (criterion `clock-mutants`, inline so FR1's frozen catalogue keeps its exact id list):

| Mutant | Change | Killed by | How |
|---|---|---|---|
| `seconds-real` | `write_result` timed by `time.monotonic` | FR1-6 | `close` green in 0.0 s: no cap finding |
| `wall-real` | `read_wait`'s open wait against `time.time` | FR1-7 | part 3 only: the open wait is measured from the virtual queue time to the real epoch, `slot-starved: waited 797933661.8 s` where `waited 80.0 s` is asserted. Part 2 passes under the mutant: the extension is capped by `credit` and the recorded waits are closed spans (Opus review, finding 4, replayed) |
| `open-wait-ignored` | open waits left out of `read_wait` | FR1-7 | `a`, its wait open at a check on the advanced time, is stopped at the deadline (`a: expected pass, exit deadline`) |
| `deadline-before-clock` | `run_until` checks `end() <= clock()` again | FR1-7 | the fixture lands `a`'s 130 s advance between the check's two reads: the stale `end()` stops `a` in each half (`a: expected pass, exit deadline on the base`, `a: required on the witness, exit deadline`), 40 runs of 40, both halves every time (revision 2; revision 1's fixture let the witness half escape 4 times in 48) |

`open-wait-ignored` and `deadline-before-clock` give the same message; neither can come from a race any more: the
correct runner with the forced interleaving passed 300 of 300 runs (revision 1), then 100 of 100 at rest and 40 of
40 under a 20 % CPU quota with the revision-2 fixture.

Each seam mutant replayed 40 times on its named test, with the revision-2 fixture
(`~/inkwell-scratch/fr1b-witness/halves.py`, logs in `halves/<mutant>/`), each half counted on its own:
`seconds-real` 40 of 40 runs killed in both halves (`forged: a slot wait of 900.0 s recorded for a 0.0 s run on the
base` and `… on the witness`); `wall-real` 40 of 40, in part 3's base half, the only half that runs there (the base is
slot-starved with a wrong wait, so the rehearsal stops before the witness); `open-wait-ignored` 40 of 40 in both halves
(`a` and `b` stopped at the deadline, base and witness); `deadline-before-clock` 40 of 40 in both halves.

## 6. Gate

`gates/FR1b.toml`: `structure` (the seams, the fixture's shape, no real `sleep` in FR1-6 and FR1-7), `py`, `loaded`
(20 % CPU quota and a `sleep` one second slower), `defect` (the pre-FR1b test file reproduces CI's finding under a
0.1 s slower `sleep`, on both halves), `fr1-mutants`, `clock-mutants`, `runner-tests` (FR1's guard, verbatim);
`inventory`, `github`, `simplify-report` after the candidate.

**Replay of the witness, exact commands** (the tree plus `~/inkwell-scratch/fr1b-witness`, nothing of it in the tree;
`W` the worktree, `S` the scratch directory):

```sh
W=/home/mathieu/GolandProjects/inkwell-FR1b S=~/inkwell-scratch/fr1b-witness
# 1. A copy of the worktree's runner files, the implementation applied (four lines, gate.py.patch):
rm -rf "$S/replay" && mkdir -p "$S/replay/.claude"
cp -r "$W/scripts" "$W/.githooks" "$S/replay/" && cp -r "$W/.claude/hooks" "$S/replay/.claude/"
patch -d "$S/replay" -p0 < "$S/gate.py.patch"
cmp "$S/replay/scripts/gate.py" "$S/tree/scripts/gate.py"   # the prototype, byte for byte
# 2. The tests, the gate's commands for py and the seams:
(cd "$S/replay" && "$W/scripts/heavy.sh" --timeout -k 10 45 python3 -m unittest scripts/gate_rehearse_test.py)
# 3. Every criterion verbatim, base then three witness rounds (copies the prototype's gate.py into W, then main's back):
"$S/run-all.sh"
```

`run-all.sh` refuses to start unless `W`'s `gate.py` is main's, runs each criterion with `bash -c` in `W` through
`run-criteria.py` (logs in `$S/runs/`), and restores main's `gate.py` (`cmp` checked) at the end. The rehearsal of
rule G-5 is the same layout: stage D (the toml, the plan, this note, the test file), put the prototype's `gate.py`
in the worktree unstaged, then `python3 scripts/gate.py --rehearse FR1b`.

## 7. Open points

- **TB2** (`PROGRESS.md`; `docs/architecture/coherence.md` § 5): TB1's census leaves Python tooling tests out, and ten
  sites in seven of them let a real duration decide an assertion, the shape of this defect (Opus review, finding 2,
  static classification; Codex review, finding 6, for `candidate_run_test.py` CR-7 and `heavy_cap_test.py`
  `check_cap`):

  | File, test | Shape | Margin | TB1 rule |
  |---|---|---|---|
  | `metrics_hooks_test.py` `test_heavy_exclusive_wait_is_recorded` | `time.sleep(0.4)` « the holder has the only slot », then `wait_s >= 0.8` with a 1.5 s holder | ≈ 0.3 s | 3, 2 |
  | `metrics_hooks_test.py` `test_qpush_starts_detached_collect_without_waiting` | `took < 2.0` against a fake that sleeps 3 s | ≈ 1 s | 2 |
  | `metrics_hooks_test.py` `test_python_emit_median_under_5ms_over_50_calls` | a median of 50 wall-clock timings `< 5 ms` | load | 2 (a benchmark) |
  | `metrics_hooks_test.py` `test_heavy_event_records_wait_run_and_exit_code` | `wait_s < 1.0` | ≈ 1 s | 1 |
  | `heavy_cap_test.py` `check_cap`, `test_wait_file` | `hold_slot(1)`: the next call must queue before a 1 s sleeper ends; `elapsed > 2`; `elapsed < 3` | ≈ 0.9 s; 2 s | 3, 1 |
  | `heavy_cap_test.py` `test_wait_file_closes_every_wait` | `hold_slot(10)` outlives the job's first poll (5 s) | ≈ 5 s | 3 |
  | `gate_deadline_test.py` `test_run_stopped_at_the_deadline` | a skewed real clock: `first` must finish in 2 s of real time | ≈ 1.9 s | 3, 1 |
  | `heavy_scope_test.py` `settled()` | `time.sleep(0.5)`, then « no child alive » | 0.5 s | 3 |
  | `scratch_test.py` `test_a_killed_run_is_reclaimed…` | `time.sleep(0.2)` after `killpg` | 0.2 s | 3 |
  | `candidate_run_test.py` CR-7 | `< 15` s for a 2 s budget | ≈ 13 s | 1 (a liveness bound to declare) |

  FR1b files them and does not fix them: each needs its own measurement under the CI's quota first.

## Sources

- TB1 rule: `docs/plans/2026-12-22-tb1-clock-bounds.md` at commit `a60e4b9e` (branch `TB1-old`), « The rule », 1
  to 3; its census exclusions (« Python tooling », « filed elsewhere »).
- Go, `testing/synctest`: time in a bubble advances only when every goroutine is durably blocked —
  <https://pkg.go.dev/testing/synctest>, <https://go.dev/blog/synctest>, <https://go.dev/blog/testing-time>.
- Martin Fowler, « Eradicating Non-Determinism in Tests » (time is a named cause) and « Clock Wrapper » —
  <https://martinfowler.com/articles/nonDeterminism.html>, <https://martinfowler.com/bliki/ClockWrapper.html>.
- Mark Seemann, « Test-double clocks » — <https://blog.ploeh.dk/2022/06/27/test-double-clocks/>.
- libfaketime, faketime(1): per-child instances, `FAKETIME_DONT_FAKE_MONOTONIC`, static binaries unaffected —
  <https://manpages.debian.org/bookworm/faketime/faketime.1.en.html>,
  <https://raw.githubusercontent.com/wolfcw/libfaketime/master/README>.
- Python, floating-point arithmetic (why `1.2 / 1.5` is `0.7999999999999999`) —
  <https://docs.python.org/3/tutorial/floatingpoint.html>.
