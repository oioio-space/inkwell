# FM1b-4f2 — /simplify report

Reviewer: Claude Opus 5.5 (integrating session), inline review of the whole block diff against the plan
`docs/plans/2026-12-17-fm1b4f2-go-wire-names.md`. Angles: reuse, simplification, efficiency, altitude.

## Applied

- [done] E: `ErrExcluded` removed; `Project.apply` wraps `ErrOptedOut` and `ApplyTree` classifies it as
  `RejectExcluded`; the one test that named `ErrExcluded` (`fm1a_test.go`) names `ErrOptedOut`. The wire codes are
  unchanged; the reason `internal/app` logs carries `ErrOptedOut`'s message.
- [done] D: `#treeFacts` records `ruledPlain` for an `excluded` refusal at the fact's stored plain path; a `Refused`
  type names the webview's reasons. `#refusedByName` and `#place` test one name each, `resync` clears both;
  `#refusedByName` reads the map's values only (its path variable was left unused).
- [done] B: `internal/project/testdata/claimorder.json` (14 setups, each refusal, an accepted claim, every adjacent
  pair that can hold together), read by `TestClaimOrderVectors` and FM1b4f2-V1; Go and the fake agree on all 14.
- [done] PROGRESS: FM1b-4f3 receives the `#place` hang (plan §2).

## Set aside

- [obsolete: a claim refuses an owned path under a rule, a projection writes it (FD-6 vs IG-5)] one `p.optedOut(rel)`
  predicate including the ownership rule (plan §1 E).
- [obsolete: frozen gate FM1b-4c3 counts both names; one user; each result used; different counters] K, FM1b-4c's test
  reshapes (plan §1 K).
- [obsolete: no anchor on a changed line; no decoder changes] replaying `fm1b2a.mutants.toml` and the fuzz targets.
- → FM1b-4f3 A mutant guarding `#place`'s half of D: the same change hangs the FD-6 tests instead of failing them.

## Verified

- `vitest related` on `files.svelte.ts`, `fakeDisk.ts`: 893 tests pass (879 on the base, plus 14 FM1b4f2-V1).
- Go owners plus `internal/bridge` and `internal/app`: 650 tests pass, `TestClaimOrderVectors` and
  `TestApplyTreeAvoidsOptOut` among them.
- Go mutants: `sentinel` (TestApplyTreeAvoidsOptOut), `order` (TestClaimOrderVectors) and FM1a's eleven, each killed
  by its named test. TS mutants: `ruled` (FM1a-T6), `resynckeep` (FM1a-T6i), `fakeorder` (FM1b4f2-V1).
- Biome clean (25 warnings, the base's), svelte-check 0 errors, gofumpt clean, `structure` green.
