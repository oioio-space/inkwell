# E2E4a — measure (2026-12-12): the gate cannot pass, replaced by E2E4a2

`gates/E2E4a/GITHUB.md` names run 48975597054 (candidate/e2e4a-2, head 0e3d76a, first attempt). The full gate was
not run: its `github` criterion fails on facts already read from the run.

| Job | Playwright | Job | Bound |
|---|---|---|---|
| ci-e2e-1 | 97 passed, 5 skipped, 25.4 min (predicted 20.4) | 29.7 min | 20 / 25 min |
| ci-e2e-2 | cancelled at the 35-minute job cap, SHEET-MU-01b, -02, -03 failing | 35.3 min | 20 / 25 min |

Cause: a slow GitHub host (build 94 s instead of 66 s; `ux/elements.spec.ts` 442 → 647 s), on a suite of 41.4 min
(run 48971222106). Two shards cannot hold 20 minutes each on such a host. Plan: « E2E4a measured: two shards are not
enough » in `docs/plans/2026-12-12-e2e4-shard-margin.md`; the new gate is `gates/E2E4a2.toml`.
