# ORC2 — /simplify review

Reviewer: claude-opus-5-5 (Orca worker, effort medium), 2026-12-21

Scope: `git diff HEAD` of worktree inkwell-ORC2 plus untracked `.claude/hooks/worktree-guard.sh`,
`scripts/worktree_guard_test.py`, `opencode.json`. Angles: reuse, simplification, efficiency, altitude; correctness
read for fail-closed `--remove`, lock at creation, no false refusal of the integrator or ordinary git, hook latency.

## Correctness read (no defect found)

- `--remove` fails closed: the worktree, branch and archive checks run before anything is written. The patch, the listing
  (written to a file under `set -e`), `mkdir` and `cp -a` each stop the script on failure, before
  `worktree remove --force --force`. The only remainder of a failure is a partial archive and no deletion (ORC2-4 and
  ORC2-7 cover it).
- The lock is taken at creation: `worktree add --lock --reason` is atomic, and the creation cleanup uses `--force --force`
  (ORC2-1, ORC2-2).
- The guard does not refuse the integrator (`scripts/worktree.sh --remove` with no `agent_id`, no codex caller, no
  `structworker_*` handle) nor `git status|log|worktree list|worktree prune`, a single `add -f`, or quoted commit text.
  Each of these was checked by ORC2-5/6 and by a hand trial.

## Applied

1. **Efficiency: hook fast path** (`.claude/hooks/worktree-guard.sh`). The new line `[[ $cmd == *worktree* ]] || exit 0`
   runs right after the command is read. Every refused form contains « worktree » (`git_cmd`, `lock_file` `worktrees/`,
   `admin_rm` `.git/worktrees`, `remove_cmd` `worktree.sh`), and the `sh -c`/`eval` bodies are substrings of the
   command, so the verdicts do not change. Effect: the awk, sed and grep runs are skipped for almost every Bash call.
   Measured over 50 calls of an ordinary command: 4.30 s → 2.72 s, about 86 → 54 ms per call (a bare `jq` loop costs
   58 ms per call, so what remains is jq's own cost). A command that names worktree still takes about 78 ms. No mutant
   anchor touched.
2. **Correctness of a comment** (`scripts/worktree.sh` header). The header said the guard « refuses every other unlock,
   remove, move or prune ». The guard, the plan (finding 6) and the tests all allow `prune`. The header now says
   « unlock, remove or move (`prune` stays allowed: it never touches a locked entry) ». This changes the file's
   guard-override id: in `gates/guard-overrides.json`, `f030d63a…` is replaced by `2f8c6a3e…` with the same reason, and
   `python3 scripts/gate.py --base-guard` passes.
3. **Clarity** (`docs/pitfalls.md`, worktree item). One 190-column line juxtaposed « `prune` stays allowed » with the
   2026-12-12 incident after a colon. The incident now explains why the guard exists, and `prune` gets its own reason.
   The item is rewrapped to the file's width, and the words checked by `structure` are kept.

## Set aside

- **`merge-base --is-ancestor "$block" main` could resolve a same-named tag before the branch** (`refs/heads/$block`
  would be exact). The line is mutant E's anchor and the frozen gate pins it verbatim, so changing it would make the
  `mutants` criterion fail. The risk is low: block ids are not used as tag names. The fix is left as a residual → ORC3.
- **The duplicated `LOCAL_GIT_VARS`/clean-env helper in `worktree_test.py` and `worktree_guard_test.py`** (reuse).
  Block GE1 is moving repository-variable isolation into `scripts/heavy.sh` across all tests. Mutant P's anchor pins
  the `worktree_test.py` form, so this one is left to GE1 and not shared here.
- **The block-id regex appears twice in `worktree.sh`.** These are two usage paths with different messages. Merging
  them saves one line, which does not pay for a new override id and more churn.
- **The explicit `rm "$list"` duplicates the EXIT trap.** It is harmless and keeps the archive's sibling file gone
  before `rmdir`. Kept.
- **A second `jq` call for `agent_id`.** It runs only on `worktree.sh --remove` commands, so it costs nothing on the
  hot path.

## Verified

The commands are taken verbatim from `gates/ORC2.toml` and run in this worktree after the changes
(the scratch run log):

| criterion | exit | note |
|---|---|---|
| py | 0 | 20 tests OK in 1.7 s (232 s wall: waited for a heavy.sh slot held by other sessions' test:py) |
| mutants | 0 | 16/16 killed (A–Q, failures naming the expected test/subtest), 34 s |
| guard-tests | 0 | 52 tests OK |
| structure | 0 | |
| opencode | 0 | 7 denials resolved, mutant M killed |
| lint-env | 0 | |
| lint-claude-md | 0 | |

`python3 scripts/gate.py --base-guard`: pass (exit 0). Nothing was committed or staged, and no git command was run that
changes the repository.

## Delta after `done` (shellcheck)

`mise run done -- ORC2 --skip-gate` stopped at `lint:sh` on `scripts/worktree.sh`: SC2016 on `reason_for` (the
backquotes are literal text; now a double-quoted format with escaped backquotes, same output, ORC2-1 checks it) and
SC2064 on the listing's EXIT trap. The trap expands now on purpose: `$list` is local to `remove`, gone when EXIT fires
(a single-quoted trap made ORC2-3 and ORC2-7 fail, proved by the `py` run); a `shellcheck disable=SC2064` directive
states why. The guard-override id of `scripts/worktree.sh` follows the new content. Every criterion but `github` and
`simplify-report` re-run verbatim afterwards.
