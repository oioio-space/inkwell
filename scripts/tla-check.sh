#!/usr/bin/env bash
# P-TLA (ADR 0034 step 3, docs/protocol/tla/README.md): fetch the pinned TLA+ tools
# (tla2tools.jar SHA-256 checked, never committed) and model-check the models
# (RepoGen, ConnCredit, SyncIndicator, WriteBudget, SendPath, LinkProbe, OISingleInstance, SandboxScope,
# ProjectChange, DirectUpgrade, PeerUpAck, Supersede, CloseScope, SyncOrder, InboundLifecycle, RelayFanout, Invitation, InvitationCode,
# LinkEligibility, AskReason, AskMutual, AskName, SessionMove, BlobArrival, ProjectionWrite).
#
# Sound models must finish with no error; every mutant listed in the README must be
# detected (a violation). The task fails if a sound model violates a property OR if a
# mutant passes. TLC runs through scripts/heavy.sh with a bounded heap.
#
#   mise run tla
#   TLA_SHARD=1/6 mise run tla   # run the same shard as GitHub CI
#   INKWELL_TLA_XMX=1g INKWELL_TLA_WORKERS=2 mise run tla
#   INKWELL_TLA_ONLY='^ProjectChange' ./scripts/tla-check.sh   # inner loop: only the runs whose name matches
#   INKWELL_FORMAL_NO_CACHE=1 mise run tla   # rerun every model: no verdict reused (scripts/gate.py sets it)
#
# Verdict cache (block CI3b, scripts/formal_cache.py): a run whose inputs (model closure, cfg, the code of run()
# below, the jar, Java, its arguments) are unchanged since a green verdict prints that verdict's ✓ line, then
# « reused <key prefix>: <name> », without running TLC.
set -euo pipefail
# Functions inherited from the environment (exported), left out of the verdict cache's runner key (runner_sha, below).
inherited_functions="$(declare -F)"

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
dir="$root/docs/protocol/tla"
cache="${INKWELL_TLA_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/inkwell/tla}"
jar="$cache/tla2tools.jar"
logs="$cache/logs"
heavy="$root/scripts/heavy.sh"
# docs/protocol/tla/README.md, "Résultats".
jar_sha="011267fca25d0752cf18894dd585cd28b96960c112ea8a20b823ea770e7e10cd"
# Immutable distribution of that exact build: TLA+ VS Code extension 2026.10.301552,
# whose extension/tools/tla2tools.jar is the jar above (upstream's v1.8.0 release asset
# is rebuilt on every master commit, so its URL is not reproducible).
vsix_version="2026.10.301552"
vsix_sha="89adb8d05d3136f74a4a33c97ae35b04730cdb3fb551b81d4299ba5b56c3c5a8"
vsix_url="https://open-vsx.org/api/tlaplus/vscode-ide/${vsix_version}/file/tlaplus.vscode-ide-${vsix_version}.vsix"

# 4g, not 2g (NI2bw, 2026-12-09): NoSilentLossSym keeps about 1.5 GB live; on a 2g heap TLC spent its last
# minutes in back-to-back full collections (135 in a 7-min run, one every 0.5 s at the end), so its final
# liveness check took 27 s alone and over 8 min in a gate. heavy.sh caps the job at 8 GB.
xmx="${INKWELL_TLA_XMX:-4g}"
workers="${INKWELL_TLA_WORKERS:-2}"

die() { printf 'tla: %s\n' "$*" >&2; exit 1; }

shard="${TLA_SHARD:-}"
case "$shard" in
  ''|1/6|2/6|3/6|4/6|5/6|6/6) ;;
  *) die "invalid TLA_SHARD '$shard' (expected 1/6 … 6/6)" ;;
esac

list=0
runner_only=0
case "${1:-}" in
  '') ;;
  --list) list=1 ;;
  --runner-sha) list=1 runner_only=1 ;; # prints the verdict key's runner part and stops (scripts/tla_shards_test.py)
  *) die "usage: tla-check.sh [--list|--runner-sha]" ;;
esac

if ((!list)); then
  # TLC's state files (-metadir) go under one directory per run of this script, removed on any exit: a run cut
  # by a timeout or a signal left its states in /tmp, a tmpfs, until it filled (« disk quota exceeded », 2026-11-17).
  metaroot="$(mktemp -d -t inkwell-tla.XXXXXX)"
  trap 'rm -rf "$metaroot"' EXIT INT TERM HUP

  command -v java >/dev/null 2>&1 || die "java (11+) is required"
  command -v sha256sum >/dev/null 2>&1 || die "sha256sum is required"
  java_version="$(java -version 2>&1)"

  mkdir -p "$cache" "$logs"

  if [[ ! -f "$jar" ]] || [[ "$(sha256sum "$jar" | cut -d' ' -f1)" != "$jar_sha" ]]; then
    rm -f "$jar"
    vsix="$cache/tlaplus-vscode-ide-${vsix_version}.vsix"
    # fetch_pinned reuses a valid cached copy, else downloads, verifies and renames atomically.
    python3 -I "$root/scripts/fetch_pinned.py" "$vsix_url" "$vsix_sha" "$vsix"
    tmp="$(mktemp "$cache/tla2tools.jar.XXXXXX")"
    if command -v unzip >/dev/null 2>&1; then
      unzip -p "$vsix" extension/tools/tla2tools.jar >"$tmp"
    elif command -v python3 >/dev/null 2>&1; then
      python3 -I -c 'import sys, zipfile; sys.stdout.buffer.write(zipfile.ZipFile(sys.argv[1]).read(sys.argv[2]))' "$vsix" extension/tools/tla2tools.jar >"$tmp"
    else
      die "unzip or python3 is required to extract the pinned TLA+ tools"
    fi
    got="$(sha256sum "$tmp" | cut -d' ' -f1)"
    if [[ "$got" != "$jar_sha" ]]; then
      rm -f "$tmp"
      die "refusing extracted tla2tools.jar: sha256 $got, want $jar_sha"
    fi
    mv "$tmp" "$jar"
    printf 'tla: using %s\n' "$jar" >&2
  fi
fi

fail=0

# shard_of NAME: the CI shard (k/6) a run belongs to, by the measured cost of its family on a GitHub runner (CI3n,
# plan 2026-12-10-ci3n-tla-shards.md: total 138 min uncached, no shard above 26 min, so a full uncached shard keeps
# 40 % under the job's 45-min cap). First match wins, so a narrower pattern goes before the family it leaves.
# Left out of the verdict cache's runner key (runner_sha, below): where a run executes changes no verdict.
shard_of() {
  case "$1" in
    NoSilentLossSym*|RepoGen*|ConnCredit*|WriteBudget*|RFR*) printf '1/6' ;;
    # FileDocsReturnRemovedCrash (FM1b-4k): 3 min 35 alone (2 workers, local); its family's shard already takes 21 min.
    FileDocsReturnRemovedCrash) printf '3/6' ;;
    NoSilentLoss*|FileDocs*|IV1*) printf '2/6' ;;
    InboundLifecycle*|SP1*|BridgeOutbox*) printf '3/6' ;;
    # BlobArrivalByzHolder: about 3 min alone since FM1b-2d (2 workers, local), moved from 6/6 to the cheapest shard;
    # about 7 min since BN-5's causal conflicts (FM1b-2d), 4/6 then about 28.5 min of 45 (CI3n table + 7).
    AdmissionHold*|DirectUpgrade*|HP1c[!S]*|BlobArrivalByzHolder*) printf '4/6' ;;
    HP1cSupersede*|PU1d*|LinkProbe*|PeerUpAck*|HP1r*) printf '5/6' ;;
    OISingleInstance*|NI2a*|NI2b*|RF1*|ProjectChange*|SandboxScope*|SyncIndicator*|SendPath*|SyncOrder*|AskReason*|AskMutual*|AskName*|SessionMove*|BlobArrival*|ProjectionWrite*) printf '6/6' ;;
    *) die "no shard assigned to '$1'" ;;
  esac
}

# run NAME CONFIG MODULE sound|safety|mutant [PROPERTY]
# PROPERTY (mutants): the violation must be of that invariant or temporal property, named by TLC.
run() {
  local name="$1" cfg="$2" module="$3" expect="$4" prop="${5:-}"
  local out="$logs/$name.log" metadir status
  if [[ -n "${INKWELL_TLA_ONLY:-}" && ! "$name" =~ $INKWELL_TLA_ONLY ]]; then
    return 0
  fi
  if [[ -n "$shard" ]]; then
    local assigned
    assigned="$(shard_of "$name")" || exit 1 # die inside $(…) ends only the subshell
    [[ "$assigned" == "$shard" ]] || return 0
  fi
  if ((list)); then
    printf '%s\n' "$name"
    return 0
  fi
  # Verdict cache: on a hit the stored ✓ line is printed and TLC does not run; key stays empty when bypassed or when
  # the inputs cannot be named exactly, and then nothing is stored.
  local key="" cached ok=""
  if [[ "${INKWELL_FORMAL_NO_CACHE:-0}" == 0 ]]; then
    local args=(--arg "name=$name" --arg "expect=$expect" --arg "prop=$prop" --arg "workers=$workers")
    # shellcheck disable=SC2154 # sim_seed, sim_depth and sim_traces are set per call as prefixes (below)
    [[ "$expect" == simulate ]] && args+=(--arg "seed=$sim_seed" --arg "depth=$sim_depth" --arg "traces=$sim_traces")
    set +e
    cached="$(python3 -I "$root/scripts/formal_cache.py" tla-lookup --root "$dir" --module "$module" --cfg "$cfg" \
      --jar-sha "$jar_sha" --java "$java_version" --runner-sha "$runner_sha" "${args[@]}")"
    status=$?
    set -e
    if ((status == 0)); then
      key="${cached%%$'\n'*}"
      printf '%s\n' "${cached#*$'\n'}"
      printf 'reused %s: %s\n' "${key:0:12}" "$name"
      printf 'reused verdict %s (scripts/formal_cache.py)\n' "$key" >"$out"
      return 0
    fi
    if ((status == 1)); then key="$cached"; else key=""; fi
  fi
  metadir="$(mktemp -d -p "$metaroot")"
  # simulate: TLC's random simulation, fixed seed and depth, where no exhaustive run fits the budget (a second,
  # weaker check beside the exhaustive runs of smaller bounds; block HP1c2).
  local mode=()
  # shellcheck disable=SC2154 # sim_seed, sim_depth and sim_traces are set per call as prefixes (sim_seed=… run …, below)
  [[ "$expect" == simulate ]] && mode=(-simulate "num=$sim_traces" -depth "$sim_depth" -seed "$sim_seed")
  set +e
  (
    cd "$dir"
    # java.io.tmpdir: Java ignores TMPDIR, and TLC leaves an empty tlc-<n> folder in it on every run (its
    # module scratch, util.FilenameToStream): 14 389 of them piled up in /tmp by 2026-11-23.
    "$heavy" java -Xmx"$xmx" -XX:+UseParallelGC -Djava.io.tmpdir="$metadir" -cp "$jar" tlc2.TLC \
      -workers "$workers" -noGenerateSpecTE -cleanup -metadir "$metadir" "${mode[@]}" \
      -config "$cfg" "$module"
  ) >"$out" 2>&1
  status=$?
  set -e
  rm -rf "$metadir"

  if [[ "$expect" == sound ]]; then
    if ((status != 0)) || ! grep -q 'No error has been found' "$out" || ! grep -q 'complete state space' "$out"; then
      printf '✗ %s: sound model failed (exit %d)\n' "$name" "$status" >&2
      tail -n 20 "$out" >&2
      fail=1
    else
      ok="$(printf '✓ %s: no error (exhaustive, liveness checked)' "$name")"
    fi
  elif [[ "$expect" == simulate ]]; then
    if ((status != 0)) || grep -q '^Error:' "$out" || ! grep -q 'traces generated' "$out"; then
      printf '✗ %s: simulation found an error or did not run (exit %d)\n' "$name" "$status" >&2
      tail -n 20 "$out" >&2
      fail=1
    else
      # shellcheck disable=SC2154 # sim_seed, sim_depth and sim_traces are set per call as prefixes (sim_seed=… run …, below)
      ok="$(printf '✓ %s: no error (simulation, seed %s, depth %s, %s traces per worker)' "$name" "$sim_seed" "$sim_depth" "$sim_traces")"
    fi
  elif [[ "$expect" == safety ]]; then
    # A larger configuration of a model whose liveness a smaller sound configuration checks.
    if ((status != 0)) || ! grep -q 'No error has been found' "$out" || ! grep -q '0 states left on queue' "$out"; then
      printf '✗ %s: sound model failed (exit %d)\n' "$name" "$status" >&2
      tail -n 20 "$out" >&2
      fail=1
    else
      ok="$(printf '✓ %s: no error (exhaustive, invariants)' "$name")"
    fi
  else
    if ((status == 12 || status == 13)) && grep -Eq 'Error: (Invariant|Temporal property) .* violated' "$out" \
       && { [[ -z "$prop" ]] || grep -Eq "Error: (Invariant|Temporal property) $prop (is|was) violated" "$out"; }; then
      ok="$(printf '✓ %s: violation detected%s' "$name" "${prop:+ ($prop)}")"
    else
      printf '✗ %s: mutant passed (exit %d) — the model no longer catches it\n' "$name" "$status" >&2
      tail -n 20 "$out" >&2
      fail=1
    fi
  fi
  # Only a green verdict reaches here with ok set; a failure leaves ok empty and is never stored.
  if [[ -n "$ok" ]]; then
    printf '%s\n' "$ok"
    if [[ -n "$key" ]]; then
      printf '%s\n' "$ok" | python3 -I "$root/scripts/formal_cache.py" put "$key" "$name" \
        || printf 'tla: verdict of %s not stored\n' "$name" >&2
    fi
  fi
}
# The verdict cache keys on every function this script defines but shard_of (run and each helper it calls; `declare -f` prints
# them in a stable order), not on the list of runs below: adding a model changes no other run's key.
mapfile -t own_functions < <(comm -13 <(printf '%s\n' "$inherited_functions" | sort) <(declare -F | sort) | sed 's/^declare -f //' \
  | grep -vx shard_of)
runner_sha="$(declare -f "${own_functions[@]}" | sha256sum | cut -d' ' -f1)"
if ((runner_only)); then
  printf '%s\n' "$runner_sha"
  exit 0
fi

# Sound models (README tables): exhaustive, liveness included.
run RepoGenSmall RepoGenSmall.cfg RepoGen sound
run ConnCredit ConnCredit.cfg ConnCredit sound
run ConnCreditHonest ConnCreditHonest.cfg ConnCredit sound
run ConnCreditDishonest ConnCreditDishonest.cfg ConnCredit sound
run SyncIndicator SyncIndicator.cfg SyncIndicator sound
run SyncIndicatorMesh SyncIndicatorMesh.cfg SyncIndicator sound
# AdmissionHold (README "AdmissionHold", block E2E3b): a message whose admission waits for the scope is held, then judged.
run AdmissionHold AdmissionHold.cfg AdmissionHold sound
run AdmissionHoldEpoch AdmissionHoldEpoch.cfg AdmissionHold sound
run AdmissionHoldByz AdmissionHoldByz.cfg AdmissionHold sound
run AdmissionHoldWide AdmissionHoldWide.cfg AdmissionHold safety
run WriteBudget WriteBudget.cfg WriteBudget sound
run WriteBudgetAny WriteBudgetAny.cfg WriteBudget sound
# SendPath (README "SendPath", design W38) and block SP1 (README "SP1"): one module, two rule sets.
for c in SendPathHonest SendPathHop SendPathAny SP1Relay SP1Floor SP1RelayKeepalive SP1FloorKeepalive \
         SP1Grown90 SP1GrownKeepalive SP1Hop SP1Blackout SP1Silence SP1Any; do
  run "$c" "$c.cfg" SendPath sound
done

# LinkProbe (README "LinkProbe", spec §8.5, ADR 0036): honest responder with liveness, Byzantine safety.
run LinkProbeHonest LinkProbeHonest.cfg LinkProbe sound
run LinkProbeAny LinkProbeAny.cfg LinkProbe sound
run LinkProbeGreedy LinkProbeGreedy.cfg LinkProbe sound
run LinkProbeAccept LinkProbeAccept.cfg LinkProbe sound

# OISingleInstance (README "OISingleInstance", block OI, ADR 0037): one process per profile and the hand-off.
run OISingleInstance OISingleInstance.cfg OISingleInstance sound
run OISingleInstanceHang OISingleInstanceHang.cfg OISingleInstance sound
run OISingleInstanceReconnect OISingleInstanceReconnect.cfg OISingleInstance safety
run OISingleInstanceReconnectLive OISingleInstanceReconnectLive.cfg OISingleInstance sound

# SandboxScope (README "SandboxScope", block SB1b, ADR 0042 A1-A4 and A8): the sandbox's memory scope, no fault and every fault.
run SandboxScope SandboxScope.cfg SandboxScope sound
run SandboxScopeFaults SandboxScopeFaults.cfg SandboxScope sound

# Mutants (README "Contre-épreuve" and the ConnCredit table): each must be detected.
run RepoGenLossNoBump mutants/RepoGenLossNoBump.cfg mutants/RepoGenLossNoBump mutant
run RepoGenDeliverNoCheck mutants/RepoGenDeliverNoCheck.cfg mutants/RepoGenDeliverNoCheck mutant
run RepoGenNoRuleB mutants/RepoGenNoRuleB.cfg mutants/RepoGenNoRuleB mutant
run ConnCreditNoResetNoTeardown mutants/ConnCreditNoResetNoTeardown.cfg ConnCredit mutant
run ConnCreditNoPullLarge mutants/ConnCreditNoPullLarge.cfg ConnCredit mutant
# SyncIndicator mutants (README "SyncIndicator"): definition overrides from SyncIndicatorMutants.
for m in PeerCount IgnoreRemote SentIsAcked QueueOnly EveryVacuous AnyPeer NoRuleL; do
  run "SyncIndicator$m" "mutants/SyncIndicator$m.cfg" mutants/SyncIndicatorMutants mutant
done
# WriteBudget mutants (README "WriteBudget", block WB): definition overrides from WriteBudgetMutants.
for m in FixedFloor IdleOnly TotalOnly NoCut; do
  run "WriteBudget$m" "mutants/WriteBudget$m.cfg" mutants/WriteBudgetMutants mutant
done
# SendPath mutants and SP1 mutants (README "SendPath", "SP1"); SP1TypingResidual and SP1FloorKeepaliveBigHop
# are residual witnesses: they must violate, so that the README never claims a bound SP1 does not give.
for m in SendPathWriteReturn SendPathFixedFloor SendPathNoCap SendPathCapAboveWindow \
         SendPathSharedWriter SendPathFromZero SendPathStackedWindows SendPathMuxWriteTimeout \
         SendPathKeepaliveBehindData SendPathSilentAbandon \
         SendPathNoCut SendPathNoCutLive SendPathZeroOnly SendPathTrustCredit \
         SP1Idle20 SP1FixedFloor SP1FloorGrown SP1HopValve10 SP1KeepaliveBehindData SP1PartialTTL30 \
         SP1PartialTTLAtIdle SP1NoTotal SP1NoCut SP1FloorKeepaliveBigHop \
         SP1TypingResidual; do
  run "$m" "mutants/$m.cfg" mutants/SendPathMutants mutant
done
# LinkProbe mutants (README "LinkProbe"): definition overrides from LinkProbeMutants.
for m in AcceptLate ZeroPTO NoSentBound StrictSentBound NoMonotone NoClamp NoPendingBound KeepAcrossRestart \
         NoReopen StopAndWait NoStreamCheck FloodLimit NoCredit NoRefusal AcceptSecond LongRefusal NoSeqBound \
         DataOnly NoDropBand; do
  run "LinkProbe$m" "mutants/LinkProbe$m.cfg" mutants/LinkProbeMutants mutant
done
# OISingleInstance mutants and witnesses (README "OISingleInstance"): definition overrides from OISingleInstanceMutants;
# a witness is an invariant the sound model must violate (anti-vacuity).
for m in NoLock EarlyIdentity AckNoQueue FireAndForget LockReleasedEarly CrashKeepsLock GiveUpOnClosing SecondUnlinks \
         NoRetryLock NoDrain AckDropOnClose EarlyDequeue StaleReportAccepted ResetAllOnDisconnect \
         WitnessHandoff WitnessGiveUp WitnessTakeover WitnessHandover WitnessStaleReport; do
  run "OISingleInstance$m" "mutants/OISingleInstance$m.cfg" mutants/OISingleInstanceMutants mutant
done
# SandboxScope mutants and witnesses (README "SandboxScope"): definition overrides from SandboxScopeMutants;
# a witness is an invariant the sound model must violate (anti-vacuity); the Residual witness must
# violate too, so that the README never claims a guarantee the design does not give.
for m in NotBornInside ExecBeforeCheck CleanupBeforeCounters UnreadAsZero VictimAsLimit MixedHistoryAsLimit \
         ContinueAfterPartialSetup SessionUnbounded JobDoneIsConfined RaiseAddressLimit HolderDeathEscapes \
         OrphanAfterAppKill ErrorOnFallback WaitForScope WitnessLocalLimit WitnessAddressLimit WitnessFallback \
         WitnessVictim WitnessMixedHistory WitnessHolderDeath ResidualCollected NoPdeathsig NoPidNamespace; do
  run "SandboxScope$m" "mutants/SandboxScope$m.cfg" mutants/SandboxScopeMutants mutant
done

# ProjectChange (README "ProjectChange", block PC1, ADR 0043 part 2): the project changes by a restart, exec and spawn.
run ProjectChange ProjectChange.cfg ProjectChange sound
run ProjectChangeSpawn ProjectChangeSpawn.cfg ProjectChange sound
run ProjectChangeFaults ProjectChangeFaults.cfg ProjectChange sound
run ProjectChangeSpawnFaults ProjectChangeSpawnFaults.cfg ProjectChange sound
# ProjectChange mutants and witnesses: each must be caught by the property its README row names.
while read -r m prop; do
  run "ProjectChange$m" "mutants/ProjectChange$m.cfg" mutants/ProjectChangeMutants mutant "$prop"
done <<'MUTANTS'
LiveAdopt NoOldStateAfterChange
RestartBeforeDurable WriteBeforeRestart
RestartTwice RestartOnce
RequestBeforeNavigation NoOldStateAfterChange
JoinNoRestart ChangeCompletes
JoinTwice JoinOnce
WriteBeforeWiringStopped NoOldStateAfterChange
WriteBeforeDrain NoLostWrite
NoBarrier NoOldStateAfterChange
SpawnNoWait OneImage
JoinRecordAfterInstall OpensAfterCrash
RecoverPrefersAside NewStateSurvives
CarriedOutcome NoticeMatchesStanding
PageNeverReloads ChangeCompletes
WitnessTakeOver NoTakeOverDone
WitnessJoinAnnounced NoJoinAnnounced
WitnessCrashAfterInstall NoCrashAfterInstall
WitnessFailedWrite NoFailedNotice
WitnessWriteRefused NoRefusedWrite
MUTANTS

# SessionMove (README "SessionMove", block NI5, plan 2026-12-14-ni5-session-move-liveness.md §5, rule H-21): a session on
# a circuit while a direct connection is open keeps moving onto it (after a direct or an H-15 move is abandoned too),
# paced, one move at a time, silently. AnyFail lets moves fail without end: invariants only (its liveness needs
# FailFinite, the sound config).
run SessionMove SessionMove.cfg SessionMove sound
run SessionMoveAnyFail SessionMoveAnyFail.cfg SessionMove safety
# SessionMove mutants: each must be caught by the property its README row names.
while read -r m prop; do
  run "SessionMove$m" "mutants/SessionMove$m.cfg" mutants/SessionMoveMutants mutant "$prop"
done <<'MUTANTS'
OneShot EventuallyDirect
NoBackoff Paced
NoReset ResetOnNewDirect
TwoMoves OneMove
MoveEvent MoveSilent
RetryWithoutDirect NoMoveWithoutDirect
CircuitNoRetry EventuallyDirect
NoRetireTrigger EventuallyDirect
MUTANTS

# DirectUpgrade (README "DirectUpgrade", block HP1, plan 2026-11-16-hp1-direct-upgrade.md §6): a relayed link
# to a wanted peer keeps trying to become direct. Byzantine is invariants only (its liveness: the honest configs).
run DirectUpgradeHonest DirectUpgradeHonest.cfg DirectUpgrade sound
run DirectUpgradeSilent DirectUpgradeSilent.cfg DirectUpgrade sound
run DirectUpgradeTwoCircuits DirectUpgradeTwoCircuits.cfg DirectUpgrade sound
run DirectUpgradeAnswerer DirectUpgradeAnswerer.cfg DirectUpgrade sound
run DirectUpgradeTwoPeers DirectUpgradeTwoPeers.cfg DirectUpgrade sound
run DirectUpgradeLostPush DirectUpgradeLostPush.cfg DirectUpgrade sound
run DirectUpgradeByzantine DirectUpgradeByzantine.cfg DirectUpgrade safety
# DirectUpgrade mutants (M1-M29) and witnesses (anti-vacuity):
# each must be caught by the property its README row names.
while read -r m prop; do
  run "DirectUpgrade$m" "mutants/DirectUpgrade$m.cfg" mutants/DirectUpgradeMutants mutant "$prop"
done <<'MUTANTS'
NoRetry Upgrades
StaleApplied StaleIgnored
StaleAppliedLive Upgrades
BusyTakesToken BusyFree
AnyPeer NoLaunchUnwanted
OutboundPunch RoleOK
LowerOnly Upgrades
EpochRefills RoundBudget
SchedulerOnly RoundBudget
NoLocalReady NoLaunchUnready
StopAtCap Upgrades
NoCap GlobalCap
WhileDirect NoLaunchDirect
WhileInFlight OneCall
GateAnyPeer NoRoundUnwanted
NoDeadline BusyEnds
EpochRefillsAttempts AttemptBudget
RemoteGuard Upgrades
AnyOrder BusyEnds
PreDialFree DestBudget
GaterAnyPeer NoDialUnwanted
IdleIgnored NoLadderCallIdle
StaySuspended Upgrades
GrantFree AdmissionBudget
H15Off Upgrades
NoClose DupResolves
NoAllowance NoUnallowedDial
GaterNoLease NoUnallowedDial
TicketAny NoTicketUnwanted
PlaceLost Upgrades
WitnessDirect NoDirect
WitnessStale NoStaleResult
WitnessBusy NoBusy
WitnessSlow NoSlowStep
WitnessGateRefusal NoGateRefusal
WitnessWaitBehind NoWaitBehind
WitnessCross NoCross
MUTANTS
# Block HP1r (rule H-19, the retention of a direct connection): its runs are named outside ^DirectUpgrade so that
# block HP1's frozen count of the DirectUpgrade runs (gates/HP1.toml, `tla`: 44) stays exact.
run HP1rLinkLost DirectUpgradeLinkLost.cfg DirectUpgrade sound
run HP1rLateLand mutants/DirectUpgradeLateLand.cfg mutants/DirectUpgradeMutants mutant LinkBound
run HP1rWitnessSurvives mutants/DirectUpgradeWitnessSurvives.cfg mutants/DirectUpgradeMutants mutant NoDirectAfterRelayLost
# Block HP1c (rules H-20 and P-15, plan 2026-11-23-hp1-reformalize.md §2): R crashes, its circuits stay open at L, dead.
# Named outside ^DirectUpgrade, ^HP1r and ^PeerUpAck so that the frozen counts of HP1 (44), HP1r (3) and PU1 (19) stay.
run HP1cCrash DirectUpgradeCrash.cfg DirectUpgrade sound
run HP1cProofTwoCircuits DirectUpgradeProofTwoCircuits.cfg DirectUpgrade sound
while read -r m prop; do
  run "HP1c$m" "mutants/DirectUpgrade$m.cfg" mutants/DirectUpgradeMutants mutant "$prop"
done <<'MUTANTS'
RoundAnyConn RoundOnLive
CloseOnTimer ProofKeepsLive
ResolveNoWait ResolveKeepsLive
WitnessGhost NoRoundBesideGhost
WitnessAnswered NoProofAnswered
WitnessProofClose NoProofClose
MUTANTS
# Supersede (README "Supersede", block HP1c, spec §8.7.4): P-15 on PeerUpAck's connections, PeerUpAck itself unedited
# (gates/PU1c.toml pins it). Honest and AnyTiming are invariants; Live checks P15-5 with no idle timeout assumed.
run HP1cSupersede SupersedeHonest.cfg Supersede safety
run HP1cSupersedeAnyTiming SupersedeAnyTiming.cfg Supersede safety
# Three connections (HP1c2, review 3b): no exhaustive run fits the budget, so a seeded simulation (residual -> HP1).
sim_seed=20771 sim_depth=60 sim_traces=100000 run HP1cSupersedeThree SupersedeThree.cfg Supersede simulate
run HP1cSupersedeLive SupersedeLive.cfg Supersede sound
while read -r m prop; do
  run "HP1cSupersede$m" "mutants/Supersede$m.cfg" mutants/SupersedeMutants mutant "$prop"
done <<'MUTANTS'
NoProof SupersededBounded
CloseOnTimer LiveKept
IgnoreAckWait FallbackKept
ProveSole NeverCloseSole
BackwardAck FallbackKept
WitnessProofClose NoProofClose
WitnessAnswer NoAnswer
WitnessFallback NoFallbackWait
MUTANTS

# PeerUpAck (README "PeerUpAck", block PU1, spec §8.7): PeerUp only after the peer's acceptance ACK of this stream.
# Late, Byzantine and Reuse are invariants under any timing; Honest, LateLive, Silent and Stuck check liveness.
run PeerUpAckHonest PeerUpAckHonest.cfg PeerUpAck sound
run PeerUpAckLate PeerUpAckLate.cfg PeerUpAck safety
run PeerUpAckLateLive PeerUpAckLateLive.cfg PeerUpAck sound
run PeerUpAckSilent PeerUpAckSilent.cfg PeerUpAck sound
run PeerUpAckStuck PeerUpAckStuck.cfg PeerUpAck sound
run PeerUpAckByzantine PeerUpAckByzantine.cfg PeerUpAck safety
run PeerUpAckReuse PeerUpAckReuse.cfg PeerUpAck safety
# PeerUpAck mutants (M1-M8) and witnesses: each must be caught by the property its README row names.
while read -r m prop; do
  run "PeerUpAck$m" "mutants/PeerUpAck$m.cfg" mutants/PeerUpAckMutants mutant "$prop"
done <<'MUTANTS'
UpOnReturn NoUpOnRefused
BeforeAdmit UpAfterAccept
AfterOwnUp BothUp
MoveNoAck SessionOnAccepted
NoRetention UpAfterAccept
TimeoutGuarded OpenResolves
AckByConn SessionOnAccepted
BudgetPerPhase Budget
WitnessLazyLate NotLazyLate
WitnessBothUp NotBothUp
WitnessMove NoMove
WitnessLateFire NoLateFire
MUTANTS

# CloseScope (README "CloseScope", block PU1d, spec §8.7.4, rules P-16 and P-17): a failed session opening closes only
# its named connection; any usable connection starts an opening. PeerUpAck itself unedited (gates/PU1b.toml, gates/PU1c.toml
# pin it); named outside '^PeerUpAck' so that PU1's frozen count (19) stays. Any and Negotiated are invariants; Live checks
# L3 and L2.
run PU1dCloseScopeAny CloseScopeAny.cfg CloseScope safety
run PU1dCloseScopeLive CloseScopeLive.cfg CloseScope sound
run PU1dCloseScopeNegotiated CloseScopeNegotiated.cfg CloseScope safety
while read -r m prop; do
  run "PU1dCloseScope$m" "mutants/CloseScope$m.cfg" mutants/CloseScopeMutants mutant "$prop"
done <<'MUTANTS'
ClosePeer CrossedIndependent
OnEventOnly NeverStranded
WitnessBeside NoFailBeside
UnnamedOpen OpeningNamed
UnnamedCollateral CrossedIndependent
WitnessQuiet NoQuietOpen
WitnessNeg NoUnreturnedFail
MUTANTS
# CloseScope, block PQ1d2c5 (the refusal for membership parks the opening, R-E1, §8.7.4): named IV1PQMember*, outside
# '^PU1d' (PU1d's frozen count, 10) and outside gates/PQ1d2c5.toml's '^IV1PQ(Link[A-Za-z]+|Ask|Redeem)$' (exactly 22);
# the IV1* prefix picks its shard. Park checks L4 ParkEnds (once the peer admits for good, a park ends).
run IV1PQMemberPark CloseScopePark.cfg CloseScope sound
while read -r m prop; do
  run "IV1PQMember$m" "mutants/CloseScope$m.cfg" mutants/CloseScopeMutants mutant "$prop"
done <<'MUTANTS'
NeverRearmed ParkEnds
LostRearm ParkEnds
WitnessPark NoPark
WitnessRefuserStrands NeverStranded
MUTANTS

# SyncOrder (README "SyncOrder", block PU1b, spec §8.7.3-§8.7.4): the responder's order of a peer's inbound sync
# streams, two places, removal with wake, capacity refusal without ClosePeer. Names outside PU1's '^PeerUpAck' set.
run SyncOrderHonest SyncOrderHonest.cfg SyncOrder sound
run SyncOrderAnyTiming SyncOrderAnyTiming.cfg SyncOrder safety
run SyncOrderByzantine SyncOrderByzantine.cfg SyncOrder sound
while read -r m prop; do
  run "SyncOrder$m" "mutants/SyncOrder$m.cfg" mutants/SyncOrderMutants mutant "$prop"
done <<'MUTANTS'
NoWake AllDelivered
KeepEmpty EmptyLeaves
ClosePeerOnBusy SessionKept
Bound3 Places
EofKeeps EmptyLeaves
WitnessBusy NoBusy
WitnessRemoveWaiting NoRemovalWhileWaiting
WitnessEmptyEof NoEmptyEof
WitnessBudgetOut NoBudgetOut
MUTANTS

# InboundLifecycle (README "InboundLifecycle", block PU1c, spec §8.1, §8.7.3, §16.1): one reader per inbound stream on
# both ordered lanes at once, the probe while waiting, the budget only from the turn, the shared QUIC credit. Names
# outside PU1's '^PeerUpAck' and PU1b's '^SyncOrder' sets.
run InboundLifecycleHonest InboundLifecycleHonest.cfg InboundLifecycle sound
run InboundLifecycleByzantine InboundLifecycleByzantine.cfg InboundLifecycle sound
run InboundLifecycleByzantineSafety InboundLifecycleByzantineSafety.cfg InboundLifecycle safety
run InboundLifecycleCredit InboundLifecycleCredit.cfg InboundLifecycle sound
# Block NI2b (rule P-18 (R), §16.1): a restart without a gap; the ACK of the new stream under blocked heads, without
# the « + 1 » margin (ConnMargin = 0: it is not load-bearing); sharded with its family.
# Named outside '^InboundLifecycle': PU1c's frozen gate counts exactly its sixteen runs under that prefix.
run NI2bInboundAck InboundLifecycleAck.cfg InboundLifecycle sound
run NI2bPauseStopsReading mutants/InboundLifecyclePauseStopsReading.cfg mutants/InboundLifecycleMutants mutant AckDeliverable
while read -r m prop; do
  run "InboundLifecycle$m" "mutants/InboundLifecycle$m.cfg" mutants/InboundLifecycleMutants mutant "$prop"
done <<'MUTANTS'
PlaceSyncLate Order
FailedWaits EmptyLeaves
ProbeOnce NoBlindWait
WaitCharges WaitNoBudget
KeepWholeOnly FinFramesDelivered
NoCancel BlockedFreed
BulkTail Order
SmallWindow HeadProgresses
WitnessKept NoKept
WitnessBlocked NoBlocked
WitnessTruncatedTail NoTruncatedTail
WitnessExhausted NoCreditExhaustedFirst
MUTANTS


# NoSilentLoss (README "NoSilentLoss", blocks NI2br and NI2bw, rule P-18, rule L §5.5, §9.3): whoever sees a loss
# restarts its own session; the arrive/welcome handshake, itself lossy and rate-limited, restarts the other side, with
# one epoch per connection (a welcome ends none). NoSilentLossSym: both peers write and hold (late answers,
# overflows and cooldowns on either side); ResetBare and WitnessLateBoth run on its constants.
run NoSilentLoss NoSilentLoss.cfg NoSilentLoss sound
run NoSilentLossSym NoSilentLossSym.cfg NoSilentLoss sound
run NoSilentLossRearm mutants/NoSilentLossRearm.cfg mutants/NoSilentLossMutants sound
while read -r m prop; do
  run "NoSilentLoss$m" "mutants/NoSilentLoss$m.cfg" mutants/NoSilentLossMutants mutant "$prop"
done <<'MUTANTS'
NoGoneOnArrive NoSilentLoss
NoGoneOnArriveSender LossRestartsSender
TailNoRestart NoSilentLoss
DropNoRestart NoSilentLoss
RetryForgotten NoSilentLoss
RetryEarly NoSilentLoss
RetrySpins Quiesces
ArriveAnswersArrive NoPingPong
ArriveAnswersArriveBound RestartsBounded
RestartVisible RestartsBounded
WelcomeIgnored NoSilentLoss
WelcomeResets OneEpochPerOpen
WelcomeResetsBound RestartsBounded
ResetBare NoSilentLoss
AnnounceOnSend OneEpochPerOpen
LostWelcomeNoRetry Answered
AwaitNoCross NoSilentLoss
WitnessTail NoTailRepaired
WitnessRetry NoRetryAccepted
WitnessSharedSlot NoSharedSlot
WitnessCross NoCross
WitnessLateArrive NoLateArrive
WitnessLateBoth NoLateBoth
MUTANTS

# RelayFanout (README "RelayFanout", block RF1, spec §16.1, rules RF-1 to RF-6): members leave the per-origin counts at
# their handshake, a circuit is charged to its relay's PeerID, strangers' pending connections are bounded per origin,
# in all and by a token bucket, they never use members' room, and a Byzantine member never takes another's share.
# Flood, Inbound and Mixed check S1-S9 and liveness L1.
run RF1Flood RelayFanoutFlood.cfg RelayFanout sound
run RF1Inbound RelayFanoutInbound.cfg RelayFanout sound
run RF1Mixed RelayFanoutMixed.cfg RelayFanout sound
# Review round (roster growth, outside the 26 runs gates/RF1.toml froze): a member admitted after the surplus was
# taken; the shed keeps SharesKept (RFRGrowth, with liveness), and without it SharesKept fails (RFRNoShed, MFR1).
run RFRGrowth RelayFanoutGrowth.cfg RelayFanout sound
run RFRNoShed mutants/RelayFanoutNoShed.cfg mutants/RelayFanoutMutants mutant SharesKept
while read -r m prop; do
  run "RF1$m" "mutants/RelayFanout$m.cfg" mutants/RelayFanoutMutants mutant "$prop"
done <<'MUTANTS'
PerIPCount InJustified
PerIPCountLive MembersEventuallyUp
OutboundCharged OutNeverRefused
OutboundStarved MembersEventuallyUp
NoDeadline MembersEventuallyUp
NoOriginQuota OriginBound
NoGlobalQuota GlobalBound
NoToken RateBound
NoRefund MembersSpendNoRate
SharedCap OutNeverRefused
AuthShared AuthNeverRefused
NoShare SharesKept
NoMemberCap MemberCapBound
RefundUnheld RateBound
WindowRefill RateBound
WitnessInRefused NoInRefusal
WitnessRateRefused NoRateRefusal
WitnessQuotaFull NoFullQuota
WitnessPassage NoPassage
WitnessSurplus NoSurplus
WitnessByzRefused NoByzRefusal
WitnessPaidPending NoPaidPending
WitnessResidual MembersEventuallyUp
MUTANTS

# Invitation (README "Invitation", block IV1, spec §8.2, rules IV-1 to IV-9, ADR 0046): the lobby's admission is
# idempotent for the admitted device and survives a lost Welcome; a refusal changes nothing; an Ask ends with its
# window, its timer and its stream; a received request ends with its reply. Every sound run checks S1-S9 and L1-L3.
run IV1Redeem InvitationRedeem.cfg Invitation sound
run IV1Ask InvitationAsk.cfg Invitation sound
# Re-invitations (2026-11-29, SHEET-MU): a member's Redeem answered with the Welcome spends the open ticket it
# presents (S9).
run IV1Reinvite InvitationReinvite.cfg Invitation sound
# Post-quantum lobby (block PQ1d2b, spec §8.3, §8.8.3, §8.9, §4.11.7): the joiner pins the host's ML-DSA key (Redeem) or
# a person compares fingerprints over the proven key (Ask), the host binds the key proven on the link, the Welcome is a
# stream verified object by object; a quantum relay intercepts, x lies about its key, a Byzantine host streams badly.
run IV1PQRedeem InvitationPQRedeem.cfg Invitation sound
run IV1PQAsk InvitationPQAsk.cfg Invitation sound
run IV1PQByz InvitationPQByz.cfg Invitation sound
# Invitation mutants (MI1-MI22, MP1-MP3, MW1-MW3) and witnesses (anti-vacuity): each must be caught by the property its README row names.
while read -r m prop; do
  run "IV1$m" "mutants/Invitation$m.cfg" mutants/InvitationMutants mutant "$prop"
done <<'MUTANTS'
TicketOnly CommittedJoins
AskVisibleOnly CommittedJoins
NoRetry CommittedJoins
NoLock OneTicketOneDevice
NoLockSame AddOnce
TakeFirst RefusalChangesNothing
WindowKeepsAsk NoLateAccept
StreamKeepsAsk NoLateAccept
FixedJoinWindow HeardNotClosed
FixedWindowSpared CommittedJoins
HostSweepsAll HeardNotClosed
ShortDeadline HeardNotClosed
NoGiveUp JoinEnds
NoAskEnd AskEnds
InvitationKeyed CommittedJoins
NoSupersede NoGhost
MemberAskNoSupersede SupersededSilent
SlowDecision NoGhost
AnySecret AddJustified
WitnessLostWelcome NoLostWelcome
WitnessRecovered NoRecovered
WitnessRecoveredAsk NoRecovered
WitnessConcurrent NoConcurrent
WitnessReplayRefused NoReplayRefused
WitnessDeclined NoDeclined
WitnessSpared NoSpared
WitnessFailedKept NoFailedKept
MemberKeeps ServedSpent
WitnessMemberServed NoMemberServed
WitnessInviteAfterSpend NoInviteAfterSpend
PQPinUnchecked NoMisbinding
PQFingerprintEdOnly NoMisbinding
PQBindRequestKey BindsProvenKey
PQAcceptAfterRefused JoinVerified
PQOwnKeyUnchecked JoinVerified
PQNoObjectDeadline JoinEnds
PQWitnessPinRefused NoPinRefusedJoin
PQWitnessMitmDeclined NoMitmDeclined
PQWitnessKeyReset NoKeyReset
PQWitnessAbort NoAbort
PQWitnessBadKey NoBadKey
PQWitnessStallCut NoStallCut
MUTANTS
# LinkEligibility (README "LinkEligibility", block PQ1d2c5, spec §8.8.3 rule 3, §8.9.2): a scoped stream runs only on a
# connection whose own proven key is the key now expected for the peer; host side, joiner side (pre-pin), both.
run IV1PQLinkHost LinkEligibilityHost.cfg LinkEligibility sound
run IV1PQLinkJoiner LinkEligibilityJoiner.cfg LinkEligibility sound
run IV1PQLinkWide LinkEligibilityWide.cfg LinkEligibility safety
run IV1PQLinkRebind LinkEligibilityRebind.cfg LinkEligibility safety
# LinkEligibility mutants (M1-M5 of the plan, M6-M7 liveness, M8 held stream, M9 split re-judgement, M15 relay server,
# M17 one link of two re-judged) and witnesses: each caught by the property named.
while read -r m prop; do
  run "IV1PQLink$m" "mutants/LinkEligibility$m.cfg" mutants/LinkEligibilityMutants mutant "$prop"
done <<'MUTANTS'
RetainVerdict StreamBound
RelayProofReuse HolderExpected
StreamBeforeCompare StreamBound
SkipProofOnReconnect HolderExpected
PeerIdOnly StreamBound
NoRetrigger HonestServed
ReproveNoClose JoinerServed
HeldUnchecked StreamBound
SplitRejudge DeliveredBound
RelayServerProven StreamBound
RejudgeOneLink StreamBound
WitnessStale NoStale
WitnessKept NoKept
WitnessShut NoShut
WitnessRefusable NoRefusable
WitnessTwoLinks NoTwoLinks
MUTANTS
# LinkEligibility, the refusal for membership (M18, FarOpen): named IV1PQMember*, outside the frozen
# '^IV1PQ(Link[A-Za-z]+|Ask|Redeem)$' of gates/PQ1d2c5.toml, which requires exactly 22 verdict lines.
while read -r m prop; do
  run "IV1PQMember$m" "mutants/LinkEligibility$m.cfg" mutants/LinkEligibilityMutants mutant "$prop"
done <<'MUTANTS'
FarRefusalCloses JoinerServed
WitnessFarRefusal NoFarRefusal
MUTANTS
# InvitationCode (README "InvitationCode", block PQ1e, spec §8.4): the invitation by code, v2. The ticket reaches only
# the joiner whose X-Wing key the host sealed it to, bound to that exchange; nothing after an Abort; nothing to another
# version; one exchange and one ticket per code; every exchange ends, an honest one with the ticket.
run IV1CodeHonest InvitationCodeHonest.cfg InvitationCode sound
run IV1CodeActive InvitationCodeActive.cfg InvitationCode sound
run IV1CodeReoffer InvitationCodeReoffer.cfg InvitationCode sound
run IV1CodeTwo InvitationCodeTwo.cfg InvitationCode sound
run IV1CodeNowOne InvitationCodeNowOne.cfg InvitationCode safety
run IV1CodeNow InvitationCodeNow.cfg InvitationCode safety
# Equivalent variants (symbolic model): they must still hold, so the README's « equivalent » is checked, not claimed.
for m in EquivNoPk EquivNoPsk EquivNoPkOne EquivNoPskOne; do
  run "IV1Code$m" "mutants/InvitationCode$m.cfg" mutants/InvitationCodeMutants safety
done
# InvitationCode mutants (MC1-MC11), the residual witness (audit d) and the witnesses: each caught by the property named.
while read -r m prop; do
  run "IV1Code$m" "mutants/InvitationCode$m.cfg" mutants/InvitationCodeMutants mutant "$prop"
done <<'MUTANTS'
AcceptV1 NoTicketToOtherVersion
AnySession OpenedOwnHost
TicketBeforeKey TicketOnlyToKeyHolder
ReuseNameplate OneExchangePerCode
SealBeforeVersion NoTicketToOtherVersion
ReadAfterAbort NoTicketAfterAbort
SealAfterAbort NoTicketAfterAbort
LateAbort OneBodyPerPhase
SealAgain OneTicketPerCode
NoJoinerTimer ExchangeEnds
DropEarly HonestSucceeds
WitnessMitm NoUndetectedMitm
WitnessForeignSealed NoForeignSealed
WitnessV1Refused NoV1Refused
WitnessGuessFailed NoGuessFailed
WitnessSealedAfterAbort NoSealedAfterJoinerAbort
MUTANTS
# AskReason (README "AskReason", block PQ1d2c4c, spec §8.2.2 IV-4, §20.7, §18): the reason an Ask's joiner reads is
# the host's cause (a person's refusal: Declined; T_ask and the window's end: NoAnswer; the stream's end: no reply);
# the decline memory replays the reason it answered and never keeps the window's end; nothing reaches a stranger
# outside the window. Both sound runs check R1-R7 and L1-L2; AskReasonEvict with a memory of one device.
run AskReason AskReason.cfg AskReason sound
run AskReasonEvict AskReasonEvict.cfg AskReason sound
# AskReason mutants (MR1-MR14) and witnesses: each caught by the property its README row names.
while read -r m prop; do
  run "AskReason$m" "mutants/AskReason$m.cfg" mutants/AskReasonMutants mutant "$prop"
done <<'MUTANTS'
ExpiryDeclined ReasonIsCause
RefuseNoAnswer ReasonIsCause
WindowDeclined UnansweredReadsNoAnswer
AllDeclined UnansweredReadsNoAnswer
ReplaySwapped ReasonIsCause
ReplayDeclined ReasonIsCause
WindowKept ReplayIsJudgement
StreamKept MemoryIsLastJudgement
TimeoutForgotten NoReask
EvictNewest OldestForgottenFirst
ReplayHidden NothingOutsideWindow
HelloHidden NothingOutsideWindow
NoAskEnd AskEnds
NoGiveUp JoinEnds
WitnessReplayNoAnswer NoReplayNoAnswer
WitnessReplayDeclined NoReplayDeclined
WitnessAskAfterWindow NoAskAfterWindow
WitnessEvict NoEvict
WitnessAskAfterEvict NoAskAfterEvict
MUTANTS

# AskMutual (README "AskMutual", block PQ1d2c6, spec §8.9.6 AV-1 to AV-4, §8.9.3 step 8): the joiner of an Ask writes
# its request only on a connection whose identity and proven key have the four words the person entered from the
# host's screen; a mismatch writes nothing; every attempt compares on its own connection; the kept list binds the host
# to the key compared; the host's person admits only on the joiner's words. AskMutual: every adversary (a look-alike,
# a quantum forger), typos, a host that binds another key; AskMutualHonest: the honest join ends kept.
run AskMutual AskMutual.cfg AskMutual sound
run AskMutualHonest AskMutualHonest.cfg AskMutual sound
# AskMutual mutants (MA1-MA10) and witnesses: each caught by the property its README row names.
while read -r m prop; do
  run "AskMutual$m" "mutants/AskMutual$m.cfg" mutants/AskMutualMutants mutant "$prop"
done <<'MUTANTS'
NoCheck AskOnlyToHost
ClaimedKey AskOnlyToHost
HelloWords AskOnlyToHost
NoStop MismatchWritesNothing
NoRecheck AskOnlyToHost
NoStep8 KeptBindsCompared
IdOnly AskOnlyToHost
HostNoCompare HostAdmitsJoinerOnly
WriteFirst AskOnlyToHost
WriteOther AskOnlyToHost
WitnessImpostor NoImpostorReached
WitnessRetryForger NoRetryOnForger
WitnessStep8 NoStep8Stop
WitnessTypo NoTypoStop
MUTANTS

# AskName (README "AskName", block PQ1d2c4d, spec §8.9.1, §8.9.6, §18): every Hello carries the name chosen when the host
# writes it; a change of name neither opens nor extends the window; nothing is served outside the window; a joiner that
# searches again shows the name in force. AskName checks N1-N4 and L1.
run AskName AskName.cfg AskName sound
# AskName mutants (MN1-MN5) and witnesses: each caught by the property its README row names.
while read -r m prop; do
  run "AskName$m" "mutants/AskName$m.cfg" mutants/AskNameMutants mutant "$prop"
done <<'MUTANTS'
NameAtOpening CurrentName
RenameRestarts WindowNotExtended
RenameOpens OpenOnlyByPerson
HelloHidden NothingOutsideWindow
JoinerKeepsFirst JoinerSeesName
WitnessRenameShown NoRenameShown
WitnessClearShown NoClearShown
WitnessStaleInFlight NoStaleInFlight
MUTANTS

# AdmissionHold mutants and witnesses (README "AdmissionHold", block E2E3b): each caught by the property named.
while read -r m prop; do
  run "AdmissionHold$m" "mutants/AdmissionHold$m.cfg" mutants/AdmissionHoldMutants mutant "$prop"
done <<'MUTANTS'
DropUndecided EventuallySynced
JudgeEarly EventuallySynced
NeverJudge HeldJudged
DirectDeliver PairOrder
HoldUnbounded HoldBounded
NoCountBound HoldBounded
NoByteFloor HoldBounded
FailNeverSettles HeldJudged
EpochNoRestart EventuallySynced
JudgeAdmitsAll NeverForeign
SkipUnheard SyncedHonest
ResidualTight EventuallySynced
WitnessEqualHeld NoEqualHeld
WitnessReadyWait NoReadyWait
WitnessEpochReadyWait NoEpochReadyWait
WitnessOverflow NoOverflow
WitnessCooldownDrop NoCooldownDrop
WitnessFailHeld NoFailHeld
WitnessForgedHeld NoForgedHeld
MUTANTS

# CoverageHold (README "CoverageHold", block NI2a, spec §9.4 step 3, §6.2 ATTEST_WANT, rule H): an uncovered change waits
# in the hold, is pulled by ATTEST_WANT and is refused at 30 s. A sibling of AdmissionHold, whose runs and state counts
# stay; named NI2a*, outside every frozen gate's '^…' pattern; sharded as NI2a*. Lossy checks rule H's history-request (five
# losses); All checks every event at once on one document, invariants only.
for c in Honest Lossy Phantom Revoke Regain Cap; do
  run "NI2a$c" "CoverageHold$c.cfg" CoverageHold sound
done
run NI2aAll CoverageHoldAll.cfg CoverageHold safety
# CoverageHold mutants and witnesses: each caught by the property named.
while read -r m prop; do
  run "NI2a$m" "mutants/CoverageHold$m.cfg" mutants/CoverageHoldMutants mutant "$prop"
done <<'MUTANTS'
DropUncovered Converges
NoWant RepairedInTime
ReleaseEarly NoUncovered
NoExpiry NoWantLoop
NoExpiryLive HoldEnds
ServeUncapped ServeCapped
WantUncapped WantCapped
OutOfOrder PairOrder
HoldUnbounded HoldBounded
RevokeLeavesHold RevokedNotHeld
RegainNoRestart Converges
NoRejudge JudgedAtOnce
NoHistoryRequest Converges
HistoryUncapped HistoryCapped
EqualCaps HonestServed
WitnessHold NoHeld
WitnessWant NoWantSent
WitnessRepair NoRepair
WitnessExpiry NoExpired
WitnessRevoke NoRevokeRefused
WitnessCapDefer NoCapDefer
WitnessOverflow NoOverflow
WitnessHistory NoHistoryRequest
MUTANTS

# BridgeOutbox (README "BridgeOutbox", block E2E3e, rules OB-1 to OB-6): the bridge never resets a peer for a queue
# length; presence is lossy, sync bounded in bytes, an overflow resyncs after the drain, paced, never refused.
for c in Honest PresenceBurst JoinBurst Any; do
  run "BridgeOutbox$c" "BridgeOutbox$c.cfg" BridgeOutbox sound
done
# BridgeOutbox mutants and witnesses: each caught by the property named.
while read -r m prop; do
  run "BridgeOutbox$m" "mutants/BridgeOutbox$m.cfg" mutants/BridgeOutboxMutants mutant "$prop"
done <<'MUTANTS'
CountReset HonestNoResync
RouterTimer HonestNoResync
RouterTimerLive DeliveredHonest
PresenceAsSync HonestNoResync
Unbounded Bounded
PresenceUnbounded Bounded
EmptyOnOverflow Converges
DropSecondLarge NoSilentLoss
UnpacedResync ResyncPaced
RefuseWhileHeld NeverRefused
BlockWhenFull NeverWaits
BlockWhenFullLive OtherPeerLive
WitnessOverflow NoOverflow
WitnessPresenceDrop NoPresenceDrop
WitnessSecondLarge NoSecondLarge
WitnessPacedWait NoPacedWait
WitnessHeldOpen NoHeldOpen
WitnessCut NoCut
WitnessFullStopped NoFullStopped
MUTANTS

# FileDocs (README "FileDocs", block ED1, rules ED-1 to ED-16): one document per text file with a deterministic genesis,
# published on its first change, admitted from G; a frame dropped before its node is read is pulled again (ED-6).
for c in "" Outside Same Homonym Byz Reader ReaderOutside Promote TakeTheirs; do
  run "FileDocs$c" "FileDocs$c.cfg" FileDocs sound
done
# FileDocs, block FM1a (README "FileDocs", spec §4.10.1 FD-1 to FD-12, ADR 0050): files found in the folder are
# published by any writer through the same sequence, with a free claim; per-device opt-out; crash and removal (FD-4).
for c in Discover DiscoverSame DiscoverHomonym DiscoverReader DiscoverOptOut DiscoverResync DiscoverTakeTheirs DiscoverCrash \
  DiscoverRemove DiscoverFolder DiscoverFlush; do
  run "FileDocs$c" "FileDocs$c.cfg" FileDocs sound
done
run FileDocsHomonymThree FileDocsHomonymThree.cfg FileDocs safety
# FileDocs, block FM1c-2a1 (README "FileDocs", spec §4.10.3 FO-2, FO-4, FO-7): a file found with the bytes and the first
# path of a renamed one takes the next rank; its claim is resumed at that rank, and a search out of time leaves
# it pending.
run FileDocsRanked FileDocsRanked.cfg FileDocs sound
run FileDocsRankedCrash FileDocsRankedCrash.cfg FileDocs sound
# The same with a rename while the devices run (FO-9, FO-10): the view follows its node, the file left at the old path
# is found again, and a claim whose id a renamed node took ends « taken »; then with typing and one crash.
run FileDocsRankedLate FileDocsRankedLate.cfg FileDocs sound
run FileDocsRankedLateCrash FileDocsRankedLateCrash.cfg FileDocs sound
# FileDocs, block FM1b-4k (README "FileDocs", spec §4.10.1 FD-4): she types on while what she typed goes back to her
# file, and in a file with a removed one's bytes.
run FileDocsReturn FileDocsReturn.cfg FileDocs sound
run FileDocsReturnCrash FileDocsReturnCrash.cfg FileDocs sound
run FileDocsReturnRemovedCrash FileDocsReturnRemovedCrash.cfg FileDocs safety
# FileDocs mutants (the eight of the plan's §5, then one per remaining property) and witnesses (anti-vacuity): each
# caught by the property named. Then block FM1a's (plan 2026-12-12-fm1a §5).
while read -r m prop; do
  run "FileDocs$m" "mutants/FileDocs$m.cfg" mutants/FileDocsMutants mutant "$prop"
done <<'MUTANTS'
AdmitBeforeNode NeverUnadmitted
PublishOnOpen OpenSharesNothing
RandomGenesisActor OneDocPerFile
NoHashCheck NoClobber
NoPull Converges
NoAnchor AnchorOnly
GenesisActorReused UniqueSeq
TreeBeforeDoc ProjectionComplete
NodeBeforeClaim PublishedIsClaimed
ClaimNoCheck NoClobber
OverwriteOwn UserFileKept
SilentSuffix ToldWhenSuffixed
SuffixSameBytes NoDuplicateCopy
ReaderOverwritten ReaderEditKept
ReaderShares ReaderEditNotShared
PromoteShares ReaderEditNotShared
TakeTheirsNoCheck NoClobber
TakeTheirsDestroys UserFileKept
ReaderWrites ReaderNeverPublishes
WitnessTrap NoTrap
WitnessClaimFail NoClaimFail
WitnessHashWait NoHashWait
WitnessInPlace NoInPlace
WitnessRename NoRename
WitnessSuffixOwn NoSuffixOwn
WitnessDiverged NoDiverged
WitnessRestore NoRestore
WitnessKept NoKept
WitnessKeptPromoted NoKeptPromoted
WitnessTook NoTook
WitnessTookLocal NoTookLocal
WitnessRivalRefused NoRivalRefused
NoDiscover Converges
DiscoverByReader ReaderNeverPublishes
DiscoverIgnoresOptOut OptOutNotShared
ClaimIgnoresOptOut OptOutNotShared
OptOutPublished OptOutNotShared
AdoptOptedOut Converges
DiscoverOwned DiscoveredWasHers
DiscoverAtNode NoAutoHomonym
AsideNoOptOut PrivateStays
EditsOptOut PrivateStays
ResumeByPresence RemovalStays
NoResume Converges
PendingFreeOnly Converges
WitnessDiscovered NoDiscovered
WitnessDiscoverBoth NoDiscoverBoth
WitnessOptOutHomonym NoOptOutHomonym
WitnessOptOutRefused NoOptOutRefused
WitnessOwnedRefused NoOwnedRefused
WitnessResumed NoResumed
WitnessRemovedClaim NoRemovedClaim
WitnessRemovedPending NoRemovedPending
WitnessAsideOptOut NoAsideOptOut
WitnessPromotedDiscovers NoPromotedDiscovers
ResyncKeepsCopy Converges
WitnessReadopted NoReadopted
OptOutNoWait OptOutWaits
OptOutKeepsDoc PrivateStays
TreeIgnoresOptOut OptOutNotShared
ViewDocAny Converges
NoUnbind Converges
NoMetaListed Converges
ClaimIgnoresRetired RemovalStays
RediscoverRemoved RemovalStays
WriteIgnoresRemoval RemovalStays
WitnessRediscoveredNew NoRediscoveredNew
FlushOverwrites NoClobber
FolderSuffixed OptOutNotShared
ReleaseUnwritten UserFileKept
WitnessHidden NoHidden
NoRecover Converges
SwapInFlight AsideOptedOut
RankedClaimRetired PendingNeverRetired
TimedOutClaimRetired PendingNeverRetired
AdoptByGenesis MovedStays
WitnessRanked NoRankedPublished
WitnessRankedResumed NoRankedResumed
AttestsMoved NeverTakenFor
ClaimsMoved NeverTakenFor
TypingLeaves TypedStays
WitnessFollowed NoFollowedTyped
WitnessTakenEnd NoTakenEnd
LateInLeftDoc NoClobber
OpensRemoved TypedOnItsWay
WitnessLateKey NoLateKey
WitnessRemovedTyped NoRemovedTyped
MUTANTS

# BlobArrival (README "BlobArrival", block FM1b-0, plan 2026-12-14-fm1b-blobs-on-join.md §3, spec §4.10.2 BN-5, BN-7
# to BN-10): a joiner brings in a blob node's bytes from its writer first, then the other holders, resumes from another
# holder, counts a forged size against the node, and writes the visible copy once per path, only from verified bytes,
# never over an outside edit or the person's own file. Byz: the writer is Byzantine and sizes may be forged. Block
# FM1b-2d (plan 2026-12-15-fm1b2d-outside-replace.md §3, BN-11): a file changed outside Inkwell is published when the
# node is still its base, held otherwise or on a reader (Reader), and « Annuler » loses nothing.
# Block FM1b-2d, BN-5: a published version that lost to a concurrent replacement (Automerge's conflicts of `content`)
# is kept and asked; one superseded by a version that saw it is overwritten.
run BlobArrival BlobArrival.cfg BlobArrival sound
run BlobArrivalByz BlobArrivalByz.cfg BlobArrival sound
run BlobArrivalByzHolder BlobArrivalByzHolder.cfg BlobArrival sound
run BlobArrivalReader BlobArrivalReader.cfg BlobArrival sound
# Block FM1b-5, BN-13: going back to a version the store holds, guarded by the winner shown, size from the store.
run BlobArrivalRestore BlobArrivalRestore.cfg BlobArrival sound
# Block FM1b-4f3b, BN-8 and BN-10: one state per path; a copy deleted outside Inkwell is due again once read absent.
run BlobArrivalRemove BlobArrivalRemove.cfg BlobArrival sound
# Block FM1c-2a1, spec §4.10.3 FO-2, FO-6, FO-7: a file put where the moved node was first found, stored then claimed
# under the next rank, cut by a crash at any step.
run BlobArrivalRanked BlobArrivalRanked.cfg BlobArrival sound
# BlobArrival mutants and witnesses: each must be caught by the property its README row names.
while read -r m prop; do
  run "BlobArrival$m" "mutants/BlobArrival$m.cfg" mutants/BlobArrivalMutants mutant "$prop"
done <<'MUTANTS'
AnyFirst AuthorFirst
KeepBad OnlyVerifiedKept
SizeUnchecked ForgedSizeIsFault
StoredSizeUnchecked ForgedSizeIsFault
BlameHolder ForgedSizeIsFault
TrustClaim NoFalseSizeFault
RestartOnLeave ResumesFromOtherHolder
WaitForHolder HolderYields
NoRetry HolderYields
WriteEarly VisibleOnlyVerified
RewriteSame WrittenOncePerPath
OverwriteOutside NeverOverOutsideEdit
ReplaceHers NeverOverOutsideEdit
NoRecheck NeverOverOutsideEdit
PlainRename OutsideEditNeverLost
HeldLatches HolderYields
PublishOnDivergence PublishOnlyUnmoved
HoldWithoutDivergence QuestionOnlyOnDivergence
BaseNotUpdated QuestionOnlyOnDivergence
BaseEarly PublishOnlyUnmoved
UndoDrop UndoLosesNothing
ReaderPublishes ReaderNeverPublishes
PutOnly EditReachesAll
UndoOverOther PublishOnlyUnmoved
KeepHeld QuestionOnlyOnDivergence
BaseLeftBehind QuestionOnlyOnDivergence
SettledIsOwned ConcurrentLoserAsked
AskOnSequential QuestionOnlyOnDivergence
RestoreOverOther PublishOnlyUnmoved
RestoreUnrevived OwnWriteHeld
RestoreByReader ReaderNeverPublishes
RestoreHistoricSize OwnWriteTrueSize
RestoreWritesDisk NeverOverOutsideEdit
UndoUnheld OwnWriteHeld
RestoreKeepsUndo UndoLosesNothing
KeepUnwrittenAsked QuestionOnlyOnDivergence
ReleaseKeepsDone HolderYields
RewriteUnreleased WrittenOncePerPath
AbsentExchanged EditReachesAll
HeldGoneKeepsHeld HeldReleasedOnRead
HeldVisibleKeepsHeld HeldReleasedOnRead
RankAfterClaim NewFileOwnNode
RankedBlobRetired RankedClaimKept
ChangedClaimed ClaimedIsStored
NewNotResumed NewFileShared
AnyNodeAtResume NewFileOwnNode
AnyNodeAtWrite NewFileOwnNode
KeyHereEnough NewFileOwnNode
TakenRetired RankedClaimKept
WitnessRankedNode NoRankedNode
WitnessRankedResume NoRankedResume
WitnessVisible NoVisible
WitnessHeld NoHeld
WitnessResume NoResume
WitnessSizeFault NoSizeFault
WitnessWindowKept NoWindowKept
WitnessFoundPublished NoFoundPublished
WitnessUndo NoUndo
WitnessQuestion NoWriterQuestion
WitnessLostRace NoLostRace
WitnessReaderHeld NoReaderHeld
WitnessRename NoRename
WitnessConcurrentLoss NoConcurrentLoss
WitnessSequentialOverwrite NoSequentialOverwrite
MUTANTS

# ProjectionWrite (README "ProjectionWrite", block FM1b-2a, plan 2026-12-14-fm1b-blobs-on-join.md §8.2, spec §14 point
# 8): one primitive writes every projection while her editor writes the path at any instant and the application
# crashes at any step; nothing of hers is lost, the record holds only Inkwell's bytes, every open settles the marks.
run ProjectionWrite ProjectionWrite.cfg ProjectionWrite sound
run ProjectionWriteWin ProjectionWriteWin.cfg ProjectionWrite sound
# ProjectionWrite mutants and witnesses: each must be caught by the property its README row names.
while read -r m prop; do
  run "ProjectionWrite$m" "mutants/ProjectionWrite$m.cfg" mutants/ProjectionWriteMutants mutant "$prop"
done <<'MUTANTS'
NoRecheck OutsideEditNeverLost
PlainRename OutsideEditNeverLost
RemoveUnjudged OutsideEditNeverLost
ReplacingFallback OutsideEditNeverLost
JudgeOnExistOnly OutsideEditNeverLost
NoMark OutsideEditNeverLost
ExchangeBeforeMarkDurable OutsideEditNeverLost
SettleRemovesHers OutsideEditNeverLost
BlindRollForward RecordIsInkwells
NoSettle SettledAfterOpen
Win1177NothingMoved OutsideEditNeverLost
ClearMarkBeforeKept OutsideEditNeverLost
WitnessCrashAfterExchange NoCrashAfterExchange
WitnessKeptByJudge NoKeptByJudge
WitnessKeptBySettle NoKeptBySettle
WitnessPutBack NoPutBack
WitnessCrashAfterAbsentPublish NoCrashAfterAbsentPublish
MUTANTS

exit "$fail"
