# FM1c-4a: review and simplification of the whole diff

Reviewer: a blind Opus session (high effort, security) that wrote neither the rules nor the code; findings decided and checked by
the integrating session. The code was written by a Sonnet session from a prototype of the specification's author.

Rules first: two blind security reviews of the specification (REJECT for one must-fix, then ACCEPT), all findings applied before
any product code. Then the code: ACCEPT with two should-fix, both in tests.

## Applied

- **One judge for an op and a decision:** `adminAt` and `suspendedAt` call the functions the queries use; no second version.
- `view.past` is the one union of a frontier and its ancestors; `otherAdminSeenBy` had its own copy.
- `standing` lives in `fold.go`, beside the sweep that produces it; `decided` replaces `base` instead of standing beside it.
- Suspensions and resumptions are read in one pass from the end; the older form was quadratic on a hostile list.
- **S1:** a tenth vector: an administrator who renames themselves is then demoted (mutant G24, killed by the shared corpus alone).
- **S2:** the caller's templates are not written by a batch, and a question leaves the stored fold as it was (G25, G26).
- **N1:** the last line of `lastLive` cannot be reached, and says so.
- The speed criterion has the machine to itself: a neighbour had more than doubled a duration, same code.

## Set aside

- `integrateV3` on `view.past`: its bit sets have another length; it would panic.
- `IssueBatch` with `slices.Clone`, an allocation in `lastLive`, merging `adminAt` into the function it calls, copying `Seen` in
  `CutsOn`: one line less each, for a cost or a less readable fold.
- The older defect found on the way, an administrator who left and comes back through a second key: filed as TR2.

## mutation protocol/trust

Measured at 94.84 % (349 killed, 19 lived) before `TestCappedPrevNamesOldHeadOnSubject`, which kills one more, 30 times of 30:
95.1 % expected, a margin of one mutant. No survivor is in `authority.go`, nor on a line this block adds.

- No input tells them apart: `fold.go:101` (equal ranks mean the same key), `fold.go:432` and `:525` (position 0 is the genesis,
  never a suspension), `list.go:414` (ranks differ), `listv3.go:150` twice (an op is never equal to another; a skeleton is never
  empty), `op.go:335`, `attestv2.go:67`, `opv3.go:121` (the following read refuses the same input).
- Same verdict: `op.go:294` (the over-long field is refused later).
- Same result, more or less work: `fold.go:542`, `list.go:483`, `list.go:721` and `:731` twice each (an index read only once an
  error set it).
- Observable only in a corner, not tested: `list.go:174` (the order in which waiting ops enter, and near the bound of 1,024 which
  ones), `list.go:733` (two checks with the same index, the context ending between them: `LoadError.Err` differs).
- Not covered on a line this block adds: the last `return -1` of `lastLive`, unreachable. Timed out: `fold.go:224`, two endless loops.

`protocol/cmd/vectors`: 100 % (418 killed).

## Verified

- Old and new fold on 30,000 random lists, hostile ones included: same members, ranks, verdicts and sweep counts. Hostile lists of
  1,024 ops fold up to 16 times faster; a list without suspension costs the same.
- The queries against a naive reference on 6,000 dense lists; hostile histories of three reviews replayed: no new decision of a
  removed administrator stood, no honest one fell, but for the two limits stated in the note and TR2.
- Race detector clean with readers, issuers and a source that queries the list. 26 code mutants of 26 caught.
