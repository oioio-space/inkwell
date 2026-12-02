#!/usr/bin/env bash
# The packages `test:ci` tests (block CI4b, docs/plans/2026-12-02-ci4b-jobs-on-image.md): every package of the module,
# less the ones INKWELL_HOST_TESTS names. CI sets it to the packages the host job tests (they need the runner's systemd
# user manager, which a container lacks); unset, as on a developer machine, it is `go list ./...`.
set -euo pipefail

if [[ -z "${INKWELL_HOST_TESTS:-}" ]]; then
  exec go list ./...
fi
# Both lists are read before anything is printed, so a failing `go list` stops the script (set -e) instead of
# leaving an empty list that would make test:ci test the root package alone.
all="$(go list ./...)"
# The patterns are split into words on purpose.
# shellcheck disable=SC2086
host="$(go list $INKWELL_HOST_TESTS)"
[[ -n "$host" ]] || { echo "test-pkgs: INKWELL_HOST_TESTS (${INKWELL_HOST_TESTS}) matches no package" >&2; exit 1; }
grep -vxF -f <(printf '%s\n' "$host") <<<"$all"
