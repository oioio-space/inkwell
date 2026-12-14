# E2E4b — review of the gate and plan before the freeze

Standard tier (e2e tests and a CI verdict script): blind Opus review with a checklist (method v2, « When Codex is
absent »). Gemini 3.6 Flash was asked twice (2026-12-14); both calls returned HTTP 503 (high demand), so no Gemini
round.

## Round 1 — Opus (blind, checklist), REJECT

| # | Finding | Triage |
|---|---|---|
| 1 | Major: `fixtures.ts`'s auto fixture `closeContexts` patches `browser.newContext` per test and would close the worker pair after its first test | Confirmed by reading `frontend/e2e/fixtures.ts`. The plan now says how the pair escapes it: the unpatched `newContext` for worker fixtures, closed by the pair's own teardown. `static` checks that the per-test closing stays. |
| 2 | Major: the 20 s rule would catch the fixture's own (necessary) setup timeout | Fixed. Exactly one `scope: "worker", timeout: N` in the SHEET-MU region, N ≤ 60 s, exempt from the 20 s rule. The region scope stays, because other tests of the file set their own 120 to 240 s timeouts, out of scope. |
| 3 | Major: « first candidate run ever » could make `github` impossible to pass; the unfiltered listing can page the run out | Fixed. The run counted is the first completed, not cancelled, run whose head equals the tree in FILES. Runs are listed per candidate branch. |
| 4 | Major: the flaky check on the logs could pass vacuously | Fixed. The check now reads the four shard Playwright JSON reports: every SHEET-MU test is present once, and no test in the run is flaky or failed. The parsing was checked on main run 49264501207. |
| 5 | Major: `wc1` checks only a test's name | Fixed. The gate writes three walks (green, 01b failed, 01b never run) and checks exit codes 0, 1, 1. The name grep accepts a docstring line. |
| 6 | Minor: `setTimeout(` too broad, `.slow` variants missed | Fixed. |
| 7 | Minor: `ci.yml:777` still describes the FM1 excuse | Fixed. `FM1` is grepped in ci.yml too. |
| 8 | Minor: the `alone` cap was not measured | Measured: 28 s for one run on main, with the build cached (cap 110 s). |
| 9 | Minor: the CI durations are not checked | Fixed. Same as 4: each SHEET-MU test must take at most half a budget of 30 s or less on CI. |

## Round 2 — Opus (same reviewer, revised gate), ACCEPT

All nine findings were confirmed fixed. The new minor findings were all applied before the freeze:

| # | Finding | Triage |
|---|---|---|
| 1 | The worker-fixture regex accepts only one key order | Fixed: both orders accepted (tested on `{ scope, timeout }` and `{ timeout, scope }`). |
| 2 | With a docstring, a skipped test can pass the `wc1` name grep | Fixed: the line after the name must end in `... ok`. |
| 3 | Listing runs by live branch hides a deleted candidate branch's run | Fixed: the last 500 completed ci.yml runs are paged and filtered by branch prefix. |
| 4 | The plan says « sheet.spec.ts only », but fixtures.ts changes too | Fixed. |
| Strongest objection | Nothing shows the pair is really shared (a pair rebuilt per test still passes, since setup runs outside `duration`) | Fixed: each shared test carries a `pair` annotation, and `sheet-mu` requires three pairs in all across the three repetitions. |

## Code review — Opus (blind, checklist), REJECT, then fixed

| # | Finding | Triage |
|---|---|---|
| 1 | Major: the file's `afterAll` empties the document while the shared pair is still open. The pair's Alice can take the store stream and write her text back. | Confirmed: the root `afterAll` opens Alice and calls `setText("")`, and the pair was closed only at worker teardown. Fixed: an `afterAll` in the shared block closes the pair first (`closePair`). Inner hooks run before the root one. |
| 2 | Minor: the shared tests now run after the file's base tests, out of file order | Recorded in the plan; no test depends on the order. |
| 3 | Minor: `seed()` resets text, not view state (a failed sort-apply could leak a view sort) | Set aside: the old combined test had the same exposure, and 02f clears the view when its apply succeeds, which it asserts through `converged`. Not an open item: no leak was observed in 30 runs. |
| 4 | Minor: duplicated comment line | Fixed. |
| 5 | Minor: the plan's sentence about the unpatched `newContext` is stale | Fixed: the plan describes `keepForWorker`. |
| 6 | Minor: `desktop-walk` still ignores `wc1-webkit.sh`'s exit status, which was tolerated only for FM1 | Fixed: the step fails when the walk exits non-zero although every case passed. |
