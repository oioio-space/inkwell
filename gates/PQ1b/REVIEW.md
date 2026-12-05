**Gate review: PQ1b — TLS 1.3 hybrid on TCP and relay circuits, Noise removed**

The gate closes a concrete downgrade (blocking UDP forced a classical TCP+Noise path) by wrapping the libp2p TLS security transport with a predicate that checks the negotiated key‑exchange group on every incoming and outgoing secure connection. Noise is removed from both the node and the relay, leaving a single security option. The acceptance tests cover peer‑to‑peer TCP, relay circuits, simultaneous hole‑punch, classical‑only peers, Noise‑only peers, and the absence of Noise in the protocol offering.

---

### 1. Can the slice pass while some path stays classical?

No. Every link that carries application data goes through the host’s security upgrader, which for TCP and circuits is the wrapped TLS 1.3 transport.

- **Direct TCP, hole‑punched TCP (DCUtR), inbound and outbound**: The `pqSecurity` wrapper’s `SecureInbound`/`SecureOutbound` calls `requireHybridKEX` against the `*tls.Conn` before returning the connection. The upgrader hides the secure conn from the connection gater, but the wrapper runs inside the security transport itself, so no classical handshake can succeed.
- **Relay circuits**: The circuit v2 client runs the host’s own upgrader on the relayed stream; the same TLS wrapper applies end‑to‑end. The relay operator sees only TLS records.
- **Node‑relay link**: The relay is built from the same codebase, shares the single `libp2p.Security` call (enforced by `nonoise`), and therefore applies the identical wrapper. A classical connection to or from the relay is refused.
- **Protocol negotiation**: Because only `/tls/1.0.0` is offered (and Noise is never advertised), an active attacker cannot strip TLS or force a downgrade. The multistream‑select step completes before the security handshake, leaving no window for classical bytes.

The tests that use a classical‑only helper (`GODEBUG=tlsmlkem=0`) prove that such peers are refused in every direction (outbound, inbound, through a relay). The simultaneous‑connect test covers the DCUtR code path under TLS. Consequently, no path exists where the application can communicate without the hybrid key exchange.

### 2. Can a named test pass with the check removed?

No, the suite as a whole would fail. The refusal tests (`TestClassicalOnlyTCPPeerIsRefused`, `TestClassicalTCPPeerDialingUsIsRefused`, `TestClassicalPeerThroughRelayIsRefused`) all assert a specific sentinel error `errClassicalKEX` via `errors.Is`. Removing the `requireHybridKEX` check means a classical handshake either succeeds (no error) or fails with a different, non‑matching TLS error (e.g., handshake failure). The assertions would not find `errClassicalKEX`, causing those tests to fail. The positive tests (`TestTCPLinkIsTLSHybrid`, etc.) might still pass if both sides support hybrid, but the overall named‑test run would not. Thus the gate correctly guards against an accidental removal of the predicate.

### 3. Missing criteria

The following gaps were noted; none are blocking or major.

- **Fuzz testing (minor)**: The new `pqSecurity` wrapper and the removal of Noise change the bytes on the wire (multistream‑select answers, TLS ClientHello). No fuzz test targets malformed security protocol messages or the wrapper’s interaction with the upgrader. The risk is low given the simplicity of the wrapper and the extensive integration tests (netsim, repeated named tests under race), but a fuzz test would be a prudent addition.
- **Explicit relay‑listener test (minor)**: The gate relies on the relay sharing the same security transport as the node. While `nonoise` ensures a single `libp2p.Security` call, there is no dedicated test that a classical client dialing the *relay’s* TCP listener is refused. The relay’s inbound behaviour is implicitly verified because the shared wrapper code is exercised by the node tests, but a direct relay‑facing test would increase confidence.
- **Docs‑criterion “DOIT” convention (minor – gate meta)**: The `docs` check searches for a paragraph containing “DOIT” as a normative marker. If the specification document does not consistently use that convention, the check could silently pass without the required statement. This does not affect the code under test, but the gate’s own validation could be made more robust.

### Rank summary

| Issue | Severity                                                                 |
|-------|--------------------------------------------------------------------------|
| No classical bypass path exists | –                                                                     |
| Named tests fail without the check | –                                                                     |
| No fuzz testing on new wire formats | **Minor**                                                            |
| No relay‑specific inbound refusal test | **Minor**                                                            |
| Fragile “DOIT” docs marker | **Minor** (gate tooling)                                              |

**Verdict: ACCEPT**

The gate is sufficient to guarantee that every QUIC, TCP, and relay circuit link negotiates X25519MLKEM768 or is refused. No classical path remains, the named tests are responsive to the security check, and any missing criteria are minor, do not undermine the guarantee, and can be addressed in follow‑up work.
