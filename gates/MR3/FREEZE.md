# MR3 — freeze notes

Measured on main 79b982b1 (the ES1 files are unchanged since 66085d6f), machine otherwise idle.

## At rest (whole writeAt.test.ts, heavy.sh)

| Test | Per seed |
|---|---|
| ES1-P1 | 307–530 ms |
| ES1-P2 | 731–810 ms |
| ES1-P4 | 233–262 ms |
| ES1-P5 | 675–739 ms |

The two files take about 2 s together.

## Under a 10 % CPU quota (systemd-run --user --scope -p CPUQuota=10% -p MemoryMax=4G)

- Both files, run in parallel (the log is kept in the integrator's archive, `2026-12-19/mr3-quota-main.log`):
  - 25 of 34 tests fail, every one on « Test timed out in 5000ms » and none on an assertion;
  - slowest tests: ES1-P5 at 35.9 s, ES1-P2 at 31.5 s, ES1-P1 at 20.2 s, ES1-P4 at 12.3 s, ES1-H at 7.7 s;
  - ES1-M passes at 1.2–2.9 s.
- The gate's `quota` command (files one after the other, JSON report): 9 passed and 25 failed. The whole gate check
  took 575 s.

## Margins

- **60 s per test:**
  - about 75× the slowest seed at rest (0.81 s);
  - 1.7× the slowest test under the 10 % quota (35.9 s, itself measured with the two files sharing the quota);
  - the CI load that failed the push slowed the full Vitest suite 1.7× (516 s against about 307 s).
- **`quota` cap of 900 s:** 1.6× the 575 s measured on main. After the fix, no test stops at 5 s and each runs to
  its end, so the time should be about the same. It is re-measured on the candidate before the gate.
- **Caps (rule G-1):** 20 + 900 + 20 + 300 + 60 + 20 = 1 320 s ≤ 1 800 s.

## Red for the right reason (main)

- `structure`: neither file has the timeout, nor its import or comment.
- `quota`: 25 of 34 fail on the 5 s timeout.
- `vitest`: green (the fix keeps the tests green at rest).
- `simplify-report`: absent.
