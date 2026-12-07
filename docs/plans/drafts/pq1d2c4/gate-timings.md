# PQ1d2c4 — gate timings (step 1 draft, measured 2026-12-07)

Measured on this worktree (base 175e208), one command at a time, each through `scripts/heavy.sh` under `timeout 600`
(TLC through its own `heavy.sh` call), machine otherwise idle, **warm Go build and test-binary caches** (`-count=1`
disables the test cache only). `heavy.sh` printed a harmless cleanup warning on several runs (`rm: cannot remove
'/var/tmp/inkwell-slot.0/buildah…/mnt': Permission denied`, a leftover of another tool; exit codes were 0). No
mutation, no full suite, no netsim. Logs: scratchpad `t1.log`…`t15.log` (not kept).

## Existing commands the gates would run

| # | Command (gate form: `timeout -k 10 <cap> …`) | Wall | Peak RSS | Exit |
|---|---|---|---|---|
| 1 | `go test ./internal/identity -run 'TestFingerprintV2Golden\|TestWordlists2048Unique4Prefix' -count=1` | 0.47 s | 131 MiB | 0 |
| 2 | `go test -race ./internal/invite -run 'TestAskFingerprintV2\|Ask' -count=1` (8 tests) | 3.73 s | 2.0 GiB | 0 |
| 3 | `go test -race ./internal/app -run TestLanAskAndAnswer -count=1` (passed, **not skipped**: mDNS works here) | 9.45 s | 608 MiB | 0 |
| 4 | `cd protocol && go test ./invite/... -count=1` | 0.64 s | 125 MiB | 0 |
| 5 | `cd protocol/cmd/vectors && go test . -run TestLobby2Vectors -count=1` | 1.14 s | — | 0 |
| 6 | `vitest run packages/protocol/composite.test.ts src/ui/foreignJoinWait.test.ts` (2 files, 18 tests) | 1.83 s | 919 MiB | 0 |
| 7 | `mise run e2e:build` (vite build + `inkwell-server` + relay; warm) | 6.48 s | — | 0 |
| 8 | `playwright test e2e/join.spec.ts` (chromium, three instances, JOIN-3) | 8.60 s | 322 MiB | 0 |
| 9 | `INKWELL_FORMAL_NO_CACHE=1 INKWELL_TLA_ONLY='^IV1PQ' scripts/tla-check.sh` (3 sound + 13 mutants) | 92.4 s | — | 0 |
| 10 | `biome check .` (frontend) | 0.26 s | — | 0 |
| 11 | `svelte-check --tsconfig ./tsconfig.json` (997 files) | 5.44 s | 1.0 GiB | 0 |
| 12 | `golangci-lint run ./internal/identity/... ./internal/invite/... ./internal/app/...` | 2.52 s | 484 MiB | 0 |
| 13 | `mise run pregate` | 21.5 s | — | 0 |
| 14 | `go test -race ./internal/invite ./internal/identity -count=1` (whole packages: touched + consumers) | 14.4 s | 3.4 GiB | 0 |
| 15 | `go test ./internal/app -run 'Ask\|Invit\|Join\|Request\|Answer\|Visible\|Nearby' -count=1` | 89.0 s | 572 MiB | 0 |

TLC detail: `IV1PQAsk` plus the one mutant this block leans on (`IV1PQFingerprintEdOnly`) is a subset of row 9; run
alone with `INKWELL_TLA_ONLY='^IV1PQ(Ask|FingerprintEdOnly)$'` it should take about a quarter of it (estimate, not
measured: 2 of 16 runs, but `IV1PQAsk` is one of the three exhaustive liveness runs).

## New commands (estimates, with reasoning)

| Command | Estimate | Basis |
|---|---|---|
| `fingerprint.test.ts` (noble, 5 full derivations + cheap cases) | 3 s | noble Argon2id measured at 224 ms per call; 5 calls ≈ 1.1 s, plus row 6's ≈ 1 s start-up |
| `TestFingerprintV2Vectors` + `TestFingerprintVectors` | 2 s | Go Argon2id ≈ 55 ms per call (OpenSSL-equal), 5 calls × 2 runners × cold+cached, plus row 1's start-up |
| `TestJoinerWordsAreThoseOfItsRequest`, `TestAskWordsMatchAcrossSides`, `TestAnswerBoundToShownWords`, `TestRedeemCreatesNoPending` (-race) | 5 s | same harness as row 2 (≈ 0.1-0.4 s each) |
| `TestAskAnswerModel` (rapid, 100 checks, -race) | 30-60 s | each check runs 1-3 asks through `direct`; an Ask costs one Argon2id (55 ms, ×≈5 under -race) per distinct key, cached per key afterwards; cap with `-rapid.checks=100` and a 120 s `timeout` |
| extended `TestLanAskAndAnswer`, `TestOwnWordsNFC`, `TestAskOutcomeCodes` (-race) | 12 s | row 3 plus two unit tests |
| `askJoin.test.ts`, `joinRequests.test.ts`, `joinRequestBanner.test.ts` | 3 s | row 6 order of magnitude, three component files, a few `withMutant` copies |
| `e2e:build` + `ask.spec.ts` ASK-1…3 (two instances, mDNS discovery, words, accept, sync) | 60-90 s | row 7 + row 8 (8.6 s for a three-instance join), plus mDNS discovery (`probeTimeout` 4 s per search) and up to three asks; a cold `e2e:build` (Go server build) can add 1-3 min |
| Go mutants (M1, M3, M5, M6, M8, M9, M10 for 4a) via the mutants file, each running only its killing test | 3-5 min | ≈ 10-30 s per mutant: rebuild of the package under test (warm cache) + the named test; M8 runs the rapid model (≤ 60 s) |
| UI mutants (M2 UI half, M4 UI, M7, M11, M12, M13) inside the component tests | included above | `withMutant` runs in the same Vitest process |

## Totals and caps

- **PQ1d2c4a**: lint + pregate (≈ 25 s) + vectors (≈ 6 s) + named Go tests (≈ 1.5 min, -race) + ancestors rows 2, 4,
  5, 14 (≈ 20 s) + TLC subset (≈ 25 s, estimate) + mutants (3-5 min) ≈ **6-8 min** measured/estimated, cold-cache
  margin ×2 → fits well under 45 min (the plan's 35).
- **PQ1d2c4b**: lint + pregate + biome + svelte-check (≈ 30 s) + component tests (≈ 3 s) + i18n tests + e2e:build and
  ASK-1…3 + JOIN-3 (≈ 1.5-3 min) + `TestLanAskAndAnswer` (≈ 12 s) + UI mutants ≈ **4-6 min**; the `ux-walkthrough`
  (agent `ux-tester`) and the R14 session run outside the gate.
- Caps proposed for the gate file (≥ 3× the measured or estimated wall, never lower): Go named tests 240 s, rapid model
  120 s, app integration 150 s, vitest 150 s, e2e 400 s (build included), TLC subset 180 s, mutants 600 s. Their sum
  stays under 45 min (G-1).
- Not in either gate: full `fe:check` (307 s), full `go test ./...`, `mise run formal`, netsim (rule 6 / rule 16;
  ancestors run in CI after the push), gremlins on `protocol/fingerprint` (step 5 of « fini », separate).

## Red run of the draft gate `gates/PQ1d2c4a.toml` (2026-12-07, base 39d8ebe + this step's spec, glossary, vectors)

Each criterion's command run once, alone, from the worktree root, through its own `heavy.sh` calls (helper:
`python3 -I runcrit.py <id>` in the scratchpad, which runs the TOML command with `bash -c`). Warm caches.

| Criterion | Cap (s) | Result | Wall | Reason |
|---|---|---|---|---|
| lint | 120 | green | 5.9 s | full `mise run lint`, warm cache (cap 20× warm; a cold run is not measured) |
| pregate | 90 | green | 13.9 s | the spec, glossary, vectors and generator pass the cheap checks |
| vectors-ts | 150 | **red** | 0.0 s | `missing frontend/packages/protocol/fingerprint.test.ts` — the independent runner is 4a code. With the file, the vitest part costs 1.0 s today (3 files, 32 tests; `conformance.test.ts` stays green with `fingerprint.json` present, step 1) |
| vectors-go | 30+20+120 | **red** | 0.2 s | the generator re-run is `cmp`-equal (passes); then `stat …/protocol/fingerprint: directory not found`. Past that line, `TestCorpus/fingerprint.json/*` fails 11/11 with « conformance: decoder not implemented: fingerprint_v2 » (0.33 s, checked separately) — both are code absent |
| go-named | 300 | **red** | 5.0 s | `TestFingerprintV2Vectors`, `TestJoinerWordsAreThoseOfItsRequest`, `TestAskWordsMatchAcrossSides`, `TestAnswerBoundToShownWords`, `TestRedeemCreatesNoPending`, `TestAskOutcomeCodes`: absent. `TestAskFingerprintV2` (ancestor) passes twice with -race |
| words-english | 150 | **red** | 2.0 s | `TestOwnWordsAreEnglish`, `TestLanAskWordsMatchAndBindAnswer`: absent (a skip would also be red) |
| answer-model | 180 | **red** | 0.3 s | `TestAskAnswerModel` absent; the test binary also refuses `-rapid.checks` (« flag provided but not defined ») because no test of `internal/invite` imports `pgregory.net/rapid` yet, and the root module does not require it: 4a adds it with the model test |
| tla | 240 | green | 45.5 s | ancestor: `IV1PQAsk` no error (exhaustive, liveness), `IV1PQFingerprintEdOnly` violation detected (NoMisbinding) |
| go-mutants | 600 | **red** | 0.1 s | `catalogue ids [], want [M1, M10, M3h, M3j, M4, M5, M6, M8, M9]`: `internal/invite/pq1d2c4a.mutants.toml` is written by the implementer on the final code. Estimate when present: 9 mutants × 10-60 s, M8 (rapid) ≤ 180 s, ≈ 4-6 min |
| regression | 150+360 | **red** | 33.7 s | protocol half: only `protocol/conformance` fails (`TestCorpus`, the 11 fingerprint cases, decoder not implemented); every other protocol package passes, `cmd/vectors` included. Application half, run separately: green in 113.4 s (`internal/app` 112.6 s) — cap 360 = 3.2× |

All reds are « code absent »; each can pass with the real tools (Node ≥ 24.7 and OpenSSL 3.5 for the generator, already
the pinned Node 24.22.1; `@noble/hashes` 2.4.0 pinned; mDNS present here, and its absence is a red, never a skip).
G-1: the caps sum to 2510 s ≤ 42 min (`max_minutes = 42`). The plan said 35 min for the whole of PQ1d2c4; the measured
and estimated wall of 4a is ≈ 7-9 min; the caps are margins, not expected time.
