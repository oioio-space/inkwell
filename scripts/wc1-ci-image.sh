#!/usr/bin/env bash
# The native WC1 walk (scripts/wc1-webkit.sh --native-only) inside the pinned CI image: WebKitGTK 2.52.6 on Ubuntu
# 24.04, the engine the `desktop-walk` job runs and a newer host does not (block WK1b). The host builds the instrumented
# frontend; the container compiles and runs the Go walk with the host's Go toolchain and module cache, read-only and
# offline. The container's `mise` is a stub: the frontend is already built and `go` is on PATH.
#   scripts/wc1-ci-image.sh ABSOLUTE_EVIDENCE_DIR      (WC1_NATIVE_COUNT repeats the walk, as in wc1-webkit.sh)
set -euo pipefail
out="${1:?absolute evidence directory required}"
[[ "$out" = /* && -d "$out" ]] || { echo "Expected an existing absolute evidence directory" >&2; exit 2; }
cd "$(dirname "$0")/.."
tree="$PWD"

image="$(sed -n 's/^CI_IMAGE=//p' .github/ci-image-pin.env)"
[[ -n "$image" ]] || { echo "wc1-ci-image: no CI_IMAGE in .github/ci-image-pin.env" >&2; exit 2; }
go_bin="$(mise which go)"
goroot="$(cd "$(dirname "$go_bin")/.." && pwd)"
modcache="$(go env GOMODCACHE)"

INKWELL_E2E_BROWSER=chromium mise run e2e:build

mkdir -p "$out/stub"
# shellcheck disable=SC2016 # the stub's $1 is for the stub, not this shell
printf '#!/bin/sh\n# wc1-ci-image.sh: the frontend is built on the host and go is on PATH.\n[ "$1" = which ] && exit 1\nexit 0\n' \
    >"$out/stub/mise"
chmod +x "$out/stub/mise"

# --privileged and --ipc=host as ci.yml's desktop-walk container (WebKit's bubblewrap sandbox, Mutter); keep-id so
# the walk writes the tree as its owner. Rootless podman runs the container in its own scope, outside heavy.sh's
# cgroup: --memory caps it the same (8 GB, no swap). The Go build cache persists between runs in .task/wc1-gocache.
gocache="$tree/.task/wc1-gocache"
mkdir -p "$gocache"
exec podman run --rm --privileged --init --ipc=host --userns=keep-id --user "$(id -u)" \
    --memory 8g --memory-swap 8g \
    -v "$tree:$tree" -v "$out:$out" -v "$goroot:$goroot:ro" -v "$modcache:$modcache:ro" \
    -e CI=1 -e WC1_NATIVE_COUNT="${WC1_NATIVE_COUNT:-1}" -e GOROOT="$goroot" -e GOMODCACHE="$modcache" \
    -e GOFLAGS=-mod=readonly -e GOPROXY=off -e GOTOOLCHAIN=local -e GOCACHE="$gocache" -e HOME=/tmp \
    -e CGO_CFLAGS="-O2 -Wno-deprecated-declarations" \
    -e PATH="$out/stub:$goroot/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin" \
    -w "$tree" "$image" bash scripts/wc1-webkit.sh --native-only "$out"
