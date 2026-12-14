# FM1b-1 — /simplify report

Reviewer: four Sonnet review agents (reuse, simplification, efficiency, altitude) over the whole block diff (`git diff
main`, 69 files, 6230 lines), triaged by the integrating Opus session; fixes applied by a Go agent and a TS agent
under the constraint that every mutant anchor of the block's catalogues and of the older ones stays found exactly once.

Before the review, the integrator's own read of the TS half found one defect, fixed then: a retired blob file was
hashed and stored again at every pass (up to 100 MiB) before Go refused it, against the gate's FM1b1-T9 « no putBlob at
the next pass » and W111. Go now keeps the stat of a retired path whose bytes it verified, `PutBlob` refuses it with no
read, and the listing marks it `retired` so the pass makes no `putBlob` (decision in `docs/autonomous-decisions.md`,
FM1b-1 choice 3; tests `TestPutBlobRetiredUnchangedIsNotRead`, `TestPutBlobRetiredChangedIsHashedAgain`,
`TestListMarksRetired`, FM1b1-T9a's putBlob count, each seen failing by a manual mutation).

## Applied

Go:
- Efficiency: `ClaimBlob` takes the `fs.FileInfo` of `PutBlob`'s read; under the lock one stat, and if size and
  modification time match, the hash just computed is the current one: no second read of up to 100 MiB under `p.mu`.
  Otherwise it hashes as before (`TestClaimBlobStatOfTheRead`: other size, other mtime at the same size, unchanged, nil).
- Reuse: one claim-identity format, `protocol/blob.ClaimIdentity` / `SplitClaimIdentity` / `ClaimIdentitySep`, used by
  `internal/app` and `internal/project` and the tests (`TestClaimIdentity`); `NodeIDSize` exported once; the hand
  hex loop of `validBlobIdentity` replaced by decode plus lower-case.
- Reuse: one retired check, `checkRetiredLocked`, shared by `ClaimBlob` and the text `claimLocked`.
- Simplification: `retiredStat.kept` dropped (the cache entry is cleared wherever `p.retired` changes);
  `retiredUnchangedLocked` collapsed; `claimBlobFile` reuses `blobClaim`; `conformance/blobnode.go`'s redundant length
  check dropped (the length check now runs before the decode).
- Efficiency: `List` reuses the modification time `listDir` already read instead of a second stat per retired path;
  cache entries of paths no longer listed are dropped.

- Kept against the reuse finding: the text claim (`claimLocked`, tree.go) keeps its retired check inline, because
  FM1a's frozen mutant R1 targets `if kept == hashOf(raw) {` (gate criterion `old-anchors`); the blob claim uses
  `checkRetiredLocked`, with the same logic.

TypeScript:
- Reuse: `blobClaimIdentity` / `splitBlobClaimIdentity` in `blobnode.ts`, used by `files.svelte.ts` (the `BLOB_CLAIM`
  regex and `blobInfoOf` gone), the fake disk and the tests (new test « BN-3 a blob claim's identity is … »);
  `tryParseBlobContent` shared by `fileIndex.ts` and `urlHistory.ts` (`readContent` gone).
- Simplification: `MadeBlob` gone (only the actor was read: a map of node id to actor); `writeNodes` has one `put`
  helper and a top-level `parentOf`; `#claimBlob` uses a `REPORTED` set; a shared `PubBase`; `#referenced` with the
  other fields; fake disk alias and stale comments fixed.
- Efficiency: one `#removed(g)` (one `urls.update`) per publication or resume pass, passed to `#resumeBlob`;
  `#sendReferenced` skips `referencedOf` when G's heads did not change since the last send; dir node ids memoized
  per `writeNodes` change.
- Kept by naming: `removedBy` in the blob branch of `#resume`, so that ED1's `const wroteIt = actor …` and FM1a4's
  `!removed.has(c.doc)` anchors stay found once.

Hardening after the owner's question on a « small base of our own » (decision FM1b-1 choice 3): the retired stat
cache refuses a modification time within 2 s of the check (git's racy-git) and compares ctime where known.

## Set aside

- Altitude: a discriminated `Placed` (`url` only on text nodes, a neutral key for blobs) would let the compiler keep
  `blob:` keys from URL code. Set aside: a type refactor of every `Placed` consumer, beyond this block's diff;
  FM1b1-T10 and mutant `urlkey` guard the four consumers today. → FM1b-4.
- Altitude: storing the claim kind in the owned record instead of telling a blob identity by `|`. Set aside: a format
  change of the owned record for no behaviour gain; a text claim's `doc` is an `automerge:` id, which never holds `|`.
- Altitude: a listing `refusal` enum instead of the `owned`, `optOut`, `retired` booleans. Set aside: a wire change of
  the local bridge listing for no behaviour gain.
- Altitude: the fake disk mirrors Go's claim order by hand; a shared vector set driving both would remove the mirror.
  Set aside: the claim order is proven on the Go side by its own tests and mutants; a cross-language claim vector set is
  coherence work. → FM1b-4.
- Altitude: `filesPeer.addBlob` settles the claim in the Go test peer, and `TestReplacedImagePropagates` stores its
  replacement with `Blobs().Put`: republishing an owned path (« Garder le mien », BN-5) is FM1b-2's work, which restores
  the replaced-image path through `PutBlob`. → FM1b-2.
- Altitude: the `@noble/hashes` alias in `vite.config.ts`. Checked: the frontend has no direct dependency on it and
  resolves the protocol package's only copy (2.4.0), so production resolution is unchanged; kept.
- `Content.SizeFault` in the deadcode baseline: used by arrival (BN-9) in FM1b-2, which removes the entry. → FM1b-2.
- Fake disk: `listFiles` still rebuilds its `sizes` map per call: derived from maps many paths mutate; test code only.
- Efficiency: discovery publishes blob files one at a time (three bridge calls each). Set aside: a one-time cost per
  new file, measured inside FM1b1-T6's 1025-file pass; bounded concurrency is a design change to FD-4's per-file
  order. → FM1b-4.
- Reuse: one `size-mtime` fingerprint for `retiredStat`, `Project.Version` and the watcher. Set aside: three types for
  three different purposes; unifying them touches code outside the diff.

## Verified

Go: `go test` over `protocol/blob`, `protocol/conformance`, `protocol/cmd/vectors`, `internal/project`, `internal/app`,
`internal/bridge` (through `heavy.sh`); the gate's `go-named` (15 new tests and 4 guards, `-race`) and `go-mutants`
(B1–B5, C1–C9, A1–A5, R1 all killed); `mise run lint` clean.

TypeScript: the gate's `types` (0 svelte-check errors), `vectors` (generator output equals the committed file),
`vitest` (585 tests, named ones passed) and `code-mutants` (control green, 22 mutants killed); `mise run lint:mutants`
(449 entries, 0 problems). `old-anchors`: green after the text claim's inline retired check came back (the only
anchors not found once, ed1 M4 and internal/project G1, G4, were already stale on main → FM1b-4).
