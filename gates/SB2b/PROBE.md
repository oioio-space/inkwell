# SB2b probe: what is still true of the ten items

Measured 2026-12-30 on the tree 39b9c343 (branch `SB2b`), nothing in the tree changed: the probes are test files and
mutated sources given to `go test -overlay`, kept outside the repository. Machine: Fedora 45, kernel 7.3.7, systemd
262.2, Go 1.26.4, tier N available. Every test ran through `scripts/heavy.sh`.

| # | Item | State | Proof |
|---|---|---|---|
| 1 | `prlimit64` on another process | closed by SB2a1 (S-1); **its real-target test proves nothing** | P-1 |
| 2 | `NoNetwork` without a mount namespace under AppArmor | closed by SB2a1 (T-3) and SB2p | P-2 |
| 3 | cgroup to per-process fallback, « not empty » | closed by SB2a1 (T-6) | P-3 |
| 4 | `setrlimit` constant and its comment | open (dead code, false comment); no hole on amd64 or arm64 | P-4 |
| 5 | `watchDir` polls in mount mode | **open** | P-5 |
| 6 | allow-list generator | **open** | P-6 |
| 7 | RS1, RS3, RS6, option e | open as decisions only | P-7 |
| 8 | memory scope on a GNOME overview launch | measured: no defect; not yet guarded | P-8 |
| 9 | CI1c leftovers | closed by SB2a1, except the arm64 engine (SB2a2) | P-9 |
| 10 | golang/go#68595 | not usable before Go 1.28 | P-10 |
| + | SB2a1 residuals R1, R3, R8, R2c | R1 open; R3 and R8 closed; R2c is a decision | P-11 |

## P-1 `prlimit64`

The filter allows `prlimit64` only with pid 0, both 32-bit halves compared (`internal/sidecar/seccomp_linux.go:78-86`),
in both tiers. It is the only allowed call that can change another process (`sched_getaffinity` only reads).

The unit test bites: with the pid check removed, `TestSeccompPrlimitPidZero` fails (« verdict 0x7fff0000, want
0x50001 »). The tests with a real target do **not**: under the same mutant `TestTargetCannotLimitAnotherProcess/{N,F}`
and `TestEscape/*/prlimit-parent` pass. Cause: the attack changes `RLIMIT_CORE`
(`internal/sidecar/escape_contract_linux_test.go:85-87`), which the next rule of the filter, the core sentinel,
refuses whatever the pid. The same attack on `RLIMIT_NOFILE` (errors abbreviated):

```
as is  tier=N before={524288 524288} after={524288 524288} query=EPERM set=EPERM
as is  tier=F before={524288 524288} after={524288 524288} query=EPERM set=EPERM
no pid check  tier=N before={524288 524288} after={524288 524288} query=ESRCH set=ESRCH
no pid check  tier=F before={524288 524288} after={1000 100000}   query=ok set=ok
```

The last line is the escape: a tier F target changes the limits of the process that launched it.

## P-2 `NoNetwork` under the AppArmor restriction

The tier probe is a real launch, in N then in F, and a refused id map (EACCES) selects F
(`internal/sidecar/launch_linux.go`, `probeFacts`, `runProbe`). `TestProbeIsTheLaunch`,
`TestNoCapabilityNamespaceGivesF`, `TestRunNoNetwork` and `TestRunNoNetworkFallsBack` pass here with `-race`. Run
52722470752 (ac570778): `sandbox-stock` success (tier F, restriction on), `stock-window` success: SB2P-E1 `namespace`
with the profile, SB2P-E2 and SB2P-E3 `reduced` without it, each with `check: ok`. That check includes a completion
from tinymist, which is a `NoNetwork` launch. SB2p's VM-N and VM-B say the same on the desktop. Nothing is left to
measure for the rule. The same job later hung on `main` (run 52728694288, attempt 1): see P-13.

## P-3 The cgroup fallback

The second attempt accepts the empty slots of the first (`slotsReady` and `ownEmptySlots`,
`internal/sidecar/dir_linux.go`). `TestPlacementRefusedFallsBack` passes; mutant MS6 (`slotsReady = false`) guards it.

## P-4 `setrlimit`

`setrlimitSyscall` is read by two test files only (`helper_signal_linux_test.go`, `seccomp_rules_linux_test.go`): dead
in the product. The comment « arm64 has no legacy setrlimit syscall » stands in the amd64 file and is false: arm64
has number 164. The filter does not use the constant but `sysArch.setrlimit` (160 on amd64, none on arm64).

`setrlimit` is in neither allow-list (`internal/sidecar/syscalls-linux.txt`), so the default action refuses it. Filter
interpreted for typst, tinymist and the test program, tiers N and F, `RLIMIT_CORE` and `RLIMIT_NOFILE`:

```
amd64 nr=160 core=0x50001 nofile=0x50001      (0x50001 = EPERM)
arm64 nr=164 core=0x50001 nofile=0x50001
```

So « `setrlimit` never filtered on arm64 » (`PROGRESS.md`, row 15) is not a reachable hole. It is not run on a real
arm64 machine: that is A-2 of SB2a2, whose answer should be « already refused by the allow-list ».

## P-5 `watchDir`

`run` calls `watchDir` whatever the mode (`internal/sidecar/run.go:274`). In mount mode the outputs live on the
private tmpfs, so it walks an empty host folder every 20 ms. Opens of that folder, counted by inotify, during a run
of 1 s (IN_OPEN alone is merged by the kernel and gave 1 or 2: the probe also asks for IN_CLOSE_NOWRITE, which
alternates):

```
as is                        tier=N opens=51   tier=F opens=51
watchDir only without mount  tier=N opens=1    tier=F opens=51
```

With that change `TestRunDirectoryBound` and the three `TestOutputMount*` still pass. `TestNoPollingInMountMode` does
not exist.

## P-6 The allow-list generator

`scripts/sidecar-allowlist.py` writes a name for an architecture only if that architecture has it, and says nothing
otherwise. x/sys v0.51.0, 71 reviewed names: 71 on amd64, 63 on arm64. Dropped without a word: `access`, `arch_prctl`,
`epoll_wait`, `lstat`, `open`, `poll`, `readlink`, `stat`. `internal/sidecar/seccomp-policy.md` says the arm64 table
« translates the observed syscall names »: false. `--check TRACE_DIR` runs in CI (`mise run sidecar:trace`) and
compares trace names with the reviewed list; nothing compares the two generated files. Today both equal what the
generator gives. The traces the policy cites under `gates/L1/` no longer exist.

## P-7 Core dumps

- Linux v7.0 `fs/coredump.c`: `cprm->limit == 1` aborts in the pipe path only (l. 979); the socket path sets the
  limit to infinity (l. 726). `master` is the same.
- systemd v262: `coredump-worker.c` acknowledges with `COREDUMP_KERNEL | COREDUMP_WAIT`, never `COREDUMP_REJECT`;
  `coredump-submit.c:265` then refuses to save a core whose limit is below a page, and `coredump_submit` still
  journals « terminated abnormally without generating a coredump ». So in socket mode **no core is stored and one
  journal record is written**. Read in the source, not run.
- Here: systemd 262 is installed, `core_pattern` is still the pipe, `systemd-coredumpd.service` is `disabled`.
  Ubuntu 24.04 has systemd 255.4 (`gates/SB2p/VM-BASE.md`): no socket mode.
- `TestCorePatternGuaranteeScope/{pipe,file,socket,socket-request}` and `TestSandboxDeathStartsNoCoreHelper` pass.

## P-8 A launch from GNOME's overview, without a hand

The desktop VM of SB2p, its prepared base, the candidate `.deb` of run 52722470752, a scratch copy of the VM scripts
with key presses sent by QMP `send-key`: Super, `inkwell`, Enter. 55 s in all.

```
overview before (<false>,)  opened (<true>,)      ancestors gnome-shell,systemd
cgroup   …/user@1000.service/app.slice/app-gnome-io.github.oioio_space.Inkwell-2851.scope
sidecar  …/user@1000.service/app.slice/inkwell-sandbox-2851-27d2195c120d46c8ea77da84.scope/run-3
app.log  msg="typst: offline" network=namespace                    (no « memory scope unavailable »)
```

Control, the same binary started from SSH in the same session:

```
cgroup   …/user-1000.slice/session-13.scope
app.log  WARN sidecar aggregate memory scope unavailable; using per-process limits reason=unavailable
```

The warning of SB2p is the launch context, not a product defect.

## P-9 CI1c leftovers

Undelegated cgroup and the test that did not return: `TestCgroupSessionScopeDelegated`,
`TestCgroupRunLimitsVerifiedBeforeStart` and `TestCgroupWorkloadAndDescendantsInside` are `pass` in the `stock-amd64`
column of `gates/inventories/SB2a1.toml` and the job `sandbox-stock` is green (run 52722470752, 5 min 15 s), as is
`sandbox-tier-n`. In the `arm64` column they are `refused` until SB2a2.

## P-10 golang/go#68595

Closed, milestone Go 1.28, accepted; the tree uses Go 1.26.4. A note for the upgrade, nothing to do now.

## P-11 The residuals of SB2a1

- **R1, open.** No test lets a handshake deadline expire. All can be written with today's test seams:

  ```
  parent waits for the tier report    5.006 s  no tier report: read |0: i/o timeout
  launcher waits for « proceed »      5.009 s  exit 125, no « proceed » from the parent
  parent waits for the mount          5.007 s  mount handshake: read |0: i/o timeout
  ```

  With the deadline set to one hour each of the three hangs until the caller's own bound (20 s or 25 s).
- **R3, closed.** `TestFontFoldersExactlyThoseGiven/{F,F-provided-font}` are required cells of `stock-amd64`, green.
- **R8, closed.** The launcher and the namespace init arm the signal through one function. Without its `prctl`,
  `TestNamespaceInitChecksLaunchingParent` fails (« parent-death signal = 0 »); without the call in the launcher,
  `TestFiliation/parent-dies-before-arming` fails (« stale parent accepted »).
- **R2c, a decision**: plan, « Decisions to record ».

## P-12 The review's points on the tests, replayed

With an overlay that makes `watchDir` poll but neither record nor kill, `TestRunDirectoryBound`,
`TestRunDirectoryWithinBound`, `TestOutputMount*` and `TestDirectoryBoundAllowsUnevenOutputs` pass with `-race`
(13.6 s): nothing proves that the polled bound kills.

Prototypes of the plan's two new test files, given by overlay, with `-race`:

| Variant | Result |
|---|---|
| as is | the three deadlines end at about 5 s with their errors; `NoPolling/N` fails (51 opens) |
| fix | polling green (N 1, F 52), `TestPolledBoundKills` green (0.03 s) |
| WD2, never polled | `NoPolling/F` fails (2 opens); `TestPolledBoundKills` fails (10 s) |
| WD3, polls, never kills | `TestPolledBoundKills` fails (10 s); polling tests green |
| HS1, HS2, HS3, deadline of one hour | the subtest fails at 20 s, « target did not report run ended » |

Clock lint: the two files added to an export of HEAD give `clock bounds: 0 problem(s)` against HEAD's ledger; adding a
control test with a `context.WithTimeout` gives one undeclared site. So no row and no ledger change. The criterion
`clock-lint` reads the tree, which this step does not change: it says nothing of step 2 until the files exist.

## P-13 What hung (SB2B-9)

Main run 52728694288, attempt 1: `stock-window` printed « == SB2P-W1 » at 10:24:39, then nothing until the step's limit
at 10:36:30; W1 has `sysctl.before` and `aa-status.before` only. So `mark_kernel` or the install; the cause is not
established. The tools step took 114 s to its first unpacked package (10:21:18 to 10:23:12), 7 s in attempt 2.

Prototype of the plan's (g), as of review round 3, in a scratch copy of `scripts/`, never in the tree:

| Run | Result |
|---|---|
| the ten tests, host (bash 5.3.15), the `probe-bound` command three times | green; 19.0 / 20.1 / 17.9 s, cap 60 |
| the reviewer's eight mutants (`running:` late, `exit=124` late, no `KILL`, group only, `journalctl` unbounded, purge unbounded, budget 3600, install bound 9999) | each red |
| eleven more (no flag at the end, `op` trip not flagged, checker ignores the flag, always `wait`, no abandonment, no `ps` without `sudo`, bare `timeout` for `--check` and for M8, no `ss`, no `list-jobs`), after the base run green | each red |
| `shellcheck` 0.11.0; `clock_lint --check` on a copy of the worktree with the new tests | exit 0; 0 problems |

The mutants are named with their red test in the plan, (g). The final script's ten probe tests and two trap tests ran in
the pinned CI image (bash 5.2.21) as user 1001 and as root, 12 of 12 both times, as on this machine
(`SB2b-py-review-report.md`).

Found on the way: in a `bash -c` with no `SHLVL` and a socket on stdin, `~/.bashrc` runs and puts the system `PATH`
before the stubs (the real `sudo` ran, three tests red); the tests use `bash --norc`.

## Criteria after the review

Each command of `gates/SB2b.toml` run verbatim with `bash -c` from the worktree root, 2026-12-30.

| Criterion | Expect | Exit | Seconds | Cap | `red_because` matches |
|---|---|---|---|---|---|
| plan | pass | 0 | 0.0 | 20 | |
| docs | red | 1 | 0.0 | 20 | yes |
| constants | red | 1 | 0.0 | 20 | yes |
| tests | red | 1 | 1.4 | 420 | yes |
| boundary | pass | 0 | 37.4 | 300 | |
| allowlist | red | 1 | 0.0 | 300 + 60 | yes |
| checker | red | 1 | 4.4 | 300 | yes |
| probe-bound | red | 1 | 0.1 | 60 | yes |
| mutants | red | 1 | 0.1 | 20 + 600 | yes |
| vm-overview | after-candidate | 1 (no `GITHUB.md`) | 0.0 | 120 + 300 + 30 | |
| ux | pass | 0 | 0.0 | 20 | |
| clock-lint | pass | 0 | 6.4 | 60 | |
| inventory | after-candidate | 0 | 7.6 | 60 | |
| jobs | after-candidate | 1 (no `GITHUB.md`) | 0.0 | 60 | |
| github | after-candidate | 1 (no `GITHUB.md`) | 0.0 | 180 | |
| simplify-report | after-candidate | 1 (no report) | 0.0 | 20 | |

## Criteria after review 2

The five commands verbatim with `bash -c` from the worktree root, 2026-12-30, while two other workers were editing Go
files, scripts and docs in the tree.

| Criterion | Expect | Exit | Seconds | Cap | Note |
|---|---|---|---|---|---|
| plan | pass | 0 | 0.0 | 20 | |
| docs | red | 0 | 0.0 | 20 | green now: step-2 docs are in the tree (red on the base, table above) |
| checker | red | 1 | 4.5 | 300 | `red_because` matches |
| probe-bound | red | 1 | 0.1 | 60 | `red_because` matches; on the prototype copy: exit 0, 3.9 s |
| clock-lint | pass | 0 | 6.6 | 60 | |
