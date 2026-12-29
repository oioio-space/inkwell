# LOB2 — the vectors loader check is a package the test calls

Block LOB2 (light, test tooling; born 2026-12-29 of a red gate rehearsal). Gate: `gates/LOB2.toml`.

## Need

The check of CV1 (the vectors corpus is read only by the shared loader) is a separate program,
`protocol/cmd/vectors/testdata/loadercheck`, that `TestVectorsReadOnlyThroughLoader` runs with `go run`. That one cause
has three symptoms. [LOB2]

1. **A killed test.** The child runs under `context.WithTimeout(t.Context(), time.Minute)`. In MB2's rehearsal tree,
   with a cold build cache and the module's other packages compiling and running in parallel, it failed:
   « loadercheck: signal: killed », 60.06 s; green on replay. The bound covers a compilation and a link, whose duration
   depends on the cache and the load, then an analysis of a few files. It is also a TB1 site: an undeclared bound in
   `testdata/clock-bounds-legacy.json` (`context-timeout`, `time.Minute`).
2. **A cached pass after a change to the checker.** The child reads `main.go`, the test binary does not, so `go test`
   does not record it: after an edit of the checker alone the test answers `ok … (cached)`.
3. **Dead tests.** `testdata/loadercheck/main_test.go` (the rules R1-R6, 52 cases) never runs in `go test ./...`: the go
   tool ignores `testdata` directories.

Reproduced on the base (3ae703f5, go1.27.5, 2026-12-29): symptom 1 by making the compilation of the checker, and
nothing else, last 65 s (criterion `slow-build`); symptom 2 by criterion `cache`; symptom 3 by criterion `moved`.

```text
LOB2 slow-build: exit 1: --- FAIL: TestVectorsReadOnlyThroughLoader (60.06s) loader_test.go:78: loadercheck: signal: killed
LOB2 cache: a change to the checker is answered from the cache
```

A cold `go build` of the checker alone on this idle 20-CPU machine took 3.4 s: the margin to 60 s is a property of the
machine's load.

## Research

- `go help test`: « The go tool will ignore a directory named "testdata" »; `go help packages`: a `./...` wildcard does
  not match it. A tool placed there is outside test, vet and lint. `go help test` (caching): a cached result depends on
  the files and environment variables the test binary reads, not on what a child process reads.
- The Go project never gives a child a fixed duration: `internal/testenv.CommandContext` derives it from
  `t.Deadline()` (Go 1.27.5, `src/internal/testenv/exec.go`).
- `golang.org/x/tools/go/analysis/analysistest.Run` runs an analyzer inside the test process: the checker is a package
  the test imports (it still loads its subjects with `packages.Load`, which calls `go list`; ours only parses, with
  `go/parser`).
- `go help build`: `-toolexec` receives `TOOLEXEC_IMPORTPATH`, which lets the gate slow one package's compilation.
- Go's internal directories: `protocol/cmd/vectors/internal/…` is importable by `protocol/cmd/vectors` and the
  directories under it, `testdata` included, and by nothing else.

Compared:

| Option | Kill | Cached pass | Dead tests |
| --- | --- | --- | --- |
| Drop the minute, keep `go run` | fixed | stays | stays |
| `go build` once (`TestMain` or `sync.OnceValues`), then run the binary | fixed | stays | stays |
| **Package in `internal/`, called in-process (chosen)** | fixed: nothing to compile at test time | fixed: a dependency of the test binary | fixed: matched by `./...` |
| `go/analysis` analyzer with `analysistest` | fixed | fixed | fixed, but rewrites the rules and their 52 cases on another API, and `golang.org/x/tools` enters the `protocol` module |

## Specification

- **LOB2-1**: the analysis of rules R1-R6 is the package `protocol/cmd/vectors/internal/loadercheck`, with
  `CheckDir(dir) ([]string, error)` (each finding « Rn: file: message », sorted) and `Run(args, stdout, stderr) int`
  (the command's exit codes). Rules, messages and their order are unchanged. In `testdata` the code was outside lint;
  in scope it must pass it: `checkFile` and `checkLoader` (cyclomatic 37 and 37, cognitive 52 and 69) are split until
  every function is at or under 30 for both `gocyclo` and `gocognit` (measured after the split: at most 15 and 20),
  `func checkDir(` and « names a vectors path » stay once each, and the seven other findings are fixed mechanically
  (three unchecked `Fprint` results, `strings.SplitSeq` and `FieldsSeq`, `isId` -> `isID`, `gofumpt` on the tests).
  No `.golangci.yml` change. [LOB2]
- **LOB2-2**: `TestVectorsReadOnlyThroughLoader` calls `loadercheck.CheckDir(".")` in its own process: an error is
  fatal, each finding is a test error. No child process, context or clock. [LOB2]
- **LOB2-3**: the test passes when the compilation of the checker lasts longer than a minute. [LOB2]
- **LOB2-4**: a change to the checker is never answered by a cached pass of that test. [LOB2]
- **LOB2-5**: the checker's tests live beside it (`check_test.go`) and run in `go test ./...`. The file is `main`'s
  `main_test.go` with `package main` -> `package loadercheck`, `code := run(` -> `code := Run(`, then `gofumpt -w`
  (layout only). [LOB2]
- **LOB2-6**: `testdata/loadercheck/main.go` is a command whose only function, `main`, calls `loadercheck.Run`: the
  frozen gate CV1 builds and runs it (`structure`, `structure-mutants`; replayed by `cv1-replay`). [LOB2]
- **LOB2-7**: the check still catches: a test file of `protocol/cmd/vectors` that reads the corpus outside the loader
  fails the test with R2 and R6. [LOB2]
- **LOB2-8**: the TB1 ledger no longer lists `loader_test.go` (`python3 -I scripts/clock_lint.py --write-ledger`). [LOB2]
- **LOB2-9**: `scripts/block_done.py` step 6 mutates every `protocol/` package with a changed non-test file, here
  also `testdata/loadercheck`, whose one-line `main` holds no mutant: gremlins prints « No results to report. » (only
  when it has no mutant at all, `internal/report/report.go`), which step 6 read as a void measurement that no
  justification excuses. Such a package now has nothing to measure and is printed as such; « 0 killed, 0 lived, N not
  covered » stays void. Both cases are tests of `scripts/block_done_test.py`. [LOB2]

`structure` pins `check_test.go` by its SHA-256 (LOB2-5): with the 52 cases, their exact messages, and `TestRun`'s
exit codes fixed, `moved` then proves « rules unchanged » (LOB2-1), and the split stays free.

### Rejected alternatives

- **A longer minute**: silences the symptom (golden rule), stays an undeclared clock bound.
- **Keeping the program and fixing each symptom** (no bound, an `os.ReadFile` of `main.go` for the cache, a second
  `go test ./testdata/...` in CI): three patches for one cause.
- **Removing `testdata/loadercheck`**: CV1's frozen `structure` and `structure-mutants` could no longer be replayed.
- **`protocol/internal/loadercheck`**: no other package needs it.
- **A lint exclusion for the moved code**: it relaxes a threshold, and `.golangci.yml` is guarded.

## Mutants

The package has no `*.mutants.toml`. Its mutation proof is gremlins, step 6 of `done` (efficacy >= 95 %); measured on
the split witness before the freeze: 84 killed, 0 lived, 6 not covered, efficacy 100 %; `testdata/loadercheck`: « No
results to report. » (LOB2-9). The gate's own injections:

| Id | What is injected | Where | Check |
| --- | --- | --- | --- |
| S1 | a 65 s compilation of the checker (`GOFLAGS=-toolexec`, plus an `-overlay` nonce so no cache answers) | the test's build or its child; the tree is never written | `slow-build` |
| K1 | the message « names a vectors path » becomes « names a corpus path » | the checker, in a scratch copy of `protocol/` | `cache`: the next run is not cached |
| C1 | a new test file `lob2_hand_read_test.go` calling `os.ReadFile("../../vectors/hybrid.json")` | a scratch copy of `protocol/` | `catches`: R2 and R6 |
| C2 | a test file that does not parse, under `//go:build ignore` (`go test` skips it, the checker reads it) | a scratch copy of `protocol/` | `catches`: the test fails (the checker's error is fatal, LOB2-2) |
| D1 | gremlins' two outputs, « No results to report. » and « 0 killed, 0 lived, 86 not covered » | `block_done.step6_mutation`, gremlins replaced | `step6` |
| CV1 S1-S13 | the thirteen bypasses of the frozen gate CV1 | copies of the test files | `cv1-replay` |

Anchors, each found exactly once before and after: `func checkDir(` (the file slowed), « names a vectors path » (K1).

## Gate

`gates/LOB2.toml`: `plan`, `catches`, `cv1-replay`, `lint` pass on the base and on the witness; `structure`, `moved`,
`cache`, `slow-build`, `step6` are red on the base; `inventory`, `github`, `simplify-report` run after the candidate.
No `named` or `clock` criterion: the control run of `catches` runs the test with `-count=1`, `structure` checks the
ledger entry, and the `github` run holds the module's suite (with `-race`), `lint:clock` and `test:py`. No suite
criterion in the gate, no hot path (no benchstat), no interface, no new timeout in a test.

`scripts/gate-guard.py` reports five findings on the implementation, each to be reviewed as an override with this plan
as its decision:

| File | Finding | Reason |
| --- | --- | --- |
| `testdata/loadercheck/main_test.go` | test file deleted or renamed away | moved to `internal/loadercheck/check_test.go`, pinned by digest (LOB2-5) |
| `loader_test.go` | timeout removed | the need (LOB2-2) |
| `testdata/clock-bounds-legacy.json` | timeout increased: `"kind": "context-timeout"` | the retired entry's removal shifts the ledger's matching lines; no bound grows (LOB2-8) |
| `scripts/block_done.py` | gate dependency changed | frozen gates depend on it; the change only accepts a package that has no mutant (LOB2-9) |
| `scripts/block_done_test.py` | gate dependency changed | two tests added for LOB2-9 |

## Residuals

None filed. Census of the same hazard (a test that runs `go` under a wall clock): `loader_test.go` was the only one;
`internal/typst/availability_cross_test.go` runs `go test -c` with no bound; no Python or TypeScript test starts a Go
build under a timeout (text search, 2026-12-29). The third symptom's shape (tests under `testdata`) has no other
instance: this `main_test.go` is the only `_test.go` under a `testdata` directory.

## Sources

- [Go `internal/testenv/exec.go`](https://go.dev/src/internal/testenv/exec.go) (read in the local Go 1.27.5 toolchain).
- [`analysistest`](https://pkg.go.dev/golang.org/x/tools/go/analysis/analysistest) (read in the module cache).
- `go help test`, `go help packages`, `go help build` (`-toolexec`), Go 1.27.5.
- `docs/plans/2026-12-22-tb1-clock-bounds.md`; `docs/plans/2026-12-21-cv1-vectors-loader.md`; `gates/CV1.toml`.
