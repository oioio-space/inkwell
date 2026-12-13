# SI2 — cross-family review of the plan and gate before the freeze

Reviewer: Gemini (gemini-3.8-flash, API key), two rounds, 2026-12-13.

## Round 1 — Verdict: reject

1. **Major**: `frontend/src/net/syncIndicator.cost.test.ts:49-50` and `59-60` (`SI2-1`, `SI2-4`) — Unmeasured call warms the cache, letting `SI2-NoShortcut` survive.
   `expect(peerSyncState(o)).toBe("synced")` runs immediately before `elapsed(() => peerSyncState(o))`. If equality-first is removed (`SI2-NoShortcut`), line 49 calls `hasHeads` on all 250 documents unmeasured and populates the WeakMap cache. Line 50 then hits the cache in < 1 ms (< 50 ms threshold). `SI2-1` will pass, `SI2-NoShortcut` will not be caught, and gate criterion `mutants` will fail. The first call itself must be measured.

2. **Major**: `frontend/src/net/syncIndicator.cost.test.ts:60-120` (`SI2-2`) — Multi-head documents, unordered heads, and duplicates are never generated.
   `histories` constructs strictly linear commit chains (`A.change(versions[k])`), where every version has exactly one head. The fast-check property never generates documents with multiple heads (merges), unordered head arrays (e.g. `["h2", "h1"]` vs `["h1", "h2"]`), or duplicate heads. The cache key string serialization for complex heads is completely unverified against the oracle.

3. **Minor**: `syncIndicator.cost.test.ts` & `gates/SI2.toml:criteria[1]` — Missing test and mutant for `sendingCount` re-evaluation.
   Plan §2.3 specifies that `sendingCount` must count states already computed by `refreshSync` instead of re-evaluating each peer. There is no test or mutant verifying that `sendingCount` avoids re-invoking `peerSyncState` over all documents.

4. **Minor**: `gates/SI2.toml:123-127` (`NI-SI1`) — Exit code check omitted.
   Unlike `vitest`, `mutants`, and `e2e`, the Python script in `NI-SI1` only checks `if bad:`, omitting `int(sys.argv[1])`. If `mise run e2e:netsim:impaired` crashes or exits non-zero while leaving valid result files, the criterion can pass falsely.
Answers: (1) SI2-1 and SI2-4 now time the first, cold call; (2) SI2-2 adds a merged two-head version, heads in reverse order and duplicated heads; (3) the sendingCount change is dropped from the plan ("Not retained"); (4) NI-SI1 checks the netsim exit code.

## Round 2 — Verdict: accept

### Assessment of Block SI2

1. **Root cause and fix at the root:** Proven. The CPU profile (158 s / 176 s in `A.hasHeads`) and microbenchmark (749 ms vs 0.8 ms for 250 equal docs) confirm that evaluating graph reachability on identical heads is the bottleneck. The O(N) refresh calls during N incoming files turn this into an O(N²) freeze. Settling equal heads via `sameHeads` before `hasHeads` drops the steady-state refresh cost by ~1000×, directly eliminating the freeze.
2. **Equivalence with SI1 rule:** Strictly preserved for all inputs:
   - *Guard conditions:* `!o.announced` and `mine === undefined || theirs === null || docs.length === 0` continue to exit early to `"offline"` and `"checking"` before any head checks.
   - *Mathematical equivalence:* In Automerge, $sameHeads(heads(doc), theirs) \implies hasHeads(doc, theirs)$ always holds (a snapshot contains its own heads). By contraposition, $\neg hasHeads \implies \neg sameHeads$. Hence, dropping docs where `sameHeads` holds removes zero `"behind"` candidates. Any remaining doc with `!hasHeads` yields `"behind"`; otherwise, if any remaining doc exists, it yields `"sending"`; if none remain, `"synced"`.
   - *Unordered heads:* `sameHeads` sorts both arrays lexicographically, correctly treating reordered heads as equal.
   - *Duplicated heads:* Length mismatch prevents equal-heads dropping; reachability succeeds, keeping the verdict as `"sending"` (matching reference behavior).
   - *Empty heads:* `[]` vs `[]` settles as equal (`"synced"`), while `['h']` vs `[]` treats root reachability correctly (`"sending"`).
3. **Gate robustness and reliability:**
   - *Cannot pass without fix:* SI2-1 (50 ms threshold vs ~750 ms cold), SI2-4 (100 ms threshold vs ~3000 ms), SI2-3 (50 ms threshold vs ~750 ms), and SI2-E2E-1 (60 s timeout vs 249 s stall) all reliably fail on unoptimized code.
   - *Flakiness immunity:* Cold measurements have generous margins (30×–50× headroom against 1–3 ms actuals). Stale files (`vitest.json`, `e2e.json`, `netsim` result files) are purged before execution. E2E runs with `--workers=1 --retries=0`. All gate commands propagate exit codes via `rc` into Python assertions.
4. **Mutants and tests:** Each part of the fix is bound to an exact mutant (`SI2-NoShortcut` -> SI2-1, `SI2-NoCache` -> SI2-3, `SI2-CacheIgnoresTheirs` -> SI2-2), and all SI1 mutants remain guarded by `si1-mutants`.

---

### Round-1 Findings Follow-up

1. **Unmeasured first call warming cache (SI2-1 / SI2-4):** Addressed. In both tests, `peerSyncState(o)` is executed and timed solely inside `elapsed(...)` on cold document snapshots.
2. **Merged / unordered / duplicated heads (SI2-2):** Addressed. `histories` builds a 2-head merge (`versions[4]`), and the property generator explicitly exercises `"reversed"`, `"duplicated"`, `"empty"`, `"none"`, and `"unknown"`.
3. **`sendingCount` untested:** Addressed by elimination. The plan explicitly discarded mutating `sendingCount` (§2, "Not retained"), leaving it untouched and relying on the now-sub-millisecond `peerSyncState`.
4. **`NI-SI1` ignored exit code:** Addressed. `rc=$?` is captured and validated via `int(sys.argv[1])` before checking scenario clauses.

---

### Minor Advisory Finding

1. *(Minor — `frontend/src/net/syncIndicator.ts`)* **Cache key normalization for heard heads:** When caching `hasHeads(mine, theirs)` in the `WeakMap`, normalize `theirs` (e.g. `[...theirs].sort().join(",")` rather than raw `theirs.join(",")`). While an unsorted key is sound (a miss merely falls back to `A.hasHeads`), sorting avoids unnecessary cache misses when merged heads arrive in varying order from different peers.
Minor advisory taken into the code: the cache key joins the sorted heard heads.

## After the review, before the freeze

Added from new evidence (CI run 49095150274, shard 4 starvation; probe in plan §1): SI2-5 (three loaded 1 MiB
documents) and test documents loaded from bytes. Both only add cases to the gate the reviewer accepted; no criterion
was removed or relaxed.

## Code review after the smoke — Verdict: accept

Gemini (gemini-3.8-flash), 2026-12-13, on the code diff after SI2-E2E-1 passed (19 s):

### 1. Correctness of `peerSyncState` and cache safety
- **Verdict equivalence:** For every input `d`, if `sameHeads(A.getHeads(d.mine), d.theirs)` is true, $d.\text{theirs}$ contains identical heads to `getHeads(d.mine)`. Because an Automerge document unconditionally holds its own current heads, `A.hasHeads(d.mine, d.theirs)` is mathematically guaranteed true. Therefore, filtering out documents where `sameHeads` is true before the behind check (`!holds(...)`) can never change the verdict:
  - If any document in `differ` lacks heard heads, it returns `"behind"`, identical to SI1.
  - If none lack heard heads, `differ.length > 0` is identical to `known.some(!sameHeads)`, returning `"sending"`, or `"synced"` if empty.
- **Snapshot immutability and identity:** `@automerge/automerge` documents are immutable CRDT snapshots. Any change (local edit, sync integration, or incremental load) instantiates a new `Doc` reference. The history graph of a given `Doc` instance cannot be mutated in place, making `A.hasHeads(mine, theirs)` strictly referentially transparent over the lifetime of `mine`.
- **Heads arrays:** `holds` creates a shallow copy `[...theirs].sort()` before joining with `","`. It never mutates caller arrays in place. String keys are primitive and immutable; mutation of `theirs` by the caller between calls produces a distinct cache key on the next call. Duplicate heads or reordered heads map deterministically to the correct canonical key without alias hazards.

### 2. Removal of `#heard.clear()` in `scopeChanged`
- **Invariant:** `#heard.keys() ⊆ #announced`.
  - Additions to `#heard` only occur in `#hear` and `#shared`, both of which guard with `!this.#announced.has(senderId / peer)`.
  - Removals from `#announced` across all paths (`#restart`, `#gone`, `drain`, disconnect) unconditionally invoke `#gone(peerId)`, which executes `this.#heard.delete(peerId)`.
- **Exhaustive clearance:** `scopeChanged()` iterates `[...this.#announced]` and invokes `#restart(peer)`, which invokes `#gone(peer)` for every announced peer. Since no peer outside `#announced` can exist in `#heard`, `#heard` is guaranteed empty at the end of the loop. Removing `#heard.clear()` is fully safe.

### 3. Mutant re-anchoring
- **`M-IgnoreRemote`:** Anchor moved to `differ.some((d) => !holds(d.mine, d.theirs))`. Omits the missing-heads check; exact semantic match.
- **`M-SentIsAcked`:** Replaced `differ.length > 0 ? "sending" : "synced"` with `differ.some(...) ? "sending" : "synced"`. Because the preceding `if (differ.some(...))` already returned `"behind"` if true, the mutant condition is guaranteed false, forcing `"synced"` and preventing `"sending"` from ever returning. Exact semantic match to SI1.
- **`M-QueueOnly`:** Re-anchored to the ternary return branch; sending verdict depends purely on `o.pendingMsgs > 0`. Exact semantic match.
- **`SI1-ScopeKept`:** Properly marked `retired` with documented justification; SI1-A continues to verify that the restart loop clears heard heads.

### 4. No weakening
- All performance budgets (SI2-1 $\le 50\text{ ms}$, SI2-3 $\le 50\text{ ms}$, SI2-4 $\le 100\text{ ms}$, SI2-5 $\le 50\text{ ms}$) remain intact. The 60 s timeout added to SI2-4 applies only to Vitest harness execution while generating 1,000 documents via load; the timed assertion on `peerSyncState` remains bounded at 100 ms.