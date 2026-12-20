# FM1b-4j2 — /simplify

Reviewer: Claude Opus 5.5 (integrator). Opus read the Sonnet-written code (admission.ts, the presence senders,
workspace.svelte.ts). Then the block's diff (about 2 100 lines) was reviewed from four angles: reuse,
simplification, efficiency and altitude.

## Applied

- [done] **Opus review, PF-2: announce a file once it is bound.** The node went out only through `initialState`, so a
  person who published a file mid-session stayed without a place until the view was rebuilt.
  - `place(node)` on the editor and sheet presences uses `announcePlace`, called from an `$effect` on the file's node.
  - Tests:
    - FM1b4j-A4b: replacing the broadcast with a no-op turns it red.
    - `e2e/fm1b4j2-place.spec.ts` covers the real late-publication flow, as a regression check.
- [done] **Opus review, reactivity of the node lookups.** `nodeOf` read `fileBanners`, an unrelated state, only for its
  side effect. Now an explicit `#filesRevision` is bumped in `#refreshFiles` and read by `nodeOf` and `pathOfNode`.
  FM1b4j-A4c fails when the bump is deleted, so the e2e alone was not enough: it stays green, because `#boundOf`
  reads the banners.
- [done] **Efficiency and altitude, cursor filter bug.** `presenceSync` and `sheetPresence` filtered remote cursors
  against the node captured at creation. After a late bind, every peer that announced a file was dropped. Both now
  read `presence.getLocalState().file`, the one source that `announcePlace` writes. FM1b4j-A4d was red first.
- [done] **Simplification, one initial presence.** `initialPresence({name, node})` is used by the editor presence and
  App.svelte. The sheet keeps its spread, because the frozen `aoptout` anchor sits on that line. App.svelte still
  calls `presenceName` itself, as the frozen structure check requires there; the function is idempotent.
- [done] **Efficiency, `peerFiles`.**
  - It is a `$derived` over one node→path Map (`#nodePaths`, from `FileDocs.pathsByNode()`), rebuilt once per revision.
  - It used to be a getter that scanned every file for every peer on each template read.
  - PeopleDialog computes the row's place once.
- [done] **Simplification, `present/wire.ts`.** The dead `MAX_SLIDE` is removed and the stale header comment fixed.
  `MAX_EPOCH` moves to its only user, `wire.test.ts`.
- [done] **Reuse, one effect-watch helper.** `i18n/testdata/watch.svelte.ts` gained a run counter, and the new
  `watched.svelte.ts` is removed.
- [done] **Simplification, testkit.** `docIdOf` sits above its own comment. Before, it sat between `inventedIds` and
  `inventedIds`' comment. The unreachable `?? "a"` is gone.
- [done] **Simplification, `admission.ts`.** The one-use `base` is inlined into the message literal.

## Set aside

- [obsolete: frozen structure rule 4 requires it] Dropping the `WireMessage` alias.
- [obsolete: `files.discover.test.ts` calls it nine times] Folding `nodeAt` into `nodeOfPath`.
- [obsolete: kept. It isolates per-message faults on peer input, and FM1b4j-P1 proves the decoder total] Removing the
  adapter's try/catch around `parseRepoMessage`.
- [obsolete: the responder to `history-request` is plan Q3's, under AD1] A data-driven list of delivered types
  instead of the `history-request` drop.
- [obsolete: Presence has no channel removal, and announcing `undefined` would be refused by PF-5; a rare path,
  documented once in `announcePlace`] Withdrawing `file` without stop/start.
- [obsolete: each tick costs one Map rebuild of the node set, far below a render] Bumping `#filesRevision` only when
  the node set changes.
- [obsolete: a presence created later from pending text needs the latest node at creation; once created, the
  presence's own state owns it] The `let node` kept in `setup.ts`.

## Verified

- [done] There is one decoder of peer repo messages: `parsePeerMessage` is an adapter over `parseRepoMessage`
  (`@inkwell/protocol`), with no CBOR of its own (Biome `noRestrictedImports`). `__present` is read by the exported
  `readPresent`.
- [done] Bytes delivered are bytes received (FM1b4j-A2). Undecided messages go through the AH-3 hold queue
  (FM1b4j-A6).
- [done] Old tests changed only where the spec removed the behaviour they pinned. That covers `validFilePath`,
  `validPresenceName`, the filtered snapshot, the `__proto__` metadata (D14) and non-base58 ids (D9).
  - The `tadmit` mutant of `fm1b4f4.mutants.toml` is retired: `projectUrlOf` no longer exists. The reference covers
    the same rule (DU-1, FM1b-4f4 vectors).
- [done] After these changes, structure, vitest-net (1 893 tests), types, code-mutants (15/15) and e2e-presence pass.
