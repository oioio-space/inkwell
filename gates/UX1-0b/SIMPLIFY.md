# UX1-0b - /simplify review

Reviewer: Claude (Opus), 2026-11-30, on the whole diff of the block against `5e3875d` (main, FOC1 and PR1a merged):
`scripts/ux_states.py` and its test, `docs/ux/elements/{axes,states,findings}`, `frontend/src/ux/{pseudo,i18n,checks}.ts`
with their tests and `corpus.json`, `frontend/e2e/ux/{collect,fixture,elements.spec,harness.spec}.ts`,
`scripts/netsim/mutants.toml` (UB1..UB15), the five doc links. Lists: skills `simplify`, `helper-ergonomics`,
`secret-guard` (no secret, no network address beyond the instance's), `vuln-guard` (no Go change). Standard rigour: a
blind cross-family review of the code after the smoke is the integrator's (method v2).

## Applied

- **One judge, one guard** (`elements.spec.ts`): UX1-0a-E1, UX1-0b-E1/E3 and UX1-0b-E2 each repeated the refusal of
  INKWELL_UX_UPDATE off the recording platform and the « update shrinks, else compare » block (three copies). Now
  `refuseUpdateElsewhere` and `judge(found, engine, platform, scope, mine)`, over `shrinkPart`; the refusal's text is
  unchanged (`e2e-foreign` greps it).
- **`unpseudo` used, not dead**: exported by `pseudo.ts` for H-22 (« the key is named by inverting the generator ») but
  read nowhere; the concat finding's detail now names each joined message in English through it.
- **One splitter for H-22** (`i18n.ts`): a first `balanced()` and a regex split disagreed on nesting (a message whose
  placeholder holds another, `⟦⟦Typst⟧ formatting⟧`, was filed « cut » and its tail « unmarked »). One `split()` gives
  the parts outside and each top-level message; concat is « two top-level messages », cut « markers that do not pair ».
- **The composition probe shared** (`compositionKeys`, fixture.ts) by UX1-0b-E2 and seed T11, returning the keys held
  and acted, instead of two copies of the CDP sequence.
- **Optional chain** (`whole = (s) => !!s?.includes(t.text)`), `textContent` over `innerText` in the collector (no
  layout flush), both Biome's.

Root causes met in the loop (each fixed where it starts, none silenced):
- *glyph-clip on 335 palette rows*: rows scrolled out of the list are hidden by scrolling, not clipped; H-24 now judges
  a text only when its element lies inside its clip box (T9 still red).
- *clipped on `palette.status`*: a visually hidden live region (1 × 1 px); « visible » is now more than one pixel.
- *« a Tab stop the list did not hold (status.zoom) » under en-XA at 640 px*, measured with a probe: the stop paints
  nothing when the state is reached (643 px in a 640 px window), and focusing it scrolls `.window` (overflow hidden),
  which also shifted the boxes H-21 measured afterwards. The collector marks such stops (`data-ux-off`), the walk skips
  them (H-21 files the overflow), and the locale checks now read the state as reached, before the walk.
- *Escape closes the palette mid-composition*: a real defect (the dialog's own cancel), so H-25 became a measured
  kind (`composing`: share of Enter and Escape held), filed to I18N1, and UB14 makes it worse (0.5 → 0).

## Set aside

- **A generic `inkFindings` from the collector's raw boxes in one call** (merge `collectLocale` and the checks): kept
  apart, as UX1-0a does, so the pure checks stay unit-tested without a browser.
- **Caching the compiled pseudo catalogs on disk**: each is built once per run in memory (`chunkOf`), about 20 ms.
- **`data-ux-off` in UX1-0a's `collectNodes`**: one attribute, removed with `data-ux` at the end of `capture`; a
  separate pass would walk the DOM twice.
- **Typst snippets of the « Insérer » menu filed as unmarked** (`#figure()` …): the check honours HTML's
  `translate="no"`; the menu does not set it yet → I18N1 (I18N1-c marks code as code).

## Verified

- Vitest `src/ux`: 39 tests, the 15 UX1-0b rule tests among them; `checks.test.ts` and `static.test.ts` unchanged.
- Python: `scripts/ux_states_test.py` (6, the two H-16 ones), `test:py` green; `states.toml` is the generator's (48 runs:
  UX1-0a's 8 as the fr rows, 4 per other locale).
- Mutants UB1..UB15 all caught (`mutants` criterion: 170 s of its 700 s cap; UB14 needed the probe to compose a real
  command's name, « にほん » matched none, so an Enter let through had nothing to run).
- Seeds UX1-0b-T1..T13 green in Chromium and WebKit; UX1-0b-E1/E2/E3 green on their recording platforms after the
  filing (112 entries new or extended, each with its block: I18N1 for message defects, UX1-1 for layout).

## Residuals

- The fixes of what UX1-0b filed under the locale axis: hard-coded « Personne », `*texte*`, `@clé`, `@étiquette`, key
  names outside messages (`Ctrl+…`, `F5`, `F9`, `F11`), labels assembled with « : », names whose label is not first,
  Escape acting mid-composition, Typst code without `translate="no"` → I18N1 (I18N1-c).
- The shell's layout under longer text and rtl: header items overlapping at 640 px, `status.words` and `status.zoom`
  outside the window, the « Insérer » menu not mirrored, wrapped rows under 1.45 → UX1-1.
- A stop out of view when its state is reached has no ring measured (`data-ux-off`) → UX1-1, once the status bar fits.
- UX1-0b-E1 takes about 65 s in Chromium, inside the playwright mutant's 75 s test cap (UB13, UB15): little margin if
  the shell grows; the lever is fewer twins or a smaller E1, a new gate → UX1-0c (cost).
