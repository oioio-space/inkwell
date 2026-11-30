# Diff: working tree of the CI3f worktree (on origin/main `5e3875d`), candidate commit `9ea813b`

Reviewer: Opus 5.5 (block session), `/simplify` checklist (reuse, simplification, efficiency, altitude) on
`.github/workflows/ci.yml`, `frontend/playwright.config.ts`, `.env.reference`, `scripts/tla_shards_test.py`,
`gates/guard-overrides.json`, the plan, `PROGRESS.md`. Light tier (tooling). Gate and plan reviewed blind by Opus
before the freeze (9 points; applied: exact job names, exclusions under `exclude:` only, the variable in the e2e step
only, more malformed values, `--reporter=list`, a machine-read GitHub measure).

## Applied

- Reuse: the shard goes through Playwright's own `shard` config option, read from one variable, instead of a second
  path (`mise run e2e -- --shard`) that local runs and gates would not share; `mise.toml` is untouched.
- Altitude: `scripts/tla_shards_test.py` read the first `shard:` list of the whole workflow; it now reads the
  `formal-checks` job only, the same way the CI3f gate scopes its own reading to the `ci` job.

## Set aside

- The total `2` is written twice (`shard: [1, 2]` and `${{ matrix.shard }}/2`): GitHub expressions give no matrix
  length (`strategy.job-total` counts all four `ci` jobs), so the gate's `workflow` criterion checks that both agree.
- Parsing the two numbers once (a `shard` object built before the range check) reads a little better, but would
  change `playwright.config.ts` after the measured candidate run, whose tree the `github` criterion compares; not
  worth a second run.
- A duration-balanced split: wait for a measured imbalance (plan, « Alternatives set aside »).

## Verified

- Local criteria `partition` (two non-empty disjoint shards whose union is the whole list, no file split), `malformed` (12
  values refused naming the variable), `workflow`, `env`, lints: green in the worktree.
- GitHub candidate run 46504496872: see `gates/CI3f/GITHUB.md` and criterion `github`.
