#!/usr/bin/env bash
# Shared helpers for Claude Code PreToolUse hooks. Source AFTER `set -euo pipefail`:
#   source "$(dirname "$0")/lib/hooklib.sh"
#
# Reads the hook payload from stdin once into HOOK_INPUT and exposes small helpers.
# jq is a pinned mise dependency; if it is somehow absent the hook no-ops (exit 0).

command -v jq >/dev/null 2>&1 || exit 0
HOOK_INPUT="$(cat)"
# Consumed by sourcing hooks, not within this lib.
# shellcheck disable=SC2034
HOOK_PROJECT_DIR="${CLAUDE_PROJECT_DIR:-$(git rev-parse --show-toplevel 2>/dev/null || pwd)}"
# The repository the tool call actually runs in: the payload's cwd (an agent's git
# worktree, for instance), falling back to the project dir. Git-state checks (staged
# diff, review marker) must use this, or a worktree commit is checked against main.
# shellcheck disable=SC2034
HOOK_REPO_DIR="$(printf '%s' "$HOOK_INPUT" | jq -r '.cwd // empty')"
[[ -d "$HOOK_REPO_DIR" ]] || HOOK_REPO_DIR="$HOOK_PROJECT_DIR"

# The command of a Bash tool call (empty for other tools).
hook_cmd() { printf '%s' "$HOOK_INPUT" | jq -r '.tool_input.command // ""'; }

# The target path of a Write/Edit/MultiEdit call (empty otherwise).
hook_file_path() { printf '%s' "$HOOK_INPUT" | jq -r '.tool_input.file_path // ""'; }

# All text being written across Write (.content), Edit (.new_string), MultiEdit (.edits[]).
hook_written() {
  printf '%s' "$HOOK_INPUT" | jq -r '
    [ .tool_input.content, .tool_input.new_string, ( .tool_input.edits[]?.new_string ) ]
    | map(select(. != null)) | join("\n")'
}

# True when $1 is a real `git commit` invocation (not --help/-h).
hook_is_git_commit() {
  # Options before the verb: `-C <dir>` and `-c <k=v>` take an argument (possibly quoted), the others do not.
  local arg='("[^"]*"|'"'"'[^'"'"']*'"'"'|[^[:space:]]+)'
  printf '%s' "${1:-}" | grep -qE "(^|[^[:alnum:]_])git[[:space:]]+((-[Cc][[:space:]]+$arg|-[^[:space:]]+)[[:space:]]+)*commit($|[[:space:]])" || return 1
  case "${1:-}" in *--help* | *' -h'*) return 1 ;; esac
}

# The repository a `git commit` command commits in, printed as an absolute path: the payload's cwd, moved by a
# leading `cd <dir> &&` and/or a `git -C <dir>` (relative paths resolve against the cwd, then the cd; quoted paths
# too). Returns 1 when the target cannot be read confidently (a variable, `~`, a substitution, a second cd or -C,
# --git-dir/--work-tree/GIT_DIR, a directory that is not a repository): the caller then allows the call and leaves
# the decision to .githooks/pre-commit, which judges its own staged diff and its own $GIT_DIR (block CA1c).
hook_commit_target() {
  local cmd="${1:-}" dir="$HOOK_REPO_DIR" rest="${1:-}" tok='("([^"]*)"|'"'"'([^'"'"']*)'"'"'|([^[:space:]"'"'"';&|$`()\\~<>]+))'
  local ws='[[:space:]]'
  # shellcheck disable=SC2016 # the patterns are literal text
  case "$cmd" in *'$('* | *'`'* | *--git-dir* | *--work-tree* | *GIT_DIR=* | *GIT_WORK_TREE=* | *$'\n'*) return 1 ;; esac
  step() { # $1 = captured token groups from BASH_REMATCH: quoted, single, bare
    local d="${BASH_REMATCH[$1]}${BASH_REMATCH[$(($1 + 1))]}${BASH_REMATCH[$(($1 + 2))]}"
    [[ -n $d ]] || return 1
    [[ $d == /* ]] || d="$dir/$d"
    [[ -d $d ]] || return 1
    dir="$(cd "$d" && pwd)" || return 1
  }
  if [[ $rest =~ ^$ws*cd$ws+$tok$ws*\&\&(.*)$ ]]; then
    step 2 || return 1
    rest="${BASH_REMATCH[5]}"
  fi
  # Any other cd, or any chained command before the commit, makes the directory unknowable.
  [[ $rest =~ (^|[^[:alnum:]_-])cd($ws|$) ]] && return 1
  local n
  n="$(grep -oE "(^|$ws)-C($ws|\$)" <<<"$rest" | wc -l)"
  if ((n > 1)); then return 1; fi
  if ((n == 1)); then
    [[ $rest =~ git$ws+(-[^C[:space:]][^[:space:]]*$ws+)*-C$ws+$tok$ws+(-[^[:space:]]+$ws+)*commit($|$ws) ]] || return 1
    step 3 || return 1
  fi
  git -C "$dir" rev-parse --git-dir >/dev/null 2>&1 || return 1
  printf '%s\n' "$dir"
}

# Emit a PreToolUse response.
hook_emit_context() { jq -cn --arg ctx "$1" '{hookSpecificOutput:{hookEventName:"PreToolUse",additionalContext:$ctx}}'; }
hook_emit_deny() { jq -cn --arg r "$1" '{hookSpecificOutput:{hookEventName:"PreToolUse",permissionDecision:"deny",permissionDecisionReason:$r}}'; }
