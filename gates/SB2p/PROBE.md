# SB2p probe: does the installed `.deb` open a window on a stock Ubuntu 24.04?

Measured 2026-12-30. **No**, on amd64. The arm64 leg could not test.

## What ran

- Run **52691453280** of `.github/workflows/sandbox-probe.yml`, jobs `stock window (ubuntu-24.04)` and
  `stock window (ubuntu-24.04-arm)`, on branch `SB2p` at commit 075fa398, script `scripts/stock-window-probe.sh`.
- Dispatch: `gh workflow run sandbox-probe.yml --ref SB2p -f packages_run_id=52675848235`.
- Package: the `desktop-packages` artifact of run **52675848235**, version `0.0.0-dev.e6baf43d`.
- The script installs the `.deb` on the host, launches `/usr/bin/inkwell` under Xvfb and its own session bus, with
  fresh temporary profile folders and no `WEBKIT_DISABLE_*` variable.

## The machine (Q1-Q7, amd64)

Kernel 7.0.0-1020-azure; `kernel.apparmor_restrict_unprivileged_userns` = 1; AppArmor on; no `bwrap`, `webkit` or
`inkwell` profile, before and after the install; bubblewrap 0.9.0-1ubuntu0.3; `libwebkitgtk-6.0-4`
2.52.6-0ubuntu0.24.04.2; inkwell 0.0.0~dev.e6baf43d-1.

## The answers (Q8-Q16)

No window after 30 s; the application exited by itself with status 2; no `WebKitWebProcess`, no
`WebKitNetworkProcess`, no `bwrap` process left; one colour on the screen. The four lines that matter:

```
bwrap: setting up uid map: Permission denied
ERROR **: Failed to fully launch dbus-proxy: Child process exited with code 1
apparmor="AUDIT" operation="userns_create" profile="unconfined" comm="bwrap" target="unprivileged_userns"
apparmor="DENIED" operation="capable" profile="unprivileged_userns" comm="bwrap" capname="setpcap"
```

(The kernel lines are shortened; the full ones are under « Records ».)

## Reading

It is WebKit's sandbox, not Xvfb or the software rendering: the kernel moves `bwrap` into Ubuntu's
`unprivileged_userns` profile when it creates its namespace, then denies it the capability and the write of its id
map; `bwrap` says so; WebKit turns the failed launch of its D-Bus proxy into a fatal error. The Go trace in the log
is the consequence of that abort (`SIGTRAP`), not its cause.

## What it does not prove

- arm64: the artifact held no arm64 `.deb` (« found 0 .deb »), so nothing was launched there.
- A real desktop session (GNOME on Wayland): this is a server image with Xvfb. The VM criterion covers it.
- That the profile fixes it: no profile was loaded. `stock-window` proves that in step 2.

## Records

The raw files (`q-ubuntu-24.04.txt`, `app-log-excerpt-ubuntu-24.04.txt`, `q-ubuntu-24.04-arm.txt`) are untracked
(`/gates/*/*` keeps only `*.md`), so the answers of run 1 are copied here; the Go trace of Q15 is left out. The
decisive raw lines of runs 2 and 3 are in [EVIDENCE.md](EVIDENCE.md).

amd64, Q1-Q14 and the three audit lines of Q16, verbatim:

```
Q1: kernel -> 7.0.0-1020-azure
Q2: kernel.apparmor_restrict_unprivileged_userns -> 1
Q3: AppArmor enabled -> apparmor on
Q4: bwrap/webkit/inkwell AppArmor profiles -> no bwrap/webkit profile
Q5: package for amd64 -> inkwell_0.0.0-dev.e6baf43d_amd64.deb
Q6: installed versions -> bubblewrap 0.9.0-1ubuntu0.3
Q6: installed versions -> inkwell 0.0.0~dev.e6baf43d-1
Q6: installed versions -> libwebkitgtk-6.0-4 2.52.6-0ubuntu0.24.04.2
Q7: AppArmor profiles after the install -> no bwrap/webkit profile
Q8: window named inkwell after at most 30 s -> no window
Q9: application still running -> no, exit status 2
Q10: WebKitWebProcess -> none
Q11: WebKitNetworkProcess -> none
Q12: bwrap process -> none
Q13: distinct colours on screen -> 1
Q14: exit status -> 2 (exited by itself, before SIGTERM)
Q16: kernel log (apparmor, bwrap, DENIED) -> Dec 30 06:03:39 runnervmdxvd2 kernel: audit: type=1400 audit(1798610619.867:127): apparmor="AUDIT" operation="userns_create" class="namespace" info="Userns create - transitioning profile" profile="unconfined" pid=3750 comm="bwrap" requested="userns_create" target="unprivileged_userns" execpath="/usr/bin/bwrap"
Q16: kernel log (apparmor, bwrap, DENIED) -> Dec 30 06:03:39 runnervmdxvd2 kernel: audit: type=1400 audit(1798610619.868:128): apparmor="DENIED" operation="capable" class="cap" profile="unprivileged_userns" pid=3754 comm="bwrap" capability=8  capname="setpcap"
Q16: kernel log (apparmor, bwrap, DENIED) -> Dec 30 06:03:39 runnervmdxvd2 kernel: audit: type=1400 audit(1798610619.868:129): apparmor="DENIED" operation="open" class="file" info="Failed name lookup - disconnected path" error=-13 profile="unprivileged_userns" name="proc/3754/uid_map" pid=3754 comm="bwrap" requested_mask="wr" denied_mask="wr" fsuid=1001 ouid=1001
```

arm64, verbatim:

```
Q1: kernel -> 7.0.0-1020-azure
Q2: kernel.apparmor_restrict_unprivileged_userns -> 1
Q3: AppArmor enabled -> apparmor on
Q4: bwrap/webkit/inkwell AppArmor profiles -> no bwrap/webkit profile
Q5: package for arm64 -> found 0 .deb in the artifact: window NOT tested
```

## Measured before the freeze

All six are answered: PRE-1 and PRE-2 on the runner (run 2), PRE-3 to PRE-6 in a desktop VM on this machine (run 3).
The plan and the gate are corrected from them before the freeze (plan, « Order of step 2 »).

| Id | Question | How | Answer |
|---|---|---|---|
| PRE-1 | Does the profile on `/usr/bin/inkwell` cover WebKit's `bwrap` (window opens, labels)? | probe leg `candidate`, `ubuntu-24.04` | **Yes**, measured (run 2) |
| PRE-2 | Is Mu1 (profile without `userns,`) equivalent? | probe leg `mu1`, `ubuntu-24.04` | **No**, measured (run 2); Mu1 stays |
| PRE-3 | Duration of one VM `run`, hence the `vm-desktop` cap and `max_minutes` | hand-driven VM, this machine | 93 s with a restart; cap **600 s**, `max_minutes` 65 (run 3) |
| PRE-4 | Does the VM give a usable display to the screen dump? | same | **Yes**: 1280x800 `virtio-vga`, window 1214x768 (run 3) |
| PRE-5 | Is the session GNOME on Wayland, and does the fixture open in it? | same | **Yes**, `wayland`; only an **app-created** fixture is a proof (run 3) |
| PRE-6 | Magenta pixel count on a real preview, hence the W3 threshold | same | 235 575 and 240 345; threshold **100 000** (run 3) |

### Run 2: PRE-1 and PRE-2

- Run **52696302080** of `sandbox-probe.yml`, job `stock window`, `ubuntu-24.04`, on branch `SB2p` at commit 1a8cca93,
  dispatched 2026-12-30 07:38 CET with `packages_run_id=52675848235`, package
  `inkwell_0.0.0-dev.e6baf43d_amd64.deb`. The kernel differs from run 1 (7.0.0-1018-aws here,
  7.0.0-1020-azure in run 1); sysctl 1, AppArmor on and no bwrap profile are the same. Raw answers:
  [EVIDENCE.md](EVIDENCE.md), « Run 2 ».

| Leg | Q7b profile | Q8 window | Q9 | Q10 WebKitWebProcess | Q12 bwrap | Q12b labels | Q13 colours | Q14 |
|---|---|---|---|---|---|---|---|---|
| none | not installed | only the 1x1 helper window | exit 2 | none | none | n/a | 1 | 2, by itself |
| candidate | `inkwell` loaded | `Inkwell` 1280x800 | running | pid 3960 | 4 (2 xdg-dbus-proxy, 2 WebKitWebProcess) | every bwrap, WebKitWebProcess and WebKitNetworkProcess: `inkwell (unconfined)` | 717 | 0 after SIGTERM |
| mu1 | `inkwell` loaded | no window | exit 2 | none | none | none | 1 | 2, by itself |

- The `none` leg reproduces run 1. Its 1x1 window (`io.github.oioio_space.Inkwell`) is GTK's helper surface, not the
  application window.
- **PRE-1, yes**: the profile attached to `/usr/bin/inkwell` is inherited by WebKit's `bwrap` children and by both
  WebKit processes (label `inkwell (unconfined)`). The user namespace is created, the window opens and renders (717
  colours). The inference of the plan's profile section is now measured on the runner.
- **PRE-2, Mu1 is not equivalent**: the same profile without `userns,` keeps the window closed (exit 2, no WebKit
  process, `DENIED operation="userns_create" profile="inkwell"` in the kernel log). Mutant Mu1 stays, its named
  assertion stays W1.
- arm64: Q5 refused (no arm64 `.deb` in the CI artifact), as in run 1. Nothing new.

### Run 3: PRE-3 to PRE-6, desktop VM on this machine

- 2026-12-30 07:28 to 08:15, QEMU/KVM (4 vCPU, 6 GB), the noble cloud image pinned by the plan (SHA-256
  `6a81c375…5bb4d2`, matches `SHA256SUMS`), `ubuntu-desktop-minimal` 1.539.2, HWE kernel 7.0.0-56-generic, GNOME 46 on
  Wayland with autologin, `kernel.apparmor_restrict_unprivileged_userns` = 1, AppArmor enabled. Package
  `inkwell_0.0.0-dev.e6baf43d_amd64.deb` of run 52675848235; profile = the plan's block (`mu1`: without `userns,`).
- Decisive raw lines (windows, processes, kernel log, magenta counts, step durations, machine facts):
  [EVIDENCE.md](EVIDENCE.md), « Run 3 ». The probe's full report and throwaway scripts are not tracked.

| Run (fresh overlay) | Window | Exit | Magenta (R>240, G<15, B>240) | AppArmor `DENIED` |
|---|---|---|---|---|
| no profile | none | 2 | 0 | 2: `unprivileged_userns`, `bwrap` setpcap and uid_map |
| candidate profile | `Inkwell` 1214x768 within about 2 s | 0 on SIGTERM | 220 500 (not a proof, see below) | 0 |
| candidate, after a VM restart | same | 0 on SIGTERM | 220 500 (same) | 0 |
| mu1 | none | 2 | 0 | 1: `userns_create`, `profile="inkwell"`, `comm="bwrap"` |
| app-created project, before the edit | yes | still running | 0 (white page) | 0 |
| same, after an outside edit of `main.typ` | yes | 0 on SIGTERM | 235 575 (232 610 exact), 2 s after the edit | 0 |
| second launch, that file as argument | yes | 0 on SIGTERM | 240 345 | 0 |

Facts (the counts of this table are those of the threshold's own rule; [EVIDENCE.md](EVIDENCE.md) holds the lines):

- **The runner's failure is reproduced on a real desktop session** without a profile.
- **With the profile** every process (`inkwell`, `WebKitNetworkProcess`, both `bwrap` pairs, `xdg-dbus-proxy`,
  `WebKitWebProcess`, the sandbox launcher, `tinymist`) is `inkwell (unconfined)`, and `WebKitWebProcess` has its own
  user namespace and a `bwrap` ancestor. `typst: offline network=namespace` in every profiled run.
- **After a restart** `apparmor.service` loads the conffile, `aa-status` lists `inkwell`, the window opens with the
  labels: that proves the boot load, the window and the labels. Its 220 500 magenta pixels come from the hand-written
  fixture (below), and `--check` does not exist yet: **VM-B's preview and tier remain for step 2**.
- **Mu1 is not equivalent** on a desktop either: no window, exit 2, one `DENIED userns_create profile="inkwell"`.
  Its named assertion: no window, with that audit line.
- **PRE-4**: `virtio_gpu`, `/dev/dri/card0`, 1280x800; GNOME's top bar and dock clamp the window to 1214x768, above
  the 1000 px under which the preview starts hidden.
- **PRE-5**: `Type=wayland`, `ubuntu:GNOME`; the second session is the SSH one; no lock screen and no first-login
  assistant on the dumps.
- **Window list**: found through AT-SPI, with `WAYLAND_DISPLAY` set and no `GDK_BACKEND`; `xwininfo` was not run there.
- **Fixture trap**: a hand-written project with its `main.typ` is not owned by Inkwell (`project: file not owned by
  Inkwell`), the window says « The project file could not be saved », and the preview is magenta only because it
  compiles the foreign file. The 220 500 of the two candidate runs comes from that trap: they prove the window and the
  labels, not the preview. What proves it: launch with no argument, let Inkwell create `$INKWELL_DOCS/Sans titre/`,
  edit its `main.typ` from outside (`project file edited outside Inkwell`), or relaunch with that file.
- **PRE-6**: threshold **100 000**: 2.3 times under the lowest proven count (235 575), far above 0 (white page, no
  window). Not measured under Xvfb on the runner, where step 2 records the count.
- **PRE-3**: one launch 54 s; candidate with a restart and a second launch 93 s; app-created fixture, two launches,
  72 s. A full gate run also restarts for VM-C and calls `inkwell --check`: cap 600 s, over twice the sum of what was
  measured plus an estimate for VM-C.
- **`prepare`**: masking `systemd-networkd-wait-online` brings SSH from 124 s to 9 s per boot; waiting for cloud-init
  over SSH hangs for ever once NetworkManager takes the network (wait on the serial console or a marker file). Base
  SHA-256, package list (1591) and prepared image SHA-256 are recorded (step 2 writes `gates/SB2p/VM-BASE.md`). A
  clean `prepare` is **estimated** at 6 to 7 min and was **never run end to end** as scripted.
- **Not measured, step 2**: VM-C (boot with `apparmor=0`, reinstall) and `inkwell --check` (no code yet). Their
  criteria are red today: `vm-desktop` (no `scripts/vm-desktop.sh`) and `self-check` (no test).
- **Finding, not explained**: every profiled VM run, and the runner's `candidate` leg (no SSH), logged `WARN sidecar
  aggregate memory scope unavailable … reason=unavailable`. For the VM the SSH launch is a plausible cause (`setup` in
  `internal/sidecar/scope_linux.go` refuses a process outside `user@UID.service`), but two causes are possible: that
  reason is logged for every error other than a permission error, and no cgroup was recorded. Check in step 2 (plan,
  (f)). **Settled (2026-12-30, step 2)**: launched by `vm-desktop.sh` in a scope of the user manager
  (`systemd-run --user --scope --slice=app.slice`; `cgroup.txt` under `user@1000.service/app.slice`), the three
  profiled runs logged no such warning (`app.log`); the SSH launch and the runner's job shell both run outside
  `user@UID.service`. The warning is the launch context, not a product defect; the GNOME overview launch by hand
  stays the SB2b check (`PROGRESS.md`).
