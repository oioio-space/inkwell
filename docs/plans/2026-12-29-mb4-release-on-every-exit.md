# MB4 — the synctest tests of mb1_test.go release their held goroutine on every exit

Block MB4 (light, test only; filed on 2026-12-29 by MB3's code review, `gates/MB3/REVIEW.md`). Gate: `gates/MB4.toml`.

## Need

`internal/invite/mb1_test.go` has two `testing/synctest` tests that each hold a goroutine of the bubble on a channel
which only the test body closes:

- `TestMB1_1SupersededAskNotCharged`: Carol's signature blocks on `<-release` (line 69); `close(release)` is at line 85,
  after the fatal check `if n := invite.DecisionsWaiting(p.host); n != 4 { t.Fatalf(…) }` (lines 82-84). This check is
  what a defect of the host trips.
- `TestMB1_2StreamingWelcomeHoldsReservation`: the `heldReply` stream blocks on `<-r.release` (line 115);
  `close(held.release)` is at line 140, after the two checks of lines 135 and 138. Both are `t.Error` today, so the
  close runs; one of them turned into `t.Fatal`, or any new fatal check there, trips the same hazard. It is latent.

A failed fatal check leaves the test before the close: the held goroutine stays blocked, the bubble ends in a deadlock
panic, and the panic kills the test binary, so the package's later tests do not run and their results are lost.
MB3 fixed the same hazard in `TestNewerRequestSupersedes` (`internal/invite/admission_test.go:232-234`):
`free := sync.OnceFunc(func() { close(release) })`, `defer free()`, then `free()` where the close was.

The file has no other channel the test closes: `r.entered` is closed by the held goroutine itself, and `first` is
buffered.

## Cause, with evidence

The release is a statement in the body, not a deferred call: `t.Fatalf` ends the goroutine with `runtime.Goexit`, which
runs deferred calls and nothing else. Measured on the base (9c61f9f8, go1.27.5, 2026-12-29) with a throwaway copy of
the file outside the tree, the check of line 82 made to fail (`n != 4 {` → `n != -1 {`), through Go's build overlay: [MB4]

```text
./scripts/heavy.sh timeout -k 10 300 go test -count=1 -overlay <scratch>/base-fatal4.json \
  -run '^(TestMB1_1SupersededAskNotCharged|TestMB1_2StreamingWelcomeHoldsReservation)$' -v ./internal/invite/
    mb1_test.go:83: 4 requests wait for the admission lock, want the four
--- FAIL: TestMB1_1SupersededAskNotCharged (0.16s)
panic: deadlock: main bubble goroutine has exited but blocked goroutines remain [recovered, repanicked]
FAIL	github.com/oioio-space/inkwell/internal/invite	0.166s
```

`TestMB1_2` never ran. A `t.Fatal` inserted before `close(held.release)` gives the same panic in `TestMB1_2`. With the
deferred release, the failed check of `TestMB1_1` stays its own failure and `TestMB1_2` runs and passes. [MB4]

`go doc testing/synctest.Test` (Go 1.27.5): « Test waits for all goroutines in the bubble to exit before returning. If
the goroutines in the bubble become deadlocked, the test fails. » The measurement shows the failure is a panic of the
whole binary.

## Specification

- **MB4-1**: in `TestMB1_1SupersededAskNotCharged`, the release of Carol is one `sync.OnceFunc` closing `release`,
  deferred on the line after it is made, before any goroutine waits on the channel; `free()` replaces
  `close(release)`, at the same point of the schedule. [MB4]
- **MB4-2**: the same for `held.release` in `TestMB1_2StreamingWelcomeHoldsReservation`.
- **MB4-3**: a check that fails while a goroutine is held fails its test only: the test binary does not panic.
- **MB4-4**: the two tests prove what they proved. Nothing but the release changes: criterion `structure` undoes it
  (comments and blank lines dropped, each deferred release removed, the body's call turned back into `close()`) and
  requires the SHA-256 of `main`'s file under the same treatment, which also pins « at the same point of the schedule »
  (MB4-1, MB4-2). They pass under `-race` (`named`; `release` runs each 25 times with its check failing), and MB1's
  mutants F1-F5 (`internal/invite/mb1.mutants.toml`, unchanged) are each killed by their named test. [MB4]

### MB1's frozen criteria, and why no « r » gate

The change edits test code that gate MB1 froze. No criterion of `gates/MB1.toml` changes, and each still holds:
`named` and `repeat` (same test names, same claims, the text unchanged but for the release), `structure` (`synctest.Test`, `synctest.Wait`, no clock),
`go-mutants` (the anchors are in `flow.go` and `budget.go`; the kills are replayed by MB4), `plan`, `tests`. The gate
guard reads an edit of a test file that adds no skip, build constraint or timeout as no finding, and `mb1_test.go` is
not a dependency the gate guard tracks. An « r » gate supersedes a gate whose criteria change; MB3 changed a frozen test the
same way, under its own gate only. So MB4 is its own gate and `gates/MB1.toml` is untouched.

### Rejected alternatives

- **`t.Cleanup` instead of `defer`**: cleanups of a bubble's `T` do run inside the bubble, but the package's precedent
  (MB3) is `defer`, next to the channel it closes.
- **`t.Error` and `return` instead of `t.Fatalf`**: the return leaves before the close too; it changes nothing.
- **Only `TestMB1_1`**: `TestMB1_2` has the same shape (a test-owned channel closed after checks); leaving it would keep
  the trap for the next edit, for two lines.
- **A shared helper for the two sites and MB3's**: two lines of standard library per site; a helper would be longer
  than what it replaces.

## Mutants

The gate applies them through `go test -overlay`; the tree is never written.

Injected failed checks (criterion `release`; the test file itself is patched, so `scripts/go_mutants.py`, which takes
non-test files only, does not apply):

| Id | Anchor in `mb1_test.go` (found exactly once, on the base and after) | Replacement | Check that fails without MB4 |
| --- | --- | --- | --- |
| G1 | `n != 4 {` | `n != -1 {` | `release`: the binary panics (« deadlock ») |
| G2 | `\t\tif !ask(&answerLog{}) {` | a line `t.Fatal("MB4 injected check")`, then the anchor: after `<-held.entered`, so the stream is held (injected before that wait, `t.Context()` is sometimes cancelled before the write and nothing blocks) | `release`: the binary panics |

Removing either `defer free()` after the fix is the same state as the base for its site: `structure` names the site and
`release` sees the panic.

MB1's catalogue (criterion `go-mutants`, MB3's mechanics, `scripts/go_mutants.py`): F1, F2, F3 (anchors
`if ok && (!newest || ctx.Err() != nil) {`, `if !ok {…}`, `<-h.deciding`) killed by `TestMB1_1`; F4 (the charge of
`protocol/invite/budget.go`) by `TestMB1_2`; F5 (`Reserve(h.cfg.Now(), w.Total(), d.Sign)`) by both.

## Gate

`gates/MB4.toml`: `plan`, `named`, `go-mutants`, `lint` pass on the base and on the witness; `structure` (the deferred
`sync.OnceFunc` release at both sites, nothing else changed) and `release` (G1, G2, 25 runs each under `-race`) are red
on the base; `inventory`, `github`, `simplify-report` run after the candidate. No suite criterion: rule G-3 refuses one
over a hand-named package, nothing imports this external test package, and `github` runs the root module's suite on the
exact tree. No repeat of the passing path: its schedule and text are unchanged and MB1 proved it 50 runs out of 50. No
protocol code (no gremlins), no hot path (no benchstat), no interface, no new test file, no new timeout or clock bound
in a test. [MB4]

## Residuals

- [MB5] Other synctest tests of the package end in the same panic on a failed check, by another mechanism: a goroutine
  waits for the host on a context nothing cancels on exit. Measured: a `t.Fatal` before `tc.end(…)` in
  `TestAskEndReasonOnTheWire` (`internal/invite/pq1d2c4c_test.go`, `openAsk` uses `context.Background()`) panics the
  binary; the same injection in `TestAskEndsWithWindow`, whose request carries `t.Context()`, does not. Not this
  block's cause (no channel the test closes) nor its file.
- [MB5] This block's mechanism (a channel closed in the body, after a fatal check) exists outside the package.
  Measured: `TestShutdownWaitsBeforeClosing` (`cmd/inkwell/shutdown_test.go:18-35`), one of its checks made to fail,
  panics the `cmd/inkwell` binary. Candidates from a text search, not measured, some may be harmless:
  `cmd/inkwell/wc1_close_test.go:393`; `internal/blob/service_global_test.go:91`, `service_limits_test.go:259`,
  `service_test.go:927`; `internal/bridge/wc1_presence_test.go:69`; `internal/transport/p2p/close_scope_test.go:127, 250,
  323`, `hp1_lifecycle_test.go:170`, `inbound_test.go:632, 728, 1129`, `peerup_ack_test.go:725, 734`,
  `syncorder_test.go:408, 501`. MB5 starts with the census.

Not residuals: the waits of `mb1_test.go` that have no other arm (`<-held.entered`, `<-first`, `wg.Wait`) end in a
deadlock panic when the host never answers. That is MB1's stated design (comment of `TestMB1_2`: « fails at once as a
deadlock instead of hanging »), a deferred release cannot help there, and MB4 does not change it. [MB4]

## Sources

- `go doc testing/synctest.Test`, `go doc runtime.Goexit`, `go doc sync.OnceFunc` (Go 1.27.5, this toolchain).
- `docs/plans/2026-12-29-mb3-synctest-supersede.md`, « Fix » (the precedent); `gates/MB3/REVIEW.md` (MB4 filed).
- `docs/plans/2026-12-22-mb1-member-budget-test.md`, « Mutants the tests must kill ».
