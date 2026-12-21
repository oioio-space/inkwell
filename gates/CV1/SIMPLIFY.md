# CV1 — /simplify and correctness read of the implementation

Reviewer: Claude Opus 5.5 (claude-opus-5-5, effort medium), Orca worker task_ebb9d4e171c2, 2026-12-21

Scope: `git diff HEAD` in the CV1 worktree — protocol/cmd/vectors/{attestv2,attestwant,hybrid,
invitev2,linkproof,lobby2}_test.go and the new loader_test.go (written by Claude Sonnet). Skills: go-style-guide,
use-modern-go. Constraints: gates/CV1.toml (frozen) and loadercheck R1-R6, plan docs/plans/2026-12-21-cv1-vectors-loader.md,
gates/FM1b-4j5.toml (RULE_A `after(r, last)` in hybrid_test.go) and protocol/cmd/vectors/fm1b4j5.mutants.toml.

## Applied

- **loader_test.go, TestLoadVectorsFailures (modern Go, simplification):** the hand-rolled
  `done := make(chan struct{}); go func() { defer close(done); … }(); <-done` became
  `var wg sync.WaitGroup; wg.Go(func() { readVectors[…](r, fsys, name) }); wg.Wait()` (Go 1.25 `WaitGroup.Go`; module
  is on go 1.27.5). Same behaviour: `wg.Go` runs `Done` in a defer, so it still fires when `failRecorder` ends the goroutine
  with `runtime.Goexit`. Three lines fewer, one channel fewer, no anchor of any gate touched.

## Set aside

- **Move loadVectors/readVectors/rawVectors into loader_test.go (altitude).** loader_test.go would be the natural home,
  but the frozen gate fixes it in hybrid_test.go: loadercheck's `loaderFile = "hybrid_test.go"`, R3 and mutants
  S7/S8/S9/S12, and the loader-mutants overlay of hybrid_test.go. Kept.
- **Drop the `rawVectors` wrapper (one-line delegation).** It names the loose shape used by five call sites and is an
  anchor of S12 (`return loadVectors[map[string]json.RawMessage](t, name)`). Kept.
- **Read-failure message duplicates the name** (`name: open name: file does not exist`, since `*fs.PathError` already
  names it). R3 requires the name in every failure call of the loader (gate note under the mutants). Kept.
- **Rename `after` to `refAfter`.** Set aside by the plan (« Set aside »): FM1b-4j5's RULE_A and 6 catalogue anchors
  pin it. Untouched, checked by `structure` and `fm1b4j5-replay`.
- **TestVectorsReadOnlyThroughLoader compiles loadercheck with `go run` on each `go test`.** Cost measured by the plan
  (about 0.1 s warm); the alternative (scripts/lint.sh) needs a gate-guard override (plan). Kept.
- **linkproof.json decoded twice (TestLinkProofVectors raw, TestLinkScopeVectors typed).** Same as before the change,
  one small embedded file, two shapes on purpose. No efficiency gain worth a shared cache.
- **inviteVector / scopeVector / awVector as named types.** Needed to name the shape for the generic loader; the
  fields and tags are the ones of the removed anonymous structs, byte for byte. Nothing to simplify.

## Verified

Every command extracted verbatim from gates/CV1.toml (tomllib, not retyped), run after the change from the worktree
root, Go tests through scripts/heavy.sh as the commands say; logs in (scratch)

| Criterion | Exit | Note |
|-----------|------|------|
| structure | 0 | loadercheck clean; FM1b-4j5 gate and catalogue unchanged against merge-base; RULE_A line once; `func after` once; no `refAfter` |
| structure-mutants | 0 | S1-S13 each rejected with its rules and file |
| loader-mutants | 0 | control run 6 subtests pass; L1-L4 killed by the named subtests |
| vectors | 0 | 12 tests pass, each runner with subtests, TestLoadVectorsFailures 6 subtests |
| module | 0 | `go test -count=1 ./...` of protocol/ |
| vet-lint | 0 | go vet clean; golangci-lint « 0 issues. » |
| catalogue | 0 | 78 catalogues, 0 problems, 0 stale |
| fm1b4j5-replay | 0 | FM1b-4j5 « ref-mutants » replayed; every mutant killed by its named test |

Not run here (out of this task): inventory, github (needs the candidate run), simplify-report (needs gates/CV1/).

## Correctness

Read per runner, old code against new:

- **attestv2, linkproof (proof), lobby2:** `[]map[string]json.RawMessage` + empty check → `rawVectors`; same shape,
  same empty check (message now `<file> has no vector`, unchanged text for those three), decode and read failures now
  name the file (were bare `t.Fatal(err)`). Loop bodies untouched. No assertion dropped.
- **attestwant:** was `os.ReadFile("../../vectors/attestwant.json")`; now `vectors.FS` (`//go:embed *.json` in that
  same directory, so the same bytes). Typed `awVector` unchanged; empty check kept (message gains the file name).
- **invitev2:** anonymous struct → `inviteVector` with the same six fields and tags. Gains an empty-file failure it did
  not have (stricter, noted in the plan). The `invite_v2_` filter and `seen` counting are untouched.
- **linkproof scope:** anonymous struct → `scopeVector`, same four fields/tags; gains the empty check; the `n != 20`
  count assertion stays, so a silently skipped script is still caught.
- **hybrid:** `hybridFile` generalised into `readVectors[T]`; the two call sites (TestHybridVectors, the seal test with
  its `len(file) != 1` assertion) use `rawVectors` with the same result type. RULE_A line and `func after` unchanged.
- **Errors name the file:** every `Fatalf` in `readVectors` carries `name`; TestLoadVectorsFailures proves it for
  missing, malformed, wrong-shape, empty and key-less files, and loader-mutants proves the test sees the regressions.
- **No subtest silently skipped:** the `vectors` criterion requires a pass event and at least one subtest for each
  runner (TestInviteV2CryptoVectors has none by design), and the runners' own filters (`decoder` checks) are those of
  the base. `readJSON` (testdata only) is unchanged.
- **failRecorder:** embeds a nil `testing.TB`; `readVectors` calls only `Helper`, `Fatal(f)` (overridden), so no nil
  call; `runtime.Goexit` runs in the helper goroutine, never in the test goroutine; the real `t` is used only after
  `wg.Wait()`. Sound.
- **TestVectorsReadOnlyThroughLoader:** `exec.CommandContext` under `t.Context()` with a one-minute bound; output
  printed on failure. Sound (needs `go` on PATH, which every `go test` run has).

Style: doc comments on every new identifier, `testing.TB` for helpers, generics where the shape varies, `t.Context()`;
gofmt and golangci-lint clean. No finding left open.

Code verdict: ACCEPT

## Delta: loadercheck in-package tests (after `done` step 6)

`mise run done -- CV1 --skip-gate` step 6 found the measurement of `protocol/cmd/vectors/testdata/loadercheck` void
(gremlins: 0 killed, 0 lived, 86 not covered). Cause: the checker had no test in its own package; it ran only through
`go run` from `loader_test.go` and the gate's `structure-mutants`, which gremlins' coverage cannot see. Fix: `main`
delegates to `run(args, stdout, stderr) int` and `checkDir` over a `checker` value (no package-level findings; same
output, order and exit codes 0/1/2), and `main_test.go` holds 52 rule-named table cases (R1-R6 caught, accepted forms
clean, the real `protocol/cmd/vectors` tree clean, the `run` contract). Gremlins as `done` runs it: 84 killed, 0 lived,
1 not covered (a package-level string concatenation), efficacy 100 %. Written by an Orca worker (Claude Opus) from a
stalled Codex draft; reviewed by Codex (no regression, simplify suggestions all « keep »). Every CV1 criterion except
`github` and `simplify-report` re-run: exit 0.
