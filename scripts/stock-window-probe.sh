#!/usr/bin/env bash
# Does the installed .deb work on a stock Ubuntu 24.04 machine (block SB2p, requirement W69)? WebKitGTK's web process
# sandbox is always on and needs a user namespace through bubblewrap, which Ubuntu's AppArmor restricts
# (LP #2046477). This installs the package on the host itself and launches it with the sandbox untouched.
# It installs and removes packages with sudo, and changes AppArmor's state: a throwaway CI machine only.
#
#   scripts/stock-window-probe.sh --assert PACKAGES_DIR OUT_DIR
#
# PACKAGES_DIR is the `desktop-packages` artifact of a ci run (dist/*.deb, prev/*.deb).
#
# Job `stock-window` of ci.yml (plan docs/plans/2026-12-30-sb2p-apparmor-package.md, (d), (e), (g)): the rows W1-W3,
# E1-E3, W0, the install matrix M1-M9 and the mutants Mu1-Mu4. It records raw facts, one folder OUT_DIR/SB2P-<id>/
# per id, and decides no verdict: the job's next step runs scripts/stock_window_check.py on them.
set -euo pipefail

step() { printf '\n== %s\n' "$*"; }
die() {
  echo "stock-window: $*" >&2
  exit 1
}

# fresh_folders DIR: empty profile folders under DIR, exported; never the runner's documents.
fresh_folders() {
  local pair dir
  for pair in INKWELL_DOCS:docs INKWELL_HOME:home XDG_CONFIG_HOME:config XDG_DATA_HOME:data XDG_STATE_HOME:state; do
    dir="$1/${pair#*:}"
    mkdir -m 700 "$dir"
    [[ -d $dir ]] || die "no folder for ${pair%%:*}"
    export "${pair%%:*}=$dir"
  done
}

# start_xvfb LOG: the X server on :99 and the environment of a machine without a GPU (as scripts/pkgtest/inside.sh).
# No WEBKIT_DISABLE_* variable.
start_xvfb() {
  export DISPLAY=:99 GDK_BACKEND=x11 GSK_RENDERER=cairo LIBGL_ALWAYS_SOFTWARE=1 NO_AT_BRIDGE=1
  unset "${!WEBKIT_@}" WAYLAND_DISPLAY
  Xvfb :99 -screen 0 1280x800x24 -nolisten tcp >"$1" 2>&1 &
  xvfb=$!
  for _ in {1..50}; do
    [[ -S /tmp/.X11-unix/X99 ]] && return 0
    sleep 0.2
  done
  cat "$1" >&2
  die "Xvfb did not start"
}

# The inner shell keeps the pid of the application itself and its exit status: dbus-run-session forwards no signal.
# shellcheck disable=SC2016 # expanded by the inner shell
inner='/usr/bin/inkwell & echo $! >"$1/app.pid"; rc=0; wait $! || rc=$?; echo "$rc" >"$1/app.status"'

sysctl_name=kernel.apparmor_restrict_unprivileged_userns
profile_path=/etc/apparmor.d/inkwell

# Bounds (SB2B-9), in seconds. record_budget covers the whole recording (SB2P-M8's 1200 and the 300 of the other rows),
# under the job step's 30 minutes with the facts and the kill after it; fact_limit bounds each of those commands;
# purge_bound the purge that starts a row; kill_wait is the time between TERM and KILL.
record_budget=1500
fact_limit=20
purge_bound=300
kill_wait=5

# alive PID: it exists and is no zombie. /proc is readable for root's processes too, where kill -0 is refused.
alive() {
  local stat
  { read -r stat <"/proc/$1/stat"; } 2>/dev/null && [[ $stat != *") Z "* ]]
}

# tree PID: PID and every descendant, one per line.
tree() {
  local child
  echo "$1"
  for child in $(pgrep -P "$1" || true); do tree "$child"; done
}

# limited CMD...: what CMD prints, for at most fact_limit s. The timeout stands outside sudo; a CMD that no signal of
# this user reaches (a hung sudo) is abandoned, so its output goes through a file, never a pipe it would hold.
limited() {
  local log pid ticks rc=0
  log=$(mktemp)
  timeout -k 2 "$fact_limit" "$@" >"$log" 2>&1 &
  pid=$!
  ticks=$(((fact_limit + 3) * 10))
  while alive "$pid" && ((ticks-- > 0)); do sleep 0.1; done
  if alive "$pid"; then rc=124; else wait "$pid" || rc=$?; fi
  cat "$log"
  rm -f "$log"
  if ((rc == 124 || rc == 137)); then echo "$1: no answer in $fact_limit s"; fi
  return "$rc"
}

# as_root CMD...: apt and dpkg run as root, whose wchan and descriptors only root reads; M8 has no sudo and is root.
as_root() {
  if ((EUID == 0)); then limited "$@"; else limited sudo -n "$@"; fi
}

# fact RUNNER CMD...: what CMD says now; a missing, failing or hung tool is a line, never the end of the facts.
fact() {
  local run=$1
  shift
  printf '== %s\n' "$*"
  command -v "$1" >/dev/null || {
    echo "missing: $1"
    return 0
  }
  "$run" "$@" || echo "exit=$?"
}

# The first fact needs no sudo: it is there even when sudo is what hangs.
hang_facts() {
  fact limited ps -eo pid,ppid,stat,wchan:32,etime,cmd --forest
  fact as_root ps -eo pid,ppid,stat,wchan:32,etime,cmd --forest
  fact as_root fuser -v /var/lib/dpkg/lock-frontend /var/lib/dpkg/lock /var/cache/apt/archives/lock \
    /var/lib/apt/lists/lock
  fact as_root journalctl --no-pager -n 200 -u apparmor -u snapd.apparmor -u unattended-upgrades -u 'apt-daily*'
  fact as_root tail -n 100 /var/log/apt/term.log /var/log/dpkg.log
  fact as_root ss -tnp
  fact as_root systemctl list-jobs --no-pager
}

# signal SIG PID...: with no sudo for what this user owns, then as root for the rest.
signal() {
  kill "-$1" -- "${@:2}" 2>/dev/null || true
  as_root kill "-$1" -- "${@:2}" >/dev/null 2>&1 || true
}

# kill_tree PID: TERM, then KILL kill_wait s later, to the group PID leads and to every descendant listed before the
# TERM.
kill_tree() {
  local pids p end left
  mapfile -t pids < <(tree "$1")
  signal TERM "-$1" "${pids[@]}"
  end=$((SECONDS + kill_wait))
  while ((SECONDS < end)); do
    left=0
    for p in "${pids[@]}"; do if alive "$p"; then left=1; fi; done
    ((left)) || break
    sleep 0.2
  done
  signal KILL "-$1" "${pids[@]}"
}

# bounded SECONDS TEXT REPORT PARTIAL CMD...: CMD in its own process group, its status returned. After SECONDS,
# REPORT gets "exit=124 cmd=TEXT" and what PARTIAL holds, then the facts, taken while CMD still hangs; then CMD's
# processes are killed and the status is 124. $out/hang.txt names every tripped bound: main fails on it.
bounded() {
  local limit=$1 text=$2 report=$3 partial=$4 pid end rc=0
  shift 4
  set -m
  (
    set +m
    "$@"
  ) &
  pid=$!
  set +m
  end=$((SECONDS + limit))
  while alive "$pid"; do
    if ((SECONDS >= end)); then
      echo "stock-window: hung after $limit s: $text; facts in ${report##*/}" >&2
      {
        printf 'exit=124 cmd=%s\n' "$text"
        sed 's/^/  /' "$partial"
      } >>"$report"
      if [[ $report != "$out/hang.txt" ]]; then
        printf 'exit=124 cmd=%s\n  facts in %s\n' "$text" "${report#"$out"/}" >>"$out/hang.txt"
      fi
      hang_facts 2>&1 | sed 's/^/  /' >>"$report" || true
      kill_tree "$pid"
      # What no signal reached is left behind: waiting for it would end at the step's limit.
      alive "$pid" || wait "$pid" 2>/dev/null || true
      return 124
    fi
    sleep 0.2
  done
  wait "$pid" || rc=$?
  return "$rc"
}

# op SECONDS TEXT CMD...: TEXT printed, then one "exit=N cmd=TEXT" line in $cur/ops.txt and what CMD printed,
# indented. A tripped bound writes its own line and facts.
op() {
  local limit=$1 text=$2 rc=0 log
  shift 2
  log=$(mktemp)
  printf 'running: %s\n' "$text"
  printf 'running: %s\n' "$text" >>"$cur/ops.txt"
  # shellcheck disable=SC2094 # bounded reads PARTIAL only once its bound has tripped
  bounded "$limit" "$text" "$cur/ops.txt" "$log" "$@" >"$log" 2>&1 || rc=$?
  if ((rc != 124)); then
    {
      printf 'exit=%d cmd=%s\n' "$rc" "$text"
      sed 's/^/  /' "$log"
    } >>"$cur/ops.txt"
  fi
  rm -f "$log"
  printf '%s -> exit %d\n' "$text" "$rc"
}

apt_get() { sudo DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=60 "$@"; }
install_deb() { op 300 "apt-get install -y $1" apt_get install -y "$1"; }
remove_pkg() { op 300 "apt-get remove -y inkwell" apt_get remove -y inkwell; }
purge_pkg() { op 300 "apt-get purge -y inkwell" apt_get purge -y inkwell; }

record_sysctl() { sysctl -n "$sysctl_name" >"$cur/$1"; }
record_aa() { sudo aa-status 2>&1 | tee "$cur/$1" >/dev/null || true; }
record_files() { sudo find /etc/apparmor.d /var/cache/apparmor -name inkwell 2>/dev/null | sort >"$cur/$1" || true; }

# kernel.log: the kernel's AppArmor lines since mark_kernel.
mark_kernel() {
  local log
  log=$(mktemp)
  # shellcheck disable=SC2094 # bounded reads PARTIAL only once its bound has tripped
  bounded 60 "journalctl --show-cursor" "$out/hang.txt" "$log" sudo journalctl -k -n0 --show-cursor >"$log"
  cursor=$(sed -n 's/^-- cursor: //p' "$log")
  rm -f "$log"
}
record_kernel() {
  local log
  log=$(mktemp)
  bounded 60 "journalctl --sync" "$out/hang.txt" /dev/null sudo journalctl --sync
  bounded 60 "journalctl -k" "$out/hang.txt" /dev/null \
    sudo journalctl -k --no-pager --after-cursor="$cursor" >"$log"
  grep -i -E 'apparmor|bwrap|DENIED' "$log" >"$cur/kernel.log" || true
  rm -f "$log"
}

# self_check FILE [BINARY]: BINARY --check, without a display: its standard output in $cur/FILE, the status in
# $cur/check.exit.
self_check() {
  local rc=0 binary=${2:-/usr/bin/inkwell}
  # shellcheck disable=SC2094 # bounded reads PARTIAL only once its bound has tripped
  bounded 90 "$binary --check" "$out/hang.txt" "$cur/$1" \
    env -u DISPLAY "$binary" --check >"$cur/$1" 2>"$cur/$1.err" || rc=$?
  echo "$rc" >"$cur/check.exit"
  printf '%s --check -> exit %d: %s\n' "$binary" "$rc" "$(tr '\n' ' ' <"$cur/$1")"
}

# record_engine: what is loaded, then the self-check of the installed binary.
record_engine() {
  record_aa aa-status.txt
  self_check check.out
}

# begin ID: the folder of the id.
begin() {
  step "SB2P-$1"
  cur="$out/SB2P-$1"
}

# start_row ID: the row's folder, starting purged; what is loaded then is recorded, the checker judges it.
start_row() {
  begin "$1"
  case "$(dpkg-query -W -f='${db:Status-Status}' inkwell 2>/dev/null || true)" in
  "" | not-installed) ;;
  *) bounded "$purge_bound" "purge before SB2P-$1" "$out/hang.txt" /dev/null apt_get purge -y -qq inkwell >/dev/null ||
    echo "stock-window: the purge before SB2P-$1 failed" >&2 ;;
  esac
  record_sysctl sysctl.before
  record_aa aa-status.before
  mark_kernel
}

end_row() {
  record_kernel
  record_sysctl sysctl.after
}

# launch: /usr/bin/inkwell with no argument, new profile folders, its own session bus; the log in $cur/app.log.
launch() {
  app=$(mktemp -d "$work/app.XXXXXX")
  fresh_folders "$app"
  dbus-run-session -- bash -c "$inner" _ "$app" >"$cur/app.log" 2>&1 &
  session=$!
}

# The application's window, of a real size: GTK's 1x1 helper window has another title.
app_window() { xwininfo -root -tree 2>/dev/null | grep -E '"Inkwell": .*[0-9]{3,}x[0-9]{3,}\+' >/dev/null; }

# wait_window: at most 30 s for the window, or for the application to exit; then the window list, so that a window
# opening later does not count.
wait_window() {
  local _
  for _ in {1..60}; do
    if [[ -e $app/app.status ]] || app_window; then break; fi
    sleep 0.5
  done
  xwininfo -root -tree >"$cur/window.txt" 2>&1 || true
}

# record_status: the application's exit status, only if it exited.
record_status() {
  if [[ -e $app/app.status ]]; then cp "$app/app.status" "$cur/app.status"; fi
}

stop_app() {
  local _
  if [[ -s $app/app.pid && ! -e $app/app.status ]]; then
    kill -TERM "$(<"$app/app.pid")" 2>/dev/null || true
    for _ in {1..40}; do
      [[ -e $app/app.status ]] && break
      sleep 0.25
    done
    [[ -e $app/app.status ]] || kill -KILL "$(<"$app/app.pid")" 2>/dev/null || true
  fi
  wait "$session" 2>/dev/null || true
  session=""
}

# try_window [SECONDS]: one launch, its window list, and its exit status if it exited within SECONDS after that.
try_window() {
  launch
  wait_window
  sleep "${1:-0}"
  record_status
  stop_app
}

# ancestors PID: the comm of each ancestor, nearest first, comma separated.
ancestors() {
  local p=$1 list=""
  while p=$(awk '/^PPid:/ {print $2}' "/proc/$p/status" 2>/dev/null) && [[ -n $p && $p != 0 ]]; do
    list+="${list:+,}$(cat "/proc/$p/comm" 2>/dev/null || echo '?')"
  done
  printf '%s' "$list"
}

# webprocess.txt: one tab separated line per WebKitWebProcess (the name exceeds comm's 15 characters, hence -f,
# anchored on argv[0] so that a bwrap command line does not count).
record_webprocesses() {
  local p appns=""
  if [[ -s $app/app.pid ]]; then appns=$(sudo readlink "/proc/$(<"$app/app.pid")/ns/user" || true); fi
  : >"$cur/webprocess.txt"
  for p in $(pgrep -f '^[^ ]*WebKitWebProcess' || true); do
    printf 'pid=%s\tlabel=%s\tns=%s\tappns=%s\tancestors=%s\n' "$p" \
      "$(sudo cat "/proc/$p/attr/current" 2>/dev/null)" "$(sudo readlink "/proc/$p/ns/user" || true)" "$appns" \
      "$(ancestors "$p")" >>"$cur/webprocess.txt"
  done
}

# screen NAME: the screen as NAME.ppm, 8 bits, read by the checker.
screen() { import -window root -depth 8 "ppm:$cur/$1.ppm" || true; }

# picture NAME: NAME.ppm as NAME.png, for people.
picture() { if [[ -f $cur/$1.ppm ]]; then convert "$cur/$1.ppm" "$cur/$1.png" || true; fi; }

# W1-W3, one launch: the application creates its own project, which is then edited from outside (plan (d): a
# hand-written project is not Inkwell's and its preview would be a false proof).
window_rows() {
  local main="" count=0 _
  start_row W1
  install_deb "$deb"
  launch
  wait_window
  for _ in {1..60}; do
    # The application writes there meanwhile: find may fail, the next turn looks again.
    main=$(find "$INKWELL_DOCS" -type f -name main.typ) || true
    [[ -e $app/app.status ]] && break
    [[ -n $main ]] && grep -q 'typst: offline' "$cur/app.log" && break
    sleep 0.5
  done
  sleep 10
  record_aa aa-status.txt
  record_status
  record_webprocesses
  if [[ -s $app/app.pid ]]; then cat "/proc/$(<"$app/app.pid")/cgroup" >"$cur/cgroup.txt" 2>/dev/null || true; fi
  screen shot.before
  if [[ -f $main ]]; then
    printf '#set page(margin: 0pt)\n#rect(width: 100%%, height: 100%%, fill: rgb("#ff00ff"))\n' >"$main"
    for _ in {1..30}; do
      sleep 1
      screen shot
      # The checker's own count, only to stop waiting. A failed screenshot leaves no file: no count, try again.
      if count=$(python3 -I "$here/stock_window_check.py" --magenta "$cur/shot.ppm"); then break; fi
    done
  fi
  picture shot.before
  picture shot
  printf 'magenta pixels after the edit: %s\n' "${count:-0}" | tee "$cur/magenta.txt"
  stop_app
  end_row
  cp -r "$cur/." "$out/SB2P-W2/"
  cp -r "$cur/." "$out/SB2P-W3/"
}

# start_engine_row ID: on the package W1 installed (the same ops.txt proves it was), not purged.
start_engine_row() {
  begin "$1"
  cp "$out/SB2P-W1/ops.txt" "$cur/ops.txt"
  record_sysctl sysctl.before
  mark_kernel
}

# E1, then without the profile E2 and W0, then with it again E3.
engine_rows() {
  local copy
  start_engine_row E1
  record_engine
  end_row

  start_engine_row E2
  op 60 "apparmor_parser -R $profile_path" sudo apparmor_parser -R "$profile_path"
  record_engine
  end_row

  start_engine_row W0
  record_aa aa-status.txt
  try_window
  end_row

  start_engine_row E3
  op 60 "apparmor_parser -r -T -W $profile_path" sudo apparmor_parser -r -T -W "$profile_path"
  record_aa aa-status.txt
  copy=$(mktemp -d "$HOME/inkwell-copy.XXXXXX")
  cp /usr/bin/inkwell "$copy/inkwell"
  self_check check.out "$copy/inkwell"
  rm -rf -- "$copy"
  end_row
}

matrix_rows() {
  start_row M1
  install_deb "$deb"
  record_engine
  end_row

  start_row M2
  install_deb "$noprofile"
  install_deb "$deb"
  record_engine
  end_row

  start_row M3
  install_deb "$otherprofile"
  self_check check.before
  install_deb "$deb"
  record_engine
  end_row

  start_row M4
  install_deb "$deb"
  remove_pkg
  record_aa aa-status.txt
  record_files files.txt
  end_row

  start_row M5
  install_deb "$deb"
  remove_pkg
  install_deb "$deb"
  record_engine
  end_row

  start_row M6
  install_deb "$deb"
  sudo mkdir -p /etc/apparmor.d/{disable,force-complain,local}
  sudo ln -sf "$profile_path" /etc/apparmor.d/disable/inkwell
  sudo ln -sf "$profile_path" /etc/apparmor.d/force-complain/inkwell
  echo '# SB2p matrix row M6' | sudo tee /etc/apparmor.d/local/inkwell >/dev/null
  record_files files.before
  purge_pkg
  record_aa aa-status.txt
  record_files files.txt
  end_row

  start_row M7
  sudo sysctl -q -w "$sysctl_name=0"
  record_sysctl sysctl.before
  install_deb "$deb"
  record_engine
  try_window 10
  sudo sysctl -q -w "$sysctl_name=1"
  end_row

  # M8: a container with apparmor, where the parser cannot load anything: install and purge still succeed.
  # The dependencies come from the Ubuntu mirror: downloaded first, under a network bound of their own, so that the
  # install's 180 s measures apt and dpkg only (SB2P-M8, run 52885462021). The outer bound: 120 for the pull, the update
  # and apparmor, then 600 + 180 + 60 + 180 for the ops, and 60 of margin.
  start_row M8
  # shellcheck disable=SC2016 # expanded inside the container
  bounded 1200 "podman run of SB2P-M8" "$out/hang.txt" /dev/null \
    sudo podman run --rm -v "$(dirname "$deb"):/pkg:ro" -v "$cur:/out" docker.io/library/ubuntu:24.04 \
    bash -euc "fact_limit=$fact_limit kill_wait=$kill_wait
      $(declare -f alive limited as_root tree fact hang_facts signal kill_tree bounded op)"'
      export DEBIAN_FRONTEND=noninteractive cur=/out out=/out
      apt-get update -qq >/dev/null
      apt-get install -y -qq apparmor >/dev/null
      cat /sys/module/apparmor/parameters/enabled >/out/enabled.txt || true
      start=$SECONDS
      op 600 "download for SB2P-M8" apt-get install -y --download-only "$1"
      echo "seconds=$((SECONDS - start))" >/out/download.txt
      op 180 "apt-get install -y $1" apt-get install -y "$1"
      # The parser itself, on the installed profile: what it prints, the install must have printed. In a file of its
      # own, since it fails.
      (cur=$(mktemp -d)
        op 60 "apparmor_parser -r -T -W $2" apparmor_parser -r -T -W "$2"
        cp "$cur/ops.txt" /out/parser.txt)
      op 180 "apt-get purge -y inkwell" apt-get purge -y inkwell' _ "/pkg/$(basename "$deb")" "$profile_path" ||
    echo "stock-window: the M8 container failed" >&2
  if [[ -e $cur/hang.txt ]]; then cat "$cur/hang.txt" >>"$out/hang.txt"; fi
  end_row

  # M9: what a restart between remove and purge does: the kept conffile is loaded again.
  start_row M9
  install_deb "$deb"
  remove_pkg
  op 60 "apparmor_parser -r $profile_path" sudo apparmor_parser -r "$profile_path"
  record_aa aa-status.reloaded
  purge_pkg
  record_aa aa-status.txt
  record_files files.txt
  end_row
}

mutant_rows() {
  start_row Mu1
  install_deb "$mutants/mu1.deb"
  record_aa aa-status.txt
  try_window
  end_row

  start_row Mu2
  install_deb "$mutants/mu2.deb"
  record_engine
  end_row

  start_row Mu3
  install_deb "$mutants/mu3.deb"
  record_engine
  record_files files.txt
  end_row

  start_row Mu4
  install_deb "$mutants/mu4.deb"
  remove_pkg
  record_aa aa-status.txt
  record_files files.txt
  end_row
}

# anchored FILE OLD NEW: replace OLD, which must occur exactly once.
anchored() {
  python3 -I -c '
import pathlib, sys
path, old, new = pathlib.Path(sys.argv[1]), sys.argv[2], sys.argv[3]
text = path.read_text()
if text.count(old) != 1:
    sys.exit(f"stock-window: {old!r} occurs {text.count(old)} times in {path.name}, expected once")
path.write_text(text.replace(old, new))
' "$@"
}

# The edits of the repacked packages, each on the unpacked tree $1.
edit_noprofile() {
  rm -- "$1$profile_path" "$1/DEBIAN/prerm"
  anchored "$1/DEBIAN/conffiles" "$profile_path"$'\n' ""
  [[ -s $1/DEBIAN/conffiles ]] || rm -- "$1/DEBIAN/conffiles"
  sed -i 's/^Version: .*/Version: 0.0.0~a.0/' "$1/DEBIAN/control"
}
other_attachment() {
  anchored "$1$profile_path" "profile inkwell /usr/bin/inkwell " "profile inkwell /usr/local/bin/inkwell "
}
edit_otherprofile() {
  other_attachment "$1"
  sed -i 's/^Version: .*/Version: 0.0.0~a.1/' "$1/DEBIAN/control"
}
edit_mu1() { anchored "$1$profile_path" $'  userns,\n' ""; }
# shellcheck disable=SC2016 # the literal line of postinstall.sh
edit_mu3() {
  anchored "$1/DEBIAN/postinst" \
    '  apparmor_parser -r -T -W "$profile" || echo "inkwell: apparmor_parser could not load $profile" >&2' "  true"
}
edit_mu4() { rm -- "$1/DEBIAN/prerm"; }

# repack SOURCE OUT EDIT
repack() {
  local tree
  tree=$(mktemp -d "$work/repack.XXXXXX")
  dpkg-deb -R "$1" "$tree/deb"
  "$3" "$tree/deb"
  dpkg-deb --root-owner-group -b "$tree/deb" "$2" >/dev/null
  rm -rf -- "$tree"
}

# only_deb DIR ARCH: the one .deb of that architecture.
only_deb() {
  local found
  shopt -s nullglob
  found=("$1"/*_"$2".deb)
  ((${#found[@]} == 1)) || die "${#found[@]} .deb for $2 in $1, expected one"
  printf '%s\n' "${found[0]}"
}

assert_cleanup() {
  if [[ -n $session ]]; then stop_app || true; fi
  sudo sysctl -q -w "$sysctl_name=1" || true
  [[ -z $xvfb ]] || kill "$xvfb" 2>/dev/null || true
  rm -rf -- "$work" "$runtime"
}

assert_mode() {
  local pkgs arch id prev
  local ids=(W1 W2 W3 E1 E2 W0 E3 M1 M2 M3 M4 M5 M6 M7 M8 M9 Mu1 Mu2 Mu3 Mu4)
  pkgs=$(realpath "${1:?packages directory required}")
  mkdir -p "${2:?output directory required}"
  out=$(realpath "$2")
  here=$(dirname "$(realpath "${BASH_SOURCE[0]}")")
  # Nothing is installed or changed on a machine that cannot prove anything.
  : "${RUNNER_TEMP:?run this on a throwaway CI machine only: it installs packages}"
  command -v apparmor_parser >/dev/null || die "no apparmor_parser: run this on a stock Ubuntu 24.04 host"
  [[ $(cat /sys/module/apparmor/parameters/enabled 2>/dev/null) == Y ]] || die "AppArmor is not enabled here"
  [[ $(sysctl -n "$sysctl_name" 2>/dev/null) == 1 ]] ||
    die "this machine does not restrict unprivileged user namespaces ($sysctl_name is not 1): nothing to prove here"

  arch=$(dpkg --print-architecture)
  deb=$(only_deb "$pkgs/dist" "$arch")
  prev=$(only_deb "$pkgs/prev" "$arch")
  for id in "${ids[@]}"; do mkdir -p "$out/SB2P-$id"; done

  step "Install the test tools (X server, window list, screenshot, session bus, aa-status)"
  # A throwaway machine: the manual page index after every package operation only costs time.
  sudo rm -f /var/lib/man-db/auto-update
  apt_get update -qq
  apt_get install -y -qq --no-install-recommends apparmor xvfb xauth x11-utils imagemagick dbus

  work=$(mktemp -d "$RUNNER_TEMP/stock-window.XXXXXX")
  # apt's download user reads the repacked packages there.
  chmod 755 "$work"
  # The runtime folder holds sockets only: short and private, never under /var/tmp (scripts/wc1-webkit.sh, TMP2).
  runtime=$(mktemp -d /tmp/inkwell-sw.XXXXXX)
  export XDG_RUNTIME_DIR="$runtime"
  xvfb="" session="" app=""
  trap assert_cleanup EXIT

  step "Repack the matrix packages and the mutants"
  noprofile="$work/inkwell-noprofile_$arch.deb"
  otherprofile="$work/inkwell-otherprofile_$arch.deb"
  mutants="$work/mutants"
  mkdir "$mutants"
  repack "$deb" "$noprofile" edit_noprofile
  repack "$prev" "$otherprofile" edit_otherprofile
  repack "$deb" "$mutants/mu1.deb" edit_mu1
  repack "$deb" "$mutants/mu2.deb" other_attachment
  repack "$deb" "$mutants/mu3.deb" edit_mu3
  repack "$deb" "$mutants/mu4.deb" edit_mu4

  start_xvfb "$out/xvfb.log"
  window_rows
  engine_rows
  matrix_rows
  mutant_rows
}

# main --assert PACKAGES_DIR OUT_DIR: the recording, under one watchdog that names what hung wherever it hung.
main() {
  [[ ${1:-} == --assert ]] || die "usage: stock-window-probe.sh --assert PACKAGES_DIR OUT_DIR"
  shift
  mkdir -p "${2:?output directory required}"
  out=$(realpath "$2")
  # A tripped bound fails the step even where the recording went on. A trap: a `||` here would end errexit below.
  trap '[[ ! -e $out/hang.txt ]] || exit 124' EXIT
  bounded "$record_budget" "the whole recording" "$out/hang.txt" /dev/null assert_mode "$@"
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then main "$@"; fi
