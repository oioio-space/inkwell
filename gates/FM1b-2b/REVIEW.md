# FM1b-2b — cross-family review of the gate before the freeze

Complete tier. Codex is out of quota until 2027-01-06 and Antigravity until about 2026-12-20; OpenRouter is not
recharged (owner's choice). The cross-family reviewer is Nemotron (free, opencode, read-only brief), alongside a blind
Opus review. The gate author (architect, Opus) fixed what was real; the integrating session checked each major against
the code before acting. Raw outputs are kept outside the repository by the integrating session.

## Round 1 — both REJECT

| Reviewer | # | Finding | Triage and fix |
|---|---|---|---|
| Opus | M1 | `ErrNoSafeReplace` on the arrival path: `WriteBlob` failing inside `Files.materialize` lands in `Files.fetch`'s `default:` and is retried every `retryBroken` (5 min), with no banner | Real (checked in `internal/app/files.go`). The path is `unsafe` for that version, never retried until a new version or path, announced once through `NotifyExternal`; `BlobState` answers « unsafe » and the webview raises the « unsafe » banner. `TestArrivalUnsafeFolderNotRetried`, FM1b2b-T11; mutants A8, `unsafeblob` |
| Opus | M2 | No crash test for « Garder le mien » (putBlob with replace, change of `content`, `Referenced`, settlement) | Real. `TestKeepMineResumesAfterRestart` (`after-putblob`: the replacement claim pending, the path held, never written; `after-content-change`: her bytes adopted with no write); mutant P8 |
| Opus | m3 | `TestStoreServerDisplacedPendingUntilAck` and the acknowledgement vector are edited by the block, yet listed as guards | Moved to an « edited » list; new criterion `old-mutants` replays FM1b-2a's R1 against it, with the other earlier mutants on the rewritten files (28); go-named checks the vector's wireHex |
| Opus | m4 | A kept name used again while an acknowledgement is in flight: the late acknowledgement ends the new notice | Each notice carries a sequence number Go assigns, echoed by `OpAckDisplaced` (decision 21 revised). Subtest `kept-name-reused`, mutant R4, FM1b2b-T10 |
| Opus | m5 | Go mutants not measured | Overlay mutants timed: app 1.7 s, project 0.7 s, bridge 10.3 s; no split needed |
| Nemotron | 1, 4, 5 | The spec criterion requires draft sentences; `Service.Fetch` has no stored-size check; a path displaced twice loses a notice | Not defects of the gate: each is the intended red state, what the block adds |
| Nemotron | 2 | = Opus m3 | As above |
| Nemotron | 3 | Mutant ids do not map one to one to killing tests | Not a defect: one id is one fault at one anchor, and a test may kill several (A2 and A4, stated in the gate) |

Nemotron also wrote a stray file into `gates/` despite its read-only brief; the integrator removed it, and the round 2
brief says in bold that no file may be written.

## Round 2 — Nemotron ACCEPT, Opus REJECT on the wire proof

| # | Finding | Fix |
|---|---|---|
| M | « unsafe » was not pinned across the wire: no vector, and nothing proved the store server reaches `Files.BlobState` rather than the `Project.BlobState` that `Files` embeds | Vector « blob state: unsafe » required in go-named and vitest; `TestStoreServerBlobState` covers every state from the server's `Tree`; `TestStoreServerBlobStateThroughFiles` (internal/app, where the `writeBlob` seam lives) wires the server over `*app.Files` as `cmd/inkwell` does; mutants R5 (the encoder never answers « unsafe ») and A9 (`Files.BlobState` not overriding) |
| m1 | FM1b-2a's frontend mutants on the rewritten displaced code were not replayed; old-anchors let a moved anchor pass unreplayed | `code-mutants` replays `nodisplaced`, `nomoved`, `noack` against FM1b2a-T1..T3 (killed on 41ebbf7); old-anchors compares each catalogue with its BASE version and fails on a dropped mutant or a moved anchor no criterion replays |
| m2 | The notice vector check was loose | It requires the payload to start with the acknowledged path and a 0 byte after the number, and wireHex to be id 0, status 0x0c, then the payload |
| m3 | BN-8 visible copy edited outside, BN-9 holder fault count | `TestHeldPathNotRetried` subtest `visible-then-edited` (pushed once); `TestSizeFaultNeverRequestedAgain` asserts the proving holder's fault count unchanged and the partial map removed |
| m4 | A restart releases the unsafe mark | Subtest `restart`: a new `Files` over the same store tries the write once again |
| m5 | Counts and caps | go-named comment 24 new, 1 edited, 17 guards; 25 Go mutants (9 app); an internal/blob overlay mutant measured (0.5 s); both `gate_pkgs.py` calls of go-suite under a `timeout` counted in the sum (2680 s ≤ 2700 s) |

With the round 2 fixes applied and every criterion rerun on 41ebbf7 (red for its stated reason, or green as a guard),
the gate goes to the freeze.

## Code review

### Round 1 — blind Opus REJECT (one major), Nemotron void

Nemotron's round-1 code review is void: it read the main tree (`/home/mathieu/GolandProjects/inkwell/...`) instead of
the block's worktree, so its findings describe the code before FM1b-2b (for example « `Fetch` returns early without
the stored-size check », which `internal/blob/service.go` of the block already makes). None of them is triaged.

| # | Finding | Fix (test first, seen failing on the code before it) |
|---|---|---|
| 3.1 M | After a webview reload, Go's pending held or unsafe notice reaches the page before the tree is placed (`#blobs` empty, or no `FileDocs` yet): the workspace hands it to `Followers.notify`, where it is parked for good; the banner never comes back and the path stays held until Go restarts | Root: a blob path's notice was routed by a state of the page not yet built. `Followers.takePending` gives a parked report back, and the reconciliation, right after `#blobs` is set, reads the `BlobState` of every placed blob path whose notice was parked. Only noticed paths are read: reading every newly placed path would make Go hash every blob file at the first start. FM1b2b-T3b (notice before `FileDocs`) and FM1b2b-T3c (notice before the first reconciliation): the held banner once, « Prendre la leur » works |
| 3.2 m | A held path whose file leaves (she removes it, or puts the node's bytes back, or `Files.SetAside` lands between the write's refusal and the arrival's mark) stays excluded by `dueLocked` until a restart | `Files.BlobState` releases a held path that the project finds absent or visible, then pokes the loop. The racing mark is announced, so the webview reads that state. `TestHeldPathReleasedWhenHerFileLeaves` (removed, theirs-put-back, set-aside-race). An unsafe path is not released by an absent or visible file: the folder, not the file, refused the write (`renameNoReplace` refuses an absent path as well), and releasing it would loop write, announce, read |
| 3.3 m | `ErrBlobMoved` is ignored: the path stays due, and the fetch and write run again at once, in a tight loop while the project's tree and `Files.paths` disagree | The path is `outdated` for that version and waits for the next tree, which clears the mark. A mark from a write tried before the last `SetTree` is dropped, so a tree that gives the version again is never missed. `TestArrivalBlobMovedWaitsForTree` (fixed clock: one write over four wake-ups, nothing in `failed`, written at the next tree) |
| 4.2 m | A notice for a blob path whose node then leaves the tree (`BlobState` « none ») is never ended and is sent to every connection | `StoreServer.NotifyBlob` marks the arrival's notices, which `cmd/inkwell` wires to `Files.SetOnHeld`. `endBlobNotice` ends such a notice on « none » too, while a text path's outside edit, which also reads « none », stays its follower's. `TestStoreServerBlobNoticeEndsWhenNodeGone` |
| 4.1 n | `Project.BlobState` hashes under `p.mu` | Noted, not changed: it matches `WriteBlob`, and the hashes are cached by stat since /simplify E2 |

Mutants: no id added or removed. A4's anchor (`delete(f.held, rel)`, now also in `Files.BlobState`) moved to its
`SetAside` context and is still killed by `TestTakeTheirsWritesTheCopy`. Every other 2b anchor is unchanged and found
once.

Replayed after the fixes with the gate's own commands (not `mise run gate`), each passing: pregate 12 s, go-named 5 s
(24 new, 1 edited, 17 guards, -race), go-suite 138 s, go-mutants 44 s (25 killed), vitest 62 s (625 tests),
code-mutants 173 s (14 and FM1b-2a's 3 killed), old-anchors 1 s (347 anchors, 5 moved and replayed), old-mutants 27 s
(28 killed), fuzz 62 s.

### Round 2 — blind Opus REJECT (finding 2, major), fixed; minors fixed

| # | Finding | Fix (test first, seen failing on the code before it) |
|---|---|---|
| 2 M | BN-9, an honest node never becomes faulty: `Files.SetTree` kept one version per hash (`wanted[h] = blob.Ref{Hash: h, Size: e.Size}`), so a forged node of the same hash and another size, placed after the honest one, made the hash a size fault: the honest path was never written and read « damaged at its author ». The blob service had the same fault one level down: concurrent `Fetch` calls of one hash shared one download and its answer whatever their size | Root: a size was judged per hash, not per version. `Files` keys `wanted` (now the paths of each version), `authors`, `failed`, `refused` and `flying` by `blob.Ref` (hash and size); `inTree` keeps the hashes for `referenced`; `Status` counts a version stored only at its size. `Service.Fetch` shares a download's answer only with a call for the same size; a call for another size waits for it, then judges its size against the store on its own. `TestSizeFaultIsTheForgedVersionAlone` (stored, fetched: the honest path written, `SizeFaults` the forged path alone), `TestFetchTwoSizesOfOneHash` (honest-leads, forged-leads) |
| m | « Prendre la leur » did not cancel a pending « Garder le mien »: `setAsideBlobLocked` left the replacement claim, and the resumption then wrote her bytes into `content` against her last choice | `setAsideBlobLocked` retires a pending replacement claim in the same saved record; `Files.SetAside` stops serving the bytes it stored. `TestTakeTheirsRetiresKeepMine` (project: across two restarts; app: no claim pending, her bytes no longer referenced) |
| m | A blob node that left the tree kept its held or unsafe banner, and Go sent its notice to every connection forever: an outside edit of the held file (`NotifyExternal`) dropped the blob-notice mark, so « none » no longer ended it | Webview: after `#blobs` is set, every held or unsafe path no longer in it loses its banner and its state is read once, after the tree reached Go, which ends the notice. Go: an outside edit keeps the blob-notice mark (an acknowledgement still ends either). FM1b2b-T3d (held), FM1b2b-T3e (unsafe); `TestStoreServerBlobNoticeSurvivesOutsideEdit`. `TestStoreServerBlobNoticeEndsWhenNodeGone` now collects every notice of the second connection (`noticesBeforeAnswer`): reading one let it pass by map order |
| m | `#resumeReplace` wrote the claimed bytes into the node without checking that her file still held them: a third version in the node | The resumption asks Go to judge her file again (PutBlob as the replacement, which takes only the same bytes under the pending claim); other bytes, or none, retire the claim, `content` unchanged; a refusal for room leaves it pending. `SettleClaim` of a replacement retired while the tree gives the path its blob node ends the claim alone, so the path stays the node's and held (a plain retirement would drop the path from Go and the node's entry would be refused as taken). FM1b2b-T5b (unchanged: resumed), FM1b2b-T5c (changed: retired, `content` the node's, the path held); `TestRetiredReplacementLeavesThePathHeld` (and after a restart) |
| 4 n | `Project.BlobState` hashes under `p.mu` on a stat-cache miss | Noted for FM1b-4 in SIMPLIFY.md, « Set aside » |

Mutants: no id added or removed. A1's anchor follows the rename to `authors[v]`; A5's replacement keys `failed` by the
version, as the code now does (the same fault: a size fault sent to retryBroken). Every other anchor is unchanged and
found once.

Replayed after the fixes with the gate's own commands (not `mise run gate`), each passing: pregate 14 s, go-named 9 s
(24 new, 1 edited, 17 guards, -race), go-suite 139 s, go-mutants 33 s (25 killed), vitest 61 s (629 tests),
code-mutants 203 s (14 and FM1b-2a's 3 killed), old-anchors 1 s (347 anchors, 5 moved and replayed), old-mutants 37 s
(28 killed), fuzz 63 s; types 6 s.
