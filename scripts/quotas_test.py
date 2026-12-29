"""quotas.py offline, on a given clock: each reader on recorded scenarios (scripts/testdata/quotas), and one test per
rule of the specification on in-memory answers."""
import http.client
import json
import os
import pathlib
import shutil
import sys
import tempfile
import time
import unittest
import urllib.request
from datetime import datetime, timedelta
from unittest import mock

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import quotas  # noqa: E402

FIXTURES = pathlib.Path(__file__).resolve().parent / "testdata/quotas"
KEYS = {"GROQ_API_KEY": "k", "GEMINI_API_KEY": "k", "OPENROUTER_API_KEY": "k", "CLOUDFLARE_API_TOKEN": "k",
        "CLOUDFLARE_ACCOUNT_ID": "a", "GEMINI_MODELS": "m-ok"}


NOW = datetime.fromisoformat("2026-12-29T22:00:00+01:00")
PAST, SOON, LATER = 1798570800, 1798668000, 1798925400  # 2026-12-29 20:00, 2026-12-30 23:00, 2027-01-02 22:30
DAILY = {"violations": [{"quotaId": "GenerateRequestsPerDayPerProjectPerModel-FreeTier"}]}
MINUTE = {"violations": [{"quotaId": "GenerateRequestsPerMinutePerProjectPerModel-FreeTier"}]}


def answer(status, body=None):
    """A transport that gives every request this answer."""
    return lambda *request: (status, {}, json.dumps(body or {}))


def limited(*details):
    return answer(429, {"error": {"details": list(details)}})


def agy(*buckets):
    said = {"command": {"data": {"groups": [{"name": "Claude Models", "buckets": list(buckets)}]}}}
    return lambda argv: (0, json.dumps(said), "")


def window(used, resets, minutes=300):
    return {"used_percent": used, "window_minutes": minutes, "resets_at": resets}


class Offline(unittest.TestCase):
    def setUp(self):
        self.addCleanup(lambda: time.tzset())  # clock-data: sets the zone of the printed dates, no clock read
        zone = mock.patch.dict(os.environ, TZ="Europe/Paris")
        zone.start()
        self.addCleanup(zone.stop)
        time.tzset()  # clock-data: sets the zone of the printed dates, no clock read
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir = pathlib.Path(tmp.name) / "q"
        shutil.copytree(FIXTURES, self.dir)


class Readers(Offline):
    def lines(self, name, env=KEYS):
        lines, failed = quotas.report(quotas.replay_world(self.dir / name, env))
        self.assertFalse(failed, lines)
        return {executor: f"{state} {detail}" for executor, state, detail in lines}

    def test_ok(self):
        got = self.lines("ok.json")
        self.assertEqual(got["antigravity/gemini-models"], "ok weekly 100% left, resets 2027-01-05 22:05")
        self.assertRegex(got["codex"], r"^exhausted back 2027-01-16 06:29; 30 d 100% used")
        self.assertEqual(got["grok"], "exhausted back unknown; refused with 402 on 2026-12-21 16:26 "
                                      "(see /usage inside grok)")
        self.assertEqual(got["gemini/m-ok"], "ok answered")
        self.assertEqual(got["groq"], "ok requests left 99/100, full again 2026-12-29 22:14")
        self.assertEqual(got["openrouter"], "ok credit left $0.35; key cap left $90.35; free requests left 1000/1000 today")
        self.assertRegex(got["cloudflare"], "^ok ")
        self.assertRegex(got["orca"], "^unknown Orca exposes no quota")

    def test_429(self):
        got = self.lines("429.json")
        self.assertRegex(got["gemini/m-ok"], "^exhausted back 2026-12-30 09:00; daily")
        self.assertEqual(got["groq"], "exhausted back 2026-12-29 22:01")

    def test_503(self):
        self.assertEqual(self.lines("503.json")["gemini/m-ok"], "unavailable high demand (503)")

    def test_no_answer(self):
        got = self.lines("timeout.json")
        self.assertEqual(got["antigravity"], "unknown no answer")
        self.assertEqual(got["groq"], "unavailable no answer")

    def test_resets_in(self):
        self.assertEqual(self.lines("resets-in.json")["antigravity"], "exhausted back 2026-12-30 00:42")

    def test_not_configured(self):
        got = self.lines("503.json", env={})
        for name in ("antigravity", "gemini", "openrouter", "groq", "cloudflare"):
            self.assertRegex(got[name], "^not-configured ")

    def test_a_failing_reader_hides_its_message(self):
        world = quotas.replay_world(self.dir / "ok.json", KEYS)
        world.run = lambda argv: int("sk-secret")
        lines, failed = quotas.report(world)
        self.assertTrue(failed)
        self.assertNotIn("sk-secret", str(lines))
        self.assertIn(("antigravity", "error", "reader failed: ValueError"), lines)

    def test_every_status_is_an_answer(self):
        """The opener's own processor hands any answer back as it came: no exception, no redirect followed."""
        processors = [h for h in quotas.OPENER.handlers if isinstance(h, urllib.request.HTTPErrorProcessor)]
        self.assertEqual([type(p) for p in processors], [quotas.EveryAnswer])
        for scheme in ("http_response", "https_response"):
            answer = mock.Mock(status=302)
            self.assertIs(getattr(processors[0], scheme)(None, answer), answer)


class Rules(Offline):
    """One rule of the specification per test (plan, QT1-1..QT1-7 and the probe policy)."""

    def world(self, http=answer(0), run=lambda argv: (127, "", ""), now=NOW, fresh=False):
        env = {"GEMINI_API_KEY": "k", "GEMINI_MODELS": "m", "OPENROUTER_API_KEY": "k", "GROQ_API_KEY": "k",
               "CLOUDFLARE_API_TOKEN": "k", "CLOUDFLARE_ACCOUNT_ID": "a"}
        return quotas.World(env, self.dir / "rules", now, http, run, fresh)

    def said(self, reader, **world):
        return [f"{state} {detail}" for _, state, detail in reader(self.world(**world))]

    def probes(self, first, hours):
        """What a second run `hours` later says, and how many probes it sends."""
        self.said(quotas.read_gemini, http=first)
        sent = []

        def up(*request):
            sent.append(request)
            return 200, {}, ""

        said = self.said(quotas.read_gemini, http=up, now=NOW + timedelta(hours=hours))
        return said[0], len(sent)

    def test_probe_policy_a_verdict_is_reused_within_the_hour(self):
        said, sent = self.probes(answer(200), 0.5)
        self.assertEqual((said, sent), ("ok answered, checked 2026-12-29 22:00", 0))

    def test_probe_policy_a_verdict_is_not_reused_past_its_return_time(self):
        self.assertEqual(self.probes(limited(MINUTE, {"retryDelay": "90s"}), 0.5), ("ok answered", 1))

    def test_probe_policy_a_verdict_is_reused_for_one_hour_at_most(self):
        self.assertEqual(self.probes(answer(200), 2), ("ok answered", 1))

    def test_probe_policy_a_503_is_kept_for_the_hour(self):
        said, sent = self.probes(answer(503), 0.5)
        self.assertEqual((said, sent), ("unavailable high demand (503), checked 2026-12-29 22:00", 0))

    def test_probe_policy_a_daily_exhaustion_holds_until_midnight_pacific(self):
        said, sent = self.probes(limited(DAILY), 10)
        self.assertRegex(said, "^exhausted back 2026-12-30 09:00")
        self.assertEqual(sent, 0)

    def test_probe_policy_an_unanswered_probe_is_not_kept(self):
        self.assertEqual(self.probes(answer(0), 0), ("ok answered", 1))

    def test_probe_policy_fresh_without_an_answer_keeps_a_daily_exhaustion(self):
        self.said(quotas.read_gemini, http=limited(DAILY))
        self.assertEqual(self.said(quotas.read_gemini, fresh=True), ["unavailable no answer"])
        said, sent = self.probes(answer(0), 1)
        self.assertRegex(said, "^exhausted back 2026-12-30 09:00")
        self.assertEqual(sent, 0)

    def test_probe_policy_a_failing_model_does_not_lose_the_others(self):
        world = self.world(lambda method, url, *rest: (429, {}, '{"error":{"details":["x"]}}') if "m-x" in url
                           else (200, {}, ""))
        world.env["GEMINI_MODELS"] = "m-ok m-x m-next"
        lines, failed = quotas.report(world)
        self.assertTrue(failed)
        self.assertEqual([line for line in lines if line[0].startswith("gemini")],
                         [("gemini/m-ok", "ok", "answered"),
                          ("gemini/m-x", "error", "reader failed: AttributeError"),
                          ("gemini/m-next", "ok", "answered")])
        world.env["GEMINI_MODELS"], world.http = "m-ok", answer(0)
        self.assertEqual(quotas.read_gemini(world), [("gemini/m-ok", "ok", "answered, checked 2026-12-29 22:00")])

    def test_probe_policy_an_interrupted_run_keeps_the_verdicts_obtained(self):
        def http(method, url, *rest):
            if "m-x" in url:
                raise KeyboardInterrupt
            return 200, {}, ""

        world = self.world(http)
        world.env["GEMINI_MODELS"] = "m-ok m-x"
        with self.assertRaises(KeyboardInterrupt):
            quotas.read_gemini(world)
        world.env["GEMINI_MODELS"], world.http = "m-ok", answer(0)
        self.assertEqual(quotas.read_gemini(world), [("gemini/m-ok", "ok", "answered, checked 2026-12-29 22:00")])

    def test_qt1_3_a_turn_refused_with_429_is_exhausted(self):
        logs = self.dir / "rules/.grok/logs"
        logs.mkdir(parents=True)
        turns = [{"ts": "2026-12-28T09:00:00Z", "msg": "shell.turn.inference_done"},
                 {"ts": "2026-12-29T09:00:00Z", "msg": "shell.turn.inference_failed", "ctx": {"status_code": 429}}]
        (logs / "unified.jsonl").write_text("".join(json.dumps(turn) + "\n" for turn in turns))
        self.assertRegex(self.said(quotas.read_grok)[0], "^exhausted back unknown; refused with 429 on 2026-12-29 10:00")

    def test_qt1_2_a_group_is_back_at_the_latest_reset_of_its_empty_buckets(self):
        empty = [{"window": name, "remaining_fraction": 0, "reset_time": reset}
                 for name, reset in (("weekly", "2027-01-05T21:05:18Z"), ("five_hour", "2026-12-30T01:00:00Z"))]
        for buckets in (empty, empty[::-1]):
            self.assertRegex(self.said(quotas.read_antigravity, run=agy(*buckets))[0], "^exhausted back 2027-01-05 22:05")

    def test_qt1_2_an_empty_bucket_exhausts_its_group(self):
        weekly = {"window": "weekly", "remaining_fraction": 0.8}
        empty = {"window": "five_hour", "reset_time": "2026-12-30T01:00:00Z"}
        for counted in ({"remaining_fraction": 0}, {"remaining_amount": 0}):
            with self.subTest(counted):
                said = self.said(quotas.read_antigravity, run=agy(weekly, empty | counted))
                self.assertRegex(said[0], "^exhausted back 2026-12-30 02:00; weekly 80% left; five_hour ")

    def test_qt1_2_a_bucket_counted_as_an_amount_is_shown(self):
        said = self.said(quotas.read_antigravity, run=agy({"window": "weekly", "remaining_amount": 7}))
        self.assertEqual(said, ["ok weekly 7 left"])

    def test_qt1_2_a_disabled_bucket_limits_nothing(self):
        off = {"window": "five_hour", "disabled": True, "remaining_fraction": 0}
        said = self.said(quotas.read_antigravity, run=agy({"window": "weekly", "remaining_fraction": 1}, off))
        self.assertEqual(said, ["ok weekly 100% left; five_hour disabled"])
        self.assertEqual(self.said(quotas.read_antigravity, run=agy(off)), ["unknown five_hour disabled"])

    def test_qt1_1_a_bucket_without_any_count_is_an_error_never_ignored(self):
        world = self.world(run=agy({"window": "weekly"}))
        self.assertIn(("antigravity", "error", "reader failed: KeyError"), quotas.report(world)[0])

    def test_qt1_2_a_percentage_never_reaches_the_limit_by_rounding(self):
        for left, shown in ((0.004, "1%"), (0.42, "42%"), (0.29, "29%"), (0, "0%")):
            with self.subTest(left):
                said = self.said(quotas.read_antigravity, run=agy({"window": "weekly", "remaining_fraction": left}))
                self.assertIn(f"weekly {shown} left", said[0])

    def codex(self, **limits):
        logs = self.dir / "rules/.codex/sessions/2026/12/29"
        logs.mkdir(parents=True, exist_ok=True)
        record = {"timestamp": "2026-12-29T20:00:00Z", "payload": {"rate_limits": limits}}
        (logs / "rollout-rules.jsonl").write_text(json.dumps(record) + "\n")
        return self.world()

    def test_qt1_4_the_latest_reset_of_the_full_windows_wins(self):
        world = self.codex(primary=window(100, SOON), secondary=window(100, LATER, 10080))
        self.assertRegex(quotas.read_codex(world)[0][2], "^back 2027-01-02 22:30;")

    def test_qt1_4_a_window_past_its_reset_is_said_reset(self):
        world = self.codex(primary=window(100, PAST), secondary=window(12, LATER, 10080))
        _, state, detail = quotas.read_codex(world)[0]
        self.assertEqual(state, "ok")
        self.assertRegex(detail, "^5 h window reset 2026-12-29 20:00; 7 d 12% used")

    def test_qt1_4_a_percentage_says_100_only_when_full(self):
        _, state, detail = quotas.read_codex(self.codex(primary=window(99.6, SOON)))[0]
        self.assertEqual((state, detail.split(",")[0]), ("ok", "5 h 99% used"))

    def test_qt1_1_a_window_without_its_fields_is_an_error(self):
        for field in ("used_percent", "window_minutes"):
            with self.subTest(field):
                short = window(1, SOON)
                del short[field]
                lines = quotas.report(self.codex(primary=short))[0]
                self.assertIn(("codex", "error", "reader failed: KeyError"), lines)

    def test_qt1_5_a_429_gives_what_it_was_told(self):
        delay = {"retryDelay": "90s"}
        for details, said in (
                ((MINUTE, delay), "exhausted back 2026-12-29 22:01; per-minute limit (429)"),
                ((delay,), "exhausted back 2026-12-29 22:01; 429 with a retry delay only"),
                ((MINUTE,), "exhausted back unknown; 429 without retry delay"),
                ((), "exhausted back unknown; 429 without quota detail")):
            with self.subTest(said):
                shutil.rmtree(self.dir / "rules", ignore_errors=True)
                self.assertEqual(self.said(quotas.read_gemini, http=limited(*details)), [said])

    def openrouter(self, credits, used, cap=None, free=50):
        def http(method, url, *rest):
            data = ({"limit_remaining": cap, "free_model_daily_requests": {"limit": 50, "remaining": free}}
                    if url.endswith("/key") else {"total_credits": credits, "total_usage": used})
            return 200, {}, json.dumps({"data": data})

        return self.said(quotas.read_openrouter, http=http)[0]

    def test_qt1_6_openrouter_states(self):
        for account, said in (
                ((10, 10.4), r"^exhausted back unknown \(add credit\); credit left \$-0\.40"),
                ((10, 1, 0), r"^exhausted back unknown \(raise the key cap"),
                ((10, 10, None, 0), r"^exhausted back 2026-12-30 01:00; credit left \$0\.00"),
                ((10, 10), r"^ok credit left \$0\.00"),
                ((0.3, 0.1 + 0.2), r"^ok credit left \$0\.00")):
            with self.subTest(account):
                self.assertRegex(self.openrouter(*account), said)

    def test_qt1_6_a_cloudflare_429_for_capacity_is_not_the_daily_allowance(self):
        for code, said in ((3040, "unavailable capacity exceeded (429)"), (3036, "exhausted back 2026-12-30 01:00")):
            with self.subTest(code):
                http = answer(429, {"errors": [{"code": code}]})
                self.assertEqual(self.said(quotas.read_cloudflare, http=http), [said])

    def test_qt1_7_a_cut_answer_is_status_0(self):
        cut = mock.MagicMock(status=200)
        cut.__enter__.return_value.read.side_effect = http.client.IncompleteRead(b"abc")
        cut.__enter__.return_value.headers = {}
        for name, opened in (("status line", {"side_effect": http.client.BadStatusLine("x")}),
                             ("body", {"return_value": cut})):
            with self.subTest(name), mock.patch.object(quotas.OPENER, "open", **opened):
                self.assertEqual(quotas.http_request("GET", "http://127.0.0.1:9/", {}), (0, {}, ""))

    def test_qt1_7_an_invalid_key_is_named_without_its_value(self):
        for key in ("sk-secret\n", "sk-secr\u00e9t\u20ac"):
            with self.subTest(key=len(key)), mock.patch.object(quotas.OPENER, "open", side_effect=ValueError(key)):
                world = self.world(http=quotas.http_request)
                world.env["GROQ_API_KEY"] = key
                lines, failed = quotas.report(world)
                self.assertTrue(failed)
                self.assertIn(("groq", "error", "invalid key"), lines)
                self.assertNotIn("sk-secr", str(lines))


if __name__ == "__main__":
    unittest.main()
