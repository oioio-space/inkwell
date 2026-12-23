# RDV2 — reviews

## Specification

Reviewer: Codex (round 1), then Claude Opus 5.5 (high), blind, as Orca workers (Codex quota out until 2027-01-16 and
Gemini until 2026-12-27 after round 1: method v2 « When Codex is absent »)

Round 1 (2026-12-22), two blind reviews, Codex and Opus, both REVISE: the plan's « Revision » table lists each point
and its change. Round 2 (2026-12-22), Opus re-check, REVISE: three points, « Revision 2 » table.

Round 3 (2026-12-23), Opus re-check of revision 2, REVISE on documents only. The reviewer replayed the red criteria
(named 20 of 20 red for the stated reason, unit build-red, spec, structure and both vectors' `red_because` matched) and
built an independent witness from the plan's Design with their own script: named, unit, structure, go-mutants (24
killed) and gremlins on `protocol/invite` (96.55 %, 90.97 s) pass; a cold `-race` named run takes 20.9 s. Findings:
F1 (medium) §8.4.4's ErrMalformed sentence had no room for numbers the client formats (`ticket.go:157`, `:176`,
`:214`); F2 (low) `internal/transport/p2p/node.go:1054` quotes a host-chosen ticket address into the join error,
outside the variant search; F3 (low) the error-frame class loses known reasons such as « crowded »; F4 (nit) point 9's
record; F5 (nit) the `named` row of `FREEZE.md` read as a 1.3× cap. Applied by the integrator: F1 in the spec
sentence and the plan's « Out of scope »; F2 and F3 filed as block RDV4 (plan « Residuals », `PROGRESS.md`), outside
§8.4; F4 in point 9; F5 in `FREEZE.md`.

Round 4 (2026-12-23), the same reviewer on the fixes only: F1 to F5 closed, the `spec` criterion replayed verbatim
(exit 0); one wording nit (« (bloc RDV2) » moved to the end of the sentence), applied.

Verdict: ACCEPT

## Code

Reviewer: blind Orca worker (Claude Opus 5.6, effort medium)

Blind review, one round on the witness diff
against the frozen gate, the plan and the main tree: no blocking or should
finding, no §8.4.4 violation, three nits (the mutant catalogue staged with the
code, a context sentinel note, a stale ADR sentence) — handled in SIMPLIFY.md.

Verdict: ACCEPT

### Rounds 2-3: the test rewrite (gate RDV2r)

The TB1 clock lint refused eight sites in the gate's frozen tests; the rewrite (signals and the test context only)
went back to the same blind reviewer with the superseded versions as the baseline. Round 2: REJECT — the deadline and
canceled cases ended their context before the dial (an early end a defective dial would survive), RDV2-5 still passed
on a hung server after the app's own 30 s fetch timeout, plus formatting and three nits. Round 3, after the fixes
(the context ends from the server's reply callback; RDV2-5 requires the exact handshake text): ACCEPT — the reviewer
reran every RDV2 test 10 times under -race and showed each defect probe now fails. Two optional nits (F10, F11) were
applied after the verdict.

Verdict: ACCEPT
