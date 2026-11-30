# PR1a — remote carets and selections drawn beside the editable text

Block PR1a (slice of PR1, rigour **standard**), gate `gates/PR1a.toml`. Defect: run 46310557155 (`ci-e2e` WebKit),
W58a-E2E « a non-member asks for an invitation, joins and can write » flaky: the joiner's text ended as
`ème.Texte du premier profil. Puis le deuxi` — the caret jumped to the line start mid-typing.

## 1. Root cause, with its proof

`remoteCursors.ts` drew another person's caret as a `Decoration.widget` and their selection as a `Decoration.mark`:
nodes **inside** `.cm-content`, the contenteditable. When the **first** remote caret a view draws lands at the start
of the line the local caret is on, WebKit misplaces at the line start the next text that arrives *without a key event*
(an input-method `insertText`: Playwright's `keyboard.insertText`, its `keyboard.type` of any non-US character such as
« è », an input method, dictation). CodeMirror's state and DOM selection are right before the insert, so it is
WebKit's insertion point, not CodeMirror's mapping.

Proof, WebKit of Playwright 1.64.1, 20 fresh pages per variant (`~/inkwell-archive/2026-11-30/pr1a-caret-repro`:
`repro/`, `layer/`, `variants/`): first caret widget at offset 0 then `insertText` **12-19/20** misplaced; then a real
key 0/20; widget mid-line 0/20; no widget 0/20; a caret already shown then moved there, re-sent, or removed and redrawn
0/20; the same caret drawn by a `layer()` **0/20**; Chromium 0 everywhere. The window is a few milliseconds:
`insertText` pipelined with the dispatch 0/20, 20 ms later 0/20, `execCommand("insertText")` 0/20. Two things close it:
Playwright's trace (on in this repo's config; it renders after each action: 0/60 traced, 13/20 untraced) and an
invalid label font (`--font-ui` undefined: 0/20). Related reports: ProseMirror « Native browser cursor jumps when there
is a widget at the same position » (https://discuss.prosemirror.net/t/native-browser-cursor-jumps-when-there-is-a-widget-at-the-same-position/1602),
CodeMirror « Inconsistent cursor position for a widget created by Decoration.replace in Chrome and Safari »
(https://discuss.codemirror.net/t/inconsistent-cursor-position-for-a-widget-created-by-decoration-replace-in-chrome-and-safari/3239).

**What redraws the line just before « è » in the app — the same cause.** The host's page never moved its caret, so
`presence.ts` had broadcast no `anchor`/`head` and the joiner drew none. The joiner's first keys reach the host, whose
`updateListener` sees `docChanged` and `sendCursor` broadcasts its caret (offset 0); the joiner's `refresh()` then adds
the caret widget at offset 0 of the line being typed, a few keys before « è ». Later re-dispatches keep an `eq` widget
and redraw nothing. (Read from `presence.ts`, not traced on the runner. In the app a presence update reaches the page
30-60 ms before Playwright can act — caret drawn at 1762 ms, `beforeinput` at 1791 ms — hence a flake, not a failure.)

## 2. Design

Draw them as CodeMirror draws the local ones (`drawSelection`): with `layer()` from `@codemirror/view`
(https://codemirror.net/docs/ref/#view.layer, `LayerMarker`, `RectangleMarker.forRange`). A layer is a `div.cm-layer`
child of `.cm-scroller`, beside `.cm-content`, `aria-hidden`, redrawn in the measure cycle: nothing enters the
contenteditable.

- `cm-remoteSelectionLayer` (`above: false`): `RectangleMarker.forRange(view, "cm-remote-selection cm-who-N", range)`
  per non-empty selection.
- `cm-remoteCaretLayer` (`above: true`): a `CaretMarker` per caret, `div.cm-remote-caret.cm-who-N` holding
  `span.cm-remote-name`, placed at `RectangleMarker.forRange` of the cursor at `head`. Positions go through CSSOM
  `element.style` properties, as `RectangleMarker` does: the page's `style-src 'self' 'nonce-…'` forbids style
  attributes and unnonced `<style>`, not CSSOM.
- `update`: when the field, the text or the viewport changed (geometry is CodeMirror's own); both layers
  `pointer-events: none`. `remoteCursorField`, `setRemoteCursors` and `presence.ts` are unchanged.

Prior art: y-codemirror.next draws remote selections in a layer (`yRemoteSelectionsLayer`, « mark and line decorations
would affect document layout ») but its caret is still a widget (`YRemoteCaretWidget`) —
https://github.com/yjs/y-codemirror.next/blob/main/src/y-remote-selections.js — the same defect class; automerge-codemirror
draws no remote cursors. Set aside: zero-width spaces around the widget (still a node in the text), moving it off the
line start (no rule: carets often sit there), `side: -1` (still inline).

## 3. Named tests (gate `gates/PR1a.toml`)

- `remoteCursors.test.ts` (happy-dom): « PR1a no remote caret, name or selection is a descendant of .cm-content »
  (R-1) and « PR1a remote carets and selections have their own layers beside the text » (R-1, R-3).
- `e2e/remote-caret.spec.ts` (`trace: "off"`), each 3 × under WebKit (first attempt) and once under Chromium:
  - PR1a-E2E1 (R-2, the behavioural proof): the real `remoteCursors()` with `drawSelection` and `tokens.css` in a bare
    page (`e2e/pages/remoteCaretPage.ts`); 20 pages: type, draw the first caret at offset 0, `insertText("è")`; every
    « è » after « deuxi ». Red before the fix: 15-20/20 per run in WebKit.
  - PR1a-E2E2 (R-2 and R-1 in the app): W58a's order with two instances, Bob inserting as Alice's first caret is drawn;
    text and « nothing remote inside `.cm-content` » asserted separately (red before the fix: structural only).
  - PR1a-E2E3 (R-1, R-3): a selection 6..16 and its named, coloured caret in their layers at `coordsAtPos` (±3 px).
- No regression: W58a-E2E 3 × WebKit and Chromium; `collab.spec.ts`. `structure`: `layer(`, both layer classes, no
  `Decoration.`, `WidgetType` or `EditorView.decorations` in `remoteCursors.ts`.
- Reviewed before the freeze by Gemini (`agy`): E3, the wider `structure`, `--diff-filter=d` and cap headroom applied.
