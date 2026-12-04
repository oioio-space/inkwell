# ED1 /simplify review

Reviewer: Opus implementer draft, awaiting independent review

Scope: the whole ED1 diff (Go: `internal/project/tree.go` ClaimText, `internal/bridge/storestream.go` OpClaimText and
its decoder, `internal/app/session.go` ProjectID; webview: `@inkwell/protocol` fileids, `store/genesis.ts`,
`store/fileIndex.ts`, `net/scope.ts`, `net/admission.ts` anchor, `workspace/files.svelte.ts`, the workspace and
`App.svelte` routing, `ui/FileBanners.svelte`; tests, fakes, vectors, mutant catalogues, e2e). Checklists:
go-style-guide, vuln-guard, secret-guard, simplify, helper-ergonomics.

## Applied

- One genesis builder (`genesisChange`) for G and every file genesis: actor, seq 1, time 0, the change and its hash
  in one place, so the two derivations cannot drift.
- `openGenesis` reads the stored document before `repo.import`, once, instead of a second `find`: automerge-repo
  2.5.6 marks an imported handle ready at once and never reads storage after (found by ED1-C1). No `doneLoading`.
- The tree is built by one `#tree(extra)` used by the plain send and by both steps of a move; `#view(path)` is the
  one way a non-main file opens, for a click and for the poll of an unpublished view.
- Projection and outside-edit merge follow a file's path in `#follow`, started only after the tree that owns the
  path: a file whose path changes (homonym resolved, « Prendre la leur ») moves its projection with it, instead of
  writing its old path (found by ED1-P1, seed 10).
- A move Go skips under its hash check is taken back in the webview (the file keeps its path and document) rather
  than leaving Go's tree and the projections disagreeing; the next tree, after the merge, moves it (model `Rename`).
- The homonym suffix and the « (ma version) » aside name share `tagged()`; no string surgery on a suffix.
- `DecodeClaimText` is its own fixed-length decoder (exactly point + 32 bytes, point non-empty), not a reuse of
  `DecodeWriteAt`'s prefix check: a truncated or padded frame is malformed (G4, fuzzed).
- `ClaimText` does not mark the file `claimed`: from the claim on, the content is the document's, so the swap of
  « Prendre la leur » is an ordinary Go rename under the hash check (`moveRenamed` skips claimed files).
- Admission caps live in `net/admission.ts` (`MAX_BASE`, `MAX_TEXT_NODES`, `MAX_ADMITTED`); `HOLD_COUNT` and the
  loader's queue derive from them (spec §9.4 « Bornes »).
- The workspace's scope listener uses `pullAdmitted`, the one place that calls `shareConfigChanged` (ED-6).
- Undo, « Intégrer », keep and recreate of an outside edit act on the shown file's own `ExternalSync`
  (`#currentSync`), not always main.typ's.
- Found by the e2e, fixed at their cause (not by waits):
  - a file clicked before G was read opened on a second genesis of the same path, so one person published two nodes
    for one file: the workspace opens files only once `FileDocs.ready` (G read once);
  - after a restart, a file Inkwell had projected looked like the person's own (the in-memory tree was empty):
    « projected » now also asks Go whether it owns the path (`readSyncPoint` answers only for an owned file);
  - a file Go projected for a published document, still loading, opened on a local genesis: `open` uses the
    document the last reconciliation placed at that path;
  - G was admitted before it was in the repo, so the loader's `find` asked the network for it: G is imported first,
    and `openGenesis` readies a handle a `find` left asking the network (no later « unavailable » wipe).
- The grid states `aria-readonly="false"` when editable (it said nothing), as the editor does for « true ».

### After the independent Opus review (2026-12-03)

Each item has a test that was red before its fix (`frontend/src/workspace/files.review.test.ts` unless named).
1. A G node naming the root, G or a variant is never a file document: `AdmittedSet.isBase`, used by the file list of
   `FileDocs` and by the anchor (`isFileDocument`); a variant listed after such a node was admitted stays base.
2. `materialize` places the root's node first (it keeps `main.typ`), then each homonym's suffix on a free path (the
   id's hex grows until it is); the tree sends the main node's path as G materializes it.
3. One folding rule: `fold` equals Go's `CollisionKey` on `internal/project/testdata/collision.json` (Go test
   `TestCollisionKeyPairs`, vitest `store/fileIndex.test.ts`); Cherokee and the dotless ı are left as Go leaves them.
   An entry Go refuses (a person's file appeared at its path) is taken back, and the node goes to its suffixed name
   with the banner.
4. Concurrent 256th (integrator's decision): the target is the first 256 by node id, admission sticky, a bounded
   overflow of 16 with the bound's banner; ED1-T12 has the concurrent case; plan ED-4/ED-13 and spec §4.10.1, §9.4
   amended (529 documents, `HOLD_COUNT` 4 × 529).
5. and 6. One mechanism, `store/follow.ts` (`Followers`): save, outside-edit merge and their errors for any file,
   main.typ included (the separate main path and its `#early` buffer are gone). A report Go sends before its file is
   followed waits in the one registry and is acted on when the file is followed (review 5). Failures and a text
   grown too big are tracked per file and shown for the file in view; a close or a project change flushes every
   file (`#autoProjectionFlush`).
7. CI's WebKit specs (sheet, files, ex0c1, join) run green; the native walk SHEET-MU-01b uses a real
   `Project/sheet.csv`, main.typ stays `nativeProjection`, and the host's probe publishes the sheet (one key typed
   and taken back) before the guest opens it.
8. Ownership comes from Go: FileInfo's flag bit 2 (`Owned`, `TestStoreFileInfoOwned`), for any listed file; no
   inference from a ReadSyncPoint error, no warning in Go's log. Unknown-flag tests moved to bit 3.
9. An unpublished file's handle leaves `repo.handles` once its view closed and the next view is mounted
   (`FileDocs.release`, called by the workspace after a tick): removing it at once broke the editor still mounted
   on it (it read an unloaded handle; files.spec failed on the second file, Chromium).
10. PERF-MEM: median of three runs, limits from budgets: 2 × 600 MB (two webviews in one process, spec §2) and
    70 s a run (three runs inside the gate's 240 s).
11. No phantom dependency: `@inkwell/protocol` is aliased through its pnpm link (`realpathSync`), where its own
    `@noble/hashes` is installed, so the gate's mutant copies resolve it; `frontend/package.json` has no `@noble`.
12. The history follows the shown file's document (`HistoryBars`); its genesis is « ajouté par » the node's `by`
    (`Directory.genesis`, `authorBook`; review 12).
13. Manual mutant (the frozen catalogue holds M1–M13 only): `rivalGenesis` without the genesis-actor clause is
    killed by ED1-T5 (« a second change by aF is refused »).

### After the second review round (2026-12-03)

Each item names its cause; the test named was red before its fix (`files.review.test.ts` unless named).
- **A (DS-1).** Cause: `materialize` took `nameOf`, the device's own member list, so two devices whose rosters differ
  materialized different trees. The suffix is now the node id's hex alone (`suffixed(path, id)`); `FileDocs` takes no
  `nameOf`. ADR 0023 and plan ED-14 say so. Test « DS-1 » (a third device's tree is exactly the hex form); T13 and
  T14 expect the hex form. T13's title, frozen in `gates/ED1.toml` as « the member's name », is fixed by the
  superseding gate `gates/ED1r.toml` (49ce575, cross-family review: accept); the test carries the new title.
- **2.** Cause: the tree sent the root at whatever path G gave its node, and a suffix past 32 hex could still collide.
  `MAIN_PATH` (`main.typ`) is the root's until FM1, reserved against every other node (one node only: the smallest id
  naming the root); past the whole id a counter follows (`notes (<id> 2).md`). `workspace.svelte.ts` (`MAIN_FILE`)
  and `HistoryBars` read the same constant. Test « R2-2 ».
- **4.** Spec §4.10.1 and plan ED-13: every synced peer admits the whole target only while its overflow has room;
  beyond that → PT4.
- **6.** `internal/bridge/testdata/storestream.json` has a FileInfo vector with `owned` (flag bit 2, `010400…`), read
  by the Go golden test and the vitest vector test.
- **8.** PERF-MEM: the memory limit (2 × 600 MB) holds on the first run (Automerge's wasm memory is never given back,
  so later runs reuse it and a median hid the growth); the median of three is for time only. `gc` is obtained with
  `v8.setFlagsFromString("--expose-gc")` in the test file, since the frozen gate command passes no flag. Measured as
  rss growth, which bounds the heap's. Not run in this round (the gate's criterion).
- **DS-2.** Cause: a document named by G was bound and projected whatever its value. `#reconcile` binds only
  `{text: string}`; anything else is refused with an « invalid » banner (`files.invalid`, fr/en), never placed, opened
  nor written. A bound document a writer later turns into something else is not written either: the projection fails
  closed (`store/projection.ts`, no retry). Test « DS-2 ».
- **DS-3.** `rivalGenesis` refuses a message with a change chunk it cannot decode (fail closed). Test ED1-T5.
- Nits: the orphan comment above `#marksTimer` is gone; `Followers.stop()` forgets pending reports (they were about
  the old project; test « R2-nit »); `fold` asks to re-run the Unicode parity check on any x/text, Node or webview
  upgrade.
- **B.** Cause: « ajouté par » read the node's `by`, a field any writer sets for anyone. It now reads the actor that
  created the node, from the node map's object id (`creatorOf`, through `authorActor` for a derived actor), and that
  actor's claim, carried in the message of the change that writes the node (`writeTextNode`; read by `claimsOf`, as
  every history claim, X-20); an actor without a claim is unknown. G's actors differ from the main document's (a new
  one per load), so the claim lives in G itself. A text node no longer carries `by`; ED-14's « her own node » is a
  node created by one of this device's actors in G, kept on this device (`store/visit`). ADR 0047 and plan
  decision 7 amended. Tests « review 12 » (a `by` naming Bob on Alice's node shows Alice; an unclaimed creator is
  unknown) and « review 12b » (a node created at older heads maps back to its author).

### Round 3: one owner per boundary (2026-12-03)

The third independent review (Opus) found 1 blocking and 6 major defects. Method v2 rule 3 calls for a design
decision at the third round, not patches. The shared cause: four boundaries each had two owners, which drifted apart.
The integrator's decision gives each one owner; plan §8 records it. Each test below was red on the review's state
(`~/inkwell-archive/2026-12-03/ED1-wip-1910.patch` applied in a copy), unless it says « by the line ».
- **B1 path authority (findings 4, 5, 6).** Cause: `#place` recomputed the 6-hex suffix and grouped homonyms by exact
  path, beside `materialize`, and nothing on the webview side knew Go's name rules.
  - `materialize(G, root, keep)` is now the only code that gives a path. Her own files enter through `keep`.
  - `store/names.ts` ports `ValidateName`, `ValidatePath` and `checkTree`. It is checked on `names.json`,
    `collision.json` and the new `internal/project/testdata/tree.json`, which Go's `TestCheckTreeVectors` reads too.
  - A node Go would refuse is `refused`: never sent nor retried, shown by the « unnamed » banner (`files.unnamed`,
    fr/en; controls and invisible characters shown as U+FFFD).
  - `fold` moved to `names.ts`; `fileIndex.test.ts` became `names.test.ts`.
  - Tests: F4 (two urls on one path before), F5 (her `notes.md` moved aside, no banner, before), F6 (with the B5 fake,
    the old code reconciles forever: the run hung until killed).
- **B2 validity (findings 7, 9).** `isFileDoc` lives in `store/genesis.ts`. Binding, projection and ED-13's count
  use it, and nothing else. Tests: F7 (the file became "" before), F9 (a `text` map with `length: -1e6` lifted the
  character bound before).
- **B3 actor identity (findings 2, 3).**
  - `rivalGenesis` compares `authorActor(actor)`.
  - `genesisAuthor` gives the genesis hash. `sessionAuthor` (`history/people.ts`) credits the claim to the genesis
    session alone; `authorBook` no longer keys it by actor. The history UI asks `whoMade(session)`.
  - `isFileDocument` is `admitted.has && !isBase`.
  - Tests: F2 (anchor red before; the history half by the line, old `people.ts:56` gave any `aF` session the claim),
    F3 (red before); « review 12 » now names the genesis by hash.
- **B4 Go's facts (finding 1, blocking).** Cause: `takeTheirs` claimed her never-adopted file (Go owned it, hash
  matching), tried the move through the tree, and set `#took` whatever happened.
  - A new store op `SetAside` (18) moves her file under the hash check, to a free name. Go owns neither path, and the
    op answers 1 or 0.
  - Proofs: vector `set aside op`, `FuzzSetAside` (20 s, 4.2 M execs), `TestDecodeSetAsideRefusesMalformed`.
  - `#took` changes only after a reported move. The swap branch checks the same fact: her file left the path.
  - Tests: F1 (her bytes overwritten before); Go `TestSetAsideReportsTheMove` and `TestStoreSetAsideReportsTheMove`,
    by the line (the old flow left `Files[path]` recorded with her hash: `tree.go` `ClaimText` then `moveRenamed`
    skipping a taken target).
- **B5 fake disk (finding 8).** `FakeDisk.sendTree` runs `checkTree` first; `setAside` mirrors Go. Test: F8.
- **Finding 10.**
  - The bench's comment and output say RSS.
  - The frozen gate title (« heap growth ») is kept; renaming it needs a re-freeze → integrator.
  - The growth over the three runs (from before the first to after the third) is capped at the same 1200 MB. Not
    run in this round.
- Mutant anchors: all 17 still match once. G1's anchor line is kept unique: `SetAside` spells its own check with
  `got :=`.

### Round 4: total boundaries (2026-12-03)

The fourth review (Opus, 19:45) accepted 9 of the 10 round-3 fixes and the SetAside Go side. What it found shares one
cause: reconciliation kept incremental state and predicted Go. Plan §8 « Round 4 » records the decision. Each test
below was red on `~/inkwell-archive/2026-12-03/ED1-wip-1945.patch` applied in a copy (`ed1-r4-before/`; logs `run3.log`,
`p2.log`), unless it says « by the line ».
- **F1.** `#reconcile` unplaces every bound document outside the result (`#unplace`: no path, no follower). Test
  « round 4 F1 » (the CON-renamed document kept « a.md » before).
- **F2.** Go's tree result carries each refusal and its reason (wire: count, then reason u8, length u16, path).
  - Proofs: vector `tree result payload`, `FuzzSmallCodecs` (20 s, 3 M execs), codec-limit cases, Go
    `TestCheckTreeVectors` (reason `RejectName`).
  - `name` and `disk` refusals feed `materialize` (`keep.refused`).
  - Test « round 4 F2 » (looped before: timed out).
- **F3.**
  - Bounds: `pathOf` stops after `MAX_DEPTH`, the counter after `MAX_COUNTER` = 16; a node past either is « unnamed ».
  - `#materialize` is memoized by G's heads and the device's keeps.
  - Test « round 4 F3 »: 1,000 nodes under 10,000 folders plus a pushed counter take 18 ms; 6.3 s before, budget
    1 s.
- **F4.** `#personal` and `#took` are removed; Go's refusals are kept by node and pruned each reconciliation. Test
  « round 4 F4 » (the shared file stayed suffixed after her file left).
- **F5.** `SetAside(rel, tag, sum)` returns the outcome and Go's `AsideName`, cut to the byte limits; the banner shows
  any outcome but `moved`.
  - Tests: « round 4 F5 » (no reason shown before); Go `TestSetAsideReportsTheMove` (outcomes, a 253-byte name) and
    `TestStoreSetAsideReportsTheMove`, by the line (before: a bool, and a name over 255 bytes failed as ErrNotOwned,
    only logged).
  - A taken aside name is reported, not replaced by a free one: the gate-named title « ED1 round 3 F1 … (the name is
    taken) » forbids the move → integrator.
- **F6.** `textOf` everywhere a file document's text is read: `editor/setup.ts` (read-only, also when it turns
  malformed later), `csv/sheetDoc.ts`, `Sheet.svelte`, `history.svelte.ts` (claim, revert, undo, analysis), search
  replace, extension facade, size tier, problems, the native probe. Test « round 4 F6 ».
- **F7.** The bench's third run grows at most 10 % of the first's, besides the 1200 MB caps. Its title is ED1s's. Not
  run.
- **P2.** « ED1 round 4 P2 », six seeds. It was red before at seed 2, step 6: a bound URL with a path outside the
  placement (F1). `FileDocs` gains `refresh()` and `inspect()` for it.
- Residual: no startup Unicode-version comparison (no sound engine API; Go's refusal makes a mismatch harmless) → FM1.

## Set aside

- `FileDocs` is about 700 lines. Splitting the homonym placement (`#place`, `takeTheirs`) into its own module would
  read better, but both share the bound map and the queue; deferred to FM1, which brings the file manager and the
  « discovered in the folder » trigger that reuse the same placement → FM1.
- `FakeDisk` (workspace tests) duplicates a little of `FakeGoStore` (wire-level): kept separate on purpose, it models
  Go's ownership, hash check and moves without the wire, which the ED1 tests need and `FakeGoStore` does not have.
- The never-adopted case of « Prendre la leur » left Go an owned record for the aside path. Since round 3, Go's
  `SetAside` moves the file without owning either path [done].
- The WC1 native walk SHEET-MU-01b (`cmd/inkwell/wc1_native_test.go`, needs a window manager, not in this gate)
  still seeds main.typ with CSV; its probe now opens `sheet.csv`. Its fixture must write `sheet.csv` and publish it
  before the guest opens it — left for the integrator, who can run it → WC1.
- `files.spec.ts` no longer types into the text files it opens: typing would publish them into the shared instance's
  project, whose later specs would find them recreated by the projection. Editability is asserted on the editor
  [done].

## Verified

- Go: `TestClaimTextRefusesChangedFile`, `TestClaimTextRecordsSyncPoint`, `TestApplyTreeOwnsClaimedTextOnly`,
  `TestMoveRenamedNeedsRecordedHash` (internal/project), `TestDecodeClaimTextRefusesTruncated`,
  `TestStoreClaimTextTreeWrite`, `FuzzClaimText` 20 s, 2.36 M execs (internal/bridge), `TestSessionProjectID`.
- Vitest (gate criterion): the 22 named ED1 tests green (V1, V2, T1–T17 with T14b, C1, P1 over 10 seeds), 804 tests
  of the touched suites passed, 0 failed; svelte-check 0 errors.
- Code mutants: 13/13 killed, each by its own rule's test; Go mutants 4/4 (G1 replacement keeps `t` used so it
  compiles).
- Go criterion (race, named tests, `FuzzClaimText` 60 s, 6.7 M execs), protocol, lint, fe-check, test-py, spec,
  inventory, hook-absent: green.
- e2e chromium: ed1, sheet (through the sidebar, SHEET-BIG on a 12 MB `sheet.csv`, SHEET-MU on a shared
  `sheet.csv`), files, ex0c1, join green; e2e WebKit (ed1, history, ex0b1) 13 passed.
- PERF-MEM ED1-B1: 256 text nodes, 8 Mi characters, synced and projected: 50.5 s, rss +447 MB at first, 37.3 s and
  +494 MB in the gate run; limits set at twice the first (101 s, 894 MB).
- After the review: the same criteria green again (spec, hook-absent, simplify-report, inventory, lint, protocol,
  fe-check, test-py, vitest, go, go-mutants 4/4, code-mutants 13/13, e2e Chromium, e2e WebKit) and WebKit
  `sheet files ex0c1 join` (CI's list) 40 passed; PERF-MEM median of three: 38.1 s, rss +140 MB (limits 70 s,
  1200 MB).
- Not run here: formal, alloy (unchanged), netsim (the integrator's), the native WC1 walk SHEET-MU-01b (it needs a
  window manager; its fixture and probe are updated, `go vet -tags wc1native` clean) → WC1.
- `__inkwellTestTable` and `openAsTable(workspace.project, "main.typ")` appear nowhere in frontend, internal, cmd,
  scripts.
- Second round (targeted, a push's CI on the machine): vitest `src/workspace src/store src/net/fileAdmission
  src/net/admission src/ui/history src/history` 480 passed; svelte-check 0 errors; Biome clean on the touched files;
  `go test ./internal/bridge` green; after B, vitest `src/workspace/files src/store src/history
  src/net/fileAdmission` 324 passed, svelte-check 0 errors. Not run: perf-mem, e2e, mutants, formal (the gate's).

## K: map conformance

Plan §9 (K1-K11), against `docs/architecture/coherence.md` §7: one owner per concept, no second mechanism.

Applied:
- K11: `SimNet.settle({ maxMessages, quietSteps })` and `ed1kit.until(…, { maxRounds })` are bounded by delivered
  messages and quiet steps, never `Date.now`; a spent budget names what is in flight. The 5 s and every `settle(8000)`
  went; ED1-T6, ED1-P1 and the round-4 property test run on `until`.
- K9: the opened view ends in `#reconcile` the moment its document is admitted (one place, the admission); the
  placement then adopts it (ED-15) or keeps her file (ED-14). No flag, no delay. Once K5's `mergeOutside` was in, the
  duplicated « 1 » no longer showed even without the K9 change (a retried claim now merges from the document's heads),
  so ED1-K9 also asserts the rule itself: Go is asked to claim Bob's file once (the adoption), never by a publication
  Alice's change started (the K9 mutant gives two).
- K10: `#find` takes the handle in the loader's three states and reconciles on `heads-changed` until bound, then stops.
- K5: `mergeOutside` (store/externalSync.ts) is the one outside-edit merge (ExternalSync#merge and `#claim`);
  `documentIdOf` (net/scope.ts) the one id parser; `nodesOf` names a node's document through it; the length bound
  applies to the document part, so `#heads` no longer hides a node.
- K4: `AdmittedSet.refreshVariants(owner, doc)` is the one reader of `meta.variants` (root's `refresh` delegates);
  FileDocs reads a bound document's list on change and pulls; one 255 budget; an admitted document keeps its kind.
- K3: notices by path (`NoticeBoard`), hidden questions listed by the banner host with « Ouvrir »; `SizeWatch`
  follows `workspace.file.handle`; `headingWatch.hold` (reference-counted, one watch per handle) used by
  `HistoryState.attach` and by FileDocs for every bound document while it may write; `claimActor` writes into text
  documents only, `FileDoc` gains `meta`.
- K2: `Followers.writeAll()` and per-file dirtiness; `workspace.writeAll` behind export, Ctrl+S and the automatic
  close; `unsavedOf(path)`; `FileDocs.saveAll/unsaved/anyUnsaved`, `Bound.dirty`, `workspace.dirty/unsavedFiles` and
  `flushProjection` went. Ctrl+S on a deleted shown file recreates it through its own follower.
- K1: `workspace.file` (`currentFile`, workspace/current.ts, pure); variants per file; `workspace.active` went;
  `entryPath()` and `MAIN_PATH` are the only main.typ; presence takes the file path; Problems read the file shown;
  a chapter shows the entry's preview and offers Present.
- K6 (agent, reviewed): `ui/banners` host and `TwoVersions`; all seven App banners post through it; retired keys go;
  `jumpToProblem` opens the file then places the caret; the glossary pair and the wording decision are logged;
  `prefs.external.keep` reads « Garder la version du projet ».
- K7 (agent, reviewed): Go `SuffixedName` (one core shared with the folder names), `SetAside` tries 1..99;
  TS `suffixedName` in fileIndex.ts is the one TS shape (materialize and fakeDisk), checked on the same vector file;
  after a move the « moved » banner names where her file is.
- K8: `readOnlyReason` / `READ_ONLY_TEXT` / `readOnlyText` (workspace/readOnly.ts); `locked` includes the sealed list.

Set aside:
- `ofMain` keeps its name in StatusBar: it went in the K review (12) [done].
- `workspace.current` is still read beside `workspace.file.path` in App.svelte (same value); folding them is COH1b.
- `current.ts` instead of `current.svelte.ts`: it is pure, no rune.
- The X04b catalogue anchor M7 follows `headingWatch.hold(handle)` (same mutant: attach arms no watch).
- « ED1 round 3 F1 » and « ED1 round 4 F5 » are removed: superseded by ED1-K7a and ED1-K7b (the gate names neither).

Verified: see the K run in the final report (vitest, code-mutants-k, map, spec, go, e2e).

### K: independent Opus review (2026-12-03, 22:30)

Sixteen findings; each fixed with a test that failed first, or refuted by one (`ED1 K review N`, the strengthened
ED1-K6b and ED1-K7b):
- one reactive owner of per-file dirtiness and failure (`Followers`); `#failed`/`#saveTick` went (1);
- « where each person is » is owned by the root presence; a file document's presence carries cursors only (2);
- a follower that leaves its path withdraws its notice and failure (3); the too-big sentence gets its size (4);
- a never-bound document drops its `heads-changed` listener (5); Go `SetAside` skips owned names at every n, by
  `CollisionKey`, and validates every candidate (6); a reader holds no heading watch (7);
- a listed variant that G later names under the node id derived from its document becomes that file document;
  a file counts as published once admitted as one (spec §4.10.1; autonomous decision) (8);
- the variant banner, the grid's read-only sentences and the outside-edit verbs go through their one owner (9-11);
- no path is compared with the entry name in workspace.svelte.ts (`documentAt`, followers); problems anchor per
  file; `ofMain` went (12); file documents in tests come from `fileGenesis` (13);
- forgers are bounded by `FORGER_BUDGET {maxMessages: 64, maxSteps: 100}` (honest traffic ≤ 13 messages and 10
  steps over 10 seeds; the old 8 s was about 800 steps) (15); `renderWithHost` scopes to its wrapper (16).

The K10 change (13) made ED1 round 4 P2 reach paths it never reached; two root causes, both a second path authority:
- `#sendTree` sent a swap in one tree; Go's `moveRenamed` never moves a file whose old path is still listed, and
  the webview took that skip for an outside edit. Moves now go in rounds: a path is freed only once Go has answered
  (`ED1 P2 root cause: a node that takes the plain path …`);
- `#place` chose « her own » homonym by node id; it is the one Go has at the plain path (`ED1 P2 root cause: of two
  of her own documents homonyms …`).
- Residual: a true rename cycle (A↔B in one change) cannot be moved by Go and is still sent whole and taken back;
  after a real outside edit the take-back keeps a document at its old path until the edit is merged → FM1.

### K: cross-family review, round 2 (DeepSeek, 2026-12-03, 23:15)

Verdict REJECT on four items, each checked by a test (`files.review-r2.test.ts`):
- confirmed, blocking: `derivedFileIds` parsed a G url a writer made malformed and threw out of `#reconcile`; it
  now reads ids through `documentIdOf`, the one id parser, and skips a url it rejects;
- refuted: « her own » homonym is a per-device fact by design (ED-14: kept on her device, never a field of G);
  nodes no device holds as its own are placed by `materialize(G)` alone on every device (three-device test);
- refuted: the file bound is checked before a variant is reclassified (`scope.ts`), the count never passes it;
- refuted: a tree that leaves out a path a pending move frees deletes nothing (Go drops ownership only, tree.go).

The smoke run then found the sheet's selection reset: `workspace.file` was a new object on every read, so each
FileDocs refresh re-ran the sheet's opening code (`placeAtOffset(0)`). `workspace.file` now keeps its object while
every field is unchanged (`sameOrNext`, `ED1 sheet root cause: …`). Two code-mutant anchors (M11, heading-watch M7)
followed the code they mutate, same rule.
- Residual → SH1: with `INKWELL_PERF=1`, SHEET-PERF's `afterAll` gives up clearing the 1.5 MB text after its
  5 s poll; not in this gate, not yet compared with main.

### UX walkthrough (2026-12-04)

Real app, two instances (screenshots in `~/inkwell-archive/2026-12-04/ED1-ux-walk/`). Fixed, each with a test that
failed first:
- UX-3-1 (blocking): « Garder ma version » after an in-app edit of the same lines gave a garbled text
  (`Kiwis,9Banan`). Cause: the asked integration merges the file as of the sync point, so text typed since inside
  the lines the file replaced survives as a concurrent insertion. `integrate` takes `fileWins` (set by
  `integrateAsked`): a line three-way merge (`fileWinsMerge`) where the file wins the lines both changed, one change
  on top of the merge; other lines keep both sides. Alice's « colonne supprimée » toast: a cell whose whole text was
  removed is no longer told as moved (`SheetDoc#notice`). Tests « ED1 UX 1: … » (externalSync, csv collab).
- UX-3-2: the banner host orders a banner about the file shown first in its class (`Banners`, `here`); the K2
  unsaved predicate counts every pending outside notice but a done merge, so the file shows unsaved, not in step
  with its disk. Tests « ED1 UX 2: … » (banners, workspace).
- UX-5-1: the grid no longer repeats a read-only reason the banner host states (`statedByHost`, readOnly.ts).
  E2E « ED1 UX 3: … » (red: 2 sentences).
- UX-5-2: a merge report is the moment's: dropped when its file is left or when it is not shown (`NoticeBoard.leave`,
  `workspace.current` setter); someone who cannot write is offered no « Annuler ». Tests « ED1 UX 4: … »; W58a and
  EXT-01 now state their lock precondition (an absent undo is stricter than a disabled one).
- UX-5-3: a refused edit of a read-only grid shows no toast when the host states the reason (`SheetOptions.stated`,
  from `statedByHost`), and its toast (`Notice.refusal`) holds only while the grid is read-only, so it goes when
  the person is made a writer again. Test « ED1 UX 5: … » (sheet.test.ts).
- UX-N1 → SH1 (not a defect of ED1): the quotes (`Poires,"6"`) are ADR 0026's assumed consequence, written by the writer
  while another person has the file open (`CsvModel.safeQuoting`, CSV-04b), since 2026-10-26 (e4a312c); the open
  grid re-serializes nothing it receives. Test « ED1 UX N1: … » (csv collab). Byte-exact writing under presence
  needs a new merge-safe quoting design (ADR 0026 « Étudié, non retenu »); a first step (no quotes when every other
  person present is a reader) is filed with it.

Filed:
- UX-1-1 / UX-4-1 (a file found on disk is shared only on its first change, so Bob lacks an unedited included
  chapter: the « discovered in the folder » trigger) → FM1
- UX-3-3 toasts overlap → UX1
- UX-3-4, UX-3-5, UX-4-2, UX-6-1, UX-1-2 wording and layout → UX1
- History list → UX1: a row inserted above shifts the list under the pointer while a person picks a version, and a selection that scrolled away still drives « Revenir » (WebKit B2 failure 2026-12-04, trace-proven; the e2e now waits for the list and checks the selection)

### Port to main (2026-12-04)

- `pregate`'s deadcode found `bridge.DecodeAside` and `bridge.DecodeTreeResult` unreachable from the binaries: the
  webview alone decodes those responses in production. Both moved unchanged to `internal/bridge/decode_test.go`
  (package bridge), where Go's round-trip, limit and fuzz tests use them; `go test ./internal/bridge` and deadcode
  pass. No gate criterion names them.
