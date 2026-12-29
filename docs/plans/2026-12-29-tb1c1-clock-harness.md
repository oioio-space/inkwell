# TB1c1 — the clock-bound measurement harness on the CI image, Python runner first

First sub-block of TB1c (`docs/plans/2026-12-22-tb1-clock-bounds.md`, « Slices » and « Measuring on the CI image »),
brought before TB2b on 2026-12-29 (`docs/autonomous-decisions.md`, « TB1c1 before TB2b »). Block TB1c1 of
`PROGRESS.md`; tier standard (tooling, no shared state, no protocol, no Go package).

## Need

TB1's rule (`docs/engineering-principles.md` § 0, point 5) lets a test assert a wall-clock bound only as a **declared**
liveness bound: a row of `testdata/clock-bounds.json` whose floor is computed from durations measured on the CI image,
with a host-to-runner factor measured on a CI run. The table is empty and the harness that measures (`scripts/clock_p99.py`,
slice TB1c) does not exist. Until it does, no new test may carry a bound: the ledger only shrinks (T1, T2, T3), so a new
test file with a `timeout=` is refused by `lint:clock`, and `timeout=None` or `timeout=0` are liveness sites too
(probed 2026-12-29 on a sketch). TB2b met the wall first: its wait module (`scripts/testwait.py`) needs unit tests, and
those tests are a new file with twenty bounds nobody can declare. TB2c (63 Python liveness sites in 44 ledger groups), TB1c (364 Go), TB1d
(752 TypeScript) all wait for the same tool. The order the TB1 plan gave (« the declarations, which need the harness »)
stands; what changes is which runner the harness serves first: Python, the cheapest to measure (a subject of
milliseconds, 999 runs in minutes), the one two queued blocks need now.

## Cause

TB1 shipped the rule, the census, the lint and the ledger, and left the harness to TB1c with Go first [done: this block, TB1c1, takes it with Python first]; TB2a added
the Python census; nobody noticed that the Python slice needs the harness *before* any Python test can be written under
the rule. The evidence schema, the statistics (Wilks for N ≥ 999, Cantelli for 99 ≤ N < 999), the factors (h measured,
c = 2) and the podman invocation (WC1h's run of the CI image under the runner's quota) are all specified in the TB1 plan;
this block builds them.

## Design

### `scripts/clock_p99.py`, three subcommands

- **`run`** (inside the image or any host): `--runner py --subject FILE[::TEST]… --runs N --out EVIDENCE.json
  --image DIGEST --cpus 4`. For each subject (a file with `::TEST` for one test, `::*` or no suffix for every test of
  the file), two series of N durations: **alone** (one process per run, the one test: `python3 -I
  scripts/clock_p99.py drive FILE Class.test`) and **package** (the whole file per run, `drive FILE *`, the subject's
  duration from that run's report). `drive` is the harness's own driver, a subcommand of the same script: it changes to
  the file's directory, puts it first on `sys.path` (what every tooling test does for its siblings; `test:py`'s perf
  entry runs there, its scripts entry runs the same modules from the root: the module name differs, the code run is
  the same), loads the test or the module with `unittest.TestLoader`, runs it with a `TextTestRunner` on a discarded
  stream and prints one JSON report as its last stdout line behind a sentinel (`CLOCK_P99_REPORT `: what the tests and
  their child processes print comes before it and is not read): `TestResult.collectedDurations` (Python 3.12's `addDuration`, kept for every test
  that ran, unrounded; the text report prints `%.3fs` and hides durations under a millisecond at `-q`, so it is never
  parsed) in ms keyed `Class.test`, the skipped tests (decorated or at runtime), the expected failures, the unexpected
  successes, the counts and the verdict. A run whose process fails, or whose subject is skipped, an expected failure
  or an unexpected success in that run (alone or in its file), or whose report lacks the subject, is a problem, never
  a zero. `run` also records what its process observes (`observed`: the interpreter's version, `/etc/os-release` id
  and version, the cgroup v2 CPU quota from `/sys/fs/cgroup/cpu.max`, the CPUs of its affinity mask) and refuses a
  quota, or without one a CPU count, that contradicts `--cpus`: the evidence carries the OS release, interpreter and
  CPUs it was measured with, not only what it was told (the digest itself is pinned by the stub-podman test and by
  `podman-measure`). In the image under `scripts/ci-image.sh` the quota is 4; in the CI job's container Docker sets no
  quota and the runner's 4 vCPU are the affinity mask. It writes the evidence of the TB1 plan plus that
  field: `{"schema": 1, "image", "cpus", "runner", "observed", "subjects": [{"file", "test", "command", "alone":
  [ms…], "package": [ms…]}]}`, and prints each row's U (`clock_lint.upper`, the lint's own statistics: the largest of
  999, else max(largest, μ + 31.6 σ)), the factors read from the table and the floor `⌈U × h × c⌉`.
- **`measure`** (the host): the same arguments, run **inside the pinned CI image** through `scripts/ci-image.sh`
  (below), under `scripts/heavy.sh --exclusive` on a machine at rest, so the evidence carries the image's digest and
  the runner's quota (`--cpus 4 --memory 8g`), as « Measuring on the CI image » asks.
- **`host`**: the host-to-runner factor of one runner. `host --runner py --subject S --runs 21 --out X.json` measures
  the subject's **alone** series only (`run --alone`; no whole-file run: the factor compares two machines on one
  test): on the development host inside the image (`measure`'s path, the `local` series), and in the CI job itself
  (`--ci`, no podman: the step already runs in the container; the `ci` series), each file carrying the runner, the
  subject, the image, `cpus` and `observed`. `host-merge LOCAL CI --run ID --out testdata/clock-bounds/host-py.json` refuses two
  files that measured different things (runner, subject, image or cpus) and writes the lint's evidence `{"runner",
  "subject", "image", "cpus", "observed": {"local", "ci"}, "local": [ms…], "ci": [ms…], "run": ID}`; h = max(1, median
  ci / median local), rounded up to the hundredth, goes into `factors.host.py` of the table.

### `scripts/ci-image.sh`: one way to run a command in the pinned CI image

Extracted from `scripts/wc1-ci-image.sh` (WK1b), which keeps its WC1 specifics (the frontend build, the Go mounts, the
`mise` stub) and calls it: `podman run --rm --init --userns=keep-id --user $(id -u) --cpus 4 --memory 8g
--memory-swap 8g -v TREE:TREE -e CI=1 -e HOME=/tmp -w TREE IMAGE CMD…`, the image read from `.github/ci-image-pin.env`,
`--privileged --ipc=host` only when the caller asks (WC1 needs them for WebKit; a Python test run does not). `--cpus 4`
is a CFS quota (podman-run(1)): it caps the share of the host's cores, as the runner's 4 vCPU do, not their speed; the
speed difference is what h measures.

### The Python census: the enclosing test and the enclosing cap

The lint accepts a marked site only inside a test it can name (`s["test"]`, the row's subject) and under an
enclosing timeout (`s["outer_ms"]`: Go's smallest `go test -timeout` of mise, a TypeScript test's own timeout; a
declared bound must sit under it, « Nesting »). TB2a's Python scanner sets neither (its sites were ledger entries, never
declared). This block adds both, in `py_sites` after the scan, without touching the scanner's rules (the TB2a mutant
anchors stay found once):
- `test`: `Class.method` when the enclosing function is a test `unittest`'s loader runs: a `test*` method (its default
  prefix) whose direct parent is a module-level class deriving from `TestCase` (`unittest.TestCase`, a bare
  `TestCase`, or through module-level classes: the tooling tests' `Base` and `Fixture` classes; `py_test_cases`),
  the loader's unit and the form the harness's `--subject FILE::Class.test` and the row's subject take (`func`
  already holds the enclosing function's bare name); `None` otherwise (a helper, `setUp`, a module-level `test_*`
  function, a function nested in a test, a method under an `if`, a class nested in a class or a function, a class the
  loader never collects, a module-level statement): a bound in a helper is « outside a test », declared at each call,
  as for Go and TypeScript. The rule is static and reads one file: a class whose base is imported from another module
  (`ImportCrash(ppt.Hook)` in `scripts/prepush_plan_crash_test.py`, `FreezeGuard(Rehearsal)` in
  `scripts/gate_rehearse_guard_test.py`, `PrePushPlan(Hook)` in `scripts/prepush_plan_test.py`), or one the loader
  collects by other means (`load_tests`, a dynamically built class), has no `test` and cannot be declared; the chain
  fails closed (the lint says « outside a test »). `ImportCrash` holds a liveness site TB2c must declare: TB2c either
  resolves imported bases among the sibling tooling files or gives those tests a module-level TestCase base (noted in
  `PROGRESS.md`, TB2c).
- `outer_ms`: the cap of the `test:py` command that runs the file (`mise.toml`, task `test:py`: each `run` entry's
  `heavy.sh --timeout N` or `timeout N` before the `python3` token, the same `CAP` the gate census reads, applied to
  the files the entry names outright or lists by `$(ls GLOB | grep -v …)` after a `cd`; a file two entries run keeps
  the smaller cap, none if one entry has none). This block caps the two entries that had none (perf: 600 s, scripts:
  1800 s; measured on the shared 4-vCPU CI runner of the `ci` job, main runs of 2026-12-29: 91-100 s and 538-710 s,
  where the host measures 5 s and 130 s — the first caps, 120 s and 600 s from the host's figures, killed the scripts
  entry at 600 s on the first candidate run; a cap is read from where it runs), so every Python site of a file
  `test:py` runs has its `outer_ms`
  (`scripts/gate_deadline_test.py` is run by no entry: its two sites keep None until TB2c adds it to `test:py`); the
  lint's « nesting unproven » on a Python site names both causes (no entry runs the file, or its entry has no cap). The nesting flag follows (`value_ms >= outer_ms`), and the census's `--census`
  listing shows it as for Go.

Each addition has its PyCensus test (a bound in a test method, in a helper, in `setUp`, in a module-level function
named `test_…`, in a nested function, under an `if`, in a nested class, in a class derived through a module-level
base, in a class without a TestCase base, in a class local to a function; a file under a `--timeout` entry, under a
`timeout` entry, under a listing entry, excluded from a listing, under no entry, with a `--timeout` among the script's
own arguments) and its mutants (`scripts/clock_bounds_py_outer.mutants.toml`, at least four). The ledger's digest changes with the
scanner: `--write-ledger` regenerates it (T2 reasons kept, no group changes but the first row's).

### The runner `py` in the lint

`scripts/clock_lint.py`: `RUNNERS` gains `"py"`, and the « nesting unproven » message names a Python site's uncapped
`test:py` entry; nothing else changes (subjects are `{file, test}` with the test's `Class.method`, the census's `test`
for a Python site; a row's `*` subject would need a `*` census test, which no runner has: the harness's `::*`
measures every test of a file as so many `{file, Class.test}` subjects). A `lint-spec` case proves a `py` host factor
is accepted with its evidence and refused without it (the existing `host` rules, run on `py`).

### The CI step

`.github/workflows/ci.yml`, job `checks` (it runs in the image container): one step before the tests (the runner is
quiet, and the series exists whatever the tests say), `./scripts/heavy.sh
timeout 120 python3 -I scripts/clock_p99.py host --ci --runner py --subject
scripts/clock_bounds_test.py::PyCensus.test_the_code_review_shapes_classify_without_a_crash --runs 21 --out
clock-host-py.json`, uploaded as the artifact `clock-host-py` (30 days). The subject is a CPU-bound census test of
about 20 ms that exists on `main`, skips nowhere and starts no process (it writes and reads a small temporary tree):
h measures the interpreter's
speed on the runner, the part of a Python duration every subject shares. A subject that spawns processes (the first
row's test runs a stub `qpush` twice) also pays the runner's process start and file system, which the one factor
does not isolate; TB2c, which declares such sites, measures a second host subject that spawns a process and keeps the
larger ratio if it differs (noted in `PROGRESS.md`, TB2c). Twenty-one runs cost about three seconds per CI run; the
step's measured time is recorded in `gates/TB1c1/FREEZE.md` at the evidence commit.

### The first row, end to end

To prove the chain (harness → evidence → row → marker → `lint:clock` green → ledger shrink) on a real site, this block
declares one Python liveness bound today in the ledger: `scripts/metrics_hooks_test.py`, test
`Hooks.test_qpush_event_records_attempt_outcome_and_failing_task`, its two `subprocess.run([qpush], …, timeout=30)` (the
ledger group `timeout-arg 30`, count 4 in that file: the two others stay). Row `py-qpush-stub-run` (`value_ms`
30000; subjects `{file, test}`), measured with N = 99 (Cantelli: the file runs about eight seconds, 99 runs of it fit
in fifteen minutes; the TB1 plan takes N = 99 for long subjects) and the marker `# clock-bound: py-qpush-stub-run` on
each of the two lines; the ledger entry's count drops to 2 by `--write-ledger`. TB2c declares the rest the same way.

### What the gate measures itself

A criterion `exclusive = true` runs `clock_p99.py host --runner py … --runs 21` through the real podman path on the
machine (the `local` series of the host factor, regenerated and compared with the committed one: same subject, same
image and quota, the process observing Python 3.12 on Ubuntu 24.04 under the 4-cpu quota, 21 durations each > 0,
medians within a factor of two), so the podman path is proved on every gate run, not only on the day of the freeze.
`host-factor` and `first-row` require the same observed fields of the committed evidence. The 99-run measurement of the first row is done once before the witness commit (an exclusive
quarter of an hour) and its evidence is a committed file the lint recomputes the floor from.

### The order of the commits

The lint accepts a `py` row only with `factors.host.py`, whose CI series comes from a CI run of this very tree: the
witness commit carries everything but the table's row and factor (the row's 99-run evidence included, measured before
it); the block's first candidate run yields the `clock-host-py` artifact; the evidence commit merges it into
`testdata/clock-bounds/host-py.json`, writes the factor and the row, marks the two sites and rewrites the ledger; the second
candidate run is the gate's `github` criterion. `host-factor` and `first-row` are therefore `after-candidate`
criteria of the gate (the rehearsal's halves do not judge them; the gate does).

## Approaches considered

1. **The TB1 harness, Python runner first (chosen)**: what the TB1 plan specified, one runner implemented, the others
   (`go`, `vitest`, `playwright`) in TB1c2 and TB1d on the same skeleton (a runner = a command and a report reader;
   `go test -json` and the JSON reporters of Vitest and Playwright give machine-readable durations, as `drive` does
   for `unittest`, whose text report is the only one it has).
2. **Declare Python bounds from local measurements, without the image or the CI factor**: the lint refuses a row
   whose evidence is not the pinned image's and a runner without a host factor; relaxing it withdraws TB1's guarantee
   (the owner's decision, never taken alone). Rejected.
3. **A transfer rule for new test files** (a T4 letting a new file's liveness sites enter the ledger): the ledger would
   grow forever and the rule « a new site is declared » would be gone. Rejected.
4. **Writing TB2b's wait module without unit tests, proved by the converted tests' mutants**: the module's rules
   (a gone process, a dead writer, a read-write FIFO) are not what those tests exercise. Rejected.

## Completeness

- `scripts/clock_p99_test.py` (in `test:py`; it holds no clock site: the harness's own subprocess waits are
  unbounded by design, and the tests run `run` on a fixture module with a handful of runs): the driver's report
  (unittest's own durations in ms keyed `Class.test`, a 20 ms sleep measured ≥ 20, the skipped and expected-failure
  tests named, a failing or unknown test reported); a failed run, a subject skipped (decorated or at runtime), an
  expected failure, a report without the subject, an unknown test refused; `alone` and `package` each have N entries,
  each series from its own report (canned reports in place of the driver: the alone series is the targeted run's,
  the package series the whole-file run's, for every test of a `::*` subject); U follows the lint's rule on known
  series; the evidence has the schema the lint reads (`clock_lint.evidence_subjects` accepts it) and the observed
  fields, a contradicting quota refused; `host --ci` writes the `ci` series alone (no whole-file run) and
  `host-merge` the lint's host evidence, h ≥ 1 when CI is faster, two files that measured different things (subject,
  image, cpus) refused; `measure` builds the podman command from the pin (`--dry-run`) and really runs it: the real
  `scripts/ci-image.sh` with a stub `podman` first on `PATH` records the engine's arguments (the pinned digest,
  `--cpus 4 --memory 8g --memory-swap 8g`, the tree mounted at its path, the SELinux label lifted, the inner `run`).
- Mutants of the harness (`scripts/clock_p99.mutants.toml`, at least eight: seconds not milliseconds, the key's
  form, the skipped list dropped, a failed run ignored, the flags ignored, a missing subject accepted, the alone series
  from the whole-file run, the package series copied from the alone one, a `::*` subject truncated, the floor rounded
  down, U from one context, the schema, the observed fields dropped, the quota check loosened, `--cpus` dropped from
  the image command, the engine not run, an output outside the tree, h under one, a merge of different quotas, a
  host series with whole-file runs), each killed by a named test.
- The Python census: `test` and `outer_ms` as above, PyCensus cases and the mutants of
  `scripts/clock_bounds_py_outer.mutants.toml` killed; the TB2a catalogue's anchors still found exactly once
  (`code_mutants.py --check`).
- `lint-spec`: `py` is a runner; a `py` host factor with a valid evidence passes, without one is refused.
- `testdata/clock-bounds/host-py.json` valid for the lint (21 local, 21 CI durations, the CI run's id, the pinned image
  under the 4-cpu quota, both processes observing Python 3.12 on Ubuntu 24.04 with 4 CPUs: the quota in the image,
  no quota and 4 CPUs in the CI job), `factors.host.py` in the table equal to or above the ratio it gives. The evidence
  files live under `testdata/clock-bounds/`, never under `gates/<lot>/`, which a gate run empties of everything but
  its reports (`gate.py reset_evidence`; `.gitignore` says so).
- The first row: `py-qpush-stub-run` with its evidence (`testdata/clock-bounds/py-qpush-stub-run.json`, 99 runs in both
  contexts on the pinned image, the same observed fields), the two markers, `clock_lint.py --check` green, the
  ledger's `timeout-arg 30` group of `scripts/metrics_hooks_test.py` at count 2.
- `structure`: `scripts/wc1-ci-image.sh` calls `scripts/ci-image.sh` (no second `podman run` in the tree), the CI step
  and its artifact in `ci.yml`, `RUNNERS` holds `py`.

## Rejected alternatives

- Keeping the evidence under `gates/TB1c1/`: a gate run empties that directory of everything but its reports
  (round-2 review); the evidence is a contract of the table, kept under `testdata/clock-bounds/` like the table.
- Measuring durations by wall clock around the process instead of the runner's report: the interpreter's start (about
  40 ms) would enter every Python floor; the TB1 plan reads the runner's own report for every runner.
- Parsing `unittest --durations=0`'s text report: it rounds to the millisecond (`%.3fs`), hides durations under a
  millisecond unless `-v`, and names tests in a form that changes with the module path; `collectedDurations` in the
  same process is exact and keyed by the test object. Rejected after the specification review (round 1).
- `pytest --durations`: the tooling tests use `unittest` and the project installs no Python packages.
- A host factor from a dedicated workflow: the `checks` job already runs in the image; one step and one artifact.

## Sources

- The TB1 plan, « The floor of a declared bound » and « Measuring on the CI image » (Wilks' tolerance bound, Cantelli's
  inequality, h and c, WC1h's podman run of the image) — `docs/plans/2026-12-22-tb1-clock-bounds.md`.
- Python 3.12, `unittest`: `TestResult.collectedDurations` and `addDuration` (3.12), `--durations N` —
  https://docs.python.org/3.12/library/unittest.html ; the change, bpo-4080 / gh-48330 (April 2023) —
  https://www.python.org/pipermail/python-checkins/2023-April/182053.html ; the image's interpreter and release
  probed on 2026-12-29 through `scripts/ci-image.sh` (Python 3.12.3, Ubuntu 24.04.5, `cpu.max` 400000 100000 under
  `--cpus 4`).
- cgroup v2 `cpu.max` (quota and period) — https://docs.kernel.org/admin-guide/cgroup-v2.html
- podman-run(1): `--cpus` is a CFS quota on the host's cores; `--memory`, `--memory-swap` —
  https://docs.podman.io/en/latest/markdown/podman-run.1.html
- GitHub Actions, `actions/upload-artifact` v7 (the pinned version `ci.yml` already uses) —
  https://github.com/actions/upload-artifact
- WC1h § 6, 500 runs of `StoppedRendererRetry` in the image under rootless podman —
  `docs/plans/2026-12-21-wc1h-retry-after-resume.md`.
