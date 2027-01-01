# UX walkthrough, 2027-01-01, SES1 (the five defects of the owner's first session)

Tree: block SES1, uncommitted, built with `mise run e2e:build`. Rig: `inkwell-server` instances (Alice light, Bob dark,
Carol for the nearby join), headless Chromium, French, 1280×760. "main" means the existing main-tree build of
2026-12-30, not a rebuild of 33a35ad4. Screenshots were not kept in the repository. The plan was read after the scenarios.

**What became of it.** UX-SES1-1 was fixed in SES1 after this walkthrough, calls over several lines included, and is held by the
rows of `internal/language/testdata/completion-edits.json`. UX-SES1-2 to 7 and 9 go to WH1, 8 and 10 to UX1 (`PROGRESS.md`).

## Verdict

- **Preview follows pictures: passes.** No case needed a keystroke.
- **Four words, mistyped word read as another: passes.** The word is named, in place.
- **Completion: only partly fixed.** The extra quote is gone; an extra `)` remains (UX-SES1-1).
- Not walked: the pinch (native only) and the removed test file.

## Defects, worst first

Severity 4 follows the task's rule (a lost, doubled or misplaced word is 4). UX-SES1-2 and 3 are visible and, as far as
seen, also on main, so they may go to WH1 rather than block SES1. UX-SES1-1 is the defect SES1 set out to correct.

### UX-SES1-2, severity 4: Enter for a new line inserts an argument she did not type

A list opens by itself after `(`; Enter accepts its first line.
Steps, each on a new line, then Enter: `#set page(` → `#set page(background: )`; `#figure(` → `#figure(alt: )`;
`#link(` → `#link(())`; `#v(` → `#v(weak: )`. Also `#table(` → `#table(align: )`.
Expected: a new line unless she moved into the list (or typed a prefix).
Ctrl+Z takes it back (seen for `#table(`, `#link(`). On main: yes for `#link(` (`#link(()`) and `#table(`
(`#table(align`); the others not replayed.

### UX-SES1-3, severity 4: Tab with the list open leaves the editor, and what she types next is lost

Steps: type `#image("lo`, wait for the list, press Tab, keep typing.
Seen: nothing is accepted, the focus goes to « Réduire l'aperçu », the following keys do not reach the document.
Expected: Tab takes the highlighted name. On main: yes (same focus move).

### UX-SES1-1, severity 3: a completion still adds a parenthesis too many

Steps (empty document): type `#ima`, Enter (gives `#image(|)`), type `"lo`, Enter.
Seen: `#image("logo.png"))`. Screenshots 07 to 09.
Same by hand: type `#image()`, Left, `"lo`, Enter. Same inside `#figure(image(), caption: [x])`, which gives
`#figure(image("logo.png")), caption: [x])`.
Expected: `#image("logo.png")`.
This is the ordinary way to write it, since the command completion itself puts the parentheses there.
On main: worse, `#image(""logo.png"))` (hand-typed form).

### UX-SES1-4, severity 3: Enter right after `#image("` writes broken code

Steps: type `#image("`, wait for the list (first line is `alt`, a parameter name, not a file), Enter.
Seen: `#image("alt: )`, and `#figure(image("alt: )` in a figure. Screenshots 05, 06.
Expected: inside an open quote, only file names. On main: yes (`"alt`).

### UX-SES1-5, severity 2: in the middle of a paragraph the string is left open

Steps: in `Voici la figure | pour le comité.` (a quote exists two lines below), type `#image("lo`, Enter.
Seen: `#image("logo.png pour le comité.`, no closing `"` nor `)`; same for `#include "ch` and `#figure(image("lo`.
At the end of a line the result is correct (`#image("logo.png")`). On main: yes.

### UX-SES1-6, severity 2: `#include "ch` often offers no file

Steps: at the end of the document, or in an empty one, type `#include "ch`; Ctrl+Space.
Seen: no list. It does appear when a `"` occurs later in the text, and through `#incl` + Enter (`#include "|"`, then
`ch`). On main: not replayed.

### UX-SES1-7, severity 2: the completion list slides under the preview

Steps: caret in the right half of the editor, open the list (`…avant. #image("`).
Seen: lines and descriptions are cut by the preview pane, and a click there hits the preview, not the list.
Screenshots 05, 37. On main: not replayed.

### UX-SES1-8, severity 2: a word that matches nothing is not named

Steps: in « Ses quatre mots », type `esay regret witness group` (or several wrong words, or `éssay …`).
Seen: no text at all, « Envoyer la demande » stays greyed with no reason. With `essay regret witness grup` the line
reads `Lu : essay regret witness`, the fourth word silently dropped. Screenshot 33.
Expected: name the word, as for « startegy ». On main: yes.

### UX-SES1-9, severity 2: `#lin` + Enter leaves the caret after the parentheses

Seen: `#line()|`, while `#image(|)` is right. The owner asked for the caret between useful parentheses.
On main: not replayed.

### UX-SES1-10, severity 1: « l'appareil de Alice »

« Vérifiez que c'est l'appareil de Alice » should read « d'Alice ». On main: not checked.

## Scenario notes

### 1. Completion in a report

| Typed | Enter, mid-paragraph | Enter, empty last line |
|---|---|---|
| `#image("lo` | `#image("logo.png\|` (UX-5) | `#image("logo.png")\|` |
| `#include "ch` | `#include "chapitre1.typ\|` (UX-5) | no list (UX-6) |
| `#figure(image("lo` | `#figure(image("logo.png\|` (UX-5) | `#figure(image("logo.png")\|` |
| `#table(` | `#table(align: \|)` | `#table(align: \|)` |
| `#link(` | `#link((\|))` | `#link((\|))` |

One Ctrl+Z took each accepted completion back to what she had typed. Mouse (tried with `#image`): correct result, focus
stays, one undo. Tab: UX-3. Inside an existing `#image("")`, the name goes in cleanly.

### 2. A picture that changes (Alice and Bob)

| Change | Preview updated, no typing |
|---|---|
| another program overwrites, puts back, or replaces by rename (Alice's disk) | both, 0.6 to 0.7 s |
| another program on Bob's disk | both, 0.6 s |
| « Versions précédentes » → « Revenir à cette version » | both, about 1.5 s or less |
| two replacements apart, « Garder celui reçu » | 0.35 s |
| after that, edited outside then put back | 0.5 s (other device 0.1 s) |

Outside SES1: deleting `logo.png` with another program is undone silently (the same bytes are back on both disks, no
message); the file's menu has no « Supprimer ». Main not checked.

### 3. Twenty pictures while Alice types

Twenty 600×600 pictures and twenty changes of the shown one, 300 ms apart, from Bob. Keystroke to frame: p50 10 → 13 ms,
p95 18 → 22 ms, max 20 → 31 ms; long tasks 0 → 18 (longest 79 ms); the preview was never empty (sampled every 40 ms);
the text is exact; the last picture is shown. Another heavy job shared the machine.

### 4. The four words

- « startegy »: « Lu : start … » then « Lu « start » pour « startegy ». Vérifiez ce mot. », under the field, readable in
  light, dark and at 200 % (screenshots 30 to 32). Announced (`aria-live="polite"`, field described by it); no real screen
  reader was used. On main the warning is absent.
- A wrong word of the list (`river`), or a wrong order sent: « Ces mots ne correspondent pas… Rien n'a été envoyé. »
- Capitals, commas, hyphens, extra spaces, a final dot, four-letter beginnings: accepted and shown back.
- Slow typing: no premature warning.
- Keyboard: Enter sends, Tab reaches « Annuler » then « Envoyer la demande ». The right words reach Alice with Carol's
  four words.
- Unknown words: UX-8.

### 5. Ordinary writing

About 25 lines of prose, lists, emphasis, math, quotes and calls (a scripted pass of about a minute, not ten minutes).
Prose, `- `, `+ `, quotes, `@` in an address and `$…$` were never disturbed. Only the four openings of UX-2 got in the way.

## Not proved here

WebKitGTK and the desktop window; a real pinch; a real screen reader; e2e tests for these defects (nothing was written in
the tree).
