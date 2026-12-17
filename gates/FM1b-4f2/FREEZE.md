# FM1b-4f2 — freeze

Gate `gates/FM1b-4f2.toml`, frozen on main 4f54572c.

## Caps measured on the base (this machine, idle unless said)

| Criterion | Measured | Cap |
|-----------|----------|-----|
| go-test (`internal/project` 115 s, `internal/bridge` 4 s, `internal/app` 137 s, one at a time; go test runs them in parallel) | <= 256 s | 400 s |
| vitest (`vitest related` on `files.svelte.ts`, `fakeDisk.ts`: 879 tests) | 50 s | 300 s |
| go-mutants (one `-run` test of `internal/project` 0.02 s after the build; 13 overlay runs, a build each) | per run caps 180/60 s | 1 080 s |
| code-mutants (FM1a-T6 filter 23 s, FM1a-T6i 18 s under mutation; 2 controls + 3 mutants + 1 vector control) | ≈ 150 s | 450 s |
| types (Biome, svelte-check; FM1b-4f1's measure) | 6 s | 120 s |
| structure, inventory, simplify-report | seconds | 30, 60, 20 s |

Sum of caps 2 460 s <= 2 700 s (G-1). G-1, G-2 and G-3 checked with `scripts/gate.py`: no problem.

## Replay on the base

`structure` fails for the right reasons: `ErrExcluded` in three Go files, the webview comparing a refused path with
`r.plain`, no `ruledPlain`, no vector file nor tests reading it. The TS mutants' base equivalents: `ruled` killed by
FM1a-T6 (23 s), `resynckeep` by FM1a-T6i and T6l (18 s); `#place`'s hangs the FD-6 tests (150 s, 300 s), → FM1b-4f3.
