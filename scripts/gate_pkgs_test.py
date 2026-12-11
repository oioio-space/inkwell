#!/usr/bin/env python3
"""Block CA1b: scripts/gate_pkgs.py derives the Go packages a suite criterion must test from the diff.

NC1's fix was in internal/transport/p2p while internal/transport's architecture test, which parses the p2p sources,
failed only on the push CI. A fixture module (two modules, like inkwell and protocol) proves each selection rule;
replay tests run the real repository's NC1 and PU1d commits and skip where those commits are absent.
"""
import contextlib
import importlib.util
import io
import os
import pathlib
import shutil
import subprocess
import tempfile
import unittest
import unittest.mock

SCRIPTS = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("gate_pkgs_under_test", SCRIPTS / "gate_pkgs.py")
gp = importlib.util.module_from_spec(spec)
spec.loader.exec_module(gp)

FILES = {
    "go.mod": "module example.com/fx\n\ngo 1.21\n\nrequire example.com/nest v0.0.0\n\nreplace example.com/nest => ./nest\n",
    "a/a.go": "package a\n\nfunc A() int { return 1 }\n",
    "a/testdata/data.txt": "one\n",
    "b/b.go": 'package b\n\nimport "example.com/fx/a"\n\nfunc B() int { return a.A() }\n',
    "c/c.go": "package c\n",
    "c/c_test.go": 'package c_test\n\nimport (\n\t"testing"\n\n\t"example.com/fx/b"\n)\n\n'
                   "func TestC(t *testing.T) { _ = b.B() }\n",
    "g/g.go": "package g\n",
    "g/g_test.go": 'package g\n\nimport (\n\t"go/parser"\n\t"testing"\n)\n\nfunc TestG(t *testing.T) { _ = parser.AllErrors }\n',
    "e/e.go": 'package e\n\nimport _ "embed"\n\n//go:embed msg.txt\nvar Msg string\n',
    "e/msg.txt": "hi\n",
    "d/d.go": "package d\n",
    "d/d_test.go": 'package d\n\nimport (\n\t"os"\n\t"testing"\n)\n\n'
                   'func TestD(t *testing.T) {\n\tif _, err := os.ReadFile("../docs/x.txt"); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n',
    "docs/x.txt": "doc\n",
    "docs/y.txt": "other\n",
    "r/r.go": 'package r\n\nimport "example.com/nest/n"\n\nfunc R() int { return n.N() }\n',
    "nest/go.mod": "module example.com/nest\n\ngo 1.21\n",
    "nest/n/n.go": "package n\n\nfunc N() int { return 1 }\n",
    "nest/m/m.go": "package m\n",
}
PACKAGES = 9  # a b c d e g r of the root module, n and m of the nested one


def git(root, *args):
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", *args], cwd=root, check=True,
                   capture_output=True)


class Fixture(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = pathlib.Path(tempfile.mkdtemp(prefix="gate-pkgs-"))
        cls.root = cls.tmp / "repo"
        for name, text in FILES.items():
            path = cls.root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text)
        git(cls.root, "init", "-q", "-b", "main")
        git(cls.root, "add", "-A")
        git(cls.root, "commit", "-q", "-m", "base")
        git(cls.root, "checkout", "-q", "-b", "work")

    @classmethod
    def tearDownClass(cls):
        shutil.rmtree(cls.tmp)

    def setUp(self):
        env = {"GOFLAGS": "-mod=mod", "GOWORK": "off", "GOTOOLCHAIN": "local", "GOPROXY": "off"}
        patcher = unittest.mock.patch.dict(os.environ, env)
        patcher.start()
        self.addCleanup(patcher.stop)
        self.cache = self.tmp / "testlog"
        self.addCleanup(self.reset)

    def reset(self):
        git(self.root, "reset", "-q", "--hard", "main")
        git(self.root, "clean", "-fdq")
        shutil.rmtree(self.cache, ignore_errors=True)

    def write(self, name, text):
        (self.root / name).write_text(text)

    def sel(self, base="main", **kw):
        err = io.StringIO()
        pairs = gp.select(self.root, base, self.cache, say=lambda m: err.write(m + "\n"), **kw)
        self.err = err.getvalue()
        return [f"{m}:{p}" for m, p in pairs]

    def fake_logs(self, **logs):
        """A testlog for every package (empty unless named by its directory name), as --record-testlogs leaves them."""
        graph = gp.Graph(self.root)
        self.cache.mkdir(exist_ok=True)
        for pkg, directory in graph.dir_of.items():
            gp.testlog_path(self.cache, graph, pkg).write_text(logs.get(directory.name, "# test log\n"))


class SelectionTests(Fixture):
    def test_reverse_closure_follows_imports_and_test_imports(self):
        self.write("a/a.go", "package a\n\nfunc A() int { return 2 }\n")
        # b imports a; c's external test imports b; g is a guard.
        self.assertEqual(self.sel(), [".:./a", ".:./b", ".:./c", ".:./g"])

    def test_leaf_change_selects_only_itself_and_the_guards(self):
        self.write("d/d.go", "package d\n\nvar X = 1\n")
        self.assertEqual(self.sel(), [".:./d", ".:./g"])

    def test_guard_derived_from_test_imports(self):
        graph = gp.Graph(self.root)
        self.assertEqual({graph.pattern(p) for p in graph.guards}, {"./g"})

    def test_guard_found_in_a_test_file_build_tags_exclude(self):
        (self.root / "c/tagged_test.go").write_text('//go:build never\n\npackage c\n\nimport "go/ast"\n\nvar _ = ast.Bad\n')
        graph = gp.Graph(self.root)
        self.assertEqual({graph.pattern(p) for p in graph.guards}, {"./c", "./g"})

    def test_deleted_go_file_selects_its_package(self):
        self.fake_logs()  # every testlog present and empty: only ownership can select d
        (self.root / "d/d_test.go").unlink()
        self.assertEqual(self.sel(), [".:./d", ".:./g"])

    def test_no_go_change_does_not_pull_guards(self):
        self.write("e/msg.txt", "changed\n")
        self.assertEqual(self.sel(), [".:./e"])

    def test_testdata_selects_its_package_and_importers(self):
        self.write("a/testdata/data.txt", "two\n")
        self.assertEqual(self.sel(), [".:./a", ".:./b", ".:./c"])

    def test_nested_module_change_selects_importers_in_the_root_module(self):
        self.write("nest/n/n.go", "package n\n\nfunc N() int { return 2 }\n")
        self.assertEqual(self.sel(), [".:./g", ".:./r", "nest:./n"])

    def test_nested_module_untouched_package_is_not_selected(self):
        self.write("nest/m/m.go", "package m\n\nvar X = 1\n")
        self.assertEqual(self.sel(), [".:./g", "nest:./m"])

    def test_untracked_and_staged_files_count(self):
        self.write("a/new.go", "package a\n")
        self.write("d/d.go", "package d\n\nvar X = 2\n")
        git(self.root, "add", "d/d.go")
        self.assertEqual(self.sel(), [".:./a", ".:./b", ".:./c", ".:./d", ".:./g"])

    def test_committed_changes_since_base_count(self):
        self.write("d/d.go", "package d\n\nvar X = 3\n")
        git(self.root, "commit", "-q", "-am", "d")
        self.assertEqual(self.sel(), [".:./d", ".:./g"])
        self.assertEqual(self.sel(head="HEAD"), [".:./d", ".:./g"])

    def test_go_mod_change_selects_every_package(self):
        self.write("go.mod", FILES["go.mod"] + "\n// touched\n")
        self.assertEqual(len(self.sel()), PACKAGES)

    def test_output_sorted_and_bare_module_format(self):
        self.write("nest/n/n.go", "package n\n\nfunc N() int { return 3 }\n")
        out = self.sel()
        self.assertEqual(out, sorted(out))
        shown = io.StringIO()
        with contextlib.redirect_stdout(shown):
            gp.main(["--root", str(self.root), "--module", "nest", "--cache", str(self.cache)])
        self.assertEqual(shown.getvalue(), "./n\n")


class TestlogTests(Fixture):
    def test_missing_testlog_selects_every_package_and_says_so(self):
        self.write("docs/x.txt", "changed\n")
        self.assertEqual(len(self.sel()), PACKAGES)
        self.assertIn("no testlog", self.err)

    def test_testlog_names_the_reader_of_a_changed_file(self):
        self.fake_logs(d="# test log\nopen ../docs/x.txt\n")
        self.write("docs/x.txt", "changed\n")
        self.assertEqual(self.sel(), [".:./d"])  # no guard: no .go file changed
        self.assertEqual(self.err, "")

    def test_a_file_no_testlog_names_selects_nothing(self):
        self.fake_logs(d="# test log\nopen ../docs/x.txt\n")
        self.write("docs/y.txt", "changed\n")
        self.assertEqual(self.sel(), [])

    def test_directory_open_selects_files_under_it_but_stat_does_not(self):
        self.fake_logs(d="# test log\nopen ../docs\n", e="# test log\nstat ../docs\n")
        self.write("docs/y.txt", "changed\n")
        self.assertEqual(self.sel(), [".:./d"])

    def test_chdir_changes_what_relative_paths_mean(self):
        self.fake_logs(e=f"# test log\nchdir {self.root}/docs\nopen y.txt\n")
        self.write("docs/y.txt", "changed\n")
        self.assertEqual(self.sel(), [".:./e"])

    def test_importers_of_a_selected_reader_follow(self):
        self.fake_logs(a="# test log\nopen testdata/../../docs/y.txt\n")
        self.write("docs/y.txt", "changed\n")
        self.assertEqual(self.sel(), [".:./a", ".:./b", ".:./c"])

    def test_a_path_that_is_not_utf8_does_not_stop_the_selection(self):
        self.fake_logs()
        graph = gp.Graph(self.root)
        pkg = next(p for p, d in graph.dir_of.items() if d.name == "d")
        gp.testlog_path(self.cache, graph, pkg).write_bytes(b"# test log\nopen /tmp/caf\xe9\nopen ../docs/x.txt\n")
        self.write("docs/x.txt", "changed\n")
        self.assertEqual(self.sel(), [".:./d"])

    def test_compaction_keeps_each_repository_read_once_and_the_same_selection(self):
        graph = gp.Graph(self.root)
        pkg = next(p for p, d in graph.dir_of.items() if d.name == "d")
        log = self.tmp / "raw.log"
        log.write_bytes(b"# test log\nopen ../docs/x.txt\nopen ../docs/x.txt\nstat ../docs/y.txt\nopen /tmp/x\xe9\n"
                        + f"chdir {self.root}/docs\nopen x.txt\n".encode())
        before = gp.log_reads(log, graph.dir_of[pkg])
        gp.compact(log, graph.dir_of[pkg], self.root)
        self.assertEqual(log.read_text().splitlines(),
                         ["# test log (compacted)", f"open {self.root}/docs/x.txt", f"stat {self.root}/docs/y.txt"])
        after = gp.log_reads(log, pathlib.Path("/elsewhere"))  # absolute paths: the start no longer matters
        inside = lambda ps: {p for p in ps if self.root in p.parents}
        self.assertEqual((inside(after[0]), inside(after[1])), (inside(before[0]), inside(before[1])))

    def test_owners_only_lists_the_packages_whose_files_changed(self):
        self.write("a/a.go", "package a\n\nfunc A() int { return 2 }\n")
        self.write("docs/y.txt", "changed\n")  # an orphan, and no testlog: ignored, nothing is closed over
        self.assertEqual(self.sel(owners_only=True), [".:./a"])
        self.assertEqual(self.err, "")

    def test_importers_of_a_guard_are_not_pulled_in(self):
        # A guard is run for what its own tests parse; a package importing it is not affected by the change.
        (self.root / "h").mkdir()
        self.write("h/h.go", 'package h\n\nimport _ "example.com/fx/g"\n')
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "-m", "h imports the guard")
        self.fake_logs()
        self.write("d/d.go", "package d\n\nvar X = 1\n")
        self.write("docs/y.txt", "changed\n")  # read by no test: an orphan with every testlog present
        self.assertEqual(self.sel(base="HEAD"), [".:./d", ".:./g"])

    def test_recorded_testlog_has_the_format_the_selection_reads(self):
        with contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(gp.record_testlogs(self.root, self.cache, {"d"}), 0)
        graph = gp.Graph(self.root)
        pkg = next(p for p, d in graph.dir_of.items() if d.name == "d")
        files, _ = gp.log_reads(gp.testlog_path(self.cache, graph, pkg), graph.dir_of[pkg])
        self.assertIn(self.root / "docs/x.txt", files)


class ReplayTests(unittest.TestCase):
    """The real repository's history: the miss that motivated the tool, and the nested module."""
    REPO = SCRIPTS.parent

    @classmethod
    def setUpClass(cls):
        cls.tmp = pathlib.Path(tempfile.mkdtemp(prefix="gate-pkgs-replay-"))
        cls.graph = gp.Graph(cls.REPO)
        cls.cache = cls.tmp / "testlog"
        cls.cache.mkdir()
        for pkg in cls.graph.dir_of:  # a log per package, so the non-Go files of a commit do not select everything
            gp.testlog_path(cls.cache, cls.graph, pkg).write_text("# test log\n")

    @classmethod
    def tearDownClass(cls):
        shutil.rmtree(cls.tmp)

    def commit(self, grep):
        done = subprocess.run(["git", "log", "-1", "--format=%H", "-E", "--grep", grep], cwd=self.REPO,
                              capture_output=True, text=True)
        sha = done.stdout.strip()
        if not sha:
            self.skipTest(f"no commit matches {grep!r} in this clone")
        return sha

    def replay(self, sha):
        # The cost bound is structural, not wall-clock (a timing assert failed under the push CI's load, 2.008 s):
        # one `go list -deps -test -json` per module, about 0.9 s on the repository at rest (gates/CA1b/SIMPLIFY.md).
        calls = []
        real = gp.go_list
        with unittest.mock.patch.object(gp, "go_list", lambda root, m: calls.append(m) or real(root, m)):
            pairs = gp.select(self.REPO, sha + "~1", self.cache, head=sha)
        self.assertEqual(sorted(calls), gp.modules(self.REPO))
        return [f"{m}:{p}" for m, p in pairs]

    def test_nc1_fix_selects_internal_transport(self):
        out = self.replay(self.commit(r"^fix\(NC1\): a figure step"))
        self.assertIn(".:./internal/transport", out)
        self.assertIn(".:./internal/transport/p2p", out)

    def test_pu1d_fix_selects_protocol_packages(self):
        out = self.replay(self.commit(r"^fix\(PU1d\): the §16"))
        self.assertIn("protocol:.", out)
        self.assertTrue(any(line.startswith("protocol:./") for line in out))

    def test_guard_packages_of_the_repository(self):
        found = {self.graph.module_of[p] + ":" + self.graph.pattern(p) for p in self.graph.guards}
        self.assertEqual(found, {".:./cmd/inkwell", ".:./internal/app", ".:./internal/sidecar",
                                 ".:./internal/transport", ".:./internal/transport/p2p", "protocol:."})


if __name__ == "__main__":
    unittest.main()
