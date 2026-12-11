# PQ1d2c4d — named tests, mutants and texts (step 1 draft, 2026-12-10)

Plan: `docs/plans/2026-12-10-pq1d2c4d-ask-ux.md`. Gate: `gates/PQ1d2c4d.toml`. Each test names the rule it proves and
the defect it closes. « Ancestor » = an existing test the gate keeps running.

## 1. Go (fake clock, in-memory lobby unless said)

| Id | Test | Package | Proves | Defect |
|---|---|---|---|---|
| T1 | `TestHelloFollowsRename` | `internal/invite` | §8.9.1 (N2, N3): `SetVisible(true, "Marc")`, clock +3 min, `Rename("Léa")`: the next Hello says `Léa`, `VisibleUntil()` is the value it had before the rename (same instant); `Rename("")`: the next Hello's name is empty; `Rename("  ‮Zoé\x07 ")`: `Zoé` (cleaned as at opening); a Hello read before the rename said `Marc` | UX-ASK-7 |
| T2 | `TestRenameOpensNothing` | `internal/invite` | §8.9.1, §8.9.6 (N1, N4): window closed (never opened, then closed by the person, then ended by the clock past 10 min): `Rename("Léa")` leaves `Visible()` false and `VisibleUntil()` unchanged, Hello is refused; the next `SetVisible(true, "Léa")` serves `Léa` | UX-ASK-7 |
| T3 | `TestSetVisibleNameThroughSession` | `internal/app` | the binding: `Session.SetVisibleName(name)` while visible reaches the host's Hello (the runtime's own host), the window's end unchanged; while closed it opens nothing (`Session.Visible()` false) and returns nil; without a project it returns `errNoProject` | UX-ASK-7 |
| T4 | `TestNearbyFollowsRename` | `internal/app` (two runtimes over mDNS, a skip fails) | the chain: host visible as `Marc`, joiner `Nearby()` row says `Marc`; host `Session.SetVisibleName("Léa")`; joiner `Nearby()` row says `Léa`; host `VisibleUntil()` unchanged | UX-ASK-7 |
| T5 | `TestHeldChangeRefusalIsCoded` | `internal/app` | rule L-9 at the root of UX-VER-4: while a Welcome is held (and, second case, once a take-over is requested), `Join`, `TakeOver`, `Invite`, `InviteDevice` and `Ask` each return an error whose `i18n` code is `restart-pending` (and `errors.Is(err, errLeaving)` still holds) | UX-VER-4 |

Ancestors: `TestHelloCarriesNameGivenAtOpening`, `TestHelloOnlyWhileVisible`, `TestJoinerShowsNameOrMachine`,
`TestDeclineMemoryOnlyInWindow` (`internal/invite`); `TestAskOutcomeCodes`, `TestRequestsRefusedOnceJoinHeld`,
`TestNearbyShowsChosenName`, `TestLanAskAndAnswer` (`internal/app`).

API the code step adds (the tests use it): `(*invite.Host).Rename(name string)` (cleans with `identity.CleanName`,
changes the name served only while the window is open, never touches the window's end); `(*app.Session)
.SetVisibleName(name string) error` (Wails binding); `errLeaving` carries the code `restart-pending`
(`i18n.CodeRestartPending`, generated from `error.restart-pending`).

## 2. Webview (Vitest)

| Id | Title (exact) | File | Proves | Defect |
|---|---|---|---|---|
| J5d | `J5d shows the refusal text for ask-declined and the no-answer text for ask-no-answer` (ancestor title, body rewritten) | `src/ui/askJoin.test.ts` | the refusal of a row with a name reads `join.ask.declined` with it (« Marc n'a pas accepté votre demande… »), the machine when the name is empty, `error.ask-declined` when both are empty; the no-answer cases unchanged | UX-ASK-8 |
| J10v | `J10v keeps Send disabled after words-differ until the entry changes` | `src/ui/askJoin.test.ts` | after `ask-words-differ`, « Envoyer la demande » is disabled; one keystroke in the field enables it again (when the entry reads as four words) | UX-VER-5 |
| J12r | `J12r keeps the rows after a refusal or no answer and holds the asked row until the host has forgotten it` | `src/ui/askJoin.test.ts` | fake timers: after `ask-declined` (then, second case, `ask-no-answer`) the nearby rows stay listed under the alert; the asked row's button is disabled with « Nouvelle demande possible à HH:MM » (read time + `ASK_TIMEOUT_MS`), the other rows stay enabled; 1 ms before that time still disabled, at it enabled and the note gone; after `ask-busy` no row waits | UX-ASK-9 |
| J13w | `J13w tells when the request stops without an answer` | `src/ui/askJoin.test.ts` | fake timers: while asking, the card shows `join.ask.until` with the time of the send + `ASK_TIMEOUT_MS` (HH:MM), static (no ticking text in a live region) | UX-ASK-10 |
| R1e | `R1e leaves no empty row once the last request has its outcome` | `src/ui/joinRequests.test.ts` | after a refusal and after an expiry, every direct child of the « Demandes pour rejoindre » card has text: no empty list row | UX-ASK-10 |
| S10n | `S10n gives every change of the chosen name to Go at once` | any `src/ui/*.test.ts` | changing the name field calls `Session.SetVisibleName` with `workspace.chosenName` (the neutral « Personne 12D3 » gives `""`), whether the window is open or not (Go decides) | UX-ASK-7 |
| P1t | `ASK_TIMEOUT_MS is T_ask of §8.2.2` | `packages/protocol/*.test.ts` | `ASK_TIMEOUT_MS === 120_000` (the spec's `T_ask`; Go's `invite.AskTimeout` is the same value) | UX-ASK-9, -10 |

Ancestors, by exact title: J6v, J7v, J8v, J2n, J3n (askJoin), `ASK-UX5 …`, `ASK-UX6 …` (joinRequests, their expected
text becomes the new `share.request.expired`), `ASK-UX9 …`, S9w (shareDialogFeedback), the catalogue tests (`src/i18n`).

Pins the code step keeps (existing withMutant anchors of frozen gates; each must stay found exactly once):
`return person.name || person.machine;` (PQ1d2c4c U1, U2), `t("join.ask.no-answer", { name: shown })` (PQ1d2c4c U3),
`// The words are wrong, not the connection: back to the field, the entry kept, nothing was sent.` (PQ1d2c6 U2),
`<p data-el="ask.read"` (PQ1d2c6 U3). PQ1d2c6's U1 (J6v) is **re-anchored**, not dropped: UX-VER-5 turns
`disabled={!reading.ok}` into `disabled={!reading.ok || verifyError !== ""}`; J6v's U1 becomes anchor
`disabled={!reading.ok || verifyError !== ""}`, replacement `disabled={verifyError !== ""}` (Send enabled on an
illegible entry: the same broken rule). PQ1d2c6's `ts-mutants` checks the tag and `.rejects.toThrow(`, both kept.

## 3. Mutants

Go, `internal/invite/pq1d2c4d.mutants.toml` (format of `pq1d2c6.mutants.toml`; anchors written on the final code,
reviewed by Opus before the gate runs; ids exactly G1-G6). Each is killed by **every** test named for it.

| Id | Mutation | Model twin | Killed by |
|---|---|---|---|
| G1 | `Rename` changes nothing while visible (the rule before this block) | MN1 | T1, T4 |
| G2 | `Rename` restarts the window (`h.visible = now + VisibleFor`) | MN2 | T1 |
| G3 | `Rename` while closed opens the window | MN3 | T2 |
| G4 | `Rename` stores the name uncleaned | — | T1 |
| G5 | `Session.SetVisibleName` returns nil without calling `Rename` | — | T3 |
| G6 | `errLeaving` uncoded again (`errors.New`) | — | T5 |

Webview, `withMutant` cases (`frontend/src/mutant.ts`) inside the named test, which must fail on its mutant
(`.rejects.toThrow(`): D1 (J5d, `ui/AskJoin.svelte`): the refusal reads `error.ask-declined` whatever the name; D2
(J12r, `ui/AskJoin.svelte`): the rows are hidden after a stop; D3 (J12r, `ui/AskJoin.svelte`): no wait, the asked row
enabled at once; D4 (J13w, `ui/AskJoin.svelte`): no deadline line; D5 (J10v, `ui/AskJoin.svelte`): Send enabled after
words-differ; D6 (R1e, `ui/JoinRequests.svelte`): the list is rendered with no waiting request; D7 (S10n, the file that
calls `Session.SetVisibleName`): the change is not given to Go. Model mutants MN1-MN5: README « AskName ».

## 4. Texts (fr, en), exact

| Key | fr | en | Status |
|---|---|---|---|
| `join.verify.differ` | Ces mots ne correspondent pas à l'appareil qui apparaît sous le nom {$name}. Rien n'a été envoyé. Relisez-les avec {$name} : s'ils sont justes, cet appareil n'est pas le sien. | These words do not match the device listed as {$name}. Nothing was sent. Read them again with {$name}: if they are right, this device is not theirs. | supersedes PQ1d2c6 |
| `error.ask-words-differ` | Ces mots ne correspondent pas à l'appareil trouvé. Rien n'a été envoyé. | These words do not match the device found. Nothing was sent. | supersedes PQ1d2c6 |
| `join.ask.declined` | {$name} n'a pas accepté votre demande. Vérifiez avec {$name}, puis demandez de nouveau dans quelques minutes. | {$name} did not accept your request. Check with {$name}, then ask again in a few minutes. | new |
| `join.ask.until` | Sans réponse, la demande s'arrêtera vers {$time}. | Without an answer, the request stops at about {$time}. | new |
| `share.nearby.again` | Nouvelle demande possible à {$time} | You can ask again at {$time} | new |
| `share.request.expired` | La demande de {$name} a expiré sans réponse. | {$name}'s request expired without an answer. | changed (pinned by no gate) |
| `error.restart-pending` | Un changement de document attend le redémarrage d'Inkwell : rien d'autre ne peut changer d'ici là. Redémarrez ou annulez ce changement, puis recommencez. | A change of document is waiting for Inkwell to restart: nothing else can change until then. Restart or cancel that change, then try again. | new (code `restart-pending`) |

Unchanged on purpose (pinned by PQ1d2c4c, PQ1d2c4br): `error.ask-declined` (the fallback when neither name nor
machine is known), `join.ask.no-answer`, `error.ask-no-answer`, `share.nearby.item`, `join.ask.sent`. Times are
`HH:MM` in the interface's locale, as « Visible jusqu'à {$time} » (`toLocaleTimeString(uiLocale(), {hour, minute})`).

Why these words (sources in the plan): the mismatch names the device by what the row showed and blames nobody (a
typo and a look-alike read the same, NN/g « don't blame the user »; Element's « The numbers don't match »), keeps the
entry (NN/g « preserve user input »), and says the next step; a deadline is a static clock time with « vers » / « at
about » (GNOME HIG progress bars: « About 3 minutes left »; no per-second text in a live region); the expiry drops
« personne n'a répondu », where « personne » is the interface's word for a human (glossary).

## 5. Two-instance walkthrough (Playwright, WebKit in the pinned image)

| Id | Test | Proves |
|---|---|---|
| ASK-2 | strengthened | Bob's alert names Alice (« Alice n'a pas accepté votre demande »), never « n'a pas répondu »; the rows stay listed and Alice's row is disabled with « Nouvelle demande possible à »; nobody admitted |
| ASK-7 | rewritten text | Bob's words-differ reads « Ces mots ne correspondent pas à l'appareil qui apparaît sous le nom Alice », his entry kept, « Envoyer la demande » disabled; Alice shows no request |
| ASK-8 | new | Alice visible as « Alice »; Bob's row reads « … — Alice »; Alice renames to « Alice Martin » without touching « Visible à proximité »; Bob searches again: « … — Alice Martin »; Alice's « Visible jusqu'à » unchanged |
| UX-VER-1 | `fixme` removed | the mismatch names the person (machine name), no « joint » |
| UX-VER-3 | new (`e2e/ux/UX-VER-3.spec.ts`) | at 360×640, in the verify step and in the join card, no element of the dialog extends past its content box (`scrollWidth <= clientWidth`) and every `.field` is at least 160 px wide |

Ancestors run with them (the set of PQ1d2c6's superseded `e2e`): ASK-1, ASK-4, ASK-5, ASK-6.
