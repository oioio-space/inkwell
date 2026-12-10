# Walkthrough 2026-12-10, PQ1d2c6: the four words typed before asking to join

Scope: « Rejoindre à proximité » in the Partager dialog, both ways: the joiner types the sharer's four words before the request
leaves, the sharer reads their own four words in « Visible à proximité », the sharer compares the joiner's words on admission.
Real app: three `inkwell-server` instances (LAN on), Chromium 1100x640, light (Alice, sharer) and dark (Bob, joiner), Carole as a
second joiner who is also visible; fresh profiles on disk (`scripts/scratch.sh --app`, `heavy.sh`). The interface was discovered
from the screen first; the plan was read afterwards. Captures: `gates/PQ1d2c6/ux/`. Words are English (decision W105), so
every sample reads « world drastic shaft bring ». Not covered: axe, 200 % zoom, forced-colors (no new markup pattern beyond the
shared `WordList`; `role="alert"`, `aria-live="polite"` and `aria-invalid` are present in the DOM).

## Blocking defects (severity 3-4)

None.

## Scenarios

| Scenario | Verdict | Evidence |
|---|---|---|
| Sharer makes themself visible, finds the words | Pass. « Vos quatre mots / Lisez-les à la personne qui demande à rejoindre. » with a numbered list sits right under the checkbox, with « Visible jusqu'à 20:19 ». | `03-…`, `04-alice-named-visible.png` |
| Joiner picks the sharer | Pass. The panel says where (« sur son écran, sous « Visible à proximité » »), why (« Vérifiez que c'est l'appareil de … ») and what (« tapez-les ici »); the field takes focus; « Envoyer la demande » is greyed while empty. | `11-bob-picked-sharer.png` |
| Correct entry | Pass. « Lu : world drastic shaft bring » appears while typing, Enter or the button sends, the joiner then reads their own four words and « Cette personne vous acceptera si elle voit les mêmes mots », the sharer gets the request with the joiner's words and Refuser / Lecture seule / Accepter. | `50-…`, `51-alice-sees-request.png` |
| Capitals and extra spaces | Pass. « WORLD  Drastic   shaft BRING » reads « world drastic shaft bring », button enabled, request accepted by the sharer's check. | `14-bob-caps-spaces.png`, `61-…` |
| Typo in a word | Pass with a note (UX-VER-2). Enter or leaving the field says « « bryng » n'est pas un des mots d'Inkwell. Vérifiez l'orthographe avec … », in amber, actionable. | `12-…`, `13-bob-typo-enter.png`, `84-…` |
| Another device's words | Works, wording is a defect (UX-VER-1). Nothing is sent, the sharer sees nothing, editing a letter clears the message. | `30-…`, `31-bob-wrong-words-sent.png`, `81-alice2-wrong-words-fresh.png` |
| Partial entry | Pass. Greyed button; Enter says « Tapez les quatre mots : 2 sur 4 lus. ». | `40-…`, `41-bob-partial-enter.png` |
| Second joiner waits while the first is admitted | Pass. Alice sees both requests stacked, each with the joiner's own words; after « Accepter », Bob gets « Rejoindre « Sans titre » ? » and Alice « Personne 12D3 a rejoint le document. » while Carole's screen is unchanged and still waiting (no false refusal). | `62-…`, `70-…`, `71-…`, `72-…` |
| Keyboard | Pass. Row button, field (auto-focused), Enter, Escape (closes the whole dialog, as everywhere else). Focus ring visible. | `82-…`, `83-…` |
| Small screens | See UX-VER-3. 1366x768: fully visible. | `90-narrow-360-verify-differ.png`, `91-1366x768-verify-differ.png` |

Vocabulary: « personne », « Visible à proximité », « quatre mots » are the glossary's; no « pair ». « appareil » appears in the title
and the mismatch (the glossary has it for the device being checked). Same Adwaita row, list, amber alert and button pattern as
the other panels, in light and dark.
Time to feedback: reading line instant; mismatch 340 ms; request sent to « Demande envoyée » about 500 ms.

## Defects

- **UX-VER-1, severity 2, open (frozen text).** The mismatch reads « Ce ne sont pas les mots de l'appareil joint. Rien n'a été → PQ1d2c4d
  envoyé. Vérifiez les mots avec fedora.home ; s'ils sont justes, ce n'est pas l'appareil de fedora.home. » « L'appareil joint »
  names nobody and « joint » is no word the person uses; the first sentence reads like a verdict on the person's typing, then the
  second sentence says it may be another device. Screenshot `31-bob-wrong-words-sent.png`. Repro: Alice visible, Bob picks her row,
  types any four list words that are not hers, Enter then the button. Expected: the first sentence names the person (« Ces mots ne
  sont pas ceux de fedora.home. »), nothing blames the person, same actions after. Failing test:
  `frontend/e2e/ux/UX-VER-1.spec.ts` (fails on `not.toContainText("joint")`). Not fixed: the string `join.verify.differ` and
  `error.ask-words-differ` (fr and en) is pinned by the frozen gate (`i18n-strings`, `ask.spec.ts` ASK-7), `askJoin.test.ts`; the
  change needs the owner's approval as a gate erratum.
- **UX-VER-2, severity 1, accepted by design.** While the fourth word has a typo, « Lu : world drastic shaft » silently shortens
  and the button stays grey; the reason appears when the field is left or Enter is pressed (unit test « nothing is told while
  typing »). A real mouse click on the greyed button does leave the field and shows it. Nothing to do now.
- **UX-VER-3, severity 1, inherited.** At 360 px the field of the new panel ends 11 px past its card (and the existing « Collez → PQ1d2c4d
  l'invitation » field further), the dialog scrolls sideways by 17 px. Same layout as the existing rows.
- **UX-VER-4, severity 1, not reproduced with one window.** « erreur interne » (raw, not actionable) when a second page of a profile → PQ1d2c4d
  that has an admitted request waiting for « Redémarrer et ouvrir » asks again; reached only by two pages on one profile
  (`80-…`). After « Annuler » on the restart question the same ask reaches the mismatch text.
- **UX-VER-5, severity 1.** After the mismatch, « Envoyer la demande » stays blue and enabled although « Rien n'a été envoyé »; the → PQ1d2c4d
  next press repeats the same message. Not a block.
- Seen and already filed: the row and the panel name the sharer by machine (« fedora.home ») when the name was typed after the
  window opened (UX-ASK-7, → PQ1d2c4d); the joiner's default « Personne 12D3 » appears on the sharer's request panel.

## Left open

UX-VER-1, UX-VER-3, UX-VER-4, UX-VER-5 → PQ1d2c4d (its gate supersedes the frozen text). R14 session with the user in front of the application still due.
