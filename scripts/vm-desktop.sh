#!/usr/bin/env bash
# The desktop VM of block SB2p (plan docs/plans/2026-12-30-sb2p-apparmor-package.md, (f)): a stock Ubuntu 24.04
# desktop, GNOME on Wayland, in QEMU/KVM. The caller wraps it in scripts/heavy.sh (the VM takes 6 GB).
#
#   scripts/vm-desktop.sh prepare [--force]   once: the pinned cloud image, the desktop, the HWE kernel; writes
#                                             gates/SB2p/VM-BASE.md
#   scripts/vm-desktop.sh run PKG_DIR OUT_DIR a fresh overlay: install the .deb, record the facts of VM-R, VM-N, VM-W,
#                                             VM-P, VM-B and VM-C into OUT_DIR/<ID>/
#   scripts/vm-desktop.sh overview PKG_DIR OUT_DIR
#                                             block SB2b: a fresh overlay, the .deb, then the application
#                                             started from GNOME's overview by key presses; OUT_DIR/VM-G/
#
# It never judges: scripts/stock_window_check.py does, from OUT_DIR. A non-zero status is a harness failure (QEMU,
# SSH, a time limit), never a verdict. Everything large lives in ~/.cache/inkwell/vm/.
set -Eeuo pipefail

readonly RELEASE=https://cloud-images.ubuntu.com/releases/noble/release-20260926
readonly IMAGE_URL=$RELEASE/ubuntu-24.04-server-cloudimg-amd64.img
readonly IMAGE_SHA=6a81c37564db9b1ee84e141922625e1d7c5b389b99bb3c572e0243607d5bb4d2
readonly CACHE=$HOME/.cache/inkwell/vm
readonly IMAGE=$CACHE/ubuntu-24.04-server-cloudimg-amd64-20260926.img
readonly BASE=$CACHE/prepared.qcow2
readonly KEY=$CACHE/id_ed25519
readonly IDS=(VM-R VM-N VM-W VM-P VM-B VM-C)

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
readonly here
readonly RECORD=$here/../gates/SB2p/VM-BASE.md

work="" # this run's folder under CACHE, removed on exit
vmpid=""
port=""
qmp_socket=""
out=""
child=""   # the bounded command waited for, so that a signal is handled at once
key=$KEY   # prepare logs in with a new key that replaces KEY only with the new base

note() { printf '[%4ds] %s\n' "$SECONDS" "$*"; }
die() {
  note "vm-desktop: $*" >&2
  exit 1
}
qmp() { python3 -I "$here/vm_desktop_qmp.py" "$@"; }

# shellcheck disable=SC2329 # run by the traps
cleanup() {
  local status=$?
  if [[ -n $child ]]; then
    kill "$child" 2>/dev/null || true
  fi
  if [[ -n $vmpid ]] && kill -0 "$vmpid" 2>/dev/null; then
    kill -KILL "$vmpid" 2>/dev/null || true
    wait "$vmpid" 2>/dev/null || true
  fi
  if [[ -n $work ]]; then
    if [[ -n $out ]]; then
      mkdir -p "$out/harness"
      cp -f "$work"/*.log "$out/harness/" 2>/dev/null || true
    elif ((status != 0)); then
      mkdir -p "$CACHE/logs"
      cp -f "$work"/*.log "$CACHE/logs/" 2>/dev/null || true
    fi
    rm -rf "$work"
  fi
  note "vm-desktop: exit $status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
# No command ends the script without a line that names it.
trap 'note "vm-desktop: line $LINENO: status $? from: $BASH_COMMAND" >&2' ERR

# One run or prepare at a time: only the holder of the lock may remove what an earlier, killed one left.
lock_cache() {
  mkdir -p "$CACHE"
  chmod 700 "$CACHE"
  exec 9>"$CACHE/lock"
  flock -n 9 || die "another vm-desktop.sh (or its QEMU) holds ~/.cache/inkwell/vm"
  rm -rf "$CACHE"/run.?????? "$CACHE"/prepare.??????
}

# bounded COMMAND...: in the background and waited for, so that INT and TERM are not held back until it ends.
bounded() {
  local status=0
  "$@" &
  child=$!
  wait "$child" || status=$?
  child=""
  return "$status"
}
# remote SECONDS ssh|scp ARGS...: nothing of the person's configuration or agent, only this key.
remote() {
  local limit=$1 tool=$2
  shift 2
  bounded timeout -k 5 "$limit" "$tool" -F /dev/null -i "$key" -o IdentitiesOnly=yes -o IdentityAgent=none \
    -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR \
    -o ConnectTimeout=5 -o BatchMode=yes -o ServerAliveInterval=5 -o ServerAliveCountMax=3 \
    -o Port="$port" "$@" </dev/null
}
# vm_ssh SECONDS COMMAND...: one bounded command in the VM.
vm_ssh() {
  local limit=$1
  shift
  remote "$limit" ssh ubuntu@127.0.0.1 "$@"
}
vm_scp() { remote 120 scp -q "$@"; }
guest() {
  local limit=$1
  shift
  vm_ssh "$limit" "python3 -I vm_desktop_guest.py $*" || die "guest command failed: $*"
}

# vm_start DISK NAME [QEMU ARGS...]: boot DISK in the background.
vm_start() {
  local disk=$1 name=$2
  shift 2
  port=$(qmp port)
  qmp_socket=$work/$name.qmp
  qemu-system-x86_64 -enable-kvm -cpu host -smp 4 -m 6G -nodefaults -display none \
    -device virtio-vga,xres=1280,yres=800 -device virtio-keyboard-pci -device virtio-tablet-pci \
    -drive "file=$disk,if=virtio,format=qcow2,discard=unmap" \
    -netdev "user,id=n0,hostfwd=tcp:127.0.0.1:$port-:22" -device virtio-net-pci,netdev=n0 \
    -device virtio-rng-pci -serial "file:$work/$name.serial.log" -qmp "unix:$qmp_socket,server,nowait" \
    "$@" >"$work/$name.qemu.log" 2>&1 &
  vmpid=$!
}
alive() { kill -0 "$vmpid" 2>/dev/null || die "QEMU exited: $(tail -n 3 "$work"/*.qemu.log)"; }
# wait_until SECONDS FAILURE COMMAND...: retry COMMAND while QEMU lives.
wait_until() {
  local limit=$1 failure=$2 deadline=$((SECONDS + $1))
  shift 2
  until "$@"; do
    alive
    ((SECONDS < deadline)) || die "$failure after $limit s"
    sleep 2
  done
}
ssh_answers() { vm_ssh 10 true 2>/dev/null; }
wait_exit() {
  local deadline=$((SECONDS + $1))
  while kill -0 "$vmpid" 2>/dev/null; do
    ((SECONDS < deadline)) || die "QEMU still running after $1 s"
    sleep 1
  done
  wait "$vmpid" || die "QEMU failed"
  vmpid=""
}
poweroff_vm() {
  vm_ssh 30 sudo systemctl poweroff 2>/dev/null || true
  wait_exit 120
}
boot_id() { vm_ssh 10 cat /proc/sys/kernel/random/boot_id 2>/dev/null; }
restarted_since() {
  local now
  now=$(boot_id) && [[ -n $now && $now != "$1" ]]
}
# reboot_vm: a normal restart, then the graphical session again.
reboot_vm() {
  local old
  old=$(boot_id) || die "cannot read the boot id before the restart"
  vm_ssh 30 sudo systemctl reboot 2>/dev/null || true
  wait_until 180 "no restart" restarted_since "$old"
  session_up
}
session_up() {
  guest 200 session
  sleep 15 # the session settles: plan VM-W
}

# --- prepare ---------------------------------------------------------------------------------------------------------

fetch_image() {
  if [[ -f $IMAGE ]] && sha256sum --status -c <<<"$IMAGE_SHA  $IMAGE"; then
    note "image: present and verified"
    return
  fi
  timeout -k 10 900 curl -fsSL --retry 3 -o "$IMAGE.part" "$IMAGE_URL"
  sha256sum --status -c <<<"$IMAGE_SHA  $IMAGE.part" || die "the downloaded image does not match its SHA-256"
  mv "$IMAGE.part" "$IMAGE"
  note "image: downloaded and verified"
}

seed_image() {
  printf 'instance-id: inkwell-vm-desktop\nlocal-hostname: inkwell-vm\n' >"$work/meta-data"
  cat >"$work/user-data" <<EOF
#cloud-config
users:
  - name: ubuntu
    shell: /bin/bash
    sudo: ALL=(ALL) NOPASSWD:ALL
    lock_passwd: true
    ssh_authorized_keys: ["$(<"$key.pub")"]
package_update: true
packages: [ubuntu-desktop-minimal, linux-generic-hwe-24.04]
write_files:
  - path: /etc/gdm3/custom.conf
    defer: true
    content: |
      [daemon]
      AutomaticLoginEnable=true
      AutomaticLogin=ubuntu
  - path: /etc/dconf/profile/user
    content: |
      user-db:user
      system-db:local
  - path: /etc/dconf/db/local.d/00-vm-desktop
    content: |
      [org/gnome/desktop/session]
      idle-delay=uint32 0
      [org/gnome/desktop/screensaver]
      lock-enabled=false
      idle-activation-enabled=false
      [org/gnome/settings-daemon/plugins/power]
      sleep-inactive-ac-type='nothing'
      idle-dim=false
      [org/gnome/shell]
      welcome-dialog-last-shown-version='999999'
      [org/gnome/desktop/notifications]
      show-banners=false
      [com/ubuntu/update-notifier]
      no-show-notifications=true
runcmd:
  - [dconf, update]
  - [install, -d, -o, ubuntu, -g, ubuntu, /home/ubuntu/.config]
  - [sh, -c, "echo yes >/home/ubuntu/.config/gnome-initial-setup-done"]
  - [chown, "ubuntu:ubuntu", /home/ubuntu/.config/gnome-initial-setup-done]
  # The release-upgrade prompt would cover the application on a later dump.
  - [sed, -i, "s/^Prompt=.*/Prompt=never/", /etc/update-manager/release-upgrades]
  - [systemctl, set-default, graphical.target]
  - [systemctl, mask, systemd-networkd-wait-online.service]
  # No upgrade of its own may change the machine that VM-BASE.md records, or hold the dpkg lock.
  - [systemctl, mask, apt-daily.timer, apt-daily-upgrade.timer, unattended-upgrades.service]
  - [touch, /var/lib/vm-desktop-prepared]
EOF
  genisoimage -quiet -output "$work/seed.iso" -volid cidata -joliet -rock "$work/user-data" "$work/meta-data"
}

write_record() {
  local base_sha=$1
  mkdir -p "$(dirname "$RECORD")"
  {
    cat <<EOF
# SB2p: the prepared base of the desktop VM

Written by \`scripts/vm-desktop.sh prepare\`; never edited by hand. \`run\` refuses a base or an image whose SHA-256
differs from these lines. \`apt\` reads the live archive, so another \`prepare\` gives another base.

- image-url: $IMAGE_URL
- image-sha256: $IMAGE_SHA
- base-sha256: $base_sha
- base: \`~/.cache/inkwell/vm/prepared.qcow2\`, a qcow2 overlay of that image
- kernel: $(<"$work/kernel")
- own upgrades: apt-daily timers and unattended-upgrades masked, snap refreshes held
- prepared: $(date -u +%Y-%m-%d), in $SECONDS s on the machine that runs the gate

## Packages (\`dpkg-query -W\`, $(wc -l <"$work/packages") lines)

\`\`\`
EOF
    cat "$work/packages"
    printf '```\n'
  } >"$RECORD"
}

prepare() {
  local force=""
  case "$#:${1:-}" in
    0:) ;;
    1:--force) force=1 ;;
    *) die "usage: vm-desktop.sh prepare [--force]" ;;
  esac
  if [[ -e $BASE && -z $force ]]; then
    die "a prepared base exists (~/.cache/inkwell/vm/prepared.qcow2); --force rebuilds it"
  fi
  lock_cache
  work=$(mktemp -d "$CACHE/prepare.XXXXXX")
  fetch_image
  key=$work/id_ed25519
  ssh-keygen -q -t ed25519 -N '' -C inkwell-vm-desktop -f "$key"
  chmod 600 "$key"
  seed_image
  local disk=$work/prepared.qcow2
  qemu-img create -q -f qcow2 -b "$IMAGE" -F qcow2 "$disk" 30G
  vm_start "$disk" install -drive "file=$work/seed.iso,if=virtio,format=raw,readonly=on"
  note "prepare: installing the desktop"
  # Not over SSH: once NetworkManager takes the network, a session opened before hangs for ever.
  wait_until 1500 "cloud-init not finished" grep -qsa 'Cloud-init v.* finished at' "$work/install.serial.log"
  note "prepare: cloud-init finished"
  qmp powerdown "$qmp_socket"
  wait_exit 180
  note "prepare: powered off"

  vm_start "$disk" settle
  wait_until 200 "no SSH" ssh_answers
  vm_ssh 30 test -f /var/lib/vm-desktop-prepared || die "cloud-init did not run to its end"
  # shellcheck disable=SC2016 # expanded by dpkg-query, in the VM
  vm_ssh 60 'dpkg-query -W -f="\${Status}\n" ubuntu-desktop-minimal linux-generic-hwe-24.04' >"$work/status" ||
    die "a package of the desktop is absent"
  [[ $(grep -c '^install ok installed$' "$work/status") == 2 ]] || die "a package of the desktop is not installed"
  local units
  units=$(vm_ssh 30 'systemctl is-enabled apt-daily.timer apt-daily-upgrade.timer unattended-upgrades.service || true')
  [[ $(grep -c '^masked$' <<<"$units") == 3 ]] || die "the upgrade units are not all masked: $units"
  vm_ssh 300 'sudo snap wait system seed.loaded && sudo snap refresh --hold >/dev/null &&
    snap refresh --time | grep -q "^hold:"' || die "snap refreshes are not held"
  vm_scp "$here/vm_desktop_guest.py" ubuntu@127.0.0.1:
  session_up
  sleep 30 # the first login writes its keyring and caches
  qmp screendump "$qmp_socket" "$CACHE/prepare-desktop.png"
  vm_ssh 30 uname -r >"$work/kernel"
  [[ $(<"$work/kernel") != 6.8.* ]] || die "the VM runs the GA kernel, not the HWE line"
  # shellcheck disable=SC2016 # expanded by dpkg-query, in the VM
  vm_ssh 60 'dpkg-query -W -f="\${Package} \${Version}\n"' >"$work/packages"
  vm_ssh 300 'rm -rf vm-desktop vm_desktop_guest.py && sudo apt-get clean && sudo fstrim -a'
  note "prepare: session seen, kernel $(<"$work/kernel")"
  poweroff_vm
  # Only now: a failed rebuild leaves the previous base and its key usable.
  rm -f "$BASE" "$KEY" "$KEY.pub"
  mv "$key" "$KEY"
  mv "$key.pub" "$KEY.pub"
  mv "$disk" "$BASE"
  chmod 444 "$BASE"
  local base_sha
  base_sha=$(sha256sum "$BASE" | cut -d' ' -f1)
  write_record "$base_sha"
  note "prepare: done; gates/SB2p/VM-BASE.md written, base-sha256 $base_sha"
}

# --- run -------------------------------------------------------------------------------------------------------------

recorded() { sed -n "s/^- $1: //p" "$RECORD"; }

verify_base() {
  [[ -f $RECORD ]] || die "gates/SB2p/VM-BASE.md is absent: run prepare"
  [[ -f $BASE && -f $IMAGE && -f $KEY ]] || die "the prepared base, its image or its key is absent: run prepare"
  local base image
  base=$(recorded base-sha256)
  image=$(recorded image-sha256)
  [[ $image == "$IMAGE_SHA" && -n $base ]] || die "gates/SB2p/VM-BASE.md does not record this image and a base"
  sha256sum --status -c <<<"$image  $IMAGE" || die "the cloud image differs from its recorded SHA-256"
  sha256sum --status -c <<<"$base  $BASE" || die "the prepared base differs from its recorded SHA-256"
  note "base: verified"
}

# begin ID: the sysctl, then the state of the machine.
begin() {
  guest 30 sysctl "$1" before
  guest 60 state "$1"
}
# begin_install ID [APT FLAGS...]: the same around the installation of the package.
begin_install() {
  guest 30 sysctl "$1" before
  guest 400 install "$1" /home/ubuntu/inkwell.deb "${@:2}"
  guest 60 state "$1"
}
# finish ID: the sysctl again, then the facts of ID on the host.
finish() {
  guest 30 sysctl "$1" after
  vm_scp -r "ubuntu@127.0.0.1:vm-desktop/facts/$1/." "$out/$1/" || die "cannot copy the facts of $1"
  note "$1: recorded"
}

# shot FILE: the screen as FILE (.ppm) and, for people, as .png.
shot() {
  qmp screendump "$qmp_socket" "$1"
  qmp screendump "$qmp_socket" "${1%.ppm}.png"
}
# preview_shot FILE: dump the screen until the magenta source shows, at most 30 s; the dump is kept either way.
preview_shot() {
  local file=$1 seen="not seen" start=$SECONDS
  while true; do
    shot "$file"
    if python3 -I "$here/stock_window_check.py" --magenta "$file" >/dev/null; then
      seen="seen"
      break
    fi
    ((SECONDS - start < 30)) || break
    sleep 1
  done
  note "shot ${file#"$out/"}: magenta $seen after $((SECONDS - start)) s"
}

# second_launch NAME ID: open the fixture again, record the application and its screen.
second_launch() {
  local name=$1 id=$2
  guest 90 launch "$name" --fixture
  preview_shot "$out/$id/shot.ppm"
  sleep 10 # still running 10 s after its window: plan W1
  guest 60 app "$name" "$id"
  guest 40 stop "$name"
}

# start_session PKG_DIR OUT_DIR ID...: a fresh overlay with the package copied in and the graphical session up.
start_session() {
  local debs=("$1"/*_amd64.deb)
  [[ ${#debs[@]} == 1 && -f ${debs[0]} ]] || die "PKG_DIR must hold exactly one *_amd64.deb"
  lock_cache
  verify_base
  local id
  mkdir -p "$2"
  out=$(cd "$2" && pwd)
  rm -rf "$out/harness"
  for id in "${@:3}"; do
    rm -rf "${out:?}/$id"
    mkdir "$out/$id"
  done
  work=$(mktemp -d "$CACHE/run.XXXXXX")
  qemu-img create -q -f qcow2 -b "$BASE" -F qcow2 "$work/overlay.qcow2"
  vm_start "$work/overlay.qcow2" run
  wait_until 200 "no SSH" ssh_answers
  note "boot: SSH up"
  vm_scp "$here/vm_desktop_guest.py" ubuntu@127.0.0.1: || die "cannot copy the guest script"
  vm_scp "${debs[0]}" ubuntu@127.0.0.1:inkwell.deb || die "cannot copy the package"
  session_up
  note "boot: session up"
}

run() {
  [[ $# == 2 ]] || die "usage: vm-desktop.sh run PKG_DIR OUT_DIR"
  start_session "$1" "$2" "${IDS[@]}"

  begin_install VM-R
  finish VM-R

  begin VM-N
  guest 120 check VM-N
  finish VM-N

  begin VM-W
  guest 90 launch first
  shot "$out/VM-P/shot.before.ppm"
  guest 30 edit
  preview_shot "$out/VM-P/shot.ppm"
  sleep 10
  guest 60 app first VM-W
  guest 40 stop first
  finish VM-W
  # VM-P is the same launch: the same session, environment and log, and its own two dumps.
  cp "$out/VM-W"/{session.txt,sysctl.before,sysctl.after,app.env,app.log} "$out/VM-P/"
  note "VM-P: recorded"

  reboot_vm
  note "VM-B: restarted"
  begin VM-B
  guest 120 check VM-B
  second_launch second VM-B
  finish VM-B

  # apparmor=0 for the one boot left: the overlay is thrown away after it.
  # shellcheck disable=SC2016 # the variable is GRUB's, expanded in the VM
  vm_ssh 120 'echo "GRUB_CMDLINE_LINUX=\"\$GRUB_CMDLINE_LINUX apparmor=0\"" |
    sudo tee /etc/default/grub.d/99-vm-desktop.cfg >/dev/null && sudo update-grub >/dev/null 2>&1' ||
    die "cannot add apparmor=0 to the kernel command line"
  reboot_vm
  note "VM-C: restarted with apparmor=0"
  begin_install VM-C --reinstall
  guest 120 check VM-C
  second_launch third VM-C
  finish VM-C

  # No power-off: every fact is on the host, and the overlay is thrown away with the machine (cleanup).
  note "run: facts recorded"
}

# --- overview --------------------------------------------------------------------------------------------------------

# keys KEY...: press them on the VM's keyboard.
keys() { qmp keys "$qmp_socket" "$@"; }

overview() {
  [[ $# == 2 ]] || die "usage: vm-desktop.sh overview PKG_DIR OUT_DIR"
  start_session "$1" "$2" VM-G

  begin_install VM-G
  # Read, never assumed: Super would close an overview already open.
  guest 60 overview VM-G false
  keys meta_l
  guest 60 overview VM-G true
  keys i n k w e l l
  sleep 3 # the search results have no property to read
  keys ret
  guest 200 overview-app VM-G
  guest 120 control VM-G
  finish VM-G
  note "overview: facts recorded"
}

case ${1:-} in
  prepare) shift && prepare "$@" ;;
  run) shift && run "$@" ;;
  overview) shift && overview "$@" ;;
  *) die "usage: vm-desktop.sh prepare [--force] | run|overview PKG_DIR OUT_DIR" ;;
esac
