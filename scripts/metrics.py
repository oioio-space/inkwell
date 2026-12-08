#!/usr/bin/env python3
"""Where does the time go? Collects and reports the traces of the work (block TM1).

Usage: mise run metrics -- collect
       mise run metrics -- --report [--json] [--since YYYY-MM-DD] [--block ID] [--no-collect]

Plan: docs/plans/2026-12-08-tm1-time-metrics.md. Almost every step already leaves a timestamped trace; `collect` reads
them after the fact (Claude Code transcripts, Codex rollouts, opencode.db, Orca workers, git, gates/<lot>.json,
GitHub Actions runs) and keeps only METADATA: names, timestamps, durations, token counts, models, outcomes, and RAW
FACTS for attribution (the working folder and branch of each slice of work, and the block-id tokens that matched in a
tool call's path, command or agent description: the matched token only, never the text around it). No prompt, message,
diff or log text is ever stored. heavy.sh, qpush.sh and block_done.py, which leave no trace, append events to
events.jsonl through `emit` (shell twin: scripts/metrics-lib.sh).

Attribution to a block happens at REPORT time, by one resolver for every source (`Resolver`), so a better rule
re-attributes the whole history without re-reading a transcript.

The store, outside the repository and shared by every worktree: $INKWELL_METRICS_DIR, else
${XDG_STATE_HOME:-~/.local/state}/inkwell/metrics. Collection is incremental (an unchanged source is skipped through
one index; a live transcript is parsed from the byte offset it reached), idempotent, and exclusive (a second collect
exits at once). A source that disappears keeps its records: history survives Claude Code's transcript cleanup.
"""
import argparse
import bisect
import collections
import dataclasses
import fcntl
import hashlib
import json
import os
import re
import sqlite3
import subprocess
import sys
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import gate  # noqa: E402  (its LEDGER names the deferred-obligation file)

ROOT = Path(__file__).resolve().parent.parent
IDLE_GAP_S = 300  # a longer silence between two events of a session is not work
SLICE_S = 600  # work is cut in slices of at most this long, each attributed on its own
COMMIT_GRACE_S = 900  # a commit this soon after a slice still belongs to it
GH_REFRESH_S = 120
SUBPROCESS_TIMEOUT_S = 30
# Block ids here are deliberately looser than inventory.ID: any short letters, a digit, then word characters, since
# worktree and branch names, gate files and commit scopes all spell them differently (case included).
BLOCK_ID = re.compile(r"^[A-Za-z]{1,6}\d[\w-]*$")
SUBJECT = re.compile(r"^([a-z]+)\(([^)\s]+)\)!?:")
TOKEN = re.compile(r"\b[A-Z][A-Za-z]{0,5}\d[A-Za-z0-9]*(?:-\d[A-Za-z0-9]*)?\b|(?<=inkwell-)[A-Za-z]{1,6}\d\w*")
TOKEN_FIELDS = ("command", "file_path", "path", "description", "cwd", "notebook_path")
TOKEN_SCAN_CHARS = 2000


def store_dir():
    configured = os.environ.get("INKWELL_METRICS_DIR")
    if configured:
        return Path(configured)
    state = os.environ.get("XDG_STATE_HOME") or str(Path.home() / ".local/state")
    return Path(state) / "inkwell/metrics"


def emit(kind, **fields):
    """Appends one event line to events.jsonl; any failure is swallowed (a hook never changes the caller)."""
    try:
        try:
            fields.setdefault("cwd", os.getcwd())
        except OSError:
            pass
        line = json.dumps({"ts": time.time(), "kind": kind, **fields}, separators=(",", ":")) + "\n"
        d = store_dir()
        try:
            f = open(d / "events.jsonl", "a", encoding="utf-8")
        except FileNotFoundError:
            d.mkdir(parents=True, exist_ok=True)
            f = open(d / "events.jsonl", "a", encoding="utf-8")
        with f:
            f.write(line)
    except Exception:  # noqa: BLE001 - the hook must never raise
        pass


# ── attribution facts ─────────────────────────────────────────────────────────────────────────────────────────────


def valid_block(name):
    return name.upper() if name and BLOCK_ID.match(name) else None


def commit_fields(subject):
    """(type, block id) of a conventional commit subject such as « feat(PQ1d2b2a): … »; block None when absent."""
    m = SUBJECT.match(subject)
    if m:
        return m.group(1), valid_block(m.group(2))
    return re.split(r"[\s:(]", subject.strip(), maxsplit=1)[0][:12], None


def block_of_path(path):
    """Block id of a worktree folder named inkwell-<block>; the main checkout and Orca's own folders have none."""
    m = re.search(r"/inkwell-([^/]+?)/?$", (path or "").rstrip("/") + "/")
    return valid_block(m.group(1)) if m else None


def block_tokens(tool_input):
    """The block-id-looking tokens of a tool call's path, command or description (never the surrounding text)."""
    if not isinstance(tool_input, dict):
        return ()
    found = []
    for key in TOKEN_FIELDS:
        value = tool_input.get(key)
        if isinstance(value, str):
            found += [t.upper() for t in TOKEN.findall(value[:TOKEN_SCAN_CHARS])]
    return found


def to_epoch(text):
    return datetime.fromisoformat(text.replace("Z", "+00:00")).timestamp()


def digest(text):
    return hashlib.sha256(text.encode()).hexdigest()


class Slicer:
    """Cuts a stream of timestamped events into slices of work: a silence over IDLE_GAP_S, or SLICE_S of length, closes
    one. Each slice keeps its start, end, most common folder and branch and its most frequent block tokens. The state is
    plain JSON, so a live transcript resumes where it stopped."""

    def __init__(self, state=None):
        self.state = state or {"done": [], "cur": None, "last": None}

    def feed(self, at, cwd=None, branch=None, tokens=()):
        st = self.state
        cur = st["cur"]
        if cur and (at - st["last"] > IDLE_GAP_S or at - cur["s"] >= SLICE_S):
            st["done"].append(self.close(cur))
            cur = st["cur"] = None
        if cur is None:
            cur = st["cur"] = {"s": at, "e": at, "cwd": {}, "br": {}, "ids": {}}
        cur["e"] = max(cur["e"], at)
        st["last"] = at
        for key, value in (("cwd", cwd), ("br", branch)):
            if value:
                cur[key][value] = cur[key].get(value, 0) + 1
        for token in tokens:
            cur["ids"][token] = cur["ids"].get(token, 0) + 1

    @staticmethod
    def close(cur):
        top = lambda d: max(d, key=d.get) if d else None  # noqa: E731
        ids = sorted(cur["ids"], key=lambda t: (-cur["ids"][t], t))[:5]
        return {"s": round(cur["s"], 3), "e": round(cur["e"], 3), "cwd": top(cur["cwd"]), "branch": top(cur["br"]),
                "ids": ids}

    def slices(self):
        cur = self.state["cur"]
        return self.state["done"] + ([self.close(cur)] if cur else [])


def slices_seconds(slices):
    return round(sum(s["e"] - s["s"] for s in slices), 3)


# ── the store ─────────────────────────────────────────────────────────────────────────────────────────────────────


class Store:
    """The metrics folder: units (one JSON file per source) and one index {unit: [signature, records]}."""

    def __init__(self, path):
        self.path = Path(path)
        try:
            self.index = json.loads((self.path / "index.json").read_text(encoding="utf-8"))
        except (OSError, ValueError):
            self.index = {}
        self.index.setdefault("units", {})
        self.index.setdefault("meta", {})

    def unit_path(self, collector, source):
        return self.path / "units" / collector / (digest(source)[:20] + ".json")

    def read(self, collector, source):
        try:
            return json.loads(self.unit_path(collector, source).read_text(encoding="utf-8"))
        except (OSError, ValueError):
            return None

    def write_atomic(self, path, text):
        path.parent.mkdir(parents=True, exist_ok=True)
        fd, tmp = tempfile.mkstemp(dir=path.parent, prefix=".tmp-")
        try:
            with os.fdopen(fd, "w", encoding="utf-8") as f:
                f.write(text)
            os.replace(tmp, path)
        except BaseException:
            Path(tmp).unlink(missing_ok=True)
            raise

    def update(self, collector, source, sig, build):
        """Rewrites the unit of `source` from `build(old unit or None)` unless its signature is unchanged; 1 if so."""
        key = f"{collector}/{digest(source)[:20]}"
        if self.index["units"].get(key, [None])[0] == sig:
            return 0
        records = build(self.read(collector, source))
        self.write_atomic(self.unit_path(collector, source), json.dumps(
            {"source": source, "sig": sig, "records": records}, sort_keys=True, separators=(",", ":")))
        self.index["units"][key] = [sig, len(records)]
        return 1

    def save(self):
        self.write_atomic(self.path / "index.json", json.dumps(self.index, sort_keys=True, separators=(",", ":")))

    def counts(self):
        out = collections.Counter()
        for key, (_sig, n) in self.index["units"].items():
            out[key.split("/", 1)[0]] += n
        return dict(out)


def load_records(path):
    """{collector: [record]} of everything collected."""
    out = collections.defaultdict(list)
    for unit_file in sorted((Path(path) / "units").glob("*/*.json")):
        try:
            out[unit_file.parent.name].extend(json.loads(unit_file.read_text(encoding="utf-8"))["records"])
        except (OSError, ValueError, KeyError):
            continue
    return out


def load_events(path):
    events = []
    try:
        with open(Path(path) / "events.jsonl", encoding="utf-8", errors="replace") as f:
            for line in f:
                try:
                    events.append(json.loads(line))
                except ValueError:
                    continue
    except OSError:
        pass
    return events


def file_sig(path):
    st = path.stat()
    return f"{st.st_size}:{st.st_mtime_ns}"


def collect_files(store, name, paths, records_for, extra_sig=None):
    """One unit per file: skipped when its signature (size, mtime and `extra_sig(path)`) is unchanged."""
    n = 0
    for path in paths:
        try:
            sig = file_sig(path) + (extra_sig(path) if extra_sig else "")
        except OSError:
            continue
        n += store.update(name, str(path), sig, lambda old, p=path: records_for(old, p))
    return n


def merge_by_id(old, fresh, id_of):
    """Records of an earlier collection kept, those of this one replacing them by id, in id order."""
    merged = {id_of(r): r for r in (old or {}).get("records", [])}
    merged.update({id_of(r): r for r in fresh})
    return [merged[k] for k in sorted(merged)]


# ── collectors ────────────────────────────────────────────────────────────────────────────────────────────────────

TOKEN_KEYS = (("in", "input_tokens"), ("out", "output_tokens"), ("cache_read", "cache_read_input_tokens"),
              ("cache_write", "cache_creation_input_tokens"))


def fresh_claude_state():
    return {"offset": 0, "session": None, "first": None, "last": None, "users": [], "tools": [], "open": {},
            "usage": {}, "efforts": {}, "slicer": None}


def feed_claude(state, slicer, line):
    """Folds one transcript line into the state (a cheap substring test comes before the JSON parse)."""
    if b'"assistant"' not in line and b'"user"' not in line:
        return
    try:
        d = json.loads(line)
    except ValueError:
        return
    kind = d.get("type")
    if kind not in ("assistant", "user") or "timestamp" not in d:
        return
    at = to_epoch(d["timestamp"])
    state["session"] = state["session"] or d.get("sessionId")
    state["first"] = at if state["first"] is None else min(state["first"], at)
    state["last"] = at if state["last"] is None else max(state["last"], at)
    msg = d.get("message") or {}
    content = msg.get("content")
    tokens = []
    if kind == "assistant":
        if d.get("effort"):
            state["efforts"][d["effort"]] = state["efforts"].get(d["effort"], 0) + 1
        if msg.get("id") and msg.get("usage"):
            u = msg["usage"]
            state["usage"][msg["id"]] = [msg.get("model")] + [int(u.get(long) or 0) for _, long in TOKEN_KEYS]
        for block in content if isinstance(content, list) else ():
            if block.get("type") == "tool_use":
                state["open"][block["id"]] = [block.get("name", "?"), at]
                tokens += block_tokens(block.get("input"))
    elif isinstance(content, str):
        state["users"].append(at)
    elif isinstance(content, list):
        results = [b for b in content if b.get("type") == "tool_result"]
        for block in results:
            name, began = state["open"].pop(block.get("tool_use_id"), (None, None))
            if name:
                state["tools"].append([name, began, round(at - began, 3)])
        if not results and any(b.get("type") == "text" for b in content):
            state["users"].append(at)
    slicer.feed(at, d.get("cwd"), d.get("gitBranch"), tokens)


def read_claude(path, old):
    """The state of a transcript after reading what was appended since `old` (the file only grows)."""
    records = (old or {}).get("records") or []
    state = records[0].get("_p") if records else None
    if not state or path.stat().st_size < state["offset"]:
        state = fresh_claude_state()
    slicer = Slicer(state["slicer"])
    with open(path, "rb") as f:
        f.seek(state["offset"])
        for raw in f:
            if not raw.endswith(b"\n"):
                break  # a line still being written
            state["offset"] += len(raw)
            feed_claude(state, slicer, raw)
    state["slicer"] = slicer.state
    return state, slicer.slices()


def claude_records(path, old, meta=None):
    state, slices = read_claude(path, old)
    if state["first"] is None:
        return []
    models = {}
    for model, *counts in state["usage"].values():
        if not model or model.startswith("<"):
            continue
        m = models.setdefault(model, {"calls": 0, **{short: 0 for short, _ in TOKEN_KEYS}})
        m["calls"] += 1
        for (short, _), n in zip(TOKEN_KEYS, counts):
            m[short] += n
    common = dict(collector="claude", session=state["session"], ts=state["first"], first=state["first"],
                  last=state["last"], active_s=slices_seconds(slices), slices=slices, models=models, _p=state)
    if meta is None:
        return [dict(common, k="session", project=path.parent.name, users=state["users"], tools=state["tools"],
                     efforts=state["efforts"])]
    efforts = state["efforts"]
    tokens = {k: sum(m[k] for m in models.values()) for k, _ in TOKEN_KEYS}
    return [dict(common, k="subagent", agent_type=meta.get("agentType"), model=meta.get("model"),
                 effort=max(efforts, key=efforts.get) if efforts else None, dur_s=round(state["last"] - state["first"], 3),
                 tokens=tokens, parent=path.parent.parent.name)]


def read_meta(path):
    try:
        return json.loads(path.with_suffix(".meta.json").read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}


def meta_mtime(path):
    try:
        return str(path.with_suffix(".meta.json").stat().st_mtime_ns)
    except OSError:
        return "-"


def collect_claude(store, projects):
    files = sorted(projects.glob("*inkwell*/**/*.jsonl"))
    return (collect_files(store, "claude", [p for p in files if "subagents" not in p.parts],
                          lambda old, p: claude_records(p, old))
            + collect_files(store, "claude", [p for p in files if "subagents" in p.parts],
                            lambda old, p: claude_records(p, old, read_meta(p)), extra_sig=meta_mtime))


def git_lines(repo, *args):
    p = subprocess.run(["git", "-C", str(repo), *args], capture_output=True, text=True, timeout=SUBPROCESS_TIMEOUT_S)
    return p.stdout.splitlines() if p.returncode == 0 else []


def collect_git(store, repo):
    sig = digest("\n".join(git_lines(repo, "for-each-ref", "--format=%(objectname)")))

    def build(_old):
        records = []
        for line in git_lines(repo, "log", "--all", "--source", "--format=%H%x09%ct%x09%S%x09%s"):
            sha, ts, ref, subject = (line.split("\t", 3) + ["", "", ""])[:4]
            kind, block = commit_fields(subject)
            records.append(dict(collector="git", k="commit", sha=sha, ts=int(ts), type=kind, block=block,
                                ref=re.sub(r"^refs/(heads|remotes/[^/]+)/", "", ref)))
        return sorted(records, key=lambda r: (r["ts"], r["sha"]))

    return store.update("git", str(Path(repo).resolve()), sig, build)


def gate_records(_old, path):
    doc = json.loads(path.read_text(encoding="utf-8"))
    rows = doc.get("criteria", []) if isinstance(doc, dict) else []
    stamp = path.stat().st_mtime
    return [dict(collector="gates", k="criterion", lot=doc.get("lot", path.stem), block=valid_block(path.stem),
                 criterion=c.get("id"), status=c.get("status"), exit_code=c.get("exit_code"),
                 duration_s=round(float(c.get("duration_seconds") or 0), 3), ts=stamp)
            for c in rows if isinstance(c, dict)]


def deferred_records(_old, path):
    rows = []
    for line in path.read_text(encoding="utf-8").splitlines():
        try:
            r = json.loads(line)
        except ValueError:
            continue
        rows.append(dict(collector="gates", k="deferred", lot=r.get("lot"), from_gate=r.get("from_gate"),
                         block=valid_block(r.get("lot")), ts=iso_epoch(r.get("date")), closed=iso_epoch(r.get("closed_date"))))
    return rows


def iso_epoch(text):
    try:
        return to_epoch(text) if text else None
    except ValueError:
        return None


def collect_gates(store, gates):
    gates = Path(gates)
    ledger = gates.parent / gate.LEDGER
    done = collect_files(store, "gates", sorted(gates.glob("*.json")), gate_records)
    return done + (collect_files(store, "gates", [ledger], deferred_records) if ledger.is_file() else 0)


def collect_github(store, runs):
    """`runs`: the list `gh run list --json …` returns. Runs older than gh's page stay from earlier collections."""
    def one(r):
        created, started, updated = (iso_epoch(r.get(k)) for k in ("createdAt", "startedAt", "updatedAt"))
        done = r.get("status") == "completed"
        return dict(collector="github", k="run", id=r["databaseId"], branch=r.get("headBranch"), event=r.get("event"),
                    workflow=r.get("workflowName"), status=r.get("status"), conclusion=r.get("conclusion") or None,
                    ts=created, queue_s=round(started - created, 3) if started and created else None,
                    dur_s=round(updated - started, 3) if done and started and updated else None)

    return store.update("github", "runs", digest(json.dumps(runs, sort_keys=True)),
                        lambda old: merge_by_id(old, [one(r) for r in runs], lambda r: r["id"]))


def codex_records(_old, path):
    slicer = Slicer()
    users, turns, usage, tokens = [], [], {}, ()
    session = cwd = branch = model = effort = None
    outcome = "ok"
    with open(path, encoding="utf-8", errors="replace") as f:
        for line in f:
            try:
                d = json.loads(line)
            except ValueError:
                continue
            kind, payload, tokens = d.get("type"), d.get("payload") or {}, ()
            try:
                at = to_epoch(d["timestamp"])
            except (KeyError, ValueError):
                continue
            if kind == "session_meta":
                session, cwd = payload.get("id"), payload.get("cwd")
                branch = (payload.get("git") or {}).get("branch")
            elif kind == "turn_context":
                model, effort = payload.get("model") or model, payload.get("effort") or effort
            elif kind == "response_item" and payload.get("type") in ("custom_tool_call", "function_call"):
                tokens = block_tokens({"command": str(payload.get("input") or payload.get("arguments") or "")})
            elif kind == "event_msg":
                sub = payload.get("type")
                if sub == "user_message":
                    users.append(at)
                elif sub == "token_count" and (payload.get("info") or {}).get("total_token_usage"):
                    u = payload["info"]["total_token_usage"]
                    usage = {"in": u.get("input_tokens", 0), "out": u.get("output_tokens", 0),
                             "cache_read": u.get("cached_input_tokens", 0)}
                elif sub == "task_complete":
                    turns.append(round((payload.get("duration_ms") or 0) / 1000, 3))
                    err = payload.get("error")
                    if err and "usage_limit" in str(err.get("codex_error_info", "") if isinstance(err, dict) else ""):
                        outcome = "quota"
                    elif err and outcome != "quota":
                        outcome = "error"
            slicer.feed(at, cwd, branch, tokens)
    slices = slicer.slices()
    if not slices:
        return []
    return [dict(collector="codex", k="session", session=session, ts=slices[0]["s"], first=slices[0]["s"],
                 last=slices[-1]["e"], active_s=slices_seconds(slices), slices=slices, model=model, effort=effort,
                 users=users, turns_s=turns, outcome=outcome, tokens=usage)]


def collect_codex(store, sessions):
    return collect_files(store, "codex", sorted(Path(sessions).glob("**/rollout-*.jsonl")), codex_records)


def collect_orca(store, text, now=None):
    """`text`: the output of `orca orchestration worker-list --json`. first_seen is kept from the first sighting."""
    try:
        workers = json.loads(text)["result"]["workers"]
    except (ValueError, KeyError, TypeError):
        return 0
    seen_at = time.time() if now is None else now

    def build(old):
        first = {r["dispatch"]: r["first_seen"] for r in (old or {}).get("records", [])}
        fresh = []
        for w in workers:
            workspace = str(w.get("workspace", "")).rpartition("::")[2]
            seen = first.get(w["dispatchId"], seen_at)
            fresh.append(dict(collector="orca", k="worker", dispatch=w["dispatchId"], task=w.get("taskId"),
                              state=w.get("state"), liveness=w.get("liveness"), cwd=workspace, first_seen=seen, ts=seen))
        return merge_by_id(old, fresh, lambda r: r["dispatch"])

    return store.update("orca", "workers", digest(json.dumps(workers, sort_keys=True)), build)


def opencode_record(r):
    sid, directory, agent, model, cost, t_in, t_out, t_reason, t_cr, t_cw, created, updated = r
    try:
        parsed = json.loads(model) if model else None
        model = (parsed.get("modelID") or parsed.get("id")) if isinstance(parsed, dict) else model
    except ValueError:
        pass
    first, last = created / 1000, updated / 1000
    slices = [{"s": first, "e": max(first, last), "cwd": directory, "branch": None, "ids": []}]
    return dict(collector="opencode", k="session", session=sid, ts=first, first=first, last=last,
                active_s=slices_seconds(slices), slices=slices, agent=agent, model=model, cost=cost or 0,
                tokens={"in": t_in, "out": t_out, "reasoning": t_reason, "cache_read": t_cr, "cache_write": t_cw})


def collect_opencode(store, db):
    try:
        con = sqlite3.connect(f"file:{db}?mode=ro", uri=True, timeout=2)
        try:
            count, newest = con.execute("select count(*), coalesce(max(time_updated), 0) from session").fetchone()

            def build(_old):
                return [opencode_record(r) for r in con.execute(
                    "select id, directory, agent, model, cost, tokens_input, tokens_output, tokens_reasoning, "
                    "tokens_cache_read, tokens_cache_write, time_created, time_updated from session order by id")]

            return store.update("opencode", str(db), f"{count}:{newest}", build)
        finally:
            con.close()
    except sqlite3.Error:
        return 0


@dataclasses.dataclass
class Sources:
    """Where each collector reads; a None source is skipped."""
    claude: Path | None = None
    codex: Path | None = None
    opencode: Path | None = None
    repo: Path | None = None
    gates: Path | None = None
    gh_runs: list | None = None
    orca_text: str | None = None


def run_text(cmd, cwd=None):
    try:
        p = subprocess.run(cmd, capture_output=True, text=True, timeout=SUBPROCESS_TIMEOUT_S, cwd=cwd)
    except (OSError, subprocess.SubprocessError):
        return None
    return p.stdout if p.returncode == 0 else None


def fetch_gh():
    out = run_text(["gh", "run", "list", "--limit", "100", "--json",
                    "databaseId,headBranch,event,status,conclusion,createdAt,startedAt,updatedAt,workflowName"], ROOT)
    try:
        return json.loads(out) if out else None
    except ValueError:
        return None


def real_sources(store):
    """The machine's sources; gh and orca are asked concurrently, and gh not again within GH_REFRESH_S of its last fetch."""
    home = Path.home()
    fresh_gh = time.time() - store.index["meta"].get("gh_fetched", 0) < GH_REFRESH_S
    with ThreadPoolExecutor(max_workers=2) as pool:
        gh = None if fresh_gh else pool.submit(fetch_gh)
        orca = pool.submit(run_text, ["orca", "orchestration", "worker-list", "--json"])
        runs, orca_text = (gh.result() if gh else None), orca.result()
    if runs is not None:
        store.index["meta"]["gh_fetched"] = time.time()
    return Sources(claude=home / ".claude/projects", codex=home / ".codex/sessions",
                   opencode=home / ".local/share/opencode/opencode.db", repo=ROOT, gates=ROOT / "gates",
                   gh_runs=runs, orca_text=orca_text)


def collect_all(store, src):
    """Runs every collector on its source; returns {collector: units rewritten}."""
    done = {}
    for name, source, fn in (("claude", src.claude, collect_claude), ("codex", src.codex, collect_codex),
                             ("opencode", src.opencode, collect_opencode), ("git", src.repo, collect_git),
                             ("gates", src.gates, collect_gates), ("github", src.gh_runs, collect_github),
                             ("orca", src.orca_text, collect_orca)):
        if source is None or (isinstance(source, Path) and not source.exists()):
            continue
        done[name] = fn(store, source)
    store.save()
    return done


def collect_locked(path, sources=None):
    """collect_all under an exclusive lock: None when another collection holds it (this one is then not needed)."""
    path = Path(path)
    path.mkdir(parents=True, exist_ok=True)
    with open(path / "collect.lock", "w") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            return None
        store = Store(path)
        return store, collect_all(store, sources or real_sources(store))


# ── report ────────────────────────────────────────────────────────────────────────────────────────────────────────


class Resolver:
    """The one rule that names the block of a slice of work, for every source, in this order: (1) the block of the
    commits made on the slice's branch while it ran or just after, (2) the worktree or branch named by its folder,
    (3) the block tokens seen in its tool calls that name a known block."""

    def __init__(self, known, commits):
        self.known = known
        self.commits = sorted(commits, key=lambda c: c["ts"])
        self.times = [c["ts"] for c in self.commits]

    def __call__(self, sl):
        branch = sl.get("branch")
        if branch:
            lo, hi = bisect.bisect_left(self.times, sl["s"]), bisect.bisect_right(self.times, sl["e"] + COMMIT_GRACE_S)
            votes = collections.Counter(c["block"] for c in self.commits[lo:hi] if c["block"] and c.get("ref") == branch)
            if votes:
                return votes.most_common(1)[0][0]
        named = block_of_path(sl.get("cwd"))
        if named:
            return named
        named = valid_block((branch or "").rpartition("/")[2])
        if named in self.known:
            return named
        return next((t for t in sl.get("ids", []) if t in self.known), None)


def union_seconds(spans):
    total, end = 0.0, None
    for s, e in sorted(spans):
        if end is None or s > end:
            total, end = total + (e - s), e
        elif e > end:
            total, end = total + (e - end), e
    return round(total, 3)


def dist(values):
    """A distribution, never one score: count, p50, p90, max (nearest rank)."""
    v = sorted(x for x in values if x is not None)
    if not v:
        return {"n": 0, "p50": None, "p90": None, "max": None}
    rank = lambda q: v[min(len(v) - 1, max(0, -(-len(v) * q // 100) - 1))]  # noqa: E731
    return {"n": len(v), "p50": round(rank(50), 3), "p90": round(rank(90), 3), "max": round(v[-1], 3)}


def tier(model):
    m = (model or "").lower()
    return next((t for t in ("opus", "sonnet", "haiku") if t in m), "other")


def proof_class(criterion):
    c = (criterion or "").lower()
    return next((k for k in ("formal", "mutation", "netsim", "e2e", "fuzz", "bench", "lint", "test") if k in c), "other")


def sum_tokens(into, tokens):
    for k, v in tokens.items():
        into[k] = into.get(k, 0) + (v or 0)


def event_block(e):
    return valid_block(e.get("block")) or block_of_path(e.get("cwd"))


def build_report(path, since=None, block=None):
    recs, events = load_records(path), load_events(path)
    block = block.upper() if block else None
    in_window = lambda ts, blk: (since is None or (ts or 0) >= since) and (block is None or blk == block)  # noqa: E731
    known = ({r["block"] for r in recs.get("gates", []) if r.get("block")}
             | {c["block"] for c in recs.get("git", []) if c["block"]})
    resolve = Resolver(known, recs.get("git", []))

    # Every slice of work, attributed once. A record's own block is the one holding most of its time.
    items, record_block = [], {}
    for r in (r for c in ("claude", "codex", "opencode") for r in recs.get(c, [])):
        source = "claude-subagent" if r["k"] == "subagent" else r["collector"]
        weight = collections.Counter()
        for sl in r["slices"]:
            blk = resolve(sl)
            weight[blk] += sl["e"] - sl["s"]
            items.append(dict(source=source, s=sl["s"], e=sl["e"], block=blk))
        known_weight = {b: w for b, w in weight.items() if b}
        record_block[id(r)] = max(known_weight, key=known_weight.get) if known_weight else None
    items = [i for i in items if in_window(i["s"], i["block"])]
    mine = lambda r: in_window(r["ts"], record_block.get(id(r)))  # noqa: E731
    sessions = [r for c in ("claude", "codex", "opencode") for r in recs.get(c, []) if r["k"] == "session" and mine(r)]
    subagents = [r for r in recs.get("claude", []) if r["k"] == "subagent" and mine(r)]
    commits = [r for r in recs.get("git", []) if in_window(r["ts"], r["block"])]
    criteria = [r for r in recs.get("gates", []) if r["k"] == "criterion" and in_window(r["ts"], r["block"])]
    runs = [r for r in recs.get("github", []) if block is None and in_window(r["ts"], None)]
    orca = [r for r in recs.get("orca", []) if in_window(r["ts"], block_of_path(r["cwd"]))]
    mine_event = lambda e: in_window(e["ts"], event_block(e))  # noqa: E731
    heavy = [e for e in events if e.get("kind") == "heavy" and mine_event(e)]
    pushes = [e for e in events if e.get("kind") == "push" and mine_event(e)]
    done_ev = [e for e in events if e.get("kind") == "done" and mine_event(e)]

    # flow: wall-clock active time is the union of a block's intervals, agent time the sum
    per_block = {}
    for i in items:
        if i["block"]:
            b = per_block.setdefault(i["block"], dict(first=i["s"], last=i["e"], spans=[], agent_s=0.0, subagent_s=0.0,
                                                      commits=0, types={}))
            b["first"], b["last"] = min(b["first"], i["s"]), max(b["last"], i["e"])
            b["spans"].append((i["s"], i["e"]))
            b["subagent_s" if i["source"] == "claude-subagent" else "agent_s"] += i["e"] - i["s"]
    for c in commits:
        if c["block"]:
            b = per_block.setdefault(c["block"], dict(first=c["ts"], last=c["ts"], spans=[], agent_s=0.0, subagent_s=0.0,
                                                      commits=0, types={}))
            b["first"], b["last"] = min(b["first"], c["ts"]), max(b["last"], c["ts"])
            b["commits"] += 1
            b["types"][c["type"]] = b["types"].get(c["type"], 0) + 1
    for b in per_block.values():
        b["lead_s"] = round(b["last"] - b["first"], 3)
        b["active_s"] = union_seconds(b.pop("spans"))
        b["agent_s"], b["subagent_s"] = round(b["agent_s"], 3), round(b["subagent_s"], 3)
        b["flow_efficiency"] = round(b["active_s"] / b["lead_s"], 3) if b["lead_s"] > 0 else None
    weeks = collections.Counter(datetime.fromtimestamp(c["ts"], timezone.utc).strftime("%G-W%V") for c in commits)
    newest = max((b["last"] for b in per_block.values()), default=0)
    flow = dict(blocks=per_block, lead_time_s=dist(b["lead_s"] for b in per_block.values()),
                active_s=dist(b["active_s"] for b in per_block.values()),
                agent_s=dist(b["agent_s"] for b in per_block.values()),
                flow_efficiency=dist(b["flow_efficiency"] for b in per_block.values()),
                commits_per_week=dict(sorted(weeks.items())),
                work_in_progress=sum(1 for b in per_block.values() if newest - b["last"] <= 7 * 86400))

    # waiting
    calls = collections.defaultdict(list)
    for s in sessions:
        for name, _at, took in s.get("tools", []):
            calls[name].append(took)
    push_spans, started = [], None
    for e in sorted(pushes, key=lambda e: e["ts"]):
        if e.get("phase") == "start":
            started = e["ts"]
        elif started is not None:
            push_spans.append(e["ts"] - started)
            started = None
    waiting = dict(heavy_slot_wait_s=dist(e["wait_s"] for e in heavy if not e.get("exclusive")),
                   exclusive_wait_s=dist(e["wait_s"] for e in heavy if e.get("exclusive")),
                   local_push_s=dist(push_spans),
                   github_queue_s=dist(r["queue_s"] for r in runs), github_run_s=dist(r["dur_s"] for r in runs),
                   tool_call_s={n: dist(v) for n, v in sorted(calls.items(), key=lambda kv: -sum(kv[1]))[:12]})

    # rework
    red, red_since = [], None
    for r in sorted((r for r in runs if r["branch"] == "main" and r["status"] == "completed"), key=lambda r: r["ts"]):
        if r["conclusion"] == "success":
            if red_since is not None:
                red.append(r["ts"] - red_since)
                red_since = None
        elif red_since is None:
            red_since = r["ts"]
    failed = [c for c in criteria if c["status"] not in ("pass", "passed", None)]
    ends = [e for e in pushes if e.get("phase") == "end"]
    rework = dict(push_attempts=len(ends), push_outcomes=dict(collections.Counter(e.get("outcome") for e in ends)),
                  push_failing_task=dict(collections.Counter(e["failing_task"] for e in ends if e.get("failing_task"))),
                  gate_criteria_failed=len(failed),
                  gate_criteria_failed_by_block=dict(collections.Counter(c["block"] or "?" for c in failed)),
                  fix_commits_by_block=dict(collections.Counter(c["block"] for c in commits if c["type"] == "fix" and c["block"])),
                  main_red_s=dist(red), main_still_red=red_since is not None,
                  worker_states=dict(collections.Counter(w["state"] for w in orca)))

    # cost
    by_model = {}
    for r in sessions + subagents:
        for model, m in r.get("models", {}).items():
            sum_tokens(by_model.setdefault(model, {}), m)
        if r["collector"] != "claude":
            sum_tokens(by_model.setdefault(r.get("model") or "?", {}), r.get("tokens", {}))
    tiers = collections.Counter()
    for r in sessions + subagents:
        for model, m in r.get("models", {}).items():
            tiers[tier(model)] += m["calls"]
    executors = collections.Counter()
    for i in items:
        if i["source"] != "claude-subagent":
            executors[i["source"]] += i["e"] - i["s"]
    cost = dict(tokens_by_model=by_model, active_s_by_executor={k: round(v, 3) for k, v in executors.items()},
                claude_calls_by_tier=dict(tiers),
                opencode_cost_usd=round(sum(r.get("cost", 0) for r in sessions if r["collector"] == "opencode"), 4),
                quota_refusals=sum(1 for r in sessions if r.get("outcome") == "quota"),
                subagents=dict(collections.Counter(f"{a['agent_type']}/{a['model']}/{a['effort']}" for a in subagents)),
                subagent_s=dist(a["dur_s"] for a in subagents))

    # proof cost
    classes, by_lot = collections.defaultdict(list), collections.defaultdict(float)
    for c in criteria:
        classes[proof_class(c["criterion"])].append(c["duration_s"])
        by_lot[(c["lot"] or "?").upper()] += c["duration_s"]
    steps, opened = [], {}
    for e in sorted(done_ev, key=lambda e: e["ts"]):
        key = (event_block(e), e.get("step"))
        if e.get("phase") == "start":
            opened[key] = e["ts"]
        elif key in opened:
            steps.append((e.get("step"), e["ts"] - opened.pop(key)))
    proof = dict(gate_criterion_s_by_class={k: dist(v) for k, v in sorted(classes.items())},
                 gate_total_s_by_lot=dist(by_lot.values()), gate_total_s=round(sum(by_lot.values()), 3),
                 done_step_s={str(k): dist([t for s, t in steps if s == k]) for k in sorted({s for s, _ in steps}, key=str)},
                 heavy_run_s=dist(e["run_s"] for e in heavy))

    # coverage: how much of each source's active time the resolver could name
    coverage = {}
    for source in sorted({i["source"] for i in items}):
        got = [i for i in items if i["source"] == source]
        named = sum(i["e"] - i["s"] for i in got if i["block"])
        total = sum(i["e"] - i["s"] for i in got)
        coverage[source] = dict(attributed_s=round(named, 3), unattributed_s=round(total - named, 3),
                                share=round(named / total, 3) if total else None)
    if orca:
        named = sum(1 for w in orca if block_of_path(w["cwd"]))
        coverage["orca"] = dict(workers=len(orca), attributed=named, unattributed=len(orca) - named)
    own = [i for i in items if i["source"] != "claude-subagent"]
    sources = {c: len(v) for c, v in recs.items()}
    sources["events"] = len(events)
    return dict(since=since, block=block, flow=flow, waiting=waiting, rework=rework, cost=cost, proof_cost=proof,
                unattributed_s=round(sum(i["e"] - i["s"] for i in own if not i["block"]), 3),
                attributed_s=round(sum(i["e"] - i["s"] for i in own if i["block"]), 3), coverage=coverage,
                sources=sources)


def fmt(v):
    return f"{v:.1f}" if isinstance(v, float) else str(v)


def is_dist(v):
    return isinstance(v, dict) and {"n", "p50", "p90", "max"} <= v.keys()


def lines_of(value, indent):
    pad = "  " * indent
    for k, v in value.items():
        if is_dist(v):
            yield f"{pad}{k}: n={v['n']} p50={fmt(v['p50'])} p90={fmt(v['p90'])} max={fmt(v['max'])}"
        elif isinstance(v, dict):
            if v:
                yield f"{pad}{k}:"
                yield from lines_of(v, indent + 1)
        else:
            yield f"{pad}{k}: {fmt(v)}"


def render(report):
    out = []
    flow = dict(report["flow"])
    blocks = sorted(flow.pop("blocks").items(), key=lambda kv: -kv[1]["lead_s"])[:15]
    for title, key in (("Flow", "flow"), ("Waiting", "waiting"), ("Rework", "rework"), ("Cost", "cost"),
                       ("Proof cost", "proof_cost")):
        out.append(title)
        out.extend(lines_of(flow if key == "flow" else report[key], 1))
        if key == "flow":
            out.append("  longest blocks (lead time, wall-clock active, agent time, commits):")
            out.extend(f"    {name}: lead {fmt(b['lead_s'])} s, active {fmt(b['active_s'])} s, agent {fmt(b['agent_s'])} s, "
                       f"{b['commits']} commits" for name, b in blocks)
        out.append("")
    out.append("Unattributed")
    out.append(f"  unattributed_s: {fmt(report['unattributed_s'])} (attributed {fmt(report['attributed_s'])})")
    out.extend(lines_of({"coverage": report["coverage"]}, 1))
    out.append("Sources")
    out.append("  " + ", ".join(f"{k}={v}" for k, v in sorted(report["sources"].items())))
    return "\n".join(out) + "\n"


def main(argv=None):
    ap = argparse.ArgumentParser(description="Collect and report where the time goes (block TM1).")
    ap.add_argument("command", nargs="?", choices=["collect", "report"])
    ap.add_argument("--report", action="store_true", help="print the report (it collects first; see --no-collect)")
    ap.add_argument("--json", action="store_true", help="the report as JSON")
    ap.add_argument("--since", help="only records from this date (YYYY-MM-DD, UTC)")
    ap.add_argument("--block", help="only records of this block id")
    ap.add_argument("--no-collect", action="store_true", help="report what is stored, without collecting first")
    a = ap.parse_args(argv)
    path = store_dir()
    if a.command == "collect":
        began = time.monotonic()
        got = collect_locked(path)
        if got is None:
            print("another collection is running; nothing to do")
            return 0
        store, done = got
        counts = store.counts()
        for name in sorted(counts):
            print(f"{name}: {counts[name]} records, {done.get(name, 0)} units rewritten")
        print(f"collected into {path} in {time.monotonic() - began:.1f} s")
        return 0
    if not (a.report or a.command == "report"):
        ap.error("give `collect` or --report")
    if not a.no_collect:
        collect_locked(path)  # cheap once incremental; skipped when another collection is running
    since = datetime.fromisoformat(a.since).replace(tzinfo=timezone.utc).timestamp() if a.since else None
    report = build_report(path, since, a.block)
    print(json.dumps(report, indent=1, sort_keys=True) if a.json else render(report), end="\n" if a.json else "")
    return 0


if __name__ == "__main__":
    sys.exit(main())
