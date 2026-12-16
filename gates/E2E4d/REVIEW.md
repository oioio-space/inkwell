# E2E4d — pre-freeze review

Reviewer: blind Opus (standard tier; Codex out until 2027-01-06, Gemini `agy` quota out, Grok without credits), two
rounds on the plan `docs/plans/2026-12-16-e2e4d-gesture-races.md` and `gates/E2E4d.toml`, 2026-12-16.

## Round 1 — ACCEPT WITH CHANGES

1. major: the counter also moves with the end group's other items (« Non enregistré » on Ctrl+S, the word count, the
   page). Answered: the problems group moves to the bar's start (ST-4, choice 2); E2E4d-E1 spans Ctrl+S and typing.
2. major: nothing showed the load criterion can fail. Answered: the stress spec written and run once on the unfixed
   code under the criterion's load, 14 failures in 60 (LOAD_RED in the gate header); caps re-estimated, load 900 s.
3. minor: a document change away from the cursor restarts a running query rather than keeping it. Answered: plan §1
   wording; E2E4d-4.
4. minor: E2E4d-1 must abort a running query, not a pending one. Answered in the criterion's wording.
5. minor: a `neverselect` mutant. Added.
6. minor: the static check (≥ 5 box reads, `^test\(` with `re.M`). Done; the fixed-wait regex no longer flags
   `test.setTimeout`.
7. minor: trap before spawning the busy loops, leftovers checked, exclusive waits outside the caps. Done.

## Round 2 — ACCEPT WITH CHANGES (no blocker)

1. major: two states in the DOM would leave « Aucun problème » in `textContent` and weaken the tests that read it as
   the clean-compile signal. Answered: the width is reserved by an invisible `::after` with `attr(data-reserve)`; E1
   checks the error state's text lacks it.
2. major: tests pinning the old order (EX0c1-E2, locations.test.ts) and the plugin manifest's side. Answered: listed
   in the plan as expectations rewritten by ST-4; EX0c1-E2 added to the e2e criterion; the manifest's side `start`.
3. minor: the compile list's `MenuButton` `align="start"` at the left edge. In the plan.
4. minor: the move is visible: ux-walkthrough and an R1 session line; StatusBar.svelte's comment. In the plan.
5. minor: the stress spec's readiness poll (30 s) and its own timeout below the 900 s cap (720 s). Done.
