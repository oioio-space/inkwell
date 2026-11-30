# UX1-0b - cross-family pre-freeze review

Review of the step plan `docs/plans/2026-11-29-ux10b-i18n-checks.md` and the draft `gates/UX1-0b.toml`, 2026-11-30,
by `deepseek/deepseek-v4-pro` through `scripts/review-or.py` (one call on a curated bundle: the plan, the gate, the
step-1 dry run, the UX1-0a step plan §1-§3, the I18N1 plan §3-§5 and §7, `i18n/index.ts`, check 8's guards,
`elements.spec.ts`, `ux_states.py`, `axes.toml`); 27 254 prompt and 20 679 completion tokens, **0.055 $**. Verdict
« freeze after fixes ». Each finding, then what changed; the changed criteria (`structure`, `test-py`) were rerun on
`main` (red for their reason) and `structure` on a prototype (green, then red on a malformed corpus).

## Triage

1. **Major, applied.** PL-1's plurals are formatted with `en` rules (the routed catalog is `en`), not `ar` as the I18N1
   plan §4 says. → H-17: each plural expanded to Arabic's six categories, each variant tagged; the reach is proved pure
   (`new MessageFormat("ar", …)` selects each tagged variant for CLDR's `ar` samples), a fourth H-17 title in
   `frontend`; §1 states the limit (plural rules and isolation follow the catalog's locale); the shipped catalogs'
   categories stay I18N1-a's PL-4 lint.
2. **Major, applied in part.** `structure` checks locale against each other factor, not the whole covering. The
   locale's pairs are what it checks (the pairs without the locale are UX1-0a's); the whole covering and « generated =
   committed » are UX1-0a's existing tests, now required by name in `test-py`
   (`test_ux1_0a_h4_every_pair_is_covered`, `test_ux1_0a_h4_generated_states_are_committed`).
3. **Major, applied in part.** The corpus was checked for presence and spaces only. → H-18 fixes its shape
   (`{source, bands}`, the five IL-3 bands) and `structure` checks it, `source` a UDHR or CLDR address. Hashes of the
   samples set aside: determinism is the H-18 property test, and a hash pins content without proving it.
4. **Minor (filed major), applied.** Run counts read inconsistently. → §4: 40 locale rows plus UX1-0a's 8 fr rows;
   with 4 twins, 44 locale runs (E1 16, E3 28), as the gate's caps say.
5. **Set aside, measured.** « `e2e-webkit` may rebuild. » `e2e:webkit` depends on `e2e:build`, which rebuilds nothing
   once `e2e` has built: the dry run took 7 s with its dependencies, and UX1-0a-E1 under WebKit 54 s for 8 runs
   (6.7 s each), so the 44 runs take about 295 s in the 420 s cap. Same shape as `gates/UX1-0as.toml`.
6. **Minor, applied.** A new finding's `filed` was checked for the substring « UX1-0b » only. → it must also pass
   check 8's `hand_filed` (it names a listed block or step).
7. **Minor, applied.** The mirror could pass vacuously. → H-26's run guards: every ar-XB run has its twin and
   compares at least one box, else « mirror ».
8. **Set aside.** « One 700 s cap over the mutants is brittle. » `mutants.py` enforces its own per-mutant caps (builds
   50 s each, a playwright test 80 s, measured E1 about 55 s); the gate's cap is the outer bound rule G-1 asks for.

## Raw review

**Finding 1 (MAJOR) – PL‑1 plural selection uses `en` rules, not `ar`**  
The routing rewrites the page’s `lang`/`dir`/`ui‑locales` but serves the generated catalog through the `en` chunk URL (§1). The catalog is built from `frontend/src/i18n/en.json`, so its locale remains `en`, and the MF2 formatter uses English plural categories (only `one` and `other`). The I18N1 plan §4 explicitly requires PL‑1 “selected with `ar` plural rules” so that every category is exercised. The current scheme never selects `zero`, `two`, `few` or `many` variants, leaving a hole where the interface could break for languages with richer plural systems.  
**Fix:** State in the step plan how the catalog’s locale is set to `ar` for PL‑1, or instruct the generator to produce `:plural` selectors with explicit `ar` rules. If PL‑4 already covers this, clarify the split and note the limitation in the plan.

**Finding 2 (MAJOR) – `structure` criterion does not verify the all‑pairs covering**  
The check only ensures that each locale meets every state, every theme and every width *individually* (see the loops in `structure`’s Python). A `states.toml` that satisfies these presence checks but misses many pairwise combinations (e.g., locale‑theme or state‑width) would pass, violating H‑16 (“covers locale pairwise with state, theme and width”). The original UX1‑0a had dedicated tests for the covering; UX1‑0b’s proof lists only `test_ux1_0b_h16_every_locale_meets_every_state` and `…fr_rows…`, neither of which validates the pairwise property.  
**Fix:** Add a `test_ux1_0b_h16_covering` that computes the expected covering with `scripts/ux_states.py` and asserts it matches the committed `states.toml`, or extend the `structure` script to enumerate all required pairs and fail if any is missing.

**Finding 3 (MAJOR) – Corpus validation relies solely on the vitest test**  
The `structure` corpus checks (presence of file, script tags, no spaces) do not verify that the samples are deterministic, cover the required length bands, or originate from UDHR/CLDR (H‑18). The gate requires the vitest test to pass, but a superficial test could satisfy the `frontend` criterion. The `inventory` rule “never weaken a test” applies to findings, not to the test’s internal logic.  
**Fix:** At minimum, the `structure` criterion should check that the corpus file is a JSON object keyed by the seven scripts and that each value is a non‑empty object (not just no spaces). A better solution is to have the vitest test compute fingerprints of the generated samples and compare them with checked‑in hashes.

**Finding 4 (MAJOR) – Inconsistent run counts in plan vs. gate**  
The step plan §4 says “40 locale rows (4 per locale)” plus 8 fr rows. The gate header and caps arithmetic use “44 locale rows + 4 twins”. The actual E1+E3 totals 44 runs (16 + 28), and the 8 fr runs are separate. The arithmetic is correct (2630 s ≤ 2700 s), but the written plan figure misleads reviewers about the number of runs and the cost.  
**Fix:** Correct the plan text to state the exact number of runs: 44 non‑fr locale runs (16 pseudo + 28 real) plus 4 twins, and 8 fr runs kept from UX1‑0a.

**Finding 5 (major, edge) – `e2e‑webkit` may not reuse the server/dist built by `e2e`**  
The gate comments say “`e2e` builds … which `e2e‑webkit` and `mutants` use”. However the `e2e‑webkit` command invokes `mise run e2e:webkit` without an explicit dependency on the artifacts from the previous step. If the task triggers its own rebuild, the 420 s cap could be blown (the dry run took 7 s because no tests were found, but a full build + 44 runs at 6.7 s/run could exceed 420 s).  
**Fix:** Either make the build a separate criterion, or add a check in `e2e‑webkit` that `bin/inkwell-server` and `frontend/dist` are already up‑to‑date, and fail if a rebuild is needed. Document the dependency explicitly.

**Finding 6 (MINOR) – `filed` field only checked for substring “UX1‑0b”**  
The structure script requires `"UX1-0b" in str(f.get("filed", ""))` for new findings. A string like `"auto‑filed UX1‑0b"` would pass, even though the rule expects a hand‑written entry with a date. The inventory’s `hand_filed` function (which the gate uses to validate `block`) is not applied to the `filed` text.  
**Fix:** Use the same `hand_filed` function on the `filed` field, or check for a date pattern, to ensure the entry really names the step plan and was filled by a person.

**Finding 7 (MINOR) – No check that `e2e` runs the ar‑XB twins**  
The gate’s e2e criterion only ensures the test titled `UX1‑0b‑E1` passes; it does not verify that the spec actually creates and compares the ltr twins for every ar‑XB run. If the test writer omits the twin logic, mirror checks could be absent and the test would still pass vacuously (no mirror findings).  
**Fix:** Add a vitest or e2e guard that at least one mirror comparison is performed in `UX1‑0b‑E1`, or rely on the spec review to catch this.

**Finding 8 (MINOR) – Hard‑coded caps on `mutants` overall timeout**  
The `mutants` criterion wraps the whole run in `timeout 700`, but the mutants tool itself imposes build caps (50+50+50) and 80 s per playwright mutant. The overall 700 s is a fallback; if the tool’s internal timeouts are too short for a longer test, the mutant could be killed prematurely. Conversely, if a mutant hangs, the 700 s cap is the only guard. This is acceptable but brittle.  
**Fix:** Consider using `mutants.py --max-time` or ensuring the per‑mutant timeouts are enforced by the gate wrapper rather than relying on a single large timeout.

---

**Verdict:** **Freeze after fixes**  
The plan and gate contain multiple major gaps (plural selection, covering validation, corpus completeness) that would make the gate passable by an incorrect implementation or block a correct one. The fixes above are concrete and can be applied without redesigning the whole step. Once addressed, the gate will be solid.

# Second review, after the rebase on FOC1 (2026-11-30)

The worktree was fast-forwarded to `main` `174258c` (FOC1 merged, `gates/FOC1s.toml`: platform-keyed runs, values only
on the engine's recording platform, facts elsewhere). Changes made before the review: a locale run's key is
`state/theme/width/engine/platform/locale` (sixth part only when not fr, so `engineOf` and `platformOfRun` read it
unchanged); `structure` checks every run's form and recording platform, and UX1-0a's runs with their platform; each E
compares and shrinks only its own runs (a new H-26 title: otherwise UX1-0a-E1 would report the locale entries as
vanished and its update would drop them); new criterion `e2e-foreign` (UX1-0b-E1 as on CI's runner); `frontend` in
FOC1s's shape (Biome on the touched files, Vitest of `src/ux`; the count BASE and the frozen component tests dropped,
since `structure` keeps every file outside `src/ux` the merge-base's); caps 2690 s.

Review of the updated plan and gate by **Gemini** (`agy -p … --output-format text`, one call on a bundle: the plan,
the gate, FOC1s's header, `checks.ts` 355-504, `elements.spec.ts` 140-205; free quota). Verdict « freeze after fixes ».

## Triage

1. **Major, applied.** An entry of the merge-base gaining a locale run keeps its provenance, so « `filed` names
   UX1-0b » failed a correct list, and two entries for one {check, el, kind} would corrupt the comparison. → H-26: one
   entry per {check, el, kind}; a new entry names UX1-0b; an old entry gaining a run keeps its `filed` as its start
   and appends « ; … UX1-0b … »; `structure` checks both and the uniqueness.
2. **Minor, applied.** `states.toml` could hold a locale off the axis. → `structure` refuses it.
3. **Minor, applied.** Biome on a deleted path fails. → `git diff --diff-filter=d`.
4. **Minor, applied.** `e2e-webkit` did not unset `INKWELL_UX_UPDATE` nor hash `docs/ux/elements`. → both, as `e2e`.
5. **Minor, applied in part.** `e2e-foreign` judged E1 only. → the refused update is asked of E1 and E3 (refused
   before any measure: seconds); E3's fact-mode run is not repeated (no cap left: 2690 of 2700 s), it shares E1's
   comparison and is judged on CI's real runner by the candidate branch's run.
6. **Major, applied.** The raw findings file the gate reads was named nowhere. → H-26 names
   `.task/ux/<test id>-findings-<engine>.json`.
7. **Minor, applied.** The ar-XB twin's run key. → H-23: the twin only supplies boxes, no finding, no run key.
8. **Major, applied.** Off the recording platform a fact was {check, el, kind, engine}: a `th` fact would hide a new
   `ja` one on the same element. → a locale run's fact carries its locale (§1, H-26), a second H-26 title in
   `frontend`.
9. **Major, applied.** CI's e2e job runs WebKit (`mise run e2e`, `CI` set), where H-25's CDP does not exist. → H-25 and
   §1: UX1-0b-E2 is skipped on any project but Chromium.
10. **Major, applied as a merge condition.** Script fonts on GitHub's runner. Measured: `playwright install
    --with-deps` (CI) installs Playwright 1.64.1's font set (IPA Gothic, WenQuanYi Zen Hei, TLWG Loma, FreeFont …),
    the set of WebKit's recording platform (Playwright's container), so WebKit's facts are recorded with CI's fonts;
    the host's Noto fonts judge Chromium only. Residual differences are caught by the candidate branch's GitHub run,
    required green before the merge (§1, §4; CLAUDE.md, system-dependent blocks).
11. **Minor, same as 10.** Mirror deviation on the runner: the candidate run.

## Raw review (Gemini)

### Pre-freeze review of `UX1-0b`

Overall, the step plan and `gates/UX1-0b.toml` align well on rule IDs (`H-16`…`H-26`), Vitest/Pytest/Playwright test titles, run keys (`state/theme/width/engine/platform[/locale]`), run counts (16 in `UX1-0b-E1`, 28 in `UX1-0b-E3`), mutant IDs (`UB1`…`UB15`), and the cap budget (`30 + 240 + 70 + 420 + 30 + 30 + 500 + 420 + 180 + 740 + 30 = 2690 s <= 2700 s`). However, there are a few blockers that can fail a valid implementation, weaken platform-rule verification, or break GitHub CI.

---

#### 1. Criteria a correct implementation cannot pass, or an incorrect one could pass

* **`structure` (`findings.json` `filed` check on existing entries) — Major:**
  `H-16` states that locale runs measure everything `H-5`…`H-15` measure. When an existing `UX1-0a`/`FOC1` finding `(check, el, kind)` already present at the merge-base (`was_v`) is also found on a new locale run, `findings.json` stores one object per `(check, el, kind)` whose `runs` gains the 6-part locale key, while its `filed` string still names `UX1-0a` or `UX1-1`. Because `structure` iterates over `set(now_v) - set(was_v)` (per-run keys) and checks `"UX1-0b" not in str(f.get("filed", ""))`, a faithful implementation that preserves existing `filed` provenance fails `structure`. (Creating a second object with the same `(check, el, kind)` would silently corrupt `entry` in `structure` and `want` in `compareFindings`.)
  * **Fix:** Require `"UX1-0b" in str(f.get("filed", ""))` only when `(check, el, kind)` is a new entry not in `was` (still checking `hand_filed(f, known)` for any entry that gains runs), and assert `(f["check"], f["el"], f.get("kind", ""))` is unique in `findings.json`.

* **`structure` (`states.toml` extra/invalid locales) — Minor:**
  `structure` verifies that each tag in `LOCALES` meets every `state`, `theme`, and `width`, and that `old_rows` remain as `fr` rows, but never asserts `{r.get("locale") for r in shell} <= set(LOCALES)`. An extra or malformed locale row would only be caught if `test_ux1_0a_h4_generated_states_are_committed` catches it.
  * **Fix:** Add `bad += [f"states.toml: unexpected locale {r.get('locale')!r}" for r in shell if r.get("locale") not in LOCALES]`.

* **`frontend` (`biome check $files` on deleted files) — Minor:**
  `git diff --name-only "$(git merge-base HEAD main)" -- frontend` includes deleted paths; if a file under `frontend/src/ux/` is removed during implementation or `/simplify`, `biome check $files` will fail on a missing path.
  * **Fix:** Pass `--diff-filter=ACMRT` to `git diff --name-only`.

* **`e2e-webkit` (`INKWELL_UX_UPDATE` not unset) — Minor:**
  Unlike `e2e`, `e2e-webkit` neither passes `env -u INKWELL_UX_UPDATE` nor snapshots `docs/ux/elements` hashes. Running the gate in a shell with `INKWELL_UX_UPDATE=1` would mutate `findings.json` mid-gate.
  * **Fix:** Prefix `e2e-webkit` with `env -u INKWELL_UX_UPDATE` and check `docs/ux/elements` hashes before/after.

* **`e2e-foreign` (coverage of `UX1-0b-E3`) — Minor:**
  `e2e-foreign` validates `gh-ubuntu24` fact mode and `INKWELL_UX_UPDATE` refusal only on `UX1-0b-E1`, not `UX1-0b-E3`. An `E3`-specific omission of `platform` or `RECORDED_PLATFORM` guard would pass `e2e-foreign` (though caught by `structure` if run on `linux-host` + `pw-container`).
  * **Fix:** Acceptable if `E1` and `E3` share one helper, or also assert `E3`'s `UPDATE` refusal on `gh-ubuntu24`.

---

#### 2. Plan vs. gate inconsistencies

* **Undocumented raw findings filename (`e2e-foreign` vs. step plan / `elements.spec.ts`) — Major:**
  `e2e-foreign` copies `.task/ux/UX1-0b-E1-findings-chromium.json` and fails if it is absent or empty. In the existing `elements.spec.ts`, `UX1-0a-E1` writes `findings-${engine}.json`, and the step plan never mentions `UX1-0b-E1-findings-${engine}.json` (nor `UX1-0b-E3-findings-${engine}.json`). An implementer following the plan and existing spec could write `findings-chromium.json` and fail `e2e-foreign`.
  * **Fix:** Document `.task/ux/UX1-0b-E1-findings-<engine>.json` (and `UX1-0b-E3-findings-<engine>.json`) in step plan §2 (`H-26`) or §4.

* **`ar-XB` twin run-key convention (`H-16` / `H-23` vs. `structure` / `e2e-foreign`) — Minor:**
  `structure` rejects any 6th run-key segment outside `LOCALES[1:]` (so `ar-XB-ltr` is invalid), and `e2e-foreign` requires `r.split("/")[5] in ("en-XA", "en-XS", "ar-XB")`. The plan doesn't explicitly state that the `ar-XB` LTR twin only supplies DOM boxes for `H-23` (`mirror`) and never emits findings of its own.
  * **Fix:** State explicitly in `H-16`/`H-23` that the twin is box-capture-only and emits no findings.

---

#### 3. Application of the platform rule to locale runs

* **Fact key `{check, el, kind, engine}` drops `locale` (`checks.ts` `compareFindings`, `H-26`) — Major:**
  In `checks.ts` (`FOC1s`), `fact` is `${f.check}|${f.el}|${f.kind}|${engine}` (no locale). Under `H-26`'s per-`E` scoping, on any non-recording platform (`gh-ubuntu24`):
  * Within `UX1-0b-E1`, a `clipped`/`overflow` finding in `en-XA` (expanded text) recorded on `linux-host` masks a brand-new `clipped`/`overflow` on the same element in `en-XS` (half-length text) or `ar-XB` on `gh-ubuntu24`.
  * Within `UX1-0b-E3`, a `glyph-clip`, `line-height`, or `overflow` finding on `el` in `th` masks a brand-new failure on `el` in `ja`, `zh-Hans`, `ko`, `ar`, `hi`, or `tr`.
  * **Fix:** Include the locale segment in `fact` for 6-part runs (`${f.check}|${f.el}|${f.kind}|${engine}|${localeOf(run)}`, unchanged for 5-part `fr` runs), and update step plan §1 and `H-26` to say `{check, el, kind, locale}` for locale runs.

---

#### 4. GitHub runner CI risks for a correct implementation

* **`UX1-0b-E2` under WebKit in `ci-e2e` (`H-25`) — Major:**
  The `FOC1s` gate header shows `ci-e2e` runs `elements.spec.ts` under WebKit on GitHub's runner (`run 46310557155`). Locally, `e2e-webkit` skips `UX1-0b-E2` via `--grep "UX1-0b-E[13]"`, so running `E2` against WebKit is never exercised by the gate. Since `H-25` uses Chromium CDP (`Input.imeSetComposition`), `ci-e2e` under WebKit will crash on `UX1-0b-E2` unless `E2` explicitly skips non-Chromium engines.
  * **Fix:** Require `test.skip(info.project.name !== "chromium", ...)` in `UX1-0b-E2` (`H-25` / §2), or ensure `ci-e2e` filters `UX1-0b-E2` out of its WebKit job.

* **Missing script fonts on `gh-ubuntu24` causing new facts in `UX1-0b-E3` (`H-24`, `H-19`, `H-21`) — Major:**
  Step 1 (`§5`) verified `th` and `ja` on `linux-host` where Noto fonts are installed. GitHub's `ubuntu-24.04` runner does not preinstall Noto CJK/Thai/Devanagari/Arabic fonts; fallback or tofu glyphs in Chromium have different widths and ascent/descent metrics. Under `compareFindings`, any resulting **new** `glyph-clip`, `line-height`, `clipped`, or `overflow` fact on `gh-ubuntu24` fails CI—and cannot be filed in `findings.json` because `INKWELL_UX_UPDATE` is refused on `gh-ubuntu24` and `structure` rejects `gh-ubuntu24` keys.
  * **Fix:** Ensure the CI workflow installs the needed Noto fonts (or runs `UX1-0b-E3` in a Playwright/font-equipped environment) before merging the candidate branch.

* **`H-23` `mirror` sensitivity on `gh-ubuntu24` (`UX1-0b-E1`) — Minor:**
  `linux-host` Chromium had 0 `mirror` findings (`§5`). If Ubuntu font metrics shift any box between `dir="rtl"` and `dir="ltr"` by `> 1 px` on `gh-ubuntu24`, `UX1-0b-E1` will fail CI with a new `mirror` fact. Verify on the candidate-branch CI run (`§1`).

---

### Verdict

**freeze after fixes** — Fix the `structure` `filed` rule for existing entries gaining locale runs, document `.task/ux/UX1-0b-E1-findings-chromium.json` in the plan, include `locale` in `compareFindings`'s `fact` key for 6-part runs, and add the WebKit skip requirement on `UX1-0b-E2` (plus the minor gate guards) before freezing.

## Dry run after the second review (2026-11-30, `174258c` + this draft, step-1 red tests and skeletons)

Each command once, on the worktree: `docs` red (the five links not yet written); `lint` green; `test-py` red
(the two H-16 tests fail on the axis-less states.toml); `frontend` red (Biome, svelte-check and check:elements
green; 15 named Vitest tests fail: 12 on the skeletons of `pseudo.ts` and `i18n.ts`, the 3 H-26 ones on
assertions over today's `compareFindings`/`shrinkList`); `structure` red (no locale axis, no corpus); `inventory`
green; `e2e` red only for the absent UX1-0b-E1..E3 and T1..T13 (UX1-0a-E1, E2, S1..S19 passed, 231 s with the build);
`e2e-webkit` and `e2e-foreign` red (no UX1-0b test found); `mutants` red (UB1..UB15 absent); `simplify-report` red.
