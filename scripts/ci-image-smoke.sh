#!/usr/bin/env bash
# Smoke of the CI image (block CI4a), run by .github/workflows/ci-image.yml BEFORE anything is pushed and by
# `mise run ci-image:build`'s gate on podman: an image that lacks a tool a job uses is never published.
# Usage: scripts/ci-image-smoke.sh IMAGE      (CONTAINER_ENGINE: docker by default, podman locally)
# Runs IMAGE as uid 1001 (= pwuser) and checks: sudo, the tools the jobs call, tc from /opt/iproute2 at the pinned version
# with its tables, a GTK4 + WebKitGTK 6.0 program compiled and linked, and the WebKit and Chromium builds of the pinned
# Playwright (revisions of its browsers.json; the base image deletes /ms-playwright-agent, so the folders are checked by
# revision). Prints « ci-image smoke: ok » last.
set -euo pipefail
image=${1:?usage: ci-image-smoke.sh IMAGE}
engine=${CONTAINER_ENGINE:-docker}
here=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)

read -r _ wk _ cr < <(python3 -I "$here/scripts/ci_image.py" --root "$here" browsers | paste -sd' ')
iproute=$(sed -n 's/^version=//p' "$here/scripts/netsim/build-iproute2.sh")
[[ -n $wk && -n $cr && -n $iproute ]] || { echo "ci-image smoke: cannot read the pinned revisions or the iproute2 version" >&2; exit 1; }

# shellcheck disable=SC2016 # the script is for the container shell: its variables must not expand here
"$engine" run --rm --user 1001 -e WK="$wk" -e CR="$cr" -e IPROUTE="$iproute" "$image" bash -euc '
fail() { echo "ci-image smoke: $*" >&2; exit 1; }
[[ $(getent passwd 1001 | cut -d: -f1) == pwuser && $(id -u) == 1001 ]] || fail "uid 1001 is not pwuser"
sudo -n true || fail "pwuser has no passwordless sudo"
for t in gcc pkg-config strace socat nft ip unshare curl modprobe desktop-file-validate appstreamcli xmllint \
  update-mime-database groff git zstd python3 jq unzip xz xvfb-run node tc; do
  command -v "$t" >/dev/null || fail "$t is missing"
done
[[ $(command -v tc) == /opt/iproute2/sbin/tc ]] || fail "tc is not /opt/iproute2/sbin/tc: $(command -v tc)"
tc -V | grep -q "iproute2-$IPROUTE" || fail "tc is not iproute2 $IPROUTE: $(tc -V)"
[[ -f $TC_LIB_DIR/normal.dist ]] || fail "no netem tables in TC_LIB_DIR=$TC_LIB_DIR"
printf "#include <gtk/gtk.h>\n#include <webkit/webkit.h>\nint main(void){return gtk_get_major_version()==4?0:1;}\n" > /tmp/t.c
cc /tmp/t.c $(pkg-config --cflags --libs gtk4 webkitgtk-6.0) -o /tmp/t || fail "GTK4 + WebKitGTK 6.0 program does not build"
/tmp/t || fail "the GTK4 program does not run"
[[ $PLAYWRIGHT_BROWSERS_PATH == /ms-playwright ]] || fail "PLAYWRIGHT_BROWSERS_PATH is $PLAYWRIGHT_BROWSERS_PATH"
[[ -d /ms-playwright/webkit-$WK ]] || fail "no /ms-playwright/webkit-$WK"
[[ -d /ms-playwright/chromium-$CR ]] || fail "no /ms-playwright/chromium-$CR"
'
echo "ci-image smoke: ok"
