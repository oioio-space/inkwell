# TB2b — the Python tooling tests wait on signals, never on the clock

Second slice of TB2 (`docs/plans/2026-12-29-tb2a-clock-census-python.md`, « Fix, in three slices »), under TB1's rule
(`docs/plans/2026-12-22-tb1-clock-bounds.md`, « The rule »; `docs/engineering-principles.md` § 0, point 5). Block
TB2b of `PROGRESS.md`; tier standard (tooling tests, no shared state, no protocol, no Go package).

## Need

TB2a's census reads the 80 Python tooling tests and the ledger (`testdata/clock-bounds-legacy.json`, `lang: "py"`)
carries 60 Python entries: 46 liveness or unattributed sites (TB2c declares them) and **14 cost or misuse sites in
8 files**, the shape that broke eleven blocks on Go and TypeScript (TB1, « Need »): a real duration decides an
assertion. Each one is a test of a tool the gates run on every block (`heavy.sh`, `scratch.sh`, `gate.sh`,
`candidate_run.py`, the metrics hooks, the reference builds), so a flake there stops a chain for the wrong reason.
Beside the census, FR1b's review named five sites the census cannot see (a duration measured by a tool and then
asserted, a race proved by a poll): the block's exit criteria name them one by one (« Out of the census »).

| File | Ledger | Line | Today | Why it is wrong |
| --- | --- | --- | --- | --- |
| `scripts/candidate_run_test.py` | cost `upper-elapsed` 15 × 2 | 270, 278 | `assertLess(monotonic() - start, 15)` around a refused `gh api` / `git fetch` | the bound means « does not hang »: a liveness wait, written as a cost |
| `scripts/gate-selftest.py` | misuse `sleep` 0.05 | 240 | `while not started.exists(): sleep(0.05)` on the holder's mark | a poll as synchronization; the race it drives (`overlap`) is proved by this poll alone |
| `scripts/gate_deadline_test.py` | cost `upper-elapsed` 20 | 142 | `assertLess(real() - begin, 20)` after a run the deadline must stop | the state proofs beside it (`sentinel/after` absent, group dead) already say it; the clock adds a flake |
| `scripts/heavy_cap_test.py` | cost `lower-elapsed` 2 | 50 | `assertGreater(monotonic() - t, 2)`: « the job waited for the slot » | a wait proved by elapsed time, while the holder's end and the job's start are two recordable instants |
| `scripts/heavy_cap_test.py` | cost `upper-elapsed` 3 | 54 | `assertLess(monotonic() - t, 3)`: « stopped at the cap, not at the command's end » | the command's own end is a state (it never wrote its mark) |
| `scripts/heavy_scope_test.py` | misuse `sleep` 0.5 | 52 | `settled()`: `sleep(0.5)` then « no marker process alive » | a sleep before checking a state; the process's death is a signal |
| `scripts/metrics_hooks_test.py` | misuse `sleep` 0.4 | 72 | `sleep(0.4)`: « the holder has the only slot » | the holder's command can say when it holds it |
| `scripts/metrics_hooks_test.py` | cost `upper-elapsed` 2.0 | 112 | `took < 2.0` against a fake collect that sleeps 3 s | the fact is « qpush returned while collect still ran »: a state at return, then a wait for the end |
| `scripts/metrics_hooks_test.py` | cost `elapsed-use` | 147-150 | median of 50 `perf_counter` deltas `< 0.005` on an unwritable store | a cost by the clock in a test: a benchmark or a count |
| `scripts/perf/refbuild_test.py` | misuse `sleep delay` | 81 | the fake build sleeps 0.3 s so three threads overlap | contention by time; the lock's proof is the count of builds and the peak of active builds |
| `scripts/perf/refbuild_test.py` | misuse `sleep` 0.02 × 2 | 241, 258 | a sleep between two builds so their mtimes order | the eviction reads mtimes the test can set |
| `scripts/scratch_test.py` | misuse `sleep` 0.2 | 77 | `sleep(0.2)` after `killpg` before « nobody holds the folder » | a sleep before a state; the child's death is a signal |

## Cause

The tooling tests were written before TB1 (2026-12-22) and TB2a (2026-12-29); none of them had a census. The forms
are the same six as on Go and TypeScript: a sleep as synchronization, a poll on a file, a timed wait asserted as a
cost, a lower bound on a wait, a measured median, a sleep to order two timestamps. Python lacked the idiom the Go
tests have (`synctest`, channels) and the frontend has (fake timers, web-first assertions): every test reinvented a
sleep. The fix is one small module with the three waits the tests need, and one conversion per site.

## Design

### `scripts/testwait.py`: three waits on a signal, each under a liveness bound

A module of the tooling tests only (imported by `*_test.py` and `gate-selftest.py`; never by a script a gate runs),
with its unit tests `scripts/testwait_test.py` (in `test:py`). Every wait takes a `timeout` (seconds) and raises
`TimeoutError` naming what it waited for; the timeout is a liveness bound (`timeout-arg` in the census): in a
converted file each conversion hands it to the ledger by transfer rule T1, with the reason in the entry (TB2c declares
it with the others); in the module's own test file, a new file where T1 has nothing to convert, it is declared now
(« The wait module's own bounds »).

- `wait_exit(pid, timeout)`: a pidfd (`os.pidfd_open`, Linux ≥ 5.3, Python ≥ 3.9; the CI image is Ubuntu noble,
  Python 3.12) selected on until readable (`select.select([fd], [], [], timeout)`), the kernel's own « this process
  is gone » signal, the way psutil ≥ 7 and CPython issue 38888 wait without polling. `ESRCH` at open means already
  gone: returns at once. For a process that is not our child the pid could be reused between `pgrep` and the open;
  the tests open it right after finding it and hold it (the race window is one call), as the man page advises.
- `open_fifo(path) -> fd` then `wait_fifo(fd, timeout, also=None) -> bytes`: the test creates a FIFO (`os.mkfifo`)
  and opens it **read-write and non-blocking** (`O_RDWR | O_NONBLOCK`) before starting the command; the command
  writes one line (`echo > "$fifo"`) when it reaches the state the test waits for (it holds the slot, it has
  started); the test selects on that descriptor and reads the bytes. Read-write, the test's own descriptor counts
  as a writer: the command's blocking open returns at once, a writer that wrote and left is no end of file (the
  next wait still waits), and the open cannot deadlock. Linux allows a FIFO opened `O_RDWR` (fifo(7): POSIX leaves
  it undefined, Linux defines it; the tooling tests run on Linux only, `test:py` and the CI image). One line never
  fills the pipe, so the writer never blocks. A second descriptor may be selected with it (`also=`, a pidfd of the
  command): the command's exit before any byte raises `ChildProcessError` at once instead of waiting the whole
  timeout. The FIFO's state decides, never the order `select` reports: after `select` returns, `wait_fifo` reads
  the FIFO; bytes are the signal (a writer that wrote and then exited delivered it), `BlockingIOError` with the
  pidfd readable is the dead writer. The message names the subject (`what`); a pidfd carries no exit status, so
  none is reported.
- `wait_event(event, timeout)`: `threading.Event.wait` with the timeout and the same `TimeoutError` (for the in-process
  fake of `refbuild_test`).

No inotify (not in the standard library; the PyPI bindings are one more dependency for one test; a watch set after
the file appears misses it), no polling loop (a poll is a liveness bound too, `count-poll` in the census, and it
wakes for nothing; where a poll stays — `hold_slot`'s `flock -n` probe — it is TB2c's), no `subprocess.Popen.wait`
on a process that is not ours (impossible), no `sleep` at all.

### One conversion per site

| Site | Conversion | Class after (census) |
| --- | --- | --- |
| `candidate_run_test.py` CR-7 (two sites) | `check()` passes one literal `timeout=15` to `subprocess.run` (one site, every check of the file bounded, a script that ignored its budget fails there); CR-7's two `assertLess` go; no `timeout=` is forwarded (a forward is a site of its own, and T1's budget here is two) | liveness `timeout-arg` 15 × 1 (T1) |
| `gate-selftest.py` `overlap` | `started` becomes a FIFO the holder writes (`echo > "$0/started"`); the `sleep(0.05)` poll and `holder.poll()` check go. The holder no longer sleeps 2 s: it holds until told (`read -r _ < "$0/release"`, a second FIFO). Shared control: `other` runs to its end while the holder still holds, then the release (`other < end` by construction; a heavy.sh that serialised shared jobs would deadlock there, stopped by the `test:py` entry's cap). Exclusive: `other` runs with `INKWELL_HEAVY_WAIT_FILE` set to a third FIFO (`queued`); heavy.sh appends its `queued` line there when it starts waiting for a slot; the test waits for that line (with `other`'s pidfd: a heavy.sh that is not exclusive lets `other` run and exit without queueing, `ChildProcessError` at once, round-2 review M1), then releases the holder, which writes `end` and exits before the slots are free: `other > end` by mechanism. T1's budget for this file is one site (the `sleep(0.05)`): the two FIFO waits share one local helper `signalled(fd, proc, what)` holding the file's only `timeout=10` | liveness `timeout-arg` 10 × 1 (T1) |
| `gate_deadline_test.py` | the `assertLess(real() - begin, 20)` goes; the deadline's effect is `sentinel/after` absent, the group dead, and **`sentinel/slept` absent**: the sleeper touches it after its waits, so a runner that waited for the criterion's own end (50 s) is told apart from one that stopped it (the state proofs alone did not: both leave the group dead and `after` unrun) | none |
| `heavy_cap_test.py` `check_cap` « waited for the slot » | the holder's command is `sh -c 'sleep 3; date +%s.%N > "$0/end"'` (3 s in both cases: the queue wait must outlast the command's 2 s cap, so that a cap counted from the queue would fire), the job's `sh -c 'date +%s.%N > "$0/start"'`: assert `start > end` (an order between two recorded timestamps, rule 2) | none (file data, no clock token) |
| `heavy_cap_test.py` `check_cap` « stopped at the cap » | the capped command is `sh -c 'sleep 3; touch "$0/done"'`: assert exit 124 and `done` absent | none |
| `heavy_cap_test.py` `test_wait_file` `seconds > 1` | the recorded wait is bounded by recorded instants: heavy.sh's own `queued <pid> <q µs>` line gives the wait's start, the holder's `end` mark and the probe's `start` mark its ends: `end − q ≤ seconds ≤ start − q`, with `q ≥ before` (a mark touched before the launch: `q` and `seconds` share heavy.sh's start, which the bounds alone cancel out; blind code review F1) — the value stays tested, without a literal; the holder holds until the probe's own `queued` line is on the wait FIFO, then is released (no 1 s window a slow preamble could miss; review F5) | `wait_fifo(…, timeout=10)` on the wait FIFO, `communicate(timeout=60)` on the probe |
| `heavy_scope_test.py` `settled()` | `pid = pgrep -fx "sleep <marker>"`; none → settled; else `wait_exit(pid, 10)` then `not alive(marker)` | liveness `timeout-arg` (T1) |
| `metrics_hooks_test.py` `test_heavy_exclusive_wait_is_recorded` | the holder runs `sh -c 'echo > "$fifo"; sleep 1.5; date +%s.%N > "$0/end"'` under heavy.sh: `wait_fifo` replaces the sleep; the exclusive job runs with `INKWELL_HEAVY_WAIT_FILE` and writes `start`; `wait_s >= 0.8` becomes `end − q ≤ wait_s ≤ start − q` with `q` from the job's `queued` line, and `wait_s` equal to the wait file's seconds (the event records the wait heavy.sh measured, the test's name kept) | liveness `timeout-arg` (T1) |
| `metrics_hooks_test.py` `test_qpush_starts_detached_collect_without_waiting` | `took < 2.0` goes; the fake collect blocks on a FIFO the test holds (`os.read` of one byte) before writing `done`: at qpush's return `done` is absent **by construction** (nothing released the collection yet), the test then writes the release and the existing 15 s wait for `done` (TB2c's) proves the detached collection ran; a qpush that waited for collect would block on the release and hit its own `timeout=30` | the existing deadline loop, unchanged (TB2c) |
| `metrics_hooks_test.py` `test_unwritable_store…` | the median goes; the cost is a count: `metrics.emit` on an unwritable store makes one failed open and no retry (`mock.patch` on the open it uses, call count 1 per emit over the 50 calls) | none |
| `metrics_hooks_test.py` `test_heavy_event_records_wait_run_and_exit_code` `wait_s < 1.0` | with `INKWELL_HEAVY_WAIT_FILE` set, the job wrote no `queued` line: it never queued (the file is absent) | none |
| `refbuild_test.py` `counting_run(delay)` | `delay` becomes `block: threading.Event | None`: the fake build waits on it (`wait_event(block, timeout=10)`); `test_concurrent_builds_are_serialised` sets it once the two other threads have reached the cache lock (`fcntl.flock` wrapped for the test: a counter, **the third arrival and only it** sets the event, then the real lock is taken), so the first build is still running when they arrive; the lock's proof stays `max_active == 1`, one build, two hits, and `len(arrivals) == 3` asserted; a lock removed never fires the counter and the bounded wait fails the test | liveness `timeout-arg` (T1) |
| `refbuild_test.py` eviction tests | after each build the test sets the entry's `build.json` (and `kept-*`) mtime to `BASE + i` with `os.utime`: the order is written, not waited for | none |
| `scratch_test.py` reclaim test | after `killpg`, `wait_exit` on each pid of the group (`pgrep -g <pgid>`) with 10 s; then the next run reclaims | liveness `timeout-arg` (T1) |

The `metrics_hooks_test.py` `run_s >= 0.2` (line 66) stays: the measured window holds a `sleep 0.2`, and a sleep
never returns early, so the lower bound cannot flake; it is tool data to the census (no clock token in the test) and
the exit criteria say so (« Out of the census »).

### Out of the census (exit criteria of the gate)

The five sites FR1b named that the census cannot see, each judged by a `structure` check of the gate on the final
text:
- `scripts/metrics_hooks_test.py`: no `wait_s` compared with a literal (`>= 0.8`, `< 1.0` gone); `wait_s` bounded
  by recorded instants (`end − q ≤ wait_s ≤ start − q`) and equal to the wait file's seconds; the wait file absent
  when the job never queued; `run_s >= 0.2` present with its comment;
- `scripts/heavy_cap_test.py`: no `seconds` (a wait-file duration) compared with a literal (`test_wait_file`'s
  `assertGreater(seconds, 1)` becomes `end − q ≤ seconds ≤ start − q`); `hold_slot(10, …)` kept (its poll is a TB2c
  `count-poll`); the holder of `check_cap` holds 3 s in both cases;
- `scripts/gate-selftest.py` `overlap`: no `time.sleep`, no `sleep 2` in the holder; the three FIFOs (`started`,
  `release`, `queued`) present, the wait for `other`'s `queued` line before the release, one `timeout=` in the file;
- `scripts/gate_deadline_test.py`: `sentinel/slept` asserted absent;
- `scripts/perf/refbuild_test.py`: the event set on the third arrival only (`if len(arrivals) == 3`).

The converted tests are also proved against the **tools** they test (`tool-mutants` criterion, catalogue
`scripts/tb2b-tools.mutants.toml`, T1-T6): a `gate.py` whose deadline is noticed after the criterion's own end
(`p.wait()` then `None`), a `heavy.sh` that records a wait of 0 in the wait file, or in the event, a `refbuild.py`
whose cache lock is shared, a `qpush.sh` that runs the collection in the foreground, a `heavy.sh` whose `--exclusive`
takes one slot only; each must be caught by the named converted test alone (`file::Class.method`, or the script
`gate-selftest.py` run whole), run on a copy of `scripts/` (with `mise.toml`, which `refbuild_test.py` reads, and
`docs/perf/baseline`, which `gate-selftest.py` verifies; the tree, and so the copy below it, trusted for mise through
`MISE_TRUSTED_CONFIG_PATHS`) with the mutant applied. Without them, `structure` reads text and
`py-tests` runs correct tools, so a conversion that lost a fact would pass (round-1 review M7, M8; round-2 M1).

### Transfer and ledger

Every conversion shrinks the file's cost or misuse group and may grow its liveness group by the new `timeout=`
(T1, « liveness only, when the cost and misuse groups of the same file shrink by at least as much »); the lint's
`--write-ledger` on the final tree writes the py liveness entries the conversions added (reason: « T1: TB2b converted
a sleep/elapsed into a wait on a signal under a bound ») and no py cost or misuse entry remains. TB2c then declares
them with the others. `--write-ledger` keeps the reason of a surviving group only, so the new liveness groups the
conversions create (`timeout-arg 10` in `metrics_hooks_test.py`, `refbuild_test.py`, `scratch_test.py`, …) take
their T1 reason from a new option, `--reason "T1: …"`, applied to the groups the rewrite adds (its unit test in
`scripts/clock_lint_test.py`); the lint refuses a grown group without one (`ratchet_problems`), as before.

### The wait module's own bounds: one declared row, the expiry path without the clock

`scripts/testwait_test.py` is a new file: the ledger only shrinks and T1 has nothing of that file to convert, so every
clock site it holds is **declared** (TB1's rule 1, with TB1c1's harness) or absent. Probed on a sketch
(2026-12-29): the Python census does not resolve a name to its declaration (`timeout=WAIT` is a site with no
value), `select.select(…, 0)` and `timeout=0` are liveness sites, a `threading.Thread` and a `mock.patch` are none.
So:

- **One value, one row.** Every wait of the file that must return — `wait_exit` on a child that exited,
  `wait_fifo` once a writer wrote, `wait_event` once set, `Popen.wait(timeout=…)`, `subprocess.run(timeout=…)` —
  takes the literal `timeout=10` with the marker `# clock-bound: py-testwait-signal` on its line. The row
  `py-testwait-signal` (`value_ms` 10000) lists **every test of the file** as a subject (`{"file":
  "scripts/testwait_test.py", "test": "Class.test"}`, one per test: TB1, « a row shared by many tests lists each
  one »; the harness writes one evidence subject per test and the lint matches a row's subjects with the evidence's
  one by one, so a `*` row cannot pass, TB1c1 « The runner `py` in the lint »; the gate compares the list with the
  file's test methods so no test is left out). It is measured with `python3 -I scripts/clock_p99.py measure
  --runner py --subject scripts/testwait_test.py --runs 99 --cpus 4 --out testdata/clock-bounds/py-testwait-signal.json`
  in the pinned CI image under `scripts/heavy.sh --exclusive` on a machine at rest, on the final text of the file
  (recorded in `FREEZE.md`: the file's digest at the measurement); its floor is `⌈U × h_py × 2⌉` with `h_py` = 2.20
  (TB1c1) and U the largest over the per-test bounds (milliseconds each: the signals arrive at once), far under
  10 000 ms. The bound exists so a broken wait fails in ten seconds, not at `test:py`'s cap.
- **A wait expected to expire is never a declared row.** Its measured duration is its whole bound, so its floor
  (≥ 2 × 2.20 × the value) always exceeds the value: the table measures how long a wait takes, and an expiring wait
  takes all of it. The expiry path — `TimeoutError` naming the subject, the `timeout` handed to `select` unchanged —
  is proved with the clock removed: `unittest.mock.patch.object(testwait.select, "select", return_value=([], [],
  []))`, the fake's call arguments asserted (`fake.assert_called_once_with([fd], [], [], 10)`), the wait still
  called with `timeout=10` under the row. `wait_event` does not go through `select`: its expiry is proved with a
  stub event whose `wait(timeout)` returns `False` (the same `timeout=10`), its message asserted (W9, W10). The fake
  proves the error path and the bound handed over, nothing about descriptors: the tests on real signals carry that
  (W5, W6, W11-W13). Chromium's `tiny_timeout` (100 ms, « actions expected to finish almost instantly », also a
  task-posting delay) is the tier the TB1 plan weighed and set aside (« Measured floors win »); the project does not
  add it for one file.
- **A state is read, never waited for.** A fresh FIFO has nothing to read and the read end opened read-write
  reports no end of file once a writer left: `os.read(fd, 4096)` on the non-blocking fd raises `BlockingIOError`
  (nothing to read) where an end of file, or an empty regular file (W12), would return `b""`. A child that exited
  is reaped right after `wait_exit` with `child.poll()` (its status, never `None`: a `wait_exit` that returned early
  on a live process is caught). A process that is not our child is alive: `os.kill(pid, 0)` succeeds; gone after
  the kill: `wait_exit(pid, timeout=10)` returns. An invalid pid is an error of `pidfd`, never « already gone »
  (W14). The Event is set from a plain `threading.Thread`, never a `Timer`.
- **The census afterwards**: `scripts/testwait_test.py` holds `timeout-arg 10` sites only, all declared, so the
  ledger has no entry for it; `clock_lint.py --check` proves the row (floor from the evidence, `runs` ≥ 99, the pinned
  image, every marked site covered by its test's subject, the site's value equal to `value_ms`).
- **A helper process never outlives its test holding its stdout or stderr** (found by the first measurement,
  2026-12-29: one minute per run for a two-second file). The harness captures the driver's output
  (`capture_output=True`), and `subprocess.run` returns only when every holder of the pipes has closed them: a
  `sh -c 'echo … > fifo; sleep 30'` killed at cleanup leaves the `sleep` behind with the pipes for 30 s (CPython
  issue 31935, « timeout not working with grandchildren and stdout=PIPE »). The writer of
  `test_returns_what_the_command_writes` is `exec sleep 30`, so the kill reaches the sleep; and the harness fails
  closed on the shape itself: a driver process whose wall time exceeds the sum of its tests' durations by more than
  `HELD_MS` (5 s) is a `Problem` naming the held pipes (`scripts/clock_p99.py`, `py_measure_once`;
  `clock_p99_test.py`, a fake clock), never a measurement.

## Approaches considered

1. **A wait module with pidfd, FIFO and Event (chosen)**: standard library only, three functions, each wait is one
   kernel signal; the tests read as what they prove.
2. **Polling helpers (`wait_until(pred, timeout, step)`)**: no new dependency either, but a poll stays a clock
   bound with a step chosen by hand, wakes for nothing, and the census would class every call as a `count-poll` to
   declare; it moves the sleep instead of removing it. Rejected.
3. **inotify (PyPI binding or `inotifywait`)**: a dependency or a subprocess for one test, with the « watch set after
   the event » race. Rejected.
4. **Keep the sleeps with wider margins**: forbidden by the rule (« faire taire un symptôme »). Rejected.

## Completeness

- Census: `python3 -I scripts/clock_bounds.py --census --json` shows no `py` site of class `cost` or `misuse`; the
  ledger holds no such entry; `clock_lint.py --check` passes (`ledger` criterion).
- The converted tests pass three times in a row under `heavy.sh` (`py-tests` criterion: the eight files, plus
  `scripts/testwait_test.py`).
- `scripts/testwait_test.py` proves each wait: returns on the signal (a child that exits, a writer on the FIFO, a set
  event), raises `TimeoutError` naming the subject when `select` reports nothing (the fake `select`, the clock
  removed), `wait_fifo(also=)` fails at once when the command dies first, `wait_exit` on a pid already gone returns
  at once, the read end reports no end of file after a writer left; and the mutants of the module
  (`scripts/testwait.mutants.toml`, at least eight: a dropped `TimeoutError`, a select without the fd, a dead writer read
  as an empty signal, …) are each killed by a named test. Its own bounds are one declared row (`py-testwait-signal`,
  measured on the final file; `clock_lint.py --check` in the `ledger` criterion) and no other clock site.
- `structure`: the shapes above (« Out of the census ») on the final text, each regex proven able to pass on a sketch
  of the target code before the freeze (memory rule, CYC1).
- `tool-mutants`: the six tool mutants (`scripts/tb2b-tools.mutants.toml`) each killed by the named converted test
  alone, on a copy of `scripts/`; the unmutated copy passes each of them first.
- The eight test files keep every assertion that is not a clock bound (the gate's `structure` lists one anchor per
  test: `max_active == 1`, `sentinel/after`, `done` absent, …).

## Rejected alternatives

- Declaring the fourteen sites as liveness bounds instead of converting them: a cost or a misuse is never a liveness
  bound (rule 1), and a sleep as synchronization stays a flake at any value.
- Moving the median of `metrics.emit` to a benchmark (`scripts/perf/`): no Python benchmark harness exists and one
  for a 5 ms median is ceremony; the test's claim is « no retry on an unwritable store », a count.
- Making `settled()` a `pkill` + `wait`: the marker is not our child; a pidfd is the signal the kernel gives for any
  process.
- Declaring the wait module's expiry tests with a short bound (`timeout=0.2`) or a tier: a wait expected to expire
  lasts its whole bound, so no measured floor admits it (« The wait module's own bounds »); a tier is a number
  nobody measured on the image (TB1, « Measured floors win »).
- A new transfer rule for new test files (a T4): a new file's bounds would enter the ledger undeclared, which is what
  the harness exists to end (TB1c1, « Rejected alternatives », point 3).

## Sources

- psutil, « From Python 3.3 to today: ending 15 years of subprocess polling » (2026): pidfd-based `Process.wait`
  without a busy loop — https://psutil.readthedocs.io/latest/blog/2026/event-driven-process-waiting.html
- `pidfd_open(2)`: a pidfd is readable in `poll`/`select`/`epoll` when the process terminates; the pid-reuse caveat —
  https://man7.org/linux/man-pages/man2/pidfd_open.2.html
- CPython issue 38888, « Popen should use pidfd_create to implement a non-busy wait » —
  https://www.python.org/pipermail/python-bugs-list/2019-November/426034.html
- CPython issue 31935, « subprocess.run() timeout not working with grandchildren and stdout=PIPE »: `communicate()`
  waits for the pipe's end of file, which a grandchild that inherited it withholds —
  https://www.python.org/pipermail/python-bugs-list/2017-November/351322.html
- Salesforce Engineering, flaky tests: sleeps replaced by waits on a condition fixed most of the studied flakes —
  https://engineering.salesforce.com/?p=2476
- Sauce Labs, « How to prevent flaky tests »: wait on an application-ready signal, never an arbitrary timeout —
  https://saucelabs.com/resources/blog/how-to-prevent-flaky-tests-before-they-wreck-your-pipeline
- Python docs, `os.mkfifo`, `os.pidfd_open`, `select.select`, `threading.Event.wait` — https://docs.python.org/3/library/os.html
- fifo(7), Linux man-pages: « Under Linux, opening a FIFO for read and write will succeed both in blocking and
  nonblocking mode. POSIX leaves this behavior undefined » — https://man7.org/linux/man-pages/man7/fifo.7.html
- Chromium, `base/test/test_timeouts.h`: `tiny_timeout` (100 ms) is « for actions expected to finish almost
  instantly » and doubles as a task-posting delay, so it is never raised under a debugger — the tier TB1 weighed —
  https://chromium.googlesource.com/chromium/src/+/main/base/test/test_timeouts.h
- Python docs, `unittest.mock.patch.object` (a fake in place of `select.select` for the expiry path) and `os.read`
  on a non-blocking descriptor (`BlockingIOError` when nothing is there, `b""` at end of file) —
  https://docs.python.org/3/library/unittest.mock.html, https://docs.python.org/3/library/os.html#os.read
