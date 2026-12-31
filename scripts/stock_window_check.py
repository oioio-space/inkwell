#!/usr/bin/env python3
"""Judge the raw facts of an SB2p run (plan docs/plans/2026-12-30-sb2p-apparmor-package.md, (d) to (g)).

    python3 -I scripts/stock_window_check.py ARTIFACT_DIR ID...

Each id reads ARTIFACT_DIR/<ID>/ and is recomputed from the facts: no « ok » line written by the script under test is
read. One line per id, « ok <id> » or « FAIL <id> <reason> »; a missing fact is a FAIL. Exit status 0 only when every
requested id is ok, 2 on a usage error.

    python3 -I scripts/stock_window_check.py --magenta FILE

No verdict: it prints the magenta pixels of one PPM and exits 0 once there are enough. The writers poll the screen with
it, so that the count and its threshold live here only.

The formats of the facts (the writers, scripts/stock-window-probe.sh --assert and scripts/vm-desktop.sh, follow them):

- sysctl.before, sysctl.after: the output of `sysctl -n kernel.apparmor_restrict_unprivileged_userns` around the step,
  1 everywhere except SB2P-M7, whose sysctl.before is the lifted 0 and sysctl.after the restored 1.
- aa-status.txt, aa-status.before: the whole output of `aa-status`. The profile is listed when one line is exactly
  `inkwell` once stripped.
- check.out, check.before: the standard output of `inkwell --check`; check.exit: its exit status.
- window.txt: on the runner the whole output of `xwininfo -root -tree`; in the VM one line per AT-SPI window,
  `app='...' pid=N role=frame name='Inkwell' size=WxH showing=True ...`.
- app.status: the application's exit status, the file present only if it exited. app.log: its log.
- app.env (VM): /proc/PID/environ, NUL or newline separated. session.txt (VM): a line `XDG_SESSION_TYPE=wayland`.
- machine.txt (VM): lines `uname=<uname -r>` and `package=<version>`; for VM-C also `cmdline=<cat /proc/cmdline>`.
- kernel.log: the kernel's audit lines since the step began.
- webprocess.txt: one line per WebKitWebProcess, tab-separated `pid=`, `label=`, `ns=`, `appns=`,
  `ancestors=<comm>,<comm>,...`.
- ops.txt: per package command one line `exit=N cmd=<command>` (the command names `install`, `remove` or `purge`),
  followed by its standard error, each line indented, after a `running: <command>` line. SB2P-M9 also records its
  `apparmor_parser -r` the same way.
- files.txt: the AppArmor files present, one path per line (`find /etc/apparmor.d /var/cache/apparmor -name inkwell`).
  SB2P-M6 also records files.before, the same listing just before the purge.
- parser.txt (SB2P-M8): `apparmor_parser -r -T -W` run directly on the installed profile, in the format of ops.txt. It
  must fail, and every line it printed must also be in what the install printed.
- shot.before.ppm, shot.ppm: binary PPM P6, 8 bits.

SB2P-M8 runs in a container and needs ops.txt and parser.txt only. Its ops.txt starts with the download of the
dependencies (`download for SB2P-M8`, a network bound), before the measured install; download.txt (`seconds=N`) is a
fact for the reader, not judged.

VM-G, the application started from GNOME's overview (plan docs/plans/2026-12-30-sb2b-sandbox-rest.md, (f)):

- overview.opened: what `gdbus` answers for `OverviewActive`. pids.txt: the one PID of `inkwell`.
- ancestors.txt: the comm of each ancestor of that PID, nearest first, comma separated.
- cgroup.txt, sidecar.N.cgroup, ssh.cgroup: /proc/PID/cgroup of the application, of each running sidecar, and of the
  same binary started from the SSH session (the control). ssh.log: its log.

ARTIFACT_DIR/hang.txt is there only when a bound of the recording tripped: every id is then a FAIL.
"""

import pathlib
import re
import sys

PROFILE = "inkwell"
LABEL = "inkwell (unconfined)"
CONFFILE = "/etc/apparmor.d/inkwell"
# What SB2P-M6 must have had just before its purge, plus one cache file: else « nothing left » proves nothing.
PLANTED = [f"/etc/apparmor.d/{folder}/inkwell" for folder in ("disable", "force-complain", "local")]
CACHE = "/var/cache/apparmor/"
UIDMAP = "bwrap: setting up uid map: Permission denied"
EDITED = 'msg="project file edited outside Inkwell" file=main.typ'
NOT_OWNED = "not owned by Inkwell"
OFFLINE = "typst: offline"
NO_SCOPE = "aggregate memory scope unavailable"
APP_UNIT = "app-gnome-io.github.oioio_space.Inkwell"
MAX_BEFORE = 1000
MIN_AFTER = 100000
# The text of the SB2P-M8 download op in scripts/stock-window-probe.sh, and its bound.
DOWNLOAD = "download for SB2P-M8"
DOWNLOAD_BOUND = 600


class Refused(Exception):
    pass


def require(ok, reason):
    if not ok:
        raise Refused(reason)


class Facts:
    def __init__(self, folder):
        self.folder = folder

    def bytes(self, name):
        try:
            return (self.folder / name).read_bytes()
        except FileNotFoundError:
            raise Refused(f"missing {name}") from None

    def text(self, name):
        return self.bytes(name).decode(errors="replace")

    def has(self, name):
        return (self.folder / name).exists()


def sysctl(facts, before="1"):
    for name, want in (("sysctl.before", before), ("sysctl.after", "1")):
        got = facts.text(name).strip()
        require(got == want, f"{name}: sysctl is {got!r}, want {want}")


def listed(facts, name="aa-status.txt"):
    text = facts.text(name)
    require("apparmor module is loaded." in text, f"{name} is not an aa-status listing")
    return any(line.strip() == PROFILE for line in text.splitlines())


def loaded(facts):
    require(listed(facts), "profile not loaded (aa-status.txt)")


def not_loaded(facts):
    require(not listed(facts), "profile loaded (aa-status.txt)")


def clean_start(facts):
    require(not listed(facts, "aa-status.before"), "profile loaded before the row (aa-status.before)")


def sandbox_line(facts, tier, name="check.out"):
    """The other lines of the self-check `name`, whose sandbox line must be `tier`."""
    first, *rest = facts.text(name).splitlines() or [""]
    require(first == f"sandbox: {tier}", f"sandbox line of {name} is {first!r}, want {tier}")
    return rest


def self_check(facts, tier):
    lines = sandbox_line(facts, tier)
    require(lines == ["check: ok"], f"check line of check.out is {lines}, want check: ok")
    status = facts.text("check.exit").strip()
    require(status == "0", f"exit status of --check is {status!r}")


def stripped(text):
    """The lines of `text` that are not blank, without their indentation."""
    return [line.strip() for line in text.splitlines() if line.strip()]


def commands(facts, name):
    """(exit status, command, output lines) of each command recorded in `name`."""
    found = re.findall(r"(?m)^exit=(\d+) cmd=(.+)\n?((?:^ .*\n?)*)", facts.text(name))
    return [(status, command, stripped(output)) for status, command, output in found]


def packages(facts, *verbs):
    """Every recorded package command exits 0, and each verb of `verbs` was run; the recorded commands."""
    runs = commands(facts, "ops.txt")
    for status, command, _ in runs:
        require(status == "0", f"exit status {status} of « {command} »")
    for verb in verbs:
        require(any(verb in command for _, command, _ in runs), f"no {verb} recorded in ops.txt")
    return runs


def files(facts, name="files.txt"):
    return stripped(facts.text(name))


def has_window(facts, atspi):
    text = facts.text("window.txt")
    if atspi:
        pattern = r"\bname='Inkwell' size=(\d+)x(\d+) showing=True\b"
    else:
        require("xwininfo: Window id:" in text, "window.txt is not an xwininfo listing")
        pattern = r'(?m)^\s*0x[0-9a-f]+ "Inkwell": \(.*\)\s+(\d+)x(\d+)\+'
    # GTK's helper surface is 1x1 and has another title.
    return any(int(w) > 1 and int(h) > 1 for w, h in re.findall(pattern, text))


def window(facts, atspi=False):
    require(has_window(facts, atspi), "no window titled Inkwell with a real size")
    require(not facts.has("app.status"), "the application exited (app.status)")


def exited(facts, status):
    got = facts.text("app.status").strip()
    require(got == status, f"app.status: exit status is {got!r}, want {status}")


def web_sandbox(facts):
    reasons = []
    for line in facts.text("webprocess.txt").splitlines():
        entry = dict(field.split("=", 1) for field in line.split("\t") if "=" in field)
        ns, appns = entry.get("ns", ""), entry.get("appns", "")
        if entry.get("label") != LABEL:
            reasons.append(f"label is {entry.get('label')!r}")
        elif not (ns.startswith("user:[") and appns.startswith("user:[") and ns != appns):
            reasons.append("user namespace not its own")
        elif "bwrap" not in entry.get("ancestors", "").split(","):
            reasons.append("no bwrap ancestor")
        else:
            return
    raise Refused("WebKitWebProcess: " + (reasons[0] if reasons else "none recorded"))


def magenta(facts, name):
    data = facts.bytes(name)
    header = re.match(rb"P6(?:\s+|#[^\n]*\n)+(\d+)(?:\s+|#[^\n]*\n)+(\d+)(?:\s+|#[^\n]*\n)+255\s", data)
    require(header, f"{name} is not an 8-bit binary PPM")
    pixels = data[header.end():]
    require(len(pixels) == 3 * int(header[1]) * int(header[2]), f"{name}: truncated PPM")
    masks = [
        int.from_bytes(pixels[channel::3].translate(bytes(match(v) for v in range(256))))
        for channel, match in enumerate((lambda v: v > 240, lambda v: v < 15, lambda v: v > 240))
    ]
    return (masks[0] & masks[1] & masks[2]).bit_count()


def shows_magenta(facts):
    count = magenta(facts, "shot.ppm")
    require(count >= MIN_AFTER, f"shot.ppm: {count} magenta pixels, want at least {MIN_AFTER}")


def preview(facts):
    count = magenta(facts, "shot.before.ppm")
    require(count < MAX_BEFORE, f"magenta before the edit: {count} pixels")
    shows_magenta(facts)
    log = facts.text("app.log")
    require(NOT_OWNED not in log, f"app.log: the fixture is {NOT_OWNED}")
    require(EDITED in log, "app.log: main.typ was not « edited outside Inkwell »")


def w0(facts):
    sysctl(facts)
    packages(facts, "install")
    not_loaded(facts)
    require(not has_window(facts, atspi=False), "a window opened in the negative control")
    exited(facts, "2")
    require(UIDMAP in facts.text("app.log"), "app.log lacks the uid map refusal of bwrap")


def w1(facts):
    sysctl(facts)
    window(facts)


def w2(facts):
    sysctl(facts)
    web_sandbox(facts)


def w3(facts):
    sysctl(facts)
    preview(facts)


def engine(tier, profile):
    def verdict(facts):
        sysctl(facts)
        profile(facts)
        self_check(facts, tier)

    return verdict


def package_row(facts, *verbs, before="1"):
    """What every matrix row and mutant needs: a restricted machine, a clean start, its packages really handled."""
    sysctl(facts, before)
    clean_start(facts)
    packages(facts, "install", *verbs)


def installed(facts, *verbs, before="1"):
    package_row(facts, *verbs, before=before)
    loaded(facts)
    self_check(facts, "namespace")


def m3(facts):
    sandbox_line(facts, "reduced", "check.before")
    installed(facts)


def unloaded(facts, *verbs):
    package_row(facts, *verbs)
    not_loaded(facts)


def m4(facts):
    unloaded(facts, "remove")
    require(CONFFILE in files(facts), "the conffile is gone (files.txt)")


def m6(facts):
    unloaded(facts, "purge")
    before = files(facts, "files.before")
    for path in [CONFFILE, *PLANTED]:
        require(path in before, f"files.before lacks {path}")
    require(any(path.startswith(CACHE) for path in before), f"files.before lacks a cache file under {CACHE}")
    left = files(facts)
    require(not left, f"files left after the purge: {left}")


def m7(facts):
    installed(facts, before="0")
    window(facts)


def m8(facts):
    runs = packages(facts, "install", "purge")
    refusals = commands(facts, "parser.txt")
    require(refusals, "no command recorded in parser.txt")
    status, _, printed = refusals[0]
    require(status != "0", "the load was not refused: apparmor_parser exit status 0 (parser.txt)")
    require(printed, "apparmor_parser printed no error (parser.txt)")
    shown = next(output for _, command, output in runs if "install" in command)
    hidden = [line for line in printed if line not in shown]
    require(not hidden, f"the install does not print the error of apparmor_parser (ops.txt): {hidden[:1]}")


def m9(facts):
    unloaded(facts, "remove", "apparmor_parser -r", "purge")


def mu1(facts):
    package_row(facts)
    loaded(facts)
    require(not has_window(facts, atspi=False), "surviving mutant: a window opened")
    exited(facts, "2")
    require(
        any(all(word in line for word in ("DENIED", "userns_create", f'profile="{PROFILE}"'))
            for line in facts.text("kernel.log").splitlines()),
        "kernel.log lacks the DENIED userns_create line of the profile",
    )


def mu2(facts):
    package_row(facts)
    loaded(facts)
    self_check(facts, "reduced")


def mu3(facts):
    package_row(facts)
    require(CONFFILE in files(facts), "the conffile is absent (files.txt)")
    not_loaded(facts)
    self_check(facts, "reduced")


def mu4(facts):
    package_row(facts, "remove")
    require(listed(facts), "surviving mutant: the profile is not loaded after the remove")


def vm(verdict):
    """A VM id: a Wayland session, and no GDK_BACKEND forced on the application."""

    def checked(facts):
        require("XDG_SESSION_TYPE=wayland" in facts.text("session.txt").split(), "session.txt: not a wayland session")
        if facts.has("app.env"):
            require_clean_env(facts)
        verdict(facts)

    return checked


def require_clean_env(facts):
    entries = [e for e in re.split(r"[\0\n]", facts.text("app.env")) if "=" in e]
    require(entries, "app.env holds no variable")
    require(not any(e.startswith("GDK_BACKEND=") for e in entries), "app.env sets GDK_BACKEND")


def machine(facts, key):
    found = re.search(rf"(?m)^{key}=(.+)$", facts.text("machine.txt"))
    require(found, f"machine.txt lacks {key}=")
    return found[1]


@vm
def vm_r(facts):
    sysctl(facts)
    listed(facts)  # AppArmor is enabled: aa-status answered
    release = machine(facts, "uname")
    version = re.match(r"(\d+)\.(\d+)", release)
    require(version and (int(version[1]), int(version[2])) > (6, 8), f"kernel {release} is not the HWE line")
    machine(facts, "package")


@vm
def vm_n(facts):
    sysctl(facts)
    self_check(facts, "namespace")


@vm
def vm_w(facts):
    sysctl(facts)
    require_clean_env(facts)
    window(facts, atspi=True)
    web_sandbox(facts)


@vm
def vm_p(facts):
    sysctl(facts)
    require_clean_env(facts)
    preview(facts)


@vm
def vm_b(facts):
    sysctl(facts)
    require_clean_env(facts)
    loaded(facts)
    self_check(facts, "namespace")
    window(facts, atspi=True)
    shows_magenta(facts)


@vm
def vm_c(facts):
    require("apparmor=0" in machine(facts, "cmdline").split(), "the machine did not boot with apparmor=0")
    require_clean_env(facts)
    packages(facts, "install")
    self_check(facts, "namespace")
    window(facts, atspi=True)


@vm
def vm_g(facts):
    sysctl(facts)
    packages(facts, "install")
    require(facts.text("overview.opened").strip() == "(<true>,)", "overview.opened: GNOME's overview was not open")
    pid = facts.text("pids.txt").strip()
    require(re.fullmatch(r"\d+", pid), f"pids.txt: not exactly one PID: {pid!r}")
    parents = facts.text("ancestors.txt").strip().split(",")
    require(parents[0] == "gnome-shell", f"ancestors.txt: not started by the Shell: {parents[:3]}")
    cgroup = facts.text("cgroup.txt").strip()
    scope = rf"{re.escape(APP_UNIT)}-{pid}\.scope"
    found = re.fullmatch(rf"0::/user\.slice/user-(\d+)\.slice/user@\1\.service/app\.slice/{scope}", cgroup)
    require(found, f"cgroup.txt: not the application's GNOME scope: {cgroup!r}")
    window(facts, atspi=True)
    own = rf"(?m) pid={pid} .* name='Inkwell' .* showing=True\b"
    require(re.search(own, facts.text("window.txt")), f"window.txt: the window is not that of PID {pid}")
    names = sorted(path.name for path in facts.folder.glob("sidecar.*.cgroup"))
    require(names, "no sidecar recorded (sidecar.N.cgroup)")
    app_slice = re.escape(cgroup.rpartition("/")[0])
    sandbox = rf"{app_slice}/inkwell-sandbox-{pid}-[0-9a-f]+\.scope/run-\d+"
    for name in names:
        line = facts.text(name).strip()
        require(re.fullmatch(sandbox, line), f"{name}: not in the sandbox scope of PID {pid}: {line!r}")
    log = facts.text("app.log")
    require(OFFLINE in log, f"app.log lacks « {OFFLINE} »")
    require(NO_SCOPE not in log, f"app.log: « {NO_SCOPE} »")
    # The control, outside the user manager: without it an absent warning would prove nothing if its text changed.
    ssh = facts.text("ssh.cgroup").strip()
    session = rf"0::/user\.slice/user-{found[1]}\.slice/session-[^/]+\.scope"
    require(re.fullmatch(session, ssh), f"ssh.cgroup: not the SSH session's scope: {ssh!r}")
    control = facts.text("ssh.log")
    for text in (OFFLINE, NO_SCOPE):
        require(text in control, f"ssh.log lacks « {text} »")


CHECKS = {
    "SB2P-W0": w0,
    "SB2P-W1": w1,
    "SB2P-W2": w2,
    "SB2P-W3": w3,
    "SB2P-E1": engine("namespace", loaded),
    "SB2P-E2": engine("reduced", not_loaded),
    "SB2P-E3": engine("reduced", loaded),
    "SB2P-M1": installed,
    "SB2P-M2": installed,
    "SB2P-M3": m3,
    "SB2P-M4": m4,
    "SB2P-M5": lambda facts: installed(facts, "remove"),
    "SB2P-M6": m6,
    "SB2P-M7": m7,
    "SB2P-M8": m8,
    "SB2P-M9": m9,
    "SB2P-Mu1": mu1,
    "SB2P-Mu2": mu2,
    "SB2P-Mu3": mu3,
    "SB2P-Mu4": mu4,
    "VM-R": vm_r,
    "VM-N": vm_n,
    "VM-W": vm_w,
    "VM-P": vm_p,
    "VM-B": vm_b,
    "VM-C": vm_c,
    "VM-G": vm_g,
}


def poll_magenta(shot):
    try:
        count = magenta(Facts(shot.parent), shot.name)
    except Refused as err:
        print(err, file=sys.stderr)
        return 1
    print(count)
    return 0 if count >= MIN_AFTER else 1


def tripped_reason(lines):
    """Why a recording whose hang.txt starts with `lines` is refused."""
    if lines == [f"exit=124 cmd={DOWNLOAD}"]:
        return f"network: download of the dependencies exceeded {DOWNLOAD_BOUND} s (hang.txt)"
    return f"a bound of the recording tripped (hang.txt): {lines}"


def main(argv):
    if len(argv) < 2:
        print("usage: stock_window_check.py ARTIFACT_DIR ID... | --magenta FILE", file=sys.stderr)
        return 2
    if argv[0] == "--magenta":
        return poll_magenta(pathlib.Path(argv[1]))
    root = pathlib.Path(argv[0])
    hang = root / "hang.txt"
    tripped = hang.read_text(errors="replace").splitlines()[:1] if hang.exists() else None
    status = 0
    for ident in argv[1:]:
        try:
            require(tripped is None, tripped_reason(tripped))
            require(ident in CHECKS, "unknown id")
            CHECKS[ident](Facts(root / ident))
        except (Refused, OSError) as err:
            print(f"FAIL {ident} {err}")
            status = 1
        else:
            print(f"ok {ident}")
    return status


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
