#!/usr/bin/env bash
# Audit M4: statement-weighted coverage per package, after merging profile blocks.
#   scripts/cover.sh          # (re)generate coverage.out + check every package
#   scripts/cover.sh --check  # reuse coverage.out (or generate) + check every package
#
# COVER_MIN defaults to 85; exemptions are listed explicitly below.
# When CI splits the tests between two machines (CI4b), INKWELL_HOST_TESTS names the packages the host job ran: its
# profile, coverage.host.out, is then required, and merged with the others.
set -euo pipefail

repo_root="$(git rev-parse --show-toplevel)"
cd "$repo_root"

# In --check mode reuse coverage.out if a prior task (test:ci) already produced it;
# otherwise generate it. Plain mode always regenerates.
if [[ "${1:-}" != "--check" || ! -f coverage.out ]]; then
  go test -short -timeout=8m -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...
fi

# The nested protocol module is not traversed by the root module's ./....
# Record its own tests as well as coverage contributed by root-module tests.
if [[ "${1:-}" != "--check" || ! -f coverage.protocol.out ]]; then
  (cd protocol && go test -short -timeout=8m -covermode=atomic -coverpkg=./... -coverprofile=../coverage.protocol.out ./...)
fi

# Explicit exemptions only: main wiring covered by e2e, and a test helper.
# cmd/sidecar-fetch, cmd/inkwell-relay and internal/sidecar/fetch are NOT exempt.
module="$(sed -n 's/^module[[:space:]]\{1,\}\([^[:space:]]\{1,\}\).*/\1/p' go.mod | head -n 1)"
profiles=(coverage.out coverage.protocol.out)
# Only a split run reads the host profile: a stale coverage.host.out left in a local tree never counts.
if [[ -n "${INKWELL_HOST_TESTS:-}" ]]; then
  [[ -s coverage.host.out ]] || { echo "✗ coverage: INKWELL_HOST_TESTS is set, so coverage.host.out is required and it is absent or empty" >&2; exit 1; }
  profiles+=(coverage.host.out)
fi
min="${COVER_MIN:-85}"
awk -v module="$module" -v min="$min" '
$1 == "mode:" { next }
{
  block=$1
  weights[block]=$2
  counts[block]+=$3
}
END {
  # -coverpkg=./... repeats blocks across test binaries: merge counts first.
  for (block in weights) {
    pkg=block
    sub(/:[0-9]+[.][0-9]+,[0-9]+[.][0-9]+$/, "", pkg)
    sub(/\/[^/]+$/, "", pkg)
    statements[pkg]+=weights[block]
    if (counts[block] > 0) covered[pkg]+=weights[block]
  }
  for (pkg in statements) {
    # Only this module and its protocol module are measured: a vendored upstream module (third_party/, PQ1e) enters
    # the profile through -coverpkg=./... with its replace, but its tests belong upstream, not to this module.
    if (index(pkg, module "/") != 1 && pkg != module) continue
    # The vector generator is offline fixture tooling, not shipped runtime code.
    if (pkg == module "/protocol/cmd/vectors") continue
    if (pkg == module "/cmd/inkwell" || pkg == module "/internal/transport/transporttest") continue
    if (!statements[pkg]) continue
    all_statements+=statements[pkg]; all_covered+=covered[pkg]
    pct=100*covered[pkg]/statements[pkg]
    printf "%s: %.1f%% (minimum %s%%)\n", pkg, pct, min
    if (pct < min) { failed=1; printf "✗ coverage: %s is below %s%%\n", pkg, min > "/dev/stderr" }
  }
  if (all_statements) printf "Total coverage (after exemptions): %.1f%%\n", 100*all_covered/all_statements
  if (!all_statements) { print "✗ coverage: empty profile" > "/dev/stderr"; failed=1 }
  exit failed
}' "${profiles[@]}"
