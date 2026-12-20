# FM1b-4j5 — /simplify

Reviewer: Codex gpt-6-luna (reuse, simplification) and Claude Sonnet (efficiency, altitude), Orca workers, read-only,
on the diff against the freeze commit; findings judged and applied by the Claude integrator.

Scope: `protocol/cmd/vectors/hybrid_test.go`, `protocol/cmd/vectors/hybrid.go`, `protocol/vectors/hybrid_seal.json`,
`docs/protocol/spec.md` §4.11.8, `frontend/packages/protocol/reference.ts`, `list.fm1b4j5.test.ts` and the two mutant
catalogues.

## Applied

- One loader for the block's two reads of a vector file: `hybridFile(t, name)` in `hybrid_test.go` serves
  `TestHybridVectors` and `sealedInputs` (it was copied twice in the diff).
- `FM1b4j5-C2` builds the 1025-op context once: it calls `reference(v)`, the runner's entry, which goes through
  `hybridOutcome`; the second call rebuilt the list (about 1024 composite verifications, about 2 s).

## Set aside

- `buildList` in `reference.ts` mirrors `conformance/reference.go` (Codex, reuse): the TypeScript reference is
  independent of the Go one by design (ADR 0034); its try/catch is a frozen anchor of the gate.
- `refLevel` and `refMaxListOps` double `fold.go` `level()` and `maxListOps` (Sonnet, A2): the reference is written from
  the spec text, independent of the shipped code.
- `survives` scans `hs` for each role op without an index or memo (Sonnet, E2): the vectors' pasts hold three or four
  ops; an index would only matter for a future large vector, and the filter lines are frozen anchors.
- `TestRefListSealRules` replays the 1025 ops three times (Sonnet, E3): the S3 replay is what kills `rsealoff`.
- The same ReadFile and Unmarshal pattern lives in five other test files of the package (`attestv2_test.go`,
  `attestwant_test.go`, `invitev2_test.go`, `linkproof_test.go`, `lobby2_test.go`; Sonnet, A1), and the package-level
  `after` has a generic name (A3, but it sits on the frozen rule (a) line): coherence block COH-VEC in `PROGRESS.md`.

## Verified

- Every criterion replayed by the integrator with the gate's own commands after the cleanups (structure, go-protocol,
  ref-mutants 9/9 killed, vitest-protocol 376 tests, code-mutants 1/1, types).
- No frozen anchor changed (the cleanups touch neither the apply blocks, the rule (a) line, the survives line nor the
  buildList try/catch).
- After the code review (two families): rule (b) of `refList.stands` reads §4.9 rule 3(b) as `fold.go` decide does (a
  Remove of the author counts only if by another key, concurrent and standing), with the subtest `readmitted-admin`; a
  `visiting` guard (stack-scoped, `defer delete`) turns a role-op cycle into « vector outside §4.11.8's scope » instead
  of a stack overflow, with `TestRefListCycleOutOfScope`; §4.11.8's scope excludes exits and says only a cycle makes
  the runner fail.
- Hand-replayed mutant outside the frozen 9-entry catalogue (go test -overlay): « precedes » (the old rule (b) line,
  `l.past[o.hash][h] ||` restored) is killed by `TestRefListStandsFiltersNonStanding/readmitted-admin`; with the guard
  removed, `TestRefListCycleOutOfScope` overflows the stack (« goroutine stack exceeds 1000000000-byte limit »).
- Criteria replayed by the integrator on the final tree: structure, go-protocol (3402 tests), ref-mutants 9/9,
  vitest-protocol 376, code-mutants 1/1, types; golangci-lint `./cmd/vectors` 0 issues.
