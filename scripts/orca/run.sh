#!/usr/bin/env bash
# Resume a block's orchestration Run (block ORC4, docs/plans/2026-12-29-orc4-orca-alignment.md): scripts/worktree.sh
# records the Run it creates for a block in the worktree's git metadata folder (`orca-run`); this script makes it the
# bound Run again (`orca-ide orchestration run-use`) and prints its id, so a resumed session coordinates the block's own
# Run and its workers land in it. Without a recorded Run it fails (ORC4-3): the worktree was made without Orca.
# Usage: scripts/orca/run.sh <block>
set -euo pipefail
block=${1:-}
[[ $# -eq 1 && $block =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]] || { echo "usage: $0 <block>" >&2; exit 2; }
# Block worktrees are siblings of the main tree (as scripts/worktree.sh places them), wherever the caller stands.
main=$(dirname "$(git rev-parse --path-format=absolute --git-common-dir)")
path=$(dirname "$main")/inkwell-$block
[[ -d $path ]] && runfile=$(git -C "$path" rev-parse --git-dir)/orca-run
[[ -f ${runfile:-} ]] || {
  hint="scripts/worktree.sh $block creates the tree and its Run"
  [[ -z ${runfile:-} ]] || hint="scripts/worktree.sh records one only when it creates the tree; run \`orca-ide \
orchestration run-create --environment local --objective \"inkwell block $block\" --json\` and write its runId to $runfile"
  echo "orca run: none recorded for $block ($hint)" >&2
  exit 1
}
id=$(<"$runfile")
orca=${ORCA_CLI_COMMAND:-orca-ide} # never bare `orca`: /usr/bin/orca is the GNOME screen reader
timeout -k 5 60 "$orca" orchestration run-use --environment local --id "$id" >/dev/null
echo "$id"
