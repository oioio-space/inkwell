# TB1c1 — /simplify review of the implementation

Scope: the diff of the block against the freeze commit 5e48b4d4 — `scripts/clock_p99.py` (the measurement harness,
new), `scripts/clock_p99_test.py` (its 30 cases, new; 31 after the code review), `scripts/ci-image.sh` (the one podman invocation, new) and
`scripts/wc1-ci-image.sh` (now a caller of it), `scripts/clock_bounds.py` (`py_test_cases`, `py_test_caps`) and
`scripts/clock_bounds_test.py`, `scripts/clock_lint.py` (`py` runner) and `scripts/clock_lint_test.py`, `mise.toml`,
`.github/workflows/ci.yml` — against the frozen gate `gates/TB1c1.toml` and the two frozen mutant catalogues
(`scripts/clock_p99.mutants.toml` H1-H25, `scripts/clock_bounds_py_outer.mutants.toml` C1-C12), whose anchors must each
stay present exactly once. Four angles (reuse, simplification, efficiency, altitude), report only, by a blind Orca
worker; the integrator read every finding against the code and the anchors, applied those below and re-ran the
criteria `harness-tests` (30 OK), `harness-mutants` (25/25), `census-py-fields` (20/20), `census-mutants` (12/12),
`lint-spec-py` (7/7), `structure`, then the three clock test modules (121 OK), `lint:clock`, shellcheck.

Reviewer: Claude Opus (Orca worker, blind, effort medium), `report.md` of the review, 33 findings (18 apply, 15 set
aside), 2026-12-29.

## Applied

- Reuse: `pinned_image` lives once, in `scripts/clock_lint.py` (the table lint and the harness read the same pin the
  same way; the harness keeps a wrapper raising `Problem`); `SCHEMA`, `is_number` and `series_ok` are imported from the
  lint instead of being repeated (a zero local median is now refused with a reason instead of dividing by zero);
  `/etc/os-release` is read by `platform.freedesktop_os_release()`.
- Simplification: one `py_drive(root, file, target, *flags)` spawns the driver and parses its report for both the
  listing and a measured run (the listing's dead « does not load » branch is now the one reached: the driver reports a
  file that does not load with `ok: False` and its `load_errors`); `py_report` tells « no report » (no sentinel line)
  from « malformed report » (bad JSON or shape); `unexpected_successes` leaves `FLAGS` (unittest fails such a run,
  which the « did not pass » message now counts) and stays in the driver's report; the driver's path is simply its
  own (`str(DRIVER)`: the tree is mounted at its own path in the container; the recorded evidence `command` is the
  literal the plan names and is unchanged); `--cpus` has an argparse `type` (`cpu_count`: 4.0 is 4) instead of a
  post-parse patch in `main`; `--image` is declared on `run` alone instead of a flag on `common`; `py_tests` computes
  its names after the load-error return; defaults no caller passes are gone (`root=ROOT` on `pinned_image`,
  `log=print` on the `cmd_*`, `in_image` and `host_series`); `ci-image.sh` loses its unused `-w DIR` option.
- Tests: `chmod(0o755)` as the sibling tests write it (no `stat` import); one `reply(cmd, **report)` builds the canned
  driver reports of the three fakes; one `harness(d, cmd, *args, runs=, log=)` replaces twelve 150-column CLI calls.
- Correctness observations of the review, fixed: `parse_subject` refuses `..` in any component of the file (as
  `cmd_measure` does for `--out`), not only a leading one; the header of `scripts/wc1-ci-image.sh` names what the
  shared invocation adds to the WC1 walk (`--cpus 4`, the runner's size, and the SELinux label lifted).
- The override of `scripts/clock_lint.py` in `gates/guard-overrides.json` now states the three changes (the `py`
  runner, the nesting message, the shared pin reader).

## Set aside

- Blocked by a frozen anchor (the gate's mutants pin the line): the host factor's `h` and its rounding repeat the
  lint's (H19); the two spellings of « whole file », `None` and `"*"` (H9); `evidence()` with one caller (H13/H14);
  the two branches of `check_quota` as one `effective = quota if quota is not None else cpus` (H15, H25; the gate's
  `host-factor` keeps the distinction on purpose: the local side must have a quota); the sentinel line in place of a
  report file or descriptor (H22 and the frozen plan; to reconsider in TB1c2, where the Go and Vitest reporters write
  their own files); one source-order pass in place of the `py_test_cases` fixpoint (C8/C9 anchor its indentation);
  the nesting rule written once in `census()` for the three languages (C5; TypeScript applies it without the liveness
  condition: a decision, candidate for a coherence block); `py_test_caps` reading a file list shared with `mise.toml`
  instead of parsing `test:py`'s shell (C3, C4, C6, C11, C12; changes `test:py`).
- Would weaken a proof: `tree()` reusing `clock_lint_test.write` (the `harness-mutants` criterion copies only the files
  it names; importing the sibling test breaks its control); the four refusal cases as a table (the gate counts 30
  cases, H5 names the first).
- Not worth it: the driver's import of `clock_lint` and `clock_bounds` it does not use (measured by the reviewer: about
  5 ms per process, outside the measured duration, 1 s over 99 runs); each median computed twice on 21 values;
  hoisting the shared `observe()` + `check_quota()` pair (two lines); `host --dry-run` printing `--out …` outside
  `in_image` (its test pins the text); one process per test per run (the definition of the `alone` series).

## Verified

After the changes: `harness-tests` 30 OK (2.0 s; 31 OK after the code review's fixes below), `harness-mutants` 25/25 killed, `census-py-fields` 20 sites,
`census-mutants` 12/12, `lint-spec-py` 7/7, `structure` pass, `clock_bounds_test` + `clock_lint_test` +
`clock_p99_test` 121 OK, `lint:clock` 0 problems, `clock_lint.py --check` 0 problems (the ledger digest unchanged:
`scripts/clock_bounds.py` untouched), shellcheck clean on both shell scripts, `gate.py --base-guard` pass with the
override ids recomputed at the witness commit.

## After the code review

The blind code review (REVIEW.md « Code », ACCEPT, six SHOULD) led to fixes read on the four angles by the integrator:
the driver refuses a file whose tests share a `Class.test` key (one check where the keys are built, before any run:
no special case downstream); the cap parser of `py_test_caps` fails closed on the three shapes it did not read (a
second cap, a cap before `&&`, a listing stage other than `grep -v` or the `sed` strip) beside the anchored lines, which
stay verbatim; `host-merge` compares `observed.python` and `observed.os` and wants the lint's 21 durations (`HOST_RUNS`
imported, not repeated); `--runs` wants two (U is a spread) and `floors` runs before the evidence is written; `--cpus`
refuses a non-finite or non-positive count in its argparse type; `parse_subject` wants a normalized path; `--root` is
resolved once in `main`. Tests: one case added (the alias fixture), the merge fixtures grown to 21 values, the usage
case extended; `harness-tests` 31 OK, `harness-mutants` 25/25, `census-mutants` 12/12, 122 clock tests OK.
