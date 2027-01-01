# UX walkthrough, FM1b-4k (2027-01-01)

## Summary

- **Words kept once: yes.** No word was doubled or deleted for good in any run.
- **Caret and placement: no.** UX-FM1b4k-1 (severity 4) puts the rest of a sentence at the top of the file. `main` does it too.
- **The new banner:** by the code, a reader never sees it first; it sits behind « +1 autre » (UX-FM1b4k-2, severity 3, new with this block). No gesture brought it up.
- **Ordinary work:** 2 minutes in three files showed no banner, no flicker and no missing word.

| Id | Severity | Defect | On `main` |
|----|----------|--------|-----------|
| UX-FM1b4k-1 | 4 | Caret jumps to the start of the file after « Ne pas synchroniser » | yes |
| UX-FM1b4k-2 | 3 | The « kept on this device » banner is hidden behind the reader banner | no (new banner) |
| UX-FM1b4k-3 | 3 | After a right is removed mid-typing and given back, text does not travel until a restart | yes |
| UX-FM1b4k-4 | 3 | Table: focus is lost after « Ne pas synchroniser », the next keys go nowhere | yes |
| UX-FM1b4k-5 | 2 | « Garder la version du projet » ignores the first click made just after typing | yes |
| UX-FM1b4k-6 | 1 | Forced colours: banners have no visible boundary | not checked |

## Method and limits

- Two server-mode instances of the block's build (Chromium), linked by invitation, French. Alice light, Bob dark at first launch, light later.
- "A file never shared" was set up with the instrumented build's `__inkwellHoldDiscovery` hook. Every action on it was a real click or key. In real use this state is the short window before a file put in the folder is shared.
- `main` was built from `git archive main` outside the tree and replayed for defects 1, 3, 4 and 5.
- Screenshot names refer to the walkthrough scratch folder (`shots/`).
- No e2e test was written and nothing was changed in the tree.
- The machine was shared with other jobs, so no timing is judged (one file switch took 1.3 s).
- Not done: netsim, personas Paul and Karim as such, a real screen reader.

## Defects

### UX-FM1b4k-1 (severity 4): the caret jumps to the start of the file

Steps:
1. A file not yet shared, three lines: « Ligne un », empty, « Ligne trois ». Open it, click the empty line.
2. Type « alpha beta gamma delta » without stopping.
3. Right-click the file in Fichiers, « Ne pas synchroniser ».
4. Keep typing « epsilon zeta », without clicking.

Seen (`03-s1-optout.png`): line 1 reads « silon zeta Ligne un », line 2 « alpha beta gamma delta ep ». The word is cut in two and the other person receives it like that. The editor keeps the focus, the caret is at the start of the file. The toast says the file is already shared.

It also happens when the menu is used 3 s after typing. It did not happen on a file that a discovery had shared, or on one reopened after its first edit. A right-click followed by Escape does not trigger it.

Expected: same view, caret after the last typed character.

On `main`: yes (« n zeta Ligne un » / « …epsilo »). The block's design note lists this gesture among the endings where the view takes its text back, so this is the gesture it should cover.

### UX-FM1b4k-2 (severity 3): the reader does not see the new banner (read in code)

- The banner is posted only while the person may not write, with class `information`.
- Such a person always has the access banner, with class `blocking`, which ranks higher.
- The host shows one banner and puts the others behind « +N autres ».

So she sees « Vous lisez ce document… » and « +1 autre ». The sentence that reassures her about her words needs a click, and it is not announced (it is not in the `status` region while hidden). The Vitest banner test renders the file banners alone, so it cannot see this.

Expected: one visible message that says both things, or the waiting sentence shown first.

This was not seen on screen, because no gesture brought up the banner (below).

### UX-FM1b4k-3 (severity 3): text stays on one device until a restart

Steps:
1. Bob types without stopping in a new file.
2. Alice sets his role to « Lecture » during the typing.
3. Alice gives « Écriture » back.
4. Bob types more in the same file and waits 20 s.

Seen:
- Alice reads « …mot04 mot », Bob reads « …mot04 mot05 ».
- What Bob types after getting the right back never arrives.
- Bob's status stays « Envoi en cours (1) » or « Vérification… », Alice's says « Pas encore à jour ».
- No banner explains it. Edits in other files do travel.
- A restart of Bob's app delivers everything.

A variant: the right goes during the very first characters. The file never appears for Alice, even after the right is back and Bob types again; it appears after a restart. `PROGRESS.md` (FM1b-4m) records a close case but expects the next keystroke to be enough, which was not so here.

Expected: the text leaves once the right is back, or a banner says it waits.

On `main`: yes (same texts, same statuses).

### UX-FM1b4k-4 (severity 3): table, focus lost after « Ne pas synchroniser »

Steps:
1. Open a `.csv`, click a cell, type « 99 ».
2. Right-click the file, « Ne pas synchroniser ».
3. Type « 5 », Enter, then Ctrl+Z.

Seen (`08-csv-after.png`, `09-csv-undo.png`): focus is on nothing, « 5 » goes nowhere, Ctrl+Z does nothing. After clicking a cell, Ctrl+Z still does not undo « 99 ». No other cell moves. The focus is also lost on a table that was already shared. In a text file the editor keeps the focus.

Expected: focus back on the cell. The lost undo history is a limit the design note accepts for the return of a first edit.

On `main`: yes.

### UX-FM1b4k-5 (severity 2): the first click on « Garder la version du projet » does nothing

Steps:
1. Two files of the same name, one per person, give the question « Lequel garder ».
2. Type in the file, then click « Garder la version du projet » at once.

Seen (`06-h-taken.png`): nothing changes and no message appears. A second click works; the typed words are all in the set-aside file. Focus is left on the button or on the page, so keys typed after the click are not written.

Expected: one click is enough, or a sentence says why not; focus returns to the editor.

On `main`: yes.

### UX-FM1b4k-6 (severity 1): forced colours

Banner text is readable but has no border, so it reads as part of the page (`23-forced.png`). This is the shared banner style.

## The banner, judged mounted

**No gesture brought it up.** Tried: rights removed during typing (with and without a restart), rights removed while a first publication was held, and the same while another person shared the same name. The missing state is a text kept in the outbox for a path that a shared document now owns, on a device that may not write.

It was judged by putting the French sentence into a copy of the real banner strip on a reader's page. Layout, order and alignment of that copy are not those of the app.

| Point | Judgement |
|-------|-----------|
| Clear and plain | Yes. No jargon, says where the words are and when they return. |
| True | True for a text waiting to return to a shared file. Not shown for the first-edit case of UX-FM1b4k-3, by design. |
| In its place | No, see UX-FM1b4k-2. |
| Gone when the text has arrived | Not verifiable by gesture. |
| Keyboard | Nothing to press, nothing added to the tab order. |
| 200 % zoom (550 × 320) | Wraps on two lines, no horizontal scrolling. With the reader banner it takes about a third of the height (`25-zoom200.png`). |
| Dark theme | Good contrast (`22-dark.png`). |
| Forced colours | Readable, see UX-FM1b4k-6. |
| Screen reader text | The full sentence, as shown. It would be in the polite `status` region when it is the banner shown. |

On the reader's page the status read « Envoi en cours (1) » beside the reader banner (`21-waiting-light.png`), which contradicts "kept on this device". Not checked on `main`.

## Scenarios

| # | Scenario | Verdict |
|---|----------|---------|
| 1a | Typing, then « Ne pas synchroniser » | Fail (UX-FM1b4k-1) |
| 1b | Same after two quick clicks on other files | Pass: words once, file unchanged otherwise. Keys typed after the menu went to the file then shown, where they are visible. Back on the first file the caret is at line 1. |
| 1c | « Prendre la leur » while typing | Words kept once; UX-FM1b4k-5 |
| 2 | Same in a table | Cells correct; UX-FM1b4k-4 |
| 3 | Right removed while typing | Reader banner clear and in place, reading works, typing refused, restart keeps the text; UX-FM1b4k-2 and 3. Bob cannot change the creator's role, so the roles were reversed: Alice removed Bob's right. |
| 4 | Plain first edit, then 2 minutes in three files | Pass: every word once on both sides, no banner, one editor mount per file switch, undo works in the table |
| 5 | Banner: keyboard, zoom, forced colours, dark, screen reader text | See the table above |
