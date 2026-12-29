#!/usr/bin/env bash
# One way to run a command in the pinned CI image (.github/ci-image-pin.env), the engine and interpreters the `ci` job
# runs (block TB1c1; docs/plans/2026-12-29-tb1c1-clock-harness.md, « scripts/ci-image.sh »). The tree is mounted at its
# own path and is the working directory; the container runs as the caller (keep-id) with the runner's quota: --cpus 4
# (a CFS share of the host's cores, podman-run(1): the runner's 4 vCPU, not their speed), 8 GB without swap. Rootless
# podman runs outside heavy.sh's cgroup: the memory cap here is the same one. On an SELinux host the mounted tree is
# unreadable without --security-opt label=disable (the files keep the host's labels; podman-run(1), « Labeling »).
#   scripts/ci-image.sh [--privileged] [--ipc-host] [--cpus N] [-v SRC:DST[:opts]]… [-e NAME=VALUE]… -- CMD…
# --privileged and --ipc-host are the `desktop-walk` job's powers (WebKit's bubblewrap sandbox, Mutter's /dev/shm):
# only a caller that runs a browser asks for them (scripts/wc1-ci-image.sh); a test run does not.
set -euo pipefail
cd "$(dirname "$0")/.."
tree="$PWD"

usage() { sed -n '2,11p' "$0" | sed 's/^# \{0,1\}//' >&2; exit 2; }

image="$(sed -n 's/^CI_IMAGE=//p' .github/ci-image-pin.env)"
[[ -n "$image" ]] || { echo "ci-image: no CI_IMAGE in .github/ci-image-pin.env" >&2; exit 2; }

opts=()
cpus=4
while [[ $# -gt 0 ]]; do
    case "$1" in
        --privileged) opts+=(--privileged); shift ;;
        --ipc-host) opts+=(--ipc=host); shift ;;
        --cpus) [[ ${2:-} =~ ^[0-9]+(\.[0-9]+)?$ ]] || usage; cpus="$2"; shift 2 ;;
        -v|-e) [[ -n ${2:-} ]] || usage; opts+=("$1" "$2"); shift 2 ;;
        --) shift; break ;;
        *) usage ;;
    esac
done
[[ $# -gt 0 ]] || usage

exec podman run --rm --init --userns=keep-id --user "$(id -u)" --security-opt label=disable \
    --cpus "$cpus" --memory 8g --memory-swap 8g \
    -v "$tree:$tree" -e CI=1 -e HOME=/tmp ${opts[@]+"${opts[@]}"} -w "$tree" "$image" "$@"
