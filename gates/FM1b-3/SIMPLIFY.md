# FM1b-3 — /simplify report

Reviewer: Claude Opus 5.5 (integrating session), on the findings of four parallel review passes (reuse,
simplification, efficiency, altitude; Sonnet, read-only) over the whole code diff of the block (vs 7ff045a1, the
frozen gate).

## Applied

- `#publishFile` calls `onPublished` once each view is closed and bound, not right after `#writeNodes`: an observer
  that threw there would have reached `#publish`'s `finally` with the node written and the view still open, so the
  next keystroke would have claimed and written the node again (altitude 2).
- The discovery hold is one filter right after `discoverable()` (`const publish = found.filter(…)`), not a test
  inside the loop: the loop keeps only production rules, and the hook no longer sits beside the loop's own
  `held` flag (FD-3's empty-file hold) under the same name (altitude 4). The `hold` mutant follows the new anchor.
- `#publish` builds its item before the `try`, which holds only the call (simplification 5).
- `observe.ts`: the publications are one module-level list (as `observeClaims`' map), so a workspace rebuilt on the
  page never empties what an e2e reads; the reader returns `[...published]` (altitude 5, simplification 3).
- `ex0.spec.ts`: the join reuses `joinAs` (helpers.ts) instead of a fourth inline copy; `pair` has one `finally`
  that also closes a page opened before a later step failed; pages and instances close in parallel; `seed(dir)`
  writes the table once for both tests; the order of the hold (live page, then init script, then the write) is
  stated where it is load-bearing (reuse 1, simplification 1-2, efficiency 3, altitude 6). [done]

## Set aside

- One owner for the « claim » stage at the enqueue site (altitude 1): the enqueue site cannot know when the
  publication ends; `#publish` is the only code that runs it, and its `finally` is its single exit. [obsolete: the
  `finally` is that single owner]
- `firstEdit` read from the item rather than `!free` (altitude 3): `free` is by its definition (the `#publishFile`
  comment) the pass's claim and `false` only for a first edit; an item's `opened` is also set when a discovery adopts
  an open view with no keystroke (FD-5), so it would report a discovery as a first edit. [obsolete: `!free` is the
  exact meaning]
- A single `hooks` bag in `FileDocsOptions` for test probes (altitude 7): two options, in the file's existing
  option style (`onSeeded`, `onNotice`); a bag would be a refactor of every observer. [obsolete: no third probe exists]
- `onPublished` passed unconditionally in `ed1kit.ts` (simplification 4): the file's convention is the conditional
  spread; kept consistent. [obsolete: style of the file]
- One shared pair for both e2e tests, or the disk poll overlapped with Bob's check (efficiency 2, 4): each test
  starts from fresh folders so that E3a's hold and E3b's discovery cannot see each other's state, and the disk is
  checked before Bob by design (her file first). [obsolete: isolation and order are deliberate]
- The publication list is not capped in a development build (efficiency 7): one entry per file published, which the
  tree bounds (MAX_TREE_NODES). [obsolete: bounded by G]

## Verified

- Every finding above re-read against the code before applying or setting aside.
- After the changes: Biome, svelte-check (0 errors), and the gate's criteria vitest, code-mutants (hold, finally,
  inert each killed by its test, control green), types, build and e2e-chromium (OP1-E3a, OP1-E3b) replayed on the
  final tree (log in the archive, `fm1b3-crits2.log`).
