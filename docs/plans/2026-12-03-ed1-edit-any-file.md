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
- **ED-4 Admitted set.** As in 3.4. The set is known once both the root and `G` are read.
- **ED-5 Anchor.** A change of a file document with deps `[]` is accepted only if it is that document's genesis.
  Otherwise it is refused (`#rival-genesis`) and counted.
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
  - **A node past the cap**, written by a peer (an older app, or a hostile writer), is not admitted. Every device
    admits the same 256 text nodes, the first in node-id order, so the admitted sets stay identical. The node's file is
    listed « en attente », never empty.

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
      name (`renameNoReplace`). Otherwise the banner stays. Go then writes the shared version at the path. The moved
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
  - a suffix carries the member's name and the id's 6 hex characters. One member can publish two contents at one
    path from two devices, and ADR 0023's member-only suffix then gives both the same visible path (Alloy
    `DistinctFilesDistinctPaths`, its mutant).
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
  - ADR 0023, in the same commit as the gate freeze: its text gives the suffix the member's name and the id's 6 hex
    characters (ED-14), and its status becomes « accepted » for text nodes (decision 4);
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
7. **History.** A genesis has time 0, so it is shown as « ajouté par `<node.by>` ».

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
