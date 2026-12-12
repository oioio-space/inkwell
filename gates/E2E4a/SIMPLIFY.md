# E2E4a — /simplify (2026-12-12)

Diff: `scripts/e2e_shards.py` and its tests (Sonnet, reviewed by Opus), `frontend/e2e/durations.json`, the e2e job of
`.github/workflows/ci.yml`, the `e2e` and `test:py` tasks of `mise.toml`, the CI reporters of
`frontend/playwright.config.ts`, four guard overrides.

- **Reuse:** Playwright's own `--list` and `--test-list` (1.64) select the tests; no third-party orchestrator (they
  need an account or a dependency, plan R2); the e2e step still goes through `mise run e2e`, so heavy.sh and the
  « [e2e] » log prefix stay.
- **Simplification:** whole files are the unit, so one LPT over ~50 numbers; no per-test bookkeeping. The `write`
  output is the `--list` lines verbatim (Playwright matches project, file and title path), so no second format.
- **Efficiency:** one `--list` per shard (≈ 5 s) before the run.
- **Altitude:** the durations are refreshed from CI's own JSON reports (`--record`), the measure the shards run on.
- **Applied in review:** `${{ matrix.shard }}` moved out of `run:` into `env` (template injection); a comment no
  longer names the config's shard variable.
- **Set aside:** `test_malformed_shard_fails` and `test_bad_shard_exits_nonzero` overlap (function and CLI); both are
  cheap and each guards one layer.
- **Learned:** loading `playwright.config.ts` wipes `.task/e2e/docs-*`; a `--list` beside an e2e run in the same tree
  broke the first local measure (REVIEW.md, row 9).

## Guard overrides

The four entries of `gates/guard-overrides.json` for E2E4a (decision field: `docs/objectif-en-cours.md`, the docs path a
frozen manifest lists, as TMP2 did): `frontend/playwright.config.ts` (CI reporters
github and json), `mise.toml` task `e2e` (forwards its arguments), task `test:py` (one more test file), and the
rewritten `test:py` run list (no timeout changed).
