#!/usr/bin/env bash
# Quiet push: the pre-push hook runs what the push still needs (block MQ2); keep its log out of the terminal and
# print only the verdict and the failing lines (token economy).
# Block TM1: each attempt appends a start and an end event (outcome, failing task) and, once it ends, starts the
# metrics collection detached; neither changes the exit code or waits (scripts/metrics-lib.sh).
set -uo pipefail
# Arguments go to `git push` as they are (candidate.sh passes `origin <sha>:refs/heads/<branch>`), but no option:
# `qpush.sh --help` once ran pregate and `git push --help` (2026-12-31).
for arg in "$@"; do
  if [[ $arg == -* ]]; then
    echo "usage: scripts/qpush.sh [<remote> <refspec>] (no option; it pushes after the pre-push checks)" >&2
    exit 2
  fi
done
here=${BASH_SOURCE[0]%/*}
[[ $here != "${BASH_SOURCE[0]}" ]] || here=.
# shellcheck source=scripts/metrics-lib.sh
. "$here/metrics-lib.sh"
log="${TMPDIR:-/tmp}/inkwell-push.log"
metrics_event push phase=start

# Starts `metrics.py collect` after an attempt: detached, output in the store's own log, never awaited.
collect_detached() {
  local out=/dev/null
  metrics_dir
  { mkdir -p -- "$REPLY" && out=$REPLY/collect.log; } 2>/dev/null || true
  { setsid nohup python3 "$here/metrics.py" collect >>"$out" 2>&1 </dev/null & } 2>/dev/null || true
  return 0
}

# finish <exit code> <outcome>: the end event (block MQ2: plan= the task the hook ran, after the netsim selector's
# narrowing, and proven= whether a candidate run proved the tip, row 3: the measure of MQ2's gain), the detached
# collection, the exit.
finish() {
  local task="" plan="" proven=0 text="" re=$'(^|\n)\\[([^]]+)\\] ERROR'
  local ran_re='running mise run ([a-z:]+)' proven_re='pre-push plan: [^ ]+ \(proven by run'
  text=$(<"$log") || true
  if (($1)) && [[ $text =~ $re ]]; then
    task=${BASH_REMATCH[2]}
  fi
  [[ $text =~ $ran_re ]] && plan=${BASH_REMATCH[1]}
  [[ $text =~ $proven_re ]] && proven=1
  metrics_event push phase=end "outcome=$2" "failing_task=$task" "exit=$1" "plan=$plan" "proven=$proven"
  collect_detached
  exit "$1"
}

# Seconds, before the minutes of the pre-push CI: the cheap checks fail first.
if ! mise run pregate >"$log" 2>&1; then
  echo "pregate FAILED — $log"
  grep -E "FAIL|✗|ERROR|missing|unreachable" "$log" | head -15
  finish 1 pregate_failed
fi
if git push -q "$@" >"$log" 2>&1; then
  echo "push ok"
  finish 0 ok
fi
echo "push FAILED — $log"
grep -E "FAIL|✗|ERROR|--- FAIL|G[0-9]{3} " "$log" | head -15
finish 1 push_failed
