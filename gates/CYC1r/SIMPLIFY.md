# CYC1r — /simplify

Reviewer: Claude Opus 5.5. The integrating session reviewed the whole CYC1r diff against the frozen gate, and a
blind Opus subagent did the code review with a simplification pass (REVIEW.md, Code). The CYC1 diff underneath had
its own /simplify (gates/CYC1/SIMPLIFY.md).

## Applied

- `exempt` moved into `scripts/gate.py`, beside `LEDGER` and `CANDIDATE_RULE_BASE`. G-4 no longer loads a second
  file, and `candidate_run.py` imports the one definition instead of copying it.
- The closed list names its parts as data (`BOOKKEEPING`), so adding a file is one reviewed line in the runner.
- The two ways to overrun the deadline (`gh api` and `git fetch`) both raise one `RuntimeError`, which `check()`
  reports with the run's id. Before, one was returned as a list item and the other raised.
- `git fetch` keeps its stderr, so a refusal says why (authentication, unknown ref) instead of only « failed ».
- Comments say what holds: the budget covers the network calls; the branch's `exempt` used by the checker is watched
  by the base guard.

## Set aside

- Inlining `_gate()` as a module-level load, as the code review suggested. The frozen gate's `structure` criterion
  checks the literal `_gate().exempt`, so the function stays. It is five lines, called once.
- A deadline on the local git calls (`cat-file`, `rev-parse`, `add -A`, `diff`): they read the disk only, and the
  plan says the budget is for network calls. The frozen gate's header comment says « its gh and git calls »; the
  plan's wording is the precise one.
- Comparing the run's job names with the merge-base's `ci.yml`: filed in CYC1b (the PROGRESS row says so).

## Verified

- The frozen criteria `py` (19 tests), `gate-tests` (52 tests), `structure`, `claude-md` and `inventory` exit 0 on
  this tree.
- `mise run test:py` passes: 126 + 558 tests.
- Eight hand mutants each fail the named tests:
  - G-4 loading `candidate_run.py`;
  - `*.md` exempt again;
  - the ledger, then `BOOKKEEPING`, dropped from the list;
  - no deadline on `gh`, then none on `git fetch`;
  - `superseded:` lines counted as runs;
  - `ls-files` without `-z`.
- CR-7 leaves no `sleep` process behind (`pgrep`).
- `mise run done -- CYC1r --skip-gate --base 67664dde` passes. The base is CYC1's last commit: `done` for CYC1 passed
  on that content, and step 1 cannot see that gates/CYC1r.toml supersedes gates/CYC1.toml, so it judges only the
  delta.
