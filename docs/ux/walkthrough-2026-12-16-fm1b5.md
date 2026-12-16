# UX walkthrough, block FM1b-5 (a binary file's earlier versions, going back, the notice), 2026-12-16

Scope: BN-12, BN-13, BN-14 of `docs/protocol/spec.md` §4.10.2 and TO-1 of `docs/design/spec.md`, merged FM1b-5 in the main
tree `/home/mathieu/GolandProjects/inkwell` at f8dfe04 (`bin/inkwell-server` built at 05:16, after the commit). Method:
two real instances (Alice admin, light theme; Bob writer then reader, dark theme) joined by invitation, profiles from
`scripts/scratch.sh --app` (on disk, removed at the end), run under `scripts/heavy.sh`, driven by Playwright/Chromium at
1100 px (one 400 px pass), disks read byte by byte, every screenshot looked at. The interface was discovered from the
screen (menu, list, buttons); the spec and the plan were read afterwards. Throw-away drivers (not committed; nothing
left in the repository, `git status` clean):
`/tmp/claude-1000/-home-mathieu-GolandProjects-inkwell/8344bfb1-14f9-4fb4-ad88-4f48aeceb35c/scratchpad/drivers5/`.
Screenshots: `…/scratchpad/walk5/` (same scratchpad root), referred to below as `walk5/<name>.png`; timings and DOM
reads in `walk5/notes.log` (last run only). Not done: forced-colors, 200 % browser zoom, netsim (bad network), Karim,
a light pass for Bob and a dark pass for Alice, a screen reader.

## Decision

Verdict: **do not merge yet: one major (severity 3), UX-FM1b5-1, blocks the merge** (and the release). It is small (a
colour). The three tasks themselves work end to end: going back and « Annuler » (both disks right in 64 to 100 ms), the
notice to the person replaced, the aggregated notice, the reader's refusal, every file byte-checked on both disks. The
nine minor defects go to the wave of FM1c, except UX-FM1b5-2 and -3 which are cheap and on the main path of scenario 2.

| Id | Severity | One line |
|----|----------|----------|
| UX-FM1b5-1 | **major (3)** | « Actuelle » is white on light grey (1.2:1), axe `color-contrast` serious, light theme |
| UX-FM1b5-2 | minor | The current version says « Pas sur cet appareil » while its bytes are on the disk, until a reload |
| UX-FM1b5-3 | minor | « Bob a remplacé votre version » lasts about 7 s and ignores the pointer (spec: 10 s with an action, paused on hover) |
| UX-FM1b5-4 | minor | Two files replaced a moment apart: the second toast erases the first after 100 ms |
| UX-FM1b5-5 | minor | Reader: the reason is only in a `title` of a disabled button |
| UX-FM1b5-6 | minor | Versions cannot be told apart (no preview, minute only, returns look like replacements) |
| UX-FM1b5-7 | minor | « Annuler » gives no confirmation; the return toast does not say it is shared |
| UX-FM1b5-8 | minor | « Activité » lines repeat and lead nowhere; the aggregated toast names nobody |
| UX-FM1b5-9 | minor | Focus: lost when the list opens; the selection moves while the focus stays on the first row; selection from an earlier list is kept |
| UX-FM1b5-10 | minor | At 400 px the list is not visible at all; at 1100 px the header menu covers « Problèmes » |

Timings (W111, from the click or the write): « Versions précédentes » to the list 51 to 70 ms (reader: 225 ms);
« Revenir à cette version » to the other person's disk 64 to 100 ms and to the toast on the next frame; keyboard Enter
to toast 177 ms; Bob's toast after Alice's write 295 to 302 ms; « Voir l'activité » to the tab 48 ms. All far under
1 s. Nothing wrong here.

## S1, Alice replaces `logo.png` several times, reads the versions, goes back, « Annuler »

Setup: `logo.png` (3 ko), `report.pdf` (200 ko) in Alice's folder before Bob joins; Alice overwrites `logo.png` with 5 ko,
7 ko and 117 ko from outside (the toast « logo.png mis à jour pour tout le monde » each time, Bob's disk follows).

- Discover (`walk5/S1-02-row-menu.png`): the row menu « … » (it shows on hover) offers « Ne pas synchroniser » and
  « Versions précédentes ». The label is what a colleague would look for; the « … » itself is only visible on hover.
- Read the list (`walk5/S1-03-versions-list.png`): the « Historique » tab shows four lines « Vous · aujourd'hui 5:31 ·
  117 ko », 7 ko, 5 ko, 3 ko; the first is tagged « Actuelle ». Who, when and size are all there, as asked, but see -1
  (the tag cannot be read), -6 (nothing tells versions apart but a size) and -9.
- Choose a version (`walk5/S1-04b-oldest-selected-500ms.png`): the row is greyed (selected), « Revenir à cette version »
  appears at the bottom of the drawer, in the primary blue. Clear, one gesture.
- Go back (`walk5/S1-05-after-revert-alice.png`, `S1-05-after-revert-bob.png`): the toast « logo.png : version précédente
  reprise · Annuler » on the next frame, a new « Actuelle » row at the top (3 ko), the replaced 117 ko stays in the list
  (five rows). Bob's disk holds the 3 ko bytes after 87 ms. Bob sees nothing on screen (he did not write the file, so
  no notice is due; his « Activité » records it, see -8).
- « Annuler » within 10 s (`walk5/S1-06-after-annuler-alice.png`): both disks hold the 117 ko bytes again after 64 to 83
  ms. Nothing says it worked but the list (a sixth row is added; -7).
- Cognitive walkthrough: want (yes, a colleague or she herself overwrote it), notice (the row menu, hover only), associate
  (« Versions précédentes » is the right words), see it worked (toast, yes). Nielsen: 1 visibility (ok, but no feedback
  after « Annuler »), 3 control and freedom (good: going back adds a version, nothing is lost), 6 recognition (violated:
  no preview), 4 consistency (the return toast says « version précédente reprise », the publish toast « mis à jour pour
  tout le monde »), 8 (ok).

**UX-FM1b5-1 (major, severity 3, blocks the merge): the « Actuelle » tag cannot be read in the light theme.**
- Evidence: `walk5/S1-03-versions-list.png`, `walk5/S4b-02-after-enter.png`; computed colour `rgb(255, 255, 255)`, 12.5 px,
  on the drawer's `rgb(235, 235, 237)`, about 1.2:1; axe-core on `[data-testid="history-drawer"]` reports
  `color-contrast`, impact `serious`, node `<span class="tag svelte-1pw2a47">Actuelle</span>` (`notes.log`, S2d). In the
  dark theme it reads (`walk5/S3-04-bob-selected.png`).
- Repro: light theme, open « Versions précédentes » of a file with two versions; look at the first line.
- Why major: the project promises WCAG AA and contrast for the low-vision persona (`docs/ux-principles.md` §9;
  `docs/engineering-principles.md` §5); and after a few returns the rows are otherwise identical (« 117 ko » twice,
  « 3 ko » twice, same minute), so the tag is the only thing that says which is in force.
- Expected: a text colour with 4.5:1 on the drawer background in both themes (the design's token for secondary text
  on a surface, or white on an accent-filled tag), and the tag also not carried by colour alone.
- Failing e2e test: « UX-FM1b5-1 the versions list passes axe color-contrast in both themes »: open the rig
  (`fm1bRig`), replace `logo.png` once from outside, open « Versions précédentes » on Alice (light) and on Bob
  (`colorScheme: dark`), run `new AxeBuilder({ page }).include('[data-testid="history-drawer"]').withRules(['color-contrast']).analyze()`
  and expect `violations` to equal `[]` on both pages.

## S2, another person replaces your image; several files; « Activité »

- Connected (`walk5/S2a-01-alice-toast.png`): Bob overwrites `logo.png` (his toast « logo.png mis à jour pour tout le
  monde · Annuler » at once); Alice's toast « Bob a remplacé votre version de logo.png · Versions précédentes · × »
  after 295 to 302 ms, her disk holds Bob's bytes. Clear, names the person and the file, offers the way back. Her
  « Activité » has one line « Bob a remplacé logo.png ».
- Follow it (`walk5/S2a2-01-followed.png`, `walk5/S2d-01-follow-3s.png`): one click opens the drawer on « Historique » for
  `logo.png`, list in 51 ms: Bob's 9 ko first, then her own 21 ko. She picks her own, « Revenir à cette version »: both
  disks hold her bytes (`walk5/S2a2-03-bob.png`: Bob gets the symmetrical toast « Alice a remplacé votre version de
  logo.png », since his version was the one replaced). Works and is symmetrical.
- Several files, one update (`walk5/S2c-01-alice.png`, `S2c-02-voir-activite.png`): Alice stopped, Bob replaces her
  `logo.png` and `report.pdf`, she restarts: « 2 de vos fichiers ont été remplacés · Voir l'activité · × »; the button
  opens « Activité » in 48 ms with « Bob a remplacé report.pdf » and « Bob a remplacé logo.png ». Good.
- Several files, two updates a moment apart (connected, the two files written one after the other): see -4.
- Bob's own replacement of a file whose winner Bob wrote gives no toast to Alice (correct, `walk5` S2b log: only the
  files she wrote are announced).

**UX-FM1b5-2 (minor): « Actuelle · Pas sur cet appareil » on the current version, which is on the disk.**
- Evidence: `walk5/S2a2-01-followed.png` (top row « Bob · aujourd'hui 5:34 · 9 ko  Actuelle  Pas sur cet appareil »);
  `notes.log` S4: Alice's disk holds the 9 700 bytes, the row still says it after 2 s; after a reload the second tag is gone.
- Repro: Bob replaces Alice's file, Alice clicks « Versions précédentes » in the toast (the bytes are still arriving at that
  moment), keep the list open.
- Why: the list is computed once and not refreshed when the bytes land; the sentence contradicts the file she can open
  and « Actuelle » is next to it (heuristic 1, 9). It is the first thing she reads on the main path of BN-14.
- Expected: the row follows the store (tag removed within a second of the arrival) or shows « En cours de réception ».
- Failing e2e test: « UX-FM1b5-2 the current version never says "Pas sur cet appareil" once its bytes are on the disk »:
  in `fm1b5.spec.ts` after the concurrent replacement, follow the toast, `await expect.poll(() => holdsBytes(aliceFile("logo.png"), bobBytes))`,
  then `await expect(versionsOf(alice).getByRole("option").first()).not.toContainText("Pas sur cet appareil")` with a 5 s timeout.

**UX-FM1b5-3 (minor): the notice's toast lasts about 7 s and ignores the pointer.**
- Evidence: `notes.log` S2d: 7 119 ms and 6 584 ms; S5: 7 310 ms with the pointer on the toast. The return toast with
  « Annuler » lasts 10 017 ms. Design spec §S1 (`docs/design/spec.md`, « Durées »): 10 s with an action, the timer
  pauses on hover and on focus.
- Repro: Bob replaces Alice's file; do not touch anything; time the toast; repeat with the pointer on it.
- Why: she may be reading or typing elsewhere; the toast is the only way to the list from the notice (the « Activité »
  line leads nowhere, -8); Nielsen 3, 7.
- Expected: 10 s, paused on hover and focus, like the other toasts with an action.
- Failing e2e test: « UX-FM1b5-3 the replacement notice stays 10 s and waits for the pointer »: after the notice appears,
  `page.mouse.move` onto it, wait 12 s, expect it still visible; move away, expect it gone between 9.5 and 11 s.

**UX-FM1b5-4 (minor): a second notice erases the first after 100 ms.**
- Evidence: `notes.log` S2b: « … version de logo.png » at 227 ms, replaced by « … version de report.pdf » at 326 ms.
  Offline return (one update) gave the aggregate correctly (S2c).
- Repro: connected, Bob overwrites two of Alice's files one after the other in the same second.
- Why: Alice reads the one that stayed (report.pdf) and never knows logo.png was replaced unless she opens
  « Activité » (TO-1 says the replaced toast stays catchable; it is, but not announced). BN-14's « au plus un toast »
  is per update, and the updates arrive one by one.
- Expected: notices arriving within a short window (about 2 s) merge into « 2 de vos fichiers ont été remplacés ».
- Failing e2e test: « UX-FM1b5-4 two replacements within a second give one notice for both »: Alice writes both files,
  waits for Bob's disk, Bob writes both back to back, expect the text « 2 de vos fichiers ont été remplacés » on Alice,
  and never a lone « votre version de logo.png » followed by another toast.

## S3, a reader opens the versions

Alice sets Bob « Lecteur » (« Voir les personnes » › « Rôle de Bob »). Bob (dark): the blue band « Vous lisez ce
document sans pouvoir le modifier. Pour écrire, demandez à un admin de vous donner le rôle Écriture. »
(`walk5/S3-01-bob-reader.png`); row menu then « Versions précédentes »: list in 225 ms, authors read « Vous » and
« Alice » (`walk5/S3-03-bob-list.png`). Selecting a version shows « Revenir à cette version » greyed, disabled
(`walk5/S3-04-bob-selected.png`); nothing is written, both disks unchanged (checked in the e2e and here). axe on the
drawer in the dark theme: no violation.

**UX-FM1b5-5 (minor): the reason lives in a `title` of a disabled button.**
- Evidence: `walk5/S3-05-bob-hover.png` (1.5 s of hovering, no text on screen; headless tooltips are not painted, but the
  DOM read confirms: `title="Vous pouvez lire et comparer, pas modifier : votre rôle est lecteur."`, `disabled`,
  `aria-disabled` null, `aria-describedby` null, `notes.log` S3).
- Repro: reader, open versions, select a version, look at the drawer; Tab to the button.
- Why: a disabled button cannot take focus, so the keyboard and the screen reader never reach the sentence; on touch
  there is no hover. The banner of the main pane says why only indirectly (write right), and Léa's lens is exactly this
  (heuristics 9, 10; ux-principles §9). The task still succeeds (nothing offered, no data risk), hence minor.
- Expected: the sentence shown under the button (`aria-describedby`), « Vous pouvez lire et comparer, pas modifier : votre
  rôle est lecteur. », the button `aria-disabled` rather than removed from the tab order.
- Failing e2e test: « UX-FM1b5-5 the reader sees why going back is unavailable »: with Bob a reader and a version selected,
  `await expect(drawer(bob).getByText(/votre rôle est lecteur/)).toBeVisible()` and
  `await expect(bob.getByRole("button", { name: "Revenir à cette version" })).toHaveAccessibleDescription(/lecteur/)`.

## Remaining findings (across S1 to S3)

**UX-FM1b5-6 (minor): versions cannot be told apart.**
- Evidence: `walk5/S1-03-versions-list.png`, `S4b-02-after-enter.png` (rows « Vous · 5:40 · 21 ko », « Bob · 5:40 · 9 ko »,
  « Vous · 5:40 · 117 ko », « 3 ko » twice; the whole list in the same minute); the file pane says « Ce fichier ne peut
  pas être ouvert. » for the image itself (`S1-03`).
- Why: a person looking for « the logo from this morning » can only go back by trial and error, each trial adding a row
  and a write shared with everybody (Nielsen 6 recognition). The preview is declared out of scope for FM1c (plan §6), so
  this is a recorded deferral; the other half is not: a return or an undo is a row like any other (no « reprise »
  mention), and the time has no seconds.
- Expected (for this wave): label a row written by going back (« Reprise de la version de 5:31 »), seconds or « il y a
  2 min » in the line; preview in FM1c.
- Failing e2e test: « UX-FM1b5-6 a version written by going back is named as such »: go back to the oldest, expect the
  new top row to contain « Reprise ».

**UX-FM1b5-7 (minor): no confirmation after « Annuler », and a toast that does not say who gets it.**
- Evidence: `walk5/S1-06-after-annuler-alice.png` (no toast, only the header « Envoi en cours (1) » and a sixth row);
  `S1-05-after-revert-alice.png` (« logo.png : version précédente reprise »). The earlier toast says « mis à jour pour tout
  le monde » (and see UX-FM1b2d-3 on its truth when alone).
- Why: going back changes the file of everybody (Bob's disk changed in 87 ms), the words do not say so; after « Annuler »
  the person has nothing to confirm it (the FM1b-2d walk had the blue banner for the same act). Nielsen 1, 4.
- Expected: « logo.png : version précédente reprise pour tout le monde » (or alone, as the truth of the moment) and a
  short toast « Retour annulé » after « Annuler ».
- Failing e2e test: « UX-FM1b5-7 « Annuler » is acknowledged »: after the return, click « Annuler », expect a status text
  matching /annul/i within 300 ms.

**UX-FM1b5-8 (minor): « Activité » repeats and leads nowhere; the aggregate names nobody.**
- Evidence: `walk5/S2a-05-activite-bob.png` and `S2a2-03-bob.png`: five then seven identical lines « Alice a remplacé
  logo.png · aujourd'hui 5:34 » (replacements, returns and undos all read the same); the aggregate toast
  (`S2c-01-alice.png`) says « 2 de vos fichiers ont été remplacés » without « Bob ».
- Why: Bob cannot tell a real replacement from a return; the lines are not clickable, while the toast's action is the
  only way to the list (Nielsen 6, 7).
- Expected: a line opens the file's « Versions précédentes »; wording for returns (« Alice est revenue à une version
  précédente de logo.png »); the aggregate says « Bob a remplacé 2 de vos fichiers » when one person did.
- Failing e2e test: « UX-FM1b5-8 an « Activité » line opens the file's versions »: click the line « Bob a remplacé
  logo.png », expect `versionsOf(alice)` visible.

**UX-FM1b5-9 (minor): keyboard focus.**
- Evidence: `notes.log` S4b: after « Versions précédentes » from the menu, `document.activeElement` is `BODY`; ArrowDown/Up
  change `aria-selected` while the focus stays on the first option; Tab then reaches « Revenir à cette version »
  (good), Enter goes back (177 ms) and the next Tab lands on « Annuler » (good: 1 Tab, instead of the 37 of FM1b-2d).
  Selection of an old list is kept when the drawer is reused: after following a toast, a row chosen earlier was still
  selected and « Revenir » enabled (`walk5/S2d-01-follow-3s.png`, `notes.log` S2d: row 10 selected without a click),
  while after a reload nothing is selected.
- Why: a keyboard or screen-reader person opens the list without knowing where she is; a stale selection offers a
  write nobody asked for (heuristics 5, 7).
- Expected: focus moves to the list (or the selected row) when it opens; the selection follows the focus
  (`aria-activedescendant` or roving tabindex); no selection carried from another list or file.
- Failing e2e test: « UX-FM1b5-9 the list takes the focus and forgets the old selection »: open the list from the row
  menu, expect `document.activeElement` inside `listbox « Versions de logo.png »`; select the oldest, close and reopen
  after another replacement, expect no `aria-selected="true"` and no « Revenir à cette version » button.

**UX-FM1b5-10 (minor, shell layout already present before FM1b-5, but it hits the new list): narrow windows.**
- Evidence: `walk5/S4-05-narrow.png` (400 px: the file column takes 232 px, the drawer is cut off and its tabs
  « Historique / Commenta… » overflow; the versions list is not visible at all); `walk5/S4b-02-after-enter.png` and
  `S2a-04-activite-alice.png` (1100 px: the header menu button sits over the « P » of « Problèmes » when the status
  text is long (« Envoi en cours (1) »); status-bar texts overlap in `S2a-05-activite-bob.png`).
- Expected: nothing cut off or overlapping (S13); at 400 px the drawer replaces the main pane.
- Failing e2e test: « UX-FM1b5-10 the versions list is visible at 400 px »: `setViewportSize({ width: 400, height: 700 })`,
  open the list, expect the first option's bounding box inside the viewport and no horizontal scroll
  (`document.documentElement.scrollWidth <= 400`).

## What was checked and is fine

- The wording is plain French, « personne » never « pair »; « Versions précédentes », « Revenir à cette version »,
  « Annuler », « Voir l'activité » are consistent with the rest.
- Bytes, both disks, both stores' view: every return and every undo ends with the same SHA-256 on both disks; the
  replaced version stays in the list; a reader changes nothing.
- No question banner appears after any of these steps (`noQuestion` true on both pages in the e2e and in the
  screenshots).
- Bob (dark theme) reads every list and toast; his disabled button is dimmed but the drawer passes axe.
- Speed: every gesture under 250 ms.

## After the fixes

Re-walk S1 to S3 in both themes with the ten e2e tests above in `frontend/e2e/ux/`; a defect is closed only when its
scenario is walked clean again. Still to do in a later pass: forced-colors, 200 % zoom, a bad network (netsim), Karim,
and the screen reader on the list and the toasts.

## Routing (integrating session, 2026-12-16)

- UX-FM1b5-1, UX-FM1b5-2 and UX-FM1b5-3 → FM1b-6, blocking R1: the major, and the two minors on scenario 2's main
  path; -3 also breaks A-13 and TO-1 of `docs/design/spec.md` (10 s with an action, paused on hover and focus).
- UX-FM1b5-4, 5, 6, 7, 8, 9, 10 → FM1c, with the minors of the FM1b and FM1b-2d walkthroughs.
