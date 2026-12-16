# E2E4d — /simplify

Reviewer: Claude Opus 5.5 (integrating session), with four review agents (reuse, simplification, efficiency: Sonnet;
altitude: Opus) on the block's whole code diff against ff01af2, 2026-12-16; the integrator's own read of the e2e test.

## Applied

- **The counter written once** (simplification 1): `Problems.svelte` held the same markup in the main window's button
  and the compile list's trigger; one `{#snippet counter()}` reads the derived `errors` and `warnings`, which already
  follow `problemsNav`.
- **The reserve's width derived, not 23 px** (simplification 2, altitude 3): `--icon` and `--gap` on `.problems`, used
  by the content's gap and the reserve's `padding-inline-start: calc(…)`.
- **The narrow rule keeps its room** (altitude 2): in a narrow window ST-3 hides « Aucun problème » but the reserve kept
  its width; `StatusBar.svelte` drops the reserve with the text (`[data-narrow="text"] [data-reserve]::after`).
- **The compile list opens on the item's side** (altitude 5): `align={item.side}` instead of a second hand-synced
  `"start"`.
- **E2E4d-E1's click aims at the first state's place** (integrator): the Shift+click was positioned relative to the
  counter's box at click time, so it always hit; it now targets the first state's centre in page coordinates, and
  fails if the counter is no longer there.
- **E2E4d-E1 closes its context** (efficiency 1): the page `openWith` made stayed open for the rest of the worker.
- **E2E4d-1 spies on `dispatch` with `vi.spyOn`** (simplification 7): the hand-written wrapper and its casts are gone.
- **`amPatches.ts`'s comment** trimmed to the reason (simplification 8).

## Set aside

- **A shared box-comparison helper or editor fixture** (reuse 1, 2): no existing helper fits (the others are bound to an
  Automerge handle or have no completion source); one consumer each.
- **E2E4d-E1's box reads behind a helper** (simplification 4): the frozen gate counts five `.boundingBox(` reads in the
  test's body.
- **E2E4d-E1's layout states in a component test** (efficiency 3): the box depends on the real status bar, its fonts
  and its neighbours (the defect was a neighbour's width); the e2e is the layer that keeps that class.
- **A declared `reserve` on status items** (altitude 4): one consumer; the plan sets aside reserving end items. A
  coherence block only if a second item shows the shift.
- **Trimming the reserve's hiding rules** (simplification 3): each one is needed (`height: 0` alone still takes width
  in the grid; `visibility` keeps it from painting).
- **Step 2's « Aucun problème » wait** (efficiency 2): the step measures the box with « Non enregistré » shown; which
  compile produced the clean state does not change that.

## Verified

Smoke on the final tree (2026-12-16), after the fixes above:
- `biome check .` clean (no errors), svelte-check 0 errors 0 warnings over 1059 files;
- Vitest over the gate's files plus `src/ui/shell`: 12 files, 117 tests passed;
- `e2e:build`, then Chromium: N29, UX-L3-6, E2E4d-E1, EX0c1-*, PRV-100..107 and PREVIEW passed (14);
  PRV-108 failed, as it does on `main` on a first run (A/B replayed before this block) → E2E4e;
- each mutant anchor in `frontend/src/editor/e2e4d.mutants.toml` matches `amPatches.ts` exactly once;
- `docs/ux/elements/static.json` regenerated and `ux_elements.mjs --check` ok.

[E2E4d] Fixed after the first candidate run (49731159494 red: UX-L3-2 on WebKit, the squeezed bar overlapping; cause and
fix in the plan, § 2.2): `StatusBar.svelte`'s `@container` ≤ 640 px rule also applies the narrow form of `text`
groups. Reviewed inline: the two rules repeat the `@media` ones because CSS cannot share one block between a media
and a container condition (a shared custom property would not remove `::after` content); nothing else changed.
Replayed: `e2e/ux/l3.spec.ts` whole on WebKit (`mise run e2e:webkit`) and Chromium, EX0c1 and N29 on WebKit, all
passed; the squeezed counter measured 25 px (icon alone) against 127 px before.

[E2E4d] Fixed after the first full gate run (stopped at once): E2E4d-5 was never written (only the order expectations
it pins had been rewritten) and E2E4d-E1's title had « : » where the frozen check reads a space. E2E4d-5 added to
`src/ui/command/locations.test.ts`; the title fixed. The gate's criteria other than load and github, replayed from
`gates/E2E4d.toml` as written: vitest (100 tests, E2E4d-1 to 5), code-mutants (3 killed), build, e2e (Chromium),
types and simplify-report all exit 0.
