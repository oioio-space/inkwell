# MB1 — /simplify and code review

Reviewer: Claude Opus 5.5 (medium), blind, as an Orca worker (Codex quota out until 2027-01-16 and Gemini until
2026-12-27: method v2 « When Codex is absent », light tier keeps the blind Opus review); the integrator (Opus) read the
diff for reuse, simplification, efficiency and altitude.

Verdict of the code review: ACCEPT, four nits, no blocking finding. Replayed by the reviewer:
`go test -race -count=20 -run 'TestMB1_|TestHostV2MemberBudget' ./internal/invite/`: 60 of 60 pass, no race, 78.4 s.

## Applied

- Reuse: `budgetOfTwo` re-implemented the Ask and refill closures of `TestHostV2MemberBudget`; both now call the
  package test helpers `askV2` and `refillTime` (`internal/invite/mb1_test.go`). [done]
- Wording: TestMB1_1's doc says the four are decided as one, the newest by IV-3, and that the test asserts exactly one
  answered (it cannot tell which). [done]
- Wording: `budgetOfTwo`'s doc no longer reads as three return values. [done]
- Style: the trailing comment on Carol's `beforeIssue` became a comment line above it. [done]

## Set aside

- Efficiency: nothing to remove; the tests run in a synctest bubble with a manual clock, no sleep and no poll.
- Altitude: the defect is the test's claim, not the host (the plan's cause: IV-3 supersedes same-key Asks before
  `Budget.Reserve`); the fix asserts only the host's promises, and the host stays unchanged. The §8.2.1 wording and the
  TLA+ coverage of a member's Ask waiting for the lock are block MB2; the wall-clock poll of
  `TestNewerRequestSupersedes` is block MB3.

## Verified

After the nits: `./scripts/heavy.sh timeout 600 go test -race -count=5 -run 'TestMB1_|TestHostV2MemberBudget|TestHostV2'
./internal/invite/` exit 0; `gofmt -l` and `go vet ./internal/invite/` clean; the mutant catalogue
(`internal/invite/mb1.mutants.toml`) anchors host code only (`flow.go`, `budget.go`), so the refactor moves none.

The reuse refactor moved one `time.Duration(` and one `time.Second` of the refill computation out of
`internal/invite/lobby2_test.go`; the shrink-only ledger `testdata/clock-bounds-legacy.json` drops them (2 → 1, 9 → 8)
and `python3 -I scripts/clock_lint.py --check` reports 0 problems. [done]

Rebased onto FR1c (93979e79): `git range-diff` shows the three block commits unchanged, so this review still covers the
code as committed. [done]
