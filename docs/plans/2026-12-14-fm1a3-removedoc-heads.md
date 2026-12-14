# FM1a3 — automerge-repo forgets a removed document's saved heads

Tier: standard (a dependency patch and one app call site; no protocol, no bytes from a peer). Filed by FM1a2 §4
(`docs/plans/2026-12-13-fm1a2-main-red-after-fm1a.md`).

## 1. Defect, with its proof

`StorageSubsystem` (automerge-repo 2.5.6, `dist/storage/StorageSubsystem.js`) records the heads it last saved per
document (`SavedHeads`) and skips a save whose heads equal them (`#shouldSave`). `removeDoc` deletes the stored chunks
but keeps that record, and so does the app's raw `storage.removeRange([id])` in `FileDocs.#dropDoc`
(`frontend/src/workspace/files.svelte.ts`). Consequences, each a red test of `frontend/src/store/removeDoc.test.ts` on
the unpatched library (run 2026-12-14):

- **FM1a3-1**: removed, then imported again with the same heads: the save is skipped, storage holds nothing (0 chunks).
- **FM1a3-2**: removed, then imported again with more changes, past 1 KiB: the save is an increment since the old
  heads (`saveSince`), on a base storage no longer holds; a fresh session loads nothing. Under 1 KiB the defect
  hides: `#shouldCompact` always writes a whole snapshot (`snapshotSize < 1024`), which is why the first draft of this
  test, on a 4-character text, passed.
- **FM1a3-3**: a compaction that began before the removal writes its snapshot, waits on removing the old one while the
  removal erases both, then records its heads: storage is empty but marked saved, and the next save is skipped.
- **FM1a3-4**: an empty document (heads `[]`) removed, then saved again: skipped, its recorded heads are `[]`.
- **FM1a3-5**: the chunk list kept after the removal still counts the removed snapshot, then a duplicate of it once
  the document is saved again whole: compaction (`incrementalSize >= snapshotSize`) comes later than storage warrants.
  Measured sizes: a 4096-letter snapshot is 2207 bytes, a 3000-letter increment 3121 bytes.

## 2. Fix, and what was retained or set aside

Upstream: issue and fix in automerge-repo PR #772 (open; #796 stacked on it), unfixed in 2.6.0-alpha.3 and 3.0.0-rc.1.
#772 builds on main's chunk generations (absent from 2.5.6): `forget` on both sides of `removeDoc`, waiting for saves
in flight, a `FinalizationRegistry` to release bookkeeping of evicted handles, and a **heads floor**
(`SavedHeads.reset`: heads `[]` at a fresh sequence number).

Retained, as a pnpm patch of 2.5.6 (`frontend/patches/@automerge__automerge-repo@2.5.6.patch`), once `removeDoc` has
removed the ranges: the chunk list is forgotten (FM1a3-5), and a heads floor is set, **no heads** (`null`, as for a
document never saved) at a fresh sequence number. `#shouldSave` then saves, even an empty document (#772's `[]` floor
would skip one: FM1a3-4, found by the review); `#saveIncremental` without heads writes a whole snapshot; and the
floor's sequence number outranks every heads handle taken before it, so a save that ends late cannot overwrite it
(`HeadsHandle.update` keeps the newer sequence).

Set aside:
- waiting for saves in flight, and the `FinalizationRegistry`: need main's generations; a write that lands after the
  removal is already removed again by `#dropDoc` after `SAVE_WINDOW_MS` (FD-4), and the floor keeps it from
  marking anything saved;
- a compaction in flight during a removal (paused on removing an old chunk) writes its chunk list back afterwards,
  so compaction comes later (as in FM1a3-5); and if the document is meanwhile saved again at the heads of the old
  snapshot it still holds to remove (the same key, e.g. a file genesis re-imported), it deletes that new snapshot
  while the save has recorded its heads: storage empty, marked saved (found by the blind Opus review). Not a
  regression (2.5.6 does the same), unlikely in the app (`#dropDoc` flushes first and removes again after
  `SAVE_WINDOW_MS`); upstream #772 stops a compaction's removals once a removal has run → **UP1** with the item
  below;
- a re-import flushed *during* a removal: its save may be erased by the removal's later `removeRange`, and the floor
  makes the next change save whole, but an unchanged document stays unstored until then. Not reached by the app
  (`#dropDoc` drops a document nobody re-imports in that window); upstream #772 waits for saves in flight → **UP1**
  (comment on #772 with these tests, text for the owner to approve).

App: `#dropDoc` removes through `repo.storageSubsystem.removeDoc` (`#removeStored`), so the floor applies; the repo's
storage and `FileDocs`' `storage` are the same object in production (`workspace.svelte.ts`) and in the test kit
(`ed1kit.ts`). The app reaches the defect (found by the review's round 2): `#dropDoc` flushes first, and
`Repo.flush` saves every handle it names, so the genesis of a file opened then opted out is saved, and its heads
remembered, just before its removal. **FM1a3-A1** (`files.discover.test.ts`): a 4 KiB file opened, opted out,
resynchronised (FD-6) and typed in; without the fix the keystroke is stored as an increment on the removed genesis
and a fresh session loads nothing (data loss after a restart); with it, the document is stored whole. Two earlier
probes passed for the wrong reason: a failed claim imports nothing, and a 5-byte file is always compacted whole.
The orphan purge at start-up (`#purgeOrphans`) also removes through `#removeStored`: it reads chunks without the
repo, but a file opened then released (`removeFromCache`) during the purge would keep its recorded heads (blind
Opus review).

## 3. Gate (`gates/FM1a3.toml`)

pregate (with the inventory); the patch is wired in `pnpm-workspace.yaml` and the lock; unit (FM1a3-1..5 pass, the
store and workspace suites pass with FM1a3-A1, `#dropDoc` removes only through `#removeStored`); five mutants, each
file replaced (never written through its hard link to the pnpm store) and restored by SHA-256: M1 drops the floor
(FM1a3-1), M2 makes it a delete (FM1a3-3), M3 a `[]` floor (FM1a3-4), M4 keeps the chunk list (FM1a3-5), M5 makes
`#removeStored` the raw removal (FM1a3-A1); `fe:check`; simplify-report. Measured 2026-12-14: removeDoc tests 0.6 s, `src/store` + `src/workspace` 76 s, each mutant ~10 s.
