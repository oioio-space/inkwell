# ED1u review

## Specification

Blind reviews of the plan `docs/plans/2026-12-21-ed1u-csv-presence-quoting.md`, `gates/ED1u.toml`,
`gates/ED1u/FREEZE.md` and the spec diff of `frontend/e2e/ed1.spec.ts`, against ADR 0026 and the presence and quoting
code.

Reviewer: Codex gpt-6-luna (high)
The root cause and the test-only fix are supported; the presence signal, the exact-byte assertions, the mutant, main's
behaviour and the 47-minute cap are acceptable.
Verdict: ACCEPT

Reviewer: Claude Opus 5.5 (high)
Root cause proven by intervention: the mutant (main's expectation plus the presence wait) reproduces the CI diff 3/3 per
engine; `structure` re-run red on main (seven right reasons) and green on the change. Minors applied by the integrator:
the run is named as a candidate run at main's tip, the product alternative cites block SH1 (which now records that
ED1-E2E-1 and ED1-E2E-3 pin the quoted bytes), ED1u filed in PROGRESS.md.
Verdict: ACCEPT

## Code

Blind review of the final diff (`frontend/e2e/ed1.spec.ts` after `/simplify`, `gates/ED1u/SIMPLIFY.md`) against the
frozen gate, the plan and ADR 0026.

Reviewer: Codex gpt-6-luna (medium)
Round 1: REVISE on one major, `structure` failing verbatim: replayed by the integrator as the gate runs it (TOML literal
string, `bash -c`), exit 0, the reviewer had read the command as a TOML basic string. Round 2, replayed through TOML
parsing: exit 0; the diff establishes the writer's presence before typing, checks the exact full bytes and line
endings, keeps ED1-E2E-3 consistent; SIMPLIFY.md accurate.
Verdict: ACCEPT
