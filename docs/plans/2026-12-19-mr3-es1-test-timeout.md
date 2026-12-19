# MR3 — ES1's property tests timed out under a loaded local CI

Tier: light (tests only, « Cap à long terme » point 1: the push of MR2, the repair of `main`, is blocked). Gate:
`gates/MR3.toml`.

## 1. Failure and cause

`scripts/qpush.sh` (`mise run ci` on a clean copy) failed on 2026-12-19 at `main` 79b982b1:

- `fe:check`: `src/store/writeAt.test.ts` « ES1-P5 … seed 2 »: « Test timed out in 5000ms ». No assertion failed.
- `tla`: « AdmissionHoldWide: sound model failed (exit 143) ». Exit 143 is SIGTERM: `mise run ci` stops the tasks
  still running once one fails, and the TLC line comes after `fe:check`'s failure in the log. A consequence, not a
  second cause.

Cause, measured:

- ES1's property tests (block ES1, `fc.assert` with `numRuns` 100 over seeds 1–6) are CPU-bound and synchronous.
  At rest, in the whole file, a seed costs 0.25 s (P4), 0.3–0.5 s (P1), 0.7 s (P5) and 0.8 s (P2), and they run
  under Vitest's default `testTimeout` of 5 s: a margin of about 7×.
- That run of `fe:check` took 516 s against about 307 s usually (the CI runs `fe:check`, TLC, Alloy and netsim at
  once): enough to use up that margin.
- Reproduced: the two ES1 files under a 10 % CPU quota (`systemd-run --user --scope -p CPUQuota=10%`), on `main`:
  25 of 34 tests fail, each on the 5 s timeout and none on an assertion. P1, P2, P4 and P5 fail on every seed, the
  slowest at 36 s, and so does ES1-H, at 7.7 s. ES1-M, the canary, ES1-C and ES1-I pass. Log:
  `~/inkwell-archive/2026-12-19/mr3-quota-main.log`.

These tests make no timing claim: ES1 removed its only timing criterion before its freeze (ES1-B became an
indicative benchmark, `frontend/bench/writeAt.bench.ts`). Here the 5 s default only guards the runner against a
hang, and it ends up failing a correct property on a slow machine (rule 16: a test that fails under load because of
real time is redone on controlled time).

## 2. Fix

Each of the two ES1 files sets its own explicit timeout once, `vi.setConfig({ testTimeout: 60_000 })`. A comment
says it guards against a hang only, and gives the measured cost. This follows the project's convention for
CPU-bound property tests, which declare their timeout (`src/net/admission-hold.test.ts`, `src/net/one-epoch.test.ts`
and `src/ui/sheet/sheet.test.ts` use 30 s, `src/net/syncIndicator.model.test.ts` 900 s).

60 s: about 75× the slowest seed at rest (0.81 s), and 1.7× the slowest test measured under the 10 % quota
(35.9 s), a starvation beyond the 1.7× slowdown that failed the push (numbers: `gates/MR3/FREEZE.md`).
Nothing is weakened: `numRuns`, seeds, arbitraries and assertions are unchanged, which the gate checks against
`main`.

Sources:
- Vitest's `testTimeout` defaults to 5 s, and `vi.setConfig` changes it for the current file only
  (<https://vitest.dev/config/#testtimeout>, <https://vitest.dev/api/vi.html#vi-setconfig>).
- fast-check's runner options include `interruptAfterTimeLimit` and `skipAllAfterTimeLimit`
  (`Parameters` in the installed package's `fast-check.d.ts`; <https://fast-check.dev/docs/configuration/>). Both stop a property early, so a slow machine would check
  fewer cases: set aside.

Considered and set aside:
- **Fewer runs:** it weakens the proof.
- **A global `testTimeout` in the Vitest config:** it would hide a hang in every other suite.
- **Fewer heavy tasks in parallel in `mise run ci`:** it would cost time for every push. The load is legitimate and
  the tests must hold under it.

## 3. Proof (gate `gates/MR3.toml`)

- `structure`: each file differs from `origin/main` only by the vitest import gaining `vi`, one
  `vi.setConfig({ testTimeout: 60_000 })`, and comment lines, one of them naming a hang. No other line is added, changed
  or removed.
- `quota`: under a 10 % CPU quota, both files, one after the other, pass every test, with at least 34 tests.
  On `main`, 25 fail.
- `vitest`: the two files at rest, through `heavy.sh`.
- `inventory`, `simplify-report`.
