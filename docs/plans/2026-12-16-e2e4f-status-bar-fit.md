# E2E4f — the status bar fits its room, says its count, and tells its gestures

Tier: standard. Gate: `gates/E2E4f.toml`. Source: the E2E4d walkthrough, `docs/ux/walkthrough-2026-12-16-e2e4d.md`
(UX-E2E4d-1, -2, -4, -5). Spec: `docs/design/spec.md` §4.17 (ST-1 to ST-4, screen reader).

## 1. Defects and causes

- **UX-E2E4d-1** (the squeezed bar overlaps itself and is cut below 400 px). `.bot` is a nowrap flex row whose items
  may shrink below their text. Only two narrow rules exist: `data-narrow="text"` (the counter's icon form) and
  `data-narrow="hide"`, which applies at a fixed 640 px container width. Nothing hides the caret, words, zoom,
  encoding and language when the room runs out. Their texts are drawn over one another (6 px at 336 px, all three at
  256 px) and outside the bar below 200 px.
- **UX-E2E4d-2** (the count is not announced). §4.17 asks for an announcement in a polite region when the count goes
  from 0 to n or from n to 0. `Problems.svelte` has no live region, and the announcement was never written.
- **UX-E2E4d-4** (a click with no problem is silent, and the hint is inexact). There is one hint text,
  « Problème suivant : F8 ou clic. Liste des problèmes : Maj+clic. ». It offers a next problem when there is none and
  leaves out the right click, which also opens the list.
- **UX-E2E4d-5** (the space after « ⊗ 1 »): no change. ST-4 keeps the counter's width across its states, and the spec
  accepts that cost. Adwaita flat buttons have no fill at rest, so a resting pill would be a new pattern
  (`docs/autonomous-decisions.md`).

## 2. Design

**Priority+ fitting** (the « priority+ » pattern; [CSS-Tricks, The Priority+ Navigation
Pattern](https://css-tricks.com/the-priority-navigation-pattern/);
[priority-overflow](https://github.com/ling1726/priority-overflow)). CSS alone cannot hide by priority yet: the
`layout-priority` / `overflow: discard` proposal is still a draft, w3c/csswg-drafts, December 2025. Container queries
hide at fixed widths only, which the variable texts of the caret and words defeat.

- **The order.** One pure function, `fitStatus` in `ui/command/status.svelte.ts`, decides which items the bar hides.
  The input is the present items in **drop order**: groups `extensions`, `type`, `file`, `preview`, `caret` and
  `presence`, each group from its end (the words go before the position). §4.17 puts the language, encoding and zoom
  under ⋯. ST-3 keeps only problems, « Non enregistré » and ⋯ in a very narrow window, so presence goes last.
- **What never hides.** Problems, « Non enregistré » and ⋯ are never in the order. They never hide, whatever the
  width.
- **Where the hidden go.** An extension item the fit drops goes to ⋯, which already lists the extension items, each
  with a command. A built-in item the fit drops is hidden, and its slot carries `data-fit="hidden"`. It is not listed
  under ⋯: its row would be a dead label, since the built-ins have no command → UX1, with the rest of §4.17's ⋯
  contents.
- **The widths.** The function takes each item's width from its last visible layout, the deficit (how far the content
  goes past the bar) and the slack (the spacer's width). It hides from the front of the order until the deficit is
  covered. It shows hidden items again from the back while their width plus a margin of 8 px fits in the slack.
- **Stability.** Applied to its own result with the widths that result produces, the function returns the same set,
  so a hidden item's stale width cannot make it come and go. The margin and this property are both tested. The
  cache updates at every visible measure, including a re-show that overflows, so an item that grew while hidden
  comes back at most once before it settles.
- **Only what is drawn makes room.** An item another rule already hides (the narrow form at 640 px) or with an
  empty slot is not offered to the fit: counting its old width took the deficit for covered after a jump of the width
  (UX-E2E4f-2, found by the walkthrough).
- **Measuring.** `StatusBar.svelte` measures with one `ResizeObserver` on the bar and on each item's element. The
  slot wrapper (`display: contents`) has no box, so it observes the slot's first element child. The fit reruns when a
  size changes: on resize, or when the caret or the word count changes width. Items never shrink
  (`flex-shrink: 0`), so overflow reads as a deficit instead of an overlap.

**The count spoken.** A visually hidden `aria-live="polite"` region (`data-testid="problems-speech"`) sits in
`Problems.svelte`, outside the `{#if}` that shows the button. It is always rendered, because a region must exist
before its text changes (WCAG 4.1.3, technique ARIA22,
[w3.org](https://www.w3.org/WAI/WCAG21/Understanding/status-messages)). It takes a text only when the count crosses 0:
« 1 erreur », or « Aucun problème ». A pure `counterSpeech(before, after, name)` decides it. `before` is `undefined` at the first read, and on a remount (another file opened): nothing is spoken then. Typing that keeps the
count non-zero says nothing. The region is emptied before it takes the same text again (clean → error → clean → error), so the second « 1
erreur » is spoken too. The app's notice toasts are not used: they are visible, and §4.17 asks for speech only.

**The hint.** `counterHint(count)` picks the text. With no problem it is « Aucun problème. Liste des problèmes :
Maj+clic ou clic droit. ». Otherwise it is « Problème suivant : F8 ou clic. Liste des problèmes : Maj+clic ou clic
droit. ». The same goes for English. The button's `aria-label` drops « Problème suivant » when there is no problem.

## 3. Tests (the gate's criteria)

| Id | Layer | Proves |
|---|---|---|
| E2E4f-1u | Vitest `ui/command/status.fit.test.ts` | the drop order; exactly enough dropped to cover the deficit; shown again from the back while width + 8 px fits the slack; the kept ones never dropped; a fixed point (fitting its own result changes nothing) |
| E2E4f-2u | Vitest `ext/typst/native/status/counter.test.ts` | spoken at 0→n and n→0 only, never at n→m or at a first read (`undefined`) |
| E2E4f-3u | same file | the hint and the label with and without problems |
| E2E4f-1 | e2e `e2e/ux/e2e4f.spec.ts` | at 900 px with « Problèmes » open, and at 600, 400 and 360 px: no two status texts overlap, every text inside the bar and the window, the counter visible, and on each side the items marked `data-fit="hidden"` are a prefix of the drop order among the present ones (drawn, or hidden by the fit); back at 1200 px, no item is hidden |
| E2E4f-2 | same file | the counter's own region (`problems-speech`) reads /1 erreur/ at clean → error, says nothing at 1 → 2 errors and is left empty, keeping no stale count (the counter reads `data-errors="2"` first; UX-E2E4f-7), and reads /Aucun problème/ at errors → clean |
| E2E4f-3 | same file | the button's `title` and `aria-label`: no « Problème suivant » and « clic droit » in the title when clean; both with an error |

The existing UX-L3-2, UX-L3-7 and E2E4d-E1 (`e2e/ux/l3.spec.ts`) still pass. `statusOverlaps` moves from `l3.spec.ts`
into `e2e/helpers.ts` and is shared. It now checks every text box against the bar's edges and the window's width, not just the last one. The code mutants must be killed by E2E4f-1u, 2u and 3u: `order` (the drop order reversed), `short` (one item fewer
dropped than the deficit needs), `noreshow` (a hidden item never comes back), `chatty` (speech at every change),
`samehint` (the hint ignores the count).

E2E4f-1 runs in the app's default saving mode (autosave), so « Non enregistré » is absent. The Ctrl+S mode at 360 px
(counter, « Non enregistré » and ⋯ in 96 px) is not measured here → UX1, with the file column that keeps its 264 px.
