# OP1r — /simplify

Reviewer: four Sonnet agents in parallel (reuse, simplification, efficiency, altitude) over the block's whole diff,
triaged and applied by the integrating Opus session, 2026-12-13; then, after gate OP1r failed on OP1-T5 and C2 was
redesigned as write-ahead marks (gate OP1r2), the integrating Opus session alone over the new `files.svelte.ts` and
`files.discover.test.ts` diff, the same four angles.

## Applied

- First design (gate OP1r): `#unheld(id)` for « neither admitted nor held by the repo », written three times
  (`#purgeOrphans`, the recovery, `#hasStored`); a stored document without `origin` skipped, never a fallback to every
  file; `heads.ts` and `syncIndicator.ts` comments; `optedReads(d, text)` shared by the tests; `gutter.ts` imports
  sorted (Biome).
- Redesign (gate OP1r2): `#storedIds()` and `#leftoverPaths` are gone with the per-start listing (`loadKeys([])`,
  which walks the whole KV store under its mutex) that OP1-T5 forbids. The store read of a copy, written once in
  `#purgeOrphans`, is now `#readStored(id)`, used by the purge and the mark pass (reuse). `#recoverLeft` is back to
  main's loop, called with every file once per device (`LEFTOVERS_SCANNED`) or with a marked copy's file.
- `#mark` keeps the ids marked this session in `#marked`, so the open path, `#holdGenesis` and `#storeTyped` save one
  mark per copy, not one per call (efficiency).
- `scripts/netsim/mutants.toml`: M-IgnoreRemote and SI2-NoShortcut anchored on the `holdsHeads` line (M-IgnoreRemote
  replayed: caught); SI2-NoShortcut, SI2-NoCache and SI2-CacheIgnoresTheirs retired with their reason (they put back
  `hasHeads`'s decoding cost, which `holdsHeads` removes; NoShortcut replayed: SI2-1 green).

## Set aside

- The mark pass reads a marked copy's chunks twice (`#hasStored`, then `#readStored`), and `#recoverLeft` a third
  time: marks outlive their copy only after a crash, so a clean start reads none; folding the three would change
  `#recoverLeft`, which the once-per-device scan shares.
- A mark saved before `openGenesis` on the open path: one empty-value write, awaited before the copy's first chunk so
  that a crash never leaves an unmarked copy (the write-ahead order is the guarantee, OP1r-R3); measured by the gate's
  perf criterion.
- A copy admitted in G keeps its mark until the next start, which removes it (`admitted`): removing it at admission
  would add a storage write to the publish path for no reader in between.
- `HELD_MARK` a string and `LEFTOVERS_SCANNED` a key: the first is a prefix (`[HELD_MARK, id]`), the second a whole
  key like `ORPHANS_PURGED`.
- `getChangeMetaByHash` reached through `A.getBackend` (altitude): typed in Automerge's `wasm_types.d.ts`, and
  OP1r-H1..H4 pin its answers and cost against `A.hasHeads` on every Automerge upgrade.
- `holdsHeads` per evaluation in SI2: one change-graph lookup per head of the documents whose heads differ, 0.09 ms on
  a 1 MiB document where `hasHeads` took 247 ms; the cache had no other reason.
- `sameHeads` in `net/syncIndicator.ts` and `net/WailsNetworkAdapter.ts`: two semantics (sorted and ordered), not
  introduced by this diff.
- OP1r-H4's spy scaffolding: explicit restore in `finally` keeps the test self-contained.
- `nodesOf` unused import in `files.svelte.ts`: already on main, outside the diff.

## Verified

- First design: vitest, the gate's unit set (12 files): 187 passed, 3 skipped; OP1r-R1 and R2 red before the change.
- Redesign: `files.discover.test.ts` and `files.op1.test.ts`, 75 passed (OP1-T5 included); each C2 mutant of
  `op1r.mutants.toml` (anchors found once) applied by hand to a copy: scanall killed by OP1r-R1, once by R4, origin by
  R2, nomark by R3.
- First design, perf smoke, Chromium, exclusive, three times each: EX0-E2 p95 96-112 ms, OP1-E1 p95 96-99 ms, OP1-E2 p95 55-66 ms
  (main bb38f70: 335-880, up to 613, 297-1359).
- WebKit (`mise run e2e:webkit`, CI image, shared slot: reported, not judged), one run each: EX0-E2 p95 144 ms,
  OP1-E1 p95 140 ms, OP1-E2 median 128 ms, p95 299 ms (one open of ten); before, on main 5e19099: 511, 209, 473 ms.
- After the gate (2026-12-13): OP1r-H4 timed out (5 s) in a full `fe:check` run on WC1f's tree, its fixture building
  and reloading a 1 MiB document under the suite's load. The decoder spies throw on any call, so the size proved
  nothing: the fixture is now 64 characters. Replayed: heads.test.ts green, and the `decodes` mutant (A.hasHeads put
  back) still fails OP1r-H4 (5 ms).
