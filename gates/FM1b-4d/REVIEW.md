# FM1b-4d — reviews before the freeze

## Round 1 (2026-12-17, blind Opus): REJECT

Moving the hash out of `p.mu` judged sound (an entry is used only while the stat at use matches it; any write,
rename or relink changes the change time). Majors, both taken: the mutant `nostat` cannot be killed (an entry from a
raced warm-up is unreachable: dropped, recorded as equivalent, plan §2); plan §3 did not meet the split plan's exit
criterion (amended in this freeze: benchstat for a change kept, a number for an item kept as is). Minors taken: a
brief `p.mu` first (blob path, cache entry), `hashRegular` checks the opened file against the first stat, FM1b4d-1's
escape and skip rule, simplify-report checks the benchmark and two benchstat tables, BLAKE3 numbers copied into the
repository, a 1 MiB read buffer measured once.

## Round 2 (2026-12-17, blind Opus): ACCEPT

Every round-1 finding resolved. Minors, all taken before the freeze: the gate header rewritten to v2's steps;
FM1b4d-1 waits for `BlobState` at most 5 s (a deadlocking `locked` mutant fails, never hangs); FM1b4d-2 labelled a
guard. Noted: the fsync count and the NotifyExternal reading are closed by text, as the amended criterion allows.

## Code review (after the implementation, dbc27792)

Reviewer: Claude Opus 5.5, blind (the code and the plan's intent only), read-only. Verdict: ACCEPT.

- Concurrency, the safety argument (an entry stored without a stat after the read is unreachable once the file
  changes: the change time moves, the racy margin exceeds the timestamp tick) and both mutants: sound.
- Low, test gap: FM1b4d-2 covered only a rename, caught before any read. Taken: an in-place case added (same size,
  same inode); the mutant the reviewer proposed (no `sameStat` at use) is equivalent there and killed by three
  FM1b-2b tests (SIMPLIFY.md, « Verified »).
- Low, pre-existing: a same-size in-place write plus a `touch` restoring the mtime within one coarse ctime tick would
  match; FM1b-2b's cache already has it, inside the trust boundary of local files. No change.
- Info: concurrent calls on one uncached file each hash it (no lock held). Set aside, SIMPLIFY.md.
