# Gate timing evidence (PQ1d2c5)

Measured on main (714085d plus the uncommitted step-1 files), 2026-12-08, machine otherwise idle, one heavy job at a
time through `scripts/heavy.sh`, each under `timeout`. Logs were in the session scratchpad (not kept). Caps of
`gates/PQ1d2c5.toml` (rule G-1): sum 2700 s = 45 min = `max_minutes` (gate.py's sum; unchanged by review round 1).

| Criterion | Command measured | Measured (wall) | Cap |
|---|---|---|---|
| lint | `./scripts/heavy.sh mise run lint` (warm golangci cache) | 4 s | 120 |
| pregate | `mise run pregate` | 6 s | 90 |
| tla | `INKWELL_FORMAL_NO_CACHE=1 INKWELL_TLA_ONLY='^IV1PQ(Link[A-Za-z]+|Ask|Redeem)$' ./scripts/tla-check.sh` + verdict parse (exact count, 22 lines): 20 LinkEligibility runs 51 s (review round 1: `rs` in Host and Joiner, Rebind, M15, M17, two witnesses; was 15 runs, 43 s), IV1PQAsk + IV1PQRedeem ≈ 85 s; the whole criterion 136 s (re-measured 2026-12-08, after round 1) | 136 s | 240 + 10 |
| vectors | protocol `TestLinkScopeVectors`, `TestGenerateMatchesCommittedCorpus`, `TestCorpus`, `TestExpectAdmits` (today: only the existing ones run) | 1 s | 150 |
| go-named | proxy: `go test -race -count=2 -run '^TestLinkProof' ./internal/transport/p2p` 8 s; `-race -count=2 -run '^TestJoinV2PinMismatchSendsNothing$' ./internal/app` 18 s; `-race -count=2 -run '^TestLinksNotification' ./internal/bridge` 2 s; 14 p2p tests + 20 vector subtests, 2 app tests and 1 bridge test expected ≤ 130 s; inner `-timeout` 140 + 100 + 40 = 280 s | 5 s (red: absent) | 300 |
| link-scope-model | `TestLinkScopeModel -rapid.checks=200` (absent; no rapid test in p2p yet); the parse of rapid's « passed 200 tests » and of the test's summary line was checked on fabricated `go test -json` outputs (good: pass; early exit at 57 checks, an action never run, no summary line, two summary lines: each fails) | — | 180 |
| go-mutants | copy of the tree 0.6 s; one mutated run: p2p test 1.8 s, `-race` p2p test 4.9 s, app test 10.3 s, protocol/linkproof test 0.2 s; 17 mutants (round 1: M16, M17), 22 test runs, three of them `TestLinkScopeVectorsOnNodes` (20 scripts, ≤ 40 s each, estimated), expected ≤ 6 min | 1 s (red: no catalogue) | 480 |
| regression | `go test -count=1 ./internal/transport/... ./internal/app/... ./internal/invite/... ./internal/identity/... ./cmd/inkwell-relay/` 115 s (internal/app 114 s, p2p 90 s); `cd protocol && go test -count=1 ./...` 33 s | 148 s | 300 + 120 |
| netsim | `mise run e2e:build` 3 s warm (server rebuild after a p2p + protocol/linkproof source change: 2 s); `NETSIM_SCENARIOS="1 2 5" NETSIM_SEEDS=20771 NETSIM_EXPECT=strict … --exclusive ./scripts/netsim/run.sh` 387 s (1: 6 s, 2: 51 s, 5-s20771: 329 s, all PASS, every NI-1 clause pass) | 390 s | 160 + 540 + 10 |

Also checked: `python3 scripts/gate.py --base-guard` passes with the `scripts/tla-check.sh` change once its override
(`gates/guard-overrides.json`, id `245b8a10…` since review round 1, replacing `7fc76053…`; decision
`docs/plans/2026-12-07-pq1d2c-switch.md`) is added; `scripts/tla_shards_test.py` passes (the 20 runs land in shard 2/3,
+51 s cold). The tla parse fails, as it must, on a log with a verdict dropped, one twice, or one not listed; the netsim
parse fails on a page figure that is not the sum of its link entries.

## Red run (2026-12-08, the gate's own commands)

| Criterion | Exit | Why (right reason) |
|---|---|---|
| tla | 0 | green by design: the model, its mutants and witnesses are the step-1 specification; IV1PQAsk/Redeem unchanged |
| vectors | 1 | `link_scope ids [], want [20 ids]`: the vectors are not generated yet |
| go-named | 1 | every named test (bridge included) and every `TestLinkScopeVectorsOnNodes/<id>` subtest: `absent` |
| link-scope-model | 1 | `flag provided but not defined: -rapid.checks`: no rapid test (`TestLinkScopeModel`) in p2p yet; hence no « passed 200 tests », no summary line |
| go-mutants | 1 | `catalogue ids [], want [M1..M17]`: `internal/transport/p2p/pq1d2c5.mutants.toml` absent |
| netsim | 1 | `frontend/e2e/netsim.spec.ts writes no <run>-linkscope.json readout` (checked before the 390 s run) |
| lint, pregate, regression | 0 | the unchanged tree; they turn red as soon as tests precede the code in a package, and must be green at the end |
