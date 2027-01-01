# SES1: the five defects of the owner's first session

Rigour: standard. Base 33a35ad4. Source: session of 2026-12-31 (`docs/ux/2026-12-31-r1-owner-session.md`), W124 for (b).
Order of work: e, b, a, d, c. No wire message, protocol rule or vector changes.

## Decisions

**(a) The preview follows every change of the folder** (design spec §4.18, AP-1 to AP-3).
- One notice, in `internal/project`: each step that writes, puts back, moves or removes a visible file notes its path
  (`completeLocked`, `settleSwapLocked`, `moveRenamed`, `moveAsideLocked`, `dropFileLocked`). The six methods that reach
  them (`writeEntry`, `ApplyTree`, `SetAside`, `SettleClaim`, `AdoptInPlace`, `UndoAside`) deliver the notes by one
  `defer p.deliverChanged()` placed before `p.mu.Lock()`, so outside the lock. `Files.wrote`, its setter, overrides and
  calls go away.
- Another program's changes: the watcher's `OnListed` tells the preview too, and a new `WatchOptions.OnDisk` tells each
  new state of an owned file (put back, emptied, unreadable included), apart from the news for the webview (WR-4
  unchanged). It compares with the last state read or written, so our own writes are silent there.
- `PreviewOptions.Text` (`Project.OwnsText`): a text cancels the running compilation, as today; anything else lets it
  finish and marks one more, and never postpones one that waits.

**(b) Accepting a proposal never changes a character she did not type for it, except the rest of one name on her line.**
tinymist's range is obeyed only that far.
- After the caret: up to the range's end if that holds no space, quote, comma, parenthesis or line end; else nothing.
- Before it: from the range's start if that is one name (in a string, spaces and « (2) » are allowed); else the word.
- Start and end are positions moved through every change since that request, by a small view plugin.
  `CompletionResult.map` needs new options, and CodeMirror would then select the first proposal again whenever someone
  else types. The record grows with each place edited until the next request: the implementation may stop it once no
  list is open.
- An open quote is replaced when tinymist quotes the name itself, alone on its line too. Format 2 goes through
  CodeMirror's `snippet` (main cursor only); a template it reads otherwise (`$1`, `\$`, nested, `#{`) gives the bare
  name.
- For a string left open tinymist also adds `)`. One `)` stays, the caret after it when it follows the name, where the
  next character, blanks apart, is `)` or `,` and the `)` of the rest of the paragraph, one at least, close every `(`
  the paragraph opened before the string.

**(c) The word read otherwise is named, nothing else.** `EntryReading` gains `altered: { typed, read }[]`; the card
shows « Lu « start » pour « startegy ». Vérifiez ce mot. » before the accusation. Send stays enabled, no other word is
proposed (AV-2), Go and the vectors do not change.

**(d) The zoom gesture gets phase NONE** in both windows, on Linux, as soon as its page runs (`WindowRuntimeReady`). No gesture found: logged
once at run time, a failure in the native test.

**(e) No test file in the application.** The loader's glob excludes `*.{test,spec}.ts`. A build plugin, in
`worker.plugins` too, fails on a file of ours whose name holds the word « test » or ends in `.spec`, and on the packages
that run tests. The build's graph cannot tell « only tests use it ».

## Measured

Images landing 200 ms apart on a fake clock, compilation 1 s: with 20, the first result comes at 1.15 s instead of 4.95
s and the last at 5.75 s instead of 4.95 s; with 100, 1.15 s instead of 20.95 s and 21.85 s instead of 20.95 s. No
compilation is cancelled (19 and 99 today). `OnDisk` on 2,001 files: no notice at the start, one compilation per save of
ours, one for 2,000 pictures changed at once.

Gate commands as written, this machine, waits for a free slot left out; caps add up to 5,320 s of 5,400:

| Criterion | Base (red) | Prototype (green) | Cap |
|---|---|---|---|
| `vitest` | 5 s | 2 s | 120 s |
| `go` | 187 s | 171 s | 900 s |
| `native`, both images | red in both | 131 s | 540 s |
| `code-mutants` | at once | 156 s | 480 s |
| `fe-check` | 10 s | 586 s | 1,200 s |
| `e2e` with its build, `e2e-webkit` | 277 s, 71 s | green | 1,200 s, 400 s |

## What the tests corrected

- Untold today, each by a red test: `AdoptInPlace`, `SettleClaim`, `UndoAside`, `SetAside` of a text, `WriteBack`, files
  Inkwell does not own, and an owned file put back or unreadable. `SetTree` tells whatever changed, which may hide
  SES1-E2E-3 on the base; the awaited red is SES1-E2E-1.
- tinymist's string runs to the next `"`, wherever it is: after `#image("lo|` its range can end lines below. In `Il dit
  "oui #image(|)` it also quotes the name: an open quote is replaced only as an argument or a path.

## Mutants

Ids, defects and killing tests: `gates/SES1.toml`, criterion `code-mutants` (25 in the webview, 29 in Go), all killed
(24 and 29 on the prototype). The implementation writes `frontend/src/ses1.mutants.toml` and `internal/app/ses1.mutants.toml`. A notice
under the lock hangs the test, so it is not a mutant; the `OnListed` and `OnDisk` calls are proved by SES1-E2E-2,
SES1-E2E-3 and `structure`.

## Overlaps

- FM1b-4k: `fr.json`, `en.json` (one key) and the last row of `docs/objectif-en-cours.md`; `messages.d.ts` and
  `docs/ux/elements/static.json` are generated again at the merge.
- Frozen anchors to keep: `defer p.deliverDisplaced() // after p.mu is released: the sink may call back` (P19 of
  FM1b-2a), the text of `ask-reading` and the `disabled={…}` of `ask-send`. `wc1-webkit.sh` and `wc1_native_check.py`
  take `ZoomGesture`.

## Not proved here

- A real pinch: the owner checks it in her second session. macOS and Windows were not examined.
- A program that writes without end keeps the compiler busy; writes less than 200 ms apart to an owned file are told
  once they pause, as today.
- Not told, as today: hidden names, `.typstdeps/`, folders past `MaxWatchedDirs`, a change that keeps size and date,
  and, in the 200 ms after the start or a write of ours, bytes the webview acknowledges before the watcher reads them.
- No test fails without them: one unreadable thing replaced by another is told again; what someone else inserts right at
  the range's end is not replaced.
- Clumsy, nothing lost, one undo: `"mes| images/a.png"` keeps its rest after the name; an argument below a comment line
  still gets a doubled quote; `#im|age("x")` gives tinymist's own `#image(age)("x")`.
