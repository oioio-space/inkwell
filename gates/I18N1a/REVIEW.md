# I18N1a - blind pre-freeze review

Review of the step plan `docs/plans/2026-11-29-i18n1a-core.md` and the draft `gates/I18N1a.toml`, 2026-11-29, verdict
« freeze after fixes ». Each finding, then what changed; every change was probed (witnesses, round 3).

## Majors

1. **Isolation escape (UAX #9 BD9).** A value carrying an unmatched PDI closes our FSI, and a following U+202E reverses
   the rest of the sentence; names and file names come from peers, who may be adversarial.
   → Reproduced on messageformat 4.1.0: « a⁩‮b » in « Ouvrir {$f} ici » gave `Ouvrir ⁨a⁩‮b⁩ ici`. I-7 now removes every
   `\p{Bidi_Control}` from a value before formatting (then `Ouvrir ab ici`; an Arabic value with the same controls:
   `Ouvrir ⁨ملف⁩ ici`); I-7's vectors gain « a⁩‮b » followed by message text; new mutant IN12 (the handler keeps the
   controls), mapped to I-7 in `mutants`. Contract §1 names the handler; decision logged. Stripping rather than balancing:
   an unmatched PDI has to be dropped either way, and FSI already gives the value its own direction.
2. **The N-15 check is not exact**: `drop()` deleted any added line containing « mf2 ».
   → Whole-text comparison: the new file must equal the merge-base's text with `PKG` replaced by one of `FORMS` and
   `WALK` replaced by exactly one line matching the fixed regex `WALK_NEW` (`spec.replace(/\?mf2$/, "")`). Probed:
   unchanged and both forms pass; a doubled space in a string and two added lines containing « mf2 » fail.

## Minors

3. **Compare `textIn()` and more numbers.** → `migration`'s oracle loads the other locale as the palette's first
   opening does (`loadLocale`, now in the contract) and compares `textIn(fr|en, key)` with the old text for every key
   without placeholders; `NUMBERS` gains -1, 0.5, 1000, 1.0005 (4 442 cases per locale, green on the prototype; the
   `textIn` path broken: 676 differ). The English -1 difference is declared (gate change 5, I-8): the old `count()`
   tested `n === 1` (« -1 words »), CLDR says « one » (« -1 word »); the oracle expects the new text there only, and
   without that line exactly those 5 cases differ. 1.0005 formats as « 1,001 » / « 1.001 » old and new alike.
4. **Declare fold's visible changes; log IL-9's move; update the main plan.** → Gate change 4: « か » no longer finds
   « が », « ilik » finds « ılık », no match before a combining mark, in the palette, the shortcuts window and the CSV
   column filter, which now uses the same `fold` (`editor/csv/view.ts:22,35`). Logged in `docs/autonomous-decisions.md`.
   Main plan: §7's I18N1-a line (now naming the step plan, on its first line) and I18N1-c's, D10's row (amended), IL-9's
   proof step (I18N1-a).
5. **Keep NFKD, no final NFC; refuse a prefix match ending before `\p{M}`; ko and hi prefix vectors.** → I-9 rewritten:
   NFKD, no NFC, a match (prefix, word start, piece; substring in the filter) ending just before a mark is refused;
   vectors hi (« क » does not find « कि », « कि » does) and ko (« 하 » finds « 한국어 »: jamo are letters, not marks).
   Checked on Node: true, false, true; « か » / « が » false.
6. **I-1 must hold an error only `validate` reports; IN7's test asserts U+2068 exactly.** → I-1 lists a `.match`
   without `*` (`missing-fallback`) and a duplicate `.input` (`duplicate-declaration`), both parsed by `parseMessage`
   and refused by `validate` alone (checked), so IN1 is caught; I-7 asserts each isolate as U+2068.
7. **Record the ICU version of I-3.** → `frontend` writes Node's ICU and CLDR to `.task/i18n1a/icu.txt` and fails under
   CLDR 48; step 1 read ICU 78.3, CLDR 48.0.
8. **The plugin emits `JSON.parse('…')`; IN1..IN10 at gate lines 7 and 56.** → Contract §1 and I-1; the prototype's
   plugin emitted it and the oracle stayed green. Both lines now say IN1..IN12.

Also found by the dry run of the amended gate: `migration`'s call-site rule refused `t(`…` as MessageKey, { count })`,
the typing the plan prescribes for `history/summary.ts:76`; the rule now admits ` as MessageKey` after the key.
