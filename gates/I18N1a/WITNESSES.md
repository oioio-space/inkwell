# I18N1a - red witnesses

Recorded 2026-11-29 at step 1, before any production change. Tree: the worktree `inkwell-i18n1a` (branch `i18n1a`)
at `main` b75f7e2, plus the step plan `docs/plans/2026-11-29-i18n1a-core.md` and this draft gate. Each command was run
once, exactly as `gates/I18N1a.toml` writes it, from the worktree root through `sh -c` (what `scripts/gate.py` does),
one after the other; logs in the session scratchpad (`witness-I18N1a-<id>.log`). No other heavy job ran (load average
0.3 to 1.9). `frontend` ran with `BASE = 0`, then `BASE` was set to the count it measured (1 522); nothing else changed.

| Criterion | Exit | Time | Reason read in the output | Right reason? |
|---|---|---|---|---|
| docs | 1 | < 1 s | The main plan's I18N1-a line, PROGRESS's I18N1 line and W88 do not name the step plan. Rerun after the coordinator's decisions were logged: the `→ I18N1-a` rows (D10, `:number`) and the step plan's rows and sections are found | yes (written with the freeze) |
| lint | 0 | 10 s | `mise run lint` clean | yes: a guard, green on the unchanged tree |
| test-py | 0 | 22 s | `mise run test:py` green | yes: a guard |
| frontend | 1 | 315 s | Biome, svelte-check and Vitest green (1 522 passed, 0 failed, 1 todo; tool chain exit 0); the ten rule tests I-1..I-10 `absent`; `messageformat` not in `package.json`. After the gate gained N-15's named-edit check and I-7's new title, its Python part was rerun on the same report: same reasons, N-15 not flagged (unchanged file) | yes (315 s of the 480 s cap) |
| migration | 1 | 0.8 s | 62 problems, all at plan sites: `fr.json` and `en.json` hold 905 keys, not the 871 (34 pairs merged); the 23 `tn()` calls not yet `t(…, { count })` (23 counted at the merge-base, as measured); `tn` in 18 files; `formatCount` present; `SheetStatus.svelte` names `sheet.problems.one`/`.other`; I-10's lint: `csv/view.ts:24`, `stats.ts:55,68,69`, `stats/words.ts:27,156`, `history/summary.ts:74`, `history/when.ts:3,4,5`, `ui/command/entries.ts:11`, `ui/shell/count.ts:4,8` (exactly the plan's sites, no false positive; `keys.ts` left to I18N1-c); `intl.ts` absent. The oracle was not reached (it needs the new catalogs) | yes |
| mutants | 1 | < 1 s | IN1..IN11 absent from `scripts/netsim/mutants.toml`; `i18n/testdata/plurals.json` absent; `--check` and the runner not reached (rerun after the amendment) | yes (entries come at step 2) |
| e2e | 1 | 59 s | `e2e:build` done; Chromium: the 13 replayed scenarios passed at their first attempt, 0 skipped; I18N1a-E1 and E2 `absent` | yes |
| e2e-webkit | 1 | 11 s | Container ready; EX0b2-E1 passed at its first attempt; I18N1a-E1 and E2 `absent` | yes |
| perf-start | 0 | 117 s | PERF-START `pass` at its first attempt, paired against the merge-base b75f7e2: ratio 1.0035, bounds 0.992-1.015, 80 pairs; budget `pass` (median bound 264 ms <= 350, p95 bound 277 ms <= 400) | yes: a guard, green on the unchanged tree |
| simplify-report | 1 | < 1 s | `gates/I18N1a/SIMPLIFY.md` absent | yes |

7 of 10 criteria are red for the right reason; `lint`, `test-py` and `perf-start` are guards, green on the unchanged
tree. `perf-start` rebuilds `frontend/dist` without the e2e flags: the gate's `e2e` builds first and runs before it.

**Environment-gated suites:** none of the replayed titles skips on an environment variable (`grep process.env` on the
eight specs: only `sheet.spec.ts:769,873`, SHEET-PERF behind `INKWELL_PERF`, not replayed).

## Dry run of `migration` against an implementation (EX0c3's lesson)

Before this draft, a throwaway worktree of b75f7e2 (in the scratchpad, never committed, removed afterwards; its patch
archived as `proto.patch` there, 29 files) implemented the contract of step plan §1: the migration script (pairs merged
into `.match {$count :number}`, `{name}` → `{$name}`, escapes, quoted leading space), the `?mf2` Vite plugin, the run
time on `messageformat@4.1.0` with `bidiIsolation: "none"`, the generated `messages.ts`, `count.ts` as messages,
`ready` awaited in `main.ts` and `test-setup.ts`, the 23 calls rewritten. The criterion, unchanged:

- **green** in 1.5 s: 2 232 cases per locale, all byte-identical (each key over 0, 1, 2, 5, 21, 1.5, 10^6 and a string
  value; the 34 plurals; `count()` for the 5 units);
- **red** with each injected defect: arguments passed unchanged (266 cases differ: `1 000 000`, `1,5`), a space added
  inside one plural variant (133), `Sheet.svelte`'s leftover `tn` import, `formatCount` left in place; the first
  oracle draft compared the old `count.<unit>` nouns, which the migration rewrites on purpose (5 cases): they are now
  proved through `count()` only;
- svelte-check: 7 errors, all real defects the typed keys expose (step plan §3.2, §3.4) and fixed in the prototype;
- full Vitest: 1 520 of 1 522 passed; the two failures are N-15's import walker (step plan §3.6).

The amended isolation (I-7) was probed on the library alone (both branches: see below). With it, the gate's oracle
runs with isolation on and must still see no difference, since its values are left-to-right.

## After the coordinator's decisions (2026-11-29)

- **Mutant cost, measured.** The prototype worktree was rebuilt from its patch, with I-5, I-8 (`i18n/i18n1a.proto.test.ts`)
  and I-9 (`ui/command/fold.i18n1a.proto.test.ts`, the IL-9 `fold`) and three entries IN5, IN8, IN9 in its
  `mutants.toml`. `heavy.sh python3 -I scripts/netsim/mutants.py I18N1a IN5 IN8 IN9`: all 3 caught, each by its named
  test, **3.0 s in all**, twice (about 1 s per mutant: a tree copy and one small Vitest file). Cap: 150 s for 11
  mutants, about 13 s each, so about 13 times the measure, on the condition the plan sets (rule tests in their own
  small files). `mutants.py --check` on the prototype found the one other effect: EX0b2's MP1 anchors on the `fold`
  line the fix replaces, so the criterion now runs `--check` (20 s) and MP1 follows the line at step 2.
- **N-15 named edit, probed** on the prototype's `ui/projectChange.test.ts`: unchanged (base) and the edit in either
  form (`["@wailsio/runtime", "messageformat"]` on one line or Biome's three, the walker's line now stripping `?mf2`)
  pass; a doubled space inside a string and a third package each fail with « changed beyond N-15's named edit ». A
  first, formatting-blind version missed the doubled space (the regex literals in that file desynchronise a quote
  tokenizer), so the check is exact.
- **I-7, both branches probed** on `messageformat@4.1.0` with the new handler: LTR interface, `main.typ` unchanged and
  `ملف` isolated; RTL interface (`dir: "rtl"`), both isolated; every isolate is FSI (U+2068) … PDI.

## Caps (rule G-1)

30 + 300 + 120 + 480 + (30 + 120 + 20) + (20 + 20 + 150) + (200 + 420) + 150 + 300 + 30 = 2 390 s <= 2 700 s;
`deadline_problem` returns None. Measured: 0, 10, 22, 315, 1.5 (prototype), 3 (three prototype mutants), 59, 11,
117, 0 s.

## Round 3: after the blind pre-freeze review (2026-11-29, `gates/I18N1a/REVIEW.md`)

The changed criteria were rerun once, as the gate now writes them, from the worktree root (`witness3.log`):

| Criterion | Exit | Time | Reason read in the output | Right reason? |
|---|---|---|---|---|
| docs | 1 | < 1 s | PROGRESS's I18N1 line and W88 do not name the step plan; the main plan's I18N1-a line now does, and the decision rows are found | yes (written with the freeze) |
| migration | 1 | 0.8 s | the same 62 problems as round 1 (keys, 23 calls, `tn`, `formatCount`, the plural halves, I-10's 13 lines, `intl.ts`); the oracle not reached | yes |
| mutants | 1 | < 1 s | IN1..IN12 absent, PL-4 vectors absent | yes |
| frontend | 1 | 308 s | tool chain green, 1 522 passed, 0 failed; the ten rule tests absent; `messageformat` not pinned; no N-15 problem (file unchanged); `.task/i18n1a/icu.txt` = ICU 78.3, CLDR 48.0 | yes |

Dry runs of the amended criteria on a rebuilt throwaway worktree (the archived patch, plus the plugin now emitting
`JSON.parse('…')`; removed afterwards):

- `migration`'s oracle: **green**, 4 442 cases per locale (the new numbers, `textIn` in both languages), 60 s and
  55 s per locale. Probes: without the declared English -1 line, exactly the 5 `count(-1, …)` cases differ; `textIn`
  reading the active catalog only: 676 differ. Its structural part found one rule too strict for the plan's own typing,
  `t(\`history.sum.${verb}.${unit}\` as MessageKey, { count: n })`, now admitted (the I-10 lines were left out of
  this dry run: the prototype never moved the formatters).
- N-15's exact check: unchanged file and the named edit in its two forms pass; a doubled space in a string and two
  added lines containing « mf2 » each fail with « not exactly N-15's named edit ».
- I-7's escape, on messageformat 4.1.0: controls kept, « a⁩‮b » gives `Ouvrir ⁨a⁩‮b⁩ ici` (PDI closes the FSI, RLO
  reverses « ici »); removed, `Ouvrir ab ici`, and an Arabic value with the same controls `Ouvrir ⁨ملف⁩ ici`; under
  `dir: "rtl"`, `Ouvrir ⁨ab⁩ ici`. Every isolate is U+2068.
- I-9's vectors on Node: « 하 » prefixes « 한국어 » (true), « क » prefixes « कि » (refused), « कि » itself (true),
  « か » prefixes « が » (refused), « ılık » = « ilik ».
- I-1: `parseMessage` accepts a `.match` without `*` and a duplicate `.input`; `validate` refuses them
  (`missing-fallback`, `duplicate-declaration`).

`lint`, `test-py`, `e2e`, `e2e-webkit`, `perf-start` and `simplify-report` did not change and were not rerun. Caps
unchanged: 2 390 s <= 2 700 s; `deadline_problem` returns None.

## Open before the freeze

Decided by the coordinator on 2026-11-29 and logged in `docs/autonomous-decisions.md`: I-7 (isolate when the
interface is RTL or the value can reorder the sentence, always FSI, bidi controls removed first), numbers stringified
(I-5), N-15's named edit, the thousands separator on `sheet.problems`, the measured mutants cap, IL-9 moved here.
The blind review's findings are all applied (REVIEW.md). Left:

1. `migration` reads the merge-base: after the merge it proves nothing (as EX0c3's `mechanical`).
2. `docs`' two pointers (PROGRESS's I18N1 line, W88), written with the freeze; then the freeze.
