# FM1b-6b — /simplify report

Reviewer: Claude Opus 5.5 (integrating session). It ran four review agents on the block's whole code diff (vs 34cd6df1,
the freeze commit): reuse, simplification, efficiency and altitude. The integrating session applied the fixes, re-read
the diff and replayed the checks below.

## Applied

- **The frontier actually read, not a set of read hashes** (altitude, simplification). The first draft of the
  FM1b6b-1 fix kept the hash of every change `UrlHistory` had read and skipped any change handed over again. The cause
  is narrower: snapshots share their document's backend, and `getChanges` reads to the backend's end, past the
  snapshot's heads. So the read really reaches `A.getBackend(doc).getHeads()`, and recording that frontier (taken in
  the same synchronous step as the read) is the whole fix: the next read starts where the last one ended, an
  unmoved backend answers « unchanged » at once, and no per-change state grows with G's history. The mutant
  `end = A.getHeads(doc)` is killed by FM1b6b-1's shared-backend case. Plan §2 and decision 2b are rewritten to match.
- **The adapter's reconnect loop copied the callback set** (efficiency). It now iterates the set directly; no callback
  unsubscribes during the loop.
- **The adapter test built the Stored frame by hand** (reuse). It uses `fakeStore.pushStored()`.
- **The Go test had its own « stood by » recorder** (reuse). `internal/app/fm1b6b_test.go` reuses the package's
  `heard` helper; the `stoodBy` type and the `sync` import are gone.
- **Three test files re-implemented blob fixtures** (reuse). `blobBytes`, `blobContentOf` and `bobWrites` now live in
  `ed1kit.ts`, used by `files.restore.test.ts` and `files.stored.test.ts`; the local copies and the imports they
  needed are removed.

## Set aside

- Coalescing `Stored` notices when many blobs land at join, or a debounce on the list's ask → FM1b-4 (measured first:
  the list asks for at most its own hashes, once per notice).
- A held-set notice on a local put and on garbage collection (the list would also follow bytes that leave) → FM1c.
- A generic replay of id-0 notices (`Listed`, `Stored`) on reconnect, instead of each callback set firing on its own
  → FM1c.
- `FileDocs.#reconcile` reads the history and `removedBlobs` from the snapshot taken before an await; reading is now
  safe, but `removedBlobs` compares against an older `doc.nodes`, a possible false « removed » under FD-1 condition 9
  → FM1b-6c [done: no false « removed », `docs/plans/2026-12-16-fm1b6c-history-readers.md` §3].
- Other readers of G's changes (`analysis.ts`, `#claimsOf`, `normalize.ts`, `observe.ts`) and one shared « changes
  since a frontier » helper → FM1b-6c [done: each holds a reread, helper set aside, `docs/plans/2026-12-16-fm1b6c-history-readers.md` §2].
- The counter threaded through `FileDocs` → workspace → `BlobVersions`, and `#fileDocs` as `$state.raw`: the frozen
  gate pins the `blobsStored` getter's text; the three-layer path is the existing one for `blobsHeld`.
- The duplicated `until`/`tick` helpers across the frontend tests: outside this diff (they predate it).
- A private method for the `onStored` call in `files.go`: it would move the `nostored` mutant's anchor.
- `holdsHeads`' ancestry branches in `UrlHistory.update`: kept as the contract for a replaced or forked G (the
  `ancestry` and `forkwhole` mutants).

## Verified

- Vitest: `files.restore`, `files.stored`, `GoStorageAdapter.fm1b6b`, `urlHistory.fm1b6b`, `BlobVersions`: 5 files,
  23 tests pass.
- Go: `-run 'TestFM1b6b|TestStoreServer' ./internal/app ./internal/bridge` passes.
- svelte-check: 0 errors, 0 warnings; Biome on the 16 changed frontend files: clean.
- Mutant anchors in `fm1b6b.mutants.toml`: `ancestry`, `forkwhole`, `keepgone`, `noask`, `nostored` each match once.
