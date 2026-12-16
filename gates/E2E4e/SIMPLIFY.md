# E2E4e — /simplify report

Reviewer: Claude Opus 5.5 (integrator), with four read-only Sonnet reviewers (reuse, simplification, efficiency,
altitude) on the block's diff: `frontend/src/workspace/observe.ts`, `observe.claims.test.ts`, `e2e4e.mutants.toml`,
`frontend/e2e/netsim.spec.ts`.

## Applied

- The tests use `memoryRepo()` from `src/history/testkit.ts` instead of a bare `new Repo()` (reuse).
- The late handle's helper makes the handle ready and lets the watch's continuation run in one `open()`, instead of
  two copies of three setup lines in E2E4e-5 (simplification).
- `observeClaims`'s doc comment cut to what it does (seed at attach, then events, each change once, own claims of an
  earlier session skipped); the plan holds the reasons (simplification).
- The test's claim is the app's: message `{name, peer}` JSON, `meta.claimedAt` on a document of the history's shape
  (svelte-check refused the untyped `{}` documents).

## Set aside

- `Device.claim` from `src/history/testkit.ts` for the tests' claims (reuse): tried twice, E2E4e-2 and 4 red, a
  second device's claim wrote no change. Its value is `clock + parseInt(actor, 16) / 1e6`, made for the short test
  actors of the history's tests; with Automerge's real 32-hex actors it is far past the integer range, so two devices
  likely write the same value (not proven further: `testkit` is outside this block). The local `claimBy` stays,
  writing `meta.claimedAt` as the app does, with the app's message shape.
- Dropping `known` for `seen.some(...)` (simplification): `known` is the O(1) check per change, and the anchor of
  the `nodedupe` mutant in the frozen gate.
- `Promise.withResolvers` in the late handle: outside the project's ES2023 target.
- Skipping changes with no message before `parseAction`, and adding skipped own claims to `known` (efficiency):
  negligible in an instrumented build, and the second would hide nothing but costs a line of reasoning.
- One observer per document instead of per history attach (altitude): the one caller attaches per follow; a registry
  would still need the same seed. Clean at this depth.

## Verified

The gate's criteria replayed from `gates/E2E4e.toml` as written (2026-12-16), simplify-report aside:
- vitest: 31 tests, E2E4e-1 to 5 passed; code-mutants: control green, the six mutants killed by their named tests;
  types: Biome and svelte-check clean (after the test documents took the history's shape);
- build, then e2e on Chromium: the static check (only netsim's report field under frontend/e2e), PRV-108 passed alone on
  three fresh server pairs (red 3 in 3 before the fix), then 12 tests of the preview spec and the claim readers passed
  on shared servers (E2E3j-E1, X04b-E1, UX-X04b-1/2). Since that run only comments in observe.ts and the test file
  changed; vitest, code-mutants and types were replayed after them.
