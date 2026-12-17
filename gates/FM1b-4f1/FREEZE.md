# FM1b-4f1 — freeze

Gate `gates/FM1b-4f1.toml`, frozen on the base b8724351 plus the split docs (08208096).

## Caps measured on the base (this machine, idle)

| Criterion | Measured | Cap |
|-----------|----------|-----|
| vitest (`vitest related` on the changed sources; 130 files, 1 146 tests) | 53 s | 480 s |
| types (Biome, svelte-check) | 6 s | 120 s |
| code-mutants (one filtered run 2 s, plus the tree copy; 2 controls + 12 mutants) | ≈ 14 × 10 s | 600 s |
| structure, inventory, simplify-report | seconds | 30, 60, 20 s |

Sum of caps 1 310 s <= 2 700 s (G-1). G-1, G-2 and G-3 checked with `scripts/gate.py` before the freeze: no problem.

## Replay on the base

`structure` fails for the right reasons: the three hand-written evictions, no `remember` nor `parseRecord`,
`DocumentRef` still holding bytes, `derivedFileIds` hashing, the helpers copied in two test files and the start loop
in seven. `vitest` and `code-mutants` cannot pass on the base (FM1b4f1-1 to -6 and the new catalogue are absent).
