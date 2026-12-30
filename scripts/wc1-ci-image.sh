#!/usr/bin/env bash
# The native WC1 walk (scripts/wc1-webkit.sh --native-only) inside the pinned CI image: WebKitGTK 2.52.6 on Ubuntu
# 24.04, the engine the `desktop-walk` job runs and a newer host does not (block WK1b). The host builds the instrumented
# frontend; the container compiles and runs the Go walk with the host's Go toolchain and module cache, read-only and
# offline. The container's `mise` is a stub: the frontend is already built and `go` is on PATH. The container is
# scripts/ci-image.sh's (TB1c1): the runner's 4 CPUs (--cpus 4, the `desktop-walk` job's size) and the SELinux label
# lifted on the mounted tree, which the walk's former container invocation did not set.
#   scripts/wc1-ci-image.sh ABSOLUTE_EVIDENCE_DIR      (WC1_NATIVE_COUNT and WC1_NATIVE_RUN: see wc1-webkit.sh)
set -euo pipefail
out="${1:?absolute evidence directory required}"
[[ "$out" = /* && -d "$out" ]] || { echo "Expected an existing absolute evidence directory" >&2; exit 2; }
cd "$(dirname "$0")/.."
tree="$PWD"

go_bin="$(mise which go)"
goroot="$(cd "$(dirname "$go_bin")/.." && pwd)"
modcache="$(go env GOMODCACHE)"

INKWELL_E2E_BROWSER=chromium mise run e2e:build

mkdir -p "$out/stub"
# shellcheck disable=SC2016 # the stub's $1 is for the stub, not this shell
printf '#!/bin/sh\n# wc1-ci-image.sh: the frontend is built on the host and go is on PATH.\n[ "$1" = which ] && exit 1\nexit 0\n' \
    >"$out/stub/mise"
chmod +x "$out/stub/mise"

# The pinned image through scripts/ci-image.sh (TB1c1: the one podman invocation), with the desktop-walk job's powers
# (--privileged and --ipc=host: WebKit's bubblewrap sandbox, Mutter) and the walk's mounts; keep-id, the memory cap and
# the working directory are the wrapper's. The Go build cache persists between runs in .task/wc1-gocache.
gocache="$tree/.task/wc1-gocache"
mkdir -p "$gocache"
exec scripts/ci-image.sh --privileged --ipc-host \
    -v "$out:$out" -v "$goroot:$goroot:ro" -v "$modcache:$modcache:ro" \
    -e WC1_NATIVE_COUNT="${WC1_NATIVE_COUNT:-1}" -e WC1_NATIVE_RUN="${WC1_NATIVE_RUN:-}" \
    -e GOROOT="$goroot" -e GOMODCACHE="$modcache" \
    -e GOFLAGS=-mod=readonly -e GOPROXY=off -e GOTOOLCHAIN=local -e GOCACHE="$gocache" \
    -e CGO_CFLAGS="-O2 -Wno-deprecated-declarations" \
    -e PATH="$out/stub:$goroot/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin" \
    -- bash scripts/wc1-webkit.sh --native-only "$out"
