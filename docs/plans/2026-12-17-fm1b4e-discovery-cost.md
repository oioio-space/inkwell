# FM1b-4e — discovery cost: measure first, then remove the cost that dominates

Version 2 (after the round-1 blind review, `gates/FM1b-4e/REVIEW.md`). Block of `docs/plans/2026-12-17-fm1b4-split.md`
(standard). Items (→ FM1b-4e), named by their source so none is dropped: `gates/FM1a/SIMPLIFY.md` webview efficiency
1-5 and 12, taken in the report's order as E1 a pass re-reads every unpublished candidate, E2 claim, mark and settle
are three sequential calls per file, E3 the start recovery reads every owned or opted-out file, E4 `#hasStored` loads
whole documents, E5 the folder listed twice at start and on opt-out, E12 the index scanned more than once per pass;
Go efficiency Go 6 `excluded` matches every rule per path under `p.mu`, Go 7 `List` holds `p.mu` through
classification, Go 8 `rebuild` recompiles every rule per change, Go 9 `ownsFolded` folds every owned path per call,
Go 11 an overflow re-walks every folder; `gates/FM1b-1/SIMPLIFY.md` FM1b-1 blob files published one at a time;
`gates/FM1b-6b/SIMPLIFY.md` one `Stored` notice per blob. Exit criterion: the FM1a-B1 measure (or benchstat) before
and after; each item kept, changed, or closed with its number.

## 1. Measures first (main 6f22ec6d, this machine, `scripts/heavy.sh --exclusive`)

- **FM1a-B1** (`frontend/src/workspace/files.discover.bench.test.ts`, `FM1A_BENCH=1`: 256 text files of 8 KiB
  discovered on one device and written on a second, three runs; no blob, no restart): median 10 125, 10 179 and
  10 488 ms (three invocations), RSS +255 MB first run, third run +1 MB.
- **CPU profile** of one invocation (`vitest --pool=forks --execArgv=--cpu-prof`; 32.7 s of CPU, three runs, both
  devices), inclusive shares: `#reconcile` (the index's reconciliation after each change) 55.4 %; `documentIdOf`
  (`src/net/scope.ts`) **42.4 %**, `parseAutomergeUrl` 33.9 % (25.2 % inside `isValidAutomergeUrl`); through them
  `derivedFileIds` 15.6 %, `#fileUrls` 12.7 %, `refreshIndex` 8.4 %, `#loaded` 6.8 %, `admittedUrls` 6.4 %;
  `#discover` 8.6 %; `fileNodeId` 1.3 %. Self time: Automerge's wasm 37 %, `@noble/hashes` (SHA-256) 32.7 %.

Root cause, read from `@automerge/automerge-repo` 2.5.6 (`dist/AutomergeUrl.js`): `documentIdOf` calls
`isValidAutomergeUrl` then `parseAutomergeUrl`; the first parses the url and decodes the id again
(`isValidDocumentId`) and the heads again, the second parses once more: three base58check decodes of the id per call,
each a double SHA-256 checksum (https://en.bitcoin.it/wiki/Base58Check_encoding) and a new `RegExp`; and
`derivedFileIds` and `Scope` parse again beside it. Each reconciliation passes every node's url through them, and a
run reconciles after every change: the same few hundred urls are decoded tens of thousands of times.

## 2. The change: a url is decoded once

`src/net/scope.ts` (K5, « the one id parser ») gets one memoized reader, `documentOf(url)`: `{ id, binary }` (the
document id and its bytes) or `undefined`, computed by today's code (`isValidAutomergeUrl`, the 80-character bound,
`parseAutomergeUrl`, the 64-character id bound) and kept in a map; `documentIdOf(url)` is `documentOf(url)?.id`.
- **What is stored:** only a string that starts with `automerge:`, whose document part is at most
  `MAX_PROJECT_URL_LENGTH` (80) and whose whole length is at most `MAX_ID_URL_LENGTH` (160: the url and one head);
  anything else is answered by the uncached code, so `blob:` keys and junk never fill the map. A hit is read with
  `has()`, so an `undefined` answer (an invalid url) is kept too.
- **Bound:** at most `MAX_ID_URLS` = 16 384 entries (`MAX_TREE_NODES` 10 000 plus `MAX_BASE` 257, rounded up to a power
  of two: a whole tree's urls fit, so a scan never thrashes); the oldest is evicted first (a `Map` iterates in
  insertion order, https://developer.mozilla.org/docs/Web/JavaScript/Reference/Global_Objects/Map). Keys at most 160
  UTF-16 code units: at most 16 384 × 320 B ≈ 5 MiB of keys plus the map's own overhead, whatever a peer writes.
- **Hot callers moved to it:** `derivedFileIds` (`src/store/fileIndex.ts`, its `parseAutomergeUrl` of a rebuilt url),
  and every parse in `Scope` (`#isVariant`, `setRoot`, `refresh`, `refreshVariants`' `isRoot`). UI callers (history,
  workspace start, `observe.ts`) parse once per action and stay as they are. The cached `binary` is shared: it is
  typed `Readonly<Uint8Array>`, and its readers (`fileNodeId`) only read it.
- **Same answers:** a hit returns what the code returned for that string; no admission rule changes.
- **Alternatives:** memoizing at each caller (the same url cached several times); one `parseAutomergeUrl` in a `try`
  instead of `isValid` + parse (in 2.5.6 it accepts the same strings, but the equivalence rests on the library's
  internals across versions, and it still decodes once per call); an LRU (a hit would reorder; with the bound above
  the working set fits, FIFO is enough); fixing `#reconcile`'s repeated scans (they cost little once parsing is
  cached: decided by the re-profile, §3).

## 3. The other items, each closed with its number

FM1a-B1 exercises E1, E5 and E12 (text discovery); it never publishes a blob, restarts, or lands a blob: those items
are closed with counts read from the code, per file.

| Item | Decision | Number (SIMPLIFY.md) |
|---|---|---|
| E1, E12 | kept unless the re-profile after §2 shows them above 5 % | their inclusive share after §2 |
| E5 | kept unless above 5 % after §2 | its share; one Go walk per listing (`BenchmarkList`, 10 000 files) |
| E2, FM1b-1 | kept: three bridge calls per new file, once per file (`#publishFile`) | calls per file and their code lines |
| E3, E4 | kept: the full read runs once per device (`LEFTOVERS_SCANNED`); later starts read the marks only | reads per start, first and later |
| Go 6, Go 7 | kept if `BenchmarkListClassify` (new: `List`'s loop under `p.mu`, moved into its own function so the benchmark runs the real code, 10 000 paths, the built-in rules and 50 of hers) is under 10 ms: a tenth of the 100 ms save window a held lock delays (ADR 0029, `saveDebounceRate`) | benchstat lines |
| Go 8, Go 9 | kept if `BenchmarkOptOutRebuild` (200 rules) and `BenchmarkOwnsFolded` (10 000 owned paths) are under 1 ms: one opt-out from the interface | benchstat lines |
| Go 11 | kept: an overflow is the kernel's event queue full, rare by design | `TestMaxWatchedDirsMeasure`'s walk time |
| `Stored` | kept: one notice per blob fetched; the list asks only while open, for its own hashes | notices and asks per join |

A share above 5 % or a bound crossed is recorded in SIMPLIFY.md with a new block in `PROGRESS.md`'s list.

## 4. Proof

Tests in `frontend/src/net/scope.fm1b4e.test.ts` (`@automerge/automerge-repo` mocked with `spy: true`, the real
functions kept, as `src/net/admission.test.ts` does):

| Id | Test | Mutant (`frontend/src/net/fm1b4e.mutants.toml`) |
|---|---|---|
| FM1b4e-1 | a valid url and an invalid one (bad checksum), each asked twice: one `isValidAutomergeUrl` call each, then none | `nomemo` (the map is not read) |
| FM1b4e-2 | `documentOf` answers as the uncached code (fast-check, fixed seed and `numRuns`: valid urls with and without heads, the same id with valid and with invalid heads, ids too long, junk, non-strings, urls past 160), in any order, also after evictions | `wrongkey` (the key is the url before `#`) |
| FM1b4e-3 | the first url, after `MAX_ID_URLS - 1` others, is still a hit; after `MAX_ID_URLS`, it decodes again | `unbounded` (no eviction) |
| FM1b4e-4 | a url with a short id and valid heads past 160 characters decodes on every call | `storelong` (the length check dropped) |
| FM1b4e-5 | a discovery of 32 files on two devices (`ed1kit`), with at least three reconciliations counted: no url reaches `parseAutomergeUrl` more than once | `rawparse` (`derivedFileIds` parses a rebuilt url again) |

The map lives for the process: each test uses its own fresh urls and resets the spies' counts. FM1a-B1 before and
after (three invocations each, `--exclusive`) with its own limits; the re-profile after §2; the Go
benchmarks (indicative, rule 8). The vitest suites that import `src/net/scope.ts` pass unchanged.

## 5. Out of scope

Automerge's own cost (37 % in wasm: the sync of 256 documents); any item §3 sends to a new block.
