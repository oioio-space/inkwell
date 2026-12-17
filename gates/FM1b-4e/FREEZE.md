# FM1b-4e — gate at the freeze

Each criterion of `gates/FM1b-4e.toml` (version 2) replayed on the tree before any code (main 6f22ec6d plus the
plan), one after the other:

| Criterion | Result | Reason |
|---|---|---|
| vitest | red (61 s) | the 1 123 existing tests pass; FM1b4e-1 to -5 do not exist yet |
| code-mutants | red | the catalogue and `frontend/src/net/scope.fm1b4e.test.ts` are absent |
| bench | green (33 s) | FM1a-B1 within its limits: median 10 583 ms (a non-regression check) |
| go-test | red (130 s) | `internal/project` passes; `BenchmarkListClassify` does not exist yet |
| types | green (6 s) | Biome and svelte-check |
| simplify-report | red | `gates/FM1b-4e/SIMPLIFY.md` absent |

Before the change, FM1a-B1's median over four invocations: 10 125, 10 179, 10 488 and 10 583 ms.
