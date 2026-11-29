# shellcheck shell=bash
# Source me: the one scratch root of scripts/heavy.sh and scripts/scratch.sh, and the reclaim of folders left by
# killed runs (block TMP1, docs/plans/2026-11-29-tmp1-temp-leak.md).

# scratch_root prints the scratch root: $INKWELL_SCRATCH_ROOT, else /var/tmp. heavy.sh's job folders
# (inkwell-slot.<N>, inkwell-job.*) and scratch.sh's (inkwell-scratch.<name>.*) sit at its top level, each a 0700
# folder of its user, created and checked by heavy.sh or scratch.sh, as they were in /tmp before.
# Why /var/tmp: it is on disk (/tmp is a 16 GB RAM tmpfs that hand-made scratch filled on 2026-11-29), and it is as
# short as /tmp. Tests bind Unix sockets under TMPDIR, whose path holds 103 bytes at most (internal/instance,
# maxSunPath), and nest up to <TMPDIR>/oi<n>/inkwell-<uid>/inkwell-<32 hex>.sock in it: under
# ~/.cache/inkwell/scratch/heavy that took 116 bytes (four tests failed), under /var/tmp/inkwell-<uid> 107 (one).
scratch_root() {
  local root="${INKWELL_SCRATCH_ROOT:-/var/tmp}"
  if [[ ! -d $root || -L $root ]]; then
    echo "scratch root $root is not a folder (missing, or a symlink)" >&2
    return 1
  fi
  printf '%s\n' "$root"
}

# reclaim_unheld <find arguments…> removes each folder that find prints (-print0 added here) and that no process
# holds a lock on any more. heavy.sh and scratch.sh give each run a folder that the run and its children hold with
# flock; a folder whose lock nobody holds belongs to a run killed before its trap ran (SIGKILL, the memory cap). The
# next run removes it, so a leak lasts one run at most. Callers pass -mmin +1 so that a folder between its creation
# and its flock is spared.
reclaim_unheld() {
  local stale stale_fd
  while IFS= read -r -d '' stale; do
    { exec {stale_fd}<"$stale"; } 2>/dev/null || continue
    if flock -n "$stale_fd"; then rm -rf -- "$stale"; fi
    exec {stale_fd}<&-
  done < <(find "$@" -print0 2>/dev/null)
}
