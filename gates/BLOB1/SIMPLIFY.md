# /simplify — BLOB1

Diff: main..worktree BLOB1 (internal/blob/service.go, internal/blob/service_limits_test.go, internal/blob/rig_test.go,
scripts/netsim/mutants.toml, gates/BLOB1.toml, gates/BLOB1/*). Reviewer: Opus (the implementing session), plus
the cross-family review in gates/BLOB1/REVIEW.md.

## Applied
- Reuse: the two tests that wrap the server's lane built a `peer` by hand, repeating `join` line for line. That code
  is now `netOf.joinVia(id, so, o, wrap)`, and `join` calls it with no wrap.
- Altitude: `serve` both computed and sent the reply. It is split into `answer` (pure: request → reply, logs a store
  error) and `serveSlot` (slot life cycle: mark sending, send, hand over or release). The slot accounting now lives
  in one function instead of in a closure inside `handle`.
- Clarity: the empty `case errors.Is(err, ErrNotFound), errors.Is(err, ErrCorrupt):` of `answer` says why it is
  empty (missing, nothing to log).
- Allocation: a peer that is only ever answered Busy creates no `load`. The entry is created only when a slot is
  taken, and it is deleted when the last slot is released.

## Rejected (with the reason)
- One counter instead of `sending` plus `len(next)`: the bound "one successor per sending slot" needs both, because
  a successor must not attach to a slot that only reads. MG3 and TestSlotAccountingSurvivesReleases prove it.
- `slices.Delete(l.next, 0, 1)` instead of `l.next[1:]`: the queue holds at most 2 values (`len(next) ≤ sending ≤
  2`), so re-slicing retains at most 2 `Want` values and nothing grows. Same behaviour, no gain.
- A shared `ask` helper for the four limit tests: each one asks differently (fixed hash, offsets, one at a time
  with a `synctest.Wait`). A common signature would hide what each test does.

## mutation internal/blob
Gremlins v0.6.0 on internal/blob (4 workers, coefficient 10, memcap), first measurement 2026-11-29: 2 min 41 s, 303
killed, 40 lived, 4 timed out, 88.3 %. internal/blob is not a protocol/* package, so the gate criterion `mutation`
covers the code of this block. Survivors in that code:
- `l.sending--` → `++` and `l.slots == 0` → `!=`: real gaps, now killed by TestSlotAccountingSurvivesReleases
  (mutants MG3 and MG4, criterion `mutants`).
- `v.busy++` / `v.busy--` (Busy accounting in `handle`): this block leaves that code alone. The test gap is
  real: no test sends more than `maxBusyReplies` Busy replies. That code also departs from spec §8.1 (« au plus 32
  BUSY par pair et par minute »): the code bounds Busy replies being sent at once, for all peers together, not per
  peer and per minute. Residual → BLOB2 (to be filed in PROGRESS.md by the integrator).
- Outside the block's lines (gc.go, partial.go, store.go, the rest of service.go): existing survivors, unchanged by
  this diff.

## Cross-family review (gates/BLOB1/REVIEW.md, deepseek-v4-pro, 0.0095 USD)
No major finding and nothing to apply. Its minor notes:
- Note 1 (`l.next` growth): the slice is bounded at 2, as covered under « Rejected ».
- Notes 2 and 3: unchanged by this diff.
- The global Busy cap: the same residual as below, → BLOB2.

The review says the code meets the total `max(8, 2 × n)` of §10.6. It does not: `MaxServing` is a fixed 8 (pre-existing).
With more than 4 active peers that each keep 2 slots busy, a fifth peer gets only Busy. The hand-off does not create
this: before it, a pipelined Want also came back right after its reply and took the freed slot. But the hand-off
makes it deterministic. Residual → BLOB2 (total `max(8, 2n)` over the active peers, with the Busy rate per peer and
per minute).

## Checked
- Invariants: Go still carries opaque bytes. No libp2p import. Every counter is under `v.mu`.
- Bounds: reads in progress ≤ slots (unchanged), waiting requests ≤ 2 per peer, then Busy, then silence.
- Tests: `go test -race -count=3 ./internal/blob/` and the consumers are green (see the dry-run of gates/BLOB1.toml).
  `golangci-lint run ./internal/blob/...` reports 0 issues.
