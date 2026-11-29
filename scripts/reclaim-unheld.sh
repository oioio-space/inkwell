# shellcheck shell=bash
# Source me: reclaim_unheld <find arguments…> removes each folder that find prints (-print0 added here) and that no
# process holds a lock on any more (block TMP1, docs/plans/2026-11-29-tmp1-temp-leak.md).
#
# Why: scripts/heavy.sh and scripts/scratch.sh give each run a folder that the run and its children hold with flock.
# A folder whose lock nobody holds belongs to a run killed before its trap ran (SIGKILL, the memory cap); the next
# run removes it, so a leak lasts one run at most. The callers pass -mmin +1 so that a folder between its creation
# and its flock is spared.
reclaim_unheld() {
  local stale stale_fd
  while IFS= read -r -d '' stale; do
    { exec {stale_fd}<"$stale"; } 2>/dev/null || continue
    if flock -n "$stale_fd"; then rm -rf -- "$stale"; fi
    exec {stale_fd}<&-
  done < <(find "$@" -print0 2>/dev/null)
}
