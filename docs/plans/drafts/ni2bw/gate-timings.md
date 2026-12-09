# Gate timing evidence (NI2bw)

Measured 2026-12-09 on the worktree `inkwell-NI2bw`: f76b840 plus the uncommitted step-1 files (spec, model, plan, drafts,
`gates/NI2bw.toml`, one `gates/guard-overrides.json` entry). Each criterion's own command ran with `bash -c` from the
repository root (a small runner in place of `gate.py`; no `gates/NI2bw.json` written, the raw `gates/NI2bw/tla.log` and
`.task/ni2bw/` not kept). Load average 0.3 to 2.3 at the start: close to idle, other sessions not measured.

Caps (rule G-1): `gate.py`'s own `criterion_caps` sum is **2525 s = 42.1 min** after review round 1 (was 1945 s: the
`tla` cap rose from 420 to 1000 s for the symmetric run), against `max_minutes` 45, and `deadline_problem` = None. The regex of rule G-2 (`cd protocol && ... go test ./...`) matches the `regression` criterion.
No split is needed; if the netsim criterion ever pushes the gate past 45 min, it moves to a companion gate
`gates/NI2bwn.toml` (as NI2bn is NI2br's), not a tighter cap.

## Measured and red run

| Criterion | Measured (wall) | Cap | Red run today: exit, and why (right reason) |
|---|---|---|---|
| lint | 10.7 s | 60 | 0: the production tree is unchanged |
| pregate | 19.6 s first (stopped at the base guard), 6.0 s warm | 90 | 1 before the override: `scripts/tla-check.sh: gate dependency changed` (six NoSilentLoss runs added); 0 after the entry in `gates/guard-overrides.json` (decision: the plan). `scripts/gate-guard.py --base HEAD`: pass |
| spec | 0.0 s | 20 | 0: the step-1 text (§9.3, §8.7.3, §8.7.9, CHANGES, README) is written; green until someone reverts it |
| tla | 671 s after review round 1 (26 verdicts, 8 workers, `INKWELL_TLA_ONLY='^NoSilentLoss' mise run formal`, every verdict computed: `NoSilentLoss` 95 s, `NoSilentLossSym` 433 s, `NoSilentLossRearm` 91 s, each other run under 1 min); step 1: 215.7 s for 22 verdicts on 4 workers | 1000 + 10 | 0: model and runs are step-1 work and already pass: the exact 26 lines, the rule lines, both sound cfgs' properties and constants |
| ts-named | 24.7 s (`vitest run src/net`, JSON report; 0 failed) | 90 | 1: the eleven `NI2bw:` titles absent (`one-epoch.test.ts` does not exist); the old title « a late welcome from an announced peer restarts the session ... » still present; receiver-restart's no-ping-pong still expects `up, down, up`; WailsNetworkAdapter's « announces a peer only after the repo handshake » still ends on `new Set(seen)` |
| no-settle | 0.0 s | 20 | 1: the 12 tagged `settle()` lines still wait; none of the 14 pinned places has its two lines adjacent without a wait; counts 6/10/2 where 1/2/1 are wanted; the two comments remain. Green on a simulated final tree (the 14 lines removed, the `:90` assertion rewritten) |
| ts-mutants | 0.4 s red; the green run is one file of eleven tests, about 10 s (vitest startup 5 s, NI2br's measure of a mutant: about 10 s each; the six cases are in-process) | 60 + 20 | 1: `one-epoch.test.ts` absent, so NW1-NW6 have no test, no `withMutant`, no `.rejects.toThrow(` |
| regression | 60.0 s (protocol module ≈ 35 s, Biome 1 s, `vitest run src/obs src/workspace src/store packages/protocol`: 398 tests, 24 s) | 90 + 45 + 120 | 0: the unchanged tree; red only if the code breaks a consumer |
| netsim | scenario 5: 5.5 m (330 s) + build 4 s; scenario 8: 278 s (editor 2.1 m, reader 2.4 m) incl. build; both: about 620 s (the 420 s first attempt timed out in scenario 8, hence 900) | 900 | 0 today: both scenarios pass strict on the unchanged tree (an environment check, not a proof of the rule); it is red when the product regresses the arrival path |

Red today: ts-named, no-settle, ts-mutants (the tests, the withMutant cases and the removal of the waits are absent).
Green today by design: lint, pregate, spec, tla (step 1 is done and committed-to-be), regression, netsim.

The expected green total is about 24 min (671 + 25 + 10 + 60 + 620 + lint, pregate, spec 20).

## Red run of NI2br's own gate after this block (superseded, recorded in the plan « Gates »)

Not run (it would need the code): by reading `gates/NI2br.toml`, four criteria pin the replaced rule: `tla` (18 lines, now
24; `WelcomeRestarts == TRUE`), `spec` (two sentences), `ts-named` (the late-welcome title), `ts-mutants` (NR2 unanchored or
equivalent). `gate-guard.py --base HEAD` does not complain about the frozen file.
