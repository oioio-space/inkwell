# E2E4a3 — measured

Full gate green (2026-12-12). `github` over the first three candidate runs (`candidate/e2e4a3-1`, attempt 1 each):

| run | ci-e2e-1 | ci-e2e-2 | ci-e2e-3 | ci-e2e-4 | spread |
|-----|----------|----------|----------|----------|--------|
| 48998538985 | 11.3 (EPYC 7763) | 10.5 (EPYC 7763) | 9.3 (Xeon 6975P-C) | 12.8 (EPYC 7763) | 3.5 |
| 48998541993 | 9.5 (EPYC 9V74) | 8.2 (Xeon 6975P-C) | 9.5 (EPYC 9V45) | 13.0 (EPYC 7763) | 4.8 |
| 48998544667 | 8.0 (Xeon 6975P-C) | 8.0 (Xeon 6975P-C) | 9.1 (Xeon 6975P-C) | 10.3 (EPYC 9V45) | 2.3 |

Minutes of Playwright time; 260 tests in each run; median spread 3.5 min, no run above 6. Four CPU models behind one
label; on the same shard, the EPYC 7763 is the slowest seen (12.8 to 13.0 min) and the Xeon 6975P-C the fastest
(8.0 min). Shard 4 is the longest in all three runs: it holds `ux/elements.spec.ts`, which fixes the smallest shard
load; shrinking it is E2E4c.
