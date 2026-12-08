# TM1: measure where the time goes, automatically, without slowing the work

Requirement W106 (the owner, 2026-12-08, 18:30): measure every step, all the time, so that one day we can choose
which lever makes the work faster; change nothing for now; think of every useful indicator; it must not slow the work,
it must be automatic, and the integrator must be able to fetch the data when needed. Rigour: **light** (tooling, no
peer bytes, no product code). Method v2 rule 12 (tooling on demonstrated gain) is met by the owner's explicit request;
the levers this data will inform are listed in the answer of 2026-12-08, 18:27 (parallelism, rigour per tier, scope,
paid models).

## Principles

1. **Read what already exists first.** Almost every step already leaves a timestamped trace. TM1 collects them after
   the fact; it adds an event only where nothing records the step today.
2. **Nothing on the critical path.** A new event is one appended JSON line (no network, no lock wait, no fsync), and
   any failure to write it is swallowed and counted: it never changes a command's exit code or output.
3. **Metadata only.** No prompt, message, diff or log content is stored: names, timestamps, durations, sizes, models,
   token counts, outcomes and block ids. Secrets cannot enter by construction (gitleaks still scans what is committed).
4. **Durable and outside the repository.** Raw data lives in `${XDG_STATE_HOME:-~/.local/state}/inkwell/metrics/`
   (shared by every worktree, survives a worktree's removal); a report can be written into `docs/` when a decision
   needs it.
5. **Incremental and idempotent.** Collection remembers what it has read (file offsets, last run ids); running it twice
   adds nothing. It runs on its own: after each push (`scripts/qpush.sh`), and on demand.

6. **History is kept.** Claude Code deletes session transcripts older than 30 days at start-up by default
   (`cleanupPeriodDays`); on 2026-12-08 the oldest one left was from 2026-11-08. The integrator set
   `cleanupPeriodDays = 3650` in `~/.claude/settings.json` that day (backup `settings.json.bak-2026-12-08-tm1`), and
   collection copies the metadata it needs, so a later deletion loses nothing.

Alternatives weighed:
- Claude Code's native OpenTelemetry export: metrics, a `claude_code.tool_result` event and, in beta, tool spans with
  the permission wait (<https://code.claude.com/docs/en/monitoring-usage>). Rejected for now: it needs a collector
  running all the time, and it covers Claude only. The transcripts carry the same timestamps.
- `ccusage` (<https://npmjs.com/package/ccusage>) and its kin (`cc-token-usage`, `ccusage-rs`) parse the same JSONL for
  tokens and cost, but know nothing of blocks, gates, heavy slots or CI. TM1 may call `ccusage --json` for the price
  tables rather than keep its own, if its numbers match a hand check on one session.

Prior art: DORA's four keys (lead time for changes, deployment frequency, change failure rate, time to restore) and
flow metrics (cycle time, WIP, flow efficiency = active time / elapsed time, Kersten 2018); SPACE (Forsgren et al.,
2021) warns against single-number productivity: TM1 reports distributions per block and tier, never one score.

## Sources

| Source | What it gives | Status |
|---|---|---|
| Claude Code transcripts (`~/.claude/projects/*inkwell*/*.jsonl`, subagent files) | each tool call (name, start, end), each subagent (type, model, effort, duration, tokens), token use per model, user message times | exists |
| Codex and opencode sessions, Orca workers and automation runs | executor, model, duration, outcome (quota refusals included) | exists |
| `git log` of every branch | commits per block id, timestamps, fix-after-merge, tooling share (rule 12) | exists |
| `gates/<lot>.json`, `gates/deferred.jsonl` | per criterion: duration, verdict, attempts, resume | exists [TM1] |
| GitHub Actions (`gh run list`, jobs) | job durations, queue time, conclusion, time `main` stays red | exists |
| `scripts/suite_cache.py` | cache hits and saved time | exists |
| OpenRouter credits, `scripts/llm.sh` | cost per call | exists |
| `scripts/heavy.sh` | wait for a slot, wait for an exclusive machine, run time, exit code, OOM kill | **new event** |
| `scripts/qpush.sh` | each push attempt: start, end, outcome, failing task | **new event** |
| `scripts/block_done.py` | each step of « done »: start, end, outcome | **new event** |

## Indicators (report: `mise run metrics -- --report [--since D] [--block ID] [--json]`)

- **Flow:** lead time per block (first trace to merge, then to green CI), by tier and size; time per phase (spec and
  model, gate freeze, implementation, /simplify, reviews, full gate, port and commit, push and CI); blocks and gates
  per week; work in progress; flow efficiency.
- **Waiting:** for a heavy slot, for an exclusive machine, for the local CI, for GitHub CI, for the owner's decision,
  the orchestrator idle while agents run.
- **Rework:** push attempts per block and their causes; gate runs per block and red causes; review rounds and findings;
  fixes after merge; superseded gates; time `main` is red and time to restore; flaky reruns.
- **Cost:** tokens and money per model, executor and block; share of work per tier (free, subscription, Sonnet, Opus,
  paid); quota refusals.
- **Proof cost:** time in formal checks, mutation, netsim, e2e, unit tests, per criterion and per block; cache savings.

Block attribution: the block id of the commit subject, worktree name, gate id or agent brief; unattributed time is
reported as such, never guessed.

## Gate `gates/TM1.toml` (light)

Named Python tests on fixtures for each collector (idempotence, metadata only: a fixture prompt with a planted secret
never reaches the store), a hook test proving that an unwritable store changes neither exit code nor output and adds
under 5 ms, `lint:env` for any new variable, the report run on the real data within its time cap, `pregate`.
