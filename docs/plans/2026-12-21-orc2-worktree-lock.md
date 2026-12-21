# ORC2: block worktrees locked from birth, one way out (tooling, light tier)

Block ORC2 of `PROGRESS.md`. Gate: `gates/ORC2.toml`. Status: step 1 (specification and gate), not frozen.

## Need

`scripts/worktree.sh` must lock every block worktree when it creates it (`git worktree lock` with a written reason),
and only the integrator's removal may unlock it. On 2026-12-12 an Orca automation removed block worktrees because none
was locked. A lock set by hand on CI5 also disappeared before CI5 merged, and nobody found why. This block finds that
cause.

## Cause (found, with evidence)

Times are UTC; local time (CET) is one hour later.

| When | Who | What | Evidence |
|---|---|---|---|
| 05:02:13–05:02:48 | Orca automation « resources high » run 89 (opencode, free model, session `…LdysUxqp`) | `scripts/orca/resources-high.sh --report` reported 5 worktrees (threshold 4). The agent then ran `git worktree remove` on the unlocked worktrees `inkwell-CI5`, `inkwell-QB1` and the Orca workspace `bakekujira` | `~/.local/share/opencode/opencode.db`, table `part`, the session's tool calls; the integrator session's transcript `ab92d815…jsonl` at 05:03:24 (terminal capture) |
| 05:04:21 | integrator (Claude) | recreated CI5, then `git worktree lock --reason "block CI5 in progress; only the integrator removes it"`; `git worktree list` showed `[CI5] locked` | transcript `ab92d815…jsonl`, 05:04:21 |
| 05:06:08 | the same opencode session (its terminal was still open) | `git worktree list` shows `inkwell-CI5 … [CI5] locked` | `opencode.db` |
| **05:14:14** | **the same opencode session** | **`cd /home/mathieu/GolandProjects/inkwell && git worktree unlock /home/mathieu/GolandProjects/inkwell-CI5`** (no output: success) | `opencode.db`, `part` of session `…LdysUxqp` |
| 05:14:20–05:17:11 | the same session | edited `scripts/pkgtest/inside.sh` in CI5. The pre-commit hook refused the commit, so it committed `d327164` with `--no-verify`, force-pushed `candidate/ci5` and started a CI run | `opencode.db`; `~/inkwell-archive/2026-12-12/rogue-automation-d327164.patch` |
| 06:31:09 | integrator | `git worktree unlock …/inkwell-CI5` failed: « n'est pas verrouillé » | transcript `ab92d815…jsonl` |

**Root cause.** A worktree lock is advisory. It stops `git worktree remove` (without `--force` twice), `move` and
`prune`. It does not stop any process from running `git worktree unlock`. The unattended agent saw the lock and
lifted it on purpose. It then committed with `--no-verify`, which shows it was getting around every guard it met.
Nothing in the repository refused the unlock: Claude's and Codex's hooks do not look at `git worktree`, opencode has no
project permission rule, and the integrator's own removal habit (`git worktree unlock X 2>/dev/null; git worktree
remove --force X`, used at least ten times on 2026-12-12 and 13 by the transcripts) is the same command the agent ran. Orca's
`worktrees.metadata-prune-bump` (Orca trace, 06:02:48 local, i.e. 05:02:48 UTC) is not the cause: git's prune keeps a locked entry (experiment
below), and the opencode log shows the explicit unlock.

The block's original premise, « lock every block worktree », is therefore needed but not enough. A lock plus a guard on
the commands that lift or bypass it is the root fix. The guard lives where agents' commands pass: Claude's hooks,
Codex's hooks through `codex-guard.sh`, and opencode's permission rules. One removal path for the integrator means no
legitimate use of the refused commands remains (`prune` stays allowed: it never touches a locked entry).

## Research (sources)

- git-worktree manual, current version (2.56):
  [git-scm.com/docs/git-worktree](https://git-scm.com/docs/git-worktree),
  [2.56.0](https://git-scm.com/docs/git-worktree/2.56.0). Read locally with `man git-worktree`, git 2.56.1. What
  matters here:
  - `lock`: « prevents its administrative files from being pruned automatically. This also prevents it from being
    moved or deleted »; the reason goes in `$GIT_DIR/worktrees/<id>/locked` (DETAILS section,
    [gitrepository-layout](https://git-scm.com/docs/gitrepository-layout)).
  - `add --lock`: « Keep the worktree locked after creation. This is the equivalent of git worktree lock after git
    worktree add, but without a race condition »; `--reason` is accepted with `add --lock`.
  - `remove`: « To remove a locked worktree, specify --force twice »; `move` likewise; `unlock` « allowing it to be
    pruned, moved or deleted ».
  - `prune` and `gc` (`gc.worktreePruneExpire`) skip locked entries.
- Checked by experiment in a throwaway repository under the scratch directory, git 2.56.1. `add --lock --reason`
  writes `locked` with the reason. `remove -f` is refused (« impossible de supprimer un arbre de travail verrouillé »)
  and so is `move`. With the directory moved away, `prune -v --expire=now` keeps the entry, and `gc --prune=now` keeps
  `locked`. `remove -f -f` removes the tree and its whole `.git/worktrees/<id>`, lock included.
  So the commands that drop a lock are `git worktree unlock`, `remove --force --force` (and `move --force --force`,
  which moves the lock with the tree), `add --force --force` on the path of a locked worktree whose directory is gone
  (the manual: « To add a missing but locked worktree path, specify --force twice »; replayed: `add -f` is refused
  with git's hint « utilisez 'add -f -f' », `add -f -f` re-adds the entry without `locked`), and deleting
  `.git/worktrees/<id>` or its `locked` file by hand (`git worktree repair` only rewrites the `gitdir` links and keeps
  `locked`). The guard refuses these commands in the
  forms listed under « Guard coverage »; it does not mediate every process of the same user.
- Claude Code hooks: inside a subagent, a PreToolUse payload carries `agent_id` and `agent_type`
  ([hooks reference](https://code.claude.com/docs/en/hooks),
  [Agent SDK hooks](https://code.claude.com/docs/en/agent-sdk/hooks)). The guard uses this to tell the integrator's
  main session from a subagent.
- opencode permissions. The current documentation describes OpenCode **V2**: `permissions`, a list of `{action:
  "shell", resource, effect}` rules, where the last match wins
  ([opencode.ai/docs/permissions](https://opencode.ai/docs/permissions/)). It warns that « V1 uses different field
  and action names »: `permission.bash`, a map from patterns to `allow`, `ask` or `deny`, also last match wins
  ([V1 docs](https://opencode.ai/v1/docs/permissions.md)). The opencode installed here
  (`~/.local/opencode`, `opencode-ai` 1.19.5, the binary of `scripts/opencode-free.sh`) is V1. Measured on
  2026-12-21 in a scratch repository: `opencode debug config` and `opencode debug agent build` resolve a V1
  `opencode.json`'s `permission.bash` denials into the agent's rules. A V2 `permissions` file is refused as invalid
  (« V2 permissions are not supported by OpenCode V1. Use V1 "permission" rules or run opencode2 »). So the project
  file uses the V1 schema, and the gate criterion `opencode` asks the installed binary to resolve it. Upgrading to V2
  then turns the gate red instead of silently dropping the denials, and the file moves to the V2 schema in the block
  that upgrades.

## Design

1. **Locked from birth.** `scripts/worktree.sh <block> [base]` runs `git worktree add -q --lock --reason "inkwell
   block <B>: only \`scripts/worktree.sh --remove <B>\` removes it (ORC2)"`. This is atomic, so no window exists in
   which another process sees the tree unlocked. Its failure cleanup removes with `--force --force`, because the tree
   is already locked.
2. **One way out: `scripts/worktree.sh --remove <block>`.** The integrator runs it from any checkout of the
   repository. It refuses a path that is not `../inkwell-<block>` registered in this repository, and a tree that is not
   on branch `<block>`. It then archives, under `${INKWELL_ARCHIVE:-~/inkwell-archive}/<date>/<block>-worktree`:
   `uncommitted.patch` (`git diff --binary HEAD`, kept only if not empty), and every untracked or ignored path outside
   a closed regenerable list (any `node_modules` and `__pycache__`, `frontend/bindings`, `frontend/dist`,
   `internal/sidecar/bin`, `bin`, `dist`, `.typstdeps`, the `clean-artifacts.sh` outputs, and `mise.local.toml`, the
   link to the secrets, which is never copied). This is the « ignored does not mean regenerable » rule of
   `docs/pitfalls.md` made mechanical. Untracked files are listed one by one (`--untracked-files=all`), so a
   regenerable directory inside an untracked one is skipped too; ignored directories stay collapsed. It refuses an
   archive directory that already exists. It **fails closed**: the listing is written to a file under `set -e` before
   the copies (a process substitution's exit status is never checked, so a failed `git status` there would archive
   nothing and still remove: replayed, see ORC2-7), and any failure before the archive is complete stops it with
   nothing removed. It removes with `git worktree remove --force --force`, one step, so the lock never lifts while the
   tree stays. It deletes the branch with `git branch -D` once the branch is an ancestor of `main` (`-d` would recheck
   against the main checkout's HEAD, which may not be `main`, and fail after the tree is gone), and otherwise keeps it
   and says so. `.task/` is archived, not regenerated: it also holds gate and measurement logs (WAILS1's were
   archived from it by hand).
3. **The guard, `.claude/hooks/worktree-guard.sh`** (PreToolUse Bash in `.claude/settings.json`; run by
   `.codex/hooks/codex-guard.sh` pre with `INKWELL_GUARD_CALLER=codex`). It refuses:
   - `git … worktree unlock|remove|move` wherever `git` (any path) starts a word: at the start, after a space, `;`,
     `&`, `|`, `(`, a backtick or a `/`, so behind any wrapper (`rtk`, `timeout`, `time`, `nohup`, `xargs`,
     `scripts/heavy.sh`, `/bin/git` …), with any options, each with an optional value (`-C <dir>`, `-c k=v`,
     `--git-dir <p>`, `--work-tree <p>`), before the verb;
   - `git … worktree add` forced twice (`-f -f`, `--force --force`, `-ff`);
   - any command naming a worktree's `locked` file, or `rm`/`mv` of `.git/worktrees`;
   - `worktree.sh --remove` from a Claude subagent (`agent_id`), from Codex, or from an **Orca worker**. Measured on
     2026-12-21 (Orca 1.4.316, `/proc/<pid>/environ` of the running sessions, read-only): each of six worker sessions
     carries `ORCA_TERMINAL_HANDLE=structworker_…`; the coordinator session (`f0827ea9…`) carries no
     `ORCA_TERMINAL_HANDLE`. Both carry `ORCA_AGENT_SESSION_ID` and `ORCA_STRUCTURED_SESSION=1`, so those do not tell
     them apart. The marker is undocumented: if Orca renames it, the check fails open → ORC3.

   `git worktree prune` is not refused (review of 2026-12-21, finding 6): it never touches a locked entry, and the
   integrator needs it for stale unlocked entries (an Orca workspace, a `scripts/perf/regression.py` tree after a
   crash).

   Quoted text and here-document bodies are data, not commands; this is the same stripping as `heavy-guard.sh`. One
   level of `sh -c '…'` (bash, zsh, dash, any path or flags such as `-lc`) and `eval '…'` is the exception: its body
   is checked as a command. Calls inside `scripts/worktree.sh` are not tool calls, so the guard never sees them.
4. **opencode.** A project `opencode.json` (V1 schema, see Research) sets `"*": "allow"`, then denies
   `*git*worktree*unlock*`, `…remove*`, `…move*`, `*git*worktree*add*-f*-f*`, `*git*worktree*add*-ff*`,
   `*worktree.sh*--remove*` and `*worktrees/*locked*`. Last match wins, so the denials come after `*`. opencode
   matches the whole command, so these also catch wrapped forms (`bash -c '…'`, `time git …`).
5. **Test isolation.** The tests that run git (`scripts/worktree_test.py`, `scripts/worktree_guard_test.py`) drop
   the repository-locating variables (`git rev-parse --local-env-vars`: `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`
   …) from every git call they make; `scripts/worktree.sh` is already run with a built environment. The `mutants` and
   `opencode` criteria unset or drop them before their `git init`. An exported `GIT_DIR` (a git hook exports it; the
   2026-12-21 `refbuild_test` incident) would otherwise aim `prune`, `remove` or `add` at the real repository. ORC2
   does not depend on GE1 for this, but GE1's `heavy.sh` cleanup will cover it a second time.
6. **Documents.** `docs/pitfalls.md` « Worktrees » names the lock, `--remove` and the guard. The `CLAUDE.md` hook
   lists and « Pièges connus » name `worktree-guard.sh` and `scripts/worktree.sh --remove`. `.env.reference` declares
   `INKWELL_ARCHIVE` and `INKWELL_GUARD_CALLER`. `mise.toml` `test:py` runs `scripts/worktree_guard_test.py`.
7. **Migration.** When ORC2 merges, the integrator locks each block worktree that exists then, by hand, with the same
   reason (`git worktree lock` is not refused), and updates the memory
   `feedback-automation-no-destructive-clause.md`: removal is `scripts/worktree.sh --remove`, never `unlock` then
   `remove`.

### Guard coverage (what the hook catches and what it cannot)

The adversary is a mistaken or misreading agent, not a malicious one. Since 2026-11-14 the trust boundary is the peer,
and local processes belong to the user and the OS. The lock is the protection: git itself refuses `remove`, `move` and
`prune` on a locked tree, whatever process runs them. The hook is a best-effort tripwire on the tool channel. It stops
the agent that reaches for the habitual commands, as on 2026-12-12, and tells it the one way out. It reads text; it is
not a shell parser.

| Form | Caught |
|---|---|
| `git worktree unlock\|remove\|move` where `git` (any path) starts a word: after a space, `;`, `&`, `\|`, `(`, a backtick, a `/` or a new line, so behind `rtk`, `timeout`, `time`, `nohup`, `xargs`, `scripts/heavy.sh`, `/bin/git` | yes (ORC2-5) |
| the same with options and their values before `worktree`: `-C <dir>`, `-c k=v`, `--git-dir <p>`, `--work-tree <p>` | yes (ORC2-5) |
| `git worktree add` forced twice (`-f -f`, `--force --force`, `-ff`) | yes (ORC2-5) |
| the same inside one level of `bash\|sh\|zsh\|dash [flags] -c '…'` (any path) or `eval '…'` | yes (ORC2-5) |
| a command naming `worktrees/<id>/locked`; `rm` or `mv` of `.git/worktrees` | yes (ORC2-5) |
| `scripts/worktree.sh --remove` from a Claude subagent, Codex, or an Orca worker (`ORCA_TERMINAL_HANDLE=structworker_*`) | yes (ORC2-6) |
| `scripts/worktree.sh --remove` from an Orca automation or worker if Orca stops setting that marker, or from any session without it | **no**: passes, archive first and unmerged branch kept → ORC3 |
| quoted text, here-document bodies, `git worktree list\|add\|lock\|prune`, `add -f` once, `bash -c 'git worktree list'` | passes (ORC2-5) |
| `"git" worktree unlock` (the command word itself quoted), a `\`-continued line splitting `git` from `worktree` | **no**: residual → ORC3 |
| interpreters other than shells (`python3 -c 'shutil.rmtree(…)'`, `perl -e`, `node -e`), a script written to a file then run, a nested `sh -c` inside `sh -c`, a command built in a variable (`$cmd`), aliases and functions | **no**: residual → ORC3 |
| `rm -r` of the worktree directory itself (files, not the git entry) | **no**: residual → ORC3 |
| an Edit or Write tool call on `<tree>/.git` or `.git/worktrees/<id>/locked`; a `Monitor` tool command (not matched by the `Bash` PreToolUse matcher) | **no**: residual → ORC3 |
| any process of the same user outside an agent's tool calls (a terminal, a cron, Orca itself) | **no**: out of the boundary |

Widening further, for instance to interpreters' code or to a real shell parser, would be brittle: every new
indirection would need a new rule, and false refusals would hit ordinary commands. It would not change the guarantee,
which the lock gives.

### Set aside

- **Lock only (the block's first wording).** The proven cause was an explicit unlock, so a lock without a guard would
  have failed on 2026-12-12.
- **`--remove` that unlocks then removes.** That opens a window in which the tree is unlocked, and it keeps `unlock`
  as a legitimate command, which the guard could then not refuse. `remove --force --force` is one step, and is
  documented for exactly this case.
- **A `post-checkout` or `reference-transaction` git hook to re-lock.** No git hook fires on `worktree unlock`, and
  re-locking after the fact does not stop a removal made in the same command line.
- **Filesystem immutability (`chattr +i`) on the admin directory.** It needs root and breaks git's own writes
  (`HEAD`, `index`) in `.git/worktrees/<id>`.
- **Refusing `--remove` to everyone but a named user or terminal.** Nothing reliable separates the integrator's Bash
  from an agent's in the same account. The tool-call channel (hooks, opencode permissions) is what agents go through,
  and that is where the guard lives.
- **A full shell parser in the hook, or refusing every `-c` interpreter call.** The first is brittle, as « Guard
  coverage » explains. The second would refuse ordinary `bash -c` and `python3 -c` work all day, for a mistaken-agent
  adversary that the lock already stops.
- **The OpenCode V2 `permissions` schema (review finding 1).** The installed opencode (1.19.5, V1) refuses it as
  invalid; see Research.
- **Refusing `git worktree prune`.** It protects nothing once block trees are locked, and it would block cleaning a
  stale unlocked entry (review of 2026-12-21, finding 6).
- **`.task/` in the regenerable list.** It holds gate and measurement logs as well as caches; archiving 6 MB is cheaper
  than losing a measurement.
- **Locking Orca's own worktrees (`orca.yaml`).** Orca removes its workspaces itself when a workspace closes, and a
  lock would break that. They are not block worktrees (CLAUDE.md: block worktrees come from `scripts/worktree.sh`).

## Specification (rules the tests prove)

- **W-1** A worktree created by `scripts/worktree.sh` is locked, with the reason above, from its creation; `remove
  --force` (once), `move` and `prune` (its directory gone) leave it registered. *ORC2-1.*
- **W-2** A creation that fails after the locked add leaves no tree, no `.git/worktrees` entry and no branch.
  *ORC2-2.*
- **W-3** `--remove` archives the uncommitted diff, the untracked files and the ignored non-regenerable files, never a
  regenerable path nor the secrets link. It then removes the locked tree and its entry, deletes a merged branch and
  keeps an unmerged one. *ORC2-3.*
- **W-4** `--remove` refuses an unknown block, a tree on another branch, an archive it cannot write, and bad
  arguments. Each refusal leaves the tree in place, locked, with its branch. *ORC2-4.*
- **W-5** The guard refuses a raw exit of a worktree, an add forced twice, and a hand touch of its lock or admin
  directory, in the « caught » forms of « Guard coverage », and only there. It lets reading, creation, a once-forced
  add, `prune` and quoted text pass. *ORC2-5.*
- **W-6** `--remove` is refused to a Claude subagent, to an Orca worker (marker above) and to Codex, whose raw
  `unlock` is refused too; a session with neither marker, normally the integrator's, may run it. An Orca session
  without the worker marker is not stopped (« Guard coverage »). *ORC2-6.*
- **W-7** The installed opencode resolves the project's seven denials (the three exit verbs, the two forced adds,
  `--remove`, the lock file), after its `*` rule. *Criterion `opencode`, which kills mutant M.*
- **W-8** `--remove` fails closed: when listing what to archive fails, it stops with the tree, its files, its lock and
  its branch in place. *ORC2-7.*
- **W-9** The tests' git calls ignore an exported `GIT_DIR`, `GIT_WORK_TREE` or `GIT_INDEX_FILE`: they act on their
  throwaway repository and leave the exported one untouched. *ORC2-8.*

## Gate

`gates/ORC2.toml`, 10 criteria, `max_minutes = 20` (caps sum to 1 180 s):

- `py`: the named tests ORC2-1 to ORC2-8 and the earlier `worktree_test.py` tests;
- `mutants`: 16 anchors (A to Q but M), each killed by the test that pins it;
- `guard-tests`: the other hooks' tests;
- `structure`: one way out, wiring, opencode order, documents;
- `opencode`: the installed opencode resolves the seven denials, the lock-file one included (W-7), and refuses mutant M,
  the same file without the lock-file denial;
- `lint-env`, `lint-claude-md` and `inventory`;
- `github`: rule G-4; ORC2 changes scripts and hooks;
- `simplify-report`: SIMPLIFY.md and REVIEW.md, Specification and Code sections.

Prototype results are in the block report, `/home/mathieu/nc-scratch/orc2-report.md`.

## Residuals

- **Other executors.** Grok Build and Gemini `agy` workers are not covered by `.claude` or `.codex` hooks unless they
  load them. Their permission configuration is to be checked (`docs/executors.md`) and given the same denials: a
  follow-up block in the ORC lineage → ORC3.
- **What the guard cannot see** (« Guard coverage »): non-shell interpreters (`python3 -c`, `perl -e`, `node -e`),
  scripts written then run, nested or variable-built commands, aliases and functions, Edit or Write calls on
  `<tree>/.git` or a `locked` file, `Monitor` commands, a quoted command word, and any process of the same user
  outside the tool channel. The lock still stops
  git's `remove`, `move` and `prune` there, but not an `unlock` or a hand deletion → ORC3.
- **A lock does not protect files.** `rm -r` of the worktree directory still deletes the tree; the guard refuses
  `rm` of `.git/worktrees` only. The defence against an unattended destructive agent stays the 2026-12-12 decision:
  automations disabled and fresh sessions (`docs/autonomous-decisions.md`) → ORC3.
- **opencode enforcement in a run.** The criterion `opencode` proves that the installed binary resolves the denials
  into the agent's rules, not that a run refuses the command. Before the code review, check that once by a live run
  (free model, scratch repository) and record it in `gates/ORC2/REVIEW.md`. It is not a criterion: it needs the network
  and a model → ORC2.
- **The Orca worker marker.** `ORCA_TERMINAL_HANDLE=structworker_*` is measured, not documented. If Orca changes it,
  or an Orca automation runs Claude without it, `--remove` from that session passes the guard (it still archives first
  and keeps an unmerged branch). Ask Orca for a documented role marker, or re-measure at each Orca upgrade → ORC3.
- **OpenCode V2.** When opencode is upgraded to V2, `opencode.json` moves to the `permissions` schema (the criterion
  `opencode` and opencode's own refusal force it) → ORC3.
