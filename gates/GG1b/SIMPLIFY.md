# GG1b — /simplify

Reviewer: Claude Opus (the integrator session; a 23-line diff of scripts/gate-guard.py plus two guard overrides)

## Applied

Nothing: the diff was already minimal.

## Set aside

- Repeating the gate's whole `boundary` sample list (`|`, `&&`) in the self-test: the frozen `boundary` criterion
  holds the full list. The self-test keeps a representative subset, which `discriminates` proves fails one case at a
  time under the old pattern.
- A helper to build `scripts/` paths: two call sites. The comment states why the paths are built at run time (written
  whole, they would be references of this file's own text).

## Verified

- Reuse: the regex is the single shared `SCRIPT_REF`. Its four users (lines 167, 324, 337 and 366) inherit the
  boundary, so no second pattern was added. The `\b` regexes at gate-guard.py:343 and gate.py:410 are a different
  defect class and are listed in the plan.
- Altitude: the defect is fixed in the one pattern, at the root; no special case was added for `.json`.
- Efficiency: one lookahead per match, no extra pass.
- Gate (verbatim): `cases`, `discriminates`, `self-test`, `boundary`, `same-refs` (631 pairs, per-gate closures
  identical) and `inventory` exit 0; `mise run test:py` passes.
