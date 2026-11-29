# CI3c — smart test caching: make Go's own test cache hit, add no verdict cache

Block CI3c, light tier (tooling), slice of CI3 (`PROGRESS.md`). Requirement W89 (2026-11-29): optimise the tests with smart
caching. It was to extend CI3b (`docs/plans/2026-11-24-ci3b-formal-cache.md`, `scripts/formal_cache.py`) to the pure test
checks, each kept **only on a measured gain** (§ 6). Never cached: netsim, e2e, native measures, vulnerability scans,
inventory (outside world). The first draft (Sonnet) was reviewed against the code, `go help test` and the Vitest docs, then
step 0 was measured; the outcome is a single root-cause fix and **no new verdict cache** (§ 1, § 7). What the review
changed is listed at the end.

## 1. Candidates and step 0 (measured, 2026-11-29, worktree at `915c25c`, each run its own `heavy.sh --exclusive` job)

| Check | Measured | Sound key | Replayed hit rate (last 60 commits of `main`) | Verdict |
|---|---|---|---|---|
| Go, `mise run test` leg 1 (`gotestsum -- ./...`) | cold 89.0 s; warm 84.0 s: **21 of 30 packages `(cached)`, 7 never** (`internal/app` 80 s, `internal/sidecar` 43 s, `internal/typst` 20 s, `internal/instance`, `cmd/inkwell`, `internal/language`, `tools/archexec`) | Go's own (binary, cacheable flags, env vars read, files opened in the module) [1] | 48/60 commits change no Go file | **fix the root cause** (§ 2) |
| Go, `protocol` leg (`go test -race ./...`) | cold 120.3 s, warm 0.15 s, every package `(cached)` | Go's own | — | already optimal, nothing to do |
| Go, `test:ci` (`-covermode=atomic -coverpkg=./... -coverprofile`) | 110.6 s, then 97.7 s: the same 21 packages cached, the same 7 not | Go's own | — | the coverage flags do **not** defeat the cache; same fix |
| svelte-check (`fe:check`, 2nd leg) | 4.8 / 4.6 / 4.7 s (883 files) | frontend tree + bindings + 3 files of `internal/bridge/testdata` reached by imports + installed lockfile + Node | 44/60 | **dropped**: ≤ 4.7 s per hit does not pay for a key over 655 files, a wrapper and its tests |
| Vitest (`fe:check`, 3rd leg) | 323.2 / 322.7 / 322.9 s; Vitest's own caches change nothing | the tests read files across the repo (`docs/**` via `markdown-corpus.txt`, `docs/design/spec.md`, protocol vectors, `node_modules` sources), env (`CI`, `INKWELL_E2E*`, `INKWELL_PERF*`, `INKWELL_PROTOCOL_STEP`), and fast-check draws new seeds: the only sound key is « every non-Go file » | 7/60 (12 %) | **dropped**: below the 30 % floor; a per-file purity scan cannot see dynamic `readFileSync` paths, so it would not be sound |
| gremlins on `protocol/*` | `protocol/syncack`: 25.8 s | the package's `go list -deps -test` closure, `go.sum`, gremlins, flags | the package is touched by its own block (3/30 commits), so a hit needs a re-`done` without a change to it | **dropped**: tens of seconds per hit, rare hits |

Go's cache is content-addressed already (an action ID over the test binary, the cacheable flags, and the env vars and
in-module files the test read [1]); it is not reimplemented. Vitest has no result cache: its `cache` stores per-file
outcome and duration to run failed and slow files first and to serve `--last-failed`, `--changed` follows git, and
`experimental.fsModuleCache` (already on in `frontend/vite.config.ts`) caches transforms, not verdicts [2].

## 2. Root cause of the 7 uncached packages, and the fix

**Cause.** `scripts/heavy.sh` gives every job a fresh `TMPDIR` (`mktemp -d inkwell-job.XXXXXX`, 2026-11-23, so that a killed
job's scratch is cleaned up). Go's test cache keys a result on every environment variable the test reads [1], and
`os.TempDir()` / `os.MkdirTemp("", …)` read `TMPDIR` (`internal/typst/helper_test.go:29`, `internal/app/preview_test.go:191`,
`internal/sidecar/launch_linux.go:230`, `internal/instance/runtime_unix.go:18`, …). A value unique to each job is a miss on
every run. **Proof:** `go test ./internal/typst ./internal/language` twice under `heavy.sh`: ran twice (16.1 s, 16.2 s,
`GODEBUG=gocachetest=1`: « test output not found » for a new input ID); twice with one fixed `TMPDIR` (same cgroup cap):
16.0 s, then `(cached)` for both.

**Fix** (`scripts/heavy.sh`, `job_tmpdir`): the job's `TMPDIR` is named after the slot it holds,
`$TMPDIR_parent/inkwell-slot.<0|1|all>`, created 0700, emptied when a job takes the slot and removed when it ends. The slot
lock already guarantees that one job at a time uses that slot, so one name per slot keeps the isolation and the cleanup of
2026-11-23. The unique `inkwell-job.*` folder stays (i) when `INKWELL_TEST_NO_CACHE=1` or `INKWELL_FORMAL_NO_CACHE=1` —
`scripts/gate.py` sets both for every criterion, so a gate never reuses a Go result through `TMPDIR`, as before — and (ii)
when the slot folder is a symlink, not owned by the user, or still locked by a process left from a killed job (never
emptied then). In CI `heavy.sh` sets no `TMPDIR` (unchanged).

Alternatives weighed: one shared `TMPDIR` for every job (as plain `/tmp`) loses the exact cleanup of a killed job, since
a folder can then only be swept by age, and a gate runs for hours; rewriting the tests to `t.TempDir()` (which reads the
stable `GOTMPDIR`) does not cover production code under test that calls `os.TempDir()` (`internal/instance`,
`internal/sidecar`), and a new test would silently reintroduce the miss; `-count=1`-style flags only disable. A name per
slot removes the cause where it is created.

Limits, stated: a job in slot 1 or an exclusive one keys under another `TMPDIR` than slot 0, so the first run in each slot
fills its own entries; `mise run test` alone takes slot 0. The protocol packages were already reused inside gates by Go's
cache (they never read `TMPDIR`); that is unchanged and out of this block.

## 3. Tests (`scripts/heavy_tmpdir_test.py`, in `test:py`)

Two jobs of one slot see the same folder, 0700, emptied of a stale entry, removed at the end; slot 0, slot 1 and the
exclusive job see `inkwell-slot.0`, `.1`, `.all`; `INKWELL_TEST_NO_CACHE=1` and `INKWELL_FORMAL_NO_CACHE=1` give a unique
`inkwell-job.*` each time (`""` and `"0"` do not); a symlinked slot folder is never used and its target is untouched; a
folder locked by a leftover process is neither used nor emptied; `gate.py` sets `INKWELL_TEST_NO_CACHE=1`. Red on the
unpatched `heavy.sh` (3 of 5); hand mutants of the patch (ignore `INKWELL_FORMAL_NO_CACHE`, drop the symlink check, skip
the emptying, one folder name for every slot, skip the folder lock) each turn it red, before and after `/simplify`.

## 4. Rollout

One commit: `scripts/heavy.sh`, `scripts/heavy_tmpdir_test.py`, `scripts/gate.py` (`INKWELL_TEST_NO_CACHE`), `.env.reference`,
`mise.toml` (`test:py` list), this plan, `gates/CI3c/SIMPLIFY.md`. The shared `verdict_cache.py` extraction and the
svelte-check wrapper were written in TDD, then deleted with the checks that did not pass § 6 (a module with no second user is
not kept « for later ») [obsolete: deleted, § 6]. Nothing changes on GitHub: CI already restores `~/.cache/go-build` (test results included).

## 5. (removed: GitHub verdict restore — no verdict cache is kept)

## 6. Measurement (keep only on a real gain)

Rule (corrected, see end): keep iff a hit saves ≥ 30 s, the replayed hit rate over recent commits is ≥ 30 %, the fill run costs
≤ 3 % more than today, and every § 3 test and mutant is red-then-green. Protocol: `gotestsum --format pkgname -- ./...`, each
run its own `heavy.sh --exclusive` job, interleaved; **A** = today (`INKWELL_TEST_NO_CACHE=1`, unique `TMPDIR`), **C** = after,
nothing changed, **D** = after a comment appended to an `internal/app` source file (sources rebuild, the test binary is identical).

Results (2026-11-29, 11:07-11:33, 20 CPUs, load ≤ 5 at each start; seconds are gotestsum's own total, the slot wait
excluded; raw logs in the session scratchpad, `m0/` and `m1/`):

| Run | Seconds | Packages run (of 30) |
|---|---|---|
| A, today, 3 runs | 85.3 / 80.0 / 80.4 (median 80.4) | 7: `internal/app` 76-80 s, `internal/sidecar` 42-43 s, `internal/typst` 18-19 s, `internal/instance`, `cmd/inkwell`, `internal/language`, `tools/archexec` |
| C, after, each run just after an A | 78.4 / 78.1 / 79.6 | 5 (`cmd/inkwell`, `internal/language` now reused) |
| C, after, consecutive | 10.3 | 1 (`internal/transport`, 0.6 s) |
| D, after, 3 runs | 9.9 / 10.2 / 10.3 | 1 (`internal/transport`) |

Reading: a repeated `mise run test` (first leg) goes from **80.4 s to 10.3 s (−70 s, −87 %)**; what remains is the build
check and the replay. The C-after-A rows are an artefact of interleaving: Go keeps one input list per test binary, the
last run's, so a run with the bypass (a unique `TMPDIR`) costs the next normal run one rerun of the packages whose list it
changed — reproduced on `internal/typst`: 16.4 s, `(cached)`, bypass 16.1 s, 16.1 s, `(cached)`. A gate between two local
runs therefore costs one rerun, then the reuse resumes. The fill run is today's run (no extra work: `heavy.sh` adds a
`mkdir`, a `find` and a lock, milliseconds). Hit rate: 48 of the last 60 commits of `main` change no Go file, and every
repeated run on an unchanged tree hits. Kept: **the `heavy.sh` fix** (≥ 30 s per hit, ≥ 30 % hit rate, no fill cost,
§ 3 red-then-green). Dropped: every verdict cache (§ 1). The `protocol` leg was already 0.15 s warm and is unchanged.

## Sources

1. Go, `go help test` (go1.27.4, « In package list mode only, go test caches successful package test results … the flags on
   the command line come entirely from a restricted set of 'cacheable' test flags, defined as -benchtime, -coverprofile, -cpu,
   -failfast, -fullpath, -list, -outputdir, -parallel, -run, -short, -skip, -timeout and -v … Tests that open files within the
   package's module or that consult environment variables only match future runs in which the files and environment
   variables are unchanged … The idiomatic way to disable test caching explicitly is to use -count=1 »):
   https://pkg.go.dev/cmd/go#hdr-Test_packages and https://pkg.go.dev/cmd/go#hdr-Testing_flags
2. Vitest, `cache` (per-file results used to order runs and for `--last-failed`; folder from Vite's `cacheDir`):
   https://vitest.dev/config/cache ; CLI `--changed`: https://vitest.dev/guide/cli.html
3. Turborepo, Caching (inputs → hash → replay of logs): https://turborepo.com/docs/crafting-your-repository/caching
4. Bazel, Remote caching (action hash over declared inputs): https://bazel.build/remote/caching

## Review fixes (Opus, 2026-11-29)

1. **Go was not « already hit or defeated by `-coverpkg` »:** the coverage flags are build flags; `test:ci` results are cached
   (21/30 packages). What defeated the cache was `heavy.sh`'s per-job `TMPDIR`, an env input of every test that calls
   `os.TempDir`/`os.MkdirTemp("")` (§ 2) — not found by the draft, which planned an allow-list, a purity scanner and a
   second `go test` invocation around a `-count=1` that `mise run test` does not even pass.
2. **The Go purity scan (`testpurity.py`, `cache-pure.toml`) is dropped:** Go already tracks env and in-module files; a
   second, weaker model of the same facts adds risk, not safety.
3. **Vitest is not side-effect free per file:** tests read repository files through computed paths (`readFileSync` of
   names listed in `markdown-corpus.txt`, `process.cwd()/../docs/design/spec.md`), read env and draw random seeds. The
   draft's per-file purity scan could not see these; the only sound key (every non-Go file) hits 12 % of commits.
4. **svelte-check was estimated at 60-90 s; it takes 4.7 s.** The draft's key also missed the files outside `frontend/` that
   imports reach (`internal/bridge/testdata/*.json`).
5. **The keep rule « ≥ 60 s or ≥ 50 % of A » kept any tiny check** (50 % of 4.7 s); it is now an absolute saving per hit
   plus a hit-rate floor.
6. `formal_cache.py` runs under `python3 -I` (`tla-check.sh`), which leaves the script folder off `sys.path`: an extracted
   shared module would have silently disabled every TLA+ reuse (caught by `formal_cache_test`); moot now that nothing is
   extracted, recorded for whoever extracts it.
7. Gremlins: its mutant timeout is relative to a coverage run, and a block's own packages are, by definition, the ones it
   changed; the hit case is rare and worth tens of seconds.
