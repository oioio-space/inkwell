# FM1b-4f3b — /simplify

Reviewer: Claude Opus 5.5 (integrator), four angles (reuse, simplification, efficiency, altitude) on the block's code
diff (internal/app/files.go, its tests and the re-pointed mutant catalogues, about 1 060 diff lines).

## Applied

- [done] Altitude, checked: the four parallel maps (`written`, `held`, `unsafe`, `outdated`) and `placed` are gone;
  one `marks map[string]pathMark`, one due predicate `dueAtLocked` for `pump` (through `dueLocked`) and `materialize`,
  one pure `pathStateOf`, one mark step. This removes the root cause of D1 and D2: a belief about the disk that only
  a tree change could revoke, kept in maps parallel to each other.
- [done] Altitude: `SetAside` deleted any mark of the path, whatever its state, where BN-8 releases only a held or
  written one. It now releases those two and leaves an unsafe path unsafe (the folder refused, not the file) and an
  outdated one to the next tree. The anchored line of fm1b2b A4 and fm1b2d-undo UB4 is unchanged.
- [done] Simplification: the zero state is named `pathNone` (« no mark, never stored »), returned by `pathStateOf`
  instead of a bare 0.
- [done] Simplification: `materialize` decides once with a `switch` on the state; the non-state errors (the rotten
  blob mapped to `blob.ErrCorrupt`) are handled in their case, and every marked try is collected after it.
- [done] Efficiency: `got` is sized to the due paths; `pump` tests the refused and in-flight maps before
  `dueLocked`, which scans a version's paths.
- [done] Simplification: the « marked already » case of the mark step says it only fires when two tries of one
  version overlap.

- [done] Code review round 1 (Codex, major): `BlobState` read the disk outside `f.mu`, then released the mark it
  found, so a mark set by a concurrent `materialize` during the read (a fresh copy written) was deleted and the copy
  written again without a release (`WrittenOncePerPath`). Root cause: a decision on a disk snapshot applied to a mark
  that postdates it. Fix, compare-and-delete with a version: `pathMark.seq` from the monotonic `Files.marked`, the
  mark judged is taken under `f.mu` before the read, and only that exact mark (seq included, so no ABA) is released.
  Red first: `TestBlobStateReadDoesNotReleaseALaterMark` (written and held subtests, 2 writes instead of 1), through
  the tests-only seam `onRead`, modelled on `onPump`.

## Set aside

- [obsolete: frozen anchor, not a regression] Efficiency: `slices.Contains(f.wanted[v], t.rel)` in the mark step is
  linear per path (quadratic for many copies of one blob); a binary search on the sorted list would be logarithmic.
  The line is the anchor of the `markstale` mutant, the cost was the same before this block, and a version usually
  has one or a few paths.
- [obsolete: frozen anchor] Simplification: `dueAtLocked` could drop its version argument, since a mark's version
  is always the tree's. Its `return !marked || m.v != v` line is the anchor of fm1b2b A3, and the check is free.
- [obsolete: measured cheap] Efficiency: steady state scans every path's mark at each wake-up (about 10 000 lookups
  under the lock, under a millisecond). A per-version counter would be a second source of truth, which this block
  removes.
- [obsolete: keeps the measured write isolated] Altitude: `filesPeer.unmark` (files_test.go) deletes a mark instead
  of going through a `BlobState` read. `TestMaterializeStreams` samples the heap of one write it makes itself, and
  `TestMaterializeRefusesARottenBlob` checks one refused write; a `BlobState` read would poke the loop into a
  concurrent write. The helper does exactly the read's release. The read path is proved by FM1b4f3b-2 and the rapid
  machine.
- [obsolete: rapid.T has no TempDir] Reuse: `newPathMachine` repeats `newArrival`'s construction, and `writesBy` the
  body of `countWrites`. Sharing them means widening the fm1b2b helpers from `*testing.T` to an interface, a
  refactor of other blocks' tests for about 40 test lines.
- [obsolete: cosmetic] `marksOf` and `unmark` live in two test files.

## Verified

- Criteria of the frozen gate `gates/FM1b-4f3b2.toml`, rerun after the edits with its exact commands: structure,
  go-named (5 new tests, 16 guards and subtests, `-race`, 24 s), go-mutants (8 of 8 killed, 53 s), old-mutants (35
  earlier mutants on files.go still killed, UB4 included, 61 s), old-anchors (602 anchors, 11 moved and replayed).
  After the race fix: go-named 21 s (rapid machine 13.7 s at 300 checks), go-mutants 8 killed, old-mutants 35 killed,
  old-anchors and go-suite (5 packages, 122 s) green.
- Implementation run: spec, go-suite (5 packages, 125 s), pregate green. The rapid machine `TestOnePathStateMachine`
  takes 11.9 s at 300 checks with `-race`, under the 90 s split threshold.
- Red first, on the old code: D1 « gone » (1 write, want 2), D2 (1 write, want 2), D4 (4 calls on the written path,
  want 1), the rapid machine (a written path absent at quiescence). The « visible » subtest passed already, as
  planned: adoption worked before, the release did not.
- `pathMark`, D1 and D2: one map, both defects closed and named by their tests.
