# FM1b-4d — /simplify

Reviewer: Claude Opus 5.5 (session), four review passes in parallel (reuse, simplification, efficiency, altitude:
Sonnet) on the whole diff against df4a8fb0 (the freeze); each finding checked by the session against the code.

## Applied

- The two 100 MiB benchmarks share their setup (`bigBlobProject`) (simplification 4). [done]
- `create` and `age` take a `testing.TB`, so that the benchmarks reuse them (reuse). [done]

## Set aside

- `readBlobSum` through `hashDisk` (reuse 1): `hashDisk` stats again and hashes whatever file is then at the path;
  the warm-up must hash the very file its trusted stat describes (`hashRegular(…, before, …)` checks the opened file
  is `before`), or an entry would carry a stat that is not its bytes' (unreachable, but a wasted read). [obsolete:
  different contract]
- One lock-free hashing core shared by `readBlobSum` and `blobSumLocked` (simplification 1, altitude 2): the frozen
  plan keeps the locked path unchanged (FM1b-2b's read-count tests guard it); the two differ on purpose (the locked
  path hashes an untrusted file too, and checks the stat after the read). The consolidation belongs with the next
  change of this package's blob paths. → FM1b-4g
- The cache-hit path costs one lock and one stat more (efficiency 1): measured below (`BlobStateCached`, +0.75 µs,
  +6 allocations per call, 1.33 µs → 2.08 µs). Serving the hit from the warm-up's stat would need a second variant of
  the locked judge (a stat passed in), which the plan keeps unchanged; `internal/project` is not a HOT_PATHS package,
  and a `BlobState` call crosses the webview bridge, whose round trip dwarfs 0.75 µs; the gain it pays for is a lock
  no longer held 71 ms per 100 MiB read. [obsolete: measured, kept for the gain]
- The warm-up at the other judges that hash under `p.mu` (`SetAside`, `UndoAside`, `ClaimBlob*` through
  `judgeReplaceLocked`) (altitude 1): each acts on the sum a `BlobState` of the same file just gave (the banner's), so
  the cache it warmed stands and they read nothing; a file changed since is read under the lock, as before, and
  their answer is then a refusal or a held file. [obsolete: covered by the banner's BlobState]
- A per-path singleflight for concurrent `BlobState` calls on the same uncached file (code review, info): each
  hashes it outside the lock, duplicate reads but no lock held; the banner asks once per file. [obsolete: no lock
  held, one caller per file]
- Test helpers for the non-blocking signal and the bounded selects (simplification 5 to 7): two uses each, inline
  reads plainer. [obsolete: two uses]

## Verified

- `go test ./internal/project` passes (97 s); `TestBlobState*` and `TestClaimBlob*` pass under `-race`.
- FM1b4d-1 was red on the base for the right reason (« PendingClaims waited for BlobState's read »); FM1b4d-2 was red
  on the base because the swap hit the locked read itself (« not a regular file »), and judges the new bytes now;
  FM1b4d-3 passes on both (a guard).
- FM1b4d-2 has two cases after the code review (Opus, blind): renamed over the path (another file, the warm-up reads
  nothing) and written in place, same size and inode (the warm-up reads the new bytes under its earlier stat). A
  mutant dropping `sameStat` from `readStatTrusted` survives FM1b4d-2: there the entry's hashes are the new bytes'
  anyway (equivalent for this case; no seam can write between the warm-up's read and the locked judge); it is killed
  by `TestBlobStateReadsUnchangedFileOnce`, `TestClaimBlobStatOfTheRead_otherChangeTime` and
  `TestRetiredStatRestoredModTimeIsDetected` (replayed with `go test -overlay`), the use-time check the warm-up relies
  on.
- Mutants: `locked` killed by `TestBlobStateHashesOutsideLock`, `alwayswarm` by `TestBlobStateRecentFileReadOnce`
  (the gate's criterion replayed).

## Measures

All on this machine (i7-1370P, AVX2, SHA-NI; Go 1.27.5), `scripts/heavy.sh --exclusive`, `-count 10`, benchstat.

### Lock hold of a BlobState read (`BenchmarkBlobStateContended`)

`go test ./internal/project -run '^$' -bench BenchmarkBlobStateContended -benchmem -count 10`, base (df4a8fb0) then
the change: a 100 MiB aged file not yet cached; `claims-sec/op` is how long a concurrent `PendingClaims` waits.

```
                      │    before    │              after              │
                      │   sec/op     │   sec/op     vs base            │
BlobStateContended-20   71.45m ± 4%   71.39m ± 2%  ~ (p=0.684 n=10)

                      │  claims-sec/op  │ claims-sec/op  vs base                 │
BlobStateContended-20   71297.172µ ± 4%    1.434µ ± 14%  -100.00% (p=0.000 n=10)

                      │    B/op      │     B/op      vs base              │
BlobStateContended-20   52.91Ki ± 0%   52.75Ki ± 0%  -0.31% (p=0.000 n=10)

                      │  allocs/op  │  allocs/op   vs base                │
BlobStateContended-20   38.00 ± 0%    34.00 ± 0%  -10.53% (p=0.000 n=10)
```

### The cache-hit path (`BenchmarkBlobStateCached`)

Test binaries built from the base `blobstate.go` (`go test -c -overlay`) and from the change, run interleaved ten
times each (rule 8): an unchanged, trusted 18-byte file whose hashes are cached.

```
                   │    before    │                after                │
                   │    sec/op    │   sec/op     vs base                │
BlobStateCached-20    1.326µ ± 4%   2.081µ ± 3%  +57.00% (p=0.000 n=10)
                   │     B/op     │     B/op      vs base               │
BlobStateCached-20     824.0 ± 0%   1177.0 ± 0%  +42.84% (p=0.000 n=10)
                   │  allocs/op   │  allocs/op    vs base               │
BlobStateCached-20     10.00 ± 0%    16.00 ± 0%  +60.00% (p=0.000 n=10)
```

### The write path's lock hold, for FM1b-4g (`BenchmarkWriteBlobContended`)

Same command with `-bench WriteBlobContended`: `WriteBlob` of a 100 MiB blob from a peer holds `p.mu` while it
copies; a concurrent `PendingClaims` waits 99.4–112.0 ms (ten runs, median ≈ 101 ms). Kept for FM1b-4g (plan §3).

### BLAKE3 library: lukechampine.com/blake3 1.5.3 (in use) vs github.com/zeebo/blake3 0.3.0

Scratch module outside the repository, `go test -run '^$' -bench . -benchmem -count 10`, then
`benchstat lukechampine.txt zeebo.txt` (random input; `Stream` writes 32 KiB at a time, as `io.Copy` reads a file):

```
                    │ lukechampine │                 zeebo                 │
                    │   sec/op     │    sec/op     vs base                 │
Sum256/4096-20        1.581µ ± 5%    1.738µ ± 1%    +9.93% (p=0.000 n=10)
Sum256/65536-20       12.44µ ± 0%    12.90µ ± 0%    +3.70% (p=0.000 n=10)
Sum256/4194304-20     174.2µ ± 1%    847.3µ ± 5%  +386.47% (p=0.000 n=10)
Sum256/104857600-20   3.893m ± 1%   23.634m ± 3%  +507.03% (p=0.000 n=10)
Stream/4194304-20     849.2µ ± 2%    862.6µ ± 2%         ~ (p=0.143 n=10)
Stream/104857600-20   22.58m ± 2%    23.42m ± 5%    +3.69% (p=0.001 n=10)
geomean               251.9µ         456.6µ        +81.26%
```

Kept as is: lukechampine is as fast or faster everywhere; zeebo allocates a few KiB less per hash, on no path where
it counts.

### Read buffer: 32 KiB (`io.Copy`) vs 1 MiB

The project's read (SHA-256 and lukechampine BLAKE3 through `io.MultiWriter`), 100 MiB in writes of each size:

```
              │    32 KiB    │              1 MiB               │
              │   sec/op     │   sec/op     vs base             │
Buffer/buf-20   64.92m ± 2%   65.07m ± 3%  ~ (p=0.218 n=10)
              │     B/op     │     B/op       vs base                   │
Buffer/buf-20   18.87Ki ± 0%   321.22Ki ± 0%  +1602.52% (p=0.000 n=10)
              │  allocs/op   │   allocs/op    vs base                    │
Buffer/buf-20   6.000 ± 0%    2406.000 ± 0%  +40000.00% (p=0.000 n=10)
```

Kept as is: no gain (SHA-256 at ≈ 1.5 GiB/s bounds the pass), many more allocations.

### Fsyncs of a settlement (`settleSwapLocked`, read from the code)

Common case, no file kept: 4 (the folders of the path and of the swap files in `syncPublishedLocked`, then the
record or mark written by `store.Write`, file and folder). Each kept file adds one (`keptLocked`), at most two (the
temporary and the aside). Batching would save at most one fsync, in the rare case of two kept files, and would move
the durability order the ProjectionWrite model checks: kept as is.
