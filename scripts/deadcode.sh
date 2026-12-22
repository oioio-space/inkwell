#!/usr/bin/env bash
# Audit lot 1: exported functions unreachable from production command roots. The baseline is exactly that set (block
# DC1): a name the analyzer reports and scripts/deadcode-baseline.txt lacks is new, a baseline line it no longer reports
# is stale; either fails, each named.
# Usage: scripts/deadcode.sh [--report FILE] [--baseline FILE]
#   --report FILE    compare a saved `deadcode -json` output instead of running the analyzer (scripts/deadcode_test.py)
#   --baseline FILE  compare against FILE instead of scripts/deadcode-baseline.txt
set -euo pipefail
usage() { echo "usage: scripts/deadcode.sh [--report FILE] [--baseline FILE]" >&2; exit 2; }
baseline="" report=""
while (($#)); do
  (($# >= 2)) || usage
  case "$1" in
    --report) report="$(realpath "$2")"; shift 2 ;;
    --baseline) baseline="$(realpath "$2")"; shift 2 ;;
    *) usage ;;
  esac
done
cd "$(dirname "${BASH_SOURCE[0]}")/.."
baseline="${baseline:-scripts/deadcode-baseline.txt}"
if [[ -z "$report" ]]; then
  # Pin to the same x/tools version as go.mod; never silently upgrade the analyzer. Raised from v0.52.0 to
  # v0.52.1-0.20261106145633-d407941a339a with block LP1 (2026-11-24), to v0.53.0 with DEP4 (2026-12-07), then to
  # v0.54.0 with DEP5 (2026-12-21).
  version="$(go list -m -f '{{.Version}}' golang.org/x/tools)"
  [[ "$version" == v0.54.0 ]] || { echo "deadcode: expected x/tools v0.54.0, got $version" >&2; exit 1; }
  report="$(mktemp)"
  trap 'rm -f "$report"' EXIT
  go run golang.org/x/tools/cmd/deadcode -json ./cmd/... > "$report"
fi
# Methods are represented as (Receiver).Method; keep exported names only. One line per difference: "new\tNAME" or
# "stale\tNAME", sorted within each kind. The report must be exactly one JSON value, an array or the analyzer's
# `null` for "nothing dead": an empty or truncated file, or any other shape, is an error, never "no findings".
diff="$(jq -n -r --rawfile baseline "$baseline" '
  input as $report
  | if ($report | type) == "array" or $report == null then . else error("deadcode report is not an array") end
  | if ([limit(1; inputs)] | length) > 0 then error("deadcode report holds more than one JSON value") else . end
  | ($baseline | split("\n") | map(gsub("^\\s+|\\s+$"; "") | select(length > 0 and (startswith("#") | not)))
   | unique) as $known
  | ([($report // [])[] | .Path as $pkg | .Funcs[]
      | select(.Name | split(".") | last | test("^\\p{Lu}"))
      | $pkg + "." + .Name] | unique) as $found
  | (($found - $known)[] | "new\t" + .), (($known - $found)[] | "stale\t" + .)
' "$report")"
if [[ -n "$diff" ]]; then
  stale=0
  while IFS=$'\t' read -r kind name; do
    if [[ "$kind" == new ]]; then
      printf '✗ new unreachable exported function: %s\n' "$name"
    else
      printf '✗ stale baseline line, now reachable or gone: %s\n' "$name"
      stale=1
    fi
  done <<< "$diff"
  if ((stale)); then
    echo "  why a stale name is reachable: go run golang.org/x/tools/cmd/deadcode -whylive=NAME ./cmd/..." >&2
  fi
  exit 1
fi
echo "✓ deadcode: the baseline is exactly the unreachable exported functions"
