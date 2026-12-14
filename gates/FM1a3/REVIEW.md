# FM1a3 — cross-family review of the plan and gate before the freeze

Reviewer: Gemini (agy, plan mode), 2026-12-14. Grok unavailable (402, out of credits).

## Round 1 — REJECT (verbatim)


1. **Major — Empty-document false invariant in `#shouldSave` (`[]` heads).** [docs/plans/2026-12-14-fm1a3-removedoc-heads.md:30-31](docs/plans/2026-12-14-fm1a3-removedoc-heads.md#L30-L31) claims "`[]` never equals a document's heads, so the next save happens". For an empty Automerge doc (`A.init()` / `A.from({})`, `getHeads === []`), `HeadsHandle.value` returns `[]` (truthy) after `reset` instead of `null`, so `#shouldSave` ([StorageSubsystem.js:264-272](frontend/node_modules/@automerge/automerge-repo/dist/storage/StorageSubsystem.js#L264-L272)) evaluates `headsAreSame([], []) === true` and skips saving. (`#saveIncremental` with `[]` heads at [:182-186](frontend/node_modules/@automerge/automerge-repo/dist/storage/StorageSubsystem.js#L182-L186) is sound.)

2. **Major — `#chunkInfos` wrongly set aside, and test comment contradicts patch.** [docs/plans/2026-12-14-fm1a3-removedoc-heads.md:35-36](docs/plans/2026-12-14-fm1a3-removedoc-heads.md#L35-L36) drops `this.#chunkInfos.delete(documentId)` as having "no observable effect", yet [removeDoc.test.ts:12-14](frontend/src/store/removeDoc.test.ts#L12-L14) states the patch forgets both heads and chunk list, whereas [@automerge__automerge-repo@2.5.6.patch:40-43](frontend/patches/@automerge__automerge-repo@2.5.6.patch#L40-L43) only resets `#storedHeads`. For a `>= 1 KiB` doc re-imported with the same heads, stale `#chunkInfos` makes `#shouldCompact` ([StorageSubsystem.js:278-297](frontend/node_modules/@automerge/automerge-repo/dist/storage/StorageSubsystem.js#L278-L297)) return `false`, routing through `#saveIncremental` to `#saveTotal` ([:231,238-240](frontend/node_modules/@automerge/automerge-repo/dist/storage/StorageSubsystem.js#L231)) which duplicates the snapshot entry and inflates `snapshotSize`. Deleting `#chunkInfos` needs none of main's generations; meanwhile, a stale `#chunkInfos` does not make a later compaction delete a live chunk (`k[2] !== snapshotHash` excludes same-hash chunks), though an in-flight pre-removal `#saveTotal` paused at [:235-236](frontend/node_modules/@automerge/automerge-repo/dist/storage/StorageSubsystem.js#L235-L236) can still delete a newly re-imported snapshot with the old hash (set aside in §2).

3. **Major — No behavioral test for `FileDocs.#dropDoc` / `#removeStored`.** [gates/FM1a3.toml:66-76](gates/FM1a3.toml#L66-L76) verifies [files.svelte.ts:1132-1153](frontend/src/workspace/files.svelte.ts#L1132-L1153) only by regex on source text. No test exercises `FileDocs.#dropDoc` followed by re-seeding/re-importing the same genesis and flushing.

4. **Minor — `FM1a3-2` fails by timeout instead of assertion when unpatched.** In [removeDoc.test.ts:91-100](frontend/src/store/removeDoc.test.ts#L91-L100), `reloaded()` calls `repo.find()` on an orphan incremental (`A.getHeads === []`), so `DocHandle.#checkForChanges` ([DocHandle.js:204](frontend/node_modules/@automerge/automerge-repo/dist/DocHandle.js#L204)) never sends `DOC_READY` and `repo.find()` stalls until Vitest's timeout rather than failing fast. (`FM1a3-1` and `FM1a3-3` are deterministic and fail fast; `FM1a3-3`'s race holds via `await Memory.save` vs `loadRange` microtask count.)

5. **Minor — Gate `mutants` outer timeout vs queue time & `SIGTERM` child cleanup; redundant `inventory`.** In [gates/FM1a3.toml:89-121](gates/FM1a3.toml#L89-L121), the replace-not-write (`os.unlink` + `write_text` + SHA-256 check) and `M1`/`M2` mutants are sound (M2 tests the floor `seq` via `FM1a3-3`), and all gate rules (`deadline_problem` 1480s <= 1800s, `spec_tests_problem`, `gate_pkgs_problem`) and pre/post red/green behavior hold. However, `mutants`' outer `timeout 300` includes `heavy.sh` slot-queue wait time, `SIGTERM` makes `subprocess.run` `SIGKILL` `heavy.sh` (skipping its scope/tmpdir cleanup trap, though `finally` restores the patched file), and `inventory` ([gates/FM1a3.toml:139-140](gates/FM1a3.toml#L139-L140)) duplicates `pregate` ([mise.toml:235](mise.toml#L235)).

## Round 1 — triage

1. Accepted. A `[]` floor equals an empty document's heads. The floor is now no heads (`null`, as for a document
   never saved); FM1a3-4 proves an empty document is stored again; mutant M3 (`[]` floor) must fail it.
2. Accepted in part. The stale chunk list does not lose data, but it counts the removed snapshot (and a duplicate
   once saved whole), so compaction comes late. `removeDoc` forgets it again; FM1a3-5 proves compaction counts only
   what storage holds; mutant M4 must fail it. The test header no longer contradicts the patch.
3. Answered with evidence, no app test. Two probes (a failed claim, FM1a-T4's path; open, opt out, resync with the
   same text) passed with the raw removal too: no app path today saves a document, drops it, then imports the same
   heads (an import alone never saves). The plan §2 records it; the gate keeps the source check.
4. Accepted. The reload goes through `storageSubsystem.loadDoc`: an orphan increment loads no text at once; all five
   tests fail fast on the unpatched library (≤ 45 ms each).
5. Accepted in part. `inventory` removed (pregate runs it). Queue time inside a criterion's timeout is harmless: a
   gate runs alone (`heavy.sh --exclusive` rule); the restore runs in `finally` on SIGTERM.

## Round 2 — REJECT (verbatim)


1. **Major — Triage #3 rests on a false premise; an app path does reach the defect without a behavioral test.** [docs/plans/2026-12-14-fm1a3-removedoc-heads.md:51-55](docs/plans/2026-12-14-fm1a3-removedoc-heads.md#L51-L55) and [gates/FM1a3/REVIEW.md:25-27](gates/FM1a3/REVIEW.md#L25-L27) claim that opening an unpublished file, opting out, and resyncing never records heads because `repo.import` alone does not save. In fact, `FileDocs.#dropDoc` itself calls `await this.#o.repo.flush([id])` ([files.svelte.ts:1135](frontend/src/workspace/files.svelte.ts#L1135)), and `Repo.flush` unconditionally calls `storageSubsystem.saveDoc` ([Repo.js:698-708](frontend/node_modules/@automerge/automerge-repo/dist/Repo.js#L698-L708)), storing the genesis snapshot and recording both `#storedHeads` and `#chunkInfos` right before removal. On the unpatched library, opening a `>= 1.5 KiB` file (`o.stage === "idle"`), calling `optOut` ([files.svelte.ts:1549-1552](frontend/src/workspace/files.svelte.ts#L1549-L1552)), lifting opt-out, reopening (`openGenesis`), and typing one character sees stale `#chunkInfos` (`snapshotSize >= 1024`) and stale `#storedHeads`, skipping compaction and writing an orphan `saveSince` incremental on a missing genesis. [gates/FM1a3.toml:74-84](gates/FM1a3.toml#L74-L84) still checks `#dropDoc`/`#removeStored` only by regex instead of testing this `FileDocs` round-trip.

2. **Minor — In-flight `#saveTotal` still repopulates `#chunkInfos` after `removeDoc`.** Setting aside waiting on in-flight saves ([docs/plans/2026-12-14-fm1a3-removedoc-heads.md:40-43](docs/plans/2026-12-14-fm1a3-removedoc-heads.md#L40-L43)) leaves a subtle interaction in [StorageSubsystem.js:240-242](frontend/node_modules/@automerge/automerge-repo/dist/storage/StorageSubsystem.js#L240-L242): a `#saveTotal` paused at `remove` when `removeDoc` deletes chunks and `#chunkInfos` still writes `[snapshot]` back into `#chunkInfos` on resume. If a `>= 1 KiB` doc is later re-saved whole, `oldKeys` omits the matching `snapshotHash`, doubling `snapshotSize` in `#chunkInfos` and delaying compaction (same symptom as FM1a3-5, though no data loss since `#storedHeads` stays `null`).

3. **Minor — `FM1a3-4` does not assert storage is empty after `removeDoc`.** [removeDoc.test.ts:138-140](frontend/src/store/removeDoc.test.ts#L138-L140) checks `storage.chunks(id).length > 0` before and after `removeDoc` + `saveDoc`, without asserting `expect(storage.chunks(id)).toEqual([])` immediately after `removeDoc(id)` (safe against `M3` because `M3` only edits `SavedHeads.js`, and `Memory.removeRange` is deterministic, but a missing deletion would pass `FM1a3-4`).

Triage and criteria check:
- **Triage #1, #2, #4, #5 verified sound:** `SavedHeads.reset` sets `{ heads: null, seq: ++this.#seq }` ([SavedHeads.js:29-31](frontend/node_modules/@automerge/automerge-repo/dist/storage/SavedHeads.js#L29-L31)), `#shouldSave` (`!oldHeads`) and `#saveIncremental` (`!sinceHeads`) handle empty docs, `removeDoc` deletes `#chunkInfos` ([StorageSubsystem.js:175](frontend/node_modules/@automerge/automerge-repo/dist/storage/StorageSubsystem.js#L175)), `reloaded` uses `loadDoc` to fail fast ([removeDoc.test.ts:71-81](frontend/src/store/removeDoc.test.ts#L71-L81)), and `inventory` was removed from the gate.
- **Root cause & determinism (Q1–Q2):** Except for finding 1 (app path) and finding 2 (in-flight `#saveTotal` `#chunkInfos`), the `null` floor + `#chunkInfos.delete` resolve all 5 cases (`FM1a3-1..5`), and `FM1a3-1..5` are deterministic and fail fast before the fix.
- **Gate & mutants (Q3):** `patch` hash matches `frontend/patches/@automerge__automerge-repo@2.5.6.patch` (`17811456...`) in `pnpm-workspace.yaml:17` and `pnpm-lock.yaml:11`; `M1`–`M4` match unique anchors in `StorageSubsystem.js` / `SavedHeads.js` and are each uniquely killed by `FM1a3-1,3,4,5`; unlink+write + SHA-256 restore in `finally` on `SIGTERM` is sound; caps sum to `1460 s <= 1800 s` and pass `deadline_problem`, `spec_tests_problem`, and `gate_pkgs_problem` ([scripts/gate.py:342-420](scripts/gate.py#L342-L420)).

## Round 2 — triage

1. Accepted: my round-1 answer was wrong. `Repo.flush` saves every handle it names (`Repo.js:698-708`), and
   `#dropDoc` flushes before removing, so the genesis heads are remembered. My probe used a 5-byte file, always
   compacted whole. FM1a3-A1 reproduces the reviewer's path (4 KiB file, open, opt out, resync, type): red with the
   raw removal (a fresh session loads nothing), green with the fix; mutant M5 must fail it. Plan §2 corrected.
2. Accepted as a residual: no data loss (the heads floor holds), later compaction only; filed with the in-flight
   re-import to UP1 (upstream #772 waits for saves in flight).
3. Accepted: FM1a3-4 asserts storage is empty right after the removal.

Two rounds done (method v2, rule 3); round 2's major is fixed by a test and a mutant, not a design change. Frozen.
