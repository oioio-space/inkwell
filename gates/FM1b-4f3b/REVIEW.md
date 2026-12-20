# FM1b-4f3b — cross-family reviews

## Specification

Family: OpenAI Codex (effort high, read-only), two rounds, on the plan, spec §4.10.2 BN-8/BN-10, the BlobArrival
model and this gate, before the freeze
Verdict: ACCEPT (round 2)

### Round 1 — REJECT (3 major, 4 minor)

| # | Finding | Taken as |
|---|---------|----------|
| 1 | BN-8 merged « her held file gone » and « node bytes given back » without saying how the second is read | two rows: held read absent → vérifié, the copy is due; held read visible (the node's exact bytes) → adopted, nothing written; « lu » is the `BlobState` read after a store notice |
| 2 | The unsafe and outdated rules lived only in the plan | spec: a read never releases an `unsafe-folder` path (until a tree or a restart); any new tree clears an `ErrBlobMoved` mark |
| 3 | The model released only a done path read absent; « Prendre la leur » implicit | `ReleaseHeld` (`HeldGoneReleased`, `HeldVisibleReleased`), `GiveBack`, liveness `HeldReleasedOnRead` in `BlobArrivalRemove.cfg`, mutants `HeldGoneKeepsHeld` and `HeldVisibleKeepsHeld`; « Prendre la leur » is the existing `TakeTheirs`, named in the README's BN-8 → action table |
| 4 | `RemoveOutside`'s exclusions were not in the spec | BN-10 scopes the rewrite to Inkwell's copy and a held path whose file is gone; deleting her own claimed file, an unjudged edit or an undo-pending file is her choice |
| 5 | `dueAt` only had to be called twice anywhere | structure parses function bodies: one due predicate, called from both `pump` and `materialize` |
| 6 | The rapid machine's quiescence exempted unread removals | it reads `BlobState` for every tree path first, then asserts with no exemption; structure checks a read after `rt.Repeat` |
| 7 | The rapid cap was unmeasured | stand-in `TestAskAnswerModel` with `-race`: 3.9 s at 100 checks, 4.8 s at 300; the real time is reported at implementation, over 90 s splits the block |

### Round 2 — ACCEPT

Each of the seven checked resolved with its line; no new blocking finding. Added between the rounds: the Go mutant
`heldvisiblekept`, twin of `HeldVisibleKeepsHeld`, killed by FM1b4f3b-1's subtest « visible ».

## Code

Family: OpenAI Codex (effort high, read-only), two rounds, on the code after /simplify
Verdict: ACCEPT (round 2)

### Round 1 — REJECT (1 major)

| # | Finding | Taken as |
|---|---------|----------|
| 1 | `BlobState` reads the disk before `f.mu` and releases the mark it then finds: a mark set by a concurrent `materialize` during the read is deleted, and the copy is written again without a release (`WrittenOncePerPath`) | confirmed; compare-and-delete with a version: `pathMark.seq`, the mark judged is taken before the read and only it is released; red first `TestBlobStateReadDoesNotReleaseALaterMark` |

The reviewer's output stopped after this finding; round 2 covers the whole scope again (adoption, tests, catalogues).

### Round 2 — ACCEPT

Round 1's finding resolved, checked against the code (`files.go` BlobState snapshot and compare, ABA covered by
`seq`, announce-once on version and state only, no data race on the tests-only `onRead`). The whole scope covered
with no finding: BN-8 release rules, the one due predicate, adoption, the named tests and rapid machine, the
unchanged intent of the edited tests, the mutant catalogues.
