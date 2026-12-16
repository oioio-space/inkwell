# E2E4f — /simplify report

Reviewer: Claude Opus 5.5 (integrating session). It ran four review agents on the block's whole diff (vs 1074f4e6,
the freeze): reuse, simplification and efficiency on Sonnet, altitude on Opus. The integrating session also read the
implementing agent's diff, applied the fixes below and replayed the checks.

## Applied

- **The drop order lives in the manifest** (altitude 1). `DROP_GROUPS` in `StatusBar.svelte` repeated the group list
  of `STATUS` (`extensions/manifest.ts`), which already holds each group's narrow rule, so a new group would silently
  never drop. Each group now carries a `drop` rank. A group without one, such as problems or the unsaved text, never
  goes. `dropOrder` in `status.svelte.ts` sorts the bar's items by that rank, each group from its end. New test:
  « E2E4f-1u the drop order comes from the manifest's ranks… ».
- **`statusLayout` takes the fit's result** (altitude 3; simplification 1 to 3). The component rebuilt the « dropped
  extension item goes to ⋯ » path beside `statusLayout`, through `layout`, `gone()` and an `{#if}` in the template.
  `statusLayout(items, narrow, dropped)` now does it, and `dropped` is `new Set(fitHidden)`. New test: « E2E4f-1u an
  extension item the fit drops goes to ⋯… ».
- **Observing is simpler** (simplification 5, efficiency 5 and 6). The `seen`/`now` diff of observed elements is
  replaced by `disconnect()` and observing again on a tree change. That happens rarely: typing changes text, not the
  child list.
- **One pass of measures** (simplification 6 and 7, efficiency 1 and 2). `refit` walks the bar's children once. The
  padding and the gap are read once per effect from the computed style, not hard-coded (`GAP = 2`) or read on every
  callback.
- **Why not `announce()`** (reuse 4). A comment in `Problems.svelte` says it: it shows a toast, and §4.17 asks for
  speech only.
- **A test workaround that hid a defect** (integrating session's read). The test closed the « Problèmes » panel with
  `dispatchEvent("click")` because, at 900 px, the end drawer's tabs cover the header's « Relire » button. That is a
  real defect, already on `main`: UX-E2E4f-1 → E2E4g. The test now closes the panel with its shortcut, Ctrl+Maj+H, a
  gesture a person has.

- **Found by the walkthrough** (`docs/ux/walkthrough-2026-12-16-e2e4f.md`).
  - UX-E2E4f-2. After a jump of the width, the bar stayed cut. A probe traced one `refit` at 1280 → 600 px: deficit
    30 px, and only the language dropped. The 640 px narrow rule had already hidden the language, so dropping it
    freed nothing, and with no size change the observer never ran again. Fix: only drawn items, or those the fit
    hid itself, are offered to `fitStatus`. E2E4f-1 now jumps 1200 → 600 px. That step failed on the code before the
    fix and passes after. The drop-order check now counts as present only a slot that is drawn or fit-hidden, the
    plan's definition, made explicit.
  - UX-E2E4f-7. The region kept « 1 erreur » after the count went to 4. A change that does not cross zero now
    empties the region, silently. E2E4f-2 asserts an empty region at 1 → 2.
  - The other findings are routed: -3, -5, -6 and -8 → UX1, and -4 → E2E4g.

## Set aside

- One Priority+ fit for every location, with `fitCount` of `ui/toolbar/layout.ts` as its fixed-width case
  (altitude 5) → UX1.
- Retiring the fixed thresholds that the fit now overlaps (altitude 2 and 4): the `@container 640px` `hide` rule, the
  `width <= 640` trigger of ⋯, and the `@media 900px` text form keyed on the window, not the bar → UX1. The e2e specs
  that pin 640 move with it.
- A shared speech helper (« empty, then the same text again »), also written in `ui/command/Palette.svelte`
  (altitude 6) → UX1.
- `statusClashes` in `e2e/ux/lup.spec.ts`, a fixme test, duplicates `statusOverlaps` (reuse 1); a shared
  fill-save-wait helper for `e2e4f.spec.ts` and `l3.spec.ts` (reuse 8) → UX1.
- A `ResizeObserver` per slot through a Svelte attachment instead of the bar-wide one (efficiency 5). Per-keystroke
  allocations in `refit` and `fitStatus` (efficiency 3, 4 and 8; simplification 8 and 9) are not worth it at about ten
  items. `fitStatus`'s body also carries three mutant anchors.
- `DROP_GROUPS` exported to the e2e test (reuse 9): the e2e test keeps its own list of the plan's order on purpose, so
  a wrong rank in the manifest fails it.

## Verified

- Vitest: `status.fit.test.ts`, `counter.test.ts` and `locations.test.ts`, 26 tests pass.
- Code mutants, the gate's own command: `order`, `short`, `noreshow`, `chatty` and `samehint` are each killed.
- e2e, after `mise run e2e:build`: `e2e4f.spec.ts` and `l3.spec.ts`, 11 tests pass; with `ex0c1.spec.ts`, 13 tests pass.
- Biome: no error (its 25 warnings were there before the block). svelte-check: 0 errors. Element inventory: ok.
