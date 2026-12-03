# GG1 /simplify review

Reviewer: Opus (integrator session, 2026-12-03)

Diff: `scripts/gate-guard.py` (one condition in `inspect`, one self-test function and its call).

## Applied

- One expression decides the timeout maps: an empty pair for a `.md` file, so the existing loop runs unchanged and
  every other rule of `inspect` (dependency, baseline, machinery, skips) still sees Markdown.
- The self-test cases build their inputs inline and share one `timed` predicate that asserts a finding starting with
  « timeout », so a gate `.toml` flagged by `gate_toml` alone cannot pass GG-3.

## Set aside

- An allowlist of « files that can set a timeout »: it would silently miss extensionless scripts, `.tla`, `.cfg` or
  `.json` bounds (plan GG-3).
- Rewriting the PROGRESS.md prose so it never quotes a timeout: it treats every future line, not the cause.
- Removing the old Markdown overrides of `gates/guard-overrides.json`: each is bound to exact contents and can never
  match again; removing them is churn without effect.

## Verified

- `python3 scripts/gate-guard.py --self-test`: pass; the same file without the `.md` condition fails on « GG-1 prose »
  (red first, checked in the worktree).
- The gate GG1 (cases, self-test, replay of the 12 PROGRESS.md commits, test-py, inventory) is run by the integrator.
