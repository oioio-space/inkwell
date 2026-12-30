# AI executors — how each one is launched

Which executor does which task is decided elsewhere: the routing table of `CLAUDE.md` (« Routage des modèles ») and
`docs/plans/2026-11-12-method-v2.md` (« When Codex is absent », « When Claude is absent », Codex quota policy, paid
budget per review). This file is only the operating manual: launch command, prerequisites outside the repository,
known traps. Entry file read by non-Claude agents: `AGENTS.md`.

Rules common to all:

- Keys live in `mise.local.toml` (ignored by git), never in `mise.toml` (public repository) and never printed. Run a
  script that needs one under `mise x -- …`.
- Never send secrets, security work or a review to a free endpoint: it may log prompts, and a free model never counts
  as a review.
- A delegated executor never commits, stashes or pushes; the brief says so, and the integrator re-reads its diff.
- `mise run quotas` prints the live state and return date of each executor (`scripts/quotas.py`). A Gemini probe costs
  one of the model's daily requests, so its verdict is reused for an hour; `-- --fresh` probes again.
- Paid OpenRouter credit is small (about $9 on 2026-11-08) and is kept for calls that are really necessary (a critical
  security review, a complete-tier review point): ask the owner before any spend beyond the per-review budget of
  method v2, and measure real spend on `https://openrouter.ai/api/v1/credits` before and after.
- Never run `pkill -f` or `pgrep -f` with a pattern that also appears in the command's own line: it matches the calling
  shell and kills it (exit 144).

## Claude Code (interactive session)

Reads `CLAUDE.md`, the hooks of `.claude/settings.json`, the agents of `.claude/agents/` (each header fixes its model
and effort) and the skills of `.claude/skills/`. rtk (output filter) comes from the user's global
configuration, outside the repository. gortex (code navigation) was removed on 2026-11-13: use gopls and plain search.

The main loop (Opus), moved from `CLAUDE.md` « Boucle principale » (CMD1, 2026-12-20):

- it orchestrates; debugging, log reading and large conflicts go to a Sonnet or Haiku agent;
- it reads little: never a file already in context; logs through `rtk`; code through gopls; targeted `grep`, `head`
  or `tail` rather than a whole file;
- agent briefs are short, reports at most 10 lines, independent tasks run in parallel;
- a follow-up to a worker the session started (a second review round, a fix request) goes to that worker with
  `orca-ide orchestration send --to dispatch:<id> --subject '…' --body-file <file>`: its context is kept, and Orca
  reopens it as a follow-up Task that reports with `worker_done` (a follow-up gets a new Dispatch id; ORC4,
  2026-12-29). A new session first runs `scripts/orca/run.sh <bloc>`, which binds the block's Run: `send` to a finished
  worker is refused with `consumer_fenced` from a chat that does not coordinate its Run, and `run-use` unbinds the
  other Runs. After creating another block's tree, commands without `--run` use the newest Run: pass `--run <id>` for the current block or run `scripts/orca/run.sh <bloc>` again. A second `worker-start` is for independent work only (a blind review by another family, parallel work);
  a worker that must work in a block worktree is started with `--worktree id:<repo-id>::<path>` (ORC1 « Not used, and
  why »);
- it pushes with `scripts/qpush.sh` (verdict only);
- never the git commit keyword in a command that is not a commit (the hooks would fire).

## Codex

Unavailable from 2026-11-24 (no credit left) until 2026-12-07, when the owner asked to set it up again in Orca: the
ChatGPT login answers (`codex login status`; `gpt-6-luna` default, `gpt-5.6-luna`). While its quota lasts it is the
second family again; when it is out, method v2's « When Codex is absent » applies (Gemini, then OpenRouter).

- From a Claude session: the `codex` plugin (`/codex:rescue`, `/codex:review`, `/codex:adversarial-review`, agent
  `codex:codex-rescue`), always with an explicit `--model` and `--effort` (`CLAUDE.md`, « Codex, même règle »).
- Standalone, or when Claude's quota is low: `codex exec -o report.md - < prompt.md`, detached and watched like any
  long task. Check that the job really started right after launching it (a quota error ends it at once).
- Reads `AGENTS.md` at the repository root. Login: ChatGPT subscription (default). Profiles for other providers are
  separate files in `~/.codex/` (`chatgpt.config.toml`, `openrouter.config.toml`, `openrouter-cheap.config.toml`),
  selected with `--profile` on the `codex` CLI only.
- From Orca: `orca-ide agent launch --agent codex --model gpt-6-luna --effort <level> --prompt … --json`, then
  `orca-ide agent read <sessionId>` (checked 2026-12-07: it ran `mise run lint:claude-md` in an Orca worktree). Orca uses
  `~/.codex` and the system account (`orca-ide account list`).
- Codex is held to the project's guards by `.codex/hooks.json` → `.codex/hooks/codex-guard.sh` (2026-12-07):
  uncapped tests, writes to a frozen gate, an unattested commit, `--no-verify`, a forced push and a write of
  `core.hooksPath` are refused, an edited file is checked at once
  (tests: `scripts/codex_guard_test.py`, `scripts/git_guard_test.py`). Codex reads that file from the main checkout,
  also when it runs in a worktree, and runs project hooks only once trusted: approve them once with `/hooks` in a Codex
  session. The brief still repeats the rules for what no hook covers.
- `~/.codex/config.toml` needs `tool_output_token_limit = 40000` at its top (CYC1, 2026-12-20). With the default
  cap, a large file read came back truncated, and `gpt-6-luna` then issued an empty `exec_command` and ended its turn
  without editing; this happened twice in a worktree. After the setting, the same probe edited and wrote its file. The
  hooks were not the cause: post-edit-check ran in that probe.

## Claude through OpenRouter or the API key (no subscription quota)

- `mise x -- bash scripts/claude-or.sh -t pro|flash|haiku|sonnet|opus [-e effort] [-b max_usd] [-w dir] < prompt.md`:
  headless Claude Code billed to `OPENROUTER_API_KEY`; the project's hooks and rtk apply. Tiers and models are
  in the script's header. `-b` is only a runaway guard (it overprices non-Anthropic models). `:free` models fail tool
  calling through this route. Not for reviews: with DeepSeek V4 Pro its tool loop returned an empty result after 22
  turns (2026-11-24).
- `mise x -- python3 scripts/review-or.py BUNDLE OUT [--model M] [--reasoning N] [--max-tokens N]`: the cross-family
  review on OpenRouter. One call with the curated bundle as a single user message (default
  `deepseek/deepseek-v4-pro`, reasoning budget 14000 tokens, `max_tokens` 24000, `data_collection: deny`); writes the
  review to OUT and prints the tokens, the real cost (`usage.cost`) and `finish_reason`. It exits 1 on an empty or cut
  answer: never record such a run as a review. Give reasoning a token budget, never an effort: with effort high or
  medium the model spent all of `max_tokens` thinking and answered nothing. Run it from a tree with
  `mise.local.toml` (a worktree made by `scripts/worktree.sh` has the link).
- `mise x -- bash scripts/claude-api.sh [-m model] [-t max_tokens] [-e effort] < prompt.md > answer.md`: one-shot
  call without tools, billed to `CLAUDE_API_KEY`; for a review of a curated bundle. Always pass an effort (the default
  is medium): without one, Opus can spend the whole token budget thinking.

## Free models through opencode

- `mise x -- bash scripts/opencode-free.sh [-m model] [-w dir] < prompt.md`. Default model and the ones known to
  work with tools are listed in the script's header; Gemini runs through it with `-m google/<model>` (key mapping in
  « Orca » below).
- Prerequisites outside the repository: opencode installed in `~/.local/opencode`
  (`npm i --prefix ~/.local/opencode opencode-ai`).
- opencode has no rtk hook and no Claude hook: the script prefixes the prompt with the rule (rtk, never commit
  or stash). Reads `AGENTS.md`.
- Use: implementation guided by a frozen gate, mechanical work. Never security; its output is always re-read by a
  strong model. Free quotas are small (a few tasks a day on some providers) and often saturated in the evening.

## Mechanical text: `scripts/llm.sh`

One-shot text (commit message drafts, log triage, translation drafts) through hosted open-weight models, in the
provider order written in the script: Groq → Cloudflare Workers AI → free OpenRouter → paid OpenRouter with zero data
retention (ZDR); translation and drafting: paid OpenRouter only (ADR 0013); quotas: `mise run quotas`. Exit code 3
means no provider answered: fall back to the cheapest Claude tier (Haiku). Never secrets, security, design or code
review.

## Cross-family review: order of executors

For a review row of the routing table of `CLAUDE.md` (adversarial review before a commit, of a specification or a gate
before the freeze, of a security spec or an ADR, a design debate, a second opinion): an Orca Codex worker
(subscription quota); quota out: an Orca Grok worker (`--agent grok`, subscription, 2026-12-13) or Gemini
`agy -p … --output-format text`; quota out: `scripts/review-or.py`, one call on a curated bundle, for a complete-tier
block or a decision that touches one only. Never Opus alone for a complete-tier block.

## Gemini (Antigravity CLI `agy`, Gemini CLI)

- `agy -p "<prompt>" --mode accept-edits --sandbox --effort high --model <model> --output-format text` (headless).
  Permissions for headless runs live in `~/.gemini/antigravity-cli/settings.json` (`permissions.allow`).
- The free individual tier is small (a handful of tasks, reset about weekly) and `--effort` is rejected by some
  models. The second family since Codex is gone (2026-11-24); when its quota is out, OpenRouter (method v2).
- Gemini CLI reads `GEMINI.md`, which imports `AGENTS.md`.

## Grok (Grok Build CLI, since 2026-12-13)

- Installed by xAI's script (`https://x.ai/cli/install.sh`, no checksum, no sudo) to `~/.grok/bin/grok`; it
  updates itself (`[cli] auto_update` in `~/.grok/config.toml`). Signed in with `grok login --device-code` on the
  owner's grok.com subscription (SuperGrok or X Premium+); `grok models` lists what the plan allows (grok-4.7 on
  2026-12-13); its limit is read with `/usage` inside grok (`grok usage` does not show it, 2026-12-29).
- Orca: `orchestration worker-start --agent grok --model grok-4.7 --effort <level>`. Headless:
  `grok -p "<prompt>" --no-memory --disable-web-search` (or `--prompt-file`).
- Grok reads Claude Code's hooks (`~/.claude/settings.json`, the project's `.claude/settings.json`) and maps their
  matchers (`Bash` → `run_terminal_command`), but the project's hooks run only in a folder it trusts: `grok --trust`
  once in the main tree (`~/.grok/trusted_folders.toml`); its git worktrees count as trusted too (`grok inspect` in
  `inkwell-N29f`, 2026-12-13). Checked the same day: `heavy-guard.sh` denied an uncapped `go test` run by Grok.
- A third model family for reviews beside Gemini, on subscription quota (« Routage des modèles »).
- 2026-12-13: after three short prompts the account answered 402 `personal-team-blocked:spending-limit` (« run out
  of credits or need a Grok subscription »): Grok waits for the owner's plan; reviews fall back to Gemini.

## Orca (agent dashboard, trial since 2026-12-06)

Orca (`orca-ide` CLI, `orca-ide agent installed`) launches Claude, Codex, Antigravity (`agy`) and opencode in its own
worktrees under `~/orca/workspaces/inkwell/`. Other families reach it through opencode:

- `~/.local/bin/opencode` is a wrapper that runs `~/.local/opencode/…/opencode` under `mise exec`, so a trusted
  checkout's `mise.local.toml` keys are in its environment; no key is copied into opencode's files. Orca finds it on
  `PATH` and lists every provider whose key is present (`orca-ide agent models --agent opencode --worktree current`).
- `~/.config/opencode/opencode.json` maps `provider.google.options.apiKey` to `{env:GEMINI_API_KEY}` and declares the
  current Gemini model ids opencode's catalogue lacks (`gemini-3.5-flash-lite`, `gemini-3.8-flash`, …); the dead
  `gortex` MCP entry is disabled (gortex removed 2026-11-13).
- A new Orca worktree is prepared by `orca.yaml` (`scripts.setup`) with `scripts/worktree-prepare.sh`, the same
  steps as `scripts/worktree.sh` (mise trusted, keys linked, sidecars, tools, frontend). Orca may start an agent
  before setup ends, so `~/.config/mise/config.toml` also lists `~/orca/workspaces/inkwell` in `trusted_config_paths`
  (without it Claude's SessionStart hook failed on the untrusted `mise.toml`, 2026-12-06).
- Measured on 2026-12-06 (`opencode run -m <model> … </dev/null`; without `</dev/null` `opencode run` waits on stdin):
  OpenRouter free and `google/gemini-3.5-flash-lite` answer in 2–3 s; `gemini-3.8-flash` hung on Google's 503
  « high demand »; Gemini Pro is 429 on the free key; Groq's free tier caps input at 7,000 tokens a minute, below
  opencode's ~17,000-token system prompt, so Groq stays with `scripts/llm.sh`; `agy` quota exhausted until about
  2026-12-13.
- opencode's default model (so an Orca opencode tab with no `--model`) is `openrouter/nvidia/nemotron-3-ultra-550b-a55b:free`,
  its small model `openrouter/baidu/ernie-5.5-flash-preview:free`; the free models that passed two tool tasks on
  2026-12-07 are listed in `scripts/opencode-free.sh`. The account holds bought credit, so `:free` models get
  1,000 requests a day (50 otherwise).
- `orca-ide agent launch --agent opencode --model <provider/id> --prompt … --json`, then `orca-ide agent read <sessionId>`.
  The rules above still hold (no commit or stash by a delegated agent, Opus re-reads, heavy work through `heavy.sh`).

## A new machine

Nothing above that lives under `~` is in the repository. After `mise run setup`: install the CLIs you will use
(`codex`, `claude`, opencode, `agy`), log in, add the keys to `mise.local.toml` (names in `.env.reference` and in each
script's header), then run `mise run quotas`.
