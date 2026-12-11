# CA1b — /simplify

Scope: `scripts/gate_pkgs.py` and its tests, rule G-3 in `scripts/gate.py` with `scripts/gate_pkgs_rule_test.py` and
the closed list `gates/legacy-no-gate-pkgs.txt`, `.claude/skills/new-gate/SKILL.md`, `mise.toml` (test:py list).

## Applied

- Guard packages are derived from test imports (also of test files build tags exclude, which `go list` gives no import
  list for: `cmd/inkwell`'s native perf test), never a hand list (reuse of `go list -deps -test -json`, one call per
  module, about 0.9 s on the repository).
- A deleted Go file no longer belongs to any package `go list` reports; it now selects the package of its directory
  (found in review; `test_deleted_go_file_selects_its_package` fails without the fix).
- G-3 reuses G-1's pattern: a regex check plus a closed list of the gates frozen before it, never judged
  retroactively.

## Set aside

- One output format only: the `MODULE<TAB>PATTERN` form is needed for gates that run several modules; `--module`
  gives the bare form `xargs` wants. Both are short.

## Residuals

- A testlog sees only what the test process opens, not what a subprocess it starts reads; and a testlog is only as
  fresh as its last `--record-testlogs`. Until real testlogs are recorded, any non-Go change selects every package
  (fail towards running). Recording them from each gate run, keyed like the traced inputs, belongs with the traced
  reuse → CA1d.
