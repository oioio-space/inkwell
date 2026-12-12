# E2E4 — the e2e shards keep their margin (standard tier)

## Need

`main`'s CI after QB1 (run 48932884967) ran past shard 1's 35-minute job timeout. The rerun passed with one flaky
test and 30.6 minutes of tests. Measured (evidence in `~/inkwell-archive/2026-12-12/e2e-shard1/`):

- the day's GitHub hosts for shard 1 were slower before any app code ran: the build took 95 s instead of 66 s and
  container start 42 s instead of 27 s, on two hosts; shard 2 was unchanged (14.0 min). QB1 is not the cause;
- `SHEET-MU-02 same row…` spent 17 s of its 30 s budget on `both()` (two windows 4 + 6 s, pairing 3 s, table 2 s),
  then ran out in its third convergence. Both attempts of the first run and the first attempt of the rerun timed out;
- shards are unbalanced: shard 1 ≈ 24 min, shard 2 ≈ 14 min (runs 48922309159, 48914646848). CI3f's cap of ≤ 25 min
  per shard (`docs/plans/2026-11-30-ci3f-e2e-shards.md`) is already at its limit on a normal day.

Two root causes, each fixed where it lives; no timeout is raised (CLAUDE.md, golden rule).

## R1 — a SHEET-MU test pays the whole two-person setup inside its own budget

Each of the five SHEET-MU tests calls `both()`: it opens two windows, pairs them and seeds the sheet, roughly 15 s of
a 30 s test. The scenarios then get what is left. **Fix:** the SHEET-MU tests that keep both people present share one
pair through a worker-scoped fixture (`test.extend<{}, { pair: … }>`, `{ scope: "worker", timeout: <measured> }`).
With `workers: 1` the fixture opens and pairs the two windows once and every test of the group reuses them. When a
test fails, Playwright discards the worker and the next test gets a fresh pair. Nothing cascades, and a retry
starts clean. Serial mode was set aside: a failure skips every later test of the group. A `beforeEach` brings both
people to a known sheet: `setText(alice, SEED)`, then a wait until Bob's text equals Alice's, and both pages open.
Tests that end a person's presence (SHEET-MU-01b closes Alice) live in a second `describe` with their own `both()`.
Multi-scenario tests are split one scenario per test, keeping each title's `SHEET-MU-nn` prefix and adding a letter.
That way a failure names its scenario and each scenario has the whole budget.

Sources: Playwright « Fixtures » (worker-scoped fixtures, their own timeout: https://playwright.dev/docs/test-fixtures#worker-scoped-fixtures),
« Parallelism » (a failing test restarts the worker; serial mode skips the rest:
https://playwright.dev/docs/test-parallel#serial-mode). `test.slow()` on the sibling test is the same symptom silenced by
tripling a timeout. It goes too once its scenarios are split.

## R2 — shards are assigned by test count, not by duration

With `fullyParallel: false`, Playwright gives whole files to shards (https://playwright.dev/docs/test-sharding).
`sheet.spec.ts` alone takes about 5 minutes, and its file mates bring shard 1 to 24 minutes while shard 2 has 14.
CI3f set aside a duration-balanced list « until an imbalance is measured ». It is now. Third-party orchestrators
(Currents, `@flakiness/playwright` `shardBalancing`, nsxbet/playwright-orchestrator) need an account or a
dependency. Playwright 1.64 has `--test-list <file>` natively.

**Fix:** `scripts/e2e_shards.py` assigns whole files to shards by measured duration, longest first onto the
least-loaded shard (LPT, within 4/3 of optimal: Graham 1969). The durations are WebKit's (CI's only project),
per file, in seconds, in `frontend/e2e/durations.json`, refreshed by
`scripts/e2e_shards.py --record <playwright JSON report>`. CI lists the whole suite (`playwright test --list`, no
shard), the script writes its shard's file list, and Playwright runs with `--test-list`. Config sharding is not
used in CI then: `INKWELL_E2E_SHARD` stays for a local run only. Mixing it with `--test-list` would shard twice. A spec file missing from `durations.json` is
assigned with the median duration and reported. A list that is not the exact partition of `playwright test --list`
stops the run (fail closed, like `INKWELL_E2E_SHARD`). Order inside a file is kept.

## Proof (gate `gates/E2E4.toml`)

- `sheet-mu`: the SHEET-MU group passes 3 times in a row locally (`--repeat-each 3`). Every test's measured duration
  is ≤ 50 % of its budget, read from Playwright's JSON report: a local proxy for the loop; the measure that counts is `github`.
  No `test.slow()` and no raised timeout in `sheet.spec.ts`.
- `shards-py`: tests of `scripts/e2e_shards.py`: a partition (disjoint, union = input), LPT on a known case, an
  unknown file falls back to the median, a malformed shard fails.
- `partition`: for the real suite, the two lists are disjoint, their union is `playwright test --list`, and the
  predicted loads differ by ≤ 20 %.
- `github`: a candidate run on GitHub. Both e2e jobs are green, each ≤ 22 min, they differ by ≤ 5 min, and no test is
  flaky.
- `lint`, `pregate`, `fe` (Biome, svelte-check).

## Out of scope

Other flaky WebKit tests on `main` (none in the last three runs). A third shard was set aside here (« not needed
once the load is balanced »); E2E4a's measure refuted it (next section).

## E2E4a measured: two shards are not enough (2026-12-12)

E2E4a's balancing works: with CI's durations (`--record` from run 48971222106) the plan predicts 1226 s and 1222 s.
But the suite is 41.4 min of Playwright time on one GitHub host (run 48971222106: 16.5 + 24.9 min), and the next run
(48975597054) landed on a slow host: its build took 94 s instead of 66 s, the CPU-bound tests ran about 1.45 times
slower (`ux/elements.spec.ts` 442 → 647 s), shard 1 took 25.4 min of Playwright (predicted 20.4) and 29.7 min of job,
and shard 2 was cancelled at the 35-minute cap with SHEET-MU failures. Two shards cannot hold the 20-minute bound on
such a host, so E2E4a's gate cannot pass by design; it is not rerun in the hope of a fast host.

**E2E4a2** replaces it: the same balancing over three shards (`ci-e2e-1` to `ci-e2e-3`), the same bounds (25 min per
job, 20 min of Playwright per shard, 5 min between shards), gate `gates/E2E4a2.toml`. Predicted loads with CI's
durations: 814, 817 and 817 s (13.6 min; about 16.7 min on the slow host). The extra shard pays one more build and
setup (~3.5 min of runner time); Actions minutes are free on this public repository. Four shards would put the largest
file (up to 647 s) above the mean load. Shrinking `ux/elements.spec.ts` (a quarter of the suite) is a test-cost
question for its own block, not a way to meet this bound.

The first three-shard run (48980789020) held every job cap but spread 7.4 min (18.0, 10.6, 14.7): the single
recorded run was an outlier for the two heaviest files. Durations now keep the last five samples per file and weigh
their median, as timing-based splitters weigh history (CircleCI `--split-by=timings`, Knapsack Pro, pytest-split).

## E2E4a2 measured: the host, not the plan, spread the shards (2026-12-12)

E2E4a2's run 48993016495 held every job cap (19.0, 22.9, 17.7 min) but its Playwright times spread 5.2 min (880, 1120,
813 s; `gates/E2E4a2/MEASURE.md`). Against the medians the plan predicted 868 s each; shard 1 ran 1.01 times that,
shard 3 0.92, and shard 2 1.27 on every one of its files. GitHub's hosted runners mix CPU models (RunsOn lists several
EPYC generations behind the same label, https://runs-on.com/benchmarks/github-actions-cpu-performance/; CodSpeed saw
a run land on a different CPU, https://codspeed.io/blog/unrelated-benchmark-regression), and this suite ran 1.27 to
1.45 times slower on a slow host (runs 48975597054, 48993016495). A balanced plan cannot remove that: the spread one
run shows is about the host spread times the shard load, 0.35 x 14.5 min = 5.1 min with three shards, and the slow
host also brings a three-shard load to 1.45 x 14.5 = 21 min, past the 20-minute cap.

**E2E4a3** shrinks the load, not the bounds: four shards (`ci-e2e-1` to `ci-e2e-4`), 11.4 min each with CI's durations
(E2E4a2's three reports recorded), so 4.0 min of spread for the same host spread and 16.5 min on the slowest host
seen. `ux/elements.spec.ts` (about 650 s) now fits under the mean load; five shards would leave it alone above the
others. Each e2e job logs its CPU model (`/proc/cpuinfo`), and the gate reports it, so a future host-made spread is
shown, not supposed. Gate `gates/E2E4a3.toml`.

## Depends on FM1 (measured 2026-12-12)

Local WebKit baseline of the SHEET-MU group alone (`e2e:webkit -- e2e/sheet.spec.ts -g SHEET-MU`, main 9d43576):
SHEET-MU-01 failed: Bob's file list never shows `sheet.csv` after his first join (`showAsTable`, 20 s). SHEET-MU-01b
took 10.1 s, SHEET-MU-02 (three scenarios) 23.8 s, that is 79 % of its budget even here, SHEET-MU-02 (four scenarios,
under `test.slow()`) 36.3 s, SHEET-MU-03 11.0 s. The group passes in the full suite only because earlier tests of
the file already made `sheet.csv` reach Bob: that is FM1's defect (PROGRESS, FM1). The shared pair of R1 is a first
join, so R1 waits for FM1. R2 keeps each file's order and does not.
