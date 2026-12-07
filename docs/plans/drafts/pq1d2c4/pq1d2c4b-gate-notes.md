# PQ1d2c4b gate notes (step 1 draft, 2026-12-07)

## Contract mapped to the draft gate

The screen state machines and the exact French/English strings come from `docs/plans/drafts/pq1d2c4/spec.md` §§3–4. The gate requires every §4 key in both catalogs with exact values, including interpolation placeholders. The Vitest runner names the three required component suites: `askJoin.test.ts`, `joinRequests.test.ts`, and `joinRequestBanner.test.ts`; it checks all suites were collected, at least one assertion ran, and all assertions passed without skips. The Go criterion names `TestOnPendingPublishesFullSnapshot` and `TestInviteRequestsEventEmitted`; its JSON checker requires one `pass` event each and process exit 0. ASK-1 is the required Playwright case in the new `ask.spec.ts`: two live instances show the joiner's four words on both sides before accept, Alice's own words differ, then Alice accepts beside that row and synchronization completes.

The component tests own the `withMutant` checks from `tests-and-mutants.md`: M2 UI half (host's words shown twice, also observable in ASK-1), M4 UI half (answer gets other row's words / row stays actionable after decline), M7 (French UI changes the words), M11 (banner offers accept), M12 (words leak before `OwnWords` resolves or come from `Requests`), M13 (suggested/autofocused accept). Each mutant must be killed by its named component test; a compilation error or timeout is not a kill. The gate runs the three component suites in one Vitest process and rejects zero tests/skips. ASK-1 additionally catches M2 through the real screens.

There is no invitation netsim scenario. `tests-and-mutants.md` §1 and `current-state.md` §6 establish that Ask is LAN-only and no netsim topology shares a LAN; a two-instance loopback Playwright run is the layer that can prove the actual host and joiner screens. The existing Redeem netsim proof remains in ancestor coverage. The separate `ux-walkthrough` remains mandatory before merge, with the R14 user session recorded at R1; neither belongs in this gate.

## Timing evidence and G-1

`max_minutes = 30`; the timeout caps parsed by `scripts/gate.py` total **1,770 seconds = 29.5 minutes**, under the 1,800-second deadline:
lint 120 + pregate 90 + catalogs 30 + component Vitest 180 + Go callback/event 180 + e2e build 240 + ASK-1 420 + targeted regression 150 + 360 seconds. No nested gate. The caps provide margin for cold compilation and the two-instance browser path; all Go/Vitest/e2e commands have outer `timeout` limits and use `scripts/heavy.sh`.

Measured on this tree, one run each, through `scripts/heavy.sh` with `timeout`, with the worktree otherwise idle except that a separate unrelated frontend check was observed on the machine during the regression measurement:

| New runner / command | Wall | Result |
|---|---:|---|
| Catalog checker | 0.08 s | red: all §4 keys are absent in both catalogs |
| Component Vitest invocation | 0.59 s | red: JSON has 0 suites and 0 tests; required files are absent |
| Go callback/event test runner | 5.79 s | red: `TestOnPendingPublishesFullSnapshot` absent (stops before the event package) |
| `mise run e2e:build` | 33.64 s | green; includes bindings, Vite, Go server and relay build |
| Playwright `ask.spec.ts --grep '^ASK-1'` | 0.75 s | red: no tests found because the spec is not implemented |
| Regression commands | protocol invite 0.62 s; race package tests reported 15.70 s identity, 14.20 s invite, 173.68 s app, 19.07 s cmd/inkwell | green, exit 0; Go reports per-package times (not summed wall time); unrelated frontend check was also active |

Previously measured base checks in `gate-timings.md`: `mise run lint` 5.9 s and `mise run pregate` 13.9 s. The measured new paths are far below their caps; the new e2e build is the longest observed at 33.64 s, with a 240-second cap (7.1×). The complete-tier risk does not need a cap above the standard 45-minute ceiling: the draft stays at 30 minutes. No full Go, frontend, formal, or mutation suite was run.

