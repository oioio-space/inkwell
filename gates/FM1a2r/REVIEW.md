# FM1a2r — cross-family review of the superseding gate

Reviewer: Gemini (gemini-3.8-flash, API key), 2026-12-13, on the diff FM1a2.toml → FM1a2r.toml, the versioned list and plan §1-§3.

## Verdict: accept

1. **Test execution order vs. plan narrative (minor):** The plan (§3) asserts that `CSV-DIALECT` runs before `FMT-29`, `PR1a-E2E2`, and `UX-PC1b2-2`. In `main-3b96073-shard2.list`, Playwright executes spec files alphabetically, meaning `format.spec.ts` (`FMT-29`, line 16) and `remote-caret.spec.ts` (`PR1a-E2E2`, line 25) run *before* `sheet.spec.ts` (`CSV-DIALECT`, line 62). Only `ux/pc1b2.spec.ts` (`UX-PC1b2-2`, line 113) runs *after* `CSV-DIALECT`. Consequently, `UX-PC1b2-2` is the sole multi-user test in shard 2 that reproduces the unpersisted node defect (`tabs.csv` causing join timeout). This matches CI run 49081596062 where `UX-PC1b2-2` failed twice on shard 2.
2. **Reproduction fidelity and gate soundness (minor):** Despite the ordering nuance above, `FM1a2r` is a faithful replay of CI's shard 2 on `main` at `3b96073` (116 tests). Nothing is weakened: thresholds, test count (≥ 100), explicit first-try checks for the 4 named tests, and the separate 3-repetition check for `OP1-E3` remain identical to `FM1a2`. The gate cannot pass without the fix: `UX-PC1b2-2` catches the publication ordering defect (Defect 1) and `OP1-E3` catches the missing mark defect (Defect 2). Pinning the versioned list correctly decouples the gate from unrelated shard repartitioning introduced by SI2.
Finding 1 applied: FM1a2r's repro comment and plan §6 give the real order (UX-PC1b2-2 is the victim; FMT-29 and PR1a-E2E2 run before CSV-DIALECT).
