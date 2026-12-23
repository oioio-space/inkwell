#!/usr/bin/env python3
"""Block FR1d: a witness may drop a frozen spec test's freeze guard, and nothing else.

Plan: docs/plans/2026-12-23-fr1d-freeze-guard.md. A spec test that needs code not written yet is frozen behind
`//go:build <lot>spec` (RDV1, P2PT3, WC1h, RDV2), so main still builds; the gate runs it with `-tags`, and the
implementation drops that first line and the blank line after it. Rule G-5's witness check (FR1) refused that change
as a frozen file modified. These tests run the real rehearsal (scripts/gate.py, working tree copy) on FR1's fixture
repository. Each test's docstring starts with the id of the rule it proves.
"""
import fnmatch
import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from gate_rehearse_test import FEATURE, GITHUB, GUARDS, Rehearsal, criterion  # noqa: E402

BODY = "package x\n\nfunc TestX(t *testing.T) {}\n"


def guarded(tag, body=BODY):
    return f"//go:build {tag}\n\n{body}"


def gate(*tags):
    """FR1's default gate plus one criterion per -tags form a gate writes (shell flag, `=`, a Python list item)."""
    forms = ("go test -tags {}", "go test -tags={}", '["go", "test", "-tags={}"]')
    extra = "".join(criterion(f"spec{i}", f"timeout 20 sh -c 'echo {forms[i % 3].format(t)!r}'")
                    for i, t in enumerate(tags))
    return FEATURE + GUARDS + extra + GITHUB


class FreezeGuard(Rehearsal):
    def rehearse_with(self, tags, frozen, witness):
        """Freezes gate(*tags) with the files of frozen, writes the witness's files over them, rehearses."""
        self.freeze(gate(*tags), extra=frozen)
        self.witness()
        for path, text in witness.items():
            (self.root / path).write_text(text)
        self.rehearse()

    def test_guard_dropped_is_admitted(self):
        """FR1d-1 a frozen *_test.go whose witness is its content without its first line `//go:build <guard>` and the
        blank line after it, where the guard is a lot's own tag passed by a criterion's -tags (each form), is no
        freeze-delta finding; several guards and comma lists are read."""
        for tags in (["tspec"], ["tspec", "tunit"], ["tspec,tunit"], ["tspec", "tunit", "tpin"]):
            with self.subTest(tags=tags):
                names = [t for item in tags for t in item.split(",")]
                frozen = {f"{n}_test.go": guarded(n) for n in names}
                self.rehearse_with(tags, frozen, {path: BODY for path in frozen})
                self.assert_no_finding(r"freeze-delta")
        self.assertEqual(self.gate.freeze_guard_tags("T", self.config()), {"tspec", "tunit", "tpin"})
        self.assertEqual(self.gate.freeze_guard_tags("T-1", {"criteria": [{"command": "go test -tags t1spec"}]}),
                         {"t1spec"})

    def test_anything_else_is_refused(self):
        """FR1d-2 every other change of a frozen file stays a freeze-delta finding: a body changed besides the guard, a
        guard no criterion passes, a tag of another lot or the bare lot id, a file that is not *_test.go, the guard
        line dropped without its blank line, a guard that is not the first line, the mode changed, a symlink to the
        content without the guard."""
        cases = {
            "body changed": (["tspec"], {"a_test.go": guarded("tspec")}, {"a_test.go": BODY + "// x\n"}),
            "guard not passed": (["tspec"], {"a_test.go": guarded("tother")}, {"a_test.go": BODY}),
            "another lot's tag": (["uspec"], {"a_test.go": guarded("uspec")}, {"a_test.go": BODY}),
            "the bare lot id": (["t"], {"a_test.go": guarded("t")}, {"a_test.go": BODY}),
            "not a test file": (["tspec"], {"a.go": guarded("tspec")}, {"a.go": BODY}),
            "blank line kept": (["tspec"], {"a_test.go": guarded("tspec")}, {"a_test.go": "\n" + BODY}),
            "not the first line": (["tspec"], {"a_test.go": "// c\n" + guarded("tspec")}, {"a_test.go": "// c\n" + BODY}),
            "mode changed": (["tspec"], {"a_test.go": guarded("tspec")}, {"a_test.go": BODY}),
            "a symlink": (["tspec"], {"a_test.go": guarded("tspec")}, {"body.txt": BODY}),
        }
        now = {"mode changed": r"100755 \w+", "a symlink": "missing"}
        for name, (tags, frozen, witness) in cases.items():
            with self.subTest(name):
                self.rehearse_with(tags, frozen, witness)
                if name == "mode changed":
                    (self.root / "a_test.go").chmod(0o755)
                    self.rehearse()
                if name == "a symlink":
                    (self.root / "a_test.go").unlink()
                    (self.root / "a_test.go").symlink_to("body.txt")
                    self.rehearse()
                path = next(iter(frozen))
                self.assert_finding(rf"^witness: freeze-delta failed \({path.replace('.', '[.]')}: "
                                    rf"{now.get(name, r'100644 \w+')} in the witness")


def load_tests(loader, tests, pattern):
    """FR1d's own tests only: the module imports FR1's harness, whose tests gate_rehearse_test.py runs."""
    names = [n for n in vars(FreezeGuard) if n.startswith("test_")]
    if loader.testNamePatterns:
        names = [n for n in names if any(fnmatch.fnmatchcase(f"FreezeGuard.{n}", p) for p in loader.testNamePatterns)]
    return unittest.TestSuite(FreezeGuard(n) for n in names)


if __name__ == "__main__":
    unittest.main()
