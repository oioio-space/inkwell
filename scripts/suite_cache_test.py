import json
import os
import pathlib
import tempfile
import time
import unittest
from unittest import mock
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import suite_cache


class SuiteCacheTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.cache = pathlib.Path(self.tmp.name)
        self.env = mock.patch.dict(os.environ, {"INKWELL_SUITE_CACHE_DIR": str(self.cache)})
        self.env.start()
        self.addCleanup(self.env.stop)
        self.addCleanup(self.tmp.cleanup)

    def test_failure_is_never_stored(self):
        with mock.patch.object(suite_cache, "key", return_value="a" * 64), \
             mock.patch.object(suite_cache.subprocess, "run", return_value=mock.Mock(returncode=7)):
            self.assertEqual(suite_cache.main(["run", "x", "--", "false"]), 7)
        self.assertFalse((self.cache / ("a" * 64 + ".json")).exists())

    def test_bypass_neither_reads_nor_stores(self):
        with mock.patch.dict(os.environ, {"INKWELL_TEST_NO_CACHE": "1"}), \
             mock.patch.object(suite_cache, "key", side_effect=AssertionError("key read")), \
             mock.patch.object(suite_cache, "get", side_effect=AssertionError("cache read")), \
             mock.patch.object(suite_cache.subprocess, "run", return_value=mock.Mock(returncode=0)):
            self.assertEqual(suite_cache.main(["run", "x", "--", "true"]), 0)
        self.assertEqual(list(self.cache.iterdir()), [])

    def test_expired_verdict_is_a_miss(self):
        k = "b" * 64
        suite_cache.put(k, "x")
        path = self.cache / f"{k}.json"
        entry = json.loads(path.read_text()); entry["stored"] = time.time() - 8 * 86400
        path.write_text(json.dumps(entry))
        self.assertFalse(suite_cache.get(k))

    def test_generated_temp_folders_are_not_inputs(self):
        self.assertFalse([f for f in suite_cache.declared_inputs() if "/.bindings-tmp-" in f or "/node_modules/" in f])

    def test_corpus_paths_skip_comments_and_blanks(self):
        self.assertEqual(suite_cache.corpus_paths("# c\n\ndocs/a.md\n  docs/b.md \n"), ["docs/a.md", "docs/b.md"])

    def test_files_read_outside_frontend_are_inputs(self):
        inputs = set(suite_cache.declared_inputs())
        self.assertIn("protocol/vectors/hybrid.json", inputs)
        self.assertIn("protocol/fingerprint/wordlist/en.txt", inputs)
        self.assertIn("internal/bridge/testdata/envelopes.json", inputs)
        self.assertIn("internal/project/testdata/suffix.json", inputs)
        self.assertIn("docs/README.md", inputs)  # listed in the highlight corpus
        self.assertNotIn("docs/plans/2026-12-07-orc1-orca-method.md", inputs)

    def test_key_changes_with_pending_list_of_a_base(self):
        with mock.patch.object(suite_cache, "input_hashes", return_value={}), \
             mock.patch.object(suite_cache, "version", return_value="v"):
            with mock.patch.object(suite_cache, "base_state", return_value={"bases": ["1"]}):
                a = suite_cache.key(["c"])
            with mock.patch.object(suite_cache, "base_state", return_value={"bases": ["2"]}):
                b = suite_cache.key(["c"])
        self.assertNotEqual(a, b)

    def test_key_changes_with_each_part(self):
        with mock.patch.object(suite_cache, "input_hashes", return_value={"a": "1"}), \
             mock.patch.object(suite_cache, "version", side_effect=["node1", "pnpm1"]):
            base = suite_cache.key(["cmd"])
        with mock.patch.object(suite_cache, "input_hashes", return_value={"a": "2"}), \
             mock.patch.object(suite_cache, "version", side_effect=["node1", "pnpm1"]):
            changed_file = suite_cache.key(["cmd"])
        with mock.patch.object(suite_cache, "input_hashes", return_value={"a": "1"}), \
             mock.patch.object(suite_cache, "version", side_effect=["node2", "pnpm1"]):
            changed_node = suite_cache.key(["cmd"])
        with mock.patch.object(suite_cache, "input_hashes", return_value={"a": "1"}), \
             mock.patch.object(suite_cache, "version", side_effect=["node1", "pnpm2"]):
            changed_pnpm = suite_cache.key(["cmd"])
        with mock.patch.object(suite_cache, "input_hashes", return_value={"a": "1"}), \
             mock.patch.object(suite_cache, "version", side_effect=["node1", "pnpm1"]):
            changed_command = suite_cache.key(["other"])
        self.assertEqual(len({base, changed_file, changed_node, changed_pnpm, changed_command}), 5)


if __name__ == "__main__":
    unittest.main()
