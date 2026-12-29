# TB2b — blind reviews

## Specification

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=high`), blind (briefs and reports in the integrator's
scratchpad, `tb2b-spec-review/brief1-3.md`, `report1-4.md`); the plan, the gate, the two mutant catalogues and the
freeze record before the freeze, the drafts of the conversions and of the wait module read as sketches of the shapes
the gate pins.

- round 1 (REJECT: 9 must-fix, 10 should, 10 notes): the mutant control named the module as a test; the `*` row the
  gate required is refused by the lint (one subject per test since); `candidate_run_test.py` would have exceeded its
  T1 budget (one literal `timeout=15` in `check()` since); `py-tests`' `red_because` named the wrong file; W12
  survived the final test shape; the plan described the read-only FIFO open that W11 forbids and promised an exit
  status a pidfd cannot give; `gate_deadline_test.py`'s state proofs could not tell a stopped criterion from one that
  ended by itself (`sentinel/slept` since); the recorded wait (`wait_s`, the wait file's seconds) was no longer tested
  anywhere (bounded by heavy.sh's own `queued` instant and the holder's and job's marks since); the qpush collect and
  `overlap` still depended on a real duration (released by FIFOs the test holds since). Should: `also=` decided by
  state (W13), `child.poll()` after `wait_exit` and W14, `wait_event`'s expiry on a stub, the fake's arguments
  asserted, the refbuild arrival count, mutants of the tools the converted tests prove (`tool-mutants`, T1-T6),
  `clock_lint_test` run and its `--reason` case named, caps as `gate.py` sums them, the implementation list, a 3 s
  holder in both cap cases.
- round 2 (final under method v2 rule 3; REJECT: 1 must-fix, 4 should, 4 notes): the exclusive half of `overlap`
  released the holder as soon as `other` was started, which a non-exclusive heavy.sh passed 20 times out of 20 →
  `other` runs with a `queued` FIFO as its wait file and the test waits for heavy.sh's own `queued` line (with
  `other`'s pidfd) before releasing (caught 20/20 on the reviewer's run); tool mutant T6 (an exclusive measurement
  that takes one slot). Should: T1's replacement notices the deadline late instead of returning a status; W13's
  replacement self-contained; the copied tree trusted for mise; `.task` created. The same reviewer verified every fix
  on the final files (two more exchanges, not rounds: the copy also needs `docs/perf/baseline` for `gate-selftest.py`
  run whole, and the mise trust must cover the tree, not the copy alone), then the criterion was run verbatim on the
  worktree with the round-1 drafts (six controls pass; T4-T6 killed; T1-T3 survive the drafts exactly as the round-1
  findings M7 and M8 said, and the final shapes kill them: ACCEPT).

Frozen: `gates/TB2b.toml` (plan, census, ledger, py-tests, testwait-mutants, tool-mutants, structure, lint, inventory,
github, simplify-report), `scripts/testwait.mutants.toml` (W1-W14), `scripts/tb2b-tools.mutants.toml` (T1-T6).

Verdict: ACCEPT

## Code

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=medium`), blind, reading only (brief and reports in
the integrator's scratchpad, `tb2b/code-review-brief.md`, `code-review-report.md`, `code-review-report2.md`), on the
implementation diff after the /simplify pass, with the tools under test read alongside (`heavy.sh`, `metrics-lib.sh`,
`gate.py`, `refbuild.py`, `scratch.sh`, `qpush.sh`, `metrics.py`).

- round 1 (REJECT: 1 must-fix, 4 should, 4 notes). F1 (must-fix): the bounds `end − q ≤ wait_s ≤ start − q` and
  `wait_s == seconds` cancel heavy.sh's own start out (`q` and `seconds` share `t_start`), so a wait recorded from a
  stale start passed, where the dropped `wait_s < 1.0` had failed → a recorded instant before each launch (a file's
  mtime) pins it: `q ≥ before` in the exclusive test and in `heavy_cap_test.test_wait_file`, `wait_s + run_s ≤ ts −
  before` in the unqueued test. F2 (should): `settled()` could run `pgrep` between the shell's fork and the sleep's
  exec → the job's script records `$!`, `settled()` waits on it too. F3 (should): `guard_reid.py` copied a human's
  reason to line-level findings that human never saw → copies for whole-file kinds only, or for a text already
  covered on another base. F4 (should): three override reasons contradicted the diff → rewritten. F5 (should,
  pre-existing): `test_wait_file`'s holder window of 1 s → set aside for TB2c (the `hold_slot(1, end=end)` shape is
  frozen). Notes: N1 (`overlap`'s `finally` on an already failing run: set aside), N2 (the harness's held-pipes
  message also fits a long `setUpModule`: the message names it), N3 (the `ledger` criterion's comment said `*`
  subject: fixed before the freeze), N4 (`testwait.py` edited after the measurement: noted in SIMPLIFY.md).
- round 2 (ACCEPT, 2 should): F1, F2 and F4 fixed — `q ≥ before` pins the start of the wait from below in both
  tests; F3's line-level exception was dead code (the guard never lists a covered finding among its failing lines)
  → removed, whole-file kinds only; and F5 had been set aside for a frozen shape the gate does not hold → applied
  (the holder of `test_wait_file` holds until the probe's own `queued` line is read from the wait FIFO, then is
  released). The `guard_reid_test.py` override reason refreshed; the two `heavy_cap_test.py` line-level overrides
  rewritten by hand at each edit (as the tool now requires).

Verdict: ACCEPT
