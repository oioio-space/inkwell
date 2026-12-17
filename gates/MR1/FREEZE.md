# MR1 — state of the base at the freeze

Base: `main` 6f22ec6d. Replayed before the freeze:

- `lockfile`: red, « vite package keys ['8.3.5'] ». On the candidate lockfile computed on a copy
  (`pnpm install --lockfile-only`, vite 8.3.8): green.
- `helper`: red, `e2e4g.spec.ts` calls `setViewportSize` itself, no `resizeViewport`.
- `e2e4g`: red, E2E4g-3 under the CI's WebKit (`mise run e2e:webkit`): 2 of 10 runs failed, then 2 of 30
  (65 s); the whole spec passed once (31 s).
- `scan-sbom`: red on GitHub run 50008036093 (grype: vite 8.3.5, GHSA-p4f5-76q4-ffq7, Critical).
- G-1, G-2, G-3 (`scripts/gate.py`): no problem; caps 2390 s <= 2700 s.
