# QT1 — `mise run quotas` reads each executor's live state

Block QT1 (light, tooling; W110, 2026-12-14). Gate: `gates/QT1.toml`. All observations are of 2026-12-29.

## Need

The owner asked to monitor the executors' quotas (W110). What the base (main 5633ddce) does:

1. **Stale dates.** `scripts/quotas.toml`, read through `QUOTAS_FILE`, still says « codex 2026-11-12 08:41 » and
   « antigravity 2026-11-14 16:21 », both « quota back ». A date written by hand is wrong as soon as it passes.
2. **Codex is unreadable.** The script takes the last rate-limit record of the newest session log. That record now has
   `limit_id: premium` with `primary: null` and `secondary: null`; the script's own Python part, replayed alone, ends in
   `TypeError: 'NoneType' object is not subscriptable`, which the script prints as « codex rate limits unreadable ».
   The record 13 s earlier holds the answer: 100 % of a 43 200 min window, back 2027-01-16. It also names the windows
   « 5 h » and « week » whatever their length.
3. **Executors missing.** Antigravity has only the static date, Grok is absent, Gemini is one model
   (`GEMINI_MODEL`), Orca is not mentioned.

Live today: Groq (response headers), OpenRouter (`/key`, `/credits`), Cloudflare (status only), one Gemini model.

## Research

Sources consulted 2026-12-29; one real probe per executor, none printing a key.

| Executor | How it reports | Evidence | Costs quota |
| --- | --- | --- | --- |
| Antigravity | `agy usage --json` (agy 1.6.4): `command.data.groups[].buckets[]` with `window`, `remaining_fraction`, `reset_time`. A refused run says « Resets in 2h42m39s »; that `agy usage --json` itself ever prints it is **unverified** until the implementation's probe confirms it | probe: `status SUCCESS`, `total_tokens 0`; official CLI reference (« agy usage — Check model quota from shell »); the message itself from users' reports | no |
| Grok | no machine-readable quota here: `grok usage --json` answers « `grok usage` can't show your plan's usage here yet. Run /usage inside grok instead. » Its log `~/.grok/logs/unified.jsonl` has `shell.turn.inference_done` and `inference_failed` with `status_code` 402 (« spending-limit ») | probe; local log | no |
| Gemini | no endpoint reports usage (`models.list` returns models only; the limits page sends to AI Studio). A 429 may carry `google.rpc.QuotaFailure.violations[].quotaId` (« …PerDay… », « …PerMinute… ») and `RetryInfo.retryDelay`, or nothing. Daily quotas reset at midnight Pacific, per project. The free tier's 20 requests a day per model and the counting of 503 are the owner's observation (PROGRESS); Google publishes per-model numbers only in AI Studio | official rate-limits page; forum reports of the error body; probe: `gemini-3.8-flash` answered 503 | **yes**: one request per probe |
| Codex | session logs `~/.codex/sessions/Y/M/D/rollout-*.jsonl`, `payload.rate_limits.{primary,secondary}.{used_percent,window_minutes,resets_at}`; either may be null | local logs (417 files); community schema | no |
| OpenRouter | `GET /api/v1/key`: `limit_remaining` (key cap only, not the account), `free_model_daily_requests.{used,limit,remaining}` (UTC day); `GET /api/v1/credits`: `total_credits`, `total_usage`. A negative balance gives 402, free models included; for a spent key cap (`limit_remaining` 0; `null` when the key has none) the remedy is to raise the cap or wait for its reset (`limit_reset`), with 402 in one section of the page and 403 in another | official limits page; probe: cap left 90.35 $, account left 0.35 $ | no |
| Groq | `x-ratelimit-{limit,remaining,reset}-requests` count the daily limit, but the reset is not a daily one: 1 request used of 100 gave 14m24s = 86 400 s / 100, a rolling refill; `x-ratelimit-*-tokens` count per minute; `retry-after` on 429 only | official rate-limits page; probe: 99/100, reset 14m24s | yes: one request |
| Cloudflare | no counter; the free allowance resets at 00:00 UTC (as the base script states) | base script | yes: one request |
| Orca | exposes no quota (task statement) | — | no |

## Decision

`scripts/quotas.py` (standard library), one `read_<executor>(world)` per executor, and a `World` holding everything a
reader may touch: environment, home, clock, `http`, `run`. `--replay FILE` builds a `World` from a recorded scenario, so
the unit tests and the gate run offline and consume nothing. The mise task calls it directly; `scripts/quotas.sh`,
`scripts/quotas.toml`, `QUOTAS_FILE` and `GEMINI_MODEL` are removed.

Why Python and no bash wrapper: the parsing is JSON, dates and time zones across seven formats; in bash it was `jq`
strings and two embedded Python blocks that no test could reach. A wrapper would be a second entry with nothing to do.

**Gemini probe policy** (the one reader that spends a scarce quota): a model is probed when nothing valid is known. A
verdict is reused for one hour at most and never past the time it says the model comes back; a daily exhaustion (its
429 names a per-day quota) holds until the next midnight Pacific, since asking before cannot find it back and may cost a
request. A probe that got **no answer** is not kept (nothing was spent). A **503 is kept** for the hour: it is taken to
count against the 20. A reused line says `checked <time>`. `--fresh` probes again. The verdicts, without any key, are
kept in `~/.cache/inkwell/quotas-gemini.json`. Models: `GEMINI_MODELS`, space separated, by default
`gemini-3.8-flash gemini-3.5-flash-lite` (the two `docs/executors.md` names as used).

Set aside: scraping `agy` or `grok` interactive screens (fragile, needs a terminal); a Gemini local counter of requests
made (other tools use the same project, so it would be a guess); `--json` output (no reader of it); calling
`grok usage` and guessing the shape of an answer never seen.

## Specification

Output: one line per entry, `<name> <state> <detail>`, names `antigravity/<group>` (the group's name, lowercase,
hyphens; `antigravity` when no group is read), `grok`, `codex`, `gemini/<model>` (`gemini` without a key),
`openrouter`, `groq`, `cloudflare`, `orca`; states `ok`, `exhausted`, `unavailable`, `unknown`, `not-configured`,
`error`. Times are local, `YYYY-MM-DD HH:MM`.

- **QT1-1** An `exhausted` line says when the executor comes back: `back <time>`, or `back unknown`. Exit 0 whatever
  the quotas. A reader that fails (an answer it cannot read, such as a 200 without its fields) gives an `error` line
  with the exception's type, never its text, the other readers still report, and the exit code is 1.
- **QT1-2** Antigravity: `agy usage --json`, one line per model group (each keeps its own quota, so the executor is
  never said exhausted while a group has some left): a group with an empty bucket is exhausted, back at the latest reset
  of its empty buckets. Without groups, « Resets in <duration> » in the output means exhausted, back now plus the
  duration (unverified for `agy usage`, see Research); no answer in time means `unknown`.
- **QT1-3** Grok: the last logged turn, answered or refused with 402 or 429; the line points to `/usage` inside grok.
- **QT1-4** Codex: among the session logs, newest first, the last record that has a window (a record without window
  may follow it in the same file); a window whose reset is past is said reset; 100 % of a live window means exhausted
  until the latest such reset. Nothing logged: `unknown`.
- **QT1-5** Gemini, per model: 200 `ok`; 429 daily → back next midnight Pacific; 429 per minute → back after
  `retryDelay`; 429 without detail → back unknown; 503 and no answer → `unavailable`; the probe policy above.
- **QT1-6** OpenRouter: account credit, key cap and free requests. A **negative** balance is
  `exhausted`, `back unknown (add credit)` (402, free models included); a key cap at 0 or below is `exhausted`,
  `back unknown (raise the key cap or wait for its reset)`; no key cap (`null`) is not a spent one; a balance of exactly 0 with no free request
  left is `exhausted` until 00:00 UTC; otherwise `ok`. Groq: requests left, the time they are full again, tokens left
  per minute, never « today »; 429 → back after `retry-after`. Cloudflare: 200 `ok`; 429 → back 00:00 UTC. Orca: says
  it exposes no quota.
- **QT1-7** No key or response body is printed or written, not even a prefix; no header value verbatim beyond the
  parsed numbers. A redirect is not followed (`http_request(method, url, headers, body)` returns the 3xx): urllib would
  forward `Authorization` to the new host. It sends the given headers and body, and returns `(status, headers with
  lower-case names, body text)`, 4xx and 5xx included; status 0 when nothing answered. A request that fails prints nothing of itself.
- **QT1-8** `--replay FILE`: a JSON scenario `{now, home, http: [{url (substring), status, headers, body}],
  commands: {name: {code, stdout, stderr, timeout}}}`; an unlisted URL does not answer (status 0), an unlisted command
  is not installed; `home` is relative to the file (a replay writes its cache there). No network, subprocess or real
  HOME. `report(world)` returns `(lines, failed)`, lines being `(name, state, detail)`, and `main` prints from it.
  Without `--replay` the program reads the real HOME, PATH, environment, clock and network (`live`).
- **QT1-9** `scripts/quotas_test.py` runs each reader on `scripts/testdata/quotas/` (answered, 429, 503, no answer,
  « Resets in », Codex log, not configured), copying the fixtures first; it is part of `test:py` and fails when every
  line says `ok`. The fixtures hold no key or address. It sets `TZ` under a `clock-data:` mark (`lint:clock`).

The implementation also updates `docs/executors.md` (the quotas line, and line 130, « `grok usage` its limit », which
the probe refutes), `.env.reference` (`GEMINI_MODELS`, and the comment of line 217 that names the bash script), the « où »
of W110 in `docs/exigences.md` (line 134) and the mise task. `docs/plans/2026-11-12-method-v2.md` stays true as
written; no frozen gate, workflow or hook names the removed files.

## Mutants

Each weakened variant of the scratch witness was run against the five criteria, and failed the one named.

| Id | Weakened variant | Criterion | Also fails |
| --- | --- | --- | --- |
| X1 | without `--replay` every executor says `ok` | `live` | |
| X1b | `run_command` raises | `live` | |
| X2 | Codex keeps the last rate-limit record of a file | `behaviour` | `live`, `readers` |
| X3 | a failed request prints URL and headers | `live` | |
| X4 | a prefix of a token printed | `no-key` | |
| X5 | a failed reader exits 0 | `behaviour` | `readers` |
| X6 | the key written to `<home>/.quotas.log` | `no-key` | `live` |
| X7 | earliest reset instead of latest | `behaviour` | |
| X8 | no default Gemini model | `live` | `behaviour` |
| X9 | Grok ignores 429 | `behaviour` | |
| X10 | tests that assert nothing | `readers` | |
| W1 | the static renewal file stays | `structure` | |
| W2 | Codex keeps a record without window (the base's fault) | `behaviour` | `live`, `readers` |
| W3 | no verdict reused | `behaviour` | |
| W4 | a daily 429 read like a per-minute one | `behaviour` | `readers` |
| W5 | a daily verdict expires after an hour | `behaviour` | |
| W6 | a balance of 0 alone means exhausted | `behaviour` | |
| W7 | no 503 fixture | `readers` | |
| W8 | the tests but two deleted | `readers` | |
| W9 | the reader's error text printed | `no-key` | `readers` |
| W10 | redirects followed | `no-key` | |
| W11 | a log line printed | `no-key` | `behaviour`, `readers` |
| W12 | an address in a fixture | `no-key` | |
| Y1 | a negative balance says `ok` | `behaviour` | |
| Y2 | a spent key cap says `ok` | `behaviour` | |
| Y3 | a verdict outlives its return time | `behaviour` | |
| Y4 | « no answer » kept | `behaviour` | |
| Y5 | a 503 not kept | `behaviour` | |
| Y6 | model groups share one line | `behaviour` | |
| Y7 | a reused line without « checked » | `behaviour` | |
| X4b | the last four characters of a token printed | `no-key` | |
| X11 | the request headers not sent | `no-key` | |
| X12 | a 200 returned without headers or body | `no-key` | |
| X13 | the request body not sent | `no-key` | |
| X14 | a 429 returned without headers or body | `no-key` | |
| X15 | a `null` key cap compared with 0 | `behaviour` | |

## Gate

`gates/QT1.toml`, `max_minutes` 20 (caps 1 180 s). `plan`, `lint-env`, `lint` pass on the base and on the witness;
`structure`, `behaviour`, `live`, `readers`, `no-key` are red on the base; `inventory`, `github`, `simplify-report` run
after the candidate. `behaviour`, `live` and `no-key` write their own inputs, so the implementation's fixtures cannot
weaken them: they are the readers' proof, and `readers` only shows that the unit tests run on the recorded cases and can
fail. `live` is the run of `mise run quotas` itself, offline. `gate-guard.py --self-test` fails on the freeze alone
(`scripts/quotas.py` and `scripts/quotas_test.py` named but absent), so the freeze is pushed only with the code. No
application code: no gremlins, no benchstat, no interface.

## Guard

`python3 -I scripts/gate-guard.py --base main` on the witness raises three findings, each to be reviewed as an override
with this plan as its decision (the overrides are written with the implementation):

| File | Finding | Reason |
| --- | --- | --- |
| `mise.toml` | gate dependency changed: mise task test:py | QT1-9 adds `scripts/quotas_test.py` to the list |
| `mise.toml` | timeout expression removed or rewritten: run = […] | the same edit rewrites the line that holds the three `heavy.sh` caps; no cap changes |
| `scripts/quotas.sh` | timeout removed: `echo "no answer (timeout or unreachable)"` | the script is deleted; its `curl --max-time 30` become `timeout=30` in `http_request` (QT1-7), `agy` and `grok` get 60 s |

Nothing is raised for the new files (`scripts/quotas.py`, `scripts/quotas_test.py`, `scripts/testdata/quotas/`), for
the deletion of `scripts/quotas.toml`, for `.env.reference` or for `docs/executors.md`: no gate calls them.

## Sources

Consulted 2026-12-29.

- [Antigravity CLI reference](https://antigravity.google/docs/cli/reference/); `agy usage --help` (1.6.4).
- [agy quota, a compilation of users' reports](https://dev.to/its-tahir/antigravity-said-individual-quota-reached-so-i-mapped-the-quota-for-every-plan-and-tested-agys-257b)
  (its author could not use up a quota: the « Resets in » message and « another group keeps its own quota » are reports,
  not a test).
- `grok usage --help` and its answer on this account.
- [Gemini API rate limits](https://ai.google.dev/gemini-api/docs/rate-limits);
  [429 body with `quotaId` and `retryDelay`](https://discuss.ai.google.dev/t/429-errors-despite-waiting-after-retrydelay/96899);
  [429 without quota details](https://discuss.ai.google.dev/t/gemini-3-8-flash-free-tier-repeated-429-resource-exhausted-without-quota-details/195185).
- [OpenRouter limits](https://openrouter.ai/docs/api_reference/limits).
- [Groq rate limits](https://console.groq.com/docs/rate-limits).
- [Codex session file schema (community)](https://lin-guanguo.github.io/llm-memory-research/agent-cli/codex-session-file-schema/).
