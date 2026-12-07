# Diff: fe9d202..JV1 (main tree)

Reviewer: Opus 5.5 (integrator), 2026-12-07. Light tooling block: three files.

## Applied

- **Java is a mise tool.** `mise.toml` pins `java = "temurin-25.0.5.1+2.0.LTS"`, which is mise's core java backend
  (https://mise.jdx.dev/lang/java.html) and the same release as the JVM behind the current verdicts. `mise lock`
  wrote its checksums for every platform. The pin comment says why: the formal verdict cache keys on the JVM.
- **CI runs the same JVM.** The formal job's `jdx/mise-action` installs only java (`install_args: java`) instead of
  nothing. Installing every tool would still build wails3, so it stays limited.
- **No script change.** `tla-check.sh` and `alloy_check.py` call `java` from `PATH`, which mise puts first for every
  task. The `resolved` criterion proves the path lands in mise's installs.

## Set aside

- **No Java in a separate per-job cache.** mise-action caches its installs (`cache: true` by default).

## Verified

- `mise run gate -- JV1`: 5/5 (pin, resolved, ci, actions, pregate).
- The planned full formal run under the new JVM is `done` step 4, on this block.
