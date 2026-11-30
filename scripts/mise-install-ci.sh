#!/usr/bin/env bash
# The one tool install of the CI (block CI3g, docs/plans/2026-11-30-ci3g-mise-618.md).
# Usage: scripts/mise-install-ci.sh [mise install arguments...]
# Runs `mise install --locked [args]` with debug logging, its output shown as it comes. GitHub's release storage
# sometimes answers a download with the non-standard status 618 (an expired signed URL); mise only fails on 4xx and
# 5xx, saves that error body as the asset, and the lockfile checksum then refuses it (« Checksum mismatch »). Only
# that signature — a 618 on a release download and a mismatch naming the same URL — starts the install again, a fresh
# request getting a fresh signed URL; at most MAX_ATTEMPTS in all. Any other failure ends at once with mise's exit
# code. The lockfile checksum is never bypassed.
set -uo pipefail
MAX_ATTEMPTS=3
log=$(mktemp)
trap 'rm -f "$log"' EXIT

# expired_urls LOG: the asset URLs that got a 618 and that mise then refused on checksum, one per line.
expired_urls() {
  local answered refused
  answered=$(grep -oE 'GET (https://github\.com/[^ ]+/releases/download/[^ ]+) 618 ' "$1" | awk '{print $2}' | sort -u)
  refused=$(grep -oE 'locks (https://[^ :]+): Checksum mismatch' "$1" | awk '{print $2}' | sed 's/:$//' | sort -u)
  [[ -n $answered && -n $refused ]] && comm -12 <(printf '%s\n' "$answered") <(printf '%s\n' "$refused")
}

# list_urls URLS: one indented URL per line, on stderr.
list_urls() { while read -r u; do echo "  $u"; done <<<"$1" >&2; }

for attempt in $(seq 1 "$MAX_ATTEMPTS"); do
  MISE_LOG_LEVEL=debug mise install --locked "$@" 2>&1 | tee "$log"
  rc=${PIPESTATUS[0]}
  [[ $rc -eq 0 ]] && exit 0
  urls=$(expired_urls "$log" || true)
  if [[ -z $urls ]]; then
    echo "mise-install-ci: mise install failed (exit $rc), not on an expired GitHub download: no new attempt" >&2
    exit "$rc"
  fi
  if [[ $attempt -eq $MAX_ATTEMPTS ]]; then
    echo "mise-install-ci: GitHub answered 618 again on attempt $attempt of $MAX_ATTEMPTS for:" >&2
    list_urls "$urls"
    exit "$rc"
  fi
  echo "mise-install-ci: GitHub answered 618 (expired signed URL) for:" >&2
  list_urls "$urls"
  echo "mise-install-ci: attempt $((attempt + 1)) of $MAX_ATTEMPTS" >&2
done
