# CI3c — a content-keyed verdict cache for the pure test checks

Block CI3c, light tier (tooling), slice of CI3 (`PROGRESS.md`). Requirement W89 (2026-11-29): optimise the tests with smart
caching. It extends CI3b (`docs/plans/2026-11-24-ci3b-formal-cache.md`, `scripts/formal_cache.py`): same key idea, same
rules (green verdicts only, 7-day expiry, `reused <key>` line, gates always run in full), kept per check **only on a
measured gain** (§ 6). Never cached: netsim, e2e, native measures, vulnerability scans, inventory (outside world).

## 1. Candidates

A verdict is the pass/fail plus its summary line. Key = SHA-256 of canonical JSON of: schema, the cache module, the tool
versions (`mise.lock` digest and the tool's own `--version` text), the judging code, the run's arguments, and the content
hashes below (sorted). Durations: logs where one exists, else marked *est.* and replaced in step 0.

| Check | Depends on (key inputs) | Pure because | Today | Expected gain |
|---|---|---|---|---|
| svelte-check (`fe:check`, 2nd leg) | every file of `frontend/src`, `frontend/packages/**` (excluding `node_modules`), generated bindings (`fe:bindings` output, hashed from disk), `tsconfig.json`, `svelte.config.js`, `pnpm-lock.yaml`, Node and svelte-check versions | a type check reads only its project files; no clock, net or env | `fe:check` is 307 s in full (CLAUDE.md); svelte-check share *est.* 60-90 s | Go-only and docs-only commits (most of them) skip it |
| Vitest, side-effect-free files | per file: the file plus, in step 3, the whole frontend input set above (coarse), later its import closure; `vitest.config`/`vite.config.ts`; lockfile; Node version | file passes the purity scan (§ 2); seeds fixed, fake timers | 147 test files; Vitest leg *est.* 150-200 s | same skip; a changed file reruns only its slice once the closure key lands |
| Go tests, pure packages | Go's own cache already keys the test binary, its args, env vars it reads and files it opens inside the module [1]; the cache must not be defeated | only for packages in the allow-list (§ 2); elsewhere `-count=1` stays | 30 + 15 packages; `go test -race` of `protocol` *est.* 60-120 s | check first whether it is already hit (step 0): `test:ci` uses `-coverpkg=./...`, so one edit anywhere rebuilds every coverage binary |
| gremlins on `protocol/*` | package sources and tests, and the in-module packages they import (transitively, with `_test.go`), `go.mod`, `go.sum`, Go and gremlins v0.6.0 versions, `--workers`, timeout coefficient 10, `INKWELL_AS_LIMIT`, `memcap.sh`, the scoring code of `scripts/block_done.py`, efficiency threshold 95 | mutation depends only on that source closure; the mutant timeout is relative to a coverage run, so only a verdict that passed with ≤ 10 % timed-out mutants is stored | longest step of `done` (step 5), minutes to tens of minutes per package; step 0 reads `gates/*/SIMPLIFY.md` « mutation <paquet> » and logs | the largest per-hit gain; a re-`done` of an unchanged package costs seconds |

Go's cache is not reimplemented: it is content-addressed already (an action ID over binary, flags and the files and env
the test opened [1]). Only `-count=1` (which disables it) is removed where purity is proven. Vitest has no equivalent:
its `cache` setting stores timings and failed-first ordering, and `--changed` follows git, not content [2]; a hash of the
inputs, as Turborepo does for a task (inputs → hash → replay the stored log) [3], and Bazel for an action [4], fills the gap.

## 2. Proving « pure »

Two layers, both required: an explicit **allow-list** (`scripts/cache-pure.toml`: Go packages, Vitest globs) and a
**scan** that must find nothing denied in each listed unit; a package enters the list only with a clean scan, and the scan
runs in `test:py`, so a later edit that adds a clock or a socket turns it red.

- Go package (`scripts/testpurity.py`, uses `go list -deps -test -json`): the unit and its in-module dependencies,
  including `_test.go`, must not import `net`, `net/http`, `os/exec`, `syscall`, `plugin`, `database/sql`, nor mention
  `time.Now`, `time.Since`, `time.Sleep`, `time.After`, `time.NewTimer`, `time.Tick`, `rand` without a fixed seed,
  `os.UserHomeDir`, `os.TempDir`/`os.Getenv` of anything not declared in `.env.reference` (Go tracks env reads, [1]), nor
  `os.ReadFile`/`os.Open`/`os.Stat` of a path not under `testdata/` or `t.TempDir()`. Goroutine-timing tests fail the scan by
  the time rule. Cgo packages are never pure.
- Vitest file: the file and its relative-import closure must not mention `fetch`, `WebSocket`, `XMLHttpRequest`, `Worker`,
  `indexedDB`, `Date.now`/`performance.now`/`setTimeout` unless `vi.useFakeTimers()` is in the file, `Math.random`/
  `crypto.getRandomValues` unless seeded, `process.env`, `node:fs|net|child_process|os|http`, `navigator`, `localStorage`.

Default is « not pure » (rerun): an unlisted unit is never cached.

## 3. Invalidation, reuse line, bypass

- Any change of an input in the key is a miss. Toolchain: the key holds the `mise.lock` digest plus the tool's version text,
  so a Go, Node, pnpm or gremlins bump reruns everything; `pnpm-lock.yaml`/`go.sum` are inputs.
- Expiry: `INKWELL_TEST_CACHE_TTL_DAYS` (default 7), an expired entry is deleted, reuse does not refresh it (as CI3b).
- Only green verdicts are stored; atomic write; a failure, timeout or interrupt stores nothing.
- Output: the stored summary line(s) byte for byte, then `reused <12 hex>: <check name>` on its own line (the CI3b format).
- Store: `${XDG_CACHE_HOME:-~/.cache}/inkwell/test-verdicts` (`INKWELL_TEST_CACHE` overrides); on GitHub, `actions/cache`
  restore/save per leg with a per-run key and a prefix restore, as CI3b [5].
- Bypass: `INKWELL_TEST_NO_CACHE=1` skips lookup and store. `scripts/gate.py` `criterion_env` sets it next to
  `INKWELL_FORMAL_NO_CACHE` (a gate always runs in full, `done` step 6 included); `INKWELL_FORMAL_NO_CACHE=1` also implies it,
  one switch to remember. Any `-count=1` of a gate command is untouched.

## 4. Tests (`test:py`, new files added to its list)

`scripts/verdict_cache_test.py`: the key changes with each input (source file, `go.sum`, `mise.lock`, tool version, argument,
cache module); comments or an unrelated file do not change it; expiry; refusal of a bad key or an empty verdict; a failed run
is not stored; the bypass; the `reused` line; `gate.py` sets the bypass. `scripts/testpurity_test.py`: a fixture package per
denied item is rejected, a clean one accepted, a denied use in a transitive in-module dependency and in a `_test.go` is
found, the committed allow-list passes. **Mutants that key on too little** (in-process, as the model mutants of CI3b): each
replaces one part of the key code — drop the in-module dependency closure, drop `_test.go`, drop `go.sum`, drop the lockfile,
drop the `mise.lock` digest, drop the arguments, hash only the file names — and the suite must go red on every one; a mutant
that survives fails the suite. A mutant of the scanner (ignore transitive deps; ignore `_test.go`) is caught the same way.

## 5. Rollout (each step its own small commit, light tier, gate-less)

0. Measure: durations of the four checks (3 runs, `heavy.sh --exclusive`), whether Go already shows `(cached)` and what
   defeats it, and the **offline hit rate**: replay the last 30 commits of `main`, computing each key without running
   anything (share of commits where the key is unchanged). A check with a replayed hit rate below 30 % is dropped here.
1. Extract the generic parts of `formal_cache.py` (get, put, TTL, key, reuse line) into `scripts/verdict_cache.py`
   (formal keys change once, so one miss); add `INKWELL_TEST_NO_CACHE` to `gate.py`; § 4 first block.
2. svelte-check: a wrapper script run by `fe:check`'s `check` leg; simplest and most frequent skip.
3. Vitest: allow-list + scan, coarse key (whole frontend input set), then the import-closure key only if step 7 shows the
   coarse one misses too often.
4. Go: scan, allow-list, `-count=1` kept for unlisted packages only (two `go test` invocations in `test`); GOCACHE restore on GitHub.
5. gremlins on `protocol/*` inside `block_done.py` and `mutate:go`, keyed per package.
6. GitHub: restore/save of `test-verdicts` per leg.
7. Re-measure (§ 6) and delete the code of any check that does not pass.

## 6. Measurement protocol (keep only on a real gain)

Per check, machine at rest (`heavy.sh --exclusive`), runs interleaved, 5 repetitions each, median and spread reported (→ CI3) in
this file: **A** bypass (today); **B** cold (empty store: fill cost); **C** warm, nothing changed; **D** warm after a typical
change (a doc-only commit, a Go-only commit, a file of the check). Keep a check iff: C saves ≥ 60 s or ≥ 50 % of A; the
key computation is < 5 % of A; B costs ≤ 3 % more than A; the replayed hit rate over the last 30 commits is ≥ 30 %; and
every § 4 test and mutant is red-then-green. Otherwise remove it (the plan says so; no « kept for later »). GitHub is judged
the same way on the first two pushes after the merge, as in CI3b § 5.

## Sources

1. Go, `go help test` / `go help testflag` and cmd/go « Test caching » (cacheable flags `-timeout -short -run -parallel
   -v …`; a result is reused when binary, flags, env vars read and files opened are unchanged; `-count=1` disables it;
   files outside the module and the network are not tracked): https://pkg.go.dev/cmd/go#hdr-Test_packages and
   https://pkg.go.dev/cmd/go#hdr-Testing_flags
2. Vitest, `cache` config and `--changed`: https://vitest.dev/config/ and https://vitest.dev/guide/cli.html
3. Turborepo, Caching (task hash of inputs, replay of logs, `cache hit, replaying logs`):
   https://turborepo.com/docs/crafting-your-repository/caching
4. Bazel, Remote caching (action hash over declared inputs): https://bazel.build/remote/caching
5. GitHub, Dependency caching reference: https://docs.github.com/en/actions/reference/workflows-and-actions/dependency-caching
