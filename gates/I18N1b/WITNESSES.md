# I18N1b - red witnesses

Recorded 2026-11-29 at step 1, before any production change. Tree: the worktree `inkwell-i18n1b` at `main` 5b9e8ce
(I18N1-a merged), plus the step plan `docs/plans/2026-11-29-i18n1b-language.md` and this draft gate. Each command was
run once, exactly as `gates/I18N1b.toml` wrote it, from the worktree root through `sh -c` (what `scripts/gate.py`
does), one after the other; logs in the session scratchpad (`witness-I18N1b-<id>.log`, round 2 in `r2/`). No other
heavy job ran (load average 0.2 to 2.1). `frontend` ran with `BASE = 0`, then `BASE` was set to the count it measured
(1 535); nothing else in that criterion changed.

## Round 1 (the first draft)

| Criterion | Exit | Time | Reason read in the output | Right reason? |
|---|---|---|---|---|
| docs | 1 | < 1 s | the main plan's I18N1-b line, PROGRESS's I18N1 line and W88 do not name the step plan; no `→ I18N1-b` decision rows; the step plan's rows L-1..L-11 and sections are found | yes (written with the freeze) |
| lint | 0 | 9 s | `mise run lint` clean | yes: a guard |
| test-py | 1 | 22 s | **wrong reason**: `gate-guard.py --self-test` failed, `('gates/I18N1b.toml', 'test-py', 'scripts/i18n_gen_test.py')`: a gate may not name a script that does not exist (it would turn `test:py` red on `main`). Fixed in round 2 | no → fixed |
| go | 1 | 75 s | vet: `internal/i18n` absent; tests: `./internal/i18n/...` no such directory, the other packages ran (751 passes, 0 failures); the 12 rule tests `absent`; `startup_test.go`, `restart_test.go` unchanged, `wc1_native_gtk.go` unchanged (no problem). Checked apart: `go vet -tags server ./cmd/inkwell ./internal/app`, `go vet -tags wc1native ./cmd/inkwell` and `GOOS=windows CGO_ENABLED=0 go vet ./internal/app` pass on this tree, so the vet line fails only for the package to come | yes |
| frontend | 1 | 320 s | Biome, svelte-check, Vitest green (1 535 passed, 0 failed, 1 todo; exit 0); the 8 new rule tests `absent`; the two I18N1-a guards passed; no named-edit or unchanged-file problem | yes (320 s of 480) |
| generated | 1 | < 1 s | `scripts/i18n_gen.py` absent (round 1 named it; round 2 does not) | yes, then reworded |
| structure | 1 | < 1 s | 38 problems, all plan sites (round 2 lists them) but one false positive: `i18n/intl.ts` « reads navigator.language », a comment. Fixed in round 2 (comment lines aside) | no → fixed |
| mutants | 1 | < 1 s | LB1..LB14 absent from `scripts/netsim/mutants.toml`; `--check` and the runner not reached | yes |
| e2e | 1 | 27 s | `e2e:build` done; I18N1b-E1, E2 `absent`; **wrong reason**: SAV-02 failed (`"alone manuel"` for `"seul manuel"`): run after I18N1a-E2 it reads Alice's document as that test left it. Dropped in round 2, then fixed at its cause in round 3 (review major 2) | no → fixed |
| e2e-webkit | 1 | 14 s | container ready; I18N1a-E1 and E2 passed at their first attempt; I18N1b-E1, E2 `absent` | yes |
| perf-start | 0 | 117 s | PERF-START `pass` at its first attempt, paired against the merge-base 5b9e8ce: ratio 0.997, bounds 0.983-1.010, 80 pairs; budget `pass` | yes: a guard |
| simplify-report | 1 | < 1 s | `gates/I18N1b/SIMPLIFY.md` absent | yes |

## Round 2 (after the three fixes)

| Criterion | Exit | Time | Reason read in the output | Right reason? |
|---|---|---|---|---|
| test-py | 1 | 22 s | `test:py` green (gate self-test and gate-guard self-test pass); the two L-11 tests « defined in no scripts/**/*_test.py » | yes |
| generated | 1 | < 1 s | `internal/i18n/codes_gen.go` absent; the `.desktop` file and the AppStream template equal the merge-base's (no problem) | yes |
| structure | 1 | < 1 s | 41 problems, each a plan site and nothing else: the 9 importers of `lang` (commands.ts, summary.ts, when.ts, PresenterView, Palette, ShortcutsWindow, shortcuts.ts, AccessBanner, PeopleDialog), `lang` exported by index.ts and locale.ts, locale.ts reading `navigator.language`, catalogs not found by glob, both HTML pages without the three placeholders (6), no root embed, the French literals at `startup.go:263,267,271,275`, `close_view.go:11,12,13,27,30,58,60,63,65,67,69,72`, `close_view_gtk.go:219`, `session_logout_linux.go:63`, `messageFor` and its table, no `native.*`, `desktop.*`, `error.internal` keys in fr and en | yes |
| e2e | 1 | 19 s | the 8 replayed scenarios passed at their first attempt, 0 skipped; I18N1b-E1, E2 `absent` | yes |
| frontend | 1 | (Python part on round 1's report) | same reasons as round 1, `BASE = 1535` met | yes |

`docs`, `lint`, `go`, `mutants`, `e2e-webkit`, `perf-start`, `simplify-report` did not change after round 1 and were
not rerun. 10 of 12 criteria are red for the right reason; `lint` and `perf-start` are guards, green on the unchanged
tree. `perf-start` rebuilds `frontend/dist` without the e2e flags: the gate's `e2e` builds first and runs before it.

**Environment-gated suites:** none of the replayed titles skips on an environment variable (the specs of I18N1a's
witnesses, plus `openWith.spec.ts`, whose OI test passes `LC_ALL` to the launch it makes itself).

## Dry runs against prototypes (EX0c3's and I18N1-a's lesson)

- **Desktop generator** (L-11, `generated`): a throwaway generator in the scratchpad (`proto/gen.py`), fed catalogs
  holding today's words under `desktop.*` keys, rebuilt `build/linux/io.github.oioio_space.Inkwell.desktop` and
  `….metainfo.xml.in` **byte for byte** (`cmp`); with a complete `de.json` added it wrote 4 `[de]` keys and 6
  `xml:lang="de"` elements, with an incomplete `xx.json` none.
- **« No text of the old language »** (L-7, I18N1b-E1): a throwaway spec collected every visible text, `aria-label`,
  `title` and `placeholder` of the main window and the Preferences dialog, against the catalog values without
  placeholders that differ between fr and en (4 characters or more). fr-FR: 428 texts, 0 English values, 102 French
  values found; en-US: 441 texts, 0 French values, 107 English found. So the check has no false positive on today's
  build and does see the language shown. The same run read the served page: `<html lang="fr">` for both languages
  (the defect L-6 removes).
- **Negotiation and direction** (L-2, L-6): a throwaway Go test on `x/text` v0.44.0 gave the confidences of the plan's
  vectors (§3.1); Go's `Tag.Script()` and Node's `Intl.Locale` text info agreed on the direction of all 33 vector tags.
- **Named edits** (`go`, `frontend`): applied in the tree (`i18n1a.test.ts`, `test-setup.ts`, `wc1_native_gtk.go`),
  both checks passed; then a doubled space in `i18n1a.test.ts`, a space after `forceLabel()` and one line appended to
  `Preferences.test.ts` each failed with its own message; the files were restored (`git checkout --`).
- **Mutant cost**: after an edit, `go test -run '^$' ./internal/app` recompiled in 2 s; I18N1-a measured about 1 s per
  vitest mutant; cap 200 s for 14.

## Caps (rule G-1)

30 + 300 + (120 + 10) + (120 + 300) + 480 + (30 + 60) + 30 + (20 + 20 + 200) + (200 + 240) + 150 + 300 + 30 = 2 640 s
<= 2 700 s; `deadline_problem` returns None. Measured: 0, 9, 22, 75, 320, 0, 0, 0, 27, 14, 117, 0 s. The whole Go
suite of the four packages ran in 73 s (`internal/app`) + 1 s + 5 s on this tree.

## Round 3: after the blind pre-freeze review (2026-11-29, `gates/I18N1b/REVIEW.md`)

The changed criteria were rerun once, as the gate now writes them, from the worktree root (`r3/`):

| Criterion | Exit | Time | Reason read in the output | Right reason? |
|---|---|---|---|---|
| docs | 0 | < 1 s | the pointers (main plan's I18N1-b line, PROGRESS's I18N1 line, W88) and the five `→ I18N1-b` decision rows are written: green at the freeze | yes (green by design) |
| go | 1 | 72 s | vet: `internal/i18n` absent; untagged run as round 1; the tagged run compiles `internal/app` with `-tags server` and exits 0 with « no tests to run », so `TestI18N1bL1ServerReadsAcceptLanguage` reads `absent` from that run; the 13 rule tests absent, the two guards passed | yes |
| frontend | 1 | 313 s | tool chain green, 1 535 passed (= `BASE`), 0 failed; the 9 new rule tests absent (the A-then-B title among them); no named-edit or unchanged-file problem | yes |
| mutants | 1 | < 1 s | LB1..LB18 absent | yes |
| e2e | 1 | 27 s | I18N1b-E1, E2 absent; SAV-02 not passing first time, which is right on this tree: the named edit of `i18n1a.spec.ts` is what fixes it. The first run of the new check also flagged the unchanged spec as « not exactly the named edit »: the check compared against the edited text only; fixed to accept the merge-base's text or the edit (rerun `r3b/`: only E1, E2 and SAV-02 left) | yes, after one fix |
| e2e-webkit | 1 | 12 s | I18N1a-E1, E2 passed; I18N1b-E1, E2 absent | yes |

**Named edit of `e2e/i18n1a.spec.ts`, dry run** (`r3c/`): with the prototype of the edit in the tree (Biome clean),
`e2e` passed every replay at its first attempt, SAV-02 included, and its check accepted the file (only I18N1b-E1, E2
absent); `e2e-webkit` passed I18N1a-E1 and E2 on the spare instance (WebKit's container shares the host network);
one space added after `goto(SPARE_URL);` made the check fail with its own message. The file was restored
(`git checkout --`).

**`mise run pkg:lint` alone**: exit 0 in 1 s, against its 60 s cap.

Caps after the review: 30 + 300 + (120 + 10) + (120 + 240 + 90) + 480 + (30 + 60) + 30 + (20 + 20 + 200) + (200 +
180) + 150 + 300 + 30 = 2 610 s <= 2 700 s; `deadline_problem` returns None (the Go suite measured 79 s against 240;
the Playwright run 19 s against 180).

## Open before the freeze

1. The freeze (integrator), the review's findings being applied (`REVIEW.md`).
2. Before the merge: a green GitHub run of the candidate branch (`scripts/candidate.sh I18N1b`, plan §5 step 6).
