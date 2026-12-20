# WC1g — the native walk waits on a liveness budget, not on unmeasured step bounds

Tier: standard (the GTK walk and its probe `frontend/src/workspace/nativeCloseProbe.ts`, which `done` checks
with `fe:check`). Product code gains one observation only: `frontend/src/editor/sharedPresence.ts` counts peer
removals and keeps the last cause, which the probe reads; no behaviour changes. Block filed on 2026-12-20 from CYC1b's candidate run.

## Problem and root cause (proved)

`TestWC1NativeRecovery` failed in two of the last four candidate runs on diffs that cannot reach it:
- 50649762940, `CrashedRendererForce`: « timed out waiting for input-accepted », a 1 s wait;
- 50599175407, `FullDiskRetry`: the reopened app's `ready()` exceeded its 20 s wait.

The walk (`cmd/inkwell/wc1_native_test.go`) bounds each wait for an app event with its own wall-clock literal:
1 s, 3 s, 5 s, 10 s, 20 s, 30 s, about 25 sites in all. None of these values was measured.

To reproduce, the walk ran locally (`scripts/wc1-webkit.sh --native-only`) under a cgroup CPU quota
(`systemd-run --user --scope -p CPUQuota=…`). A diagnostic patch logged the key press → `input-accepted` latency and
each `ready()` duration; for the press, the wait was stretched to 30 s so a late event could be told from a lost one.

| CPU quota | runs | press → accepted (max) | `ready()` (max) | slowest subtest | result |
|-----------|------|------------------------|-----------------|-----------------|--------|
| none (20 cores) | 1 | — | — | 11.8 s | pass |
| 200 % | 3 | 0.13 s | 2.3 s | 13.1 s | 3 pass |
| 50 % | 2 | 0.69 s | 9.2 s | 38.7 s | 2 pass |
| 25 % | 2 | 1.30 s | 19.5 s | 78.2 s | 2 fail |

Each red run at 25 % failed on a 1 s `type-ready` wait. The second failure was in `CrashedRendererForce`, the subtest
that failed on CI.

Only the waits the patch stretched can tell late from lost: the press → `input-accepted` wait, and `ready()` with
its existing 20 s. Every one of them arrived, the press at up to 1.30 s against a 1 s bound and `ready()` at up to
19.5 s against 20 s. The failing `type-ready` wait was not stretched. That it is late rather than lost is the
hypothesis the `contended` criterion tests: the same runs must pass once every wait draws from the budget. Latency
grows with contention until the fixed bounds are exceeded.

**Root cause:** the walk uses unmeasured per-step wall-clock bounds as liveness checks. A slow but correct app on a
contended runner fails them.

These bounds prove no product timing promise. W-4, the close deadline, is proved under controlled time by
`cmd/inkwell/wc1_close_test.go` (`testing/synctest`), and the app enforces `closeDeadline` on its own clock. The walk
only observes that the abort happened.

Method v2 rule 16 puts timing claims in controlled-time tests and keeps real-time native walks to environment
hypotheses.

## Research

- Luo et al., « An Empirical Analysis of Flaky Tests » (FSE 2014,
  https://huang.isis.vanderbilt.edu/cs8395/paper/flakytest.pdf): Async Wait is the first root-cause category. 34 % of
  those tests order events with a fixed delay, and most fixes replace the delay with a wait on the event.
- « An Empirical Analysis of UI-based Flaky Tests » (ICSE 2021, https://arxiv.org/pdf/2103.02669): 45.1 % of 235 UI flaky tests are
  Async Wait.
- Playwright (https://playwright.dev/docs/actionability, test timeouts): actions and assertions retry until a
  condition holds, and no wait can outlive the one test-level timeout. The per-step bound is a convenience, not the
  oracle.
- Deadline propagation, as in Go's `context.WithDeadline` and `t.Deadline()`: one deadline set at the start of a
  boundary, with every poll drawing the time that remains, so that no step gets a fresh full timeout.

**Retained:** one liveness budget per subtest, from which every wait draws. The budget is measured under contention
with a margin, and an expired wait reports what it saw.

**Set aside:**
- Raising each literal, for example 1 s to 5 s. This is an unmeasured bound again, and it is the symptom fix the golden
  rule forbids.
- Retrying a failed subtest. It hides a lost event.
- Running the walk on a bigger runner. It moves the threshold, and contention returns with load.
- Controlled time in the native walk. GTK, WebKit and mutter run on real time, and the timing claims already have
  their controlled-time tests.

## Design

1. **One deadline per subtest, shared by its processes.** `walkDeadline(t)` is computed on first use in a subtest and
   cached by `t`. Every app process the subtest starts (`reopen`, the guest `q`, `reopened`) and every helper without
   a process (`renderersGone`) draws from it; no process brings a fresh budget.

   Its value is `min(start + walkBudget, t.Deadline() − 30 s)`. A lost event therefore fails with the walk's own
   diagnostic before Go's `-timeout`, which `wc1-webkit.sh` sets to `count × 10 min`, turns it into a panic.
2. **The waits take no duration.** `until`, `awaitNative`, `closeFailed`, `cleanExit`, `renderersGone`,
   `awaitProjection`, `waitSelection`, the image wait of `joinRestarting` and the session manager's registration
   wait each wait for their event or the deadline. The literal bounds are removed. Contracts stay as named values:
   - the probe's own 5 s `durable` race (DW1), which lives in the probe and reports `durable-failed`;
   - `closeDeadline`, the app's own deadline, for the fake session manager's `EndSession` step only;
   - `gnomeQueryEndSessionReply = time.Second`. The `org.gnome.SessionManager.ClientPrivate` interface says a client
     « must respond by calling EndSessionResponse within one second of the signal emission » (gnome-session D-Bus
     docs, https://gnome.pages.gitlab.gnome.org/gnome-session/re05.html). This is an environment contract, and the
     walk keeps it: `GNOMELogout` passed in all 8 measured runs, at 25 % included (28.5 s and 33.6 s subtests).

   Poll sleeps (≤ 20 ms) and the 1 s context of the `Session.Stop` cleanup call are not waits on the app.
3. **Two time bounds that were proofs become checks of cause.**
   - **Remote selection cleared by the goodbye** (`SHEET-MU-01b`, `waitSelection(q, 0, 20 s)`). automerge-repo's
     Presence also forgets a silent peer after `DEFAULT_PEER_TTL_MS` = 45 s, three 15 s heartbeats. The old 20 s bound
     was what told a goodbye from that expiry: with a 240 s budget, a broken goodbye would pass by expiry.

     The probe's `state` answer therefore reports how the last remote selection went away, in a
     `selectionCleared` field (`goodbye` or `pruning`, the events `sharedPresence.ts` already observes). The walk
     requires `SelectionCleared == "goodbye"`, and `bounds` checks both sides. The check rests on the
     cause, not on a race.
   - **The notice presented within 1 s of the abort** (`awaitNative(4|8, 1 s)` after `closeFailed`). The
     2026-11-23 decision « WC1 native recovery flake » chose this as « the bound the walk uses for every other GTK
     check », not as a product promise. W-4 (abort at `closeDeadline`) is proved under `synctest` in
     `wc1_close_test.go`. A new row in `docs/autonomous-decisions.md` supersedes that part of the 2026-11-23 row.
4. **`walkBudget` = 240 s.** That is 3 × the slowest *completed* subtest at 25 %: `SHEET-MU-01b`, 78.2 s and 77.5 s,
   both passing. The budget is a ceiling, not a duration: at full speed the walk still takes about 1.5 min.
5. **Diagnostics on expiry.** The failure names the awaited events, the time since the subtest started, and the last
   20 events read, each with the time the walk read it. The next CI failure shows « late » or « lost » directly.
6. **What still catches a slowdown.** A slower but correct app now passes the walk. Input latency is owned by the
   native input measure (`scripts/perf/native_input.py`, `INKWELL_NATIVE_PERF_RUN`) and its budgets. The walk
   proves behaviour only. Its old 1 s and 20 s bounds were never a latency budget: they were unmeasured, and they
   were taken on a loaded runner.
7. **CI runs the helper's tests.** `wc1-webkit.sh`'s `-run` pattern becomes
   `^(TestWC1Native(Close|Recovery)|TestWalkWait(Lost|Late))$`. `lost` checks it by matching the pattern against the
   four names.

## Gate (`gates/WC1g.toml`, frozen before the code)

- **`contended`**: the native walk twice in one `go test` run (`WC1_NATIVE_COUNT=2`), under `CPUQuota=25%` and an
  8 GB memory cap, after a capped warm-up of the build. Every case of both walks must pass: no `fail` action in the
  transcript, and exactly 2 passes of each top-level test. `wc1_native_check.py` keeps only the last action per
  name, so the gate counts failures itself.
  - On the current tree, 2 runs of 2 fail at this quota, each with one failing subtest of 13.
  - The chance that a change which did nothing passes is not known. It is at least about e^-2 ≈ 14 % if the rate is
    one failure per walk, and the 2-of-2 sample leaves a wide interval. This criterion is a regression net under
    contention. The proof of the mechanism is `lost`.
  - Measured cost: 425 s of build and start before the first test at 25 % (32 s unconstrained), then about 455 s per
    walk, so 1 335 s, against a 1 600 s timeout. A third walk would not fit the tier's 45 min.
- **`bounds`**: every non-comment line of every `wc1native` file of `cmd/inkwell` that names `time.Second`,
  `time.Minute`, `time.Millisecond` or `time.Duration(` matches one of these forms, and `closeDeadline` appears only
  on the `EndSession` step line:
  - the `walkBudget` declaration, with or without `const` or a type;
  - the `gnomeQueryEndSessionReply` declaration, with or without `const` or a type;
  - `time.Sleep` or `time.After` of at most 20 ms;
  - the `Session.Stop` cleanup's `context.WithTimeout`;
  - the 30 s margin before `t.Deadline()`.
- **`lost`**: two Go tests of the wait helper.
  - `TestWalkWaitLost` uses a transcript that never receives the event and a short deadline. The helper must fail
    through a recording TB, not hang. The test asserts that the elapsed time is at least the deadline and that the
    message names the awaited event and a seen event.
  - `TestWalkWaitLate` delivers the event after a delay shorter than the deadline, and asserts that the returned
    event has that name.
  - The code review replays two helper mutants against them: one that ignores the deadline (hangs) and one that
    returns without the event.
  - The gate also checks that `wc1-webkit.sh` runs them in CI.
- **Also**: `inventory`, `claude-md`, `simplify-report`, and `github` (a first-try green candidate run, rule G-4).

## Out of scope

- The `libmutter-CRITICAL stack_position` lines. They appear in passing runs too.
- The WebKit page-load time itself. 19.5 s at a quarter core is slow but correct; making the app start faster under
  contention is performance work, not this block.
