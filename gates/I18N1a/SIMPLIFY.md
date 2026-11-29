# I18N1a - /simplify review

Reviewer: Claude Opus 5.5 (session), with four Sonnet review agents (reuse, simplification, efficiency, altitude) on
the block's diff (`git diff HEAD` plus the new files, catalogs, lockfile and generated types aside), 2026-11-29.
Constraints kept: the frozen gate, no behaviour change beyond the declared ones.

## Applied

- **One `Compiled` type** (reuse, simplification): `build/mf2Catalogs.ts` imports it from `i18n/format.ts`
  instead of declaring it again; `i18n/mf2.d.ts` keeps its inline union (an ambient module cannot import a relative path).
- **The CSV sort resolves its collator once** (efficiency, altitude): `order()` was called per comparison, each call
  building `intl.ts`'s cache key; `buildView` and `distinctValues` now take it once.
- **The ranker's collator comes from `intl.ts`** (reuse, rule I-10): `prepare` built `new Intl.Collator(language)` on
  every call; it now uses `collator(language)`, cached per locale.
- **A catalog's direction is computed once** (efficiency): `directionOf` ran per formatter; the catalog keeps it.
- **`VariableType` alias** in `build/mf2Types.ts` (simplification): the union was spelled twice.
- **Codemod output tidied** (altitude): `HistoryBars.svelte` had `import { t}`; fixed, and
  `scripts/codemods/i18n1a_mf2.py` now writes a spaced import itself. Its `{ count: count }` stays: the frozen
  `migration` criterion reads each former tn() site by its `count:` (the shorthand made it red; reverted). Rerun on the merge-base, it gives
  the committed catalogs (same content) and the same call sites modulo spaces (`openRequests.ts` differs only by its
  hand-written `MessageKey` types).

## Set aside

- `as MessageKey` on `history/summary.ts`'s template key (altitude): the template's union holds combinations with no
  key (step plan §3.4), so it cannot be typed as a key union without a table of the existing clauses; the frozen gate
  admits this cast; a table is a summary change for UX1-B, which rewrites these texts.
- `uiLocale()` beside `lang` (simplification, altitude): `uiLocale()` reads the locale at call time, which I18N1-b's
  live switch needs; moving every `lang` reader is that block's work.
- `loadedLocales` used by tests only, `Language = Locale` alias in `entries.ts`, `lang` re-exported by `index.ts`:
  kept, the first is I-6's observable, the others avoid touching callers outside the block.
- The marks array per folded text and an ASCII fast path in `fold` (efficiency): computed once per registry and language
  (`prepare` is cached), a few hundred bytes; no measured cost, so no change without a benchmark (rule « Performance
  mesurée »).
- Skipping `asText` without arguments, inlining the active catalog in the entry (efficiency): no measured gain;
  PERF-START judges the start.
- Configuring the number operand instead of `asText` (altitude): rule I-5 is the decision (formatting declared in the
  message); a library-wide override would hide it.
- Grapheme-cluster matching instead of the marks array (altitude): IL-7/IL-8 are I18N1-c's.
- One bootstrap helper for `await ready` (altitude): two entries, each one line.
- `StatsPopover.svelte:17` and `ui/shell/tree.ts:22` module-level `Intl` without a locale (reuse): outside the diff,
  not flagged by I-10 (no locale literal, not bound to `lang`); I18N1-b's live switch.
- The code-point comparator in `mf2Types.ts`: kept, `localeCompare` would make the generated file depend on the
  machine's locale.

## Verified

- Biome clean (exit 0; the 14 warnings are the merge-base's), svelte-check 0 errors, the touched Vitest files and the
  full run green but for the frozen-gate defect of step plan §6.2 (`join.waitingRoot`'s source text).
- `migration` green with its exact command (4 442 cases per locale); `mutants.py --check` 0 problems; I18N1a-E1 and
  E2 green in Chromium.
- The string handler (I-7), `asText` (I-5) and the catalogs are unchanged by this review; its fixes touch no text.

## Code review (blind, « accept with fixes », 2026-11-29)

Parity confirmed independently on 15 804 cases. Each fix written test first; every new test was red on the code
before it (vitest, 5 failed, then green).

1. **I-7 stripped our own isolates** (major): a list built from t() lost its inner FSI…PDI, so after an Arabic first
   name the later names displayed in reverse. → `balanced()` removes only U+202A..E, unmatched PDIs and unclosed
   initiators; balanced pairs stay and a value holding one is isolated itself; RLM counts as right-to-left. Vectors:
   the nested t() list, LRE/RLE/PDF/LRO/RLO, an unclosed FSI, a balanced pair, RLI…PDI plus a stray PDI, RLM. New
   mutant IN13 (pairs dropped again), caught; IN7, IN11 and IN12 re-anchored on the new lines, caught.
2. **`:number` rebuilt Intl objects on every call** (hot path): `cachedNumber` (format.ts) re-implements MF2's
   `:number` for the options our messages may take on intl.ts's cached `numberFormat` and new `pluralRules`; its
   direction is the catalog's, so no `supportedLocalesOf` per value. Measured in Vitest, same message, 20 000 calls:
   library 25.3 and 23.2 µs, cached 2.6 µs a format. Test: no `Intl.NumberFormat`/`PluralRules` built over 1 000
   counts, and the cached `:number` under a third of the library's, paired and interleaved over 9 rounds (median). A
   first absolute bound (< 10 µs a count) failed at 12.7 µs in the full parallel Vitest run, the load slowing the
   measure: replaced by the ratio, which a loaded machine moves on both sides alike.
3. **Fallback**: a key the active catalog lacks reads the loaded French catalog, as before; production never throws
   (read before the catalog, unknown key: the key is shown and a warning logged; formatting errors already warned).
   `installCatalog` puts a compiled catalog in force (loadLocale, tests, I18N1-d). Test in both modes (`MODE`
   stubbed to production).
4. **Marks beyond the BMP**: `marksOf` and `holds` test code points (`codePointAt`). Vector: Brahmi KA and its vowel
   sign I; red with the BMP-only test, green now.
5. **`.local` and option variables** in the generated types: `variables()` reads every operand and option value of
   declarations, patterns and markup, minus `.local` names. `messages.d.ts` unchanged (no catalog uses them yet).
