# Diff: working tree of the CI3g worktree (on `5ff59f6`, CI3gr's freeze, which supersedes CI3g)

Reviewer: Opus 5.5 (block session), `/simplify` checklist (reuse, simplification, efficiency, altitude) on
`.github/actions/mise-tools/action.yml`, `scripts/mise-install-ci.sh`, `scripts/mise_install_ci_test.py`,
`.github/workflows/ci.yml`, `.github/workflows/release.yml`, `mise.toml`, `gates/guard-overrides.json`. Light tier
(tooling). The plan and gate were reviewed blind by Opus before the freeze (9 points, the three majors applied).

## Applied

- Reuse: mise's environment is exported by mise-action itself (a second call that reuses the binary in place), not
  re-implemented from `mise env --json` (its masking of secret values included).
- Altitude: the four install sites share one composite action instead of four copies of the same five steps.
- Security: the image name reaches the cache key through a step output, not a write to `$GITHUB_ENV` (zizmor
  `github-env`); the tool list reaches the script through an environment variable, never a template in `run:`.
- `lint:actions` now audits `.github/actions` too, which found the `$GITHUB_ENV` write above.
- The script's URL listing uses a `read` loop, not an unquoted word list (shellcheck SC2086, SC2001).

## Set aside

- `$/.github/actions/mise-tools` (zizmor's `self-repository`, GitHub's syntax since July 2026): the pinned actionlint
  rejects it; `./` stays, each line carries the reason in an inline ignore, to drop when actionlint knows the syntax.
- Keying the cache on `mise.lock` alone: misses `[env]` and `[settings]` (review point 6); the key keeps both files.
- A download cache (mise-action « Cache Validated Downloads »): same 618 exposure on a lock change, no gain over the
  installed-tools cache.

## Verified

- Unit tests (7, named in the gate) green; on the eight real probe logs the detection names exactly the five jobs and
  six URLs that got a 618, and nothing in the other three.
- `lint:sh`, `lint:actions` (actionlint and zizmor on workflows and actions), `lint:yaml`, base guard: green.
- GitHub candidate run: see `gates/CI3g/GITHUB.md` and criterion `github`.
