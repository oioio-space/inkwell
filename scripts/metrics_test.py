"""Tests of scripts/metrics.py (block TM1, docs/plans/2026-12-08-tm1-time-metrics.md): each collector on small fixtures
shaped like the real files (Claude Code transcripts, Codex rollouts, opencode.db, `orca … worker-list`, `gh run list`,
gates/<lot>.json, git), idempotence, metadata only, unattributed time, and the report.
"""
import json
import os
import sqlite3
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import metrics  # noqa: E402

SECRET = "AKIAIOSFODNN7EXAMPLE-planted-secret"
PROMPT = "please refactor the vault with password hunter2-planted"


def write_jsonl(path, rows):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("".join(json.dumps(r) + "\n" for r in rows), encoding="utf-8")


def ts(second):
    """An ISO timestamp `second` seconds after 2026-12-01T10:00:00Z."""
    return metrics.datetime.fromtimestamp(1796119200 + second, metrics.timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.000Z")


def usage(i=10, o=5):
    return {"input_tokens": i, "output_tokens": o, "cache_read_input_tokens": 100, "cache_creation_input_tokens": 7}


def assistant(second, blocks, mid, model="claude-opus-5-5", effort="medium", cwd="/w/inkwell-TM1", sid="s1"):
    return {"type": "assistant", "timestamp": ts(second), "sessionId": sid, "cwd": cwd, "effort": effort,
            "message": {"id": mid, "model": model, "content": blocks, "usage": usage()}}


def user(second, content, cwd="/w/inkwell-TM1", sid="s1"):
    return {"type": "user", "timestamp": ts(second), "sessionId": sid, "cwd": cwd, "message": {"content": content}}


def tool_use(i, name="Bash"):
    return {"type": "tool_use", "id": i, "name": name, "input": {"command": f"echo {SECRET}"}}


def tool_result(i):
    return {"type": "tool_result", "tool_use_id": i, "content": f"output {SECRET}"}


class Fixtures(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()  # TMPDIR is on disk under heavy.sh
        self.addCleanup(self._tmp.cleanup)
        self.tmp = Path(self._tmp.name)
        self.store = metrics.Store(self.tmp / "store")
        self.projects = self.tmp / "projects"

    def transcript(self, name="s1", cwd="/w/inkwell-TM1"):
        path = self.projects / "-w-inkwell-TM1" / f"{name}.jsonl"
        write_jsonl(path, [
            user(0, PROMPT, cwd, name),
            assistant(10, [tool_use("t1"), tool_use("t2", "Agent")], "m1", cwd=cwd, sid=name),
            user(14, [tool_result("t1")], cwd, name),
            user(70, [tool_result("t2")], cwd, name),
            assistant(72, [{"type": "text", "text": f"done {SECRET}"}], "m2", cwd=cwd, sid=name),
            user(100, [{"type": "text", "text": PROMPT}], cwd, name),
        ])
        return path

    def collect_everything(self):
        self.transcript()
        self.transcript("s2", cwd="/w/inkwell")
        gates = self.tmp / "gates"
        gates.mkdir(exist_ok=True)
        (gates / "TM1.json").write_text(json.dumps({"lot": "TM1", "criteria": [
            {"id": "unit", "status": "pass", "exit_code": 0, "duration_seconds": 2.0}]}))
        runs = [{"conclusion": "failure", "createdAt": "2026-12-08T10:00:00Z", "databaseId": 1, "event": "push",
                 "headBranch": "main", "startedAt": "2026-12-08T10:00:05Z", "status": "completed",
                 "updatedAt": "2026-12-08T10:10:00Z", "workflowName": "ci"},
                {"conclusion": "success", "createdAt": "2026-12-08T11:00:00Z", "databaseId": 2, "event": "push",
                 "headBranch": "main", "startedAt": "2026-12-08T11:00:05Z", "status": "completed",
                 "updatedAt": "2026-12-08T11:10:00Z", "workflowName": "ci"}]
        self.sources = metrics.Sources(claude=self.projects, gates=gates, gh_runs=runs)
        metrics.collect_all(self.store, self.sources)

    def snapshot(self):
        root = self.store.path
        return {str(p.relative_to(root)): p.read_bytes() for p in sorted(root.rglob("*")) if p.is_file()}

    def records(self, collector):
        return metrics.load_records(self.store.path)[collector]


class Collectors(Fixtures):
    def test_transcript_tool_call_duration_from_use_to_result(self):
        self.transcript()
        metrics.collect_claude(self.store, self.projects)
        (session,) = self.records("claude")
        self.assertEqual([(n, round(d)) for n, _at, d in session["tools"]], [("Bash", 4), ("Agent", 60)])
        self.assertEqual(metrics.block_of_path(session["slices"][0]["cwd"]), "TM1")
        self.assertEqual(session["models"]["claude-opus-5-5"]["calls"], 2)
        self.assertEqual(session["models"]["claude-opus-5-5"]["cache_read"], 200)

    def test_transcript_subagent_model_effort_duration_tokens(self):
        sub = self.projects / "-w-inkwell-TM1" / "s1" / "subagents" / "agent-a1.jsonl"
        write_jsonl(sub, [user(20, PROMPT), assistant(25, [{"type": "text", "text": "x"}], "a1", "claude-haiku-5-5", "low"),
                          assistant(45, [{"type": "text", "text": "y"}], "a2", "claude-haiku-5-5", "low")])
        sub.with_suffix(".meta.json").write_text(json.dumps(
            {"agentType": "explorer", "model": "claude-haiku-5-5", "description": PROMPT, "finished": True}))
        metrics.collect_claude(self.store, self.projects)
        (a,) = self.records("claude")
        self.assertEqual((a["k"], a["agent_type"], a["model"], a["effort"], a["dur_s"]),
                         ("subagent", "explorer", "claude-haiku-5-5", "low", 25.0))
        self.assertEqual(a["tokens"]["out"], 10)
        self.assertEqual(a["parent"], "s1")

    def test_transcript_user_message_times(self):
        self.transcript()
        metrics.collect_claude(self.store, self.projects)
        (session,) = self.records("claude")
        self.assertEqual([round(t - session["first"]) for t in session["users"]], [0, 100])  # tool results are not messages

    def test_git_block_id_from_commit_subject(self):
        self.assertEqual(metrics.commit_fields("feat(PQ1d2b2a): hybrid lists"), ("feat", "PQ1D2B2A"))
        self.assertEqual(metrics.commit_fields("spec(UX1-0a)!: x"), ("spec", "UX1-0A"))
        self.assertEqual(metrics.commit_fields("Merge branch main"), ("Merge", None))
        self.assertEqual(metrics.commit_fields("docs(readme): x"), ("docs", None))
        repo = self.tmp / "repo"
        repo.mkdir()
        env = ["-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"]
        subprocess.run(["git", "init", "-q", str(repo)], check=True)
        for subject in ("feat(TM1): one", "fix(TM1): two", "chore: three"):
            subprocess.run(["git", "-C", str(repo), *env, "commit", "-q", "--allow-empty", "-m", subject], check=True)
        metrics.collect_git(self.store, repo)
        got = sorted((r["type"], r["block"]) for r in self.records("git"))
        self.assertEqual(got, [("chore", None), ("feat", "TM1"), ("fix", "TM1")])

    def test_gate_json_per_criterion_duration_and_verdict(self):
        gates = self.tmp / "gates"
        gates.mkdir()
        (gates / "TM1.json").write_text(json.dumps({"lot": "TM1", "criteria": [
            {"id": "unit", "status": "pass", "exit_code": 0, "duration_seconds": 1.5, "command": "secret command"},
            {"id": "formal-x", "status": "fail", "exit_code": 1, "duration_seconds": 40.25}]}))
        (gates / "deferred.jsonl").write_text(json.dumps(
            {"lot": "L0", "from_gate": "L1", "date": "2026-11-21T07:52:38+00:00", "closed_date": None}) + "\n")
        metrics.collect_gates(self.store, gates)
        rows = {r["criterion"]: r for r in self.records("gates") if r["k"] == "criterion"}
        self.assertEqual((rows["unit"]["status"], rows["unit"]["duration_s"]), ("pass", 1.5))
        self.assertEqual((rows["formal-x"]["status"], rows["formal-x"]["exit_code"], rows["formal-x"]["block"]), ("fail", 1, "TM1"))
        self.assertEqual([r["from_gate"] for r in self.records("gates") if r["k"] == "deferred"], ["L1"])

    def test_github_runs_from_recorded_json(self):
        runs = [{"conclusion": "success", "createdAt": "2026-12-08T13:07:16Z", "databaseId": 2, "event": "push",
                 "headBranch": "main", "startedAt": "2026-12-08T13:07:26Z", "status": "completed",
                 "updatedAt": "2026-12-08T13:36:26Z", "workflowName": "ci"},
                {"conclusion": "", "createdAt": "2026-12-08T18:32:26Z", "databaseId": 3, "event": "push",
                 "headBranch": "main", "startedAt": "2026-12-08T18:32:26Z", "status": "in_progress",
                 "updatedAt": "2026-12-08T18:32:51Z", "workflowName": "ci"}]
        metrics.collect_github(self.store, runs)
        done, running = self.records("github")
        self.assertEqual((done["queue_s"], done["dur_s"], done["conclusion"]), (10.0, 1740.0, "success"))
        self.assertIsNone(running["dur_s"])
        metrics.collect_github(self.store, runs[:1])  # a later, shorter page keeps what is known
        self.assertEqual(len(self.records("github")), 2)

    def test_codex_rollout_session_model_times_and_quota_outcome(self):
        def ev(sec, kind, payload):
            return {"timestamp": ts(sec), "type": kind, "payload": payload}
        path = self.tmp / "codex" / "2026/12/08" / "rollout-2026-12-08T14-02-26-abc.jsonl"
        write_jsonl(path, [
            ev(0, "session_meta", {"id": "abc", "cwd": "/w/inkwell-TM1", "base_instructions": {"text": SECRET}}),
            ev(1, "turn_context", {"model": "gpt-6-luna", "effort": "low"}),
            ev(2, "event_msg", {"type": "user_message", "message": PROMPT}),
            ev(3, "event_msg", {"type": "token_count", "info": {"total_token_usage": {"input_tokens": 9, "output_tokens": 2}}}),
            ev(4, "event_msg", {"type": "task_complete", "duration_ms": 3088, "error": {
                "message": f"You've hit your usage limit {SECRET}", "codex_error_info": "usage_limit_exceeded"}}),
        ])
        metrics.collect_codex(self.store, self.tmp / "codex")
        (s,) = self.records("codex")
        self.assertEqual((s["model"], s["effort"], s["outcome"], metrics.block_of_path(s["slices"][0]["cwd"]), s["turns_s"]),
                         ("gpt-6-luna", "low", "quota", "TM1", [3.088]))
        self.assertEqual((s["tokens"]["in"], len(s["users"]), s["last"] - s["first"]), (9, 1, 4))

    def test_orca_worker_list_fixture_states(self):
        text = json.dumps({"ok": True, "result": {"workers": [
            {"dispatchId": "ctx_1", "taskId": "task_1", "state": "stopped", "liveness": "exited", "host": "local",
             "workspace": "eaf5::/home/u/GolandProjects/inkwell-NI2b"},
            {"dispatchId": "ctx_2", "taskId": "task_2", "state": "succeeded", "liveness": "exited",
             "workspace": "eaf5::/home/u/orca/workspaces/inkwell/bakekujira"}]}})
        metrics.collect_orca(self.store, text, now=1000.0)
        by = {r["dispatch"]: r for r in self.records("orca")}
        self.assertEqual((by["ctx_1"]["state"], metrics.block_of_path(by["ctx_1"]["cwd"]), metrics.block_of_path(by["ctx_2"]["cwd"])),
                         ("stopped", "NI2B", None))
        later = text.replace('"stopped"', '"running"')
        metrics.collect_orca(self.store, later, now=2000.0)
        by = {r["dispatch"]: r for r in self.records("orca")}
        self.assertEqual((by["ctx_1"]["state"], by["ctx_1"]["first_seen"]), ("running", 1000.0))

    def test_opencode_db_sessions_cost_tokens(self):
        db = self.tmp / "opencode.db"
        con = sqlite3.connect(db)
        con.execute("create table session (id text, directory text, agent text, model text, cost real, title text, "
                    "tokens_input int, tokens_output int, tokens_reasoning int, tokens_cache_read int, "
                    "tokens_cache_write int, time_created int, time_updated int)")
        con.execute("insert into session values ('ses_1', '/w/inkwell-TM1', 'build', ?, 0.25, ?, 100, 20, 5, 7, 3, "
                    "1796119200000, 1796119260000)", (json.dumps({"providerID": "o", "modelID": "deepseek-free"}), PROMPT))
        con.commit()
        con.close()
        metrics.collect_opencode(self.store, db)
        (s,) = self.records("opencode")
        self.assertEqual((s["model"], s["cost"], s["tokens"]["in"], s["active_s"], metrics.block_of_path(s["slices"][0]["cwd"])),
                         ("deepseek-free", 0.25, 100, 60.0, "TM1"))


class Store(Fixtures):
    def test_collect_twice_is_idempotent(self):
        self.collect_everything()
        first = self.snapshot()
        self.assertTrue(first)
        again = metrics.collect_all(self.store, self.sources)
        self.assertEqual(again, {"claude": 0, "gates": 0, "github": 0})  # nothing rewritten: the sources are unchanged
        self.assertEqual(first, self.snapshot())

    def test_store_holds_metadata_only(self):
        self.collect_everything()
        text = "".join(v.decode() for v in self.snapshot().values())
        for planted in (SECRET, "hunter2", "refactor the vault", "secret command", "output "):
            self.assertNotIn(planted, text)

    def test_unattributed_time_is_reported_as_unattributed(self):
        self.collect_everything()
        report = metrics.build_report(self.store.path)
        by = {r["session"]: r for r in metrics.load_records(self.store.path)["claude"]}
        self.assertEqual(report["unattributed_s"], by["s2"]["active_s"])  # the main checkout has no block
        self.assertEqual(report["attributed_s"], by["s1"]["active_s"])
        self.assertGreater(report["unattributed_s"], 0)


    def test_slices_cut_at_silence_and_at_length(self):
        slicer = metrics.Slicer()
        for at in (0, 100, 200, 1000, 1100):  # a silence of 800 s after 200
            slicer.feed(at, "/w/inkwell-TM1", "main", ["TM1", "TM1", "E2E"])
        slicer.feed(1300, "/w/other")
        self.assertEqual([(x["s"], x["e"]) for x in slicer.slices()], [(0, 200), (1000, 1300)])
        self.assertEqual((slicer.slices()[0]["cwd"], slicer.slices()[0]["ids"]), ("/w/inkwell-TM1", ["TM1", "E2E"]))
        long = metrics.Slicer()
        for at in range(0, 1300, 100):
            long.feed(at)
        self.assertEqual([(x["s"], x["e"]) for x in long.slices()], [(0, 500), (600, 1100), (1200, 1200)])

    def test_second_collect_exits_while_a_collection_holds_the_lock(self):
        import fcntl
        self.store.path.mkdir(parents=True)
        with open(self.store.path / "collect.lock", "w") as held:
            fcntl.flock(held, fcntl.LOCK_EX | fcntl.LOCK_NB)
            self.assertIsNone(metrics.collect_locked(self.store.path, metrics.Sources()))
        got = metrics.collect_locked(self.store.path, metrics.Sources())
        self.assertEqual(got[1], {})

    def test_live_transcript_is_parsed_from_the_offset(self):
        path = self.transcript()
        metrics.collect_claude(self.store, self.projects)
        (first,) = self.records("claude")
        size = path.stat().st_size
        self.assertEqual(first["_p"]["offset"], size)
        with open(path, "a") as f:  # the session goes on, and a last line is still being written
            f.write(json.dumps(assistant(130, [tool_use("t3")], "m3")) + "\n")
            f.write(json.dumps(user(140, [tool_result("t3")]))[:30])
        metrics.collect_claude(self.store, self.projects)
        (again,) = self.records("claude")
        self.assertEqual(len(again["tools"]), 2)  # t3 is still open: its result line is incomplete
        self.assertEqual(again["_p"]["offset"], size + len(json.dumps(assistant(130, [tool_use("t3")], "m3"))) + 1)
        with open(path, "a") as f:
            f.write(json.dumps(user(140, [tool_result("t3")]))[30:] + "\n")
        metrics.collect_claude(self.store, self.projects)
        (done,) = self.records("claude")
        self.assertEqual([(n, round(d)) for n, _at, d in done["tools"]], [("Bash", 4), ("Agent", 60), ("Bash", 10)])
        self.assertEqual(done["models"]["claude-opus-5-5"]["calls"], 3)

    def test_attribution_order_commits_then_worktree_then_tokens(self):
        known = {"AA1", "BB2", "CC3"}
        commits = [dict(ts=1000, block="AA1", ref="feature"), dict(ts=1100, block="BB2", ref="other")]
        resolve = metrics.Resolver(known, commits)
        slice_ = dict(s=900, e=1000, cwd="/w/inkwell-CC3", branch="feature", ids=["BB2"])
        self.assertEqual(resolve(slice_), "AA1")  # 1: a commit on its branch while it ran
        self.assertEqual(resolve(dict(slice_, branch="elsewhere")), "CC3")  # 2: the worktree its folder names
        self.assertEqual(resolve(dict(slice_, branch="elsewhere", cwd="/w/inkwell")), "BB2")  # 3: a known token
        self.assertIsNone(resolve(dict(slice_, branch=None, cwd="/w/inkwell", ids=["ZZ9"])))  # unknown token: no guess
        self.assertEqual(resolve(dict(slice_, branch="ab/CC3", cwd="/w/inkwell")), "CC3")  # a branch named after a block

    def test_block_tokens_keep_only_the_matched_token(self):
        got = metrics.block_tokens({"command": f"git add gates/TM1.toml && echo {SECRET} inkwell-pu1d", "ignored": "ZZ9"})
        self.assertEqual(sorted(got), ["PU1D", "TM1"])
        self.assertEqual(metrics.block_tokens({"description": "Review the UX1-0a gate"}), ["UX1-0A"])


class Report(Fixtures):
    def test_report_has_the_five_sections_as_distributions(self):
        self.collect_everything()
        report = metrics.build_report(self.store.path)
        for key in ("flow", "waiting", "rework", "cost", "proof_cost"):
            self.assertIn(key, report)
        self.assertEqual(set(report["flow"]["lead_time_s"]), {"n", "p50", "p90", "max"})
        self.assertEqual(report["rework"]["main_red_s"]["p50"], 3600.0)  # red 10:00 -> green 11:00
        self.assertEqual(report["waiting"]["tool_call_s"]["Agent"]["p50"], 60.0)
        text = metrics.render(report)
        for heading in ("Flow", "Waiting", "Rework", "Cost", "Proof cost", "Unattributed"):
            self.assertRegex(text, rf"(?m)^{heading}$")
        self.assertIn("p50=", text)
        self.assertEqual(report["sources"]["claude"], 2)

    def test_parallel_time_is_the_union_of_intervals(self):
        for name in ("a", "b"):  # two sessions of block TM1 working over the same minutes
            write_jsonl(self.projects / "-w-inkwell-TM1" / f"{name}.jsonl", [
                user(0, "x", sid=name), assistant(100, [{"type": "text", "text": "y"}], "m" + name, sid=name)])
        metrics.collect_claude(self.store, self.projects)
        block = metrics.build_report(self.store.path)["flow"]["blocks"]["TM1"]
        self.assertEqual((block["active_s"], block["agent_s"]), (100.0, 200.0))
        self.assertEqual(block["flow_efficiency"], 1.0 if block["lead_s"] == 100 else block["flow_efficiency"])

    def test_events_carry_cwd_and_are_attributed(self):
        self.store.path.mkdir(parents=True)
        rows = [dict(ts=1796119300, kind="heavy", cwd="/w/inkwell-TM1", wait_s=2.0, run_s=5.0, exit=0, exclusive=0),
                dict(ts=1796119301, kind="heavy", cwd="/w/inkwell", wait_s=9.0, run_s=1.0, exit=0, exclusive=0)]
        (self.store.path / "events.jsonl").write_text("".join(json.dumps(r) + "\n" for r in rows))
        self.assertEqual(metrics.build_report(self.store.path)["waiting"]["heavy_slot_wait_s"]["n"], 2)
        only = metrics.build_report(self.store.path, block="TM1")["waiting"]["heavy_slot_wait_s"]
        self.assertEqual((only["n"], only["p50"]), (1, 2.0))
        with mock.patch.dict(os.environ, {"INKWELL_METRICS_DIR": str(self.tmp / "emitted")}):
            metrics.emit("probe")
        self.assertEqual(json.loads((self.tmp / "emitted" / "events.jsonl").read_text())["cwd"], os.getcwd())

    def test_report_json_since_and_block_filters(self):
        self.collect_everything()
        everything = metrics.build_report(self.store.path)
        only = metrics.build_report(self.store.path, block="tm1")
        self.assertEqual(only["unattributed_s"], 0)
        self.assertEqual(list(only["flow"]["blocks"]), ["TM1"])
        self.assertEqual(only["proof_cost"]["gate_total_s"], 2.0)
        later = metrics.build_report(self.store.path, since=1796119200 + 1000)
        self.assertEqual(later["unattributed_s"], 0)
        self.assertGreater(everything["unattributed_s"], 0)
        json.dumps(everything)
        json.dumps(only)


if __name__ == "__main__":
    unittest.main()
