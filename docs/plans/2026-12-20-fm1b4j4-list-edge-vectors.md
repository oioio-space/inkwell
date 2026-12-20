# FM1b-4j4 — vectors for a demoted admin, a duplicate op and the sealed list

Tier: standard. Origin: the blind review of FM1b-4j3's code (`gates/FM1b-4j3/REVIEW.md`, findings 1 and 5) and its
`SIMPLIFY.md` (→ FM1b-4j4).

## Defect

Three rules of the member list are normative, enforced by Go, and checked by no vector:

1. **Demoted admin** (§4.11.3, « the author received the admin role in its causal past »). An op whose author was
   made admin in its past and later demoted is *stored*; the fold (§4.9) then gives it no effect. Go does this
   (`protocol/trust/listv3.go`, `integrateV3`). The TypeScript reference has followed the rule since FM1b-4j3, but no
   vector shows it. A reader that wants a *current* admin passes the whole corpus.
2. **Duplicate op** (§6.1). Applying an op the list already holds is a no-op (`list.go`, `apply`: `l.known(h)`).
   The TypeScript reference `admit` has no such skip: it stores the op a second time, which is invisible in today's
   vectors.
3. **Sealed list** (§4.1, §6.1: 1024 ops, sealed). A list with 1024 ops refuses every new op (`ErrTooManyOps`). The
   reference has no seal, and no vector reaches 1024.

## Fix

**Vectors first.** Go's generator (`protocol/cmd/vectors/hybrid.go`) writes them, and Go's two runners
(`TestListV3Vectors` and the conformance reference) check them: the conformance reference unchanged (it reads every file), `TestListV3Vectors` reading `hybrid_seal.json`
too. Both vectors are required at the current step (`enforce`), so no runner can skip them.

- `list-demoted-admin` (in `hybrid.json`). A adds B as admin, then sets B to writer. B's Add of C, whose past holds
  both, is stored; it does not stand, so C has no bound key (`none`). This also includes an op by a device that was
  never admin, which is refused.
- `list-sealed` (in a new file `hybrid_seal.json`). **Wide, not a chain.** A adds 32 devices D1…D32 (prev =
  genesis, one deterministic ML-DSA key each); every other op is a SetRole of A on Di or Dj, role 1, 2 or 3, with
  prev = {Add Di, Add Dj} (2976 distinct ops possible, 990 used): genesis + 32 Adds + 990 SetRoles = 1023 ops, plus
  the 1024th and the 1025th below. Each op's causal past holds at most 3 ops, so the reference's per-op sweep stays
  linear in the list; a 1024-op chain would cost it O(n³), about 10⁹ steps, for no extra coverage (the seal counts
  ops, not depth). One op is given twice: the second copy is « stored » (already held) and does not count. The 1024th distinct op is stored, and the
  1025th is refused.
  - **The duplicate is what makes the count observable.** A reader that stores duplicates seals one op early.
  - **One file of its own** (≈ 7.5 MB of hex). The default test files stay small, and the generator stays the only
    writer. The application binary does not embed `protocol/vectors` (checked: `go list -deps`), so no shipped binary
    grows.

**Then the reference** (`frontend/packages/protocol/reference.ts`):

- `admit` skips an op it already holds;
- it refuses every new op once 1024 are stored;
- the TS test runs the new vectors with frozen verdicts.

**No change** under `protocol/trust` (Go already enforces the three rules). Spec (`docs/protocol/spec.md`): §6.1
« Verdicts » gains the duplicate rule, which Go enforces (`list.go`, `apply`: `l.known(h)`) but the text never stated:
an object already held (same hash), stored or waiting for its parents, is ignored, even on a sealed list, neither stored again nor counted toward the bound nor relayed; and
§4.11.3 cites `#list-demoted-admin`, §6.1 `hybrid_seal.json#list-sealed`.

## Proof (gate `gates/FM1b-4j4.toml`)

- **Regeneration.** `vectors-regen` regenerates the corpus byte for byte.
- **Go runners.** `TestListV3Vectors` and the conformance reference pass on the new vectors.
- **Go mutant.** The seal check `>=` turned into `>` in `list.go` is killed by `list-sealed` (the vectors bite Go too).
- **TS test.** It names each new vector with its frozen verdicts.
- **TS mutants.** No duplicate skip, no seal, seal off by one, seal checked before the duplicate (S2 re-applies a
  held op to the sealed list), « current admin » instead of « received admin » — all killed.
- **Types and inventory.**

## Sources

- Wycheproof keeps large test groups in their own files, so that a runner loads only what it needs:
  https://github.com/C2SP/wycheproof (`testvectors_v1/`).
- C2SP CCTV publishes ML-KEM and ML-DSA vectors at full size, plus « accumulated » vectors (a hash over thousands of
  generated cases) when the files would be too large: https://c2sp.org/CCTV/ML-KEM and the method in https://words.filippo.io/accumulated/ (outputs hashed into one accumulator, checked in as a single digest; no debugging insight on failure).
  - **Accumulated form: set aside.** It would need ML-DSA *signing* in the TS reference, which is a second signer to
    review, only to save one deterministic file.
- RFC 8032 and FIPS 204 test-vector practice: inputs in hex, expectations explicit.

## Alternatives set aside

- **A smaller seal in a vector context** (« max_ops »): set aside. The bound is fixed by the spec, and a knob would
  test a different rule.
- **Seal checked only in Go unit tests:** set aside. The reference would stay without a seal, so the rule would have
  only one implementation checked.
