# Diff: working tree of the E2E3a worktree (on `58f660a`, the gate's freeze)

Reviewer: Opus 5.5 (block session), `/simplify` checklist (reuse, simplification, efficiency, altitude) on
`.github/workflows/ci.yml` (the e2e trace step). Light tier (tooling). Plan and gate reviewed blind by Opus before the
freeze (4 points, all applied).

## Applied

- Reuse: Playwright's own `retain-on-failure` already keeps a failed attempt's trace when its retry passes (measured on
  1.64.1); the step only stops throwing it away, no reporter or trace mode added.
- Efficiency: only `trace.zip` and `error-context.md` are uploaded, not the screenshots passing tests write into
  `test-results/`, so a green run without a failed attempt uploads nothing.
- The artifact name carries the run attempt, so a re-run of a job keeps its own evidence beside the first one's.

## Set aside

- `!cancelled()` instead of `always()`: a job stopped at its 35-minute cap is exactly where a hang leaves its evidence.
- A longer retention than 7 days: the evidence is read when a flaky test appears, within days; 7 matches the other
  trace artifacts.

## Verified

- `workflow`, `lint-yaml`, `lint-actions`: green in the worktree.
- GitHub candidate run: `gates/E2E3a/GITHUB.md` and criterion `github` (an artifact if and only if a test was flaky).
