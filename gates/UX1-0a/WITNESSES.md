# UX1-0a - red witnesses

Recorded 2026-11-29 at step 1, before any production change. Tree: the worktree `inkwell-ux10` at `main` 2e23d8f
(I18N1-b merged), plus the step plan `docs/plans/2026-11-29-ux10-harness.md` and this draft gate. Each command was
run once, exactly as `gates/UX1-0a.toml` writes it, from the worktree root through `bash -c`, one after the other
(a scratch runner timing each; logs in the session scratchpad, `ux10/dry1/<id>.log`). No other heavy job ran.
`docs` and `structure` were run again once the step plan existed (round 2). The machine was idle; the e2e build was
warm (7 s; its cap stays 200 s, I18N1-b's measure of a cold build).

## Round 1

| Criterion | Exit | Time | Reason read in the output | Right reason? |
|---|---|---|---|---|
| docs | 1 | < 1 s | round 1 ran before the step plan was written: rows H-1..H-14 and sections absent; round 2 below | yes |
| lint | 0 | 9 s | `mise run lint` clean | yes: a guard |
| test-py | 1 | 22 s | `mise run test:py` green (126 + 289 tests OK, `gate-guard.py --self-test` pass: the gate names no script that does not exist, the two new test files are spelt in parts); then the eight `test_ux1_0a_h4_*` and `test_ux1_0a_h6_*` tests « defined in no scripts/**/*_test.py » | yes |
| frontend | 1 | 5 s | Biome (warnings only) and svelte-check (0 errors) green; `pnpm run check:elements`: « Command "check:elements" not found », so the chain stops before Vitest. Vitest measured apart (below) | yes |
| structure | 1 | < 1 s | the seven files of `docs/ux/elements/` absent, `.env.reference` lacks `INKWELL_UX_UPDATE`; no Svelte file changed, mise.toml and the six frozen files unchanged (no problem reported for them) | yes |
| inventory | 1 | < 1 s | `inventory.CHECKS` lacks « ui-elements », `check_ui_elements` absent; the guard `mise run inventory` not reached (`set -eu`), run apart (below) | yes |
| e2e | 1 | 6 s | e2e build green; Playwright « No tests found » for `ux/elements.spec.ts ux/harness.spec.ts`; E1, E2, S1..S13 `absent`; `docs/ux/elements/` unchanged | yes |
| e2e-webkit | 1 | 8 s | the WebKit container started and answered; « No tests found »; E1 `absent` | yes |
| mutants | 1 | < 1 s | UA1..UA13 « entries missing or wrong » (none written) | yes |
| simplify-report | 1 | < 1 s | `gates/UX1-0a/SIMPLIFY.md` absent | yes |

## Round 2 (with the step plan)

| Criterion | Exit | Time | Reason | Right reason? |
|---|---|---|---|---|
| docs | 1 | < 1 s | the step plan's rows H-1..H-14 and its five sections are found; red only for what the freeze writes: the main plan's UX1-0 phase, PROGRESS's UX1 line and W82 do not name the step plan; rules 11..54 not yet in `docs/ux-principles.md`; UF-13..UF-27 not yet in §5; no `→ UX1-0` decision row | yes (written with the freeze) |
| structure | 1 | < 1 s | as round 1 | yes |

## Measured apart

- **Vitest on the merge-base** (the `frontend` criterion's Vitest command, alone, under `heavy.sh`): exit 0 in 311 s,
  1 546 passed, 0 failed, 1 todo (1 547). `BASE` was 1 543 in the draft (I18N1-b's count) and is now 1 546; nothing else
  in the criterion changed. Biome and svelte-check add about 5 s warm (round 1), I18N1-b measured the whole chain at
  320 s cold: within the 480 s cap.
- **`mise run inventory`** on the unchanged tree: exit 0 in 4 s, « 0 unfiled item(s) »: the guard half is green today,
  so `inventory` is red only for check 8.
- **The H-3 check on a prototype** (the `structure` criterion's attribute rule, run as a script): `data-el` added to
  `HeaderBar.svelte` (a literal) and to `LocationBar.svelte`'s two `CommandButton` calls (an expression,
  `` {`${location}.${c.id}`} ``): « ok, 2 files »; with one class name changed beside the attribute: « more than data-el
  attributes added »; Biome clean on both files; edits reverted.
- **The docs rule check on a prototype**: the §3.12 block of the UX1 plan pasted before « ## Preuves » in a copy of
  `docs/ux-principles.md`: the heading found, rules 11..54 all found.
- **G-1**: `scripts/gate.py`'s `criterion_caps` sums the caps to 2 370 s; `deadline_problem` returns none.
- **The probe of §6 of the step plan** (a scratch spec, deleted): what E1 will find on the shell today (no axe
  violation, three target-size findings in the status bar, no element covered, every Tab stop with a ring but
  `.cm-content`), and the time per capture (≈ 0.7 s).

## Round 3 (after the blind pre-freeze review, `gates/UX1-0a/REVIEW.md`)

The changed criteria, each run once on the unchanged tree (prototype edits reverted first), through the same runner
(`ux10/dry4/<id>.log`). Another session's network simulation held a heavy slot for about 20 minutes before; every
measure below was taken after it ended, with `heavy.sh --exclusive`.

| Criterion | Exit | Time | Reason read in the output | Right reason? |
|---|---|---|---|---|
| docs | 1 | < 1 s | rows H-1..H-15 and the sections found; red only for the freeze's pointers, rules 11..54 inside « Chaque élément », UF-13..UF-27, the `→ UX1-0` rows | yes (written with the freeze) |
| frontend | 1 | 5 s | Biome and svelte-check green; « Command "check:elements" not found »; the eleven rule titles, the two new ones among them, `absent` | yes |
| structure | 1 | < 1 s | the seven files of `docs/ux/elements/` and `INKWELL_UX_UPDATE` absent; no H-3, MenuButton, package.json or frozen-file problem on the unchanged tree | yes |
| e2e | 1 | 6 s | « No tests found »; E1, E2, S1..S19 `absent`; `docs/ux/elements/` unchanged | yes |
| e2e-webkit | 1 | 7 s | the container answered; « No tests found »; E1 `absent`; cap now 150 s (below) | yes |
| mutants | 1 | < 1 s | UA1..UA15 « entries missing or wrong » | yes |

Not rerun (unchanged): `lint`, `test-py`, `inventory`, `simplify-report`. Caps: 2 320 s by `criterion_caps`,
`deadline_problem` none; `gate-guard.py --self-test` passes with this gate.

**Prototype dry runs of the changed rules** (in the worktree, then reverted with `git checkout`):
- H-3 with `BarButton` (`` data-el={`format.${command.id}`} `` on its `CommandButton`), MenuButton's named edit,
  `LocationMenu` passing `data-el`, `HeaderBar`'s literal, an untracked `frontend/src/ux/proto.ts` and the exact
  `package.json` edit: no H-3 problem. Red each time on one of: an untracked `frontend/src/zz.ts` (« changed or added
  outside frontend/src/ux/ »), one extra attribute in `MenuButton.svelte` (« … and MenuButton's named edit »), a
  different `check:elements` text (« not exactly the named edit »). Biome and svelte-check on the prototype: 0
  errors (6 s).
- docs: the §3.12 block pasted into a copy of `docs/ux-principles.md`: the section found and rules 11..54 found
  inside it; restored.

**Measures behind the findings and the caps** (a second scratch probe on the shell, document open, light and dark,
1280 and 640 px, deleted after):
- Text contrast on pixels, Chromium (text hidden by CSSOM writes; the CSP refused an injected `<style>`, then a
  `data:` fetch in the page, so the decode runs in a blank page): passes at 1280 (minimum 4.53 light, 4.77 dark);
  fails at 640 for three header texts (« Seul » 4.46 / 4.26, « Sans titre » 3.77 / 2.25, « main.typ » 2.63 / 1.57).
- Focus ring, Chromium: 31 stops at 1280 and 21 at 640, all outlines `solid 2px color(srgb 0.2078 0.5176 0.8941 /
  0.75)`, none a box-shadow; composited over the unfocused pixels, 1.38 to 2.65, every one under 3:1 (spec §2.2
  promises 5.10 for `2px solid var(--accent)`; `tokens.css:72` mixes `--accent-bg` at 75 %).
- Cost: pixel array sent to Node, 10 s per run and Node out of memory under WebKit; minima computed in the page, 45–70
  ms per run (Chromium), 150–210 ms (WebKit), same values. The four WebKit captures took 17 s including the container;
  16 runs fit the 150 s cap. Chromium's 16 runs, settled (H-15: an infinite animation made `finished` hang the first
  probe until its 400 s limit), fit `e2e`'s 240 s.
- WebKit's hidden screenshot still showed the suggested button's label (minimum 1.0): H-7 now calls such a box
  « unmeasured ».

## Round 4 (the freeze's documents, integrator's decision on the focus ring)

The ring's findings are filed under block FOC1 (a one-line fix to `2px solid var(--accent)` right after UX1-0a,
before UX1-A; PROGRESS point 4 and a decision row); `structure` now expects block FOC1 for the H-10 findings. Written
for the freeze: the UX1 plan's UX1-0 pointer, PROGRESS's UX1 line, W82's « Où », rules 11..54 in
`docs/ux-principles.md` (§3.12 of the UX1 plan, unchanged), rows UF-13..UF-27 in `docs/engineering-principles.md` §5,
four decision rows (three `→ UX1-0`, one `→ FOC1`).

| Criterion | Exit | Time | Reason | Right reason? |
|---|---|---|---|---|
| docs | 0 | < 1 s | green: nothing in it waits for step 2 | yes |
| `mise run inventory` (a guard of `inventory`) | 0 | 4 s | « 0 unfiled item(s) »; FOC1 is a known block | yes |

## Round 5 (step 2: the superseding gate `gates/UX1-0ar.toml`, integrator's decision)

On the implemented worktree, each changed criterion of `gates/UX1-0ar.toml` run once, green, then once on a mutant
(each restored after):

| Criterion | Green on the worktree | Red on its mutant |
|---|---|---|
| docs | exit 0 | the step plan naming another gate: « does not name gates/UX1-0ar.toml » |
| test-py | exit 0 (22 s) | `filed()` without the step rule: four tests fail, `test_ux1_0ar_a_step_of_a_known_block_is_filed` among them |
| structure | exit 0 | a finding added: « differs from the pinned list »; a block « ZZ9-1 »: « not a PROGRESS block or step of one » |
| e2e | exit 0 (47 s, 21 tests first time, docs/ux/elements/ unchanged by the run) | an unexpected untracked `docs/ux/elements/extra.json`: « unexpected files » |

The other criteria are byte-identical to gates/UX1-0a.toml and were green in the step-2 run (lint, frontend 338 s,
e2e-webkit 52 s, mutants 95 s all 15 caught, simplify-report). `inventory` and `pregate` stay red on one item only:
main's latest CI run (46286763233) failed, outside this block. Caps 2 320 s ≤ 2 700 s; gate-guard self-test passes.
