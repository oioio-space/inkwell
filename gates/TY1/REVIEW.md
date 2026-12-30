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

## Code

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=high`), blind (brief and report in the integrator's
scratch directory outside the repository), 2026-12-30. Reviewed: the uncommitted implementation on HEAD `5b3ff082`
(`amSync.ts`, `afterPaint.ts`, `observe.ts`, `App.svelte`, the tests, the e2e spec, the mutants, `gate.py` and its
tests), read against the gate and the plan, not against the integrator's conclusions. Fixes: a Sonnet worker for M1, S1,
S2, N1 and N4; the integrator for S3. Review report and fix report kept in the same scratch directory.

- round 1 (REJECT: 1 must-fix, 2 should, 4 notes): M1, the exclusive-lock rule FR1-4 no longer caught E2E4f2's defect.
  `unlocked_measurement` treated « non-zero exit, no record » as « measured nothing », which is also what a command
  that never takes the lock gives on the base (E2E4f2's shape). The defect would surface only at the first full gate
  run, after implementation. Proof: the predicate on the committed gates gave `problem: False` for E2E4f2 (exit 1, no
  record) before the fix and `True` after; a whole-rehearsal probe gave exit 1 with findings at HEAD and exit 0 with no
  findings on this tree. Fix: with no record, a problem when the exit is green or the command does not name
  `heavy.sh --exclusive`; test FR1-4c added; the docstring, the TY1 plan's « Guard » and FR1 plan § 4.5.5 corrected.
  S1, `setTimeout(go, 0, "paint")` passed the winner's name through an untyped `any` argument (a typo would compile and
  add a `NaN` counter property). Fix: `setTimeout(() => go("paint"), 0)` in both places. S2, E2 skipped its save
  silently through `__inkwellSaveNow?.()`. Fix: throw when the hook is absent, as `save.spec.ts` does. N1, E2's title
  claimed « each typed key after its paint », which the test did not check; title reworded, first word unchanged (the
  only word the gate reads). N2, two editors on one document diverge: already on `main`, not TY1's to fix; filed by the
  integrator in `PROGRESS.md`. N3, mutant anchors fragile under reformatting, but they fail loudly: accepted. N4,
  `SIMPLIFY.md` said no change to `gate.py` was needed: a dated note added.
- confirmation (ACCEPT with one should, S3): both rehearsal test files (FR1-4 and the `silent` case of
  `gate_resume_test.py`) used commands that never name `heavy.sh --exclusive`, so the new clause flagged them whatever
  the exit. A mutant removing `code == 0 or` survived both files. Fix by the integrator: `timeout 20 true || ./heavy.sh
  --exclusive --timeout 20 true` and `true || ./heavy.sh --exclusive --timeout 20 true`; the mutant is now killed by
  `test_runner_problem` and `test_unlocked_measurement`.

Replays on the final tree (reviewer, then the integrator for S3):
- `once`, `vitest`, `code-mutants`, `fe-check`, `clock-lint`: all exit 0; `code-mutants` 9 of 9 killed.
- `gate_rehearse_test.py` and `gate_resume_test.py`: exit 0 (22 tests each).
- Editor probes on the new `afterPaint.ts`: 15 of 16 pass; the one failure is N2, present on `main`.
- Not run by the reviewer: the e2e spec, the application, the guard, the rehearsal and `gate-selftest.py`.

Closed by the integrator (2026-12-30): the TY1 overrides in `gates/guard-overrides.json` recomputed on the final files
(`gate-guard.py` passes on base `main` and on the freeze commit `5b3ff082`); `lint` and `lint:clock` exit 0. The
rehearsal is not rerun: rule G-5 binds the freeze delta of the freeze commit (plan, gate, objectif row as committed) and
the gate's TOML, both unchanged; the plan's « Guard » paragraph amended here is part of the witness commit, and the
runner hash in `REHEARSAL.md` is context, not a bound. `perf:type-native` runs once on the candidate (plan S4).

Verdict: ACCEPT.
