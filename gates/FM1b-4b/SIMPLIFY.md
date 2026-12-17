# FM1b-4b — /simplify report

Reviewer: Claude Opus 5.5 (integrating session); four review angles (reuse, simplification, efficiency: Sonnet;
altitude: Opus), each finding checked against the code before it was applied or set aside.

Scope: the code diff of the block against the frozen gate commit 6e780265: `frontend/src/workspace/files.svelte.ts`,
`frontend/src/store/merge.ts`, `frontend/src/history/types.ts`, `frontend/src/workspace/files.discover.test.ts`,
`frontend/src/workspace/discover.mutants.toml`, the new `files.fm1b4b.test.ts` and `fm1b4b.mutants.toml`.

## Applied

- [done] `genesisOfStored` stops at the first change without dependencies instead of decoding the whole history
  (efficiency 2).
- [done] The record key is computed once, by `keptKey`, exported: FM1b4b-6u builds its record with it instead of
  re-implementing the SHA-256 of the heads and a hex encoder (reuse 1, 7).
- [done] The outside-merge message lives in `history/types.ts` (`OUTSIDE_MESSAGE`), beside the `inkwell:` action
  messages it must never be read as (altitude 3).
- [done] `integrate` makes one `A.changeAt` call with its options (simplification 2, altitude 2).
- [done] `#recoverMarked` extracted from `#recoverAtStart`, which now reads « scan once, or the marked copies, then
  the outbox » (simplification 4); `#replayKept` takes the storage once instead of re-guarding it per record
  (simplification 6).
- [done] One shared UTF-8 decoder (`fromUtf8`) beside the encoder (reuse 6, simplification 8).
- [done] Two mutants of `discover.mutants.toml` whose code this block moved: `recover` re-pointed to `#recoverLeft`
  and `flush` to the tagged `mergeOutside` call; both still killed by FM1a-T4 tests (`recover` by FM1a-T4e and
  FM1a-T4g, `flush` by FM1a-T4d), as `gates/FM1a.toml` names.

## Set aside

- [obsolete: a key component is at most 128 bytes (`internal/store/kv.go` MaxComponent); two joined heads already
  reach it] The heads joined instead of hashed in the record key (simplification 1).
- → FM1b-4f The outside tag set by `mergeOutside` itself rather than by its two `FileDocs` callers (altitude 1):
  right altitude, but it tags every projection merge of every published document and moves the frozen anchor of the
  `untagged` mutant; belongs with FM1b-4f's refactors.
- → FM1b-4f `#keepTyped` writing its record before the write-back, the three refusal paths (`#returnToFile`,
  `#keepTyped`, `#replayKept`) folded into one record-first routine (altitude 6, simplification 5, 7).
- → FM1b-4f The once-per-device scan marking the unmarked copies it finds and falling through to the marked-copy loop
  instead of a second way into `#retire` (altitude 4; the structure predates the block).
- [obsolete: a start holds a handful of marked copies, recovery must finish before discovery (one queue)] Bounded
  concurrency of the marked-copy loop, replaying fresh records without reading them back, the key computed once for
  a copy that goes to FD-4's pass (efficiency 4, 5, 8; altitude 5), decoding a copy's history once for both its root
  and its outside changes (efficiency 1, 3).
- [obsolete: pre-existing once-per-device read, unchanged by this block] Reading every owned or opted-out file in the
  legacy scan (efficiency 6).
- [obsolete: a refused write-back is rare and the flush is what makes the copy name its record] The flush in
  `#returnToFile` (efficiency 7).
- → FM1b-4f Shared test helpers (`alone`, `at`, `startAll`, `crashed`) between `files.discover.test.ts` and
  `files.fm1b4b.test.ts` (reuse 2, 3), and one own-genesis predicate shared by `genesisOfStored`, `#purgeOrphans` and
  `isFileGenesis` (reuse 4, simplification 3).
- → FM1b-4f A shared JSON record parser for `keptOf`, `decodeSyncPoint` and the settings readers (reuse 6).

## Verified

- Vitest of every dependent of `files.svelte.ts`, `merge.ts` and `history/types.ts`, Biome and svelte-check after the
  changes above (log `fm1b4b-vitest5`).
- The eight mutants of `fm1b4b.mutants.toml` each killed by their named test (FM1b4b-1u to -7u); `recover` and `flush`
  of `discover.mutants.toml` killed by FM1a-T4e/T4g and FM1a-T4d (log `fm1b4b-fm1a`); `scripts/code_mutants.py --check`: 54 catalogues, 0 problems.
- Review rounds before the freeze: blind Opus (REJECT, then REJECT), Codex (REJECT; one finding kept as a design
  decision, six refuted against the code), recorded in `docs/autonomous-decisions.md`.
