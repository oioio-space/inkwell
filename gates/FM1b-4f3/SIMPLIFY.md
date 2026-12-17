# FM1b-4f3 — /simplify

Reviewer: Claude Opus 5.5 (session); two review agents (reuse and simplification: Sonnet; efficiency and altitude:
Opus); fixes applied by the implementing Opus agent and re-read by the session.

## Applied

- [done] Plan items, as implemented: A — the admission guard (`#unheld`) sits at the top of `#retire`, its one sink;
  `#recoverMarked` keeps only the held-handle test; S — `#recoverLeft` only marks, `#recoverMarked` always runs,
  `#retire` has one caller; K — keystrokes saved first on every path (`#saveKept` for `#keepTyped` and
  `#returnToFile`, `#replay` for `#replayKept`), a record whose text the file already holds is removed without a
  replay, `#backToFile` has one caller; G — `isOwnGenesisHash` in `store/genesis.ts`; L — `#treeFacts` reconciles on
  a new fact only.
- [done] One write-ahead rule, `#keepUnlessPresent(key, kept)`, for `#retire` and the save path (it was written twice).
- [done] Save and replay split: `#replayKept` already holds the record, no re-load per record at start.
- [done] `#backToFile(r, first)` builds the detached document from the record itself and takes the K3 read as its
  first attempt's text (one read of the file, not two); its dead genesis-only return and the `as DocHandle` cast gone.
- [done] `#keepTyped` builds the genesis and the typed document once (`replayOf`).
- [done] `genesisTextOf` returns only the text `#retire` needs (`StoredGenesis` and its cast gone).
- [done] A marked copy's chunks are read once at start (`#readStored` returns undefined when nothing is stored).
- [done] `fileDocumentIdOf(projectId, hash)` shared by `fileGenesis` and `isOwnGenesisHash`.
- [done] `onlyGenesis(doc, genesis)` where the genesis-only test was written twice.
- [done] Anchors re-pointed after the moves (fm1b4b: `bycurrent`, `copycurrent`, `underdoc`, `twice`, `genesisbase`;
  fm1b4f3: `unheld`, `keeplate`, `keepstays`, `replayheld`, `ownany`); same ids and meaning, all killed.
- [done] Mutant `abandondrop` (fm1b4b) retired: with the record saved first, dropping the rewrite after four refusals
  keeps the first record, which replays the same keystrokes (fm1b4b, discover and fm1b4f3 suites pass with the
  rewrite replaced by `void 0`, 82/82); the loss it stood for is the one `dropall` covers.

## Set aside

- [obsolete: masks the fault and is not equivalent] filtering refused (url, path) pairs out of `#tree` at the send
  site: it would hide the fault `placeruled` stands for (FM1a-T6 could no longer kill it), and leaving a pair out of
  the tree while the binding keeps its path lets `#follow` project to a path Go never accepted; doing it right means
  unplacing, which is what `#treeFacts` does. The new-fact guard stays the one rule.
- [obsolete: the price of saving first] `#returnToFile` now flushes, saves the record and rebuilds the document from
  it on every write-back: once per abandon or scope exit, never per keystroke.
- → ES3: K3 catches a file that already holds the record's text exactly; a crash between Go's write and the record's
  removal, followed by an outside edit, still merges the keystrokes twice. Go's compare-and-set acknowledgement can
  make the write and the record's removal one step.
- [obsolete: closed by the plan] altitude 1 of `gates/FM1b-4b/SIMPLIFY.md` (the outside tag set by `mergeOutside`
  itself): only copies that reach `#retire` read the tag, and those are never admitted.
- [obsolete: harmless] an admitted copy is now read before the guard; one whose root does not match keeps its mark
  instead of being unmarked (rare; the next start reads it again).

## Verified

- `placeruled` (`#place` drops `ruledPlain`) now fails FM1a-T6 and T6e within its 90 s cap instead of hanging: the
  loop was `#treeFacts` reconciling on a refusal it already knew (about 6 000 reconciliations in 3 s on main).
- Red first on main: G1, K1 (file stayed `secret\n`), L1 (3 trees instead of 2); D4/D5 and K3 red with main's guard
  or check removed; K2 held by mutant `keepstays`.
- Gate criteria structure, vitest (1 069 tests), types, inventory pass; code-mutants kills every live mutant.
