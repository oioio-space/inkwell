# SES1: review and simplification of the whole diff

Reviewer: a blind Opus session (medium effort) that wrote neither the rules nor the code, in two rounds; findings decided and
checked by the integrating session. The code was written by a Sonnet session from a prototype of the specification's author.

Rules first: two blind reviews of the specification (REJECT for three must-fix, then ACCEPT). Then the code: ACCEPT twice, with
four points asked before the merge, all applied.

## Applied

- **Shape:** what accepting a proposal does has its own module, `accept.ts`, one function per role; what the project tells of its
  own writes has its own file, `changed.go`. `Files.wrote` and the per-window `once` of the zoom gesture are gone.
- **Record of changes:** it stops once no list is open or asked for; a test holds the near miss that stopped too early.
- **AP-3:** a cancelled compilation slow to stop must not clear the mark of the next one: a test holds that guard.
- **Walkthrough (UX-SES1-1):** the `)` tinymist adds goes when a real one of the paragraph already closes the call, on one line
  or several. Thirteen rows of the shared table, each answered by the pinned tinymist, and the mutant `ParenDoubled`.
- **Zoom gesture:** silenced from a hook of `WindowRuntimeReady`, which Wails runs before any listener, and once right after it is
  registered; `WindowShow` is the end of the page's load on Linux and lost that race once. Nil check on a destroyed window.
- **State kept per file:** stored only while the path is owned; one redundant line removed in `tree.go`.
- **Integration:** the test of the slow cancel reuses the simulated compiler of the SES1 tests instead of a second one.

## Set aside

- Parentheses in comments, content, math and raw text are counted as code: one `)` too many may stay, nothing is lost, and parsing
  Typst in the editor for it is not worth it.
- One useless compilation when a release leaves its file in place: harmless, no test asked.
- Sharing the list bindings of `wc1_native_gtk.go` with `pinch_gtk.go`: the first belongs to the test build.
- Older defects found on the way: UX-SES1-2 to 7 and 9 filed in `PROGRESS.md` under WH1, 8 and 10 under UX1, the race of
  `frontend/e2e/disk.ts` under E2E5.

## Verified

- Random acceptances: 2,073 then 2,078, nothing typed lost, one undo gives the text back; 44 layouts asked of the pinned tinymist.
- Mutation: 54 mutants of 54 caught; no package of `protocol/*` is touched, so gremlins has nothing to run.
- Native walk of the zoom gesture: green 11 times out of 11 after the fix, on both WebKit versions. A real pinch is not proved.
- Interface: `docs/ux/walkthrough-2027-01-01-ses1.md`, five scenarios; the preview follows each change of a picture in 0.1 to 1.5 s without a key.
- Benchmarks of `internal/app`: no regression, allocations unchanged (`-count=10`).
