# RDV2 — /simplify and code review

Reviewer: blind Orca worker (Claude Opus, effort medium), report at the review
directory's report.md, repeated below; Verdict: ACCEPT, three nits (F1-F3), no
blocking or should finding, no §8.4.4 violation.

## Applied

- F1 (packaging): `internal/invite/rdv2.mutants.toml` was untracked and invisible
  to the diff; it is added in the implementation commit (byte-identical to the
  draft `docs/plans/drafts/rdv2/go-mutants.toml`, as the reviewer checked).
- F3 (documentation): `docs/adr/0043-foreign-project.md:59` cited `CodeError` as
  existing; the sentence now says it played that role until RDV2 removed it.

## Set aside

- F2 (API semantics): a write past `closeGrace` now matches
  `context.DeadlineExceeded` through the kept sentinel chain. No code change: the
  plan asks for the sentinel to survive, no current caller branches on it
  (`abortFor` returns 0 for `ErrRendezvous`; `finish` only tests `ErrWrongCode`),
  and dropping it would hide a real timeout class. Noted for future callers.
- `int(ce.Code)` under `%d` is redundant but is frozen mutant E3's anchor; the
  reviewer agrees it should stay.

## Verified

- The diff's non-test hunks each apply exactly once on the base; `invite.json`
  has 135 cases, the 13 nameplate cases with the drafted ids and verdicts; the
  bound recomputed from `pgp-words.txt` is 30.
- §8.4.4: every new ErrMalformed text is a constant plus `maxNameplateLen` (a
  client-written number); the remaining `%s`/`%v` sites only ever carry known
  phases or gospake2's constant texts; the cause is dropped from the chain but
  for the two context sentinels.
- All 24 mutants are plausible, ids match the gate's table, no anchor orphaned.

## Rounds 2-3 (the test rewrite, gate RDV2r)

The clock-lint rewrite of the frozen tests went back to the same reviewer: round 2 REJECT (F4 the contexts ended
before the dial, F5 RDV2-5 passed on a hung server, F6 gofmt, F7-F9 nits), round 3 ACCEPT after the fixes, each
verified by a defect probe. F10 and F11 (a displaced comment, Deadline announced early) were applied after the
verdict. Details: gates/RDV2r/REVIEW.md and the reviewer's report.
