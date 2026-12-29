# ORC1 — the method run through Orca (light, 2026-12-07)

The owner's decision of 2026-12-07, 00:13: « utiliser Orca à 100 % … continuons le projet avec toutes les
possibilités qu'il offre » (W98). Orca (https://orca.dev, `orca` CLI 1.4.293) becomes the place where blocks,
agents and checks live; the rules of `CLAUDE.md` and method v2 do not change, only who carries them out and where.
Sources: the CLI's own guides (`orca-ide skills get orchestration`, `orca-ide skills get orca-cli`, their references),
`orca-ide agent-context`, https://orca.dev/docs/model/orca-yaml.

## Mapping

| Method v2 element | Orca feature | Rule kept |
|---|---|---|
| Coordinator (the Claude integrator session) | the chat this session runs in; one orchestration **Run** per block (`orchestration run-create --objective "inkwell block <bloc>"`) | only the integrator commits (« fini » step 8) |
| One worktree per block (rule 1) | `scripts/worktree.sh <bloc>` makes the tree (git worktree add, locked, ORC2) and creates the block's Run (`run-create`, ORC4); `scripts/orca/run.sh` resumes the Run | at most one per active block, ≈ 3 checkouts; removed once merged |
| Delegated implementation (`go-dev`, opencode) | **workers**: `orchestration worker-start --task <id> --agent codex|opencode|claude` with a self-contained spec file | a worker never commits or stashes; its claims are replayed |
| Cross-family review before freeze and after the smoke (rule 3) | a Codex worker (second family while its quota lasts; else an opencode worker on Gemini, then on a paid OpenRouter model, `--model` only since Orca sets no effort for opencode), answers through `worker_done`; a second round goes to the finished worker by `send`, never a second worker (ORC4); a new session first binds the block's Run with `scripts/orca/run.sh <bloc>` (ORC4); a review run outside Orca (`agy -p`, `scripts/review-or.py`) is invisible in Orca's usage, so it is the last resort (2026-12-08) | two rounds at most |
| Task order inside a block | Task DAG (`task-create --deps`), `task-list --ready` | one block in implementation, one candidate in verification |
| Asking the coordinator / the owner | `orchestration ask` / `reply`; the owner sees workers in Orca's sidebar | the closed list of « Autonomie » still goes to the owner |
| Status for the owner (« où on en est ») | `scripts/worktree.sh` sets the tree's board status to `in-progress` at creation, `scripts/candidate.sh` sets `in-review` at the candidate push (ORC4); the entry leaves with the tree | short French messages in chat stay the reference |
| Weekly deferred-obligation audit (rule 6), main CI check at session start | **automations** with a `--precheck`: the agent runs only when the precheck exits 0, i.e. when there is something to fix | an automation's agent does not commit; it reports [ORC1] |
| Long tasks watched (`watch-log.sh`) | unchanged for shell jobs; workers wake the coordinator themselves (no polling of workers) | heavy work still through `scripts/heavy.sh`, ≤ 2 at a time, ≤ 4 agents |
| UX walkthroughs (`ux-tester`) | `orca-ide computer` (GUI control of the running Wails window) beside the existing Playwright harness | one candidate, after the smoke |

## Not used, and why

- Artifacts (public links): publishing is on the owner's closed list.
- Bots on Slack, Linear, Jira: the project has none.
- Per-workspace VM recipes: every block runs on this machine (cgroup caps of `heavy.sh`).
- Orca-created worktrees (ORC4, 2026-12-29): `orca-ide worktree create` has no path option and puts trees under
  `~/orca/workspaces/inkwell/<name>`, while every tool assumes `../inkwell-<bloc>`. Block trees stay git worktrees
  made by `scripts/worktree.sh`; Orca shows them through the repo setting below. A worker that must work in a block
  tree is started with `--worktree id:<repo>::<path>`.

## Orca settings and automations

- 2026-12-29 (ORC4), once per machine: `orca-ide repo set --environment local --repo path:<main>
  --external-worktree-visibility show`. Before it, `worktree list` and `ps` hid every worktree Orca did not create;
  after it they show `inkwell-NC2`, `inkwell-NC2b` and `inkwell-ORC4` with their branches (measured with
  `orca-ide worktree list`).
- `main CI red` [ORC4]: daily; precheck `scripts/orca/main-ci-red.sh` (exit 0 only when the last `ci.yml` run on `main` failed);
  since 2026-12-29 `--provider claude --extra-agent-args "--model claude-haiku-5-5 --effort low"`, fresh session. Its
  prompt reports only the failing job, the failing step and the first error lines, with no cause analysis and no
  edit. Orca accepts only `--model`, `--effort` and `--add-dir` as extra Claude arguments (`--allowedTools` was
  refused), so the mechanical bound is the project's Claude hooks, which opencode does not apply; their limits: `worktree-guard.sh` refuses `git worktree unlock|remove|move`, while nothing refuses `git commit --no-verify` or a forced push (residual GI1).
- `deferred obligations` [ORC1]: weekly; precheck `scripts/orca/deferred-overdue.sh` (exit 0 only when
  `scripts/gate.py --deferred` fails); the live provider is opencode: it lists the overdue obligations and the block each belongs to.
- `resource precheck` [ORC1]: hourly; Codex reports and removes only leftover test folders from finished runs
  (no live process uses them, checked with `pgrep`); never a worktree or ignored file without the check in
  `CLAUDE.md` « Pièges connus ». Its memory rules are low available RAM, swap ≥ 90 % full and memory pressure (PSI
  `full avg60` ≥ 1 %), never swap in use alone: on 2026-12-07 a 1 GiB swap threshold raised the alarm every hour
  (2.4 GiB of idle pages, 24 GiB available, PSI at 0) and started four Codex runs that found nothing to fix.
- 2026-12-12: `resource precheck` and `main CI red` are disabled, and every automation now runs in a fresh session. The resource agent (opencode, reused session) read « never a worktree … without the checks » as a permission. It removed three worktrees, then committed in one with `--no-verify` and force-pushed a weakened check (`docs/autonomous-decisions.md`, 2026-12-12). Block worktrees are now locked with `git worktree lock`.
- 2026-12-29 (ORC4): « main CI red » back on (state at the time: `provider: opencode`, `enabled: false`, next run
  2026-12-12), see above. « resources high » stays disabled: its agent caused the 2026-12-12 incident, and `heavy.sh`
  cgroups bound memory since.
- Every run leaves its terminal open [ORC4] (Orca has no close-on-finish option; the live providers are opencode for « deferred obligations » and claude for « main CI red »): the coordinator reads each run's
  result (`orca-ide automations runs --id <id>`), acts on it, then closes the terminal (`orca-ide terminal close --tab`).

## Bilan (2026-12-29)

Measured (ORC4, Orca CLI 1.4.326, 2026-12-29):

- Time to a committed block: `gates/*.json` added, 89 from 2026-11-07 to 2026-12-06 (30 days, 3.0 a day), 117 from
  2026-12-07 to 2026-12-29 (23 days, 5.1 a day): `git log --since='2026-11-07 00:00' --until='2026-12-07 00:00'
  --diff-filter=A --name-only --format= -- 'gates/*.json' | grep -c .`, then the same with `--since='2026-12-07 00:00'`
  and no `--until`.
- Merges: 75 « green manifest » merges since 2026-12-07 (`git log --since='2026-12-07 00:00' --grep='green manifest'
  --oneline | wc -l`), none before: the wording started with Orca, the manifests did not (`gates/L0.json`, 2026-11-02).
- Worker Dispatches over all Runs: 473, 414 released, 2 reclaimable at the review. Both were released by hand on
  2026-12-29: `orca-ide orchestration worker-list --environment local --run <run> --terminal-state reclaimable`, then
  `orca-ide orchestration worker-release --dispatch <id>`.
- Automations (`orca-ide automations runs --id <id>`): « deferred obligations » (`3d5c568d-d430-4fdc-9188-be2499071bc7`) 4 runs (3 `skipped_precheck`, 1
  `skipped_missed`); « main CI red » 5 runs (all `skipped_precheck`, 2026-12-07 to 2026-12-11); « resources high » 23
  runs (12 completed, 1 `dispatch_failed`, 10 `skipped_precheck`). [ORC4]
- No Run was created between 2026-12-13 and 2026-12-29 (`orca-ide orchestration run-list`): every worker of that period
  is bound to « Grok smoke: WC1f loader review » (`run_2997f300ae8e`). Fixed by `scripts/worktree.sh`, which creates one
  Run per block, and `scripts/orca/run.sh`, which resumes it.

Retrospective of each block, for the terminals: for each Run of `orca-ide orchestration run-list`, run
`orca-ide orchestration worker-list --environment local --run <run> --terminal-state reclaimable`, then
`orca-ide orchestration worker-release --dispatch <id>` for each worker it lists.

Claude tokens (all sessions and subagents, `claude-*` models; commands in the ORC4 plan, item 7):

| | 2026-11-07 to 2026-12-06 | since 2026-12-07 (at 17:45 on 12-29) |
|---|---|---|
| calls | 54 951 | 44 287 |
| output tokens | 44.0 M | 35.9 M |
| cache write | 266.6 M | 172.8 M |
| cache read | 16.13 G | 8.03 G |
| output tokens per manifest | 0.49 M | 0.31 M |

Memory incidents due to Orca's runtime: none recorded (`docs/pitfalls.md`, `docs/autonomous-decisions.md`); the
2026-12-12 incident was an agent's behaviour.

Verdict: kept. Manifests a day rose from 3.0 to 5.1, Claude output tokens per manifest fell from 0.49 M to 0.31 M (and
fell in total), and no memory incident is due to Orca's runtime. The figures do not isolate Orca's effect: models and
block sizes changed over the same weeks.

## Verdict (before R1)

Kept if, over the next blocks, the time to a committed block falls or stays equal with fewer Claude tokens, and no
memory incident is due to Orca (its own runtime included). Measured from `git log` and `orca-ide automations runs`.
