# PQ1d2c6 — /simplify

Scope: the block's code diff against `9de2d0d` (generated data, vectors, word list and catalogs excluded).
Four reviewers (reuse, simplification, efficiency, altitude; Sonnet), triage and replay by the integrator (Opus).

## Applied

- Altitude 1 / simplification 1, 5, 7: the « no Ask byte before the comparison » gate was a context value
  (`transport.WithLobbyGate`) that a caller could forget, which is why an in-exchange re-check existed. It is now an
  explicit argument of `LobbyCaller.CallLobby`; `p2p.CallLobby` runs it with the connection's proven key before
  `NewStream`. The in-exchange re-check, `LobbyStream.ProvenKey` and the `gateProbe` fake are gone; the `direct`
  fake honours the gate as p2p does. G1 and G2 re-anchored with their frozen meaning and killers (G1:
  `TestAskComparesBeforeWrite`, `TestLanAskWithHostWords`; G2: `TestAskComparesBeforeWrite`), replayed with the
  gate's go-mutants command (all of G1-G13 killed).
- Simplification 4: `call` builds the `p.Joiner` expectation once and hands it to `readV2`.
- Reuse 1-5, simplification 6: shared test helpers (`hostWords` over `wordsOfHost`, `entryOf`, one `legibleEntry`
  constant per test package, `startAsk`, `ownWordsOf(page)`).
- Reuse 6-7: one `.field` text-field class in `adwaita.css` (ShareDialog inputs and the AskJoin entry, now the same
  220 px); heading, help and word list are one `WordList` used by AskJoin, ShareDialog and JoinRequests.
- Reuse 8: `fingerprint.EntryWhy(err)` is the one error-to-`why` mapping (unit tests and conformance); the
  independent vector runners stay separate on purpose.
- Efficiency 3, 5: `verdictKey` writes lengths from a stack buffer; `entry.ts` builds its word index on first use.

## Set aside

- Simplification 2-3 (the entry checked in `app.ask` too): kept as a fail-fast before the nearby lookup and the
  joining lock; it costs microseconds.
- Efficiency 1 (reuse `identity.FingerprintV2`'s singleflight LRU in the verdict cache): the cache is pinned by the
  frozen G5 anchor; asks are serialised by the joining lock, so two concurrent misses do not occur.
- Efficiency 6 (fetch `OwnWords` once): contradicts the frozen UI tests J8v (no OwnWords before Send) and M12 (a
  second Ask never shows the first Ask's words); one local call on a rare retry.
- Altitude 3 (hash in the mutant copy's file name): the hash is what lets two frozen gates reuse a tag in one file;
  a counter would not be stable across runs.
- Altitude 6-7 (TypeScript parser and word-list copy): the entry's reading is shown while typing, synchronously; the
  18 `fingerprint_entry` vectors and the word-list equality test keep the two parsers in step.

## Mutation (step 5)

- `protocol/fingerprint`: 25 killed, 0 lived, 2 not covered; efficacy 100 %.
- `protocol/invite`: 245 killed, 9 lived, 56 not covered, 1 timed out; efficacy 96.46 % (≥ 95 %). The nine
  survivors are in code this block does not touch (`budget.go:77`, `lobby2.go:42`, `name.go:26`, `ticket.go:164`,
  `welcome2.go:179` (op version check), `wormhole.go:139`, `:378`, `:519`, `:522`); the block's own lines are all
  killed.
- R8 (`EntryWhy`) was added after the run; its lines are exercised by `TestParseEntryVectors` and the conformance
  corpus.
