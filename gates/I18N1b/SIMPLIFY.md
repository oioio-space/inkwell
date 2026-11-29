# I18N1b - /simplify review

Reviewer: Claude Opus 5.5 (session), on the block's whole diff (`git diff` plus the new files; catalogs, generated
`messages.d.ts` and bindings aside), 2026-11-29, for reuse, simplification, efficiency and altitude. Constraints kept:
the frozen gate, the invariants (one source per thing: the catalogs; no copy of them in Go), no behaviour change
beyond the plan's declared ones.

## Applied

- **No init for the right-to-left scripts** (simplification): `rightToLeft` is a list read with `slices.Contains`,
  not a map filled by `init`.
- **An unused helper removed** (`Catalogs.keys`, written for a lint that `TestI18N1bL10…` does by itself).
- **`i18n.Errorf` renamed `i18n.Coded`** (altitude): it formats nothing; the name said it did.
- **`nativeText(key)`** (simplification, `unparam`): every native text is argument-free today; the file names of the
  close window are isolated by `i18n.Isolate` and joined by Go, as before.
- **`isName`** written without the negated disjunction (staticcheck QF1001).
- **One call to choose a language** (efficiency): the row no longer reads the state before `Set`; it applies the
  state `Set` returns, and the `i18n:language` event tells the other windows (a second switch to the same language is
  a no-op thanks to the latest-load guard).
- **Live toasts without retyping `show`** (reuse): `notice.showLive`/`queueLive` take the function that writes the
  text, `show(text)` keeps its type, so the spies of other blocks' tests (`panels.test.ts`, `rootKept.test.ts`) read
  what they read before.
- **`pageRewrite` is `pageRewriteBy`'s fixed case** (reuse): the nonce and the asset token use the same middleware
  as the language, one replacer each.
- **LB5, LB8 and LB17 made to mean what they say** (mutants): LB5 and LB17 did not compile (an unused variable, an
  unused import), LB8's test built the middleware per request; the test now builds it once, as `main.go` does.

## Set aside

- **The process language is a package variable of `cmd/inkwell`** (`uiLanguage`): the GTK and Wails close windows
  and WC1's native walk read the labels without arguments (the named edit of `wc1_native_gtk.go` turns constants into
  calls, nothing more); it is set once by the start, then changed only through `Language.Set`.
- **The generator re-implements « complete catalog »** (`scripts/i18n_gen.py` and `internal/i18n.Load`): one is
  Python at build, one Go at run time; both are tested on the same rule (complete offered, incomplete not, no code to
  add one).
- **`Language.Text` parses its pattern at each call**: native texts are few and rare (a launch's notification, the
  close window); no cache without a measure (rule « Performance mesurée »).
- **Four toasts keep their text** (step plan §7.3): another block's frozen test or mutant reads what they pass →
  I18N1-c.
- **macOS through purego, not cgo** (`tools/archexec` refuses `import "C"` in own code; step plan §7.7).
- **`renderChord` keeps French or English key names** (`keys.ts`): the names become `keys.*` messages with IL-14
  → I18N1-c.

## Verified

- `mise run lint` clean, `go` criterion green (every named test, `-tags server` run, vet of the server, WC1 and
  Windows builds), `mutants` LB1..LB18 all caught and `--check` clean (I18N1-a's IN6 re-anchored), `test:py` green,
  `structure`, `generated` and `docs` green.
- `I18N1b-E1` and `E2` pass in Chromium at their first attempt; the « no French text left » check found none.
- Vitest: 1 543 passed, the eight new rule tests among them; `frontend` refuses only `test-setup.ts`, the freeze
  defect of step plan §7.1.

## Code review (blind, « accept with fixes », 2026-11-29)

Security, the desktop files and the changed tests held. The coordinator fixed `TestI18N1bL1ServerReadsAcceptLanguage`
itself (it ranged over a map but asserted the last page served; now an ordered slice). Each fix below was written
test first, and each new test was red on the code before it (Go: build, then the assertions; Vitest: the two L-7
cases failed on the previous `switchLanguage` and `loadLocale`).

1. **A live switch could end on the older choice**: `Set` emits after the language's lock, so two windows choosing
   at once could be told in the reverse order, and a window applied its own `Set` answer after a newer event.
   → `i18n.State.Version`, raised by each choice under the lock; `switchLanguage` ignores an answer older than the
   one in force, from the event and from the chooser's own answer (Preferences passes the version). Tests:
   `TestI18N1bL7VersionRisesWithEachChoice` (`internal/i18n`), `TestI18N1bL7ConcurrentChoicesEndOnTheLatest`
   (`internal/app`, 40 concurrent choices: the newest told is the state in force, no version told twice), Vitest
   `I18N1b L-7 concurrent choices end on the newest answer, in whatever order they arrive`.
2. **The server build dropped the answer to English on a request without Accept-Language** (`ParseAcceptLanguage("")`
   gives no tag, and `SetSystem([])` followed): `requestSystem` now returns when the header fails to parse or names no
   language. Red then green: `go test -tags server -count=1 -run I18N1b ./internal/app` failed
   `TestI18N1bL6PagesCarryTheAnswer` (`lang="en"` for the French system), and passes now with every I18N1b test of
   the package (L-1 server, L-6, L-7 both, L-9); the gate's tagged run stays frozen to L-1.
3. **Go's text reached the webview after all**: Wails v3 puts `err.Error()` in the `CallError`'s message beside the
   cause that `i18n.MarshalError` writes (`pkg/application/bindings.go`, the HTTP transport's `httpError`), and no
   `MarshalError` can change that message. → `app.QuietCallErrors`, the outermost asset middleware (`main.go`), holds
   an error answer of `/wails/runtime`, empties its `message` and keeps `cause` and `kind`; a plain-text error answer
   loses its text; results pass untouched. Test `TestI18N1bL9NoGoTextReachesTheWebview`; `error.go`'s comment says so.
4. **A failed catalog load was kept forever, and a failing switch cancelled an older one still loading**: `loadLocale`
   drops a rejected promise (the next switch retries); `switchLanguage` orders by turns applied, not by the newest
   request, so a switch whose load fails changes nothing and cancels no other. Vitest `I18N1b L-7 a catalog that
   fails to load is tried again, and a failing switch cancels no other` (the English chunk mocked offline, then back).
   LB18 now drops the turn check (`mine < applied`), still caught by the A-then-B test.

Verified after the fixes (gates/I18N1br.toml's exact commands, 2026-11-29): `lint`, `test-py`, `go`, `frontend`,
`mutants` (LB1..LB18 all caught), `e2e` and `e2e-webkit` green, first attempt; `mise run pregate` green;
`go test -tags server -count=1 -run I18N1b -v ./internal/app`: TestI18N1bL1ServerReadsAcceptLanguage,
TestI18N1bL6PagesCarryTheAnswer, TestI18N1bL7SetSwitchesEveryWindow, TestI18N1bL7ConcurrentChoicesEndOnTheLatest
and TestI18N1bL9NoGoTextReachesTheWebview pass.
