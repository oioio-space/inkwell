#!/usr/bin/env bash
# Network-simulation scenarios: two real inkwell instances behind NATs, a public relay,
# driven by Playwright (frontend/e2e/netsim.spec.ts). No root: the script re-executes
# itself in new user, network and mount namespaces (`unshare -Urnm`), where it is root
# of a private network stack. Needs: unshare, ip (iproute2), nft (nftables), socat, curl.
# Binaries are built beforehand by `mise run e2e:netsim`.
#
# Without the privileges to do so (no user namespaces, tool missing) it skips with the
# reason, except when CI is set, where it fails: the CI job must really run it. A missing netem
# (impaired scenarios 5-8) always fails: those scenarios are part of `mise run ci`.
#
# Scenarios (topology.sh has the picture):
#   1  cone NAT       direct link after hole punching
#   2  symmetric NAT  the link stays relayed
#   3  alice offline 60 s while both type; back; converge
#   4  alice moves from nat-a to nat-c (new public address); converge
# Impaired network (docs/plans/2026-11-08-netsim-impaired-plan.md; netem, seeded):
#   5  NI-1  bad Wi-Fi that changes: converge, stay up, link metrics match the injected truth
#   6  NI-2  25 s blackout during a 100 000-character paste (characterization: C2 known failure)
#   7  NI-3  8 KiB/s relay: 300 000-character paste, typing elsewhere, link stays up (C1 known failure)
#   8  NI-4  three devices, alice-bob down: converge through carol (editor pass, then reader pass)
#
# Variables: NETSIM_SCENARIOS ("1 2 3 4"), NETSIM_SEEDS (impaired scenarios run once per seed;
# default: one seed derived from the date), NETSIM_REPEAT (each seed K times, the runs named
# <scenario>-s<seed>-r<k> with k = 1..K and results/<run>.json each; repeat k draws netem's chains
# from seed + 100 (k - 1), so the repeats are independent; unset: once, no -r suffix), NETSIM_EXPECT (characterize, the default: the declared
# known failures are reported, not blocking; strict: they block), NETSIM_BIN_DIR (binaries to run;
# the mutant runner points it at a mutated build), NETSIM_VARIANTS (scenario 8: editor reader, blobs (opt-in, block FM1b-2c); scenario 9:
# none by default, the graceful restart, or crash: SIGKILL and a new UDP port, block HP1n4).
# NETSIM_FAULT (blocks NI2a and NI2b, scenario 6): the kind of the fault, which the scenario writes into the fault file
# of bob's instance just before the paste: drop-first-attest discards bob's next attestation, resync-on-frame makes bob
# restart his session on the next sync frame he reads; needs NETSIM_BIN_DIR to hold a server built with -tags netsimfault.
# NETSIM_C5_INJECT (block NC2, scenario 5): 'DIR T S' drops the DIR direct flow for S seconds from T seconds into the
# phases (netsim.spec.ts), a loss outside netem that the end-to-end truth must count.
# Scenario 5 traces every QUIC packet (block NC2): QLOGDIR=$NETSIM_QLOG/<who> for alice and bob, on a 1 GiB tmpfs of its
# own (a disk stall cannot block quic-go's writer; a full tmpfs ends the trace early and C5 fails by name).
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo=$(cd "$here/../.." && pwd)

# impaired_selected: whether the scenarios to run include an impaired one (5 to 8).
impaired_selected() {
  case " ${NETSIM_SCENARIOS:-1 2 3 4} " in *" "[5-8]" "*) return 0 ;; *) return 1 ;; esac
}

if [[ -z ${NETSIM_INNER:-} ]]; then
  missing=()
  for tool in unshare ip nft socat curl; do
    command -v "$tool" >/dev/null 2>&1 || missing+=("$tool")
  done
  reason=""
  if ((${#missing[@]})); then
    reason="missing tools: ${missing[*]} (Fedora: sudo dnf install iproute nftables socat curl; Debian/Ubuntu: sudo apt-get install iproute2 nftables socat curl)"
  elif [[ $(id -u) != 0 ]] && ! unshare -Urnm true 2>/dev/null; then
    reason="cannot create user namespaces (unshare -Urnm failed); on Ubuntu 24.04: sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0; elsewhere check user.max_user_namespaces"
  elif ! unshare -Urnm nft list ruleset >/dev/null 2>&1; then
    reason="nftables does not work in a user namespace (kernel module nf_tables not loaded: sudo modprobe nf_tables)"
  elif impaired_selected &&
    ! { command -v tc >/dev/null 2>&1 && unshare -Urn tc qdisc add dev lo root netem delay 1ms 2>/dev/null; }; then
    # The impaired scenarios are part of `mise run ci`: a missing netem is never a skip, in CI or not.
    echo "netsim: FAILED, netem is not available (tc missing, or kernel module sch_netem not loaded: sudo modprobe sch_netem; a user namespace cannot load it; Fedora: sudo dnf install iproute-tc; CI: the job loads it before mise run ci)" >&2
    exit 1
  elif impaired_selected && ! unshare -Urn tc qdisc add dev lo root netem delay 1ms seed 1 2>/dev/null; then
    # topology.sh seeds every netem qdisc (replayable draws); `seed` is in iproute2 6.6.0 (2023-09), and
    # Ubuntu 24.04 ships 6.1.0: one clear failure here instead of one per scenario ("What is "seed"?").
    echo "netsim: FAILED, $(tc -V 2>&1) does not accept 'netem ... seed' (iproute2 6.6.0 or later is required; CI builds the pinned release, see the netsim job of .github/workflows/ci.yml)" >&2
    exit 1
  fi
  if [[ -n $reason ]]; then
    if [[ -n ${CI:-} ]]; then
      echo "netsim: FAILED, $reason" >&2
      exit 1
    fi
    echo "netsim: SKIPPED, $reason" >&2
    exit 0
  fi
  export NETSIM_INNER=1
  if [[ $(id -u) == 0 ]]; then
    exec unshare -nm --fork "$0" "$@"
  fi
  exec unshare -Urnm --fork "$0" "$@"
fi

# From here on we are root of private user, network and mount namespaces.
mount -t tmpfs tmpfs /run
mkdir -p /run/netns

topology=$here/topology.sh
state=$repo/.task/netsim
out=$state/results
bin_dir=${NETSIM_BIN_DIR:-$repo/bin}
relay_bin=$bin_dir/inkwell-relay
app_bin=$bin_dir/inkwell-server
for bin in "$relay_bin" "$app_bin"; do
  [[ -x $bin ]] || {
    echo "netsim: $bin is missing, run: mise run e2e:netsim" >&2
    exit 1
  }
done
rm -rf "$state"
mkdir -p "$out" /run/netsim
export NETSIM_QLOG=/run/netsim/qlog

declare -A MODE=([1]=cone [2]=symmetric [3]=cone [4]=cone [5]=cone [6]=cone [7]=symmetric [8]=mesh [9]=cone)
declare -A TITLE=(
  [1]="cone NAT: direct link after hole punching"
  [2]="symmetric NAT: link stays relayed"
  [3]="alice offline 60 s, both type, converge"
  [4]="alice moves nat-a to nat-c, converge"
  [5]="NI-1 bad Wi-Fi that changes"
  [6]="NI-2 25 s blackout during a large paste"
  [7]="NI-3 8 KiB/s relay, large paste"
  [8]="NI-4 three devices, alice-bob down"
  [9]="HP1 a device restarts while linked"
)
declare -A PORT=([alice]=18081 [bob]=18082 [carol]=18083)
udp_port=7419 # internal/app/node.go DefaultPort: the port an instance listens on first
pids=()

stop_stack() {
  if ((${#pids[@]})); then
    kill "${pids[@]}" 2>/dev/null || true
    wait "${pids[@]}" 2>/dev/null || true
  fi
  pids=()
  # Instances a scenario restarted (scenario 9) are not children of this shell: their pid files.
  local f
  for f in /run/netsim/*.pid; do
    # Under set -e a failed last command of an && list ends the script: a process already gone (the stack's
    # own children are killed first) must not make the run fail before its summary.
    if [[ -f $f ]]; then
      kill "$(cat "$f")" 2>/dev/null || true
    fi
    rm -f "$f"
  done
  "$topology" down
  # Scenario 5's qlog tmpfs (block NC2): its pages stay charged to the run's memory cap until it is unmounted, and C5
  # has archived the traces it keeps by now. A failure is reported, not fatal: the summary still has to be written.
  if mountpoint -q "$NETSIM_QLOG"; then
    umount "$NETSIM_QLOG" || echo "run.sh: cannot unmount the qlog tmpfs $NETSIM_QLOG" >&2
  fi
}
trap stop_stack EXIT

# wait_http PORT: waits until the instance answers on the test runner's side of the bridge.
wait_http() {
  local port=$1 i
  for ((i = 0; i < 150; i++)); do
    if curl -fs "http://127.0.0.1:$port/health" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.2
  done
  echo "netsim: nothing answers on 127.0.0.1:$port (see $state)" >&2
  return 1
}

# start_stack N RUN: topology, relay, the instances (alice and bob; carol too in mesh mode) and
# the unix sockets bridging their HTTP ports to the test runner's loopback. Nothing reaches an
# instance except through these bridges and the NATs. RUN names the state directory.
start_stack() {
  local n=$1 dir=$state/$2 who relay_addr relay_ip people="alice bob"
  [[ ${MODE[$n]} == mesh ]] && people="alice bob carol"
  # start_stack runs in an `if`, where set -e is off: every step that can fail returns explicitly.
  mkdir -p "$dir" || return 1
  "$topology" up "${MODE[$n]}" || return 1
  # The impaired scenarios judge against the qdisc counters: they must count packets, not batches.
  if ((n >= 5)); then "$topology" truth-check || return 1; fi
  relay_ip=$("$topology" relay-ip) || return 1
  # Scenario 5 (block NC2): the qlog traces of C5's end-to-end truth, on a fresh tmpfs of their own each run.
  if ((n == 5)); then
    if mountpoint -q "$NETSIM_QLOG"; then umount "$NETSIM_QLOG" || return 1; fi
    mkdir -p "$NETSIM_QLOG" || return 1
    mount -t tmpfs -o size=1g,mode=0755 qlog "$NETSIM_QLOG" || return 1
  fi

  ip netns exec relay "$relay_bin" --key "$dir/relay.key" --print-addr \
    >"$dir/relay.addrs" 2>"$dir/relay.log" &
  pids+=($!)
  for _ in $(seq 100); do
    relay_addr=$(grep -m1 "^/ip4/${relay_ip//./\\.}/udp/.*/quic-v1/p2p/" "$dir/relay.addrs" 2>/dev/null || true)
    [[ -n $relay_addr ]] && break
    sleep 0.1
  done
  [[ -n $relay_addr ]] || {
    echo "netsim: the relay did not start (see $dir/relay.log)" >&2
    return 1
  }

  for who in $people; do
    # NETSIM_FAULT (block NI2a): bob gets the path of the file the scenario creates to have its next attestation
    # discarded; the hook exists only in a binary built with -tags netsimfault (NETSIM_BIN_DIR).
    extra=()
    if [[ -n ${NETSIM_FAULT:-} && $who == bob ]]; then extra=(INKWELL_NETSIM_FAULT_FILE="$dir/fault-bob"); fi
    # go-libp2p's quicreuse installs quic-go's qlog.DefaultConnectionTracer, which writes there when QLOGDIR is set.
    if ((n == 5)); then extra+=(QLOGDIR="$NETSIM_QLOG/$who"); fi
    ip netns exec "$who" env "${extra[@]}" \
      INKWELL_SERVER_PORT="${PORT[$who]}" \
      INKWELL_HOME="$dir/$who" \
      INKWELL_DOCS="$dir/$who-docs" \
      INKWELL_RELAYS="$relay_addr" \
      "$app_bin" >"$dir/$who.log" 2>&1 &
    pids+=($!)
    echo "$!" >"/run/netsim/$who.pid"
    # restart-<who>.sh ends the instance's process and starts it again on the same home, network and
    # port, its log appended (scenario 9, a device that restarts while linked). restart-<who>.sh crash
    # kills it instead (SIGKILL: no close reaches the relay or the peers) and holds its UDP port with a
    # placeholder that swallows what still arrives there (no ICMP error tells the relay), so the new
    # process listens on another port: the relay and the peers see a new circuit while the old one stays
    # open, dead, until their idle timeout (block HP1n4). $udp_port is the app's DefaultPort.
    cat >"$dir/restart-$who.sh" <<EOF
#!/usr/bin/env bash
set -u
pid=\$(cat /run/netsim/$who.pid)
if [[ \${1:-} == crash ]]; then
  kill -KILL "\$pid" 2>/dev/null
else
  kill "\$pid" 2>/dev/null
fi
for _ in \$(seq 100); do kill -0 "\$pid" 2>/dev/null || break; sleep 0.1; done
if [[ \${1:-} == crash ]]; then
  ip netns exec $who setsid socat -u UDP4-RECV:$udp_port /dev/null </dev/null >/dev/null 2>&1 &
  echo "\$!" >/run/netsim/$who-hold.pid
  for _ in \$(seq 50); do
    ip netns exec $who ss -Hlun "sport = :$udp_port" | grep -q . && break
    sleep 0.1
  done
fi
echo "netsim: restart $who \$(date +%s%3N)" >>"$dir/$who.log"
ip netns exec $who env INKWELL_SERVER_PORT=${PORT[$who]} INKWELL_HOME="$dir/$who" INKWELL_DOCS="$dir/$who-docs" \\
  INKWELL_RELAYS="$relay_addr" setsid "$app_bin" >>"$dir/$who.log" 2>&1 </dev/null &
echo "\$!" >/run/netsim/$who.pid
EOF
    chmod +x "$dir/restart-$who.sh"
    ip netns exec "$who" socat "UNIX-LISTEN:/run/netsim/$who.sock,fork" "TCP:127.0.0.1:${PORT[$who]}" &
    pids+=($!)
    socat "TCP-LISTEN:${PORT[$who]},bind=127.0.0.1,reuseaddr,fork" "UNIX-CONNECT:/run/netsim/$who.sock" &
    pids+=($!)
  done
  for who in $people; do wait_http "${PORT[$who]}" || return 1; done
}

scenarios=${NETSIM_SCENARIOS:-1 2 3 4} # e.g. NETSIM_SCENARIOS="1 2" to run some
# The CI seed rotates daily and is recorded in every results file.
seeds=${NETSIM_SEEDS:-$(($(date +%s) / 86400))}
export NETSIM_EXPECT=${NETSIM_EXPECT:-characterize}
repeat=${NETSIM_REPEAT:-}
[[ -z $repeat || $repeat =~ ^[1-9][0-9]*$ ]] || {
  echo "netsim: NETSIM_REPEAT must be a positive integer, not '$repeat'" >&2
  exit 2
}
declare -A RESULT DETAIL TITLE_OF
runs=()
failed=0
for n in $scenarios; do
  [[ -n ${MODE[$n]:-} ]] || {
    echo "netsim: no scenario $n" >&2
    exit 2
  }
  variants=("")
  seed_list=("")
  if ((n >= 5)); then read -r -a seed_list <<<"$seeds"; fi
  if ((n == 8)); then read -r -a variants <<<"${NETSIM_VARIANTS:-editor reader}"; fi
  if ((n == 9)) && [[ -n ${NETSIM_VARIANTS:-} ]]; then read -r -a variants <<<"$NETSIM_VARIANTS"; fi
  for seed in "${seed_list[@]}"; do
    for variant in "${variants[@]}"; do
      reps=("")
      if ((n >= 5)) && [[ -n $repeat ]]; then read -r -a reps <<<"$(seq -s ' ' "$repeat")"; fi
      for rep in "${reps[@]}"; do
        run=$n${variant:+-$variant}${seed:+-s$seed}${rep:+-r$rep}
        runs+=("$run")
        TITLE_OF[$run]="${TITLE[$n]}${variant:+ ($variant)}${seed:+ seed $seed}${rep:+ repeat $rep}"
        echo "netsim: scenario $run, ${TITLE_OF[$run]}" >&2
        start=$SECONDS
        status=PASS
        if start_stack "$n" "$run"; then
          (
            cd "$repo/frontend"
            NETSIM_SCENARIO=$n NETSIM_RUN=$run NETSIM_VARIANT=$variant \
              NETSIM_SEED=$((${seed:-0} + 100 * (${rep:-1} - 1))) \
              NETSIM_OUT=$out NETSIM_TOPOLOGY=$topology \
              pnpm exec playwright test -c playwright.netsim.config.ts --grep "scenario $n:" \
              --output "$state/artifacts/$run" # traces survive the next scenario (Playwright wipes its output dir)
          ) || status=FAIL
        else
          status=FAIL
        fi
        RESULT[$run]=$status
        DETAIL[$run]=$(cat "$out/$run.txt" 2>/dev/null || echo "-")
        [[ $status == PASS ]] || failed=1
        DETAIL[$run]+=" ($((SECONDS - start)) s)"
        stop_stack
      done
    done
  done
done

# clauses FILE: "C1 pass C2 known-failure ..." from the per-clause results of one run.
clauses() {
  python3 -I - "$1" <<'PY' 2>/dev/null || echo "-"
import json, sys
d = json.load(open(sys.argv[1]))
print(" ".join(f"{c['id']}={c['status']}{'(XPASS)' if c.get('xpass') else ''}" for c in d["clauses"]))
PY
}

echo
echo "netsim results"
printf '  %-14s %-52s %-5s %s\n' "run" "scenario" "" "observed"
for run in "${runs[@]}"; do
  printf '  %-14s %-52s %-5s %s\n' "$run" "${TITLE_OF[$run]}" "${RESULT[$run]}" "${DETAIL[$run]}"
  [[ -f $out/$run.json ]] && printf '  %-14s clauses: %s\n' "" "$(clauses "$out/$run.json")"
done
exit "$failed"
