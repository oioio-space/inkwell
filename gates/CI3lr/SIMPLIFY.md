# Diff: 1c44489..CI3lr (main tree)

Reviewer: Opus 5.5 (integrator), 2026-12-07. Implementation by Codex, which stopped at its quota, then by Sonnet.
Gate: `gates/CI3lr.toml` (supersedes CI3l's on the owner's word); CI3l's red run is not committed.

## Applied

- **One script, one owner of the input list.** `scripts/suite_cache.py` (`inputs`, `lookup`, `run`) keys `fe:check`
  on the content of 1078 declared files plus:
  - the node and pnpm versions;
  - the git base state that `check:elements` judges `pending.json` against;
  - the script itself and the command.

  It stores only exit 0, for 7 days, and `INKWELL_TEST_NO_CACHE` (gate.py) bypasses it.
- **Inputs found by measurement, not guessed.** CI3lr's inotify criterion found these beyond the design, each with
  its reading file:line in the code:
  - `.gitignore`, which Biome reads through `vcs.useIgnoreFile`;
  - `mise.toml`, `mise.lock` and `mise.local.toml`, which define the task and its environment
    (`mise.local.toml` is only hashed, never copied);
  - `heavy.sh` and the two scripts it sources, and `guard-bases.sh`, which `check:elements` runs;
  - whole folders read by Vitest suites: `protocol/vectors/`, `internal/bridge/testdata/`,
    `internal/project/testdata/`, `testdata/perf/lsp/`;
  - single files: the fingerprint word list and `docs/design/spec.md`;
  - the documents named in the highlighting corpus list, parsed from that list, so a new entry is covered without
    touching the script (about 190 files, not all of `docs/`).
- **Integrator fix: no verdict for content no run saw.** `run` computes the key again after the suite and stores
  only if it is unchanged. An edit made during the ~5-minute run would otherwise be vouched for by the pre-run key.

## Set aside

- **`orca.yaml` is declared though no suite reads it.** The Orca desktop app opens it about every minute, even idle
  (measured with inotify), and the gate's watch cannot tell that opener from the suite. Declaring it only makes the
  cache more conservative (a change invalidates). The cleaner fix, excluding it in the gate's watch, needs a gate
  change; not worth one.
- **`ttl_seconds()` returns a constant.** A module constant would be one line shorter; changing the script now would
  invalidate the gate run and its override for no behaviour change.
- **Reusing formal_cache.py's helpers.** Its store is keyed per model with a different schema; the shared part is a
  few lines (sha256, atomic write). A common module would couple two caches with different lifetimes for little gain.
- **`test:py`.** Its duration is still unmeasured; rule 12 asks for the gain first.

## Verified

- Unit tests: 8/8, including the four that the gate names, corpus parsing and outside-`frontend/` inputs.
- `mise run gate -- CI3lr`: base-guard, unit, reuse (2658 opened files all declared; second run reused in 1 s),
  classes, bypass, pregate all pass (`gates/CI3lr.json`).
