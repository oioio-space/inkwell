# CA1a — /simplify

Scope: `scripts/heavy.sh` (`--timeout`), `scripts/gate.py` (G-1 comment and docstring), `scripts/candidate.sh` and
its test, `.github/workflows/ci.yml` (concurrency group), `scripts/heavy_cap_test.py`, `scripts/gate_deadline_test.py`,
`.claude/skills/new-gate/SKILL.md`, `mise.toml` (test:py list).

## Applied

- `candidate.sh`: with one branch, the `branches` array, its loop and the `refspecs` array were dead generality; one
  scalar `b` and one refspec replace them.
- `gate.py`: the `CAP` regex already matched `--timeout N` (`\b` sits after `--`); no second pattern was added, only a
  test and a comment saying so (reuse over a new rule).

## Set aside

- Folding heavy.sh's duration check into one helper shared by `-k` and `N`: two one-line regex tests, a helper would
  not be shorter.
- Rewriting frozen gates to the `--timeout` form: frozen gates do not change; new gates use it (`new-gate` skill).
