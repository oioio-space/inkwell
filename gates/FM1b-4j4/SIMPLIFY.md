# FM1b-4j4 — /simplify

Reviewer: Claude Opus (blind code review, simplify angles: reuse, simplification, efficiency, altitude), with the
integrating session

Scope: the diff of the block:
- `protocol/cmd/vectors/hybrid.go`, `main.go`, `hybrid_test.go`;
- `protocol/trust/v3_vectors_test.go`;
- `protocol/vectors/hybrid.json`, `hybrid_seal.json`;
- `docs/protocol/spec.md`;
- `frontend/packages/protocol/reference.ts`, `list.fm1b4j4.test.ts`, `hybrid.fm1b4j3.test.ts`, `conformance.test.ts`,
  `fm1b4j4.mutants.toml`.

## Applied

- [done] The reference's `admit` now sweeps the op's causal closure, not the whole list. This is the efficiency and
  altitude fix: every rule reads only that past, and it removes the O(n²) fill of the sealed list.
- [done] The Lamport check reads the parents through the same `byHash` map as the parent check, not with a second scan.
- [done] S1 no longer replays `hybrid_seal.json` through `reference()`, which C1 already does.
- [done] `applyOp` replaces `tryAdmit`, so there is one entry point for the list runner and for the tests. Its outcome
  `held`/`stored`/reason is what S2 needs to tell an ignored op from a refused one.

## Set aside

- [obsolete: about 1M string comparisons over the whole list, negligible next to signature verification] An O(n)
  `stored.some` per op. A `Set` kept alongside the list would need a second argument at every call of `applyOp`.
- [obsolete: milliseconds once the closure sweep is in] Rebuilding the 1024-op list in S1, S2 and S3. Sharing one list
  would couple the tests.
- [obsolete: S2 needs a single-op entry point] Not exporting `Op`, `op` and `applyOp`.
- [obsolete: C2SP CCTV-style accumulated vectors would need an ML-DSA signer in the TS reference (plan)] Generating the
  sealed list at test time instead of committing `hybrid_seal.json` (7.3 MB, not embedded in any shipped binary).

## Verified

- Gate criteria rerun by the integrating session after the fixes: structure, go-protocol, go-mutants (`gseal` killed),
  vitest-protocol, code-mutants (5 killed) and types.
- The FM1b-4j3 trust_list mutants still find their anchors, which are in unchanged code.
