# FM1b-2a — /simplify report

Reviewer: four review agents (reuse, simplification, efficiency, altitude) over the whole block diff, triaged by the
integrating Opus session; fixes applied by a Go agent (Opus) under the constraint that every mutant of the block's
catalogues (`internal/project/fm1b2a.mutants.toml`, `frontend/src/workspace/fm1b2a.mutants.toml`) stays killed by
the same test, its anchor moved with the code in the catalogue (the gate reads the catalogues, it pins only ids and
killing tests), and every anchor of the older catalogues stays found exactly once (criterion `old-anchors`).

## Applied

Go, `internal/project`:
- Altitude 1 (a kept name past `MaxPathLen`): the fallback `inkwell-kept-<8 random><ext if it fits>` is now a
  candidate of the same checked loop as the suffixed names (`ValidatePath`, listed, not a name Go owns), drawn by
  `keptFallbackName`: in the path's folder, or else in the nearest folder above it where it fits (the project folder
  always does). `maxRuleLine` is back to `MaxPathLen + 8`. `TestKeptNameFallbackWhenNoneFits/deep-folder` now expects
  the parent folder (1010 + 1 + 24 bytes pass `MaxPathLen` beside the path) and every case asserts the kept path
  passes `ValidatePath` and is listed. One sentence in spec §14 point 8 (after the fallback sentences, which the gate's
  `spec` criterion requires verbatim) and in plan §8.2 and §8.6.
- Reuse 1, efficiency 7: one candidate loop, `moveToFirstFreeAsideLocked(src, names iter.Seq[string])`, shared by
  `SetAside` and `keepLocked`; candidates drawn lazily (`asideNames`, `keptNames`); the collision check is
  `ownsCollisionKey`, per candidate, instead of a map of every owned file. A kept file that moved while the rule's
  bookkeeping failed is now reported (the error still returned), as `SetAside` already did.
- Efficiency 1-2, reuse 6: no step-1 recheck in `writeProjectionLocked`: the writer's own check under the same `p.mu`
  is step 1 (`want`); the step-2 recheck stays. `diskHash` hashes SHA-256 only; `hashDisk(rel, also)` adds the blob's
  BLAKE3 in the same pass only for `WriteBlob`.
- Simplification 7, efficiency 5: one lease check per write (in `writeEntry`, before any mark) and one per settlement
  (`settleSwapLocked`), as plan §8.2 says; `settleBeforeWriteLocked` and the check at the head of
  `writeProjectionLocked` are gone. `TestProjectLeaseLostStopsWrites` still kills P34.
- Simplification 6, altitude 7: one entry, `writeEntry(rel, plan)`, owns the lock, the lease check, the settlement of
  the path's mark, the call to `writeProjectionLocked` and the delivery of the reports after `p.mu`;
  `WriteProjectionAt`, `WriteBack` and `WriteBlob` only say what to write (`projectionWrite`). Mutants P10, P11, P12,
  P19, P24 moved with it.
- Simplification 8, altitude 8: `Close` is `errors.Join(p.root.Close(), p.closeInit())`; `closeInit` holds the one
  resource list, the lease last.
- Simplification 5: the overridable system calls (exchange, rename, link, ReplaceFileW, lock) are resolved once into
  `p.sys` (`sysCalls`), set to the native ones by `newProject`; tests assign them, and `openWith` / `createIn` take a
  setup function so a test sets the lock before the lease is taken. No `p.hooks != nil && p.hooks.X != nil` left for
  them; P31, P31b, P31c moved with `takeLease(ink, p.hooks, p.sys.lock)`.
- Simplification 3-4, reuse 7: each platform stub once: `replaceNative` in `replacenative_other.go` (`!windows`),
  `exchangeNative` and `oNoFollow` in `exchange_other.go` (`!linux && !darwin`); one `unsupported(err)` (EINVAL,
  ENOSYS, ENOTSUP, EOPNOTSUPP) used by `exchangeErr` and `noReplaceErr`. On Linux ENOTSUP and EOPNOTSUPP are one value;
  on macOS a no-replace rename answering EOPNOTSUPP now falls back to the link, as the spec's « natif … ou un lien »
  says. P7's anchor is in `unsupported`, still killed by `TestExchangeErrClassification`.
- Reuse 2-3: one `absWin(root, rel)` for `exchange_windows.go` and `rename_windows.go`. `replaceArgs` keeps its name,
  its empty-backup refusal and `TestReplaceFileArgsNeedBackup`; its NUL check is `strings.IndexByte`, as
  `windows.UTF16FromString` does. It does not call `windows.UTF16PtrFromString`: `golang.org/x/sys/windows` builds on
  Windows only, and `replacefile.go` must build and be tested on Linux (criterion `cross`).
- Reuse 4-5, efficiency 6: one regular-file hashing primitive, `hashRegular(r, name, info, w)`, on `openRead` (so
  `openHook` sees the read; `openFile` is `openRead` without a flag): regular, one name, opened `O_NOFOLLOW`, checked
  to be the file `info` describes. The judge (`classify`) and `hashDisk` use it; `classifyPathLocked` hands it the
  `lstatPath` result (no second `Lstat`), `classifySwapLocked` its own `Lstat`. `classOld` / `classHers` kept.
- Altitude 3: mutant P12's replacement writes with `store.Write(...)`, so only COH1a3's catalogue names
  `WriteAtomicFrom`.
- Simplification 9-10: `disposeLocked` is a switch (P3's anchor moved); reports are `displaced{rel, kept}` instead of
  `[2]string` (P20's anchor moved).
- Simplification 1-2: `publishAbsentLocked` publishes through `publishGoneLocked` (which now wraps its other errors as
  « publish »); one `completeLocked` (sync, `afterPublish`, judge, record) ends both publications (P28's anchor moved).

Go, tests:
- Altitude 5 (`internal/bridge`): the deadline is in the shared `storeClient.recv`; `recvNotice` and `noticeWait` are
  gone.
- Altitude 6, 9 (`internal/app`, `internal/project`): the global `live` registry (`liveproject_test.go`) is replaced by
  `relaunch(t, prev, path)`, which closes the project the previous launch held there and opens the folder again; each
  call site names that project (`nil` for a copy or a folder the join made). `root_test.go`'s `recorded` goes back
  through `Open` and `Meta`: it closes `p`, reopens the folder as the next launch would, and returns the reopened
  project.
- Altitude 2: `owned.json`'s `group` has readers: `TestOwnedRecordVectors` asserts each group (and the ungrouped
  vectors) has at least one valid and one refused case; `TestOwnedRecordSwapMark` selects its vectors by
  `group == "swap"` instead of a substring of the record (the same 16 vectors).

TypeScript, `files.svelte.ts`:
- Altitude 4: `#discover` ends the « moved » banners (`#dropMoved`) on the listing it already reads, in both its
  branches (discovery off or locked, and the pass); the second `Listed` subscription (`offPrune`) is gone, and
  `#offDisplaced` is the `Displaced` subscription itself. The `Listed` subscription line (`discover.mutants.toml`'s
  `listed` anchor) is unchanged, so no older anchor moved.

## Set aside

- Efficiency 8: preparing the temporary (`store.Prepare`, up to 100 MiB for a blob) outside `p.mu`. Set aside: it
  moves the recheck's window and needs a measure of the lock's hold time under a large write. → FM1b-4.
- Efficiency 4: one batched directory fsync per settlement instead of one per kept file and per folder. Set aside:
  changes the durability order the model checks; with a measure. → FM1b-4.
- Efficiency 3: skipping the hash of the displaced file when its `fstat` identity is the one recorded. Set aside: it
  needs the racy-timestamp rules (FM1b-1's retired stat cache) applied to the judge. → FM1b-4.
- Reuse 8: a generic acknowledged-notice set and subscribe helper shared by `NotifyExternal` and `NotifyDisplaced`
  (Go) and their webview listeners. Set aside until the next notice type lands, where the second use shows the
  shape. FM1b-2b adds none (plan §8.3): → FM1c.
- `rand.Text()` per write for the two swap names: two 26-character draws per projection write, negligible beside the
  write itself; kept.

## Verified

`mise run lint` clean; `go vet` for linux, windows and darwin; `go test ./internal/project` (through `heavy.sh`). Gate
criteria replayed one by one from `gates/FM1b-2a.toml`'s own commands (never `mise run gate`): see the session report
for `pregate`, `spec`, `cross`, `go-named`, `go-suite`, `go-mutants`, `old-anchors`, `old-mutants`, `vitest`,
`code-mutants`, `types`.
