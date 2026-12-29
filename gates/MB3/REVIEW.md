# MB3 reviews

## Specification

Blind review of the plan (`docs/plans/2026-12-29-mb3-synctest-supersede.md`) and the gate (`gates/MB3.toml`) before
the freeze, by an Orca worker that read a bundle and the worktree read-only and ran the criteria on scratch copies
(reports: `~/nc-scratch/mb3-spec-review/report.md`, `report2.md`).

Round 1 (REJECT, 2 MUST-FIX, 3 SHOULD, 9 NOTE), all verified and applied:
- M1: `structure` matched substrings of the raw text, so a conversion with `synctest.Wait()` in a comment and a
  `<-time.After` poll passed. Now it strips comments and checks the shape: one bubble, a `Wait` followed by an exact
  fatal check of `DecisionsWaiting`, no `time.`, loop or yield, the IV-3 assertion texts present.
- M2: no criterion proved the converted test still tests IV-3 (a version without its assertions passed everything and
  let MB1's mutant F1 survive). Added `go-mutants`: F1 and F3 (`internal/invite/mb3.mutants.toml`) must be killed by
  `TestNewerRequestSupersedes` alone.
- S1 (the counted occurrences refused the helper form) is covered by M1's shape check; S2 (per-run timing text)
  rewritten in the gate and the plan; S3: a failed exact check left Carol blocked and ended the bubble in a deadlock
  panic that stopped the package's other tests — the test now releases her on every exit (`sync.OnceFunc`, deferred).
- N2 (the admission lock is a bubble channel, the reason `Wait` returns), N6-N8 (attributions and sources) written
  into the plan. N1 confirmed the fix sound (300 runs, `-cpu=1,2,8`); N3 confirmed the ledger rewrite exact.

Round 2 (ACCEPT, 0 MUST-FIX, 0 SHOULD, 5 NOTE): M1 and M2 closed on the base, the conversion and weakened variants; N2
and N3 (timing text, one word) applied; N1 noted (a mutant run waiting for a heavy.sh slot can hit its 60 s cap: the
gate runs alone on the machine, as every full gate does); N4 and N5 accepted as is. The `red_because` of `go-mutants`
was corrected between the rounds from the rehearsal's measurement of the base (« F3 survived »).

Verdict: ACCEPT
Reviewer: blind Orca worker (Claude Opus 5.6, effort high), rounds 1-2, 2026-12-29

## Code

Blind review of the witness diff (`internal/invite/admission_test.go`, `testdata/clock-bounds-legacy.json`) against
the frozen gate and plan, by an Orca worker (read-only; report `~/nc-scratch/mb3-code-review/report.md`): 300 runs
under `-race`, the whole `internal/invite` package, mutants F1 and F3, failed-check variants (own message, no deadlock
panic), the package lint and the ledger regeneration (byte-identical) replayed. 0 MUST-FIX, 1 SHOULD, applied: the
`TestMB1_1` release weakness SIMPLIFY.md mentioned was not filed anywhere — now block MB4 in `PROGRESS.md`.

Verdict: ACCEPT
Reviewer: blind Orca worker (Claude Opus, effort medium), 2026-12-29
