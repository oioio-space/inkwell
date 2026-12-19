# MR4 — /simplify

Reviewer: Claude Opus 5.5 (integrator), four angles on the block's diff (one test file, +45 −22).

## Applied

- [done] Altitude: the fix sits in the test, where the cause is. The product publishes only the latest sequence, and
  the transient preview of an external non-atomic save is a recorded decision (docs/autonomous-decisions.md), so no
  change to preview.go.
- [done] Simplification: the subtest body moves into `synctest.Test` as is. The debounce, the burst and the three
  assertions keep their values, so the diff stays a re-indent plus the write call.

## Set aside

- [obsolete: the helper models an external editor's save, not Inkwell's own write] Reuse: `store.Write`
  (internal/store/atomic.go, COH1a3: one owner for Inkwell's atomic writes) instead of `writeAtomically`. The test
  could open an `os.Root` on the project and call it, but coupling it to Inkwell's writer (O_EXCL, fsync) would
  test the wrong actor, and the frozen `structure`
  criterion names the editor-style temp-and-rename on purpose.
- [obsolete: nothing measured] Efficiency: the bubble adds no wall time. A run takes 2.2 s at rest, as before; fake
  time stays still during a 1.1 s real compile.

- → PVC1 Side finding of the diagnosis, out of this block: a failed compile reports `PageCount` from the cached run
  even when that cache holds older sources (`!run.reuse`). Filed as PVC1 in PROGRESS.md; the plan first named it
  PV1, an id already taken by project encryption.
- [done] Reuse within the test: `writeAtomically` is the only writer of main.typ in PRV-11 (temporary file, then
  `os.Rename`), used five times in the burst.

## Verified

- `structure`, `stalled` (3 of 3, markers 1–5 in order), `go-test` (internal/app, -race), `inventory`: green.
- gofmt, go vet, golangci-lint on internal/app: clean. `mise run pregate`: green.
