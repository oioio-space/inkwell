# E2E4g — the header and the side panels fit the window

Tier: standard. Gate: `gates/E2E4g.toml`. Source: the E2E4f walkthrough, `docs/ux/walkthrough-2026-12-16-e2e4f.md`
(UX-E2E4f-1, UX-E2E4f-4). Spec: `docs/design/spec.md` §3.4 (window states, L-5, L-6).

## 1. Defects and their one cause

Measured on `main` b923bffc (Chromium probe, header box, `elementFromPoint` at each header button's centre;
`~/inkwell-archive/E2E4g/probe.log`):

| Window | Column of the header | Header content (min) | What happens |
|---|---|---|---|
| 1280, files open | 1016 | 421 | fits |
| 900, files open, drawer closed | 636 | 421 | fits |
| 900, files open, « Relire » drawer open | 258 | 421 | « Partager » hits `panels.end.app.problems`, « Relire » hits `panels.end.app.history` (UX-E2E4f-1) |
| 600, files open | 336 | 421 | « Relire » and the main menu lie past the window (UX-E2E4f-4) |
| 360, files open | 96 | 421 | every end button lies past the window |

**Cause.** The chrome has one layout for every width. The files side keeps 264 px and the drawer `min(380px, 42vw)`, both
siblings of the column that holds the header, so the column shrinks to whatever is left. The header grid
(`minmax(max-content, 1fr) minmax(0, max-content) minmax(max-content, 1fr)`) never goes below its content, 421 px
(status 99 px, the end group 304 px). When the column is narrower, the end group overflows the column: under the drawer
(painted later) at 900 px, past the window below about 685 px. §3.4 of the spec defines the window states that prevent
this (side panels become overlays, the header keeps only files, title, Share and the menu); none was built.

## 2. Design

Sources: libadwaita adaptive layouts and `AdwOverlaySplitView` (`collapsed` set by a width breakpoint; collapsing hides
the sidebar, which then overlays the content; <https://gnome.pages.gitlab.gnome.org/libadwaita/doc/1.8/adaptive-layouts.html>,
<https://gnome.pages.gitlab.gnome.org/libadwaita/doc/main/property.OverlaySplitView.collapsed.html>); GNOME HIG header
bars (few controls so the window can go narrow, the rest in the header bar menu;
<https://developer.gnome.org/hig/patterns/containers/header-bars.html>); libadwaita's warning that removing widgets at a
threshold derived from natural widths can loop (<https://blogs.gnome.org/alexm/category/uncategorized>), which E2E4f's
`fitStatus` already answers with `RESHOW_MARGIN` and its fixed-point property.

- **Window states** (`windowState(width)`, pure, `ui/shell/windowState.ts`): `wide` ≥ 1200 px, `medium` 900–1199,
  `narrow` 560–899, `tiny` < 560, the bounds of §3.4. The width is Svelte's reactive `innerWidth`
  (`svelte/reactivity/window`).
- **The drawer lives in the work area** (`<main>`), never beside the header or the status bar, at every width: `wide`, a
  flex item that pushes the panes (§3.4 « le tiroir pousse le contenu »); below `wide`, an overlay at the end of
  `<main>` (« recouvre l'aperçu »), `min(380px, 100%)` wide. The panes get `isolation: isolate`, so what they stack
  inside (the find bar at z-index 30, the grid at 6, the narrow preview at 5) stays under the drawer at z-index 10. Its
  open state is unchanged (`history.open`).
- **The files side is an overlay in `narrow` and `tiny`** (`AdwOverlaySplitView` collapsed): drawn inside `.column`
  (the column is a stacking context through `container-type`), absolutely placed from the header's bottom edge to the
  column's bottom, over the format bar, the banners, the work area and the start of the status bar. The header is
  `position: relative` with a z-index above the overlay and its scrim, so the files button and every header popover
  (the main menu) stay above them. There its open state is a session state
  that starts closed on entering `narrow` (collapsing hides the sidebar). The person's per-project setting is kept for
  `medium` and `wide`, and a toggle below 900 px does not write it (`sidebarToggle(state)` says which state a press
  changes, pure). `sidebarOpen` (the `when` value and the button's pressed state) reads the state that applies.
- **One overlay at a time** (§3.4), below 900 px: opening the files overlay closes the drawer and the reverse
  (`openOverlay`, pure). Escape, through the one key listener (`onEscape` of `extensions/commands.ts`), closes the open
  overlay when the focus is inside it, and the focus goes to the header button that toggles it (files: the files
  button; the drawer: « Relire » when drawn, else the main menu button), as the APG disclosure and libadwaita do. The
  overlay's Escape yields while a menu or popover inside it is open (one Escape closes one thing). A press outside
  closes it through a scrim, a transparent layer under the overlay that alone takes the outside press, so a modal
  dialog opened from the overlay (the top layer, above the scrim) never counts as outside. The files overlay's scrim
  covers the column below the header; the header stays above it, so its files button toggles as usual and its menus
  work. The drawer's scrim lives inside `<main>` (also a stacking context): it covers the panes only, and a press on
  the format bar, a banner or the status bar leaves the drawer open.
- **The header fits its room** by priority. The title gets a floor (`minmax(6em, max-content)`; it ellipsizes down to
  it, L-6), so the header's deficit is `scrollWidth − clientWidth` and its slack is the client width minus the
  widths of the start and end groups' drawn children (the groups' own boxes stretch with their `1fr` columns), the
  title's floor, the gaps and the padding, as `StatusBar` measures its items: what the header shows never depends on the
  file name or on the way the window got there. `HeaderBar` applies `fitStatus` (E2E4f; `RESHOW_MARGIN` and its fixed
  point keep it from oscillating) to `headerOrder`: the `view` group from its end (Present, then Preview), then People
  (`app.people`), then the `review` group (Relire), then the status text (moved to a visually hidden span: the dot keeps
  a `title`, and the `role="status"` region keeps speaking). In `tiny`, §3.4's very narrow header is forced: Present, Preview,
  People and Relire are hidden whatever the measure, and they are not fit candidates (their old widths are no room
  made, the UX-E2E4f-2 lesson); the fit still decides the status text alone. Never hidden: the files button, the title, Share, the main menu.
- **Where the hidden go:** a hidden header command is at the top of the main menu, in its own group, unless the menu
  already lists it (Preview and Present are in `main`'s `view` and `document` groups): `headerExtras(hidden, mainIds)`,
  pure. Same command, label, chord and toggle state; never twice.
- **Deviations from §3.4, declared:** (1) the core header commands go to the main menu, not to the Extensions menu of
  §4.30, which holds pinned extension buttons; header pins by extensions → UX1 with §4.30. (2) In `narrow` the preview
  still sits beside the source down to a 560 px work area (`App.svelte`'s container rule), not as a third overlay →
  UX1. (3) The preview's default (`settings.svelte.ts`, `WIDE = 1000`, two panes' room) is a second threshold beside
  the states → UX1's single width fit.
- **Out of scope → UX1** (the rest of §3.4): tabs as a « Fichiers ouverts » menu, dialogs as bottom sheets, the forced
  wrap below 560 px (L-5), the status bar's ST-3 and the retirement of its fixed 640/900 rules, swipe gestures.

## 3. Proof (gate `gates/E2E4g.toml`)

- Vitest `ui/shell/windowState.test.ts`: E2E4g-1u (`windowState` at 559/560/899/900/1199/1200), E2E4g-2u
  (`headerOrder`, the forced `tiny` set, `headerExtras`: order, no duplicate), E2E4g-3u (`openOverlay`: one at a time;
  `sidebarToggle`: below 900 px a press never writes the setting). Mutants (`ui/shell/e2e4g.mutants.toml`): `wide`
  bound off by one, `narrow` bound off by one, `tiny` bound off by one, view group not read from its end, duplicate in
  the menu, both overlays open, the narrow toggle writing the setting.
- Chromium `e2e/ux/e2e4g.spec.ts`: E2E4g-1, at 1280, 1100, 900, 700, 560, 400 and 360 px, with the files side open by
  its setting and the drawer open then closed: every drawn header control is inside the window and receives its own
  hit (`elementFromPoint`); the files button, Share and the main menu are drawn; no header text box overlaps another;
  then back up to 1280 px, every control drawn there before is drawn again. E2E4g-2: at 400 px « Relire » and « Voir
  les personnes » are in the main menu, once each; choosing « Relire » opens the drawer. E2E4g-3: the drawer never
  covers the header or the status bar; at 1280 px the panes end where it starts; at 1100 and 400 px it overlays them,
  and a point inside it hits the drawer. E2E4g-4: at 700 px the files side starts closed; its button opens it over the
  work area, and the button is still hit; with it open, « Menu principal » opens, an item of it is hit
  (`elementFromPoint`) and runs; opening « Relire » closes it; Escape inside it closes it and the files button
  has the focus; a press on the work area closes it; a press inside a dialog opened from the drawer overlay (the diff view, a modal in the top layer) does not close it; at
  1100 px the side follows the stored setting, unchanged by the narrow presses.
  Kept green: `e2e4f.spec.ts` (its 360 px step measured on main's code with the files side closed: the status bar still
  hides one item), `ex0c1.spec.ts`, `shell.spec.ts`, `l3.spec.ts`.
- `elements`, `types`, `build`, `simplify-report`, as E2E4f.
