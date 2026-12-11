# PQ1d2c4d: reviews before the freeze

## Cross-family review, round 1 (2026-12-11)

Reviewer: NVIDIA Nemotron 3 Ultra (free model, OpenRouter through opencode, read-only on the step-1 worktree). Scope:
the plan, the spec and CHANGES diff (§8.9.1, §8.9.6, §8.9.7, §8.9.9, §8.2.2), `AskName.tla`, its configuration and
mutants, the README section and the `tla-check.sh` lines, the drafts (`tests-and-mutants.md`, `gate-timings.md`),
`gates/PQ1d2c4d.toml`, the code it will change, and the three superseded frozen criteria. Verdict: « merge as is »,
6 minor findings, 9 confirmations (7 to 15: model mutants each caught, witnesses violated, superseded pins carried,
caps, mutant checks). Full text: `review-nemotron-round1.md`. Triage by the integrator (Opus), each finding checked
against the files.

| # | Finding | Verdict | Evidence |
|---|---|---|---|
| 1 | The e2e grep keeps the PQ1d2c6 over-match risk | rejected | The pattern is not PQ1d2c6's: `--grep-invert 'UX-ASK-'` removes the `UX-ASK-6` match that broke PQ1d2c6, and the criterion requires exactly « 9 passed » and no failed, skipped or flaky. Checked against today's titles (`frontend/e2e`): it selects ASK-1, -2, -4 to -7 and UX-VER-1 (fixme, so counted as skipped and refused); ASK-3 and UX-ASK-6 are excluded. ASK-8 and UX-VER-3 come with the code: 9 |
| 2 | AskName constants (W=2, MaxOpens=2, MaxRenames=2) are small | rejected | The README says what is abstracted and why: the order of events is the question, the window length and the clock are fixed in the Go tests with the fake clock. Two opens and two renames cover rename-while-open, while-closed, at-end and a reopen |
| 3 | §8.2.2 « wait `T_ask` from the reading » assumes aligned clocks | rejected | No clock is compared across devices: each side measures a duration on its own clock. The host's memory starts at the Ask's end, which is before the host writes the answer, which is before the joiner reads it. So the joiner's `reading + T_ask` is never before the host's `end + T_ask` (clock-rate drift over 120 s is negligible, and an early retry only gets the remembered answer, identical bytes). The spec text states this |
| 4 | The spec check for `(machine str8 ; title str8)` could match elsewhere | rejected | The string is absent from today's spec (the red run's `spec` passes), so it can only come back if someone reintroduces the old Hello; that is what the check is for |
| 5 | `internal/invite/pq1d2c4d.mutants.toml` does not exist | rejected (by design) | Red today for that reason (`gate-timings.md`, red run); the code step writes it with anchors on the final code; the criterion checks each anchor occurs exactly once |
| 6 | UX-ASK-9: a retry inside the window could get a fresh answer | rejected | Same argument as 3: before `reading + T_ask` the host still remembers and replays the same reason, so the screen's wait never contradicts an answer |

No change to the spec or the gate. Round 2 not needed (no major finding, no change to review).

**Cap rehearsals (2026-12-11)**, recorded in `gate-timings.md`: `go-mutants` 7.05 s for the criterion's own Python
against existing tests (cap 300 s), `ts-mutants` Vitest `src/ui` 4.3 s (cap 40 s).
