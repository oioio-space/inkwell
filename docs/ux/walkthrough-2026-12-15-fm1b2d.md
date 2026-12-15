# UX walkthrough, block FM1b-2d (binary file replaced outside Inkwell), 2026-12-15

Scope: the amended ED-14 banner, BN-11 (publish with an « Annuler » toast) and BN-5a (concurrent replacement) of
`docs/protocol/spec.md` §4.10.2, in the worktree `/home/mathieu/GolandProjects/inkwell-FM1b-2d` at 65e7b1e
(`bin/inkwell-server` built after a512c5d). Method: two real instances (Alice admin, light theme; Bob writer then reader,
dark theme) joined by invitation, profiles from `scripts/scratch.sh --app`, run under `scripts/heavy.sh`, driven by
Playwright/Chromium at 1100 px (one 360 px pass), disks read byte by byte, every screenshot looked at (agent `ux-tester`).
The interface was discovered from the screen; the spec was read afterwards. Throw-away drivers (not committed, nothing
left in the worktree): they sit in
`/tmp/claude-1000/-home-mathieu-GolandProjects-inkwell/8344bfb1-14f9-4fb4-ad88-4f48aeceb35c/scratchpad/drivers/`.
Screenshots: `…/scratchpad/walk/` (S2 to S5), `…/walk2/` (T-series), `…/walk3/`, `…/walk4/` (same scratchpad root as the
drivers). Not done: forced-colors, 200 % browser zoom, netsim (bad network), keyboard-only pass of the banners, axe.

## Decision

Verdict: **do not merge yet: one major (severity 3), UX-FM1b2d-1, blocks the merge** (it also blocks the release). The
three majors of the previous walkthrough (UX-FM1b-1, -2, -6) are resolved. The new major is not a regression of the
code under review; it is the missing counterpart of the decision to publish without asking: the only way back from a
replacement, after the 10-second toast, is « the history », and the history of this build cannot show a binary file.
Two ways out, both small: (a) a recorded deferral (a named block, e.g. FM1c, and the BN-11 sentence « l'historique reste
le chemin du retour » reworded so that it does not promise what the screen cannot do), accepted by the owner; or (b) a
minimal way back on screen (see the expected behaviour of UX-FM1b2d-1). Minor defects go to the wave of FM1c.

## Resolution of the previous majors

| Id | Result | Evidence |
|----|--------|----------|
| UX-FM1b-1 (extra click when alone) | **Resolved** | Alice replaces `logo.png` while Bob is connected: no banner on either side, toast on Alice's screen after 265 ms, Bob's disk holds the bytes after 320 ms (`walk/S2-alice-toast.png`, `walk/S2-bob-synced.png`). |
| UX-FM1b-2 (wording hides that a click shares) | **Resolved** for the replacement (no question any more) and for the question, by the button labels « Garder le mien (le partager avec tout le monde) » and « Garder celui reçu (le mien est mis de côté) », which say what each does and none is primary (`walk/S4a-asked-banner.png`). The sentence « n'est pas la version du projet » is unchanged: see UX-FM1b2d-6. | `walk/S4a-asked-banner.png` |
| UX-FM1b-6 (writer asked before any other version exists) | **Resolved** | Bob, a writer, replaces his `logo.png` outside while connected: toast on his screen after 308 ms, Alice's disk updated after 336 ms, no « Garder » on either screen (`walk4/T8-bob-toast.png`). |

Also improved: the confirmation of « Annuler » (previous UX-FM1b-8). The blue banner « Votre version de logo.png est
gardée sous logo (ma version).png, sans être partagée » is on screen 30 ms after the click, and the row
`logo (ma version).png` carries the crossed-cloud icon (`walk4/T8-bob-after-annuler.png`, `walk3`/T1 log).

## Report of the walkthrough

Timings (time to feedback, W111: every gesture fast): toast 265 to 308 ms after the file is written; other person's disk
320 to 336 ms; « Annuler » puts both disks back in 135 ms; reader banner 297 ms; banner confirming the undo 30 ms. All
well under 1 s. The question after a restart appeared 117 ms after reconnection in one round and 30 s in another (local
network discovery of the test rig, `INKWELL_LAN=1`; not judged as a product delay).

**S2, Alice replaces her png outside Inkwell, Bob connected (`walk/S2-alice-toast.png`, `S2-bob-at-toast.png`, `S2-bob-synced.png`)**
- Works: dark pill toast « logo.png mis à jour pour tout le monde » with a bold « Annuler », bottom centre, role
  `status`; Alice's header shows « Envoi en cours (1) » then « Synchronisé »; Bob's disk takes the bytes, one row, no
  banner. The toast goes away after 10.3 s.
- What Bob sees: nothing (no toast, no cue on the row, the « Activité » tab says « Rien à signaler pour l'instant »):
  UX-FM1b2d-2.
- Cognitive walkthrough: want (yes, she just saved the file), notice (the toast), associate (names the file and the
  scope), see it worked (yes). All four are « yes ».

**S3, « Annuler » within 10 s (`walk/S3-alice-focus-annuler.png`, `walk/S3-alice-final.png`, `walk2` T1 log)**
- Works: both disks hold the previous bytes; Alice's edited file is on her disk alone as `logo (ma version).png`,
  greyed with the crossed-cloud icon; Bob's disk has no extra file; both « Synchronisé ». Nothing lost.
- Keyboard: focus reaches « Annuler » after 37 Tab presses; the toast does not pause on hover or focus (gone after
  9.9 s with the pointer on the button, and 9.96 s with focus on it): UX-FM1b2d-4.

**S4, concurrent replacement while disconnected (`walk/S4a-*`, `S4b-*`, `walk2/T3-*`)**
- Setup: Bob stopped; both replace `logo.png`; each restarts alone, then they meet. Exactly one person is asked in
  every one of the three rounds (Alice once, Bob twice: last-writer-wins decides), the other is not.
- Works: the asked person gets the amber banner with two secondary buttons; « Garder celui reçu » leaves both disks equal
  and her bytes beside it as `logo (ma version 2).png`; « Garder le mien » makes her bytes the project's, both disks
  equal. No question for the winner.
- Problems: UX-FM1b2d-1 (winner's version vanishes), UX-FM1b2d-2 (winner not told), UX-FM1b2d-3 (toast says « pour tout
  le monde » while « Seul »), UX-FM1b2d-6 (sentence), UX-FM1b2d-7 (« +1 autre »).

**S5, reader edits outside (`walk/S5-bob-banner.png`, `walk/S5-bob-after-click-3s.png`, `walk2/T4-bob-after-reload.png`)**
- Works: one action « Reprendre la version du projet », preceded by « Vous ne pouvez que lire ce projet : votre
  modification de logo.png n'est pas partagée. » Nothing is published (Alice's disk and screen unchanged). The click
  puts the project's bytes back and keeps his file as `logo (ma version).png` on his disk.
- Problems: UX-FM1b2d-5.

## Findings

**UX-FM1b2d-1 (major, severity 3, blocks the merge): once the toast is gone, nothing on screen brings a replaced
binary back, and a version replaced by a colleague disappears from the owner's disk without a trace.**
- Screenshots: `walk3`/T6 log (« Historique » panel, `walk3/T6-relire.png`), `walk2/T3-winner-screen.png`.
- Repro: Alice replaces `logo.png` twice, waits for the toast to end, opens « Relire › Historique »: the « Fichier »
  filter offers « Tous les fichiers » and « main.typ » only, the list shows one entry « Vous, 3 modifications »
  (text); « Activité » says « Rien à signaler pour l'instant »; the row menu holds one item, « Ne pas synchroniser ».
  Second case: concurrent replacement, the winner (Alice, 6000 bytes `88db…`) is never asked; Bob, asked, clicks
  « Garder le mien »: Alice's `logo.png` becomes Bob's 4000 bytes, and her 6000 bytes exist nowhere on her disk (only
  `logo (ma version).png` from an earlier undo), nowhere in the screen. Disks dumped byte by byte in `walk2/notes.log`.
- Why it matters: BN-11 and ED-14 promise « aucun octet n'est perdu » and « l'historique reste le chemin du retour »
  (ADR 0023 keeps a blob 30 days). That is true of the store, not of what a person can reach. For the colleagues of
  Alice (non-technical) an overwritten logo is lost. W111 chose publishing without a question; the safety net of that
  choice has to be reachable.
- Expected: either the file's own row offers its previous versions (a « Versions précédentes » entry in « Actions de
  logo.png », listing at least the last replaced versions with who and when, and « Reprendre celle-ci »), or, minimum
  for this block, the person whose published version is replaced by a colleague's « Garder le mien » is told (see -2)
  and the replaced bytes are kept beside as for « Garder celui reçu » (consistent: the same « (ma version) » copy).
  If neither is done now, the owner records the deferral under a block id and the BN-11 text stops promising it.

**UX-FM1b2d-2 (minor, severity 2): a replacement by someone else is silent.**
- Screenshots: `walk/S2-bob-synced.png`, `walk2/T3-winner-screen.png`, `walk/S4b-final-other.png`.
- Repro: Alice replaces `logo.png`; Bob sees no toast, no marker on the row, no « Activité » entry (the file may be open
  in his image editor). Same when Bob's « Garder le mien » replaces Alice's version: Alice's screen only shows the
  unrelated « 1 fichier du dossier n'est pas partagé : logo (ma version).png (non synchronisé) ».
- Expected: a short, quiet cue such as the « Activité » line « Alice a mis à jour logo.png » and a transient toast
  « logo.png a été mis à jour par Bob » for the person whose version it replaces. Natural place: FM1c (file manager and
  banners); but the winner case is part of -1.

**UX-FM1b2d-3 (minor, severity 2): the toast says « pour tout le monde » when nobody has it.**
- Screenshot: `walk/S4a-bob-toast-offline.png` (header « Seul », toast « logo.png mis à jour pour tout le monde »).
  Also on a connected device the toast shows while the header still says « Envoi en cours (1) »
  (`walk/S3-alice-toast.png`).
- Expected: truthful by state. When someone is connected and the send is done: as now. While alone or sending:
  « logo.png mis à jour ; il sera partagé dès que vous serez reconnecté·e » (or the same toast once « Synchronisé »).
  Severity is 2 because the header is right and delivery is automatic; Karim, on a bad network, is the person who would
  tell Alice « c'est parti » while it is not. Raise to 3 if the owner reads « misled » strictly.

**UX-FM1b2d-4 (minor, severity 2, accessibility): the 10 s toast does not wait for the pointer or the keyboard.**
- Screenshots: `walk/S3-alice-focus-annuler.png`; timings in `walk2/notes.log` (T1).
- Repro: replace a png, put the pointer on « Annuler » or give it focus: the toast leaves at 9.9 s anyway. Reaching
  « Annuler » with Tab takes 37 presses, so a keyboard person cannot use it within 10 s. A person at 200 % zoom (Léa
  type) or with a tremor has the same problem.
- Expected: the timer pauses on hover and focus (WCAG 2.2.1), and the toast has a key (Escape closes, a documented
  shortcut such as Ctrl+Z in the file list, or the « Annuler » reachable first in focus order when it appears).

**UX-FM1b2d-5 (minor, severity 2): the reader is not told where his file went.**
- Screenshots: `walk/S5-bob-banner.png`, `walk/S5-bob-after-click-3s.png`, `walk2/T4-bob-after-reload.png`.
- Repro: Bob, reader, replaces `logo.png`, clicks « Reprendre la version du projet ». His file is kept as `logo (ma
  version).png` on his disk, but the label does not say so (the writers' labels do: « le mien est mis de côté »), the
  sidebar shows no such row until he reloads the page, and the banner after the click is the generic « Vous lisez ce
  document sans pouvoir le modifier ».
- Expected: label « Reprendre la version du projet (mon fichier est mis de côté) » (or an extra sentence), the aside
  row listed at once with the crossed-cloud icon as on a writer's screen, and the blue banner naming the copy.

**UX-FM1b2d-6 (minor, severity 2): the question does not say what happened.**
- Screenshot: `walk/S4a-asked-banner.png`.
- Text: « Votre fichier logo.png n'est pas la version du projet. Lequel garder sous logo.png ? ». For a concurrent
  replacement it is true but opaque (« version du projet »: which? changed by whom?). Nothing lets her compare the two
  files (no size, date or person).
- Expected: « logo.png a aussi été remplacé par quelqu'un d'autre en même temps. Quelle version garder ? », with the
  other person's name and time when known. Repeated aside copies are numbered « (ma version 2) » without a date.

**UX-FM1b2d-7 (minor, severity 2, carried from UX-FM1b-7): « +1 autre » still hides the information banner.**
- Screenshots: `walk/S4a-asked-banner.png`, `walk/S5-bob-banner.png`, `walk/S4a-final-lost.png`.
- After « Garder celui reçu », the confirming banner is the generic « 2 fichiers du dossier ne sont pas partagés :
  logo (ma version 2).png (non synchronisé), logo (ma version).png (non synchronisé) » and says nothing about her choice
  (partially fixes UX-FM1b-8 only for « Annuler »). « non synchronisé » is the only technical word met.
- Already filed for FM1c; keep the id.

**UX-FM1b2d-8 (cosmetic, severity 1): toasts overlap instead of stacking.**
- Screenshots: `walk2/T5-alice-toast-360.png`, `walk4/T8-bob-after-annuler.png`, `walk4/T8-bob-toast.png`. The
  « Annuler » toast is drawn over « Bob a maintenant le rôle Lecture » / « Vous avez rejoint ce document. » so their text
  shows through. At 360 px the sidebar keeps its 264 px and the banner wraps to 8 lines (general window-resize work,
  S13, out of this block).

**Side observations, not for this block:** the other person's avatar shows « ? » for some seconds after a restart
(`walk/S4a-asked-banner.png`); right after joining, the sidebar lists only `main.typ` for several seconds, so a toast
can name a file that is not yet in the list (`walk/S2-alice-toast.png`; known as UX-FM1b-3).

## Heuristics

1. Visibility of status: good for the replacing person (toast 0.3 s, undo banner 30 ms); bad for the other person
   (-2) and for the offline case (-3).
2. Real-world match: French and plain, « mis de côté », « partager avec tout le monde ». Only « non synchronisé » is
   technical (-7). « projet » is used consistently (header, banner, button).
3. Control and freedom: the 10 s undo is good, its timer and its access are not (-4); the way back after it is missing
   (-1).
4. Consistency: same banner pattern, same « (ma version) » copy and crossed-cloud row for writers; the reader differs
   (-5).
5. Error prevention: no question when there is nothing to choose, one question when there is: correct.
6. Recognition: buttons state their effect; no primary button; order « le mien » first is acceptable.
7. Flexibility: no shortcut for « Annuler » (-4).
8. Minimalism: toast and banner are short; « +1 autre » hides content (-7).
9. Error recovery: the question explains the situation poorly (-6).
10. Help: none needed beyond the above.

## Verdict

- Scenarios walked end to end in the real app with both screens: replacement while connected (Alice and Bob as writer),
  undo, concurrent replacement with both choices (three rounds), reader. All outcomes match the spec and nothing was
  lost on disk in the cases walked, except that a replaced published version is unreachable (-1).
- Blocking: UX-FM1b2d-1 (severity 3).
- To fix in the wave: -2 to -7. Cosmetic: -8.
- No e2e test was written for the defects: each needs the two-instance rig of `frontend/e2e/fm1b.spec.ts` (about 60 s
  per run) and -1, -2, -5 need product decisions first; the repros above are exact.

## Routing (integrating session, 2026-12-15)

- UX-FM1b2d-1 and UX-FM1b2d-2 → FM1b-5 (a binary file's earlier versions on screen, and the person whose file a
  newer version replaced is told, with the way back), next after FM1b's merge, blocking R1. The gap predates
  FM1b-2d (every received version already replaced a binary file); the bytes stay in G's history and the store, the
  promise of BN-11 is kept, its screen is what is missing.
- UX-FM1b2d-3, 4, 5, 6, 7, 8 → FM1c, with the minors UX-FM1b-3 to 10 already there.
