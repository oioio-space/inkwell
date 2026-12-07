# PQ1d2c1 — /simplify notes

Diff reviewed by Opus (2026-12-07): `protocol/trust/verifyall.go`, `List.LoadAll` and its helpers in `list.go`, the
three `verifyV3` call sites of `list.go`/`listv3.go` now `verifySig`, `internal/app/persist.go` (`buildList` →
`LoadAll`), and the tests and catalogue written by the Orca worker (Claude Sonnet).

## Checked

- **Verdict parity.** Any error, structural or of a signature, refuses the whole stored list (`buildList`), as
  `ApplyAll`'s joined error did; `LoadAll` reports the lowest index, the first error of the sequential loop, and empties
  the list. `ApplyAll` keeps going after an error where `LoadAll` stops: the verdict is the same, only the work differs.
- **No unverified op observed.** During `LoadAll` ops are integrated before their signatures are verified; the list
  has no observer (no channel, callback or subscription in `protocol/trust`), is new and held under its lock until the
  pool has judged every signature, and is reset on any failure.
- **Peer ingress untouched.** `Apply`, `ApplyAll` and `Sync` verify on arrival as before; `l.load` is nil outside
  `LoadAll`, so `verifySig` verifies at once there.
- **Cancellation.** A check not verified before `ctx` ends carries `ctx`'s error, never nil.

## Applied

- None beyond the worker's own: the code is the smallest that meets the gate (one pool, one seam `verifyOne`).

## Considered, not applied

- The ≈ 140 ms left on a 1024-op hybrid open are reading, decoding and folding, sequential and unchanged; the gate's
  criterion is met (144 ms vs 199 ms for today's classical open), so no further optimisation was made without a
  measured need (CLAUDE.md « Performance mesurée »).
