# MB3 — /simplify

Diff reviewed: `internal/invite/admission_test.go` (TestNewerRequestSupersedes, 58 lines changed) and
`testdata/clock-bounds-legacy.json` (one entry removed by `--write-ledger`). No production line changes.

## Applied

- Reuse: the conversion follows `TestMB1_1SupersededAskNotCharged` (same package, same seam): `synctest.Test` around
  the body, `synctest.Wait()` where a state must be observed, the inner `t` for `t.Context()` (a bubble channel).
- Simplification: the `holding` channel (Carol signalling « I hold the lock ») is gone — the first `synctest.Wait()`
  observes it; `waitFor` (deadline + poll) became `waiting(n)`: one `Wait` and one exact fatal check, called twice.
- Robustness (review S3) [done]: `free := sync.OnceFunc(func() { close(release) })`, deferred and called where the test
  released Carol, so a failed check never leaves a blocked goroutine behind (a bubble that ends with one panics and
  stops the package's other tests).

## Set aside

- Inlining `waiting(n)` twice (the plan's wording): the helper is shorter and the gate's shape check accepts both forms.
- Applying the same `sync.OnceFunc` release to `TestMB1_1` (review S3 notes the same weakness there): out of MB3's
  scope (its gate names this test only); filed as block MB4 in `PROGRESS.md` (light, test).
- Any production hook or a mutex-based lock: the admission lock is already a bubble channel (`Host.deciding`).

## Verified

- Criteria on the witness: named 2 s, repeat 50/50 in 4 s, structure, go-mutants (F1 and F3 killed, 1.5 s),
  clock-ledger (ledger byte-identical to `--write-ledger`, lint 0 problems), lint — all green; rehearsal 0 findings
  at the freeze.
- Blind reviewer: 300 runs under `-race` with `-cpu=1,2,8`; a wrong expectation fails with its own message and no
  deadlock panic.

Reviewer: integrator (Claude Fable 5.1) on the whole diff, with the blind Opus worker's round-2 findings, 2026-12-29
