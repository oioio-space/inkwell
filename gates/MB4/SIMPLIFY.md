# MB4 — /simplify

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=medium`), blind, on `git diff HEAD` over the freeze
commit 62a2438a (`internal/invite/mb1_test.go`, 6 lines added, 2 removed); the four angles (reuse, simplification,
efficiency, altitude) reviewed in one pass, without subagents.

## Applied

Nothing [done]. The `structure` criterion pins the release form and the digest of the rest of the file (comments and blank
lines apart), so only the names and comments of the release lines could change, and none needs to: `free` is the name
of the precedent (`internal/invite/admission_test.go:233`), and each comment says why the call is deferred.

## Set aside

- N1 Reuse: a helper shared by the two sites and MB3's. It would replace two lines of standard library per site; the
  plan rejects it, and the pinned form excludes it.
- N2 Simplification: `defer close(release)` alone. The body must release at a fixed point of the schedule, and a second
  `close` panics; `sync.OnceFunc` is what allows both calls.
- N3 Altitude: put the release inside `heldReply` (a method with its `sync.Once`). One user, and the type is pinned by
  the digest.
- N4 Comment of `TestMB1_2` (« the held stream is released too »): shorter than the one of `TestMB1_1`, which gives the
  reason in full; clear enough beside `held`, not reworded.
- N5 Efficiency: nothing to gain; one closure per test.

## Verified

- `structure` criterion of `gates/MB4.toml`, verbatim: exit 0.
- `named` criterion, verbatim: both tests passed under `-race`, exit 0.
- `release` criterion, verbatim: G1 and G2 each `failed on its check 25 times, no panic, no race`, exit 0.
- `./scripts/heavy.sh timeout 600 go test -race ./internal/invite/`: `ok … 31.681s`, exit 0.
- `gofmt -l internal/invite`: no file; `./scripts/heavy.sh timeout 300 go vet ./internal/invite/`: no finding, exit 0.
