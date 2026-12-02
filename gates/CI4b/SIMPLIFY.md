# /simplify — CI4b

Diff: worktree CI4 against main a2ab83f (`.github/workflows/ci.yml`, `.github/ci-host/*`, `.github/actions/apt-packages/`
and `.github/apt/` removed, `scripts/test-pkgs.sh`, `scripts/test_pkgs_test.py`, `scripts/cover.sh`,
`scripts/cover_test.py`, `scripts/ci_image.py`, `scripts/ci_image_test.py`, `scripts/gate-guard.py`, `scripts/ci-apt.sh`
and `scripts/ci_apt_test.py` removed, `scripts/clean-artifacts.sh`, `mise.toml`, `.env.reference`, `.gitignore`,
`gates/retired.txt`, `gates/guard-overrides.json`, the plan, `gates/CI4b/*`). The gate is `gates/CI4b.toml` (frozen,
untouched).

Reviewer: Opus (the review that counts, 2026-12-02), on a Sonnet draft; fixes applied by the reviewer.

## Applied
- **gate-guard.py, the loosening removed.** The draft accepted any missing script « that appears only inside quotes »
  (`only_quoted`), in the self-test and in the base guard's dependency closure; `bash "scripts/x.sh"` would have passed,
  and the base guard dropped retired gates from its closure. Replaced by the narrowest rule that keeps CI4b's `removed`
  proof (`designed_absences`): a missing script is accepted in a live gate only if that gate is the block named on the
  retired lot's line (`CI3h  # CI4b: …`), the retired gate names that script, and every mention is a whole quoted
  literal. `retired_lots` now returns `{lot: block}`. `dependencies()` and `run()` are back to main's code: the removal
  shows as base-guard findings, overridden one by one. Named self-test case `absence assertions: pass` (the pass, and
  refusals for another gate, a call, quoted and called, a script the retired gate never named, a line without a block);
  `retired gates: pass` keeps its three cases. Duplicate mentions are reported once (`dict.fromkeys`), found by the new
  case.
- **test-pkgs.sh could print an empty list.** With a failing or empty `go list $INKWELL_HOST_TESTS`, the awk read the
  module list as the host list and printed nothing, exit 0; the repository root has Go files (`catalogs.go`,
  `inkwell.go`), so `test:ci` would have tested the root package alone and passed. Now both lists are read first
  (`set -e` stops on a failure), an empty host list fails by name, and `grep -vxF` takes the difference. `test:ci` runs
  `pkgs="$(./scripts/test-pkgs.sh)" && …` so a failure stops the task. Test
  `test_ci4b_test_pkgs_refuses_a_host_list_that_matches_nothing`, red first (2 of 2 subtests), then green.
- **cover.sh merged a stale host profile locally.** It added `coverage.host.out` whenever the file was there; a stale one
  would lift a package a local run left below 85 %. Now only a split run (`INKWELL_HOST_TESTS` set) reads it, and then
  requires it. Test `test_ci4b_cover_ignores_a_stale_host_profile_without_split`, red first, then green.
- **ci.yml, the coverage job's downloads.** `pattern: go-test-json-*` with `merge-multiple` also took sandbox-stock's and
  sidecars-arm64's `go-test.json`, from jobs `coverage` does not wait for (a race on the same file name). Now two
  downloads by name, `go-test-json-checks` and `go-test-json-tier-n`.
- **Plan.** §1 records why `-coverpkg=./...` on the bare host builds no GTK (Go's source and a measurement); §3 records
  the absence rule and the 26 base-guard findings with their judgement.

## Set aside
- The zizmor `unpinned-images` suppression on the three `image: ${{ needs.ci-image.outputs.image }}` lines: kept.
  Without it zizmor 1.31.1 reports the three lines (checked on a copy without the comments): it cannot resolve an
  expression. The reference is the digest of `.github/ci-image-pin.env`, verified by the `ci-image` job (verify-pin, two
  attestations, the inputs label) before any container job starts, and `ci_image.py check` refuses any literal image in
  ci.yml, so the expression is the only form the pin can take.
- A shared YAML anchor for the container block, a composite action for the `ci-image` verification, one loop over the two
  predicates: the frozen gate reads each job's own text and each `--predicate-type` literal.
- Uploading `coverage.protocol.out` to Codecov: only `coverage.out` went before; `coverage.host.out` joins it as the host
  packages' share of what `coverage.out` held.
- Dropping retired gates from the self-test's dependency closure (kept from the draft): a retired gate runs nothing, and
  the base guard, which protects what gates run, keeps them.
- A `PROGRESS.md` or `docs/exigences.md` edit: the integrator's (step 7 of the definition of done).

## Verified
- **The 26 base-guard findings** (`python3 scripts/gate.py --base-guard`, now `gate guard: pass`), each judged a
  consequence of the plan and overridden with its reason, decision the plan; none reverted:
  - planned in §3: `scripts/ci-apt.sh` and `scripts/ci_apt_test.py` (dependency changed), `scripts/cover.sh`,
    `scripts/ci_image.py`, `scripts/gate-guard.py` (dependency and machinery), mise tasks `test:ci`, `test:py`,
    `e2e:build`, `test:ci`'s timeout expression, `ci.yml`'s `timeout-minutes`;
  - the draft's 17 unlisted, all legitimate: mise task `ci:checks` (same set of tasks, split); `test:py`'s run line as a
    timeout expression (`timeout 300` and `timeout 120` unchanged, test list changed); 3 timeouts of the deleted
    `ci-apt.sh` and 6 of the deleted `ci_apt_test.py`; `ci_image_test.py` (named tests, additions only);
    `clean-artifacts.sh` (`go-test.*.json`); the new `cover_test.py` and `test-pkgs.sh` the frozen gate names.
  - `ci.yml` caps: every existing cap unchanged (checks and ci 35, netsim 50, tier assertion 3, formal 45/5, arm64
    25/20, sandbox-stock 30/5/1/20); new jobs ci-image 10, sandbox-tier-n 30 (fetch 5), coverage 15.
- **`-coverpkg=./...` in sandbox-tier-n needs no GTK.** `go test` selects covered packages among the tested packages'
  dependencies (`load.SelectCoverPackages(…, load.TestPackageList(…))`, go1.27.4 `cmd/go/internal/test/test.go`); the
  host test graph's cgo packages are `net`, `os/user`, `runtime/cgo`, none with pkg-config. Measured with an empty
  `GOCACHE` and `PKG_CONFIG=/bin/false`: the host packages' tests with `-coverpkg=./...` build and run (exit 0);
  control `go build ./cmd/inkwell` fails on wails' pkg-config (exit 1). The coverage proof holds: both profiles are
  atomic, `cover.sh` sums counts per block, and the union of the two runs' dependency graphs is the graph of `./...`.
- **ci.yml read in full:** top permissions `contents: read`; `ci-image` exactly contents and attestations read, every
  other job at most contents read; no `id-token`, `packages` or `credentials`; every action pinned by SHA; no apt in
  any job; the `ci-image` job prints one `ci-image: verified <predicate> <D> ref=<ref>` line per certificate and checks
  the label; the image (`.github/ci-image/Dockerfile`) gives pwuser (1001) passwordless sudo, `kmod`, `strace`, `jq`.
- **Criteria run from the worktree root:** `ci-workflow`, `split`, `removed`, `retired`, `guard-tests`,
  `simplify-report` exit 0; `mise run lint:actions`, `lint:yaml`, `lint:sh`, `lint:env` exit 0; `mise run test:py` exit
  0 (126 + 366 tests, `retired gates: pass`, `absence assertions: pass`, `gate guard self-tests: pass`). `github` needs
  the candidate run.
- **TDD:** the reviewer's three new tests were seen red before their fix; the draft's red-first claims (ci_image_test
  `test_ci4b_*`, cover_test, test_pkgs_test, the self-test) were not replayed.
