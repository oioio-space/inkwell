# SB2p probe: the decisive raw lines

Copied verbatim, by script, from files that are not tracked. Reading and conclusions: [PROBE.md](PROBE.md).
Each block holds selected lines only, in file order; no line is edited.

## Run 2 (run 52696302080, `ubuntu-24.04`): Q7b to Q14, Q16, and the memory warning of Q15

Leg `none`:

```
Q8: window named inkwell after at most 30 s ->      0x400002 "io.github.oioio_space.Inkwell": ("io.github.oioio_space.Inkwell" "io.github.oioio_space.Inkwell")  1x1+0+0  +0+0
Q9: application still running -> no, exit status 2
Q10: WebKitWebProcess -> none
Q11: WebKitNetworkProcess -> none
Q12: bwrap process -> none
Q13: distinct colours on screen -> 1
Q14: exit status -> 2 (exited by itself, before SIGTERM)
Q16: kernel log (apparmor, bwrap, DENIED) -> Dec 30 06:39:53 ip-10-0-134-241 kernel: audit: type=1400 audit(1798612793.580:128): apparmor="AUDIT" operation="userns_create" class="namespace" info="Userns create - transitioning profile" profile="unconfined" pid=3860 comm="bwrap" requested="userns_create" target="unprivileged_userns" execpath="/usr/bin/bwrap"
Q16: kernel log (apparmor, bwrap, DENIED) -> Dec 30 06:39:53 ip-10-0-134-241 kernel: audit: type=1400 audit(1798612793.581:129): apparmor="DENIED" operation="capable" class="cap" profile="unprivileged_userns" pid=3863 comm="bwrap" capability=8  capname="setpcap"
Q16: kernel log (apparmor, bwrap, DENIED) -> Dec 30 06:39:53 ip-10-0-134-241 kernel: audit: type=1400 audit(1798612793.581:130): apparmor="DENIED" operation="open" class="file" info="Failed name lookup - disconnected path" error=-13 profile="unprivileged_userns" name="proc/3863/uid_map" pid=3863 comm="bwrap" requested_mask="wr" denied_mask="wr" fsuid=1001 ouid=1001
```

Leg `candidate`:

```
Q7b: profile loaded ->    inkwell
Q8: window named inkwell after at most 30 s ->      0x400004 "Inkwell": ("io.github.oioio_space.Inkwell" "io.github.oioio_space.Inkwell")  1280x800+0+0  +0+0
Q8: window named inkwell after at most 30 s ->      0x400002 "io.github.oioio_space.Inkwell": ("io.github.oioio_space.Inkwell" "io.github.oioio_space.Inkwell")  1x1+0+0  +0+0
Q9: application still running -> yes
Q10: WebKitWebProcess -> 3960 /usr/lib/x86_64-linux-gnu/webkitgtk-6.0/WebKitWebProcess 4 37
Q11: WebKitNetworkProcess -> 3936 /usr/lib/x86_64-linux-gnu/webkitgtk-6.0/WebKitNetworkProcess 1 37
Q12: bwrap process -> 3948 /usr/bin/bwrap --args 49 -- /usr/bin/xdg-dbus-proxy --args=46
Q12: bwrap process -> 3949 /usr/bin/bwrap --args 49 -- /usr/bin/xdg-dbus-proxy --args=46
Q12: bwrap process -> 3957 /usr/bin/bwrap --args 45 -- /usr/lib/x86_64-linux-gnu/webkitgtk-6.0/WebKitWebProcess 4 37
Q12: bwrap process -> 3958 /usr/bin/bwrap --args 45 -- /usr/lib/x86_64-linux-gnu/webkitgtk-6.0/WebKitWebProcess 4 37
Q12b: label of bwrap and the WebKit processes -> 3936 WebKitNetworkPr: inkwell (unconfined)
Q12b: label of bwrap and the WebKit processes -> 3948 bwrap: inkwell (unconfined)
Q12b: label of bwrap and the WebKit processes -> 3949 bwrap: inkwell (unconfined)
Q12b: label of bwrap and the WebKit processes -> 3957 bwrap: inkwell (unconfined)
Q12b: label of bwrap and the WebKit processes -> 3958 bwrap: inkwell (unconfined)
Q12b: label of bwrap and the WebKit processes -> 3960 WebKitWebProces: inkwell (unconfined)
Q13: distinct colours on screen -> 717
Q14: exit status -> 0 (after SIGTERM; 143 = ended by the signal)
Q15: last lines of app.log -> 2026/12/30 06:40:01 WARN sidecar aggregate memory scope unavailable; using per-process limits reason=unavailable
Q16: kernel log (apparmor, bwrap, DENIED) -> Dec 30 06:39:53 ip-10-0-137-153 kernel: audit: type=1400 audit(1798612793.914:128): apparmor="STATUS" operation="profile_load" profile="unconfined" name="inkwell" pid=3851 comm="apparmor_parser"
```

Leg `mu1`:

```
Q7b: profile loaded ->    inkwell
Q8: window named inkwell after at most 30 s -> no window
Q9: application still running -> no, exit status 2
Q10: WebKitWebProcess -> none
Q11: WebKitNetworkProcess -> none
Q12: bwrap process -> none
Q12b: label of bwrap and the WebKit processes -> none
Q13: distinct colours on screen -> 1
Q14: exit status -> 2 (exited by itself, before SIGTERM)
Q16: kernel log (apparmor, bwrap, DENIED) -> Dec 30 06:39:49 ip-10-0-128-120 kernel: audit: type=1400 audit(1798612789.937:128): apparmor="STATUS" operation="profile_load" profile="unconfined" name="inkwell" pid=3854 comm="apparmor_parser"
Q16: kernel log (apparmor, bwrap, DENIED) -> Dec 30 06:39:51 ip-10-0-128-120 kernel: audit: type=1400 audit(1798612791.968:129): apparmor="DENIED" operation="userns_create" class="namespace" profile="inkwell" pid=3951 comm="bwrap" requested="userns_create" denied="userns_create" execpath="/usr/bin/bwrap"
```

## Run 3 (desktop VM)

### Machine

```
kernel 7.0.0-56-generic (`linux-generic-hwe-24.04` 7.0.0-56.56~24.04.1), `kernel.apparmor_restrict_unprivileged_userns
= 1`, `aa-status --enabled` yes, apparmor 4.0.1really4.0.1-0ubuntu0.24.04.8, bubblewrap 0.9.0-1ubuntu0.3,
libwebkitgtk-6.0-4 2.52.6-0ubuntu0.24.04.2, gnome-shell 46.0-0ubuntu6~24.04.18, gdm3 46.2-1ubuntu1~24.04.11,
ubuntu-desktop-minimal 1.539.2. Autologin session: `Type=wayland` (`XDG_SESSION_TYPE=wayland`, `ubuntu:GNOME`), a
second `tty` session is the SSH one. Display: `virtio_gpu` loaded, `/dev/dri/card0`, `renderD128`. No lock screen, no
first-login assistant on the dumps (`logs/prepare-desktop.png`). Disk used in the guest 7.5 G.

- Base: `noble-server-cloudimg-amd64.img` from `release-20260926`, SHA-256
  `6a81c37564db9b1ee84e141922625e1d7c5b389b99bb3c572e0243607d5bb4d2` (matches `SHA256SUMS`). The file name on the
  server is `ubuntu-24.04-server-cloudimg-amd64.img`.
- Prepared overlay: `~/.cache/inkwell/vm/prepared.qcow2`, 6.5 G, SHA-256
  `2a9e048595d30a4263e9a4d67c5e2e0852a910d5974a24f77cc6b0d5fbd48030` (changes at every `prepare`: live archive).
  Package list: `logs/prepare-packages.txt` (1591 packages).
```

### Session, application state, windows (AT-SPI), processes, kernel log, application log

Process lines: pid ppid comm, label, user namespace, ancestors (command lines left out).

`none/first`:

```
XDG_SESSION_TYPE=wayland
WAYLAND_DISPLAY=wayland-0
== app: EXITED status 2
shell userns user:[4026531837]
(no inkwell entry)
== sysctl 1
Dec 30 07:11:10 sb2p kernel: audit: type=1400 audit(1798614670.705:147): apparmor="AUDIT" operation="userns_create" class="namespace" info="Userns create - transitioning profile" profile="unconfined" pid=2438 comm="bwrap" requested="userns_create" target="unprivileged_userns" execpath="/usr/bin/bwrap"
Dec 30 07:11:10 sb2p kernel: audit: type=1400 audit(1798614670.706:148): apparmor="DENIED" operation="capable" class="cap" profile="unprivileged_userns" pid=2439 comm="bwrap" capability=8  capname="setpcap"
Dec 30 07:11:10 sb2p kernel: audit: type=1400 audit(1798614670.706:149): apparmor="DENIED" operation="open" class="file" info="Failed name lookup - disconnected path" error=-13 profile="unprivileged_userns" name="proc/2439/uid_map" pid=2439 comm="bwrap" requested_mask="wr" denied_mask="wr" fsuid=1000 ouid=1000
```

`candidate/first`:

```
XDG_SESSION_TYPE=wayland
WAYLAND_DISPLAY=wayland-0
== app: running pid 2485
app='io.github.oioio_space.Inkwell' pid=2485 role=frame name='Inkwell' size=1214x768 showing=True active=True
shell userns user:[4026531837]
2485 2480 inkwell | inkwell (unconfined) | user:[4026531837] | bash(2480)<
2514 2485 WebKitNetworkPr | inkwell (unconfined) | user:[4026531837] | inkwell(2485)<bash(2480)<
2583 2485 bwrap | inkwell (unconfined) | user:[4026531837] | inkwell(2485)<bash(2480)<
2584 2583 bwrap | inkwell (unconfined) | user:[4026532331] | bwrap(2583)<inkwell(2485)<bash(2480)<
2586 2584 xdg-dbus-proxy | inkwell (unconfined) | user:[4026532331] | bwrap(2584)<bwrap(2583)<inkwell(2485)<bash(2480)<
2589 2485 bwrap | inkwell (unconfined) | user:[4026531837] | inkwell(2485)<bash(2480)<
2591 2589 bwrap | inkwell (unconfined) | user:[4026532529] | bwrap(2589)<inkwell(2485)<bash(2480)<
2592 2591 WebKitWebProces | inkwell (unconfined) | user:[4026532529] | bwrap(2591)<bwrap(2589)<inkwell(2485)<bash(2480)<
2756 2746 tinymist | inkwell (unconfined) | user:[4026532530] | exe(2746)<inkwell(2485)<bash(2480)<
83:   inkwell
== sysctl 1
Dec 30 07:12:03 sb2p kernel: audit: type=1400 audit(1798614723.558:147): apparmor="STATUS" operation="profile_load" profile="unconfined" name="inkwell" pid=2397 comm="apparmor_parser"
time=2026-12-30T07:12:05.462Z level=WARN msg="store stream: request failed" op=14 key=[main.typ] err="project: file not owned by Inkwell: \"main.typ\""
time=2026-12-30T07:12:05.666Z level=INFO msg="typst: offline" network=namespace
2026/12/30 07:12:05 WARN sidecar aggregate memory scope unavailable; using per-process limits reason=unavailable
```

`candidate/reboot`:

```
XDG_SESSION_TYPE=wayland
WAYLAND_DISPLAY=wayland-0
== app: running pid 2173
app='io.github.oioio_space.Inkwell' pid=2173 role=frame name='Inkwell' size=1214x768 showing=True active=True
shell userns user:[4026531837]
2173 2168 inkwell | inkwell (unconfined) | user:[4026531837] | bash(2168)<
2194 2173 WebKitNetworkPr | inkwell (unconfined) | user:[4026531837] | inkwell(2173)<bash(2168)<
2261 2173 bwrap | inkwell (unconfined) | user:[4026531837] | inkwell(2173)<bash(2168)<
2262 2261 bwrap | inkwell (unconfined) | user:[4026532583] | bwrap(2261)<inkwell(2173)<bash(2168)<
2266 2262 xdg-dbus-proxy | inkwell (unconfined) | user:[4026532583] | bwrap(2262)<bwrap(2261)<inkwell(2173)<bash(2168)<
2269 2173 bwrap | inkwell (unconfined) | user:[4026531837] | inkwell(2173)<bash(2168)<
2271 2269 bwrap | inkwell (unconfined) | user:[4026532644] | bwrap(2269)<inkwell(2173)<bash(2168)<
2273 2271 WebKitWebProces | inkwell (unconfined) | user:[4026532644] | bwrap(2271)<bwrap(2269)<inkwell(2173)<bash(2168)<
2367 2358 tinymist | inkwell (unconfined) | user:[4026532645] | exe(2358)<inkwell(2173)<bash(2168)<
83:   inkwell
== sysctl 1
time=2026-12-30T07:12:43.799Z level=INFO msg="typst: offline" network=namespace
2026/12/30 07:12:43 WARN sidecar aggregate memory scope unavailable; using per-process limits reason=unavailable
time=2026-12-30T07:12:44.014Z level=WARN msg="store stream: request failed" op=14 key=[main.typ] err="project: file not owned by Inkwell: \"main.typ\""
```

`mu1/first`:

```
XDG_SESSION_TYPE=wayland
WAYLAND_DISPLAY=wayland-0
== app: EXITED status 2
shell userns user:[4026531837]
83:   inkwell
== sysctl 1
Dec 30 07:13:37 sb2p kernel: audit: type=1400 audit(1798614817.175:147): apparmor="STATUS" operation="profile_load" profile="unconfined" name="inkwell" pid=2418 comm="apparmor_parser"
Dec 30 07:13:37 sb2p kernel: audit: type=1400 audit(1798614817.683:148): apparmor="DENIED" operation="userns_create" class="namespace" profile="inkwell" pid=2606 comm="bwrap" requested="userns_create" denied="userns_create" execpath="/usr/bin/bwrap"
```

`fixture/first`:

```
XDG_SESSION_TYPE=wayland
WAYLAND_DISPLAY=wayland-0
== app: running pid 2501
app='io.github.oioio_space.Inkwell' pid=2501 role=frame name='Inkwell' size=1214x768 showing=True active=True
shell userns user:[4026531837]
2501 2496 inkwell | inkwell (unconfined) | user:[4026531837] | bash(2496)<
2531 2501 WebKitNetworkPr | inkwell (unconfined) | user:[4026531837] | inkwell(2501)<bash(2496)<
2598 2501 bwrap | inkwell (unconfined) | user:[4026531837] | inkwell(2501)<bash(2496)<
2599 2598 bwrap | inkwell (unconfined) | user:[4026532330] | bwrap(2598)<inkwell(2501)<bash(2496)<
2600 2599 xdg-dbus-proxy | inkwell (unconfined) | user:[4026532330] | bwrap(2599)<bwrap(2598)<inkwell(2501)<bash(2496)<
2606 2501 bwrap | inkwell (unconfined) | user:[4026531837] | inkwell(2501)<bash(2496)<
2608 2606 bwrap | inkwell (unconfined) | user:[4026532529] | bwrap(2606)<inkwell(2501)<bash(2496)<
2610 2608 WebKitWebProces | inkwell (unconfined) | user:[4026532529] | bwrap(2608)<bwrap(2606)<inkwell(2501)<bash(2496)<
2776 2766 tinymist | inkwell (unconfined) | user:[4026532530] | exe(2766)<inkwell(2501)<bash(2496)<
83:   inkwell
== sysctl 1
Dec 30 07:15:09 sb2p kernel: audit: type=1400 audit(1798614909.361:147): apparmor="STATUS" operation="profile_load" profile="unconfined" name="inkwell" pid=2415 comm="apparmor_parser"
time=2026-12-30T07:15:11.488Z level=INFO msg="typst: offline" network=namespace
2026/12/30 07:15:11 WARN sidecar aggregate memory scope unavailable; using per-process limits reason=unavailable
time=2026-12-30T07:15:21.037Z level=INFO msg="project file edited outside Inkwell" file=main.typ
```

`fixture/second`:

```
XDG_SESSION_TYPE=wayland
WAYLAND_DISPLAY=wayland-0
== app: running pid 3438
app='io.github.oioio_space.Inkwell' pid=3438 role=frame name='Inkwell' size=1214x768 showing=True active=True
shell userns user:[4026531837]
3438 3433 inkwell | inkwell (unconfined) | user:[4026531837] | bash(3433)<
3460 3438 WebKitNetworkPr | inkwell (unconfined) | user:[4026531837] | inkwell(3438)<bash(3433)<
3485 3438 bwrap | inkwell (unconfined) | user:[4026531837] | inkwell(3438)<bash(3433)<
3486 3485 bwrap | inkwell (unconfined) | user:[4026532330] | bwrap(3485)<inkwell(3438)<bash(3433)<
3487 3486 xdg-dbus-proxy | inkwell (unconfined) | user:[4026532330] | bwrap(3486)<bwrap(3485)<inkwell(3438)<bash(3433)<
3490 3438 bwrap | inkwell (unconfined) | user:[4026531837] | inkwell(3438)<bash(3433)<
3491 3490 bwrap | inkwell (unconfined) | user:[4026532529] | bwrap(3490)<inkwell(3438)<bash(3433)<
3492 3491 WebKitWebProces | inkwell (unconfined) | user:[4026532529] | bwrap(3491)<bwrap(3490)<inkwell(3438)<bash(3433)<
3586 3576 tinymist | inkwell (unconfined) | user:[4026532530] | exe(3576)<inkwell(3438)<bash(3433)<
83:   inkwell
== sysctl 1
time=2026-12-30T07:15:28.975Z level=INFO msg="typst: offline" network=namespace
2026/12/30 07:15:29 WARN sidecar aggregate memory scope unavailable; using per-process limits reason=unavailable
```

### Magenta counts

```
candidate/first-magenta.txt: screen=1280x800 magenta_loose=220500 magenta_exact=220500 bbox=(822, 263, 1262, 762)
candidate/reboot-magenta.txt: screen=1280x800 magenta_loose=220500 magenta_exact=220500 bbox=(822, 263, 1262, 762)
fixture/edited-magenta.txt: screen=1280x800 magenta_loose=235575 magenta_exact=232610 bbox=(822, 218, 1262, 762)
fixture/second-magenta.txt: screen=1280x800 magenta_loose=240345 magenta_exact=240345 bbox=(822, 218, 1262, 762)
mu1/first-magenta.txt: screen=1280x800 magenta_loose=0 magenta_exact=0 bbox=None
none/first-magenta.txt: screen=1280x800 magenta_loose=0 magenta_exact=0 bbox=None
```

### Step durations

```
07:28:39 prepare: booting (port 53285)
07:28:51 prepare: ssh up after 12s; waiting for cloud-init
08:04:18 prepare: rebooted after 127s kernel=7.0.0-56-generic
08:04:18 prepare: gnome-shell 1344 after 127s
08:05:08 prepare: DONE in 177s; overlay 6,5G
08:07:23 none: ssh up 124s
08:07:38 none: session up 139s
08:07:49 none: apt install rc=0 150s
08:08:01 none/first: facts collected 162s
08:08:05 none: DONE 166s overlay 398M
08:10:23 amend: ssh up 124s
08:10:28 amend: DONE 129s
08:10:41 none: ssh up 9s
08:10:56 none: session up 24s
08:11:10 none: apt install rc=0 38s
08:11:21 none/first: facts collected 49s
08:11:26 none: DONE 54s overlay 396M
08:11:35 candidate: ssh up 9s
08:11:50 candidate: session up 24s
08:12:03 candidate: apt install rc=0 37s
08:12:03 candidate: profile loaded rc=0
08:12:15 candidate/first: facts collected 49s
08:12:42 candidate: rebooted 76s
08:12:55 candidate/reboot: facts collected 89s
08:12:59 candidate: DONE 93s overlay 550M
08:13:09 mu1: ssh up 10s
08:13:24 mu1: session up 25s
08:13:37 mu1: apt install rc=0 38s
08:13:37 mu1: profile loaded rc=0
08:13:48 mu1/first: facts collected 49s
08:13:53 mu1: DONE 54s overlay 398M
ALLDONE
08:15:22 fixture: magenta 2s after the external edit: screen=1280x800 magenta_loose=235575 magenta_exact=232610 bbox=(822, 218, 1262, 762)
08:15:44 fixture: DONE 72s
```
