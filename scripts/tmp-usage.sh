#!/usr/bin/env bash
# Reports a RAM-backed temporary folder that is filling up (block TMP1, docs/plans/2026-11-29-tmp1-temp-leak.md).
#
#   scripts/tmp-usage.sh [folder]        (default: /tmp)
#
# /tmp is a tmpfs here: what stays in it holds memory until reboot, and on 2026-11-29 a session scratchpad of
# 9.4 GB filled it until commands failed with "disk quota exceeded". Above INKWELL_TMP_WARN_PCT percent used
# (default 25), it prints on stderr the use and the largest entries of the current user (top-level entries and
# Claude Code session folders), so whoever runs a heavy job sees the leak the day it starts. A report only: it
# always exits 0 and removes nothing, since the entries may belong to a run in progress.
set -euo pipefail
folder="${1:-/tmp}"
limit="${INKWELL_TMP_WARN_PCT:-25}"
read -r used size pct < <(df -P -k -- "$folder" 2>/dev/null | awk 'NR == 2 { sub("%", "", $5); print $3, $2, $5 }') || exit 0
[[ -n ${pct:-} ]] && ((pct >= limit)) || exit 0
kind="$(stat -f -c %T -- "$folder" 2>/dev/null || echo unknown)"
{
  printf 'tmp-usage: %s is %s%% full (%s of %s MB, %s); largest entries of yours:\n' \
    "$folder" "$pct" "$((used / 1024))" "$((size / 1024))" "$kind"
  { find "$folder" -mindepth 1 -maxdepth 1 -user "$UID" ! -name "claude-$UID" -print0
    find "$folder/claude-$UID" -mindepth 2 -maxdepth 2 -user "$UID" -print0; } 2>/dev/null |
    du -s -k --files0-from=- 2>/dev/null | sort -rn | head -5 | awk '{ printf "  %8d MB  %s\n", $1 / 1024, $2 }' || true
  echo "  Scratch that outlives one command belongs on disk: scripts/scratch.sh, scripts/worktree.sh."
} >&2
exit 0
