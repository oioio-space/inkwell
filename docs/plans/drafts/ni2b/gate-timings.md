# Gate timing evidence (NI2br, NI2bn; NI2b kept for the record)

## NI2br (2026-12-08, supersedes NI2b)

Measured 2026-12-08 on the worktree `inkwell-NI2b` (255ac27 plus the uncommitted step-1 files: model, spec, plan,
gate), each criterion's own command run with `bash -c` from the repository root by a small runner in place of
`gate.py` (no `gates/NI2br.json` written; the raw `gates/NI2br/tla.log` and `.task/ni2br/` removed after reading).
The machine was not idle (load average 3 to 4), so each measure is an upper bound.

Caps of `gates/NI2br.toml` (rule G-1): `gate.py`'s own `criterion_caps` sum is **2035 s = 33.9 min**, against
`max_minutes` 45, and `deadline_problem` = None.

| Criterion | Measured (wall) | Cap | Red run: exit, and why (right reason) |
|---|---|---|---|
| lint | 9.3 s | 60 | 0: the production tree is unchanged |
| pregate | 9.1 s (inventory), 35.5 s (to the base guard) | 60 | 1. First run: inventory, four residuals of the plan without a block tag (fixed: `[NI2b]`). Second run: `gate.py --base-guard`, the model rewrite (`NoSilentLoss.tla` lost « timeout » lines) and the changed gate dependencies `scripts/tla-check.sh` and `scripts/netsim/run.sh` need justified entries in `gates/guard-overrides.json`, written by the integrator before the freeze |
| spec | 0.1 s | 20 | 0: the step-1 spec text (P-18, §9.3, no RESTART, ids at 2.0.0) is written; it stays green as long as nobody brings the RESTART design back |
| tla | 157 s for 17 verdicts (`^(NoSilentLoss\|NI2b)`, uncached, 4 workers); the 18th run (`NoSilentLossRearm`, 287 734 states, README) adds about 40 s | 300 + 10 | 1: the 17 registered verdicts are all ✓, and three checks fail for the right reason: `NoSilentLossRearm` is not registered in `scripts/tla-check.sh`; `PeerUpAck.tla` and `CloseScope.tla` still carry NI2b's `Restart` action. Both are step-1 model work (formal-modeler) before the freeze |
| go-named | 14.2 s (the `-race` builds of p2p and app, every test absent); green estimate ≤ 150 s (NI2b's measure of the same harness) | 360 (inner 240 + 100) | 1: the 8 p2p tests, their 5 subtests and the app test: `absent` |
| ts-named | 35.6 s (`vitest run src/net`, JSON report; vitest exit 0) | 90 | 1: the six `receiver-restart.test.ts` titles and the two retitled `restart-resends.test.ts` titles absent; the two misleading titles still present |
| go-mutants | 0.2 s; green estimate: 10 mutants, 11 test runs of 2-10 s plus one app run of about 10 s, ≤ 200 s | 480 | 1: `catalogue ids [], want [R1..R10]` (`internal/transport/p2p/ni2br.mutants.toml` absent) |
| ts-mutants | 0.1 s; green estimate: six vitest mutants on one file, about 10 s each | 20 + 20 + 150 | 1: `catalogue ids [], want [NR1..NR6]` |
| regression | 212.8 s (transport, bridge, app; protocol module; Biome on the touched frontend files; `src/workspace`, `packages/protocol`) | 240 + 90 + 45 + 90 | 0: the unchanged tree; it turns red as soon as tests precede the code in a package, and must be green at the end |

Model evidence for the plan's alternative to repair 1 (not adopted; scratch, not in CI): `ResetDropsHeld` false with
today's welcome, `NoSilentLoss.cfg` constants, no error, 187 067 distinct states, depth 28, liveness included (116 s,
2 workers); with `MaxLoss = 2`, safety only, no error, 22 184 544 distinct states, depth 40 (209 s, 4 workers).

NI2bn: unchanged (below, « NI2bn red run »): green on today's code, an environment check.

---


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

## NI2bn red run (2026-12-08, today's code, no P-18 implementation): NOT red

The hook is written: `internal/transport/p2p/netsimfault_on.go` and `netsimfault_off.go` (`netsimResyncOnFrame`, called
in `deliver` right after a frame is read, calling `Node.Resync` on the sender). NI2a's hook in `internal/app` now also
checks its kind (`drop-first-attest`). `netsim.spec.ts` now arms the file for either kind and writes `NETSIM_FAULT`
into it (before: an empty file for `drop-first-attest` only); `.env.reference` and the header of `run.sh` say so.
`go vet` (with and without `-tags netsimfault`) and `gofmt` are clean; `go test -count=1 ./internal/transport/p2p/
./internal/app/` passes (96 s and 117 s); the netsim-tagged build passes the Attest and Resync tests.

Command: the single criterion `netsim` of `gates/NI2bn.toml`, extracted with `tomllib` and run with `bash` from the
repository root, in place of `gate.py`, so that no `gates/NI2bn.json` is written (none exists).

| Step | Result |
|---|---|
| whole criterion | exit 0 after 234 s (cap 730 s) |
| hook run (`NETSIM_FAULT=resync-on-frame`, seed 20795) | C1 to C5 pass, **C6 pass (« consumed »)**, C2 strict passes 4.8 s after the restore |
| repeat, seed 20795 x2 | all clauses pass, C2 at 7.2 and 7.1 s |
| seeds 1 and 2 | all clauses pass, C2 at 7.1 s each |
| `report --check` | passes: 5 runs, every clause pass, expect strict |

Verdict: **the gate is green on today's code, so it does not prove P-18.** The hook fired (the file was consumed, which
only the hook removes), and Bob still has the whole paste in 4.8 s. A second hook-only run (44 s, same command, logs
kept) gave the same, and neither server log carries a resync line, so what happened after `Resync` is not visible there.
The likely reason, to confirm in the plan before the freeze: here the restarting side is the **receiver**. A restart by
Bob makes his webview start a fresh Automerge exchange (PeerUp), which asks Alice for what he lacks, so the frames
dropped in the gap are asked again by Bob himself. The silent loss the plan fears needs the other direction, or a loss
that only the **sender** can see; this hook cannot produce it. Per the plan, the run stays an environment check, and the
criterion was not changed. Options for the integrator: freeze NI2bn as the environment check (C6 proves the hook ran),
or find a fault that drops inbound frames on Bob's side without Bob restarting (for example dropping the frames read in
the window, not restarting) before relying on netsim for P-18.
