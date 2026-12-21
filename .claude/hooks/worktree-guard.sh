#!/usr/bin/env bash
# PreToolUse(Bash): a block worktree leaves only through `scripts/worktree.sh --remove <block>`, run by the integrator
# (block ORC2, docs/plans/2026-12-21-orc2-worktree-lock.md). On 2026-12-12 an unattended agent removed three block
# worktrees, then ran `git worktree unlock` on the one locked by hand: a lock is advisory, any git command lifts it.
# Refused: `git … worktree unlock|remove|move`, and `worktree add` forced twice (it re-adds a missing locked path
# unlocked), wherever `git` (any path) starts a word, with any options before the verb; any command naming a
# worktree's `locked` file or removing .git/worktrees; `worktree.sh --remove` from a Claude subagent (payload
# `agent_id`), a Codex worker (codex-guard.sh sets INKWELL_GUARD_CALLER=codex) or an Orca worker (ORCA_TERMINAL_HANDLE
# `structworker_*`, which Orca's coordinator session does not carry, measured 2026-12-21 on Orca 1.4.316). `prune` is
# allowed: it never touches a locked entry. Quoted text and here-document bodies are data, not commands, except the
# body of one level of `sh -c` or `eval`. A textual tripwire for a mistaken agent, not a shell parser: what it cannot
# see is listed in the plan, « Guard coverage ».
set -euo pipefail
input=$(cat)
cmd=$(jq -r '.tool_input.command // empty' <<<"$input")
# Fast path for nearly every Bash call: each refused form below names « worktree » (git_cmd, lock_file, admin_rm,
# remove_cmd), and the `sh -c`/`eval` bodies are substrings of the command.
[[ $cmd == *worktree* ]] || exit 0
strip_heredocs() { awk '{ if (t != "") { if ($0 == t) t = ""; next } print; if (match($0, /<<-?[[:space:]]*["'"'"']?[A-Za-z_][A-Za-z0-9_]*["'"'"']?/)) { t = substr($0, RSTART, RLENGTH); sub(/^<<-?[[:space:]]*/, "", t); gsub(/["'"'"']/, "", t) } }'; }
code=$(strip_heredocs <<<"$cmd")
bare=$(sed -E "s/'[^']*'//g; s/\"[^\"]*\"//g" <<<"$code")
# One level of `sh -c '…'` (bash, zsh, dash, any path or flags such as -lc) and `eval '…'`: their quoted body is a
# command, so it is checked too (review of 2026-12-21; python -c and the like stay residuals, plan « Guard coverage »).
# A word starts at the line's start or after any character that cannot end a name: space, ; & | ( ` or a path's /
# (so /bin/git, time git, xargs git, scripts/heavy.sh git and `git …` all count; mygit does not).
word='(^|[^[:alnum:]_.-])'
shell_c="$word"'((ba|z|da)?sh[[:space:]]+(-[a-zA-Z]+[[:space:]]+)*-[a-zA-Z]*c[a-zA-Z]*|eval)[[:space:]]+'"('[^']*'|\"[^\"]*\")"
bodies=$(grep -oE "$shell_c" <<<"$code" | sed -E "s/^.*[[:space:]](['\"])/\1/; s/^['\"]//; s/['\"]$//" || true)
bare="$bare;${bodies//$'\n'/;}"
bare=${bare//$'\n'/;}
# `git` where a word starts, then options, each with an optional value word (`-C dir`, `-c k=v`, `--git-dir /x`),
# then the verb.
git_cmd="$word"'git([[:space:]]+-[^[:space:];&|]+([[:space:]]+[^-[:space:];&|][^[:space:];&|]*)?)*[[:space:]]+worktree[[:space:]]+'
deny() {
  echo "worktree-guard: $1. A block worktree is removed only by the integrator, with \`scripts/worktree.sh --remove <block>\` (it archives, then removes; ORC2)." >&2
  exit 2
}
exit_verb='(unlock|remove|move)([[:space:];&|)`]|$)'
[[ $bare =~ $git_cmd$exit_verb ]] && deny "\`git worktree ${BASH_REMATCH[-2]}\` is refused"
add_ff="${git_cmd}add([[:space:]]+[^;&|]*)?"
while IFS= read -r seg; do
  read -ra words <<<"$seg"
  forces=0
  for w in "${words[@]}"; do
    # A bundle of short options (-fq, -qff) counts each f up to -b/-B, whose value ends the bundle.
    case $w in
      --force) forces=$((forces + 1)) ;;
      -[!-]*) f=${w%%[bB]*} && f=${f//[!f]/} && forces=$((forces + ${#f})) ;;
    esac
  done
  ((forces < 2)) || deny "\`git worktree add\` forced twice re-adds a locked path unlocked"
done < <(grep -oE "$add_ff" <<<"$bare" || true)
lock_file='worktrees/[^[:space:];&|]*locked'
admin_rm='(^|[;&|(])[[:space:]]*(rm|mv)[[:space:]][^;&|]*\.git/worktrees'
[[ $bare =~ $lock_file ]] && deny "a worktree's lock file is not touched by hand"
[[ $bare =~ $admin_rm ]] && deny ".git/worktrees is not removed by hand"
remove_cmd='worktree\.sh[[:space:]]+--remove'
if [[ $bare =~ $remove_cmd ]]; then
  [[ -z $(jq -r '.agent_id // empty' <<<"$input") ]] || deny "a subagent does not remove a worktree"
  [[ ${INKWELL_GUARD_CALLER:-} != codex ]] || deny "a Codex worker does not remove a worktree"
  [[ ${ORCA_TERMINAL_HANDLE:-} != structworker_* ]] || deny "an Orca worker does not remove a worktree"
fi
exit 0
