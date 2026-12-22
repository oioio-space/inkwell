# TB1r /simplify

TB1r carries TB1's implementation unchanged over the TB1r freeze 0e99b919 (only the ledger's census digest moves);
the review below is TB1's and applies as is. The census delta (`glob_regex`) was reviewed with the specification.

Reviewer: Claude Opus 5.5 (Orca worker, effort medium), static reading of the implementation over the freeze commit
a60e4b9e; findings applied by the implementation worker and replayed by the integrator. Scope: scripts/clock_lint.py,
scripts/clock_lint_test.py, testdata/clock-bounds.json, testdata/clock-bounds-legacy.json (judged through its
generator), mise.toml, docs/engineering-principles.md, gates/guard-overrides.json. Report:
findings R1-R5, S1-S11, E1-E4, A1-A2.

## Applied

- [done] R1: Go sites take their enclosing timeout from the census's `outer_ms`, not a second read of the Go test
  timeout (one source of truth).
- [done] S1: one `git_env()` helper strips inherited `GIT_*` for every git call.
- [done] S2/S3: the missing and malformed ledger branches merged; the redundant `is_file()` stat dropped.
- [done] S4: the by-file index built over the declared sites only.
- [done] S5/A2: one `in_slice` rule and one `lint_sites(root)` shared by `--check` and `--write-ledger`, so the
  generator and the judge cannot diverge.
- [done] S6: the fix table hoisted to a module constant `FIX`.
- [done] S7: early return in `is_outer_bound`.
- [done] S8: the private helper `text()` renamed `nonblank`.
- [done] S9: `check` split into `declared_problems`, `ledger_problems` and `ratchet_problems`, one per rule of « The
  lint ».
- [done] E1: `tool_digest` computed once per run (it hashed 95 KB up to four times).
- [done] E2: blanked lines cached beside the raw lines.
- [done] E4: one `ls-tree -z` per base for both the ledger and the table (half the git calls).

## Set aside

- R2: `default_bases` duplicates `inventory.guard_bases`; one shared helper (GIT_* stripped, a timeout) means editing
  scripts/inventory.py, outside TB1 → GB1.
- R3, R4, A1: go.mod parsing and the TypeScript test-call pattern also live in the frozen census
  (scripts/clock_bounds.py); they go with the census revision → TB1d. The lint's pattern is deliberately stricter (re-check N1).
- R5: one more per-file `git()` helper among about twenty in scripts/: a repository-wide convention, not TB1's.
- S10, S11: the ledger's format and the row-set reuse are choices the plan and `--write-ledger` rely on.
- E3: hoisting `derived` products: no such row exists yet.

## Verified

- No quadratic scan over the 1 808 sites.
- After applying, replayed through heavy.sh: 58 unit tests OK; lint-spec 59/59; repo-check 0 problems; ledger 1 808
  sites / 970 entries; `--write-ledger` byte-identical; gate-guard passes against main and HEAD (the clock_lint.py
  override id recomputed).
