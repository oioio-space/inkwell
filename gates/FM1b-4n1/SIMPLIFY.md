# FM1b-4n1: review and simplification of the whole diff

Reviewer: a blind Opus session (medium effort) that wrote neither the rules nor the first code, after three reviews by
other sessions, in two looks: the whole diff, then the change « another file takes the name ». It wrote the fixes S1, F1
to F3 and the caret: these are to be read by the integrating session.

Verdict: ACCEPT. A key reaches no other file through the view of a file gone, and no such view stays closed while its
file is there unchanged. A shared file whose name is taken is another case, known and as on `main`: see « Set aside ».

## Applied

- **S1, the view of a file gone could go blank.** Told gone, its waiting view asks for its file again; with a late list
  of files, « cannot be opened » took the place of her text. Only the looks open it again now. V3, `ReopenedWhileGone`.
- **F1, the view followed the other file.** It took the node of the file now under the name, and went with it when that
  one was renamed. A view gone takes no node any more. V23, `FollowsTheOther`.
- **F2, her own file, back unchanged, stayed « another file » for ever** when her first keys had just built its document
  and she had chosen « Oublier ce texte ». The file is known by the text read when it opened, or, shared, by what the
  view shows. V22, `FirstKeysNotKnown`.
- **F3, two read-only tables with the same text shared one grid session** (`App.svelte`): one object per view now. Seen
  by a probe; no test of its own.
- **UX-FM1b4n1-11, the caret went to the top** when the view turned read-only, and when the file came back. Cause: the
  editor is built anew and only the focus was carried. `holdFocus` is now `holdPlace`: focus, selection and scroll, moved
  with what changed in the text; « Recréer » goes through it too, and a file she opens meanwhile does not get them. V24,
  V25 (V23 was taken), E2E-3, mutants `PlaceLost`, `PlaceToAnother`. The editor's own memory of carets is by document
  address: a waiting view and a read-only text have none, so it could not serve. The splice that maps the place is the
  table's (`minimalSplice`), moved to `editor/splice.ts`.
- **The four survivors of the first look:** `LooksNeverForgotten` (G21), `LookResetAtOpenDropped` (V12) and
  `RecreateNotRefreshed` (V13: the list is read at once, not up to 4 s later) are needed and tested; the line of
  `TimerSurvivesClose` is removed, and the check that makes it useless has its test (G22, `LooksAfterClose`).
- **Removed:** the map of cancellers of the looks (a set of keys does); the last `onChange` and `onReopen` of
  `recreateGone`; `WATCH_MS`; a double test in `#replayKept`; the text kept beside a document for nothing.
- **Words:** comments of `ProjectImages`, `#typedApart`, `#parted`; heads of the catalogues; GF-4, the note, the gate
  draft (G1 to G23, V1 to V25, B1 to B7). `TextNotKept` is now killed by V22: V14 no longer saw it.

## Set aside

- **A shared file renamed, another put under its name (UX-FM1b4n1-10):** the newcomer is merged into her shared document.
  As on `main`; for FM1c-8a or a block of its own.
- **A shared file gone from the project, put back with an older text than the view shows,** is said « another file »:
  one click opens it.
- **A read-only text edited outside** (not gone) still goes back to its top. As on `main`; `holdPlace` would serve, for
  a block of its own.
- A first edit whose publication failed waits for her next key (random life 20069), as on `main`.
- `TakeOverDialog` on `ConfirmDialog`, « copy, then say so » written in three places: a coherence block. One helper for
  « try, else say it » in `FileBanners`: two uses, each says another thing.

## Verified

- Large file: its text is read once per new version, and the view keeps one text, not two (read in the code).
- Block: 55 Vitest tests, 18 s. V21 to V23 were red on the code before their fix, V24 and V25 by their mutants.
- Criterion `code-mutants` as the gate runs it: 73 of 73, 142 s, cap 400 s. Go, unchanged since the first look: 7
  classes, 4 mutants of 4. Criteria `plan` and `spec`: exit 0.
- Random lives on two devices, restarts, another file under the name, back unchanged or changed, « Recréer »: 304 before
  the caret, 265 on the final code, no report. 306 in the first look, one report, 20069 above.
- Chromium, the block's file: 3 passed, 44 s. The caret checks of E2E-3 were not run on the code before; the scroll is
  checked only as being carried (V24), not in a browser. The other browser files of the gate were not run again.
- `mise run fe:check`: exit 0, 3252 passed, 5 skipped, 1 todo. Both `--check` of the mutant catalogues: 0 problems.
- The integrating session read the whole product diff after this review, the fixes S1, F1 to F3 and the caret included:
  accepted. It changed two tests before the freeze: a poll replaced by the signal it waited for, two skips removed (one
  is left, with its override). The rehearsal ran on that tree: every criterion red, then green, 0 finding.
- After the first full gate (11:28): E2E-3 was red once, caret 22 for 4. Cause, from its trace: the wait for « journal.md
  n'est plus dans le projet » ended 5 ms after the rename, two seconds before the second look, on the element that
  holds both the list of files and the toast of the test before (`carnet.md`). Her first 18 letters came in the second
  of doubt, where the text still takes them (GF-4); they were kept, and none went into the other file. The product is
  as the rule says; E2E-2 and E2E-3 now wait for the name and the words in one piece. Six runs of the file: 18 passed.
