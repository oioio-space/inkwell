Reviewer: Claude Opus 5.5 (integrator)

Scope: `git diff HEAD` of block P2PT3 (internal/transport/p2p: addrguard.go, node.go, dial.go, upgrade.go, dcutr.go, and
the two spec test files with their freeze guards removed). Angles: reuse, simplification, efficiency, altitude; skills
go-style-guide, use-modern-go. Frozen and untouched: gates/P2PT3.toml, internal/transport/p2p/p2pt3.mutants.toml (T1-T5
anchors found once each, go-mutants green), the plan.

## Applied

- [done] Altitude: every call of the host's Connect in the package (Node.Connect, Node.dial, dialDirect and the hole
  punch's exchange) now goes through one method, `Node.connect`, which pins the call's addresses for its duration. The
  fix sits where the cause is, between the host's TempAddrTTL write and identify's sweep, in the local form of
  go-libp2p #1992 (dial with explicit addresses), instead of a retry or a longer TTL at each call site.

## Set aside

- Pin of an empty address list: `pin` still records an empty entry, and `unpin` removes it. Returning a no-op early
  would save one map write per address-less Connect. That call is not on a hot path, and the extra branch would move
  mutant anchors, so it is kept as is.
- `pins map[peer.ID][]*[]ma.Multiaddr`: the pointer is the per-call identity that lets concurrent pins of one peer
  be removed independently (P2PT3-2). A counter-based token would add a field and buy nothing. Kept.
- `Addrs` takes `pinMu` on every call, including calls with no pin. It is a leaf lock over one map lookup, the swarm
  calls `Addrs` once per dial and not per packet, and `internal/transport/p2p` is not in HOT_PATHS. Kept.
- `punchService.hostConnect` is a function field, not a `*Node`. Holding the node would widen the service's view of
  it; the field keeps `newPunchService`'s signature and its lifecycle fixture unchanged.

## Verified

- Gate criteria, run verbatim by the implementer: named, stress, structure, go-mutants (T1-T5 killed), go-p2p
  (`-race`, P2PT2 tests green) and inventory, all exit 0.
- Plan § 1.1 second symptom replayed by the code reviewer: TestUpgradeLateLinkClosed/kept_renewed_circuit, 4 parallel `-race` copies x100, 400/400.
