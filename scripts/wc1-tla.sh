#!/usr/bin/env bash
# Run the WC1 draft models without changing the formal runner used by frozen gates.
#   scripts/wc1-tla.sh sound|mutants [--timeout N]
# --timeout N (block WC1h) is the suite's TLC budget in seconds: each TLC run takes a heavy.sh slot with
# `heavy.sh --timeout` set to what is left of N, so the wait for a slot is never counted, and a run past the budget
# fails (124). Without it, a run has no cap of its own (gate WC1's form, `timeout N heavy.sh wc1-tla.sh`).
# Logs go to a folder of this worktree's own under $cache/logs, which the script prints: a run from another
# worktree cannot overwrite the log a verdict here is read from (block WC1h).
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cache="${INKWELL_TLA_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/inkwell/tla}"
jar="$cache/tla2tools.jar"
# One log folder per worktree: the path's hash keeps two checkouts with the same folder name apart.
logs="$cache/logs/$(basename "$root")-$(printf %s "$root" | sha256sum | cut -c1-8)"
xmx="${INKWELL_TLA_XMX:-2g}"
workers="${INKWELL_TLA_WORKERS:-2}"
heavy="$root/scripts/heavy.sh"

usage() { echo "Usage: $0 sound|mutants [--timeout SECONDS]" >&2; exit 2; }
case "${1:-}" in
  sound|mutants) suite="$1" ;;
  *) usage ;;
esac
budget=""
if (($# > 1)); then
  [[ $# -eq 3 && $2 == --timeout && $3 =~ ^[1-9][0-9]*$ ]] || usage
  budget="$3"
fi
mkdir -p "$logs"
echo "wc1-tla: $suite, logs in $logs${budget:+, TLC budget $budget s}"

# Reuse the shared runner's pinned TLC provisioning. No existing model name matches ^$.
INKWELL_TLA_ONLY='^$' "$root/scripts/tla-check.sh"
metaroot="$(mktemp -d -t inkwell-wc1-tla.XXXXXX)"
trap 'rm -rf "$metaroot"' EXIT
trap 'exit 1' HUP INT TERM
# Times its command and writes the whole seconds, rounded up, to $1. A file and not `bash -c`: heavy.sh's
# systemd-run expands ${…} in a command's arguments. EPOCHREALTIME has six decimals behind the locale's separator
# (« , » in French), so only its digits are kept, as microseconds.
cat >"$metaroot/timed.sh" <<'TIMED'
out=$1
shift
start=$EPOCHREALTIME
"$@"
status=$?
end=$EPOCHREALTIME
us=$((10#${end//[!0-9]/} - 10#${start//[!0-9]/}))
echo $(((us + 999999) / 1000000)) >"$out"
exit "$status"
TIMED
cd "$root/docs/protocol/tla"

fail=0
spent=0 # whole seconds of TLC run so far, rounded up per run; slot waits excluded
run() {
  local name="$1" cfg="$2" property="${3:-}"
  local out="$logs/$name.log" states="$metaroot/$name" timing="$metaroot/$name.seconds" status=0 cap=()
  rm -f "$out"
  if [[ -n $budget ]]; then
    local left=$((budget - spent))
    if ((left <= 0)); then
      printf '✗ %s: the suite'"'"'s TLC budget of %d s is spent\n' "$name" "$budget" >&2
      fail=1
      return
    fi
    cap=(--timeout -k 10 "$left")
  fi
  # java.io.tmpdir: TLC's own scratch (an empty tlc-<n> folder per run) stays under metaroot (see tla-check.sh).
  # timed.sh (below) times TLC alone, once the slot is held.
  "$heavy" "${cap[@]}" bash "$metaroot/timed.sh" "$timing" \
    java -Xmx"$xmx" -XX:+UseParallelGC -Djava.io.tmpdir="$metaroot" -cp "$jar" tlc2.TLC \
    -workers "$workers" -noGenerateSpecTE -cleanup -metadir "$states" \
    -config "$cfg" WindowClose >"$out" 2>&1 || status=$?
  rm -rf "$states"
  local took=""
  if [[ -s $timing ]]; then
    took=$(<"$timing")
  elif [[ -n $budget ]]; then
    took=$((budget - spent)) # killed before it could time itself: the whole remainder is spent
  fi
  spent=$((spent + ${took:-0}))

  if [[ -z "$property" ]]; then
    if ((status == 0)) && grep -q 'No error has been found' "$out" &&
      grep -q 'complete state space' "$out"; then
      printf '✓ %s: no error (exhaustive, liveness checked; TLC %s s)\n' "$name" "${took:-?}"
      return
    fi
  elif ((status == 12 || status == 13)) &&
    # An action property ([][A]_vars, NoticeSeenBeforeLeft) is reported as « Action property … ».
    grep -Eq "Error: (Invariant|Temporal property|Action property) $property (is|was) violated" "$out"; then
    printf '✓ %s: violation detected (%s; TLC %s s)\n' "$name" "$property" "${took:-?}"
    return
  fi

  printf '✗ %s: unexpected TLC result (exit %d; log %s)\n' "$name" "$status" "$out" >&2
  tail -n 20 "$out" >&2
  fail=1
}

if [[ "$suite" == sound ]]; then
  for name in WindowClose WindowCloseHealthy WindowCloseCrashed; do
    run "$name" "$name.cfg"
  done
else
  while read -r suffix property; do
    name="WindowClose$suffix"
    run "$name" "mutants/$name.cfg" "$property"
  done <<'MUTANTS'
SkipWait NoAcknowledgedKeystrokeLost
TimeoutCloses NoAcknowledgedKeystrokeLost
NoGoodbye GoodbyeBeforeClose
StaleAck CloseWaitedForAck
TypeWhileHeld InputFrozen
AckBeforeWrite AckIsDurable
PartialQuit GroupWaitedForAll
NoWrite HealthyCloseSucceeds
ForceNeedsLive ForceClosesCrashedWindow
ForceWithoutConsent OnlyWithConsent
AbortWithoutNotice NoticePresented
StaleHoldFails FailureFromCurrentHold
RetryWithoutNotice NoticeSeenBeforeLeft
ForceWithoutNotice NoticeSeenBeforeLeft
ExcuseInFlight ExcusedOnlyWhenSuperseded
FailAtOnce StaleFailsOnlyUnsuperseded
HungNoExpire CloseResolves
MUTANTS
fi
echo "wc1-tla: $suite, TLC $spent s in all${budget:+ of $budget s}"
exit "$fail"
