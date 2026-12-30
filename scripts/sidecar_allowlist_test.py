"""scripts/sidecar-allowlist.py: the two committed tables are what it gives from the reviewed list, and a name an
architecture lacks has a reviewed row (plan docs/plans/2026-12-30-sb2b-sandbox-rest.md, (e), rule SB2B-6).
"""

import importlib.util
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent
SCRIPT = ROOT / "scripts/sidecar-allowlist.py"
TABLES = ["syscalls-linux.txt", "syscalls_amd64_linux.go", "syscalls_arm64_linux.go"]

spec = importlib.util.spec_from_file_location("sidecar_allowlist", SCRIPT)
generator = importlib.util.module_from_spec(spec)
spec.loader.exec_module(generator)


def verify(root):
    """`--verify` on the tables under `root`."""
    return subprocess.run(
        [sys.executable, "-I", str(SCRIPT), "--verify"], cwd=root, capture_output=True, text=True, check=False
    )


def contents(folder):
    return {name: (folder / name).read_bytes() for name in TABLES}


class VerifyTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = pathlib.Path(tmp.name)
        self.folder = self.root / "internal/sidecar"
        self.folder.mkdir(parents=True)
        for name in TABLES:
            shutil.copy(ROOT / "internal/sidecar" / name, self.folder / name)

    def assert_refused(self, reason):
        before = contents(self.folder)
        got = verify(self.root)
        self.assertEqual(got.returncode, 1, got.stdout + got.stderr)
        self.assertRegex(got.stderr, reason)
        self.assertEqual(contents(self.folder), before)  # --verify writes nothing

    def edit(self, name, old, new):
        path = self.folder / name
        text = path.read_text()
        self.assertEqual(text.count(old), 1, f"{old!r} in {name}")
        path.write_text(text.replace(old, new))

    def test_committed_tables_match(self):
        before = contents(self.folder)
        got = verify(self.root)
        self.assertEqual(got.returncode, 0, got.stdout + got.stderr)
        self.assertEqual(contents(self.folder), before)

    def test_refuses_edited_table(self):
        for arch in ("amd64", "arm64"):
            name = f"syscalls_{arch}_linux.go"
            original = (self.folder / name).read_bytes()
            with self.subTest(arch=arch):
                self.edit(name, " // read\n", " // read, edited\n")
                self.assert_refused(name)
                (self.folder / name).write_bytes(original)
        # The list itself: a blocked name added to it, a runtime addition removed from it.
        self.edit("syscalls-linux.txt", "\nstat\n", "\nsocket\nstat\n")
        self.assert_refused("syscalls-linux.txt")
        self.edit("syscalls-linux.txt", "\nsocket\nstat\n", "\nstat\n")
        self.edit("syscalls-linux.txt", "\nfutex\n", "\n")
        self.assert_refused("syscalls-linux.txt")

    def test_refuses_tables_behind_the_list(self):
        # Only the list changes: a generator that copies the committed tables would pass every other test.
        self.edit("syscalls-linux.txt", "\nstatx\n", "\nstatx\nsync\n")
        self.assert_refused("gives: syscalls_amd64_linux.go, syscalls_arm64_linux.go")

    def test_refuses_other_line_ends(self):
        path = self.folder / "syscalls_amd64_linux.go"
        path.write_bytes(path.read_bytes().replace(b"\n", b"\r\n"))
        self.assert_refused("gives: syscalls_amd64_linux.go")

    def test_refuses_name_without_row(self):
        self.edit("syscalls-linux.txt", "\ndup3\n", "\ndup2\ndup3\n")
        self.assert_refused("arm64 lacks dup2 and no reviewed row")

    def test_pending_row_is_printed(self):
        got = verify(self.root)
        self.assertIn("pending: arm64 poll -> ppoll (block SB2a2)", got.stderr)


class RowsTest(unittest.TestCase):
    """The rules of the reviewed rows, on altered rows: the script's own are fixed."""

    ALLOWED = {"open", "openat", "read"}
    NUMBERS = {"amd64": {"open": "2", "openat": "257", "read": "0"}, "arm64": {"openat": "56", "read": "63"}}

    def check(self, rows):
        generator.check_rows(self.ALLOWED, self.NUMBERS, rows)

    def test_refuses_row_for_a_present_name(self):
        self.check({"arm64": {"open": "openat"}})  # the control: these rows are accepted
        with self.assertRaisesRegex(SystemExit, "arm64 has read: its row is wrong"):
            self.check({"arm64": {"open": "openat", "read": None}})

    def test_refuses_target_outside_the_list(self):
        with self.assertRaisesRegex(SystemExit, "arm64 open -> openat2: the target is not in the reviewed list"):
            self.check({"arm64": {"open": "openat2"}})


if __name__ == "__main__":
    unittest.main()
