# FM1c-2a1: UX walkthrough (2027-01-01, worktree inkwell-FM1c-2a1, uncommitted code)

**Verdict: no severity 3 or 4 defect, nothing blocks the merge.** Seven defects (four of severity 2, three of severity
1) and one unconfirmed observation. In every scenario that a person can play, each typed word was found exactly once,
in the expected file, on both sides.

## Method and limits

- Two real instances (`bin/inkwell-server` from `mise run e2e:build`), French interface, Alice (light) and Bob (dark
  from scenario 3), Chromium, 1100×640, scratch profiles through `scripts/scratch.sh --app` and `scripts/heavy.sh`.
- Rename done by the test hook `__inkwellRename` (no button before FM1c-3): discovery of a rename control is not judged.
- The « unshared file » state of scenario 2 is not reachable by hand here: I made it by failing the first read of the
  publication, then holding Alice's claim while Bob published the same bytes and renamed. Rules were read
  (`docs/protocol/spec.md` § 4.10.3, the unit set-up) only to build this state, after scenario 1.
- « Closing the window » is closing the page of the server build (with and without a server restart), not the desktop
  close barrier.
- 200 % zoom = a 550×320 CSS viewport; also 360×640. Forced colours and dark are Chromium emulations. No real screen
  reader: the accessibility tree only.
- `56affec2` was not run. « not compared » means just that.

## Scenarios

Walkthrough questions: W1 wants to do it, W2 notices the control, W3 associates it with the goal, W4 sees the result.

| Scenario | W1 | W2 | W3 | W4 | Result |
|---|---|---|---|---|---|
| 1 rename while Alice types | — (she types) | — | — | partly: title and list change, nothing says so | text, caret, scroll (291 px before and after) kept; title 107 ms after the rename call; Bob sees the same sentence once. UX-3 |
| 2 banner on an unshared file | yes | yes (blue band under the toolbar) | yes (« Fermer ») | yes (banner goes, stays gone) | shown on every file, survives a restart until closed, not after; `compte-rendu.md` has her words, `reunion.md` the original. UX-1, 2, 5, 6, 7 |
| 3 new file under the old name | yes | yes | yes | late | two files, both open on both sides, typing lands once in the right one. UX-4 |
| 4 type, close at once, reopen | — | — | — | yes | see below; no loss |
| 5 two different files of one name | yes | yes (question with two buttons) | « version du projet » is vague | yes | Alice finds hers under `liste.md`, nothing lost. UX-7 note, UX-8 |
| 6 keyboard, zoom, colours, reader text | yes | yes | yes | focus lost | Shift+Tab from the editor reaches « Fermer » in one press, focus ring visible (light, dark, forced), Enter closes; no horizontal scroll at 550 or 360. The band is a `status` region (polite). UX-2, UX-6, UX-7 |

### Scenario 4 detail

Words typed then page closed at once: plain file, file put back at the old name, renamed file, brand-new file, with and
without a server restart, and with Bob renaming while Alice's application is closed (her words are in the renamed file,
the old path is gone, state « Synchronisé » 1.6 s after reopening). Also closed while Go's answer to her claim was held
back: the word is there after reopening. All counted once on both sides.

**Not a defect, a limit of the rig:** when the page's channel to Go is cut from the claim on (request never delivered),
words typed into a not-yet-shared file are gone after reopening (`essai6.md`, `essai7.md`, `budget.md`). The cut also
blocks every later send, so nothing could be written anywhere; I could not make « claim fails, storage still works »
(the unit test W3 covers that case) from the outside.

A page reload without a server restart stays « Seul » for about 20 s before reconnecting (the rename then arrives).
This is an effect of the server build's reload, not judged as a defect of the block.

## Defects

### UX-FM1c2a1-1 (severity 2): the « Votre texte est dans… » banner hides behind another banner
- Steps: leave a « Un autre fichier … a été partagé » question open, then get the scenario 2 situation
  (`s6-00-dbg.png`).
- Seen: her open view moves to the new file, but only the unrelated question shows, with « +1 autre ». The sentence is
  a menu item there, not announced.
- Expected: news about the text she is typing shows first (or at least next to its file), and is announced.
- 56affec2: not compared (the banner is new; the queue existed).

### UX-FM1c2a1-2 (severity 2): focus falls to the page after « Fermer »
- Steps: Shift+Tab to « Fermer », Enter.
- Seen: focus on `body`; the next key does nothing in the editor.
- Expected: focus back in the editor, at the caret.
- 56affec2: not compared.

### UX-FM1c2a1-3 (severity 2): a rename under the open view is silent
- Steps: scenario 1 (`s1-04-a-during.png`, `s1-05-a-after.png`).
- Seen: the small file name in the header and the list entry change while she types. Nothing says that Bob renamed it,
  nothing is announced to a screen reader. A person looking at her text will not notice, then will look for `notes.md`.
- Expected: a short, non-blocking line, e.g. « Bob a renommé « notes.md » en « plan.md » », announced politely.
- 56affec2: no rename there (not compared).

### UX-FM1c2a1-4 (severity 2): a file put back under an old name is slow to appear in Alice's own list
- Steps: Bob renames `probe.md` to `probe2.md`; 3 s later write `probe.md` in Alice's folder.
- Seen: it appears in her list after 3.8 s (Bob's list: 1.0 s); `sonde2.md`: 2.0 s; a never-used name: 0.1 s. Once the
  list still lacked it after 2.5 s while Bob had it; after one reopen the list trailed her disk by 3 s.
- Expected: her own file is listed as fast as any new one.
- 56affec2: not compared.

### UX-FM1c2a1-5 (severity 1): the banner does not say why, nor what is left under the old name
- « Votre texte est dans « compte-rendu.md », et non plus dans « reunion.md ». » `reunion.md` is still listed (without
  her words) and nobody is named.
- Expected: e.g. « Bob a renommé ce fichier : votre texte est dans « compte-rendu.md ». « reunion.md » contient
  l'ancienne version. »

### UX-FM1c2a1-6 (severity 1): ordinary spaces inside the guillemets
- Seen: at 550 px the line breaks between « and `planning.md` (`s6-09-550x320.png`); the bytes in `fr.json` are plain
  spaces.
- Expected: non-breaking spaces inside « ».

### UX-FM1c2a1-7 (severity 1): in forced colours the banner has no boundary
- Seen (`s6-06-forced-dark.png`): the tint goes, the sentence floats like document text; only « Fermer » frames it.
- Expected: a border or separator in forced colours. 56affec2: not compared (may be common to all banners).

### UX-FM1c2a1-8 (severity 2, not introduced by this block as far as the strings show): two files of one name
- Seen (`s5-01-a.png`): only Alice is asked. Bob gets no word, a `liste (6aa1ea).md` appears, and `liste.md` holds
  different text for each of them. The suffix is a hex code; « la version du projet » does not say whose it is.
- Expected: both are told, with the other person's name.
- 56affec2: has the same « Un autre fichier … » string; behaviour not compared.

## Unconfirmed observation
The « Lequel garder sous liste.md ? » question came back twice after « Garder ma version », each time after my forced
publication set-up (held claim). It stayed closed after a later choice, a reload, a new file and a rename. Worth a
replay by a unit test, not counted as a defect.

## Where each point goes (integrator, 2027-01-01)

The captures named above are kept outside the repository, in the block's local archive.

| Point | Block |
|---|---|
| UX-3 (a rename under the open view is silent), UX-4 (2 to 4 s before a file put back under an old name is listed; cause to explain first), UX-5 (who renamed, what is left) | FM1c-3, which brings the rename button: no person can rename before it |
| UX-1 (order of banners), UX-2 (focus after « Fermer »), UX-6 (non-breaking spaces), UX-7 (forced colours), for every banner | UX1 |
| UX-8 (only one side is told of two files of one name; hex suffix) | UX1, with the words of FM1c-3 |
| The homonym question that came back twice, to replay by a test | FM1b-4m |
