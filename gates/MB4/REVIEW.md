# MB4 — blind reviews

## Specification

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=high`), blind (briefs and reports in the integrator's
scratchpad, `mb4/spec-review-brief.md`, `-brief2.md`, `spec-review-report.md`, `spec-review-2-report.md`); the plan, the
gate and the freeze record before the freeze, read against the tree and the repository, not against the integrator's
conclusions.

- round 1 (REJECT: 1 must-fix, 5 should, 8 notes): the `structure` criterion accepted a fix that also deleted two
  assertions of the same tests (the release was the only change it pinned); the plan's residuals filed the cause outside
  the package in too narrow a form (MB5 covered one file); `repeat` ran the passing path while the failing path ran once
  without `-race`; `tests` was not needed (the external test package is run by `github`), and its comment was inexact;
  `FREEZE.md` omitted `docs/objectif-en-cours.md` from the freeze set and gave caps without measurements. Notes: the need
  and the cause reproduced exactly; the gate passes on the witness; no « r » gate is needed; the `[MB4]` tags hurt the
  reading; `PROGRESS.md` named only `TestMB1_1`. Done: the digest sub-check in `structure` (base and tree equal, the
  weakened variant refused, the moved variants refused); MB5 widened to every synctest test of the repository with its two
  mechanisms and the census first; `repeat` dropped and G1, G2 run under `-race -count=25`; `tests` dropped and
  `max_minutes` 35; the freeze set and the caps corrected; the wording and tags fixed.
- round 2 (ACCEPT, no must-fix; should-fix S6 and S7, notes N9 to N11): the digest replayed on the base, the tree and
  eight variants, all refused as expected (weakened, `free()` moved before and after the wait, body and `defer` removed,
  `t.Fatal` turned into `t.Skip`, `free()` called twice). The whole freeze delta re-read against REHEARSAL.md (blobs,
  `toml_sha256`, log hashes, empty findings). S6 (should): `PROGRESS.md` must be staged with the freeze, since without its
  MB5 line the residuals are unfiled. S7 (should): `FREEZE.md` caps completed with the rehearsal figures and the
  out-of-date sentence dropped; no new rehearsal, since `FREEZE.md` is the lot's own evidence outside the delta. N11: the
  `gate-intact.sh` alarm on the staged gate is the false alarm filed as GI1, not acted on.

Frozen: `gates/MB4.toml` (criteria `plan`, `named`, `structure`, `release`, `go-mutants`, `lint`, `inventory`, `github`,
`simplify-report`) and `gates/MB4/REHEARSAL.md` (first rehearsal, 0 findings).

Verdict: ACCEPT

## Code

Reviewer: dispatched Orca worker, Claude Opus (`model=opus effort=medium`), blind (report in the integrator's scratchpad,
`mb4/code-review-report.md`), on `git diff HEAD` over the freeze commit 62a2438a (`internal/invite/mb1_test.go`), read
with the helpers it calls and MB3's precedent (`internal/invite/admission_test.go:232-234`). The same worker did the
`/simplify` pass, which changed no code.

- round 1 (ACCEPT: 0 must-fix, 0 should, 2 notes): both sites have the precedent's form; the release is deferred before
  any goroutine can wait on the channel; the deferred call after `free()` is a no-op (`sync.OnceFunc`); each `free()`
  stands exactly where `close` stood. No assertion is lost or weakened: the `structure` digest equals `main`'s (9c61f9f8)
  and the diff shows no other line. No `timeout=`, no clock assertion. Criteria `structure`, `named` and `release`
  replayed verbatim, exit 0 each (G1, G2: 25 failures on their own check, no panic, no race); the package passes under
  `-race`; gofmt and vet clean. N1 (note): `<-held.entered`, `<-first` and `wg.Wait` still end in a deadlock panic if the
  host never answers; stated by the plan as MB1's design, accepted. N2 (note): the digest ignores comments, so it does
  not prove them unchanged; read in the diff, only the two new ones are added. No action for either.

Verdict: ACCEPT
