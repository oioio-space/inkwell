# FM1a — review of the specification and model before the gate freeze

Complete tier. Codex out (2027-01-06); OpenRouter free models refused by the account's data policy (not changed:
the user's setting); cross-family reviewer: Gemini 3.8 Flash by API key. Blind Opus reviews alongside.

| round | reviewer | verdict | blocking items |
|-------|----------|---------|----------------|
| 1 | Opus (blind) | reject | unpublished document leaks after opt-out; in-place save never re-triggers discovery; peer node materialized at an opted-out path; claimed genesis identity overwritten before SettleClaim (+5 minor) |
| 1 | Gemini | reject | case/separator matching; dirty document leak (same as Opus 1); Resynchroniser mechanics; removed node rediscovered (+1 minor) |
| 2 | Gemini | accept | none; every round-1 finding closed |
| 2 | Opus (blind) | reject | flushing a document to her file could erase her own save; a folder rule also covers the suffixed name (+1 minor: retire, not release) |
| closure | Opus (blind) | accept | none; round-2 items and two model-found holes (`Recover`, `SwapSettled`) closed; one minor turned into a plan § 6 test line |

Every finding was first reproduced as a failing mutant, then fixed; each decision has a row « FM1a » in
`docs/autonomous-decisions.md`. Final model: FileDocs 94 runs (11 FM1a configs, 28 mutants, 13 witnesses), `mise
run formal` 650 runs green in 736 s. Full review texts: `~/inkwell-archive/2026-12-12/FM1a-reviews/`.
