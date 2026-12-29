# ORC4: the Orca alignment (tooling, light tier)

Block ORC4 of `PROGRESS.md`, requirement W118 (the second request after W113). Gate: `gates/ORC4.toml`. Status:
step 1 (specification and gate), not frozen. Time box: one day.

## Need

The owner asked twice (W113 on 2026-12-20, W118 on 2026-12-29) whether Orca is used as well as it could be. The
ORC1 method (`docs/plans/2026-12-07-orc1-orca-method.md`) maps the method onto Orca; the 2026-12-29 inventory,
taken from the CLI's own output (Orca 1.4.326), compares that mapping with the real use on seven points. Each one
below carries its proof; each real gap becomes a script, a setting, a rule or a document.

## Inventory (2026-12-29, `orca` 1.4.326)

| # | ORC1 said | Observed | Proof |
|---|---|---|---|
| 1 | one orchestration Run per block | the Run `run_2997f300ae8e` (« Grok smoke: WC1f loader review ») holds every Dispatch from 2026-12-13 (WC1f) to 2026-12-29 (TB2b); `run_d7a1865c2bf9` was created by hand for ORC4 on 2026-12-29, which `worktree.sh` now does | `orchestration run-list`, `worker-list` |
| 2 | block worktrees made by `orca-ide worktree create` | `scripts/worktree.sh` (git worktree add + lock, ORC2); `worktree ps` and `list` omitted them because the project's `externalWorktreeVisibility` was unset (hide) | `orca-ide repo show`, `orca-ide worktree list` |
| 3 | board status set at each step (`worktree set --workspace-status`) | never set | same |
| 4 | a worker continued by mail | already the practice: TB2b's round 2 (`ctx_8c45371286cc`) is a `send` follow-up of `ctx_9484fcf91f73` (a follow-up gets a new Dispatch id), not written down | `worker-show --full`: `followUpOf`, terminal reused [ORC4] |
| 5 | automation « main CI red » daily with a precheck | disabled since 2026-12-12 (caution after the « resources high » incident, whose agent it was not); its prompt is read-only; `CLAUDE.md` asks for this check at every session start | `automations show --id 8ca0d81d-…`, 17:27: `provider: opencode`, `enabled: false`, next run 2026-12-12 |
| 6 | the coordinator reads each result then closes the terminal | 473 Dispatches over all Runs, 414 released, 2 reclaimable | `worker-list` |
| 7 | verdict « measured from git log and automations runs » | never measured; CLI version in the document 1.4.293 | the document |

## Research (sources)

- Orca's version-matched guide, `orca-ide skills get orchestration` (1.4.326): one Run per objective (`run-create`,
  `run-use` to resume; « commands without `--run` use the newest Run »); a finished worker « can take direct
  follow-up work too … instead of starting a second worker »; « Start independent workers … then end your turn »;
  `worker-release` for a settled worker's terminal; `--worktree <selector>` takes `path:<path>` and
  `id:<repo-id>::<path>`. [ORC4]
- `orca-ide worktree create --help`: no path option; the probe `orc4-probe` landed in
  `~/orca/workspaces/inkwell/orc4-probe` (removed with `worktree rm --delete-branch`). `orca-ide worktree show
  --worktree path:…/inkwell-ORC4` resolves a git worktree Orca did not create (id `<repo>::<path>`), so workers can
  be started in a block worktree with `--worktree id:<repo>::<path>`.
- `orca-ide automations edit --help`: `--enabled`, `--agent <agent>`, `--model`, `--effort`, `--fresh-session`,
  `--extra-agent-args`.
- `orca-ide repo set --help`: `--external-worktree-visibility show|hide|inherit` (non-Orca worktree visibility).
- `orca-ide search`: full text of agent sessions indexed on the host, with `--since`, `--agent`, `--path`.

## Design

What changes, one artefact per gap. The CLI is `${ORCA_CLI_COMMAND:-orca-ide}` everywhere, never bare `orca`:
`/usr/bin/orca` is the GNOME screen reader and `command -v orca` finds it in a login shell. Orca is optional tooling,
and each Orca call of the scripts is bounded by `timeout -k 5 60`.

1. **Run per block** (`scripts/worktree.sh`): after the tree is prepared, `orchestration run-create --environment local
   --objective "inkwell block <bloc>" --json`; the run id is written to
   `<main>/.git/worktrees/inkwell-<bloc>/orca-run` (git's own metadata folder of the worktree: removed with it, never
   in the tree) and printed as `orca run: <id>` on stderr. No CLI, or a failing `run-create`, leaves the worktree
   exactly as before with one warning line and exit 0 (ORC4-2). Resume: `scripts/orca/run.sh <bloc>` runs `run-use --environment local
   --id <saved id>` and prints the id (ORC4-3); without the file it exits 1 naming `scripts/worktree.sh`. [ORC4]
2. **Block worktrees visible in Orca** (a setting, set once per machine by the integrator and recorded in the ORC1
   document, « Orca settings and automations »): `orca-ide repo set --environment local --repo path:<main>
   --external-worktree-visibility show`. Measured 2026-12-29 17:32: it was unset (hide); after the command, `worktree
   list` and `worktree ps` show `inkwell-NC2`, `inkwell-NC2b` and `inkwell-ORC4` with their branches. Criterion
   `visibility` (selector: the main tree's path; the block tree's answers « No project matches »). Still not used:
   Orca-created worktrees (`orca-ide worktree create` has no path option, its trees go under
   `~/orca/workspaces/inkwell/<name>`, and every tool of the project assumes `../inkwell-<bloc>`). [ORC4]
3. **Board status**: `scripts/worktree.sh` runs `worktree set --environment local --worktree path:<path>
   --workspace-status in-progress --comment "inkwell block <bloc>"` (ORC4-5); `scripts/candidate.sh <name>` runs
   `worktree set … --worktree path:<toplevel> --workspace-status in-review` once its push succeeded, from a linked
   worktree only (ORC4-6; the `--image` form and a push from the main tree set nothing). Same tolerance: one warning line `no Orca status for <bloc or name>`, exit 0.
   `--remove` sets nothing: the entry leaves with the tree. [ORC4]
4. **Follow-ups by mail** (`docs/executors.md`, « Claude Code »): already the practice; written down with what the
   guide adds. A second review round, a fix request or any follow-up to a worker the session started goes to that
   worker with `orchestration send --to dispatch:<id> --subject … --body-file …` (its context kept). A new session
   must bind the block's Run first (`scripts/orca/run.sh <bloc>`), since `send` to a finished worker is refused
   (`consumer_fenced`) from a chat that does not coordinate its Run, and `run-use` unbinds the other Runs. A second
   `worker-start` is for independent work only (a blind review by another family, parallel work). [ORC4]
5. **Automation « main CI red »** back on. Before (2026-12-29 17:27): `provider: opencode`, `enabled: false`, next run
   2026-12-12. After: `provider: claude`, `enabled: true`, `reuseSession: false` (fresh session),
   `extraAgentArgs: --model claude-haiku-5-5 --effort low`, and a prompt asking to « Report only » the failing step (no
   cause analysis: Haiku / low is not a diagnosis tier). Orca accepts only `--model`, `--effort` and `--add-dir` as
   extra Claude arguments (a tool restriction was refused: « "--allowedTools" isn't allowed »), so the only mechanical
   bound is the project's Claude hooks (they do not apply to opencode), and it is partial: `heavy-guard.sh` caps test
   commands and `worktree-guard.sh` refuses `git worktree unlock|remove|move`, but no hook refuses `git commit
   --no-verify` (`pre-commit-simplify.sh` lets it through) or a forced push, two of the three acts of 2026-12-12 (residual
   below). « resources high » stays off: the 2026-12-12 incident was its agent's, and `heavy.sh` cgroups bound memory
   since. The integrator makes the change on the live Orca; criterion `automation` proves it. [ORC4]
6. **Released workers**: no script. Orca releases a finished worker on its own about two minutes after `worker_done`;
   only 2 of 473 remained at the review, both released by hand on 2026-12-29. Each block's retrospective runs
   `orca-ide orchestration worker-list --environment local --run <run> --terminal-state reclaimable` for each Run of
   `run-list`, and `worker-release --dispatch <id>` for what it lists (written in the ORC1 document's « Bilan »). [ORC4]
7. **ORC1 verdict measured**, « Bilan (2026-12-29) » in the ORC1 document, each figure with its command. [ORC4]
   - Manifests (`gates/*.json` added), both bounds written: 89 from 2026-11-07 to 2026-12-06 (30 days, 3.0 a day), 117
     from 2026-12-07 to 2026-12-29 (23 days, 5.1 a day):
     `git log --since='2026-11-07 00:00' --until='2026-12-07 00:00' --diff-filter=A --name-only --format= -- 'gates/*.json' | grep -c .`
     and `git log --since='2026-12-07 00:00' --diff-filter=A --name-only --format= -- 'gates/*.json' | grep -c .`
   - « green manifest » merges: 75 since 2026-12-07
     (`git log --since='2026-12-07 00:00' --grep='green manifest' --oneline | wc -l`), none before: the wording started
     with Orca, the manifests did not (`gates/L0.json`, 2026-11-02). [ORC4]
   - Worker Dispatches over all Runs: 473, 414 released, 2 reclaimable at the review, both released by hand
     (`worker-list --run run_2997f300ae8e --terminal-state reclaimable`, then `worker-release --dispatch`).
   - Automation runs (`automations runs --id`): deferred obligations 4 (3 `skipped_precheck`, 1 `skipped_missed`);
     main CI red 5 (all `skipped_precheck`, 2026-12-07 to 2026-12-11); resources high 23 (12 `completed`,
     1 `dispatch_failed`, 10 `skipped_precheck`). [ORC4]
   - ORC1's three terms. Time to a committed block: 5.1 against 3.0 manifests a day (the comparable proxy). Claude
     tokens, per period (from the records' session start, UTC; records begin 2026-11-07 11:59; table below): 44.0 M
     output tokens before, 35.9 M since, that is 0.49 M then 0.31 M per manifest. Memory incidents due to Orca's
     runtime: none recorded (`docs/pitfalls.md`, `docs/autonomous-decisions.md`); the 2026-12-12 incident was an agent's
     behaviour. The figures do not isolate Orca's effect: models and block sizes changed over the same weeks. [ORC4]

     | Claude, all sessions and subagents | 2026-11-07 to 2026-12-06 | since 2026-12-07 (at 17:45 on 12-29) |
     |---|---|---|
     | calls | 54 951 | 44 287 |
     | output tokens | 44.0 M | 35.9 M |
     | cache write | 266.6 M | 172.8 M |
     | cache read | 16.13 G | 8.03 G |
     | output tokens per manifest | 0.49 M | 0.31 M |

     Commands: `mise run metrics -- --report --json --since 2026-12-07` (`cost.tokens_by_model`, the `claude-*` models);
     `metrics.py` has no `--until`, so the earlier period is the same stored records filtered by session start (it gives
     the report's exact totals for the later one):

     ```sh
     python3 -I -c 'import glob,json,os,collections as c,datetime as d
     T=lambda s:d.datetime.fromisoformat(s).replace(tzinfo=d.timezone.utc).timestamp()
     tot=c.Counter()
     for f in glob.glob(os.path.expanduser("~/.local/state/inkwell/metrics/units/claude/*.json")):
         for r in json.load(open(f))["records"]:
             if T("2026-11-07") <= (r.get("ts") or 0) < T("2026-12-07"):
                 for m,v in r.get("models",{}).items():
                     if m.startswith("claude"): tot.update(v)
     print(dict(tot))'
     ```

`orca-ide search` enters `docs/pitfalls.md` beside the worktree archive rule (a « lost » file or decision is searched in
the archive and in the agent sessions before being declared lost).

## Changes

`scripts/worktree.sh`, `scripts/candidate.sh`, new `scripts/orca/run.sh`; tests `scripts/worktree_test.py`,
`scripts/candidate_test.py`, new `scripts/orca_tools_test.py`; `mise.toml` (`test:py`, the 1 800 s entry, lists the new
test file); `.env.reference` declares `ORCA_CLI_COMMAND`; `docs/executors.md`, `docs/pitfalls.md`, the ORC1 document.
The new test file carries no `timeout=`; `scripts/worktree_test.py` and `scripts/candidate_test.py` gain no clock bound.

## Specification (rules the tests prove)

- ORC4-1 `scripts/worktree.sh <bloc>` with a reachable CLI: `run-create` is called once with the objective
  `inkwell block <bloc>`, the id is in `.git/worktrees/inkwell-<bloc>/orca-run`, stderr has `orca run: <id>`.
- ORC4-2 without a CLI, or with a failing one: the worktree is created and prepared the same, no `orca-run` file, one
  warning line per missing action (`no Orca run for`, `no Orca status for`), exit 0. Each Orca call is bounded by
  `timeout -k 5 60`. A foreign `orca` on PATH with no `orca-ide` is never run.
- ORC4-3 `scripts/orca/run.sh <bloc>` runs `run-use --environment local --id <saved id>` and prints the id; without the file: exit 1, the
  message names `scripts/worktree.sh`.
- ORC4-5 `scripts/worktree.sh <bloc>` sets the new tree `in-progress` with the comment `inkwell block <bloc>`.
- ORC4-6 `scripts/candidate.sh <name>` run from a linked worktree sets it `in-review` after a successful push, nothing
  after a failed one, and nothing (silently) from the main tree; no CLI or a failure: one warning line, the runs are
  dispatched all the same. A foreign `orca` on PATH with no `orca-ide` is never run (also `run.sh`, ORC4-3).
- ORC4-7 every call of the CLI in `worktree.sh`, `candidate.sh` and `orca/run.sh` is preceded on its line by
  `timeout -k 5 <seconds>` (static check).

(ORC4-4 was the release script, removed before the freeze: see item 6.)

Mutants (criterion `mutants`, each killed by the named test): A `run-create` not called (ORC4-1); B the id file not
written (ORC4-1); C a failing `run-create` aborts the creation (ORC4-2); D `run.sh` without the file exits 0
(ORC4-3); E `run.sh` prints the id without calling `run-use` (ORC4-3); F `worktree.sh` status not set (ORC4-5);
G `candidate.sh` status not set (ORC4-6); H, I, J the fallback to `orca-ide` replaced by bare `orca` in `worktree.sh`
(ORC4-2), `candidate.sh` (ORC4-6) and `run.sh` (ORC4-3).

## Gate

`gates/ORC4.toml`: `py` (ORC4-1, 2, 3, 5, 6, 7 named and green), `mutants` (A-J), `automation` and `visibility` (the live
Orca, after-candidate), `docs` (the documents carry their new text and the old mapping row is gone; it also proves
`ORCA_CLI_COMMAND` is declared, since `lint:env` reads no `.sh` file), `lint-env`, `lint-claude-md`, `inventory`,
`github` (G-4: scripts change), `simplify-report`. The tests' fake CLI mirrors the 1.4.326 shapes: a shape change
shows in the first real use, not in the gate.

## Residuals

- The Orca-native executors Grok and Antigravity lack the project's worktree guard (ORC3). [ORC3]
- Hooks: `git commit --no-verify` and a forced push are refused by none. [GI1]
