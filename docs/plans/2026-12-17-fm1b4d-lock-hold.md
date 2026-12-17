# FM1b-4d — a large file is hashed outside the project lock; each other item kept or closed by its measure

Tier: standard (`docs/plans/2026-12-17-fm1b4-split.md`). Version 2, after round 1 of the blind review (REJECT; round 2 ACCEPT, `gates/FM1b-4d/REVIEW.md`). Gate `gates/FM1b-4d.toml`, frozen before the code. Items (→ FM1b-4d):
`gates/FM1b-2a/SIMPLIFY.md` efficiency 3, 4, 8; `gates/FM1b-2b/SIMPLIFY.md` code review round 2 finding 4 and the
`NotifyExternal` note; the BLAKE3 library question of the split plan. Rule: a change is kept only on a measured gain,
proved by paired benchstat (CLAUDE.md « Performance mesurée »; rule 8 of the method); an item kept as is is closed
with its number (a measure, or a count read from the code when no change is proposed), the split plan's exit
criterion amended in this freeze to say so (round-1 review: benchstat compares a change with its absence).

## 1. Measures first (this machine: i7-1370P, AVX2, SHA-NI; Go 1.27.5)

- **BLAKE3 library** (`~/inkwell-archive/scratch/blake3bench`, exclusive, `-count 10`, benchstat):
  lukechampine.com/blake3 1.5.3 (in use) against github.com/zeebo/blake3 0.3.0. `Sum256`: 4 KiB 1.58 µs vs 1.74 µs,
  64 KiB 12.4 µs vs 12.9 µs, 4 MiB 174 µs vs 847 µs, 100 MiB 3.9 ms vs 23.6 ms (lukechampine spreads a large input over
  goroutines); streaming in 32 KiB writes (how a file is read): 4 MiB 849 µs vs 863 µs (~), 100 MiB 22.6 ms vs
  23.4 ms. **Kept as is**: lukechampine is as fast or faster everywhere; zeebo allocates less, a few KiB per hash,
  nothing on a path where it counts.
- **Read buffer**: the file is fed to both hashers in `io.Copy`'s 32 KiB writes; a 1 MiB buffer may let
  lukechampine fan out (its `Sum256` does): measured once on the streaming bench, kept only on a gain.
- **Lock hold of a read** (to measure in the block, `BenchmarkBlobStateContended`, before and after): today
  `Project.BlobState` hashes the file (SHA-256 and BLAKE3, one streamed read) under `p.mu` on a stat-cache miss: for
  100 MiB ≈ 23 ms of BLAKE3 plus the SHA-256 and the read, during which every other project call (text projection
  writes, listing, claims) waits.

## 2. The change: hash outside `p.mu`, publish through the existing stat cache

Root cause: `blobSumLocked` reads the whole file while holding `p.mu`, though the read depends on no project state.
The stat cache (`p.blobSums`, FM1b-2b) already decides when a hash stands for the file: same file (device, inode),
same size, modification and change time, and a stat old enough to be trusted (git's racy rule,
https://git-scm.com/docs/racy-git). So `BlobState` first warms that cache outside the lock:

0. under `p.mu`, briefly: stop if rel is not a blob path of the tree (today: `BlobNone`, no read); copy its cache
   entry, if any;
1. outside `p.mu`: stat (`before`, at `statTime`); stop if the copied entry still stands for it (no read), or if
   that stat could never be trusted (modified within the racy margin, or no change time on the platform): the
   locked path reads once, as today; else hash the file in one pass with `hashRegular(…, before, …)`, which checks
   that the opened file is `before` (`os.SameFile` on its `Stat`), and stop if it is not;
2. under `p.mu`, briefly: store `{info: before, at: statTime, hashes}` in `p.blobSums[rel]`; errors (a closed
   root) publish nothing;
3. then the unchanged locked path: `blobSumLocked` takes the cache when the stat still matches, and reads the file
   under the lock otherwise (a file changed meanwhile, or too recent to trust: today's cost, never a wrong hash).

An entry is only ever used when the stat taken at use time still matches its `info` (same file, size, modification
and change time, trusted), and any write, rename or relink changes the change time: an entry from a warm-up that
raced a write is unreachable, never wrong (round-1 review). No rule of the judge changes; the window is the cache's, already proven by FM1b-2b's tests
(`internal/project/blobsum_test.go`). The claims' reads (`judgeReplaceLocked`) stay as they are: a claim reads a
file the webview has just read, usually trusted, with no second read (`TestClaimBlobReplaceTrustedReadNoReread`).

## 3. The other items, each closed by a measure or kept for a block of the write path

| Item | Decision | Proof |
|---|---|---|
| WriteBlob tees the peer's bytes and `store.Prepare` copies up to 100 MiB under `p.mu` (2a eff. 8, 2b R2 f4) | moved to a block of the write path, **FM1b-4g** (complete tier: an automatic write; the ProjectionWrite model's recheck window moves) | the lock-hold bench of §1 run on `WriteBlob` too, numbers in SIMPLIFY.md |
| One directory fsync per kept file (2a eff. 4) | kept as is: batching changes the durability order the ProjectionWrite model checks, for one fsync per kept file (a settlement keeps one file in the common case) | the fsync count of a settlement, read from the code, in SIMPLIFY.md; a measure if a case keeps more than one |
| The displaced file hashed again (2a eff. 3) | kept as is: a blob path's judge reads through `blobSumLocked`, so through §2's cache; `matchLocked`'s `diskHash` hashes a text projection (small files) | the read count of FM1b-2b's tests, unchanged |
| `NotifyExternal` blocks a fetch goroutine on a slow webview (2b) | kept as is: the fetch slot is released before the send, the next fetches go on | read of `internal/app/files.go`, SIMPLIFY.md |

## 4. Proof

Go tests in `internal/project/fm1b4d_test.go`; the existing seam on the opens of a file's content (`openHook`,
`blobsum_test.go`) lets a test hold the read open.

| Id | Test | Mutant (`internal/project/fm1b4d.mutants.toml`) |
|---|---|---|
| FM1b4d-1 | `TestBlobStateHashesOutsideLock`: an aged (trusted) blob file; while `BlobState` is held in its read (`openHook` blocks; released by the test after its check or after 1 s, and at cleanup), `p.PendingClaims()` (a `p.mu` call) returns within 1 s, and `BlobState` then returns the file's state with one read, waited for at most 5 s (a deadlocked mutant fails, never hangs); skipped where the platform has no change time (the gate runs on Linux) | `locked` (the warm-up holds `p.mu` across the read) |
| FM1b4d-2 | `TestBlobStateWarmChangedFile`: a same-size file renamed over the path when the warm-up opens it (`openHook`): `BlobState` judges the new bytes (a guard) | — (equivalent mutants: an entry from a raced warm-up is unreachable, §2; recorded in SIMPLIFY.md) |
| FM1b4d-3 | `TestBlobStateRecentFileReadOnce`: a file written within the racy margin: one `BlobState` reads it once (the warm-up stands aside; a guard, already true on main) | `alwayswarm` (the warm-up reads whatever the stat) |
| guard | FM1b-2b's `blobSums` tests and `TestBlob*` of `internal/project` pass unchanged | — |

Bench (indicative, rule 8; numbers in `gates/FM1b-4d/SIMPLIFY.md`): `BenchmarkBlobStateContended` (100 MiB aged file,
the latency of a concurrent `p.PendingClaims()`), before and after, benchstat.

## 5. Out of scope

The write path (→ FM1b-4g, added to the ordered list after FM1b-4f); the webview side.
