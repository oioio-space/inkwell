#!/usr/bin/env bash
# A block's worktree, usable at once (block CI3a, 2026-11-24): `../inkwell-<block>` on a new branch `<block>` from
# [base] (default main), prepared by scripts/worktree-prepare.sh (mise trusted, API keys linked, sidecars, tools,
# frontend packages and Wails bindings: without the last three a worktree's frontend criteria failed on a missing
# biome, node_modules and bindings, OBS1 2026-11-25). Prints the path on its last line.
# Usage: scripts/worktree.sh <block> [base]
#        scripts/worktree.sh --remove <block>
# Without it a new worktree failed three ways: mise refused its untrusted mise.toml, scripts/claude-or.sh and
# scripts/review-or.py found no OPENROUTER_API_KEY (exit 3), internal/app tests failed on « typst.gz is not in this
# build ». Refuses an existing path or branch; on any later failure removes what it created.
#
# Locked from birth (block ORC2, docs/plans/2026-12-21-orc2-worktree-lock.md): `git worktree add --lock` writes
# .git/worktrees/<id>/locked atomically, so `git worktree remove` (even --force once), `move` and `prune` refuse the
# worktree; on 2026-12-12 an unattended agent removed three unlocked block worktrees, then ran `git worktree unlock` on
# the one locked by hand. --remove is the only way out, the integrator's: it archives what git would lose (the diff
# against HEAD, untracked and ignored files outside the regenerable list) under ~/inkwell-archive, then removes the
# worktree with --force twice (one step: the lock never lifts while the tree stays) and deletes the branch once merged
# into main. .claude/hooks/worktree-guard.sh refuses every other unlock, remove or move
# (`prune` stays allowed: it never touches a locked entry).
# A reachable Orca CLI gets one orchestration Run per block, its id kept in the worktree's git metadata folder, and
# shows the tree « in-progress » on its board (block ORC4, docs/plans/2026-12-29-orc4-orca-alignment.md). The CLI is
# `orca-ide`, never bare `orca`: /usr/bin/orca is the GNOME screen reader.
set -euo pipefail
reason_for() { printf "inkwell block %s: only \`scripts/worktree.sh --remove %s\` removes it (ORC2)" "$1" "$1"; }
main=$(dirname "$(git rev-parse --path-format=absolute --git-common-dir)")
orca=${ORCA_CLI_COMMAND:-orca-ide}

# Untracked or ignored paths that are rebuilt, never archived: dependencies, build outputs, caches, and the link to
# the main tree's secrets (mise.local.toml, never copied anywhere). Matched on a path's components.
regenerable() {
  case "/$1" in
    */node_modules | */node_modules/* | */__pycache__ | */__pycache__/*) return 0 ;;
    /frontend/bindings* | /frontend/dist* | /internal/sidecar/bin* | /bin | /bin/* | /dist | /dist/*) return 0 ;;
    /.typstdeps* | /mise.local.toml | /coverage.* | /go-test.*.json | /junit.xml | /sbom.cdx.json) return 0 ;;
  esac
  return 1
}

remove() {
  local block=$1 path archive list rel status
  path=$(dirname "$main")/inkwell-$block
  git -C "$main" worktree list --porcelain | grep -qxF "worktree $path" ||
    { echo "worktree: $path is not a worktree of $main" >&2; exit 1; }
  [[ $(git -C "$path" branch --show-current) == "$block" ]] ||
    { echo "worktree: $path is not on branch $block" >&2; exit 1; }
  archive=${INKWELL_ARCHIVE:-$HOME/inkwell-archive}/$(date +%F)/$block-worktree
  [[ ! -e $archive ]] || { echo "worktree: $archive already exists" >&2; exit 1; }
  mkdir -p "$archive"
  git -C "$path" diff --binary HEAD >"$archive/uncommitted.patch"
  [[ -s $archive/uncommitted.patch ]] || rm "$archive/uncommitted.patch"
  # Fail closed: the listing goes to a file under `set -e` (a process substitution's status is never checked), so a
  # failed `git status` stops the removal with nothing removed. Untracked files are listed one by one (-uall), so a
  # regenerable directory inside an untracked one is skipped too; ignored directories stay collapsed.
  list=$archive.list
  # shellcheck disable=SC2064 # expanded now on purpose: $list is local to this function and gone when EXIT fires
  trap "rm -f -- $(printf %q "$list")" EXIT
  git -C "$path" status --porcelain=v1 -z --ignored --untracked-files=all >"$list"
  while IFS= read -r -d '' status; do
    [[ ${status:0:3} == '?? ' || ${status:0:3} == '!! ' ]] || continue
    rel=${status:3}
    rel=${rel%/}
    regenerable "$rel" && continue
    mkdir -p "$archive/$(dirname "$rel")"
    cp -a "$path/$rel" "$archive/$rel"
  done <"$list"
  rm "$list"
  rmdir "$archive" 2>/dev/null || echo "worktree: archived $path in $archive" >&2
  git -C "$main" worktree remove --force --force "$path"
  # The ancestor check is the merge proof; -D because -d rechecks against the main checkout's HEAD, which may not be
  # main, and would fail after the tree is gone.
  if git -C "$main" merge-base --is-ancestor "$block" main; then
    git -C "$main" branch -D "$block" >/dev/null
  else
    echo "worktree: branch $block is not merged into main; kept" >&2
  fi
  echo "removed $path"
}

# Create the block's orchestration Run and record its id; Orca is optional, so any failure is only a warning.
orca_run() {
  local json id runfile
  # shellcheck disable=SC2015 # intended: the warning covers a failure of any step of the chain, the last included
  command -v "$orca" >/dev/null &&
    json=$(timeout -k 5 60 "$orca" orchestration run-create --environment local --objective "inkwell block $block" --json) &&
    id=$(python3 -I -c 'import json, sys; i = json.load(sys.stdin)["result"]["runId"]; assert i; print(i)' <<<"$json" 2>/dev/null) &&
    runfile=$(git -C "$path" rev-parse --git-dir)/orca-run &&
    printf '%s\n' "$id" >"$runfile" &&
    echo "orca run: $id" >&2 \
    || { echo "worktree: no Orca run for $block (orca unreachable or failed)" >&2; }
}

# Show the block in progress on Orca's board; the same tolerance.
orca_status() {
  # shellcheck disable=SC2015 # intended: as in orca_run
  command -v "$orca" >/dev/null &&
    timeout -k 5 60 "$orca" worktree set --environment local --worktree "path:$path" --workspace-status in-progress \
      --comment "inkwell block $block" >/dev/null \
    || echo "worktree: no Orca status for $block (orca unreachable or failed)" >&2
}

if [[ ${1:-} == --remove ]]; then
  [[ $# -eq 2 && $2 =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]] || { echo "usage: $0 --remove <block>" >&2; exit 2; }
  remove "$2"
  exit 0
fi

block=${1:-}
base=${2:-main}
[[ $# -le 2 && $block =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]] ||
  { echo "usage: $0 <block> [base] | $0 --remove <block>" >&2; exit 2; }
path=$(dirname "$main")/inkwell-$block
[[ ! -e $path && ! -L $path ]] || { echo "worktree: $path already exists" >&2; exit 1; }
! git -C "$main" show-ref --verify --quiet "refs/heads/$block" || { echo "worktree: branch $block already exists" >&2; exit 1; }
git -C "$main" rev-parse --verify --quiet "$base^{commit}" >/dev/null || { echo "worktree: unknown base $base" >&2; exit 1; }

created=
cleanup() {
  [[ -n $created ]] || return 0
  echo "worktree: failed; removing $path and branch $block" >&2
  git -C "$main" worktree remove --force --force "$path" || true
  git -C "$main" branch -D "$block" >/dev/null || true
}
trap cleanup EXIT

git -C "$main" worktree add -q --lock --reason "$(reason_for "$block")" -b "$block" "$path" "$base"
created=1
"$(dirname "$0")/worktree-prepare.sh" "$path" "$main"
created=
orca_run
orca_status
echo "$path"
