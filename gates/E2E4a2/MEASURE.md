# E2E4a2 — measured: the host, not the plan, spread the shards

Full gate (2026-12-12): `base-guard`, `lint`, `pregate`, `fe`, `shards-py`, `partition`, `ci-yml` pass; `github`
fails on run 48993016495 (attempt 1, branch `candidate/e2e4a2-4`):
`E2E4a2 github: Playwright times differ by 5.2 min > 5`. Every other check of `github` held.

| job | job time | Playwright | predicted (median) | actual / predicted, all files |
|-----|----------|------------|--------------------|-------------------------------|
| ci-e2e-1 | 19.0 min | 880 s | 868 s | 1.01 |
| ci-e2e-2 | 22.9 min | 1120 s | 868 s | 1.27 (non-SHEET files), SHEET-MU-02 one retry +31 s |
| ci-e2e-3 | 17.7 min | 813 s | 868 s | 0.92 |

Shard 2's excess is spread over every file it ran (`preview` 49 → 81 s, `save` 67 → 97 s, `remote-caret` 32 → 53 s,
`sheet` 319 → 405 s): a slower host, not a misplaced file. Earlier runs show the same per-run slowdowns in the
durations' samples (`history` 94 / 126 / 98 s, `offline` 28 / 35 / 29 s, `ux/elements` 442 / 647 / 675 s).
The jobs' logs do not name the CPU, so the host model is not known for this run.

Not rerun in the hope of a fast host. Next: E2E4a3 (four shards, the host's CPU logged), gate `gates/E2E4a3.toml`.
