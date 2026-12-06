# PQ1d1 — /simplify and review

Diff reviewed: protocol/sig/composite.go (+ tests), internal/identity/device.go (+ tests, mutant catalogue),
conformance reference decoder, vectors generator marks, TS reference (@noble/post-quantum 0.7.1), ADR 0008 table,
CHANGES.md, deadcode baseline.

## Reuse, simplification, efficiency, altitude

- Key files share one generic loader (`keyKind[K]`, `loadOrCreate`, `load`, `create`, `install`) instead of a second
  copy for the ML-DSA key: kept.
- Sizes come from `protocol/limits.go` and `crypto/mldsa`, no literal: kept.
- `VerifyCompositeContext` exists only for the RFC 10073 Appendix E vectors (raw context); protocol objects use
  `VerifyComposite`. Kept: the RFC vectors are the interoperability proof.

## Applied

- `domainContext` refuses a domain holding '/' or NUL (spec §20.4), when signing and when verifying: the composite
  verifier is public reusable API in the `protocol` module, so it enforces the registry rule itself. Test
  `TestCompositeRefusesDomainWithSlashOrNUL`.

## Cross-family code review (2026-12-06)

DeepSeek: ACCEPT, no finding. Gemini 3.1 Pro (OpenRouter): ACCEPT WITH CHANGES, four minors:

- « ML-DSA half not hedged: Sign gets a nil reader »: wrong. Go 1.27's `crypto/mldsa` `PrivateKey.Sign` ignores
  its reader and signs hedged with internal randomness; `SignDeterministic` is the deterministic form (go doc and
  `src/crypto/mldsa`). Comment kept.
- « Constant names `MLDSA65SignatureSize` may not exist »: wrong, the code compiles and tests pass on Go 1.27.4.
- « `install`'s deferred temp-file removal can turn a success into an error »: rejected, the behaviour is right. The
  temp file holds a copy of the private key; when it cannot be removed, a second copy stays on disk, which the user
  must hear about. The installed key is intact and the next start loads it. [done]
- « `Device.Sign` (v1) does not enforce the domain rule »: pre-existing v1 signer, out of scope; its domains are
  constants of the code.

## Mutation

gremlins on protocol/sig: 100 % efficacy. Go mutant catalogue `internal/identity/pq1d1.mutants.toml`: S1–S6, I1–I5
all killed.
