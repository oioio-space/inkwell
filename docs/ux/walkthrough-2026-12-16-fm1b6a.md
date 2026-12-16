# UX walkthrough, block FM1b-6a (toast life, accent text, suggested buttons), 2026-12-16

Scope: `docs/plans/2026-12-16-fm1b6a-accent-text-and-toast-life.md`, branch of the worktree
the FM1b-6 worktree at 7b2ed418 (`bin/inkwell-server` built at 10:41, after the last commit).
Method: two real instances (Alice, Bob) in Wails server mode on a profile from `scripts/scratch.sh --app` (on disk,
removed at the end), driven by Playwright/Chromium at 1100 x 640 (one 400 px pass), light theme, one dark pass, axe
`color-contrast`. `scripts/heavy.sh` could not start (`mise` refuses the untrusted `mise.local.toml`; trusting it was not
mine to do), so each run sat in `systemd-run --user --scope -p MemoryMax=6G -p MemorySwapMax=0`. The interface was
discovered from the screen first; the plan and the code were read afterwards. Screenshots, logs and the throw-away walk
files: `~/inkwell-archive/FM1b-6a-walk/` (`<name>.png`, `run*.log`, `baseline/` and `base-*.log` for main,
`walk-files/` for the specs). The walk files are not in the tree (`git status` shows only the staged `PROGRESS.md` and
`gates/FM1b-6a.json`). One baseline comparison swapped `bin/inkwell-server` for the one built from main (c3f3648) in the
worktree for three minutes; the block's binary was put back (SHA-256 checked).

Not done: WebKitGTK (Chromium only), a real screen reader, touch, netsim, the Wails desktop window. Both instances share
one machine, so « bad network » is not exercised. The project search panel is not mounted in any screen of the app (see
UX-FM1b6a-4), so scenario (c) was walked on the component alone, in a Vite build of the real component with the real
French catalog and the real theme files (`walk-files/ux-harness-main.ts`), not in the app.

## Decision

Verdict: **change 1 (toast life) and change 2 (« Actuelle ») do what they promise; change 3 (suggested style in the search
panel) does not look suggested. One severity-3 defect, already present on main, was found on the way.**

- Severity 3 (UX-FM1b6a-2) **blocks the release**. It is not caused by the diff of this block (reproduced on the
  binary built from main, c3f3648), so I would not hold the merge of the toast and contrast work for it; per the routing
  rule it is filed to FM1b-6a, and the owner may move it to FM1b-6b, which already works on the same list.
- Severity 2 (UX-FM1b6a-1) contradicts the block's own third item: after the change the search panel's « Tout trouver »
  and « Remplacer … » confirm button are grey like every other button. Nobody can see it today because the panel is not
  reachable in the app.
- No severity-4 defect.

| Id | Severity | One line |
|----|----------|----------|
| UX-FM1b6a-1 | minor (2) | Search panel « Tout trouver » (and the replace confirm) render as plain grey buttons: the scoped `.btn` rule beats the shared `.sug` |
| UX-FM1b6a-2 | **major (3)**, on main | Alice, told that Bob replaced her version, opens « Versions précédentes » from the file menu and gets no panel at all (Svelte `each_key_duplicate`); no message |
| UX-FM1b6a-3 | minor (2) | The five option chips of the search panel (« Respecter la casse »...) are 4.44:1 in the light theme, below AA (4.5:1) |
| UX-FM1b6a-4 | cosmetic (1) | The project search panel cannot be opened from any screen; Ctrl+F in a Typst document does nothing and says nothing |
| UX-FM1b6a-5 | cosmetic (1) | The command palette's search field is about 220 px tall (looks like a text area) |

## (a) Alice replaces logo.png outside Inkwell: « logo.png mis à jour pour tout le monde » + « Annuler »

Steps: Alice's pointer rests at the middle of the window; `logo.png` is overwritten on her disk; the toast appears at the
bottom centre. Five variants, one toast each. Times are measured by polling every 80 ms (`run1.log`).

| Variant | What I did | Result |
|---|---|---|
| a1 | pointer on the toast 12 s, then away | still there after 12 s; gone 10.07 s after the pointer left (still there at 8 s) |
| a2 | pointer away from the start | gone after 9.97 s |
| a3 | Tab until « Annuler » has focus (10 Tab presses, 83 ms), wait 12 s, Tab out | still there after 12 s; gone 10.03 s after the focus left |
| a4 | focus on « Annuler », pointer on the toast then away | still there 12 s after the pointer left; gone 10.06 s after the focus left |
| a5 | pointer on « Annuler » itself for 9 s | still there at 12 s in total; gone after the pointer left |

- Screenshots: `a02-hover.png` (toast with « logo.png mis à jour pour tout le monde » and « Annuler »), `a04-kbd-focus.png`
  (blue focus ring around « Annuler », visible and not cropped), `a03-hover-12s.png`, `a05-kbd-12s.png`,
  `a06-kbd-left.png`. Bob's screen during Alice's toast (`a01-bob-while-alice-toast.png`): only `main.typ` in his list,
  « Pas encore à jour » and « Vous avez rejoint ce document. »; Bob has no notice about logo.png yet, which is right for
  the first seconds.
- Cognitive walkthrough: want (yes: the person just changed a file and wants to know it reached the others), notice
  (yes: dark pill, bottom centre, readable at once), associate (yes: « Annuler » is a verb next to the sentence),
  see that it worked (yes: the sentence says so and stays while the person is on it; the focus ring shows where the keyboard
  is). The person has more time than before (7 s to 10 s for the same toast) and loses it only by leaving.
- Heuristics: 1 and 3 are met; 7 (keyboard) met. Nothing shows that the toast is paused (no bar, no change); AdwToast does
  not either, and the toast is still there, so I rate it fine.
- Gesture timing (W111): pointer on or off the toast acts at once; Tab to the action in 83 ms; the 10 s is the stated
  duration to within 0.1 s in all five variants.

Verdict: clean.

## (b) Bob sees « Alice a remplacé votre version de logo.png »; « Versions précédentes »; « Actuelle »

The rig makes both devices replace `logo.png` apart, then meet; the one whose version loses is asked « Garder le mien (le
partager avec tout le monde) » and the other is told. Which of Alice and Bob loses varies from run to run; in the runs
below the one who is told is called « l'autre ».

- The toast (`b02-told.png`): « Alice a remplacé votre version de logo.png », the action « Versions précédentes » and a close
  button (`aria-label` « Masquer la notification »). Pointer on it for 12 s: still there; gone 10.07 s after the pointer
  left. Keyboard focus on « Versions précédentes » for 12 s (`b03b-focus-action.png`): still there; gone 10.06 s after the
  focus left. This is the same component as (a), same result.
- « Actuelle » (`b10-versions-light.png`, `b10-versions-dark.png`): the tag sits under the newest row, light theme
  `rgb(4, 97, 190)` on the drawer's grey, dark theme `rgb(129, 208, 255)` on dark grey. axe `color-contrast` on the whole page:
  **no violation in light, none in dark.** The tag was white on grey before (1.2:1). It is small (12.5 px, bold) but readable;
  it is the only blue text in the list, which makes it easy to find.
- Wording: « Vous · aujourd'hui 12:16 · 9 ko », « Alice · aujourd'hui 12:15 · 3 ko », plain French, no jargon.
- Narrow tab strip (carried over, UX-E2E4d-3): « Activité » touches the window edge at 1100 px with the drawer open.

Verdict: the block's part is clean. The path to the list is not (UX-FM1b6a-2).

### UX-FM1b6a-2, major (3), already on main: « Versions précédentes » shows nothing for the person who was told

- Screenshots: `b08-menu-open.png` (the file menu offers « Ne pas synchroniser » and « Versions précédentes »),
  `b08b-400ms-after-click.png` (after the click, 400 ms later: no right panel, no tab strip, no message),
  `baseline/b08b-400ms-after-click.png` (same on main's binary).
- Repro (the rig, `fm1bRig("ux6a")`, then by hand): 1) Alice and Bob each replace `logo.png` on their own disk while apart,
  then meet; 2) when it is **Bob's** version that loses, Alice (who is told « Bob a remplacé votre version de logo.png ») waits
  for the toast to go; 3) on her list, « Actions de logo.png » then « Versions précédentes ».
- Observed: the page raises `Error: https://svelte.dev/e/each_key_duplicate` (Svelte keyed each with two equal keys), the
  history drawer is not drawn, the tab strip (`Problèmes`, `Historique`, `Commentaires`, `Activité`) disappears, nothing is
  said. Four of four runs where Bob's version lost, on the block's binary; one of one on the binary built from main
  (c3f3648, `base-2.log`). Seven runs where Alice's version lost (two on the block's binary, five on main): the list opens (`b10-*.png`). The toast's own « Versions
  précédentes » button was not tried in the failing orientation: `fm1b5.spec.ts` takes that path and passes, so the
  duplicate may depend on the delay or on the route; not proven.
- Heuristics: 9 (no error shown, no recovery), 1. Walkthrough question 4 fails: the person cannot see the old versions
  that the toast promised, and so cannot go back to her own file.
- Probable cause, not proven: the list is keyed by `v.id` = `counter@actor` (`BlobVersions.svelte:80`, built in
  `blobVersions`, `files.svelte.ts:1741`), and `UrlHistory.#keep` (`workspace/urlHistory.ts`) appends the records of a read
  to the list without dropping a record already there, so a change read twice gives two rows with one key.
- Expected: the list always opens; one row per op whatever the order of reads and merges; if the drawer cannot be drawn, a
  sentence says so.
- Proposed failing test, two layers. Vitest (`frontend/src/workspace/UX-FM1b6a-2.test.ts`): build G with the same
  `logo.png` node, fork two docs, replace its `content` in each, merge both ways, read `UrlHistory` after each step, and
  assert that the `id`s of `blobVersions("logo.png")` are pairwise different. Playwright (`frontend/e2e/ux/UX-FM1b6a-2.spec.ts`,
  FM1b rig, run for both orientations of the divergence, loop until each has happened): on the page of the one who is told,
  with no `pageerror`, « Actions de logo.png » then « Versions précédentes » shows the listbox « Versions de logo.png » within 2 s
  and its options have distinct `id`.

## (c) The search panel, light and dark

First-time discovery: with a Typst document open, Ctrl+F does nothing visible, the palette (Ctrl+Maj+P, « cherch ») offers
« Rechercher: La recherche agit dans un tableau », and the menu has no search entry (`c21-ctrl-f.png`, `c22-palette.png`,
`c20-menu.png`). The panel is not mounted in the app (UX-FM1b6a-4). In a spreadsheet, Ctrl+H opens the sheet's own find and replace
(26 ms from key to panel painted), which is another panel and was not changed by this block (`c10-search-light.png`,
`c10-search-dark.png`: its « Remplacer » and « Tout remplacer » buttons are plain grey in both themes, axe clean).

The project search panel itself, on the component (`c20-panel-light.png`, `c20-panel-dark.png`, 700 px wide):

- « Tout trouver » is `class="btn sug"`, as the diff says. Computed style: light `background: rgba(0,0,6,.08)` (grey),
  `color: rgba(0,0,6,.8)`; dark `background: rgba(255,255,255,.1)`, `color: #fff`. The share button of the header, also
  `sug`, is `rgb(28,113,216)` with white text. So « Tout trouver » is not blue, and not distinguishable from « Remplacer… » and
  « Recherches précédentes » except by weight; in light it has a slightly stronger grey fill.
- Contrast: axe `color-contrast` light: 5 violations, all `.chip` (« Respecter la casse », « Mot entier », « Ignorer les accents »,
  « Étendu », « Texte tel qu'il apparaît »): `#656569` on `#e1e1e3`, 4.44:1, text 13.5 px normal. Dark: none. The suggested button
  itself passes (dark text on light grey), but only because the style the block asked for is not applied.
- Keyboard: Tab order and focus ring not walked on the component (no host page). The tab-focus capture of the sheet panel is
  `c12-search-tabfocus.png`.

### UX-FM1b6a-1, minor (2): the suggested buttons of the search panel do not look suggested

- Screenshots: `c20-panel-light.png`, `c20-panel-dark.png` (the « Tout trouver » button, grey).
- Repro: mount the panel (stand-alone harness today), type a query, look at « Tout trouver »; open « Remplacer… », fill, preview:
  the confirm button has the same two classes and the same look.
- Cause (measured, then read in the code): the panel's scoped rule `.btn { background: color-mix(in srgb, var(--fg) 10%,
  transparent); color: var(--fg) }` (`SearchPanel.svelte:583`) has specificity (0,2,0) once Svelte scopes it, and the shared
  `.sug` of `theme/adwaita.css:56` has (0,1,0). The old `.btn.suggested` (0,3,0) used to win; the new `.btn.sug` loses.
- Heuristics: 4 (the same action looks different here than everywhere), 8; walkthrough question 2 (the person will not notice
  the main button). Not a regression in readability (the text is readable), a regression of emphasis.
- Expected: the panel's primary buttons use the shared suggested style: blue fill, white text, same as « Partager », in light
  and dark. Unreachable in the app today, so no one sees it yet; the block's third item cannot be declared done.
- Proposed failing test (`frontend/e2e/ux/UX-FM1b6a-1.spec.ts`, once the panel is reachable; until then a Vitest browser-mode
  or a Playwright page on a build of the component): read `getComputedStyle` of « Tout trouver » and of the header's « Partager »;
  assert equal `background-color` and `color`, in `colorScheme` light and dark. A cheaper static companion: for every
  element carrying both `btn` and `sug` in a `.svelte` file, the file's scoped `.btn` rules must not set `background` or `color`
  without `:not(.sug)`.

### UX-FM1b6a-3, minor (2): option chips under AA in the light theme

- Screenshot: `c20-panel-light.png` (the chips under the search field); numbers in `run5.log`.
- Repro: mount the panel in the light theme, run axe `color-contrast`.
- Measured: `#656569` on `#e1e1e3`, 4.44:1 (needs 4.5:1), five chips. Not touched by this block; it is the same panel and the
  same class of defect (text colour on a plain surface), so it belongs with the block's follow-ups. Léa (low vision) reads
  the options of the search with the least contrast of the panel.
- Expected: at least 4.5:1 in both themes; `--fg` at 55 % alpha is about 0.06 short, 60 % would do.
- Proposed failing test (`UX-FM1b6a-3.spec.ts`): axe `color-contrast` on the mounted panel in light and dark, zero violations.

## (d) A plain notice toast

The only plain notice reachable in the rig: « Exporter en PDF... » from the main menu, which, with no export folder set in this
headless rig, says « L'export du PDF a échoué. » with a close button (`d10-notice.png`). Same component, same life.

| Variant | Result |
|---|---|
| nothing | gone after 5.005 s |
| pointer on it 8 s, then away | still there at 8 s; gone 5.009 s after the pointer left |
| focus on its close button (`aria-label` « Masquer la notification ») 7 s, then Tab | still there at 7 s; gone 5.005 s after the focus left |
| window narrowed to 400 px | the toast fits (245 x 44 px at x = 77, `d13-notice-400px.png`) |

- Time from the menu item to the toast: 101 ms including Playwright's click.
- Walkthrough: yes on all four. A person reading slowly can keep it by resting the pointer on it; a keyboard person by
  focusing the close button. Heuristic 9: this failure message is two seconds shorter than before (7 s) and says nothing about what
  to do next; that is the wording of the export, not of the toast, and not new to this block.
- At 400 px the page behind the toast is badly cut (`d13-notice-400px.png`): the known narrow-window defects (UX-E2E4d-1),
  not this block.

Verdict: clean.

## Remaining findings

### UX-FM1b6a-4, cosmetic (1): no way to the project search

- Screenshots: `c21-ctrl-f.png`, `c22-palette.png`, `c20-menu.png`.
- Repro: open `main.typ`, type, press Ctrl+F or Ctrl+Maj+F: nothing happens. The palette's only « Rechercher » says it acts in
  a table. `grep` shows `SearchPanel` is not mounted by any component (`editor/search/index.ts` only mentions it in a
  comment), so this is probably a block not yet built, not a hole in this block.
- Expected: either the panel is reachable, or the PROGRESS line that owns it says so. Only noted because scenario (c) had to be
  walked on the component.
- Proposed failing test: none now; it belongs to the block that mounts the panel (assert Ctrl+Maj+F shows the panel in a Typst
  document).

### UX-FM1b6a-5, cosmetic (1): the palette's search field is a tall box

- Screenshot: `c22-palette.png` (the input is about 220 px tall, the typed text sits in the middle).
- Repro: Ctrl+Maj+P, type. Not touched by this block (no diff in `ui/command`); noted for FM1c.
- Expected: a one-line field, 40 px, as in the other popovers.
- Proposed failing test (`UX-FM1b6a-5.spec.ts`): the bounding box of the palette's input is at most 56 px high.

## What was checked and is fine

- Toast life: 5 s plain, 10 s with an action, in every walked variant, within 0.1 s; hover and focus-within each hold the toast;
  leaving restarts the full time (10.0 s or 5.0 s), as AdwToast does. The « Annuler » offer pauses with its toast.
- Keyboard: Tab reaches « Annuler » in 10 presses (83 ms) and the focus ring is visible; the close button has a name.
- « Actuelle »: readable, axe clean, light and dark.
- Sheet find and replace: buttons unchanged, axe clean in both themes.
- Both persons' screens were checked in (a) and (b): the person who is told sees the same toast behaviour as the person who
  acts; the other screen meanwhile shows « Pas encore à jour », which is the known UX-FM1b5-2 (FM1b-6b).

## After the fixes

Re-walk (b) in both orientations (Bob's version loses and Alice's loses) with the menu route and the toast route, and (c) in the
app once the panel is mounted, in light, dark and forced colours.

## Routing

- UX-FM1b6a-2 (severity 3, blocks the release; also on main) → FM1b-6b (same list, same files), blocking R1.
- UX-FM1b6a-1 (severity 2) → fixed in FM1b-6a after this walkthrough. The suggested buttons carry `sug` alone, and the
  FM1b6a-5 test « a suggested button carries the shared sug alone » rejects `btn` with `sug` anywhere. Re-checked on
  the stand-alone panel in Chromium: « Tout trouver » `rgb(28, 113, 216)` on white text, light and dark.
- UX-FM1b6a-3, UX-FM1b6a-4, UX-FM1b6a-5 → FM1c (the last two are cosmetic).
