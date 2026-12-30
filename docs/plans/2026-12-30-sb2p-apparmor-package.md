# SB2p — the Ubuntu 24.04 package: AppArmor profile, self-check, proof of the installed package

Tier: **complete** (the sandbox boundary, `docs/engineering-principles.md` § 0 and § 4). Gate: `gates/SB2p.toml`.
Decision: `docs/adr/0044-sandbox-tiers.md`, points 6 and 7. Requirement **W69** (an R1 criterion). Follows SB2a1.
Status: step 1 (specification). No product code is written by this step.

## Why

W69: inkwell must work on Ubuntu 24.04 as installed, restrictions included.

- **Measured failure** (2026-12-30, run 52691453280, `gates/SB2p/PROBE.md`): on GitHub's `ubuntu-24.04` host the
  installed `.deb` opens **no window**. WebKitGTK 6.0's bubblewrap sandbox cannot write its id map
  (`bwrap: setting up uid map: Permission denied`), WebKit aborts (`Failed to fully launch dbus-proxy`), exit
  status 2, AppArmor audit `DENIED ... profile="unprivileged_userns" comm="bwrap"`.
- **Already proved** (SB2a1, job `sandbox-stock`): the engine runs on the stock runner in tier F, at Go level.
- **Missing**: the profile of ADR 0044 point 6 was never built; no job installs the `.deb` and starts the window or
  the compiler under the restriction; nothing was seen on a desktop.

## Decision table

Rows: the state of the package. Columns: AppArmor. **A** = enabled with the restriction (stock 24.04), **B** =
enabled, restriction off (`kernel.apparmor_restrict_unprivileged_userns=0`), **C1** = enabled in the kernel, but a
container (no `apparmor_parser`, or one whose load is refused), **C2** = disabled at boot (`apparmor=0`).
« profile » is its state in the kernel, « tier » is what `inkwell --check` prints (`namespace` = N, `reduced` = F).
Each cell names the proof or says why it is out of scope.

| Package | A | B | C1 | C2 |
|---|---|---|---|---|
| absent (the binary unpackaged) | no profile; `reduced`; no window (out of scope, below) — E2, E3, W0 | out of scope: the block changes nothing without a package | out of scope: same | out of scope: same |
| installed | loaded; `namespace`; window and preview — W1-W3, E1, M1, VM-N, VM-W, VM-P | loaded; `namespace`; window — M7 | no parser: install and purge exit 0 — `desktop-install` PKG-01, PKG-06. Load refused: install exits 0 and prints the error — M8. Tier and window out of scope (a container has no desktop) | install exits 0, nothing loaded; `namespace`; window — VM-C |
| installed, then restarted | loaded by `apparmor.service`; `namespace`; window and preview — VM-B | out of scope: the boot load does not depend on the switch | out of scope: no boot in a container | VM-C (boots with `apparmor=0`) |
| upgraded from a package without the profile | loaded; `namespace` — M2 | out of scope: the load step is the installed one, B only changes the kernel switch (M7) | `desktop-install` PKG-08 (exits 0) | out of scope: as installed/C2 |
| upgraded from a package with another profile | reloaded; `namespace` — M3 | out of scope: as M2 | out of scope: as above | out of scope: as above |
| removed, not purged | unloaded, conffile kept — M4; reinstall loads it again — M5 | out of scope: the unload step does not depend on the switch | out of scope: `desktop-install` purges | out of scope: nothing was loaded |
| purged | unloaded, file, overrides and parser cache gone — M6 | out of scope: as removed | `desktop-install` PKG-06, M8 | out of scope: nothing was loaded |
| removed, restarted, purged | the boot load is undone by the purge — M9 | out of scope: as removed | out of scope: no boot in a container | out of scope: nothing was loaded |

Window in row « absent », column A: an unpackaged binary (the `.tar.gz` archive, a build) opens no window on stock
24.04, because the same bubblewrap launch is refused. That is outside W69 (the `.deb`), but it contradicts ADR 0044
points 5 and 6 and its Consequences, which promise a preview there: each is corrected by a dated note, and the archive
case is filed as block **SB2t** in `PROGRESS.md`.

Downgrade to a package without the profile is not supported: dpkg keeps the obsolete conffile.

## Scope

### (a) The profile

`build/linux/apparmor/inkwell`, shipped as `/etc/apparmor.d/inkwell`, a **conffile** of the `.deb` only (nfpm
`type: config`, `packager: deb`). The `.rpm` ships none (ADR 0044 point 6).

**The profile.** Exact content:

<!-- profile -->
```
abi <abi/4.0>,
include <tunables/global>

profile inkwell /usr/bin/inkwell flags=(unconfined) {
  userns,

  include if exists <local/inkwell>
}
```
<!-- /profile -->

`apparmor_parser -Q -K -T` of Ubuntu 24.04's parser (4.0.1) accepts this text (measured 2026-12-30 in an
`ubuntu:24.04` container). The label of an `unconfined`-mode profile is kept across `execve` of an unprofiled
binary (measured for `/proc/self/exe` and extracted sidecars, `gates/SB2/MEASUREMENTS.md` Q8). That `/usr/bin/bwrap`,
which has no profile on 24.04, inherits it too follows from the same rule and is **measured** on the runner: `PRE-1`
(probe run 52696302080) shows the `bwrap` children and both WebKit processes labelled `inkwell (unconfined)`, with the
window open. W2 still proves it on every candidate.

The widening (the whole application may create user namespaces) is accepted in ADR 0044 D9 and not reopened.

### (b) Maintainer scripts

- `postinstall.sh`: when `/etc/apparmor.d/inkwell` exists, `apparmor_parser` is found and
  `/sys/module/apparmor/parameters/enabled` is `Y`: `apparmor_parser -r -T -W /etc/apparmor.d/inkwell`. Errors are
  printed; the exit status stays 0 (M8).
- `preremove.sh` (new): only on final removal (`$1` = `remove`; `0` for rpm), when the same three conditions hold:
  `apparmor_parser -R /etc/apparmor.d/inkwell`. On `upgrade`, `deconfigure` and `failed-upgrade` it does nothing:
  the new `postinstall` reloads.
- `postremove.sh`, on `purge` only: unload by name a profile still listed (after remove, restart, purge, the conffile
  was loaded again at boot and dpkg has already deleted it):
  `echo 'profile inkwell {}' | apparmor_parser -R` (step 2 confirms this form; M9 decides); then remove
  `/etc/apparmor.d/{disable,force-complain,local}/inkwell` and `/var/cache/apparmor/*/inkwell`.

This follows what `dh_apparmor` generates (load with `-r -T -W`; on purge, remove the `disable/`, `force-complain/`,
`local/` and cache entries), with three differences: its templates also create `local/<profile>` (ours is
`include if exists`, so nothing creates it), they test `aa-enabled` (we read the same kernel parameter without
depending on that program), and they never unload.

**Amendment to ADR 0044 point 6**: the unload moves from `postremove` to `preremove`, because after a purge the file
`apparmor_parser -R` reads is gone. The dated note is in the ADR.

**The rpm shares these scripts.** Load and unload stay inert there because the rpm installs no
`/etc/apparmor.d/inkwell` (the file test fails first), on Fedora `apparmor_parser` is absent, and `$1 = purge` never
happens.

Residual: Debian's own tooling does not unload on remove. After a remove without purge, the next boot loads the kept
conffile again, attached to a path that no longer exists. Accepted: purge clears it (M9). [SB2p]

### (c) `inkwell --check`

A headless self-check in the installed binary. It runs before the profile claim, like `--version`: no window, no
identity, no project, no network, no single-instance lock. `--check` with any other argument prints the usage on
standard error and exits 2.

1. decide the tier. One mapping, in `internal/typst`: `typst.ModeOf(engine, err)` returns `namespace`, `reduced`
   (`Engine.NetworkMode`), `refused`, `pending` (today the unexported `Preview.networkMode`,
   `internal/app/preview.go`) or empty; the preview calls it, `internal/selfcheck` prints `unavailable` for empty;
2. compile a small fixed document to PDF in a private temporary folder;
3. start tinymist through `internal/language.Service` (the product's allow-list and sandbox) and ask one completion,
   which must return at least one item.

**What it writes**: one temporary directory, used as `CacheDir` of the engine and of the sidecar store of the language
service (which gains that option), so sidecars, packages and fonts are extracted there and not into
`~/.cache/inkwell`; it is removed before exit. No network.

The cheaper proof set aside: the application already logs `typst: offline network=…` (`internal/typst/engine.go`,
`New`) and W3 proves a compile; only completion needs `--check`.

Standard output is exactly two lines:

```
sandbox: namespace|reduced|refused|pending|unavailable
check: ok
```

or `check: failed: sandbox|compile|completion`, with the cause on standard error. Exit status 0 for `check: ok` (both
tiers), 1 otherwise. A 60 s deadline bounds the compile and completion steps; the tier decision runs before it, outside
the deadline (it extracts the sidecars and fonts and may probe the sandbox twice, 5 s each; corrected 2026-12-30,
re-review N1). A language service that ends early, or whose process dies during a request, fails the run at once with
its cause (re-review M1: a kernel pipe as the server's stdin, so the death is seen). It reads no new variable. The lines
are not translated and no sentence of the interface changes, so `docs/ux` and the catalogues are untouched. Surface:
`build/linux/inkwell.1` lists `--check` (and says « person », not « user »); `inkwell --help` (new: today it is read as
a file name) lists `--version` and `--check`.

The logic lives in a new package `internal/selfcheck` (one role, testable without GTK); `cmd/inkwell` only calls it.

Tests step 2 writes (names the gate reads):

| Test | Package | Proves |
|---|---|---|
| `TestModeOf` | `internal/typst` | every answer of the one mapping |
| `TestRunReportsTierAndVerdict` | `internal/selfcheck` | every mode × every failing step: the two lines and the error |
| `TestRunRealSidecars` | `internal/selfcheck` | the real typst and tinymist on this machine: `check: ok` |
| `TestRunLeavesTheUserCacheUntouched` | `internal/selfcheck` | `XDG_CACHE_HOME` stays empty, the temporary folder is gone |
| `TestCheckRunsBeforeTheProfile` | `cmd/inkwell` | `--check` calls none of the launch's effects |
| `TestCheckRejectsExtraArguments` | `cmd/inkwell` | usage on standard error, exit 2 |
| `TestHelpNamesCheck` | `cmd/inkwell` | `--help` names `--version` and `--check` |

### (d) CI job `stock-window`

In `ci.yml`, `needs: desktop-pkg`, on the `ubuntu-24.04` **host** (no container), `timeout-minutes: 20`. It runs
`scripts/stock-window-probe.sh --assert PACKAGES_DIR OUT_DIR`: the probe of `sandbox-probe.yml` with an assertion
mode, not a copy. **Step 2 therefore changes `scripts/stock-window-probe.sh` and retires the `stock-window` job of
`sandbox-probe.yml`** (its matrix of profiles becomes this job's negative control and mutants), so both files get a
commit after the gate's, as `mise run done` step 1 requires. No `WEBKIT_DISABLE_*` variable is set
(`WEBKIT_DISABLE_SANDBOX_...` stays in the container smoke PKG-01 only). The job records raw facts, uploads them as
the `stock-window` artifact (14 days) even on failure, then fails if the checker refuses any id: a direct step of the
job runs `scripts/stock_window_check.py` (the gate reads one candidate run; after it only this job guards W69).

**The fixture** is a project the application creates itself, never a hand-written one: a `main.typ` written
beforehand is not owned by Inkwell, the window says « The project file could not be saved » and the preview turns
magenta only because it compiles the foreign file, a false proof (`PRE-5`). The steps:

1. launch `/usr/bin/inkwell` with no argument and a new `INKWELL_DOCS`; it creates `Sans titre/main.typ` (found as
   the only `main.typ` under `INKWELL_DOCS`, the folder's name being translated);
2. once the window is up, that file exists and `app.log` holds `typst: offline`, dump the screen
   (`shot.before.ppm`: no magenta);
3. write the source below into that `main.typ` from outside; Inkwell merges it; dump the screen once magenta shows,
   at most 30 s later (`shot.ppm`; measured 2 s).

```typst
#set page(margin: 0pt)
#rect(width: 100%, height: 100%, fill: rgb("#ff00ff"))
```

The screen is 1280x800x24. The window asks 1280x800 (`cmd/inkwell/main.go`), wider than the 1000 px under which the
preview starts hidden (`frontend/src/store/settings.svelte.ts`). Magenta pixels after the edit, none before it,
therefore prove a **rendered preview**; that the document is one Inkwell owns is read from `app.log` (W3, VM-P), which
a hand-written `main.typ` fails even with the right pixels: the window is up before the first render, so its « before »
dump can show no magenta either. Without a window (W0, Mu1) the row ends at step 1.

**The verdict is not the script's.** `scripts/stock_window_check.py ARTIFACT_DIR ID...` (new, step 2) recomputes each
id from the raw facts, prints `ok <id>` or `FAIL <id> <reason>`, and exits 1 unless every requested id is `ok`; a
missing fact is a `FAIL`. Its tests, `scripts/stock_window_check_test.py`, listed in `test:py`, feed it a true record
and refused ones (no wall-clock bound in that new file); the gate reads these names: `test_accepts_true_record` and
`test_refuses_` + `missing_fact`, `lifted_sysctl`, `unlabelled_webprocess`, `shared_userns`, `no_bwrap_ancestor`,
`blank_screen`, `window_in_negative_control`, `wrong_tier`, `profile_loaded_before_row`, `surviving_mutant`,
`x11_session`, `magenta_before_edit`, `foreign_fixture`, `mutant_not_run`, `negative_control_not_run`,
`gdk_backend_in_vm`. The gate reads the checker's verdict only.

Raw facts, one folder per id (`OUT_DIR/<ID>/`, only those the id needs):

| File | Content |
|---|---|
| `sysctl.before`, `sysctl.after` | `kernel.apparmor_restrict_unprivileged_userns` around the step |
| `aa-status.txt` (and `aa-status.before` for matrix rows and mutants) | `aa-status` |
| `check.out`, `check.exit` | both lines and the exit status of `inkwell --check` (M3 also `check.before`) |
| `session.txt`, `machine.txt` (VM) | the session type; `uname -r`, the package version, and for VM-C the kernel command line (`cmdline=`, the only proof of the `apparmor=0` boot) |
| `window.txt`, `app.status` | the window list: `xwininfo -root -tree` on the runner (Xvfb, X11); in the VM (Wayland, where a GTK 4 window is not in X11's tree) the AT-SPI listing of every application's windows, name, size, `showing`. The exit status, present only if the application exited |
| `app.env` (VM) | the application's environment (`/proc/PID/environ`; the launch's environment when it exited); the checker refuses a `GDK_BACKEND` variable there |
| `kernel.log` | the kernel's `apparmor`, `bwrap` and `DENIED` lines since the step began |
| `webprocess.txt` | per `WebKitWebProcess`: pid, `/proc/PID/attr/current`, its `ns/user`, the application's `ns/user`, the `comm` of each ancestor |
| `shot.before.ppm`, `shot.ppm` (and `.png` for people) | the screen before and after the outside edit, 8 bits; the checker counts the magenta pixels itself |
| `app.log`, `cgroup.txt` | the application's log; `/proc/PID/cgroup` of the application |
| `ops.txt`, `files.txt` | each package command's exit status and standard error; the AppArmor files present; `files.before` (M6) must list the conffile, the three planted entries and one `/var/cache/apparmor/` path, else the purge proves nothing; `parser.txt` (M8): status and output of a direct `apparmor_parser -r -T -W` of the installed profile, whose own error lines must also appear in the install's `ops.txt` |

| Id | Verdict (sysctl 1 before and after, except M7) |
|---|---|
| SB2P-W1 | a window whose title is exactly `Inkwell`, of a real size (GTK's 1x1 helper window `io.github.oioio_space.Inkwell` does not count), within 30 s, no `app.status` 10 s later |
| SB2P-W2 | a `WebKitWebProcess` whose label is `inkwell (unconfined)`, whose `ns/user` differs from the application's, with a `bwrap` ancestor: WebKit's sandbox really runs, under the profile |
| SB2P-W3 | fewer than 1000 magenta pixels (R > 240, G < 15, B > 240) before the edit, at least 100000 after it (`PRE-6`: 235575 measured); `app.log` holds `project file edited outside Inkwell` with `file=main.typ` and no `not owned by Inkwell` |
| SB2P-E1 | `sandbox: namespace`, `check: ok`, profile listed |
| SB2P-E2 | after `apparmor_parser -R`: `sandbox: reduced`, `check: ok` |
| SB2P-W0 | negative control, profile still unloaded: the same launch opens **no** window with that title and real size; it ran: `app.status` = 2 and `bwrap: setting up uid map: Permission denied` in `app.log` (measured, run 1) |
| SB2P-E3 | profile loaded again, a copy of the binary in `$HOME`: `sandbox: reduced`, `check: ok` |

A negative witness (W0, each mutant) needs positive evidence that its step ran: every package install recorded in its
`ops.txt` exits 0, and a missing fact there is always a `FAIL`, never the expected red (a failed install or a dead
Xvfb also give « no window »).

### (e) Install matrix (same job, after E3)

**Each row starts purged, with `inkwell` asserted not loaded** (`aa-status.before`). Two packages are made from the
candidate by `dpkg-deb -R` and `dpkg-deb -b`: « without the profile » (profile, conffile entry and `prerm` removed,
version `0.0.0~a.0`), and « other profile » (`prev/`, version `0.0.0~a.1`, its attachment changed to
`/usr/local/bin/inkwell`; `prev/` as built has the same profile as the candidate and would prove nothing).

| Id | Steps | Expected |
|---|---|---|
| SB2P-M1 | fresh install | loaded; `namespace` |
| SB2P-M2 | install the profile-less package, then the candidate | loaded; `namespace` |
| SB2P-M3 | install the other-profile package, assert `reduced`, then the candidate | loaded; `namespace` |
| SB2P-M4 | install, `apt remove` | not loaded; conffile present |
| SB2P-M5 | install, remove, install again | loaded; `namespace` |
| SB2P-M6 | install, create the `disable/`, `force-complain/`, `local/` entries, `apt purge` | not loaded; none of them, no profile file and no cache file left |
| SB2P-M7 | `sysctl -w ...userns=0`, install | loaded; `namespace`; window; the sysctl is set back to 1 |
| SB2P-M8 | `ubuntu:24.04` podman container **with** `apparmor`, where loading is refused: install, then purge | both exit 0; the parser's own error (`parser.txt`) is printed by the install |
| SB2P-M9 | install, remove, `apparmor_parser -r` the kept conffile (what a restart does; recorded in `ops.txt`, else the row proves nothing), purge | not loaded |

`aa-teardown` unloads every profile but leaves AppArmor enabled, so it does not stand for « disabled »; column C2 is
the VM's (a boot with `apparmor=0`).

### (f) The desktop VM on this machine

`scripts/vm-desktop.sh`, two verbs. Everything large lives in `~/.cache/inkwell/vm/`, never in the repository.

- `prepare` (once, outside the gate): download
  `https://cloud-images.ubuntu.com/releases/noble/release-20260926/ubuntu-24.04-server-cloudimg-amd64.img`, check it
  against SHA-256 `6a81c37564db9b1ee84e141922625e1d7c5b389b99bb3c572e0243607d5bb4d2`; with cloud-init install
  `ubuntu-desktop-minimal` and `linux-generic-hwe-24.04` (the runner's 7.0 line) and boot it; autologin of a throwaway
  account with a fresh SSH key; `~/.config/gnome-initial-setup-done` written, screen lock and idle delay off, so the
  screen dump shows the application; shut down. `apt` uses the live archive, so the base is not reproducible: its
  installed package list and the SHA-256 of the image and of the prepared base are recorded in the tracked
  `gates/SB2p/VM-BASE.md`.
- `run PKG_DIR OUT_DIR` (the gate): a fresh qcow2 overlay, QEMU/KVM with 4 vCPU and 6 GB, user-mode network with SSH
  forwarded on `127.0.0.1` only, `apt install` of the candidate `.deb`, launch of the fixture in the graphical session,
  screen captured from the host with QMP `screendump`. It records the same raw facts as the job, which the same checker
  judges. It fails if the base image is absent or its recorded SHA-256 differs. The caller wraps it in
  `scripts/heavy.sh --exclusive`.

The candidate `.deb` is the CI run's `desktop-packages` artifact (built in the noble image; a `.deb` built on this
Fedora machine would link a newer glibc and would not run).
That artifact is kept **3 days** (`ci.yml`): the gate runs within them, or a new candidate run is needed.

| Id | Expected |
|---|---|
| VM-R | asserted: the session type is `wayland`, the kernel is the HWE line, sysctl = 1, AppArmor enabled; recorded: `uname -r`, `aa-status`, package version |
| VM-N | `inkwell --check`: `sandbox: namespace`, `check: ok` |
| VM-W | as W1 (on the AT-SPI listing: title `Inkwell`, `showing=True`) and W2 (label, user namespace, `bwrap` ancestor), after 15 s in the graphical session; no `GDK_BACKEND` in `app.env` |
| VM-P | as W3 on the app-created fixture: under 1000 magenta pixels before the outside edit, at least 100000 after it, and the same two `app.log` conditions |
| VM-B | normal reboot: sysctl = 1, `namespace`, window with the preview (the profile now comes from `apparmor.service`): the fixture's `main.typ`, passed as argument, at least 100000 magenta pixels |
| VM-C | then reboot with `apparmor=0`, reinstall: exit 0, `namespace`, window |

`run` sets no `GDK_BACKEND`: the application runs as installed, on GTK 4's own choice of backend. It also hashes the
prepared base on every run (6.9 GB, 3.4 s here with a warm cache), counted in the 600 s.

A second run on the GA kernel (6.8) is optional and not a criterion.

**What `prepare` must do**, learnt from the hand-driven run (`PRE-3`): mask `systemd-networkd-wait-online.service`
(else every boot waits 120 s); never wait for cloud-init over SSH, which hangs for ever once NetworkManager takes the
network (wait for `Cloud-init v.* finished at` on the serial console, or for a marker file, then power off by QMP);
record the package list and the SHA-256 of the image and of the prepared base in `VM-BASE.md`. QEMU keeps `-m 6G`
(6.3 GB resident, inside the 8 GB cap of `heavy.sh`). `apt install` there installs only `inkwell`, so the VM does not
prove the dependency list: `desktop-install` does.

**Measured in the hand-driven run** (`gates/SB2p/PROBE.md`, run 3): `wayland` session, 1280x800 `virtio-vga`, window
clamped to 1214x768 by GNOME's bar and dock, profile loaded again by `apparmor.service` after a restart. **Not
measured**, facts of step 2: VM-C and `inkwell --check`.

**Step-2 check, the memory scope** ([done] SB2b: not a product defect, PROBE P-8): every profiled run of the hand-driven VM logged
`WARN sidecar aggregate memory scope unavailable … reason=unavailable`, and so did the runner's `candidate` leg, which
had no SSH (`gates/SB2p/EVIDENCE.md`). The cause is **not established**. For the VM it is plausible that the SSH launch
is it, `internal/sidecar` refusing a process outside `user@UID.service`; but two causes are possible, since `fallback`
(`internal/sidecar/scope_linux.go`) logs `unavailable` for every error other than a permission error, and no cgroup was
recorded. `vm-desktop.sh` therefore launches the application as the desktop does, in a scope of the user manager
(`systemd-run --user --scope --slice=app.slice`), records `cgroup.txt` and `app.log`, and step 2 compares once with an
SSH launch and once with a launch from GNOME's overview by hand. If the warning remains on the desktop's own launch, it
is a defect of the stock desktop: it is filed under **SB2b** (the rest of SB2, cgroup fallback; `PROGRESS.md`). No
criterion of this gate reads the warning.

### (g) Mutants (same job)

Each mutant is the candidate `.deb` repacked with one anchored edit (the anchor found exactly once). Each one starts
purged, with the profile **asserted not loaded**, else a profile left by the previous step would hide the defect. A
mutant is killed only by the **one** named assertion going red, recomputed by the checker.

| Id | Edit | Killed by | Proof the mutant ran (all required, plus every install exiting 0) |
|---|---|---|---|
| SB2P-Mu1 | the profile without `userns,` | W1 (measured not equivalent, `PRE-2`) | `inkwell` listed in `aa-status.txt`; `app.status` = 2; a `kernel.log` line with `DENIED`, `userns_create`, `profile="inkwell"` |
| SB2P-Mu2 | attachment `/usr/local/bin/inkwell` | E1 | profile listed; `check.out` present, `sandbox: reduced`, `check: ok` |
| SB2P-Mu3 | `postinstall` does not call `apparmor_parser` | E1 | conffile present (`files.txt`); profile not listed; `sandbox: reduced`, `check: ok` |
| SB2P-Mu4 | no `preremove` | M4 (profile still loaded after remove) | the remove exits 0 (`ops.txt`); `aa-status.txt` present and still listing the profile |

**Measured, `PRE-2`** (probe run 52696302080, leg `mu1`): without `userns,` the window stays closed. The application
exits with status 2, no WebKit process starts, and the kernel logs `DENIED operation="userns_create"
profile="inkwell"`. So Mu1 is **not** equivalent: it stays in this table, and its named assertion stays W1.

## Out of scope

- An rpm profile: Fedora's SELinux already allows user namespaces (ADR 0044 point 6).
- AppImage, and the `.tar.gz` window: block SB2t (see under the decision table).
- arm64: releases do ship an arm64 `.deb` (`.github/workflows/release.yml`, job `build`, `ubuntu-24.04-arm`;
  `README.md`), with this profile; CI builds none (`desktop-pkg` builds its runner's architecture only; probe leg
  `ubuntu-24.04-arm` found 0 `.deb`). The arm64 window and engine are proved in SB2a2, and until then the arm64
  package's release notes say the engine is refused there (filed on the SB2a2 line of `PROGRESS.md`).
- A live session (LP #2065088: profiles allowing userns not immediately active in the 24.04 live image; a live
  session is not an installation).
- Ubuntu 26.04, which ships its own `bwrap` profile: another transition, not W69's version.
- The glossary words « isolation » (UX1); the `ux/elements` omission of the About lines (UX1, `PROGRESS.md`).

## Owner decision

Pending: see `docs/autonomous-decisions.md`, 2026-12-30, « SB2p: the W69 gap and the arm64 question » (amd64 only for
R1, recommended, or SB2a2 before R1). This plan proceeds on **amd64**.

## Durations and caps

| Measured | Value | Source |
|---|---|---|
| `mise run pkg:build`, warm caches | 34 s | this machine, 2026-12-30 |
| parse of the profile in a fresh `ubuntu:24.04` container | 6 s | this machine, 2026-12-30 |
| job `desktop-pkg` / `desktop-install` / `sandbox-stock` | 186 / 113 / 252 s | run 52675848235 |
| job `stock window` (probe, amd64) | 47 s | run 52691453280 |
| VM: one launch / candidate with a restart / app-created fixture | 54 / 93 / 72 s | this machine, `PRE-3` |
| VM: `prepare`, clean (estimated: never run end to end as scripted) | about 6 to 7 min | this machine, `PRE-3` |

Caps (s): documents 20 each; `package` 600 + 120 (cold caches); `self-check` 420 (its build is measurable: the
criterion as written took 2.4 s here with warm caches, tests absent) and `checker` 300 (not measurable yet: the code
does not exist); reading a run's artifact 120 plus 30 for the checker; `vm-desktop` 600 for the run;
`jobs` 60; `github` 180. The new job is estimated at 4 to 6 min. They sum to 3250 s; `max_minutes = 65` leaves
10 min for slot and idle waits.

**`vm-desktop`: 600 s** (`PRE-3`): a run with a restart is 93 s; VM-C adds one restart and a reinstall (about 60 s,
estimated) and `--check` some seconds. `prepare` is outside the gate.

## Order of step 2

The gate is frozen **before** the implementation (ADR 0044; step 1 of « fini »).

1. Throwaway measurements, answers recorded in `gates/SB2p/PROBE.md`, « Measured before the freeze »: probe legs
   `candidate` and `mu1` of `sandbox-probe.yml` on `ubuntu-24.04` (`PRE-1`, `PRE-2`: answered, run 52696302080); one
   hand-driven VM `prepare` and `run` with a hand-installed profile and the fixture (`PRE-3` to `PRE-6`: answered,
   run 3).
2. Correct this plan and the gate from those answers, then **freeze**.
3. Profile, scripts, `.goreleaser.yaml`, `typst.ModeOf`, `internal/selfcheck`, `--check`, `--help`, man page.
4. The checker and its tests; `scripts/stock-window-probe.sh --assert`, matrix, mutants, the `stock-window` job; the
   probe job retired.
5. `scripts/vm-desktop.sh`, `gates/SB2p/VM-BASE.md`.
6. Candidate run, `gates/SB2p/GITHUB.md`, then the gate.

## Not confirmed

To settle in step 2, each by its criterion: VM-C (boot with `apparmor=0`) and `inkwell --check` (no code yet); a clean
`prepare` run end to end; the magenta count under Xvfb on the runner. The memory-scope warning is settled: absent when
the application runs in a user-manager scope (`gates/SB2p/PROBE.md`, step 2); only the GNOME overview launch by hand
remains, under SB2b.

## Sources

Read 2026-12-30.

- Ubuntu security docs, AppArmor: applications needing unprivileged user namespaces must be allowed by their profile —
  <https://documentation.ubuntu.com/security/docs/security-features/privilege-restriction/apparmor/>.
- Ubuntu Discourse, « Understanding AppArmor User Namespace Restriction »: unconfined profiles allowing userns, and
  that they are a bypass open to any unconfined process that runs the program —
  <https://discourse.ubuntu.com/t/understanding-apparmor-user-namespace-restriction/58007>.
- `dh_apparmor` and its templates: `postinst` runs `apparmor_parser -r -T -W`; `postrm` on `purge` removes
  `disable/`, `force-complain/`, `local/` and cache entries; no unload —
  <https://manpages.debian.org/testing/dh-apparmor/dh_apparmor.1.en.html>,
  <https://salsa.debian.org/apparmor-team/apparmor/-/tree/debian/unstable/debian/debhelper>.
- WebKit `BubblewrapLauncher.cpp`: the web and D-Bus proxy processes are started through `bwrap`; the network process
  is not — <https://github.com/WebKit/WebKit/blob/main/Source/WebKit/UIProcess/Launcher/glib/BubblewrapLauncher.cpp>;
  the sandbox is always on in 6.0 —
  <https://webkitgtk.org/reference/webkitgtk/stable/migrating-to-webkitgtk-6.0.html>.
- Other applications ship the same kind of profile on their own binary for this failure —
  <https://github.com/theguy000/stremio-lightning/pull/26> reports, on a real 24.04 machine, WebKit's helpers running
  under `stremio-lightning (unconfined)` with the sandbox on; <https://github.com/fqix/theseus/pull/55>. Ubuntu itself
  ships this form for the WebKitGTK browser Epiphany (`/etc/apparmor.d/epiphany`), see LP #2060810
  <https://bugs.launchpad.net/bugs/2060810>. None of these is proof for ours.
- LP #2046477 (the restriction; `apparmor (Ubuntu)`: Triaged) — <https://bugs.launchpad.net/bugs/2046477>.
- LP #2065088 (live image) — <https://bugs.launchpad.net/bugs/2065088>.
- Noble release image and manifest —
  <https://cloud-images.ubuntu.com/releases/noble/release-20260926/>.
- AppArmor policy reference (`unconfined` mode, exec transitions) — <https://apparmor.net/man/4.0/apparmor.d/>.

**Measured on inkwell** (`gates/SB2p/PROBE.md`, run 52696302080): the profile on `/usr/bin/inkwell` covers WebKit's
`bwrap` children and both WebKit processes (`PRE-1`), and dropping `userns,` keeps the window closed (`PRE-2`).
