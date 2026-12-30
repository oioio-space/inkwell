# TY1 — native typing measurement on the candidate (plan « Performance », method v2 rule 8)

## 1. What was run

`mise run perf:type-native` with `INKWELL_NATIVE_PERF_RUN=1` and `INKWELL_PERF_OUT=gates/TY1/perf-native`, in an
exclusive `heavy.sh` slot, on the candidate commit `0bad7179` (branch `TY1`, candidate run 52671328465). Two runs,
both on 2026-12-30:

- run 1 at 04:30, load 4.1 before the run (started just after `done`);
- run 2 at 04:38, at rest, load 0.6 before the run.

Each run collected 59 fresh-process cold replicates and 107 warm samples. The verifier is `internal/nativeperf`.
Raw evidence is kept in `~/inkwell-archive/2026-12-30/TY1-perf-native/run1` and `run2`.

## 2. Expectation (plan « Performance »)

No change beyond noise against the L3 kept variant (a)+(c)
(`docs/perf/2026-11-07-mutter-instrumentation.md`, table « Variant »): warm raw 4.97 / 8, cold handler 20.9 / 32,
warm frame work upper 13.2 / 18, cold frame work upper 35.5 / 54, max gap 64-85 ms. The values are mean / p95
where the source gives both.

## 3. Results, p95 (ms)

| Metric | run 1 | run 2 | L3 kept |
| --- | --- | --- | --- |
| warm_handler | 5 | 5 | 4.97 (mean) / 8 (p95) |
| handler_upper_bound | 8 | 9 | — |
| cold_handler | 9 | 9 | 20.9 / 32 |
| cold_frame_work_upper_bound | 18 | 20 | 35.5 / 54 |
| warm_frame_work_upper_bound | 13 | 13 | 13.2 / 18 |
| frame_work_upper_bound | 16 | 17 | — |
| warm_paint_upper_bound | 21 | 21 | — |
| cold_paint_upper_bound | 23 | 22 | — |
| max_gap_ms | 43 | 43 | 64-85 |
| warm_max_gap_ms | 22 | 20 | — |
| null_handler | 1 | 2 | — |
| instrument overhead, upper 95 % | 0.11 ms | 0.39 ms | budget ≤ 1 ms |
| dropped_frames | 52 | 47 | — |
| missed_refresh, editor rate | 0.07 (p 0.15) | 0.06 (p 0.49) | fail if p < 0.05 |


## 4. Verifier verdict

The verifier reports `status: fail` in both runs, for reasons that are not budgets.

- Run 1: « observed cadence slower than nominal GdkMonitor refresh »; « missing >=59 fresh-process cold and >=100
  warm samples »; « cold frame work: 57 samples cannot certify a p95 at 95% confidence ».
- Run 2: « invalid frame timestamps »; the same missing-samples line; « cold handler / cold handler conservative
  upper bound / cold frame work: 58 samples cannot certify a p95 ».

Every budget threshold is met in both runs: handler p95 8 ms, frame work 16 ms, cold handler 50 ms, cold frame work
50 ms, gaps 50 / 70 ms, instrument overhead 1 ms, Fisher p.

The censoring of one or two cold replicates per run by the cadence rule is the open residue of L3's criterion
PERF-TYPE-native, still deferred (`docs/objectif-en-cours.md`, `gate-lots` L2 → L3). It is not a TY1 effect: TY1
changes only when a key is written (after the paint, or at 100 ms), and `deadline` cannot fire in a painting window
(frame interval p95 39-40 ms cold, 17-19 ms warm).

## 5. Conclusion

The plan's expectation holds. The numbers agree within 1 ms between the two runs and sit at or below the L3 kept
values. The verdict stays `fail` for the structural reasons of section 4, not for a budget.

Raw evidence (`PERF-TYPE.json`, `PERF-TYPE-detail.json`, `exclusive.jsonl`, logs) is in the archive folders named in
section 1. `gates/TY1/perf-native/` is ignored by git (`/gates/*/*`).
