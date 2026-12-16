# UX walkthrough, block E2E4d (the problems counter moves to the left of the status bar), 2026-12-16

Scope: ST-4 of `docs/design/spec.md` §4.17 and `docs/plans/2026-12-16-e2e4d-gesture-races.md` §2, merged E2E4d in the main
tree `/home/mathieu/GolandProjects/inkwell` at a865f17 (`bin/inkwell-server` built at 09:02, after the commit). Method:
one real instance (a Typst document, light theme, one dark pass, one forced-colors pass), profile from
`scripts/scratch.sh --app` (on disk, removed at the end), run in a memory-capped cgroup (`systemd-run --user --scope
-p MemoryMax=6G`; `scripts/heavy.sh` could not start here: `mise` refuses the untrusted `mise.local.toml`, and trusting it
was not mine to do), driven by Playwright/Chromium at 1280 px, then 1920 to 360 px. The interface was discovered from the
screen first; the spec, the plan and the component were read afterwards. Throw-away driver (copied into
`frontend/e2e/ux/` for the run and removed; the repository is as it was, `git status` clean):
`/tmp/claude-1000/-home-mathieu-GolandProjects-inkwell/8344bfb1-14f9-4fb4-ad88-4f48aeceb35c/scratchpad/drivers6/walk-e2e4d.spec.ts`.
Screenshots and DOM reads: `…/scratchpad/walk6/` (same scratchpad root), referred to below as `walk6/<name>.png`, numbers in
`walk6/notes.log` (last run only). Not done: a second person, the `MenuButton` form of the counter (the branch taken when
`problemsNav` is off: no screen of the app reaches it from here), 200 % browser zoom (replaced by narrow viewports),
netsim, a real screen reader (names read from the DOM and from the accessibility tree by Playwright).

## Decision

Verdict: **the block does what it says and can stay merged: no defect of severity 3 or 4.** The counter is the first
item of the bar, it does not move between « Aucun problème », one error, 3, 12 and 120 errors, one warning, and save or
compile end does not shift anything after it (« Seul » stays at x = 424 in every state at 1280 px). Its names are good
and axe finds nothing in the bar (light, dark, forced colours). Three minor defects (severity 2) and two cosmetic ones
remain; none is caused by the counter's move, but two sit in the squeezed bar that the block set out to make safe, so
they belong in the wave of the next bar block.

| Id | Severity | One line |
|----|----------|----------|
| UX-E2E4d-1 | minor (2) | In a bar narrower than about 340 px the caret position overlaps « 1 mot » and « 100 % »; at 400 px and below, items are cut or lie outside the window |
| UX-E2E4d-2 | minor (2) | Nothing announces the count to a screen reader when it goes 0 to n or n to 0 (spec §4.17 « Lecteur d'écran ») |
| UX-E2E4d-3 | minor (2) | With a side panel open at 1000 px or less, the header menu covers the « Problèmes » tab and the tab strip is cut (carried over from UX-FM1b5-10, same cause) |
| UX-E2E4d-4 | cosmetic (1) | Clicking the counter when there is no problem does nothing and says nothing; the hint still says « Problème suivant » and does not mention the right click |
| UX-E2E4d-5 | cosmetic (1) | With errors the counter shows « ⊗ 1 » and then a hole of about 100 px before « Seul »; its hover pill is 142 px wide round 25 px of content |

## S1, write an error, save, fix it (counter stays in place)

Steps: type `= Titre`, `Bonjour.`, Ctrl+S; replace by `#titreInconnu`, Ctrl+S; three errors; fix; Ctrl+S.

- Clean: `walk6/S1-04-fixed.png`: « ✓ Aucun problème » then « ● Seul » at the very left of the bar, right after the
  file column. The position, words and zoom are on the right. The left placement is coherent with editors people
  know (the counter first, where the eye lands) and with the Adwaita bar (same size, same grey, same icons).
- Error: `walk6/S1-02-error.png`: « ⊗ 1 » in red, « Seul » has not moved. The preview shows its banner. Measured
  every 250 ms during the save: the counter's box is `x 270, w 142` in every sample, « Seul » x 424 in every sample.
- The four walkthrough questions: want (yes: the bar is where one looks after saving), notice (yes: red icon,
  left edge), associate (yes: the ⊗ and the red say error; « 1 » alone is terse but the hint and the name say more),
  see that it worked (yes, 250 to 500 ms after Ctrl+S, `walk6/notes.log`).
- Counts: 1, 3, 12, 120 errors keep `w 142` (`walk6/S4-syn120.png`); one warning shows « ⚠ 1 » in amber
  (`walk6/S4-warn.png`). Typst gives one error per file for most mistakes (a second unknown name on another line is not
  counted), so a mixed « errors and warnings » state could not be produced; the width of two numbers (about 60 px) is
  far under the reserve.
- Timing: no wait that needs feedback; the counter changes in the same frame as the preview banner.

Verdict: clean. Findings UX-E2E4d-4 and -5 below.

## S2, the problems panel, side panels, narrow window

- Click (error): selects `titreInconnu` in the editor, no popup (`walk6/S2-02-click.png`). F8 does the same.
- Shift+click and right click: the « Problèmes » panel opens on the right (`walk6/S2-03-shiftclick.png`), with
  « Erreur : Ce nom n'est pas défini. », its file and line, a plain sentence and « Détails techniques ». The bar
  is then 636 px wide, the counter takes its icon-only form (25 px, « ⊗ 1 ») and keeps x = 280.
  Shift+Enter on the focused counter opens the panel too. A second Shift+click or Escape does not close it
  (it is a panel, closed from its own tab; not a defect, but noted).
- Narrow window (≤ 900 px) and squeezed bar (≤ 640 px), measured by the bar's width: 1500 to 940 px windows: text form,
  `w 122`; 900 px and below: icon form `w 25` (errors) or `w 34` (clean). The switch happens exactly at the stated
  thresholds; with the right panel open it happens at a 1280 px window (bar 636 px). The counter never overlaps its
  neighbours at any width from 1920 to 360 px (overlap test on every text of the bar).
- Icon-only form: the clean form is a lone ✓ (`walk6/S3-strip.png`, 4th row). It is understandable next to « Seul »
  and the position, and it carries the same `aria-label` and `title` as the wide form. The error form keeps its number,
  so nothing is lost. Dark (`walk6/S6-strip.png`, rows 1 to 3) and forced colours (rows 4 to 6) keep both icon and
  number; in forced colours the red is lost but ⊗ and ⚠ differ by shape.
- In the narrow forms the counter's width is not reserved (34 px clean, 45 px with one error), so the presence item
  moves by about 11 px when a compile ends. The counter itself stays put, which is what ST-4 promises.

### UX-E2E4d-1, minor (2): the squeezed bar overlaps its other items and is cut below 400 px

- Screenshots: `walk6/S3-strip.png` (row 6: 600 px, « Ligne 4, colonne 1 » over « 1 mot »; rows 7 and 8: 400 and
  360 px, « Lig » cut, then only « Seul » left), `walk6/S5-pair.png` (bottom half: 900 px with the « Problèmes »
  panel open, `Ligne 4, colonne 1`, `1 mot` and `100 %` printed on top of each other),
  `walk6/S6-strip.png` row 5 (the same in forced colours).
- Repro: 1) Open a Typst document, 2) narrow the window to 600 px (bar 336 px), or keep 900 px and open the « Problèmes »
  panel (bar 258 px), 3) look at the right of the bar.
- Measured (`walk6/notes.log`, S5): bar 336 px: « Ligne 4, colonne 1 » [386-495] and « 1 mot » [489-523] overlap by 6 px; bar
  256 px: it also overlaps « 100 % »; bar 200 px and below: texts lie outside the bar and the window. At 400 and 360 px
  the file column keeps its 264 px, so the bar has 136 and 96 px.
- Heuristics: 8 (aesthetic), 1 (status unreadable). Walkthrough question 4 fails (the person cannot read the position).
- Expected: the status groups that cannot fit are hidden (the `data-narrow="hide"` rule that the counter already
  uses should apply to the position, words and zoom in turn, lowest priority first), never printed on top of each other;
  nothing is drawn outside the bar.
- Not proven to come from E2E4d (no earlier build to compare with); the block's own rule handles the counter only.
- Proposed failing e2e test (`frontend/e2e/ux/UX-E2E4d-1.spec.ts`): open a Typst file, set the viewport to 900 x 700 and
  open the « Problèmes » panel; then, for widths 900, 700 and 600 with the panel closed and open, read the bounding
  boxes of every text node in `footer[data-el="status.bar"]` (Range rects) and assert that no two overlap by more than
  0.5 px and that every right edge is ≤ the bar's right edge. Add the 400 px case: the counter's box is inside the
  viewport.

### UX-E2E4d-3, minor (2): the header menu covers the « Problèmes » tab (carried over)

- Screenshot: `walk6/S5-pair.png` (top half: 1000 px, panel open: the ≡ icon is printed on « Problèmes »; « Activité »
  is touching the window edge; bottom half at 900 px: the same, and the « Partager » button is cut by the panel).
- Repro: 1) Create an error, 2) Shift+click the counter at a 1000 px window, 3) look at the top right.
- This is UX-FM1b5-10 («  at 1100 px the header menu covers « Problèmes ») still there; the tab the new counter opens is
  the one that is hidden. Expected: the panel's tabs never sit under the header's buttons; the strip scrolls or wraps.
- Proposed failing e2e test (`UX-E2E4d-3.spec.ts`): viewport 1000 x 700, open the « Problèmes » panel with Shift+click,
  assert that the bounding box of the button « Menu principal » (the header ≡) does not intersect that of the tab
  « Problèmes », and that every tab's right edge ≤ viewport width.

## S3, keyboard and screen reader names

- The counter is one `<button>` (`data-el="status.problems"`), tabbable, with a visible blue focus ring
  (`walk6/S2-04-rightclick.png`). Tab order from the editor: counter, words, zoom. Enter goes to the problem
  (selection `titreInconnu`), Shift+Enter opens the panel, F8 as before.
- Accessible name (wide and narrow, every state): « Problèmes du document : Problème suivant, 1 erreur » / « …, 3 erreurs »
  / « …, 1 avertissement » / « …, Aucun problème ». Plain French, same in the icon-only form (read from the DOM at
  900, 800, 600, 400, 360 px). `title`: « Problème suivant : F8 ou clic. Liste des problèmes : Maj+clic. »
- axe-core on the bar: no violation wide light, dark with errors, dark with a warning, dark clean.
- The icons are `aria-hidden`; the number is read by the name only once (no « 1 » repeated).

### UX-E2E4d-2, minor (2): the count is not announced

- Spec §4.17: « le compte est annoncé quand il passe de 0 à n, ou de n à 0, en région polie ».
- Evidence: a MutationObserver on `[aria-live], [role=status], [role=alert]` during clean, error, clean (`walk6/notes.log`,
  « LIVE »): the only texts that appeared were « Mise à jour… » and the preview banner « Le document contient des erreurs : l'aperçu
  montre la dernière version… ». No text with the number or « erreur(s) / Aucun problème » ever entered a live region, and the
  component (`frontend/src/ext/typst/native/status/Problems.svelte`) has no announcement. A person who cannot see
  the bar hears that the preview has errors but not how many, nor that they are fixed.
- Heuristics: 1, 9. Expected: a polite region says « 1 erreur » (or « Aucun problème ») at 0 to n and n to 0, not at each keystroke
  or between two non-zero counts.
- Proposed failing e2e test (`UX-E2E4d-2.spec.ts`): attach a MutationObserver to every live region, type `#titreInconnu`, save,
  and assert that a region received text matching /1 erreur/; fix it, save, assert /Aucun problème/; type a character with the
  state unchanged and assert no new text.

## Remaining findings

### UX-E2E4d-4, cosmetic (1): a click with no problem is silent, the hint is not exact

- Screenshot: `walk6/S6-01-click-clean.png`. Repro: with no problem, click the counter: nothing moves, no toast. Shift+click
  opens the panel with « Aucun problème » (`walk6/S6-02-shiftclick-clean.png`).
- The tooltip says « Problème suivant : F8 ou clic » whether there is a problem or not, and does not give the right click that
  also opens the panel (the plan says right click does).
- Expected: with no problem the hint reads « Aucun problème. Liste des problèmes : Maj+clic ou clic droit. », or the click says it in a
  short message; the hint lists the right click.
- Proposed failing e2e test (`UX-E2E4d-4.spec.ts`): clean document, assert `title` of `[data-el="status.problems"]` does
  not contain « Problème suivant » and does contain « clic droit »; with an error assert it contains both.

### UX-E2E4d-5, cosmetic (1): the hole after the number

- Screenshot: `walk6/S1-02-error.png`, `walk6/S2-01-hover.png` (hover pill 142 px round « ⊗ 1 »).
- The reserve keeps the width of « Aucun problème », so « ⊗ 1 » is followed by about 100 px of nothing, and the hover/focus
  area is much larger than what it holds. It is the price of ST-4 (the spec accepts it) and the hit area is a benefit for
  the pointer; a pill that looked as wide as it is (a subtle fill at rest) would explain the space.
- Proposed failing e2e test: none (a visual choice); if wanted, a screenshot test of the bar in the error state.

## What was checked and is fine

- The counter keeps its x (270) and width (142 at 1280, 122 text) across clean, 1, 3, 12, 120 errors, a warning, and the
  save, in every window from 1920 to 940 px; the item after it (« Seul ») does not move there.
- Thresholds of the narrow form: exactly at the window ≤ 900 px and the bar ≤ 640 px; icon form, name and title kept.
- Click, Shift+click, right click, Shift+Enter, Enter, F8 all do what the hint says; Shift+click and right click open the
  « Problèmes » panel; no horizontal page scroll at any width (`scrollWidth` equals the window width).
- axe: zero violation on the bar (light, dark; forced colours looked at). Contrasts in dark: red and amber on dark grey readable.
- At the first launch the counter appears about 0.4 s after the words and zoom items (`FIRSTFRAMES`, `notes.log`), the time
  Typst needs for the first compile; nobody can aim at it before. Not measured whether « Seul » moves at that moment.

## After the fixes

Re-walk S1 to S3 once UX-E2E4d-1 to -3 are fixed: widths 900/700/600/400 with the panel closed and open, and a screen reader
pass for the announcement.

## Routing

- UX-E2E4d-1, UX-E2E4d-2, UX-E2E4d-4 and UX-E2E4d-5 → E2E4f, blocking R1 (UX-E2E4d-2 is a requirement of spec §4.17
  the bar does not meet; the others are the same status bar's narrow and resting forms, one block for the bar).
- UX-E2E4d-3 → FM1c, with UX-FM1b5-10 (same cause: the header menu over the side panel's tab strip).
