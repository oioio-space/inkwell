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
enabled, restriction off (`kernel.apparmor_restrict_unprivileged_userns=0`), **C1** = enabled in the kernel, no
`apparmor_parser` (a container), **C2** = disabled at boot (`apparmor=0`). « profile » is its state in the kernel,
« tier » is what `inkwell --check` prints (`namespace` = N, `reduced` = F). Each cell names the proof or says why it
is out of scope.

| Package | A | B | C1 | C2 |
|---|---|---|---|---|
| absent (the binary unpackaged) | no profile; `reduced`; no window (out of scope, below) — E3 | out of scope: the block changes nothing without a package | out of scope: same | out of scope: same |
| installed | loaded; `namespace`; window and preview — W1-W3, E1, M1, VM-N, VM-W, VM-P | loaded; `namespace`; window — M7 | file on disk, nothing loaded, install exits 0 — M8; tier and window out of scope (a container has no desktop and no userns to decide) | install exits 0, nothing loaded; `namespace`; window — VM-C |
| upgraded from a package without the profile | loaded; `namespace` — M2 | out of scope: the load step is the installed one, B only changes the kernel switch (M7) | `desktop-install` PKG-08 (exits 0) | out of scope: as installed/C2 |
| upgraded from a package with the profile | loaded (reloaded); `namespace` — M3 | out of scope: as M2 | out of scope: as above | out of scope: as above |
| removed, not purged | unloaded, conffile kept; a saved copy says `reduced` — M4; reinstall loads it again — M5 | out of scope: the unload step does not depend on the switch | out of scope: `desktop-install` purges | out of scope: nothing was loaded |
| purged | unloaded, file and parser cache gone — M6 | out of scope: as removed | `desktop-install` PKG-06 and M8 | out of scope: nothing was loaded |

Window in row « absent », column A: an unpackaged binary (the `tar.gz` archive, a build) opens no window on stock
24.04, because the same bubblewrap launch is refused. That is outside W69 (the `.deb`), but it contradicts ADR 0044
point 5, which promises a preview there. Step 2 corrects that sentence, and the integrator gives the archive case a
block in `PROGRESS.md` (open point, not silently accepted).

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
which has no profile on 24.04, inherits it too follows from the same rule but is **inferred**: W1 and W2 prove it.

The widening (the whole application may create user namespaces) is accepted in ADR 0044 D9 and not reopened.

### (b) Maintainer scripts

- `postinstall.sh`: when `/etc/apparmor.d/inkwell` exists, `apparmor_parser` is found and
  `/sys/module/apparmor/parameters/enabled` is `Y`: `apparmor_parser -r -T -W /etc/apparmor.d/inkwell`. Errors are
  printed; the exit status stays 0. This is what `dh_apparmor` generates.
- `preremove.sh` (new): only on final removal (`$1` = `remove`; `0` for rpm), when the same three conditions hold:
  `apparmor_parser -R /etc/apparmor.d/inkwell`. On `upgrade`, `deconfigure` and `failed-upgrade` it does nothing:
  the new `postinstall` reloads.
- `postremove.sh`: on `purge` only, `rm -f /var/cache/apparmor/*/inkwell` (what `dh_apparmor` does for its cache).

**Amendment to ADR 0044 point 6**: the unload moves from `postremove` to `preremove`, because after a purge the file
`apparmor_parser -R` reads is gone. Step 2 edits the ADR.

**The rpm shares these scripts.** They stay inert there because the rpm installs no `/etc/apparmor.d/inkwell` (the
file test fails first), on Fedora `apparmor_parser` is absent, and `$1 = purge` never happens.

Residual: Debian's own tooling does not unload on remove. After a remove without purge, the next boot loads the kept
conffile again, attached to a path that no longer exists. Accepted: purge clears it.

### (c) `inkwell --check`

A headless self-check in the installed binary. It runs before the profile claim, like `--version`: no window, no
identity, no project, no network, no single-instance lock.

1. decide the tier (the same `typst.Engine.NetworkMode` the About dialog reads);
2. compile a small fixed document to PDF in a private temporary folder, removed afterwards;
3. start tinymist through `internal/language.Service` (the product's allow-list and sandbox) and ask one completion,
   which must return at least one item.

Standard output is exactly two lines:

```
sandbox: namespace|reduced|refused|pending|unavailable
check: ok
```

or `check: failed: sandbox|compile|completion`, with the cause on standard error. Exit status 0 for `check: ok`
(both tiers), 1 otherwise. A 60 s deadline bounds the whole run. It reads no new variable. The lines are not
translated and no sentence of the interface changes, so `docs/ux` and the catalogues are untouched. Surface:
`build/linux/inkwell.1` lists `--check`; `inkwell --help` (new: today it is read as a file name) lists `--version`
and `--check`.

The logic lives in a new package `internal/selfcheck` (one role, testable without GTK); `cmd/inkwell` only calls it.

Tests step 2 writes (names the gate reads):

| Test | Package | Proves |
|---|---|---|
| `TestRunReportsTierAndVerdict` | `internal/selfcheck` | every mode × every failing step: the two lines and the error |
| `TestRunRealSidecars` | `internal/selfcheck` | the real typst and tinymist on this machine: `check: ok` |
| `TestCheckRunsBeforeTheProfile` | `cmd/inkwell` | `--check` calls none of the launch's effects |
| `TestHelpNamesCheck` | `cmd/inkwell` | `--help` names `--version` and `--check` |

### (d) CI job `stock-window`

In `ci.yml`, `needs: desktop-pkg`, on the `ubuntu-24.04` **host** (no container), `timeout-minutes: 20`. It runs
`scripts/stock-window-probe.sh --assert PACKAGES_DIR OUT_DIR`: the probe of `sandbox-probe.yml` with an assertion
mode, not a copy. No `WEBKIT_DISABLE_*` variable is set (`WEBKIT_DISABLE_SANDBOX_...` stays in the container smoke
PKG-01 only). It writes `OUT_DIR/results.txt`, one line `ok <id> <text>` or `FAIL <id> <text>`, uploads the
`stock-window` artifact (14 days) even on failure, and exits non-zero on any `FAIL`.

The fixture document holds `#rect(width: 100%, height: 200pt, fill: rgb("#ff00ff"))`: magenta pixels on the screen
prove that the window shows a **rendered preview**, not just a frame.

| Id | Assertion (sysctl asserted 1 first, never lifted before E3) |
|---|---|
| SB2P-W1 | a window named `Inkwell` within 30 s, the application still running 10 s later |
| SB2P-W2 | a `WebKitWebProcess` is alive |
| SB2P-W3 | the screenshot holds at least 2000 magenta pixels (R > 240, G < 15, B > 240) |
| SB2P-E1 | `inkwell --check`: `sandbox: namespace`, `check: ok`, profile listed by `aa-status` |
| SB2P-E2 | after `apparmor_parser -R`: `sandbox: reduced`, `check: ok` |
| SB2P-E3 | profile loaded again, a copy of the binary in `$HOME`: `sandbox: reduced`, `check: ok` |

### (e) Install matrix (same job, after E3)

A package « without the profile » is made from the candidate `.deb` with `dpkg-deb -R`: profile, conffile entry and
`prerm` removed, version `0.0.0~a.0`, rebuilt with `dpkg-deb -b`. `prev/` (which has the profile) is the other
upgrade source.

| Id | Steps | Expected |
|---|---|---|
| SB2P-M1 | fresh install | loaded; `namespace` |
| SB2P-M2 | install the profile-less package, then the candidate | loaded; `namespace` |
| SB2P-M3 | install `prev/`, then the candidate | loaded; `namespace` |
| SB2P-M4 | `apt remove` (a copy of the binary saved first) | not loaded; conffile present; the copy says `reduced` |
| SB2P-M5 | install again | loaded; `namespace` |
| SB2P-M6 | `apt purge` | not loaded; no file under `/etc/apparmor.d/inkwell` nor `/var/cache/apparmor/*/inkwell` |
| SB2P-M7 | `sysctl -w ...userns=0`, install | loaded; `namespace`; window; the sysctl is set back to 1 |
| SB2P-M8 | `ubuntu:24.04` podman container without the `apparmor` package: install, then purge | both exit 0; the file appears, then disappears |

`aa-teardown` unloads every profile but leaves AppArmor enabled, so it does not stand for « disabled »; column C2 is
the VM's (a boot with `apparmor=0`).

### (f) The desktop VM on this machine

`scripts/vm-desktop.sh`, two verbs. Everything lives in `~/.cache/inkwell/vm/`, never in the repository.

- `prepare` (once, outside the gate): download
  `https://cloud-images.ubuntu.com/releases/noble/release-20260926/ubuntu-24.04-server-cloudimg-amd64.img`, check it
  against SHA-256 `6a81c37564db9b1ee84e141922625e1d7c5b389b99bb3c572e0243607d5bb4d2`, install
  `ubuntu-desktop-minimal` with cloud-init (autologin of a throwaway account, a fresh SSH key), shut down.
- `run PKG_DIR OUT_DIR` (the gate): a fresh qcow2 overlay, QEMU/KVM with 4 vCPU and 6 GB, user-mode network with SSH
  forwarded on `127.0.0.1` only, `apt install` of the candidate `.deb`, launch in the graphical session with the
  magenta document, screen captured from the host with QMP `screendump`. It fails if the base image is absent or its
  recorded SHA-256 differs. The caller wraps it in `scripts/heavy.sh --exclusive`.

The candidate `.deb` is the CI run's `desktop-packages` artifact (built in the noble image; a `.deb` built on this
Fedora machine would link a newer glibc and would not run).
That artifact is kept **3 days** (`ci.yml`): the gate runs within them, or a new candidate run is needed.

| Id | Expected |
|---|---|
| VM-R | recorded: `uname -r`, the sysctl (= 1), `aa-status`, package version |
| VM-N | `inkwell --check`: `sandbox: namespace`, `check: ok` |
| VM-W | in the graphical session: `inkwell` and `WebKitWebProcess` alive after 15 s |
| VM-P | the screen dump holds the magenta preview |
| VM-C | reboot with `apparmor=0`, reinstall: exit 0, `namespace`, window |

The release image's kernel is the GA line (`linux-image-virtual` 6.8.0-142 in its manifest); the GitHub runner runs
7.0. The two proofs cover two kernel lines. If the virtual kernel flavour gives no usable display device,
`prepare` installs `linux-generic` (same 6.8 line) and records it.

### (g) Mutants (same job)

Each mutant is the candidate `.deb` repacked with one anchored edit (the anchor found exactly once). Before each one
the profile is purged and **asserted not loaded**, else a profile left by the previous step would hide the defect. A
mutant is killed only by the named assertion going red.

| Id | Edit | Killed by |
|---|---|---|
| SB2P-Mu1 | the profile without `userns,` | W1 or E1 |
| SB2P-Mu2 | attachment `/usr/local/bin/inkwell` | E1 |
| SB2P-Mu3 | `postinstall` does not call `apparmor_parser` | E1 |
| SB2P-Mu4 | no `preremove` | M4 (profile still loaded after remove) |

**Not confirmed, to measure before the freeze**: whether Mu1 changes anything. In an `unconfined`-mode profile,
Ubuntu's kernel may grant `userns` without the rule. If Mu1 survives a measured run, the mutant is equivalent: the
table and the gate change **before** the freeze (for example `audit deny userns,`), never after.

## Out of scope

- An rpm profile: Fedora's SELinux already allows user namespaces (ADR 0044 point 6).
- AppImage, and the `tar.gz` window (see under the decision table).
- arm64 engine: SB2a2. The arm64 window would be testable only with an arm64 `.deb`; the `desktop-packages` artifact
  has none (`desktop-pkg` builds the runner's architecture only; probe leg `ubuntu-24.04-arm` found 0). Filed under
  SB2a2.
- A live session (LP #2065088: profiles allowing userns not immediately active in the 24.04 live image; a live
  session is not an installation).
- Ubuntu 26.04, which ships its own `bwrap` profile: another transition, not W69's version.
- The glossary words « isolation » (UX1); the `ux/elements` omission of the About lines (UX1, `PROGRESS.md`).

## Owner decision

`docs/autonomous-decisions.md`, 2026-12-30: « **Owner decision pending** (it changes a promise, outside my list): W69
for R1 is amd64 only, the arm64 `.deb` stating that preview, export and completion are refused until SB2a2; or SB2a2
moves before R1. My recommendation: amd64 only for R1 [...] Until the owner answers, SB2p proves the window on both
architectures and the engine on amd64. » This plan proceeds on **amd64**. The arm64 window cannot be proved yet (no
arm64 `.deb` in CI, above): the integrator corrects that last sentence.

## Durations and caps

| Measured | Value | Source |
|---|---|---|
| `mise run pkg:build`, warm caches | 34 s | this machine, 2026-12-30 |
| parse of the profile in a fresh `ubuntu:24.04` container | 6 s | this machine, 2026-12-30 |
| job `desktop-pkg` / `desktop-install` / `sandbox-stock` | 186 / 113 / 252 s | run 52675848235 |
| job `stock window` (probe, amd64) | 47 s | run 52691453280 |

Caps (s): documents 20 each; `package` 600 + 120 (cold caches); `self-check` 420 (not measurable yet: the code does
not exist); reading a run's artifact or jobs 60 to 120; `github` 180. The new job is estimated at 4 to 6 min.

**`vm-desktop`: 1500 s is PROVISIONAL.** No VM has run. Step 2 runs `prepare`, then measures `run` once **before the
freeze**, and sets the cap to at least 1.5 times the measure; `max_minutes` follows.

## Order of step 2

1. Profile, scripts, `.goreleaser.yaml`, `internal/selfcheck`, `--check`, `--help`, man page, ADR 0044 amendment.
2. `scripts/stock-window-probe.sh --assert`, the matrix and mutants, the `stock-window` job.
3. `scripts/vm-desktop.sh`; `prepare`; measure `run` on a package of an earlier run.
4. Candidate run, `gates/SB2p/GITHUB.md`, then the gate.

Steps 1 to 3 measurements that may change the gate (Mu1, the VM cap, the magenta threshold) come before its freeze.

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
- Other applications ship the same kind of profile on their own binary for this failure (not proof for ours) —
  <https://github.com/theguy000/stremio-lightning/pull/26>, <https://github.com/fqix/theseus/pull/55>.
- LP #2046477 (the restriction; `apparmor (Ubuntu)`: Triaged) — <https://bugs.launchpad.net/bugs/2046477>.
- LP #2065088 (live image) — <https://bugs.launchpad.net/bugs/2065088>.
- Noble release image and manifest —
  <https://cloud-images.ubuntu.com/releases/noble/release-20260926/>.
- AppArmor policy reference (`unconfined` mode, exec transitions) — <https://apparmor.net/man/4.0/apparmor.d/>.

**Not confirmed by any source**: that the profile on `/usr/bin/inkwell` covers WebKit's `bwrap` child (inferred from
Q8 and exec-inheritance rules; W1 and W2 decide), and the effect of dropping `userns,` in unconfined mode (Mu1).
