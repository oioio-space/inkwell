# PQ1b — /simplify and review notes

Scope: `pqSecurity` (libp2p TLS wrapped with `requireHybridKEX` in `SecureInbound`/`SecureOutbound`), one shared
security option for node and relay, Noise removed, the test-only `onSecured` hook, the spec and the docs that named
Noise, the subtest « TCP and Noise » renamed « TCP and TLS ».

## Applied

- One predicate for every transport: QUIC by the gater (PQ1a), TCP and relay circuits inside the security layer;
  no classical security protocol is offered, so multistream-select cannot be steered to one.
- One `libp2p.Security(` call shared by node and relay (the `nonoise` criterion counts it).
- The plain-dial helper reuses the 10 s `wait` constant instead of a new timeout literal.

## Cross-family code review (DeepSeek, 2026-12-05, REJECT) — refuted item by item

The bundle held the diff only, not the unchanged `requireHybridKEX` (PQ1a); the review guessed its body.
1. « requireHybridKEX checks only the cipher suite. » False: it refuses unless `HandshakeComplete`, not `DidResume`,
   and `CurveID == tls.X25519MLKEM768` (`pqlink.go`, PQ1a); the four classical-refusal tests go red when the check
   is disabled (recorded during TDD).
2. « Resumption not disabled. » go-libp2p disables session tickets on both sides (`p2p/security/tls/crypto.go:99`,
   `p2p/transport/quicreuse/listener.go:56`), and a resumed session is refused anyway (`DidResume`);
   `TestResumedLinkKeepsHybrid` (PQ1a) covers it.
3. « Test helpers could hide a regression. » The refusal tests run real classical peers (`GODEBUG=tlsmlkem=0`
   subprocesses) and assert `errors.Is(err, errClassicalKEX)`; no test fakes a ConnectionState for acceptance.
4. Minor: `_ = c.Close()` on refusal — the error is irrelevant once the link is refused; kept.

## Gate note

PQ1a's frozen gate names `TestLoopbackSmoke/TCP_and_Noise`; that subtest is now « TCP and TLS » (PQ1b names it), so
PQ1a's gate is superseded by PQ1b's for that subtest.
