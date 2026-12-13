# OP1r — the 1 MiB open budget after FM1a (standard)

Block OP1r of `PROGRESS.md`. Found on 2026-12-13 while preparing FM1a4's gate: the open budgets of PERF-EXT-VIEWER-CSV
(200 ms at p95, judged in an exclusive slot only, never in CI) fail on `main`.

## 1. Measured

Chromium, `scripts/heavy.sh --exclusive`, `frontend/e2e/ex0.spec.ts`, 10 opens after a warm-up, on `main` bb38f70:

| test | OP1 gate (2026-12-04) | main bb38f70 |
|------|-----------------------|--------------|
| EX0-E2 (CSV, 1 MiB, never shared before the test) | not recorded | p95 335–880 ms, median ~320 |
| OP1-E1 (the same table, published, after a reload) | p95 91–96 ms | median ~80, outliers 613 ms |
| OP1-E2 (Markdown, 1 MiB) | p95 65 ms | p95 297–1359 ms, median ~290 |

`git bisect` on OP1-E2's median (good < 150 ms; scratchpad script, 8 steps) names **db45ba9** « feat(FM1a): files found
in the project folder are shared by default »: de7734c 47 ms, db45ba9 296 ms.

## 2. Root causes (each proven by a measurement that removes it)

**C1 — `A.hasHeads` decodes whole changes.** Since FM1a a file found in the folder is published, so the file opened
already has its document and the history panel attaches before the first paint. `History.attach` calls `sinceHeads`
(`frontend/src/history/gutter.ts`), which calls `A.hasHeads(doc, visit.heads)`. Automerge 3.5.0 implements it as
`getChangeByHash(hash)` per head (`dist/mjs/implementation.js` l. 1030), and the Rust `get_change_by_hash` rebuilds the
full change through `ChangeCollector::for_hashes` (`rust/automerge/src/automerge.rs`, automerge/automerge main): for a
1 MiB document, the 1 MiB change. Measured in Node on a 1 MiB document loaded from its bytes: `hasHeads` 247 ms on a
present head, 0.01 ms on an absent one. The CPU profile of OP1-E2 shows `attach → getChangeByHash` as the ~250 ms
between `ex0:doc` (15 ms) and the first render (290 ms). Replacing that one call: EX0-E2 p95 98 ms, OP1-E2 p95 65 ms.

The same call stands in three other places: `net/syncIndicator.ts` (SI2 measured it at 285 ms per 1 MiB and put a
per-snapshot cache in front of it), `editor/amSync.ts` (`rebaseWaiting`) and `history/normalize.ts` (`cover`). One
shared root cause, fixed once (engineering rule 6): a helper `holdsHeads(doc, heads)`, the only caller of the check.

**C2 — FD-4's start recovery builds the genesis of every shared file.** `#recoverAtStart` (`files.svelte.ts`) reads
every file Go owns or this device opted out, builds `fileGenesis(projectId, path, text)` (a full Automerge document of
the text) only to learn its document id, then asks storage whether that id is stored and unadmitted. A shared file's
genesis is admitted, so the work is almost always thrown away, and it grows with the project's bytes at every start.
OP1-E1's slow opens are this: `ex0:read` at 551 ms instead of ~15 when the click lands during it (marks per run).

## 3. Design (research first)

- **C1.** Automerge exposes `getChangeMetaByHash(hash)` on its backend (`A.getBackend(doc)`, wasm `lib.rs`
  `get_change_meta_by_hash`): the change's metadata from the change graph, no operations. Measured on the same 1 MiB
  document: 0.09 ms, and the same answers as `hasHeads` on a present head, an absent head, a staged change (received,
  its dependency missing: both false), the empty list (both true) and an undecodable hash (both throw).
  Set aside: `A.getMissingDeps(doc, heads)` — as cheap, but Rust's `missing_deps_from` does not report a head that is
  staged, so it would call a peer's received-but-unapplied heads held (SI2 would show « sending » instead of
  « behind »). `holdsHeads` lives in `frontend/src/store/heads.ts`; SI2's per-snapshot cache is removed with its reason.
- **C2.** The inverse of the scan, the pattern `#purgeOrphans` already uses: list the stored document ids
  (`storage.loadKeys([])`), keep those neither admitted nor held by the repo (the exact conditions of `#hasStored`),
  read each one from its chunks without the repo, take its `origin` (the path `fileGenesis` writes), and only when that
  path is owned or opted out read the file and build its genesis, recovering it when the ids match. Same set
  recovered as before: a genesis's id derives from its change, which holds its `origin`, so a stored copy whose
  `origin` is not the path cannot be that path's genesis. Cost: the stored leftovers only (none after a clean exit).
  Storage without `loadKeys` keeps today's loop.

## 4. Gate (`gates/OP1r.toml`)

- `unit`: vitest — OP1r-H1..H4 (`holdsHeads` against `A.hasHeads` on present, absent, staged, empty; never calls
  `getChangeByHash`), OP1r-R1 (a start with no leftover reads no file), OP1r-R2 (a leftover copy still goes back to its
  file), with the existing FM1a FD-4 tests, history, SI2 and amSync suites; and no `hasHeads(` left in `src` outside
  `store/heads.ts`.
- `code-mutants`: four mutants (hasHeads back in `holdsHeads`; staged read as held; the start scan back to every file;
  the leftover's `origin` ignored), each killed by its named test.
- `perf`: EX0-E2, OP1-E1 and OP1-E2 in Chromium, three times, in an exclusive slot where `judgeBudget` judges 200 ms.
- `fe-check`, `inventory`, `simplify-report`.

WebKit: `e2e:webkit` runs in a shared slot (a container), so its numbers are reported, not judged; recorded in
`gates/OP1r/SIMPLIFY.md` after the fix. A gate that judges these budgets where they can regress (CI does not) stays
FM1a4 plan §5's point, carried here as the `perf` criterion.
