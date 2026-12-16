# E2E4d — two gestures lost to a racing update (N29, UX-L3-6)

Tier: standard (no automatic multi-device write; the change is in how the editor shows the document and in a status
bar layout). Gate: `gates/E2E4d.toml`. Origin: GitHub run 49698038233, N29 and UX-L3-6 failed once each on WebKit,
never on the six earlier `main` runs; measured unrelated to FM1b-5 (gates/FM1b-5b/GITHUB.md). The block's first
framing (« a gesture made while the WebKit page starts ») is refuted below.

## 1. Causes, with their proof

**N29: an explicit completion is aborted by a reconcile that changes nothing.** [E2E4d]
`applyAmPatchesToCm` (`frontend/src/editor/amPatches.ts`, vendored from automerge-codemirror 0.2.0, which still does
the same upstream) ends with `view.dispatch({ selection, annotations: reconcile })`, whatever the patches, even none.
`@codemirror/autocomplete` (`getUpdateType`, dist/index.js 949-960) classes any transaction that sets a selection and
is not `input.type` as `Reset`: every running query is aborted and every source goes back to inactive. The reconcile
runs when the document handle reports heads other than the editor's (`amSync.ts` `onChange` → `reconcile`), which is
what happens after the deferred typed write. If that lands between Ctrl+Space and the language server's reply, the
reply is thrown away.
Evidence (scratchpad harness, Chromium under 2×nproc busy loops, the served chunk rewritten to log; no tracked file
touched): 9 failures in 45 runs under load, 0 in 44 idle, 0 in 20 with 1.5 s between typing and the key. In every
failure the request was sent, answered with 3 items, and every client guard held (generation, revision, version
equal); the reconcile pair (no change, then `sel` set) fell between `complete-start` (explicit) and the reply,
CodeMirror's abort callback fired at once, and `complete()` received its items with `aborted: true`. The passing
runs had no reconcile in that window. Timeline (ms): 3492 key, 3502 complete-start, 3503 request, 3587-3588 reconcile
with selection, 3588 abort, 3617 reply with 3 items, no tooltip.
The same rule hurts people beyond the test: Ctrl+Space right after typing does nothing on a slow machine, and every
reconcile, a peer's patch included, ends on a selection transaction that resets the list (`Reset`), where a change
away from the cursor alone would only restart a running query (the source stays pending and is asked again,
dist/index.js 1152-1179) and leave an open list in place.

**UX-L3-6: the problems counter changes width under the pointer.**
The counter (`frontend/src/ext/typst/native/status/Problems.svelte`) shows « Aucun problème » (wide) or icons and
counts (narrow). It is the first item of the bar's end group (`STATUS.end`, `frontend/src/extensions/manifest.ts`),
which is end-aligned, so its left edge moves with its own width and with every item to its right: « Non enregistré »
leaving on Ctrl+S, the caret and word count while typing, the page count (review round 1, finding 1). The failing trace: the click point
(1058.8, 882) was computed on the wide box (x 998.5, width 120.5, `data-errors=0`); the compile result landed inside
the 32 ms click (379774 to 379806); after it the counter was narrow (about x 1095 to 1120) and `problems.show()` never
ran. A person aiming at the counter as a compile ends misses it the same way.
Not proven: whether mousedown or mouseup hit outside (WebKit does not start on this Fedora); both are removed by the
fix, which keeps the box still.

## 2. Fixes at the root

1. `applyAmPatchesToCm` dispatches the selection only when it differs from the editor's (`EditorSelection.eq`); the
   per-patch dispatch is unchanged. A patch that moves the cursor still sets it (and, touching the completion range,
   still resets it, as CodeMirror means); a reconcile that changes nothing, or a patch elsewhere that leaves the
   selection where CodeMirror's own mapping puts it, no longer aborts anything.
   Set aside: `complete()` waiting for `whenTypedWritten` (the reconcile comes from the document's change event, not
   from the typed write, and a peer's patch would still close the list); a `Reset`-proof annotation (CodeMirror has
   none; the rule reads `tr.selection`).
2. The counter is anchored and keeps one box. Anchored: the problems group moves to the bar's start, before
   presence (`STATUS.start` = problems, presence), so nothing before it changes its x; the design spec already lists
   it first « de gauche à droite » (§4.17), and VS Code keeps its problems counter at the left of its status bar for
   the same reason (workspace-wide items left, the active file's right). One box: its minimum width is the width of
   « Aucun problème », reserved by an invisible `::after { content: attr(data-reserve); visibility: hidden; height: 0 }`
   in the same grid cell, so no hidden text enters the DOM (`textContent` and the tests reading « Aucun problème »
   as the clean-compile signal stay exact; review round 2, finding 1) (the known
   pattern against layout shift: reserve the space of content that changes, web.dev « Optimize Cumulative Layout
   Shift »). Counts wider than « Aucun problème » still widen it, to the right, away from its anchor. Written as ST-4
   in `docs/design/spec.md` §4.17; choice in `docs/autonomous-decisions.md`.
   Expectations rewritten by ST-4 (the order they pin changes, nothing they prove is dropped):
   `frontend/e2e/ex0c1.spec.ts` EX0c1-E2 (status items left to right), `src/ui/command/locations.test.ts` (STATUS
   groups, the narrow-rule map, the status items); the narrow rule `text` moves with the group (ST-3 kept);
   `src/ext/typst/inkwell-plugin.json` declares the problems item on side `start`; the compile list's `MenuButton`
   opens with `align="start"` at the left edge; `StatusBar.svelte`'s comment says what sits on the left.
   The move is visible: `ux-walkthrough` before the merge, and a line on the R1 session list.
   Set aside: every end item reserving its widest state (the caret and word count change on each keystroke, an item
   appears and leaves with its `when`: no fixed width holds), and a fixed pixel width (breaks with the language).
   Found by the first candidate run (49731159494, UX-L3-2 on WebKit, replayed locally with `mise run e2e:webkit`):
   with the problems panel open the bar is 456 px in a 1100 px window, and the reserve (127 px against 45 px for
   « 1 » with its icon) pushed the caret's text over the word count. The narrow form (text and reserve gone) was keyed
   on the window alone (`@media` ≤ 900 px) while a bar squeezed by the side panels is as short of room; it now holds
   under the bar's existing `@container` ≤ 640 px rule too, so the squeezed counter is the icon alone, still first at
   the left edge (a click aimed at it stays inside). Set aside: shrinking the reserve to the error state's width
   (« Aucun problème » would then move the presence item, the very shift ST-4 removes).

## 3. Proof (gate `gates/E2E4d.toml`)

- Vitest `frontend/src/editor/amPatches.e2e4d.test.ts`, a real `EditorView` with `autocompletion()` and a source that
  answers on a promise the test resolves:
  E2E4d-1 an explicit query already running (its source called, its promise open) survives a reconcile with no
  patch: no transaction is dispatched, and once the source answers its options are the current completions
  (`currentCompletions`, `completionStatus` "active"; waits by `vi.waitFor`, no sleep);
  E2E4d-2 a peer's insert before the cursor, away from the word, keeps an open list open and shifts the cursor;
  E2E4d-3 an insert at the cursor still moves it after the inserted text (the existing mapping, `assoc` 1);
  E2E4d-4 a peer's insert away from the cursor while a query runs: the options still show (the source asked again);
  E2E4d-5 the status bar's start holds problems then presence, its end no problems group (`STATUS`).
- Three mutants (`frontend/src/editor/e2e4d.mutants.toml`): the unconditional selection dispatch back (killed by
  E2E4d-1, 2 or 4); the final dispatch removed (killed by E2E4d-3); the mapping's `assoc` flipped to -1 (E2E4d-3).
- e2e Chromium: E2E4d-E1 (`frontend/e2e/ux/l3.spec.ts`) the counter's box (x, width within 0.5 px) is the same in
  « Aucun problème », one error, one error and one warning, before and after Ctrl+S takes « Non enregistré » away,
  and after typing changes the word count; with an error its text no longer holds « Aucun problème »; a Shift+click
  at the first state's centre after the error shows opens « Problèmes »; N29, UX-L3-6 and EX0c1-E2 (the order
  rewritten) pass.
- Under load: `frontend/e2e/stress/n29-load.spec.ts` runs N29's sequence 60 times in fresh contexts with 2×nproc busy
  loops; zero failures. Red first: the same spec on the unfixed `amPatches.ts`, recorded in the gate's header before
  the freeze (the diagnosis harness gave 9 in 45; 60 clean runs at that rate would happen with p ≈ 2e-6).
- GitHub candidate run (`candidate/e2e4d*`): every job green, N29, UX-L3-6 and E2E4d-E1 passed on WebKit at the first
  attempt, no flaky test in any shard.

## 4. Sources

- @codemirror/autocomplete 6.x, `getUpdateType` and `ActiveSource.update` (installed dist/index.js 949-960,
  1152-1158); CodeMirror reference manual, `EditorSelection.eq`.
- automerge/automerge-codemirror v0.2.0 `src/amToCodemirror.ts` (2025-07-21, the same final dispatch).
- web.dev, « Optimize Cumulative Layout Shift » (reserve space for content that changes size).
- VS Code UX guidelines, « Status Bar » (code.visualstudio.com/api/ux-guidelines/status-bar): two groups, the left one for the
  whole workspace (where VS Code puts its problems counter), the right one for the active file.
- Diagnosis logs: `~/inkwell-archive/2026-12-16/E2E4d/` (copied from the session scratchpad at the freeze).
