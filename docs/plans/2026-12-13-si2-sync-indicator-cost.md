# SI2 — the sync indicator must not freeze the pages when many documents arrive (standard)

Found on 2026-12-13 while diagnosing FM1a (`PROGRESS.md`, block SI2). Rigour: standard (the indicator reads, it
writes nothing; no automatic write on several devices).

## 1. Defect and root cause (measured)

250 files of 14 KB found in Alice's folder: nothing in Bob's list after 249 s, while the transport delivered all of
it in 1.3 s. CPU profiles of both pages: 158 s of 176 s sampled in `A.hasHeads`, called by `peerSyncState`
(`frontend/src/net/syncIndicator.ts`) from `Workspace.refreshSync`, which runs on every sync event, every
`heads-changed` and every handle turning ready. Evidence: `~/inkwell-archive/2026-12-13/SI2-stall/`.

Probe (Node, `@automerge/automerge` of the lockfile, 250 documents of 14 KB, 2026-12-13):

| theirs vs mine | `hasHeads` ×250 | `getHeads` + `sameHeads` ×250 |
|---|---|---|
| equal (the steady state of every synced document) | 749 ms | 0.8 ms |
| empty (nothing heard yet) | 0.1 ms | 0.2 ms |

Second probe (2026-12-13, after CI run 49095150274 of the FM1a2 candidate: shard 4's pages starved, clicks and typing
past their budgets, with three 1 MiB files left by earlier tests and shared by FM1a's discovery): on a document
*loaded from its bytes*, as the page holds it, `hasHeads` on its own heads costs 5.8 ms at 14 KB and **285 ms at
1 MiB, on every call** (no caching inside Automerge until the next change, after which it costs 0.05 ms). Three
synced 1 MiB documents make every refresh cost about 850 ms. The tests therefore build their documents by load.

`hasHeads(doc, heads)` on heads the document holds costs about 3 ms for 14 KB: it resolves each head in the change
graph rather than comparing with the current heads. So every refresh costs about 3 ms per synced document, and a
burst of N arrivals makes O(N) refreshes over O(N) documents: quadratic in the number of documents. The cause is the
order of the tests in `peerSyncState`: « behind » (`hasHeads`) is asked before the cheap equality that settles
the common case.

## 2. Fix

1. **Equal heads settle a document first.** A document whose heads equal the peer's last heads is neither behind
   nor sending (equal heads ⇒ `hasHeads` true and `sameHeads` true), so `peerSyncState` drops it before the
   behind test. Same verdict by construction; `hasHeads` runs only on documents that really differ.
2. **Verdict kept per document snapshot.** For the documents that differ (« sending » while a peer catches up),
   `hasHeads(mine, theirs)` is remembered in a `WeakMap` keyed by the document object (Automerge documents are
   immutable snapshots: a new object after each change, so an entry can never be stale and goes with its snapshot)
   and the joined heads of the peer. Repeated refreshes over unchanged documents cost a map lookup.
3. **A dead line removed** (found while measuring the gate): SI1's mutant SI1-ScopeKept (drop `#heard.clear()` in
   `WailsNetworkAdapter.scopeChanged`) survives on `main`. Since NI2br (`4ff839b`) `scopeChanged` restarts every
   announced peer, `#restart` calls `#gone`, which deletes that peer's heard heads, and heads are only heard from an
   announced peer (`#hear`, `#shared`): the separate clear did nothing. It is removed and the mutant retired with
   that reason; SI1-A's test still turns red when the restart loop is removed (replayed 2026-12-13).

Not retained:
- **`sendingCount` reusing `refreshSync`'s states** (first draft): with 1 and 2 a second evaluation costs about a
  millisecond, so it removes no cause, and it would need its own test and mutant (review round 1, finding 3);
- **coalescing refreshes to one per frame** (the track in `PROGRESS.md`): with 1 and 2, a refresh over 250
  documents costs about a millisecond, so batching would add latency and a new asynchronous path to the SI1 display
  rules (DS-1..DS-5, model-tested synchronously) without removing any cause. The measure of §3 closed it:
  SI2-E2E-1 passes in 19 s with the fix alone, so refresh counts are not a remaining cost;
- **automerge-repo's sync state (`sharedHeads`)**: [samod](https://docs.rs/crate/samod/0.11.0/source/src/peer_connection_info.rs)
  exposes per-peer shared heads for this purpose, but the JS repo in use does not expose it on the handle, and the
  heads heard by the adapter (SI1, model `SyncIndicator.tla`) are the observable the indicator is proved on. The
  equality-first order is the same idea as comparing shared heads with local heads.

## 3. Proof (gate `gates/SI2.toml`)

- **SI2-1** the first `peerSyncState` (cold, nothing cached) over 250 synced documents of 14 KB stays under 50 ms (before: about 750 ms; after:
  about 1 ms; a margin of 50 on each side).
- **SI2-2** fast-check: on random documents (linear and merged, two heads) and random heard heads (equal, older,
  unknown, empty, absent, two heads in reverse order, duplicated heads), the new
  `peerSyncState` gives the verdict of the SI1 rule written plainly in the test (reference oracle), including the
  same document object evaluated against different heard heads (the cache key).
- **SI2-4** (W108) one `peerSyncState` over 1000 synced documents of 14 KB stays under 100 ms: a 300-file Typst
  template, and well beyond it, never stalls the indicator.
- **SI2-5** one `peerSyncState` over three synced documents of 1 MiB loaded from bytes stays under 50 ms (before:
  about 850 ms).
- **SI2-3** a second refresh over 250 unchanged documents that are ahead of the peer's heads stays under 50 ms
  (the cache of fix 2).
- **SI2-E2E-1** (`frontend/e2e/si2.spec.ts`) the reproduction: 250 files of 14 KB found in Alice's folder all reach
  Bob's list within 60 s, then both headers say « Synchronisé ». Red before the fix (nothing in 249 s).
- Mutants (`scripts/netsim/mutants.toml`, block SI2): SI2-NoShortcut (no equality first) caught by SI2-1;
  SI2-NoCache (cache bypassed) caught by SI2-3; SI2-CacheIgnoresTheirs (key without the heard heads) caught by
  SI2-2. SI1's mutants stay caught (`netsim:mutants -- SI1`), their anchors moved with the code where needed.
- No regression: SI1's named tests, `fe:check`, the impaired netsim scenarios 5 and 6 with clause SI1 (the block
  touches synchronisation, PC1b).
