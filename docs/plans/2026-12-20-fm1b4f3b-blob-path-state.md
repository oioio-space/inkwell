# FM1b-4f3b — one state per blob path in Go's arrival (`Files`)

Tier: **complete** (§3). Split from FM1b-4f3 (`docs/plans/2026-12-17-fm1b4f3-files-state.md` §0, R9 of
`gates/FM1b-2b/SIMPLIFY.md`). Gate: `gates/FM1b-4f3b.toml` (to freeze). Base: main 1859d047. Status: draft, for the
integrator and the cross-family review of the spec and the gate before the freeze.

## 0. Measured before design

Map of the bookkeeping (`internal/app/files.go`, main 1859d047). Four per-path maps, `path → blob.Ref` (:128-131,
made :188-191), and the per-call buckets `placed` (:47-52):

| Site | `written` | `held` | `unsafe` | `outdated` |
|---|---|---|---|---|
| `SetTree` :334-340 | delete if the tree moved the path's version | same | same | `clear` (any tree) |
| `SetAside` :578-579 (« Prendre la leur ») | delete | delete | — | — |
| `BlobState` :597-604 (read by the webview after a push) | — | delete if read absent or visible, then poke | read: `BlobUnsafe` | — |
| `dueLocked` :752-759, `waitingLocked` :763-765 | path not due if `= v` | not due | not due | not due |
| `materialize` :817 (which paths it tries) | **not excluded** | excluded | excluded | excluded |
| `materialize` :842-857 (`mark`, « only what still stands ») | set | set, announced | set, announced | set if no tree since (`trees`) |

Consumers: `onHeld` (→ `StoreServer.NotifyBlob`, `cmd/inkwell/main.go:177`) gets the fresh held and unsafe paths;
the webview then reads `BlobState` (`files.svelte.ts` `#readBlobState`). `onStored` (`NotifyStored`) fires in
`fetch` before `materialize` and reads no map; `onWrite` (preview) is called by `SetTree` and text projections only.
The project's watcher reports a deleted owned file once (`project.decide`, `goneMark`), which reaches `BlobState`.

Defects, each proved red on main by a probe test run through `go test -overlay` (no file of the tree written):

- **D1 written and held for one version, never rewritten** (the reported one). `materialize` tries every unwaiting
  path of `v`, written ones included, whenever another path of `v` is due. Sequence: tree `v@pic.png`, pass (written);
  she edits `pic.png` outside Inkwell; tree `v@pic.png, v@copy.png` (a peer copies the image); pass: `copy.png`
  written, `pic.png` refused `ErrExternalEdit` → `held[pic]=v` while `written[pic]=v` (probe: both true); she
  removes her file; `BlobState` reads absent and releases `held` only; passes: `dueLocked` sees `written` → the path
  stays **absent** (probe: 2 calls, 1 write, file missing). Not only « until the next tree »: until a tree that
  changes this path's version, or a restart (the maps live in memory). `SetAside` (:578) already clears both maps:
  the overlap was handled on one release path and missed on the other.
- **D2 a deleted visible copy is not rewritten** (single path, never held). Tree `v@pic.png`, pass; she deletes it;
  `BlobState` reads absent; the same tree again; passes: still absent (probe). BN-10 says « un fichier absent du disque
  (supprimé hors d'Inkwell) est réécrit », and a restart does rewrite it: behaviour depends on uptime.
- **D3 written and unsafe for one version.** Copy written, then deleted; the folder turns unsafe; a second path of `v`
  makes `v` due; `materialize` retries `pic.png` → `unsafe[pic]=v` with `written[pic]=v` (probe: both true). Harmless
  today (`unsafe` wins in `BlobState`, neither is due) but an illegal pair.
- **D4 refinement gap.** Retrying a written path is a second `WriteBlob` for one path and version without a release:
  the model's `WrittenOncePerPath` (`BlobArrival.tla` `WriteStart`) flags exactly that. The model has one node and no
  deletion outside Inkwell, so it never saw D1 or D2; its comment at :273 (« files.go today keeps done[h]… ») is stale.
- Checked and sound: `outdated` with `written` only between `ApplyTree` and `SetTree`'s lock, then cleared; a mark
  after a concurrent `SetTree` is dropped by « still stands »; the set-aside race keeps its announce
  (`TestHeldPathReleasedWhenHerFileLeaves/set-aside-race`).

Root cause, one: `written` is a belief about the disk that only a tree change revokes, kept in a map parallel to the
others, so (a) one path can carry two beliefs and (b) a disk fact read later (absent) cannot revoke it.

## 1. Spec change (spec §4.10.2, French, before the code)

- **BN-8** (→ FM1b-4f3b): the table gains « **visible** | fichier supprimé hors d'Inkwell, lu absent | **vérifié** : la copie est
  due de nouveau » and « **tenu** | son fichier parti ou les octets du nœud remis, lus par l'état du chemin |
  **vérifié** (copie due, ou adoptée) », the release Go already makes for a held path (code review 3.2) but the table
  omits. « Tenu n'est pas fait » gains: « un chemin a un seul état par version ».
- **BN-10**: « une fois par chemin et par version » reads « …tant que le chemin n'est pas libéré » and the absent file
  « est réécrit dès que son absence est lue, sans attendre un redémarrage ni une nouvelle version ».

## 2. Design

One map, illegal pairs unrepresentable (Minsky; Wayne: an illegal state is an invariant, an unwanted one a liveness
property to resolve, so D1/D3 vanish by type and D2 is a transition on an observation):

```go
type pathState uint8 // pathWritten, pathHeld, pathUnsafe, pathOutdated (iota+1; absent from the map = due)
type pathMark struct { v blob.Ref; st pathState }
marks map[string]pathMark // replaces written, held, unsafe, outdated; a mark's v is always the tree's version
```

| From | Event | To |
|---|---|---|
| any mark | `SetTree`: path gone or another version; or the mark is `outdated` | due (deleted) |
| due | `materialize`: written or adopted / `ErrExternalEdit` / `ErrNoSafeReplace` | written / held (announced) / unsafe (announced) |
| due | `ErrBlobMoved`, no tree since the try | outdated |
| any mark | `materialize` | not tried: one predicate `dueAt(rel, v)` for `pump` and `materialize` (fixes D1, D3, D4) |
| held | `BlobState` reads absent or visible | due, poke |
| written | `BlobState` reads absent | due, poke (fixes D2) |
| written, held | `SetAside` moved | due, poke |
| unsafe | `BlobState`, any read | unchanged (the folder refused, not the file) |

`placed` goes: `materialize` collects `(rel, state)` pairs, the error → state mapping is one pure function
(table-tested), and one `mark` keeps « still stands », the `trees` check for `outdated` and announce-once. No
change to `project.WriteBlob`, which alone guards « never over her file » (safety stays where it is proved).

Model (`formal-modeler`): `BlobArrival` gains `RemoveOutside(p)` (disk → None, budget `MaxRemoves`, a definition at 0
like `MaxRestores` so the existing state spaces are unchanged) and `Release(p)` (R reads the path absent: `done' =
Released(p)`, weakly fair), checked in a new `BlobArrivalRemove.cfg` with every invariant and `HolderYields`.

## 3. Tier: complete

The maps decide whether each device automatically writes a peer's bytes to its disk: « octets venus d'un pair » and
« toute écriture automatique … sur plusieurs appareils » (`docs/engineering-principles.md` § 0); D1 and D2 make a
device fail that write (BN-8 liveness, `HolderYields`) and D4 makes it write twice without a release. Three actors
touch the state (fetch goroutines, `SetTree`, the store stream's `BlobState`/`SetAside`). Safety is not at stake
(`WriteBlob` refuses her file whatever the maps say), which keeps the model change to one action pair.

## 4. Proof (rule 16: cheapest layer), red first

- Go, `internal/app/fm1b4f3b_test.go`: **FM1b4f3b-1** `TestHeldAndWrittenReleased` (D1's sequence: the released
  path's copy is written once; red on main); **-2** `TestDeletedCopyRewritten` (D2, BN-10; red); **-3**
  `TestWrittenPathNotRetried` (two paths of `v`, the second refused: no further `WriteBlob` on the written one at
  later passes; red, 2 calls); **-4** `TestOnePathStateMachine`, rapid `T.Repeat` over trees, write outcomes (the
  `writeBlob` seam), removals, edits, `BlobState` reads and `SetAside`; invariants after each action: every mark's
  version is the tree's version at its path, no `WriteBlob` on a marked path, no `outdated` mark after a tree; at
  quiescence with the blobs stored, every path of the tree is marked and a written one holds the node's bytes unless
  a removal is unread (the executable `HolderYields`); red on main; **-5** the error → state table.
- Model mutants (`docs/protocol/tla/mutants/`): `BlobArrivalReleaseKeepsDone` (`Released <- KeepDone`) violates
  `HolderYields`; `BlobArrivalRewriteUnreleased` (`WriteStart` takes a done path read absent) violates
  `WrittenOncePerPath`.
- Go mutants `internal/app/fm1b4f3b.mutants.toml` (through `scripts/go_mutants.py`): `retrywritten` (materialize
  ignores the mark, mirrors `RewriteUnreleased`) → -3; `absentkeeps` (mirrors `ReleaseKeepsDone`) → -2;
  `heldwritten` (held recorded as written) → -1; `unsafereleased` → `TestStoreServerBlobStateThroughFiles`;
  `outdatedkept` → `TestArrivalBlobMovedWaitsForTree`; `outdatedlate` (no `trees` check) and `markstale` (no « still
  stands ») → -4, else a named test is written. Old mutants re-pointed (anchors moved): `fm1b2b` A2, A3, A4, A6, A8;
  `fm1b2d` A2, A3, A4; `fm1b5` A1; one the design makes equivalent is retired with its reason in `SIMPLIFY.md`.
- Structure: no `written`, `held`, `unsafe`, `outdated` field nor `placed` type in `files.go`; one `map[string]pathMark`.

Gate sketch (measures from `gates/FM1b-5a.toml` header; to re-measure on the base before the freeze): pregate 90 +
spec 20 + structure 20 + tla 600 + tla-byzholder 700 (the model file changes: every `BlobArrival` verdict reruns,
569 s measured) + go-named 120 + go-suite (30 + 30 + 60 + 300) + go-mutants 120 + old-mutants 150 + old-anchors 20 +
simplify-report 20 = 2 280 s ≤ 2 700 s (max_minutes 45). A measure past half its cap splits the block.

## 5. Out of scope

Moving the release out of `BlobState` into the push (efficiency 7, → FM1c); replicating a deletion (→ FM1c);
`project.WriteBlob` and the stat-cache stall (→ FM1b-4); an `exhaustive` linter for `pathState` (repo tooling,
rule 12); the TS twin (FM1b-4f3, done).

## 6. Sources

- Minsky, « Effective ML » (Jane Street, 2010), « make illegal states unrepresentable »; Hillel Wayne, « Illegal vs
  unwanted states » (buttondown.com/hillelwayne/archive/illegal-vs-unwanted-states): illegal = invariant, unwanted =
  liveness to resolve from observation. Chosen over parallel maps kept consistent by discipline (today's design).
- Reconciler with a desired and an actual state per object, one operation per object at a time: Kubernetes kubelet
  volume manager (pkg.go.dev/k8s.io/kubernetes/pkg/kubelet/volumemanager/reconciler). Here the tree is the desired
  state and `marks` the actual one; unlike the kubelet's periodic resync, the actual state is revoked by an
  observation (the watcher's report read by `BlobState`), so no periodic rehash of large files.
- rapid `T.Repeat` state-machine testing, `""` action for invariants (pkg.go.dev/pgregory.net/rapid, v1.3.0 in
  `go.mod`).
