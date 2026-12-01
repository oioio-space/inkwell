#!/usr/bin/env bash
# The one system-package install of the CI jobs (block CI3h, docs/plans/2026-12-01-ci3h-e2e-setup.md).
# Usage: scripts/ci-apt.sh --key LIST...   print the cache key and its image-less restore key (key=..., restore-key=...)
#        scripts/ci-apt.sh LIST...         install the packages of .github/apt/LIST.txt, all in one apt transaction
# apt keeps its lists and downloaded .debs in $CI_APT_DIR (default ~/.cache/ci-apt) through a config file exported as
# APT_CONFIG in $GITHUB_ENV, so the job's later apt calls see the same lists, and the directory can be cached
# (.github/actions/apt-packages). The cache key names the image, the architecture, the package set and the image
# version; a marker file holds the key the directory was filled for.
#   exact hit  (marker == key): the image's dpkg state is the one the lists resolved against: install --no-download.
#   partial    (older marker):  update, then --download-only fetches only the .debs the cache lacks, then install.
#   miss       (no marker):     the same from empty.
# Every apt call is shown (no -qq), retried by apt itself (Acquire::Retries), and runs under `timeout` with what is
# left of CI_APT_BUDGET_S (default 480): past it the script stops naming the phase, exit 124, instead of letting the
# job reach its cap. An apt failure ends at once with apt's exit code.
set -uo pipefail
T0=$SECONDS
BUDGET=${CI_APT_BUDGET_S:-480}
DIR=${CI_APT_DIR:-$HOME/.cache/ci-apt}
LIST_DIR=${CI_APT_LIST_DIR:-$(dirname "${BASH_SOURCE[0]}")/../.github/apt}

die() { echo "ci-apt: $*" >&2; exit 2; }

mode=install
if [[ ${1:-} == --key ]]; then mode=key; shift; fi
[[ $# -gt 0 ]] || die "usage: ci-apt.sh [--key] LIST..."

# packages: the sorted, de-duplicated names of the lists (comments and blank lines dropped).
packages=()
for list in "$@"; do
  [[ $list =~ ^[a-z0-9-]+$ && -f $LIST_DIR/$list.txt ]] || die "unknown list '$list' (no $LIST_DIR/$list.txt)"
done
mapfile -t packages < <(for list in "$@"; do sed -e 's/#.*//' -e 's/[[:space:]]//g' "$LIST_DIR/$list.txt"; done | grep -v '^$' | sort -u)
set_hash=$(printf '%s\n' "${packages[@]}" | sha256sum | cut -c1-16)
restore_key="apt-v1-${ImageOS:-unknown}-$(uname -m)-$set_hash-"
key="$restore_key${ImageVersion:-unknown}"

if [[ $mode == key ]]; then
  printf 'key=%s\nrestore-key=%s\n' "$key" "$restore_key"
  exit 0
fi

mkdir -p "$DIR/lists" "$DIR/archives"
conf=$DIR/apt.conf
cat >"$conf" <<CONF
Dir::State::Lists "$DIR/lists";
Dir::Cache::Archives "$DIR/archives";
Acquire::Retries "3";
CONF
[[ -z ${GITHUB_ENV:-} ]] || echo "APT_CONFIG=$conf" >>"$GITHUB_ENV"

# run_apt PHASE ARGS...: one apt-get call under the remaining budget, its time reported.
run_apt() {
  local phase=$1 left rc start=$SECONDS
  shift
  left=$((BUDGET - (SECONDS - T0)))
  if ((left <= 0)); then
    echo "ci-apt: over budget in $phase after $((SECONDS - T0))s" >&2
    exit 124
  fi
  sudo timeout -k 3 "$left" env APT_CONFIG="$conf" DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=a \
    apt-get "$@"
  rc=$?
  # timeout exits 124, or 137 when apt ignored the TERM and needed the KILL; an apt killed otherwise (137 before the
  # budget ran out, e.g. out of memory) keeps its own code.
  if ((rc == 124 || (rc == 137 && SECONDS - start >= left))); then
    echo "ci-apt: over budget in $phase after $((SECONDS - T0))s" >&2
    exit 124
  fi
  ((rc == 0)) || exit "$rc"
  echo "ci-apt: $phase $((SECONDS - start))s"
}

marker=$(cat "$DIR/marker" 2>/dev/null || true)
install_args=(-y --no-install-recommends "${packages[@]}")
if [[ $marker == "$key" ]]; then
  echo "ci-apt: cache hit"
  run_apt install install --no-download "${install_args[@]}"
else
  if [[ -n $marker ]]; then echo "ci-apt: cache partial"; else echo "ci-apt: cache miss"; fi
  run_apt update update
  run_apt download install --download-only "${install_args[@]}"
  run_apt install install "${install_args[@]}"
  run_apt autoclean autoclean
  echo "$key" >"$DIR/marker"
fi
sudo chown -R "$(id -u):$(id -g)" "$DIR"
