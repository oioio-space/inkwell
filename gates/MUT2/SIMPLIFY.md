# /simplify — MUT2 (2026-12-11)

Diff: `scripts/go_mutants.py`, `scripts/go_mutants_test.py`, `mise.toml` (test:py list), `.claude/skills/new-gate/SKILL.md`,
the plan. Reviewer: the integrator (Opus), light tier.

## Applied
- `go_command` chose the module from the mutated file: a `protocol/` file named with a root package (via go.mod's
  replace directive) would have been run from `protocol/` and not found. The module now follows the package; a test
  pins both cases; replayed on PQ1d1 S6 (killed from `./protocol/sig` and from `./internal/identity`).

## Set aside
- Reuse `scripts/gojson_check.py` to read `go test -json`: it checks a run against a mandatory inventory (packages,
  subtests, unavailable reports); the runner needs only « has this test a `fail` / `run` event », 12 lines with
  their own tests. Coupling the two would make each harder to change.

## Checked
- `mise run test:py` (450 + 126 tests), `mise run lint`, `mise run pregate`; PQ1d2c4d G1-G6 all killed (38 s).
