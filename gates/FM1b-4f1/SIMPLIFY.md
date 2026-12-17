# FM1b-4f1 — /simplify report

Reviewer: Claude Opus 5.5 (integrating session), inline review of the whole block diff (20 files) against the plan
`docs/plans/2026-12-17-fm1b4f1-ts-refactors.md`. Angles: reuse, simplification, efficiency, altitude.

## Applied

- [done] M: `remember(map, key, value, max)` (`store/bounded.ts`) replaces the three hand-written evictions:
  `documentOf` (`net/scope.ts`), `FileDocs.#memo` (`workspace/files.svelte.ts`), `PerFile.set`
  (`workspace/viewChoice.svelte.ts`). A forget only deletes; a map loaded over its bound is trimmed at the next
  remember (plan §1 M).
- [done] B: `DocumentRef` holds `nodeId`, the hex `fileNodeId` of the document id, computed once in `decode`;
  `derivedFileIds` compares strings and no longer hashes, `fileIndex.ts` no longer imports `fileNodeId`.
- [done] N: `documentOf`'s doc says the map is module-wide and that more than `MAX_ID_URLS` urls lower the hit rate,
  never to a wrong answer.
- [done] I: `startAll`, `at`, `alone`, `crashed` exported once from `workspace/ed1kit.ts`; `crashed` returns
  `{ g, doc }`. `files.discover.test.ts` and `files.fm1b4b.test.ts` drop their copies; FM1b-4b's marked copy is
  `markedCopy`, which calls `crashed` and adds its two marks. The start loop of five more test files calls `startAll`.
- [done] J: `parseRecord(raw)` (`store/jsonRecord.ts`) is the one reader of stored JSON records: `keptOf`,
  `decodeSyncPoint`, `readJSON` (settings), `all` and `allActors` (visit), `Zoom`'s constructor, `Journal.replay`.
  `Journal.replay` keeps its catch around `getItem` (storage that throws). `keptOf` builds its `Kept` from the checked
  fields instead of casting, and its dead `try` is gone (a non-fatal `TextDecoder` never throws).
- [done] Two imports this diff left unused (test files) removed; `import type` where only types are used.

## Set aside

- [obsolete: `files.op1.test.ts` stores several documents with no keystroke, another shape than `crashed`] its two
  pre-OP1 copy builders stay as they are (plan §1 I).
- [obsolete: not this diff's: present on the base] `files.blob.test.ts` keeps an unused `utf8` constant; Biome's 25
  warnings are the base's 25.
- [obsolete: no reader needs recency on read] a read that refreshes an entry's place (an LRU `get`): `remember` moves a
  key only when it is set again, as the three sites did.
- [obsolete: structure check by exact body, stated in plan §2] a copy of `at` with renamed parameters would not be
  caught by `structure`; three unrelated test helpers are named `at`.

## Verified

- `vitest related` on every changed source: 1 149 tests pass (1 143 on the base, plus FM1b4f1-1 to -6).
- Code mutants: `newest`, `nobound`, `nomove`, `arrays`, `nulls`, `empty`, `nohash` each killed by its named
  FM1b4f1 test; the FM1b-4e catalogue re-pointed (`unbounded`, `rawparse`) and its five mutants still killed by
  FM1b4e-1 to -5; `scripts/code_mutants.py --check`: 58 catalogues, 0 problems.
- Biome clean (25 warnings, as on the base); svelte-check 0 errors; `structure` replayed green.
- Behaviour: FM1b4e-2's reference compares `id` and `nodeId` (fast-check, evictions included), so `documentOf` still
  answers as the uncached parser.
