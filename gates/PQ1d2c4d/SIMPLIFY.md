# PQ1d2c4d: /simplify (2026-12-11)

Scope: the whole block diff (Go host and binding, the coded refusal, AskJoin, JoinRequests, ShareDialog, the field CSS,
`ASK_TIMEOUT_MS`, the tests, e2e specs and mutant catalogues). Four reviewers (Sonnet: reuse, simplification,
efficiency, altitude); triage and fixes by the integrator (Opus). Frozen: test titles, mutant ids, withMutant anchors.

## Applied

| # | Finding | Change |
|---|---|---|
| 1 | Reuse: the clock « HH:MM » was a fifth copy of `toLocaleTimeString(uiLocale(), {hour, minute})`, building a new `Intl.DateTimeFormat` per call | `clockTime` in `frontend/src/i18n/intl.ts`, on the cached `dateTimeFormat` (rule I-10); used by AskJoin (imported as `clock`, the name the D4 anchor holds) and by ShareDialog's « Visible jusqu'à ». The three older copies outside the diff (PeopleDialog, AccessBanner, PresenterView) → COH1 |
| 2 | Reuse / efficiency: `Host.Rename` repeated the window test that `visibleName` documents as « the one place », and cleaned the name under the lock | `openLocked()` is the one test of the window, used by `visibleName` and `Rename`; `Rename` cleans before locking. `visibleName`'s comment said « the name taken at its opening », false since this block: fixed. Mutants G1-G4 re-anchored on the new code (`if h.openLocked() {…h.name = clean`, `clean := identity.CleanName(name)`), each still killed (criterion rerun) |

## Set aside

| # | Finding | Why |
|---|---|---|
| 3 | Simplification: replace `now` + the timer effect by one `setTimeout` per hold that deletes it | Same size: a timer per hold needs its own map for cleanup on destroy; the effect keeps one timer whatever the number of holds |
| 4 | Simplification: `stop()` as a code → key table | The D1 anchor `t("join.ask.declined", { name: shown })` must stay written out; a table holding bare keys breaks it |
| 5 | Simplification: `send()`'s `if (verifyError) return` repeats `disabled` | Not redundant: Enter in the field reaches `send()` with the button disabled |
| 6 | Efficiency: call `SetVisibleName` only while the window is shown open | The plan's rule is « the webview gives every change, Go decides »: the webview's idea of the window can be stale (it ends by itself in Go); one IPC per committed name change (on `change`, not per keystroke) |
| 7 | Altitude: keep the asked-row holds in the workspace (lost when the dialog is reopened) or have Go return `askAgainAt` | Losing a hold is harmless: a request before the host forgets is answered from its memory, bytes identical to the first answer (§8.2.2); a Go field is a wire/API change for a severity-1 defect (plan, UX-ASK-9) |
| 8 | Altitude: `ASK_TIMEOUT_MS` hand-copied from Go | As the other spec constants of `@inkwell/protocol` (`MAX_DOC`…): the spec is the source, P1t pins the value; a generated limits file → COH1 |
| 9 | Altitude: `errNoWelcome`, `errNoRestart`, `errNoProject` still uncoded | Already filed by step 1 as a coherence block (PROGRESS, rule L-9) |
| 10 | Altitude: `.boxed > *:has(> .field)` changes every boxed row with a field | Intended: the cause (a non-wrapping flex row with `min-width: auto`) is shared, so is the fix; UX-VER-3 checks the dialog at 360 px |
| 11 | Altitude: `JoinRequests` hides the empty list in the component, not in the store | The card stays meaningful (its outcomes live region); R1e checks no empty row is rendered |
| 12 | Reuse / efficiency: the e2e « search until a row shows » loop is in six places; UX-VER-3 has its own two-instance fixture | Test-helper refactor across files the block does not own (UX-VER-1, UX-ASK-6, ask.spec.ts ancestors); → E2E3 |
| 13 | Tests: fake-timer scaffold repeated in J12r/J13w, `settle` loops, S10n's pairs | Readability only; each test still names its rule and is killed by its mutant |
