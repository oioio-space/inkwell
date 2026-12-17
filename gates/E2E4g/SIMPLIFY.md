# E2E4g — /simplify report

Reviewer: Claude Opus 5.5 (integrating session), after four Sonnet cleanup reviews (reuse, simplification, efficiency,
altitude) of the whole block diff (`frontend/src/ui/shell/windowState.ts`, `HeaderBar.svelte`, `App.svelte`,
`LocationBar.svelte`, `LocationMenu.svelte`, `PanelSide.svelte`, `PeopleStack.svelte`, `frontend/e2e/ux/e2e4g.spec.ts`,
`frontend/e2e/shell.spec.ts`, `frontend/e2e/ex0c1.spec.ts`, `docs/ux/inventory/shell.toml`).

## Applied

- **Mutant catalogue (found in the integrator's read, not by the reviewers):** the `both` anchor was written on one line
  while the formatter splits `openOverlay`'s return over two, so it matched nothing and the gate's `code-mutants`
  would have refused the catalogue. Anchored on the return line itself; `twice` anchored on the single filter
  expression. All seven anchors now match once.
- The header's height is one token, `--hb-h` in `theme/tokens.css`, read by `HeaderBar` (`height`), the files
  overlay (`PanelSide`) and its scrim; the per-column copy and the fallback are gone.
- The hidden status text uses the global `.sr-only` instead of a local copy of its declarations.
- `HeaderBar`'s `drawing` list (a second, drawing-order copy of `headerOrder`) is gone: the menu's extras are taken in
  the fit's order, which gives the same people-then-Relire order.
- `headerExtras` filters once (`id !== STATUS_TEXT && !mainIds.includes(id)`).
- `toggleSidebar` asks `sidebarOpen` (which already reads the state that applies) and calls `openFiles` or the new
  `closeFiles`, instead of testing `sidebarToggle` twice.
- The Escape handler finds the overlay from the focus (`closest("aside.overlay")`) and branches once, instead of
  looping over both sides with selector tables.
- `LocationBar` computes `data-fit` once per item (`{@const}`); `LocationMenu` drops guards that `MenuButton` already
  gives (its children render only when open).

- **After the walkthrough (`docs/ux/walkthrough-2026-12-16-e2e4g.md`), written and read by the integrator:**
  UX-E2E4g-1 and -2 had one cause, the overlays neither took the focus nor let it go: opened, the focus stayed on the
  header button (Escape then did nothing) and Tab reached what they cover. Below 900 px an overlay now takes the focus
  as it opens (`PanelSide`'s `takeFocus`: its selected tab or first control), Escape closes it from inside or from the
  header, and a focus moving to what it covers closes it (one `focusin` listener in `App.svelte`, as a collapsed
  `AdwOverlaySplitView` hides its sidebar when the content takes the focus); the files overlay follows the header in
  the document order. Making the covered area `inert` was set aside: a problem chosen in the drawer sends the focus to
  the text, which `inert` would refuse. The first run of this showed one more cause: `MenuButton` gives the editor the
  focus back on Escape (UI-03), and inside an overlay the editor is covered, so one Escape closed the menu and the
  overlay (E2E4g-4 red). Inside an overlay the menu now gives the focus back to its own button (APG menu button);
  elsewhere UI-03 holds.

- **The header's fit runs in the next frame** (same cause as E2E4f2, `docs/plans/2026-12-16-e2e4f2-main-webkit.md`): the
  observer's callback requests one animation frame and `refit` runs there, outside the delivery; the frame is cancelled
  on teardown. A shared helper with the status bar is set aside below.
- **One rule for where the focus goes back** (`ui/shell/focusBack.ts`). E2E4g-4 failed under both engines once the
  tree was final: « À propos », opened from the main menu over the files overlay, gave the focus back to the covered
  text on closing (`session.focus()`), which the overlay's focus rule then closed (probe: focus events and the
  overlay's removal logged, the same with and without the frame deferral, so not caused by it). The fallback was
  repeated in four places (MenuButton, AboutDialog, `giveFocusBack` of the palette and the shortcuts window,
  Preferences); each now calls `focusBack()`: into the open overlay, else to the text. Opening a file keeps
  `session.focus()`, which closes the overlay on purpose. `PanelSide`'s focus on opening uses the same `focusInto`.
  Unit tests E2E4g-5u to 7u. [done]
- **The two dialogs whose close changed are named** (`about.dialog`, `prefs.dialog`, as `share.dialog`): the
  pending list of unnamed elements only shrinks (H-2), and a changed unnamed site counts as a new one; the inventory
  (`docs/ux/elements/static.json`, `pending.json`) is regenerated with the moved lines of `PanelSide`.
- **E2E4g-4 brings its own file.** Its « menu inside the overlay » step used the first file's actions menu, which
  main.typ never has: it passed only after specs that left other files (Chromium gate order) and timed out alone
  (WebKit). It now writes `e2e4g-notes.md` next to main.typ and removes it at the end; 10 of 10 alone under Chromium
  and WebKit (two repeats).

- **E2E4g-1 holds its own checks** (after the first gate run): the frozen e2e criterion reads each test's body for
  its hit-test and the controls it names; the header audit (`headerFaults`, `drawnCommands`, `audit`), used by
  E2E4g-1 alone, moved from file level into that test, « Menu principal » named in it and in E2E4g-4, and the file's
  test timeout set by `test.describe.configure` (the criterion counts `test.setTimeout` among fixed waits). Same
  assertions; ten of ten runs under Chromium and WebKit. [done]

- **A side's body scrolls, the history list keeps two moments** (after candidate run 49945350199, `ci-e2e-3`: B2 of
  `history.spec.ts` red under WebKit, both attempts). Cause, measured by a probe at 1100 × 640 px: the drawer now sits
  in the work area (466 px high, from y = 138), the history panel's `.list` (`flex: 1`, `min-height: 0`) shrank to
  0 px under the filters (42 px) and the actions card (214 px, `flex: none`), and PanelSide's `.panel` cut the
  overflow (433 px of content in 404). The known pattern for a scroll region in a flex column: the list keeps a
  floor (`min-height: 8rem`, two rows of 64 px) and the side's `.panel` scrolls (`overflow-y: auto`), so no side
  body is ever cut. `history.spec.ts` and E2E4g green under WebKit (11/11) and Chromium (6/6). [done]
- **The element lists follow the layout** (`ci-e2e-1`: UX1-0a-E1, UX1-0b-E1, -E3 red under WebKit). With the files
  side an overlay below 900 px the format bar shows `format.format.link` and `.formula` at 640 px: their ring is cut
  under the open main menu as `format.format.bold`'s was, filed with UX1-1; the title's ellipsis in en-XA at 640 px
  (UX1-0b2's grid) filed with UX1-1; the files and status runs that no longer occur left the list
  (`INKWELL_UX_UPDATE=1`, which only shrinks); `runtime.json` (Chromium's) and `shell.toml`'s machine fields
  regenerated. The values that got worse are the same on `main` 94ea7c1e, measured on this machine: not E2E4g's,
  block UXD1. [done]

## Set aside

- Dropping the `Set` in `headerExtras` as dead: E2E4g-2u pins « once each » on an input with a duplicate; that is the
  function's contract, kept.
- Replacing the two scrims by a window `pointerdown` listener (the menus' idiom): the scrim is the round-1 review's
  answer (M4) so that a modal dialog opened from an overlay never counts as an outside press; kept.
- Folding the drawer-opens-closes-files effect into `!overlay || history.open`: it would take the one-at-a-time rule
  out of `openOverlay` for one direction; the pure rule stays the only place it is decided.
- Recording the opener for the focus return instead of `toggleOf`'s `data-cmd` lookup: the plan names the header
  toggle as the target (APG disclosure) whatever opened the overlay (a menu item, Ctrl+Shift+H), and `data-cmd` is the
  registry's own attribute (`cmdAttrs`).
- The `[aria-expanded="true"]` probe: `onEscape` is a window capture listener that runs before a menu's own handler
  (round-2 review, finding 5), so the probe is what keeps one Escape to one thing.
- Caching `getComputedStyle` and reading `ResizeObserver` entry sizes in `refit`; re-observing on mutation; repeated
  `menuOf` walks; `isolation: isolate` always on the panes: each costs a few reads or one stacking context per
  resize, on a three-pane chrome; no measured cost. A shared measured-fit helper for the status bar and the header,
  and a registry-level « hidden here » set that would replace the `hidden` and `extras` props → UX1 (« un seul
  ajustement de largeur », already listed there).
- The title floor as a CSS custom property read from script (`--title-floor`): a computed custom property returns
  `6em`, not pixels; the pairing is commented at both sites.
- Sharing the e2e hit-test helpers with `e2e/ux/collect.ts` and a shared `resize` helper: test-local and readable; no
  change to proofs.
- `Sidebar.svelte` and `PresenterView.svelte` also write 47 px: outside this diff → UX1 with the token.

- **A helper shared by the header's and the status bar's frame-deferred observer.** Both frozen gates (E2E4f2b,
  E2E4g) check the observer's code in their own file; UX1's single width fit replaces both. → UX1

## Verified

- Vitest `src/ui/shell/`: 25 passed (E2E4g-1u, 2u, 3u included); svelte-check 0 errors; Biome clean on the changed
  files.
- Each mutant anchor matches `windowState.ts` once (checked with the catalogue).
- The defect on the old code is measured, not assumed: on `main` b923bffc the probe (`~/inkwell-archive/E2E4g/probe.log`)
  shows the conditions E2E4g-1 asserts against (« Partager » hit by `panels.end.app.problems` at 900 px with the
  drawer open; « Relire » and the main menu hit by nothing at 600 px).
- UI-05 and EX0c1-E1 assumed the files side squeezed the format bar at 800 px; since the files side is an overlay below
  900 px the bar holds every button there. UI-05 now checks 800 px (nothing lost or cut) and 640 px (the ⋯ menu takes
  the rest); EX0c1-E1's overflow step moves to 640 px with the same assertions. No assertion removed.
- « UX-E2E4g-1 and 2 … » (new e2e test) is the walkthrough's expected behaviour; its failure on the code before the fix
  is the walkthrough's own record (`gates/E2E4g/ux/w4.log`: 30 Tabs from the files button never reach the list;
  `w18.log`: Tabs from the drawer land on covered controls; Escape from the header button closed nothing).
- e2e set of the gate after every change (e2e4g, e2e4f, ex0c1, shell, l3): 30 passed.
- Not covered by a test: the `role="status"` region still speaking with its text visually hidden (it is `.sr-only`,
  which the accessibility tree keeps).
