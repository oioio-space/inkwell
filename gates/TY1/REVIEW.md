# TY1 — blind reviews

## Specification

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=high`), blind (briefs and reports in the integrator's
scratch directory outside the repository); the plan `docs/plans/2026-12-03-ty1-write-deadline.md` (revised 2026-12-30),
the gate `gates/TY1.toml` (10 criteria, `max_minutes` 32) read against the tree and the repository, not against the
integrator's conclusions. Review date: 2026-12-30. Two rounds, then a closing correction replayed by the integrator.

- round 1 (REJECT: 2 must-fix, 5 should, 7 notes): M1, the guard's five findings (`gate-guard.py` on `amSync.ts` and
  `afterPaint.ts`) were not named in the plan, so a « Guard » section with those five lines and a reason each was
  required before `--rehearse`; M2, E2's `deadline` 0 was a wall-clock bound not declared under TB1, and it also runs in
  the GitHub e2e shards: it failed 1 of 3 runs on a WebKit container limited to 2 CPUs, so the assertion was dropped
  (E2 keeps « every key in the document » and `paint` ≥ 1). S1, caps written in the outer `timeout N heavy.sh` form
  instead of `heavy.sh [--exclusive] --timeout -k 10 N`, since the exclusive queue wait counts against the cap; S2,
  `docs/ux/elements/static.json` missing from « Files » and stale on the witness; S3, the 100 ms deadline not set
  against the LAN budget (`docs/engineering-principles.md`, « frappe → affichage distant < 100 ms en LAN »), now cited
  with its bound from below (70 ms pause, 64-85 ms gap bounds); S4, no keystroke measurement and no reason for its
  absence (method v2, rule 8), now one `perf:type-native` run on the candidate; S5, two autosave delays (300 ms and
  1 s), now « after the autosave delay (1 s by default) ». Notes N1-N7: N1 led to E1's redesign (a quiet page, then one
  last key); N2 removed the `pending.length` clause; N3 led to the composition coverage rule TY1-7; N4 (`FrameDone`
  precision) and N5 (hidden-page paint count) were applied in the plan; N6 (plan length) was judged acceptable; N7
  (`REHEARSAL.md` missing) is the next step after M1. All accepted by the integrator.
- round 2 (REJECT: 1 must-fix, 0 should, 4 notes): M3, TY1-7 as first written re-armed the deadline while a composition
  was open, so a key typed before a dead key stayed out of the document without a bound (probe: 60 s, no paint,
  `doc= ""`), whereas the paint path already writes during a composition. The reviewer's own N3 wording was ambiguous
  and the integrator's brief applied it the wrong way round. Fix: TY1-7 inverted (a composition does not delay the
  deadline, as it does not delay the paint), T7 and M9 inverted to match, with N8-N10 wording fixes (the E1 comment in
  the gate, E1's clock wording, « Sources » listing GTK 4.24.2). 13 of 14 round-1 items confirmed; N6 acceptable as is;
  variants X1-X13, guard findings, caps (1 860 s ≤ 1 920 s), G-1..G-4, `lint:clock` and one e2e run replayed.
  N11 (`store/fileIndex.blob.test.ts` flaky under load, untouched by TY1) was recorded, not investigated.
- closing: the integrator replayed `vitest`, `code-mutants` and the composition probe on the witness after the M3 fix
  (first probe line expected `doc= "a"`): replayed by the integrator on 2026-12-30: vitest exit 0 (27 s), code-mutants
  exit 0 with 9 of 9 killed (20 s), probe `doc= "a"`.

Verdict: ACCEPT (round 2 + replay of the M3 correction; ACCEPT recorded by the integrator after the closing replay).
