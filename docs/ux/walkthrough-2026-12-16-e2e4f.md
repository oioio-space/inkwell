# UX walkthrough, block E2E4f (the status bar fits its room, says its count, tells its gestures), 2026-12-16

Scope: the uncommitted candidate in the worktree `/home/mathieu/GolandProjects/inkwell-E2E4f` (plan
`docs/plans/2026-12-16-e2e4f-status-bar-fit.md`, spec `docs/design/spec.md` §4.17; `bin/inkwell-server` built 15:48, after the
last source edit of the status bar, 15:48:21). Replay of the E2E4d walkthrough (`docs/ux/walkthrough-2026-12-16-e2e4d.md`,
UX-E2E4d-1, -2, -4). Method: one real instance per run (Typst document, French), profile from `scripts/scratch.sh --app`
(on disk, removed at the end), run through `scripts/heavy.sh`, driven by Playwright/Chromium (light, dark, forced colours).
The screen was looked at first (screenshots below, every one opened), the plan and the code only afterwards. No code was
touched and no git write was made. The throw-away drivers are in `/var/tmp/walk-e2e4f/` (outside the repository, on disk;
`walk1` to `walk10`, `run.sh <name>`), the captures in `gates/E2E4f/ux/` (git-ignored by `/gates/*/*`, so not committed), numbers
in `gates/E2E4f/ux/s*.log`. Not done: a second person, a real screen reader (live-region text read with a MutationObserver,
names read from the DOM), 200 % browser zoom (narrow viewports instead), netsim.

## Decision

Verdict: **no defect of severity 3 or 4, so nothing is blocked by the scale. But the block does not yet do what it set out
to do in one common case: the squeezed bar still draws a cut item (UX-E2E4f-2, severity 2), and it is the case the block was
made for (UX-E2E4d-1).** The speech (UX-E2E4d-2) and the hint (UX-E2E4d-4) are fixed and good. I recommend fixing
UX-E2E4f-2 before merging, because the block's own claim ("no text cut") is false on a path any person takes (maximise then
restore, tile the window, open and close a side panel). The plan's own gate does not catch it, because its test narrows the
window in one way only.

| Id | Severity | One line |
|----|----------|----------|
| UX-E2E4f-1 | (filed elsewhere) | At 900 px the end drawer covers the header « Relire » button; known, → E2E4g; not re-reported |
| UX-E2E4f-2 | minor (2) | After a jump of the window width (700 or 1280 to 600, 900 to 540, 900 to 700 in Ctrl+S mode, or opening a wide window's panel then 900) the bar keeps its old set of items and prints one past its edge (« 100 % » cut to « 100 »); it is right only when the width is reached in small steps |
| UX-E2E4f-3 | minor (2) | « Non enregistré » (Ctrl+S mode), which never hides, is cut at 400 px and 360 px; the plan defers it → UX1, with the ⋯ item that does not exist yet |
| UX-E2E4f-4 | minor (2) | Below about 700 px the header runs off the window (Partager, Relire, the main menu unreachable), and the work area is 136 px at 400 px; not caused by this block |
| UX-E2E4f-5 | cosmetic (1) | « Page 1 sur 1 » and « Typst » vanish at 900 px with about 275 px free, before the zoom: the old fixed 640 px rule still decides, not the fit, and the order is not the planned one |
| UX-E2E4f-6 | cosmetic (1) | Items come back much later than they left (the zoom left at a bar of 356 px and returns at 456 px): what the bar shows depends on how the window got there |
| UX-E2E4f-7 | cosmetic (1) | The speech region keeps its last text: after 1 error becomes 4, it still reads « 1 erreur » while the button says « 4 erreurs » |
| UX-E2E4f-8 | cosmetic (1) | In forced colours the presence dot before « Seul » disappears (it is a background colour) |

Carried over, not new: UX-E2E4d-3 (the header menu icon is printed over the « Historique » tab when the drawer is open,
`s1-900-panel-full.png`); UX-E2E4d-5 (the hole after « ⊗ 1 », a choice the spec accepts).

## Scenario results

| Scenario | Verdict | Evidence |
|----------|---------|----------|
| 1. Widths 1280, 900 + panel, 600, 400, 360, back to 1280; flicker | **Fail** (UX-E2E4f-2), rest pass | no overlap anywhere (0 overlaps in 300+ samples); cut text only through UX-E2E4f-2; no flicker while typing |
| 2. Live region clean, error, clean | **Pass** (UX-E2E4f-7 cosmetic) | `s6.log` « LIVE » lines |
| 3. Tooltip and aria-label both states; click with no problem | **Pass** | `s6.log` « ATTR » lines, `s3-*.png` |
| 4. Dark and forced colours at 600 px | **Pass for colour and axe**, shows UX-E2E4f-2 at 600 | `s7-strip.png`, `s7.log`, axe 0 violations in the bar |

Replay of the E2E4d defects: **UX-E2E4d-1** partly fixed (no overlap, nothing cut when the width changes in small steps; still cut
after a jump, UX-E2E4f-2, and « Non enregistré » at 400 px, UX-E2E4f-3). **UX-E2E4d-2** fixed. **UX-E2E4d-4** fixed (hint
exact in both states; the click itself still says nothing, which E2E4d-4 allowed as the first of its two expected behaviours).

## S1, one Typst document from 1280 px down to 360 px and back

Steps: 12 paragraphs, Ctrl+S, set the window width (viewport) to each value, 500 ms, read the bar (text boxes of every item,
overlaps, texts past the bar's or the window's edge) and look at the strip.

- 1280 px (`s1-1280-full.png`): « ✓ Aucun problème », « ● Seul » at the left; « Page 1 sur 1 », « Ligne 26, colonne 1 »,
  « 61 mots », « 100 % », « Typst » at the right. Nothing hidden. Looks right and unchanged.
- Fine sweep, 20 px steps, down then up (`s2.log`; strip `s1-strip.png`). What is hidden, in order, as the window shrinks (bar =
  window - 264 px, the file column keeps its width):
  1. 900 px (bar 636): counter becomes its icon, « Page 1 sur 1 » and « Typst » go (see UX-E2E4f-5);
  2. 620 px (bar 356): « 100 % »;
  3. 560 px (bar 296): « 61 mots »;
  4. 500 px (bar 236): « Ligne 26, colonne 1 »;
  5. 360 px (bar 96): « Seul ». Only the ✓ is left.
  The counter never hides, never moves, never overlaps (`ov=0` at every width, down and up).
- 900 px with « Problèmes » open (`s1-900-panel-full.png`, bar 258): ✓, « Seul », « Ligne 26, colonne 1 ». Clean, nothing cut.
  The drawer covers « Relire » (known) and the header menu icon sits on the « Historique » tab (UX-E2E4d-3, carried).
- 400 px (bar 136): « ✓ Seul ». 360 px (bar 96): ✓ only. Nothing cut, no horizontal scroll (`docSW` = window width).
- Back to 1280 px: all seven items return (`s2.log`, UP). 
- Walkthrough questions: want and notice (yes: the bar still says the essentials), associate (yes), see it worked (yes, the
  bar re-flows in the same frame). The ✓ alone at 360 px is understandable next to nothing else but loses the position; that is
  the intended order.
- Flicker while typing (`s5.log`, 19 widths from 500 to 740 px, each reached from 120 px wider; 20 to 100 characters typed, the
  position growing from « colonne 1 » to « colonne 100+ » and « Ligne 9 » to « Ligne 10+ », words 61 to 1 000): the item set
  changed **at most once** per run, in one direction: at 520 px « Ligne 7, colonne 23 » leaves for good when it grows (0.78 s);
  at 600 px « 100 % » and then « 571 mots » leave when the position grows past 3 digits, and « 621 mots » returns when it shrinks.
  No item goes and comes back inside a run; no flicker. 

### UX-E2E4f-2, minor (2): a big jump in width leaves an item cut at the edge

- Screenshots: `s3-jump600.png` (« 61 mots », then « 1 » at the very edge: « 100 % » cut), `s7-dark-error-600-full.png` (« 100 »
  cut, dark), `s7-strip.png` (rows 2, 6, 10, 14: 600 px, light, dark and forced colours, clean and error), `s7-panel-jump900.png`
  (« 4 mots » printed past the end of the bar, over the drawer).
- Repro 1: 1) Open a Typst document at 1280 px. 2) Make the window 600 px wide in one move (maximise then restore, tile, or a
  fast drag), 3) look at the right of the bar: the zoom is cut. Repro 2: 1280 px, open the « Problèmes » drawer with Shift+click on
  the counter (bar 636 px), then restore from 1280 to 900 px in one move: « 4 mots » lies past the bar's end. Repro 3: Ctrl+S
  mode (« Non enregistré » showing), 900 px to 700 px: « 100 % » cut.
- Measured (`s3b.log`, `s7.log`, `s10.log`): from 1280 px, targets 590, 600, 610, 620 px: « 100 % » [591-630] outside a 336 px
  bar (scrollWidth 376 against clientWidth 336); targets 540 and 560 px: « 61 mots » [520-569] outside a 296 px bar; target 580 and
  520 px and below: right. 8 of 8 repetitions of 700 to 600, 1280 to 600 and 900 to 540 overflow; 640 to 600, 620 to 600 and
  1280 to 560 are right 8 of 8. The overflow stays indefinitely (still there after 3 s) until the next resize or until the
  position text changes width. The same width reached in 20 px steps is right (`s2.log`). So the shown set depends on the path
  taken, not on the room.
- Heuristics: 8 (aesthetic), 1 (a half-read value looks like a wrong one: « 1 » or « 100 » for « 100 % »). Walkthrough question 4
  fails: the person sees a cut zoom.
- Cause, for the fixer to check (read after the fact, not proven here): the plan's fit decides from each item's last measured width
  and shows or hides with cached widths (§2, « Stability »); a jump seems to skip the pass that would hide the item.
- Expected: after any resize, the bar's content fits the bar (scrollWidth ≤ clientWidth) whatever the previous width.
- Proposed failing e2e test (`frontend/e2e/ux/UX-E2E4f-2.spec.ts`): open a Typst file with « Bonjour le monde. », for each pair (1280,
  600), (700, 600), (900, 540), (1280, 900) with the drawer open: set the first width, wait 500 ms, set the second, wait 500 ms,
  assert `footer.bot` scrollWidth ≤ clientWidth and `statusOverlaps` empty. The existing E2E4f-1 only goes down by one
  route, which is why it passes.

### UX-E2E4f-3, minor (2): « Non enregistré » is cut at 400 and 360 px

- Screenshot: `s10-strip.png` (rows 3 and 4: « Non enregis », « Non enr »). Repro: Menu principal, Préférences, « Avec Ctrl+S »,
  type, narrow the window to 400 px or less. Measured: the text [318-417] in a 136 px bar (scrollWidth 163), same at 360 px.
- The plan knows it (« The Ctrl+S mode at 360 px … is not measured here → UX1 »): the item never hides by design (ST-3), and the
  ⋯ item that ST-3 promises does not exist yet. Filed here because the walkthrough scenario is 360 px and a person in manual mode
  sees a cut word where the plan promises « never hide ».
- Expected: either a short form (a dot or « ● ») below a width, or the bar keeps room for it. Proposed failing test: Ctrl+S mode,
  type, 400 px, assert the « Non enregistré » text box ends inside the bar; tie it to UX1.

### UX-E2E4f-4, minor (2): the header runs off the window, and the work area shrinks to nothing

- Screenshots: `s9-full-400.png` (file column 264 px, 136 px for the rest; the header stops at the eye icon), `s9-full-560.png`,
  `s9-full-360.png`. Measured (`s9.log`): at 560 px « Partager » [507-603], « Relire » [609-643] and « Menu principal » [649-685]
  lie past the window; at 400 px everything after the first three header buttons does. No horizontal scroll, so no way to reach
  them. Below about 700 px the preview covers the editor (the eye button switches).
- Not caused by this block (the file column keeping 264 px is named in the plan and in UX-E2E4d-1); it is what makes the 400 and 360
  px steps of the scenario meaningless for a person. Not tried: collapsing the file column with the panel button, which may give
  room. This is the S13 (resize) family: candidate for E2E4g or UX1. Expected: no control is unreachable at 360 px.

## S2, the count spoken (clean, error, clean)

A MutationObserver on every `[aria-live]`, `[role=status]`, `[role=alert]`, installed before load (`s6.log`, « LIVE »):

| Change | Text that entered a live region | Delay after Ctrl+S |
|--------|---------------------------------|--------------------|
| open document, clean | « Mise à jour… » (existing preview region) only | |
| clean to 1 error | the preview notice, then « 1 erreur » in `problems-speech` (polite) | about 270 ms |
| typing with the error kept, with and without save | nothing from the counter (only the preview's « Mise à jour… ») | |
| 1 error to 4 errors (button name reads « 4 erreurs ») | nothing from the counter | |
| 4 errors back to 1 | nothing | |
| error to clean | « Aucun problème » | about 270 ms |
| clean to 1 warning | « 1 avertissement » | about 300 ms |
| warning to clean | « Aucun problème » | about 300 ms |
| clean to error again | « 1 erreur » again (the region is emptied first, so it is spoken twice in a row) | about 270 ms |
| page reload with an error present | nothing (no 0-to-n crossing was seen) | |

Verdict: pass. The wording is plain French, the region is polite, nothing at each keystroke, nothing between two non-zero counts.
Two polite messages arrive together at clean to error (the preview notice and « 1 erreur »); they queue, which is fine.

### UX-E2E4f-7, cosmetic (1): the region keeps a stale count

- After 1 error becomes 4, `problems-speech` still holds « 1 erreur » (`s6.log`, « ATTR several »), while the button's name says
  « 4 erreurs ». A screen reader moving to the region by its own commands (not through the live announcement) reads « 1 erreur ».
- Expected: the region is emptied a moment after it speaks, or follows the count without announcing (it is polite, and the
  announcement is what the spec asks for). Proposed test: after 1 to 3 errors, assert the region's text is empty or equals the
  count.

## S3, tooltip, aria-label, click with no problem

- Clean: button name « Problèmes du document : Aucun problème »; `title` « Aucun problème. Liste des problèmes : Maj+clic ou clic
  droit. ». Error: « Problèmes du document : Problème suivant, 1 erreur »; `title` « Problème suivant : F8 ou clic. Liste des problèmes :
  Maj+clic ou clic droit. ». Warning: « …, 1 avertissement », same `title`. Several: « …, 4 erreurs ». All read from the DOM
  (`s6.log`, « ATTR »); the icons stay `aria-hidden`, the number is read once. The tooltips are native `title`s, so headless Chrome
  draws none (`s3-hover-clean.png` shows the hover pill, widened to hold « Aucun problème »); the text is exact in both states.
- Click with no problem (`s3-click-clean.png`): nothing moves, no toast, no live text. Right click opens « Problèmes » with
  « Aucun problème » (`s3-rightclick-clean.png`, blue focus ring on the counter). Shift+click opens it too. This is what the new hint
  promises, so a person who reads the hint is not misled. The silent plain click is the first expected behaviour of UX-E2E4d-4.
- Error: click selects `titreInconnu` in the editor; Enter on the focused counter does the same, Shift+Enter opens the drawer.
- axe-core on the footer: 0 violations (light with an error, dark, forced colours, forced dark; `s6.log`, `s7.log`).

## S4, dark and forced colours at 600 px

- Dark (`s7-dark-error-600-full.png`, `s7-strip.png` rows 1 to 8): text stays readable, the counter's ⊗ is orange-red with its
  number, « Seul » has its grey dot, the header and the amber banner keep their colours. No overlap. The 600 px bar is cut at
  « 100 » after a jump (UX-E2E4f-2), as in light.
- Forced colours (`s7-strip.png` rows 9 to 16, light and dark variants have the same numbers in `s7.log`): the ✓ and ⊗ keep their
  shapes (red is lost, the shape tells them apart), the numbers stay. axe: 0 violations.
- Gradual path (1280, 1000, 900, 800, 700, 600, 500, 400) at 600 px: even this path overflows « 100 % » by 24 to 40 px
  (`s7.log`, « out »), so « 600 px, then 500 px » is not a clean pass as the plan's test suggests; see UX-E2E4f-2.
- With the drawer open at 600 px (`s4-dark-error-600-full.png`): the drawer covers the page and the header; the bar is 84 px wide
  and shows only the counter, at 400 px 12 px wide and the counter's « 1 » is cut. Same family as UX-E2E4f-4.

### UX-E2E4f-8, cosmetic (1): no presence dot in forced colours

- `s7-strip.png`, rows 9 to 16: « Seul » without its dot (rows 1 to 8, dark, have it). The dot is a coloured background, which
  forced colours removes; the word « Seul » carries the information, so nothing is lost. Expected: a border or `forced-color-adjust`
  so that the dot stays. Not caused by this block.

## What the plan promises and was not found on the screen

- The ⋯ item (never hides; extension items go there): there is no ⋯ in the status bar in any state (the plan puts it in UX1).
  The « extensions go to ⋯ » rule could therefore not be exercised.
- `data-fit="hidden"` on hidden items: not read; the hidden items have `display: none` (`s1.log`: `hid` lists `status.words`,
  `status.zoom`).
- Order seen against the plan's drop order: the language and the page go first (by the old fixed rule), then the zoom, the words,
  the position, the presence. The plan's order (extensions, type, file, preview, caret, presence) puts the zoom (type) before
  the page (preview); the screen shows the reverse; see UX-E2E4f-5.

### UX-E2E4f-5, cosmetic (1): Page and Typst go while there is room

- Screenshot: `s1-strip.png` row 2 (900 px): a 275 px empty stretch between « Seul » and « Ligne 26, colonne 1 », yet « Page 1 sur 1 »
  and « Typst » are gone. Measured: they leave between a bar of 656 and 636 px (`s2.log`), the same 640 px container width as the old
  `data-narrow="hide"` rule (plan §1), and they come back at 920 px going up.
- Expected: they stay until the fit needs the room, after the zoom. Proposed test: at 900 px, assert « Page 1 sur 1 » is visible
  while the bar has slack of at least the item's width.

### UX-E2E4f-6, cosmetic (1): hysteresis wider than the plan's 8 px

- `s2.log`: going down, the zoom leaves at a bar of 356 px (620 px window); going up it comes back at a bar of 456 px (720 px window);
  the words leave at 296 and return at 336; the position leaves at 236 and returns at 276. The plan says a hidden item returns when
  its width plus 8 px fits in the slack; 40 to 100 px of room stay empty. Not flicker (it prevents it), but the screen depends on
  the route (UX-E2E4f-2 is the same family). Expected: the return point close to the departure point, or a documented margin.

## Summary for the integrator

- Severity 3 and 4: none. Severity 2: UX-E2E4f-2 (recommend fixing before merge: the block's own aim), -3 (known, deferred
  → UX1), -4 (outside the block; S13). Severity 1: -5, -6, -7, -8.
- Re-walk needed after a fix: S1 with the jump pairs of UX-E2E4f-2, S4 at 600 px, and Ctrl+S mode at 700 and 400 px.
