# FM1b-2a — cross-family review of the gate before the freeze

Complete tier. Codex is out of quota until 2027-01-06 and Antigravity until about 2026-12-20; OpenRouter is not
recharged (owner's choice). The cross-family reviewer is DeepSeek v4.1 Flash (free, opencode, agentic in the worktree,
read-only), alongside a blind Opus review. The gate author (architect, Opus) fixed what was real; the integrating
session checked each major against the files before acting. Raw outputs are archived outside the repository
(`~/inkwell-archive/2026-12-14/FM1b-2a/`).

## Round 1 — both REJECT

Six majors, all fixed by the author (plan §8, decisions 1-17):

| # | Finding | Fix |
|---|---|---|
| M1 | A crash between the exchange and the cleanup, and 99 taken names, could lose her bytes | Swap folder `.inkwell/swap/`, write-ahead mark in the path's owned record, settlement at open; kill tests `TestProjectionKilledMidWrite`; mutants P14, P17, P18; a new model `ProjectionWrite.tla` |
| M2-M4 | `renameNoReplace` fell back to a replacing rename; the fallback could leave the path empty; the judge followed symlinks | Strict no-replace (native, else link, else `ErrNoSafeReplace`), put-back after a failed second step, Lstat + O_NOFOLLOW judge; P13, P15, P16; `cross` bans replacing renames |
| M5 | The displaced file was not reported | One push `StatusDisplaced`, pending until `OpAckDisplaced`; P19, R1, R2, FM1b2a-T1..T3 |
| M6 | macOS and Windows unproven | Call-site anchors in `cross`, ReplaceFileW codes quoted and mapped, recovery executor over a fake file system; the rest tagged → PL1 |

## Round 2 — both REJECT

| Reviewer | Major | Triage |
|---|---|---|
| Opus | `ProjectionWrite.tla` absent: the model half of M1 could not be reviewed | Real (checked: the file did not exist). The model was written before the freeze (formal-modeler): 2 sound configurations exhaustive with liveness, 12 mutants, 5 witnesses; the gate's `tla` criterion rerun green by the integrator |
| DeepSeek | Plan §8.2 left her file « in the swap folder under the mark » when no kept name was free, then cleared the mark, and unmarked swap files are removed at open: her bytes deleted | Real (checked in the plan text). Design decision 18: no branch leaves her bytes in the swap folder; a short fallback name beside the path always fits; the mark is cleared only once her file is visible. P27, P28, P29; mutants ClearMarkBeforeKept and ExchangeBeforeMarkDurable in the model |

Minors applied: kill subtests `after-publish-absent` and `after-exchange-then-deleted`, mark fsync before the exchange
(P26), wider `cross` ban, `ErrNoSafeReplace` banner moved to FM1b-2b, ReplaceFileW backup name checked (P30).

## Round 3 (redesign) — Opus REJECT, DeepSeek no verdict

Decision 19 (one swap folder per process under a kernel lock) did not hold: the mark lives in the shared owned record,
rewritten from each process's memory, so a second instance could erase a mark and settlement would then delete her
bytes; and a stale foreign mark made writes loop on `ErrExternalEdit`. DeepSeek ran out of its reading budget without a
verdict. A major in the third round calls for a design decision, not a patch: **decision 20** replaces 19 with a
project lease (exclusive kernel lock on `.inkwell/lease`, taken before any record is read, held for the project's life;
a second opener gets `ErrProjectBusy`; no lock support refuses the open). It removes the cause — two writers of one
project's private state, ADR 0037's residual F16 — and makes the single-process model's assumption enforced.

## Decision review (project lease) — Opus ACCEPT, DeepSeek REJECT on one point

| # | Finding | Triage |
|---|---|---|
| 1 | Lease file deleted or replaced while held (e.g. by a sync client): a second process locks the new file | Real (DeepSeek major, Opus minor). The opener rechecks identity after locking (`os.SameFile`; subtest `replaced-before-lock`, P33). A rename over the held file after that cannot be seen by a later opener on POSIX (SQLite has the same limit, `SQLITE_READONLY_DBMOVED`), so the holder rechecks before each mark and settlement and answers `ErrLeaseLost` (P34); Windows refuses the rename. The window left needs a foreign program writing inside `.inkwell/`: plan §8.7 (k) |
| 2 | No mutant for a lease taken after the records load; no concurrent `Create` test | P31b and a two-`Create` test |
| 3 | No test that the lease is held for the project's life | Subtest added |
| 4 | `ErrNoLock` at start-up has no distinct log and exit code; Windows `ERROR_INVALID_FUNCTION` unclassified | Own code and test; mapped to `ErrNoLock` |
| 5 | flock on NFS and SMB is per-process fcntl emulation | Stated in the gate; named PL1 residual, not claimed by the decision |
| 6 | The macOS/Windows spawn restart would start while the old process holds the lease | Recorded for R-8 / OI3: release before spawning |

Both reviewers accept the lease's answer to the two majors; with the six minors applied, the gate is frozen.

## Code review — Opus ACCEPT with minors, Nemotron ACCEPT

Blind Opus and Nemotron reviewed the code after the smoke; DeepSeek and Gemini were out of free quota. Both accept. Opus's
minors 1 to 6 are fixed, each by a test that failed on the reviewed code first:

| # | Finding | Fix and test |
|---|---|---|
| 1 | Her file under the mark when she deletes the path's folder: the put-back and every kept name fail on ENOENT, forever | A missing destination folder counts as a taken name and the kept names reach the folders above, up to the project's; the settlement keeps her file instead of putting it back; a deleted folder is not synced. `TestSettleKeepsHersWhenFolderDeleted` |
| 2 | An unreadable record (skipped by `loadOwned`) may hold the mark of a swap file of hers, which the settlement then removed as unnamed | When a record was skipped, every unnamed swap file is kept at a fallback name, opted out, never removed. `TestSettleKeepsUnnamedSwapFilesWhenARecordIsUnreadable` |
| 3 | A long `Prepare` sits between the write's lease check and its mark | `markLocked` checks the lease first. `TestProjectLeaseLostBeforeMark` |
| 4 | `Close` released the lease under a write in flight | `Close` takes `p.mu` and sets `leaseLost` before releasing. `TestCloseWaitsForWriteInFlight` |
| 5 | A regular file swapped for a fifo between Lstat and open blocks with `p.mu` held | Every content open (`openRead`, the one place) is non-blocking. `TestJudgeNeverBlocksOnFIFO` |
| 6 | `openDir` followed a link inside the project: a folder swapped for one sent the bytes to another folder | Folders opened component by component with `O_NOFOLLOW` and `O_DIRECTORY`. `TestProjectionFolderSwappedForLinkFails` |
| 7 | `StoreServer.displaced`, keyed by path, drops a first notice when a path is displaced twice before the acknowledgement | Not fixed here → FM1b-2b (the arrival's notices) |
