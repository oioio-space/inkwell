"""scripts/claude_md_moves.py: every unit a CLAUDE.md trim removes is accounted for (block CMD1, tests CM-1 … CM-8)."""
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parent / "claude_md_moves.py"

BASE = """# Title

Intro paragraph that says
something over two lines.

- first rule, with a clause
  continued here;
  - a nested child of the first rule
- second rule

| Task | Who |
|------|-----|
| review | Opus |

```bash
mise run test
```
"""


HEADER = "| id | excerpt | target | anchor |\n|----|----|----|----|\n"


def git(root, *args):
    return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", *args], cwd=root, check=True,
                          capture_output=True, text=True).stdout.strip()


class Moves(unittest.TestCase):
    def setUp(self):
        self.root = pathlib.Path(tempfile.mkdtemp(prefix="claude-md-moves-"))
        self.addCleanup(shutil.rmtree, self.root)
        git(self.root, "init", "-q", "-b", "main")
        (self.root / "CLAUDE.md").write_text(BASE)
        (self.root / "docs").mkdir()
        (self.root / "docs/rules.md").write_text("# Rules\n\nThe second rule lives here now, word for word.\n")
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "-m", "base")
        self.base = git(self.root, "rev-parse", "HEAD")
        self.table = self.root / "MOVES.md"
        self.table.write_text(HEADER)

    def run_moves(self, *extra):
        return subprocess.run([sys.executable, "-I", str(SCRIPT), "--base", self.base, "--table", str(self.table),
                               *extra], cwd=self.root, capture_output=True, text=True)

    def removed(self):
        """The ids and excerpts the script lists as removed (--list)."""
        out = self.run_moves("--list")
        self.assertEqual(out.returncode, 0, out.stderr)
        return dict(line.split(" ", 1) for line in out.stdout.splitlines() if line)

    def edit(self, old, new):
        p = self.root / "CLAUDE.md"
        text = p.read_text()
        self.assertIn(old, text)
        p.write_text(text.replace(old, new))

    def row(self, uid, target, anchor):
        with self.table.open("a") as f:
            f.write(f"| {uid} | excerpt | {target} | {anchor} |\n")

    def test_cm1_unchanged_file_passes_with_an_empty_table(self):
        """CM-1 an unchanged file lists no removed unit and passes with an empty table."""
        self.assertEqual(self.removed(), {})
        out = self.run_moves()
        self.assertEqual(out.returncode, 0, out.stderr)

    def test_cm2_removed_item_without_a_row_fails(self):
        """CM-2 a removed list item without a row fails and prints its id and excerpt."""
        self.edit("- second rule\n", "")
        ids = self.removed()
        self.assertEqual(len(ids), 1, ids)
        out = self.run_moves()
        self.assertEqual(out.returncode, 1)
        uid = next(iter(ids))
        self.assertIn(uid, out.stderr)
        self.assertIn("second rule", out.stderr)

    def test_cm3_target_line_must_exist(self):
        """CM-3 a row whose target is path:line passes when the line exists, and fails on a missing file or a line past
        the end."""
        self.edit("- second rule\n", "")
        uid = next(iter(self.removed()))
        self.row(uid, "docs/rules.md:3", "second rule lives here")
        out = self.run_moves()
        self.assertEqual(out.returncode, 0, out.stderr)
        # Outside the repository, or the table itself (whose own row holds the anchor), is no home for a rule.
        outside = self.root.parent / f"{self.root.name}-outside.md"
        outside.write_text("second rule lives here\n")
        self.addCleanup(outside.unlink)
        self.table = self.root / "docs/MOVES.md"
        for target, line in ((f"../{outside.name}", 1), ("docs/MOVES.md", 3)):
            with self.subTest(target=target):
                self.table.write_text(HEADER)
                self.row(uid, f"{target}:{line}", "second rule lives here")
                out = self.run_moves()
                self.assertEqual(out.returncode, 1, out.stdout)
                self.assertIn("outside the repository or is the table itself", out.stderr)
        for target in ("docs/missing.md:3", "docs/rules.md:99"):
            with self.subTest(target=target):
                self.table.write_text(HEADER)
                self.row(uid, target, "second rule lives here")
                out = self.run_moves()
                self.assertEqual(out.returncode, 1, out.stdout)
                self.assertIn(target.split(":")[0], out.stderr)

    def test_cm4_stale_row_fails(self):
        """CM-4 a stale row (an id that matches no removed unit) fails, and so do a second row for one id and a row
        that is not « | id | excerpt | target | anchor | »."""
        self.row("0123abcd", "docs/rules.md:3", "second rule lives here")
        out = self.run_moves()
        self.assertEqual(out.returncode, 1)
        self.assertIn("0123abcd", out.stderr)
        self.edit("- second rule\n", "")
        uid = next(iter(self.removed()))
        for extra, message in ((f"| {uid} | x | docs/rules.md:3 | second rule lives here |\n", "a second row"),
                               (f"|{uid}|x|docs/rules.md:3|second rule lives here|\n", "table line"),
                               (f"  | {uid} | x | docs/rules.md:3 | second rule lives here |\n", "table line")):
            with self.subTest(message=message):
                self.table.write_text(HEADER)
                self.row(uid, "docs/rules.md:3", "second rule lives here")
                with self.table.open("a") as f:
                    f.write(extra)
                out = self.run_moves()
                self.assertEqual(out.returncode, 1, out.stdout)
                self.assertIn(message, out.stderr)

    def test_cm5_units_and_rewrapping(self):
        """CM-5 units are paragraphs, list items with their children and continuation lines, table rows (not the
        separator) and fenced blocks; rewrapping a unit (whitespace only) does not remove it."""
        self.edit("Intro paragraph that says\nsomething over two lines.", "Intro paragraph that says something\nover two lines.")
        self.edit("- first rule, with a clause\n  continued here;", "- first rule, with a clause continued\n  here;")
        self.assertEqual(self.removed(), {})
        # Dropping the nested child changes the first rule's unit: the child belongs to it.
        self.edit("  - a nested child of the first rule\n", "")
        self.assertEqual([e.split(" ", 1)[0] for e in self.removed().values()], ["-"])
        self.edit("| review | Opus |\n", "")
        self.edit("```bash\nmise run test\n```\n", "")
        kinds = sorted(e.split(" ", 1)[0] for e in self.removed().values())
        self.assertEqual(kinds, ["-", "```bash", "|"])

    def test_cm5_text_headings_fences_and_nesting(self):
        """CM-5 a line starting `#123` is text, not a heading; a fence or a table nested in a list item stays in that
        item; a four-backtick fence closes only on four backticks."""
        sys.path.insert(0, str(SCRIPT.parent))
        import claude_md_moves as cmm
        self.assertEqual(cmm.units("A paragraph mentions issue\n#123 which matters.\n"),
                         ["A paragraph mentions issue #123 which matters."])
        self.assertEqual(len(cmm.units("- item\n  ```\n  code\n  ```\n  tail of item\n  | a | b |\n")), 1)
        self.assertEqual(cmm.units("````md\n```\ninner\n```\n````\n"), ["````md ``` inner ``` ````"])
        self.assertEqual(cmm.units("- parent\n  - child\n"), ["- parent - child"])
        # Two distinct removed units with one id are reported, never merged.
        real = cmm.uid
        cmm.uid = lambda u: "deadbeef"
        try:
            _, bad = cmm.removed("one unit\n\nanother unit\n", "")
        finally:
            cmm.uid = real
        self.assertTrue(any("collide" in b for b in bad), bad)
        # A table's separator row is no unit: changing its alignment removes nothing.
        self.edit("|------|-----|", "|:-----|----:|")
        self.assertEqual(self.removed(), {})

    def test_cm6_retired_needs_reason_and_date_and_ids_are_lower_hex(self):
        """CM-6 retired: needs a reason and a date, its anchor column empty; an id that is not 8 lowercase hex digits
        fails."""
        self.edit("- second rule\n", "")
        uid = next(iter(self.removed()))
        for target, ok in (("retired: covered by a hook, 2026-12-20", True), ("retired: covered by a hook", False),
                           ("retired: 2026-12-20", False)):
            with self.subTest(target=target):
                self.table.write_text(HEADER)
                self.row(uid, target, "")
                self.assertEqual(self.run_moves().returncode, 0 if ok else 1, target)
        for target in ("retired: ,, 2026-12-20", "retired: covered by a hook, 2026-99-99",
                       "retired: covered by a hook, 20261220"):
            with self.subTest(target=target):
                self.table.write_text(HEADER)
                self.row(uid, target, "")
                self.assertEqual(self.run_moves().returncode, 1, target)
        self.table.write_text(HEADER)
        self.row(uid.upper(), "docs/rules.md:3", "second rule lives here")
        out = self.run_moves()
        self.assertEqual(out.returncode, 1)
        self.assertIn("8 lowercase hex", out.stderr)

    def test_cm7_anchor_must_sit_at_the_target(self):
        """CM-7 an anchor missing from the target's line (±2) fails, and so does an anchor of fewer than four words."""
        self.edit("- second rule\n", "")
        uid = next(iter(self.removed()))
        for anchor, ok in (("second rule lives here", True), ("rule lives", False), ("nowhere in that file at all", False)):
            with self.subTest(anchor=anchor):
                self.table.write_text(HEADER)
                self.row(uid, "docs/rules.md:1", anchor)
                self.assertEqual(self.run_moves().returncode, 0 if ok else 1, anchor)

    def test_cm8_a_short_unit_inside_a_longer_one_is_still_removed(self):
        """CM-8 a removed short unit whose text still sits inside a longer kept unit is listed as removed."""
        self.edit("- second rule\n", "")
        self.edit("Intro paragraph that says", "Intro paragraph - second rule that says")
        excerpts = self.removed().values()
        self.assertTrue(any("second rule" in e for e in excerpts), excerpts)


if __name__ == "__main__":
    unittest.main()
