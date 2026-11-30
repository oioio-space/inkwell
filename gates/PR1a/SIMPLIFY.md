# /simplify — PR1a

Diff: main (6b5933d, the frozen gate and plan)..working tree, 5 files: `frontend/src/editor/remoteCursors.ts` (the fix),
`frontend/src/editor/remoteCursors.test.ts`, `frontend/e2e/remote-caret.spec.ts`, `frontend/e2e/pages/remoteCaretPage.ts`,
`docs/plans/2026-11-30-pr1a-remote-carets-layer.md` (trimmed to two pages).

Reviewer: four parallel review passes (reuse, simplification, efficiency, altitude; Sonnet), findings judged and applied
by the session (Opus).

## Applied

- `CaretMarker` held its own `left`/`top`/`height` and re-implemented `RectangleMarker`'s placement, `eq` and `update`
  (reuse + simplification): it now wraps the `RectangleMarker` that `forRange` measures (class `cm-remote-caret
  cm-who-N`) and only appends the name label; `eq`/`update` delegate to it. Three fields and a hand-kept geometry list gone.
- The layers' `update` predicate (`docChanged || viewportChanged || field changed`) reduced to « field changed »: an
  edit maps the cursors, so it changes the field too; geometry and DOM updates are CodeMirror's own redraw triggers.
- `remote-caret.spec.ts`: the page bundle is built once per worker (memoized promise), not once per test (E1 and E3
  each ran a Vite build).
- `remote-caret.spec.ts`: E1 types with `typeAtEnd` from `e2e/helpers.ts` instead of re-implementing it.
- The page's API typed once: `Pr1a` exported from `pages/remoteCaretPage.ts`, one `WithPr1a` cast in the spec instead of
  four hand-written, diverging casts (`?.`, `unknown`).
- `remoteCursors.test.ts`: `try`/`finally` around each test replaced by one `afterEach` that destroys the view.

## Set aside

- `updateOnDocViewUpdate: false` on both layers (efficiency: skip a measure on every DOM update): wrong for this
  editor — another extension's decoration (highlight, diagnostics, own-typing marks) can move text sideways without a
  height change, which only the DOM-update redraw catches; CodeMirror's own `drawSelection` layers keep it. Same cost
  as the local caret's layer.
- `marginLeft: -1px` on `.cm-remote-caret` called a leftover: it still centres the 2 px border on the character
  boundary, as CodeMirror's `.cm-cursor` margin does.
- Drop E2's MutationObserver choreography or fold E2 into W58a (simplification, altitude): PR1a-E2E2 is named by the
  frozen gate; it keeps W58a's order in the app and R-1 on the app's page. Its cost is about 35 s per run.
- A fresh browser context per E1 trial (efficiency): a fresh page with no remote caret ever drawn is the trigger; a
  context costs milliseconds next to the trial.
- E1 built from the app's own editor-extension assembly instead of `[remoteCursors(), drawSelection(), lineWrapping]`
  (altitude): `setup.ts` builds the editor from a live session (handle, presence, bridge); exporting a session-free
  builder is a refactor outside this block. E2 covers the real stack.
- The trace setting as a named Playwright project instead of a file-level `test.use({ trace: "off" })`, so a later
  config change cannot silently turn E1 into a green no-op (altitude) → PR1.
- A repo-wide guard banning inline widgets (`Decoration.widget`, `WidgetType`) in editor code that might sit at a
  local caret, beyond `remoteCursors.ts` (altitude; none exists today under `frontend/src`) → PR1.

## Verified

- Touched unit tests (`remoteCursors.test.ts`, `amSync.test.ts`, `keytables.test.ts`, `ex0c3.test.ts`): 43/43 passed;
  Biome and svelte-check clean.
- `structure` and `docs` criteria green.
- E1–E3 3 × under WebKit, first attempt (E1: 0/60 misplaced after the fix, 15-20/20 per run before it); E1–E3,
  both W58a-E2E and `collab.spec.ts` once under Chromium; both W58a-E2E 3 × under WebKit — before and after the
  simplifications above (inner loop, not the full gate).
