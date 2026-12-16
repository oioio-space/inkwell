# E2E4f2 — /simplify

Reviewer: Opus session (integrator), on the whole code diff of the block: `StatusBar.svelte`, `Problems.svelte`,
`e2e/ux/e2e4f2.spec.ts`, `docs/ux/elements/{runtime,static}.json`. Angles: reuse, simplification, efficiency,
altitude.

## Applied

Nothing beyond the review rounds' changes (`REVIEW.md`): the diff is the minimal form of each fix.

## Set aside

- **Reuse `ui/afterPaint.ts` for the deferral.** It runs work after the next paint (`requestAnimationFrame`, then a
  task), for non-urgent work. The fit must land before a paint: a frame requested from the observer runs at the start
  of the next frame, before its layout and paint. `afterPaint` would show the overflowing bar for one more frame. [obsolete: wrong timing for a fit]
- **One shared "observe, then fit in a frame" helper.** E2E4f2 has a single user. E2E4g's header (same cause) is the
  second, but both frozen gates check the observer's code in their own file; the helper goes with UX1's single width
  fit for the header and the status bar, which replaces both. → UX1
- **Derive the counter's command once** (`$derived(count > 0 ? item.command : undefined)` for both `data-cmd` and
  `next`). The frozen gate checks the literal binding `data-cmd={count > 0 ? item.command : undefined}`; the two uses
  stay, the comment above `next` ties them. [obsolete: the frozen gate names the binding]

## Verified

- **Fit one frame late (round 1, N2).** The observer is delivered after layout, so the frame it requests is the next
  one: the bar can overflow for one frame (about 16 ms) after a change, then fits. Accepted: this is the remedy the
  specification's own explainer and MDN give; a fit inside the delivery is what raised the error.
- **`Grid.svelte`'s ResizeObserver (round 1, N1).** It observes the scroller alone and only sets `viewW` and
  `viewH`, which change the rows drawn inside it: deeper than the observed box, so re-delivered, not skipped, by the
  specification's depth rule (an argument, not a measurement: no test drives it). No change.
- **`bind:clientWidth` on the bar (round 2, m5).** Svelte's own observer flips `narrow`, which moves items inside
  the bar: deeper than the bar, so delivered again in the same frame by the specification's depth rule. No change.
- **Efficiency.** At most one frame is pending (`frame === 0` guard): a burst of deliveries costs one fit, not one
  per entry. The frame is cancelled on teardown.
- **Test.** E2E4f2-1 is red on `main`'s `StatusBar.svelte` and green with the fix, alone (3 of 3) and after the
  E2E4f tests, under Chromium and WebKit; it fails rather than passes if the precondition is lost (no counter, no
  drop, no reshow). After the first gate run it compares the ids of the drawn items (a dropped extension moves to
  ⋯, which then shows) and checks that the bar holds again; one `drawn` helper serves the settling, the drop and the
  reshow, and one `overflow` helper the two overflow checks.
- Growth by `min-width` (after the E2E4f2b gate run): one style set and cleared, replacing `padding`, which leaves
  the content box the observer watches unchanged; nothing else to reuse or simplify in that change.
