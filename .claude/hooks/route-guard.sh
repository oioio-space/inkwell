#!/usr/bin/env bash
# PreToolUse(Agent|Bash): require explicit model routing for ad hoc agents and Orca launches.
set -euo pipefail

command -v jq >/dev/null 2>&1 || exit 0
payload="$(cat)"
tool="$(jq -r '.tool_name // empty' <<<"$payload")"
project="${CLAUDE_PROJECT_DIR:-$(git rev-parse --show-toplevel 2>/dev/null || pwd)}"

deny() {
  printf '%s\n' "route-guard: $1" >&2
  exit 2
}

if [[ $tool == Agent ]]; then
  model="$(jq -r '.tool_input.model // empty' <<<"$payload")"
  [[ -n $model ]] && exit 0
  [[ $(jq -r '.tool_input.subagent_type // empty' <<<"$payload") == fork ]] && exit 0
  agent="$(jq -r '.tool_input.subagent_type // empty' <<<"$payload")"
  if [[ $agent =~ ^[A-Za-z0-9_-]+$ && -f "$project/.claude/agents/$agent.md" ]]; then
    file="$project/.claude/agents/$agent.md"
    if head -n 1 "$file" | grep -q '^---$' && awk 'NR > 1 { if ($0 == "---") exit; if ($0 ~ /^model:[[:space:]]*[^[:space:]]/) found=1 } END { exit !found }' "$file"; then
      exit 0
    fi
  fi
  deny 'Agent launches require tool_input.model, except fork and project agents with a front-matter model.'
fi

[[ $tool == Bash ]] || exit 0
cmd="$(jq -r '.tool_input.command // empty' <<<"$payload")"
[[ -n $cmd ]] || exit 0
strip_heredocs() {
  awk '{ if (t != "") { if ($0 == t) t = ""; next } print; if (index($0, "<<")) { t = substr($0, index($0, "<<") + 2); sub(/^-?[[:space:]]*/, "", t); sub(/^[^A-Za-z_]*/, "", t); sub(/[^A-Za-z0-9_].*/, "", t) } }'
}
bare="$(strip_heredocs <<<"$cmd" | sed -E "s/'[^']*'//g; s/\"[^\"]*\"//g")"
bare="${bare//$'\n'/;}"
launch='(^|[;&|(]|\$\()[[:space:]]*((cd [^;&|]+&&)[[:space:]]*)*orca[[:space:]]+(orchestration[[:space:]]+worker-start|agent[[:space:]]+launch|worktree[[:space:]]+create)([[:space:]]|$)'
[[ $bare =~ $launch ]] || exit 0
matched=${BASH_REMATCH[0]}
if [[ $matched == *'worktree create'* ]]; then
  [[ $bare =~ --agent([=[:space:]]|$) ]] || exit 0
fi
# Only the launch's own command counts: from the match to the next ; & | of the line.
launch_cmd="${bare#*"$matched"}"
launch_cmd="${launch_cmd%%[;&|]*}"
[[ $launch_cmd =~ --model([=[:space:]]|$) && $launch_cmd =~ --effort([=[:space:]]|$) ]] && exit 0
# opencode has no effort setting in Orca (it refuses every --effort level for its models, measured 2026-12-08):
# the model alone sets its cost there.
[[ $launch_cmd =~ --model([=[:space:]]|$) && $launch_cmd =~ --agent([=[:space:]]+)opencode([[:space:]]|$) ]] && exit 0
deny 'Orca agent launches require both --model and --effort (opencode: --model only).'
