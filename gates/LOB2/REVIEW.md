# LOB2 — blind reviews

## Specification

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=high`), blind (briefs and reports in the integrator's
scratch directory outside the repository); the plan `docs/plans/2026-12-29-lob2-loadercheck-without-wall-clock.md`, the
gate `gates/LOB2.toml` and `gates/LOB2/FREEZE.md` read against the tree and the repository, not against the integrator's
conclusions. Review date: 2026-12-29.

- round 1 (REJECT: 4 must-fix, 2 should, 9 notes): M1, lint on the moved code (the functions split to a complexity of 30
  or less, 7 findings fixed); M2, the step 6 case « no mutant at all » of `scripts/block_done.py` put in scope; M3,
  `structure` pins the SHA-256 of the moved `check_test.go`, so a weakened checker cannot pass; M4, `catches` gets a
  second injection, C2 (an unparsable test file under `//go:build ignore`). S1, `cache` rolls every copied file's mtime
  back one hour; S2, the `named` and `clock` criteria dropped, `max_minutes` 35. Notes N1 to N9: N5 (the plan names the
  five guard findings), N6 (the caps sum recomputed, 2 060 s) and N9 (the objective row names `block_done.py`) were
  applied; all accepted by the integrator.
- round 2 (REJECT on one new must-fix only, M5: a comment in the `cache` criterion contained the words « go test », which
  rule G-3 of `scripts/gate.py` reads as a hand-named test run, so the gate could not start). Every round-1 item was
  verified corrected; the two deviations were verified right: the digest `c84f9db5…` is the gofumpt form of the renamed
  file, the only form `lint` accepts; the new red criterion `step6` pins the `block_done.py` change. The reviewer stated
  that with only that comment reworded the verdict is ACCEPT, without a third round.
- fix by the integrator, after round 2: the comment at `gates/LOB2.toml` line 119 reworded to « the go tool does not
  cache … »; `gate_pkgs_problem` and `preflight_problems` return no problem.

Verdict: ACCEPT (round 2, conditional fix applied)

## Code

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=high`), blind, 2026-12-29, on the witness over the
freeze commit 4f20249c, after the `/simplify` pass (`gates/LOB2/SIMPLIFY.md`).

- round 1 (ACCEPT: 0 must-fix, 2 should, 3 notes): the moved analysis and main's `testdata/loadercheck/main.go` gave
  identical exit code, stdout and stderr on 15 000 mutated trees, every rule R1 to R6 firing; the 52 moved cases also
  pass against main's analysis; the digest recipe of LOB2-5 reproduces the pinned value; `TestVectorsReadOnlyThroughLoader`
  reports R2 and R6 on a hand-written corpus read; `cache` and `slow-build` (65 s compilation) exit 0 on the final code;
  step 6's « No results to report. » has one origin in gremlins v0.6.0 (`report.go`, printed only when no mutant is
  listed), and five probe packages behave as specified; the thin command has main's exit codes and output;
  `go test ./cmd/vectors/...` ok, block_done tests 12 OK, gremlins on the package 78 killed, 0 lived, 1 not covered, 100 %.
  S1 (should, applied): nothing in `./...` compiles `testdata/loadercheck/main.go` any more, so a rename of `Run` would
  break the frozen CV1 replay silently; the doc comment of `Run` now says so. S2 (should, applied): step 6's new case
  means « no mutant of gremlins' default types », not « no mutant at all » (a package holding only `&&`, `||` and `!`
  prints the same line); the docstring and the printed line are reworded; no current package of `protocol/` is affected.
  N1 (note, applied): two guard-override reasons cited LOB2-4; they now cite LOB2-2 and LOB2-8. N2 (note): the brief's
  unittest command needed the `discover` form, no change to the code. N3 (note): the dated CV1 plan still describes the
  old `go run` form; no change.

Verdict: ACCEPT
