# Diff: working tree of the CI3e worktree (uncommitted)

Reviewer: Opus 5.5 (block session), `/simplify` with four Sonnet review passes (reuse, simplification, efficiency,
altitude) on `scripts/guard-bases.sh`, `scripts/guard_bases_test.py`, `frontend/src/ux/guard-bases.test.ts`,
`scripts/inventory.py`, `scripts/ux_elements.mjs`, `.github/workflows/ci.yml`, `mise.toml`, `gates/CI3e.toml`, the
plan, `PROGRESS.md`. Light tier (tooling).

## Applied

- Python test: the origin repository is built once (`setUpClass`, only read by the clones), not once per test; clone
  folders named by a counter, not by a directory listing; git runs with `GIT_CONFIG_GLOBAL=/dev/null` and
  `GIT_CONFIG_NOSYSTEM=1`, as `scripts/inventory_test.py` does, so a developer's git configuration cannot change a case.
- Vitest: the clone gets only the script and its helper copied (the script finds its root from its own path) and links
  `frontend/src`, `frontend/node_modules` and `docs/ux`, instead of copying `scripts/`, `frontend/src` and `docs/ux`
  (about 10 MB per run); the oracle's flag is named `hasLocalMain`.
- `ux_elements.mjs`: the failure message prints the helper's stderr only (a null status already fails `!== 0`).

## Set aside

- One base resolver for `scripts/gate.sh:20`, `scripts/gate.py` (`base_guard`, `changed_files`), `scripts/perf/*` and
  `scripts/block_done.py` too (altitude, reuse): they run only on a developer's checkout, where `main` exists (no
  workflow runs them; `scripts/worktree.sh` branches from main), and `gate.sh`/`gate.py` are runner files guarded by
  `scripts/gate-guard.py`, whose change is a block of its own kind. The plan records the decision under « Out of
  scope, checked »; not an open defect.
- Splitting the helper into a generic `base_ref` and the shrink-only wrapper (HEAD~1): no second caller of a generic
  resolver exists; the split waits for one.
- `guard_bases` raising instead of returning `(bases, reason)`: one caller, which turns the reason into a finding;
  the tuple keeps the fail-closed path visible in the signature.
- The static test that the callers keep no `"merge-base"` call: kept, it is what stops a private copy of the rule from
  coming back (the behaviour tests would not see a copy that agrees today).
- Fewer git spawns in the helper (one `rev-parse` for HEAD and HEAD~1), memoizing `guard_bases`: about 10 ms, one call
  per run.
- The test's oracle repeating main-else-origin/main: an independent oracle on purpose; the Python test checks the
  helper's own output on fixed commits.
- A shared git fixture for the Python tests (`worktree_test.py`, `port_worktree_test.py`, `inventory_test.py`): out of
  this diff's scope; each is four lines.

## Verified

- Red first: before the helper, the seven Python cases failed (exit 127) and both Vitest cases failed on `git
  merge-base HEAD main` → « Not a valid object name main », the CI message; with `main`'s `ux_elements.mjs` restored
  after the fixes, both Vitest cases are red again on that message.
- Green: gate criteria tests-py, vitest, elements, rule, docs, lint-fe, lint-sh, lint-yaml, lint-actions, inventory
  pass on the working tree; `mise run test:py` passes.
