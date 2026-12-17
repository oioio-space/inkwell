# FM1b-4f3 — freeze

Gate `gates/FM1b-4f3.toml`, frozen on main 24ea260d (another session's netsim job ran during the measures; caps keep a
wide margin).

## Caps measured on the base

| Criterion | Measured | Cap |
|-----------|----------|-----|
| structure | < 1 s | 30 s |
| vitest (`vitest related` on the changed sources, 1 062 tests) | 41–51 s | 300 + 20 s |
| code-mutants (17 older mutants replayed: 211 s; seven new ones at 12–90 s each, `placeruled` bounded at 90 s) | ≈ 211 s on the base | 900 s |
| types (Biome, svelte-check) | 6 s | 120 s |
| inventory | 5 s | 60 s |
| simplify-report | < 1 s | 20 s |

Sum of caps 1 450 s ≤ 2 700 s (G-1). G-1, G-2 and G-3 checked with `scripts/gate.py`: no problem.

## Replay on the base

`structure` red for the right reasons: `#retire` and `#backToFile` have two callers each, no `isOwnGenesisHash`,
`#treeFacts` reconciles unconditionally. `vitest`: D4, D5, K1, K2, K3, L1 and G1 missing (D1–D3 pass). `code-mutants`:
no `fm1b4f3.mutants.toml`; the 17 older mutants are killed; `placeruled` applied to the base never ends (120 s probe).
`simplify-report`: no report. `types` and `inventory` green.
