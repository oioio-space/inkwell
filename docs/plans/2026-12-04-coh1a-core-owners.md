# COH1a: Go core and shared rules, one owner each (2026-12-04)

Draft for the integrator (`architect`, Opus). Block line: `PROGRESS.md` « COH1a ». Base: `main` at `04ed8c7`; every site
below re-read there. Tier: **standard**, **complete** for the slices that decide on peer bytes (a4, a5, a6, a7).
Inputs: `docs/architecture/coherence.md` §7, inventories `docs/architecture/reviews/2026-12-03-coh1-{go,webview,ui-planned}.md`,
rule 6 of `docs/engineering-principles.md` §0, `gates/ED1/SIMPLIFY.md` « K ». **Already done by ED1, not redone:** one
suffix shape `project.SuffixedName`/`SuffixedFolderName` (K7, used by `makeFolder`, `freeJoinName`, `installJoin`,
`SetAside`; TS `suffixedName`), one TS id parser `documentIdOf` (K5), `readOnlyReason` and `sealed` in `locked` (K8).

## 1. Place on the map (owner after COH1a; second owners today)

| Concept | Owner after COH1a | Second owners / duplicates today (`main`) | Slice |
|---|---|---|---|
| « Mine » (my actors) | `store/visit.ts` `mineOf(doc)`: one set, compared by `authorActor` | rebuilt at `history/log.ts:247`, `history/people.ts:52`, `:102`; raw compare in `workspace/files.svelte.ts:1072` (`#isMine`) fed by `workspace.svelte.ts:1020` | a1 |
| Admission (words) | connection = `protocol/admit` + `p2p/admission.go`; message = `net/admission.ts`; file = ADR 0047 (`net/fileAdmission`); membership = `app.Membership` | `app.Admission` (`internal/app/wiring.go:40`, `node.go:214`) is a membership policy under the same word | a2 |
| Atomic write | `store.Write` (one implementation; `WriteAtomic[From]` wrap it) | `identity.install` + `syncDir` (`identity/device.go:123`, `:151`, verbatim `store.SyncDir`), `app.writeFileAtomic` (`app/preview.go:958`, no fsync), `project.writeSnapshotObject` (`project/snapshot.go:214`), sidecar extract (`sidecar/store.go:199-248`), `sidecar/fetch/fetch.go:251,333` | a3 |
| Name and path | `project.ValidateName/ValidatePath` + one `project.FolderName(title, fallback)`; TS `store/names.ts` (shared vectors) | `folderName` (`project/project.go:680`, can return `CON`, 320 B) vs `joinFolderName` (`app/join.go:141`); suffix caps 1000 (`project.go:53`) vs 99 (`join.go:50`, `tree.go:499`); `maxListDepth` 64 (`project/files.go:26`) vs `MaxDepth` 32 (`names.go:24`); `.inkwell` at `project.go:49`, `launch/launch.go:35`; `.typstdeps` at `snapshot.go:65`, `typst/engine.go:413`, `language/language.go:360`; TS presence rule `validFilePath` (`net/admission.ts:38`, used `App.svelte:277`) refuses NFD that Go accepts | a4 |
| Roles | `protocol/trust`: `Role.String`, new `ParseRole`, new `List.IsMember`; TS `RoleName` (`packages/protocol/src/envelope.ts:191`) + one `activeMember` in `ui/people/roster.ts` | `app.roleName` (`people.go:58`), `roleLevel` (`:107`), `parseRole` (`session.go:103`); `Role(k) > 0` at `wiring.go:59`, `join.go:498`, `invite/flow.go:438,565,812`; TS `Role` (`roster.ts:3`), literal list `PeopleDialog.svelte:146`, `simnet.ts:25` (no admin); suspended test at `WailsNetworkAdapter.ts:413,425`, `workspace.svelte.ts:1198,1249`, `roster.ts:52` | a5 |
| Limits | `protocol/limits.go` + `protocol/testdata/limits.json` (§16), TS **generated** `packages/protocol/src/limits.gen.ts` | TS: `admission.ts:15,17,228`, `store/tree.ts:22,24,25`, `store/names.ts:10,12,14`, `store/protocol.ts:124,125`, `envelope.ts:58-64`, `coverage.ts:19-20`; Go: `bridge/protocol.go:86` (`maxWire`), `snapshot.go:20`, `app/attest.go:27` | a6 |
| Document URL | `protocol.ParseDocumentURL` (+ vectors run by Go and TS) | 512 `trust/op.go:30` (codec field, kept), 128 + own alphabet `app/projects.go:11,86` (used `takeover.go:78`, `join.go:168,489`), 255 `bridge/tree.go:32`, 255 TS `store/tree.ts:25`, re-parse `project.go:359` | a7 |
| Outside edit | Go `project.Watch` over owned ∪ **followed** files, pushed as `StatusExternal` | 2 s poll `workspace.svelte.ts:111,349,437,451` + `Project.Version` (`files.go:127`) + HEAD route (`app/image.go:70-80`) | a8 |
| Text of a file | store stream read (one status vocabulary) | HTTP `/project-text` (`image.go:86`; `workspace.svelte.ts:400,1185`; readers `problems.svelte.ts:127`, Insert menu via `App.svelte:700`) beside `readProjection` (`GoStorageAdapter.ts:208`) | a9 |

## 2. Blast radius (grep at `04ed8c7`) and planned blocks

| Slice | Go | TS | Screens | Tests to keep green | Planned blocks on this owner |
|---|---|---|---|---|---|
| a1 | — | `store/visit.ts`, `history/{log,people,analysis}.ts`, `ui/history/history.svelte.ts`, `workspace/{workspace,files}.svelte.ts` | history margin, sessions, « ajouté par » | vitest `src/history src/ui/history src/workspace`; e2e history, ed1, save, sheet, ex0b1, ex0c2, ux/{lup,UX-X04b,w58a} | W65, RV1 (others' edits), **M02** (a person's other devices join « mine » only through the signed device group, ADR 0017) |
| a2 | `app/{wiring,node}.go` + 5 `_test.go` | — | none | `go test ./internal/app` | AD1, HS1, DROP1, PEO1 use the four words |
| a3 | `store`, `identity`, `app/preview.go`, `project/snapshot.go`, `sidecar`, `sidecar/fetch` | — | export PDF, first start, compile | Go of the six packages; e2e preview, save, shell | FM1 (received blobs, trash = no-replace move), RP1-report file, WC1 (unchanged path) |
| a4 | `project/{names,project,files,snapshot}.go`, `app/join.go`, `launch`, `typst`, `language` | `net/admission.ts`, `App.svelte` | new project, join confirm/waiting, sidebar depth, presence of files | `join_test.go`, `boundaries_extra_test.go`, `names_test.go`; e2e join, project-change, foreign-project, files, ed1, remote-caret, openWith, ex0c1, ux/{pc1b2,w58a,oi}; netsim 1 | FM1 (rename and restore pick names with `ValidateName` + `SuffixedName` + one `MaxSuffix`), IV1 (join folder) |
| a5 | `protocol/trust`, `app/{people,session,wiring,join}.go`, `invite/flow.go` | `roster.ts`, `PeopleDialog.svelte`, `WailsNetworkAdapter.ts`, `workspace.svelte.ts`, `simnet.ts` | people dialog, access banner, invite controls, present pilot | `invites_test.go`, `enforce_test.go`, invite tests; vitest `src/net src/ui/people src/workspace`; e2e people, i18n1b, foreign-project, project-change, ed1, ux/{l2,s7}; netsim 1 | **PEO1** (« Retirer » parses the role once), **LK1** (suspension: one `activeMember`), UX1-6, COH1b (role words) |
| a6 | `protocol` (+ §16 rows, D3), `bridge`, `project`, `app` | `packages/protocol`, `net/{admission,coverage}.ts`, `store/{tree,names,protocol}.ts` | none (values unchanged) | `protocol/limits_test.go`, protocol conformance (Go, TS); vitest `src/net src/store packages/protocol`; e2e collab, join, ed1 | **AD1** (one decoder aligned on Go), **HS1** (bounds asserted from the table), FM1 (node and blob bounds), NA1 |
| a7 | `protocol` (new file + vectors), `app/{projects,takeover,join}.go`, `bridge/tree.go`, `project.go` | `net/scope.ts`, `store/tree.ts` | open, take over, join, file tree | `root_test.go`, `bounds_test.go`, `limits_extra_test.go`, join tests; vitest `scope`, `tree`, `files*`; e2e join, project-change, foreign-project, persistence, ed1, files; netsim 1 | VR3/VAR1 (variant URLs), FM1 (tree entries), AD1, IV1 (Welcome root) |
| a8 | `project/watch.go`, `files.go`, `bridge/storestream.go`, `app/image.go`, `cmd/inkwell/main.go` | `workspace.svelte.ts`, `store/{GoStorageAdapter,protocol,fakeStore}.ts` | an open file not yet shared, deleted-file toast | `watch_test.go`, `image_test.go`, storestream tests; vitest `src/workspace src/store`; e2e files (L2 edited then deleted, `files.spec.ts:57`), ed1 (E2E-3, K2e, K3e, E2E-5), sheet (CSV-14), save (deleted banner) | **FW1** (same watcher, first), **FM1** (« found in the folder » = a listing event of the same watcher), NAV1 (tabs: several follows) |
| a9 | `bridge/storestream.go`, `app/image.go` (`/project-image` only) | `workspace.svelte.ts`, `GoStorageAdapter.ts`, `language/problems.svelte.ts` | open any file, Insert menu, Problems | vitest `src/workspace src/store src/language src/ui/command`; e2e files, openWith, ex0c1, ex0c2, ex0c3, problems, preview, sheet (SHEET-BIG), ed1 | FM1 (binaries read the same way), RP1 (large-file banner tests) |

TY1 (`amSync` write deadline) touches no owner of COH1a.

## 3. Slices (each merges alone; smallest first; one worktree each)

Every gate has: `lint`, `pregate`, the touched packages' Go tests with `-race`, and a **`map` criterion** (a source scan
in the shape of `gates/ED1t.toml` « map ») that lists the duplicates of §1 for its concept: red today, green once the
owner is the only site. Webview slices add the **full `fe:check`** and every e2e spec of §2 on **Chromium and WebKit**
(`e2e`, `e2e:webkit -- <specs>`). Slices that touch the join or sync add `e2e:netsim` with `NETSIM_SCENARIOS=1`.
Complete slices add: vectors in `protocol/vectors` (Go runner and `conformance.test.ts`), a fuzz target ≥ 60 s, Go or
code mutants of each new rule killed, and the cross-family review before freeze (method v2 rule 3).

**a1 « mine » once** (standard, S ≈ 80 lines). `mineOf(doc)` returns `{ has(actor) }` comparing `authorActor`; every
reader of §1 takes it. Red first: `map` (three `map(authorActor)` rebuilds); vitest « COH1a1 mine: every reader gives
the same verdict for my actor, its derived actors and a stranger » (10 seeds, through `personOfMine`, `authorBook`,
`sessionAuthor`, `FileDocs.#isMine`).

**a2 admission words** (light, S ≈ 60). `app.Admission` → `app.Membership` (`Admit` → `Allows`), glossary code column
gains the four rows (connection, message, file, membership). Red: `map` (`type Admission struct` in `internal/app`).

**a3 one atomic write** (standard, M ≈ 250). `store.Write(r, name, src, WriteOptions{Perm, NoReplace, NoSync, Check})`
with `WriteAtomic[From]` as wrappers; `NoReplace` publishes by `link(2)` (identity), `NoSync` only for rebuildable data
(snapshot objects); export opens `os.OpenRoot(dir)`. Red: `TestWriteNoReplaceKeepsTheExistingFile`,
`TestExportPDFIsDurable` (file and directory synced, through the test syncer; today none), `map` (five copies).
Kept: `blob` (a two-file commit), directory renames (`persist.go`, `takeover.go`, `installJoin`, `typst/packages.go`).

**a4 one name rule** (complete: a joined title and a presence path are peer bytes; M ≈ 350). `project.FolderName(title,
fallback)` (D1) whose result always passes `ValidateName` with room for `" (99)"`, one `MaxSuffix = 99`, list depth =
`MaxDepth`, exported `InternalDir`/`TypstDepsDir` used by `launch` (through `IsProject`), `typst`, `language`,
`snapshot`; TS presence path = `pathRefusal(p) === undefined`. Red: `TestFolderNameIsAlwaysAValidName` (`CON`, `NUL.txt`, 80 ×
4-byte runes), `TestProjectAndJoinFoldersShareOneRule` (vector `internal/project/testdata/folders.json`),
`TestListStopsAtMaxDepth`, vitest « COH1a4 presence: the one path rule » (names.json, NFD accepted), `FuzzFolderName`.

**a5 roles** (complete for the adapter's member filter; M ≈ 250). `trust.ParseRole`, `List.IsMember`; `app` and
`invite` call them; TS `Role = RoleName`, `ROLES` everywhere, `activeMember(m, me)` used by the adapter, `workspace`
and `rowsOf`. Red: `map`; `TestParseRoleInvertsString`; vitest « COH1a5 one active-member rule » (generated rosters,
10 seeds: adapter `#member`, `canPilot`, `inviteState`, `rowsOf` agree); code mutant on `activeMember` killed;
`FuzzParseRole` (≥ 60 s: `ParseRole(String(r))` is the identity, any other byte string is refused) and vectors
`role-*` in `protocol/vectors` run by the Go runner and `conformance.test.ts` (cross-family review, 2026-12-04).

**a6 limits from one table** (complete if D3 adds §16 rows; M ≈ 400). Generator `protocol/cmd/limitsgen` writes
`limits.gen.ts` from `limits.json` (D4); `gen:check` in the gate; TS mirrors and Go internals of §1 import the owner.
Red: `map` (every `MAX_*` literal of §1); `TestLimitsMatchSpecification` red while the new rows lack constants;
`FuzzFileTree` (≥ 60 s: a generated tree past any new §16 row is refused by Go's `checkTree`, one at the bound is
accepted) and vectors `tree-bound-*` run by the Go runner and `conformance.test.ts` (cross-family review, 2026-12-04).

**a7 document URL** (complete; M ≈ 350). `protocol.ParseDocumentURL(s) (id string, heads bool, ok bool)`: `automerge:`,
base58check id ≤ `MaxDocumentIDBytes`, whole ≤ `MaxProjectURLBytes` (D2); Go callers of §1 use it (roots and tree
entries refuse heads); `documentIdOf` checked on the same vectors. Red: vectors `docurl-*` unknown to both runners;
`TestRootURLRefusedOver80`, `TestTreeEntryURLIsADocumentURL`, `TestJoinRefusesAWelcomeRootWithABadChecksum`;
`FuzzParseDocumentURL`.

**FW1 merges before a8** (its own block, `PROGRESS.md`): the watcher internals a8 builds on; a8 never merges before it.

**a8 outside edit by push** (standard, M+ ≈ 500; after FW1, D5). « Owned » = a path Go's tree wrote and still owns
(`project.Tree` ownership records, the ones `ApplyTree` keeps); « followed » = a path the webview opened and follows. `Project.Follow(rel) (release func())`, reference
counted, scoped to the store stream connection (ops `OpFollow`, `OpUnfollow`; released when the stream closes); the
watcher's set = owned ∪ followed; WR-4 becomes « owned or followed files only ». The poll, `#versionOf`,
`Project.Version` and the HEAD route go. Red: `TestWatchReportsAFollowedFile` and `TestUnfollowedFileIsNotRead`
(proved by the `flushed` hook's `checked` list, never a timed silence), `TestFollowEndsWithItsStream`, vitest « COH1a8
an open file not yet shared follows Go's push » (fake timers: no interval), `map`; e2e « COH1a8 an opened file
edited outside shows the question at once » (Chromium and WebKit), new beside the existing outside-edit specs.

**a9 one text read** (standard, M ≈ 400). Store op `OpReadText` for any listed file (text, `Binary`, `TooLarge`,
`InvalidText`); `/project-text` goes, `/project-image` stays. Red: vitest « COH1a9 a read tells binary from too large »,
`TestStoreReadTextRefusesUnlisted`, `map` (`/project-text` in `frontend/src`); e2e « COH1a9 a binary and a too-large
file each open with their own sentence » (Chromium and WebKit), new.

## 4. Decisions for the integrator

- **D1 folder-name rule.** (a) J-6's allow-list for both; (b) replace `/\:*?"<>|` by `-`, drop controls and
  default-ignorables, NFC, trim, cut on a character, then `ValidateName` decides, else the fallback. **Recommend (b)**:
  `ValidateName` is ADR 0023's portable rule (Windows reserved names and trailing dots: Microsoft « Naming files »); the
  allow-list removes harmless characters from a person's own title (« R&D » → « RD ») and adds no safety once the
  arbiter is `ValidateName`; ADR 0043 J-6 « allowed characters » then means ADR 0023's. One cap: 99 (SetAside and join).
- **D2 URL parity.** (a) shape only in Go; (b) full base58check in `protocol` (stdlib SHA-256, about 40 lines), as
  automerge-repo 2.5.6 (`AutomergeUrl.js`: `bs58check`). **Recommend (b)**: today Go accepts `0OIl` and bad checksums the
  webview refuses. The trust codec keeps 512: signed history must decode unchanged; the check applies where a URL is used.
- **D3 file-tree bounds.** Mixed versions: a device without the new rows refuses nothing new; the rows only bound
  what every release already refuses through `internal/project`, so no accepted tree changes meaning (no wire bump).
  Path 1024 B, name 255, depth 32, nodes 10 000, text nodes 256 bound peer-written `G` but are
  no §16 row. (a) §16 rows + `limits.go` (protocol change, ten points of `docs/protocol/README.md`); (b) stay in
  `internal/project` with their own vector. **Recommend (a)**: every implementation must refuse the same tree.
- **D4 TS limits.** (a) a test mapping TS names to `limits.json`; (b) generated module + `gen:check` (precedent:
  `internal/i18n/codes_gen.go`). **Recommend (b)**: a value cannot drift; the `map` scan catches a new local literal.
- **D5 outside-edit detector.** (a) follow set (above); (b) watch the whole listed tree; (c) Go polls. **Recommend
  (a)**: fsnotify's kqueue backend holds one descriptor per file of a watched directory and inotify one watch per
  directory (fsnotify README; watchexec on limits), so (b) costs macOS descriptors per project file; VS Code also watches
  only what it needs (wiki « File Watcher Issues »); (c) is still a poll. FM1's listing event reuses (a)'s directories.
  Order: **FW1 first** (double report and partial read in the same `watch.go`/`hashDisk`), or folded into a8.
- **D6 atomic write.** temp + fsync + rename + directory fsync is the POSIX recipe (google/renameio); Go's `File.Sync`
  is `F_FULLFSYNC` on macOS with an `ENOTSUP` fallback for SMB (Go `fd_fsync_darwin.go`, #64215): nothing to add.
  Windows rename-over is not guaranteed atomic (golang/go#22397): Windows is not a release target; `SyncDir` already
  skips it. Include the sidecar extractor (its launch re-check is unchanged) and `fetch`: **recommend yes**.
- **D7 « admission »** keeps its protocol meaning with a qualifier; only `app.Admission` is renamed (D: no rename of
  `protocol/admit`, a public package).

## 5. Out of COH1a, to file (rule 6; integrator adds to `PROGRESS.md`)

**COH1c** (standard): ownership words and two claim paths (Go I-7), signature prefix built twice
(`identity/device.go:177` vs `protocol/trust/op.go:382`, I-9), two ways to consume `protocol` (I-10), store errors
collapsed to `internal` and `req.Key` logged (`storestream.go` `respond`, I-15), package map incomplete (I-16); webview
I-13 (`concat`, SHA-256 helper, two presence modules, `Personne ${…}` outside i18n). **FW1** gains: kqueue holds a
descriptor per file of a watched folder on macOS (an FSEvents backend is possible since cgo is already required).

## 6. Risks

a4 changes folder names on disk for new projects and joins (existing folders untouched); a7 refuses URLs Go accepted
(a stored root with `0OIl` would now be « absent »: `RootState` test with such a root first); a8 drops detection on
network shares where inotify sees no remote edit, as owned files already do; a6 with D3 is a protocol change.
Sources: [fsnotify](https://github.com/fsnotify/fsnotify), [watchexec inotify limits](https://watchexec.github.io/docs/inotify-limits.html),
[VS Code watcher](https://github.com/microsoft/vscode/wiki/File-Watcher-Issues), [renameio](https://pkg.go.dev/github.com/google/renameio/v2),
[golang/go#22397](https://golang.org/issue/22397), [fd_fsync_darwin.go](https://go.dev/src/internal/poll/fd_fsync_darwin.go),
[Naming files](https://learn.microsoft.com/en-us/windows/win32/fileio/naming-a-file), automerge-repo 2.5.6 `dist/AutomergeUrl.js`.
