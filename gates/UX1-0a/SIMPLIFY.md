# UX1-0a - /simplify review

Reviewer: Claude Opus 5.5 (session), on the block's whole diff (`git diff` plus the new files; the generated
`static.json`, `states.toml`, `runtime.json` and `shell.toml` aside), 2026-11-29, for reuse, simplification, efficiency
and altitude. Constraints kept: the frozen gate, the invariants (no visible change: `data-el` attributes and
MenuButton's named edit only), the plan's rules H-1…H-15.

## Applied

- **One home for a surface's files** (altitude, reuse): the shell's source list was written in
  `scripts/ux_elements.mjs` and in `scripts/inventory.py`; it now lives in `docs/ux/elements/surfaces.toml`
  (`files` of `[surface.shell]`), read by both. The frozen gate keeps its own copy (it cannot read the block's data).
- **`capture` split in four** (simplification): `axeFindings`, `textFindings`, `arrowWalk`, `tabWalk`; `capture` reads
  as the plan's order (settle, list, UF-1, H-8/H-9/UF-2, H-7, arrows, Tab).
- **Two workarounds removed** (root cause): a double `requestAnimationFrame` before the hidden screenshot and
  `transition: none` on every element were added while WebKit read wrong pixels; the cause was WebKit's device scale
  (screenshots twice the CSS size), fixed by `scale: "css"`; with both workarounds gone, Chromium and WebKit give the
  same findings as before (witnesses).
- **Dead fields removed**: `RawNode.focusable` (the walks decide the keyboard field), `coloursIn`'s `ring` argument.
- **A forwarding site records its spread** (`{...rest}`) instead of an empty `data-el` plus a flag the readers had to
  know: `unmarked` is `!el` again for every reader.
- **The keyboard field is the set of ways** a run reached the element, sorted (`"arrows in insert.menu.panel; tab"`):
  the first run's value showed the runs' order through.
- **`autoRing`** returns the lowest strong change when enough pixels changed, else a value scaled to the share
  changed, one expression instead of three branches.

## Set aside

- **`static.ts` parses each file twice** (once to find the forwarding components, once for the sites): 0.22 s for the
  54 files (step 1), no cache without a measure (rule « Performance mesurée »).
- **`readToml` in the fixture** reads only the shapes our two TOML files use: a TOML library for two generated or
  hand-kept files would be a new dependency for no case it adds.
- **The block of a new finding** (`blockOf` in `elements.spec.ts`) is a proposal written by `INKWELL_UX_UPDATE`; the
  integrator files each one, as H-12 says.
- **`data-el` on texts that are no site** (`header.title`, `header.subtitle`): they name the owner of a text for H-7;
  the static list keeps to sites (H-1), so their uniqueness is not linted → UX1-0c, with EL-3's identity checks.
- **The findings themselves**: not fixed here (the coordinator's decision: the focus ring is FOC1's, the rest UX1-1's).

## Verified

- Vitest `src/ux`: 11 tests, the eleven named rule titles; `mutants.py UX1-0a UA1..UA15`: all 15 caught (92 s);
  `mutants.py --check` clean (MV13 of EX0c2 re-anchored after the `data-el` of its toolbar line).
- E2E Chromium: UX1-0a-E1, E2 and S1…S19 pass at their first attempt (21 tests, 43 s); WebKit: E1, E2 and S1…S19 pass.
- Python: `ux_states_test.py` (4) and `ux_inventory_test.py` (4) pass; check 8 finds nothing on the tree; the
  gate-guard passes with the three overrides of `mise.toml` and `scripts/inventory.py`.

## Blind review of step 2 (2026-11-29): the twelve items

Each fixed at its root, test first (a Vitest title, a Python test or an e2e seed `UX1-0a-R1…R10` that fails on the
harness before the fix):

1. **Guards that ended with the block** → `check_ui_guards` in check 8 of `scripts/inventory.py` (`pregate`):
   `findings.json` (per check, element, kind, run) and the `[excluded]` and `[not_visual]` tables of `surfaces.toml`
   only shrink against the merge-base and, on `main`, the parent; a new finding passes only when filed by hand
   (`filed`, naming a listed block). `INKWELL_UX_UPDATE` only shrinks and tightens (`shrinkList`); `blockOf` is gone.
   Tests: `test_ux1_0a_review_findings_only_shrink_against_the_base`, `…_excluded_and_not_visual_only_shrink`.
2. **The key mixed meanings** → each finding has a kind; measures and facts are told apart; a listed fact no longer
   hides another kind; a better measure fails until the list is tightened. Vitest: « UX1-0a review the key holds the
   kind, a better measure tightens the list, the update never grows it ».
3. **Counts per file** → pending sites have an identity (tag, role, attributes as written, rank); `pending.json` lists
   them; a swap is a new site. Vitest: « UX1-0a review a pending site swapped for another one is a new site ».
4. **mergeBase failed open** → `bases()` in `scripts/ux_elements.mjs` and `guard_bases` in the inventory fail closed,
   and on `main` add the parent. Test: `test_ux1_0a_review_no_merge_base_fails_closed`.
5. **Rings judged from styles** → every indicator judged on pixels in its host's region (itself or a declared
   `[focus_hosts]` parent); ring style parsing removed. Seeds R2 (always drawn, under another element), R4 (declared
   host counts, undeclared parent does not).
6. **The plain capture** → gone: no style is written to remove a ring; texts are hidden by a constructable stylesheet,
   so inline values are never touched. Seed R1.
7. **Unfocused styles taken while focused** → unfocused pixels are taken before the walk, focus blurred. Seed R10.
8. **The next stop's ring and tooltips; `Math.min(...strong)`** → pixels another element took once focused are left
   out (`foreignPixels`, `changedPixels`); a loop minimum. Seed R3; Vitest (a region of 160 000 pixels).
9. **H-7 gaps** → field borders (1.4.11), input values and placeholders, `::before`/`::after` text, a text no
   `data-el` owns (a finding), a covered text (unmeasured, with what covers it). Seeds R5…R8.
10. **nameOf caught into ""** → a snapshot that fails or times out throws; eight at a time.
11. **H-15** → infinite animations named in the capture, their texts unmeasured. Seed R9.
12. **The inventory** → `filed()` accepts `-<number>[letter]` and `-<capital>` only; records leave the human fields to
    a person; the runtime set is per surface. Tests in `scripts/ux_inventory_test.py`.

Also: `data-el` expressions are literal templates or a spread (`EXPRESSION` in `static.ts`); the frozen gate's own
H-3 regex stays as frozen. Vitest: « UX1-0a review a data-el expression is a literal template or a spread ».

Residuals of the review, outside the frozen plan's scope → UX1-0b: the text of `::before`/`::after` is measured in
its element's box (a pseudo-element has no box of its own the page can read); texts in other scripts and the
pseudo-locales come with UX1-0b's checks.

**Re-measured after the twelve fixes** (E1 in both engines, findings filed by hand with `filed`, three identical
runs per engine before filing): 58 entries. The focus ring is on the same 31 stops (FOC1, cause `--focus-ring`, now
measured on pixels). Two H-7 entries are new, both real and both from the review's own items: `palette.input`, its
placeholder at 2.53–3.5:1 (item 9: placeholders are read now), and `header.status` at 640 px, covered by the
header's « Aperçu » button (item 9: a covered text is unmeasured with what covers it). **This breaks the frozen
`structure` criterion of `gates/UX1-0ar.toml`**, whose pinned list holds `header.subtitle`, `header.title` and
`palette.option` only under (H-7, UX1-1): not worked around; the integrator decides (a superseding gate pinning the
re-measured list). Along the way: the seeds' page got a 16 px padding (a control at the window's edge had its ring
cut by the window, a real 2.4.11 case the seeds did not mean to test).

Seeds of item 5 needed the indicator's band to be the host's own: pixels a few px further, drawn by an undeclared
parent's ring, are not its indicator (`extentOf`: the host's focused outline and box-shadow). A covering element
counts only where it paints (a background, a graphic, a field, its own text there): the « Insérer » rows' transparent
hit button over their descriptions covers nothing. Scroll containers and WebKit's focused dialogs are Tab stops too.

## Residuals

- **R-UX10-1, a flaky frontend test, not ours** → UX1-1. `EX0b2 P-7` (`frontend/src/ui/command/palette.test.ts:500`)
  waits 1 s of real time (`vi.waitFor`) for the shortcuts window, which `dialogs.svelte.ts` loads through a dynamic
  `import()`. Once, with another session's network simulation running, Vitest's module transform took longer and the
  test failed. It passed 3 out of 3 times alone, and in the next two full `frontend` runs. The cause is a wait on a
  module load, not on a timer, so fake timers cannot fix it; the timeout is not raised. The fix belongs to the
  palette's block: `await openDialog("shortcuts", …)` (or `await import("./ShortcutsWindow.svelte")` before the key),
  then assert with no wall-clock wait.
