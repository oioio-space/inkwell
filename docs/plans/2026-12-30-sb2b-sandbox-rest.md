# SB2b — the rest of the sandbox review on amd64

Tier: **complete** (the sandbox boundary, `docs/engineering-principles.md` § 0 and § 4). Gate: `gates/SB2b.toml`.
Measurements: `gates/SB2b/PROBE.md` (P-1 to P-13). Decisions: ADR 0042, ADR 0044. Follows SB2p; precedes BR1.
Status: step 1 (specification, draft gate). No product code is written by this step.

## Why

`PROGRESS.md`, row 15, gives SB2b « the two security defects » and the rest of the findings of
`docs/reviews/2026-11-14-ultrareview-sandbox-bridge.md`. Each was measured again on the current tree:

- **Neither security defect is open.** The limits of another process: closed by SB2a1 (rule S-1). `setrlimit` on
  arm64: the call is in no allow-list, so the filter refuses it by default (P-4); the run on a real arm64 machine is
  A-2 of SB2a2.
- **But the proof of the first is hollow.** The tests that attack from a real target stay green when the rule is
  removed (P-1), because they attack `RLIMIT_CORE`, which another rule protects. With `RLIMIT_NOFILE` and the rule
  removed, a tier F target does change the limits of the process that launched it.
- **Two findings are open in the code**: the host output folder is polled 50 times a second in mount mode, where nothing
  can appear in it (P-5); the allow-list generator drops names in silence and nothing checks its output (P-6).
- **Three gaps in the tests**: no handshake deadline is ever seen to expire (P-11); no test sees the polled folder
  bound kill a run (the mutant « `watchDir` polls but never kills » passes the nine folder-bound tests); nothing guards
  the memory scope of a launch from GNOME (P-8, measured good).
- **One unexplained hang**: the `stock-window` job hung on `main` in row W1, after `aa-status.before`; the next
  occurrence must be diagnosable (SB2B-9).
- The rest is decisions, taken below.

One block is enough: 16 criteria, 2970 s of caps. No SB2c.

## Rules

| Id | Rule | Test |
|---|---|---|
| SB2B-1 | In mount mode (tier N, bounded output) the host folder is never polled: the tmpfs is the bound | `TestNoPollingInMountMode/N` |
| SB2B-2 | In tier F the folder is still polled, and going over its bound kills the run | `TestNoPollingInMountMode/F`, `TestPolledBoundKills` |
| SB2B-3 | A real target gets exactly EPERM for any `prlimit64` on another process, a query included, in N and F | `TestTargetCannotLimitAnotherProcess`, `TestEscape/*/prlimit-parent` |
| SB2B-4 | The product holds no constant that only tests read; the comments on `setrlimit` are true | criterion `constants` |
| SB2B-5 | A silent peer ends each wait of the launch handshake at its own 5 s deadline, with its own error | `TestHandshakeDeadline/{parent,launcher,mount}` |
| SB2B-6 | The two committed tables are what the generator gives; a name an architecture lacks has a reviewed row | `scripts/sidecar_allowlist_test.py`, task `lint:allowlist` |
| SB2B-7 | `internal/sidecar/seccomp-policy.md` describes the generator, the `prlimit64` rule, arm64 and the memory limits as they are, and cites files that exist | criteria `docs`, `constants` |
| SB2B-8 | Started from GNOME's overview on a stock Ubuntu 24.04, the engine runs in its aggregate memory scope | `VM-G` |
| SB2B-9 | A hang anywhere in the `stock-window` recording leaves its facts, taken while it still hangs, and fails the step | criterion `probe-bound` |
| SB2B-10 | Every item the older plans filed under this block is closed or accepted where it is written | criterion `docs` |

## Scope

### (a) No polling in mount mode (SB2B-1, SB2B-2)

`run` (`internal/sidecar/run.go`) starts `watchDir` only when `mount == nil`. That is the fact itself, not the plan's
intention, so `launchPlan.mounted()` and `isolated()` stay as they are. In mount mode the bound is held by the tmpfs
size and `RLIMIT_FSIZE`, and `directoryLimitHit` still names the cause. Tier N with a bound under one page gets no
mount (`newDirectoryMount`), so it is still polled.

Both tests are in a new file, `internal/sidecar/watch_linux_test.go`, and hold no clock bound: the duration of each
run is the target's own (helper mode `sleepms:N`).

`TestNoPollingInMountMode` watches the host folder with inotify during a run of 1 s and counts its opens. The mask
is `IN_OPEN | IN_CLOSE_NOWRITE`: identical successive events are merged by the kernel, so opens alone would read 1
whatever happens. Verdict: N at most 2 opens (1 measured; a cgroup placement fallback calls `prepareMount` again, so 2
is the most a correct run explains: a 400 ms poll would pass at 3, review round 1 N1), F at least 10 (52 measured),
the control that the probe
sees a poll. A queue overflow fails the test.

`TestPolledBoundKills` is the proof that the polled bound acts. A tier F run of `sleepms:10000` with a bound of
8 KiB; an undeclared file of 8193 bytes is written in the folder from the `afterReport` seam (the folder must be empty
at launch, and the target has not started), so only the poll can see it. Verdict: signal `SIGKILL` and `OutputLimit`.
The signal is what counts: `directoryLimitHit` sets `OutputLimit` from the folder's size alone. Measured on the
prototype: killed after 0.03 s; with a poll that never kills, the target ends by itself after 10 s and the test fails.
`TestRunDirectoryBound` does not prove this: there `RLIMIT_FSIZE` shares hold the bound and the run is not killed.

### (b) A real target that proves the pid rule (SB2B-3)

The helper's attack `prlimit-parent` moves from `RLIMIT_CORE` to `RLIMIT_NOFILE`, first as a query then as a change, and
accepts EPERM only. The change that matters is the resource: the helper already refuses `ESRCH`, the PID namespace's
answer in N; « EPERM only » tightens it (it accepts `EACCES`, `ENOENT` and `EFBIG` today). The test compares the
parent's `RLIMIT_NOFILE` before and after. The test names stay (the frozen inventory of SB2a1 requires them); the proof
that they now bite is mutant PRL1.

### (c) `setrlimit` (SB2B-4)

Delete `corelimit_linux_amd64.go` and `corelimit_linux_arm64.go`. The two values move to
`sysarch_linux_{amd64,arm64}_test.go`, beside `sysForkNumbers`. The comment becomes: « arm64 has setrlimit
(164); the allow-list refuses it; SB2a2 attacks it on a real machine (A-2) ». The value on arm64 does not change in
this block.

### (d) Handshake deadlines (SB2B-5)

`TestHandshakeDeadline`, in a new file `internal/sidecar/handshake_linux_test.go`: three parallel subtests on existing
seams (`rewriteLauncher`, `skipProceed`), no change of the product. Each run must end with the deadline's error:
`no tier report: … i/o timeout`, exit 125 with « no « proceed » from the parent », and `mount handshake: … i/o timeout`.
`TestHandshakeFailsClosed/no-report` keeps proving the cancellation, and its comment says so.

**The harness bound, under TB1** (`docs/plans/2026-12-22-tb1-clock-bounds.md`). A deadline that never expires must fail
the test by an assertion, so the wait is bounded; but a new `context.WithTimeout` is an undeclared liveness site, and a
declared row needs a measured Go host factor, which `testdata/clock-bounds.json` does not have (TB1c). The test
therefore adds no site: `Run(t.Context(), …)` runs in a goroutine that then writes « run ended: » and the test's name
to a `lineSink`, and the test waits with `waitLine` (`scope_linux_test.go`), whose 20 s timer is already in the ledger.
A wrong deadline fails with « target did not report run ended: TestHandshakeDeadline/… »; the test's context then ends
the run. **No row of `testdata/clock-bounds.json` and no ledger change is needed.** Checked on the two prototype files
added to an export of
HEAD: `clock_lint.py --check` reports 0 problems, and the same export with one `context.WithTimeout` control test
reports it.

A `testing/synctest` bubble cannot carry these tests: a goroutine blocked on a pipe or waiting for a process is not
durably blocked, so the bubble's time never advances (<https://pkg.go.dev/testing/synctest>).

The launcher's fourth wait (`awaitMountPin`) has no seam; adding one to the product for it is not worth it: the
parent's death and the caller's cancellation both end that launcher, and both are tested. [accepted ADR 0044]

### (e) The generator (SB2B-6, SB2B-7)

`scripts/sidecar-allowlist.py` gains one reviewed table for names arm64 lacks:

| Name | On arm64 |
|---|---|
| `access` | `faccessat` |
| `epoll_wait` | `epoll_pwait` |
| `lstat`, `stat` | `newfstatat` |
| `open` | `openat` |
| `readlink` | `readlinkat` |
| `arch_prctl` | nothing: x86 only |
| `poll` | pending: `ppoll`, block SB2a2 |

- A name an architecture lacks and that has no row is refused; so is a row for a name it has, and a target that is
  not itself in the reviewed list. A pending row is printed on every run, never silent.
- New verb `--verify`: render both files in memory from `syscalls-linux.txt` and compare them with the committed
  ones, no trace needed. `--check TRACE_DIR` is unchanged. Task `lint:allowlist` runs `--verify`, in `pregate` and in
  `ci:checks:image` (GitHub's `ci` job).
- **The two generated files do not change by a byte**: `ppoll` on arm64 widens the filter and belongs to SB2a2, with
  a run on that machine.

`internal/sidecar/seccomp-policy.md` is corrected where it is false:

- names are translated by that table, not « the observed » names; the reference to the deleted traces goes;
- « arm64 has no legacy setrlimit entry point »: it has 164, which the allow-list refuses;
- `prlimit64(any_pid, …)` and « a query-only prlimit64 remains allowed »: since S-1 only pid 0 is allowed, query
  included (the rule SB2B-3 proves);
- « memory.max is set to the page-rounded resident budget (memory.high is not written …) »: `scope_linux.go` writes
  `memory.high` at the resident budget and `memory.max` above it as the backstop (ADR 0044 point 1g).

The comment of `sysarch_linux.go` that cites `corelimit_linux_arm64.go` goes with the file.

### (f) The overview launch (SB2B-8)

`scripts/vm-desktop.sh overview PKG_DIR OUT_DIR`, a third verb: fresh overlay, install, then key presses sent by QMP
`send-key` (new verb `keys` of `scripts/vm_desktop_qmp.py`): Super, `inkwell`, Enter. GNOME Shell itself starts the
application, as for a person; `gio launch` or `gtk-launch` from SSH would not go through it. The state of the overview
is read on D-Bus (`OverviewActive`) before typing, never assumed after a delay. The verb `run` of SB2p is untouched.

Control: the same binary started from the SSH session must log the warning, and its cgroup must be that session's:
`/user.slice/user-UID.slice/session-N.scope` (measured: `session-13.scope`). Without it, an absent warning would prove
nothing if its text changed; « not under `user@` » alone would accept an empty fact or another service's cgroup.

### (g) The `stock-window` probe names what hung (SB2B-9)

On main run 52728694288, attempt 1 (39b9c343), the recording step stopped after « == SB2P-W1 » (10:24:39) until its
15 min limit (10:36:30). The artifact holds W1's `sysctl.before` and `aa-status.before`, nothing else. So the hang was
in W1, after `aa-status.before`: in `mark_kernel` (`journalctl`) or in the install. Neither wrote anything before it
ended; the install is only the likelier. The tools step of that attempt took 114 s to its first unpacked package,
against 7 s in attempt 2, which fits a slow or stalled download. Attempt 2 (same commit, install in 10 s) and candidate
run 52722470752 passed. No retry is added; the next occurrence must say where it is stuck.

In `scripts/stock-window-probe.sh`:

- `bounded SECONDS TEXT REPORT PARTIAL CMD...` runs CMD in its own process group (`set -m`) and returns its status.
  When the bound is spent, in this order: REPORT gets `exit=124 cmd=TEXT` and what PARTIAL holds; `OUT_DIR/hang.txt`
  names it too when REPORT is another file; then the facts, taken while CMD still hangs; then `TERM` to the group and
  to every descendant (listed with `pgrep -P` before the `TERM`: `sudo` may run its command in another process group);
  up to 5 s for all of them to end; `KILL` to what is left. Each signal goes first without `sudo`, then through it.
  CMD is waited for only once it is gone: what no signal reached is left behind. The status is 124. `timeout -k` alone
  would not do: it kills before anything is recorded, and CMD is often a shell function.
- **Any tripped bound fails the step.** The rows may go on (a row's purge, an `op`), but `OUT_DIR/hang.txt` is the
  flag: `main` then ends with 124 (an `EXIT` trap: a `||` around the recording would end `errexit` inside it), and the
  checker refuses every id of a recording that holds it, quoting it. A hang never ends green.
- **One watchdog over the whole recording**, whatever hangs and wherever: `main` runs `assert_mode` through `bounded`
  with 660 s and REPORT `OUT_DIR/hang.txt`, before the first row. The script itself survives and exits 124. A healthy
  recording takes about 5 min (attempt 2). At worst, the facts (7 of them) and the two `sudo` kills take 23 s each and
  `TERM` to `KILL` 5 s: 660 + 212 = 872 s, under the step's 15 min.
- **Every external command of the recording is bounded by `bounded`, no bare `timeout` left**: by its own bound below,
  else by the watchdog's. The one `timeout` of the script is inside `bounded`'s own facts and kills (`limited`), where
  `bounded` cannot bound itself.
- `op SECONDS TEXT CMD...` writes `running: TEXT` to the log and to `ops.txt` **before** the command, so that both
  name the operation in progress, and keeps its own bound, with REPORT `ops.txt`: 300 s for an install, remove or
  purge, 60 s for `apparmor_parser`, 180 s for the install and purge of the M8 container.
- The purge that starts a row (300 s), the three `journalctl` calls of `mark_kernel` and `record_kernel` (60 s each),
  the M8 `podman run` (300 s) and `self_check` (90 s) go through `bounded` too, with REPORT `OUT_DIR/hang.txt`. In M8
  the image pull, `apt-get update` and the install of `apparmor` are thus covered. What tripped inside the container is
  appended to `OUT_DIR/hang.txt` when it ends.
- A 300 s install bound also trips on a slow network, not only on a hang (in attempt 1 the tools step took 114 s to
  its first package): the partial output tells the two apart, progress lines against a last line that stays.
- The facts, each a `== command` line and its output. The first is a `ps` forest **without `sudo`**, there even when
  `sudo` is what hangs; the others go through `sudo`:
  - `ps -eo pid,ppid,stat,wchan:32,etime,cmd --forest` (twice: without, then with `sudo`);
  - `fuser -v` on `/var/lib/dpkg/lock-frontend`, `/var/lib/dpkg/lock`, `/var/cache/apt/archives/lock` and
    `/var/lib/apt/lists/lock`;
  - `journalctl --no-pager -n 200 -u apparmor -u snapd.apparmor -u unattended-upgrades -u 'apt-daily*'`;
  - `tail -n 100 /var/log/apt/term.log /var/log/dpkg.log`, which name the package or maintainer script running;
  - `ss -tnp`, which shows the socket of a stalled download;
  - `systemctl list-jobs --no-pager`, which shows a maintainer script waiting on a unit.
- Each of those commands is bounded **from outside `sudo`** (`timeout -k 2 20 sudo -n …`) and abandoned 3 s later if
  it still has not returned; its output goes through a file, never a pipe that a left-behind process would hold. It
  writes `sudo: no answer in 20 s` (`ps: …` for the first one, the tool's name as root), so that a hung tool costs its
  own lines only. They run through `sudo -n` when the user is not root (`apt` and `dpkg` are root: `wchan` and
  descriptors are blank otherwise), directly when root (M8 has no `sudo`). A missing tool writes `missing: NAME`.
- `alive PID` reads `/proc/PID/stat` with `read`, not `$(<file)`: on bash 5.2.21 (the runner, the CI image) a failed
  `$(<file)` ends a shell under `set -e` even in an `if`; bash 5.3 (this machine) goes on.
- M8 carries `alive`, `limited`, `as_root`, `tree`, `fact`, `hang_facts`, `signal`, `kill_tree`, `bounded`, `op`,
  `fact_limit` and `kill_wait` into the container with `declare -f`.
- The last lines call `main` only when the script is executed, not sourced.

The checker reads one new thing, the flag: `ARTIFACT_DIR/hang.txt` present refuses every id. No change to
`.github/workflows/ci.yml`: the `ci` job already runs these tests through `test:py` on bash 5.2.21.

Tests in `scripts/stock_window_check_test.py`, with `sudo`, `ps`, `fuser`, `journalctl`, `tail`, `ss` and `systemctl`
stubbed on `PATH`. A hung command ends by itself after a few seconds, so that no mutant hangs the test; the `ps` stub
says whether it still lives. The shell under test is `bash --norc`: with a socket on stdin and no `SHLVL`, `bash -c`
reads `~/.bashrc`, which puts the system `PATH` before the stubs.

| Test | What it requires |
|---|---|
| `test_op_records_a_hang` | bound 1 s: `running:` in `ops.txt` while the command runs; `exit=124` before the first fact, partial output, every fact, the line in `hang.txt`; `ps` saw it alive; dead after |
| `test_watchdog_records_a_hung_step` | `main --assert` with a recording that hangs and a budget of 1 s: the same in `hang.txt`, status 124 |
| `test_watchdog_keeps_the_step_failing` | a recording that fails ends at once with its status (`set -e` kept), no report |
| `test_watchdog_tripped_purge_fails_the_step` | a hung purge: the row goes on, status 124, the checker refuses the true row beside `hang.txt` |
| `test_op_survives_a_fact_that_hangs_or_is_missing` | a hung `fuser` and an absent tool: the other facts, the line, the kill |
| `test_op_kills_a_hang_that_left_the_group_and_ignores_term` | a `setsid` hang that ignores `TERM` is dead |
| `test_op_abandons_a_sudo_that_hangs` | a `sudo` that `timeout` cannot end: `no answer in 1 s`, the first `ps` and the later facts |
| `test_op_returns_when_no_signal_reaches_the_hang` | no signal lands: `op` returns, the process still alive |
| `test_op_keeps_the_status_of_a_command_that_ends` | status and output of a command that ends, as before |
| `test_every_op_is_bounded` | static: numeric bounds, each under the watchdog's; `journalctl`, purge, `podman`, `--check` bounded; no `timeout` outside `limited`; first fact without `sudo`; worst case within the step's `timeout-minutes` |

The mutant runner has no shell kind (`go`, `vitest`, `e2e`, `playwright`), so these mutants are the tests' own, not
catalogue entries. Each was applied to the prototype:

| Probe mutant | Red (`test_` omitted) |
|---|---|
| `running:` printed after the command | `op_records_a_hang`, `op_keeps_the_status…` |
| `exit=124` written after the facts | `op_records_a_hang`, `watchdog_records…`, `watchdog_tripped_purge…` |
| no `KILL`; only the group killed | `op_kills_a_hang_that_left_the_group…` |
| `journalctl` of `mark_kernel` unbounded; budget 3600 s; an install bound of 9999 s | `every_op_is_bounded` |
| the row's purge unbounded; no flag test at the end; checker ignores `hang.txt` | `watchdog_tripped_purge…` |
| an `op` trip not named in `hang.txt` | `op_records_a_hang` |
| CMD always waited for | `op_returns_when_no_signal…` |
| a fact waits for its command | `op_abandons_a_sudo…` |
| no fact without `sudo`; a bare `timeout` for `--check` or M8 | `every_op_is_bounded` |
| no `ss`; no `list-jobs` | `op_records_a_hang`, `watchdog_records…` |

## Fact formats

One folder `OUT_DIR/VM-G/`, judged by `scripts/stock_window_check.py`; the script under test judges nothing.

| File | Content | Verdict |
|---|---|---|
| `session.txt`, `sysctl.before`, `sysctl.after` | as SB2p | `wayland`; 1 and 1 |
| `ops.txt` | the package command | `install`, exit 0 |
| `overview.opened` | `gdbus` answer for `OverviewActive` | `(<true>,)` |
| `pids.txt` | PID of `inkwell`, one | exactly one number |
| `ancestors.txt` | `comm` of each ancestor, comma separated | the first is `gnome-shell` |
| `cgroup.txt` | `/proc/PID/cgroup` | ends with `/user@UID.service/app.slice/app-gnome-io.github.oioio_space.Inkwell-PID.scope`, same PID |
| `window.txt` | AT-SPI listing, as SB2p | the window `Inkwell` of the PID of `pids.txt`, real size, showing |
| `sidecar.N.cgroup` | the same file for each running sidecar | at least one, each in `app.slice/inkwell-sandbox-PID-….scope/run-…`, PID that of `pids.txt` |
| `app.log` | the journal of that PID, read 5 s after the window | holds `typst: offline`, not `aggregate memory scope unavailable` |
| `ssh.cgroup`, `ssh.log` | control | `/user.slice/user-UID.slice/session-N.scope`; holds `typst: offline` and `aggregate memory scope unavailable` |

New checker tests (names the gate reads): `test_refuses_` + `app_outside_its_gnome_scope`,
`app_not_started_by_the_shell`, `scope_warning`, `sidecar_outside_the_sandbox_scope`, `control_without_the_warning`,
`control_inside_the_user_manager`, `closed_overview`.

A tripped bound of the probe (SB2B-9), in `ops.txt` for an `op`, else in `OUT_DIR/hang.txt`:

| Line | Content |
|---|---|
| `exit=124 cmd=TEXT` | TEXT: the operation, or `the whole recording` |
| indented | what an `op`, a `journalctl` or `--check` had printed |
| indented `== COMMAND` | one per fact command, then its output, `missing: NAME`, `exit=N`, `sudo: no answer in 20 s` |

`ops.txt` also holds a `running: TEXT` line before each operation. `OUT_DIR/hang.txt` exists only when a bound tripped:
for an `op` it holds `exit=124 cmd=TEXT` and `facts in SB2P-<id>/ops.txt`. The checker then refuses every id.

## Mutants

In `scripts/netsim/mutants.toml`, block `SB2b`. Ids by subject, so that none reads like a block id of `PROGRESS.md`.

| Id | Edit | Test | Expected text |
|---|---|---|---|
| WD1 | `watchDir` started in every mode | `TestNoPollingInMountMode` | `SB2B-1: host folder polled` |
| WD2 | `watchDir` never started | `TestNoPollingInMountMode` | `SB2B-2: host folder not polled` |
| WD3 | `watchDir` polls but neither records nor kills | `TestPolledBoundKills` | `the polled bound did not kill` |
| PRL1 | the pid check of `prlimit64` removed | `TestTargetCannotLimitAnotherProcess` | `S-1 prlimit64` |
| HS1 | the parent's report deadline set to one hour | `TestHandshakeDeadline` | `did not report run ended: TestHandshakeDeadline/parent` |
| HS2 | the launcher's « proceed » deadline set to one hour | `TestHandshakeDeadline` | `did not report run ended: TestHandshakeDeadline/launcher` |
| HS3 | the parent's mount deadline set to one hour | `TestHandshakeDeadline` | `did not report run ended: TestHandshakeDeadline/mount` |

A timeout of the test binary is not a catch: hence the `waitLine` bound of (d). WD1, WD2, WD3 and HS1 to HS3 were tried
on the prototypes with an overlay, each caught; PRL1 was tried by hand (P-1). The generator's refusals and the probe's
bound are their own tests, each on an altered table, list or stub.

## Out of scope

- arm64: `setrlimit` on a real machine, `ppoll`, the engine itself → SB2a2. The bridge → BR1.
- The window of an unpackaged binary on stock Ubuntu 24.04 → SB2t.
- `SysProcAttr.UseLandlock` (golang/go#68595): Go 1.28, not released; the tree uses 1.26.4. It stays a note on the
  SB2b line of `PROGRESS.md`, moved to the SB2a2 line when this block closes → SB2a2.

## Decisions to record

Taken here within the autonomy rule. Step 2 writes the texts; this step edits neither the ADRs nor the log.

| Item | Decision | Reason |
|---|---|---|
| RS1, socket `core_pattern` | accepted; the product changes nothing; **a desktop crash notice may reappear (W49)** | the kernel ignores the limit there by design; systemd 262 stores no core below one page but journals one record with `MESSAGE_ID=SD_MESSAGE_COREDUMP`, the id ABRT follows to raise GNOME's notice. Off by default here, absent on Ubuntu 24.04 (P-7). ADR 0042 A5 already states the guarantee for pipe and file modes only |
| option e, userland ELF loader | rejected for good | a new loader in the trusted part, to spare one journal record and, on a socket-mode machine, the crash notice it can raise |
| RS3, one kernel log line per stop | accepted | names no project path; rate limited |
| RS6, counters lost with a collected scope | accepted | the cause is `unknown`, never a false zero |
| T3, dirty pages never written back | accepted | `memory.max` bounds them, and no production path writes to disk |
| R2c, a bound set above the application | accepted; no watchdog on ancestors | it is the person's or the system's own limit. inkwell cannot set `memory.high` there; a 10 ms poll loses to a fast allocation, and would stop a document because the application filled the slice |

**What happens the day a development machine runs socket mode:** `requireGuaranteedCorePattern`
(`coredump_linux_test.go`) fails the core tests with « RS1 », so local gates that run them turn red. They are not
skipped or relaxed: the integrator tells the owner and opens a block that revisits ADR 0042 A5 on that machine's facts.
The owner is told of the possible notice when this decision is presented.

**ADR 0042, proposed text:**

> **Amended (2026-12-30, SB2b)**: RS1, RS3 and RS6 are accepted. Socket mode, read in systemd 262 and Linux 7.0: the
> kernel sends the core whatever `RLIMIT_CORE` says; `systemd-coredumpd` saves nothing when the limit is under a page,
> but journals one record under `SD_MESSAGE_COREDUMP`, so **a desktop crash notice may reappear** (W49). The
> development machine now runs systemd 262, still with the pipe. The guarantee stays stated for pipe and file modes.
> The userland ELF loader (option e) is rejected. In A6, the watch-dir backstop applies only to a run without an output
> mount (SB2b); with a mount, the tmpfs size is the bound.

**ADR 0044, proposed text:**

> **Amended (2026-12-30, SB2b)**: in mount mode the host output folder is not polled; the private tmpfs is its bound. A
> run without a mount (tier F, or tier N with a bound under one page) is still polled. A bound on an ancestor cgroup
> stays the kernel's to enforce (R2c). The pid rule of `prlimit64` is proved by a target that attacks `RLIMIT_NOFILE`:
> on `RLIMIT_CORE` another rule answers first. The launcher's wait for the mount has no deadline test. Dirty pages of a
> stalled device stay bounded by `memory.max` (T3).

**`docs/autonomous-decisions.md`, proposed entry:** « 2026-12-30, SB2b: one block, no SB2c; both « security defects » of
row 15 were already closed, the real gap was a test that proved nothing; RS1, RS3, RS6, T3 and R2c accepted (RS1: a
desktop crash notice may reappear, W49, on a socket-mode machine), option e rejected; alternatives: a watchdog on
ancestors (racy, stops the wrong process), a report to systemd asking for `COREDUMP_REJECT` (public text, hers to send).
»

Also in step 2: row 15 and the SB2b line of `PROGRESS.md` say what was found, and the SB2b line names the
`stock-window` hang of run 52728694288 (the integrator edits `PROGRESS.md`); the pointer « → SB2b » of the SB2a1 entry
there (deferred gate L1, closed on 2026-11-21, 89808900) goes; the open items of the crash-reports plan (4), the
dirty-pages plan (1) and `gates/SB2a1/SIMPLIFY.md` (9) get `[done]` or `[accepted ADR NNNN]`; so does the « memory
scope » line of `docs/plans/2026-12-30-sb2p-apparmor-package.md` (answered by P-8); the row B-1 of
`docs/plans/2026-11-14-sb2-sandbox-tiers.md` is marked superseded (`--verify` in `ci:checks:image`, which `ci:core`
includes, replaces its `--check` in `ci:core`).

Step 2 changes `test:py` and scripts that `gates/SB2p.toml` names: the gate guard will probably ask for overrides in
`gates/guard-overrides.json`, as for SB2p; the integrator writes them.

## Owner decision

None is needed: no promised guarantee is removed. Optional, hers because it is a public text: propose to systemd that
`systemd-coredumpd` answer `COREDUMP_REJECT` when the limit is 1. The block does not wait for it.

## Durations and caps

| Measured on this machine, 2026-12-30 | Seconds |
|---|---|
| `boundary`, four parts at the same time, three runs | 37.5 / 37.4 / 37.4 (one after the other: 115) |
| the prototypes of (a) and (d), with `-race`, compiled | 10; 26 with a mutated deadline |
| three SB2a1 mutants of the same package | 10.4 |
| the ten probe tests on the prototype of (g), three runs | 19.0 / 20.1 / 17.9 |
| VM: install, overview launch, control | 55 |
| `checker` as it stands | 4.4 |
| candidate run 52722470752, whole | 21 min |

Caps (s): documents 20 each; `tests` 420 (compiled with `-race`, possibly cold); `boundary` 300; `allowlist` 300 + 60;
`checker` 300; `probe-bound` 60; `mutants` 20 + 600 (HS1 to HS3 last about 25 s each when they bite); `vm-overview`
120 + 300 + 30; `clock-lint`, `inventory`, `jobs` 60 each; `github` 180. Sum 2970 s; `max_minutes = 55`. Every measured
cap is above 1.5 times its longest run; those of code not yet written are checked again on the witness, before the
freeze.

Step 2, done by an agent: about 2 min of writing (some 15 000 tokens), then the runs: about 5 min of local tests and
mutants per iteration, 21 min of candidate run, about 5 min of gate. Reviews and their fixes are not estimated.

## Order of step 2

The FR1 order: a rehearsal needs a witness on which every red criterion is green, so the code comes before the freeze.

1. Measure: each cap against its command.
2. Spec: this plan and the gate, corrected.
3. Blind review of both.
4. Prototype in the worktree: everything the red criteria read (table below).
5. `/simplify`.
6. `gates/SB2b/FREEZE.md` and `REVIEW.md`.
7. Rehearsal, the witness green.
8. Freeze commit (the specification).
9. Witness commit (the files of the table), then candidate run and gate.

| Red criterion | Step-2 files that turn it green |
|---|---|
| `docs` | ADR 0042, ADR 0044, `internal/sidecar/seccomp-policy.md`, the crash-reports, dirty-pages, SB2p and SB2 plans, `gates/SB2a1/SIMPLIFY.md`, `PROGRESS.md` (integrator) |
| `constants` | `corelimit_linux_amd64.go` and `corelimit_linux_arm64.go` deleted, `sysarch_linux_amd64_test.go`, `sysarch_linux_arm64_test.go`, `sysarch_linux.go` (comment) |
| `tests` | `internal/sidecar/run.go`, `watch_linux_test.go`, `handshake_linux_test.go` |
| `allowlist` | `scripts/sidecar-allowlist.py`, `scripts/sidecar_allowlist_test.py`, `mise.toml` |
| `checker` | `scripts/stock_window_check.py`, `scripts/stock_window_check_test.py` |
| `probe-bound` | `scripts/stock-window-probe.sh`, `scripts/stock_window_check.py` (the `hang.txt` refusal), `scripts/stock_window_check_test.py` |
| `mutants` | `scripts/netsim/mutants.toml`, the files of `tests`, `internal/sidecar/escape_contract_linux_test.go` |

`vm-overview` is judged after the candidate run; it needs `scripts/vm-desktop.sh` and `scripts/vm_desktop_qmp.py`.

## Not confirmed

- Socket mode was read in the sources of Linux and systemd, not run: turning it on changes this machine's
  `kernel.core_pattern`.
- `setrlimit` on arm64 is refused by the interpreted filter, not seen on a real machine → SB2a2.
- The caps of `tests`, `allowlist` and `mutants` rest on prototypes.
- **The `stock-window` hang** (main run 52728694288, attempt 1): neither its place (`mark_kernel` or the install) nor
  its cause is established; the integrator investigates, SB2b only makes the next one diagnosable. Read, none proved to
  apply: the first install also downloads the package's dependencies, and apt steps silent for 15 minutes are reported
  on hosted 24.04 runners (actions/runner-images #15040, about `apt-get update`); `needrestart` can wait on a debconf
  prompt (the probe already sets `DEBIAN_FRONTEND=noninteractive`). `DPkg::Lock::Timeout` covers the dpkg locks only:
  apt takes the archives lock with no wait and fails at once there, which would not hang. No report was found of
  `apparmor_parser -r` hanging in a postinst on 24.04.
- The probe's diagnostics (g) ran on stubs: the ten probe tests and the two trap tests, 12 of 12 here and in the pinned
  CI image (bash 5.2.21) as user 1001 and as root (`SB2b-py-review-report.md`). Not run: on a runner, under a real
  `sudo`, the whole M8 row, or on a process in uninterruptible sleep.
- A hung `sudo` cannot be signalled by the user: it is abandoned, not ended, and so is a process in uninterruptible
  sleep. The script then goes on and exits, but what is left behind still holds the job log's pipe, so the runner may
  wait for it until the step's limit. The facts are written by then. Abandonment was proved with a `timeout` stub that
  signals nothing, not with a real `sudo`.

## Sources

Read 2026-12-30.

- `prlimit(2)`: changing another process needs `CAP_SYS_RESOURCE` or the same ids, hence the reach of a tier F target,
  which keeps the person's uid — <https://man7.org/linux/man-pages/man2/prlimit.2.html>.
- `inotify(7)`: identical successive events are merged when unread, hence the mask of the polling test —
  <https://man7.org/linux/man-pages/man7/inotify.7.html>.
- Linux v7.0 `include/uapi/asm-generic/unistd.h`: `__NR_setrlimit` 164, the table arm64 uses —
  <https://github.com/torvalds/linux/blob/v7.0/include/uapi/asm-generic/unistd.h>.
- Linux v7.0 `fs/coredump.c`, l. 726 and 979 — <https://github.com/torvalds/linux/blob/v7.0/fs/coredump.c>.
- systemd v262 `src/coredump/coredump-worker.c`, `coredump-submit.c`, `coredump-manager.c`, and `NEWS` —
  <https://github.com/systemd/systemd/tree/v262/src/coredump>.
- cgroup v2, `memory.max` and the OOM killer (R2c, T3) —
  <https://github.com/torvalds/linux/blob/v7.0/Documentation/admin-guide/cgroup-v2.rst>.
- GNOME Shell 46.0 `src/shell-global.c`, l. 1431: every application the Shell starts gets a systemd scope —
  <https://gitlab.gnome.org/GNOME/gnome-shell/-/blob/46.0/src/shell-global.c>; its name `app-gnome-NAME-PID.scope`,
  `libgnome-desktop/gnome-systemd.c`, l. 81 —
  <https://gitlab.gnome.org/GNOME/gnome-desktop/-/blob/44.0/libgnome-desktop/gnome-systemd.c>.
- QEMU QMP `send-key` — <https://www.qemu.org/docs/master/interop/qemu-qmp-ref.html>.
- Go, Landlock in `SysProcAttr`: accepted, milestone Go 1.28 — <https://github.com/golang/go/issues/68595>.
- `testing/synctest`, what is durably blocked — <https://pkg.go.dev/testing/synctest>.
- `sudo(8)`, « Signal handling » (`man sudo` on this machine) — <https://www.sudo.ws/docs/man/sudo.man/>.
- apt, `apt-pkg/deb/debsystem.cc` (`DPkg::Lock::Timeout`) and `apt-private/private-install.cc` (archives lock), branch
  `main` — <https://github.com/Debian/apt/blob/main/apt-pkg/deb/debsystem.cc>.
- Hosted runner, silent apt — <https://github.com/actions/runner-images/issues/15040>.
- `needrestart` waiting on debconf — <https://github.com/tui-tools/tui-kit/issues/32>.
- Bash manual, « Bash Startup Files » (`bash -c` with a socket on stdin reads `~/.bashrc`; `--norc` stops it) and
  « Job Control » (`set -m` gives each job its own process group) —
  <https://www.gnu.org/software/bash/manual/bash.html#Bash-Startup-Files>.
