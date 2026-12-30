#!/usr/bin/env bash
# Codex hooks → the project's own guard scripts (block ORC1, 2026-12-07). Codex workers launched by Orca are not
# subject to Claude's hooks, so a rule held by a hook (memory cap of every test, frozen gates, the /simplify
# attestation, checks after each edit, a committed gate left intact) only held by their brief. Codex's hook payload has Claude's shape (tool_name
# « Bash » with tool_input.command; exit 2 or a JSON deny refuses), so the scripts of .claude/hooks run unchanged;
# only apply_patch, whose tool_input.command is the patch, is turned into one Edit call per file it touches.
# Codex reads .codex/hooks.json from the main checkout, also for a linked worktree (measured 2026-12-07).
# Usage (from .codex/hooks.json): codex-guard.sh pre|post   (payload on stdin)
set -euo pipefail
phase=${1:?pre or post}
export PATH="$HOME/.local/share/mise/shims:$PATH"
input=$(cat)
cwd=$(jq -r '.cwd // empty' <<<"$input")
[[ -d $cwd ]] || cwd=$PWD
root=$(git -C "$cwd" rev-parse --show-toplevel 2>/dev/null) || exit 0
hooks=$(cd "$(dirname "$0")/../../.claude/hooks" && pwd) # this checkout's guards, whatever repo the call runs in
export CLAUDE_PROJECT_DIR=$root
cd "$cwd"
tool=$(jq -r '.tool_name // empty' <<<"$input")

# Files an apply_patch touches, absolute.
patch_files() {
  jq -r '.tool_input.command // empty' <<<"$input" |
    sed -nE 's/^\*\*\* (Add File|Update File|Delete File|Move to): (.+)$/\2/p' |
    while read -r f; do [[ $f == /* ]] && echo "$f" || echo "$cwd/$f"; done
}
as_edit() { jq -cn --arg p "$1" --arg c "$cwd" '{tool_name:"Edit", cwd:$c, tool_input:{file_path:$p}}'; }

case $phase:$tool in
  pre:Bash)
    for h in pre-commit-simplify.sh git-guard.sh heavy-guard.sh gate-freeze.sh; do "$hooks/$h" <<<"$input"; done
    INKWELL_GUARD_CALLER=codex "$hooks/worktree-guard.sh" <<<"$input" ;;
  pre:apply_patch)
    while read -r f; do
      if [[ -n $f ]]; then as_edit "$f" | "$hooks/gate-freeze.sh"; fi
    done < <(patch_files) ;;
  post:Bash)
    "$hooks/gate-intact.sh" <<<"$input" ;;
  post:apply_patch)
    "$hooks/gate-intact.sh" <<<"$input"
    while read -r f; do
      if [[ -f $f ]]; then as_edit "$f" | "$hooks/post-edit-check.sh"; fi
    done < <(patch_files) ;;
esac
exit 0
