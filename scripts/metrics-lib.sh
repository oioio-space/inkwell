#!/usr/bin/env bash
# shellcheck shell=bash
# Event hooks of block TM1 (docs/plans/2026-12-08-tm1-time-metrics.md). Sourced by scripts/heavy.sh and
# scripts/qpush.sh; scripts/block_done.py has the Python twin (scripts/metrics.py emit).
#
#   metrics_event <kind> [key=value...]   append one JSON line to $(metrics_dir)/events.jsonl
#
# Nothing here may change what the caller does: builtins only on the happy path (no fork, no lock, no fsync), every
# failure is swallowed, the function always returns 0. Values are metadata (names, numbers, outcomes), never text of a
# prompt, a diff or a log. Bash >= 5 (EPOCHREALTIME), like heavy.sh itself.

# metrics_dir sets REPLY to the store folder, outside the repository, shared by every worktree.
metrics_dir() {
  REPLY=${INKWELL_METRICS_DIR:-${XDG_STATE_HOME:-${HOME:-/nonexistent}/.local/state}/inkwell/metrics}
}

# metrics_event appends {"ts":…,"kind":…,"key":value,…}; a number or true/false stays bare, anything else is a string.
metrics_event() {
  local kind=$1 kv k v line dir now=${EPOCHREALTIME:-0} cwd=${PWD:-}
  shift
  cwd=${cwd//\\/\\\\}
  cwd=${cwd//\"/\\\"}
  metrics_dir
  dir=$REPLY
  printf -v line '{"ts":%s,"kind":"%s"' "${now/,/.}" "${kind//[^A-Za-z0-9_-]/_}"
  line+=",\"cwd\":\"$cwd\""
  for kv in "$@"; do
    k=${kv%%=*}
    v=${kv#*=}
    if [[ $v =~ ^-?[0-9]+(\.[0-9]+)?$ || $v == true || $v == false ]]; then
      line+=",\"${k//[^A-Za-z0-9_]/_}\":$v"
    else
      v=${v//\\/\\\\}
      v=${v//\"/\\\"}
      v=${v//[$'\n\r\t']/ }
      line+=",\"${k//[^A-Za-z0-9_]/_}\":\"$v\""
    fi
  done
  line+='}'
  # The folder is made only when the first append fails (mkdir is a fork), and only once per call.
  { printf '%s\n' "$line" >>"$dir/events.jsonl"; } 2>/dev/null ||
    { mkdir -p -- "$dir" && printf '%s\n' "$line" >>"$dir/events.jsonl"; } 2>/dev/null || true
  return 0
}

# metrics_secs <start> <end> sets REPLY to the seconds between two EPOCHREALTIME values, as a decimal.
metrics_secs() {
  local a=${1//[!0-9]/} b=${2//[!0-9]/} us
  us=$((10#${b:-0} - 10#${a:-0}))
  ((us >= 0)) || us=0
  printf -v REPLY '%d.%06d' $((us / 1000000)) $((us % 1000000))
}
