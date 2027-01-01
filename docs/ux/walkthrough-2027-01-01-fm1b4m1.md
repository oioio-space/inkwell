# FM1b-4m1 UX walkthrough (before merge)

## Summary

- **No regression of this block was found.** Every defect below that was replayed on `main` is also there (a build of the worktree's HEAD).
- What the block promises held on screen: caret and scroll kept on return and on a second or double click; opting out keeps the editor, the cell and the keyboard in a table; one click answers « Garder la version du projet »; a right given back sends both people's words again without a restart, each once.
- **By the task's rule (lost or misplaced word = severity 4):** UX-FM1b4m1-1 (an excluded file renamed or moved on disk is sent to Bob) and UX-FM1b4m1-2 (what she types next goes into the shared `main.typ`). Both are on `main`; neither is covered by the block plan. They need a place in `PROGRESS.md`; whether they block this merge is the integrator's call.
- **In the block's own area:** UX-FM1b4m1-3 (the first table opened does not take the keyboard), against GF-2.
- **Tested build:** e2e build of 21:15, two instances, Chromium, French. `files.svelte.ts` and `workspace.svelte.ts` changed in the worktree after that build (not by this walkthrough): those later edits were **not** walked.

## Deviations from the task

- Bob cannot demote Alice (she created the project), so scenario 4 was walked the other way: Alice takes Bob's right and gives it back.
- No button is called « Prendre la leur » or « Garder la mienne »; the labels on screen are « Garder la version du projet » and « Garder ma version ».
- Scenario 6 lasted 4 minutes, not 10. Bob did not move a person's right in it.
- No keyboard-only pass of the whole run; the keyboard path was walked on the same-name banner only.
- Test hook used to set up a state only: a file held from discovery (`__inkwellHoldDiscovery`), the short state of a file just put in the folder. Every gesture was a real click or key.

## Defects

| Id | Sev. | What | On `main` |
|---|---|---|---|
| UX-FM1b4m1-1 | 4 | Excluded file, renamed or moved on disk: Bob receives it | yes |
| UX-FM1b4m1-2 | 4 | File renamed on disk while open: the next keys land in shared `main.typ` | yes |
| UX-FM1b4m1-3 | 3 | First table opened: focus stays on the file row, typed keys do nothing | yes |
| UX-FM1b4m1-4 | 3 | « Garder ma version » does not stick: the question comes back | yes |
| UX-FM1b4m1-5 | 3 | That question hides the « read only » banner behind « +1 autre » | yes |
| UX-FM1b4m1-6 | 2 | Undo is lost after looking at another file | yes |

### UX-FM1b4m1-1 (4): an excluded file reaches Bob after a rename or a move

1. Alice and Bob linked. A new file `perso.md` in Alice's folder, not yet shared.
2. She opens it, right click, « Ne pas synchroniser ». Bob does not have it.
3. In her file manager she renames it `perso2.md`, or moves it into a folder `dossier/`.
4. Within a few seconds Bob has the file with its whole text. No message on Alice's side.

Expected: the file stays hers (or she is asked before it is shared). The exclusion follows the path, not the file.

Also: typing *before* opting out shares the file at the first key; the toast then says « Ce fichier est déjà partagé ». So « type, then exclude » never keeps words private.

### UX-FM1b4m1-2 (4): after a rename on disk, her typing goes into `main.typ`

1. Alice has `secret.md` open, cursor in the text.
2. The file is renamed on disk.
3. The view switches to `main.typ`, focus in its editor. A toast says « secret.md n'est plus dans le projet : supprimé ou renommé en dehors d'Inkwell » (seen in this case; not seen for an excluded file).
4. What she goes on typing is written in `main.typ`, on both sides.

Expected: the keyboard does not move into another shared document on its own (a read-only notice, or focus out of the text).

### UX-FM1b4m1-3 (3): the first table opened does not take the keyboard

1. Start or reload the app. Click a `.csv` row.
2. The grid shows, A2 looks selected, focus is still on the file row.
3. Type `9`, Enter: nothing is written.

Expected (GF-2): focus on the grid. From the second table opened on, it is. Rated 3 and not 4 because nothing already written is lost; read strictly, « lost keys » would make it 4.

### UX-FM1b4m1-4 (3): the same-name question comes back after it was answered

1. Both have their own unshared `both.md`; each types in it. One of them is asked « Lequel garder sous both.md ? ».
2. They answer « Garder ma version » (mouse or keyboard): the banner goes, and stays gone across file switches.
3. The other adds any new file. The question is back, on every file, about `both.md`.

Expected: an answered question does not return.

### UX-FM1b4m1-5 (3): a reader is not told they cannot write

1. With the question of UX-FM1b4m1-4 showing on Bob's side, Alice makes Bob a reader.
2. Bob sees only the `both.md` question and « +1 autre ». Typing does nothing; the reason appears only after clicking « +1 autre ».

Expected: the reason the keys do nothing is the banner on top. Same at 200 % zoom and in dark theme.

### UX-FM1b4m1-6 (2): undo does not survive a look at another file

1. In `undo.md`, type ` AAA`. Open another file, come back: caret and scroll are where they were.
2. Type ` BBB`. Ctrl+Z removes ` BBB`; further Ctrl+Z does nothing, ` AAA` stays. Redo works for what was undone.

Expected (scenario 1 of the task): undo as she left it. The block plan only promises it while the same content stays on screen.

## Scenario by scenario

| # | Walked | Verdict |
|---|---|---|
| 1 | Long file, typing mid-file, two other files, back, click and double click; same-name question answered both ways | Caret and scroll kept; next key in what is shown. Undo: defect 6. After « Garder la version du projet » her view follows her file under its new name, and Ctrl+Z still undoes her table edit |
| 2 | Menu (Escape, then the item) over a table; banner answered by keyboard (Shift+Tab, Enter) and mouse | Keys typed at once land in the text and the grid. While an answer runs the focus is on the page for about 30 ms (measured), too short for a person. Closing « Personnes » returns the focus to its button (usual). Defect 3 |
| 3 | Row clicked after delete and after rename on disk; excluded file clicked | Never silent: « Ce fichier ne peut pas être ouvert. » (does not say why), or read-only with its banner |
| 4 | Right taken while Bob types, Alice writes meanwhile, right given back; four cycles | Both texts end equal, each word once, no restart. Two timed cycles: 1.1 s. In the first cycle the texts still differed about 9 s after the right was back and were equal about a minute later; not reproduced (observation, not rated). Banner: defect 5; with no question pending it was not looked at separately |
| 5 | Never-shared file excluded, typed, renamed, moved | An excluded file is read-only in the app, said by its banner. Defects 1 and 2 |
| 6 | 4 min, 70 file switches by Alice while Bob types | No banner or toast appeared, focus always in the editor or grid, switch median 60 ms, max 73 ms, every word on both sides. One word split (`a56qb 36q`): two people typing at the very same point, no letter lost. 200 % and dark: banner readable; it takes about a third of a 320 px high window |

## Nielsen / cognitive walkthrough notes

- Status: « Envoi en cours (1) » stays on a reader's screen after the right is taken; nothing says what is held.
- The menu offers « Ne pas synchroniser » on a file already shared, then a toast says it has no effect.
- `axe`, forced colours and screen reader were not run.
