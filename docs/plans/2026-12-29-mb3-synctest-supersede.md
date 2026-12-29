# MB3 — TestNewerRequestSupersedes waits on synctest, not on a wall clock

Block MB3 (light, test only; filed on 2026-12-22 by MB1's specification review as an open point of
`docs/plans/2026-12-22-mb1-member-budget-test.md`). Gate: `gates/MB3.toml`.

## Need

`TestNewerRequestSupersedes` (`internal/invite/admission_test.go`, rule IV-3 of `docs/protocol/spec.md` §8.2.1: the
newer request of a device supersedes the one waiting for the admission lock) has to observe the moment when one, then
two requests of Bob wait for the lock Carol holds. It observes it by polling `invite.DecisionsWaiting` every
millisecond under a 10 s `time.Now()` deadline (`waitFor`). The deadline is a liveness bound on a wall clock: a loaded
CI runner that takes more than 10 s to schedule two goroutines fails the test without any defect in the host, and the
poll costs up to 10 000 wake-ups for nothing. TB1 (`docs/plans/2026-12-22-tb1-clock-bounds.md`) lists the site in the
ledger of undeclared bounds (`testdata/clock-bounds-legacy.json`: `internal/invite/admission_test.go`, liveness,
`deadline`, `10 * time.Second`, block TB1c); MB1's review decided to retire it rather than declare it
(`docs/plans/2026-12-22-mb1-member-budget-test.md`, « Open points »).

## Cause, with evidence

The test predates `testing/synctest` in this package. The census of clock sites (`python3 -I scripts/clock_bounds.py
--census`, 2026-12-29) gives for `admission_test.go` exactly two sites in this test: line 257, class `liveness`, kind
`deadline`, `10 * time.Second`; line 261, class `interval`, kind `poll-interval`, `time.Millisecond`. Both exist only
to wait for « n requests wait for the lock ». `TestMB1_1SupersededAskNotCharged` (`internal/invite/mb1_test.go`, MB1,
2026-12-22) waits for the same state on the same seam with `synctest.Wait()`, which « blocks until every goroutine
within the current bubble, other than the current goroutine, is durably blocked » (`go doc testing/synctest.Wait`, Go
1.27.5): when Carol's signature blocks on `release` and Bob's requests block on the admission lock, every goroutine of
the bubble is durably blocked and `Wait` returns, with no clock and no poll. The key fact is that the admission lock is
a channel, not a mutex: `Host.deciding chan struct{}` (`internal/invite/flow.go`, made in `NewHost`, so inside the
bubble), on which a request blocks in a `select` with the bubble's `ctx.Done()`; a `sync.Mutex` would not be durably
blocking and `Wait` would never return. `h.waiting` is counted under `h.mu` before that `select`, so after `Wait` the
count is exact on every schedule. The Redeem path starts no timer and uses no network, and the test's fake `p.clock`
never advances. The host and `serveRaw` already run in a bubble in `TestMB1_1` and `TestAskEndsWithWindow` (and
`TestMB1_2` through `askV2`), so no production line changes.

## Fix

[done] Wrap the body of `TestNewerRequestSupersedes` in `synctest.Test(t, func(t *testing.T) { … })` and replace each
`waitFor(n)` by `synctest.Wait()` followed by an exact check `invite.DecisionsWaiting(p.host) == n` (fatal
otherwise: a count that is wrong once the bubble is quiescent is a defect, not a delay). `waitFor`, its deadline and
its poll go away. Carol is released on every exit of the test (`sync.OnceFunc`, deferred): a failed check must not
leave her goroutine blocked, which would end the bubble in a deadlock panic and stop the package's other tests. The
assertions on Carol, the older request (no answer), the newer one (Bob's Welcome) and Bob's single signature stay as
they are, and the gate proves they still test IV-3: MB1's mutants F1 (a waiting request is not superseded) and F3 (the
token kept) must be killed by this test alone (`internal/invite/mb3.mutants.toml`, `scripts/go_mutants.py`). The ledger of undeclared bounds is rewritten with
`python3 -I scripts/clock_lint.py --write-ledger`, which drops the retired `deadline` entry of `admission_test.go`
(the ledger only shrinks; TB1 « The lint »). Expected: the test passes 50 runs out of 50 under `-race` in a bubble
(today, outside a bubble, 50 runs are a 3 s package run, 4 s for the whole command; 2026-12-29).

### Rejected alternatives

- **Declaring the 10 s bound in `testdata/clock-bounds.json`** (TB1's path for a true liveness bound): the bound is
  not a property of the host (nothing in it takes time); it only papers over the lack of a quiescence signal that
  `synctest.Wait` gives exactly. Declaring it would keep a flake-by-load in the suite.
- **A larger deadline or a finer poll**: a delay is not a fix (rule « jamais de rustine », CLAUDE.md).
- **A production hook signalling « a request waits »**: a seam exists already (`synctest.Wait`); MB1 rejected the
  same hook for the same reason.

## Sources

- `go doc testing/synctest.Test`, `go doc testing/synctest.Wait` (Go 1.27.5, this toolchain): `Test` runs `f` in a
  bubble and fails the test on a deadlock; `Wait` returns when every other goroutine of the bubble is durably blocked.
- Go blog, « Testing concurrent code with testing/synctest » (https://go.dev/blog/synctest): durable blocking,
  the fake clock of the bubble, replacing polling and sleeps; it predates the stable API (it still asks for
  `GOEXPERIMENT=synctest`), `go doc` is the reference.
- `docs/plans/2026-12-22-mb1-member-budget-test.md`, « Rejected alternatives » and « Open points » (MB3 filed).
- `docs/plans/2026-12-22-tb1-clock-bounds.md`, « The lint » (the ledger only shrinks; `--write-ledger`).
