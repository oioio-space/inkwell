# FM1b-5 — /simplify on the block diff

Reviewer: Claude Opus 5.5 (integrating session), with four parallel review agents (reuse, simplification, efficiency:
Sonnet; altitude: Opus) on the whole code diff of the block (4255 lines, Go and webview, against the freeze fb5c416),
then one Opus agent applying the kept findings; every change re-read by the session. Earlier on the same code: a
cross-family code review (Nemotron 3 Ultra, ACCEPT, no finding).

## Applied

- **« Mine » from this device's actors, never from a device claim** (altitude). BlobVersions' « Vous » and BN-14's
  « votre version » and skip-own tested `versionAuthor(...)?.peer === me`, a second answer to « is this mine? » beside
  FileDocs' actor set; a writer claiming our peer id would have got « Vous » and hidden our toast. Now
  `#actors.has(authorActor(actor))`, as history/people.ts rules; new test FM1b5-12e.
- **One author resolver** (altitude). Version rows, toasts and activity lines name a person through `authorBook`
  (claim name, presence, signed roster), as the text history does; « quelqu'un » only when nothing knows the actor.
- **One winner comparator** (altitude). `newestOpFirst` in fileIndex.ts, used by `contentOps` and urlHistory (it was
  copied); the old fm1b2b `winner` anchor is unchanged.
- **BN-14 computed once, after placement** (altitude). `UrlHistory.update` consumed `added` as a side effect from four
  callers, so a discovery pass reading it before a new path was placed could lose a notice. It is now pure (returns
  unchanged, gained or whole) and the notice compares each blob node's winner with the last winner seen, filled
  silently on a first or whole read.
- **A fake disk that holds what Go holds** (altitude). fakeDisk.ts no longer treats every hash a tree named as stored
  forever with a hand-set `lost` set: arrivals and puts are stored, revive and put marks last an hour, and `collect()`
  drops the unreferenced, as internal/app's `recent` and internal/blob's GC do. FM1b5-6b and FM1b5-18 reach « Pas sur
  cet appareil » through it.
- **The claimed mark at its root** (altitude, Go). `claimBlob` set `claimed` for every claim, a BN-11 publication from
  the path included (internal/project/claimblob.go:107); only `judgeBlobLocked`'s edited-or-held test misread it, and
  the first fix rebuilt the distinction there (`keptClaimedLocked`), which also moved the line that FM1b-2d's Go mutants
  P1 and P2 anchor on (old-anchors red). Now a publication with `onlyIfBase` sets no mark and keeps the copy's record:
  her file is judged against the base like any edit, and WriteBlob records it once the node carries her version.
  `keptClaimedLocked` is gone; J1 sits on the new branch, killed by TestLostWriteRejudgedAtBase.
- **Efficiency.** Each `content` parsed once (hash and size kept in the version record); versions sorted and truncated
  once per touched node instead of per op; no array copy per op; `update` returns at once on unchanged heads; a
  path→blob map replaces linear finds; workspace copies blob paths and the shown file's versions into `$state.raw`
  (the `#filesSeen` counter is gone).
- **Reuse.** `workspace.showVersions(path)` for the row menu and the toast; ReplacedToast is one `<Toast>`; helpers
  `#timed` (timer lifecycle), `contentOf` (a node's `content`), `hashBytes` (hash validation for three encoders),
  `decodeU64` (shared with `decodeTooLarge`), `arrowStep` (listbox keys, shared with HistoryPanel); dates through
  history/when.ts, sizes through Intl unit formats (three catalogue keys dropped; the gate requires none); Go:
  `ReviveBlob` asks `Size` only (no Has then Size), `markRecent` shared with `put`; e2e rig pages behind throwing
  getters.

## Set aside

- **Drop `#gone`** (the failed-revive set): it covers the window between a failed revive and the next `blobsHeld`
  answer, so « Pas sur cet appareil » shows at once; removing it would show a dead action until the next render.
- **Cache `blobsHeld` across renders**: a held version can be collected meanwhile; one bounded request per list is the
  cost of a fresh answer (W111 measured 46 ms for the list).
- **Merge the two « Annuler » kinds, or writeContent's two guards**: both would move anchors of FM1b-2d's committed
  catalogues (`undoother`, `norecheck`); the duplication is two lines.
- **One toast slot for undo and notices**: a BN-14 notice for another file would cancel BN-11/BN-13's « Annuler »
  before its 10 s.
- **Move the e2e timer probe to helpers.ts**: no other spec has one.
- **Per-peer throttle of BN-14 notices** (spec review): see gates/FM1b-5/REVIEW.md.

## Verified

After the changes, each with its own gate command: FM1b-5a go-named, go-mutants (11 killed), go-suite, old-anchors
(452 found once), old-mutants (56 earlier mutants still killed); FM1b-5a2 vitest (734 tests), code-mutants (27 killed), old-code-mutants
(32 killed), types; `mise run fe:check` (2186 passed); FM1b-5b build and e2e (FM1b2-E2E-1 to 5 and FM1b5-E2E-1 to 3; list 43 ms, toast 46 ms, other disk 71 ms).
The e2e first failed on its own wording: sizes now come from Intl, which writes « 3 ko », the kilooctet symbol GNOME
Files uses in French; the e2e expectations and the plan follow it (gate FM1b-5a2's comment for FM1b5-17 still reads
« 6 Ko »: a frozen comment, not an assertion).

## Follow-up: netsim harness clock (2026-12-16)

Reviewed the netsim.spec.ts change (scenario 8, blobs) for reuse, simplification, efficiency and altitude: the order
of cut, absence and publication is now read on `performance.now()` (monotonic, sub-millisecond) instead of
`Date.now()`, whose 1 ms grain let the absence and the publication share a millisecond on the candidate run; the wall
clock is kept only for the printed timestamp. No helper exists for this in the e2e helpers; nothing set aside.
Verified: FM1b-5b netsim criterion, two seeds, B1-B3 pass.
