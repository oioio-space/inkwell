# E2E4a3 — /simplify

Diff of the block over E2E4a2: `.github/workflows/ci.yml` (matrix to four shards, one step naming the host's CPU,
`SHARD k/4`) and `frontend/e2e/durations.json` (E2E4a2's three reports recorded by `e2e_shards.py --record`).

- Reuse: the CPU step reuses `/proc/cpuinfo` with a fixed prefix; no new script. The splitter is unchanged.
- Simplification: nothing to remove; the shard count stays a literal in two places that `ci-yml` checks together.
- Efficiency: one more runner job (~3.5 min of setup), free on this public repository; the slowest shard drops from
  18.7 to 13.0 min.
- Altitude: the shard count lives in CI only; `INKWELL_E2E_SHARD` stays for local runs.
- Rejected: a build-time host gauge (measured unrelated to e2e speed, `gates/E2E4a2/MEASURE.md`).
