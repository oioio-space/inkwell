Reviewer: Claude Opus 5.5 (worker)

Scope: `git diff HEAD` of block P2PT2 plus its untracked files (internal/transport/p2p: addrguard.go,
addrguard_internal_test.go, node.go, dial.go, export_test.go, reconnect_test.go, close_scope_test.go,
peerup_ack_test.go). Angles: reuse, simplification, efficiency, altitude; skills go-style-guide, use-modern-go,
goroutine-leak-check. Frozen and untouched: gates/P2PT2.toml, internal/transport/p2p/p2pt2.mutants.toml (all 14 anchors
still found once, go-mutants green below), the plan.

## Applied

- [done] Opus nit, goroutine leak on failure-only paths (goroutine-leak-check). The ordering tests held identify's write on a
  channel the test closed only on its success path: a `Fatal` in between (`expectEventWithin`, `awaitClosed`, the stale
  checks) left identify's re-add (`AddAddrs`) or its response (`SetProtocols`) parked, which synctest reports as a
  deadlock of the bubble instead of the real failure, and the node's `Close` cleanup could wait on it.
  `orderedPeerstore` now closes `release` and `consumeRelease` through `sync.OnceFunc` (`releaseRestore`,
  `releaseConsume`), and both ordering helpers `defer ps.unblock()` right after building it, so the release runs when
  the test body returns, before the nodes' cleanups. Same fix in `checkWriteAtomicWithClear`: the held writer is
  released by a deferred `release(); <-written` (`sync.OnceFunc` again), so the « ClearAddrs neither ran nor waited »
  `Fatal` no longer leaves the writer goroutine parked on `held.release`; the interleaved-failure path still releases
  and waits before `Fatalf`, so its message shows the resurrected address.

## Set aside

- `addrGuard.wanted` mirrors the keys of `Node.want` (a second copy of one fact). Reading `Node.want` from the guard
  would take `Node.mu` from inside identify's `addrMu → guard.mu` path, a new lock order with the node; the mirror is
  the documented choice of the plan (lock order in addrguard.go) and mutants G5-G7 hold each mirror call. Kept.
- `net atomic.Pointer[network.Network]` (pointer to an interface). The host, hence its network, exists only after
  libp2p takes the peerstore, so the value is set once later; an `atomic.Pointer` is the typed idiom (no `atomic.Value`
  assertion). Kept.
- `relays` read without `mu`: it is the node's immutable map, read the same way by `gate` and the other relay checks.
  Kept.
- The three cleanup lines (`n.cancel`, `rm.Close`, `cm.Close`) repeated on the `newAddrGuard` and `libp2p.New` failure
  paths of `New`: the repetition predates the block (it is the existing pattern of that function); folding it is a
  refactor of `New` outside the block's rules. Kept.
- `wrapPeerstore` is a test-only hook in the production `Options`: same pattern as the existing `extra`, set only
  through `export_test.go`. Kept.
- `hideSync{Peerstore: ps, CertifiedAddrBook: ps.(peerstore.CertifiedAddrBook)}` and `orderedPeerstore`'s identical
  split: two lines in two test wrappers with different fields; a shared helper would not shorten either. Kept.
- Efficiency: every write with another TTL, or for a relay, stays lock-free; only `RecentlyConnectedAddrTTL` writes
  (identify after a disconnect, rare) take `mu` and query `Connectedness`. Nothing to change; no hot path (HOT_PATHS)
  touched.
- `AddAddr` and `SetAddr` delegate to the guard's own plural methods (not the inner store's): needed so the singular
  calls are guarded (mutant G10). Kept.

## Verified

Every gate criterion except `candidate` and `simplify-report`, run verbatim from gates/P2PT2.toml on the final tree
(after the fixes above), plus `mise run lint` (golangci-lint, whole module including the package).

| criterion | exit | seconds |
|-----------|------|---------|
| named | 0 | 6 |
| stress | 0 | 22 |
| go-mutants (14 killed) | 0 | 40 |
| inventory | 0 | 5 |
| lint (`mise run lint`) | 0 | 28 |
| go-p2p (979.7 s of tests, heavy.sh slot wait included) | 0 | 1038 |
