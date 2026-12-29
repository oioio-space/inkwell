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

(after the implementation, before the merge)
