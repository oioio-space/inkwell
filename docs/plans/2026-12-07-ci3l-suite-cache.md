# CI3l — reuse a frontend suite verdict when none of its inputs changed

Block CI3l (light, tooling; owner's question of 2026-12-07, W102). Rigour: light. Gate: `gates/CI3l.toml`.

## Need, measured

`fe:check` (Biome, svelte-check, `check:elements`, Vitest) takes about 300 s, and it reruns in full on every `done` and
every pre-push. Over 14 days (2026-11-23 → 2026-12-07) there were 93 pushes to `main`. 57 of them (61 %) changed
nothing under `frontend/`. That costs about 2.4 h a week locally, which is above the threshold of rule 12 of method v2
(≥ 2 h a week saved). `test:py` is left out of this block: its duration has not been measured, and rule 12 asks for a
gain shown first.

## Prior art and choice

- **Vitest `--changed`** (<https://vitest.dev/guide/cli>) picks tests from the git diff and their import graph. It
  misses inputs that are not imported: config, lockfile, tool versions, the generated `bindings/`, and
  `../scripts/ux_elements.mjs` with the TOML it reads. It also says nothing about Biome or svelte-check. Rejected:
  it could reuse a stale verdict without knowing it.
- **Turborepo task hashing** (<https://turborepo.com/docs/crafting-your-repository/caching>) and **Nx inputs**
  (<https://nx.dev/concepts/how-caching-works>) hash a declared set of input files plus the environment, and replay
  the result on an exact match. Retained, the same way CI3b (formal verdicts) and CI3c (Go test cache) already work in
  this project.
- **Bazel** (<https://bazel.build/remote/caching>) makes the declared inputs complete with a sandbox. We have no
  sandbox, so completeness is *measured* instead. A gate criterion records every file the suite opens (inotify,
  without root) and fails if any repository file it opened is outside the declared set.

## Design

- **`scripts/suite_cache.py`.** The key is the SHA-256 of these parts:
  - the content of every declared input file on disk:
    - `frontend/` minus `node_modules/`, `dist/`, `test-results/` and `.bindings-tmp-*`;
    - the generated `frontend/bindings/`;
    - `scripts/ux_elements.mjs` and every file it reads;
  - `node --version`, `pnpm --version`, the lockfile;
  - the script itself and the suite's command line.
  - The list of input globs lives in one place, the script.
- **Storage.** Only exit 0 is stored, and a stored verdict lives 7 days, like CI3b. `INKWELL_TEST_NO_CACHE=1`, which
  `scripts/gate.py` already sets, bypasses it, so a gate always runs in full.
- **Wiring.** `mise run fe:check` goes through the cache. A reuse prints `fe:check: verdict reused (<key>)`.

## Proof

The gate is `gates/CI3l.toml`:
- a second run on an unchanged tree is a reuse;
- every input class, when mutated, is a miss: a source, a test, the lockfile, a config, a binding, the elements
  script, a TOML it reads, and a tool version;
- a failed run is never stored;
- the bypass works;
- no file opened during a real run lies outside the declared inputs.
