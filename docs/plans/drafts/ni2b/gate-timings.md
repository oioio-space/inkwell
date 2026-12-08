# Gate timing evidence (NI2b, NI2bn)

Measured 2026-12-08 on the worktree `inkwell-NI2b`: `main` 02336dc plus the uncommitted step-1 files (spec, model,
plan, Vitest test). Every heavy command ran through `scripts/heavy.sh` under `timeout`. The machine was **not** idle
(other sessions ran; load average 4 to 6), so every measure is an upper bound, and each cap keeps at least 30 % over
it.

Caps of `gates/NI2b.toml` (rule G-1): `gate.py`'s own `criterion_caps` sum is **2315 s = 38.6 min**, against
`max_minutes` 45, and `deadline_problem` = None. `gates/NI2bn.toml`: 730 s = 12.2 min, against `max_minutes` 15,
None. The expected green total of NI2b is about 22 min.

## NI2b

| Criterion | Command measured | Measured (wall) | Cap |
|---|---|---|---|
| lint | `./scripts/heavy.sh mise run lint` (warm cache) | 7.9-10.6 s | 60 |
| pregate | `mise run pregate` | 5.9 s warm, 35.9 s under load | 60 |
| tla | `INKWELL_FORMAL_NO_CACHE=1 INKWELL_TLA_WORKERS=4 tla-check.sh`, `^NoSilentLoss` 133.9 s (15 verdicts) + `^InboundLifecycle` 309.3 s (18 verdicts) = 443 s; the red run of the criterion itself: see below | 443 s | 600 + 10 |
| vectors | `go test -json` of the six names in `protocol` `.`, `./syncack/`, `./cmd/vectors/`, `./conformance/`: 1.0 s red (nothing to run); the whole protocol module takes 34.6 s, so the subset is ≤ 35 s green | ≤ 35 s | 90 (inner 80) |
| go-named | proxy: `go test -race -run 'TestRuleLSendFailureResyncs\|TestOB6' ./internal/transport/p2p` 18.7 s, build included (natNet and synctest, the same harness); the red run 12.1 s (the `-race` builds of p2p and app, every test absent); 11 p2p tests plus an app test, `-count=2`: an estimated ≤ 150 s | 12.1 s (red) | 360 (inner 240 + 100) |
| ts-named | `vitest run src/net` (whole directory, JSON report, `restart-resends.test.ts` included: 336 tests, 0 failed) | 34.1 s; 65.8 s under load | 90 |
| go-mutants | copy of the tree 0.6 s; a mutated p2p test run 1.8-4.9 s, an app run 10.3 s (PQ1d2c5's measure, same packages); 14 mutants, 15 test runs: an estimated ≤ 200 s | 0.3 s (red: no catalogue) | 480 |
| ts-mutants | one vitest mutant on `src/net` ≈ 10 s (NI2a's measure); 1 mutant | 0.1 s (red) | 20 + 20 + 60 |
| regression | `go test -count=1 ./internal/transport/... ./internal/bridge/... ./internal/app/...` 118.1 s; `cd protocol && go test ./...` 34.6 s; Biome on the touched files 1 s; `vitest run src/workspace packages/protocol` 24 s (NI2a); the red run of the whole criterion: 198.7 s under load | 118 + 35 + 1 + 24 s | 240 + 90 + 45 + 90 |

The families whose module gained only the Restart action are left out of the gate, because they would push it past
45 min. They run in `mise run formal`, step 4 of `done`, before the gate:
- `^PeerUpAck`: 238.9 s, 19 verdicts;
- `^PU1dCloseScope`: 198.7 s, 10;
- `^IV1PQMember`: 20.3 s, 5.

All passed in the same measurement.

## NI2bn

| Step | Measured | Cap |
|---|---|---|
| `mise run e2e:build` (warm) | 3-7 s (NI2a) | 60 |
| `go build -tags server,netsimfault` | a few seconds (NI2a) | 60 |
| hook run: scenario 6, seed 20795 | 98 s when C2 never passes (a 60 s watch); 43-44 s when it passes (NI2a) | 120 |
| seed 20795, `NETSIM_REPEAT=2` | 2 × 44 s | 240 |
| seeds 1 and 2 | 2 × 44 s | 240 |
| report | < 1 s | 10 |

## Red run (2026-12-08, the gate's own commands, the tree of the draft; `gates/NI2b.json` not kept)

The commands ran through a small runner that executes each criterion's `command` with `bash -c` from the repository
root, in place of `gate.py`, so that no `gates/NI2b.json` is written. The raw outputs `gates/NI2b/tla.log` and
`gates/NI2b/vectors.json` were removed after reading.

| Criterion | Exit | Why (right reason) |
|---|---|---|
| lint | 0 | the unchanged production tree |
| pregate | 0 | after the override of `scripts/tla-check.sh` in `gates/guard-overrides.json`. Before it, exit 1: « scripts/tla-check.sh: gate dependency changed » |
| tla | 1 | **Wrong reason, to fix before the freeze.** The 33 verdicts are all present and exact (441.5 s). The two structure checks fail on the model files: (1) `InboundLifecycleAck.cfg` has `ConnMargin = 1`, but §8.7.3 says AckDeliverable holds without the margin (README: 0 was checked by hand, with no registered run); (2) `InboundLifecycle.tla` replaced PU1c's frozen line `ConnRoom == SumQ(S) < ConnWindow` with `… < ConnWindow + ConnMargin`, so `gates/PU1c.toml` would fail on a rerun. One fix closes both: drop `ConnMargin`, restore the line, and check `InboundLifecycleAck` with no margin (formal-modeler). After it, this criterion must be green, since it is the step-1 spec |
| vectors | 1 | 20 new vectors absent (`syncsignal.json` does not exist yet). `sync-refusal-near-not-member-code` still tests `0x494B0002`. The §16 row lacks RESTART, and `limits.json` has no `SyncRestartCode`. `syncack.ProtocolID` is still 2.0.0, and `p2p.ProtocolSync` does not take it. `TestOnStreamEnd` and `FuzzOnStreamEnd` are absent |
| go-named | 1 | the 11 p2p tests, the 3 subtests of `TestNSLRestartHasNoGap` and the app test: `absent` |
| ts-named | 1 | vitest exits 0, and the two `restart-resends` titles pass. Absent: « a PeerDown then PeerUp in one step reach the repo as a new epoch, unmerged (P-18 (R)) » |
| go-mutants | 1 | `catalogue ids [], want [N1..N14]`: `internal/transport/p2p/ni2b.mutants.toml` absent |
| ts-mutants | 1 | `catalogue ids [], want ['NB1']` |
| regression | 0 | the unchanged tree. It turns red as soon as tests precede the code in a package, and must be green at the end |

NI2bn has no red run yet. Its hook (`resync-on-frame`, `internal/transport/p2p/netsimfault_on.go`, and the kind
written by `netsim.spec.ts`) is test infrastructure to write before that gate's freeze. Its red run must show C2 failing
and C6 passing, with a control run without the hook passing C2, as in NI2a.

## After the red run (2026-12-08, before the freeze)

- tla: the model was fixed (ConnMargin = 0 in InboundLifecycleAck.cfg; PU1c's line `ConnRoom == SumQ(S) < ConnWindow` restored) and the two InboundLifecycle-module runs of NI2b renamed NI2bInboundAck and NI2bPauseStopsReading, outside PU1c's `^InboundLifecycle` selector (its frozen check counts exactly sixteen). Reruns: PU1c's tla criterion exit 0; NI2b's tla criterion exit 0 uncached in 425 s (33 verdicts, structure checks pass).
- Cross-family review of the gate (Nemotron Ultra, free; OpenRouter credit exhausted): no criterion passes vacuously, every P-18 clause has a proof, caps measured and within the ceiling; its only blocker was the tla point above, already fixed; the other points are the artefacts the code commit writes (tests, vectors, catalogues), red for the right reason.
