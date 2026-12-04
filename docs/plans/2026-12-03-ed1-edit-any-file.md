# ED1: a person edits any text file of the project, with others (2026-12-03)

Draft for the integrator. Tier: **complete** (bytes from a peer; three or more actors on durable state: two devices and
the person's disk). The plan comes from WIRE1, A-class finding 1 (`docs/plans/2026-12-03-wire1-audit.md`). **It
replaces the text-file half of G-0b** (`PROGRESS.md:125`). Sources are in Appendix C.

## 1. Cause: a deliberate limit, now a gap with no block behind it

The read-only view is **specified**, not an oversight. It is lot **G-0a**, built by L2 on 2026-11-03 (commit
`d42a73e`), in two steps: `docs/architecture/spec.md:1057-1058` (§6.6, AD-77) and `docs/design/spec.md:980-989`.

- **G-0a:** every text file other than `main.typ` opens read-only from the projection. The banner says « Dans
  cette version… » (`frontend/src/i18n/fr.json:2`).
- **G-0b:** one document per file, through the index `G`.

The 2026-11-13 study confirmed it (`docs/plans/2026-11-13-md-open-readonly.md`), and so did the integrator on
2026-11-24 (G-0b moved before R1, `PROGRESS.md:125`).

**Root cause.** Only one file of a project has an Automerge document: `main.typ`, the root
(`workspace.svelte.ts:77`; `openFile` :216-235 reads any other file from disk and polls it). Making it editable
without a document would write outside the CRDT. That breaks « one source of truth » and « every peer byte
verified », so `readOnly` cannot simply be dropped (study, option D).

Three facts stand between G-0b and the code:
- G-0b waits on ADR 0031 announcements and step 8 of ADR 0034.
- Step 8 is ordered **after R1** (PT4, `PROGRESS.md:143,277`).
- `__inkwellTestTable` (`App.svelte:476-477`) hid the gap from the tests.

Appendix A gives the per-layer state. In short:
- **Go is nearly ready:**
  - it writes, watches and recompiles any owned path (`project.go:494`, `watch.go`, `files.go:173-200`);
  - it accepts a tree (`storestream.go:649`) and claims a user file (`tree.go:410`).
- **The webview lacks:**
  - the index;
  - a document per file;
  - per-file projection and outside-edit merge (`workspace.svelte.ts:779-795` are bound to `main.typ`);
  - the admission of such documents (`scope.ts:53`: root plus variants only);
  - the routing that mounts them (`App.svelte:95, 166, 357, 700-711`).

## 2. Requirement (the person's view)

The sources are U4, U7, U8, U19–U22, N5, N6 and the T11 notes. A person clicks `data.csv` or `notes.md` in the
sidebar. Then:
- **She can edit it.** The CSV opens in the grid, the Markdown note in the editor **with its formatting bar**. Text,
  bib and code files get no bar.
- **It is saved like `main.typ`.** It follows her save mode, keeps the file's encoding and line endings, and outside
  edits are merged and marked, with « Voir / Annuler ».
- **Everyone sees it.** Every person of the project sees her edit live, and on their own disk.
- **Rights apply.** Readers, suspended and removed people get the same read-only view as for `main.typ`.

Opening a file, without changing it, shares nothing.

## 3. Design

**3.1 The index `G` comes now.** ADR 0030 §3 gives it a deterministic genesis. It is pure, needs no network and does
not depend on step 8. Every peer computes it, and `repo.import(bytes, {docId})` loads it. automerge-repo 2.5.6 warns
that two documents with the same id « must share the same history »; byte-identical genesis gives exactly that.

**3.2 A file's document is a self-certifying genesis.** This is new, and it is the main improvement here. Seeding a
CRDT with a file's text on two devices usually duplicates the text. Yjs users solve this with a single authority, or
by shipping one fixed update to every client. Inkwell needs neither:
- **The genesis** is one change with the actor `aF = BLAKE3("inkwell/file-actor/v1" ‖ ProjectID)[:16]`, seq 1,
  time 0 and deps `[]`. It holds `text` (Go's UTF-8/LF decoding) and `origin` (the path).
- **Its ids:**
  - `docId = BLAKE3("inkwell/file/v1" ‖ ProjectID ‖ hash)[:16]`;
  - the node id derives from `docId`;
  - a folder's node id derives from its path.
- **Same path and same bytes give the same document and node on every device.** Two adoptions merge and never
  duplicate.
- **The id is checkable.** A peer recomputes it from the change itself, which gives ADR 0031's anchor (G11) for
  free.
- **Future work:** the G12 exception for this genesis is recorded now in a new ADR (0047), to be applied by PT4.

**3.3 Open locally, publish on the first change.**
- **Opening** imports the genesis locally. That document is not admitted, so the share policy (`sharing.ts:3-5`)
  neither announces nor serves it.
- **The first local change publishes it, in three steps:**
  1. Go claims the path: a new store op `ClaimText` reuses `Project.Claim`, which fails if the file changed since
     it was read.
  2. The node is written in `G`.
  3. The first change of the file's document is attested and sent.

**3.4 Admission is an interim at parity with variants.** It has the shape of `docs/protocol/spec.md` §4.10:

    admitted = root ∪ G ∪ variants(root) ∪ { url : text node of materialize(G) }

The rest of step 8 stays in PT4: announcements, `ChangeSig`, quotas and the structural guard.

**3.5 Each node gets its own state** (MF-12, MF-20), whether or not it is open: projection, `ExternalSync`, sync
point and unsaved flag. The existing classes already take a `name` (`projection.ts:102`, `externalSync.ts:18`).
- `App.svelte` mounts every text file through `ViewerHost` with its handle.
- The bar depends on the language, not on `mainFile`.
- Preview and Present stay with the main file (MF-8).

**3.6 Order.** ED1 adds a doc per text file, `G`, admission, the `ClaimText` op, sending `Tree` for text nodes, the
UI and the hook's retirement. Then:
- **FM1** reuses `adopt()`. It brings:
  - blob nodes (`Referenced`, `PutBlob` of existing binaries);
  - the « discovered in the folder » trigger with « Ne pas synchroniser »;
  - the file manager (FM-OPEN-5 rename, trash, decisions);
  - join progress.
- **G-0c:** Worker, least-recently-used unloading, tabs, FM-OPEN-7/8, PERF-MEM; it lifts ED-13.
- **PT4 step 8:** hardens admission for every document.

Deterministic ids let both triggers, « first edit » and « discovered », run in either order with the same result.
**SH1** points at ED1.

## 4. Rules

- **ED-1 Genesis.** As in 3.2. A golden vector in `protocol/vectors` fixes the bytes and the ids. Once its change is
  built, the genesis actor never writes again: later changes use the device's actor.
- **ED-2 Opening shares nothing.** Opening or viewing writes nothing to `G` and announces nothing.
- **ED-3 Publication order.** `ClaimText` succeeds, then the `G` node is written, then the document's change is
  attested. If the claim fails, nothing is published, and the file is re-read as an outside edit.
- **ED-4 Admitted set.** As in 3.4. The set is known once both the root and `G` are read. A node naming the root, `G`
  or a variant never makes it a file document (review, 2026-12-03).
- **ED-5 Anchor.** A change of a file document with deps `[]` is accepted only if it is that document's genesis.
  Otherwise it is refused (`#rival-genesis`) and counted. So is any other change of `aF`, or of an actor Automerge
  derives from `aF` (round 3, §8: every actor comparison goes through `authorActor`). A document admitted as a file
  document stays one, whatever node names it now: admission is sticky (ED-4).
- **ED-6 Late admission stays live.** When the set grows, the device `find`s each newly admitted document and calls
  `repo.shareConfigChanged()`. AH-2 drops a push that arrived earlier, so the device must pull. `find` alone is not
  enough: for a handle already in the cache, such as an opened genesis not yet published, automerge-repo 2.5.6 returns
  the cached handle and starts no sync (`dist/Repo.js:398`). `shareConfigChanged` (`dist/Repo.js:749-750`) runs
  `CollectionSynchronizer.reevaluateDocumentShare` (`dist/synchronizer/CollectionSynchronizer.js:177-190`), which calls
  `beginSync` for every peer the share policy now allows that is not yet syncing that document.
- **ED-7 Projection.** Every admitted text node is projected to its materialized path, even when closed (FM-OPEN-6).
  Go writes only an owned path whose disk hash is the recorded one, as today.
- **ED-8 Outside edits.** An outside edit of any adopted file merges as B1 does, from the sync point, even when the
  file is closed (MF-22).
- **ED-9 Format.** Each device writes its copy with its own format. An existing file keeps its encoding, BOM and EOL.
  A new copy is UTF-8 with the system's EOL (U1). Byte-exactness is claimed per device.
- **ED-10 Saving.** In manual mode, Ctrl+S writes every changed file, and « unsaved » is per file (MF-13).
- **ED-11 Rights.** One `locked` covers every file: reader, suspended, removed, sealed. A reader never publishes.
- **ED-12 Opening.** Any text file up to `MAX_EDITABLE_CHARS` opens editable. A CSV opens in the grid. Bigger files
  keep the read-only `big` path (ADR 0026/0028).
- **ED-13 Bounds.** At most 256 published text nodes, and 8 Mi characters across loaded file documents (MF-19). The
  admitted cap and `HOLD_COUNT` are derived from these. At a bound, the person sees the following:
  - **A file not yet published** opens as today (G-0a): read-only, with a banner that names the bound. One banner reads
    « Ce projet a atteint 256 fichiers modifiés à plusieurs : ce fichier s'ouvre en lecture seule ». The other reads
    « Les fichiers ouverts à plusieurs dépassent 8 Mi caractères : ce fichier s'ouvre en lecture seule ».
  - **Nothing is published** and nothing already published changes: every published file stays editable.
  - **A node past the cap**, written by a peer (an older app, or a hostile writer), is not admitted. The target is the
    same everywhere: the first 256 text nodes in node-id order. Admission is sticky (it only grows), so a device that
    admitted a node before a smaller id arrived (two devices publishing the 256th at once) keeps it: a bounded overflow
    of at most 16 nodes past the target, shown with this bound's banner (integrator's decision, 2026-12-03, after the
    review). Every synced device admits the whole target only while its overflow has room: a device whose 16 overflow
    places are taken cannot admit a smaller id that joins the target, and the target then differs between devices.
    Bounding that case (a hostile writer cycling node ids) is PT4's, with the admission hardening of every document. The node's file is listed « en attente », never empty.
    The TLA+ model stays within the limits; ED1-T12 covers the concurrent case.

  G-0c lifts the bounds. The TLA+ model is scoped within the limits: its runs never reach 256 nodes or 8 Mi characters,
  so its convergence says nothing past a bound. Vitest proves the bound itself (ED1-T12), and the PERF-MEM benchmark
  measures it (ED1-B1).
- **ED-14 Same path, different content.** The homonym rule of ADR 0023 applies, with decision 6: the person's own file
  (her claimed document, or her file not adopted) keeps the plain path on her device. The winning node is projected
  under the suffixed name, and a **banner** (never a toast) asks which one to keep:
  - **« Garder le mien »** dismisses the banner, and nothing moves;
  - **« Prendre la leur »** never publishes her own bytes:
    - if her file was adopted (her claimed document), the two files swap. Her file goes to its own suffixed name and the
      winning node to the plain path, each move a Go rename under the hash check below. Her document was already
      published by her own first change; the swap publishes nothing new.
    - if her file was never adopted, Go first moves it aside under a local, unshared suffixed name (for example
      « data (ma version).csv »), under the hash check: only if it is unchanged since the banner, and only to a free
      name (`renameNoReplace`). Otherwise the banner stays. The move is one Go operation, `SetAside`, which owns neither
      path and reports whether it moved; the webview acts only on that report (round 3, §8). Go then writes the shared version at the path. The moved
      file is in no document and no node, so nothing of hers is shared and nothing is destroyed.
      If she has that file open, the move closes her view of the moved file: her editor shows the shared version at the
      path. A keystroke into the moved file can never start a publication, because no view of it stays open (the model
      closes her open view with the move; witness `WitnessTookLocal`, mutant `TakeTheirsDestroys`; test ED1-T14b).
    `OpenSharesNothing` holds in both cases (model configuration `FileDocsTakeTheirs`, mutant `TakeTheirsNoCheck`,
    witness `WitnessTook`).

  No byte is lost in either branch. On a device that holds neither file (a third device), a node with a smaller id may
  arrive after the first node was projected at the plain path. Go then moves the first file to its suffixed name with
  `moveRenamed` (`internal/project/tree.go:285`). It does so only when three things hold:
  - Inkwell wrote that file;
  - the file is unchanged since, its disk hash equal to the recorded one (`unchanged`, `tree.go:333`);
  - the target is free (`renameNoReplace`).

  Otherwise Go skips the move, and the next tree, sent after the outside edit is merged, moves it. This is the model's
  `Rename`; the witness is `FileDocsWitnessRename` on `FileDocsHomonymThree`. Two corrections, each shown by a model
  (README « FileDocs », Alloy `Tree.als`):
  - her file at that path whose bytes are the node's genesis is that document: it is re-adopted in place (ED-15),
    never suffixed; suffixing it would show one document twice (TLA+ `NoDuplicateCopy`, mutant `SuffixSameBytes`);
  - a suffix carries the id's 6 hex characters. One member can publish two contents at one path from two devices,
    and ADR 0023's member-only suffix then gives both the same visible path (Alloy `DistinctFilesDistinctPaths`, its
    mutant). It carries no member name (second review, 2026-12-03): the member list is each device's own knowledge,
    so two devices that name a member differently would materialize two trees. The path is a function of `G` alone:
    the hex grows (8, 10, … 32 characters) while the suffixed path is taken, then a counter follows the whole id
    (« notes (<id> 2).md »). The main document is always at `main.typ` until FM1 (no other node takes it).
- **ED-15 Re-adoption.** Re-adopting a known document is a B1 merge from the genesis heads, never a replacement.
- **ED-16 No test hook stands in for a way in.** `__inkwellTestTable` is deleted.
- **ED-17 A reader's outside edit.** A reader may edit a shared file outside the app. That edit is never overwritten
  (ED-7's hash check) and never shared (ED-11: a reader makes no change). The file is marked as diverged, with a
  **banner** offering « Restaurer la version partagée », which acknowledges the edit and projects the document again,
  or « Garder la mienne (non partagée) », after which the path stops following the document on this device until it is
  restored. No byte is lost, and nothing written by a reader reaches a peer.

  **Promotion.** When the reader becomes a writer, a file she kept as « Garder la mienne (non partagée) » is still not
  shared: promotion publishes nothing. Only her explicit choice ends the divergence:
  - « Partager ma version », offered once she can write, merges her disk text from the sync point as an outside edit
    (ED-8);
  - « Restaurer la version partagée » goes back to the document.

  The model's `Promote` action checks this; its invariant is `ReaderEditNotShared`.

## 5. Formal model

**TLA+ `docs/protocol/tla/FileDocs.tla`** is required. It extends the message and hold model of `AdmissionHold.tla`:
a document named by a change of another document is exactly the trap AH-2 drops (ED-6).
- **State:**
  - three devices, each with a local disk and the person who edits it;
  - one Byzantine writer, in its own configuration;
  - ordered streams;
  - `G`, the documents, ownership and recorded hashes.
- **Safety:**
  - no unadmitted document is accepted;
  - only the anchor is accepted (ED-5);
  - no write clobbers an unacknowledged outside edit;
  - no content is lost (ED-14, ED-15);
  - opening alone publishes nothing (ED-2);
  - adoption is deterministic.
- **Liveness, with honest devices and fairness:** `G`, the heads and every owned disk path converge to
  `Encode(text)`.
- **Mutants (each must be killed):**
  - admit before the node exists;
  - publish on open;
  - a random genesis actor;
  - write without the hash check;
  - no pull on growth;
  - no anchor check;
  - the genesis actor reused by the changes after it;
  - the tree written before the document is complete.

**Model extensions** to make while the code is specified, before the freeze. The gate's formal criterion requires
them:
- **ED-17, a reader's outside edit:**
  - action `ReaderOutside`;
  - invariants `ReaderEditKept` (never overwritten) and `ReaderEditNotShared` (in no document);
  - liveness: the « restore » choice converges again;
  - configuration `FileDocsReaderOutside`;
  - mutants `FileDocsReaderOverwritten` (the hash check skipped for a reader's file) and `FileDocsReaderShares` (the
    merge runs for a reader).
- **ED-14, « Prendre la leur »:**
  - action `TakeTheirs`, a swap of two owned paths with a third path for her suffix;
  - invariants `UserFileKept` and `NoDuplicateCopy` kept through the swap;
  - configuration `FileDocsTakeTheirs`;
  - mutant `FileDocsTakeTheirsNoCheck` (the swap overwrites a changed file).

**Alloy** adds one assertion to `Tree.als`: distinct (path, content) pairs keep distinct visible paths, and equal
pairs give one node. It is static, because materialization is a pure function.

## 6. Tests, cheapest layer first, then the real path

- **Vectors (TS runner):**
  - `FILE-GENESIS-1..3`: bytes, `docId`, node id, an empty file, two paths with the same content;
  - `G-GENESIS-1`.
- **Vitest:**
  - the named titles are the gate's:
    - ED1-V1–V2: the vectors;
    - ED1-T1–T17: one or more per rule;
    - ED1-C1: a contract test on the real Repo, where `import(genesis, {docId})` over a stored document keeps its later
      changes;
    - ED1-P1: a property test over `simnet.ts` with three repos, random adopt, edit, sync and disk-edit steps, and
      ten seeds, checking the FileDocs invariants.
  - **ED1-T6 mirrors exactly the case that forces `shareConfigChanged`**, on the real Repo and `DocHandle`:
    1. B opens the file, so its genesis handle is in the cache (not admitted, no sync).
    2. A's first frame for the document is dropped (AH-2).
    3. B reads the node, and its admitted set grows.

    With `find` alone, no sync starts and B stays behind A. This step is asserted on an explicit signal:
    `docSynchronizer.hasPeer` false and the heads unequal after the scope change has run, not on a wait. With
    `shareConfigChanged`, both sides end with equal heads. The code mutant M7 (the call removed) must fail it.
  - **ED1-T12:** the ED-13 bounds (above) at 256 nodes and at 8 Mi characters, and the 257th node admitted by no
    device.
  - **ED1-T14b:** « Prendre la leur » on her open, never-adopted file. Her file is moved aside, and her editor shows
    the shared version at the path. A keystroke after the move publishes nothing: no node, no `ClaimText`, nothing
    announced.
  - **ED1-T17:** ED-17 with promotion; a kept-unshared file stays unshared after promotion.
  - **ED1-B1, the PERF-MEM benchmark,** runs only with `ED1_BENCH=1` (`it.runIf`, declared in `.env.reference` like
    `X04B_BENCH`), so the regular suites never time it.
  - mutation files `*.mutants.toml` for admission and genesis.
- **Go:**
  - `TestClaimTextRefusesChangedFile`;
  - `TestApplyTreeOwnsClaimedText`;
  - `FuzzClaimText` on the new op's decoder;
  - a storestream integration test: claim, tree, write, then disk bytes.
- **e2e `frontend/e2e/ed1.spec.ts`**, two real instances joined by invitation (`join.spec.ts` pattern):
  - **ED1-E2E-1**, the proof:
    1. Alice's folder holds a CRLF `data.csv`. She clicks it in the sidebar, and the grid has
       `aria-readonly="false"`.
    2. She types in cell (1,1) and presses Enter. Her disk is polled until its bytes equal the expected CRLF bytes.
    3. Bob's sidebar shows `data.csv`. A click shows the cell, and his disk equals `Encode(text, LF)`.
    4. Bob edits cell (2,1). Alice's grid and disk follow.
  - **ED1-E2E-2:** click `notes.md`, then the bar is visible. Press Bold and type: the disk holds `**x**`.
  - **ED1-E2E-3:** an outside edit of the open `data.csv` is merged, the cells are marked, and Bob gets the edit.
  - **ED1-E2E-4:** for a reader, the grid is read-only and the reader banner shows.
  - **ED1-E2E-5 (ED-17):** a reader edits the file outside the app. The diverged banner shows, and Alice's text is
    unchanged; this is asserted on her heads, equal to Bob's under « Synchronisé », not on a wait.
  - The `netsim` join scenario is in the gate (a `CLAUDE.md` trap).
- **Retiring the hook:**
  - remove the hook (`App.svelte:476-477`);
  - `sheetHelpers.openSheet` writes `sheet.csv` and clicks it in the sidebar (33 tests);
  - SHEET-BIG uses a real 12 MB `.csv`;
  - `nativeCloseProbe.ts:117` opens a CSV;
  - flip `files.spec.ts:33` (now editable) and `ex0c1.spec.ts:129-135` (`.md` now has a bar);
  - the gate runs `! git grep -n __inkwellTestTable`.
- **Documents:**
  - ADR 0047;
  - ADR 0023, in the same commit as the gate freeze: its text gives the suffix the id's 6 hex characters (ED-14;
    the member's name dropped after the second review), and its status becomes « accepted » for text nodes
    (decision 4);
  - `docs/protocol/spec.md` §4.10 and §9.4, plus `CHANGES.md`;
  - `docs/exigences.md` (U4, U7, U19–U22, N6);
  - `docs/architecture/spec.md` §6.6 (G-0b is now ED1).

## 7. Open questions for the integrator

1. **When a file is published.** Default: on the first change. Alternatives: on opening, or an explicit « Partager ».
   FM1 brings « discovered in the folder », with an opt-out.
2. **Variants are project-wide** (Q22, `docs/design/spec.md:4031`). Default: while a variant is open, the other files
   show their present. This is a residual for the variants block → VR3.
3. **Format per device** (ED-9). The alternative is to share the encoding in the node.
4. **Block ids.** ED1 absorbs G-0b's text half, and the G-0b row is rewritten to point here. ADR 0023, proposed since
   2026-10-25, moves to accepted for text nodes.
5. **The ED-13 numbers.** They are to be measured, PERF-MEM style, during the specification step.
6. **ED-14.** The winning node may overwrite a claimed local file. Its bytes survive in the loser's document,
   projected under the suffixed name. Should a confirmation be asked first?
7. **History.** A genesis has time 0, so it is shown as « ajouté par `<node.by>` ». Amended after the second review: the name is the claim of
   the actor that created the node in G (its map's object id), never `by`, which a text node no longer carries.

**Decided by the integrator (2026-12-03, `docs/autonomous-decisions.md`):** (1) on the first change: opening shares
nothing, so looking at a file never publishes it. (2) default kept; the per-file variant residual → VR3. (3) per device:
each person's disk keeps its own encoding and line endings; only the text is shared. (4) yes: ED1 absorbs G-0b's text
half, the G-0b row points here, ADR 0023 is accepted for text nodes with ED1's merge. (5) measured during the
specification step, before the freeze. (6) never overwrite a person's own file silently: the local file stays, the
winning node is projected under the suffixed name and a banner asks which to keep (no byte is lost either way). (7) yes.

**Decided by the integrator after the model (2026-12-03):**
- **ED-6:** the pull also calls `repo.shareConfigChanged()`.
- **ED-17:** a reader's outside edit is a new rule. The model gets it when the code is specified.
- **The third device's forced rename** is named in ED-14: Go's rename under the hash check.
- **ED-14 uses a banner** wherever it reports, never a toast. The « Prendre la leur » branch is part of the plan, and
  the model gets it.
- **ADR 0023** is updated for the suffix that carries the id's hex and is accepted for text nodes, in the freeze commit.
- **« Prendre la leur »** on a file never adopted moves her file aside under a local, unshared suffixed name, under the
  hash check, then writes the shared version at the path. Nothing of hers is shared and nothing is destroyed (ED-14;
  `OpenSharesNothing` and `UserFileKept` hold). The model's `TakeTheirs` covers this case.

## 8. Round 3: one owner per boundary

The third independent review (2026-12-03, Opus) found one blocking and six major defects. By method v2 rule 3, a major
finding at the third round calls for a design decision, not patches. Their shared root: four boundaries each had two
owners, which drifted apart. The integrator's decision gives each one owner:

- **B1, one path authority.** `materialize(G)` (`store/fileIndex.ts`) alone gives a node its path:
  - `main.typ` for the root;
  - case-folded homonym groups;
  - the hex suffix, then the counter;
  - validity by Go's own rules (`store/names.ts`, checked on `names.json`, `collision.json` and the new `tree.json`).
  A node whose path Go would refuse is `refused`: never sent, never retried, shown by a banner (« unnamed »). The
  person's own files enter through `keep` (her documents' urls, the paths her files hold), so `#place` only says what
  is hers and never computes a suffix or a group. Go accepts every path not refused, and any subset of them.
- **B2, one validity predicate.** `isFileDoc` (`store/genesis.ts`: a document whose `text` is a string) is the only
  test: binding, projection (a missing `text` is refused, never written as ""), ED-13's character count.
- **B3, one actor identity.** The anchor compares `authorActor(actor)`, so a derived `aF` is `aF`. The genesis is found
  by its change hash, and only that change gets the « ajouté par » claim (`history/people.ts` `sessionAuthor`).
  `isFileDocument(id)` is `admitted.has(id) && !admitted.isBase(id)`.
- **B4, Go's results are facts.** « Prendre la leur » on a never-adopted file calls Go's `SetAside`, a new store op:
  - one rename under the hash check, to a free name;
  - Go owns neither path;
  - it answers whether it moved;
  - vector `set aside op`, `FuzzSetAside`.
  `#took` changes only once Go has moved her file. The swap of an adopted file checks the same fact: her file left
  the path and is at its new one.
- **B5, a fake disk that refuses what Go refuses.** `fakeDisk.ts` `sendTree` runs the same `checkTree`.

Finding 10, the bench measure:
- the bench says RSS, which is what it measures; the frozen title is kept until a re-freeze;
- the growth over the three runs is bounded by the same 1200 MB cap.

Tests: `ED1 round 3 F1`…`F9` (`workspace/files.round3.test.ts`), `store/names.test.ts`, Go `TestSetAsideReportsTheMove`,
`TestStoreSetAsideReportsTheMove`, `TestDecodeSetAsideRefusesMalformed`, `TestCheckTreeVectors`.

### Round 4: total boundaries

A fourth independent review (Opus, 2026-12-03 19:45) accepted the round-3 fixes but #10, and found what was left. The
cause shared by its findings: the boundaries were not yet total. Reconciliation still kept incremental mutable state (a
bound document's old path, `#personal` never cleared), and it still predicted Go instead of taking its answer. The
integrator decided to finish the round-3 design:

- **Total placement (F1, F4).**
  - Each reconciliation computes the whole wanted state from `materialize(G)` and Go's reported facts, then applies it
    fully: a bound document the result does not place loses its path and stops following.
  - `#personal` and `#took` are gone. Her published file keeps the plain path while Go has it there (its confirmed
    path, or the path she claimed). Go's refusals are facts kept by node, valid while the node's plain path is the
    same; a « taken » one also while the thing in the way is still on the disk.
- **Go's refusals are facts (F2).**
  - Go's tree result lists each refused entry with its reason (`RejectName`, `RejectTaken`, `RejectDisk`;
    `internal/project/tree.go`).
  - A `name` or `disk` refusal is fed to `materialize` (`keep.refused`): the node is « unnamed », never sent again.
    So a webview whose Unicode tables differ from Go's never loops.
  - The startup comparison of Unicode versions is not added: no engine API gives the webview's Unicode version
    soundly, and Go's answer already makes a difference harmless (residual → FM1).
- **Bounded work (F3).**
  - `pathOf` stops after `MAX_DEPTH` folders, and the counter stops at `MAX_COUNTER` (16). A node past either is
    « unnamed ».
  - `FileDocs` memoizes `materialize` by G's heads and what the device keeps; reconciliation, « Prendre la leur » and
    `genesisAuthor` share it.
- **The aside name is Go's (F5).**
  - Go makes it from a tag (`AsideName`, shortened to fit 255 bytes and 1024 per path) and answers the outcome
    (`moved`, `changed`, `taken`, `notHers`) with the name. The banner tells the person any outcome but `moved`, and
    an error as `failed`.
  - Go does not pick another free name when the aside name is taken: gate-named test « ED1 round 3 F1 … (the name
    is taken) » requires that case to move nothing. Changing it needs a new title, so a re-freeze (integrator).
- **B2 total (F6).**
  - Every read of a file document's `text` in `frontend/src` goes through `textOf`/`isFileDoc` (`store/genesis.ts`):
    the editor, the table, the history, search and replace, the extension facade, the size tier.
  - A malformed document opens read-only and takes no edit.
- **Bench (F7).** The third run's RSS growth is at most a tenth of the first's (it reuses the memory the first took).
  The 1200 MB caps are unchanged.
- **Property test P2.**
  - Setup: three devices over simnet, six fixed seeds (printed).
  - Steps: Byzantine G writes (refused names, case-folded homonyms, 40-deep chains, renames, repoints), her own
    files, « Prendre la leur », Go refusing names the webview accepts.
  - At every quiescent point it checks:
    - one path per document;
    - no bound document outside the placement;
    - two reconciliations in a row change nothing;
    - with one G, the same path for every shared node.

## 9. Map conformance (COH1, 2026-12-03)

ED1 merges only once it conforms to the coherence map (`docs/architecture/coherence.md` §7) for every row whose « Bloc »
says ED1. The evidence is in the three COH1 inventories (`docs/architecture/reviews/2026-12-03-coh1-*.md`, « I-n » below
are the webview's). Each item names one owner, what it replaces, what the person sees, its tests, what it must not do,
and the planned block it stays compatible with. Titles « ED1-Kn… » are the gate's; « (e2e) » runs two real instances
and enters through the sidebar row (`[data-path=…]`), like ED1-E2E-1. Sources beyond the repo's own specs (design
spec L-8/§4.11, X04b HW-5): GNOME HIG, banners
(https://developer.gnome.org/hig/patterns/feedback/banners.html), and libadwaita `AdwBanner`
(https://gnome.pages.gitlab.gnome.org/libadwaita/doc/main/class.Banner.html).

**K1. One « current file ».** *Owner:* `workspace.file` (`workspace/current.svelte.ts`), a derived
`{ path, node, kind, isEntry, handle, readOnly }`: `kind` is the registry's file type, `isEntry` says the path is the
project's compile entry (`entryPath(G)` in `store/fileIndex.ts`: the root node's path from `materialize`, today
`MAIN_PATH`), `handle` is the variant of that file if one is open, else its own document (the root for the entry),
`readOnly` is K8's reason. *Replaces:* `mainFile` (`App.svelte:98`), every pick among `workspace.handle/active/opened`
(`HistoryBars.svelte:42`, `App.svelte:241,274,397-439,630-634`, `problems.svelte.ts`, `nativeCloseProbe.ts`), the
single `workspace.variant` (now per file, keyed by the file it was forked from); `workspace.handle` stays only as the
project's root (project key, scope). *Behaviour:* any Typst file (a chapter) shows the preview and offers Present,
both of the entry (MF-8); the bar follows the language; the status bar and Problems follow the file shown
(`ofMain` goes: problems are filtered by `file.path`); presence announces `file.path` on the
document shown (`editor/presence.ts`, `ui/sheet/presence.ts` take the path), the root-document announcement remaining
only for a file shown without a document. No `"main.typ"` literal in a module ED1 touches; `MAIN_PATH` is defined once
(G's genesis uses it). *Tests:* ED1-K1a « the current file gives each path its own handle: the entry's root, a file's
document, the variant of the file shown, never another file's »; ED1-K1e (e2e) « chapter.typ clicked in the sidebar
is editable, shows the entry's preview and offers Present; notes.md shows neither; Bob's people list shows Alice on
the file she has open ». *Must not:* add a second « shown » state beside `workspace.file`. *Compatible:* FM1 (rename
keeps the context: it carries the node id), NAV1 tabs (a list of such contexts).

**K2. One « write all files ».** *Owner:* `Followers.writeAll()` (`store/follow.ts`), flushing every follower's
projection, the root's included. *Replaces:* `save()`'s two-part flush, `#autoProjectionFlush`, `FileDocs.saveAll`,
and `flushProjection` (`preview/actions.ts:81` export calls `workspace.writeAll()`). Ctrl+S on a shown file whose
notice is « deleted » recreates that file through its own follower (never `#sync`, I-1), then writes all. One
predicate `workspace.unsavedOf(path)` = (manual ∧ dirty) ∨ write failed ∨ deleted, per file, from the follower's
`onDirty`; `workspace.dirty`, `Bound.dirty`, `anyUnsaved` and the two-branch `unsaved` of `App.svelte:209` go; the
header dot, status item and tab title read that one value. *Behaviour:* an export after typing in a chapter compiles
what was typed; the deleted-file banner and Ctrl+S act on the file seen. *Tests:* ED1-K2a « export, Ctrl+S and an
automatic close write every changed file through writeAll, a chapter typed just before the export among them »;
ED1-K2e (e2e) « manual mode: Alice types in notes.md and main.typ, ● shows on each; Ctrl+S on notes.md writes both;
notes.md deleted outside, Ctrl+S recreates notes.md and leaves main.typ as it is ». *Must not:* recreate a hidden
deleted file (its banner waits); add a per-row mark (the row state slot is UX1-4's, it will read `unsavedOf`).

**K3. Per-file state follows the file.** *Owner:* the follower of each file. (a) Notices and marks are kept by path
(`#notices`, like `#failed` and `#bigs`); `workspace.notice` is the shown file's, re-shown by `openFile`, and a
question for a hidden file is listed by the banner host (K6), never dropped (I-1). (b) `#watchSize` follows
`workspace.file.handle`, so `tier` is the shown file's (I-6). (c) The heading correction is armed through one
reference-counted `headingWatch.hold(handle)` (`history/normalize.ts`): each follower holds its document while it
may write (released when locked), and `HistoryState.attach` holds the attached handle (a variant is followed by no
projection); one watch per handle. **Decision: every writing device, not one.** X04b's HW-5 is state-based: every
device judges one state alike and its deletions by op id commute, so concurrent fixes converge and `oneEntryPerFix`
shows one; electing one device would add a mechanism and a liveness hole. A reader never writes a fix (ED-11).
(d) `claimActor` writes into the root and file documents, whose one shape gains `meta?: DocMeta` (`store/genesis.ts`
`FileDoc`, shared with the root's `Doc`; I-2), never into G. *Tests:* ED1-K3a « an outside-edit question for a closed
file is listed and shown when the file opens; main.typ's notice leaves with main.typ and comes back with it »;
ED1-K3b « the large-file notice describes the file shown »; ED1-K3c « a heading conflict merged into a closed file
document is corrected without opening it, on every writing device, to one level; a reader writes no fix; one watch
per handle »; ED1-K3d « the claim goes into root and file documents, never G; a claimed file document still passes
isFileDoc »; ED1-K3e (e2e) « ask mode: notes.md edited outside while main.typ is shown: the host's +1 question shows; a click
on notes.md shows its banner, and main.typ's area has none ». *Must not:* a second watch registry beside the one hold
(X04b-T6 and its mutants stay valid). *Compatible:* LK1 (a lock releases the hold like a role does).

**K4. Variants belong to their document.** *Owner:* `AdmittedSet.refreshVariants(owner, doc)` (`net/scope.ts`), the
one reader of `meta.variants`, called for the root (today's `refresh`) and, from FileDocs' bind, for each admitted
file document. *Rule* (spec §4.10.1, ADR 0047): `admitted = root ∪ G ∪ variants(root) ∪ T ∪ variants(T)`, T the text
nodes. **Bound decision:** one budget of 255 variants shared by the root and its files (`MAX_BASE` unchanged, so the
cap stays 529 documents and `HOLD_COUNT` too), filled first come and sticky, like root variants today; past it a
variant is not admitted on that device, the ED-13 divergence class, bounded by the cap and hardened by PT4. A growth
pulls through `pullAdmitted` (ED-6). *Behaviour:* a variant of notes.md made by Alice appears in Bob's history of
notes.md and syncs. *Tests:* ED1-K4a « a variant forked from a file document is admitted with that document and
synced on the real Repo: a late variant list is pulled (the ED1-T6 pattern) »; ED1-K4b « root and file variants
share the 255 budget: past it no device admits one, and admission stays sticky »; ED1-K4e (e2e) « Alice makes a
variant of notes.md in its history; Bob sees it in notes.md's history with its text ». *Must not:* a second variant
list or reader; variants of variants (one level, as today). *Compatible:* VR3/VAR1 (the `Variant` record and its
place in each document's `meta` are their input).

**K5. One merge path, one id parser.** `#claim` (`files.svelte.ts:472`) calls the function `ExternalSync#merge`
already uses, extracted as `mergeOutside(handle, point, text, opts)` (`store/externalSync.ts`): `decodeSyncPoint`,
then `mergeHeads`, then `integrate`; a malformed or mismatched point falls back to the document's heads, never
throws. `#idOf` goes; FileDocs uses `documentIdOf` (`net/scope.ts`, today's `documentOf`, exported), so a node url
with `#heads` names its document (I-12). *Tests:* ED1-K5a « a claim retried after an outside edit merges through
mergeOutside: a malformed point falls back to the heads, never throws »; ED1-K5b « a node url written with #heads is
admitted, bound and projected like its bare url ». *Must not:* another sync-point decoder. *Compatible:* COH1a (the
outside-edit push, I-13).

**K6. One banner host, one « two versions » component.** *Owner:* `ui/banners/BannerHost.svelte` and its state
`banners.svelte.ts` (`post(id, class, …)` → withdraw): L-8's classes (critical, questions oldest first, blocking,
information), at most one banner shown, « +1 question » or « +N autres » opening the ordered list with each banner's
actions, permanent `status` and `alert` regions (§4.11). Every App-level banner joins it (Sealed, Access, Projection,
large file, External, FileBanners, Present), else « at most one » is false; local banners stay (L-8c, UX1-3).
`ui/banners/TwoVersions.svelte` serves the three sources (outside edit in ask mode, ED-14 homonym, ED-17 reader's
copy), replacing `ExternalChangeToast`'s ask and FileBanners' homonym and diverged rows; the merged toast stays (L-9
is UX1-3's). **Verb pair proposed:** « Garder ma version » / « Garder la version du projet » (« Keep my version » /
« Keep the project's version »), the glossary's « Garder » with one feminine noun; « Partager ma version » remains as
ED-17's second button once promoted (two buttons at most). Per source, « ma version » integrates the outside edit,
keeps her file at the path, or keeps her copy unshared; « la version du projet » rewrites the file from the document,
takes the shared file, or restores it. This retires « Intégrer », « Garder la version d'Inkwell », « Garder le
mien », « Prendre la leur », « Garder la mienne (non partagée) », and `prefs.external.*` follows; `external.merged`
loses « intégrée » (« reprises »), so « intégrer » keeps only its glossary sense (variants). **Wording decision to
log** (`docs/autonomous-decisions.md`) and glossary row to add: « version du projet / ma version ». Stale strings:
`file.readOnly` goes (K8 gives each reason), `preview.jump.otherFile` goes: `jumpToProblem` opens the file, then
places the caret. *Tests:* ED1-K6a « the host shows one banner by L-8's order and lists the others, a question first
in its button »; ED1-K6b « the three sources render one component with the same two verbs, each calling its
source's action »; ED1-K6e (e2e) « a problem in chapter.typ opens chapter.typ at its line ». *Must not:* a toast for
any of the three (ED-14), a second host. *Compatible:* UX1-3 (extends this host: L-8c, the sync popover's list,
ToastHost), COH1b (`vocabulary.toml` takes the pair).

**K7. The aside name is Go's free name.** *Owner:* `project.SuffixedName(rel, label, n)` (`internal/project/names.go`):
`stem (label).ext`, then `stem (label n).ext` from n = 2 to 99, the shape the homonym suffix (`notes (<hex> 2).md`)
and the join folders (`name (2)`, label empty) already have; a shared vector `testdata/suffix.json` checks it and
`fileIndex.ts`' suffix. `SetAside` tries the candidates in order with `renameNoReplace`, returns the name it used;
`AsideTaken` now means « no free name in 99 ». `fakeDisk.ts` follows the vector. *Behaviour:* « Garder la version du
projet » on a never-adopted file moves hers to `data (ma version 2).csv` when `data (ma version).csv` exists, and the
banner says where. *Tests:* Go `TestSuffixedNameVectors`, `TestSetAsidePicksTheNextFreeName`; ED1-K7a « when the
aside name is taken, Go moves her file to the next free name and returns it: her file is kept, Go owns nothing, the
banner names where » (**supersedes** « ED1 round 3 F1: … (the name is taken) … »); ED1-K7b « with no free name in 99,
nothing moves and the banner stays ». *Must not:* a TS name picker. *Compatible:* COH1a (moves `makeFolder` and
`freeJoinName` onto `SuffixedName`).

**K8. One read-only reason.** *Owner:* `readOnlyReason(path)` (`workspace/readOnly.ts`) in this order: rights unknown,
removed, not named, suspended, reader, sealed, malformed, bound (nodes, chars), too big; `workspace.locked` is « a
rights or sealed reason, or leaving », so **sealed is in `locked`** and main.typ too goes read-only on a sealed list
(ED-11). One table `READ_ONLY_TEXT: Record<Reason, MessageKey>` gives the sentence the banner (class « blocking »),
`ReadOnlyText` and the grid show. *Tests:* ED1-K8a « each read-only file has one reason in that order, and the
editor, the grid and the banner show its one sentence »; ED1-K8b « a sealed list makes main.typ and every file
read-only ». *Must not:* a second flag beside `locked`. *Compatible:* LK1 adds its lock as a reason here.

**K9. One lifecycle per file document.** *Cause proven* (ED1-T6 flaky 6/20, 0/20 with the fix; probes in the
2026-12-03 archive `ed1-rootcauses/`): Bob's open, unpublished view of data.csv holds the very document Alice
publishes; its `change` listener (`open`, `files.svelte.ts` ≈ l. 388) takes Alice's change, arriving by the network,
for Bob's first edit, so `#claim` meets `ExternalEditError` and merges the disk text from the stale genesis base: a
duplicated « 1 ». *Rule:* a document has one state at a time, opened (unpublished) or bound. The opened view ends
the moment its document is admitted: from then on its listener ignores every change, and `#reconcile` makes it the
adopted bound document by the ED-15 path, dropping the view. Before admission AH-2 drops every frame of that
document, so a change then can only be her own first edit. *Test:* ED1-K9 « a view opened on Bob's device while
Alice publishes the same file becomes the bound document once admitted: Alice's change never starts Bob's
publication, and the text holds one copy » (the ED1-T6 sequence, real Repo, twenty seeds); ED1-K9b « Bob typed in
the view before it was admitted: his keystrokes are kept, as his own publication or under ED-14/ED-15, never dropped
when the view becomes the bound document » (cross-family review of ED1t, finding 5). *Must not:* a second
guard (a flag, a delay) beside the admission event. *Compatible:* G-0c (unloading closes the same one state).

**K10. Follow the handle, not a promise.** *Cause proven* (0/5, 5/5 with the fix): a valid `fileGenesis` node named
in G before any device holds the document makes Bob's handle `unavailable`; automerge-repo 2.5.6 moves it to ready
when a peer later sends it, but `repo.find(id, {allowableStates: ["ready"]})` on the cached unavailable handle
rejects at once, `#find` swallows the rejection and nothing reconciles again: the handle is ready, with no path and
nothing on disk. *Rule:* `#find` takes the handle as `BootstrapLoader` does (`loader.ts:38`, allowable states
ready, requesting, unavailable) and reconciles on its `heads-changed` until the document is bound, then stops
listening: event-driven, no retry, no `whenReady`. *Test:* ED1-K10 « a file named in G before any device holds it is
bound and written once a peer sends it ». Test documents named as file documents come from `fileGenesis`, never
`repo.create`: `files.round3.test.ts:147` (F6) and `files.round4.property.test.ts:99,121` change; « round 4 F1 »
(`files.round4.test.ts:35`) already publishes through `fileGenesis`. `files.review.test.ts:18,272` keep
`repo.create`: a variant and a follower, not file documents. *Must not:* a second loader. *Compatible:* PT4 (the
same handle states for every admitted document).

**K11. Test time under control** (method v2 rule 16). *Cause:* `SimNet.settle()` (`net/simnet.ts:217`) and
`ed1kit.until` (`expect.poll`, 5 s) bound waiting by `Date.now`; ED1-T12 fails « network did not settle » 7/18 under
load with the same finite traffic (767 messages). *Rule:* both are bounded by a budget of delivered messages and
quiet steps (`settle({ maxMessages, quietSteps })`, `until(…, { maxRounds })`), never by the clock; a budget spent
names what was still in flight. The 5 s is never raised; it goes. *Test:* ED1-K11 « settle and until end on the same
step for the same traffic whatever the machine's load: ED1-T12's 767 messages settle within the budget with the
event loop held busy, and a traffic that never ends fails on its budget ». *Must not:* a timeout raised or a retry.

**Gate changes for `gates/ED1t.toml`** (supersedes ED1s):
- vitest: also ED1-K9, ED1-K10, ED1-K11; ED1-T6 and ED1-T12 keep their titles, now run on the step budget.
- vitest: add ED1-K1a, K2a, K3a–K3d, K4a, K4b, K5a, K5b, K6a, K6b, K7a, K7b, K8a, K8b; remove « ED1 round 3 F1 »
  (superseded by ED1-K7a); add `src/ui/banners src/language src/preview src/ui/history` to the run (its 300 s cap is
  unmeasured: measure on the first candidate, re-split above half).
- e2e: add ED1-K1e (chapter.typ), K2e (notes.md), K3e (notes.md), K4e (notes.md), K6e (chapter.typ) to the static
  path check and the run; ED1-E2E-5's banner text follows K6. Five two-instance tests in a 900 s cap: measure first.
- go: add `TestSuffixedNameVectors`, `TestSetAsidePicksTheNextFreeName`.
- code-mutants: 13 × 65 s already fill 900 s; a second criterion `code-mutants-k` (one mutant per K item, ≤ 8 × 65 s,
  cap 600 s) raises the caps' sum by 600 s and `max_minutes` from 124 to 134 (integrator).
- spec: §4.10.1 and ADR 0047 name `variants(T)`; `docs/glossary.md` has the pair.
- new `map` criterion (20 s): no `"main.typ"` in the touched modules but `MAIN_PATH`'s definition; no
  `workspace.opened`/`workspace.active` outside `workspace/`; no `slice("automerge:".length)` nor `JSON.parse` of a
  sync point in `files.svelte.ts`; one `<BannerHost` and no other `<Banner` in `App.svelte`; the retired keys
  (`file.readOnly`, `preview.jump.otherFile`, `external.integrate`, `files.keepMine`, `files.takeTheirs`,
  `files.keepUnshared`) absent from `src/i18n`.

## Appendix A: what each layer does today for a non-main text file

| Layer | Today | Evidence |
|---|---|---|
| Automerge document | none; text read from disk via `/project-text`, polled | `workspace.svelte.ts:216-260` |
| Admission | root + `meta.variants`, cap 257 | `net/scope.ts:53-54`, `admission.ts:209` |
| Coverage, attestation | per document already (10 000 docs) | `coverage.ts:19`, `app/attest.go:117` |
| Save to disk | Go: any owned path; webview: `main.typ` only | `project.go:494`; `workspace.svelte.ts:794` |
| Ownership of a user's file | refused for a tree, granted by `Claim` (blobs only today) | `tree.go:259-279, 410`; `app/files.go:303` |
| Tree to Go | decoder and handler exist, never sent | `storestream.go:649`; WIRE1 N5 |
| External edits | Go watches owned files; webview merges `main.typ` only | `watch.go:40`; `workspace.svelte.ts:779` |
| Preview recompile | on any projection write | `app/files.go:183-200`, `preview.go:322` |
| History | the active handle's Automerge log; variants fork `main` only | `history/versions.ts:170-200` |
| Unmerged prior art | `t11-b4b-files` (622 commits behind, index = root, superseded by ADR 0030 §3): mine `materialize.ts`, `admit.ts` | `origin/t11-b4b-files` |

## Appendix B: risks

- **Encoding drift.** Automerge's genesis encoding could change across versions. The vectors would fail; at runtime,
  two app versions could create homonyms, but no bytes are lost.
- **Memory.** automerge-repo syncs every admitted document (« thousands of docs: high overhead », Automerge's Modeling
  Data page). ED-13 bounds this until G-0c.
- **Byzantine writers.** Until the structural guard (ADR 0030 §4, PT4), a writer can delete `G` nodes, the same class
  as deleting `main.typ`'s text. History recovers it.

## Appendix C: sources

- Automerge, Modeling Data: https://automerge.org/docs/cookbook/modeling-data/
- automerge-repo 2.5.6:
  - `Repo.d.ts`: `import`, its `docId` warning, `ShareConfig`;
  - `Repo.js:656`: `loadIncremental` into an existing handle;
  - `Repo.js:398`: `find` returns a cached handle;
  - `Repo.js:749-750` and `CollectionSynchronizer.js:177-190`: `shareConfigChanged` starts sync for newly allowed
    peers
- Ink & Switch pushwork (one Automerge document per file, a folder tree, per-file heads snapshot):
  https://github.com/inkandswitch/pushwork
- Yjs, duplicated initial content:
  - https://discuss.yjs.dev/t/initial-offline-value-of-a-shared-document/465
  - https://morizbuesing.com/blog/initializing-a-yjs-document-with-a-common-value
- Keyhive `idFactory(heads)` and Kleppmann et al. 2021 (move op): cited by ADR 0030 and ADR 0023
