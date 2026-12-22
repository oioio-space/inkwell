#!/usr/bin/env bash
# Runs a memory-hungry job (tests, e2e, mutation testing) so that it can never take the machine
# down. Two global out-of-memory kills on 2026-10-26 came from parallel agents: a mutant in
# internal/trust allocated 8.7 GB, and headless Chrome 3.4 GB.
#
#   scripts/heavy.sh [--exclusive] [--timeout [-k K] N] <command> [args…]
#
# - At most INKWELL_HEAVY_SLOTS jobs (default 2) run at once on the machine, across every
#   checkout and worktree; the others wait for a free slot.
# - Each job runs in its own cgroup capped at INKWELL_HEAVY_MEM (default 8G) without swap: if it
#   goes past, the kernel kills that job only, and the command fails with exit 137.
# - Nested calls (a heavy task that depends on another) reuse the slot they already hold.
# - In CI, or where there is no user systemd, there is no cgroup cap; slots still apply.
# - INKWELL_HEAVY_CPU, when set, adds a CPUQuota to the job's scope (e.g. 100% = one core), for timing checks (DW1).
# - --exclusive is for wall-clock performance measurements: it takes EVERY slot (in order, so two
#   exclusive jobs cannot deadlock), so no other heavy job runs meanwhile. It then waits until
#   the 1-minute load average is at most INKWELL_PERF_MAX_LOAD (default: CPUs / 4, i.e. the
#   machine is at least three quarters idle), for at most INKWELL_PERF_LOAD_WAIT seconds
#   (default 600); past that it refuses to measure and exits 75. The threshold of the
#   measurement itself is never touched. With INKWELL_PERF_OUT set, it appends
#   {"criterion","exclusive","slots","load_before","load_after","max_load","waited_seconds",
#   "exit_code"} to $INKWELL_PERF_OUT/exclusive.jsonl (criterion from INKWELL_GATE_CRITERION).
#   An exclusive job cannot start inside a shared slot: that would wait for itself.
# - --timeout [-k K] N (block CA1a) caps the command like coreutils `timeout [-k K] N` (status 124 on expiry), but the
#   cap starts when the slot is held, after any exclusive load wait: queue time is not counted, which an outer
#   `timeout N heavy.sh cmd` does count (it killed criteria that were only waiting). The outer form stays valid.
# - Entered from outside a job, it drops every exported GIT_* but GIT_TRACE*/GIT_DEBUG* (block GE1): no inherited
#   GIT_DIR, GIT_WORK_TREE or GIT_INDEX_FILE makes a test's git write into the caller's repository; a nested call keeps.
# - INKWELL_HEAVY_WAIT_FILE (block FR1), set by a gate rehearsal for each criterion run: the outermost heavy.sh appends
#   `queued <pid> <epoch µs>` when it starts waiting, then `<pid> <seconds>` once it runs or ends without running
#   (killed in the queue, an exclusive load wait that timed out); a shared job writes only when it queued, --exclusive
#   always, its load wait included; every heavy.sh removes the variable from its child's environment, so a nested call
#   and the command never see it.
set -euo pipefail

here=${BASH_SOURCE[0]%/*}
[[ $here != "${BASH_SOURCE[0]}" ]] || here=.
# Block TM1: one event per job (wait for a slot, run time, exit code, outcome), written by the EXIT trap below,
# nothing on the critical path.
# shellcheck source=scripts/metrics-lib.sh
. "$here/metrics-lib.sh"
t_start=${EPOCHREALTIME:-0}
t_run=""
outcome=ran

exclusive=0
tmo=() # `timeout [-k K] N`, applied around the capped command once the slot is held
while :; do
  case ${1:-} in
    --exclusive) exclusive=1; shift ;;
    --timeout)
      shift
      if [[ ${1:-} == -k ]]; then
        [[ ${2:-} =~ ^[0-9]+(\.[0-9]+)?[smhd]?$ ]] || { echo "heavy.sh: --timeout -k needs a duration" >&2; exit 2; }
        tmo=(timeout -k "$2"); shift 2
      else
        tmo=(timeout)
      fi
      [[ ${1:-} =~ ^[0-9]+(\.[0-9]+)?[smhd]?$ ]] || { echo "heavy.sh: --timeout needs a duration" >&2; exit 2; }
      tmo+=("$1"); shift ;;
    *) break ;;
  esac
done
[[ $# -gt 0 ]] || { sed -n '2,33p' "$0" | sed 's/^# \{0,1\}//'; exit 2; }
wait_file=${INKWELL_HEAVY_WAIT_FILE:-}
unset INKWELL_HEAVY_WAIT_FILE
queued="" # set while a `queued` line of this job has no closing line yet

dir="${XDG_RUNTIME_DIR:-/tmp}/inkwell-heavy" # slot locks

# /tmp is a RAM-backed tmpfs: Go's link and test scratch goes to disk instead, and scratch
# left by killed jobs (go-build*, gremlins-*) is removed once it is an hour old. GOTMPDIR is
# also where t.TempDir() creates its folders (the testing package reads it directly, Go ≥ 1.26;
# TMPDIR only moves os.TempDir()). Tests create their projects there, so it stays outside the
# XDG base directories, whatever the sidecar's protected-directory policy says of them.
if [[ -z "${CI:-}" ]]; then
  export GOTMPDIR="${GOTMPDIR:-$HOME/.inkwell-scratch/gotmp}"
  mkdir -p "$GOTMPDIR"
  # The previous scratch location (it held ~1.6 GB). An older checkout's heavy.sh may still
  # use it, so it is purged only while no heavy job holds a slot.
  old="${XDG_CACHE_HOME:-$HOME/.cache}/inkwell/gotmp"
  if [[ -d "$old" && "$old" != "$GOTMPDIR" ]]; then # never the Go temp dir in use (Codex sets GOTMPDIR there)
    idle=1
    for lock in "$dir"/slot-*.lock; do
      [[ -e "$lock" ]] || continue
      flock -n "$lock" true || { idle=0; break; }
    done
    if ((idle)); then rm -rf -- "$old"; fi
  fi
  find /tmp "$GOTMPDIR" -maxdepth 1 -mindepth 1 -user "$(id -u)" \
    \( -name 'go-build*' -o -name 'gremlins-*' \) -mmin +60 -exec rm -rf {} + 2>/dev/null || true
fi

if [[ -n "${INKWELL_HEAVY_HELD:-}" ]]; then
  if ((exclusive)) && [[ ${INKWELL_HEAVY_SLOT:-} != all ]]; then
    echo "heavy.sh: --exclusive inside a shared heavy slot would wait for itself" >&2
    exit 2
  fi
  exec "${tmo[@]}" "$@"
fi

# Block GE1 (begin): a job never inherits the repository its caller's git names. A hook exports GIT_DIR, GIT_WORK_TREE,
# GIT_INDEX_FILE… (githooks(5)) and an agent may export them by hand; git honours them before the working directory, so
# a test's `git init` in a temporary directory wrote into the main checkout (2026-12-21). Deny by default, as git's own
# t/test-lib.sh: every exported GIT_* goes but the trace and debug switches, a superset of `git rev-parse
# --local-env-vars` (scripts/heavy_git_env_test.py checks it against the installed git). Only where heavy.sh is
# entered from outside a job, after the nested path above (whatever the flags): inside a job, a GIT_* was set by
# that job on purpose (a test's hermetic GIT_CONFIG_GLOBAL, a temporary repository's hook) and is kept.
for name in $(compgen -e); do
  case $name in
    GIT_TRACE* | GIT_DEBUG*) ;;
    GIT_*) unset "$name" ;;
  esac
done
# Block GE1 (end)

# Each job gets its own TMPDIR, on disk, removed when the job ends. A job killed before it cleans up (SIGKILL, a test
# timeout's panic, the memory cap) used to leave its scratch in /tmp, a tmpfs, until reboot: 119 sidecar test
# copies of 130 MB, Go fuzzing's 100 MB files, e2e profiles, Python temporary repositories (2026-11-23). The job
# and its children hold a lock on the folder; a folder nobody holds any more, because its heavy.sh was killed
# before its trap ran, is removed by the next heavy.sh. Java ignores TMPDIR: its launches set java.io.tmpdir
# (scripts/scratch_guard_test.py). GOTMPDIR (above) is Go's own and stays shared.
# The folder is named after the slot (inkwell-slot.<slot>), emptied when a job takes the slot: Go's test cache keys a
# result on the TMPDIR it read, so a name unique to each job made seven root packages rerun on every run (block
# CI3c). INKWELL_TEST_NO_CACHE or INKWELL_FORMAL_NO_CACHE (set by scripts/gate.py) keeps a unique name, so a gate
# never reuses a result through it; so does a slot folder that is a symlink, not ours, or held by a leftover process.
# The folders live on disk, in the one scratch root that scripts/scratch.sh also uses, /var/tmp (block
# TMP1, docs/plans/2026-11-29-tmp1-temp-leak.md; scripts/scratch-lib.sh says why there): a running job's scratch is
# bounded by the disk, not by the 16 GB /tmp tmpfs (a gremlins copy took 2.6 GB of it). Folders that heavy.sh put in
# /tmp before TMP1 are reclaimed by the same lock rule.
if [[ -z "${CI:-}" ]]; then
  # shellcheck source=scripts/scratch-lib.sh
  . "$here/scratch-lib.sh"
  tmp_parent="$(scratch_root)"
  reclaim_unheld "$tmp_parent" -maxdepth 1 -mindepth 1 -type d -name 'inkwell-job.*' -user "$UID" -mmin +1
  [[ $tmp_parent -ef /tmp ]] ||
    reclaim_unheld /tmp -maxdepth 1 -mindepth 1 -type d \( -name 'inkwell-job.*' -o -name 'inkwell-slot.*' \) -user "$UID" -mmin +1
  "$here/tmp-usage.sh" || true
fi

# lock_slot_tmpdir takes $job_tmp, the held slot's folder, for this job: ours, not a symlink, not locked by a process
# left from a killed job; then emptied. Returns 1 when any of these fails.
lock_slot_tmpdir() {
  mkdir -m 700 -- "$job_tmp" 2>/dev/null || true
  [[ -d $job_tmp && ! -L $job_tmp && -O $job_tmp ]] || return 1
  { exec {job_fd}<"$job_tmp"; } 2>/dev/null || return 1
  flock -n "$job_fd" || { exec {job_fd}<&-; return 1; }
  chmod 700 -- "$job_tmp"
  find "$job_tmp" -mindepth 1 -maxdepth 1 -exec rm -rf -- {} +
}

# job_tmpdir sets TMPDIR for this job; called once INKWELL_HEAVY_SLOT is held, so no other job uses that slot's folder.
job_tmpdir() {
  [[ -z "${CI:-}" ]] || return 0
  job_tmp="$tmp_parent/inkwell-slot.$INKWELL_HEAVY_SLOT"
  if [[ ${INKWELL_TEST_NO_CACHE:-0} != 0 || ${INKWELL_FORMAL_NO_CACHE:-0} != 0 ]] || ! lock_slot_tmpdir; then
    job_tmp="$(mktemp -d -p "$tmp_parent" inkwell-job.XXXXXX)"
    exec {job_fd}<"$job_tmp"
    flock -n "$job_fd"
  fi
  export TMPDIR="$job_tmp"
}

slots="${INKWELL_HEAVY_SLOTS:-2}"
mem="${INKWELL_HEAVY_MEM:-8G}"
mkdir -p "$dir"

# The job's scope is stopped on every exit path (normal, failure, INT, TERM, HUP). A scope lives as long as any process is
# in its cgroup, and systemd-run --scope only waits for the command itself: a child that detached (Playwright starts its
# webServers each in its own session, and does not stop them when `timeout` signals it) outlived its job for 68 minutes
# (block CI3d). Stopping the scope kills the whole control group (systemd.kill(5): a scope's processes are all killed).
scope=""
stop_scope() {
  [[ -z $scope ]] || systemctl --user stop --quiet "$scope" 2>/dev/null || true
  scope=""
}
cleanup() {
  local rc=$? wait_s run_s
  stop_scope
  [[ -z ${job_tmp:-} ]] || rm -rf -- "$job_tmp"
  # The job's event, whatever way it ended; a job that never ran (the load wait timed out) has run_s 0.
  metrics_secs "$t_start" "${t_run:-${EPOCHREALTIME:-0}}"
  wait_s=$REPLY
  run_s=0
  if [[ -n $t_run ]]; then
    metrics_secs "$t_run" "${EPOCHREALTIME:-0}"
    run_s=$REPLY
  fi
  metrics_event heavy "wait_s=$wait_s" "run_s=$run_s" "exit=$rc" "exclusive=$exclusive" "outcome=$outcome"
  # A job that queued and never ran (killed in the queue, exit 75) closes its wait too: no `queued` line stays open.
  report_wait
}
trap cleanup EXIT

# Block FR1: the outermost job appends its wait (for a slot, or, exclusive, for the slots and the load) to the
# rehearsal's INKWELL_HEAVY_WAIT_FILE, a file outside the tree that the command's output cannot reach, so a rehearsal
# can leave the queue out of a `--timeout` criterion's run time and its phase deadline: that cap starts once the slot
# is held (CA1a), an outer `timeout N heavy.sh …` keeps counting it.
# The `queued` line comes first, so a rehearsal moves its deadline while the job is still in the queue; both lines
# carry this heavy.sh's pid, so concurrent outermost calls in one criterion are told apart.
mark_queued() {
  [[ -n $wait_file ]] || return 0
  queued=1
  echo "queued $$ ${t_start//[!0-9]/}" >>"$wait_file"
}
report_wait() {
  [[ -n $queued ]] || return 0
  metrics_secs "$t_start" "${t_run:-${EPOCHREALTIME:-0}}"
  echo "$$ $REPLY" >>"$wait_file"
  queued=""
}
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP

# capped runs the command in its own named, memory-capped cgroup scope where user systemd exists. It runs in the
# background and is waited for, so a signal reaches the trap at once instead of after the command.
capped() {
  if [[ -n "${CI:-}" ]] || ! systemctl --user show-environment >/dev/null 2>&1; then
    "${tmo[@]}" "$@"
    return
  fi
  scope="inkwell-heavy-$$-$RANDOM.scope"
  systemd-run --user --scope --quiet --collect --unit="$scope" -p MemoryMax="$mem" -p MemorySwapMax=0 ${INKWELL_HEAVY_CPU:+-p CPUQuota="$INKWELL_HEAVY_CPU"} -- "${tmo[@]}" "$@" <&0 &
  local rc=0
  wait $! || rc=$?
  stop_scope
  return "$rc"
}

if ((exclusive)); then
  mark_queued
  for ((i = 0; i < slots; i++)); do
    exec {fd}>"$dir/slot-$i.lock"
    if ! flock -n "$fd"; then
      echo "heavy.sh: exclusive measurement waiting for slot $i…" >&2
      flock "$fd"
    fi
  done
  export INKWELL_HEAVY_HELD=1 INKWELL_HEAVY_SLOT=all
  job_tmpdir
  max_load="${INKWELL_PERF_MAX_LOAD:-$(awk -v n="$(nproc)" 'BEGIN { print n / 4 }')}"
  load_wait="${INKWELL_PERF_LOAD_WAIT:-600}"
  begin=$SECONDS
  until awk -v m="$max_load" '{ exit !($1 <= m) }' /proc/loadavg; do
    if ((SECONDS - begin >= load_wait)); then
      echo "heavy.sh: load average $(cut -d' ' -f1 /proc/loadavg) still above $max_load after ${load_wait}s; refusing to measure" >&2
      outcome=load_timeout
      exit 75
    fi
    sleep 5
  done
  waited=$((SECONDS - begin))
  t_run=${EPOCHREALTIME:-0}
  report_wait
  before=$(cut -d' ' -f1-3 /proc/loadavg)
  set +e
  capped "$@"
  status=$?
  set -e
  after=$(cut -d' ' -f1-3 /proc/loadavg)
  if [[ -n "${INKWELL_PERF_OUT:-}" ]]; then
    mkdir -p "$INKWELL_PERF_OUT"
    printf '{"criterion":"%s","exclusive":true,"slots":%d,"load_before":[%s],"load_after":[%s],"max_load":%s,"waited_seconds":%d,"exit_code":%d}\n' \
      "${INKWELL_GATE_CRITERION:-}" "$slots" "${before// /,}" "${after// /,}" "$max_load" "$waited" "$status" \
      >>"$INKWELL_PERF_OUT/exclusive.jsonl"
  fi
  exit "$status"
fi

# Take the first free slot; the lock is released when this process exits.
waited=0
while :; do
  for ((i = 0; i < slots; i++)); do
    exec {fd}>"$dir/slot-$i.lock"
    if flock -n "$fd"; then
      export INKWELL_HEAVY_HELD=1 INKWELL_HEAVY_SLOT="$i"
      job_tmpdir
      ((waited)) && echo "heavy.sh: slot $i free, starting" >&2
      t_run=${EPOCHREALTIME:-0}
      report_wait
      status=0
      capped "$@" || status=$?
      exit "$status"
    fi
    exec {fd}>&-
  done
  if ! ((waited)); then
    echo "heavy.sh: $slots heavy jobs already running, waiting for a slot…" >&2
    mark_queued
  fi
  waited=1
  sleep 5
done
