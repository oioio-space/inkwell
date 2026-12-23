# MQ2 — /simplify

Reviewer: Claude Opus 5.5 (high), Orca worker, on the whole implementation diff, 2026-12-22; applied by the
implementer and the integrator.

## Applied

- One affected.decide on the union of the proving heads' head..tip paths (one `go list` instead of one per head)
  [done].
- scan:secrets:pushed runs with `shell = "bash -c"`, one quoting layer instead of nested quotes [done].
- candidate.sh's comments and message name the one pre-push hook and ci:publish [done].
- A distinct exit for « cannot decide » (2) through an excepthook, instead of Python's default 1 that collided with a
  refusal; Ctrl-C keeps its own 130 [done].

## Set aside

- Retire `candidate_run.py --pre-push`: PP tests and CYC1b's CLI still use it [obsolete: out of MQ2's scope].
- Move the hook's awk parsing into Python: the hook must still refuse a main push when the plan itself crashes
  [obsolete: the shell part is the fail-closed fallback].
- Move the netsim narrowing of the full CI into the plan: CI1's contract lives in the hook [obsolete: out of scope].
- Drop push_verdict's heads out-parameter: it avoids a second `gh api` call per run [obsolete: costs a call].
- INKWELL_PUSHED_SHAS in .env.reference: lint:env requires every read variable declared [obsolete: required].
- lint:actions reads the working tree, not the pushed commit: candidate.sh pushes a clean HEAD [obsolete:
  pre-existing, equal trees].

## Verified

- Every pass criterion of gates/MQ2.toml run verbatim after the last edit: named-tests, regression (132 tests),
  differential (972 files), mutants (A B C E F G killed), structure; prepush_plan_crash_test and pre_push_hook_test
  OK; shellcheck of the hook clean; gate-guard pass.

## Rebase onto CT1 (2026-12-23)

Rebased from 72039580 onto f6a64d62. `git range-diff 72039580..f5590558 f6a64d62..1e432472` shows the implementation
commit unchanged (only the freeze commit's objectif context gained the CT1 row), so this review still covers the code
as committed. [done]
