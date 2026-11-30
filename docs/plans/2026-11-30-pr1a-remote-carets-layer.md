# PR1a — remote carets and selections drawn beside the editable text

Block PR1a (slice of PR1, rigour **standard**), gate `gates/PR1a.toml`. Defect: run 46310557155 (`main`, `42f0da9`,
`ci-e2e` WebKit), W58a-E2E « a non-member asks for an invitation, joins and can write » flaky: the joiner's text
ended up as `ème.Texte du premier profil. Puis le deuxi` — the caret jumped to the line start mid-typing.

## 1. Root cause, with its proof

`frontend/src/editor/remoteCursors.ts` draws another person's caret as a `Decoration.widget` (a `span.cm-remote-caret`
holding its name label) and their selection as a `Decoration.mark`: both are nodes **inside** `.cm-content`, the
contenteditable. When such a widget is added or moved to the **start of the line** the local caret is on, WebKit's
next text insertion that arrives *without a key event* (an `insertText` input: Playwright's `keyboard.insertText`,
and `keyboard.type` for any character outside the US layout, such as « è »; an input method; dictation) goes to the
line start instead of the caret. CodeMirror's state and DOM selection still say the right place before the insert
(probe: `state 38 dom #text@38` before and after the widget), so the jump is WebKit's own insertion point, not
CodeMirror's mapping.

Proof — the minimal repro `~/inkwell-archive/2026-11-30/pr1a-caret-repro/repro` (CodeMirror 6.43.15 as pinned, no app
code; WebKit of Playwright 1.64.1 in its official container), 20 fresh pages per variant, after typing
`Texte du premier profil. Puis le deuxi` at the end:

| Variant (WebKit) | misplaced |
|---|---|
| caret widget added at offset 0 of the line, then `insertText("è")` | **12/20** (16/20 in the first session; `probe.mjs`: 6/10) |
| same widget, then a real key `e` | 0/20 |
| widget at offset 6 (mid-line), then `insertText` | 0/20 |
| no widget, `insertText` | 0/20 |
| caret drawn by a `layer()` at offset 0 (the design below; `…/pr1a-caret-repro/layer`), then `insertText` | **0/20** |

What triggers it, narrowed (`…/pr1a-caret-repro/variants`, 20 pages each): the **first** remote caret the view ever
draws, at a line start — on line 1 7/20 and 5/20, at line 2's start 6/20; a caret already shown and then moved there
(from the line's end, or from another line), re-sent unchanged, or removed and drawn again: 0/20 each. Chromium:
0 misplaced in every variant. Prior reports of the same class (native caret moved by a widget at the
caret's line or position): ProseMirror « Native browser cursor jumps when there is a widget at the same position »
(https://discuss.prosemirror.net/t/native-browser-cursor-jumps-when-there-is-a-widget-at-the-same-position/1602),
CodeMirror « Inconsistent cursor position for a widget created by Decoration.replace in Chrome and Safari »
(https://discuss.codemirror.net/t/inconsistent-cursor-position-for-a-widget-created-by-decoration-replace-in-chrome-and-safari/3239).

**What redraws the line just before « è » in the app — same cause.** In W58a the host's page never moves its caret,
so `presence.ts` has broadcast no `anchor`/`head` for it and the joiner draws no caret for the host. The first
keys the joiner types reach the host; the host's `updateListener` sees `docChanged` and `sendCursor` broadcasts its
caret (still offset 0); the joiner's `refresh()` then dispatches `setRemoteCursors` and the caret **widget is added at
offset 0 of the very line being typed**, a few keys before « è » (the first non-US character, sent by Playwright as
`insertText`). That is the repro's trigger exactly; the later re-dispatches on each own keystroke
(`handle.on("change")` → `refresh`) keep an `eq` widget and redraw nothing. This order is read from `presence.ts`, not
traced on the runner.

**The window, measured (WebKit, 20 pages each).** Only an `insertText` that comes a few milliseconds after the
drawing is misplaced: sent with the same message batch (pipelined) 0/20, after the dispatch's reply 12-19/20, 20 ms
later 0/20; `document.execCommand("insertText")` at any moment 0/20 (only the input-method path is affected). Two
things close the window, which is why the first in-app replays saw almost nothing: (1) Playwright's trace
(`trace: "retain-on-failure"`, on in this repo's config) snapshots the page after every action, a rendering pass — the
same bare page gave 13/20 untraced and 0/60 traced; (2) the label's font: with `--font-ui` undefined (a bare page
without `tokens.css`) the `font` shorthand is invalid and nothing is misplaced (0/20; 10-13/20 once the token is
there). In the app, a presence update reaches the joiner's page 30-60 ms before Playwright can answer (probed: caret
drawn at 1762 ms, `beforeinput` at 1791 ms), so the in-app replay depends on that latency.

## 2. Design

Draw remote carets and selections the way CodeMirror draws the local ones since `drawSelection` moved to layers:
with `layer()` from `@codemirror/view` (reference: https://codemirror.net/docs/ref/#view.layer, `LayerMarker`,
`RectangleMarker.forRange`). A layer is a `div.cm-layer` appended to `.cm-scroller`, a sibling of `.cm-content`,
`aria-hidden="true"`, positioned in document coordinates and redrawn in CodeMirror's measure cycle — nothing is
inserted into the contenteditable, so WebKit's insertion point is never disturbed.

- `cm-remoteSelectionLayer` (`above: false`): `RectangleMarker.forRange(view, "cm-remote-selection cm-who-N", range)`
  for each non-empty remote selection, behind the text.
- `cm-remoteCaretLayer` (`above: true`): one marker per remote caret, a custom `LayerMarker` whose `draw()` returns a
  `div.cm-remote-caret.cm-who-N` positioned from `RectangleMarker.forRange` of the empty range at `head`, holding the
  `span.cm-remote-name` label (colours by class; the position through CSSOM `element.style` properties, which the
  page's `style-src 'self' 'nonce-…'` allows, unlike a `style` attribute — the way `RectangleMarker` already places
  `drawSelection`'s markers in the app).
- `update(u)`: redraw when the field changed, the document changed or the geometry changed (`docChanged`,
  `u.startState.field(remoteCursorField) !== u.state.field(remoteCursorField)`, `geometryChanged` is handled by
  CodeMirror itself). `remoteCursorField` and `setRemoteCursors` are unchanged; `presence.ts` is untouched.
- The name label keeps `pointer-events: none`; the theme keeps the colour slots `cm-who-N` and the label's look.

Prior art: y-codemirror.next draws remote **selections** in a layer (`yRemoteSelectionsLayer`, `cm-ySelectionLayer`,
`above: false`, « mark and line decorations would affect document layout ») but still draws the **caret** as a widget
(`YRemoteCaretWidget`, `Decoration.widget`) — https://github.com/yjs/y-codemirror.next/blob/main/src/y-remote-selections.js.
Its caret widget is the same defect class; this block goes one step further and takes the caret out of the text too.
automerge-codemirror has no remote-cursor drawing (presence is the app's). Alternatives set aside: zero-width spaces
around the widget (the CodeMirror forum's workaround; still a node in the text, and a selection hazard), moving the
widget off the line start (offset 6 gave 0/20 but is no rule: a person's caret is often at a line start), a
`Decoration.widget` with `side: -1` (still inline).

## 3. Named tests (gate `gates/PR1a.toml`)

- `frontend/src/editor/remoteCursors.test.ts` (happy-dom):
  - « PR1a no remote caret, name or selection is a descendant of .cm-content » (R-1; red today: the widget and the mark are inside);
  - « PR1a remote carets and selections have their own layers beside the text » (R-1, R-3; red today: no layer).
- `frontend/e2e/remote-caret.spec.ts` (`trace: "off"`, see §1):
  - « PR1a-E2E1 text inserted right after the first remote caret is drawn at its line start lands at the caret »
    (R-2, the behavioural proof): the real `remoteCursors()` (plus `drawSelection`, line wrapping and the app's
    `tokens.css`) in a bare page bundled from `e2e/pages/remoteCaretPage.ts`; 20 fresh pages: type the line, draw one
    remote caret at offset 0 (`setRemoteCursors`, as `presence.ts` does), `insertText("è")`; every « è » must follow
    « deuxi », and the caret must have been drawn. Red today in WebKit: 17-18/20 misplaced per run; 0 in Chromium.
  - « PR1a-E2E2 in the app, text inserted when another person's caret first appears on its line lands at the caret »
    (R-2 in the app, R-1 in the app's page): Alice and Bob paired, pages closed; 4 rounds in which Bob, on a fresh page,
    types the line, Alice opens hers (caret at the document start, Ctrl+Home), Bob's page resolves as that first caret
    is added to its DOM and Bob inserts « è » at once; Bob's text must be `… deuxième.`, and nothing remote is inside
    `.cm-content` (a separate assertion). Its position at the drawing is not asserted (a measure taken in the
    MutationObserver was unreliable in Chromium); measured red: 0 of 12 rounds misplaced (the 30-60 ms latency), 12 of
    12 on the structural assertion — the behavioural red is E1's.
  - « PR1a-E2E3 another person's selection and named caret are drawn beside the text, in their colour, where they are »
    (R-1, R-3, in the bare page): a selection 6..16 — `.cm-remoteCaretLayer > .cm-remote-caret` with a `cm-who-N` class
    and the name « Premier », at `coordsAtPos(16)` (±3 px); `.cm-remoteSelectionLayer > .cm-remote-selection` with its
    slot, from `coordsAtPos(6)` to `coordsAtPos(16)`; nothing remote inside `.cm-content`. Red today: no layer.
  - Both 3 × under WebKit, first attempt only, and once under Chromium.
- No regression: both W58a-E2E tests 3 × under WebKit and once under Chromium; `collab.spec.ts` (named carets).
- `structure` (static, comments stripped): `layer(` and both layer classes in `remoteCursors.ts`, no `Decoration.`, `WidgetType` or `EditorView.decorations` left.
- Review: Gemini (`agy`, 2026-11-30) on this plan and the gate before the freeze; applied: E3 (selection and caret geometry), `structure` loosened and widened, `--diff-filter=d`, caps with headroom, E2's claim corrected; set aside: keying Vitest results by full name (the named titles are unique).
