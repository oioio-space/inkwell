# FM1b-4f1 — TypeScript refactors, behaviour unchanged

Tier: standard. Split from FM1b-4f (`docs/plans/2026-12-17-fm1b4-split.md`, triage). Nothing a person sees changes;
each item comes from a `SIMPLIFY.md` or `REVIEW.md` carry-over named below. Gate: `gates/FM1b-4f1.toml`.

## 1. Items

**M. One bounded insertion-ordered map** (`gates/FM1b-4e/SIMPLIFY.md`, reuse). Three hand-written caps drop the
oldest key of a `Map` with `keys().next().value`: `documentOf` (`net/scope.ts`, 16 384 urls), `FileDocs.#memo`
(`workspace/files.svelte.ts`, 4 materializations), `PerFile.set` (`workspace/viewChoice.svelte.ts`, 500 choices).
One function, `remember(map, key, value, max)` in `frontend/src/store/bounded.ts`: delete `key`, drop the oldest
while `size >= max`, set `key` last. The three sites call it; their bounds and order are unchanged (`documentOf`
and `#memo` only store a key they do not hold, so the delete is a no-op there; `PerFile` already moved a re-set key
last; a forget only deletes, so a map loaded over its bound from an older build is trimmed at the next
remember instead of at the forget). Prior art: an insertion-ordered `Map` as a FIFO/LRU is the standard JS idiom (ECMA-262 §24.1, Map iteration
order is insertion order; `quick-lru` is two such maps); a dependency for twelve lines is not worth its
supply-chain cost, and none of the three needs recency on read.

**B. No writable bytes in the shared answer** (`gates/FM1b-4e/REVIEW.md`). `DocumentRef.binary` is a
`Readonly<Uint8Array>`, which still lets `fill`, `set`, `copyWithin`, `reverse` and `sort` write the cached bytes
every caller shares. TypeScript has no read-only typed array (microsoft/TypeScript#37792, declined), and a typed array
with elements cannot be frozen (`Object.freeze` throws, ECMA-262 §10.4.5). Its one reader, `derivedFileIds`
(`store/fileIndex.ts`), only hashes it: `toHex(fileNodeId(doc.binary))`. So the answer keeps that hex string
instead, computed once in `decode`: `DocumentRef = { id, nodeId }`. A string cannot be written, and each
reconciliation stops hashing every text node (part of FM1b-4i's 2.4 %, measured there, not claimed here). Cost moved:
one BLAKE3 of the 16-byte id per decode, beside its three base58check decodes, also for callers that only want the
id (`documentIdOf`) and on every call for a url too long to be kept (over 160 characters, never a node's url).

**N. The shared FIFO said in the doc** (`gates/FM1b-4e/REVIEW.md`). `documentOf`'s comment gains one sentence: the
map is module-wide, so a peer cycling more than `MAX_ID_URLS` distinct urls, or several open projects, lowers the hit
rate to the old cost, never to a wrong answer.

**I. Shared test helpers** (`gates/FM1b-4b/SIMPLIFY.md`, reuse 2, 3). `startAll`, `at`, `alone` and `crashed` move to
`workspace/ed1kit.ts`; `files.discover.test.ts` and `files.fm1b4b.test.ts` import them, and the same
`for (const d of all) d.docs.start(d.index)` loop in five more test files calls `startAll`. `crashed` returns
`{ g, doc }`; FM1b-4b's marked variant becomes `crashed(...)` then `markCrashed(storage, g)` (its two extra saves).
`files.op1.test.ts`'s pre-OP1 copies store several documents with no keystroke, another shape: left as they are.

**J. One tolerant JSON record reader** (`gates/FM1b-4b/SIMPLIFY.md`, reuse 6). `parseRecord(raw)` in
`frontend/src/store/jsonRecord.ts`: the plain object a JSON text holds, else `undefined` (absent, damaged, an array,
a scalar). Callers: `keptOf` (`files.svelte.ts`), `decodeSyncPoint` (`store/syncPoint.ts`), the settings readers
`readJSON` (`store/settings.svelte.ts`), `all` and `allActors` (`store/visit.ts`), `Zoom`'s constructor
(`store/zoom.svelte.ts`), and `Journal.replay` (`store/journal.ts`). Each keeps its own field checks. One difference: `allActors` and `Zoom` accepted a stored
array as a record; no code ever wrote one, and an array there now reads as nothing remembered, like the others.

## 2. Proof (rule 16: cheapest layer)

- Two new Vitest files: FM1b4f1-1 to -3 for `remember` (bound held, oldest dropped first, a re-set key moved last)
  and FM1b4f1-4, -5 for `parseRecord` (fast-check: equals `JSON.parse` on plain objects; `undefined` on arrays,
  scalars, `null`, damaged text). FM1b4f1-6: `documentOf(url).nodeId` equals `toHex(fileNodeId(binary))` of the
  uncached parser on generated urls; FM1b4e-2's reference compares `id` and `nodeId` (was `id` and `binary`), never
  `id` alone.
- Code mutants `frontend/src/store/fm1b4f1.mutants.toml`: `newest` (drops the newest key), `nobound` (never drops),
  `nomove` (no delete before set), `arrays` (`parseRecord` accepts arrays), `nulls` (accepts `null`), `empty`
  (`parseRecord` answers nothing), `nohash` (`nodeId` the id's hex, not its hash); each killed by its named test.
- The FM1b-4e catalogue (`net/fm1b4e.mutants.toml`) re-pointed at the new code (`unbounded`, `rawparse`) and its
  five mutants still killed by FM1b4e-1 to -5; `scripts/code_mutants.py --check` keeps every catalogue replayable.
- `vitest related` on every changed source file: the same tests pass; Biome and svelte-check clean.
- Structure: no `keys().next().value` left in `frontend/src` outside `store/bounded.ts`; no `binary` in
  `DocumentRef`; the four helpers defined once (`ed1kit.ts`; a copy of `at` is found by its exact body, since three
  unrelated tests define an `at` of their own); the seven readers call `parseRecord`.

## 3. Out of scope

Go and the wire's names (FM1b-4f2); `files.svelte.ts` recovery (FM1b-4f3); admission's url rule and `setRoot`
(FM1b-4f4, complete tier); `derivedFileIds`' remaining index passes (FM1b-4i).
