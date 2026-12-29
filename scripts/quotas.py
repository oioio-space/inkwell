#!/usr/bin/env python3
"""One line per AI executor: its live state and, when it is exhausted, when it comes back.

    mise run quotas [-- --fresh]

Keys come from the environment (mise.local.toml [env]); no key, header or response body is ever printed.
--replay FILE answers every request and command from a recorded scenario: no network, no subprocess, no real HOME.
Each Gemini probe costs one of the model's daily requests (a 503 counts), so a verdict is reused for an hour, and a
daily exhaustion until it ends; --fresh probes again. Exit 1 when a reader failed, 0 otherwise.
Plan: docs/plans/2026-12-29-qt1-live-quotas.md.
"""
import argparse
import http.client
import json
import math
import os
import pathlib
import re
import shutil
import subprocess
import sys
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timedelta, timezone
from zoneinfo import ZoneInfo

GEMINI_DEFAULT = "gemini-3.8-flash gemini-3.5-flash-lite"
GEMINI_REUSE = timedelta(hours=1)
AMOUNT = r"(\d+(?:\.\d+)?)(ms|d|h|m|s)"
UNITS = {"d": 86400, "h": 3600, "m": 60, "s": 1, "ms": 0.001}
OK, OUT, DOWN, UNKNOWN, ABSENT, ERROR = "ok", "exhausted", "unavailable", "unknown", "not-configured", "error"


class EveryAnswer(urllib.request.HTTPErrorProcessor):
    """Any status is an answer: no exception for a 4xx or 5xx, and no redirect followed, since urllib would send the
    Authorization header to the new host."""

    def http_response(self, request, response):
        return response

    https_response = http_response


OPENER = urllib.request.build_opener(EveryAnswer)


class InvalidKey(Exception):
    """A key or account id that no request can carry; it says nothing of the value."""


def failure(error):
    """What an error line says of an exception: never its text, which may hold a key."""
    return "invalid key" if isinstance(error, InvalidKey) else f"reader failed: {type(error).__name__}"


def http_request(method, url, headers, body=None):
    """(status, headers with lower-case names, body text); status 0 when nothing answered."""
    if not all(part.isascii() and part.isprintable() for part in (url, *headers.values())):
        raise InvalidKey
    request = urllib.request.Request(url, data=body, method=method,
                                     headers={"User-Agent": "inkwell-quotas", "Content-Type": "application/json", **headers})
    try:
        with OPENER.open(request, timeout=30) as answer:
            return (answer.status, {k.lower(): v for k, v in answer.headers.items()},
                    answer.read().decode("utf-8", "replace"))
    except (OSError, ValueError, http.client.HTTPException):
        return 0, {}, ""


def run_command(argv):
    """(exit code, stdout, stderr); 127 when not installed, 124 when it did not end in time."""
    if not shutil.which(argv[0]):
        return 127, "", ""
    try:
        done = subprocess.run(argv, capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)
    except subprocess.TimeoutExpired:
        return 124, "", ""
    return done.returncode, done.stdout, done.stderr


class World:
    """What a reader may touch: environment, home directory, clock, network and commands."""

    def __init__(self, env, home, now, http=http_request, run=run_command, fresh=False):
        self.env, self.home, self.now, self.http, self.run, self.fresh = env, home, now, http, run, fresh


def replay_world(path, env, fresh=False):
    path = pathlib.Path(path).resolve()
    scenario = json.loads(path.read_text())

    def text(recorded):
        return recorded if isinstance(recorded, str) else json.dumps(recorded)

    def http(method, url, headers, body=None):
        for entry in scenario.get("http", []):
            if entry["url"] in url:
                return (entry.get("status", 0), {k.lower(): v for k, v in entry.get("headers", {}).items()},
                        text(entry.get("body", "")))
        return 0, {}, ""

    def run(argv):
        entry = scenario.get("commands", {}).get(argv[0])
        if entry is None:
            return 127, "", ""
        return (124 if entry.get("timeout") else entry.get("code", 0),
                text(entry.get("stdout", "")), entry.get("stderr", ""))

    home = path.parent / scenario.get("home", "home")
    return World(env, home, datetime.fromisoformat(scenario["now"]), http, run, fresh)


def stamp(when):
    return when.astimezone().strftime("%Y-%m-%d %H:%M")


def back(when):
    return f"back {stamp(when)}" if when else "back unknown"


def refusal(status):
    return f"HTTP {status}" if status else "no answer"


def duration(text):
    """A Go-style duration (2h42m39s, 2m59.56s, 547ms) or plain seconds; None when it is neither."""
    text = (text or "").strip()
    if re.fullmatch(r"\d+(\.\d+)?", text):
        return timedelta(seconds=float(text))
    if not re.fullmatch(f"(?:{AMOUNT})+", text):
        return None
    return timedelta(seconds=sum(float(n) * UNITS[u] for n, u in re.findall(AMOUNT, text)))


def next_midnight(now, zone):
    local = now.astimezone(zone)
    return datetime.combine(local.date() + timedelta(days=1), datetime.min.time(), zone)


def load(text):
    try:
        value = json.loads(text)
    except ValueError:
        return {}
    return value if isinstance(value, dict) else {}


def antigravity_group(group):
    """One line per model group: each has its own quota; empty when one of its buckets is."""
    parts, returns, empty, counted = [], [], False, False
    for bucket in group.get("buckets", []):
        window = bucket.get("window", "?")
        if bucket.get("disabled"):  # switched off: it limits nothing
            parts.append(f"{window} disabled")
            continue
        counted = True
        left, reset = bucket.get("remaining_fraction"), bucket.get("reset_time")
        if left is None:  # counted as an amount instead; with neither, KeyError: never ignored
            left = int(bucket["remaining_amount"])
            said = f"{left} left"
        else:  # rounded up: « 0% left » only when nothing is
            said = f"{math.ceil(round(left * 100, 9))}% left"
        parts.append(f"{window} {said}")
        if left <= 0:
            empty = True
            if reset:
                returns.append(datetime.fromisoformat(reset))
        elif reset:
            parts[-1] += f", resets {stamp(datetime.fromisoformat(reset))}"
    name = "antigravity/" + "-".join(group.get("name", "?").lower().split())
    detail = "; ".join(parts) or "no bucket"
    if empty:
        return name, OUT, f"{back(max(returns, default=None))}; {detail}"
    return name, OK if counted else UNKNOWN, detail


def read_antigravity(world):
    code, out, err = world.run(["agy", "usage", "--json"])
    if code == 127:
        return [("antigravity", ABSENT, "agy is not installed")]
    groups = ((load(out).get("command") or {}).get("data") or {}).get("groups") or []
    if groups:
        return [antigravity_group(group) for group in groups]
    said = re.search(f"Resets in ((?:{AMOUNT})+)", out + err)
    if said:
        return [("antigravity", OUT, back(world.now + duration(said[1])))]
    return [("antigravity", UNKNOWN, "no answer" if code == 124 else f"agy usage gave no quota (exit {code})")]


def read_grok(world):
    """The last turn of Grok's own log: the CLI exposes no remaining quota outside its interactive screen."""
    log, last = world.home / ".grok/logs/unified.jsonl", None
    if log.is_file():
        with log.open(errors="replace") as lines:
            for line in lines:
                if "shell.turn.inference_" not in line:
                    continue
                record = load(line)
                message, status = record.get("msg"), (record.get("ctx") or {}).get("status_code")
                if message == "shell.turn.inference_done":
                    last = (record.get("ts"), None)
                elif message == "shell.turn.inference_failed" and status in (402, 429):
                    last = (record.get("ts"), status)
    if last is None:
        absent = world.run(["grok", "--version"])[0] == 127
        return [("grok", ABSENT if absent else UNKNOWN, "no turn logged; run /usage inside grok")]
    when, status = last
    if status is None:
        return [("grok", OK, f"last turn answered {stamp(datetime.fromisoformat(when))} (remaining quota: /usage inside grok)")]
    return [("grok", OUT, f"back unknown; refused with {int(status)} on {stamp(datetime.fromisoformat(when))} (see /usage inside grok)")]


def read_codex(world):
    """The newest rate-limit record that has a window, from the session logs: nothing is requested."""
    files = world.home.glob(".codex/sessions/*/*/*/*.jsonl")
    for path in sorted(files, key=os.path.getmtime, reverse=True):
        newest = None
        with path.open(errors="replace") as lines:
            for line in lines:
                if '"rate_limits"' not in line:
                    continue
                record = load(line)
                limits = (record.get("payload") or {}).get("rate_limits") or {}
                windows = [w for w in (limits.get("primary"), limits.get("secondary")) if w]
                if windows:
                    newest = (record.get("timestamp", ""), windows)
        if newest:
            return [codex_line(world, *newest)]
    return [("codex", UNKNOWN, "no rate limits logged")]


def codex_line(world, seen, windows):
    parts, returns = [], []
    for window in windows:
        minutes, used = window["window_minutes"], window["used_percent"]
        reset = datetime.fromtimestamp(window["resets_at"], timezone.utc)
        name = f"{minutes // 1440} d" if minutes >= 1440 else f"{minutes // 60} h"
        if reset <= world.now:
            parts.append(f"{name} window reset {stamp(reset)}")
            continue
        parts.append(f"{name} {math.floor(round(used, 9))}% used, resets {stamp(reset)}")  # 100 only when full
        if used >= 100:
            returns.append(reset)
    detail = "; ".join(parts) + f" (logged {stamp(datetime.fromisoformat(seen))})"
    return ("codex", OUT, f"{back(max(returns))}; {detail}") if returns else ("codex", OK, detail)


def gemini_verdict(world, model, key):
    """(state, when it comes back or None, note, until when the verdict is reused or None) from one probe."""
    reuse = world.now + GEMINI_REUSE
    status, _, body = world.http(
        "POST", f"https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent",
        {"x-goog-api-key": key},
        b'{"contents":[{"parts":[{"text":"hi"}]}],"generationConfig":{"maxOutputTokens":1}}')
    if status == 200:
        return OK, None, "answered", reuse
    if status == 503:
        return DOWN, None, "high demand (503)", reuse
    if status == 0:  # nothing was spent: ask again next time
        return DOWN, None, refusal(status), None
    if status != 429:
        return UNKNOWN, None, refusal(status), reuse
    details = (load(body).get("error") or {}).get("details") or []
    quotas = [v.get("quotaId", "") for d in details for v in d.get("violations", [])]
    if any("PerDay" in quota for quota in quotas):
        midnight = next_midnight(world.now, ZoneInfo("America/Los_Angeles"))
        return OUT, midnight, "daily requests (429)", midnight
    delay = next((duration(d["retryDelay"]) for d in details if "retryDelay" in d), None)
    if delay is not None:
        when = world.now + delay
        note = "per-minute limit (429)" if quotas else "429 with a retry delay only"
        return OUT, when, note, min(reuse, when)
    return OUT, None, "429 without retry delay" if quotas else "429 without quota detail", reuse


def gemini_line(world, model, key, seen):
    """The model's line, from the verdict still valid in `seen` or from a probe, which is then kept there."""
    entry = None if world.fresh else seen.get(model)
    if entry and world.now < datetime.fromisoformat(entry["until"]):
        state, when = entry["state"], entry["back"] and datetime.fromisoformat(entry["back"])
        note = f"{entry['note']}, checked {stamp(datetime.fromisoformat(entry['at']))}"
    else:
        state, when, note, until = gemini_verdict(world, model, key)
        if until:  # without one, what was known stays
            seen[model] = {"state": state, "back": when and when.isoformat(), "note": note,
                           "at": world.now.isoformat(), "until": until.isoformat()}
    return f"gemini/{model}", state, f"{back(when)}; {note}" if state == OUT else note


def read_gemini(world):
    key = world.env.get("GEMINI_API_KEY")
    if not key:
        return [("gemini", ABSENT, "no GEMINI_API_KEY")]
    cache = world.home / ".cache/inkwell/quotas-gemini.json"
    seen = load(cache.read_text()) if cache.is_file() else {}
    lines = []
    try:
        for model in (world.env.get("GEMINI_MODELS") or GEMINI_DEFAULT).split():
            try:
                lines.append(gemini_line(world, model, key, seen))
            except Exception as error:  # one model's surprise must not hide the others
                lines.append((f"gemini/{model}", ERROR, failure(error)))
    finally:  # a model that fails must not lose the verdicts already paid for
        cache.parent.mkdir(parents=True, exist_ok=True)
        cache.write_text(json.dumps(seen))
    return lines


def read_openrouter(world):
    key = world.env.get("OPENROUTER_API_KEY")
    if not key:
        return [("openrouter", ABSENT, "no OPENROUTER_API_KEY")]
    answers = []
    for name in ("key", "credits"):
        status, _, body = world.http("GET", f"https://openrouter.ai/api/v1/{name}", {"Authorization": f"Bearer {key}"})
        if status != 200:
            return [("openrouter", DOWN, f"/{name}: {refusal(status)}")]
        answers.append(load(body).get("data") or {})
    own, account = answers
    # rounded: the difference of two floats must keep « exactly 0 » and its sign (+ 0.0 turns -0.0 into 0.0)
    left = round(account["total_credits"] - account["total_usage"], 6) + 0.0
    detail = f"credit left ${left:.2f}"
    cap = own.get("limit_remaining")
    if cap is not None:
        detail += f"; key cap left ${cap:.2f}"
    free = own.get("free_model_daily_requests") or {}
    if free:
        detail += f"; free requests left {int(free['remaining'])}/{int(free['limit'])} today"
    if left < 0:  # 402, free models included
        return [("openrouter", OUT, f"back unknown (add credit); {detail}")]
    if cap is not None and cap <= 0:
        return [("openrouter", OUT, f"back unknown (raise the key cap or wait for its reset); {detail}")]
    if left == 0 and free.get("remaining") == 0:
        return [("openrouter", OUT, f"{back(next_midnight(world.now, timezone.utc))}; {detail}")]
    return [("openrouter", OK, detail)]


def read_groq(world):
    key = world.env.get("GROQ_API_KEY")
    if not key:
        return [("groq", ABSENT, "no GROQ_API_KEY")]
    status, headers, _ = world.http(
        "POST", "https://api.groq.com/openai/v1/chat/completions", {"Authorization": f"Bearer {key}"},
        b'{"model":"openai/gpt-oss-120b","messages":[{"role":"user","content":"hi"}],"max_tokens":1}')
    if status == 429:
        delay = duration(headers.get("retry-after"))
        return [("groq", OUT, back(None if delay is None else world.now + delay))]
    if status != 200:
        return [("groq", DOWN, refusal(status))]
    reset = duration(headers.get("x-ratelimit-reset-requests"))
    detail = (f"requests left {int(headers['x-ratelimit-remaining-requests'])}/"
              f"{int(headers['x-ratelimit-limit-requests'])}")
    if reset is not None:
        detail += f", full again {stamp(world.now + reset)}"
    if "x-ratelimit-remaining-tokens" in headers:
        detail += (f"; tokens left {int(headers['x-ratelimit-remaining-tokens'])}/"
                   f"{int(headers['x-ratelimit-limit-tokens'])} a minute")
    return [("groq", OK, detail)]


def read_cloudflare(world):
    token, account = world.env.get("CLOUDFLARE_API_TOKEN"), world.env.get("CLOUDFLARE_ACCOUNT_ID")
    if not token or not account:
        return [("cloudflare", ABSENT, "no CLOUDFLARE_API_TOKEN and CLOUDFLARE_ACCOUNT_ID")]
    status, _, body = world.http(
        "POST", f"https://api.cloudflare.com/client/v4/accounts/{account}/ai/run/@cf/openai/gpt-oss-120b",
        {"Authorization": f"Bearer {token}"}, b'{"messages":[{"role":"user","content":"hi"}],"max_tokens":1}')
    if status == 200:
        return [("cloudflare", OK, "answered; no counter exposed, resets 00:00 UTC")]
    if status == 429:
        if any(error.get("code") == 3040 for error in load(body).get("errors") or []):  # no room, allowance untouched
            return [("cloudflare", DOWN, "capacity exceeded (429)")]
        return [("cloudflare", OUT, back(next_midnight(world.now, timezone.utc)))]
    return [("cloudflare", DOWN, refusal(status))]


def read_orca(world):
    return [("orca", UNKNOWN, "Orca exposes no quota; its workers spend the quota of the executor above")]


READERS = (("antigravity", read_antigravity), ("grok", read_grok), ("codex", read_codex), ("gemini", read_gemini),
           ("openrouter", read_openrouter), ("groq", read_groq), ("cloudflare", read_cloudflare), ("orca", read_orca))


def report(world):
    """(lines, failed): a reader that raises gives one error line naming the exception's type, never its text.

    The readers share nothing they write, so they run at once: one that waits does not delay the others."""
    def read(named):
        name, reader = named
        try:
            return reader(world)
        except Exception as error:  # one executor's surprise must not hide the others
            return [(name, ERROR, failure(error))]

    with ThreadPoolExecutor(len(READERS)) as pool:
        lines = [line for answer in pool.map(read, READERS) for line in answer]
    return lines, any(state == ERROR for _, state, _ in lines)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--fresh", action="store_true", help="probe Gemini again, ignoring the reused verdicts")
    parser.add_argument("--replay", metavar="FILE", help="answer from a recorded scenario, offline")
    args = parser.parse_args(argv)
    if args.replay:
        world = replay_world(args.replay, os.environ, args.fresh)
    else:
        world = World(os.environ, pathlib.Path.home(), datetime.now(timezone.utc), fresh=args.fresh)
    lines, failed = report(world)
    for name, state, detail in lines:
        print(f"{name:<34} {state:<15} {detail}")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
