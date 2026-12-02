# E2E3i — /simplify review

Reviewer: Opus (integrator session), 2026-12-02

Scope: `internal/transport/p2p/dial_test.go`, `TestOB6CadenceIsForgottenWhenThePeerSettles` (b's Admit and the
revocation before the Drop).

## Applied

- b's Admit refuses a once `revoked` is set, set just before `b.Drop(a.Local())`, the same shape as
  `TestWantStopsAndDrop`; a comment names Node.Drop's documented contract.

## Set aside

- The diagnosis's debug instrumentation (DbgReset/DbgDump): diagnosis only, not kept.
- A deterministic red through a new hook holding b's dial until after the Drop: the three scripted attempts went
  green (a saw the old connection close first); the stress proof (16 of 300 before, 0 of 900 after) stands, and a hook
  for it belongs to DROP1 if that window proves real.

## Verified

- 100 runs at GOMAXPROCS=1 under -race green in the worktree (16 of 300 failed before); gofmt clean.
