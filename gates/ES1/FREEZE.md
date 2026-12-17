# ES1 — freeze

Gate `gates/ES1.toml`, frozen on main e3979afb.

## Caps measured on the base (this machine)

| Criterion | Measured | Cap |
|-----------|----------|-----|
| structure | < 1 s | 60 s |
| vitest (`vitest related` on the six changed sources) | 40–52 s | 400 + 20 s |
| code-mutants (one filtered vitest run 1–1.2 s under mutation; 11 mutants and controls) | ≈ 60 s | 900 s |
| types (Biome, svelte-check) | 7 s | 120 s |
| inventory | 4 s | 60 s |
| simplify-report | < 1 s | 20 s |

Sum of caps 1 580 s ≤ 1 800 s (G-1). G-1, G-2 and G-3 checked with `scripts/gate.py`: no problem.

## Replay on the base

`structure` fails for the right reasons: no `writeAt`, no Biome rule against a direct `changeAt`, the probe tests
ES1-A/B/D still in `files.es1.test.ts`, no canary, no mutant catalogue. `vitest`: the named tests are missing; the
probes reproduce the defect on main through `mergeOutside`, the editor, `PendingText` and `ExternalSync` (disk
« XXbase », « XXXbase », « XXXXbase », three acknowledgements). `code-mutants`: no catalogue. `types`: red only on the
unformatted probe file, which the implementation folds away. `inventory` green. `simplify-report`: no report, no code
review yet.
