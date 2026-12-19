# MR3 — review of the plan and gate before the freeze (Codex)

## Round 1 (REJECT), each finding taken

- major — `structure` compared sorted counts (`expect(`, `numRuns`), so an assertion could move or change unseen.
  Taken: it now diffs each file with origin/main and allows only the vitest import gaining `vi`, one
  `vi.setConfig({ testTimeout: 60_000 })` and comment lines.
- major — `quota` had no per-test bound and no justified margin. Taken: the per-test bound is the 60 s timeout
  itself, the 900 s cap is 1.6× the 575 s measured on main, and FREEZE.md records both.
- minor — 60 s not justified from the measures. Taken: 75× the slowest seed at rest, 1.7× the slowest test under the
  10 % quota (plan §2, FREEZE.md).
- minor — the evidence was not in the dossier. Taken: FREEZE.md holds the numbers. The raw log stays in the
  integrator's archive, since raw logs are not versioned here.

## Round 2 (ACCEPT)

The cause is accepted. The 60 s timeout is accepted as a hang guard, not a raised deadline: ES1 makes no timing
claim, and runs and assertions are unchanged. The `structure` diff check and the `quota` criterion are accepted.
