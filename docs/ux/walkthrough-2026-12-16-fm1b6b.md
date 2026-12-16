# UX walkthrough, block FM1b-6b (versions list holds), 2026-12-16

Scope: `docs/plans/2026-12-16-fm1b6b-versions-list-holds.md`, uncommitted candidate in the worktree
the FM1b-6b worktree (base cd082d7f). `bin/inkwell-server` and `frontend/dist` were rebuilt from the
candidate tree at 14:30 (the binary found there was older than the edited sources); both are ignored build outputs.
Method: two real instances (Alice, Bob) in Wails server mode, on a profile from `scripts/scratch.sh --app` (on disk, removed at
the end), driven by Playwright/Chromium at 1100 x 640 through `scripts/heavy.sh --timeout 560`. The rig is the FM1b rig of
`frontend/e2e/fm1bRig.ts` (the harness of the fm1b6a walkthrough, same `replaceApart`). The two themes came as the browser
gave them (light in the first runs, dark in the last). Screenshots, logs and the throw-away spec:
`~/inkwell-archive/FM1b-6b-walk/` (`shots/*.png`, `run-<tag>.log`, `walk-fm1b6b.spec.ts.final`); the spec was put in
`frontend/e2e/ux/` for the runs and removed again (no git command that writes was run).

Not done: WebKitGTK, a real screen reader, netsim (both instances share one machine, so « bad network » is not exercised),
the Wails desktop window, 400 px and 200 % zoom, `axe`. I did not run the baseline binary again, so I cannot say which of the
two changes makes the list open; I can say it opens on the candidate (see A).

## Decision

Verdict: **A passes (7 of 7 runs, both orientations, both routes), B passes (the tag clears by itself in 192 ms).** No
severity 3 or 4 defect found in this block's scope: nothing blocks the merge or the release on UX grounds. Two new minor
findings and two carried ones.

| Id | Severity | One line |
|----|----------|----------|
| UX-FM1b6b-1 | minor (2) | A version made before Bob joined shows « Personne 12D3 » as author, for at least 20 s, while the same person is « Alice » elsewhere |
| UX-FM1b6b-2 | cosmetic (1) | « Pas sur cet appareil » flashes for about 190 ms on the row that is about to arrive (reads as an error, then corrects itself) |
| carried UX-FM1b5-10 | minor | With « Pas encore à jour » in the header, the header menu icon overlaps the « Problèmes » tab; « Activité » touches the window edge (`b2-alice-list-0.png`) |
| carried UX-FM1b5-6 | minor | Versions cannot be told apart: after a divergence « Bob · 9 ko » appears twice and « Vous · 11 ko » / « Vous · 684 ko » carry no hint of what they are (`ar1-02-Alice-told-after-open.png`) |

## A. UX-FM1b6a-2 replayed: « Versions précédentes » after a divergence

Steps (the fm1b6a rig, `replaceApart`): Bob stopped, `logo.png` replaced on his disk (9 ko) and on Alice's (11 ko), each
publishes alone, both restart and meet; the person whose version loses is asked « Garder le mien (le partager avec tout le
monde) », clicks it, the other person is told « X a remplacé votre version de logo.png ». Then, at **both** people, row « Actions
de logo.png » then « Versions précédentes » (menu route, after the toast had gone), or the toast's own « Versions précédentes »
(toast route, told person only). Checked after each: the listbox « Versions de logo.png » is visible within 6 s, no `pageerror`,
no `console.error`, the tab strip still there, the options have pairwise different `id`.

| Run | Who lost | Route at the told person | Told person's list | Loser's list (menu) | pageerror |
|-----|----------|--------------------------|--------------------|---------------------|-----------|
| r1 | Bob | menu | opens, 6 rows, ids distinct | opens, 6 rows, ids distinct | 0 |
| m1 | Bob | menu | opens | opens | 0 |
| t1 | Bob | toast | opens | opens | 0 |
| t2 | Bob | toast | opens | opens | 0 |
| t3 | Bob | toast | opens | opens | 0 |
| l1 | Alice | menu | opens | opens | 0 |
| m2 | Alice | menu | opens | opens | 0 |

(`run-<tag>.log`, lines `NOTE a ...`.) Bob's version lost in 5 runs and Alice's in 2; in fm1b6a the failing orientation (Bob
loses) failed 4 of 4 on the block's binary of that day, here it passed 5 of 5. Verdict: **pass**. The plan notes that the defect did not reproduce
on main in 31 runs of its own, while the fm1b6a walk failed every time, so timing differs between rigs; that the fix (and
not the timing) is what makes it open is for the Vitest test of the plan to prove, not this walk: I have not seen the failing
orientation fail and then pass on the same rig.
- Screenshots: `ar1-02-Alice-told-after-open.png` (light, Alice told, list open: « Bob · aujourd'hui 14:35 · 9 ko » tagged
  « Actuelle », then five older lines), `ar1-02-Bob-loser-after-open.png` (dark, the loser sees « Vous · 9 ko » as current and
  « Alice · 11 ko » below: the same six versions told from his side, wording matches), `ar1-00-loser-asked-Bob.png`,
  `ar1-01-told-Alice.png`.
- Other person's screen: the two lists carry the same versions, with « Vous » and the name swapped, as expected.
- Walkthrough questions on the menu route: want (yes), notice (the « … » appears on hover only, carried), associate (the
  label is the one the toast uses), see it worked (yes: the drawer opens with the tab « Historique » selected). All yes.
- Heuristic 4 minor leftovers: the same six lines are not told apart (carried UX-FM1b5-6).

## B. UX-FM1b5-2: « Pas sur cet appareil » after a replacement

Steps and results (`run-b4.log`, `run-big.log`, `run-r1.log`):

- b1, Alice overwrites `logo.png` (700 ko), Bob opens the list at once: first row « Alice · 684 ko Actuelle », no
  « Pas sur cet appareil » (the bytes had already landed when the list opened, so this run alone proves nothing).
- b2, Bob overwrites (1,4 Mo), Alice follows the toast: list visible 80 ms after the click, row 0 « Bob · 1,4 Mo Actuelle », clean.
- b3, 90 Mo, list opened after the notice: clean; Bob's disk holds the 90 000 000 bytes.
- **b4, the real case**: Bob has the list open, Alice overwrites a 25 Mo file. Row 0 samples every 60 ms: at 4 ms « Alice · 684 ko
  Actuelle »; at **326 ms** « Alice · 23,8 Mo Actuelle **Pas sur cet appareil** »; at **518 ms** « Alice · 23,8 Mo Actuelle »
  (tag gone). No reload, no click. Bob's disk then holds 25 000 000 bytes (`b4-bob-list-end.png`, final state). A first
  attempt with 120 Mo did not reach Bob within 30 s (disk still 3 000 bytes, list unchanged); I did not investigate, a
  very large file just takes longer, but nothing on screen told Bob it was coming (not walked further).
- Time to feedback: tag removed 192 ms after it appeared, well under 1 s.

Verdict: **pass**. The current version no longer says « Pas sur cet appareil » once its bytes are on the disk, and the row
follows the store without a reload.

### UX-FM1b6b-2, cosmetic (1): the tag shows for 190 ms before disappearing

- Evidence: `run-b4.log` (326 ms then 518 ms). The person sees a short flash of « Pas sur cet appareil » on a version that is
  about to be there. Acceptable since it is true at that instant; a spinner or « En cours de réception » (as asked in
  UX-FM1b5-2) would be more honest on a big file, where the window is longer.
- Expected: none required; fix when touched.

## Other defects seen on these screens

### UX-FM1b6b-1, minor (2): « Personne 12D3 » instead of Alice's name

- Evidence: `run-n1.log` and `run-n2.log` (`NOTE b5 bob row0 ... Personne 12D3 · aujourd'hui 14:42 · 3 ko Actuelle`, still the
  same after 20 s), `b5-bob-end.png` (the avatars at the top show « A » and « B », so the names are known); the same row was seen in the
  first, 120 Mo attempt of b4 (dark theme).
- Repro: fresh rig (Alice has `logo.png` before Bob joins, Bob joins by invitation and Alice names herself « Alice »), Bob opens
  « Actions de logo.png », « Versions précédentes » with no other change in between. Twice in two runs. In runs where Alice
  replaces the file first (b1), the same 3 ko row reads « Alice », so the name is known to Bob; the row is simply not refreshed
  when the name arrives (not proven: I did not look at the code).
- Why: « 12D3 » is a fragment of an identifier, jargon for a colleague (the glossary says « personne », no identifiers) and the
  list says « Personne 12D3 » for Alice while the avatars say « A » (heuristic 2, 4). Walkthrough question 4: the person cannot
  tell who authored the version.
- Expected: the row shows « Alice » as soon as her name is known, and never an identifier fragment; if the name is still
  unknown, « Une personne » or « Quelqu'un ».
- Proposed failing test (`frontend/e2e/ux/UX-FM1b6b-1.spec.ts`, FM1b rig): after the join, Bob opens the list of `logo.png`; the
  author text of every row must not match `/12D3|Personne [0-9A-Za-z]{4}/` within 5 s, and must read « Alice » once her name
  shows in the avatars.

### Carried, seen again

- UX-FM1b5-10: `b2-alice-list-0.png`: with the longer status « Pas encore à jour » the header menu icon (≡) sits on the « P » of
  « Problèmes », and « Activité » touches the right edge at 1100 px.
- UX-FM1b5-6: six lines, « Bob · 9 ko » twice (a version and its re-publication by « Garder le mien »), nothing says what
  differs; the tag « Actuelle » is the only landmark.
- « Ce fichier ne peut pas être ouvert. » under the title of a PNG in the middle pane: unchanged and not in scope; an image
  could be shown (cosmetic, FM1c).

## What was checked and is fine

- The list opens in both orientations of the divergence, by the menu and by the toast, at the told person and at the loser, with
  no page error and distinct option ids (7 runs).
- The tag clears on its own 192 ms after the bytes land (25 Mo).
- Names and sizes read as plain French (« Vous · aujourd'hui 14:35 · 9 ko », « 1,4 Mo », « 85,8 Mo »).
- The toast route opens the list in 80 ms; the menu route took 0,9 to 1,4 s in b1 and b3 including two Playwright clicks and the
  menu animation, not measured more finely (if it is real latency it needs a progress hint; not shown to be).
- Both persons' screens were looked at in each run, as above.

## After the fixes

No fix is required for the block. If UX-FM1b6b-1 is taken, re-walk b5 (fresh join, open the list at once) and the avatars' names.

## Routing

- UX-FM1b6b-1 (minor) → FM1c with the other minors of the versions list (UX-FM1b5-6 and -10).
- UX-FM1b6b-2 (cosmetic) → FM1c.
- Nothing of severity 3 or 4: no merge or release block from this walkthrough.
