# TB2b — /simplify

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=medium`), read-only, on the implementation diff
against `c4b97fd3` plus the two new files (brief and report in the integrator's scratchpad, `tb2b/simplify-brief.md`,
`simplify-report.md`); applied by the integrator in one pass, then the guard overrides re-covered with
`scripts/guard_reid.py` on both bases.

## Findings (reuse, simplification, efficiency, altitude)

- S1 `scripts/guard_reid.py`: the guard ran a second time on every base even when no override was written.
- S2 `scripts/guard_reid.py`, `scripts/guard_reid_test.py`, `docs/pitfalls.md`: names and texts left over from the
  « move » behaviour (`reassign`, the `--check` help, the pitfalls line).
- S3 `scripts/testwait.py`: `_ready` returned a list nobody read, suggesting an order that the `wait_fifo` docstring
  denies.
- S4 `scripts/clock_p99.py`: the wall time threaded through `py_drive` (a 3-tuple) for one caller; the test needed two
  dummy clock readings for the `--list` call.
- S5 `scripts/gate-selftest.py`: `signalled` guarded a `None` pidfd that cannot occur (the child is not reaped yet, so
  a zombie still opens); `metrics_hooks_test.py` relies on the same fact without a guard.
- S6 `scripts/clock_lint.py`: « survivors keep their reason, new groups take the option » split over an `if` and an
  `elif` that retests membership.
- S7 `scripts/heavy_cap_test.py`: « heavy.sh polls every 5 s » stated twice in four lines.
- S8 `scripts/metrics_hooks_test.py`: the emit test's `51` and `50` are a sample size left from the median; the rule
  (one open per event, plus one on a missing store) hidden behind bare numbers.
- O1 `scripts/metrics_hooks_test.py`, `scripts/heavy_cap_test.py`: two parsers of the heavy.sh wait-file format.
- O2 `gates/guard-overrides.json`: the two `guard_reid_test.py` reasons said « none changed » while three cases were
  rewritten.
- N1-N4: see « Set aside ».

## Applied

- S1: the verdict loop reruns the guard only when an override was written; otherwise the first run's exit code and
  output are the verdict.
- S2: `reassign` → `cover`, the help says « report only, add nothing », the pitfalls line describes the addition.
- S3: `_ready` returns `None`; the `select` line and the `if not readable:` block (anchors W4-W6) unchanged.
- S4: `py_drive` returns its 2-tuple again; `py_measure_once` reads the clock on both sides of the call; the test's
  fake clock has two readings.
- S5: `finally: os.close(pfd)`.
- S6: one expression chooses the reason (`prev` for a surviving group, the option for a new one), one `if` writes it.
- S7: the trailing comment dropped.
- S8: `events = 50` named; the expected opens are `events + 1` and `events`.
- O2: the two reasons rewritten (« three Reassign cases rewritten for the add-per-base semantics, one added »).

## Set aside

- O1 (reuse): a shared parser of the wait-file format for two test files is a new module for two callers; TB2c edits
  both files and takes it (noted on the TB2c line of `PROGRESS.md`).
- N1 (altitude): `wait_fifo(also=pid)` opening and closing the pidfd itself, as `wait_exit` does — blocked by the
  frozen `also=` shapes, the W13 anchor and the measured test file; TB2c.
- N2 (reuse): one helper for « pgrep, then `wait_exit` on each pid » (`heavy_scope_test.py`, `scratch_test.py`, and
  the older polls of `gate_deadline_test.py:147` and `perf/cpu_test.py:167`) — blocked by the frozen `wait_exit`
  shapes; TB2c, with those polls.
- N3 (altitude): the qpush test's 0.2 s poll on the marker could be a second FIFO; the plan leaves this poll to TB2c
  (a new `timeout=` changes the ledger).
- N4 (altitude): additions-only overrides accumulate dead ids (27 for this block before the pass); pruning entries of
  a decision that neither base reports, only with `--freeze`, needs its own tests — TB2c (`guard_reid.py` prune).
- `testwait_test.py` repeated `mock.patch.object` and `Popen` + `addCleanup` pairs: small gain, and any edit forces the
  99-run measurement again (the row's evidence is tied to the file's digest).

## Verified

After the pass (2026-12-29, 16:20): `guard_reid_test`, `clock_p99_test`, `clock_lint_test`, `testwait_test`,
`metrics_hooks_test` and `heavy_cap_test` under `heavy.sh` (95 tests, OK); the `structure` criterion (0 findings) and
the `testwait-mutants` criterion (14/14 killed, `_ready`'s anchors intact); `clock_lint.py --check` 0 problems and
the ledger regenerated unchanged; `scripts/guard_reid.py` covered the edited files on both bases (main and the
rehearsal's freeze tree), the guard passing on each; then the gate rehearsal (`gates/TB2b/REHEARSAL.md`) on the final
code. `scripts/testwait_test.py` is untouched by the pass: the row's evidence stands (digest in `FREEZE.md`);
`scripts/testwait.py` changed after the measurement (S3: `_ready` returns `None`), which cannot move a 43 ms floor
against a 10 000 ms value (blind code review, note N4).

## Blind code review (correctness), applied in the same pass

`gates/TB2b/REVIEW.md` « Code »: one MUST-FIX and three SHOULD applied — F1 the bounds on `wait_s` cancelled
heavy.sh's start out (`q` and `seconds` share `t_start`): a recorded instant before each launch (a file's mtime)
now pins it (`q ≥ before`; unqueued: `wait_s + run_s ≤ ts − before`), in `metrics_hooks_test.py` and
`heavy_cap_test.py`; F2 `settled()` could run `pgrep` between the shell's fork and the sleep's exec: the job's script
records `$!` and `settled()` waits on it too; F3 `guard_reid.py` copies a reason only for whole-file kinds, or for a
line-level finding whose text is already covered on another base; F4 three override reasons rewritten to what the
diff does. Round 2 (ACCEPT, two should): the line-level exception of `cover` was dead code (the guard never lists a
covered finding among its failing lines) → removed, whole-file kinds only; and F5's set-aside named a frozen shape
the gate does not have → applied: `test_wait_file`'s holder holds until the probe's own `queued` line is read from
the wait FIFO, then is released (no 1 s window). Set aside: N1 (the `finally` of `overlap` on an already failing
run).

After round 2, the only later edit is `gates/guard-overrides.json`: the three content-hashed ids of the two
`heavy_cap_test.py` line-level overrides and of the legacy-ledger override are rewritten for the F5 text (same
reasons, one phrase refreshed); nothing to simplify, checked by `guard_reid.py` passing on both bases.
