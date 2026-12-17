# FM1b-4e — /simplify

Reviewer: Claude Opus 5.5 (session), four review passes in parallel (reuse, simplification, efficiency, altitude:
Sonnet) on the whole diff against fc5f339b (the freeze); each finding checked by the session against the code.

## Applied

- `setRoot` reads the root's id with one `parseAutomergeUrl`, as before: once per epoch, the memo gains nothing there
  and a fallback would hide a malformed root (simplification 4). [done]
- The test's generators of fresh urls share one helper, `fresh` (simplification 8). [done]

## Set aside

- `admission.ts:155` validates a peer's url with its own length and validity test, a second parser beside
  `documentOf` (K5) that does not apply the 64-character id bound (altitude): replacing it changes what admission
  accepts, a rule change of its own with its tests. → FM1b-4f
- Three hand-written insertion-ordered caps (`documentOf`, `files.svelte.ts:2522`, `viewChoice.svelte.ts:44`) could
  share one bounded-map helper (reuse): files outside this diff. → FM1b-4f
- `derivedFileIds` still hashes every text node (`fileNodeId`) on every reconciliation (efficiency 6): measured below,
  2.4 % of the run, part of E12's 7.3 %. → FM1b-4i
- One `Map` lookup per hit instead of `has` then `get`, the cheap length test first (efficiency 1, 2): `documentOf` is
  0.8 % of the run after the change (re-profile below); the reshaping moves two mutant anchors for no measurable
  gain. [obsolete: 0.8 % of the run]
- Drop the id-length test from `kept` (simplification 1): the plan stores only urls whose document part is at most
  80 characters; a longer one is refused by `decode` at once, uncached. [obsolete: the plan's rule, kept]
- The map is not cleared when the project changes; its `binary` arrays stay; an iterator per eviction (efficiency
  3-5): all within the bound of 16 384 entries, a few MiB, whatever a peer writes. [obsolete: bounded]
- The test's `reference()` restates `decode()` instead of calling it (simplification 6): an independent oracle on
  purpose; sharing the code would hide a bug in both. [obsolete: independent oracle]
- `rawparse`'s replacement names `AutomergeUrl` without importing it (simplification 7): a type assertion, erased by
  vitest's transform; the mutant is killed by FM1b4e-5 (replayed). [obsolete: erased type]
- The other raw parses (`observe.ts`, `history.svelte.ts`, `workspace.svelte.ts`) run once per user action or in a
  test hook (altitude). [obsolete: not on a hot path]

## Verified

- FM1b4e-1 to -5 pass; before the code they failed for the right reason (FM1b4e-5: 33 urls parsed more than once over
  39 reconciliations). The five mutants are killed, each by its named test (the gate's criterion replayed): `nomemo`
  by FM1b4e-1, `wrongkey` by FM1b4e-2, `unbounded` by FM1b4e-3, `storelong` by FM1b4e-4, `rawparse` by FM1b4e-5.
- `vitest related` on `scope.ts` and `fileIndex.ts`: 1 128 tests pass; Biome and svelte-check clean;
  `go test ./internal/project` passes.

## Measures

All on this machine (i7-1370P), `scripts/heavy.sh --exclusive`.

### FM1a-B1 (256 text files of 8 KiB discovered, written on a second device; median of three runs per invocation)

FM1a-B1 median: before 10 488 ms, after 5 143 ms (the median of each side's invocations below).

| Invocation | Before (main 6f22ec6d) | After |
|---|---|---|
| 1 | 10 125 ms | 5 350 ms |
| 2 | 10 179 ms | 5 150 ms |
| 3 | 10 488 ms (the gate's first replay) | 5 090 ms |
| 4 | 10 583 ms (the gate's replay at the freeze) | 5 136 ms (profiled) |
| 5 | 10 742 ms (profiled) | — |

RSS: first run +255 MB before, +244 to +250 MB after; third run +1 MB both. The run's CPU (three runs, both devices):
32.7 s before, 16.0 s after.

### CPU profile, inclusive shares (`vitest --pool=forks --execArgv=--cpu-prof`)

| Function | Before | After | Item |
|---|---|---|---|
| `documentIdOf` / `documentOf` (with `parseAutomergeUrl`) | 42.4 % | 0.8 % | the root cause |
| `#reconcile` | 55.4 % | 11.6 % | — |
| `derivedFileIds` (of which `fileNodeId`) | 15.6 % | 4.9 % (2.4 %) | E12 |
| `#fileUrls`, `#loaded`, `admittedUrls`, `refreshIndex` | 12.7, 6.8, 6.4, 8.4 % | 0.8, 0.9, 0.5, 0.2 % | E12 |
| `#discover` | 8.6 % | 17.8 %, all but 0.1 % in `fileGenesis` (each file's first document, in Automerge) | E1 |
| `#publishFile` | 0.5 % | 0.6 % | E2 |
| `#recoverAtStart`, `#hasStored` | 0.0 % | 0.0 % | E3, E4 |
| `listFiles`, `#listOptOuts` | 0.0 % | 0.2 % | E5 |

Self time after: Automerge's wasm 75.4 % (the sync of 256 documents), `@noble/hashes` 2.7 % (32.7 % before).

### Go benchmarks (`go test -count 10 -run '^$' -bench '^Benchmark(ListClassify|OptOutRebuild|OwnsFolded|List)$' -benchmem ./internal/project`, benchstat)

```
                 │    sec/op    │     B/op     │  allocs/op   │
List-20             21.80m ± 6%   12.31Mi ± 0%   103.2k ± 0%
ListClassify-20     55.36m ± 1%   3.059Mi ± 0%   20.00k ± 0%
OptOutRebuild-20    47.27µ ± 1%   68.67Ki ± 0%    413.0 ± 0%
OwnsFolded-20       1.888m ± 1%   2.442Mi ± 0%   10.00k ± 0%
```

### Every item closed

| Item | Decision | Number |
|---|---|---|
| E1 a pass re-reads every unpublished candidate | kept | ≈ 0 % (the pass's read; `#discover`'s 17.8 % is `fileGenesis`, each file's first document, the work discovery is for) |
| E2 claim, mark, settle: three sequential calls per file; FM1b-1 blob files one at a time | kept | 3 bridge calls per new file, once per file (`#publishFile`: claim loop, `markNodeWritten` at files.svelte.ts:1339, `#settle` at :1367); 0.6 % of the run |
| E3 the start recovery reads every owned or opted-out file | kept | one read per owned or opted-out file at a device's first start only (`LEFTOVERS_SCANNED`, files.svelte.ts:800); later starts read the marks only; 0.0 % |
| E4 `#hasStored` loads whole documents | kept | one `loadRange` per candidate in the first pass after a start (files.svelte.ts:1898); 0.0 % |
| E5 the folder listed twice at start and on opt-out | kept | two `listFiles` at start, two on an opt-out (files.svelte.ts:2258, :2277): each one Go walk, `BenchmarkList` 21.8 ms for 10 000 files; 0.2 % of the run |
| E12 the index scanned more than once per pass | above 5 % after the change: 7.3 % | → FM1b-4i |
| Go 6 `excluded`, Go 7 `List`'s classification under `p.mu` | bound crossed: `BenchmarkListClassify` 55.4 ms against 10 ms | → FM1b-4h |
| Go 8 `rebuild` | kept: 47.3 µs with 200 rules, under 1 ms | `BenchmarkOptOutRebuild` |
| Go 9 `ownsFolded` | bound crossed: `BenchmarkOwnsFolded` 1.89 ms against 1 ms | → FM1b-4h |
| Go 11 an overflow re-walks every folder | kept: rare by design | `TestMaxWatchedDirsMeasure`: 2 048 folders 13.6 ms, 8 192 folders 42.0 ms (5 to 6 µs a folder) |
| `Stored` one notice per blob landed | kept | one `NotifyStored` per fetched blob (internal/app/files.go `SetOnStored`); the list asks again per notice only while open (BlobVersions.svelte:29), for its own hashes |
