"""Tests of check 8 « ui-elements » of scripts/inventory.py (UX1-0a, rule H-6, EL-1's static half)."""
import importlib.util
import json
import pathlib
import subprocess
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("inventory_ux", HERE / "inventory.py")
inventory = importlib.util.module_from_spec(spec)
spec.loader.exec_module(inventory)

RUN = "shell.document/light/1280/chromium"
KNOWN = {"UX1", "FOC1"}


def record(el, **over):
    rec = {"surface": "shell", "element": el, "role": "status", "states": [RUN], "themes": ["light"],
           "keyboard": "none", "name": ["Seul"], "task": "pending UX1-A", "rules": ["9", "A-7"],
           "position": "pending UX1-1", "why": "pending UX1-1", "neighbours": "pending UX1-1",
           "compare": "pending UX1-1", "coherence": "pending UX1-1", "verdict": "pending UX1-1"}
    rec.update(over)
    return rec


def toml(records):
    out = []
    for el, rec in records.items():
        out.append(f'["{el}"]')
        out += [f"{k} = {json.dumps(v, ensure_ascii=False)}" for k, v in rec.items()]
        out.append("")
    return "\n".join(out)


def git(root, *args):
    return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "-C", str(root), *args],
                          check=True, capture_output=True, text=True).stdout


def commit(root, message):
    git(root, "add", "-A")
    git(root, "commit", "-q", "--allow-empty", "-m", message)


def finding(el="status.zoom", kind="target", v=28, **over):
    f = {"check": "H-8", "el": el, "kind": kind, "block": "UX1-1", "limit": 34, "runs": {RUN: v}}
    f.update(over)
    return f


class UiElementsTest(unittest.TestCase):
    def tree(self, records, sites=None, runtime=None):
        root = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
        (root / "docs/ux/elements").mkdir(parents=True)
        (root / "docs/ux/inventory").mkdir(parents=True)
        (root / "docs/design").mkdir(parents=True)
        (root / "docs/design/spec.md").write_text("| A-7 | Cibles |\n| K-3 | Voisins |\n")
        sites = sites if sites is not None else [{"file": "frontend/src/ui/shell/HeaderBar.svelte", "line": 44,
                                                  "tag": "span", "role": "status", "el": "header.status"}]
        (root / "docs/ux/elements/static.json").write_text(json.dumps({"sites": sites}))
        runtime = runtime if runtime is not None else {
            "header.status": {"role": "status", "names": ["Seul"], "runs": [RUN], "keyboard": "none"}}
        (root / "docs/ux/elements/runtime.json").write_text(json.dumps(runtime))
        (root / "docs/ux/elements/surfaces.toml").write_text(
            '[surface.shell]\nstates = ["shell.document"]\nfiles = ["frontend/src/ui/shell/"]\n')
        (root / "docs/ux/inventory/shell.toml").write_text(toml(records))
        git(root, "init", "-q", "-b", "main")
        commit(root, "base")
        return root

    def check(self, root):
        return inventory.check_ui_elements(root, KNOWN)

    def test_ux1_0a_h6_missing_or_stale_record_fails(self):
        self.assertEqual(self.check(self.tree({"header.status": record("header.status")})), [])
        self.assertIn("no record for header.status", " ".join(self.check(self.tree({}))))
        stale = self.check(self.tree({"header.status": record("header.status"), "header.gone": record("header.gone")}))
        self.assertIn("record header.gone has no element left", " ".join(stale))
        # An element seen only at run time needs its record too.
        runtime = {"header.status": {"role": "status", "names": ["Seul"], "runs": [RUN], "keyboard": "none"},
                   "header/end.app.share": {"role": "button", "names": ["Partager"], "runs": [RUN], "keyboard": "tab"}}
        self.assertIn("no record for header/end.app.share",
                      " ".join(self.check(self.tree({"header.status": record("header.status")}, runtime=runtime))))

    def test_ux1_0a_h6_empty_field_or_unknown_rule_fails(self):
        found = self.check(self.tree({"header.status": record("header.status", task="")}))
        self.assertIn("field « task » empty", " ".join(found))
        found = self.check(self.tree({"header.status": record("header.status", rules=["9", "Z-99", "55"])}))
        self.assertEqual(sum("unknown rule id" in f for f in found), 2, found)
        self.assertEqual(self.check(self.tree({"header.status": record("header.status", rules=["K-3", "54"])})), [])

    def test_ux1_0a_h6_pending_marker_needs_a_known_block(self):
        found = self.check(self.tree({"header.status": record("header.status", verdict="pending ZZ9")}))
        self.assertIn("« pending ZZ9 » names no block", " ".join(found))
        # A step of a listed block (UX1-A of UX1) is filed by its block.
        self.assertEqual(self.check(self.tree({"header.status": record("header.status", task="pending UX1-A")})), [])

    def test_ux1_0a_h6_machine_field_differs_fails(self):
        found = self.check(self.tree({"header.status": record("header.status", name=["Synchronisé"])}))
        self.assertIn("name = ['Synchronisé'] differs from the lists", " ".join(found))
        found = self.check(self.tree({"header.status": record("header.status", states=[])}))
        self.assertIn("states", " ".join(found))

    def test_ux1_0ar_a_step_of_a_known_block_is_filed(self):
        # The steps of a block's plan (UX1-1, UX1-A, UX1-0a) are filed by the block; nothing else is.
        for step in ("UX1-1", "UX1-A", "UX1-0a", "UX1-0c", "FOC1", "UX1"):
            self.assertTrue(inventory.filed(step, KNOWN), step)
        # Only the step patterns the plans use: -<number>[letter] and -<capital> (review item 12).
        for other in ("ZZ9-1", "UX12", "UX2-1", "FOC2", "UX1-foo", "UX1-12ab", "UX1-b"):
            self.assertFalse(inventory.filed(other, KNOWN), other)
        # Refinements still nest (HB1a → HB1), and a step of a refinement too.
        self.assertTrue(inventory.filed("HB1a-2", {"HB1"}))

    def write(self, root, name, value):
        (root / "docs/ux/elements" / name).write_text(json.dumps(value) if not isinstance(value, str) else value)

    def test_ux1_0a_review_findings_only_shrink_against_the_base(self):
        root = self.tree({"header.status": record("header.status")})
        self.write(root, "findings.json", [finding()])
        commit(root, "findings")
        self.assertEqual(inventory.check_ui_guards(root, KNOWN), [])
        # A new key, a worse value: findings; a new key filed by hand: none; a removed key or a better value: none.
        self.write(root, "findings.json", [finding(), finding(el="status.words")])
        self.assertIn("status.words", " ".join(inventory.check_ui_guards(root, KNOWN)))
        self.write(root, "findings.json", [finding(v=20)])
        self.assertIn("got worse", " ".join(inventory.check_ui_guards(root, KNOWN)))
        self.write(root, "findings.json", [finding(), finding(el="status.words", filed="2026-11-29 UX1-1 by hand")])
        self.assertEqual(inventory.check_ui_guards(root, KNOWN), [])
        self.write(root, "findings.json", [finding(el="status.words", filed="2026-11-29 ZZ9 elsewhere")])
        self.assertIn("status.words", " ".join(inventory.check_ui_guards(root, KNOWN)))
        self.write(root, "findings.json", [])
        self.assertEqual(inventory.check_ui_guards(root, KNOWN), [])
        # On main, the last commit is judged against its parent: a growth committed is still found.
        self.write(root, "findings.json", [finding(), finding(el="status.words")])
        commit(root, "grows")
        self.assertIn("status.words", " ".join(inventory.check_ui_guards(root, KNOWN)))
        # The kind is part of the key: the same element with another kind is a new finding.
        self.write(root, "findings.json", [finding(), finding(el="status.words"), finding(kind="other")])
        self.assertIn("'other'", " ".join(inventory.check_ui_guards(root, KNOWN)))

    def test_ux1_0b2_rebaseline_lets_values_change_once_for_one_content(self):
        # UX1-0b2 (the user's decision of 2026-12-01): a design change that moves every measure (the bundled fonts)
        # re-records findings.json once; docs/ux/elements/rebaselines.toml names that exact content (SHA-256), its
        # reason and decision; « got worse » is then not judged for that content; a new fact still needs `filed`.
        import hashlib
        root = self.tree({"header.status": record("header.status")})
        (root / "docs/decision.md").write_text("decided\n")
        self.write(root, "findings.json", [finding()])
        commit(root, "findings")
        self.write(root, "findings.json", [finding(v=20)])
        worse = (root / "docs/ux/elements/findings.json").read_bytes()
        self.assertIn("got worse", " ".join(inventory.check_ui_guards(root, KNOWN)))
        entry = lambda sha, decision="docs/decision.md": (
            f'[[rebaseline]]\nsha256 = "{sha}"\nreason = "the bundled fonts move every measure"\n'
            f'decision = "{decision}"\n')
        reb = root / "docs/ux/elements/rebaselines.toml"
        reb.write_text(entry(hashlib.sha256(worse).hexdigest()))
        self.assertEqual(inventory.check_ui_guards(root, KNOWN), [])
        # Another content (one byte more) is judged again.
        self.write(root, "findings.json", [finding(v=19)])
        self.assertIn("got worse", " ".join(inventory.check_ui_guards(root, KNOWN)))
        # A listed content still needs a new fact filed by hand.
        self.write(root, "findings.json", [finding(v=20), finding(el="status.words")])
        listed = (root / "docs/ux/elements/findings.json").read_bytes()
        reb.write_text(entry(hashlib.sha256(listed).hexdigest()))
        self.assertIn("status.words", " ".join(inventory.check_ui_guards(root, KNOWN)))
        # An entry without an existing decision document, or without a reason, is itself a finding.
        self.write(root, "findings.json", [finding(v=20)])
        reb.write_text(entry(hashlib.sha256(worse).hexdigest(), decision="docs/absent.md"))
        self.assertIn("rebaselines.toml", " ".join(inventory.check_ui_guards(root, KNOWN)))
        reb.write_text(f'[[rebaseline]]\nsha256 = "{hashlib.sha256(worse).hexdigest()}"\ndecision = "docs/decision.md"\n')
        self.assertIn("rebaselines.toml", " ".join(inventory.check_ui_guards(root, KNOWN)))

    def test_ux1_0a_review_excluded_and_not_visual_only_shrink(self):
        root = self.tree({"header.status": record("header.status")})
        base = '[surface.shell]\nstates = ["shell.document"]\nfiles = ["frontend/src/ui/shell/"]\n'
        self.write(root, "surfaces.toml", base + '[excluded]\n".cm-content" = "x"\n[not_visual]\n"a.b" = "y"\n')
        commit(root, "lists")
        # On main the last commit is judged against its parent: the lists' own commit is a growth, the next is not.
        self.assertIn("[excluded] .cm-content", " ".join(inventory.check_ui_guards(root, KNOWN)))
        commit(root, "after")
        self.assertEqual(inventory.check_ui_guards(root, KNOWN), [])
        self.write(root, "surfaces.toml", base + '[excluded]\n".cm-content" = "x"\n".new" = "z"\n[not_visual]\n"a.b" = "y"\n')
        self.assertIn("[excluded] .new", " ".join(inventory.check_ui_guards(root, KNOWN)))
        self.write(root, "surfaces.toml", base + '[excluded]\n[not_visual]\n"a.b" = "y"\n"c.d" = "w"\n')
        self.assertIn("[not_visual] c.d", " ".join(inventory.check_ui_guards(root, KNOWN)))
        self.write(root, "surfaces.toml", base + "[excluded]\n[not_visual]\n")
        self.assertEqual(inventory.check_ui_guards(root, KNOWN), [])

    def test_ux1_0a_review_no_merge_base_fails_closed(self):
        root = self.tree({"header.status": record("header.status")})
        git(root, "branch", "-m", "main", "other")
        self.assertIn("no merge-base", " ".join(inventory.check_ui_guards(root, KNOWN)))

    def test_ux1_0a_review_runtime_set_is_per_surface(self):
        other = "other.state/light/1280/chromium"
        runtime = {"header.status": {"role": "status", "names": ["Seul"], "runs": [RUN], "keyboard": "none"},
                   "other.only": {"role": "button", "names": ["x"], "runs": [other], "keyboard": "tab"}}
        self.assertEqual(self.check(self.tree({"header.status": record("header.status")}, runtime=runtime)), [])


if __name__ == "__main__":
    unittest.main()
