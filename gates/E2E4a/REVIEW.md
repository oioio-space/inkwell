# E2E4a — review of the gate before the freeze (2026-12-12)

Standard tier: blind Opus review with the checklist, plus a free model (opencode, OpenRouter free); Gemini's quota was
out. Every parser of the `github` criterion was replayed offline on three real job logs (green 48944988103: 147 tests,
23.3 min; flaky 48932884967: one SHEET-MU-02 flake; cancelled 48954331112: no summary).

| # | Finding (source) | Verdict | Change |
|---|---|---|---|
| 1 | The jobs API shows the latest attempt: a rerun hides an overrun (Opus) | Accepted, confirmed on 48932884967 | `github` requires `run_attempt == 1` |
| 2 | 22 min per job fails on a slow host even when balanced: setup is ~2.75 min (Opus) | Accepted | Playwright's own time ≤ 20 min, job ≤ 25 min (CI3f's cap), Playwright times within 5 min |
| 3 | A shard that drops a file runs faster and passes (Opus) | Accepted | Both summaries together must count every test of `--list` |
| 4 | Annotations survive only through mise's « [e2e] » prefix; a direct `playwright` call loses them (Opus) | Accepted | `ci-yml` requires `run: mise run e2e`; `github` also reads the summary's failed/flaky lists |
| 5 | `partition` checks `plan`'s loads but not that `write` follows the plan (Opus) | Accepted | Each shard's files from `write` must equal `plan`'s |
| 6 | `durations.json` has no provenance (Opus, weaker) | Set aside | The measure that counts is `github` on GitHub; local seconds only steer the split, and a bad split fails `github` |
| 7 | The upload can be empty: CI's reporter is `github` only; the name lacks the attempt (Opus, weaker) | Accepted | `ci-yml` requires a JSON reporter and `e2e-report-<shard>-<attempt>` |
| 8 | (own finding) the summary's « (23.3m) » was not parsed by the first regex | Fixed | Units ms, s, m, h |
| 9 | (own finding) loading `playwright.config.ts` wipes `.task/e2e/docs-*`: a `--list` beside an e2e run in the same tree breaks it (it broke the first local measure) | Recorded | `partition` says so; the gate runs its criteria one at a time |
| 10 | `partition` refuses unknown spec files though the script falls back to the median (free model) | Rejected | The block delivers durations for the whole current suite; the median is for files added later, which `partition` of a later block then reports |
| 11 | `> 100` listed tests is arbitrary (free model) | Rejected | A guard against an empty or broken listing (260 today) |
| 12 | The artifact name is over-prescribed (free model) | Rejected | The gate fixes the contract the `--record` refresh relies on |
| 13 | Job wall time instead of Playwright time (free model, same as 2) | Accepted | See 2 |
| 14 | Every other job must succeed (free model) | Rejected | A system-dependent block merges only on a wholly green candidate run (CLAUDE.md) |
| 15 | The tree diff fails before the code exists (free model) | Rejected | The gate runs on the candidate tree, which has the files; on main it is red by design |
| 16 | Named unit tests are brittle (free model) | Rejected | Rule: a test names what it proves; the names are part of the frozen contract |
| 17 | The summary regex misses other units (free model) | Accepted | Units ms, s, m, h (see 8) |
