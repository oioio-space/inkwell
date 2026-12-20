# FM1b-4j3 — /simplify

Reviewer: Claude Opus (integrating session), with three Sonnet review passes (reuse; simplification; efficiency and
altitude) over the block's diff: `frontend/packages/protocol/reference.ts`, `hybrid.fm1b4j3.test.ts`,
`fm1b4j3.mutants.toml`, PROGRESS.md. Constraints kept: frozen titles, the nine FIXED anchors, the context literals once,
every reason through `assert`.

## Applied

- [done] The two copies of `try { verifyComposite } catch { assert(false, "signature") }` (op and attestation) become
  one `signedUnder(pub, ctx, msg, sig)`; each caller keeps its own context literal, once.
- [done] The head of a hybrid object (a higher version ignored, a lower one malformed, then sigalg) is one
  `header(r, version)` for the op (3) and the attestation (2): §1.4.2 and §3.5 are one rule, the two cannot drift.
  This also fixes what the Opus reading found before the review: an op of version above 3 was refused as
  `malformed/version`, where §1.4.2 (spec line « version d'objet signé supérieure ») ignores it without sanction.
- [done] The reason of an ignore is one constant `IGNORED`, read by `outcome()`; no bare string to mistype.
- [done] `listReference`'s two bare `catch {}` and hand-rolled `ok` flag become `outcome()` and a `tryAdmit` (admit,
  then store).
- [done] `sameJSON` (a JSON comparison of strings and numbers) becomes `===`.

## Set aside

- → FM1b-4j4 Vectors for a demoted admin, a duplicate op and the 1024 seal, then the reference's duplicate skip and
  seal (code review, round 1).
- [obsolete: test-only reference code over at most a dozen ops per vector; the frozen anchors `bound.size === 1 ? hash(`
  and `boundKeys(inPast, o.subject, sw).size === 1` fix the text of two call sites] Memoise `evaluate` per set, or pass
  the evaluation to `boundKeys` (three evaluations of the same past in `admit`).
- [obsolete: same anchors] A `soleKey(set, who, sw)` helper for the four « exactly one bound key » sites.
- [obsolete: no measurable cost at this size] Cache `buildList` per `list_hex`, move `sweep` after the parent check,
  make the sweep incremental.
- [obsolete: touches six other test files outside the block's scope; no duplication bug] A shared vector-loading test
  helper for the package.
- [obsolete: the two O3 tests and the L2 swap are each a few lines; the titles are frozen] Local `flipHex` and a
  map-based swap in `hybrid.fm1b4j3.test.ts`.
- [obsolete: a table would mirror two entries] A `HYBRID` decoder → outcome table instead of `hybridOutcome`'s branch.

## Verified

- [done] `PENDING_TS` is exported, typed and empty; the three hybrid decoders sit in `REFERENCE`.
- [done] After the changes: gate criteria `structure`, `vitest-protocol` (370 tests, 51 frozen titles) and `types`
  green; `code-mutants` replayed on the final code.
- [done] No reason invented for a vector: `parent` and `lamport` are reached only through `trust_list` expectations
  (`admit`), as the spec's storing rules (§4.11.3) require.
