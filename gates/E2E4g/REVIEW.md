# E2E4g — review of the plan and the gate before the freeze

Standard tier: blind Opus review with a checklist (Codex out until 2027-01-06, agy quota out, Grok without credits).

## Round 1 — REJECT (2 blockers, 5 majors, 9 minors)

| # | Finding | Applied |
|---|---|---|
| B1 | E2E4g-2 cannot pass: at 400 px the measured fit drops Present alone, so « Relire » and « Voir les personnes » stay | `tiny` state (< 560 px) forces §3.4's very narrow header; bound tested at 559/560 with a mutant |
| B2 | The title (`minmax(0, max-content)`) vanishes before any button, and a slack measured from the title's natural width makes reshowing depend on the file name and on the path the window took | title floor `minmax(6em, max-content)`; deficit and slack against the floor; E2E4g-1 goes back up to 1280 px |
| M3 | Undeclared deviations from §3.4: the preview as a third overlay, the Extensions menu of §4.30 | declared in plan §2 (→ UX1) |
| M4 | An outside press would close the drawer while its own dialogs are open | scrim under the overlay takes the outside press alone; E2E4g-4 presses inside the diff dialog |
| M5 | Focus target after Escape not named; no Escape path named | `onEscape`; focus to the header button that toggles the overlay; E2E4g-4 asserts the files button |
| M6 | The narrow toggle's setting rule has no proof | `sidebarToggle` pure with the `setting` mutant; E2E4g-4 checks the stored setting at 1100 px |
| M7 | Overlay drawer width at 360–400 px; z-index against the find bar (30) and the grid (6) | `min(380px, 100%)`; panes `isolation: isolate`, drawer z-index 10; E2E4g-3 hits a point inside it at 1100 and 400 px |
| m | `"footer"` only in E2E4g-3's shape check | `footer` or `status.bar` accepted |
| m | E2E4g-4's shape check does not require « one at a time » | requires « Relire », `diff-view`, 1100 |
| m | The status text hidden with `display: none` silences `role="status"` | visually hidden span, `title` on the dot |
| m | `WIDE = 1000` for the preview default, a second threshold | declared, → UX1's single width fit |
| m | Files overlay placement unclear | plan §2: from the header's bottom to the window's bottom, over the bars below the header |
| m | No hit-test of the files button while its overlay is open | E2E4g-4 |
| m | E2E4f's « at 360 px something has had to go » on a 360 px column | measured on main's code with the files side closed: one item hidden at 360 px (probe archived) |
| m | Caps and mutant mapping | mutants timeout 540 s (seven mutants); caps 2030 s ≤ 2400 s |

## Round 2 — REJECT (1 major, 5 minors); every round-1 blocker and major resolved

The reviewer would accept without another round once the major and minor 2 are applied; both are applied.

| # | Finding | Applied |
|---|---|---|
| 1 | Major: a window-level scrim could lie above the header's popovers, which `.column`'s `container-type` traps in its stacking context | files overlay and scrim inside `.column`; header `position: relative` above them; E2E4g-4 opens « Menu principal » with the files overlay open and hits an item |
| 2 | The drawer's scrim must live in `<main>` (a stacking context too) and cannot cover the bars | plan §2 says so: a press on the bars leaves the drawer open |
| 3 | The status text in `tiny` described two ways; forced items as fit candidates | the fit decides the status text alone; forced items are not candidates |
| 4 | Slack measured on the stretched group boxes stays 0 | measured from the groups' drawn children, as `StatusBar` |
| 5 | One Escape could close a menu and the overlay | the overlay's Escape yields while a menu or popover inside it is open |
| 6 | Mutants cap tight | E2E4f's control plus five mutants took 13.6 s (`resume/code-mutants.json`): eight runs fit 540 s widely |
| 7 | Shape checks fine; no mutant on the forced `tiny` set | E2E4g-2 at 400 px covers it in the browser |
