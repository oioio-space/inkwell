# MR3 — /simplify

Reviewer: Claude Opus 5.5 (integrator), four angles on the block's diff (8 lines in the two ES1 test files); the
diff is too small to split across agents.

## Applied

- [done] Altitude: the timeout is set per file (`vi.setConfig({ testTimeout: 60_000 })`), not in the Vitest config,
  so the default 5 s still guards every other suite against a hang (plan §2, « considered »).
- [done] Simplification: one call per file at the top, not a third argument repeated on each of the 34 tests or on
  each `describe`.

## Set aside

- [obsolete: no shared helper exists or is worth one for a one-line, per-file setting] Reuse: a shared constant for
  « CPU-bound property timeout » across the suites that set one (admission-hold, one-epoch, sheet, syncIndicator);
  their values differ with their measured cost.
- [obsolete: the cost is the property's proof, numRuns unchanged on purpose] Efficiency: making each property run
  cheaper without fewer runs. Nothing measured points at waste: P5 imports into one Repo per seed, and P2 is the
  clone and merge it proves.

## Verified

- `structure` criterion: only the vitest import, one `testTimeout` call and its comment changed in each file.
- Biome on both files: clean.
