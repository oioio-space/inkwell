# CA1c — /simplify

Scope: `.claude/hooks/lib/hooklib.sh` (`hook_is_git_commit`, new `hook_commit_target`),
`.claude/hooks/pre-commit-simplify.sh`, `scripts/commit_target_test.py`, retirement of `scripts/port-worktree.sh` and
its test, `CLAUDE.md` (« Pièges connus »), `mise.toml` (test:py list).

## Applied

- One authority: when the Claude hook cannot read a commit's target confidently it defers to `.githooks/pre-commit`,
  which already compares its own `$GIT_DIR` marker with its own staged diff (no change needed there, tested), instead
  of a second parser for every shell form.
- `hook_is_git_commit` now sees `git -C <dir> commit` and `git -c k=v commit`, which it missed before (such commits
  were never checked by the Claude hook).
- `port-worktree.sh` and its test are deleted, not kept « just in case »: its 3-way patch lost W80/W81.

## Set aside

- Parsing `pushd`, subshells, variables and `git -c k=v -C dir`: the git hook judges those; a wider parser would only
  duplicate it.
- Rewriting dated mentions of `port-worktree.sh` in `PROGRESS.md` « Reprise » entries, `docs/autonomous-decisions.md`
  and old gate reasons: they are history.
