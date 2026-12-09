# Walkthrough 2026-12-09, PQ1d2c4c: nearby row name and "no answer" reason

Scope: « Rejoindre à proximité » (Partager dialog). Real app: two `inkwell-server` instances with LAN on, Chromium, 1100x640, light (sharer)
and dark (asker); one fresh scratch profile pair per scenario (`scripts/scratch.sh --app`). The 120 s silence was played for real (no hook
exists). Captures: `gates/PQ1d2c4c/ux/`. Not covered: keyboard-only pass, axe, 200 % zoom (unchanged markup, nothing new to judge).

## Blocking defects (severity 3-4)

None.

## Scenarios

| Scenario | Verdict | Evidence |
|---|---|---|
| Find the sharer by name | Pass once a name is chosen: « Sans titre — Alice Martin », then « Demande envoyée à Alice Martin ». | `11-bob-row-sharer-named.png`, `12-bob-asking.png` |
| Sharer without a chosen name | Was a defect (UX-ASK-6, fixed). | `10-…`, `14-bob-row-name-cleared.png`, `50-bob-row-nameless-fixed.png` |
| Ask, sharer refuses | Pass: Bob reads the refusal in 37 ms, Alice reads « Demande de Bob refusée. » Wording stays generic (UX-ASK-8). | `20-bob-refused.png`, `21-alice-after-refusing.png` |
| Ask, sharer does nothing (120 s) | Pass: Bob keeps the four words for 120.4 s, then « Alice Martin n'a pas répondu. Demandez-lui de garder Inkwell ouvert et visible, puis demandez de nouveau. » (distinct from refusal); Alice reads « La demande de Bob a expiré ». | `41-bob-no-answer-120s.png`, `42-alice-after-expiry.png` |
| Sharer closes the window while asked | Pass: same « n'a pas répondu » text in 38 ms, the row is gone on the next search, a new ask after reopening works (new words). | `30-bob-sharer-closed-window.png`, `32-…` |
| Ask again after a refusal | Pass: Alice gets no new request (0 panels); Bob reads the refusal again. Feedback is identical to the first one (UX-ASK-9). | `22-bob-asks-again.png`, `23-alice-after-reask.png` |

Vocabulary: « personne », « Visible à proximité », « demander à rejoindre » match docs/glossary.md; no jargon. The row and its panel use the
same Adwaita list/row/alert pattern as the other panels. Contrast of the orange/amber alert text is fine in light and dark.

## Defects

- **UX-ASK-6, severity 2-3, [done].** The webview stores « Personne 12D3 » as the name on first start, and every device id starts alike, so a
  sharer who never chose a name was listed as « Sans titre — Personne 12D3 » (identical for every colleague); the machine fallback was only
  reached by clearing the field by hand. Repro: new profile, Partager, check « Visible à proximité », search from another instance.
  Expected: the machine name (`fedora.home`). Failing test then passing: `frontend/e2e/ux/UX-ASK-6.spec.ts`. Fix (small): the getter
  `workspace.chosenName` (empty while the name is the neutral one) in `frontend/src/workspace/workspace.svelte.ts`, used by
  `frontend/src/ui/ShareDialog.svelte`. `ask.spec.ts` (ASK-1 to ASK-5, UX1-3) passes with it.
- **UX-ASK-7, severity 2, open → PQ1d2c4d.** A name chosen while « Visible à proximité » is on is not
  sent: Bob still reads « fedora.home » after Alice renames (name is given to Go only when the window opens). Expected: the row follows the
  name, or the field says it applies at the next opening. Needs a Go call to update the name of an open window, outside this block's UI. Note: by the frozen §8.9.1 the name is taken at window opening, so changing it is a spec change for PQ1d2c4d.
- **UX-ASK-8, severity 2, open → PQ1d2c4d.** The refusal alert says « La personne n'a pas accepté… » while the silence names the person: with several
  rows nearby Bob cannot tell whom it concerns, and the two reasons read inconsistently. Expected: « Alice Martin n'a pas accepté votre
  demande… », same mechanism as `join.ask.no-answer` in `AskJoin.svelte`. Small, but the text is the refusal's, a separate string: proposed in
  the same follow-up block as UX-ASK-7.
- **UX-ASK-9, severity 1, open → PQ1d2c4d.** Asking again after a refusal shows the same text as the first time with no sign that the answer was
  remembered; the nearby list is also emptied by any refusal, so Bob must press « Chercher » again.
- **UX-ASK-10, severity 1, open → PQ1d2c4d (sharer side, not this block).** After a refusal or an expiry the « Demandes pour rejoindre » panel shows an empty
  bordered row above the message (`21-…`, `42-…`), and « personne n'a répondu à temps » reads oddly when « personne » is also the UI's word for
  a human. Also: no countdown or progress while Bob waits 120 s.
