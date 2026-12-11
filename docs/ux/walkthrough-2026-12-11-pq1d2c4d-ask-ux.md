# UX walkthrough, block PQ1d2c4d (nearby join), 2026-12-11

Scope: the eight defects of `docs/plans/2026-12-10-pq1d2c4d-ask-ux.md`, on the uncommitted worktree
`/home/mathieu/GolandProjects/inkwell-PQ1d2c4d` (binary rebuilt by `mise run e2e:build` at 19:41, after the last source edit).
Method: real `bin/inkwell-server` instances (Alice, Bob, and a third device, Carol, for "other rows"), `INKWELL_LAN=1`, profiles
from `scripts/scratch.sh --app` (on disk), driven by Playwright/Chromium, every screenshot looked at. Alice in light
theme at 1100 px, Bob in dark theme (1100 px, and 360 px for UX-VER-3). Captures: `gates/PQ1d2c4d/ux/`.

## Verdict

No severity 3 or 4 defect: nothing blocks the merge. Seven of the eight defects are fixed as decided and walked clean.
UX-VER-4 could not be walked end to end in the real app (see below): it stays open on the UI side until a person-level
repro exists. Five severity-1 remarks.

| Defect | Verdict | Evidence |
|---|---|---|
| UX-ASK-7 rename while visible | Fixed | 10, 11, 12 |
| UX-ASK-8 refusal text | Fixed | 43 |
| UX-ASK-9 rows stay, disabled with time | Fixed | 40, 43, 45, 46, 70, 71 |
| UX-ASK-10 until-time, no empty row | Fixed | 30, 41, 42 |
| UX-VER-1 wrong words | Fixed | 21, 22 |
| UX-VER-3 360 px | Fixed | 60 to 66 |
| UX-VER-4 restart-pending text | Not walkable in the UI (Go test green) | 50, 51 |
| UX-VER-5 Send disabled after mismatch | Fixed | 22 |

## Steps and verdicts

**UX-ASK-7.** Alice (named « Alice ») ticks « Visible à proximité »: « Visible jusqu'à 19:52 » (01). Bob searches: row
« Sans titre — Alice ». Alice renames to « Alice Martin »: the time stays « 19:52 ». Bob searches again: « Sans titre — Alice
Martin » (11). Alice clears the name: the time still stays 19:52 and Bob's next search shows « Sans titre — fedora.home »
(the machine, rule of UX-ASK-6), never « Alice » (12). Walkthrough answers: yes to the four questions.

**UX-ASK-8.** Alice presses « Refuser » (42: her card reads « Demande de Bob refusée. »). Bob reads « Alice n'a pas accepté
votre demande. Vérifiez avec Alice, puis demandez de nouveau dans quelques minutes. » (43). Plain French, names the person,
gives the next step.

**UX-ASK-9.** After the refusal Bob's rows stay listed: « Sans titre — Alice », « Nouvelle demande possible à 19:47 »,
disabled button; « Sans titre — Carol » enabled (43). Carol's row opens its own verification (« Vérifiez que c'est
l'appareil de Carol »). The hint survives a new « Chercher » (45). Same for a silence (70: « Alice n'a pas répondu… »). With no
action from Bob, the row re-enables by itself at the announced time (71, checked at 19:57). The time is correct: read time + 2 min.

**UX-ASK-10.** While Bob waits: « Sans réponse, la demande s'arrêtera vers 19:47. » sent at 19:45 (41); the other row is
disabled during the wait. Alice's card after answering holds one line, « Demande de Bob refusée. », with no empty bordered row
(42).

**UX-VER-1 and UX-VER-5.** Wrong words (« apple river stone cloud ») sent: « Lu : apple river stone cloud » then « Ces mots ne
correspondent pas à l'appareil qui apparaît sous le nom Alice. Rien n'a été envoyé. Relisez-les avec Alice : s'ils sont
justes, cet appareil n'est pas le sien. » (22, orange text, entry kept and focused). Alice's screen showed no request (join-requests
absent), so « rien n'a été envoyé » is true. « Envoyer la demande » is disabled (greyed in 22); one more character
re-enables it, and the correct words then go through.

**UX-VER-3.** At 360 px (dialog 326 px wide), in the share, verify, mismatch, waiting, request and declined states: the
dialog never scrolls sideways (`scrollWidth` = `clientWidth` = 326, document 360) and no element crosses the dialog edge.
Fields wrap under their label (61, 62, 63). Alice's three buttons wrap onto two lines (65), readable.

**UX-VER-4.** Not walkable by a person. In server mode the page leaves for `restart.html` at once and the new process answers
within about three seconds; the Go side holds the change only in between. A second window opened on the same instance is
« stopped » by the app (store.openElsewhere), so an Ask from it reads « erreur interne » next to the correct alert « Inkwell est
ouvert dans une autre fenêtre… » (see UX-VER-4b): this is not the held case and does not prove it. What was run:
`go test ./internal/app -run 'TestRequestsRefusedOnceJoinHeld|PQ1d2c4d'` passes (code `restart-pending` on `errLeaving`);
`error.restart-pending` exists in fr and en. Not checked on screen: the text « Un changement de document attend le redémarrage… »
as a person would see it. Suggest a desktop (Wails) check where the restart is slower, or an e2e that holds the restart.

## Defects and remarks (all severity 1, report only)

- **UX-ASK-11 (1), elision.** « Vérifiez que c'est l'appareil de Alice » (22, 44) should be « d'Alice » for a name that starts
  with a vowel; « de Bob », « de Carol » read right. Repro: Bob asks a host named Alice. Expected: elision, or a form that avoids it.
- **UX-ASK-12 (1), the waiting card splits its sentence.** « Demande envoyée à Alice. Lisez-lui ces quatre mots : » is followed
  by the line « Sans réponse, la demande s'arrêtera vers HH:MM. », and only then by the words (30, 41); the colon points at
  an unrelated line. Expected: the stop time after the words, or in the first sentence.
- **UX-ASK-13 (1), a silence costs two waits.** Alice does not answer: Bob waits 2 min for the end of the request, then 2 min
  more (« Nouvelle demande possible à 19:57 », sent 19:53, 70). Accepted in the plan (cost note of UX-ASK-9); a person may still
  find 4 minutes long. Expected: confirm with the owner; no change needed for this block.
- **UX-VER-3b (1), field narrower than its row at 360 px.** The verify field keeps 220 px under its label, leaving unused
  width (62, 63); long English words could scroll. Expected: full width when wrapped.
- **UX-VER-4b (1), stopped second window.** An Ask from a window that the app stopped shows « erreur interne » beside the right
  alert about the other window. Pre-existing, outside this block's changes; expected: the same actionable text as the alert.
- Layout: when a request is pending, « Personnes à proximité » jumps above « Votre nom » (30 vs 22). Pre-existing, cosmetic.

## Not done

Keyboard-only pass, axe, 200 % zoom and forced-colors were not run for these screens (no change of structure beyond the rows
seen). Light theme of Bob and dark of Alice were not compared; Alice at 360 px was light, Bob dark, both fine.

No failing e2e test was written: no severity 3 or 4 defect.

## Triage (integrator, 2026-12-11)

- UX-ASK-12: fixed in this block (the stop time now follows the words; `ask.until` keeps its D4 anchor).
- UX-ASK-11 (the text `join.verify.title` is pinned by the frozen gates PQ1d2c6 and PQ1d2c4d), UX-ASK-13 (a question for
  the owner), UX-VER-3b, UX-VER-4b and the layout jump → PQ1d2c4e.
- UX-VER-4 on screen (the held restart is too fast in server mode): proven by `TestHeldChangeRefusalIsCoded`; seen in the
  desktop app at the R14 session → R1.
