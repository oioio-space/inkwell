# FM1b-4k: text typed while a first edit goes back to its file

Step 1 of « fini » (rigour: complete). Rules: `docs/protocol/spec.md` §4.10.1 (FD-4, « Quitter le document »,
« Attente »), §4.10.3 (FO-2, FO-10). Gate: `gates/FM1b-4k.toml`. Tests: `frontend/src/workspace/files.fm1b4k.test.ts`.

## Root causes (`frontend/src/workspace/files.svelte.ts`)

1. **Lost keystrokes.** `#abandon` (l. 2142) awaits `#returnToFile`, which reads the document once, then closes the view
   and drops the document. The view stays on that document for the whole wait: a key typed after the reading is in a
   document nobody reads again. Reached from `#publish` (l. 1805 and the refusal in `#publishFile`), `#giveBack` and
   `#taken` (FO-10: a hostile writer chooses the moment). The same wait sits in `optOut` (l. 3068). `takeTheirs` closes
   the view without returning its text at all.
2. **A reader is not told.** `#backToFile` (l. 2077) leaves the record in the outbox when `locked()`, and no banner kind
   says so.
3. **A removed file typed in.** `#make` (l. 1649) takes the genesis of `#rankText` even when it says « retired »: the
   document of the removed node, still admitted (the set only grows). `#publish` (l. 1800) and `#reconcile` (l. 3208)
   ask `isFileDocument`, so they take her file for a shared one; no node writes it, and her text stays in the document.

## Invariant

**A view leaves the document of a first edit only for an owner that will write what she types next, in the very call
that reads that document for the last time.**

No wait separates the last reading from the release, so no key can fall between them, whatever Go, the storage or a
peer do meanwhile. What decides is the document the view **holds** (`Opened.view`), never the file shown (`#opened`):
the editor of a file she left stays on the screen until the next one is mounted, and she types in it. The places that
can close or replace a view while an ending runs:

| Place | Before | Now |
|---|---|---|
| `open` of another file, itself superseded by the next click | `#opened` gone, the old editor still there: an ending passed it by | the ending finds the view by its document (A11) |
| `optOut`, `open` of an excluded path, `takeTheirs` (after its wait too) | the file shown only | each first edit and each waiting view of the path (A12, A13, A17) |
| a pass (`#discover`) that shares the file, its node removed at once | its document dropped, typed in or not | the first edit on that document ends as any other (A14) |
| the end of `#make`, for a view that left | took the place of the file shown, which then published nothing | it publishes beside it (`Opened.live`, A15) |
| the end of `#make`, same document as an earlier view | two first edits of one document | the earlier one ends; nothing ends twice (`Opened.ended`) |
| `release`, `leave`, `#reconcile`, `#publishFile` | in the queue, after the ending, or by document already | a document still to be published stays loaded; one nothing was typed in goes (A16) |
| `stop` | the mark and the safety copies carry the keys (A9) | unchanged |

## Options

| | Mechanism | Judgement |
|---|---|---|
| A | keep the document until the next view is in place, and read it then (the direction given) | the reading depends on the workspace, an HTTP read and a mount; a crash in that longer wait relies on the mark; the remount loses the caret |
| B | freeze the view for the return (`PendingText.close`, as FD-6 does) | nothing is lost silently, but keys are refused while she types; right only where the file ends read-only or under another name |
| **C** | **the view takes its text back**: it leaves the document and edits the same text, whose next keys wait for the document built after the return | **chosen**: one synchronous call, same view, same caret, no new queue |
| D | repeat the return until the document and the file agree | rejected: the second pass the brief warns against; a fast typist keeps it running |

**C reuses what exists.** `PendingText` (OP1) already shows a text before its document exists, keeps the keys typed
meanwhile and lands them in one change; the safety copy and the outbox (FD-4) already cover those keys if the page goes;
the return and the claim's merge are unchanged. What is new is the way back: `PendingText.takeBack(make)` tells its
listeners (the editor flushes the keys it held, the grid and its presence detach, G1), reads the document for the last
time, lets go of it and starts the next build, which waits for the return. CodeMirror's own collaborative editing keeps
unconfirmed changes apart from the synchronized version in the same way
([example](https://codemirror.net/examples/collab/),
[design](https://marijnhaverbeke.nl/blog/collaborative-editing-cm.html)).

**An anchor belongs to one document.** Every genesis of a project has the same author, so an anchor of one document is
valid in the next, where it names another character. `PendingText.cursor` puts the document's number in the anchor, the
provisional ones included, and `resolve`, the one place that reads it, refuses any other (P5). Its users: the grid's
undo and redo (refused, G2), its open cell (found in the document left, anchored again in the next, G3). Presence, the
change marks and the project search take their anchors from a handle of their own, never from here.

**Every ending goes through one method**, `#leaveDocument`, called by `#backFrom`:

| Ending | Path | Tests |
|---|---|---|
| Go refuses the claim (path owned or removed) | `#publishFile` → `#abandon` | A1 |
| the id is taken by its key alone (FO-10) | `#taken` → `#giveBack` → `#abandon` | A2 |
| the node was made, then removed elsewhere | `#giveBack` → `#abandon` | A3 |
| an earlier view's keys shared the file (`#sharedAt`) | `#publish` → `#abandon` | A4 |
| « Ne pas synchroniser », typed or still pending; Go refuses `optedOut` | `optOut` → `#backFrom`, then `PendingText.close` | A5 to A7 |
| « Prendre la leur » (ED-14) | `PendingText.close`, then the return under the new name | A8 |
| the page dies during the return | the safety copy of the next keys, its own record | A9 |

A return that fails (Go, the disk) gives the view its document back at the same heads: it still holds the keystrokes
(A10). What the real editor still held when its view leaves is in that last reading (E1, E2).

**Defect 3 disappears at its cause.** One search, the rank of an open file (`#rankPast`, FO-2), goes past removed ranks,
within FO-3's bounds. It gives a first edit its document, so what she types is a new file (C1, C2), and it recognizes
the node that is here while its document still loads (FO-4), so a file someone else put back first is not doubled (C3),
nor one renamed back meanwhile (C4).
A discovery still stops there: a removed file that nobody touches is never shared again. So does the judgement of a
copy a crash left, whose keys then go back to the file.

## What the person sees

- **Defects 1 and 3:** nothing. The text, the caret and the file stay; no banner, no reload.
- **Defect 2:** a banner of the existing host (`FileBanners.svelte`, class `blocking`, as `bound`), no button, one per
  file. As information it would sit behind the access or sealed banner, « +1 autre », which every person it concerns
  has; as a state of a file she cannot write, it comes first when it is about the file shown (L-8) and is announced, and
  stays behind the access banner when it is about another one, or when the list no longer names her: that banner
  carries her way back (D6). It is said under its name of the moment, as long as G
  places the document and until the text is in the file (D1, D5). Once the file is removed the promise would be false: nothing is said, and FM1c-6a shows that text. New kind `{
  kind: "waiting", path }`, key `files.waiting`:
  - fr: « Ce que vous avez tapé dans {$name} est gardé sur cet appareil : le texte rejoindra le fichier dès que vous
    pourrez de nouveau modifier ce projet. »
  - en: “What you typed in {$name} is kept on this device: it will join the file as soon as you can edit this project
    again.”

  It is true for a reader, a suspended or removed person and a sealed list. It is not shown while her rights are only
  not known yet (`rightsUnknown`): that lasts a moment at each start, and the text then goes back by itself.

## Surface of the code

`store/pendingText.ts` (take back, build again, numbered anchors), `editor/setup.ts`, `ui/sheet/Sheet.svelte` and
`sheet.svelte.ts` (leave the document in the same call, the open cell), `workspace/files.svelte.ts` (`#leaveDocument`,
`#backFrom`, `#end`, `#firstEdits`, `#closeWaiting`, `#rankPast`, the banner),
`workspace/workspace.svelte.ts` (the same pending text shown again is the same view), `ui/FileBanners.svelte`, `fr.json`
and `en.json`, with `messages.d.ts` written again by `scripts/i18n-types.mjs`. No Go, no wire, no stored format.

No new e2e: today's interface offers no gesture that brings about a refused first edit or a removed file, and a hook for
it would test the hook. The gate replays the existing e2e files the block can break, and Vitest proves the screen: the
real editor (E1, E2), the real grid (G1 to G3), the workspace, whose view must not be mounted again (W1 to W3), and the
banner (D3).

Existing test the block changes: FM1c2a1-L1 (`files.fm1c2a1.retired.test.ts`) asked that typing in a removed file share
nothing, which is defect 3; it now asks that nothing be claimed under the removed node. That opening alone shares
nothing is now C1's first half. The exclusion of FM1c2a1-M1
goes.

## Not covered

- **A full disk or storage that refuses:** the keys are in the view and the document, as for any first edit (SAV-03b).
- **The grid cannot undo past the return**, a failed one included: its anchors are refused, even if the view gets the
  same document back. The text editor keeps its own history.
- **A first edit not shared yet whose rights go:** its text waits for the next key or start, with no banner (FM1b-4m).
- **« Prendre la leur », its move refused:** the view keeps its document, unpublished until her next key, as today.
- **A crash between Go's move of « Prendre la leur » and the return:** the next start returns her text by the old path.
- **Who waits for ever:** the banner says the text is kept, and offers no export of it.
