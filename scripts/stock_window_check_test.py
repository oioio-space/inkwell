"""scripts/stock_window_check.py accepts a true record of every SB2p id and refuses each false one (plan
docs/plans/2026-12-30-sb2p-apparmor-package.md, (d) to (g)). The records are modelled on the measured facts of
gates/SB2p/EVIDENCE.md.
"""

import pathlib
import re
import socket
import subprocess
import sys
import tempfile
import unittest

CHECKER = pathlib.Path(__file__).resolve().parent / "stock_window_check.py"
sys.path.insert(0, str(CHECKER.parent))
import stock_window_check as checker  # noqa: E402
import vm_desktop_guest as guest  # noqa: E402

W_IDS = ["SB2P-W0", "SB2P-W1", "SB2P-W2", "SB2P-W3"]
E_IDS = ["SB2P-E1", "SB2P-E2", "SB2P-E3"]
M_IDS = [f"SB2P-M{n}" for n in range(1, 10)]
MU_IDS = [f"SB2P-Mu{n}" for n in range(1, 5)]
VM_IDS = [f"VM-{n}" for n in "RNWPBCG"]
ALL_IDS = W_IDS + E_IDS + M_IDS + MU_IDS + VM_IDS

MAGENTA = bytes((255, 0, 255))
WHITE = bytes((255, 255, 255))


def ppm(magenta=0, background=WHITE, width=400, height=300):
    """A P6 screen whose first `magenta` pixels are magenta."""
    pixels = MAGENTA * magenta + background * (width * height - magenta)
    return b"P6\n%d %d\n255\n" % (width, height) + pixels


BLANK = ppm()
EDITED = ppm(magenta=110000)

AA_HEAD = "apparmor module is loaded.\n83 profiles are loaded.\n"
AA_LOADED = AA_HEAD + "1 profiles are in unconfined mode.\n   inkwell\n"
AA_NOT_LOADED = AA_HEAD + "0 profiles are in unconfined mode.\n"

XWIN_HEAD = 'xwininfo: Window id: 0x50d (the root window) (has no name)\n\n  2 children:\n'
XWIN_HELPER = (
    '     0x400002 "io.github.oioio_space.Inkwell": ("io.github.oioio_space.Inkwell" '
    '"io.github.oioio_space.Inkwell")  1x1+0+0  +0+0\n'
)
XWIN_APP = (
    '     0x400004 "Inkwell": ("io.github.oioio_space.Inkwell" "io.github.oioio_space.Inkwell")  '
    '1280x800+0+0  +0+0\n'
)
WINDOW = XWIN_HEAD + XWIN_APP + XWIN_HELPER
NO_WINDOW = XWIN_HEAD + XWIN_HELPER
ATSPI = "app='io.github.oioio_space.Inkwell' pid=2485 role=frame name='Inkwell' size=1214x768 showing=True\n"


def webprocess(label="inkwell (unconfined)", ns="user:[4026532529]", ancestors="bwrap,bwrap,inkwell,bash"):
    fields = ["pid=2592", f"label={label}", f"ns={ns}", "appns=user:[4026531837]", f"ancestors={ancestors}"]
    return "\t".join(fields) + "\n"


def check(tier):
    return f"sandbox: {tier}\ncheck: ok\n"


def ops(*commands, extra=""):
    return "".join(f"exit=0 cmd={c}\n" for c in commands) + extra


INSTALL = "apt-get install -y ./inkwell.deb"
REMOVE = "apt-get remove -y inkwell"
PURGE = "apt-get purge -y inkwell"
RELOAD = "apparmor_parser -r /etc/apparmor.d/inkwell"
EDIT_LOG = 'level=INFO msg="project file edited outside Inkwell" file=main.typ\n'
CONFFILE = "/etc/apparmor.d/inkwell\n"
PLANTED = "".join(f"/etc/apparmor.d/{d}inkwell\n" for d in ("disable/", "force-complain/", "local/"))
CACHED = "/var/cache/apparmor/0123abcd.0/inkwell\n"
BEFORE_PURGE = CONFFILE + PLANTED + CACHED
# What the real parser prints when the load is refused (ubuntu:24.04 container).
PARSER_ERROR = (
    "  Warning: unable to find a suitable fs in /proc/mounts, is it mounted?\n"
    "  Use --subdomainfs to override.\n"
)
OUR_LINE = "  inkwell: apparmor_parser could not load /etc/apparmor.d/inkwell\n"
PARSER = "exit=1 cmd=apparmor_parser -r -T -W /etc/apparmor.d/inkwell\n" + PARSER_ERROR
UIDMAP = "bwrap: setting up uid map: Permission denied\n"
DENIED_MU1 = (
    'audit: apparmor="DENIED" operation="userns_create" class="namespace" profile="inkwell" comm="bwrap"\n'
)


def m8_ops(install_output):
    return f"exit=0 cmd={INSTALL}\n{install_output}exit=0 cmd={PURGE}\n"


def sysctl(before="1", after="1"):
    return {"sysctl.before": before + "\n", "sysctl.after": after + "\n"}


def checked(tier="namespace", aa=AA_LOADED):
    return {**sysctl(), "aa-status.txt": aa, "check.out": check(tier), "check.exit": "0\n"}


def row(*commands, tier="namespace"):
    """A matrix row that ends with the package installed, loaded and self-checked."""
    return {**checked(tier), "aa-status.before": AA_NOT_LOADED, "ops.txt": ops(*commands)}


def mutant(**facts):
    return {**sysctl(), "aa-status.before": AA_NOT_LOADED, "aa-status.txt": AA_LOADED, "ops.txt": ops(INSTALL),
            **facts}


def vm(**facts):
    return {"session.txt": "XDG_SESSION_TYPE=wayland\n", **facts}


APP_ENV = "XDG_SESSION_TYPE=wayland\0WAYLAND_DISPLAY=wayland-0\0"


# VM-G, started from GNOME's overview (plan SB2b, (f)): the cgroups measured in gates/SB2b/PROBE.md, P-8.
USER = "0::/user.slice/user-1000.slice/user@1000.service/app.slice/"
APP_SCOPE = USER + "app-gnome-io.github.oioio_space.Inkwell-2851.scope\n"
SIDECAR = USER + "inkwell-sandbox-2851-27d2195c120d46c8ea77da84.scope/run-3\n"
SSH_SCOPE = "0::/user.slice/user-1000.slice/session-13.scope\n"
OFFLINE = 'level=INFO msg="typst: offline" network=namespace\n'
NO_SCOPE = 'level=WARN msg="sidecar aggregate memory scope unavailable; using per-process limits"\n'


def vm_g_facts():
    return vm(**sysctl(), **{
        "ops.txt": ops(INSTALL), "overview.opened": "(<true>,)\n", "pids.txt": "2851\n",
        "ancestors.txt": "gnome-shell,systemd\n", "cgroup.txt": APP_SCOPE,
        "window.txt": ATSPI.replace("pid=2485", "pid=2851"), "sidecar.1.cgroup": SIDECAR,
        "app.log": OFFLINE, "ssh.cgroup": SSH_SCOPE, "ssh.log": OFFLINE + NO_SCOPE,
    })


def true_record():
    """The raw facts of a run where everything holds, one folder per id."""
    record = {
        "SB2P-W0": {**sysctl(), "aa-status.txt": AA_NOT_LOADED, "window.txt": NO_WINDOW, "app.status": "2\n",
                    "app.log": UIDMAP, "ops.txt": ops(INSTALL)},
        "SB2P-W1": {**sysctl(), "window.txt": WINDOW},
        "SB2P-W2": {**sysctl(), "webprocess.txt": webprocess()},
        "SB2P-W3": {**sysctl(), "shot.before.ppm": BLANK, "shot.ppm": EDITED, "app.log": EDIT_LOG},
        "SB2P-E1": checked(),
        "SB2P-E2": checked("reduced", AA_NOT_LOADED),
        "SB2P-E3": checked("reduced"),
        "SB2P-M1": row(INSTALL),
        "SB2P-M2": row(INSTALL, INSTALL),
        "SB2P-M3": {**row(INSTALL, INSTALL), "check.before": check("reduced")},
        "SB2P-M4": {**sysctl(), "aa-status.before": AA_NOT_LOADED, "aa-status.txt": AA_NOT_LOADED,
                    "files.txt": CONFFILE, "ops.txt": ops(INSTALL, REMOVE)},
        "SB2P-M5": row(INSTALL, REMOVE, INSTALL),
        "SB2P-M6": {**sysctl(), "aa-status.before": AA_NOT_LOADED, "aa-status.txt": AA_NOT_LOADED,
                    "files.before": BEFORE_PURGE, "files.txt": "", "ops.txt": ops(INSTALL, PURGE)},
        "SB2P-M7": {**row(INSTALL), **sysctl(before="0"), "window.txt": WINDOW},
        "SB2P-M8": {"ops.txt": m8_ops(PARSER_ERROR + OUR_LINE), "parser.txt": PARSER},
        "SB2P-M9": {**sysctl(), "aa-status.before": AA_NOT_LOADED, "aa-status.txt": AA_NOT_LOADED,
                    "ops.txt": ops(INSTALL, REMOVE, RELOAD, PURGE)},
        "SB2P-Mu1": mutant(**{"window.txt": NO_WINDOW, "app.status": "2\n", "kernel.log": DENIED_MU1}),
        "SB2P-Mu2": mutant(**{"check.out": check("reduced"), "check.exit": "0\n"}),
        "SB2P-Mu3": mutant(**{"aa-status.txt": AA_NOT_LOADED, "files.txt": CONFFILE,
                              "check.out": check("reduced"), "check.exit": "0\n"}),
        "SB2P-Mu4": mutant(**{"ops.txt": ops(INSTALL, REMOVE)}),
        "VM-R": vm(**sysctl(), **{"aa-status.txt": AA_LOADED,
                                  "machine.txt": "uname=7.0.0-56-generic\npackage=0.0.0~dev.e6baf43d-1\n"}),
        "VM-N": vm(**sysctl(), **{"check.out": check("namespace"), "check.exit": "0\n"}),
        "VM-W": vm(**sysctl(), **{"window.txt": ATSPI, "webprocess.txt": webprocess(), "app.env": APP_ENV}),
        "VM-P": vm(**sysctl(), **{"shot.before.ppm": BLANK, "shot.ppm": EDITED, "app.log": EDIT_LOG,
                                  "app.env": APP_ENV}),
        "VM-B": vm(**checked(), **{"window.txt": ATSPI, "shot.ppm": EDITED, "app.env": APP_ENV}),
        "VM-C": vm(**{"machine.txt": "uname=7.0.0-56-generic\ncmdline=root=/dev/vda1 apparmor=0\n",
                      "check.out": check("namespace"), "check.exit": "0\n", "window.txt": ATSPI,
                      "ops.txt": ops(INSTALL), "app.env": APP_ENV}),
        "VM-G": vm_g_facts(),
    }
    return record


class GuestFormatTest(unittest.TestCase):
    """The lines scripts/vm_desktop_guest.py writes are the ones the checker reads."""

    def test_checker_reads_the_guest_lines(self):
        facts = {
            "window.txt": guest.window_line("inkwell", 42, "frame", "Inkwell", 1214, 768, True, True),
            "ops.txt": guest.ops_entry(0, ["apt-get", "install", "-y", "./inkwell.deb"], "W: note\n\nE: x\n"),
            "machine.txt": guest.machine_facts("7.0.0-56-generic", "1.0-1", "root=/dev/vda1 apparmor=0"),
            "session.txt": guest.session_line("wayland"),
            "webprocess.txt": guest.web_process_line(
                2592, "inkwell (unconfined)", "user:[2]", "user:[1]", ["bwrap", "inkwell"],
            ),
        }
        with tempfile.TemporaryDirectory() as tmp:
            for name, text in facts.items():
                pathlib.Path(tmp, name).write_text(text)
            read = checker.Facts(pathlib.Path(tmp))
            self.assertTrue(checker.has_window(read, atspi=True))
            self.assertEqual(
                checker.commands(read, "ops.txt"), [("0", "apt-get install -y ./inkwell.deb", ["W: note", "E: x"])],
            )
            self.assertEqual(checker.machine(read, "uname"), "7.0.0-56-generic")
            self.assertEqual(checker.machine(read, "package"), "1.0-1")
            self.assertIn("apparmor=0", checker.machine(read, "cmdline").split())
            self.assertIn("XDG_SESSION_TYPE=wayland", read.text("session.txt").split())
            checker.web_sandbox(read)


class CheckerTest(unittest.TestCase):
    def run_checker(self, record, ids, hang=None):
        with tempfile.TemporaryDirectory() as tmp:
            if hang is not None:
                pathlib.Path(tmp, "hang.txt").write_text(hang)
            for ident, facts in record.items():
                folder = pathlib.Path(tmp, ident)
                folder.mkdir()
                for name, content in facts.items():
                    data = content if isinstance(content, bytes) else content.encode()
                    (folder / name).write_bytes(data)
            return subprocess.run(
                [sys.executable, "-I", str(CHECKER), tmp, *ids], capture_output=True, text=True, check=False
            )

    def assert_refused(self, ident, reason, **changes):
        """The true record of ident with `changes` (file name -> content, None removes it) is refused for `reason`."""
        facts = true_record()[ident]
        for name, content in changes.items():
            if content is None:
                del facts[name]
            else:
                facts[name] = content
        got = self.run_checker({ident: facts}, [ident])
        self.assertEqual(got.returncode, 1, f"{ident} {sorted(changes)}: {got.stdout}{got.stderr}")
        self.assertRegex(got.stdout, rf"(?m)^FAIL {ident} .*{reason}")

    def test_accepts_true_record(self):
        got = self.run_checker(true_record(), ALL_IDS)
        self.assertEqual(got.stdout.splitlines(), [f"ok {ident}" for ident in ALL_IDS], got.stderr)
        self.assertEqual(got.returncode, 0)

    def test_refuses_missing_fact(self):
        for ident, facts in true_record().items():
            for name in facts:
                with self.subTest(ident=ident, name=name):
                    self.assert_refused(ident, "", **{name: None})

    def test_refuses_unknown_id_and_absent_folder(self):
        got = self.run_checker({}, ["SB2P-W1", "SB2P-X9"])
        self.assertEqual(got.returncode, 1)
        self.assertRegex(got.stdout, r"(?m)^FAIL SB2P-W1 missing window.txt$|^FAIL SB2P-W1 missing sysctl")
        self.assertRegex(got.stdout, r"(?m)^FAIL SB2P-X9 unknown id$")

    def test_refuses_lifted_sysctl(self):
        for ident in ["SB2P-W1", "SB2P-E1", "SB2P-M1", "VM-N"]:
            with self.subTest(ident=ident):
                self.assert_refused(ident, "sysctl", **{"sysctl.after": "0\n"})
        self.assert_refused("SB2P-M7", "sysctl", **{"sysctl.after": "0\n"})

    def test_refuses_unlabelled_webprocess(self):
        self.assert_refused("SB2P-W2", "label", **{"webprocess.txt": webprocess(label="unconfined")})

    def test_refuses_shared_userns(self):
        self.assert_refused("SB2P-W2", "user namespace", **{"webprocess.txt": webprocess(ns="user:[4026531837]")})

    def test_refuses_no_bwrap_ancestor(self):
        self.assert_refused("SB2P-W2", "bwrap", **{"webprocess.txt": webprocess(ancestors="inkwell,bash")})

    def test_refuses_blank_screen(self):
        self.assert_refused("SB2P-W3", "magenta", **{"shot.ppm": BLANK})
        self.assert_refused("VM-B", "magenta", **{"shot.ppm": ppm(magenta=99999)})
        self.assert_refused("SB2P-W3", "PPM", **{"shot.ppm": EDITED[:-3]})

    def test_refuses_window_in_negative_control(self):
        self.assert_refused("SB2P-W0", "window", **{"window.txt": WINDOW})
        self.assert_refused("SB2P-W1", "window", **{"window.txt": NO_WINDOW})
        self.assert_refused("SB2P-W1", "exited", **{"app.status": "0\n"})

    def test_refuses_wrong_tier(self):
        self.assert_refused("SB2P-E1", "sandbox", **{"check.out": check("reduced")})
        self.assert_refused("SB2P-E2", "sandbox", **{"check.out": check("namespace")})
        self.assert_refused("SB2P-E1", "check", **{"check.out": "sandbox: namespace\ncheck: failed: compile\n"})
        self.assert_refused("SB2P-E1", "exit", **{"check.exit": "1\n"})
        self.assert_refused("SB2P-E2", "loaded", **{"aa-status.txt": AA_LOADED})
        self.assert_refused("SB2P-M3", "sandbox", **{"check.before": check("namespace")})

    def test_refuses_profile_loaded_before_row(self):
        for ident in ["SB2P-M1", "SB2P-M4", "SB2P-M9", "SB2P-Mu1", "SB2P-Mu4"]:
            with self.subTest(ident=ident):
                self.assert_refused(ident, "before", **{"aa-status.before": AA_LOADED})

    def test_refuses_surviving_mutant(self):
        self.assert_refused("SB2P-Mu1", "window", **{"window.txt": WINDOW})
        self.assert_refused("SB2P-Mu2", "sandbox", **{"check.out": check("namespace")})
        self.assert_refused("SB2P-Mu3", "loaded", **{"aa-status.txt": AA_LOADED})
        self.assert_refused("SB2P-Mu4", "not loaded", **{"aa-status.txt": AA_NOT_LOADED})

    def test_refuses_mutant_not_run(self):
        failed = f"exit=100 cmd={INSTALL}\n"
        for ident in MU_IDS:
            with self.subTest(ident=ident):
                self.assert_refused(ident, "exit", **{"ops.txt": failed})
                self.assert_refused(ident, "install", **{"ops.txt": ""})
        self.assert_refused("SB2P-Mu1", "DENIED", **{"kernel.log": "audit: apparmor=\"STATUS\"\n"})
        self.assert_refused("SB2P-Mu1", "not loaded", **{"aa-status.txt": AA_NOT_LOADED})
        self.assert_refused("SB2P-Mu4", "remove", **{"ops.txt": ops(INSTALL)})

    def test_refuses_negative_control_not_run(self):
        self.assert_refused("SB2P-W0", "app.status", **{"app.status": None})
        self.assert_refused("SB2P-W0", "status", **{"app.status": "1\n"})
        self.assert_refused("SB2P-W0", "uid map", **{"app.log": "cannot open display\n"})
        self.assert_refused("SB2P-W0", "xwininfo", **{"window.txt": ""})
        self.assert_refused("SB2P-W0", "exit", **{"ops.txt": f"exit=1 cmd={INSTALL}\n"})
        self.assert_refused("SB2P-W0", "loaded", **{"aa-status.txt": AA_LOADED})
        self.assert_refused("SB2P-W0", "aa-status", **{"aa-status.txt": "sudo: aa-status: command not found\n"})

    def test_refuses_false_matrix_rows(self):
        self.assert_refused("SB2P-M4", "conffile", **{"files.txt": ""})
        self.assert_refused("SB2P-M4", "loaded", **{"aa-status.txt": AA_LOADED})
        self.assert_refused("SB2P-M6", "left", **{"files.txt": "/etc/apparmor.d/local/inkwell\n"})
        self.assert_refused("SB2P-M8", "apparmor_parser", **{"ops.txt": ops(INSTALL, PURGE)})
        self.assert_refused("SB2P-M9", "apparmor_parser -r", **{"ops.txt": ops(INSTALL, REMOVE, PURGE)})

    def test_refuses_hidden_parser_error(self):
        self.assert_refused("SB2P-M8", "apparmor_parser", **{"ops.txt": m8_ops(OUR_LINE)})
        self.assert_refused("SB2P-M8", "apparmor_parser", **{"ops.txt": m8_ops("") + PARSER_ERROR})
        self.assert_refused("SB2P-M8", "apparmor_parser", **{"parser.txt": PARSER.splitlines(True)[0]})
        self.assert_refused("SB2P-M8", "not refused", **{"parser.txt": PARSER.replace("exit=1", "exit=0")})

    def test_judges_m8_the_same_after_the_download(self):
        download = "exit=0 cmd=download for SB2P-M8\n  Download complete and in download only mode\n"
        facts = true_record()["SB2P-M8"]
        facts["ops.txt"] = download + facts["ops.txt"]
        got = self.run_checker({"SB2P-M8": facts}, ["SB2P-M8"])
        self.assertEqual(got.stdout, "ok SB2P-M8\n", got.stderr)
        # What the download printed is not what the install printed.
        self.assert_refused("SB2P-M8", "apparmor_parser",
                            **{"ops.txt": download + PARSER_ERROR + m8_ops("")})
        self.assert_refused("SB2P-M8", "exit status 100",
                            **{"ops.txt": download.replace("exit=0", "exit=100") + m8_ops(PARSER_ERROR)})

    def test_names_a_tripped_download(self):
        bound = re.search(r'(?m)^\s*op (\d+) "download for SB2P-M8" ', PROBE.read_text()).group(1)
        got = self.run_checker(true_record(), ["SB2P-M8"],
                               hang="exit=124 cmd=download for SB2P-M8\n  facts in ops.txt\n")
        self.assertEqual(got.returncode, 1)
        self.assertEqual(got.stdout,
                         f"FAIL SB2P-M8 network: download of the dependencies exceeded {bound} s (hang.txt)\n")

    def test_refuses_purge_without_preconditions(self):
        self.assert_refused("SB2P-M6", "files.before", **{"files.before": ""})
        for line in BEFORE_PURGE.splitlines(True):
            with self.subTest(line=line):
                self.assert_refused("SB2P-M6", "files.before", **{"files.before": BEFORE_PURGE.replace(line, "")})

    def test_refuses_x11_session(self):
        for ident in VM_IDS:
            with self.subTest(ident=ident):
                self.assert_refused(ident, "wayland", **{"session.txt": "XDG_SESSION_TYPE=x11\n"})

    def test_refuses_false_vm_facts(self):
        self.assert_refused("VM-R", "kernel", **{"machine.txt": "uname=6.8.0-90-generic\npackage=1\n"})
        self.assert_refused("VM-C", "apparmor=0", **{"machine.txt": "uname=7.0.0\ncmdline=root=/dev/vda1\n"})
        hidden = ATSPI.replace("showing=True", "showing=False")
        self.assert_refused("VM-W", "window", **{"window.txt": hidden})

    def test_refuses_app_outside_its_gnome_scope(self):
        other = APP_SCOPE.replace("Inkwell-2851", "Inkwell-9999")
        for cgroup in [SSH_SCOPE, other, SIDECAR, APP_SCOPE.replace("user@1000", "user@1001")]:
            with self.subTest(cgroup=cgroup):
                self.assert_refused("VM-G", "cgroup.txt", **{"cgroup.txt": cgroup})
        self.assert_refused("VM-G", "pids.txt", **{"pids.txt": "2851\n2852\n"})
        self.assert_refused("VM-G", "window", **{"window.txt": ATSPI.replace("showing=True", "showing=False")})
        self.assert_refused("VM-G", "window.txt: .* PID 2851", **{"window.txt": ATSPI})  # another process's window

    def test_refuses_app_not_started_by_the_shell(self):
        for ancestors in ["systemd,gnome-shell\n", "bash,sshd\n", ""]:
            with self.subTest(ancestors=ancestors):
                self.assert_refused("VM-G", "ancestors.txt", **{"ancestors.txt": ancestors})

    def test_refuses_scope_warning(self):
        self.assert_refused("VM-G", "app.log", **{"app.log": OFFLINE + NO_SCOPE})
        self.assert_refused("VM-G", "app.log", **{"app.log": ""})

    def test_refuses_sidecar_outside_the_sandbox_scope(self):
        for cgroup in [APP_SCOPE, SSH_SCOPE, SIDECAR.replace("sandbox-2851", "sandbox-9999")]:
            with self.subTest(cgroup=cgroup):
                self.assert_refused("VM-G", "sidecar.1.cgroup", **{"sidecar.1.cgroup": cgroup})
        self.assert_refused("VM-G", "sidecar.2.cgroup", **{"sidecar.2.cgroup": APP_SCOPE})
        self.assert_refused("VM-G", "no sidecar", **{"sidecar.1.cgroup": None})

    def test_refuses_control_without_the_warning(self):
        self.assert_refused("VM-G", "ssh.log", **{"ssh.log": OFFLINE})
        self.assert_refused("VM-G", "ssh.log", **{"ssh.log": NO_SCOPE})

    def test_refuses_control_inside_the_user_manager(self):
        inside = [APP_SCOPE, "0::/system.slice/ssh.service\n", "", SSH_SCOPE.replace("user-1000", "user-1001"),
                  USER + "session-13.scope\n"]
        for cgroup in inside:
            with self.subTest(cgroup=cgroup):
                self.assert_refused("VM-G", "ssh.cgroup", **{"ssh.cgroup": cgroup})

    def test_refuses_closed_overview(self):
        self.assert_refused("VM-G", "overview.opened", **{"overview.opened": "(<false>,)\n"})

    def test_refuses_magenta_before_edit(self):
        for ident in ["SB2P-W3", "VM-P"]:
            with self.subTest(ident=ident):
                self.assert_refused(ident, "before", **{"shot.before.ppm": ppm(magenta=1000)})

    def test_refuses_foreign_fixture(self):
        foreign = EDIT_LOG + 'err="project: file not owned by Inkwell: \\"main.typ\\""\n'
        for ident in ["SB2P-W3", "VM-P"]:
            with self.subTest(ident=ident):
                self.assert_refused(ident, "not owned", **{"app.log": foreign})
                self.assert_refused(ident, "edited outside", **{"app.log": "typst: offline\n"})

    def test_refuses_gdk_backend_in_vm(self):
        for ident in ["VM-W", "VM-P", "VM-B", "VM-C"]:
            with self.subTest(ident=ident):
                self.assert_refused(ident, "GDK_BACKEND", **{"app.env": APP_ENV + "GDK_BACKEND=x11\0"})

    def poll_magenta(self, screen):
        """`--magenta FILE` on a file holding `screen`, or on an absent file when it is None."""
        with tempfile.TemporaryDirectory() as tmp:
            shot = pathlib.Path(tmp, "shot.ppm")
            if screen is not None:
                shot.write_bytes(screen)
            return subprocess.run(
                [sys.executable, "-I", str(CHECKER), "--magenta", str(shot)],
                capture_output=True, text=True, check=False,
            )

    def test_magenta_mode_exits_0_from_the_threshold_on(self):
        for count, status in [(0, 1), (99999, 1), (100000, 0), (110000, 0)]:
            with self.subTest(count=count):
                got = self.poll_magenta(ppm(magenta=count))
                self.assertEqual((got.returncode, got.stdout, got.stderr), (status, f"{count}\n", ""))

    def test_magenta_mode_refuses_absent_and_non_ppm_file(self):
        png = b"\x89PNG\r\n\x1a\n"
        for screen, reason in [(None, "missing shot.ppm"), (png, "shot.ppm is not an 8-bit binary PPM")]:
            with self.subTest(reason=reason):
                got = self.poll_magenta(screen)
                self.assertEqual((got.returncode, got.stdout, got.stderr), (1, "", f"{reason}\n"))


PROBE = CHECKER.parent / "stock-window-probe.sh"
# The tools of the facts whose stub only says that it ran.
FACT_TOOLS = ("fuser", "journalctl", "tail", "ss", "systemctl")
# `ps` says whether the hung process still lives when the facts are taken.
STUBS = {
    "sudo": '[ "$1" = -n ] && shift\nexec "$@"\n',
    "ps": 'case "$(cat "/proc/$(cat "$HUNG")/stat" 2>/dev/null)" in\n'
          '"" | *") Z "*) echo "ps: hung gone" ;;\n*) echo "ps: hung alive" ;;\nesac\n',
} | {tool: f"echo {tool}-ran\n" for tool in FACT_TOOLS}
# The hung process is a grandchild; a command that nothing kills ends by itself and leaves $SURVIVED.
HANG = ('hang() { cat "$out/ops.txt" >"$SEEN" 2>/dev/null || true; echo partial-output; '
        'sleep 8 & echo $! >"$HUNG"; wait; : >"$SURVIVED"; }\n')
# The hung process left the group and ignores TERM.
STUBBORN = ('stubborn() { setsid sh -c \'trap "" TERM; echo $$ >"$HUNG"; exec sleep 8\' & wait; }\n')


class ProbeBoundTest(unittest.TestCase):
    def run_probe(self, script, then=None, stdin=None, home=None, **stubs):
        with tempfile.TemporaryDirectory() as d:
            root = pathlib.Path(d)
            (root / "bin").mkdir()
            for name, body in (STUBS | stubs).items():
                (root / "bin" / name).write_text("#!/bin/sh\n" + body)
                (root / "bin" / name).chmod(0o755)
            env = {"PATH": f"{root}/bin:/usr/bin:/bin", "HUNG": f"{root}/hung", "SURVIVED": f"{root}/survived",
                   "SEEN": f"{root}/seen"} | ({"HOME": home} if home else {})
            head = f'source "{PROBE}"\ncur="{root}" out="{root}" kill_wait=1\n' + HANG + STUBBORN
            tail = ('\nif [[ -e $HUNG ]]; then if alive "$(<"$HUNG")"; then echo AFTER=alive; '
                    'else echo AFTER=dead; fi; fi\n[[ -e $SURVIVED ]] && echo SURVIVED=yes; true\n')
            got = subprocess.run(["bash", "--norc", "-c", head + script + tail], env=env, stdin=stdin,
                                 capture_output=True, text=True, check=False)
            self.assertEqual(got.returncode, 0, got.stderr)
            report = "".join(p.read_text() for p in (root / "ops.txt", root / "hang.txt") if p.exists())
            seen = root / "seen"
            self.seen = seen.read_text() if seen.exists() else ""
            if then:
                then(root)
            return got.stdout, report

    def assert_hang_recorded(self, stdout, report, text):
        self.assertIn(f"exit=124 cmd={text}\n", report)
        self.assertIn("ps: hung alive", report)  # the facts come before the kill
        self.assertLess(report.index(f"exit=124 cmd={text}\n"), report.index("== "))  # written before the facts
        for tool in FACT_TOOLS:
            self.assertIn(f"{tool}-ran", report)
        self.assertIn("AFTER=dead", stdout)
        self.assertNotIn("SURVIVED=yes", stdout)

    def test_op_records_a_hang(self):
        stdout, report = self.run_probe('op 1 "the hung one" hang\n')
        self.assert_hang_recorded(stdout, report, "the hung one")
        self.assertIn("running: the hung one\n", stdout)
        self.assertIn("running: the hung one\n", self.seen)  # in ops.txt while the command runs
        self.assertIn("  partial-output\n", report)
        self.assertIn("exit=124 cmd=the hung one\n  facts in ops.txt\n", report)  # in hang.txt: main fails on it

    def record(self, body, budget=1):
        """`main --assert` in a shell of its own, errexit on as in the job's step, with `body` as the recording."""
        return ('rc=0\nbash --norc -c \'source "$1"; eval "$2"; kill_wait=1 purge_bound=1; '
                f'record_budget={budget}; assert_mode() {{ ' + body + '; }; '
                f'main --assert packages "$3"\' _ "{PROBE}" "$(declare -f hang)" "$out" || rc=$?\necho "rc=$rc"\n')

    def test_watchdog_records_a_hung_step(self):
        stdout, report = self.run_probe(self.record("hang"))
        self.assert_hang_recorded(stdout, report, "the whole recording")
        self.assertIn("rc=124", stdout)

    def test_watchdog_keeps_the_step_failing(self):
        stdout, report = self.run_probe(self.record("false; echo NOT-REACHED"))
        self.assertIn("rc=1\n", stdout)
        self.assertNotIn("NOT-REACHED", stdout)
        self.assertEqual(report, "")

    def test_op_survives_a_fact_that_hangs_or_is_missing(self):
        stdout, report = self.run_probe('fact_limit=1\nfact limited inkwell-no-such-tool\nop 1 slow hang\n',
                                        fuser="exec sleep 8\n")
        self.assertIn("missing: inkwell-no-such-tool", stdout)
        self.assertIn("exit=124 cmd=slow\n", report)
        self.assertIn("journalctl-ran", report)
        self.assertIn("AFTER=dead", stdout)

    def test_op_keeps_the_status_of_a_command_that_ends(self):
        stdout, report = self.run_probe('ends() { echo said; return 3; }\nop 30 quick ends\n')
        self.assertIn("quick -> exit 3", stdout)
        self.assertEqual(report, "running: quick\nexit=3 cmd=quick\n  said\n")

    def test_watchdog_tripped_purge_fails_the_step(self):
        def judge(root):
            folder = root / "SB2P-M1"
            for name, body in row(INSTALL).items():
                (folder / name).write_text(body)
            got = subprocess.run([sys.executable, "-I", str(CHECKER), str(root), "SB2P-M1"],
                                 capture_output=True, text=True, check=False)
            self.assertEqual(got.returncode, 1, got.stdout)
            self.assertIn("hang.txt", got.stdout)
            self.assertIn("purge before SB2P-M1", got.stdout)

        stubs = {
            "sudo": '[ "$1" = -n ] && shift\ncase "$*" in *apt-get*) exec sleep 8 ;; esac\nexec env "$@"\n',
            "dpkg-query": "echo installed\n",
            "sysctl": "echo 1\n",
            "aa-status": "echo listing\n",
        }
        body = 'mkdir "$out/SB2P-M1"; start_row M1; echo row-goes-on'
        stdout, report = self.run_probe(self.record(body, budget=30), then=judge, **stubs)
        self.assertIn("row-goes-on", stdout)
        self.assertIn("rc=124", stdout)
        self.assertIn("exit=124 cmd=purge before SB2P-M1\n", report)

    def test_op_kills_a_hang_that_left_the_group_and_ignores_term(self):
        stdout, report = self.run_probe('op 1 stubborn stubborn\n')
        self.assertIn("exit=124 cmd=stubborn\n", report)
        self.assertIn("AFTER=dead", stdout)

    def test_op_abandons_a_sudo_that_hangs(self):
        # `timeout` cannot end it, as it cannot signal a hung sudo. As root there is no sudo: the tool itself hangs.
        stubs = {
            "timeout": 'shift 3\nexec "$@"\n',
            "fuser": "exec sleep 8\n",
            "sudo": '[ "$1" = -n ] && shift\ncase "$1" in fuser) exec sleep 8 ;; esac\nexec "$@"\n',
        }
        stdout, report = self.run_probe('fact_limit=1\nop 1 slow hang\n', **stubs)
        self.assertRegex(report, r"(sudo|fuser): no answer in 1 s")
        self.assertIn("ps: hung alive", report)  # the first ps needs no sudo
        self.assertIn("tail-ran", report)

    def test_op_returns_when_no_signal_reaches_the_hang(self):
        # `exec`: the process left behind holds none of the pipes of this test.
        hang = 'deaf() { exec bash -c \'echo $$ >"$HUNG"; exec sleep 6\'; }\n'
        stdout, report = self.run_probe(hang + 'kill() { :; }\nsignal() { :; }\nop 1 deaf deaf\n')
        self.assertIn("exit=124 cmd=deaf\n", report)
        self.assertIn("AFTER=alive", stdout)  # not waited for

    def test_op_reads_a_gone_process_without_ending_the_shell(self):
        # bash 5.2.21 (the runner): a failed `$(<file)` ends a `set -e` shell even inside an `if`; bash 5.3 goes on.
        stdout, _ = self.run_probe('if alive 999999999; then echo alive; fi\necho went-on\n')
        self.assertEqual(stdout, "went-on\n")
        body = re.search(r"(?ms)^alive\(\) \{\n.*?^\}", PROBE.read_text()).group()
        self.assertNotIn("$(<", re.sub(r"(?m)^\s*#.*$", "", body))

    def test_op_runs_the_stubs_whatever_the_bashrc_says(self):
        # With a socket on stdin and no SHLVL, `bash -c` reads ~/.bashrc, which may put the real `sudo` first.
        ours, theirs = socket.socketpair()
        with ours, theirs, tempfile.TemporaryDirectory() as home:
            pathlib.Path(home, ".bashrc").write_text("PATH=/usr/bin:/bin\n")
            stdout, _ = self.run_probe("command -v sudo\n", stdin=theirs, home=home)
        self.assertRegex(stdout, r"^/(?!usr/bin/|bin/).*/bin/sudo\n$")

    def test_every_op_is_bounded(self):
        script = PROBE.read_text()
        number = {name: int(value) for name, value in
                  re.findall(r"(?m)^(record_budget|fact_limit|purge_bound|kill_wait)=(\d+)$", script)}
        calls = re.findall(r'(?m)(?:^\s*|\{ |\()op (\S+) "', script)
        self.assertGreaterEqual(len(calls), 9)
        self.assertEqual([c for c in calls if not c.isdigit()], [])
        literal = calls + re.findall(r"(?m)^\s*bounded (\d+) ", script) + [number["purge_bound"]]
        self.assertEqual([c for c in literal if int(c) >= number["record_budget"]], [])
        code = re.sub(r"(?m)^\s*#.*$", "", script).replace("\\\n", " ")
        unbounded = [line.strip() for line in code.splitlines()
                     if re.search(r'sudo journalctl|apt_get purge|podman run|"\$binary" --check', line)
                     and re.search(r"(^\s*|\{ )(sudo|apt_get|env|sudo -n) |\$\(", line)
                     and not re.search(r"\b(bounded|op) ", line)]
        self.assertEqual(unbounded, [])
        limited = re.search(r"(?ms)^limited\(\) \{\n.*?^\}", code).group()
        self.assertEqual(re.findall(r"(?<![-\w.])timeout (?=-|\d)", code.replace(limited, "")), [])
        facts = re.search(r"(?ms)^hang_facts\(\) \{\n(.*?)^\}", code).group(1)
        runners = re.findall(r"(?m)^\s*fact (\S+) (\S+)", facts)
        self.assertEqual(runners[0], ("limited", "ps"))
        # The worst case: every fact and both sudo kills take their bound and the 3 s before they are abandoned.
        worst = (len(runners) + 2) * (number["fact_limit"] + 3) + number["kill_wait"]
        ci = (CHECKER.parent.parent / ".github/workflows/ci.yml").read_text()
        step = re.search(r"timeout-minutes: (\d+)\n\s+run: scripts/stock-window-probe\.sh", ci).group(1)
        self.assertLessEqual(number["record_budget"] + worst, int(step) * 60)


if __name__ == "__main__":
    unittest.main()
