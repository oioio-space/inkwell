# Diff: working tree of the SC1 worktree (on `33fcbc8`, the gate's freeze)

Reviewer: Opus 5.5 (block session), `/simplify` checklist (reuse, simplification, efficiency, altitude) and the
skills go-style-guide and use-modern-go on `internal/sidecar/mainthread_linux_test.go` (new),
`internal/sidecar/death_linux_test.go`, `internal/sidecar/launcher_policy_linux_test.go`. Light tier (test harness).
Plan and gate reviewed blind by Opus before the freeze (8 points; applied: the mutant criterion, the guard in the death
test, the rule anchored on the init's comment and the confinement comment, test:ci's flags, the invariant's cap).

## Applied

- Simplification: `holdMainThread` (a 10000-probe loop run by one test, failing when m0 sat in netpoll) is replaced by
  one documented runtime guarantee, `runtime.LockOSThread` in an init; no test has to wait for m0 any more.
- Altitude: the rule lives once, in the file that holds m0 (`mainthread_linux_test.go`), and the two tests that relied
  on it say so in one line each, instead of a helper the next thread-killing test could forget to call.
- The death test fails, rather than passing silently, if its `runOnce` ever runs on m0.

## Set aside

- A first invariant test with bursts under `GOMAXPROCS(1)`: in one process it detected the missing lock 1 run in 20,
  because a probe that reaches m0 parks it for good and m0 often sits in netpoll; the probe loop, run in fresh
  processes, detects it 10 of 10, so the gate's mutant criterion runs one process per attempt.
- Checking in `TestMain` that the main goroutine is on m0: `helper_test.go` builds on every platform, and the init
  already runs on m0 by the runtime's contract.

## Verified

- `rule`, `invariant` (20 of 20), `mutant` (the test without the lock fails in fresh processes, 10 of 10 measured),
  `go vet`, gofmt: green in the worktree.
- The whole package and the flaky test three times over: criteria `package` and `flake` of the gate run.
