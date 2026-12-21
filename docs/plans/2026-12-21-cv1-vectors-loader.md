# CV1 — one loader of vector files for the tests of protocol/cmd/vectors (2026-12-21)

Tier: light (tests only). Gate: `gates/CV1.toml`. Born from the `/simplify` of FM1b-4j5 (first named COH-VEC), which
found the duplication and filed it in `PROGRESS.md` (« CV1 »). Module: `protocol` (a nested module: run
`cd protocol && ../scripts/heavy.sh go test ./...`).

## Need

Six test functions of `protocol/cmd/vectors` read their vectors file with the same sequence, `ReadFile` (or
`vectors.FS.ReadFile`), `json.Unmarshal` into `struct{ Vectors []T }`, then a « no vector » check: `attestv2_test.go`,
`attestwant_test.go` (by the relative path `../../vectors/attestwant.json`, where the others use the embedded
`vectors.FS`), `invitev2_test.go`, `linkproof_test.go` (twice: `TestLinkProofVectors`, `TestLinkScopeVectors`) and
`lobby2_test.go`. `hybrid_test.go` already has the one-off helper `hybridFile` for the same job. Seven copies of one
rule (a vectors file that is missing, malformed or empty fails the test) drift: the messages already differ (`t.Fatal(err)`
without the file name, « no vector » without it) and one reader bypasses `vectors.FS`.

## Design

- `loadVectors[T any](t testing.TB, name string) []T` in `hybrid_test.go`, `hybridFile` generalised, over
  `readVectors[T any](t testing.TB, fsys fs.FS, name string) []T`: it reads with `fs.ReadFile`, and fails with a message
  that names the file on a read error, a decode error (malformed or wrong shape) or an empty list. `loadVectors` fixes
  the file system to `vectors.FS`; `readVectors` exists so that the failures can be exercised on an in-memory file
  system. The element type is the runner's own: `awVector` (exists), `inviteVector` and `scopeVector` (the anonymous
  structs of `TestInviteV2CryptoVectors` and `TestLinkScopeVectors`, named), `map[string]json.RawMessage` for the loosely
  read files through `rawVectors(t, name)` (the shape `hybridFile` had).
- One place for the corpus: `vectors.FS` is used only inside `loadVectors`. `readJSON` stays (it reads the pinned files
  of `protocol/testdata/`, RFC and draft vectors, not the corpus). `main_test.go` compares bytes of the generator's
  output with the committed files and does not decode: unchanged.
- `attestwant.json` is read through `vectors.FS` (`//go:embed *.json` already embeds it): same bytes, no path to keep in
  step with the working directory.
- `TestLoadVectorsFailures` (`loader_test.go`): a missing, malformed, wrong-shape, empty or key-less file fails the
  loader with a message naming it, observed through a recording `testing.TB` (Fatal/Fatalf record and `runtime.Goexit`)
  over `fstest.MapFS`; a good file returns its vectors.
- The structure check is on the syntax tree, not on tokens (review of 2026-12-21: a token search is bypassed by a dead
  import, a helper under another name, or an exempt function name). `protocol/cmd/vectors/testdata/loadercheck`
  (go/parser, standard library, ignored by `./...` and the linters, run with `go run`) enforces: R1 the corpus package is
  imported and used only by `loadVectors`; R2 no string names a path into `vectors/` outside `TestGenerateMatchesCommittedCorpus` (the generator test, which compares bytes and is exempt by function); R3 one
  generic `loadVectors` and one `readVectors` in `hybrid_test.go`, one `rawVectors` that is `t.Helper()` and a single return of
  `loadVectors`, no `hybridFile`, every failure call of `readVectors`
  naming the file, a call each for read, decode and empty; R4 each runner binds the loader's result (a `range` value or
  an assigned name, not a dropped call); R5 `readJSON` is called with a path that names `testdata/` and does not name
  `vectors`; R6 `ReadFile`, `os.Open`, `os.OpenFile` and `os.ReadDir` (any package: `os.ReadFile`, `ioutil.ReadFile`, `fs.ReadFile` are all called
  `ReadFile`) are called only by the listed readers.
- **Scope of the checker (integrator's decision, 2026-12-21, after two Codex rounds).** CV1 is a light, test-only
  refactor. The risk it guards is an accident: a new runner copy-pasting `ReadFile` + `Unmarshal`, a path into
  `vectors/` written by hand, an unused or `_`-assigned loader call, a loader that stops naming the file. The checker
  catches those as written. It does not try to catch aliasing (`rf := os.ReadFile`, a package-level alias of
  `vectors.FS` is caught only because the package import is), wrapping (a helper that wraps a read), paths assembled
  from pieces (`"vec" + "tors"`), or a listed reader (`shaFile`, `refEntryList`, `readJSON`) changed to open other
  files by a dynamic path: that is deliberate evasion, which code review covers, and chasing it is a regress with no
  proportionate gain. Set aside on that reason; nothing is added for it.
- The rule outlives the gate: `TestVectorsReadOnlyThroughLoader` (`loader_test.go`) runs `loadercheck` on the package
  (`go run ./testdata/loadercheck .`, about 0.1 s warm), so every `go test ./...` of the module, and so CI, rejects a later
  test that reads a vectors file by hand. Why a test and not `scripts/lint.sh` (the first idea, review F3): `scripts/lint.sh`
  and the `lint` task are called by gate criteria (CI1c, COH1a1-3), so `scripts/gate-guard.py` would flag the change and
  ask for an override in `gates/guard-overrides.json`; the test costs the same and runs wherever the module is tested.
- Verdicts on the committed corpus are unchanged. Failures get stricter and named: `TestInviteV2CryptoVectors` and
  `TestLinkScopeVectors` now fail on an empty file (they had no such check), the read and decode messages of the six
  runners go from the bare error to `name: error`, and attestwant's « no vector » names the file.

## Set aside: renaming `after` to `refAfter`

The entry also asked to rename the package-level `after` (the ≺ order of §4.9, `hybrid_test.go`) to `refAfter`, as too
generic a name. Set aside on 2026-12-21 (integrator): the frozen gate `gates/FM1b-4j5.toml` pins the text
`after(r, last)` (line 211, `RULE_A`) and its criterion `ref-mutants` derives each replacement from that exact line;
the catalogue `protocol/cmd/vectors/fm1b4j5.mutants.toml` mirrors it in 6 anchors, which `lint:mutants` requires to be
found once. Renaming would make that criterion fail if replayed (prototype: « anchor is not the exact line(s) … the plan
names ») and mean editing a finished block's evidence, for a cosmetic gain. Alternatives: rename and edit the catalogue
(still breaks the frozen derivation), or supersede FM1b-4j5's criterion with a new gate (cost out of proportion). Kept
name; if the name is ever worth changing, it goes with a block that supersedes FM1b-4j5's `ref-mutants` on purpose.

## Gate (summary)

`structure` (loadercheck R1-R6, red on the base; and `gates/FM1b-4j5.toml` and the catalogue unchanged against the
merge-base, the `RULE_A` line still in `hybrid_test.go`, `after` declared once, `refAfter` absent) · `structure-mutants`
(thirteen bypasses, among them the three the review named: a corpus reader behind `readJSON`, a dropped or misplaced loader
call, an alias or renamed reader of `vectors.FS`; each must be rejected with its rule on its file) · `loader-mutants`
(`go test -overlay`: a decode failure or an empty failure without the file name, an accepted empty file, a failure naming
another file, each killed by its subtests of `TestLoadVectorsFailures`) · `vectors` (the twelve named tests pass, with
their subtests, six for `TestLoadVectorsFailures`) · `module` · `vet-lint` · `catalogue` · `fm1b4j5-replay` (the frozen gate's own
`ref-mutants` command, replayed) · `inventory` · `github` (G-4) · `simplify-report`. Caps from measured times, 985 s of `max_minutes = 17`.
A read failure whose message omits the file name is not killable at run time (the `*PathError` of an `fs.FS` read names
the file); R3 requires the name in every failure call.

## Sources

None external: an internal refactor of test code. The generic-loader shape follows the Go style guide's advice to share
test helpers and call `t.Helper()` (Google Go Style Decisions, « Test helpers »; `skill go-style-guide`).
