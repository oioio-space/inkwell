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
claims through `ClaimText` with `free = true`. Go then refuses, under `p.mu`, a path it already owns. This makes the
check atomic with projection writes, which record ownership under the same lock (`internal/project/project.go:498-532`).
Without it, a projected file read before its record would be published again under a second genesis: one document
shown twice.

**3.3 Go reports listing changes, never content.**
- `Watch` also subscribes to every listed folder, bounded by `MaxWatchedDirs` (measured at the spec step). It pushes a
  `Listed` frame, debounced like `watchDebounce` (200 ms), when a listed name appears, goes or is renamed.
- WR-4 stays true: only owned files are read by the watcher.
- A new folder is subscribed when its `Create` event arrives.
- Overflow and folders past the bound trigger one full listing pass, and the log records it.
- Syncthing likewise pairs a watcher with full rescans, because watchers miss events.

**3.4 Layout.**
- **Go:**
  - `internal/project/optout.go` (new, the `owned.go` store pattern): the per-device opt-out set, by path or folder
    prefix.
  - `files.go`: `List` entries gain `Owned` and `OptOut`.
  - `tree.go`: `ClaimText(…, free)`. `SetAside` opts out the aside name in the same operation.
  - `watch.go`: `onListed`, overflow handling.
  - The store stream gets the ops `SetOptOut` and `Listed`, with vectors and fuzzing, like `FuzzClaimText`.
  - `cmd/inkwell/main.go:257` wires `onListed` to the store server.
- **TS:**
  - `workspace/discover.ts` (new, pure): `discoverable(listing, placed, opts) → { publish, notShared }`.
  - `files.svelte.ts`: `discover()`, one queued job per pass (`#enqueue`, :367). It writes all of a pass's nodes in one
    `G` change: one sync message and one reconcile on each peer (MF2). The claims of the pass still come first.
  - `GoStorageAdapter.ts`: `onListed`, `setOptOut`, the `free` flag.
  - `workspace.svelte.ts`: a pass when `FileDocs.ready` resolves, on `Listed`, on unlock, and after an opt-out is
    lifted.

## 4. Rules

- **FD-1 Discoverable.** A path is discoverable on device d when all of these hold:
  - `Project.List` lists it: not hidden, not `.inkwell/`, not `*.tmp`, depth ≤ 64, a regular file in the root
    (`internal/project/files.go:39-121`);
  - Go does not own it;
  - it is not the entry (`entryPath()`);
  - it is not opted out on d;
  - its name passes Go's rules (`store/names.ts` `pathRefusal`, the same vectors);
  - its registry type is not `storage: "blob"` (`extensions/registry.ts:583, 728`);
  - Go decodes it as text (ADR 0027 rule 6, `project/text.go:146`);
  - it is at most `MAX_EDITABLE_CHARS` (2 Mi, `store/limits.ts:23`);
  - its case-folded path is the plain path of no text node in d's `G`, whether admitted, over the bound or refused
    (`materialize`).
- **FD-2 Who.** Every device that may write: `!locked()`. A device never discovers while it is a reader, suspended,
  removed, sealed or leaving, or while its rights are unknown (`workspace/readOnly.ts:53-61`, ED-11). No device is
  elected: ED-1 makes concurrent discovery idempotent.
- **FD-3 When.** Events only, never a timer:
  - one pass when G has been read once (`FileDocs.ready`, :280) and the rights are known;
  - one pass per `Listed` push, per unlock, and per opt-out lifted.
  - A newly created empty file is held one more debounce, as WR-2 does: editors truncate, then write. An empty file
    present at the start pass is published at once (SHEET-MU's `sheet.csv`).
  - Passes run one at a time in FileDocs' queue.
- **FD-4 Order.** As ED-3:
  - the claim (`ClaimText`, `free`) succeeds;
  - then the node is written;
  - then the document is attested.
  A claim that fails publishes nothing and imports nothing into the repo, so no orphan copy is left (OP1). The next
  `Listed` event, caused by that very edit, retries. A path that Go owns with a genesis sync point, and that no node
  of G names, is a claim left by a crash between steps 1 and 2. The next pass writes its node.
  Unverified: whether ED1 already resumes this case. Check it at the spec step.
- **FD-5 One state per document.** An open, unpublished view (`#opened` or `#pending`) of a file that discovery
  publishes becomes the bound document by the K9 path: `#reconcile` :783 and `#make` :626. Keystrokes typed before
  that are kept (K9b).
- **FD-6 Opt-out, per device.**
  - « Ne pas synchroniser » is stored by Go on this device only. It is never sent, and peers learn nothing, as with
    Syncthing's `.stignore` and Dropbox's `com.dropbox.ignored` attribute.
  - **On a file not yet published:** it is never discovered and never adopted in place. `InPlace` excludes it, so a
    peer's node with the same bytes is suffixed, with the ED-14 banner. Its view opens read-only, and the banner offers
    « Resynchroniser » (decision 2).
  - **On a published file:** refused (IG-5): the screen says « Ce fichier est déjà partagé ; ses nouvelles
    modifications continueront de se synchroniser »; the trash is the only removal (removal for everyone is FM1c).
  - **A folder prefix** covers files created later. This is how a person keeps a file private before it exists.
  - **Undo:** « Resynchroniser » clears the rule.
    - The file is then found by the next pass and imported as a new file (IG-5), which the toast says.
- **FD-7 Set aside means opted out.** `SetAside` (ED-14) opts out the aside name in the same Go operation, so
  « nothing of hers is shared » stays true after « Garder la version du projet ».
- **FD-8 Bounds, explicit.** Discovery publishes in `List` order (natural order, folders first) until ED-13 is
  reached: 256 text nodes (`net/admission.ts:238`) or 8 Mi loaded characters (`files.svelte.ts:107`). A file is not
  shared when it is:
  - past a bound;
  - too big;
  - not text, or a blob type (FM1b);
  - under a name Go refuses;
  - opted out.
  Such a file is listed in one information banner of the banner host (K6): « N fichiers du dossier ne sont pas
  partagés », with each file and its reason. No row mark: that slot belongs to UX1-4 (ED1 K2).
- **FD-9 Never over a node.** By FD-1's last clause, discovery never publishes a path that a node in its `G` already
  holds. Her different file keeps the path, under ED-14 for a file never adopted. With a stale `G`, two devices may
  still publish different bytes concurrently. ED-14 resolves that losslessly.
- **FD-10 Join.** A joiner's new folder (`internal/app/join.go:202`) holds only projected, owned files. It discovers
  nothing of them, and it receives every published file through ED-4 to ED-7.
- **FD-11 Privacy statement.** Spec §4.10.1 (`docs/protocol/spec.md:633`) now says: « un fichier caché, exclu
  (« Ne pas synchroniser ») ou mis de côté ne quitte jamais l'appareil ; ouvrir n'ajoute rien ». ED-2 keeps its
  meaning: opening still publishes nothing by itself.
- **FD-12 Watcher.** `ErrEventOverflow` and a folder past `MaxWatchedDirs` cause one full pass and a log line. They
  never stop the watcher. The owned-file decisions (WR-1 to WR-4) are unchanged.

## 5. Formal model: extend `docs/protocol/tla/FileDocs.tla`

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
  - FM1a-T1 to T12, one or more per FD rule. Among them:
    - T2: a locked device, and a device whose rights are unknown, publish nothing;
    - T4: a claim fails, then the retry on `Listed`; a crash between claim and node is resumed;
    - T5: an open view becomes the bound document with its keystrokes;
    - T6: opt-out, folder prefix, undo;
    - T7: the aside name is opted out;
    - T8: the banner lists every reason at 256 nodes and at 8 Mi;
    - T9: never over a node.
  - FM1a-P1, a property test: three devices over `simnet.ts`, six printed seeds. Random steps: files appear on disks,
    opt-out, edit, sync, join. At every quiescent point it checks:
    - one document per (path, bytes);
    - every discoverable file of a writer is in every device's G;
    - no opted-out byte is on another device.
  - FM1a-B1, the bench: 256 files of 8 KiB discovered. It measures the time until G is written and Bob's disk is
    complete, and the RSS. It runs only with `FM1A_BENCH=1`.
  - `discover.mutants.toml`: one code mutant per FD guard (locked, opt-out, node path, `free`, `Listed` pass, bound,
    empty hold).
- **Go:**
  - `TestClaimTextFreeRefusesOwned` (with a concurrent `WriteProjectionAt`, `-race`);
  - `TestOptOutPersists`, `TestSetAsideOptsOut`;
  - `TestWatchReportsListing`, `TestWatchSubscribesNewFolder`, `TestWatchOverflowRelists` (the overflow is injected
    through `watchHooks`);
  - `FuzzDecodeSetOptOut`, plus a vector for the `Listed` frame;
  - go-mutants on the `free` check and the overflow branch.
- **e2e** (two real instances joined by invitation; entry through `[data-path=…]` rows; no `__inkwell` hook):
  - SHEET-MU-01 and SHEET-MU-01b, unchanged, run alone (`--grep`, one worker) on Chromium and on WebKit
    (`e2e:webkit`). The native walk too (`scripts/wc1-webkit.sh --native-only`: `PROGRESS.md:52`).
  - `frontend/e2e/fm1a.spec.ts`:
    - **FM1a-E2E-1 « Bob joins and gets an untouched chapter.typ ».** Alice's folder holds `chapter.typ` before the
      start, and nobody opens it. Bob joins. His row shows, his disk equals `Encode(text)` with his EOL, a click opens
      it editable, and Alice's later edit reaches him.
    - **FM1a-E2E-2.** `main.typ` includes `chapter.typ`, which nobody touched. Bob's preview compiles without
      « introuvable » (UX-1-1, UX-4-1).
    - **FM1a-E2E-3.** A file Alice creates while Bob is connected appears in Bob's list.
    - **FM1a-E2E-4.** Alice opts out folder `private/`, then writes `private/a.md`, then the sentinel `public.md`.
      Once `public.md` is at Bob's and both show « Synchronisé », `private/a.md` is absent from Bob's list and disk.
      This is asserted on order, not on a wait.
    - **FM1a-E2E-5.** A reader's own new file is never shared.

## 7. Gate sketch (`gates/FM1a.toml`; every cap measured on main before the freeze)

- `lint`: `./scripts/heavy.sh --timeout -k 10 60 mise run lint`. `pregate`: `timeout -k 10 90 mise run pregate`.
- `formal`: `INKWELL_FORMAL_NO_CACHE=1 INKWELL_TLA_ONLY='^FileDocs' ./scripts/heavy.sh ./scripts/tla-check.sh`, then
  a Python check, as in `gates/ED1t.toml:48-83`. It covers:
  - the 10 ED1 sound configurations and the 7 new ones;
  - the 19 ED1 mutants and the 9 new ones, each with « violation detected (property) »;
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
  - the §16 row and `protocol/testdata/limits.json` gain `MaxWatchedDirs`, in the same commit.
- `fe-check`, `inventory`, `simplify-report`.
- **Red on main for the right reason:** SHEET-MU-01 run alone fails, and the named tests and mutants are absent.

## 8. Steps

1. Spec: ADR 0050, « Files found in the folder are shared by default, opt-out per device ». It amends ADR 0047's
   consequences and spec §4.10.1, privacy included. Add the FD rules to the spec and `CHANGES.md`.
2. Model: the §5 extension. Measure the state counts, kill the mutants, check the witnesses, and fill the README rows.
3. Cross-family review of 1 and 2. Codex is out until 2027-01-06, so use agy or free models (`codex-routing`). Loop
   until accepted.
4. Freeze `gates/FM1a.toml` after measuring the caps on main. Record the red run in the freeze, without its
   `gates/FM1a.json`.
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
2. **A file not yet shared, opted out:** never imported, never overwritten (IG-5); read-only, with « Resynchroniser ».
3. **A file already shared:** the opt-out is refused with IG-5's text; the trash is the only removal. ED-17's
   « stop following » is not used; removal for everyone stays FM1c.
4. **Wording and place:** « Ne pas synchroniser » / « Resynchroniser », `cloud-off` mark, the file or folder context
   menu in Fichiers (§4.42). The rules screen and the « Pour tout le projet » choice come with AD-90 and PD-1.
5. **Built-in exclusions:** IG-4's defaults plus dot-files, shown with the same mark, never hidden.
6. **Rule format:** gitignore lines, matched by go-git (IG-3); FM1a writes only anchored, escaped rules; pattern
   editing and the `git check-ignore` conformance set come with AD-90.
7. **Budget:** no reserve; discovery publishes in path order up to the budget, and the banner counts what is left out.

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
