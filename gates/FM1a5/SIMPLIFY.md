# FM1a5 — /simplify of the witness

Reviewed: the uncommitted witness on the freeze efcf1a44 (Go `internal/project/optout.go`, `files.go`,
`internal/bridge/files.go`, `storestream.go`; webview store codecs, `files.svelte.ts`, `workspace.svelte.ts`,
`fakeDisk.ts`, `Sidebar.svelte`, `ResyncDialog.svelte`, `resync.ts`, banners, panels, i18n; protocol and design
texts). Three blind Opus reviews (medium) with /simplify on the same diff, 2026-12-30: REJECT (2 M, 1 S, 4 N),
REJECT (1 S), ACCEPT.

Reviewer: blind Opus workers (medium), reports FM1a5-code-review-report.md, -review2-, -review3-, 2026-12-30.

## Applied

- M1: the dialog's teardown called `dialog.close()` after the question was gone; the late `close` event threw on an
  undefined `ask` and lost the focus. One answer path: buttons only close (`returnValue`), `onclose` answers.
- S1 (review 2): in WebKit the late `close` of question A could answer question B « yes » (12/12 with B asked from
  `setTimeout(0)`). The component keeps its own question (`untrack`) and `App.svelte` recreates it per question
  (`{#key}`); `e.currentTarget.returnValue` because `{#key}` clears `bind:this` before `close`. New dialog test file
  with the order « B asked before A's close ».
- M2: five entries of `TestDecodeFilesRejects` were refused for a reason other than the one they name (one byte short,
  or lacking the new rule bytes); each now fails for its own reason, proved by removing one check at a time.
- S1 (review 1): a file rule whose name became a folder covered `notes/a.md` but could not be lifted;
  `coveringLines` now tries the file-form rule for each folder above and names it as the ruled folder; mirrored in
  `FakeDisk.#covers` and `excluded`; new Go and Vitest test files.
- N1: `#stopped` checked after both awaits of `resync`, before any question or lift.
- N3: `FuzzDecodeFiles` gets a version 3 seed (version 1 kept). N4: CHANGES/spec/ADR 0050 texts fixed.
- /simplify 3: one `u16` prefix helper exported from `protocol.ts`, the copy in `files.ts` removed.
- From the first witness worker: the prototype's `DecodeFileList` test decoder had lost its size, UTF-8 and trailing
  checks (restored); the prototype offered « Resynchroniser » on a built-in binary (fixed); `ruleOver` reads one
  descendant per folder row instead of scanning every file.

## Set aside

- /simplify 2: `ResyncDialog`'s style copies `JoinConfirmDialog`'s, itself a copy of `TakeOverDialog`'s; one shared
  confirm dialog is about an hour and touches two other blocks' components: filed as a coherence item (COH1).
- Computing `Liftable` in the webview instead of a wire flag: it would copy Go's matcher and built-ins against FD-6's
  single predicate; the flag is the right depth.
- N2 (review 1): a folder holding only built-ins still shows « · Règle personnelle »; FM1A5-4 speaks of the file's
  tooltip only. Left with FM1a6.
- Vector for the file rule over a later folder: `internal/project/testdata/optout.json` is frozen with this gate; the
  vector text is in the fix-2 report and `fm1a5_coverfile_test.go` names the case; to enter the vectors with FM1a6.
- Review 3 notes: focus ends on `body` when B replaces an open A (stated); `untrack` is intent, not a guard; the
  `{#key}` of `App.svelte` is exercised through the harness only.
- `TestManifestRewriteCost` (`internal/project`, 25 ms per write) failed once under load during the first worker's
  `go` run and passes alone; pre-existing and load-bound, outside this block.

## Verified

Replayed by the reviewers on the final witness: criteria `plan`, `spec`, `structure`, `vitest`, `go`, `protocol`,
`e2e` (Chromium, 10 passed) and `e2e-webkit` (10 passed) verbatim; `gofmt`, `go vet`, `lint.sh` 0 issues; clock lint
0; code mutants 97 catalogues 0 stale; `ux_elements --check`; WebKit race probe 0 wrong « yes » in four rows against a
control mutant at 12/12; `FuzzDecodeFiles` 8 s; 4000 random Go-versus-fake cases agree. Every existing test, vector
or mutant the witness edited was judged forced by the wire move to version 3 (table in the first review).

## Note, 2026-12-30 23:00

The branch was rebased onto main 94bf287e (WC1i landed) after the witness commit; the rebase rewrote every file's
mtime, so `done` step 2 read the code as newer than this report. No FM1a5 file changed: the reviewed diff is the one
committed. Second occurrence of this mtime confusion (GI1 2026-12-30): to become a content check in `block_done.py`.
