#!/usr/bin/env bash
# Makes an existing checkout of inkwell usable at once (block ORC1, 2026-12-07; split out of scripts/worktree.sh):
# its mise.toml trusted, the main tree's untracked mise.local.toml (API keys) linked in (a symlink, checked to stay
# ignored by git: a secret is never copied into the tree), then the pinned sidecars, the pinned tools, the frontend's
# packages and the Wails bindings. Shared by scripts/worktree.sh and Orca's `scripts.setup` (orca.yaml), so a worktree
# made by either has the same state; an Orca worktree made without it failed Claude's SessionStart hook on the
# untrusted mise.toml and had no OPENROUTER_API_KEY.
# Usage: scripts/worktree-prepare.sh <checkout> <main-tree>
# Idempotent: an existing correct link is kept; any other mise.local.toml is refused.
set -euo pipefail
path=${1:-}
main=${2:-}
[[ $# -eq 2 && -d $path && -d $main ]] || { echo "usage: $0 <checkout> <main-tree>" >&2; exit 2; }

mise trust --quiet "$path/mise.toml"
# Grok runs the project's Claude hooks only in a folder it trusts (docs/executors.md « Grok »).
! command -v grok >/dev/null || (cd "$path" && grok --trust -p "Reply: ok" --no-memory --disable-web-search >/dev/null 2>&1) ||
  echo "worktree-prepare: grok could not trust $path: its workers would skip the project hooks" >&2

secrets=$main/mise.local.toml
link=$path/mise.local.toml
if [[ ! -f $secrets ]]; then
  echo "worktree-prepare: no $secrets: no API keys in $path (OpenRouter reviews exit 3)" >&2
elif [[ -L $link && $(readlink "$link") == "$secrets" ]]; then
  : # already linked
elif [[ -e $link || -L $link ]]; then
  echo "worktree-prepare: $link exists and is not a link to $secrets; left alone" >&2
  exit 1
else
  git -C "$path" check-ignore -q mise.local.toml || { echo "worktree-prepare: mise.local.toml is not ignored by git in $path; no link made" >&2; exit 1; }
  ln -s "$secrets" "$link"
  [[ -z $(git -C "$path" status --porcelain --untracked-files=all -- mise.local.toml) ]] ||
    { echo "worktree-prepare: git sees the mise.local.toml link in $path" >&2; exit 1; }
fi
[[ ! -L $link ]] || mise trust --quiet "$link"

(cd "$path" && mise run sidecar:fetch && mise install && mise run fe:install && mise run fe:bindings)
