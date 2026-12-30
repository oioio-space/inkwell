#!/usr/bin/env bash
# Does the installed .deb open a window on a stock Ubuntu 24.04 machine (block SB2p, requirement W69)? WebKitGTK's
# web process sandbox is always on and needs a user namespace through bubblewrap, which Ubuntu's AppArmor restricts
# (LP #2046477). This installs the package on the host itself and launches it with the sandbox untouched.
# Run by the `stock-window` job of .github/workflows/sandbox-probe.yml only: it installs packages with sudo.
#
#   scripts/stock-window-probe.sh PACKAGES_DIR OUT_DIR
#
# PACKAGES_DIR holds dist/*.deb (the `desktop-packages` artifact of a ci run); OUT_DIR receives q.txt (the
# "Qn: <question> -> <answer>" lines), app.log and shot.png. It fails when the machine does not restrict user
# namespaces (the point of the probe) or on an error of the probe itself, never on an answer.
#
# STOCK_WINDOW_PROFILE (optional): an AppArmor profile file, installed as /etc/apparmor.d/inkwell and loaded after
# the package install, before the launch; unloaded and removed on exit. Empty: the machine stays as the .deb left it.
set -euo pipefail

pkgs=$(realpath "${1:?packages directory required}")
mkdir -p "${2:?output directory required}"
out=$(realpath "$2")
: "${RUNNER_TEMP:?run this on a throwaway CI machine only: it installs packages}"
profile=${STOCK_WINDOW_PROFILE:-}
if [[ -n $profile && ! -s $profile ]]; then
  echo "stock-window: STOCK_WINDOW_PROFILE names no profile: $profile" >&2
  exit 1
fi
profile_dest=/etc/apparmor.d/inkwell
profile_installed=""
: >"$out/q.txt"
: >"$out/app.log"

step() { printf '\n== %s\n' "$*"; }
# q N QUESTION ANSWER: one "Qn: ..." line per line of ANSWER.
q() {
  local n=$1 what=$2 line
  while IFS= read -r line; do
    printf 'Q%s: %s -> %s\n' "$n" "$what" "$line" | tee -a "$out/q.txt"
  done <<<"${3:-none}"
}

step "Record the machine"
q 1 "kernel" "$(uname -r)"
userns=$(sysctl -n kernel.apparmor_restrict_unprivileged_userns)
q 2 "kernel.apparmor_restrict_unprivileged_userns" "$userns"
q 3 "AppArmor enabled" "$(sudo aa-status --enabled && echo "apparmor on" || echo "apparmor off")"
# shellcheck disable=SC2010 # profile names are plain words
q 4 "bwrap/webkit/inkwell AppArmor profiles" \
  "$(ls /etc/apparmor.d | grep -i -E 'bwrap|webkit|inkwell' || echo "no bwrap/webkit profile")"
if [[ $userns != 1 ]]; then
  echo "stock-window: this machine does not restrict unprivileged user namespaces: nothing to prove here" >&2
  exit 1
fi

step "Install the package as a person would (the distribution's WebKitGTK 6.0)"
arch=$(dpkg --print-architecture)
shopt -s nullglob
debs=("$pkgs"/dist/*_"$arch".deb)
if ((${#debs[@]} != 1)); then
  q 5 "package for $arch" "found ${#debs[@]} .deb in the artifact: window NOT tested"
  exit 1
fi
q 5 "package for $arch" "${debs[0]##*/}"
sudo apt-get update -qq
sudo apt-get install -y "${debs[0]}"
# shellcheck disable=SC2016 # ${Package} and ${Version} belong to dpkg-query
q 6 "installed versions" "$(dpkg-query -W -f='${Package} ${Version}\n' inkwell libwebkitgtk-6.0-4 bubblewrap || true)"
q 7 "AppArmor profiles after the install" \
  "$(find /etc/apparmor.d -maxdepth 1 -type f | grep -i -E 'bwrap|webkit|inkwell' || echo "no bwrap/webkit profile")"

step "Install the test tools (X server, window list, screenshot, session bus)"
sudo apt-get install -y -qq --no-install-recommends xvfb xauth x11-utils imagemagick dbus

step "Fresh, non-empty profile folders (never the runner's documents)"
work=$(mktemp -d "$RUNNER_TEMP/stock-window.XXXXXX")
# The runtime folder holds sockets only: short and private, never under /var/tmp (scripts/wc1-webkit.sh, TMP2).
runtime=$(mktemp -d /tmp/inkwell-sw.XXXXXX)
for pair in INKWELL_DOCS:docs INKWELL_HOME:home XDG_CONFIG_HOME:config XDG_DATA_HOME:data XDG_STATE_HOME:state; do
  dir="$work/${pair#*:}"
  mkdir -m 700 "$dir"
  printf 'SB2p fixture\n' >"$dir/.fixture"
  export "${pair%%:*}=$dir"
done
printf '= Draft\nStock window probe.\n' >"$INKWELL_DOCS/draft.typ"
export XDG_RUNTIME_DIR="$runtime"

step "Start Xvfb on :99"
export DISPLAY=:99
# Software rendering, as in scripts/pkgtest/inside.sh: the machine has no GPU. No WEBKIT_DISABLE_* variable.
export GDK_BACKEND=x11 GSK_RENDERER=cairo LIBGL_ALWAYS_SOFTWARE=1 NO_AT_BRIDGE=1
unset "${!WEBKIT_@}" WAYLAND_DISPLAY
Xvfb :99 -screen 0 1280x800x24 -nolisten tcp >"$out/xvfb.log" 2>&1 &
xvfb=$!
session=""
cleanup() {
  if [[ -n $profile_installed ]]; then
    sudo apparmor_parser -R "$profile_dest" || true
    sudo rm -f -- "$profile_dest"
  fi
  if [[ -s $work/app.pid ]]; then kill -KILL "$(<"$work/app.pid")" 2>/dev/null || true; fi
  if [[ -n $session ]]; then kill "$session" 2>/dev/null || true; fi
  kill "$xvfb" 2>/dev/null || true
  rm -rf -- "$work" "$runtime"
}
trap cleanup EXIT
for _ in {1..50}; do
  [[ -S /tmp/.X11-unix/X99 ]] && break
  sleep 0.2
done
[[ -S /tmp/.X11-unix/X99 ]] || { cat "$out/xvfb.log" >&2; exit 1; }

if [[ -n $profile ]]; then
  step "Load the AppArmor profile under test"
  profile_installed=yes
  sudo install -m 644 "$profile" "$profile_dest"
  sudo apparmor_parser -r -T -W "$profile_dest"
  q 7b "profile loaded" "$(sudo aa-status | grep -i inkwell)"
fi

step "Launch /usr/bin/inkwell under its own session bus, sandbox untouched"
started=$(date +%s)
# The inner shell keeps the pid of the application itself and its exit status: dbus-run-session forwards no signal.
# shellcheck disable=SC2016 # expanded by the inner shell
inner='/usr/bin/inkwell & echo $! >"$1/app.pid"; rc=0; wait $! || rc=$?; echo "$rc" >"$1/app.status"'
dbus-run-session -- bash -c "$inner" _ "$work" >"$out/app.log" 2>&1 &
session=$!

step "Wait up to 30 s for a window"
window=""
for _ in {1..60}; do
  window=$(xwininfo -root -tree 2>/dev/null | grep -i inkwell || true)
  [[ -n $window || -e $work/app.status ]] && break
  sleep 0.5
done
q 8 "window named inkwell after at most 30 s" "${window:-no window}"
step "Let the web view load"
sleep 10

step "Look at the processes, the screen and the logs"
running=yes
if [[ -e $work/app.status ]]; then running="no, exit status $(<"$work/app.status")"; fi
q 9 "application still running" "$running"
# -f because the names exceed the 15 characters of comm; anchored on argv[0] so a bwrap command line does not count.
q 10 "WebKitWebProcess" "$(pgrep -af '^[^ ]*WebKitWebProcess' | cut -c1-300 || true)"
q 11 "WebKitNetworkProcess" "$(pgrep -af '^[^ ]*WebKitNetworkProcess' | cut -c1-300 || true)"
q 12 "bwrap process" "$(pgrep -a -x bwrap | cut -c1-300 || true)"
if [[ -n $profile ]]; then
  # "<pid> <comm>: <label>"; a process gone between pgrep and the read is skipped.
  labels=$(for p in $(pgrep -f 'bwrap|WebKitWebProcess|WebKitNetworkProcess'); do
    label=$(cat "/proc/$p/attr/current" 2>/dev/null) || continue
    printf '%s %s: %s\n' "$p" "$(cat "/proc/$p/comm" 2>/dev/null)" "$label"
  done)
  q 12b "label of bwrap and the WebKit processes" "$labels"
fi
if import -window root "$out/shot.png"; then
  q 13 "distinct colours on screen" "$(convert "$out/shot.png" -format %k info:)"
else
  q 13 "distinct colours on screen" "screenshot failed"
fi

step "Stop the application with SIGTERM"
if [[ -e $work/app.status ]]; then
  q 14 "exit status" "$(<"$work/app.status") (exited by itself, before SIGTERM)"
else
  kill -TERM "$(<"$work/app.pid")" 2>/dev/null || true
  for _ in {1..40}; do
    [[ -e $work/app.status ]] && break
    sleep 0.25
  done
  if [[ -e $work/app.status ]]; then
    q 14 "exit status" "$(<"$work/app.status") (after SIGTERM; 143 = ended by the signal)"
  else
    q 14 "exit status" "still running 10 s after SIGTERM"
  fi
fi

q 15 "last lines of app.log" "$(tail -n 40 "$out/app.log" | cut -c1-500)"
kernel=$(sudo journalctl -k --no-pager --since "@$started" | grep -i -E 'apparmor|bwrap|DENIED' | tail -20 || true)
if [[ -z $kernel ]]; then kernel=$(sudo dmesg | grep -i DENIED | tail || true); fi
q 16 "kernel log (apparmor, bwrap, DENIED)" "$(cut -c1-500 <<<"$kernel")"
