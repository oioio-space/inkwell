# Gate timing evidence (NI2a)

Measured 2026-12-08 on the worktree `inkwell-NI2a` (main cdd6dcf plus the uncommitted step-1 files), machine otherwise idle,
every heavy command through `scripts/heavy.sh` under `timeout`. Caps of `gates/NI2a.toml` (rule G-1): sum 2305 s = 38.4 min,
`max_minutes` 45 (`gate.py`'s own `criterion_caps` sum, `deadline_problem` = None). Caps are ceilings with margin over the
measure; the expected green total is about 17 min (the netsim runs of a green gate last about 45 s each, see below).

| Criterion | Command measured | Measured (wall) | Cap |
|---|---|---|---|
| lint | `./scripts/heavy.sh mise run lint` (warm cache) | 5-8 s | 60 |
| pregate | `mise run pregate` (includes the gate guard, lint:env for NETSIM_FAULT / INKWELL_NETSIM_FAULT_FILE, inventory) | 20 s | 60 |
| tla | `INKWELL_FORMAL_NO_CACHE=1 INKWELL_TLA_ONLY='^NI2a' ./scripts/tla-check.sh` + the exact-28 parse: 85-88 s (NI2aAll 34 s of it) | 88 s | 150 + 10 |
| vectors | `go test -json` of `TestAttestWantVectors`, `TestGenerateMatchesCommittedCorpus`, `TestCorpus`, `TestLimitsMatchSpecification` (warm) | 1 s red; ≈ 15 s green (TestCorpus 6 s) | 60 |
| go-named | proxy: `-race -count=2` of one `internal/app` test took 18 s in PQ1d2c5 (same package, same build); red run 5 s (absent); 5 tests on a controlled clock expected ≤ 60 s | 5 s (red) | 120 (inner 100) |
| ts-named | `vitest run src/net` (whole directory, JSON report): 27 s before the new file | 27 s | 90 |
| go-mutants | copy of the tree 0.6 s; a mutated `internal/app` test build ≈ 10-12 s (PQ1d2c5 measure, 10.3 s); 8 mutants, 11 test runs ≈ 130 s | 0 s (red: no catalogue) | 240 |
| ts-mutants | one existing vitest mutant (`mutants.py UX1-0b UB11`): 2 s including the copy; 9 mutants on `src/net` (Automerge wasm) ≈ 10 s each | 2 s per mutant; 0 s red | 200 + 20 + 20 |
| regression | `go test -count=1 ./internal/app/... ./internal/bridge/... ./internal/transport/mux/...` 119 s (app 117 s); `cd protocol && go test ./...` 33 s (trust 33 s); biome on the touched files 1 s; `vitest run src/workspace packages/protocol` 24 s | 177 s (green parts) | 200 + 90 + 45 + 90 |
| netsim | `mise run e2e:build` 3-7 s warm; the fault build (`-tags server,netsimfault`) a few seconds; one scenario-6 run: **43-44 s when C2 passes** (control, seed 20795, no hook), **98 s when C2 never passes** (the watch lasts 60 s; the hook run on today's code); green gate: 1 hook run + 5 repeats + 3 seeds ≈ 9 × 45 s ≈ 7 min | 105 s (red, fails after the hook run) | 60 + 60 + 120 + 360 + 240 + 10 |

`python3 scripts/gate.py --base-guard` passes with two new overrides in `gates/guard-overrides.json` (`scripts/netsim/run.sh`:
the optional NETSIM_FAULT line; `scripts/tla-check.sh`: 28 new NI2a* runs, shard 1/3); `scripts/tla_shards_test.py` exits 0.

## Red run (2026-12-08, the gate's own commands, the tree of the draft)

| Criterion | Exit | Why (right reason) |
|---|---|---|
| lint | 0 | the unchanged production tree; my test and generator pass the linters (two findings fixed) |
| pregate | 0 | gate guard, env declared, inventory: green |
| tla | 0 | green by design: the model, its 14 mutants and 8 witnesses are the step-1 specification; 28 verdicts exact |
| vectors | 1 | `TestLimitsMatchSpecification` fails (the §16.1 row says 128 served, the fixture and `limits.go` say 64); `TestCorpus/attestwant.json/*` fail with « decoder not implemented: attest_want_carrier / attest_want_limits » (13 of 13); spec §8.7 does not carry the carrier paragraph. `TestAttestWantVectors` (13 of 13) and `TestGenerateMatchesCommittedCorpus` pass |
| go-named | 1 | the five named tests: `absent` |
| ts-named | 1 | vitest exits 0 and writes its report; the six titles: `absent` |
| go-mutants | 1 | `catalogue ids [], want [G1..G8]`: `internal/app/ni2a.mutants.toml` absent |
| ts-mutants | 1 | `catalogue ids [], want [NA1..NA9]`: no NI2a entry in `scripts/netsim/mutants.toml` |
| regression | 1 | the Go packages `internal/app`, `internal/bridge`, `internal/transport/mux` pass; `protocol` fails on the same two reasons as `vectors` (limits row, runner without the two decoders) |
| netsim | 1 | the hook run (seed 20795, `NETSIM_FAULT=drop-first-attest`, server built with `-tags netsimfault`, 98 s): C1 pass, **C2 fail (« never after restore (watched 60 s) »)**, C3 pass, SI1 pass, C4 pass, C5 pass, **C6 pass (fault file consumed: the hook fired)** |

### Right reason of the netsim red, with its control

- Control, same seed, same tree, no hook, normal binaries: C1-C5 all pass, C2 within the 35 s bound (43 s for the run).
- With the hook (the next attestation Bob's Go receives after the arming, one second into the blackout, discarded once):
  C2 fails « never ». So today's code does not recover from one lost attestation: the defect of N-14, produced on demand.
- Finding for the implementer: Bob's webview console shows **no** `sync message dropped` in that run (two
  `invalid peer message` at the join only). `Coverage.filter` strips the uncovered changes of a message and returns the rest of
  the message without a log; `#drop("sync message dropped")` fires only when nothing is left (the full-document chunk of the
  CI failure, 66 lines). `Coverage.stats.removed` counts the silent case, and `adapter.coverageStats` is not on the page.
  Consequence: C5 is not red on today's code for this loss and is a regression guard only; C2 and C6 carry the red. If the
  fix is to make the strip visible, its reason must be counted (`coverage expired` at the expiry, as C5 reads) and a silent
  strip must not remain.

## Red run after the C5 counter (2026-12-08, 10:51)

After `Coverage.stats.removed` was exposed to the page (`observeCoverageStats`), the same hook run (scenario 6, seed
20795, `NETSIM_FAULT` on) reads `C1 pass, C2 fail, C3 pass, SI1 pass, C4 pass, C5 fail, C6 pass`
(`.task/netsim/results/6-s20795.{txt,json}`). C5 is now red on today's code, because of the silent strips
(`2 removed, 0 sync message dropped`). The paragraph above, written before the counter existed, describes the earlier run.
