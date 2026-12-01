# Diff: working tree of the CI3h worktree (on the gate's freeze commit)

Reviewer: Opus (2026-12-01), review that counts, of Sonnet's implementation. `/simplify` checklist (reuse,
simplification, efficiency, altitude) plus correctness on `.github/actions/apt-packages/action.yml`, `.github/apt/*.txt`,
`scripts/ci-apt.sh`, `scripts/ci_apt_test.py`, `.github/workflows/ci.yml`, `mise.toml` (`e2e:build`, `test:py`).

## Applied
- Correctness (plan Review point 4): netsim's three later apt calls (`install iproute2`, the modules fallback's `update`
  and `install linux-modules-extra-*`) ran under plain `sudo`, whose `env_reset` drops the exported `APT_CONFIG`, so
  they read the image's lists, not the job's. They now run under `sudo --preserve-env=APT_CONFIG` (the runner's
  `NOPASSWD: ALL` rule implies SETENV), with a comment saying why. The other apt user, `e2e:build`'s
  `playwright install-deps --dry-run`, runs `apt-get install -s` unprivileged (playwright-core 1.64.1,
  `reportMissingDependenciesLinux`), so it inherits `APT_CONFIG` from `$GITHUB_ENV`; no other step of `ci` or
  `netsim`, nor `mise-tools`, calls apt.
- Correctness (budget): `timeout -k 3` exits 137, not 124, when apt ignores the TERM and needs the KILL (checked:
  `timeout -k 1 1 bash -c 'trap "" TERM; sleep 4'` gives 137), so the phase went unnamed. `run_apt` now treats 137
  as over budget when the phase used its whole allowance (an apt killed earlier, e.g. out of memory, keeps 137).
  `test_ci3h_over_budget_names_the_phase` gained a TERM-ignoring hanging stub (exit 124 within budget + 3 + 5 s);
  the case fails against the old condition (mutation run by hand), passes with the fix.
- Readability: in netsim the Playwright-cache steps had been inserted between the iproute2 comment and the step it
  describes; they now come before that comment, with their own one-line comment.
- Kept from the draft: the composite and script follow CI3g's shape (`mise-tools`, stub-on-PATH test); one
  `run_apt PHASE ARGS...` carries budget, timeout, exit rule and timing; one transaction per job; `e2e:build` lost
  `--with-deps` and `>/dev/null` and checks the libraries before the presence-checked download (local runs, `CI`
  unset, unchanged).

## Set aside
- `-qq` on netsim's three remaining apt calls: plan rule 3 governs `ci-apt.sh`; these calls stay as they were (plan
  rule 1), only their configuration is fixed.
- The `gtk` list now installs with `--no-install-recommends` where the old step installed recommends: the plan's
  choice (as `install-deps` does); the candidate runs (`github` criterion) prove nothing is missing.
- apt's `_apt` sandbox may lack access to `~/.cache/ci-apt/archives/partial` under the runner's home; apt then warns
  and downloads as root ("Download is performed unsandboxed"), not an error; the miss run's log will show it.
- Concurrent saves of one key (two e2e shards missing together): `actions/cache/save` warns that the key is being
  reserved and the step passes; one copy wins, both identical.
- A generator script for the Playwright lists: the `lists` criterion compares them with the installed table; a
  generator would be a second source for the same fact.
- Declaring `CI_APT_BUDGET_S`, `CI_APT_DIR`, `CI_APT_LIST_DIR` in `.env.reference`: `lint:env` reads Go, TS and Python;
  these are shell test hooks, not configuration surface.
- Retrying apt in the script: `Acquire::Retries=3` covers fetches; any other failure ends at once (tested).
- `release.yml` and `sandbox-probe.yml`: block CI3i.

## Verified
- Script paths read against the plan: exact hit (marker == key) `install --no-download`, no update; partial and miss
  `update`, `install --download-only` (fetches only absent .debs), `install`, `autoclean` before the marker and the
  save; chown of the cache dir to the runner after the last apt call; key and restore-key as plan rule 2; inputs
  passed through `env` and validated (`^[a-z0-9-]+$` and an existing file) before any use; actions pinned by SHA.
- Browser caches: one key line per job, `playwright-<os>-<arch>-webkit|chromium-<pinned @playwright/test>`.
- Gate criteria run from the worktree root after the fixes: `tests-py` (11 named cases ok), `workflow`, `lists`,
  `e2e-build`, `lint-sh`, `lint-actions` (actionlint + zizmor), `test-py`, `inventory`: all exit 0. `github` needs
  the candidate branch runs (`gates/CI3h/GITHUB.md`).
- `test:py`'s « load average … refusing to measure » and « --exclusive inside a shared heavy slot would wait for
  itself » lines are the stderr of `scripts/gate-selftest.py`'s deliberate negative cases (load bound -1, nested
  `--exclusive` asserted to return 2); neither file is touched by CI3h, so the output predates it and is expected.
