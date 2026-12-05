## Review of PQ1a gate

### Direct answers

1. **Can the slice pass this gate while a classical‑only link still gets through?**  
   Yes, in at least these ways:
   - **TCP / relay circuits not over QUIC** – these are out of scope by design (PQ1b), so a classical link over TCP would pass while the gate succeeds. This is intentional but worth noting.
   - **Session resumption** – TLS 1.3 can resume a session without a fresh key exchange, yielding `CurveID = 0`. The predicate `requireHybridKEX` would reject that, but the gate does **not** test resumption at all. If the implementation accidentally omits the check for resumed connections, or if the system is configured to allow resumption and the check breaks it, a classical resumed session could slip through or cause a denial‑of‑service; either way the gate would not catch it.
   - **Incoming connections** – the named tests exercise only the dial side (our node dials a classical peer, or our node is classical). There is no test where an external classical peer dials **our** listener and we refuse it. An implementation that only enforces the gater on the dial side would pass the gate, leaving the listener open to classical handshakes.
   - The lobby/invitation link is not mentioned and may use another transport.

2. **Are the named tests able to fail for the right reason, or could a stub pass them?**  
   The tests, as described, would be integration tests (real nodes, helper subprocesses) and thus **able** to fail if the predicate is missing or bypassed. However, the gate’s static `docs` criterion only verifies that the test *source* contains the string `errClassicalKEX`; it does not check that the test actually asserts the error or that it would fail when the code is wrong. A developer could write a stub test that always passes but contains the sentinel (e.g., in a no‑op or a comment) and the gate would still pass. This is a minor weakness in the gate’s design.

3. **Is any criterion missing for peer bytes (downgrade, HelloRetryRequest)?**  
   No. The post‑handshake predicate on the final `ConnectionState` covers any downgrade (including HRR) because the attacker can only influence the negotiated group; the final `CurveID` will be classical and the connection is refused. No peer‑byte parsing is needed.

4. **Are caps and timing sane?**  
   Yes. Individual caps are at least twice the measured time (where measured), and the sum is 2560 s of the 2700 s budget – a 140 s slack. The new “named” tests have a 300 s cap with a policy to re‑split if the actual time exceeds half that cap. No cap is obviously unrealistic.

### Findings

| Severity | Finding |
|----------|---------|
| **Blocking** | **Session resumption is not addressed.** The spec states any link that negotiates a curve other than X25519MLKEM768 must be closed, and the predicate checks `CurveID`. In TLS 1.3, a resumed handshake that uses a PSK without key exchange reports `CurveID = 0`. The implementation would therefore reject valid resumed connections (even after a hybrid handshake), breaking a standard TLS feature. The gate includes no test for session resumption and the spec does not define the intended behaviour. This must be clarified and tested. |
| **Major**    | **No test for incoming QUIC connections.** The named tests only cover the dial side. An implementation that only enforces the gater on outgoing connections would pass the gate, yet a classical peer could still dial our listener and succeed. A test where an external classical peer connects to our listener is required. |
| **Major**    | **No regression test for TCP transports.** The gater is meant to apply *only* to QUIC links; if the implementation wrongly applies it to all connections (fail‑closed), it will break TCP (which is still allowed to be classical in this slice). The gate does not verify that TCP connections still succeed. Existing p2p tests may catch this, but the gate itself does not require it. |
| **Minor**    | **Test quality validation is weak.** The `docs` criterion greps for `errClassicalKEX` in test bodies but does not check for actual assertions. A stub test that contains the string but performs no real check would satisfy the gate. |
| **Minor**    | **Tight overall time budget.** The sum of caps leaves only 140 s headroom; if several tasks approach their caps the total might exceed 45 min. The generous per‑task margins make this unlikely, but the margin is thin. |
| **Minor**    | The relay test may not cover a classical client dialing the relay *listener* directly; however, the described test likely covers that by making the client use a classical QUIC link to the relay. No change required. |

### Verdict
**ACCEPT WITH CHANGES**

The core approach – a post‑handshake predicate on QUIC connections – is sound. However, the gate must be strengthened to close the blocking and major gaps above before it can be considered dependable. Minimally:
- Define the policy for session resumption (either disable it, or update the predicate to allow `CurveID = 0` when a valid PSK is used) and add a corresponding test.
- Add a test that an incoming classical QUIC connection is refused by our listener.
- Add a test or lens that verifies non‑QUIC (TCP) transports are still functional and not rejected by the new gater.
