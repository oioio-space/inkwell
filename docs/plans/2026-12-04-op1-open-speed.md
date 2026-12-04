# OP1: open a 1 MiB file within 200 ms again (2026-12-04)

Draft for the integrator. Block line: `PROGRESS.md` « OP1 ». Base: `main` at `345ef7a`. Tier: **standard** (no peer
byte changes: the genesis bytes, ids and anchor are unchanged). Budget never raised: EX0-E2 PERF-EXT-VIEWER-CSV, p95
≤ 200 ms (`docs/plans/2026-11-24-ex0-contribution-registry.md`, « Performance budget »).

**Place on the map** (`docs/architecture/coherence.md` §7): « Fichier » and « Texte d'un fichier ». `FileDocs` stays
the one owner of opening and publishing a file document; `store/genesis.ts` the one owner of the genesis; the one seam
between a view and its text stays `DocPort` (`editor/csv/sheetDoc.ts`). OP1 adds no read path, it removes one (COH1a
a9 later picks the channel of the one read).

## 1. Measures (at rest, `heavy.sh --exclusive`, medians of 5; Node: vitest, real Automerge 3.5.0 and automerge-repo 2.5.6)

| Step (1 MiB CSV, never edited) | WebKit | Chromium | Node |
|---|---|---|---|
| read the file (`/project-text`), first / second read (+ a HEAD of 1–2 ms) | 11 / 15 | 8–21 / 8–19 | — |
| genesis build `A.change` (`d.text = text`) | 584 | 507 | 489 |
| change extraction `A.getLastLocalChange` (1 024 KiB, uncompressed) | 295 | 276 | 241 |
| `repo.import` = `A.loadIncremental(init, change)` (re-applies 1 Mi ops) | 1 097 | 917 | 887 |
| stored copy left by the previous open: `loadDoc` + merge | — | — | 416 + ≈ 50 |
| `A.save` / `A.load(saved)` (340 KiB) | 26 / 366 | 22 / 337 | 21 / 305 |
| `A.clone` (fresh actor, Automerge 3's compact runtime form) | ≤ 0.3 | 0.3 | 0.2 |
| sheet model parse (`papaIndex`, a worker in the app over 1 MB) | — | — | 8 |
| **EX0-E2 click → first grid paint** (p95 of 10: 2 684 WebKit, 2 819 Chromium) | **2 602** | **2 648** | — |
| 1 MiB `.md`, click → text in the editor | 2 918 | 2 667 | — |
| the same CSV once published, after a reload (held document) | **2 597** | 89 | — |
| `FileDocs.open` alone, unpublished (no storage) | — | — | 1 672 |

Pre-ED1: 160–290 ms on CI (read-only projection). Scripts and raw numbers: scratchpad `op1/` (not committed).

## 2. Cause

To show a file it never edits, `FileDocs.open` builds the whole 1 MiB document three times over on the main thread:
`fileGenesis` builds it (0.5 s) and encodes its change (0.3 s), then `openGenesis` re-applies that change in
`repo.import` (0.9–1.1 s). The repo then saves the unpublished document to the store (ED-2 writes nothing to G, but
340 KiB to local storage, an orphan per file viewed), so the next open of the same file also loads and merges that
copy (≈ 0.5 s). The file is also read twice (`#load`, then `FileDocs.open`). Nothing of this is needed for the first
paint: the view only needs the text, which is already read. The document is needed to **write** (ED-3: the first
change publishes) and to know whether the file is already a published document (ED-15), not to show it.
Unexplained yet: on WebKit a **published** file reopened after a reload still takes 2.6 s (89 ms on Chromium).

## 3. Design

- **D1 Genesis built once, never re-applied.** `fileGenesis` keeps the document it builds; its hash stays
  `A.getHeads` (MF1); its `change` bytes become lazy (vectors, tests, `isFileGenesis` only). `openGenesis` seeds the
  handle with `A.clone(doc)` (a fresh actor, never aF: ED-1) instead of `repo.import(change)`; it reads storage only
  for a document this device may have stored. Same `A.change` call, so FILE-GENESIS-1..3 and G-GENESIS-1 stay
  byte-identical; no vector changes. Also speeds the reconciliation's ED-15 path (`files.svelte.ts:766`) and ED1-B1.
- **D2 The document is made on the first edit, not on opening.** `workspace.#view` passes the text it read to
  `FileDocs.open(path, text)` (one read). A held or placed document opens as today. Any other file opens at once on
  its text, **editable** (ED-12), with a pending document: `DocPort` gains one variant, `pendingPort(text, make)`,
  which reads the text and, at its first `change`, calls `make()` — the genesis (D1), the ED-15 check (published:
  adopted; else the unpublished view of today), then the edit goes to the handle and publishes (ED-3, unchanged). The
  text editor binds the same way (its sync plugin attaches at the first transaction). The edit is shown in its frame,
  the document is built after it. Nothing is stored for a file only viewed: ED-2 holds for storage too.
- **D3 The WebKit published reopen** is measured per step (D4's marks) before any fix; its cause is named in OP1a.
- **D4 Marks.** `perf/openMarks.ts` gains `ex0:read`, `ex0:doc`, `ex0:parsed` (end-to-end builds only), so a
  regression names its step; the `.md` open is marked by the editor's first line, as the grid's cells are.

Rejected: `A.from` (565 ms, different bytes: vectors change); `repo.import(A.save(doc))` (+0.37 s); building the
genesis in a Worker (off-thread, but the main thread still loads it, 0.34–0.37 s); a read-only first paint
(ED-12 says editable). Prebuilding in idle time after the paint moves the same 0.5–0.6 s jank to her reading.

**Residual (→ G-0c):** the first edit of a 1 MiB file pays the build once (≈ 0.6 s on WebKit, ≈ 0.05 s per 100 KiB);
the spec's keystroke budget (≤ 16 ms local, `docs/architecture/spec.md` §2) is met for the shown keystroke, not for
the frames during the build. Removing it is Automerge in a Worker (spec §3, « Une frappe chez Paul… »), G-0c's scope.

## 4. Slices

- **OP1a** (D1, one read, D4, D3's diagnosis): no behaviour change; gate on counts and EX0-E2 progress.
- **OP1b** (D2): pending document, `pendingPort`, editor binding, ED-15 at the first edit.

## 5. Gate criteria (`gates/OP1a.toml`, `gates/OP1b.toml`, frozen before code)

1. **EX0-E2 on WebKit** (`mise run e2e:webkit -- e2e/ex0.spec.ts --grep EX0-E2` under `heavy.sh --exclusive`, so
   `judgeBudget` judges): p95 ≤ 200 ms. Hard. (OP1b; OP1a reports.)
2. **EX0-E2 on Chromium**, same: p95 ≤ 200 ms. Hard.
3. **OP1-E1** (new, `ex0.spec.ts`): the same CSV once published, reopened after a reload, p95 ≤ 200 ms, both engines;
   **OP1-E2**: a 1 MiB `.md`, p95 ≤ 200 ms to its first line, both engines.
4. **OP1-E3**: the first keystroke in the unpublished 1 MiB CSV appears in its cell, publishes (disk changed, Bob
   sees it), and the first-edit build time is reported (judged only once the integrator sets its budget, §6).
5. **ED1 e2e** `frontend/e2e/ed1.spec.ts` green on both engines.
6. **Vectors unchanged:** `genesis.test.ts` ED1-V1–V2 green and `git diff --exit-code protocol/vectors`.
7. **Vitest by counts, not clocks (rule 16):** OP1-T1 opening an unpublished file calls `readText` once, builds no
   document (no handle for its id) and saves nothing (in-memory storage adapter: 0 saves); OP1-T2 the seeded handle
   has heads `[g.hash]`, an actor ≠ aF, the read text, and ED1-C1 stays green; OP1-T3 an edit through `pendingPort`
   lands in the document and publishes in ED-3's order; OP1-T4 a published-elsewhere genesis is adopted at the first
   edit (ED-15); plus every `src/workspace/files.*.test.ts`, `src/store`, `ed1*.mutants.toml` (`mutants.py --check`).
8. **ED1-B1** (`ED1_BENCH=1`) within its frozen limits; its median no slower than on `345ef7a` (paired, interleaved).

## 6. Decisions (integrator, 2026-12-04)

1. **Prebuild in idle time after the first paint**, not on the first keystroke: the open shows the text at once, then
   the genesis is built in the background (`requestIdleCallback`, cancelled on leave); a keystroke before it is ready
   is kept and applied once it is (K9b's rule: never dropped). Nothing is stored until the first change (ED-2). A
   person who types at once on a 1 MiB file waits ≈ 0.6 s once, only in that race; G-0c (worker) removes it.
2. **No `@hidden` API**: the public path (`repo.import` or `A.load` of the genesis) costs ≈ 0.37 s more, but it runs in
   the idle prebuild, never on the open; an upgrade of automerge-repo cannot break it silently.
3. **Purge the orphan copies once** in OP1b (stored documents of file genesis ids that G does not name and no edit
   made): ED1 created them, OP1 stops creating them, so OP1 removes them; FM1 does not inherit them.

## 6b. Open questions as asked by the planner (answered above)

1. Is a one-time ≈ 0.6 s build on the first edit of a 1 MiB file acceptable until G-0c (default: yes, with OP1-E3
   reporting it)? Alternative: prebuild in idle time after the paint.
2. D1 calls `DocHandle.update`, marked `@hidden` in automerge-repo 2.5.6 (`dist/DocHandle.d.ts:145-151`; `import` uses
   it itself, `dist/Repo.js:656-674`). Default: use it, pinned by a contract test like ED1-C1; else +0.37 s per open.
3. Orphan stored copies of files viewed under ED1 (one per file opened, never edited): leave them (merged harmlessly
   at a first edit) or purge them once? Default: leave; FM1's storage work collects them.

**Sources:** Automerge 3 keeps the compact columnar form at runtime (« 10x » less memory; why `clone` costs ≈ 0)
<https://automerge.org/blog/automerge-3/>; per-change application is the slow path, bulk load fast
<https://automerge.org/blog/merry-commitmas/>; large messages block the main thread
<https://github.com/automerge/automerge-repo/issues/339>; automerge 3.5.0 `clone` = `fork`, `from` =
`initRootFromHydrate` (`node_modules/@automerge/automerge/dist/mjs/implementation.js:155-243`).
