# UX walkthrough, block E2E4g (the header and the side panels fit the window), 2026-12-16

Scope: the uncommitted candidate in the worktree `/home/mathieu/GolandProjects/inkwell-E2E4g` (plan
`docs/plans/2026-12-16-e2e4g-header-and-sides-fit.md`, spec `docs/design/spec.md` §3.4; `bin/inkwell-server` built 17:23:35,
after the last source edit, 17:22:57). Replay of the E2E4f walkthrough (`docs/ux/walkthrough-2026-12-16-e2e4f.md`:
UX-E2E4f-1, UX-E2E4f-4) and of the carried-over UX-E2E4d-3. Method: real instances (Typst document, French), profiles from
`scripts/scratch.sh --app` (on disk, removed at the end), run through `scripts/heavy.sh`, driven by Playwright/Chromium (light;
dark and axe for the overlays). One instance for the single-person scenarios, two instances (Alice, Bob, paired by invitation)
for the review scenario; Alice's and Bob's screens both looked at. The screen was looked at first (every screenshot below
opened), the plan only afterwards. No source file was touched and no git write was made; no probe spec was left in
`frontend/e2e/ux/`. The throw-away drivers are in `/var/tmp/walk-e2e4g/` (outside the repository; `walk1` to `walk18`,
`run.sh <name>`), the captures and numbers in `gates/E2E4g/ux/` (`w*.png`, `w*.log`; git-ignored by `/gates/*/*`, so not
committed). Not done: forced colours, 200 % browser zoom, a real screen reader, netsim/offline (the sync dot at a bad network),
heights other than 760 px, time-to-feedback measurement (waits of 300 to 700 ms were used, nothing looked late), choosing a
second file in the files overlay (the files side and the command palette offer no way to create one).

## Decision

Verdict: **no defect of severity 3 or 4, so nothing is blocked by the scale.** The block does what it set out to do: at no
width from 1400 down to 320 px does a header control lie past the window or under the drawer, the drawer no longer covers the
header, the files side becomes an overlay below 900 px and the hidden header commands are at the top of the main menu, once
each. UX-E2E4f-1, UX-E2E4f-4 and UX-E2E4d-3 are fixed. What remains is about **keyboard and focus on the new overlays** and one
**clipped tab row at 360 px** (four defects of severity 2, two of severity 1). I would merge, and put UX-E2E4g-1 and -2 in the
same wave, because Escape is the first thing a person tries on an overlay and it does nothing on the normal path.

| Id | Severity | One line |
|----|----------|----------|
| UX-E2E4g-1 | minor (2) | Opening the files overlay or the « Relire » drawer leaves the focus on the header button; Escape then does nothing (it works only from inside), so the plan's « Escape closes it » is true only on a path nobody takes |
| UX-E2E4g-2 | minor (2) | Focus order of the overlays: from the files button, Tab never reaches the file list (30 Tabs and out; Shift+Tab reaches it); with the drawer open below 700 px the focus goes to controls hidden under it |
| UX-E2E4g-3 | minor (2) | The drawer's tab row is wider than the drawer: at 360 px « Problèmes » reads « roblèmes » and « Activité » « Activit »; at 900 to 1200 px « Activité » touches the window edge (10 px past) |
| UX-E2E4g-4 | cosmetic (1) | Neither overlay dims what is behind it: the rest of the window looks live, a press only closes the overlay; the files overlay also hides the left of the status bar, the error count included |
| UX-E2E4g-5 | minor (2) | At 560 px and below, with the preview on (kept from a wider window), the work area shows only the preview: the person's text is not on screen, the Preview button is gone from the header below 560 px, only the menu says « Aperçu ✓ » |
| UX-E2E4g-6 | cosmetic (1) | At 360 px and below the sync state is a bare coloured dot (grey « Seul », green « Synchronisé ») with only a `title`: colour alone, no tooltip on touch |

Fixed from the earlier walkthroughs: UX-E2E4f-1, UX-E2E4f-4, UX-E2E4d-3 (details below). Still open and not caused by this block:
the unrelated finds of E2E4f (-2, -3, -5, -6, -7, -8) were not re-walked here, except that the status bar still hides items
without overlap at every width seen.

## Scenario results

| Scenario | Verdict | Evidence |
|----------|---------|----------|
| 1. Writer on a small laptop (1100, 900, 700) reviews Bob's change through « Relire » and « Problèmes » | **Pass** at 1100 and 900; **pass with defects** at 700 (UX-E2E4g-1, -2, -3) | `w5-relire-*.png`, `w9-alice-*.png`, `w10-problems-900.png`, `w10-problems-700.png`, `w12.log` |
| 2. Person on a 360 to 560 px window shares the project and opens the people list | **Pass** (Share is always in the header; the people list is the avatar stack down to 560 px, then the menu item « Voir les personnes ») | `w8-400-partager.png`, `w8-400-people.png`, `w2-menu-400.png`, `w2-menu-360.png`; defects UX-E2E4g-5, -6 |
| 3. Keyboard only on the overlays | **Fail** (UX-E2E4g-1, -2) | `w4.log`, `w14.log`, `w18.log`, `w4-A-escape.png` |
| 4. Widths back and forth (1280-600, 900-400, drawer and overlay open while jumping) | **Pass** | `w6.log`, `w7.log`: no horizontal scroll, no control past the window, the per-width state comes back |
| 5. Dark, axe (A and AA) | **Pass** | `w17-dark-*.png`, `w17.log`: 0 violations on the files overlay at 700, the drawer at 700, the menu at 400, the files overlay at 400 |

## S1, the writer on a small laptop (1100, 900, 700 px), Alice and Bob

Steps: Alice writes a Typst document, invites Bob (`pair`), Bob adds a line containing an error, Alice narrows her window and
reviews.

- 1100 px (`w1-1100.png`, `w5-relire-1100.png`): files column (264 px), the header with Preview, Present, avatar, Share,
  Relire, menu, the format bar and the status bar. Nothing cut. Bob's own screen at 1100 (`w9-bob-after.png`) shows Alice's
  caret label and the same header.
- « Relire » at 1280 and 1200 px (`w5-relire-1200.png`): the drawer pushes the work area (editor box 264 to 820 px at 1200, 264 to
  900 at 1280), starts under the header, the Relire button stays visible and pressed (blue ring); « Problèmes » is on the first
  tab. At 1199 px it overlays instead (`cm` 264 to 1199): the 1200 px bound is exact. Looks right.
- 900 px, drawer open (`w5-relire-900.png`, `w10-problems-900.png`): header complete (Preview, Present, People, Share, Relire,
  menu), the drawer from y = 93 over the preview, the editor still visible and clickable on its left (hit test at the editor line:
  `cm-line`). **UX-E2E4f-1 is fixed**: at the centre of the « Relire » button the topmost element is the button itself (`w5.log`,
  `relTopEl: "Relire"` at every width), and « Partager » is no longer under the drawer.
- Alice's review: in the Problèmes tab the entry « Erreur : Ce nom n'est pas défini. main.typ, ligne 5 », « Vérifiez le nom ou
  importez sa définition. », « Détails techniques » (`w10-problems-700.png`). Plain French, no jargon. The Historique tab lists
  the versions (« Maintenant », « Vous … 2 modifications »). Walkthrough questions: want (yes), notice the Relire button (yes,
  and it shows pressed), associate (the branch icon is not a word; its name « Relire » is in the tooltip and the menu; acceptable),
  see it worked (yes).
- 700 px (`w9-alice-700.png`, `w10-problems-700.png`): files side starts closed, header complete, the drawer (380 px) overlays the
  preview and the right half of the editor; line 5 « Étape de Bob avec #inconnu(2). » is half under it. A press on the visible
  part of the editor closes the drawer and puts the caret there (`w11.log`: the text typed after the press went into the editor), so
  editing while reviewing needs one extra press; that is the plan's scrim, and it works. See UX-E2E4g-4 for the missing dimming.
- Bob adds text while Alice's drawer is open: no layout change, no overlap (`w9-alice-*.png`).

### UX-E2E4g-3, minor (2): the drawer's tab row is wider than the drawer

- Screenshots: `w18-drawer-360.png` (« roblèmes » at the left edge, « Activit » at the right), `w5-relire-1200.png` and
  `w5-relire-900.png` (« Activité » ends at the window edge), `w6-E-400.png`.
- Repro: any width, open « Relire »; at 360 px (drawer `min(380px, 100%)` = 360 px) read the tab row. Measured (`w5.log`): at 1200 px
  the drawer starts at 820 and the last tab box is 1133 to 1210; at 900 px 833 to 910; at 560 px 493 to 570: the row is about 390 px
  wide in a 380 px drawer (or 360 px at the narrowest), so it is 10 px past the window at every width, and 30 px at 360.
- Why it matters for the persona: « Problèmes » is the tab she needs, and at 360 px its first letter is not on screen. Heuristic 8
  and 4 (a tab bar that is cut looks broken). Walkthrough question 2 (notice) is weakened: « roblèmes » is still tappable.
- Expected: the tab labels fit the drawer width (or the row scrolls with a visible cue), at 360 px too. Proposed failing e2e test:
  at 360 and 1200 px open « Relire », assert each `[role=tab]` box lies inside the window.
- Also seen, same screenshot: the filter selects read « Toutes les personne » (the label cut), cosmetic and older than this block.

## S2, the person on a 360 to 560 px window: share and people

Steps: widths 560, 540, 400, 360, 340, 320; read the header, open Partager, open the people list.

- Header content per width (`w10.log`, `w9.log`): 1280 to 600 px all seven controls; 580 and 560 px Present is gone, Preview, People
  and Relire stay; 540 px and below only the files button, the status, the title, Share and the main menu (the plan's forced
  « very narrow »). At every width the right edge of the last control is 6 px from the window (`maxR = iw - 6`): nothing past the
  window, no horizontal scroll (`sw` = `iw`). **UX-E2E4f-4 is fixed**: at 400 px the work area is 400 px wide, not 136
  (`w6.log`, `cm [0,400]`).
- Main menu at 400 and 360 px (`w2-menu-400.png`, `w2-menu-360.png`): « Voir les personnes », « Relire Ctrl+Maj+H » on top in their own
  group, then the existing groups; « Aperçu » and « Présenter » appear once. While the drawer is open, the menu entry « Relire »
  carries a check mark (`w8-400-menu-while-open.png`), so the state is readable and a second choice closes it.
- Partager at 400 px (`w8-400-partager.png`): the dialog « Écrire à plusieurs » is readable, its buttons are reachable. The last
  paragraph (« Toute personne qui a cette invitation peut rejoindre le document… ») runs against the dialog's bottom edge at 760 px
  of height; not this block, not filed.
- People list from the menu at 400 px (`w8-400-people.png`): the dialog « Personnes » opens on top of the open drawer and the
  drawer stays open behind it (the plan's « a dialog is not an outside press »). At 560 px the avatar stack opens it directly.
- Walkthrough questions: want (yes), notice (Share yes; the people list is a menu item at the top of the menu, the first line, found
  at once), associate (yes), see it worked (yes). Heuristic 2: « personne » everywhere, no « pair ».

### UX-E2E4g-5, minor (2): at 560 px and below the text is off screen

- Screenshots: `w1-560.png`, `w9-alice-500.png`, `w10-360.png`, `w10-320.png`.
- Repro: write in a window wider than about 1000 px (the preview is on by default there), then narrow the window to 560 px or less
  (tile it). The work area shows the preview and the amber banner « Le document contient des erreurs… » over the whole width; the
  editor is not on screen. At 560 px the Preview button is in the header (pressed); at 540 px and below it is gone and only the menu
  has « Aperçu ✓ ». The person who just stopped typing sees no text.
- It is the plan's declared deviation (2) (the preview still beside the source down to a 560 px work area, then over it; → UX1), and the
  old « the eye button switches » behaviour of E2E4f-4, now reachable through the menu. Filed because the 360 to 560 px persona
  meets it first, and the way out (menu, « Aperçu », uncheck) is not suggested anywhere. Heuristics 6 (recognition) and 1.
- Expected: below the width where two panes no longer fit, the source is what is shown, or the header says that the preview covers it.
  Proposed e2e test: at 400 px with the preview on, assert the editor box has a positive width or a visible control names the
  switch.

### UX-E2E4g-6, cosmetic (1): the sync state is a colour at 360 px

- Screenshots: `w10-360.png`, `w10-320.png` (a green dot, nothing else, left of the title); `w1-360.png` (« Seul » is still a word at
  360 px when alone, because it fits).
- Measured (`w10.log`): the status box is 110 px wide down to 400 px (« Synchronisé » shown), 24 px at 360, 340 and 320 px (dot only,
  `title` kept, the live region keeps speaking). Down to 360 the fit is correct and no overlap. The dot's colour says
  « synchronisé »; offline and error states were not looked at (netsim not run), so whether they differ by shape as well as colour is
  unknown. On a touch screen a `title` is not shown. Heuristic 1 (visibility of status), WCAG 1.4.1 (use of colour) for the dot alone.
- Expected: a shape or a short text for the non-nominal states, and the full text in the main menu's top group. Proposed test:
  at 360 px with the second person offline, the status control has an accessible name and a visible mark besides colour.

## S3, keyboard only on the overlays

Steps (`w4.log`, `w14.log`, `w18.log`): at 700 px open the files overlay with Enter on the files button, press Escape; Tab through
the page; Shift+Tab from the files button; open with the mouse then Escape; open « Relire » at 400 and 360 px and Tab; Escape from a
tab of the drawer.

- Focus visibility: a blue ring on the focused button (`w4-A-escape.png`, `w5-relire-1200.png`). Good.
- **Escape works from inside the overlay and returns the focus**: with the focus on the file row, Escape closes the files overlay and
  the focus is on the files button (`w4.log`, « C escape »); with the focus on a drawer tab at 400 and 360 px, Escape closes the drawer
  and the focus is on « Menu principal » (`w18.log`). A menu opened over the overlay takes its own Escape first, the overlay stays
  (`w3.log`, « esc from menu »). A dialog over the drawer is not an outside press. All as the plan says.
- **Escape does not work from the place the focus actually is**, see below.

### UX-E2E4g-1, minor (2): Escape does nothing after opening an overlay

- Screenshots: `w4-A-escape.png` (overlay still open after Escape, ring on the files button), `w3-700-escaped.png` (focus on
  « Relire », overlay still open).
- Repro: 1) 700 px. 2) Click « Panneau de gauche » (or focus it and press Enter): the overlay opens and the focus stays on that
  button. 3) Press Escape. Measured (`w4.log` « A open / A escape », `w14.log` « Escape after mouse open »): `aria-pressed` stays
  `true`, the overlay stays open, 0 of 3 tries. Same with the focus on the header after Tab (`w3.log`, « after Escape »), and
  with the « Relire » drawer open at any width (`w5.log`: « after Escape focus=button[Relire] pressed=true » at 1400 to 560 px).
  What closes it: a press outside (works, `w13.log`, `w14.log`), the same button again, or Shift+Tab then Escape (not findable).
- Heuristics 3 (user control, an overlay closes with Escape) and 7. Cognitive walkthrough, step 4: the person presses Escape, sees
  nothing happen and the ring still on the button.
- Cause, as read from the plan, not proven here: Escape closes the overlay « when the focus is inside it » (§2), and opening never
  moves the focus inside.
- Expected: opening an overlay with the keyboard or the mouse puts the focus inside it (first file, or the drawer's selected tab), or
  Escape also closes it when the focus is on its toggle; either way one Escape closes it and the focus is on the toggle. Proposed
  failing e2e test: 700 px, press the files button, Escape, assert the overlay is closed and the button has the focus; same for
  « Relire » at 700 and 400 px.

### UX-E2E4g-2, minor (2): focus order of the overlays

- Evidence: `w4.log` (« B tab1 » to « B tab30 »), `w18.log` (« tab 1 » to « tab 6 », « COVERED by … »), `w18-drawer-360.png`.
- Files overlay: from the focused files button, Tab goes Preview, Present, People, Share, Relire, menu, the format bar, the editor, the
  preview, the status bar and out of the page after 29 Tabs; it never reaches the file list. Shift+Tab from the same button lands on
  the file row at once (`w4.log` « C shift-tab »). So the list sits before the button in the order, and a person who just opened it
  with the keyboard must know to go backwards.
- Drawer: opened from the menu at 400 or 360 px (or Ctrl+Maj+H), the focus is in the editor, which the drawer covers; the next six
  Tabs go to the preview's zoom buttons and the page, all covered by the drawer (`elementFromPoint` returns the drawer's own
  buttons), so the person tabs through controls that cannot be seen. The drawer's tabs are only reached by mouse, or by shift-tabbing
  from the end of the page.
- Heuristics 7 (keyboard), 4. Expected: after opening an overlay, Tab goes to its content first; no focus on a covered control.
  Same fix family as UX-E2E4g-1 (focus moves in on open). Proposed failing test: 400 px, choose « Relire » from the menu, press Tab,
  assert the focused element is inside the drawer; 700 px, open files, press Tab, assert the focused element is in the files
  overlay.

## S4, widths back and forth and overlay state

`w6.log` (twelve jumps with the files side and the drawer open or closed) and `w7.log` (five more pairs, with a 8 s liveness check
after each jump):

- 1280 to 600 to 1280 and 1280 to 400 to 900: the header and the sides come back as they were (files pressed `true` at 1280 and 900,
  closed at 600 and 400). The person's choice made at 1280 (column closed) survives 600 and comes back (`D closed@1280`,
  `D->1280`). The overlay opened at 600 and then widened to 1280 becomes the column, open (`C->1280`); acceptable.
- Drawer open at 1280, then 900, 600, 400, 1280: it stays open and returns; at 400 the header has no « Relire » button, the drawer
  covers the work area, and the menu entry carries the check mark (S2). Never a control past the window, never horizontal scroll.
- Overlay open at 800, then 400, then 1280: still open at 400 over the work area; the column at 1280.
- No freeze, no loop: every jump answered within 3 ms (`w7.log`). (A first run of mine hung for 6 minutes on a width change; the cause
  was my own driver waiting 30 s per lookup of the hidden « Relire » button, not the page; the re-run without it is clean.)
- The 899/900 px bound has no hysteresis (a width bound on the window, not on a content measure), so dragging across it flips the
  files side between a column and a closed overlay; the work area jumps from 636 to 899 px. It cannot loop; it is what the spec says.

## S5, the overlays and the header, on the screen

### UX-E2E4g-4, cosmetic (1): the overlays do not dim the rest

- Screenshots: `w3-700-open.png`, `w17-dark-files-700.png`, `w18-drawer-360.png`, `w3-700-files-menu.png`.
- At 700 px the files overlay (264 px) covers the left of the format bar and of the editor with a drop shadow only; the format bar
  shows a cut « S » and the right half looks live. A press there closes the overlay (and puts the caret, `w11.log`), which the person
  cannot predict. The overlay also covers the left of the status bar (the « ⊗ 1 » error counter and the presence), so opening the
  files hides the problem count. Heuristics 1 and 8. Expected: a light shade over what the overlay inert-ifies (libadwaita
  `AdwOverlaySplitView` shades its content), and no loss of the error counter (or the plan states it).
- Not a defect: the header stays above the overlay; its files button toggles, its main menu opens above both (`w3-700-files-menu.png`).

## Replay of the earlier defects

| Defect | Before | Now | Evidence |
|--------|--------|-----|----------|
| UX-E2E4f-1 | at 900 px the drawer covered « Partager » and « Relire » | **Fixed**: the drawer starts under the header at every width; the topmost element at the centre of « Relire » is « Relire » at 1400, 1280, 1200, 1199, 1100, 1000, 900, 899, 700, 560 px; the menu button likewise | `w5.log`, `w5-relire-900.png` |
| UX-E2E4f-4 | below about 700 px the header ran off the window, 136 px of work area at 400 px | **Fixed**: nothing past the window from 1400 to 320 px, work area 400 px at 400 px, Share and the main menu always reachable | `w1.log`, `w9.log`, `w10.log`, `w6.log` |
| UX-E2E4d-3 | the header menu icon printed over the « Historique » tab | **Fixed**: the drawer is under the header; menu icon and tab never share a pixel | `w5-relire-1200.png`, `w5-relire-900.png`, `w5-relire-560.png` |

## What the plan promises and was not found on the screen

- Every promise of §2 and §3 that was exercised was found: window states at 900, 1200, 560 (header forced narrow at 540, not at 560);
  the drawer in the work area (pushes at 1200 and 1280, overlays at 1199 and below); the files overlay under the header, starting
  closed at 700 px, one overlay at a time (opening « Relire » closed the files, `w3-700-files-relire.png`; opening files closed the
  drawer, `w3-700-relire-files.png`); a press outside closes (no pass-through click seen on a clean document, `w13.log`); Escape from
  inside closes and puts the focus on the toggle; hidden header commands at the top of the main menu, once each; the status text
  becoming a dot at 360 px with the region still speaking.
- Promised but not seen: nothing missing. The plan's own wording explains UX-E2E4g-1 (Escape only « when the focus is inside it »)
  and the missing dimming (it says « a transparent layer »); both read as design gaps, not as bugs against the text.
- Not exercised: a second file in the files overlay (does choosing a file close the overlay? the plan does not say); the stored
  setting at 1100 px after narrow presses (covered by the plan's e2e); the title's ellipsis (every document here is « Sans titre »);
  the 560 px fit with a long file name; extensions' pinned buttons (→ UX1).
- A transient toast « Impossible de trouver cet endroit dans le document. » appeared once after a press on the preview page with
  the files overlay open, in a document with an error (`w3-700-outside.png`). It did not come back in a clean re-run of the same
  press (`w14.log`, `w13.log`: no toast, the overlay closed), so it is not filed; it is the preview's click-to-source on an erroring
  document.

## Summary for the integrator

- Severity 4 and 3: none, nothing blocks the merge.
- Severity 2: UX-E2E4g-1 (Escape does nothing after opening), -2 (focus order, covered controls), -3 (drawer tab row clipped, mainly at
  360 px), -5 (text off screen at 560 px and below with the preview on; declared deviation → UX1).
- Severity 1: UX-E2E4g-4 (no dimming, error counter hidden by the files overlay), -6 (sync state is a colour at 360 px).
- Fixed from before: UX-E2E4f-1, UX-E2E4f-4, UX-E2E4d-3.
- Re-walk after a fix: S3 (keyboard) at 700, 400 and 360 px, the drawer's tab row at 360 and 1200 px, and the replay of S4's jumps.

## Follow-up in the block (integrator)

- UX-E2E4g-1 and UX-E2E4g-2 are fixed in E2E4g: below 900 px an overlay takes the focus as it opens (its selected tab
  or first control), Escape closes it from inside or from the header, and the focus moving to what it covers (a Tab
  past its end, a problem chosen in the drawer) closes it, as a collapsed `AdwOverlaySplitView` does; the files
  overlay now follows the header in the document order. Test: « UX-E2E4g-1 and 2 … » in `frontend/e2e/ux/e2e4g.spec.ts`.
- UX-E2E4g-3, -4, -5 and -6 → UX1 (`PROGRESS.md`, with the rest of spec §3.4).
