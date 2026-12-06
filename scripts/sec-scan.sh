#!/usr/bin/env bash
# Code vulnerability gate: gosec (Go SAST) + govulncheck (reachable dep/stdlib CVEs).
# Output is intentionally NOT routed through rtk: for a security gate the specific
# finding (rule id, file, severity) must always be visible. gosec -quiet keeps clean
# runs short.
#
#   --staged : skip entirely when no Go files are staged (used by the pre-commit hook)
#   (default): scan the whole module (used by CI / on demand)
set -euo pipefail

repo_root="$(git rev-parse --show-toplevel)"
cd "$repo_root"

# The pinned gosec and govulncheck, not a stale build earlier on PATH (scripts/pinned-path.sh).
# shellcheck source=scripts/pinned-path.sh
source scripts/pinned-path.sh
./scripts/check-pinned-tools.sh

if [[ "${1:-}" == "--staged" ]]; then
  if [[ -z "$(git diff --cached --name-only --diff-filter=ACM -- '*.go')" ]]; then
    echo "✓ No staged Go files — skipping code vuln scan."
    exit 0
  fi
fi

# gosec: static analysis for insecure Go patterns.
# Agent worktrees under .claude/ are nested checkouts with work in progress, not this module.
# The analyzer GOPATH fixtures intentionally use fake syscall packages and are
# not module-buildable production code. analysistest checks their diagnostics.
# third_party/ holds separate upstream modules vendored with a minimal recorded patch (third_party/*/ORIGIN.md), as
# vendor/ is for gosec by default: our own code is scanned, theirs is reviewed at vendoring (PQ1e, 2026-12-06).
gosec -quiet -exclude-dir=.claude -exclude-dir=tools/archexec/testdata -exclude-dir=third_party ./...

# govulncheck: only reports vulnerabilities reachable from this module's code.
govulncheck ./...
