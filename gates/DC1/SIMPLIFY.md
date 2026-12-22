# DC1 /simplify

Reviewer: Claude Opus 5.5 (Orca worker, effort medium), on the working-tree diff over the freeze commit 9f90fd3f;
findings applied by the integrator. Scope: scripts/deadcode.sh, scripts/deadcode_test.py,
scripts/deadcode-baseline.txt, mise.toml (test:py), gates/guard-overrides.json.

## Applied

- [done] scripts/deadcode.sh: the repository root comes from the script's own location with the repo idiom
  `cd "$(dirname "${BASH_SOURCE[0]}")/.."` (as eight other scripts do), not a nested `git rev-parse` call.
- [done] scripts/deadcode.sh: the `-whylive` hint is printed from a `stale` flag set in the print loop, instead of a
  second `grep` over the differences (one source of truth for "a stale line exists").

## Set aside

- Let jq print the final messages and drop the tab protocol: the plan's design prescribes `new\tNAME` /
  `stale\tNAME` lines printed by the shell, and the loop now also carries the stale flag.
- The usage text appears in the header comment and in `usage()`: one line, and the header also documents each
  option; merging them adds indirection.
- A shared subprocess helper for the Python tests: none exists under scripts/ (each *_test.py has its own wrapper);
  introducing one is a repository-wide coherence change, outside DC1.
- A glob instead of the hand-kept test:py list: it would change which tests run, and the gate's `structure`
  criterion checks the explicit entry.

## Verified

- jq program: one pass over two `unique` sets; the type and multi-value guards are the fail-closed contract
  (test_unreadable_report_fails_without_a_verdict); the baseline `unique` is required (DC1-1 duplicates a stale line).
- gates/guard-overrides.json: one entry per guarded dependency, each pointing at the plan.
- Altitude: the root cause (a one-way difference) is replaced by a two-way comparison for every name; the six lines
  leave the baseline with their forecast comments only.
- After applying: `./scripts/heavy.sh --timeout 120 python3 -m unittest scripts/deadcode_test.py` → 8 tests OK;
  `shellcheck scripts/deadcode.sh` → clean; `bash scripts/deadcode.sh` → exit 0, baseline exact.
- Last change after this review, test only: DC1-2 also asserts that no `-whylive` hint is printed when only new
  names are found (the code review's last surviving mutant); nothing in it to simplify. Re-run: 8 tests OK.
