#!/usr/bin/env bash
# Runs a command in a scratch folder of its own, on disk, removed when the command ends (block TMP1,
# docs/plans/2026-11-29-tmp1-temp-leak.md).
#
#   scripts/scratch.sh [--app] <name> <command> [args…]
#
# - The folder is $INKWELL_SCRATCH_ROOT/<name>.XXXXXX (default ~/.cache/inkwell/scratch), never /tmp: /tmp is a
#   RAM-backed tmpfs, and 9.4 GB of hand-made profiles, clones and run outputs left in a session scratchpad
#   filled it on 2026-11-29. The command sees it as INKWELL_SCRATCH, with TMPDIR inside it.
# - It is removed when the command exits, fails or is interrupted (INT, TERM, HUP). The command and its children
#   hold a lock on it; a folder whose lock nobody holds any more (its scratch.sh was killed with SIGKILL) is
#   removed by the next scratch.sh, so a leak lasts until the next run at most.
# - --app also creates and exports a fresh profile for launching inkwell (CLAUDE.md, « Pièges connus »):
#   INKWELL_DOCS, INKWELL_HOME, XDG_CONFIG_HOME, XDG_DATA_HOME and XDG_STATE_HOME, each a new empty folder (never
#   empty variables, which would fall back on the real documents). XDG_CACHE_HOME stays the user's: it only holds the extracted sidecars,
#   checked against their pinned SHA-256 before each launch, and a fresh one per profile copied 130 MB each time.
# - What must outlive the command (captures, reports) is written elsewhere, e.g. gates/<block>/; a checkout that
#   outlives one command is a worktree (scripts/worktree.sh).
set -euo pipefail
app=0
if [[ ${1:-} == --app ]]; then
  app=1
  shift
fi
[[ $# -ge 2 ]] || { sed -n '2,18p' "$0" | sed 's/^# \{0,1\}//' >&2; exit 2; }
name=$1
shift
[[ $name =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]] || { echo "scratch.sh: name must be [A-Za-z0-9._-]: $name" >&2; exit 2; }

root="${INKWELL_SCRATCH_ROOT:-${XDG_CACHE_HOME:-$HOME/.cache}/inkwell/scratch}"
mkdir -p -- "$root"

# Folders of killed runs: nobody holds their lock. -mmin +1 spares a folder between its mktemp and its flock; the
# name pattern spares heavy/, where scripts/heavy.sh keeps its job folders under the same root.
# shellcheck source=scripts/reclaim-unheld.sh
. "$(dirname -- "${BASH_SOURCE[0]}")/reclaim-unheld.sh"
reclaim_unheld "$root" -maxdepth 1 -mindepth 1 -type d -name '*.??????' -user "$UID" -mmin +1

dir="$(mktemp -d -p "$root" "$name.XXXXXX")"
trap 'rm -rf -- "$dir"' EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
exec {lock_fd}<"$dir"
flock -n "$lock_fd"

export INKWELL_SCRATCH="$dir" TMPDIR="$dir/tmp"
mkdir -m 700 -- "$TMPDIR"
if ((app)); then
  for pair in INKWELL_DOCS:docs INKWELL_HOME:home XDG_CONFIG_HOME:config XDG_DATA_HOME:data XDG_STATE_HOME:state; do
    mkdir -m 700 -- "$dir/${pair#*:}"
    export "${pair%%:*}=$dir/${pair#*:}"
  done
fi
"$(dirname -- "${BASH_SOURCE[0]}")/tmp-usage.sh" || true

# In the background, so that a signal to this script alone (timeout, kill) reaches the command at once instead of
# waiting for it to end; <&0 keeps its standard input, which a background command would otherwise lose.
"$@" <&0 &
child=$!
for sig in HUP INT TERM; do
  # shellcheck disable=SC2064 # $sig and $child are meant to be expanded now
  trap "kill -$sig $child 2>/dev/null; wait $child; exit \$((128 + \$(kill -l $sig)))" "$sig"
done
wait "$child" # its status is this script's; the EXIT trap removes the folder
