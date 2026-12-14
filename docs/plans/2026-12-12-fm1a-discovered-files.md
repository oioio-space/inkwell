# FM1a: a file found in the project folder reaches every peer, untouched (2026-12-12)

Draft for the integrator. Tier: **complete** (bytes from a peer; shared state between peers and each person's disk).
Parent design: `docs/plans/2026-12-03-ed1-edit-any-file.md` (ED1 §3.6, §7 Q1). The sources are in Appendix B.
Out of scope: binary blobs (`Referenced`, `PutBlob`, BLAKE3 equality: FM1b), and the file manager, rename, trash,
A↔B swap and join progress (FM1c).

## 1. Cause

ED1 publishes a text file only on its first change (ED-2, ED-3):
- Publication is wired only to the document's `change` event (`frontend/src/workspace/files.svelte.ts:637-652`). That
  event calls `#publish` (:689-705): first `#claim` (:708-726, Go `ClaimText`), then `#writeNode` (:729-737), then
  `#bind`.
- Nothing else writes a node. A file that nobody edits is never in `G`, so no peer admits, lists or projects it.

**Proven defect (2026-12-12).** SHEET-MU-01 and 01b fail when run alone:
- `sheetHelpers.openSheet` writes an empty `sheet.csv` after the page loads (`frontend/e2e/sheetHelpers.ts:79-84`).
- `both()` sets Alice's text to `""` (`frontend/e2e/sheet.spec.ts:889`). The text does not change, so there is no
  change event and nothing is published. Bob joins and never sees the row.
- Unverified: the test probably passes in the full run only because an earlier test's edit published `sheet.csv` in
  the shared instance.

The same cause explains UX-1-1 and UX-4-1: an included chapter that nobody modified is « introuvable » at the other
person.

**Go sees only owned files.** `Watch` reads owned files only (`internal/project/watch.go:26-27`). It subscribes only
to the folders of owned files (:156-169) and drops events for any other file (:171-190). The sidebar list is
refreshed only on a notice or an open (`frontend/src/App.svelte:405-409`; `workspace.svelte.ts:387, 1238-1248`).
Also, `Watch` returns on any error from `w.Errors` (:75-79), including fsnotify's `ErrEventOverflow`
(fsnotify v1.10.1, `fsnotify.go:262-270`). Outside-edit detection then stops for the rest of the session. FM1a adds
watches, so this latent defect becomes its own (fixed in FD-12).

## 2. Requirement (the person's view)

- Alice puts `chapter.typ` in her project folder, before or after starting Inkwell. Every peer gets it: listed,
  editable, written on disk and compiled by `#include`. This holds for Bob even if he joins later, and even if nobody
  ever opens or edits the file.
- A file she does not want shared stays on her device: it is hidden (a leading dot, as today), or she chose « Ne pas
  synchroniser ».
- A file that cannot be shared is never dropped silently. She is told which file and why.

## 3. Design

**3.1 Shared by default, like a synced folder.** Dropbox and Syncthing sync every file of the folder except an
ignore set. Git is opt-in: nothing is shared until `git add`. ED1's « first edit » trigger is an opt-in, and it is
what failed the person here (UX-1-1). The acceptance test (SHEET-MU-01, unchanged) needs automatic sharing, so
discovery is opt-out. ADR 0047's deterministic genesis makes this cheap:
- **Same path and same bytes.** Two devices that discover the file build the same document and the same node. They
  merge, with no election and no duplicate.
- **Same path, different bytes.** This gives ED-14 homonyms. They are lossless and come with a banner. This is
  Syncthing's and Dropbox's « conflicted copy », without renaming the person's file.

**3.2 One publication path, two triggers.** « First edit » and « found » both run one sequence, `#publishFile(path,
read, genesis)`. It claims, then writes the node, then binds (ED-3). `#publish` becomes a caller of it. Discovery
claims through `ClaimText` with `free = true`. Go then refuses, under `p.mu`, a path it already owns and a path its
opt-out store covers. This makes both checks atomic with projection writes and opt-out writes, which record under
the same lock (`internal/project/project.go:498-532`).
Without it, a projected file read before its record would be published again under a second genesis: one document
shown twice.
The opt-out command runs as a job of the same FileDocs queue (`#enqueue`): an opt-out of a path whose publication is
in flight (a first change or a discovery: the claim was requested and is not yet settled or refused) waits until it
ends, and never aborts it. If it published, the opt-out is refused (IG-5), as « shared by default » wants. If not, the
same job, before Go records the rule, writes the text of every unpublished document of that file (keystrokes
included, also those a crash left) to her file, removes that document from the repo, and closes a view open on it.
Every abandoned or refused publication does the same, so no unpublished document outlives its publication (review
round 1, item 1 and G2; model mutants `OptOutNoWait`, `OptOutKeepsDoc`).

**3.3 Go reports listing changes, never content.**
- `Watch` also subscribes to every listed folder, bounded by `MaxWatchedDirs` (a local resource bound in
  `internal/project`, not a protocol bound; measured at the gate step). It pushes a
  `Listed` frame, debounced like `watchDebounce` (200 ms), when a listed name appears, goes or is renamed, when the
  size or date of a listed file Go does not own changes (metadata only: an editor that saves in place after the pass
  read the file would otherwise leave it unshared; review round 1, item 2), and when Go stops owning a file it
  leaves on disk (a removal, FD-4).
- WR-4 stays true: only owned files are read by the watcher.
- A new folder is subscribed when its `Create` event arrives.
- Overflow and folders past the bound trigger one full listing pass, and the log records it.
- Syncthing likewise pairs a watcher with full rescans, because watchers miss events.

**3.4 Layout.**
- **Go:**
  - `internal/project/optout.go` (new, the `owned.go` store pattern): the per-device opt-out set, by path or folder
    prefix, and the one predicate `excluded(path)`: the store plus IG-4's built-ins, matched after separators become
    `/` and both sides are case-folded (`CollisionKey`). `List` (the mark), the free claim and `ApplyTree` call it;
    the last two under `p.mu` (review round 1, items 6 and 7, G1). Vectors `optout.json`.
  - `files.go`: `List` entries gain `Owned` and `OptOut`.
  - `tree.go`: `ClaimText(…, free)`, which also refuses an opted-out path, a missing file and a retired path whose
    bytes are unchanged, and records the claim « pending » until the attestation is reported (FD-4). The owned record
    gains a durable `claimedDoc` (the claimed genesis's `documentId`), separate from the sync point that
    `Project.record` rewrites (`project.go:609-617`), cleared only when the claim settles (item 4). `MarkNodeWritten`
    marks the pending claim before the webview writes the node (write-ahead, item 5). `ApplyTree` never
    materializes a node at a path `excluded` covers: it takes the suffixed name (item 3). `SetAside` opts out the
    aside name in the same operation.
  - `watch.go`: `onListed`, overflow handling.
  - The store stream gets the ops `SetOptOut`, `MarkNodeWritten`, `SettleClaim` (the webview reports the ED-3 attestation of a claim; FD-4) and `Listed`, with vectors and fuzzing, like `FuzzClaimText`.
  - `cmd/inkwell/main.go:257` wires `onListed` to the store server.
- **TS:**
  - `workspace/discover.ts` (new, pure): `discoverable(listing, placed, opts) → { publish, notShared }`.
  - `files.svelte.ts`: `discover()`, one queued job per pass (`#enqueue`, :367). It writes all of a pass's nodes in one
    `G` change: one sync message and one reconcile on each peer (MF2). The claims of the pass still come first.
  - `GoStorageAdapter.ts`: `onListed`, `setOptOut`, the `free` flag.
  - `workspace.svelte.ts`: a pass when `FileDocs.ready` resolves, on `Listed`, on unlock, after an opt-out is
    lifted, when a node leaves G, and at restart.
  - « Resynchroniser » (G3): it clears the rule, then runs a pass. If a node of G has the path as its nominal path
    (`CollisionKey`) and the file's bytes give its genesis, the file is adopted in place: in the claim operation, Go
    unbinds the suffixed path where that node was projected, deletes the suffixed copy under ED-7's hash check (an
    outside edit of the copy merged first), and claims the nominal path. A different genesis is an ED-14 homonym; no
    node there, and the pass discovers the file as a new one.

## 4. Rules

- **FD-1 Discoverable.** A path is discoverable on device d when all of these hold:
  - `Project.List` lists it: not hidden, not `.inkwell/`, not `*.tmp`, depth ≤ 64, a regular file in the root
    (`internal/project/files.go:39-121`);
  - Go does not own it, and it is not a path Go retired (FD-4) whose bytes are still the ones Go recorded;
  - it is not the entry (`entryPath()`);
  - it is not opted out on d: Go's one predicate `excluded` (FD-6) does not cover it;
  - its name passes Go's rules (`store/names.ts` `pathRefusal`, the same vectors);
  - its registry type is not `storage: "blob"` (`extensions/registry.ts:583, 728`);
  - Go decodes it as text (ADR 0027 rule 6, `project/text.go:146`);
  - it is at most `MAX_EDITABLE_CHARS` (2 Mi, `store/limits.ts:23`);
  - its case-folded path is the plain path of no text node in d's `G`, whether admitted, over the bound or refused
    (`materialize`), and its genesis (its bytes) is that of no node G removed (G's history): a file a removal left
    with the genesis's bytes is never discovered again; different bytes make it a new file (G4).
- **FD-2 Who.** Every device that may write: `!locked()`. A device never discovers in any of the states that lock the
  whole project (`workspace/readOnly.ts:53-61`, `LOCKING`, ED-11): `rightsUnknown`, `removed`, `notNamed`,
  `suspended`, `reader`, `sealed`. No device is
  elected: ED-1 makes concurrent discovery idempotent.
- **FD-3 When.** Events only, with no periodic timer:
  - one pass when G has been read once (`FileDocs.ready`, :280) and the rights are known;
  - one pass per `Listed` push (a size or date change of a file Go does not own included), per unlock, per opt-out
    lifted, when a node leaves G (its plain path is freed), and at a webview restart.
  - A newly created empty file is held one more debounce, the watcher's existing event debounce, as WR-2 does:
    editors truncate, then write. An empty file
    present at the start pass is published at once (SHEET-MU's `sheet.csv`).
  - Passes run one at a time in FileDocs' queue.
- **FD-4 Order.** As ED-3:
  - the claim (`ClaimText`, `free`) succeeds; under `p.mu`, Go refuses a path it owns or that its opt-out store
    covers, so the opt-out check and the claim are atomic;
  - then the node is written;
  - then the document is attested.
  Go also refuses, for a first edit as for a discovery, a missing file and a retired path whose bytes are unchanged.
  A **discovery** claim that fails publishes nothing and leaves nothing in the repo, so no orphan copy is left (OP1),
  and it is not retried by a merge: the next `Listed` event, caused by the very write that made it fail (a size or
  date change, FD-12), retries from the disk's bytes. A first edit refused for a change keeps ED1's merge and retry
  (ED-3, ED-8). **Back to her file** (review round 2, item 1): every unpublished document that an abandoned or refused
  publication, an opt-out (FD-6) or a set-aside (FD-7) leaves behind a file follows one rule. A document holding only
  its genesis leaves the repo with nothing written. Otherwise the disk's current bytes are merged into it first (ED-8,
  B1), Go writes the merged text under ED-7's hash check against those bytes, and reads, merges and writes again if
  the file changed meanwhile; then the document leaves the repo. Writing the document's text without the merge would
  erase a save she made in her editor since (`FileDocsFlushOverwrites`). **Keystrokes a crash left:** at its restart,
  the webview takes up each unpublished document of her file that holds keystrokes (no claim of it reached Go, so
  `claimedDoc` knows nothing of it), its view reopened or not. If the file is hers, not owned and not opted out, its
  publication starts again as a first edit (the claim merges an outside change and retries); otherwise it goes back
  to her file. The pass does not discover a file behind which such a document waits (`FileDocsNoRecover`).
  **Only an interrupted publication is resumed.** Go persists nothing of the attestation per path today (the bridge's
  `Attest` names a document and its heads, not a path; `internal/project` has no attestation state), so Go keeps
  **every** claim of the sequence (first edit or discovery) « pending » in the path's ownership record until the
  webview reports the attestation, then marks it settled. The record holds the claimed genesis's `documentId` in a
  durable field of its own, `claimedDoc`, which only settling clears: the sync point is no place for it, since
  `Project.record` (`internal/project/project.go:609-617`) rewrites it on every `WriteProjectionAt` and
  `AcknowledgeAt` and deletes it on `Acknowledge` (item 4). Before the webview writes the node, Go marks the claim
  « node written » (write-ahead, item 5), and the node write never writes a node G shows removed. The next pass
  resumes a pending claim **by `claimedDoc`**, never by the path, and **without reading G's history** (G's saves are
  debounced: a crash may lose a node written and then removed by a peer): if its node (`fileNodeId`) is in G, it only
  attests; if the claim is not marked, the node was never written: it writes it, then attests; if it is marked and
  the node is absent, it never writes it again, and the claim settles with no node. **A claim that settles with no
  node:** if this device wrote the node (the webview wrote it, then sees it removed), Go releases the path as a
  removal does (below); otherwise (the write refused because G shows the node removed, a crash after the mark, or a
  removal G forgot) Go **retires** the path, so a file whose node this device never wrote is never deleted, whether
  the removal arrives before the pass or during its claim (review round 2, item 3, `FileDocsReleaseUnwritten`): it no longer owns it and keeps the bytes it
  recorded; while the file keeps those bytes, neither discovery nor a first edit publishes it (FD-8's banner lists
  it); different bytes make it a new file. **A removal** (FM1c; what the model assumes of it): Go releases the node's
  path, except a claim in flight, which its publication or resumption settles; a file unchanged since Go's last write
  is deleted; a file she changed since stays, unowned, and the pass publishes it as a new file. Integrator's
  resolutions 1 and 2 of the model's findings, and review round 1 items 4 and 5 and G4 (`FileDocsResumeByPresence`,
  `FileDocsPendingFreeOnly`, `FileDocsClaimIgnoresRetired`, `FileDocsRediscoverRemoved`,
  `FileDocsWriteIgnoresRemoval`).
- **FD-5 One state per document.** An open, unpublished view (`#opened` or `#pending`) of a file that discovery
  publishes becomes the bound document by the K9 path: `#reconcile` :783 and `#make` :626. Keystrokes typed before
  that are kept (K9b). A view with no keystroke of a file changed since it opened is read again: its genesis is the
  disk's bytes. An unpublished document holding keystrokes (a crash left it) is taken up first (FD-4).
- **FD-6 Opt-out, per device.**
  - « Ne pas synchroniser » is stored by Go on this device only. It is never sent, and peers learn nothing, as with
    Syncthing's `.stignore` and Dropbox's `com.dropbox.ignored` attribute.
  - **Matching** (items 6 and 7, G1): a path meets a rule after separators become `/` and both sides are case-folded
    (`CollisionKey`, FD-1's last clause); go-git's matcher is case-sensitive, so without it a rule on
    `Private/secret.txt` would miss `private/secret.txt` on APFS or NTFS. One Go predicate, `excluded(path)`, holds
    the store and IG-4's built-ins; `List`, the free claim and `ApplyTree` call it (the last two under `p.mu`).
    « Declared output folders » means the output folder of the project's compile settings, a shared setting. None is
    declared today: compilation writes to a temporary folder outside the project (`internal/typst/engine.go:550`),
    and export asks where to save (`internal/app/preview.go:867-870`), so that part of the set stays empty until such
    a setting exists.
  - **Projection** (item 3): under `p.mu`, `ApplyTree` never materializes a node at a path, or its `CollisionKey`,
    that `excluded` covers (her file may be away a moment: an editor's unlink and rename, a move); the node takes its
    suffixed name. « Covered » means matched by the rule, in gitignore's sense; a file owned or shared before the rule
    keeps syncing (the folder prefix below). **No free name** (review round 2, item 2): if the suffixed name is
    covered too (a folder rule covers the name and each of its suffixes), the node is not written to this device's
    disk; it stays in G with no file here, and FD-8's banner lists it under « dans un dossier non synchronisé », with
    « Resynchroniser » (`FileDocsDiscoverFolder`, `FileDocsFolderSuffixed`, `FileDocsWitnessHidden`).
  - **On a file not yet published:** it is never discovered and never adopted in place, even with the same bytes:
    privacy wins. `InPlace` excludes it, so a peer's node with the same bytes is suffixed, with the ED-14 banner. This
    is the only exception to ED-14's in-place adoption (`NoDuplicateCopy`); ADR 0050 states it and the model carries
    it. The banner offers « Resynchroniser » (decision 2).
  - **No document behind an opted-out file:** it is never bound to an Automerge document. Its view reads the disk,
    read-only. Privacy is structural, not a property of the view: at the same bytes, its genesis's document is a
    peer's node's (ED-1), and any keystroke in it would leave with it. The opt-out waits for a publication in flight
    and then empties the repo of that file's unpublished documents, each back to her file first (FD-4; §3.2, item 1,
    G2; round 2, item 1). A view
    still open on a document already published leaves it and reads the disk (integrator's resolution 4).
  - **On a published file:** refused (IG-5): the screen says « Ce fichier est déjà partagé ; ses nouvelles
    modifications continueront de se synchroniser »; the trash is the only removal (removal for everyone is FM1c).
  - **On a file the compilation uses:** refused with IG-4's text (« `logo.png` est utilisé par le document principal ;
    il doit rester synchronisé »).
  - **A folder prefix** covers the folder's files not yet published and files created later. This is how a person
    keeps a file private before it exists. Its files already published keep syncing: IG-5's text says so, with their
    count. The « N fichiers concernés » preview (design §4.42) is shown before the rule is set.
  - **Mark:** opted-out files and listed built-in exclusions carry the `cloud-off` mark (§4.42).
  - **Undo:** « Resynchroniser » clears the rule, and nothing else, then runs a pass; the ordinary rules then apply
    (integrator's resolution 3, G3; the steps are in §3.4):
    - a node of G names the path, same bytes: adopted in place (ED-15), one document; Go unbinds the suffixed path,
      deletes the suffixed copy under ED-7's hash check, and claims the nominal path;
    - a node of G names the path, different bytes: an ED-14 homonym;
    - no node names it: the next pass discovers it and imports it as a new file (IG-5), which the toast says.
- **FD-7 Set aside means opted out.** `SetAside` (ED-14, « Prendre la leur » on her file never adopted, so not owned)
  opts out the aside name in the same Go operation, its unpublished documents back to her file first (FD-4); a claimed
  file the swap moves keeps its document and stays shared (G5), and Go refuses that swap while the file's claim is in
  flight (after a crash the resumption settles it first; otherwise its end would retire the aside file, owned by
  nothing and not opted out: `FileDocsSwapInFlight`, found in round 2), so
  « nothing of hers is shared » stays true after « Garder la version du projet ». The rule moves with the file (IG-5,
  « un renommage applique la règle au nouveau chemin »): a rule on the original path goes to the aside name and no
  longer covers the original path, where the winning node is projected (integrator's resolution 5).
- **FD-8 Bounds, explicit.** `List` order (natural order, folders first) chooses what this device publishes, until
  ED-13 is reached: 256 text nodes (`net/admission.ts:238`) or 8 Mi loaded characters (`files.svelte.ts:107`).
  Admission across devices stays ED-4's, by node id. A file is not shared when it is:
  - past a bound;
  - too big;
  - not text, or a blob type (FM1b);
  - under a name Go refuses;
  - opted out.
  Such a file is listed in one information banner of the banner host (K6), which counts this device's view: « N
  fichiers du dossier ne sont pas partagés », with each file and its reason. Only an opted-out or built-in-excluded
  file carries a row mark (`cloud-off`, FD-6); a file left out for a bound, its size, its type or its name carries
  none: that slot belongs to UX1-4 (ED1 K2). A claim a pass makes under the bound whose node lands past ED-13 because
  G grew meanwhile settles as usual; the refused node follows ED-13's existing behaviour (read-only, ED-13's banner),
  and FD-8's banner lists the file under « past a bound » (item 8). A retired file (FD-4) is listed too, and so is a
  node with no free name under her folder rule, under « dans un dossier non synchronisé » (FD-6, round 2 item 2).
- **FD-9 Never over a node.** By FD-1's last clause, discovery never publishes a path that a node in its `G` already
  holds. Her different file keeps the path, under ED-14 for a file never adopted. With a stale `G`, two devices may
  still publish different bytes concurrently. ED-14 resolves that losslessly.
- **FD-10 Join.** A joiner's new folder (`internal/app/join.go:202`) holds only projected, owned files. It discovers
  nothing of them, and it receives every published file through ED-4 to ED-7.
- **FD-11 Privacy statement.** Spec §4.10.1 (`docs/protocol/spec.md:633`) now says: « un fichier caché, exclu
  (« Ne pas synchroniser ») ou mis de côté ne quitte jamais l'appareil tant qu'il garde son chemin ; ouvrir n'ajoute
  rien ». Rules are path rules: an outside rename of an opted-out file, un-hiding a dot-file, or a case-only rename
  makes it discoverable at once; the opt-out toast and preview say « Un renommage hors de l'application laisse la
  règle à l'ancien nom » (item 6). ED-2 keeps its
  meaning: opening still publishes nothing by itself.
- **FD-12 Watcher.** `Listed` also fires on a size or date change of a listed file Go does not own, and when Go stops
  owning a file it leaves on disk (§3.3, item 2). `ErrEventOverflow` and a folder past `MaxWatchedDirs` cause one
  full pass and a log line. They
  never stop the watcher. `MaxWatchedDirs` is a local resource bound in `internal/project`, not a wire bound: no spec
  §16 row; its value is measured at the gate step. The owned-file decisions (WR-1 to WR-4) are unchanged.

## 5. Formal model: extend `docs/protocol/tla/FileDocs.tla`

**As built (2026-12-12), the reference:** `docs/protocol/tla/README.md`, section « FileDocs, block FM1a »: 11
configurations, 28 mutants each with the property that catches it, 13 witnesses. The sketch below is the starting
point the two review rounds changed (`gates/FM1a/REVIEW.md`); where they differ, the README holds.

The model as built, its configurations, mutants, witnesses and state counts, is `docs/protocol/tla/README.md`,
« FileDocs, block FM1a », which is authoritative; the lists below are the draft it started from.

- **New state and actions:**
  - `optout[d]`, a set of paths;
  - `found[d]`, a ghost holding the documents d published by discovery;
  - `Discover(d, q)` for q ∈ {P, P3}. It is enabled when:
    - `CanWrite(d)` holds;
    - q holds her file, not owned;
    - `q ∉ optout[d]`;
    - `opened[d] = {}`;
    - no node of `G[d]` is at q.
    It imports the genesis and sets `stage = "claim"`, then reuses `Claim` and `WriteNode` (:401-433). Unlike `Edit`
    (:372-383), it adds no atom. It is weakly fair.
  - `OptOut(d, q)`, bounded and not fair. `InPlace` (:241) gains `P ∉ optout[d]`. `TakeTheirsLocal` (:572) adds P3
    to `optout[d]`.
  - If modelling discovery at P3 needs the genesis to carry its path, measure the state counts before the freeze.
- **Changed properties:**
  - `OpenSharesNothing` (:630) becomes `∀ f ∈ Published : Edited(f) ∨ f ∈ UNION found`. The name is kept for the
    gate, and `PublishOnOpen` is still caught.
  - `Settled` (:686) gains: no discoverable file is left on a writer.
- **New invariants:**
  - `OptOutNotShared`: an opted-out path is never owned and never published by d.
  - `AsideNotShared`: her atoms moved aside are in no document of another device.
  - `DiscoveredWasHers`: every `found` document was her file, not owned when claimed.
  - `NoAutoHomonym`: a discovery claim never meets a node at its path in `G[d]`.
- **New configurations**, all exhaustive with liveness, and their counts in the README table:
  - `FileDocsDiscover`: the base case, the SHEET-MU case. A holds the file, nobody edits, B and C receive.
  - `FileDocsDiscoverSame`: both devices discover the same bytes.
  - `FileDocsDiscoverHomonym`.
  - `FileDocsDiscoverReader`: C is a reader.
  - `FileDocsDiscoverOptOut`: A opted out; B publishes the same bytes.
  - `FileDocsDiscoverTakeTheirs`.
  - `FileDocsDiscoverPromote`.
- **Mutants** (`mutants/FileDocsMutants.tla`, each caught by the property named):

  | Mutant | Config | Override | Caught by |
  |---|---|---|---|
  | `FileDocsNoDiscover` | Discover | `CanDiscover <- NeverDiscover` (ED1 today) | `Converges` |
  | `FileDocsDiscoverByReader` | DiscoverReader | `CanDiscover <- AnyDiscover` | `ReaderNeverPublishes` |
  | `FileDocsDiscoverIgnoresOptOut` | DiscoverOptOut | `OptOutOK <- AnyOptOut` | `OptOutNotShared` |
  | `FileDocsAdoptOptedOut` | DiscoverOptOut | `InPlace <- InPlaceIgnoresOptOut` | `OptOutNotShared` |
  | `FileDocsDiscoverOwned` | Discover | `DiscoverFree <- OwnedToo` (no `free` claim) | `DiscoveredWasHers` |
  | `FileDocsDiscoverAtNode` | DiscoverHomonym | `NoNodeAt <- AnyNode` | `NoAutoHomonym` |
  | `FileDocsDiscoverAside` | DiscoverTakeTheirs | `LocalMove <- MoveNoOptOut` | `AsideNotShared` |
  | `FileDocsDiscoverDiverged` | DiscoverPromote | `DiscoverFree <- KeptToo` | `ReaderEditNotShared` |
  | `FileDocsDiscoverEditsOptOut` | DiscoverOptOut | `CanWrite <- WriteOptedOut` | `OptOutNotShared` |

  The table's last row holds decision 2 (an opted-out file is read-only).
- **Witnesses:**
  - `FileDocsWitnessDiscovered` (`NoDiscovered`): B gets A's untouched file.
  - `FileDocsWitnessDiscoverBoth` (`NoDiscoverBoth`): one document from two discoveries.
  - `FileDocsWitnessOptOutHomonym` (`NoOptOutHomonym`).

## 6. Tests: cheapest layer first, then the real path

- **Vitest** (`workspace/files.discover.test.ts`, real Repo, `fakeDisk.ts` running Go's `checkTree`; the names are the
  gate's):
  - FM1a-T1 to T12, one or more per FD rule: FM1a-T<n> (or T<n>a, T<n>b…) proves FD-<n> and its title names
    « FD-<n> ». No `.fails`, `.only`, `.skip`, `.todo` or `.skipIf` in their files. Among them:
    - T2: a locked device, and a device whose rights are unknown, publish nothing;
    - T4 (at least five tests): a claim fails, then the retry on `Listed`; a crash between claim and node is resumed;
      back to her file (round 2): a genesis-only document writes nothing, a typed one merges a save made in her editor
      meanwhile and loses neither; keystrokes a crash left are published as a first edit, or go back to her file; when
      that write lands on a file Go owns, Go refreshes its recorded bytes and hash in the same operation (closure check,
      2026-12-12);
    - T5: an open view becomes the bound document with its keystrokes;
    - T6 (at least four tests): opt-out, folder prefix, undo; a folder rule covering every name of a peer's node: no
      file, banner « dans un dossier non synchronisé »;
    - T7: the aside name is opted out;
    - T8: the banner lists every reason at 256 nodes and at 8 Mi;
    - T9: never over a node.
  - FM1a-P1, a property test: three devices over `simnet.ts`, six distinct seeds, each printed on stderr as
    « FM1a-P1: seed <n> ». Random steps: files appear on disks,
    opt-out, edit, sync, join. At every quiescent point it checks:
    - one document per (path, bytes);
    - every discoverable file of a writer is in every device's G;
    - no opted-out byte is on another device.
  - FM1a-B1, the bench: 256 files of 8 KiB discovered, three runs. It measures the time until G is written and Bob's
    disk is complete, and the RSS, and prints « FM1a-B1: median <n> ms, RSS first run +<n> MB, three runs +<n> MB,
    third run +<n> MB ». The gate's limits: median under 40 s (ED1-B1 took 50.5 s for four times the text), RSS at
    most 1 200 MB for the first run and the three, the third run's growth at most a tenth of the first's or 8 MB. It runs
    only with `FM1A_BENCH=1`.
  - `frontend/src/workspace/discover.mutants.toml`, one code mutant per guard that a rule or a model finding names,
    each with the test that must kill it (a control run of the unmutated copy passes first):
    - `locked` (FD-2) → T2; `optout` (FD-6) → T6; `node` (FD-1 condition 9, FD-9) → T9; `free` (FD-4) → T1 or T4;
      `listed` (FD-3, FD-12) → T3; `bound` (FD-8) → T8; `empty` (FD-3's hold) → T3;
    - `keepdoc` (FD-6, FD-4: an opt-out leaves her unpublished document in the repo; model `OptOutKeepsDoc`) → T6;
    - `viewdoc` (FD-6, FD-11: an opted-out file's view is bound to a document and editable; `EditsOptOut`,
      `ViewDocAny`) → T6 or T11;
    - `flush` (FD-4: back to her file without merging the disk first; `FlushOverwrites`) → T4;
    - `recover` (FD-4, FD-5: keystrokes a crash left never taken up; `NoRecover`) → T4 or T5;
    - `rebind` (FD-5: an open unpublished view does not become the published document, its keystrokes dropped) → T5.
- **Go:**
  - `TestClaimTextFreeRefusesOwned` (with a concurrent `WriteProjectionAt`, `-race`), `TestClaimTextRefusesOptedOut`
    (the opt-out checked under `p.mu`, for a discovery and for a first edit);
  - `TestOptOutPersists`, `TestSetAsideOptsOut`, `TestSwapWaitsForClaim` (round 2: « Prendre la leur » refused while
    the claim is in flight), `TestRetireUnwrittenKeepsFile` (round 2: a claim whose node was never written ends retired,
    the file kept), `TestFlushHashCheckRetries` (round 2: a save between the read and the write makes Go read and merge
    again);
  - `TestWatchReportsListing`, `TestWatchSubscribesNewFolder`, `TestWatchOverflowRelists` (the overflow is injected
    through `watchHooks`), `TestWatchPastMaxWatchedDirsRelists` (past `MaxWatchedDirs`, one full pass and a log line,
    the watcher keeps running);
  - `FuzzDecodeSetOptOut`, plus a vector for the `Listed` frame (`TestListedFrameVector`);
  - the owned record (items 4 and 5): a vector of its encoding with `claimedDoc` and the « node written » mark
    (`owned.json`, `TestOwnedRecordVectors`), a fuzz case `FuzzDecodeOwnedRecord`, and
    `TestClaimedDocSurvivesProjection` (a projection and an acknowledged outside edit between the claim and
    `SettleClaim` leave `claimedDoc` intact);
  - `TestApplyTreeAvoidsOptOut` (a covered path, its file absent, gets the suffixed name), `TestApplyTreeNoFreeName`
    (round 2: a folder rule covers the name and its suffixes, nothing is written), `TestExcludedFolds` and the
    `optout.json` vectors (`TestOptOutVectors`: separators, case, prefixes, IG-4's built-ins), `TestListedOnMetadata`,
    `TestRetiredNotReclaimed`;
  - `internal/project/fm1a.mutants.toml`, each mutant with the test that must kill it: `F1` the free claim accepts an
    owned path → `TestClaimTextFreeRefusesOwned`; `O1` ClaimText skips the opt-out (`ClaimIgnoresOptOut`) →
    `TestClaimTextRefusesOptedOut`; `T1` the tree ignores the opt-out (`TreeIgnoresOptOut`) →
    `TestApplyTreeAvoidsOptOut`; `N1` the tree takes a covered suffixed name (`FolderSuffixed`) →
    `TestApplyTreeNoFreeName`; `R1` no `RetiredOK` (`ClaimIgnoresRetired`) → `TestRetiredNotReclaimed`; `U1` an
    unwritten claim released (`ReleaseUnwritten`) → `TestRetireUnwrittenKeepsFile`; `S1` no `SwapSettled`
    (`SwapInFlight`, FD-7) → `TestSwapWaitsForClaim`; `A1` no `AsideRule` (`AsideNoOptOut`, FD-7) →
    `TestSetAsideOptsOut`; `W1` the overflow stops the watcher → `TestWatchOverflowRelists`; `D1` past `MaxWatchedDirs`
    the watcher stops → `TestWatchPastMaxWatchedDirsRelists`.
- **e2e** (two real instances joined by invitation; entry through `[data-path=…]` rows; no `__inkwell` hook):
  - SHEET-MU-01 and SHEET-MU-01b, unchanged (`sheet.spec.ts`, `sheetHelpers.ts` and `wc1_native_test.go` equal to the
    merge base), each run alone in its own run (`--grep`, one worker) on Chromium and on WebKit (`e2e:webkit`). The
    native walk too (`scripts/wc1-webkit.sh --native-only`: `PROGRESS.md:52`).
  - No `setTimeout`, `waitForTimeout` or `node:timers/promises` in what the block writes under `frontend/e2e`
    (`fm1a.spec.ts`, new helpers, added lines).
  - `frontend/e2e/fm1a.spec.ts`:
    - **FM1a-E2E-1 « Bob joins and gets an untouched chapter.typ ».** Alice's folder holds `chapter.typ` before the
      start, and nobody opens it. Bob joins. His row shows, his disk equals `Encode(text)` with his EOL, a click opens
      it editable, and Alice's later edit reaches him.
    - **FM1a-E2E-2.** `main.typ` includes `chapter.typ`, which nobody touched. Bob's preview compiles without
      « introuvable » (UX-1-1, UX-4-1): « Synchronisé », then the preview shown, then « introuvable » asserted absent.
    - **FM1a-E2E-3.** A file Alice creates while Bob is connected appears in Bob's list.
    - **FM1a-E2E-4.** Alice opts out folder `private/`, then writes `private/a.md`, then the sentinel `public.md`.
      Once `public.md` is at Bob's and both show « Synchronisé », `private/a.md` is absent from Bob's list and disk.
      This is asserted on order, not on a wait: the gate checks that order in the test's text. Alice then opens
      `private/a.md` from its row: the view is read-only and offers « Resynchroniser » (FD-6, FD-11).
    - **FM1a-E2E-5.** A reader's own new file is never shared: the reader's file, then a writer's sentinel, then the
      sentinel at the reader's, then « Synchronisé », then the absence on the writer's list and disk.
    - **FM1a-E2E-6 (crash, FD-4).** Alice's folder holds many files nobody opened. Her instance is killed (SIGKILL)
      while the discovery pass runs (Bob shows fewer rows than files just before), then restarted on the same
      profile. Afterwards every file reaches Bob exactly once: one row per file, no suffixed duplicate, his disk equal
      to hers. No timing-precise interleaving and no `__inkwell`
      hook: the kill lands somewhere in the pass, and every place must end the same way.

## 7. Gate sketch (`gates/FM1a.toml`; every cap measured on main before the freeze)

As written (2026-12-12): two gates, `gates/FM1a.toml` (logic) and `gates/FM1a-e2e.toml` (the real path), split by
rule G-1; the gates, not this sketch, are the reference.

- `lint`: `./scripts/heavy.sh --timeout -k 10 60 mise run lint`. `pregate`: `timeout -k 10 90 mise run pregate`.
- `formal`: `INKWELL_FORMAL_NO_CACHE=1 INKWELL_TLA_ONLY='^FileDocs' ./scripts/heavy.sh ./scripts/tla-check.sh`, then
  a Python check, as in `gates/ED1t.toml:48-83`. It covers:
  - the 10 ED1 sound configurations and the 7 new ones;
  - the 19 ED1 mutants and FM1a's, each with « violation detected (property) » (the README lists them);
  - the witnesses.
- `vitest`: `./scripts/heavy.sh … vitest run src/workspace src/store src/net -t 'FM1a-|ED1'`, plus the check that
  each named title passed.
- `code-mutants` (`discover.mutants.toml`), and `go` (`go test -race` over the owner packages,
  `scripts/gate_pkgs.py --owners`: `internal/project` and the store server package). `go-mutants`.
- `e2e`:
  - a static path check: no `__inkwell` in `fm1a.spec.ts`, and each test clicks its row;
  - `mise run e2e:build`;
  - a Chromium run of `fm1a.spec.ts`;
  - then a separate `--grep "SHEET-MU-01"` run of `sheet.spec.ts`, alone.
- `e2e-webkit`: `mise run e2e:webkit -- fm1a.spec.ts --retries=0`, and SHEET-MU-01 alone.
- `native-walk`: `scripts/wc1-webkit.sh --native-only` must show SHEET-MU-01b green.
- `netsim`: scenario 8, editor, the strict seeds of `gates/ED1t.toml:406`.
- `bench`: FM1a-B1 within the caps fixed at the freeze.
- `spec`, which checks four things:
  - ADR 0050 exists;
  - §4.10.1 carries FD-11's sentence and names FD-1 to FD-12;
  - the README « FileDocs » table has the new rows;
  - `MaxWatchedDirs` is in `internal/project` with its measured value (no §16 row, FD-12).
- `fe-check`, `inventory`, `simplify-report`.
- **Red on main for the right reason:** SHEET-MU-01 run alone fails, and the named tests and mutants are absent.

## 8. Steps

1. Spec: ADR 0050, « Files found in the folder are shared by default, opt-out per device ». It amends ADR 0047's
   consequences and spec §4.10.1, privacy included. Add the FD rules to the spec and `CHANGES.md`.
2. Model: the §5 extension. Measure the state counts, kill the mutants, check the witnesses, and fill the README rows.
3. Cross-family review of 1 and 2. Codex is out until 2027-01-06, so use agy or free models (`codex-routing`). Loop
   until accepted.
4. Freeze `gates/FM1a.toml` after measuring the caps on main, and `MaxWatchedDirs`. Record the red run in the freeze,
   without its `gates/FM1a.json`.
5. Go: opt-out store, `ClaimText` `free`, `SetAside` opt-out, watcher (`Listed`, new folders, overflow), store ops,
   vectors, fuzzing.
6. TS:
   - `discover.ts`;
   - the one publication path (refactor `#publish`);
   - the triggers;
   - the not-shared banner;
   - the opt-out command on the shown file (`workspace.file`, K1).
7. e2e tests, the bench, and a smoke run of SHEET-MU-01 alone (5 to 10 minutes) before the full gate.
8. Gate. Then the Codex-or-agy review plus an Opus review, `/simplify`, and the merge.

## 9. Risks

- **A stray private file is shared at once.** This is the price of the synced-folder model. It is mitigated by hidden
  files, folder opt-outs set in advance and the « not shared » banner. Open question 1.
- **Watch limits.** inotify's default watch limit scales with RAM, in [8192, 1048576], since commit `92890123749b`
  (Linux 5.11, inferred from the 5.10-stable backport). macOS and Windows have no recursive watch through fsnotify.
  `MaxWatchedDirs` and the full pass bound both cases.
- **Startup load.** Up to 256 genesis builds and claims in one pass. Mitigation: idle-time scheduling (OP1
  `afterPaintIdle`), one `G` change per pass, and B1's caps.
- **Stale `G` after offline work.** Different bytes at one path become homonyms (ED-14). This is lossless, but it
  brings banners.
- **Extensions differ per device.** A blob type on one device and text on another: the text node is still admitted
  everywhere (ED-4). FM1b decides the byte case.

## 10. Decisions (2026-12-12)

The opt-out is the personal layer of the existing « non synchronisé » rule (architecture spec §6.9, IG-1 to IG-6;
design spec §4.42). Reasons and alternatives: `docs/autonomous-decisions.md`, rows FM1a.

1. **Default** (the user's choice, `docs/design/decisions-utilisatrice.md`): shared at discovery.
2. **A file not yet shared, opted out:** never imported, never overwritten (IG-5); read from the disk, read-only, with
   no document behind it, and « Resynchroniser ».
3. **A file already shared:** the opt-out is refused with IG-5's text; the trash is the only removal. ED-17's
   « stop following » is not used; removal for everyone stays FM1c.
4. **Wording and place:** « Ne pas synchroniser » / « Resynchroniser », `cloud-off` mark, the file or folder context
   menu in Fichiers (§4.42). The rules screen and the « Pour tout le projet » choice come with AD-90 and PD-1.
5. **Built-in exclusions:** IG-4's defaults, declared output folders included; the listed ones are shown with the
   `cloud-off` mark, never hidden. Dot-files stay excluded by `List`: neither shown nor shared, as today; showing them
   moves to AD-90 (corrected 2026-12-12, integrator's resolution 6).
6. **Rule format:** gitignore lines; FM1a writes only anchored, escaped rules and IG-4's name globs, and Go matches
   only those shapes (`internal/project/optout.go`, 2026-12-12: go-git is not yet a dependency, and a full gitignore
   engine for three shapes is not needed). Full gitignore matching by go-git (IG-3), pattern editing and the
   `git check-ignore` conformance set come with AD-90; the swap is isolated to `compileLines` and `excluded`.
7. **Budget:** no reserve; discovery publishes in path order up to the budget, and the banner counts what is left out.
8. **Review round 1** (blind Opus and Gemini, integrator's decisions, `docs/autonomous-decisions.md`): the opt-out
   waits, then empties the repo (items 1, G2); `Listed` on metadata (2); `ApplyTree` avoids covered paths (3); a
   durable `claimedDoc` (4); the write-ahead mark, retired paths (5); rules matched by `CollisionKey` after `/`
   (6, G1); one predicate `excluded` (7); a claim past ED-13 settles (8); model fidelity (9); « Resynchroniser »
   steps (G3); removed nodes never rediscovered, changed bytes a new file (G4); `SetAside` on unowned files (G5).

## 11. Implementation notes (2026-12-13)

- Gate overrides (`gates/guard-overrides.json`): the bench FM1a-B1 and the inotify measurement run only with `FM1A_BENCH=1`; `watch.go`'s debounce timer is only realigned beside the new `listTimer`; `scripts/gate_pkgs_rule_test.py` now clears the inherited `INKWELL_` variables like the other gate tests (inside FM1ar2's `test-py` it inherited `INKWELL_GATE_PARENT` and its `gate.run()` calls became deferrals), and `scripts/gate_nested_test.py` checks that every test calling `gate.run()` does so (`gates/FM1a/SIMPLIFY.md`).

## Appendix A: what exists today, by layer

| Layer | Today | Evidence |
|---|---|---|
| Publication trigger | first change only | `files.svelte.ts:637-652, 689-705` |
| Claim | `ClaimText` records without checking ownership | `internal/project/tree.go:461-495` |
| Node write | one `G` change per node, idempotent per id | `store/fileIndex.ts:282-321` |
| Listing | names and sizes, no ownership flag | `internal/project/files.go:39-121`; `workspace.svelte.ts:1092` |
| Watcher | owned files only; stops on any error | `internal/project/watch.go:26-27, 75-79, 156-190` |
| Homonyms, adoption | ED-14 and ED-15 for a file never adopted | `files.svelte.ts:931-1000` |

## Appendix B: sources

- Syncthing, « Understanding Synchronization » (watcher plus hourly rescans, conflict copies):
  https://docs.syncthing.net/users/syncing.html
- Syncthing ignore patterns (`.stignore` is not synced): https://man.archlinux.org/man/syncthing-stignore.5.en.txt
- Syncthing forum, « Ignore patterns are not shared between devices »:
  https://forum.syncthing.net/t/ignore-patterns-are-not-shared-between-devices/20000
- Dropbox, ignored files (a per-device attribute; un-ignoring merges or makes a conflicted copy):
  https://help.dropbox.com/sync/ignored-files
- Dropbox, files that do not sync: https://help.dropbox.com/sync/files-not-syncing
- inotify default limits: https://lkml.org/lkml/2020/11/9/242 and
  https://lists.linaro.org/archives/list/linux-stable-mirror@lists.linaro.org/message/3OHWVTFFJDT2JEXSJVT4LCYQNF4J7HZ7
- fsnotify v1.10.1 `ErrEventOverflow` (`fsnotify.go:262-270`, module cache).

**Follow-up E2E4b (2026-12-14).** With a first join now receiving `sheet.csv`, the SHEET-MU group shares one pair per
worker and SHEET-MU-02 is split into one scenario per test (02a to 02g), with no timeout raised. The 15 s convergence
poll moves unchanged into a shared helper. Decision and proof: `docs/plans/2026-12-12-e2e4-shard-margin.md`, section
« E2E4b », and `gates/E2E4b.toml`.
