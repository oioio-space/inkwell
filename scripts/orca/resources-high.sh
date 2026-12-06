#!/usr/bin/env bash
# Orca hourly precheck: exit 0 when a resource needs attention, 1 when healthy.
# --report prints one finding per line and always exits 0; this script never removes anything.
set -euo pipefail

report=0
if [[ ${1:-} == --report ]]; then report=1; shift; fi
[[ $# == 0 ]] || { echo "usage: $0 [--report]" >&2; exit 2; }
findings=()
add() { findings+=("$1"); }

tmp_dir=${INKWELL_ORCA_TMP_DIR:-/tmp}
tmp_limit=${INKWELL_TMP_WARN_PCT:-25}
tmp_message=$(INKWELL_TMP_WARN_PCT="$tmp_limit" "$(dirname -- "$0")/../tmp-usage.sh" "$tmp_dir" 2>&1 || true)
if [[ $tmp_message =~ is\ ([0-9]+)%\ full ]]; then
  add "tmp: ${BASH_REMATCH[1]}% used (threshold >= ${tmp_limit}%)"
fi

meminfo=${INKWELL_ORCA_MEMINFO:-/proc/meminfo}
mem_available=$(awk '$1 == "MemAvailable:" { print $2; exit }' "$meminfo" 2>/dev/null || true)
swap_total=$(awk '$1 == "SwapTotal:" { print $2; exit }' "$meminfo" 2>/dev/null || true)
swap_free=$(awk '$1 == "SwapFree:" { print $2; exit }' "$meminfo" 2>/dev/null || true)
mem_limit=${INKWELL_ORCA_MIN_MEM_GIB:-4}
swap_limit=${INKWELL_ORCA_MAX_SWAP_GIB:-1}
if [[ $mem_available =~ ^[0-9]+$ ]]; then
  mem_gib=$(awk -v k="$mem_available" 'BEGIN { printf "%.2f", k / 1048576 }')
  if awk -v k="$mem_available" -v lim="$mem_limit" 'BEGIN { exit !(k < lim * 1048576) }'; then
    add "ram: ${mem_gib} GiB available (threshold < ${mem_limit} GiB)"
  fi
fi
if [[ $swap_total =~ ^[0-9]+$ && $swap_free =~ ^[0-9]+$ ]]; then
  swap_used=$((swap_total - swap_free))
  swap_gib=$(awk -v k="$swap_used" 'BEGIN { printf "%.2f", k / 1048576 }')
  if awk -v k="$swap_used" -v lim="$swap_limit" 'BEGIN { exit !(k > lim * 1048576) }'; then
    add "swap: ${swap_gib} GiB used (threshold > ${swap_limit} GiB)"
  fi
fi

home_path=${INKWELL_ORCA_HOME_DISK:-${HOME:-/}}
disk_line=$(df -P -k -- "$home_path" 2>/dev/null | awk 'NR == 2 { sub("%", "", $5); print $3, $4, $5 }' || true)
read -r _disk_used disk_free disk_pct <<<"$disk_line"
disk_pct_limit=${INKWELL_ORCA_DISK_USED_PCT:-90}
disk_free_limit=${INKWELL_ORCA_DISK_FREE_GIB:-50}
if [[ ${disk_pct:-} =~ ^[0-9]+$ && ${disk_free:-} =~ ^[0-9]+$ ]]; then
  disk_free_gib=$(awk -v k="$disk_free" 'BEGIN { printf "%.2f", k / 1048576 }')
  if ((disk_pct >= disk_pct_limit)); then add "disk: ${disk_pct}% used (threshold >= ${disk_pct_limit}%)"; fi
  if awk -v k="$disk_free" -v lim="$disk_free_limit" 'BEGIN { exit !(k < lim * 1048576) }'; then
    add "disk: ${disk_free_gib} GiB free (threshold < ${disk_free_limit} GiB)"
  fi
fi

age_hours=${INKWELL_ORCA_LEFTOVER_AGE_HOURS:-6}
size_limit=${INKWELL_ORCA_LEFTOVER_SIZE_GIB:-1}
leftover_roots=${INKWELL_ORCA_LEFTOVER_ROOTS:-/var/tmp:${HOME:-}/GolandProjects}
IFS=: read -r -a roots <<<"$leftover_roots"
declare -A seen=()
for root in "${roots[@]}"; do
  [[ -d $root && -r $root ]] || continue
  while IFS= read -r -d '' candidate; do
    [[ -z ${seen[$candidate]+x} ]] || continue
    seen[$candidate]=1
    age=$((age_hours * 60))
    [[ -n $(find "$candidate" -maxdepth 0 -mmin "+$age" -print -quit 2>/dev/null) ]] || continue
    size_k=$(du -sk -- "$candidate" 2>/dev/null | awk 'NR == 1 {print $1}') || continue
    [[ $size_k =~ ^[0-9]+$ ]] || continue
    size_gib=$(awk -v k="$size_k" 'BEGIN { printf "%.2f", k / 1048576 }')
    if awk -v k="$size_k" -v lim="$size_limit" 'BEGIN { exit !(k > lim * 1048576) }'; then
      add "leftover: $candidate is ${size_gib} GiB and older than ${age_hours} h (threshold > ${size_limit} GiB)"
    fi
  done < <(find "$root" -maxdepth 3 -type d \( -name 'inkwell-job.*' -o -name 'inkwell-slot.*' -o -path '*/inkwell*/.task' \) -readable -print0 2>/dev/null)
done

repo=${INKWELL_ORCA_WORKTREE_REPO:-${HOME:-}/GolandProjects/inkwell}
max_worktrees=${INKWELL_ORCA_MAX_WORKTREES:-4}
if [[ -d $repo ]] && worktree_count=$(git -C "$repo" worktree list --porcelain 2>/dev/null | awk '/^worktree / {n++} END {print n+0}'); then
  if ((worktree_count > max_worktrees)); then
    add "worktrees: ${worktree_count} checkouts (threshold > ${max_worktrees})"
  fi
fi

if ((report)); then
  if ((${#findings[@]} > 0)); then printf '%s\n' "${findings[@]}"; fi
  exit 0
fi
((${#findings[@]} > 0))
