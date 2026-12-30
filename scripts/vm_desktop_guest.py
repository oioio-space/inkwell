#!/usr/bin/env python3
"""Guest side of scripts/vm-desktop.sh: runs inside the desktop VM as its throwaway account.

It acts and records raw facts under ~/vm-desktop/facts/<ID>/, in the formats scripts/stock_window_check.py reads; it
judges nothing. A verdict (no window, a failed install) is a recorded fact and exit status 0; a non-zero status means
the machine itself did not answer. AT-SPI needs the desktop's own `gi` package, hence its import inside one function.

    session                     wait for the graphical session
    install ID DEB [--reinstall]
    sysctl ID before|after      sysctl.before, sysctl.after: around the step
    state ID                    session.txt, machine.txt, aa-status.txt
    check ID                    `inkwell --check` in a scope of the session: check.out, check.err, check.exit
    launch NAME [--fixture]     start the application, wait for its window, its engine and, without --fixture, the
                                main.typ of the project it creates; list the windows as the window wait ends
    edit                        write the magenta source into the only main.typ under INKWELL_DOCS
    app NAME ID                 window.txt, app.env, app.log, app.status, cgroup.txt, webprocess.txt, kernel.log
    stop NAME
    overview ID true|false      wait at most 30 s for that OverviewActive; `true` records overview.opened
    overview-app ID             the facts of the application the Shell started, then stop it
    control ID                  the same binary started from this SSH session: ssh.cgroup, ssh.log; then stop it
"""

import os
import pathlib
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import time

ROOT = pathlib.Path.home() / "vm-desktop"
DOCS = ROOT / "docs"
FIXTURE = ROOT / "fixture"
BINARY = "/usr/bin/inkwell"
# What the application logs once its engine runs.
ENGINE_READY = "typst: offline"
# The source of plan SB2p (d), step 3.
MAGENTA = '#set page(margin: 0pt)\n#rect(width: 100%, height: 100%, fill: rgb("#ff00ff"))\n'


def output(*command, **options):
    """Standard output of a command, whatever its status."""
    return subprocess.run(command, capture_output=True, text=True, errors="replace", timeout=60, **options).stdout


def facts(ident):
    folder = ROOT / "facts" / ident
    folder.mkdir(parents=True, exist_ok=True)
    return folder


def pids(name):
    return output("pgrep", "-u", str(os.getuid()), "-x", name).split()


def session_env():
    """The environment the desktop gives its applications: gnome-shell's own, then the user manager's."""
    found = pids("gnome-shell")
    if not found:
        return {}
    raw = pathlib.Path(f"/proc/{found[0]}/environ").read_bytes().decode(errors="replace")
    env = dict(entry.split("=", 1) for entry in raw.split("\0") if "=" in entry)
    runtime = {"XDG_RUNTIME_DIR": f"/run/user/{os.getuid()}"}
    for line in output("systemctl", "--user", "show-environment", env={**env, **runtime}).splitlines():
        key, _, value = line.partition("=")
        if value and not value.startswith("$'"):
            env[key] = value
    return {**env, **runtime}


# The lines of the facts, apart from how they are gathered: scripts/stock_window_check_test.py feeds them to the
# checker's parsers.


def window_line(app, pid, role, name, width, height, showing, active):
    return (
        f"app={app!r} pid={pid} role={role} name={name!r} size={width}x{height} showing={showing} active={active}\n"
    )


def ops_entry(status, command, stderr):
    errors = "".join(f"  {line}\n" for line in stderr.splitlines())
    return f"exit={status} cmd={' '.join(command)}\n{errors}"


def session_line(kind):
    return f"XDG_SESSION_TYPE={kind}\n"


def machine_facts(release, package, cmdline):
    return f"uname={release}\npackage={package}\ncmdline={cmdline}\n"


def web_process_line(pid, label, ns, appns, parents):
    return f"pid={pid}\tlabel={label}\tns={ns}\tappns={appns}\tancestors={','.join(parents)}\n"


def session():
    deadline = time.monotonic() + 180
    while time.monotonic() < deadline:
        env = session_env()
        if "WAYLAND_DISPLAY" in env or "DISPLAY" in env:
            print(f"session: {env.get('XDG_SESSION_TYPE')} gnome-shell {pids('gnome-shell')[0]}")
            return 0
        time.sleep(2)
    print("session: no graphical session after 180 s", file=sys.stderr)
    return 1


def install(ident, deb, *flags):
    folder = facts(ident)
    # No `apt-get update`: the dependencies are in the base, and the run does not depend on the live archive.
    command = ["apt-get", "-o", "DPkg::Lock::Timeout=120", "install", "-y", *flags, deb]
    done = subprocess.run(
        ["sudo", "DEBIAN_FRONTEND=noninteractive", *command], capture_output=True, text=True, errors="replace",
        timeout=300,
    )
    with (folder / "ops.txt").open("a") as ops:
        ops.write(ops_entry(done.returncode, command, done.stderr))
    (folder / "apt.log").write_text(done.stdout + done.stderr)
    print(f"install: exit {done.returncode}")
    return 0


def sysctl(ident, when):
    value = output("sysctl", "-n", "kernel.apparmor_restrict_unprivileged_userns")
    (facts(ident) / f"sysctl.{when}").write_text(value)
    return 0


def state(ident):
    folder = facts(ident)
    env = session_env()
    (folder / "session.txt").write_text(session_line(env.get("XDG_SESSION_TYPE", "")))
    package = output("dpkg-query", "-W", "-f=${Version}", "inkwell")
    cmdline = pathlib.Path("/proc/cmdline").read_text().strip()
    (folder / "machine.txt").write_text(machine_facts(os.uname().release, package, cmdline))
    (folder / "aa-status.txt").write_text(output("sudo", "aa-status"))
    return 0


def app_env(base):
    """The session's environment, with every folder of the application inside `base`."""
    folders = {
        "INKWELL_DOCS": "docs",
        "INKWELL_HOME": "home",
        "XDG_CONFIG_HOME": "config",
        "XDG_DATA_HOME": "data",
        "XDG_STATE_HOME": "state",
    }
    env = session_env()
    for variable, name in folders.items():
        (base / name).mkdir(mode=0o700, parents=True, exist_ok=True)
        env[variable] = str(base / name)
    return env


def scoped(unit, *arguments):
    """The application as the desktop starts it: in a scope of the user manager, under app.slice."""
    return ["systemd-run", "--user", "--scope", "--quiet", "--slice=app.slice", f"--unit={unit}", BINARY, *arguments]


def stop_unit(unit, env):
    subprocess.run(["systemctl", "--user", "stop", f"{unit}.scope"], env=env, capture_output=True, timeout=60)


def check(ident):
    folder = facts(ident)
    unit = f"vm-desktop-check-{ident}"
    scratch = pathlib.Path(tempfile.mkdtemp(prefix="check-", dir=ROOT))
    env = app_env(scratch)
    try:
        # The product's 60 s deadline bounds the compile and completion steps, after the tier decision: this margin
        # ends a run that outlives both, and a binary that does not know --check.
        done = subprocess.run(
            ["timeout", "-k", "5", "70", *scoped(unit, "--check")], env=env, capture_output=True, timeout=90,
        )
    finally:
        stop_unit(unit, env)
        shutil.rmtree(scratch, ignore_errors=True)
    (folder / "check.out").write_bytes(done.stdout)
    (folder / "check.err").write_bytes(done.stderr)
    status = done.returncode if done.returncode >= 0 else 128 - done.returncode  # as a shell reports a signal
    (folder / "check.exit").write_text(f"{status}\n")
    print(f"check: exit {done.returncode}: {done.stdout.decode(errors='replace').split(chr(10))}")
    return 0


def windows(env):
    """One line per top-level window of every application on the accessibility bus."""
    os.environ.update(env)
    import gi

    gi.require_version("Atspi", "2.0")
    from gi.repository import Atspi

    lines = []
    desktop = Atspi.get_desktop(0)
    for i in range(desktop.get_child_count()):
        try:
            app = desktop.get_child_at_index(i)
            for j in range(app.get_child_count()):
                window = app.get_child_at_index(j)
                size = window.get_extents(Atspi.CoordType.WINDOW)
                states = window.get_state_set()
                lines.append(window_line(
                    app.get_name(), app.get_process_id(), window.get_role_name(), window.get_name(), size.width,
                    size.height, states.contains(Atspi.StateType.SHOWING), states.contains(Atspi.StateType.ACTIVE),
                ))
        except Exception as error:  # an application may leave the bus while it is read
            lines.append(f"error {error}\n")
    return "".join(lines)


def has_app_window(listing):
    # A real size too, as the checker wants: a window may show before its first layout.
    return bool(re.search(r" name='Inkwell' size=\d{2,}x\d{2,} showing=True ", listing))


def engine_ready(log):
    return log.exists() and ENGINE_READY in log.read_text(errors="replace")


def launch(name, *flags):
    run = ROOT / "runs" / name
    run.mkdir(parents=True)
    env = app_env(ROOT)
    fixture = "--fixture" in flags
    arguments = [FIXTURE.read_text().strip()] if fixture and FIXTURE.exists() else []
    (run / "env").write_bytes("".join(f"{key}={value}\0" for key, value in env.items()).encode())
    (run / "since").write_text(str(int(time.time())))
    # The shell outlives this SSH command and records the application's exit status.
    shell = 'run=$1; shift; "$@" >"$run/log" 2>&1 & echo $! >"$run/pid"; wait $!; echo $? >"$run/status"'
    subprocess.Popen(
        ["/bin/sh", "-c", shell, "sh", str(run), *scoped(f"vm-desktop-{name}", *arguments)],
        env=env, cwd=pathlib.Path.home(), start_new_session=True,
        stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )
    start = time.monotonic()
    window = engine = False
    listing = ""
    created = fixture
    while not (run / "status").exists():
        elapsed = time.monotonic() - start
        # The listing is the fact of the window wait: none is taken once it has ended.
        if not window:
            listing = windows(env)
            window = has_app_window(listing)
        engine = engine_ready(run / "log")
        # A new project's main.typ is written after its ownership record: `edit` needs the file itself.
        created = created or len(list(DOCS.rglob("main.typ"))) == 1
        if (window and engine and created) or (not window and elapsed > 30) or elapsed > 60:
            break
        time.sleep(1)
    (run / "window.txt").write_text(listing)
    exited = (run / "status").exists()
    seen = f"window={window} engine={engine} main.typ={created} exited={exited}"
    print(f"launch {name}: {seen} after {time.monotonic() - start:.0f} s")
    return 0


def edit():
    found = list(DOCS.rglob("main.typ"))
    if len(found) != 1:
        print(f"edit: {len(found)} main.typ under INKWELL_DOCS, nothing written")
        return 0
    found[0].write_text(MAGENTA)
    FIXTURE.write_text(f"{found[0]}\n")
    print("edit: main.typ written")
    return 0


def ancestors(pid):
    names = []
    while True:
        status = pathlib.Path(f"/proc/{pid}/status").read_text()
        pid = status.split("\nPPid:\t", 1)[1].split("\n", 1)[0]
        if int(pid) <= 1:
            return names
        names.append(pathlib.Path(f"/proc/{pid}/comm").read_text().strip())


def namespace(pid):
    return output("sudo", "readlink", f"/proc/{pid}/ns/user").strip()


def label_of(pid):
    try:
        return pathlib.Path(f"/proc/{pid}/attr/current").read_text().strip("\0\n ")
    except OSError:
        return ""  # AppArmor disabled: the kernel has no label to give


def web_processes(app):
    lines = []
    for pid in pids("WebKitWebProces"):  # the kernel keeps 15 characters of a name
        try:
            lines.append(web_process_line(pid, label_of(pid), namespace(pid), namespace(app), ancestors(pid)))
        except OSError as error:
            print(f"app: WebKitWebProcess {pid} left while read: {error}")
    return "".join(lines)


def app(name, ident):
    folder, run = facts(ident), ROOT / "runs" / name
    shutil.copyfile(run / "window.txt", folder / "window.txt")  # as listed when the launch stopped waiting
    pid = (run / "pid").read_text().strip()
    shutil.copyfile(run / "log", folder / "app.log")
    (folder / "webprocess.txt").write_text(web_processes(pid))
    if (run / "status").exists():
        shutil.copyfile(run / "status", folder / "app.status")
        shutil.copyfile(run / "env", folder / "app.env")  # what it was launched with: its own is gone
    else:
        shutil.copyfile(f"/proc/{pid}/environ", folder / "app.env")
        shutil.copyfile(f"/proc/{pid}/cgroup", folder / "cgroup.txt")
    since = (run / "since").read_text()
    journal = output("sudo", "journalctl", "-k", "-b", "--no-pager", f"--since=@{since}")
    words = ("apparmor", "bwrap", "denied")
    kernel = [line for line in journal.splitlines() if any(word in line.lower() for word in words)]
    (folder / "kernel.log").write_text("".join(f"{line}\n" for line in kernel))
    return 0


def stop(name):
    run = ROOT / "runs" / name
    status = run / "status"
    if not status.exists():
        try:
            os.kill(int((run / "pid").read_text()), signal.SIGTERM)
        except ProcessLookupError:
            pass
        deadline = time.monotonic() + 10
        while not status.exists() and time.monotonic() < deadline:
            time.sleep(0.25)
    result = status.read_text().strip() if status.exists() else "none, still running"
    stop_unit(f"vm-desktop-{name}", session_env())  # the children left in the scope
    print(f"stop {name}: exit status {result}")
    return 0


def overview(ident, want):
    env = session_env()
    command = [
        "gdbus", "call", "--session", "--dest", "org.gnome.Shell", "--object-path", "/org/gnome/Shell",
        "--method", "org.freedesktop.DBus.Properties.Get", "org.gnome.Shell", "OverviewActive",
    ]
    deadline = time.monotonic() + 30
    while True:
        answer = output(*command, env=env)
        if answer.strip() == f"(<{want}>,)" or time.monotonic() > deadline:
            break
        time.sleep(0.5)
    if want == "true":
        (facts(ident) / "overview.opened").write_text(answer)
    print(f"overview: {answer.strip()!r}, waited for {want}")
    return 0


def wait_for(seconds, ready):
    """Poll `ready` until it is true or `seconds` are spent; its last value."""
    deadline = time.monotonic() + seconds
    while not (found := ready()) and time.monotonic() < deadline:
        time.sleep(1)
    return found


def cgroup_of(pid):
    try:
        return pathlib.Path(f"/proc/{pid}/cgroup").read_text()
    except OSError:
        return ""  # it left while read


def end(pid):
    try:
        os.kill(int(pid), signal.SIGTERM)
    except ProcessLookupError:
        return
    if not wait_for(15, lambda: not pathlib.Path(f"/proc/{pid}").exists()):
        os.kill(int(pid), signal.SIGKILL)


def sidecars():
    return pids("typst") + pids("tinymist")


def overview_app(ident):
    folder, env = facts(ident), session_env()
    found = wait_for(60, lambda: pids("inkwell"))
    (folder / "pids.txt").write_text("".join(f"{pid}\n" for pid in found))
    print(output("ps", "-u", str(os.getuid()), "-o", "pid,ppid,comm,cgroup", "--forest"))
    if len(found) != 1:
        print(f"overview-app: {len(found)} processes named inkwell")
        return 0
    pid = found[0]
    (folder / "ancestors.txt").write_text(",".join(ancestors(pid)) + "\n")
    (folder / "cgroup.txt").write_text(cgroup_of(pid))
    listing = ""

    def shown():
        nonlocal listing
        listing = windows(env)
        return has_app_window(listing)

    window = wait_for(30, shown)
    (folder / "window.txt").write_text(listing)
    running = wait_for(30, sidecars)
    for number, sidecar in enumerate(running, 1):
        (folder / f"sidecar.{number}.cgroup").write_text(cgroup_of(sidecar))
    time.sleep(5)  # the journal is read 5 s after the window: plan SB2b, fact formats
    journal = output("sudo", "journalctl", "-b", "--no-pager", "-o", "cat", f"_PID={pid}")
    (folder / "app.log").write_text(journal)
    print(f"overview-app: pid {pid} window={window} sidecars={len(running)}")
    end(pid)
    return 0


def control(ident):
    folder = facts(ident)
    if not wait_for(15, lambda: not pids("inkwell") and not sidecars()):
        print(f"control: still running before the start: inkwell {pids('inkwell')} sidecars {sidecars()}")
    base = pathlib.Path(tempfile.mkdtemp(prefix="control-", dir=ROOT))
    log = folder / "ssh.log"
    with log.open("wb") as sink:
        # A plain child: it stays in the cgroup of this SSH session.
        process = subprocess.Popen(
            [BINARY], env=app_env(base), cwd=pathlib.Path.home(), stdin=subprocess.DEVNULL, stdout=sink, stderr=sink,
        )
    said = wait_for(60, lambda: process.poll() is not None or engine_ready(log))
    (folder / "ssh.cgroup").write_text(cgroup_of(process.pid))
    time.sleep(5)  # as long after the engine as app.log
    print(f"control: pid {process.pid} engine={bool(said)} exited={process.poll()}")
    process.terminate()
    try:
        process.wait(15)
    except subprocess.TimeoutExpired:
        process.kill()
    shutil.rmtree(base, ignore_errors=True)
    return 0


COMMANDS = {
    "session": session,
    "install": install,
    "sysctl": sysctl,
    "state": state,
    "check": check,
    "launch": launch,
    "edit": edit,
    "app": app,
    "stop": stop,
    "overview": overview,
    "overview-app": overview_app,
    "control": control,
}


def main(argv):
    if not argv or argv[0] not in COMMANDS:
        print(__doc__, file=sys.stderr)
        return 2
    ROOT.mkdir(mode=0o700, exist_ok=True)
    return COMMANDS[argv[0]](*argv[1:])


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
