# E2E4f — spec and gate review before the freeze

Reviewer: blind Opus relecture (standard tier; Codex out until 2027-01-06, agy quota out, no OpenRouter recharge).

## Round 1 — REJECT (3 major, 7 minor)

Applied, all ten:
1. Presence goes last in the drop order (ST-3).
2. The slot's first element child is measured, and a hidden item keeps its last visible width.
3. `data-fit="hidden"` marks the slots the fit hid.
4. An 8 px margin and a fixed-point property guard against an oscillating fit; mutants `short` and `noreshow` were
   added.
5. The live region lives outside the `{#if}`, and a remount speaks nothing.
6. E2E4f-2 waits on a 1→2 step instead of a fixed wait, and reads only `problems-speech`.
7. The `aria-label` loses « Problème suivant » at 0.
8. The shared `statusOverlaps` checks every box against the bar and the window.
9. The drop-order check is defined, and the keystroke claim is reworded.
10. One cold mutant run was measured at about 3 s.

## Round 2 — ACCEPT (3 minor)

Applied in the plan:
- the width cache updates at every visible measure, so an item comes back at most once before it settles;
- the region is emptied before the same text is written again;
- the Ctrl+S mode at 360 px is not measured → UX1.
