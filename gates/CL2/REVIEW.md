# CL2 — blind reviews

## Specification

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=high`), blind (brief and reports in the integrator's
scratch directory outside the repository), 2026-12-30. Reviewed: the plan
`docs/plans/2026-12-30-cl2-stale-heads-in-place.md`, the gate `gates/CL2.toml` with its `gates/CL2/FREEZE.md`, and the
test `frontend/src/editor/changeBefore.test.ts`, read against the tree and the library, not against the integrator's
conclusions. Two rounds.

The block proves a non-defect: on Automerge 3.5.0 the stale `before` of a raw in-place `changeAt` is real, but no
product path takes it, so the block changes no product code. The gate has no red criterion (the tool allows it; the
reviewer accepted it with CL2-0 and the variants standing in for the red). The decision is recorded in
`docs/autonomous-decisions.md` (2026-12-30, « CL2: a gate with no red criterion »).

- round 1 (REJECT: 3 must-fix, 5 should, 7 notes):
  - M1, « fixed in 3.6.0 » is false for the patches. 3.6.0 fixes the heads of `before`; the event's `patches` still
    delete and re-insert this device's earlier text. Fix: the plan's « Upstream » section and the objectif row say
    3.6.0 fixes `before` only, with the patches; ES2's real condition is CL2-1..4 and ES1-P* green, not met on 3.6.0.
  - M2, CL2-2, CL2-3 and CL2-4 compared only `[chained, brought]`, not the patches, so an in-place write stayed green.
    Fix: CL2-0..4 pin the patches through a `compact` helper.
  - M3, the `fileWins` case of CL2-2 never reached the corrective write (a `throw` there stayed green). Fix: a
    conflicting case (`splice(4, 0, " mine")`) expecting `[[true, ["disk", null]]]`; CL2-2 reworded to « the outside
    edit's change and, with `fileWins` on a conflict, its correction ».
  - S1, the canary CL2-0 did not say what to do when red. Fix: title « canary (→ ES2) », a two-line comment, the same
    title in the gate's `need` list.
  - S2, caps came from single runs. Fix: three green runs per offline criterion recorded in `FREEZE.md`.
  - S3, the stale comments in `own-actor.test.ts` had no owner. Fix: edited in CL2 (T7's title unchanged, since
    `gates/E2E3d.toml` names it; T7b's title and comment corrected).
  - S4, PROGRESS still waited for a stable release. Fix: the ES2 line records 3.6.0 stable, the replayed red canary and
    CL2-0, and that a direct in-place `changeAt` still fails CL2-1 (patches) and ES1-P4; the CL2 row is left to the
    integrator's close.
  - S5, the no-red decision lived only in the gate header. Fix: entry in `docs/autonomous-decisions.md`.
  - N1, readers of `patches` were missing from the plan (`externalSync.ts:149`, `Sheet.svelte:162`), and `reconcile`
    was wrongly said to read `before`. Fix: plan « Cause » corrected.
  - N2, ES1 tests also kill the variants. Fix: the plan's « Proof » says what CL2 adds (the event's `before` and
    messages, plus the patches).
  - N3, no CL2 test covers the pending-text path end to end; ES1-F catches it. Accepted, recorded.
  - N4, a commit date. Fix: `authored 2026-12-11`.
  - N5, `view.destroy()` skipped on an assertion failure. Accepted as harmless.
  - N6, CL2-2 slow on CI. Fix: CL2-2 split into five `it` blocks. Superseded in round 2 (S6).
  - N7, a verbatim replay rewrote a git-ignored file only. No change needed.
- round 2 (ACCEPT: 0 must-fix, 1 should, 3 notes). M1-M3 and S1-S5 checked and fixed. Round-2 items:
  - S6, « several pieces » is the slow case (496 ms here, up to 1.1 s on loaded copies), and Vitest's 5 s default
    applies on a loaded CI, as with the ES1 precedent of block MR3. Splitting CL2-2 was the wrong remedy. Fix by the
    integrator: two pieces of 6 000 lines instead of three of 12 200 (`repeat(6_000)`, `2`), passing in 204 ms in the
    reviewer's copy; no timeout declared, so no `clock-bounds.json` row; the comment on the case updated.
  - N8, plan wording. Fix: the path is `frontend/src/ui/sheet/Sheet.svelte`; `watchHeadings` reads `patches` and
    `patchInfo.after` (`normalize.ts:333-334`), not `patchInfo.before`.
  - N9, plan wording. Fix: « the patches of CL2-2..4 see the re-insertion » is qualified for « several pieces » and
    « fileWins over a conflict », which stay green on 3.6.0 with an in-place write.
  - N10, the gate's `vitest` criterion does not run `own-actor.test.ts`, which the block edits. Accepted: only a comment
    and an unlisted title changed, and the full suite runs on the candidate.

## Replays

- Offline criteria, verbatim from the toml, exit 0: `plan` 0.0 s; `vitest` 14.3 / 14.2 / 14.8 s (round 1) and 19.3 s
  (round 2; 97/97, 7 files); `fe-check` 7.2-7.6 s; `clock-lint` 6.8-9.2 s (`0 problem(s)`). Caps sum to 840 s, below
  the 900 s budget (G-1).
- Variants, seven gate files each, in a copy outside the tree: X1 (`writeAt` in place) fails CL2-1..4; X2 (`integrate`
  in place) fails CL2-2; X3 (`rebaseWaiting` in place) fails CL2-3 and CL2-4; Y1 (`throw` in the `fileWins` correction)
  fails the conflicting case alone. These agree with `FREEZE.md`. X2 was not replayed in round 2.
- On Automerge 3.6.0 with the product code unchanged, only CL2-0 and the ES1 canary are red, for the right reason.
- Called directly: `preflight_problems` returns `[]`; `gate-guard`'s `inspect` finds nothing in the changed files;
  `inventory.py` reports 0 unfiled items.
- Not run by the reviewer: the rehearsal, the gate, `lint`, `pregate`, `done`, e2e, the application. On 3.6.0,
  `own-actor.test.ts` did not load in the reviewer's copy (`@noble/hashes`, a fault of the copy); it was run on 3.5.0.

Verdict: ACCEPT (round 2, with S6 and N8-N9 applied by the integrator before the freeze, as the reviewer asked; no
further review round).
