# FM1a4 — review of the plan and the gate before the freeze

Reviewer: Gemini (gemini-3.8-flash, API key; cross-family, Codex absent until 2027-01-06).

## Round 1 — REJECT

1. Major: the mutant promised by the plan was missing from the gate. Added `FM1a4-ResumeRetires`
   (`scripts/netsim/mutants.toml`, playwright kind) and the criterion `mutant`. The test now reads Alice's records
   after the restart (none pending, none retired), so the mutant fails fast and with its message. It was run:
   caught, « a claim the kill left is retired ».
2. Major: the `docs-*` count in `isolation` was fragile. `playwright.config.ts` already removes the earlier folders
   when a run starts; the criterion now removes them itself before running.
3. Minor: Bob's count at the kill point was too weak (below 250). It is now none, written `toBeLessThan(1)` so
   that the frozen order check of `gates/FM1a-e2e.toml` still reads it.

## Round 2 — ACCEPT

1. Minor: the N29 exemption in `repro` was vacuously true when Playwright failed with no failed test. Fixed: the
   exemption applies only when at least one test failed and all failures are N29's.

The reviewer judged both root causes proven by the evidence. It judged the isolation of `ex0.spec.ts` to be test
hygiene, not a hidden defect, since the product gap is filed under FM1c. It judged the new kill point to be FD-4's
own persistence point, not weaker than the old test's intent.
