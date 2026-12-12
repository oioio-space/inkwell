# ORC1 — the method run through Orca (light, 2026-12-07)

The owner's decision of 2026-12-07, 00:13: « utiliser Orca à 100 % … continuons le projet avec toutes les
possibilités qu'il offre » (W98). Orca (https://orca.dev, `orca` CLI 1.4.293) becomes the place where blocks,
agents and checks live; the rules of `CLAUDE.md` and method v2 do not change, only who carries them out and where.
Sources: the CLI's own guides (`orca skills get orchestration`, `orca skills get orca-cli`, their references),
`orca agent-context`, https://orca.dev/docs/model/orca-yaml.

## Mapping

| Method v2 element | Orca feature | Rule kept |
|---|---|---|
| Coordinator (the Claude integrator session) | the chat this session runs in; one orchestration **Run** per block (`orchestration run-create --objective "<block>"`) | only the integrator commits (« fini » step 8) |
| One worktree per block (rule 1), `scripts/worktree.sh` | `orca worktree create --name <block> --no-parent`, prepared by `orca.yaml` → `scripts/worktree-prepare.sh` | at most one per active block, ≈ 3 checkouts; removed once merged |
| Delegated implementation (`go-dev`, opencode) | **workers**: `orchestration worker-start --task <id> --agent codex|opencode|claude` with a self-contained spec file | a worker never commits or stashes; its claims are replayed |
| Cross-family review before freeze and after the smoke (rule 3) | a Codex worker (second family while its quota lasts; else an opencode worker on Gemini, then on a paid OpenRouter model, `--model` only since Orca sets no effort for opencode), answers through `worker_done`; a review run outside Orca (`agy -p`, `scripts/review-or.py`) is invisible in Orca's usage, so it is the last resort (2026-12-08) | two rounds at most |
| Task order inside a block | Task DAG (`task-create --deps`), `task-list --ready` | one block in implementation, one candidate in verification |
| Asking the coordinator / the owner | `orchestration ask` / `reply`; the owner sees workers in Orca's sidebar | the closed list of « Autonomie » still goes to the owner |
| Status for the owner (« où on en est ») | worktree comment and card status (`worktree set --comment … --workspace-status in-progress|in-review|completed`) at each step | short French messages in chat stay the reference |
| Weekly deferred-obligation audit (rule 6), main CI check at session start | **automations** with a `--precheck`: the agent runs only when the precheck exits 0, i.e. when there is something to fix | an automation's agent does not commit; it reports [ORC1] |
| Long tasks watched (`watch-log.sh`) | unchanged for shell jobs; workers wake the coordinator themselves (no polling of workers) | heavy work still through `scripts/heavy.sh`, ≤ 2 at a time, ≤ 4 agents |
| UX walkthroughs (`ux-tester`) | `orca computer` (GUI control of the running Wails window) beside the existing Playwright harness | one candidate, after the smoke |

## Not used, and why

- Artifacts (public links): publishing is on the owner's closed list.
- Bots on Slack, Linear, Jira: the project has none.
- Per-workspace VM recipes: every block runs on this machine (cgroup caps of `heavy.sh`).

## Automations created

- `main CI red`: daily; precheck `scripts/orca/main-ci-red.sh` (exit 0 only when the last `ci.yml` run on `main` failed);
  Codex reads the failed run and reports cause and proposed fix, without editing.
- `deferred obligations` [ORC1]: weekly; precheck `scripts/orca/deferred-overdue.sh` (exit 0 only when
  `scripts/gate.py --deferred` fails); Codex lists the overdue obligations and the block each belongs to.
- `resource precheck` [ORC1]: hourly; Codex reports and removes only leftover test folders from finished runs
  (no live process uses them, checked with `pgrep`); never a worktree or ignored file without the check in
  `CLAUDE.md` « Pièges connus ». Its memory rules are low available RAM, swap ≥ 90 % full and memory pressure (PSI
  `full avg60` ≥ 1 %), never swap in use alone: on 2026-12-07 a 1 GiB swap threshold raised the alarm every hour
  (2.4 GiB of idle pages, 24 GiB available, PSI at 0) and started four Codex runs that found nothing to fix.
- 2026-12-12: `resource precheck` and `main CI red` are disabled, and every automation now runs in a fresh session. The resource agent (opencode, reused session) read « never a worktree … without the checks » as a permission. It removed three worktrees, then committed in one with `--no-verify` and force-pushed a weakened check (`docs/autonomous-decisions.md`, 2026-12-12). Block worktrees are now locked with `git worktree lock`.
- Every run leaves its Codex terminal open (Orca has no close-on-finish option): the coordinator reads each run's
  result (`orca automations runs --id <id>`), acts on it, then closes the terminal (`orca terminal close --tab`).

## Verdict (before R1)

Kept if, over the next blocks, the time to a committed block falls or stays equal with fewer Claude tokens, and no
memory incident is due to Orca (its own runtime included). Measured from `git log` and `orca automations runs`.
