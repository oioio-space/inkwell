# CI3f — the WebKit end-to-end suite in two shards (light tier, tooling)

**Defect.** The `ci-e2e` job of `.github/workflows/ci.yml` has a 35-minute cap (`timeout-minutes: 35`). On main its
Playwright step took 28.8 min of a 31-minute job (run 46351908074: « 211 tests … 27.1m », 2 flaky tests passing on
retry), and on the UX1-0b candidate (run 46372247338, 227 tests) the job was cancelled at the cap, 32.9 min into the
step. **Root cause:** one runner plays the whole suite in series (`workers: 1`, `fullyParallel: false`: two real
instances are shared by every spec), so the job time is the sum of all specs, and every new spec or retried flake is
paid against the same cap. A higher cap only moves the edge, and it is forbidden (it silences the symptom).

**Rule.** The `e2e` part of the `ci` job is split into **2 shards**, one runner each, each with the same 35-minute cap
and its own two instances:
1. the matrix keeps `part: [checks, frontend, e2e]` and adds `shard: [1, 2]`, excluding the second shard of `checks` and
   `frontend` ([GitHub matrix `exclude`][gh-matrix]); the e2e jobs are named `ci-e2e-1` and `ci-e2e-2`, the others keep
   their names (`ci`, which frozen gates read, and `ci-frontend`);
2. the shard is passed to Playwright through one variable, `INKWELL_E2E_SHARD=<current>/<total>`, read by
   `frontend/playwright.config.ts` into its `shard` option ([TestConfig.shard][pw-shard]); a malformed value stops the
   run (fail closed, never a silent full or empty run), the empty string included (an empty `matrix.shard` gives
   « /2 »); unset means the whole suite, as before (local runs, gates);
3. the total in `INKWELL_E2E_SHARD` is the number of e2e shards in the matrix, one source for both: the gate checks it;
4. Playwright traces are kept per shard (`playwright-traces-<shard>`), since two uploads of one name collide.
5. `scripts/tla_shards_test.py` read the first `shard:` list of the whole workflow as the `formal-checks` matrix; it
   now reads that job only (found by the pre-push CI of the first candidate: `alloy` absent from `[1, 2]`).

Without `fullyParallel`, Playwright assigns whole spec files to shards ([test sharding][pw-sharding]), so a spec's
tests still share their instances in order, as today. A file-level split may be unbalanced; the measure is GitHub's:
the candidate run that merges CI3f must show each e2e job well under its cap (≤ 25 min, leaving the 10 minutes the
single job no longer had), and the gate reads them from GitHub's API.

**Alternatives set aside.** `fullyParallel: true` would split a spec's tests across runners although they rely on
the order and state of their two instances. Three shards would pay a third setup and app build (≈ 3 min) for headroom
two already give. A duration-balanced test list (third-party orchestrators) waits for a measured imbalance.

**Proof (gate `gates/CI3f.toml`).** Under WebKit's project, `playwright test --list` with shards 1/2 and 2/2 lists
disjoint sets whose union is the unsharded list, both non-empty; a malformed value (`0/2`, `3/2`, `a/b`, `1/0`) exits
non-zero; the workflow rule (matrix, exclusions, names, cap unchanged at 35, variable passed, total = matrix size,
per-shard artifact); `.env.reference` declares the variable; lints (YAML, actions, Biome); and `github`: the
candidate run of this tree (`gates/CI3f/GITHUB.md`), its four `ci` jobs green and each e2e job ≤ 25 min, which also
proves that each shard passes alone on fresh instances.

**Out of scope, filed.** Flaky WebKit specs on main hidden by `retries: 1` (PRS-37, PRV-108 in run 46351908074;
EX0b1-E1, PRV-105 in run 46372247338; foreign-project and history in 46341243258) → **E2E3**. UX1-0b-E1's new facts
on GitHub's runner (`gh-ubuntu26`) → **UX1-0b2**. The time-cap alert stays open in CI3.

[gh-matrix]: https://docs.github.com/en/actions/using-jobs/using-a-matrix-for-your-jobs
[pw-shard]: https://playwright.dev/docs/api/class-testconfig#test-config-shard
[pw-sharding]: https://playwright.dev/docs/test-sharding
