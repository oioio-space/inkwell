# Prior-art audit of inkwell's tooling (2026-12-04, W92)

Scope: `scripts/`, `mise.toml` (87 tasks), `.githooks/`, `.claude/hooks/pre-commit-simplify.sh`, the Playwright
two-instance e2e harness, the netsim (`scripts/netsim/`) and SimNet (`frontend/src/net/simnet.ts`). Question asked for
each homemade piece: does an existing tool do it more reliably, faster, or with less code?

Measured context: since 2026-11-04, 145 of 467 commits (31 %) touched `scripts/`, `.githooks/`, `mise.toml` or
`.github/` (`git log --since=2026-11-04 -- …`), against the 20 % cap of method v2 rule 12. Each recommendation below
therefore has to either remove code or save measurable hours. Time savings are **estimates to be measured** before
adoption (rule 12: "gain démontré"); none is asserted as fact.

## Verdicts

| # | Piece (what it does) | Best alternatives | Verdict | Expected gain / cost / risk |
|---|---|---|---|---|
| 1 | **pre-push → `mise run ci`** (≈ 30 min, see the hook's own comment) on every push, even when the exact tree already passed `done` or a gate | Content-keyed task caching: mise `sources`/`outputs` [1], Nx/Turborepo/Bazel action caches; inkwell's own `formal_cache.py` already proves the pattern | **ADOPT-PART** | Key a verdict on `git write-tree` + pinned tool versions; a push whose tree already has a green `ci:core` verdict runs `pregate` only. Gain: ≈ 30 min per redundant push (est. 3–8 h/week). Cost ≈ ½ day (reuse `formal_cache.py`'s store/TTL). Risk: a cache hit hiding an environment drift — bounded by the 7-day TTL and GitHub CI, which always runs in full |
| 2 | **`port-worktree.sh`** (patch from a worktree, 3-way applied on main) exists only because `.claude/hooks/pre-commit-simplify.sh` resolves the repo from the session `cwd` (`hooklib.sh:17`), so a commit in a worktree is judged against main's index | Plain git: commit on the block branch, `git rebase main`, `git merge --ff-only`; worktree managers (worktrunk [2]) assume exactly that flow | **REPLACE** (root cause) | Make the Claude hook resolve `git -C <dir>` / leading `cd <dir>` (or defer to the git-native `.githooks/pre-commit`, which already reads the marker from the right `$GIT_DIR`). Removes a whole class of losses (W80/W81 lost in 4e9f833) and manual union conflict resolution. Cost ≈ 2 h + a hook test. Risk: low; the rule "only the integrating session commits" is unchanged |
| 3 | **`candidate.sh`** pushes one branch per CI run because `ci.yml` concurrency is `${{ github.workflow }}-${{ github.ref }}` with cancel-in-progress | GitHub concurrency groups keyed on `github.run_id` for `workflow_dispatch` [3] | **ADOPT-PART** | `group: …-${{ github.event_name == 'workflow_dispatch' && github.run_id \|\| github.ref }}`: N runs on one candidate branch, no branch fan-out nor cleanup pushes (the pre-push deletion special case of 2026-11-24 becomes moot). Cost: 1 line + simplify the script. Risk: none for push runs (unchanged group) |
| 4 | **Code-mutant catalogue** (`scripts/netsim/mutants.toml`, 885 hand-anchored entries: 250 Go, 150 Vitest, 7 Playwright; 207 KB) | Go: gremlins (already used in `done`) [4], go-mutesting v2 with `--min-msi` gates [5]; TS: Stryker + vitest-runner, **incremental mode** [6][7] | **KEEP + ADOPT-PART** | Keep the catalogue for *rule* mutants (each names the spec rule a test proves; no generator gives that). Add Stryker `--incremental` on touched TS modules to find generic survivors automatically instead of hand-writing operator-level entries. Gain: less anchor upkeep (est. 1–2 h/week), more mutants per hour. Cost ≈ 1 day (config + heavy.sh cap). Risk: Stryker on Svelte/browser-mode Vitest needs a trial on one package first |
| 5 | **`heavy.sh`** (flock slots, `systemd-run --user --scope -p MemoryMax`, `--exclusive` with load wait) | Raw `systemd-run` [8], GNU parallel `sem`, systemd **slices** with a shared MemoryMax [9], systemd-oomd | **KEEP + ADOPT-PART** | Already built on the standard primitives. Optional: put scopes in an `inkwell-heavy.slice` with a global budget (e.g. 16 G) so two small jobs plus one large one can coexist instead of fixed 2 slots × 8 G. Gain: shorter queueing (to measure: slot wait time is not logged today — log it first). Cost ≈ 2 h. Risk: a slice OOM kills the largest job, not necessarily the culprit |
| 6 | **`.githooks/pre-commit`** (janitor → gitleaks → gosec/govulncheck → Biome → style → `/simplify` attestation), sequential | lefthook (Go, `parallel: true`, `{staged_files}`, globs) [10][11]; pre-commit framework | **ADOPT-PART** | Run the four independent scanners in parallel (bash `wait` or lefthook); keep janitor first and attestation last. Gain = sum − max of the stage times (measure with `time`; est. 10–40 s per commit). Replacing the hook manager wholesale gains little: the attestation and pre-push netsim selector stay custom |
| 7 | **`gate.py` + `gate.sh` + `gate-guard.py`** (frozen gates run from merge-base, anti-weakening diff, resume, deferred ledger, deadlines) | Bazel/Pants test targets + remote cache; branch protection + CODEOWNERS; merge queue required checks [12] | **KEEP** | No off-the-shelf tool freezes acceptance criteria *before* code and refuses their weakening by an agent; CODEOWNERS presumes a second human. `--resume` is already a per-criterion action cache. Gap small, migration cost high |
| 8 | **`inventory.py`** (every open item tagged with a PROGRESS block: requirements, residuals, skips, ADR age, branches, worktrees, CI, deferrals) | todocheck [13], Ruff TD003 [14], forgejo-todo-checker | **KEEP** | Those only link TODO comments to an issue tracker; 1 of inventory's ~8 checks. Nothing covers ADR ageing, worktrees, CI state, deferral expiry |
| 9 | **`perf/regression.py`, `paired.py`** (interleaved same-session runs, benchstat significance, p95 limits) | github-action-benchmark [15], Bencher [16], gobenchdata, benchdiff | **KEEP** | Those store/chart series from noisy shared runners; ours does paired, interleaved measurement on one idle machine, which is the statistically stronger design. benchdiff ≈ a subset of `bench:compare` |
| 10 | **netsim `run.sh` + `topology.sh`** (rootless `unshare -Urnm`, nftables NAT, netem, two real Wails instances, relay) | Shadow (deterministic, runs real binaries) [17]; Toxiproxy [18]; Mininet/containerlab | **KEEP** | Shadow's syscall coverage does not reach WebKitGTK/Wails GUIs; Toxiproxy is a TCP proxy and libp2p uses QUIC/UDP and hole punching; Mininet/containerlab need root or Docker. Rootless namespaces + netem is the state of the art for this case |
| 11 | **SimNet** (in-memory seeded network, mulberry32 replay) | automerge-repo test adapters; fast-check `scheduler()` / `scheduledModelRun` + `commands` [19][20] | **KEEP + ADOPT-PART** | fast-check is already a dependency (`syncIndicator.model.test.ts`). Driving SimNet's delivery order through `fc.scheduler()` gives shrunk, minimal counter-examples instead of a raw failing seed. Gain: debugging time on convergence failures (reliability). Cost ≈ 1 day on one suite first |
| 12 | **Playwright e2e** (two real instances, `workers: 1`, 2 CI shards, `trace: retain-on-failure`, retries 1 on CI) | Built-in sharding + blob reporter + `merge-reports` [21] | **KEEP + ADOPT-PART** | Sharding is already native. Add `blob` reporter per shard and one merge job: one HTML report with traces instead of two `github` logs. Cost ≈ 1 h. Note: `retries: 1` can mask flakes — Playwright reports them as "flaky"; make CI fail on flaky (golden rule) |
| 13 | **`block_done.py`** (ordered definition of done) | mise task `depends` alone | **KEEP** | Its value is ordering + the "gate committed before code" and "SIMPLIFY newer than code" checks; ~200 lines |
| 14 | **`worktree.sh`** (worktree + trusted mise + linked secrets + sidecars + fe install) | worktrunk `post-create` hooks [2] | **KEEP** | Same steps would move into a `wt.toml`; adds a Rust tool for ~60 lines saved. Revisit only if #2 lands and worktrees multiply |
| 15 | **`review-or.py`** (one-shot OpenRouter review, cost + `finish_reason` checks, ZDR) | `llm` CLI + OpenRouter plugin | **KEEP** | ~140 lines that fail closed on empty/cut reviews and report real cost — the plugins do not |
| 16 | **`watch-log.sh`, `qpush.sh`, `scratch.sh`, `deadcode.sh`, `test-pkgs.sh`** | `tail -F \| grep`; `mktemp -d` + trap; x/tools deadcode (already wrapped) | **KEEP** | Each < 70 lines over standard tools; scratch.sh adds stale-lock reaping that `mktemp`+trap lacks under SIGKILL |
| 17 | **`netsim/affected.py`** (go list–based "does this diff touch netsim inputs") | Nx/Turborepo `affected`, Bazel `rdeps` | **KEEP** | Fails towards running; a monorepo tool for one selector is not justified. The same idea could extend to `test:ci` (`go list -deps` of changed packages) — candidate after #1, measured |
| 18 | **`gotestsum` (not used)** | gotestsum `ci-matrix` (timing-balanced shards), `--rerun-fails` [22] | **ADOPT-PART (matrix only)** | `ci-matrix` could balance Go test shards by past timings if CI Go time grows. Never `--rerun-fails`: it silences flakes (golden rule) |

## Notes

- **Ranking by expected weekly gain × reliability:** #1 (hours/week, every push) > #2 (removes a data-loss class and
  a script) > #3 (removes branch fan-out, one line) > #4 (mutant upkeep) > #11 (debuggability of convergence bugs) >
  #6, #12, #5 (minutes, polish). #7–#10 are the project's strongest pieces: no existing tool matches them.
- **Measure first** (rule 12): #1 needs the count of pushes whose tree already had a green verdict (from `gates/*`
  manifests and the push log); #5 needs slot-wait time logged by `heavy.sh`; #6 needs per-stage times.
- Every adoption is a tooling block with its own gate; #2 changes a Claude hook (CLAUDE.md « Pièges connus » entry
  on `port-worktree.sh` must then be retired per the CLAUDE.md coherence rule).

## Sources

[1] https://mise.jdx.dev/tasks/caching.html ·
[2] https://docs.rs/crate/worktrunk/0.55.0/source/docs/static/extending.md ·
[3] https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-workflow-concurrency ·
[4] https://github.com/go-gremlins/gremlins ·
[5] https://pkg.go.dev/github.com/jonbaldie/go-mutesting/v2 ·
[6] https://stryker-mutator.io/docs/stryker-js/incremental/ ·
[7] https://stryker-mutator.io/docs/stryker-js/vitest-runner/ ·
[8] https://wiki.archlinux.org/title/Control_groups ·
[9] https://docs.redhat.com/en/documentation/red_hat_enterprise_linux/10/html/managing_monitoring_and_updating_the_kernel/using-systemd-to-manage-resources-used-by-applications ·
[10] https://github.com/evilmartians/lefthook ·
[11] https://evilmartians.com/chronicles/lefthook-automate-your-git-hooks ·
[12] https://docs.github.com/en/enterprise-cloud@latest/pull-requests/how-tos/merge-and-close-pull-requests/troubleshooting-required-status-checks ·
[13] https://github.com/preslavmihaylov/todocheck ·
[14] https://docs.astral.sh/ruff/rules/missing-todo-link ·
[15] https://github.com/benchmark-action/github-action-benchmark ·
[16] https://raw.githubusercontent.com/bencherdev/bencher/main/README.md ·
[17] https://github.com/shadow/shadow ·
[18] https://github.com/Shopify/toxiproxy ·
[19] https://fast-check.dev/docs/advanced/race-conditions ·
[20] https://fast-check.dev/blog/2025/04/06/whats-new-in-fast-check-4-1-0/ ·
[21] https://playwright.dev/docs/test-sharding ·
[22] https://pkg.go.dev/gotest.tools/gotestsum
