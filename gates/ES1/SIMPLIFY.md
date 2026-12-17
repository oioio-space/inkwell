# ES1 — /simplify

Reviewer: Claude Opus 5.5 (session), four review angles in parallel (reuse, simplification, efficiency: Sonnet;
altitude: Opus), fixes applied by an Opus agent and re-read by the session.

## Applied

- [done] `writeAtHandle(handle, heads, pieces, options)` in `store/writeAt.ts`: `DocHandle.changeAt`'s contract
  (not ready, read-only) and the `handle.update` in one place; `PendingText.#land` calls it instead of an inline guard
  and a captured `heads` (reuse 5, altitude 5, simplification 5).
- [done] `splicePieces(edits, path)` in `store/chunked.ts`, used by `amSync.ts` and `pendingText.ts` (the same
  `chunkEdits(…).map(spliceAll)` written twice).
- [done] `WriteAtOptions.message` accepts `undefined`; `writeAt` drops an empty or undefined message, as `integrate`
  did, so `merge.ts` passes its option through.
- [done] One test helper module `store/es1kit.ts` (`LOW`, `HIGH`, `restartedDoc`, `hex`, `actorArb`) replaces five
  copies of the restarted document and two copies of the actor arbitraries (writeAt, merge.es1, amSync ES1-E,
  pendingText ES1-F, externalSync ES1-G). It builds documents only and never calls `changeAt`.
- [done] Mutant anchors re-pointed after the moves (`chain`, `integrate`, `pending`); same ids and meaning, each
  found once; all eleven killed again.

## Set aside

- [obsolete: the inner try/catch is needed] removing `amSync.ts`'s inner try/catch: `DocHandle.update` defers its
  callback inside a « change » listener, where `rebaseWaiting` runs, and swallows its throw (node probe: `ran=false
  caught=none`); without the inner catch `recover` would never run.
- [obsolete: no gain where it matters] a fast path writing directly when `heads` are the document's own heads: the
  callers write at past heads by construction (an outside merge from its sync point, a rebase after a remote change,
  keys typed before the document existed); the added cost is one `applyChanges`, measured 4.4 ms at 20 K characters,
  108 ms at 512 Ki, once per call, never per keystroke; ES1-B (indicative, rule 8) measured 1.07 × the library's chain
  at 512 Ki, 8 pieces.
- [obsolete: false positive] freeing each intermediate scratch document: `changeAt` returns a new JS document over the
  same Wasm state, so freeing the last one frees it all.
- [obsolete: needed] the `{ ...meta }` copy per piece: `changeAt` writes `time` into the object it is given.
- [obsolete: covers a destructured `changeAt`] the bare-identifier branch of the Biome rule.
- [obsolete: test memory only] one `Repo` per run in ES1-P5 (about 600 handles over six seeds, no time cost).
- → ES3: the own-write echo test `again === projection.holds()` in `ExternalSync` repeats a decision Go's watcher
  already makes (Inkwell's own writes never notify). The deeper form is an acknowledgement that compares and sets in
  Go (the webview passes what it merged; Go acknowledges only an unchanged file, else reports an outside edit), which
  removes the re-read loop and `Projection.holds()`. It changes the storage stream and Go, beyond this block.

## Verified

- `writeAt` is the one seam: no other source writes at past heads (`A.view` reads only; `history/versions.ts` carries
  bytes; the `fileWins` rewrite is an `A.change` on the corrected document). The Biome plugin flags any direct
  `changeAt` outside `writeAt.ts` and tests; the caller mutants are flagged by it too.
- Plan deviations of the implementation, kept: ES1-M edits include pure insertions at a line's end (the 3.5.0 replay
  only happens when the later change is an insertion: line replacements let the old code survive 2 600 sequences);
  the benchmark lives in `frontend/bench/` (it must call `changeAt` and the plugin covers `src/**`); the `pending`
  mutant restores a chain of `A.changeAt` inside `handle.update`.
- Gate criteria structure, vitest (1 067 tests), code-mutants (11 of 11 killed), types and inventory pass on the tree.
