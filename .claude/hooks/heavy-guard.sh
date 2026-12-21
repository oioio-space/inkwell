#!/usr/bin/env bash
# PreToolUse(Bash): refuses any test or mutation run that is not memory-capped.
# Three global out-of-memory kills (2026-10-26 twice, 2026-11-08: an uncapped Python test looping
# to 21 GB) took the whole session down. A rule in CLAUDE.md was not enough; this makes it structural.
# Allowed: scripts/heavy.sh, or a `mise run` task (every test task goes through heavy.sh — keep it that way). Since
# GE1 (2026-12-21) heavy.sh is the only way in: it also drops an inherited GIT_DIR and the other GIT_* variables, which
# a bare systemd-run scope or memcap.sh did not (an exported GIT_DIR made a test overwrite the main checkout's index).
set -euo pipefail
cmd="$(jq -r '.tool_input.command // empty')"
[[ -n $cmd ]] || exit 0
# A runner counts only in command position: at the start of a command (the text is cut at ; & | ( ) $( ` and new
# lines), optionally behind timeout / systemd-run / any *.sh wrapper, each with its options (with or without a separate
# value) / env / VAR=value / rtk / mise x -- / pnpm exec / npx, so words inside echo or printf text do not match.
opts='( +-[^ ]+( +[^- ][^ ]*)?)*'
prefix="(timeout$opts +[^ ]+|systemd-run$opts|([^ ]*/)?[A-Za-z0-9_.-]+\.sh$opts|env|[A-Za-z_][A-Za-z0-9_]*=[^ ]*|rtk|mise x --|pnpm( exec)?|npx)"
runner="^[[:space:]]*(${prefix}[[:space:]]+)*((go|rtk go) test|gotestsum|python3? (-I )?-m (unittest|pytest)|pytest|vitest|\./node_modules/\.bin/vitest|pnpm( [^;&|]*)? (run )?(test|check)\b|npm (run )?test|playwright test|gremlins|go run [^;&|]*gremlins|stryker|python3? [^;&|]*_test\.py)"
# Quoted text (grep patterns, echo/printf messages) is not run: strip it before matching.
# Here-document bodies (<<EOF … EOF) are data, not commands: drop them before matching.
strip_heredocs() { awk '{ if (t != "") { if ($0 == t) t = ""; next } print; if (match($0, /<<-?[[:space:]]*["'"'"']?[A-Za-z_][A-Za-z0-9_]*["'"'"']?/)) { t = substr($0, RSTART, RLENGTH); sub(/^<<-?[[:space:]]*/, "", t); gsub(/["'"'"']/, "", t) } }'; }
bare="$(strip_heredocs <<<"$cmd" | sed -E "s/'[^']*'//g; s/\"[^\"]*\"//g")"
# Each command on its own line; a runner is admitted only when heavy.sh is one of its own wrappers (GE1: not a
# heavy.sh elsewhere in the text, in an echo or a comment). Split without a fork: the hook runs on every Bash call.
segs=${bare//\$\(/$'\n'}
segs=${segs//[;&|()\`]/$'\n'}
refused=0
while IFS= read -r seg; do
  [[ $seg =~ $runner ]] || continue
  [[ ${BASH_REMATCH[0]} =~ (^|[[:space:]/])heavy\.sh([[:space:]]|$) ]] || refused=1
done <<<"$segs"
((refused)) || exit 0
cat >&2 <<'MSG'
heavy-guard: test run without a memory cap. Wrap it so a runaway test kills itself, not the session:
  ./scripts/heavy.sh <command>        (or a `mise run` test task, which already does)
  (heavy.sh also clears an inherited GIT_DIR and the other GIT_* variables: no bare systemd-run or memcap.sh)
MSG
exit 2
