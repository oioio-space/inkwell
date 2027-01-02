# Walkthrough 2027-01-02, FM1b-4n1: a file renamed or removed outside Inkwell

## Summary

State after the replay of the corrected tree (same day, second build):

- **Corrected and replayed:** 1 (keys into another file, file not shared yet), 3 (banner wording), 5 (focus lost when read-only).
- **New, severity 4 by the walkthrough rule, not introduced by this block:** `UX-FM1b4n1-10`. A **shared** file is renamed while she types and another file takes its name two seconds later: the newcomer is merged into her shared document, so her words end up in the other file, here and at Bob's. The base without the block does the same and also sends part of her keys to `main.typ`; the block removes that second half only.
- **New, severity 3:** `UX-FM1b4n1-11`. The caret jumps to the top of the file when the view turns read-only and stays there after « Recréer » or the file's return: her next words land before the first line.
- **Open, filed for other blocks:** 2, 4, 6, 7, 8, 9.

## Replay of the corrected tree

| Step | Result |
|------|--------|
| 1. Defect 1, its order, automatic saving, nothing typed before | Pass: read-only, « Un autre fichier porte maintenant ce nom… », no key in either file, nothing at Bob's. She opens the newcomer from the list; the first file then comes back under the name and is shown, intact. |
| 1. Same, Ctrl+S, words waiting (typed just after the rename) | Pass: banner « un autre fichier porte maintenant ce nom », « Recréer » hidden, no key in the other file, nothing at Bob's. The first file comes back: her waiting words return to it. |
| 1. Same, words typed before the rename | The first keystroke shares the file, so this is defect 10. |
| 2. Back unchanged | Editable again, focus kept, nothing lost. Caret: defect 11. |
| 2. « Recréer », one then two waiting texts | The file opens, editable, with her words; the other text keeps its banner. Caret: defect 11. |
| 3. Keyboard only | Keys typed after the view turns read-only are refused (visible line), those before wait. Focus stays in the text; Shift+Tab reaches « Oublier ce texte », « Copier le texte », « Recréer » in 1 to 3 presses (Tab forward needs more than 50). Copy, dialog, Escape back to the button, « Oublier », « Recréer »: all work. |
| 4. Shared file renamed, another under its name | Defect 10. Replayed on the base without the block (`HEAD` of the branch, built apart). |

## Setup

Alice (light, 1100×640) and Bob (dark), two real instances from `mise run e2e:build`, linked by invitation, French, Chromium (not WebKit). Renames and removals made on the real disks. A hand-written driver under `heavy.sh` and `scratch.sh --app`, instances started by `frontend/e2e/instance.ts`. `__inkwellHoldDiscovery` set up the « not shared yet » state. Screenshots: `fm1b4n1-ux/shots/` in the home scratch folder, all cited ones looked at. Not strictly first-use: the block's e2e was read first (task pointer), and the plan and code were read mid-run to find how a text comes to wait. In the first pass nothing was compared with a tree without the block.

## Scenarios (first pass, before the corrections)

| # | Step | Verdict |
|---|------|---------|
| 1a | Shared file renamed while typing | Keys stay in the same file; banner « a été supprimé du disque… Recréer / Fermer »; Ctrl+S recreates it. Defect 4 (wording). |
| 1b | Not-shared file renamed, typing goes on | Read-only, banner and toast; keys typed before detection wait. Defects 5, 8. |
| 1c | Shared file removed while typing | Keys stay; banner says so. Clean. |
| 1d | Folder renamed while typing (twice) | Defect 2. |
| 2 | Waiting text: Recréer, Copier, Oublier | All work. Clipboard held the file's whole text with her words; « Copié » shown. Defects 6, 7. « Recréer » not walked by keyboard only. |
| 3 | Another file takes the name, before / after the banner; restart | Waiting text never entered it; « Recréer » correctly hidden. Live keys do: defect 1. Wording: defect 3. |
| 4 | Same file comes back | Unchanged: text returns, banner gone. Changed elsewhere: text waits, other content untouched. Defect 3. |
| 5 | Save by replacement ×10; chmod 000 on file, then folder | No removal seen, nothing lost; « n'a pas pu être enregistré (erreur interne) » during the withdrawal, then written. Clean for this block. |
| 6 | Several texts wait; 550×320 (200 %), 360 px, dark | Banner, buttons and dialog readable, no horizontal scroll; « +N autres » opens a list. Defect 9. |

## Defects

### UX-FM1b4n1-1, severity 4: her keys go into the other file that took the name
**State: corrected, replayed (both saving modes, not shared yet).** The text below is the first observation.

Steps (automatic saving):
1. A new file `w5.md` that is not shared yet (discovery held); Alice opens it and clicks in the text.
2. Rename it on disk to `renamed-w5.md`; wait 4 s: read-only, focus falls to the page, keys are ignored.
3. She keeps typing (`abcdefghij klmnopqrst uvwxyz 0123456789 fin`, 90 ms a key).
4. One second later, another program writes `w5.md` containing `AUTRE FICHIER`.

Got: the view shows the new file, editable, the editor takes the focus without a click, and the rest of her typing lands at position 0: `uvwxyz 0123456789 finAUTRE FICHIER` on Alice's disk and in Bob's document. Same with words typed before the rename (they wait, correctly) and saving by Ctrl+S (`w4.md`, `3b-typing-across.png`).
Expected: the view stays on what it showed, or shows the newcomer without taking the keyboard, until she opens it herself.
On main: not replayed (per the plan, main sends the keys to `main.typ`).
Variant without hook (folder « Ne pas synchroniser », then the same order): the view also switches to the newcomer's content on its own, but read-only, and no key enters.

### UX-FM1b4n1-2, severity 3: a renamed folder is silently made again
**State: open, filed; not replayed.**

Steps: shared file `aaa/q.md` open, type; rename the folder `aaa` to `bbb` on disk; keep typing; wait 15 s.
Got: no banner, no toast. `aaa/q.md` is back on disk with everything; `bbb/q.md` stops at the words typed before the rename. The sidebar shows both folders. Seen with `projet` → `projet-2026` too (`1f-folder-renamed.png`).
Expected: as for a renamed file: said, and nothing made again without « Recréer ». No word is lost, but she believes she works in the renamed folder.
On main: not replayed (probably the same save path).

### UX-FM1b4n1-3, severity 2: the banner says the file is gone while a file of that name is open
**State: corrected, replayed:** the banner and the line now say another file has the name.

`3a-taken-after.png`, `4b-back-changed.png`: « ce fichier n'est plus à sa place sur le disque » above `w3.md` / `x2.md`, open and listed. Expected: say that another file now has its name (or that it changed elsewhere), which is also why « Recréer » is absent. New with this block.

### UX-FM1b4n1-4, severity 2: a rename is told as « a été supprimé du disque »
**State: open, filed.**

`1a-alice.png`. The renamed file appears in the sidebar without her latest words; opening it she may think they are lost. Expected: « supprimé ou renommé ». On main: likely (shared-file banner unchanged); following the file is FM1c-8a.

### UX-FM1b4n1-5, severity 2: focus falls to the page when the view turns read-only
**State: corrected, replayed:** focus stays in the read-only text; Shift+Tab reaches the buttons.

`2g-waiting.png`. Typing stops with no caret. Reaching « Copier le texte » took 39 Tab presses from there. Expected: focus kept on the read-only text, or moved to the banner. New state.

### UX-FM1b4n1-6, severity 2: the forgotten text stays on screen
**State: open, filed; seen again.**

After confirming « Oublier ce texte » (« effacé de cet appareil »), the read-only view still shows the erased words until another file is opened (`2l-forgotten.png`). Expected: the view drops them. New.

### UX-FM1b4n1-7, severity 1: « Ce que vous avez tapé » copies the whole file
**State: open, filed; seen again.**

Clipboard: `début w1.md` plus her words. Harmless; the wording suggests only what she typed, and what waits cannot be seen before copying. New.

### UX-FM1b4n1-8, severity 1: three messages for one event
**State: open, filed; seen again.**

Two banners both saying « n'est plus à sa place sur le disque » plus the toast « n'est plus dans le projet » (`2g-waiting.png`). New.

### UX-FM1b4n1-9, severity 2: the « +N autres » list is crushed on a narrow window
**State: open, filed; not replayed.**

At 360 px and 550×320 the list is about 90 px wide, one or two words a line, cut at the bottom, its buttons out of sight (`6e-zoom200-list.png`, `6g-narrow360-list.png`). Expected: as wide as the window allows, scrolling. On main: likely (existing banner stack), not replayed; candidate for UX1.

### UX-FM1b4n1-10, severity 4: a shared file renamed, the newcomer under its name takes her words
Steps (automatic saving, Alice and Bob on `s4.md` with two lines): she types without stopping; `s4.md` is renamed to `s4-vieux.md`; two seconds later another program writes `s4.md` with `AUTRE DOCUMENT sans rapport`.
Got: her view, still `s4.md`, shows the newcomer's line followed by everything she typed; the same on her disk and at Bob's. The letter's two lines are only in `s4-vieux.md` (and history). The only notice is « Modifié hors d'Inkwell : 1 ligne reprise » with « Voir / Annuler », which reads as an ordinary edit (`4-alice.png`). No key is lost.
Expected: told as another file under the name; her words stay with the letter.
On the base without the block: same merge; in addition the view jumps to `main.typ` while she types and the rest of her keys go there (`s4.md` got « un deux trois quatre c », `main.typ` the rest). So not a regression, and the block removes the `main.typ` half. Same result when a not-yet-shared file gets its first keystrokes before the rename. Candidate for the block that follows a renamed file (FM1c-8a), or a block of its own.

### UX-FM1b4n1-11, severity 3: the caret jumps to the top and stays there
Steps: caret at the end of line 1 or 2; rename the file on disk; then « Recréer » (or rename it back).
Got: caret at line 1, column 1 as soon as the view turns read-only and after the file is editable again. Typing ` Z` after « Recréer » gave ` Zdébut r1.md` / `texte un`.
Expected: the caret stays where it was. Words are inserted in the right file at the wrong place, visibly; the coordinator may rank this 4 under the « misplaced word » rule. Not compared with the base (there the view leaves the file).

## Not covered
WebKit; private file removed with `rm` (only renamed); restore from the desktop bin itself (a move out and back was used); copy or erase failure messages; forced colours. The replay did not redo the folder rename, saving by replacement, permissions, zoom or narrow window.
