# OP1 — /simplify review of the block's diff

Scope: the whole OP1 diff on 262a8d1 (webview open path, PendingText, viewers, FileDocs, the one-time purge, Go's
LoadKeys store op, tests). Checklists: reuse, simplification, efficiency, altitude; go-style-guide, vuln-guard,
secret-guard for the Go part.

## Applied

- One pending abstraction (`store/pendingText.ts`) serves both views: the sheet through `pendingPort`
  (`editor/csv/sheetDoc.ts`) and the text editor through `createEditor` (a compartment that switches from the pending
  text to `amSync` once the document is built). No second queue, no per-view copy of the build.
- `amSync` gained `from` (the heads the editor's text is at) instead of a second reconciliation path; its size gate
  and `collectEdits` are exported and reused by the pending editor, not copied.
- The genesis keeps its document (`Genesis.doc`); its change bytes are encoded lazily (getter), so no caller pays
  0.3 s to open, and `seedGenesis` loads `A.save(doc)` (one pass) instead of re-applying the change op by op.
- `openGenesis` reads storage through the public API only (the adapter's `loadRange`, then `repo.find`); the @hidden
  `repo.storageSubsystem` and `handle.update` left `store/genesis.ts` (decision 2).
- The purge reads candidate copies from the storage itself (`loadRange` + `A.loadIncremental`), never through the
  repo: a first version used `repo.find` + `repo.delete`, and the synchronizer re-created the deleted handle
  (`loading`), which then broke `repo.flush` at shutdown. Removed with `removeRange`.
- The pending build waits for the view's first paint (`PendingText.shown()`), not only for idle time: idle time
  came before the grid's first paint (the grid parses in a worker), and the build delayed it (1.4 s measured).
- Removed: an unused import (`stringifyAutomergeUrl`), the temporary e2e diagnostics (long-task observer, step log).
- `FileDocs.open` leaves a pending file opened before when another file (or main.typ, `FileDocs.leave`) is shown:
  its build never runs for nothing (OP1-T2 found it: a held file returned before the leave).

- The ED1 suites call `docs.open(path)` as before: the test kit's FileDocs (`ed1kit.KitDocs`) also takes a path
  alone, reads it from the device's disk and asks for the document; the production signature stays `open(path,
  text)`. `files.bench.test.ts` (ED1-B1's frozen limits) is unchanged, as the gate's `map` requires.
- The open marks find a table by its grid (only a file opened from the panel shows one) and a text by its editor,
  named by its file (`data-file`); the sheet's section is left as it was (its UX element is pending, H-2).

## Discarded

- A single `openFile` helper replacing `docs.open` in the ED1 suites: kept as a test helper (`ed1kit.openFile`), the
  production signature `open(path, text)` takes the text the workspace already read (one read).
- Provisional anchors in PendingText (`~k:pos`) look like extra code; they are what keeps the sheet's undo right for
  an action made before the document exists (SheetDoc takes anchors right after each change).

## Mutants

- `ed1.mutants.toml` M2 (ED-1, the genesis actor kept for the next change): its anchor moved with the code (the
  stored-copy merge left `openGenesis`); same rule mutated on the seeding line (`seedGenesis`: the handle's document
  takes aF). Applied by hand: killed by ED1-T1, OP1-T2, OP1-T3, OP1-T4. Every other ED1 anchor still found once.

## Changed tests (named)

- ED1-C1 passes the storage to `openGenesis` (the stored copy is read through the repo; no @hidden API); its
  assertions are unchanged. The ED1 suites open files through `ed1kit.openFile` (text read, then `open(path, text)`,
  document asked for as a first keystroke would).
- OP1-E2's file is notes as people write them (headings, short paragraphs, lists): one paragraph of 1 MiB costs
  178 ms in the Markdown grammar when it arrives (`setLanguage`, profiled), before and after OP1 (→ G-0c residual).

## Out of the gate's criteria, run by hand

- Go: `KV.Keys` and the store op `OpLoadKeys` (19), for the purge (a key list, never a value); `go test
  ./internal/store/ ./internal/bridge/` green. The gate has no Go test criterion; CI runs them on push.

## Residuals

- Pre-existing @hidden automerge-repo calls kept as the gate allows: `store/merge.ts` and `editor/amSync.ts`
  (`handle.update`), and `repo.removeFromCache` in `FileDocs.release` (→ COH1c).
- The first keystroke that races the idle build waits for it (≈ 0.6 s on 1 MiB): OP1-E3 measured 0 ms on both engines
  (the build was done before the keystroke); the race itself is held by OP1-T3 (→ G-0c removes it).
- D3 (WebKit, a published file reopened after a reload: 2.6 s before OP1): 116 ms now (OP1-E1), within budget; its
  cause was not isolated on the old code [done].

## Cross-family review (DeepSeek), answered by tests

- 1 confirmed, fixed at the root: a FileDocs stopped (page closing, project change) aborted the build even with
  edits waiting, so a keystroke typed before the document existed was never stored. The build now never stops while
  an edit waits, and `FileDocs.written()` (awaited by `saveNow`, `saveForClose` before its strict flush, and
  `stop` before the repo shuts down) resolves once those edits are in a document. « OP1 review 1 » fails on the
  previous code and passes now.
- 2 refuted: a view left with an edit waiting keeps building, registers as the opened file and publishes on its path;
  « OP1 review 2 » passes on the previous code too.
- 3 refuted: the purge checks again, right before `removeRange`, that no node names the copy and no handle holds it;
  « OP1 review 3 » (the file opened during the idle wait) passes.
- 4 refuted: `decodeKeys` grows its array one decoded key at a time and throws at the first missing byte;
  « OP1 review 4 » passes.

## SAV-03b (gate Chromium e2e), root cause and fix

- Evidence (`~/inkwell-archive/2026-12-04/op1-sav-run6`, trace network log): the last keystroke was in the document
  before pagehide and the store write was started during it, but its POST to `/wails/stream/send` ended with status
  −1: the browser cancelled the in-flight request when the page navigated, so Go never applied it. Main without OP1:
  0/5 losses in the same criterion; with OP1 more store requests are in flight at a page's start (the purge), which
  makes the overlap more likely. The cause is the page→Go transport, not `saveNow`'s order nor the Go store stream.
- Tried and removed (`patches/@wailsio__runtime@3.0.0.patch`, integrator's decision: no proven gain): stream
  sends use `keepalive: true` while their bodies fit the 64 KiB in-flight budget, the standard way for a request to
  outlive its document (Fetch Standard, keepalive flag, https://fetch.spec.whatwg.org/#request-keepalive-flag; MDN,
  RequestInit.keepalive, https://developer.mozilla.org/en-US/docs/Web/API/RequestInit#keepalive); a bigger body is
  sent as before. Its tests failed on the unpatched runtime; patch, pnpm entries and tests are removed. Nothing sent
  upstream (→ UP1, the user's decision).
- Not sufficient: SAV-03b still failed 1 of 5 exact `e2e` runs with the patch (`op1-ka-run5`: the old page's last
  store POST again ends −1). Wails' Go side retires a page's stream session as soon as the reloaded page's first poll
  arrives (`pkg/application/stream.go`, `sessionWithAdmission`, the generation watermark), so a frame of the old page
  that reaches Go after that poll is refused whether or not it was keepalive. The loss stays open for a decision of
  the integrator (→ OP1).
- Fix at our layer, independent of the transport (integrator's decision): a write-ahead journal in the page
  (`frontend/src/store/journal.ts`). Each document's baseline is the heads it had just before a `repo.flush` that
  resolved (storage acknowledged it, the store's owed writes awaited with it); it starts at the heads loaded and
  advances with every save and an idle flush at most every 10 s while a document changed. In `pagehide`,
  synchronously, `A.saveSince(doc, baseline)` of every changed document goes to `sessionStorage` (kept across a
  reload of the same tab), keyed by project id; at the next start, before any view opens, it is applied
  (`repo.find`, then `repo.import` with the document id: Automerge's `loadIncremental`, idempotent), stored by a
  flush, then cleared; a journal of another project is never read. Past 4 MiB of journal the most recently changed
  documents are kept and the others counted in a console warning: those documents rely on the store alone, as
  before OP1. Sources: MDN, Window: pagehide event (https://developer.mozilla.org/en-US/docs/Web/API/Window/pagehide_event);
  web.dev, Page Lifecycle API (https://developer.chrome.com/docs/web-platform/page-lifecycle-api), save state on
  pagehide/visibilitychange; MDN, Window.sessionStorage
  (https://developer.mozilla.org/en-US/docs/Web/API/Window/sessionStorage); Automerge, saveSince / loadIncremental
  (https://automerge.org/automerge/api-docs/js/functions/next.saveSince.html). Tests « SAV-03b journal: … » (replay
  once, cap, wrong project, baseline after a resolved flush; `src/store/journal.test.ts`), absent before.
- Gate 3 (WebKit OP1-E2 p95 203 ms): the journal touched the open path. A document with no baseline (the viewed
  1 MiB file's seeded document, every document loaded since the page started) counted as changed: the idle flush
  saved it every 10 s and `pagehide` journaled it whole, replayed at the next start. Paired WebKit runs, OP1-E2 p95,
  5 each: journal on 110, 105, 190, 120, 178 ms; journal off 120, 117, 117, 118, 115 ms. Fix: a baseline is taken
  when a document is loaded from storage (the repo's public `doc-metrics` « doc-loaded ») and when a file's genesis is
  seeded (`FileDocs` `onSeeded`, derivable from its text): a document only viewed is never journaled nor flushed for
  nothing. After: 73, 76, 128, 114, 128 ms; EX0-E2 / OP1-E1 / OP1-E2 × 3: 169/136/92, 190/159/98, 173/152/79 ms.
  Test « SAV-03b journal: a document only viewed (…) is never journaled ».
