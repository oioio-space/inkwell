# PQ1a — /simplify and review notes

Scope: `internal/transport/p2p/pqlink.go` (requireHybridKEX, errClassicalKEX), the gater check in `gate.go` for node
and relay, the relay's `Log` option, the spec text (`docs/protocol/spec.md` §1.4.3, §2 L1, `CHANGES.md`), the
classical-only helper node for tests (`INKWELL_P2P_KEX_CHILD`).

## Applied

- One predicate, one place: the gater's `InterceptUpgraded` calls `requireHybridKEX` for every QUIC connection,
  inbound and outbound, node and relay; the connection never reaches the swarm when refused (no stream, no data).
- Refusals are logged with their reason only, never a peer id or an address.
- The benchmark dials a fresh responder per iteration (the per-address handshake limit refused the 17th dial).

## Cross-family code review (DeepSeek, 2026-12-05, REJECT) — each item answered

1. « DoS amplification: a classical handshake completes before the refusal; set CurvePreferences instead. » Not an
   amplification: a classical handshake costs the responder less than the hybrid one it accepts, and the existing
   per-address handshake limit (16 at once, one back every 5 s) bounds both. Setting `CurvePreferences` needs a patch
   of go-libp2p's QUIC TLS config, which the plan excludes; kept as an option for UP1 if a measure ever shows a cost.
2. « Active downgrade: block UDP and the node falls back to TCP + Noise (classical). » True, and known: TCP and relay
   circuits are PQ1b's slice, next in order → PQ1b. PQ1a does not make that path weaker than it is today; the
   post-quantum guarantee holds on every path only once PQ1b merges.
3. « The happy-path test passes with the check removed. » By design: the four refusal tests fail when the check is
   removed (red first, recorded); the happy path proves the hybrid group is negotiated, not that the check runs.
4. « The refusal reason names the negotiated curve. » A local log line; no peer receives it. Kept for diagnosis.
