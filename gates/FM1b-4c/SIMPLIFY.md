# FM1b-4c — /simplify

Reviewer: Claude Opus 5.5 (session), four review passes in parallel (reuse, simplification, efficiency: Sonnet;
altitude: Opus) on the whole diff against 5e38d4c6 (the freeze).

## Applied

- `pump` returns how long `Run` may sleep (a duration, at most `retryNoPeer`) instead of an instant that `Run`
  turned into one: no zero-time contract, one clock read less; the mutant `stale` re-anchored on `return wait` and
  shown killed again by FM1b4c-4. [done]
- `fetch` reads the clock once for `now` and `since`. [done]
- The result file writes `bobMs` and `carolMs` directly (JSON drops an undefined value). [done]
- The comment of `timer.Reset(wait)` says the wait is read on `f.now` and kept by a real timer, one clock in
  production and under synctest (altitude 5). [done]

## Set aside

- Delete `failed[ref]` when a fetch succeeds (altitude 1): the frozen plan keeps the old failure « as today, until the
  next peer change » and guards `Run` in `pump` instead; the cited effect (a blob wanted again reuses an old `since`)
  does not arise, a blob already in the store is materialized without asking a peer. [obsolete: the plan's choice;
  pump's predicate is the guard]
- Replace the `onPump` hook by a unit test of `pump` (altitude 2): the property is Run's loop, which only shows in Run;
  the gate names FM1b4c-4 through Run. [obsolete: gate frozen on Run]
- Arm `Run`'s timer only when a blob waits (altitude 3): `Run` also collects unreferenced blobs on its periodic pass
  (`collect`, `gcEvery`), so the 30 s pass stays. [obsolete: collect needs the pass]
- `jitter` as an option beside `Blob.Now` (altitude 4): an exported option only tests use; the field stays unexported.
  [obsolete: no caller outside the package]
- One `failure` field less (`noPeer` derivable from `since`) (simplification 2): the explicit flag reads clearer at the
  four sites. [obsolete: clarity]
- Merge `TestHolderWaitBounded` and `TestHolderWaitCapped`, a `spinGuard` type, fewer returns from `relayed`
  (simplification 4); a shared receive counter with `tapNode` (reuse 3): small test-only reshapes. → FM1b-4f
- A shared jitter helper with `transport/p2p`'s ±25 % `jitter` (reuse 1): different shapes on purpose, two callers.
  [obsolete: different shapes]
- `bobMs`/`carolMs` derived from `until`'s results (reuse 5, simplification 5): `until` counts from its own start,
  not from the publication; B4 needs both on one clock. [obsolete: different origins]

## Verified

- FM1b4c-1 to 5 and `TestAllowedGatesServing` pass; the six mutants (fixed, timer, flat, uncapped, stale, jitter)
  each killed by its named test (`stale` first survived: the spin check counted only after the arrival, while the
  loop starts at the arrival and holds the controlled clock; the check now runs from the start).
- `scripts/code_mutants.py --check`: every catalogue's anchors found once.

## Distribution

Scenario 8 `blobs`, ms from the publication (Carol / Bob):

| Seed | Before (main 832afb2f, FREEZE.md) | After |
|---|---|---|
| 20771 | 1011 / 31180 | 1021 / 1022 |
| 20772 | 1010 / 31205 | 1010 / 2016 |
| 20773 | 1009 / 31176 | 1009 / 2015 |
| 20774 | 1011 / 31171 | 1010 / 2017 |

After: the smoke run on the final code (2026-12-17, 07:21-07:26); each seed's pass took 40 s instead of 71 s. Bob
holds the files on his first or second ask after Carol (asks at about 0, 1 and 2 s), no seed at the 30 s plateau.
