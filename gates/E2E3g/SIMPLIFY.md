# E2E3g /simplify

Reviewer: Opus (code review 2026-12-03), findings applied

## Applied

- `emptied` and `check` merged into one `decide(rel, held)`: one `diskHash`, one call site (`flush`), the hold folded in
  (WR-1, WR-2). `refresh` no longer decides: it marks fresh files dirty and arms the timer (WR-3), which removes the
  start-up special case that 4d24275 added.
- `onExternal` is now called by `flush` after `decide` returns (p.mu released), so `decide` has no callback parameter.
- Hooks: one unexported `watchHooks` field on `Project` with nil-safe methods; no export_test.go, no build tags; the
  `decided` hook sits after the single read, under `p.mu`, never in `diskHash`.
- Tests: one `probe` carrying a single ordered event stream (watching, decided, flushed, reported) and one gate
  mechanism (`block(when)`) replace the per-test timers; `expectNothing` is gone, an absence is read off the events that
  lead to a later signal. `expect` owns the only timer, a ceiling fixed once per call (a first version re-armed it on every
  event and never fired while a held file kept flushing: found by the `HoldForever` mutant, fixed).
- Opus review findings, applied: the first rewrite weakened two WR-4 checks. `TestProjectionIgnoresOwnWrites` and
  `TestWatchFollowsTheTree` now wait for a settled flush (or a decision that read the own write) and assert no report and
  the hash read; their final report is asserted to come from a read of the outside content. `TestDeletedFileNotified`
  asserts nothing is reported when the file comes back with the content Inkwell wrote. `settle` fails on any report.
  `got` renamed `pr` in `tree_test.go`.

## Set aside

- A stable read (size and mtime before and after), and settling on close-write: FW1, not chosen here (plan).
- A generic `expect[T]`: the gate's `no-wall-clock` pattern looks for `func expect(`; one `event` struct does the job.
- Sorting `checked`/`reported` in the hook: `flush` already iterates sorted keys.

## Verified

- Red first: with the hooks wired into the old `emptied`/`check` and `flush`, `TestWatchDecidesOnOneRead/startup` failed
  for the right reason in 0.24 s: « recorded "e3b0c442..." (empty) as reported, but the decision read "579a2059...": it
  decided on a second read ». The other tests failed only for the start-up flush that the old code does not have.
- Green after the fix: `go test -race ./internal/project/` ok in 96-104 s; `go-named` (-count=10 -cpu 1,2,4 -race) exit 0
  with at least 30 passes of each named test; code mutants: TwoReads, NoHold, HoldForever, NoStartupCheck, NoDedupe,
  GoneSticky all killed by their own rule's test; consumers (app, bridge, language, cmd/inkwell) ok; golangci-lint 0 issues;
  no-wall-clock script exits 0.
- go-stress (-count=100 -cpu 1,2,4 -race, `TestExternalEditNotified`): ok in 247 s.
- Review mutants (outside the frozen catalogue of six), run on the fixed tests: `OwnWrites`
  (`news := current != p.notified[rel]`) killed by TestWatchFollowsTheTree, TestProjectionIgnoresOwnWrites and
  TestDeletedFileNotified; `BackIsNews` (a file back with the same content is news) killed by TestDeletedFileNotified.
  Both survived the first rewrite.
