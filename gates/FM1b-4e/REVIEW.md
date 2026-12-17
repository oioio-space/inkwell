# FM1b-4e — reviews

## Round 1 (plan and gate, before the freeze)

Reviewer: Claude Opus 5.5, blind (plan, gate, sources and code), read-only. Verdict: REJECT (three majors).

| # | Finding | Taken in version 2 |
|---|---|---|
| 1 | Cache only after the cheap checks (`automerge:` prefix, id part ≤ 80); size the bound from `MAX_TREE_NODES` + `MAX_BASE`, shorten the stored url length; the memory figure was loose | §2: only `automerge:` urls with id part ≤ 80 and length ≤ 160 are stored; 16 384 entries; ≈ 5 MiB of keys plus overhead |
| 2 | The reason given against one `parseAutomergeUrl` in a `try` was wrong (2.5.6 accepts the same strings) | §2 alternatives: the equivalence rests on library internals, and it still decodes per call |
| 3 (major) | E2/FM1b-1, E3/E4 and `Stored` closed with shares of a run that never exercises them | §3: FM1a-B1's scope said; those items closed with counts read from the code, per file |
| 4 (major) | The gate did not check the exit criterion | FM1b4e-5 counts the decodes of a 32-file discovery (no url parsed more than twice; mutant `rawparse`); the bench runs `--exclusive` and keeps its median; the report must hold « FM1a-B1 median: before … ms, after … ms » |
| 5 (major) | A `List` benchmark measures the call, not the lock hold; bounds unexplained | `BenchmarkListClassify` is `List`'s loop under `p.mu`; `BenchmarkOptOutRebuild`, `BenchmarkOwnsFolded` for Go 8, 9; bounds from ADR 0029's 100 ms save window |
| 6 | FM1b4e-1 as worded could not be observed through `spy: true` | asserts the exported `isValidAutomergeUrl` calls, for a valid and an invalid url (`has()`) |
| 7 | Deterministic kills: `wrongkey`'s replacement, `storelong` with long valid heads, `unbounded` at the exact boundary | §4 rows reworded accordingly; fast-check with a fixed seed and `numRuns` |
| 8 | Five mutant runs × 120 s exceed the 400 s cap; « a1 »-style labels too weak | 70 s per run, 450 s cap; items named by source (E1-E5, E12, Go 6-11, FM1b-1, `Stored`) |
| 9 | Items not mapped to source numbers; follow-up blocks unnamed | header maps every source item; a crossed bound gets a new block in `PROGRESS.md`, named in SIMPLIFY.md |

Also found while answering 4: `derivedFileIds` and `Scope`'s root parse urls beside `documentIdOf`; version 2 moves them
to the one memoized reader (`documentOf`).

## Round 2

Same reviewer. Verdict: ACCEPT; four minors, all taken in the plan before the freeze (the gate's text unchanged):
FM1b4e-5 asserts at most one parse per url with at least three reconciliations counted (so `rawparse` dies
deterministically); every parse in `Scope` moves to `documentOf`; the cached `binary` is `Readonly<Uint8Array>`;
tests use fresh urls and reset the spies; `List`'s loop under `p.mu` becomes its own function for
`BenchmarkListClassify`.

## Code review (after the smoke) — ACCEPT

Reviewer: blind Opus, read-only, on the code commit. No major finding: a cached answer always equals the uncached
decode (full url key, pure `decode`, invalid answers cached as `undefined`); the map stays under 16 384 keys of at most
160 units; `#rootId` follows `#root`, which only `setRoot` assigns; `classifyLocked` is a verbatim move under the same
lock; each of the five mutants is killed by the test named for it. Minors:

- `Readonly<Uint8Array>` still lets `fill`, `set`, `copyWithin`, `reverse` and `sort` write a cached `binary`; the
  only reader, `fileNodeId`, hashes it (BLAKE3) and writes nothing. A read-only bytes type → FM1b-4f.
- The FIFO map is module-global: a peer cycling more than 16 384 distinct short urls, or several projects open, drops
  the hit rate to the old cost, never to a wrong answer; a sentence in the doc comment → FM1b-4f.
- `setRoot` parses its url without checking it first (before this block, unchanged) → FM1b-4f.
