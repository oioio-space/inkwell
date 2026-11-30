# /simplify — FOC1s

Diff: d9bd0bc..working tree (frontend/src/ux/checks.ts, checks.test.ts, testdata/foc1r-bold-chromium.json,
frontend/e2e/ux/collect.ts, fixture.ts, frontend/src/theme/tokens.css, tokens.test.ts, ui/sheet/Sheet.svelte,
ui/command/Palette.svelte, scripts/netsim/mutants.toml, docs/ux/elements/findings.json, the step plan, PROGRESS,
docs/autonomous-decisions.md).
Reviewer: Claude Opus (integrating session), on four parallel Sonnet passes (reuse, simplification, efficiency,
altitude), each finding re-read against the code before it was applied or set aside.

## Applied

- FOC1s: H-7's field geometry is one pure function (`fieldTextBox`), applied in the fixture where the boxes are
  sampled, instead of a second geometry inside the page; the platform is one pure function (`platformOf`) and one
  table (`RECORDED_PLATFORM`), and `compareFindings` takes the platform as an optional argument, so UX1-0a's tests
  keep their 4-part runs unchanged; runtime.json keeps its 4-part run keys (only findings name a platform), so E2 is
  untouched; the update's refusal on a foreign platform runs before any measure.
- The overlay selector of `coveredBand` is data (`OPENED`, exported by collect.ts, passed by the fixture) instead of a
  fourth spelt-out copy inside the page function (reuse, simplification, altitude).
- `coveredBand` returns at once when no overlay is open (no hit test on most stops), and visits only the rows and
  columns of the host's box ± its extent instead of the whole region (efficiency).
- `FocusRegion` loses `w` and `h`: the fixture derives them from `box`, which already holds them (simplification).
- `strongPixels`' comment no longer carries the remark about a minimum it no longer computes (simplification).
- The test rasteriser `raster` loses its `radius` parameter: no case uses it, the rounded case runs on Chromium's own
  pixels (simplification).

## Set aside

- Fold `coveredBand` into `foreignPixels` (altitude): `foreignPixels` asks whether the element on top changed since
  before focus; a menu opened before the walk is on top in both shots, which is exactly the case FOC1r fixes, so the
  two tests answer different questions.
- Pass the reduced requirement instead of `Stop.covered` (simplification, altitude): the gate pins the rule as the
  requirement scaled by the band's uncovered share, with mutant FR5 on that line; a geometric subtraction is a later
  refinement, not this block's.
- Store the fixture as `Rgba` pairs to drop `hex` (reuse, simplification): `gates/FOC1r.toml`'s `fixture` criterion
  pins the file's hex form, which its Python check decodes independently.
- Merge `extentOf`, `coveredBand` and `outlineOf` into one page call, and reuse one decoding page per walk
  (efficiency): a few ms per stop on a run of about a second; the decoding page predates this block.
- `focused()` and the H-7 `OVERLAY` keep their own spelt copies of the selector (reuse): pre-existing code outside
  this diff; sharing it would change UX1-0a's frozen helpers for no FOC1r rule.
- A `--focus-ring-offset` token (altitude): spec §2.2 writes the offset beside the token; whether inset rings get one
  is the UX1-1 question below.

## Residuals

- `adwaita.css` `.mi` inset ring kept at -2px: at offset 0 `.pop-scroll` (overflow auto) clips it left and right; an inset 2 px band is 4π ≈ 12.6 px short of the W3C area (`main.app.toolbar`, findings.json) — spec §2.2's 2 px width for inner rings (W3C's remedy is a thicker one) → UX1-1
- `InsertMenu.svelte` `.entry` inset ring kept at -2px: clipped at offset 0 by `.pop-scroll`; same 2 px question; measured alone 2172 px of 2187, the Tab walk sees 1672 in both engines (`insert.format.insert-figure`, `insert-image`), the 500 px gap is not yet explained → UX1-1
- `Preview.svelte` `.scroller` inset ring kept at -2px: clipped at offset 0 by `.window` (overflow hidden); same 2 px question; not on a shell Tab stop measured by the harness → UX1-1
- `ResultsTree.svelte` inset ring kept at -2px: rows fill SearchPanel's `.results` (overflow auto, padding 0), so offset 0 is clipped; same 2 px question; the panel is not reachable in the app (SRC-11, SRC-20 fixme) → UX1-1
- Bars on half pixels (the header's buttons at y = 6.5, the status bar's items at a fractional x): WebKit spreads a 2 px ring's straight edges over three rows near 50 %, under 3:1, where Chromium snaps them; filed per element in findings.json; align the bars to whole px → UX1-1
- Stray `inkwell-server` processes after a mutant or e2e run (two lived 68 min after a UA12 run). Reproduced: under `mutants.py`'s runner, `heavy.sh timeout 20 playwright test …` left both webServers alive (own session each, parent the user's systemd, outside every process group the runner kills). Cause: Playwright starts its webServers detached (`setsid`) and does not stop them when `timeout` signals it; the only container that holds them is heavy.sh's systemd scope, and nothing stops the scope when its command exits. Root fix, outside this block's files: heavy.sh names its scope and stops it (`systemctl --user stop`, KillMode control-group) on every exit path of its command, so a heavy job owns all its descendants until exit; fixed by CI3d (bdcbf0e, heavy.sh stops its job's scope on every exit) [done]

## Verified

- Vitest src/ux and src/theme: 32 passed, the five FOC1r cases among them; FR1–FR5 each caught by its named test
  (`mutants.py FOC1 FR1 FR2 FR3 FR4 FR5`: all 5 caught); `mutants.py --check`: 406 entries, 0 problem.
- findings.json shrunk by the harness (`INKWELL_UX_UPDATE=1`, Chromium then WebKit), the remaining `indicator-area`
  shortfalls filed by hand from the harness's raw measures (`.task/ux/findings-<engine>.json`), block UX1-1, each
  with its cause measured on pixels (ring maps of status.words, the header buttons in WebKit, the insert rows).
