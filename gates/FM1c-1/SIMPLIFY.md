# FM1c-1 — /simplify report

Reviewer: Claude Opus (three blind Orca review workers on the witness diff vs 27e48407, the freeze commit), then the
integrating session, which read the final diff and replayed the checks below. The witness was written by a Sonnet
worker; each review round (REJECT 3 M 6 S 9 N, REJECT 1 M 1 S 7 N, ACCEPT 0 M 0 S 3 N) was followed by a fix round and
a blind re-review of the fixes. The angles of each review: correctness against AR-1..AR-10, invariants, reuse,
simplification, efficiency, altitude, mutants of the frozen tests, benchmarks of the hot paths.

## Applied

- **A refused-for-size file is judged at the tree, not at its fetch** (altitude, AR-2/AR-5/AR-10). The refusal was
  learnt only when a fetch started; under a pause or behind eight smaller files the oversized one read « En pause » or
  « 0 % ». `treeArrivalLocked` refuses every version over the bound as soon as the tree names it (the size is in the
  tree) and the `ErrTooLarge` branch of `fetch` is gone (unreachable).
- **One judgement of the quota in the store** (altitude, AR-8). `Store.Plan` ended the pause with another count than
  the `Store.hold` that raised it (a stopped download of a deleted file, a forged twin node), so the pause fell while
  the rest did not fit and a new file came in under « Plus tard ». `Plan` now counts as `hold` does: each hash once, at
  its largest size within the file bound, plus the holds of hashes not planned; proved equal on 3,000 random cases and
  safe when a download ends during the count (it only keeps the pause until the next tree). [done]
- **A file wholly here never « waits for a person »** (AR-2/AR-4). `fetch` ends the wait clock once the bytes are
  verified, so a slow copy (USB, network folder) reads « Réception » and never « En attente d'une personne qui l'a ».
- **`Held` is bounded by the version's size** (peer input, AR-5): `min(partial, Size)`; a forged size cannot give 100 %
  or a negative « missing ».
- **One fact for « the tree is due »** (simplification, AR-7): `#treeDue` is state and `#answered` is derived from it
  and from the arrival's staleness; `arrival.stale` and `refreshSync` read the same fact, so the current version can no
  longer flash « Pas sur cet appareil » between a version change and its tree.
- **A closed project cannot clear the next one's state** (AR-6): `FileDocs.stop` drops its tree job and `sendTree`
  checks the generation at its start and in its `finally`.
- **The store is asked only for versions with a due path** (efficiency): the per-tree `stat` of every stored blob
  (about 16 ms for 10,000 files) is gone; `BenchmarkFilesSetTree` watches it (−33 % against the first draft).
- **One snapshot of unfinished downloads per `Status`** (efficiency): `Store.Partials()` replaces one lock, one hash
  encoding and one lookup per file; it reuses `hashFromName` for the key; the awaited path is passed to
  `appendAwaitedLocked` instead of being looked up again.
- **The arrival view is written once** (reuse): `arrivalRow(a, path)` in `arrival.ts` and one `ArrivalStanding`
  component for the file card, the picture view and the versions list; the sidebar builds the rows once per push.
- **No repeated announcement while receiving** (AR-9): the live region is dropped only while a percentage is shown;
  the fixed states (refused, damaged, failed, paused) keep their single announcement.
- **A verified slice counts only when it adds bytes** (AR-4): a holder replaying one slice no longer keeps the file
  « en réception » at a frozen percentage.
- **Size faults are left out of `Plan`'s input** (AR-8); a refused « Recevoir le reste » is said with the existing
  alert surface (`quota.receiveFailed`), as `change.flushFailed`.
- **Prunings share one form** (`maps.DeleteFunc` for `heard` and `refused`); dead `.item > .anchor` rule removed;
  misplaced comment on `status` moved back; `asking` and `hex.Decode` comments say what really happens; benchmark seeds
  are created once per process, in their own folder, and closed.
- **Last pass after the third review**: its two notes applied (the pruning of `heard` gets its test, proved against
  the mutant with the pruning disabled; `Partials` reuses `hashFromName` and the `encoding/hex` import goes), and an
  unused `beforeAll` import that Biome flagged in `locations.test.ts` removed.
- **After the UX walkthrough** (`docs/ux/walkthrough-2026-12-31-fm1c1.md`, agent `ux-tester`, two to three real instances; two
  blind Opus reviews of the fixes, REJECT 0 M 2 S 5 N then REJECT 1 M 0 S 6 N on a guard of mine, product code
  accepted): a row whose file is not here yet opens like any other and says where it stands (AR-7; the open path
  dropped every path absent from the disk list); a failed visible copy is retried, with **one wait for the disk**
  (1 s growing to 30 s, the eight versions tried longest ago per wait, a success clears it, a tree zeroes it, the
  warning once per wait; a failed copy had inherited the 5 min wait of a damaged blob and no tree retried it; 10,000
  files on a full disk: 48 attempts the first minute instead of 60,000, 16 a minute instead of 20,000, at most 8 per
  tree instead of a full round); the open picture keeps its old version with the arrival sentence while a new one
  comes (AR-7), in **one `.file-view` element** for all states so the keyboard focus survives the landing; the bar is
  drawn in forced colours (WCAG 1.4.11) and keeps its width beside the waiting sentence; after « Plus tard » the
  focus goes to the status item and after « Recevoir le reste » back where it was, checked after the move; the
  « gone » check reads the row before the HEAD so a copy written in between is never said gone. Each defect got its
  failing e2e first (`frontend/e2e/ux/UX-FM1c1-*.spec.ts`, no `timeout=`, no fixed wait). [done]
- **CI fixes of the first candidate run**: `ex0b1.spec.ts` reads only the folders that hold an `inkwell-plugin.json`
  (the frozen spec put a test file in `src/ext/`); `ex0c1.spec.ts` pins the new status item `app.arrival` (an empty
  `display: contents` slot while nothing arrives, the mechanism of every status item); `ws` raised to 8.23.4 by a
  pnpm override (three High advisories, `happy-dom`'s only dependent); `scripts/qpush.sh` refuses options (a reviewer
  ran `qpush.sh --help`, which ran pregate and `git push --help`; a first guard refused every argument and would have
  stopped `candidate.sh`, caught by the fifth review). [done]
- **Tests added for the mutants the frozen tests missed** (eleven Go tests, six Vitest cases): a stored version whose
  copy failed stays awaited through a tree; a verified slice ends « waiting »; paused goes before failed; a damaged
  stored blob is not « failed »; `ErrBlobMoved` keeps the wait; « Plus tard » is reset by `stop`; the four AR-8
  cases; the replayed slice; the pruning of `heard`; the generation check in the `finally` of `sendTree`. [done]

## Set aside

- `arrivalRow` beside `arrivalRows`: the same order twice, but one path does not pay for the map of all (the comment
  says so).
- The awaited list kept between two calls of `Status`: a cache to invalidate, for under 1 ms per 10,000 files.
- `heard`, `failed` and `flying` merged in one record per version: clearer, but it touches the frozen BN-8 code → a
  coherence block if wanted (COH1a).
- The loading card of `App.svelte` on `ArrivalStanding`: another element (`shell.file-loading`), untouched by this
  block.
- The `.file-view` style also in `ImageView`: styles are scoped per component and the picture itself still needs it.
- Two narrow cases where `Plan` may still count too little (a stored blob found damaged between `Has` and the lock; a
  stopped download renamed with a forged smaller size): the pause may fall once and come back; the quota is never
  exceeded because `hold` decides. Not worth more code.
- The `stopped` flag of `history.spec.ts` that worked around the `stopInstance` bug fixed here → FM1c-7.
- A mid-reception benchmark case (some stored, some partial): the two measured extremes bound it.
- From the UX rounds: the quadratic `pump` on a first arrival of many failing files (12 s of CPU at 10,000) is older
  than this block → COH1a; `focusContent` and `focusBack` merged (two intents); the UX e2e rig `fm1c1Rig.ts` merged
  with `fm1bRig.ts` (another block's rig) → COH1a; one helper for « `status` unless receiving » (two short uses);
  `newFullDisk`/`newRefusedCopies`/`newFullStore` merged (they fail different layers); `App.svelte`'s loading card
  drawn by `ArrivalStanding` and the focus lost when a picture is clicked from the editor (older, same kind of fault
  as the one fixed here) → COH1a; `disk.since` outliving its fault when every failed version leaves without a
  success (the next fault starts at 30 s, a tree still retries at once); UX-FM1c1-5 and -6 (the counter and the
  waiting sentence follow AR-5 and AR-4 to the letter) → FM1c-10.

## Verified

- Go: `-run FM1c1 ./internal/app ./internal/bridge`, also with `-race`; full `./internal/app` (128 s) and
  `./internal/blob`; `-run 'Plan|Quota|Partial'`: all pass.
- Vitest: the `*.fm1c1.test.ts` files, `arrivalSaid.fm1c1.test.ts`, `BlobVersions.test.ts`, `arrival.test.ts`
  (11 files, 43 tests) and the wider run of round 1 (37 files, 643 tests): pass.
- svelte-check 0 errors; Biome clean on the changed files; `node scripts/ux_elements.mjs --check` passes and the
  generated `static.json`/`pending.json` are byte-identical to `--write`/`--pending` from HEAD.
- Mutants: 16 replayed by the third review (14 of round 2, 2 added), all killed after N1 of that review.
- Frozen files: the index was empty before the witness was staged, and the witness touches none of the 17 files of the
  freeze commit.
- UX rounds: six e2e `UX-FM1c1-*` red then green on Chromium; `files_fm1c1_retry_test.go` (synctest, named helpers;
  storm, heal, never-writable, grow-apart) with seven mutants of the disk wait replayed and caught; `ImageView`,
  `ArrivalBanner`, `workspaceGone` Vitest cases red then green; the re-walk closed the six defects with no
  regression (merge). The retry path adds one map lookup per due version in `pump` and one disk-wait reset in
  `SetTree`, both empty in the benchmarks above, so no new benchstat run: the cost is in the failing state, measured
  as attempt counts.
- Benchmarks (HOT_PATHS `internal/app`, `internal/blob`): base = `main` 733b1a3a (6a4185c1 differs by two lines of
  `PROGRESS.md`), binaries built once, 10 alternated base/tree pairs, `-count 1 -benchmem`, `TMPDIR=/dev/shm`, machine
  at load ≤ 1.9 under `heavy.sh --exclusive`. The one change that matters is the awaited case of `Status`: the
  cost of the new `Awaited` list itself (64 B per file, one allocation per call; building it is 8 % of the call in a
  CPU profile), on a transient state called at most four times a second: accepted. `SetTree` at 1,000 files is
  +2.27 % (p=0.011), with no change at 10,000 files, run once per tree change: accepted. `Fetch` is unchanged in time,
  throughput, bytes and allocations.

```
goos: linux  goarch: amd64  cpu: 13th Gen Intel(R) Core(TM) i7-1370P   n=10, base and tree alternated

BenchmarkFilesStatus, BenchmarkFilesSetTree (internal/app)
                                      │     base     │                tree                 │
                                      │    sec/op    │    sec/op     vs base               │
FilesStatus/files=1000/stored=false     966.5µ ± 8%   1051.6µ ± 4%  +8.80% (p=0.002 n=10)
FilesStatus/files=1000/stored=true      1.330m ± 4%    1.330m ± 2%       ~ (p=0.853 n=10)
FilesStatus/files=10000/stored=false    8.785m ± 2%    9.517m ± 1%  +8.33% (p=0.000 n=10)
FilesStatus/files=10000/stored=true     14.70m ± 3%    14.72m ± 2%       ~ (p=0.684 n=10)
FilesSetTree/files=1000/written         2.564m ± 2%    2.622m ± 2%  +2.27% (p=0.011 n=10)
FilesSetTree/files=10000/written        29.38m ± 2%    29.13m ± 1%       ~ (p=0.796 n=10)

                                      │     B/op     │     B/op      vs base               │
FilesStatus/files=1000/stored=false    300.0Ki ± 0%   364.0Ki ± 0%  +21.33% (p=0.000 n=10)
FilesStatus/files=1000/stored=true     534.4Ki ± 0%   534.4Ki ± 0%        ~ (p=1.000 n=10)
FilesStatus/files=10000/stored=false   2.930Mi ± 0%   3.547Mi ± 0%  +21.07% (p=0.000 n=10)
FilesStatus/files=10000/stored=true    5.219Mi ± 0%   5.219Mi ± 0%        ~ (p=0.417 n=10)
FilesSetTree/files=1000/written        4.306Mi ± 0%   4.306Mi ± 0%   -0.00% (p=0.000 n=10)
FilesSetTree/files=10000/written       47.18Mi ± 0%   47.18Mi ± 0%   -0.00% (p=0.001 n=10)

                                      │  allocs/op   │  allocs/op    vs base               │
FilesStatus/files=1000/stored=false     7.000k ± 0%    7.001k ± 0%  +0.01% (p=0.000 n=10)
FilesStatus/files=1000/stored=true      8.000k ± 0%    8.000k ± 0%       ~ (p=1.000 n=10)
FilesStatus/files=10000/stored=false    70.00k ± 0%    70.00k ± 0%  +0.00% (p=0.000 n=10)
FilesStatus/files=10000/stored=true     80.00k ± 0%    80.00k ± 0%       ~ (p=1.000 n=10)
FilesSetTree/files=1000/written         22.17k ± 0%    22.17k ± 0%       ~ (p=1.000 n=10)
FilesSetTree/files=10000/written        220.6k ± 0%    220.6k ± 0%       ~ (p=0.582 n=10)

BenchmarkFetch (internal/blob; benchstat output, column padding and input paths shortened)
pkg: github.com/oioio-space/inkwell/internal/blob
  │ base │ tree │
  │  sec/op  │  sec/op  vs base  │
Fetch-20  55.09m ± 4%  55.18m ± 4%  ~ (p=0.631 n=10)

  │ base │ tree │
  │  B/op  │  B/op  vs base  │
Fetch-20  65.34Mi ± 0%  65.34Mi ± 0%  ~ (p=0.928 n=10)

  │ base │ tree │
  │  allocs/op  │  allocs/op  vs base  │
Fetch-20  3.268k ± 0%  3.268k ± 0%  ~ (p=0.880 n=10)

  │ base │ tree │
  │  B/s  │  B/s  vs base  │
Fetch-20  290.5Mi ± 4%  290.0Mi ± 4%  ~ (p=0.631 n=10)
```
