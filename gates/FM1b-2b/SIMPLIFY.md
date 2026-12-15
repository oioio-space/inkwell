# FM1b-2b — /simplify report

Reviewer: two review agents over the whole block diff (efficiency and altitude, Opus; reuse and simplification),
triaged by the integrating Opus session; fixes applied by a Go agent (Opus) under the constraint that every mutant of
the block's catalogues (`internal/app/fm1b2b.mutants.toml`, `frontend/src/workspace/fm1b2b.mutants.toml`) stays killed
by the same test, its anchor moved with the code in the catalogue, and that no anchor of an older catalogue moves
(criterion `old-anchors`: none did). The wire format the gate pins (OpBlobState = 27, the vectors, a held or unsafe
path announced through the existing `NotifyExternal` push) is unchanged.

## Applied

Go, `internal/bridge`:
- Efficiency 1 (a held or unsafe blob notice kept in `StoreServer.pending` forever and replayed at each connection):
  `endBlobNotice` ends the notice of a blob path when the webview's `OpBlobState` read finds it absent or visible
  (nothing of hers there); a held or unsafe path's notice stays for the next connection, so its banner comes back
  after a reload, and a text path's notice (state « none ») is never the blob state's to end. Not through
  `OpAcknowledge`, as first proposed: that op records the file's hash, which would make her outside edit Inkwell's
  copy and let a restart write over it (BN-10). Test `TestStoreServerBlobStateEndsResolvedNotice`.
- Reuse R7: the flag bits of a pending claim are named, `pendingWritten` and `pendingReplace` (Go), `CLAIM_WRITTEN`
  and `CLAIM_REPLACE` (`protocol.ts`, whose check is now « no other bit » instead of `flags > 3`).
- Reuse R8: `decodeAuthor(b)` reads a length and a peer id that `protocol.ValidPeerID` accepts; the writer's
  blob-only rule is in `DecodeTree`'s entry check. Mutant R1's anchor moved with it (2b's catalogue).
- Reuse R11: `StoreRequest.validate` checks a path key through `isPathOp`, the one list of path ops.
- Reuse R12: `DecodePutBlob` checks the node id with `blob.ValidNodeID` (new in `protocol/blob`, BN-2, also used by
  `SplitClaimIdentity`, hence by `validBlobIdentity`); `nodeIDLen` is gone. `TestValidNodeID` pins each digit bound.
- Found by the criterion `fuzz` while replaying (not a review finding): `decodeAuthor` sliced `b[1 : 1+b[0]]`, a byte
  sum that wraps at 255, so a writer length of 255 panicked. The bound is now an `int`; the fuzzer's input is kept
  as a seed (`internal/bridge/testdata/fuzz/FuzzDecodeTree/00bf640d7067c8ba`).

Go, `internal/project`:
- Efficiency 2 (the whole file hashed under `p.mu` at each `BlobState`): `blobSumLocked` keeps, per blob path, the
  SHA-256 and BLAKE3 of the last read with the stat it stands for, and reuses them while the file is the same file
  (`os.SameFile`) with a stat `readStatTrusted` accepts: git's racy rule, as `ClaimBlob` trusts a read (FM1b-1's
  retired-stat cache rule). A file written within the margin, or a platform with no change time, reads again. The
  entry goes when the path is no blob or the file is gone. Test `TestBlobStateReadsUnchangedFileOnce` (reads counted
  through `openHook`).
- Efficiency 3 (« Garder le mien » read the file twice and stored her bytes before `ErrNotHeld`): `Files.put` checks
  `Project.BlobState` before `blobs.Put` (a cache hit when the banner's read stands), and `claimBlob` judges a
  replacement from the bytes read when their stat is trusted (`replaceStateLocked`: SHA-256 `sum`, BLAKE3 from the
  identity's content), else from `blobStateLocked`, whose sum then serves as the claim's check (no third read). P6's
  anchor line is kept. One judge, `judgeBlobLocked`, for both (P7's anchor kept). Test
  `TestClaimBlobReplaceTrustedReadNoReread`. `ClaimBlob`'s doc comment now says what the replacement changes.
- Reuse R12: `blobRef` sits beside its builder, `TreeEntry.ref`, in `tree.go`.

Go, `internal/app` and `internal/blob`:
- Efficiency 6: `blob.Ref` is the comparable content identity `{Hash, Size}` again; the writers go to
  `Service.Fetch(ctx, ref, authors...)`. `Files` keeps them in `authors` by hash, `blobVersion` is gone (`blob.Ref`
  is the version), `store_test.go` compares with `!=` again, and `internal/blob/store.go` no longer imports
  `internal/transport`. Mutants A1 and A5 moved with the code (2b's catalogue).
- Efficiency 4: `SetTree` prunes `sizeFaults` to the versions the tree still names. Test
  `TestSizeFaultsPrunedWithTheTree`.
- Reuse R10: the empty `case err == nil:` of `Files.fetch` is one case with `ctx.Err() != nil`.

TypeScript:
- Efficiency 5: `#blobSplit(true)` no longer reads G's whole history at each tree: `#claimsOf` reads on from the heads
  last seen (`stepsOf(doc, since)`), reset when the index changes; one actor's changes form a line, so the newest
  claim of each actor is the one `claimsOf` gives over the whole history.
- Efficiency 10: FM1b2b-T5 asserts every op of the change, `[["set", "content"]]`, not only its set ops.
- Reuse R1: `FileBanners.svelte` builds the homonym and the held banner with one `question(id, path, text, aside)`.
- Reuse R2-R4: one `#asides` store for a homonym's and a held blob's answer (`#held` keeps only the sum shown;
  `#dropHeld` ends both; the placement's prune keeps a held path's answer); `type AsideAnswer`; helpers `#asideOf`
  and `#markMoved`. Mutants `changed` and `takesum` moved with the code (2b's catalogue); FM1b-2a's `nomoved` did not
  move (the `Displaced` subscription line is unchanged).
- Reuse R5, R6: `claimMessage(claim)` in `fileIndex.ts`; one exported `NODE_ID` in `protocol.ts`, imported by
  `fileIndex.ts` (`protocol.ts` imports nothing: no cycle).

## Set aside

- Efficiency 9 (Go drops the displaced notices of a kept name used again, instead of the webview acknowledging the
  old ones, and `#moved` simplified): it makes the gate's mutant R4 equivalent. Once a kept name maps to one notice at
  most, an acknowledgement matched by path and kept name ends exactly the notice its number names, so
  `TestStoreServerDisplacedTwiceBeforeAck` can no longer kill R4, which the frozen gate requires. → FM1c, with the
  shared acknowledged-notice helper (FM1b-2a reuse 8), where its gate can pin the new rule.
- Efficiency 7 (carry the state and the sum in the push, drop the `Files.BlobState` override) and efficiency 8 (a
  distinct status instead of the webview guessing a blob path from its tree): a wire change, with the next notice
  type. → FM1c.
- Reuse R9: one per-path state map in `Files.materialize` instead of `written`, `held` and `unsafe`. → FM1b-4.
- The `Files.writeBlob` seam is kept: the gate's review asked for it (`TestArrivalUnsafeFolderNotRetried`,
  `TestStoreServerBlobStateThroughFiles`).
- `NotifyExternal` blocking a fetch goroutine on a slow webview: low risk, the fetch slot is released first. → FM1b-4.
- Code review round 2, finding 4: `Project.BlobState` (and `WriteBlob`) hash the file under `p.mu` on a stat-cache
  miss, so a large held file stalls every other project call for the time of one read; hash outside the lock and
  re-check the stat under it. → FM1b-4.
- `protocol/blob` is now touched (`ValidNodeID`): its gremlins run is due at `done` step 5 (the gate's header says no
  protocol package is touched; `TestValidNodeID` pins each boundary for it).

## Verified

Gate criteria replayed one by one from `gates/FM1b-2b.toml`'s own commands (never `mise run gate`), on the final tree:
`pregate`, `spec`, `protocol`, `fuzz` (red once on the `decodeAuthor` overflow above, green after the fix), `go-named`
(24 new, 1 edited, 17 guards with `-race`), `go-suite`, `go-mutants` (25 killed by their tests), `vitest` (623 tests),
`code-mutants` (14 killed, FM1b-2a's three replayed and killed), `types`, `old-anchors`, `old-mutants` (28 killed),
`simplify-report`.

## mutation protocol/blob

`protocol/blob` is touched (FM1b-1's `content.go`, FM1b-2b's `ValidNodeID`), so step 5 ran gremlins v0.6.0 on
`./blob` (4 workers, timeout coefficient 10, memcap). First run: 91.57 % (7 survivors: `content.go:112` and six
older ones in `wire.go`, never tested at their bounds). Tests added at each bound (`TestCodecBounds`,
`TestNodeIDSizeBounds`); second run: **97.59 %**, 0 timed out. The two survivors left are equivalent:
- `wire.go:169` `len(b) < 1` → `<= 1`: a 1-byte frame is refused anyway (every known kind needs ≥ 33 bytes, an
  unknown kind is refused); only the error text changes.
- `wire.go:187` `len(b) < sliceHead` → `<=`: a frame of exactly `sliceHead` bytes has an empty `bao`, refused by the
  next check (`len(s.Bao) < 8+length`); only the error text changes.
The 17 « not covered » include the `checkRange` case conditions (gremlins' case artefact): three of them mutated by
hand (`>=` for `> MaxSlice`, `>=` for `> maxOffset`, `!exact`) each make `go test ./blob` fail.
