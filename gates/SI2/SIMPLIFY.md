# SI2 — /simplify review of the block's diff

Reviewer: Claude Opus 5.5 (integrating session), inline: one source function and its cache (`syncIndicator.ts`), one
dead line removed (`WailsNetworkAdapter.ts`), three new mutants and three re-anchored ones, one test timeout.

## Applied

- The cache lives next to the rule it serves (`holds` in `syncIndicator.ts`), not in the workspace or the adapter:
  `peerSyncState` stays a pure function of what it is given, and the cache is invisible to its callers (SI1's model
  test and its mutants run unchanged).
- The dead `#heard.clear()` of `scopeChanged` is removed rather than kept « for safety »: one place forgets heard heads
  (`#gone`), and the comment says why nothing survives the new epoch (plan §2 point 3; SI1-ScopeKept retired with
  that reason).
- The cost suite gets a 60 s test timeout for building its documents by load (seconds; 12 s for SI2-1 under
  fe:check's parallel load, where the 5 s default failed the gate's first run); every measured ceiling on the
  peerSyncState calls is unchanged.

## Set aside

- Reusing `sameHeads`'s sorted join as the cache key through a shared helper: `sameHeads` compares two arrays and
  checks the length, the key serialises one; a helper would save one expression and couple two different jobs.
- Coalescing refreshes to one per frame, and `sendingCount` reusing `refreshSync`'s states: plan §2 « Not retained »
  (no cause left once a refresh costs about a millisecond; each would need its own proof).
- Bounding the per-snapshot map: it holds one entry per distinct heard heads for that snapshot, a handful at most
  (one per peer and per heads it reported while the snapshot was current), and goes with the snapshot.

## Verified

- Reuse: `sameHeads` and `A.getHeads` reused. The other `A.hasHeads` callers (`editor/amSync.ts` `rebaseWaiting`,
  `history/gutter.ts` `sinceHeads`, `history/normalize.ts` `cover`) work on the open document only, once per open or
  per remote batch, mostly right after a change (0.05 ms): not the O(documents × events) shape of the stall, so no
  shared cache. Residual: `sinceHeads` and `cover` on a 1 MiB document unchanged since load pay about 285 ms once at
  opening → LF1 (large files: measure the opening of a 1 MiB file and its history).
- Efficiency: a synced document costs one `getHeads` and one sorted comparison; `hasHeads` runs once per snapshot and
  heard heads. Measured: SI2-1 (250 × 14 KB), SI2-4 (1000 × 14 KB), SI2-5 (3 × 1 MiB loaded) under their ceilings,
  against 798, 3160 and 775 ms before.
- Altitude: the cost was in the rule's order of tests, fixed there; the stall's other suspects (transport, discovery)
  were measured as not the cause (plan §1: transport delivers in 1.3 s).
- Mutation: SI2-NoShortcut, SI2-NoCache, SI2-CacheIgnoresTheirs caught; SI1's 13 live mutants caught on the new code
  (M-IgnoreRemote, M-SentIsAcked, M-QueueOnly re-anchored on the new lines with the same meaning).
