#!/usr/bin/env bash
# WC1 browser and native desktop evidence. The frozen gate owns the wall-clock cap and heavy slot.
#   scripts/wc1-webkit.sh [--native-only] ABSOLUTE_EVIDENCE_DIR
# --native-only runs the GTK walk alone (no browser legs, no webkit.json), for a loop on the native part (block TMP2).
set -euo pipefail

native_only=0
if [[ "${1:-}" == --native-only ]]; then native_only=1; shift; fi
out="${1:?absolute evidence directory required}"
[[ "$out" = /* && -d "$out" ]] || { echo "Expected an existing absolute evidence directory" >&2; exit 2; }
cd "$(dirname "$0")/.."

browser_walk() {
    local browser="$1" fixture
    fixture="$(mktemp -d "$out/$browser.XXXXXX")"
    mkdir -p "$fixture/docs" "$fixture/profiles"
    (
        cd frontend
        local port
        for port in $(node --input-type=module -e 'import {ALICE_PORT, BOB_PORT} from "./e2e/ports.ts"; console.log(ALICE_PORT, BOB_PORT)'); do
            mkdir -p "$fixture/docs/$port" "$fixture/profiles/$port"
            touch "$fixture/docs/$port/.fixture" "$fixture/profiles/$port/.fixture"
        done
        export INKWELL_E2E_DOCS="$fixture/docs" INKWELL_E2E_PROFILE="$fixture/profiles"
        export PLAYWRIGHT_JSON_OUTPUT_NAME="$out/browser-$browser.json"
        local args=(e2e/save.spec.ts e2e/sheet.spec.ts --grep 'SAV-03b|SHEET-MU-01b' --retries=0 --reporter=json)
        if [[ "$browser" == webkit && -z "${CI:-}" ]]; then
            # Build Chromium for the next leg while the task runs WebKit in Podman.
            INKWELL_E2E_BROWSER=chromium mise run e2e:webkit -- "${args[@]}"
        else
            INKWELL_E2E_BROWSER="$browser" INKWELL_E2E_WS='' ./node_modules/.bin/playwright test "${args[@]}"
        fi
    )
}

native_walk() (
    for tool in dbus-run-session dbus-daemon mutter gdbus go; do
        command -v "$tool" >/dev/null || { echo "WC1 native: missing $tool on PATH" >&2; exit 2; }
    done

    # XDG_RUNTIME_DIR holds the Wayland, D-Bus and instance sockets only, so it must be short (sun_path, 103 bytes)
    # and private: $XDG_RUNTIME_DIR of the person running (/run/user/<uid>), else /tmp. It is never under /var/tmp:
    # WebKitGTK's bubblewrap sandbox makes /var/tmp a symlink to its private /tmp after creating the runtime
    # folder (--dir "$XDG_RUNTIME_DIR", then --symlink ../tmp /var/tmp; WebKit BubblewrapLauncher.cpp,
    # bubblewrapSpawn), and a runtime folder below /var/tmp makes that /var/tmp a real folder: "bwrap: Can't make
    # symlink at /var/tmp: destination exists and is not a symlink" (block TMP2). heavy.sh's TMPDIR is /var/tmp
    # (block TMP1), so the files of the walk live apart, under TMPDIR, on disk: a walk killed past its trap left
    # 60 MB of them in /tmp.
    runtime_parent="${XDG_RUNTIME_DIR:-}"
    [[ -d "$runtime_parent" && -O "$runtime_parent" && -w "$runtime_parent" ]] || runtime_parent=/tmp
    runtime="$(mktemp -d "$runtime_parent/inkwell-wc1.XXXXXX")"
    work="$(mktemp -d "${TMPDIR:-/tmp}/inkwell-wc1.XXXXXX")"
    trap 'rm -rf -- "$runtime" "$work"' EXIT

    # The walk's services register directly. Omit service search directories
    # so the private bus cannot activate the host's portal or accessibility services.
    cat >"$runtime/bus.conf" <<WC1_BUS
<busconfig>
  <type>session</type>
  <listen>unix:path=$runtime/bus</listen>
  <auth>EXTERNAL</auth>
  <policy context="default">
    <allow send_destination="*"/>
    <allow receive_sender="*"/>
    <allow own="*"/>
  </policy>
</busconfig>
WC1_BUS

    # Run the real go: from a shell without mise's tool path, `go` is a mise shim, which reads its trust and tool
    # folders from the XDG_* set below and refuses the repository's mise config ("not trusted"; block TMP2).
    if go_real="$(mise which go 2>/dev/null)"; then PATH="${go_real%/*}:$PATH"; fi

    unset DISPLAY WAYLAND_SOCKET DBUS_SESSION_BUS_ADDRESS AT_SPI_BUS_ADDRESS
    unset XDG_ACTIVATION_TOKEN DESKTOP_STARTUP_ID SESSION_MANAGER
    export XDG_RUNTIME_DIR="$runtime" WAYLAND_DISPLAY=wc1-test
    export XDG_CONFIG_HOME="$work/config" XDG_CACHE_HOME="$work/cache"
    export XDG_STATE_HOME="$work/state" XDG_DATA_HOME="$work/data"
    export GDK_BACKEND=wayland GSK_RENDERER=cairo LIBGL_ALWAYS_SOFTWARE=1
    export GTK_A11Y=none NO_AT_BRIDGE=1 GSETTINGS_BACKEND=memory
    mkdir -p "$XDG_STATE_HOME"

    dbus-run-session --config-file "$runtime/bus.conf" -- bash -s -- "$out" <<'WC1_SESSION'
set -euo pipefail
out="$1"
if ! gdbus call --session --timeout 3 --dest org.freedesktop.DBus \
    --object-path /org/freedesktop/DBus --method org.freedesktop.DBus.GetId >/dev/null; then
    echo "WC1 native: private D-Bus session is unreachable" >&2
    exit 1
fi

mutter --wayland --headless --no-x11 --virtual-monitor 1280x800 \
    --wayland-display "$WAYLAND_DISPLAY" >"$out/mutter.log" 2>&1 &
compositor=$!
trap 'kill "$compositor" 2>/dev/null || true; wait "$compositor" 2>/dev/null || true' EXIT
if ! gdbus wait --timeout 10 --session org.gnome.Mutter.RemoteDesktop ||
    ! test -S "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" || ! kill -0 "$compositor" 2>/dev/null; then
    echo "WC1 native: headless Mutter did not provide RemoteDesktop and its Wayland socket ($out/mutter.log)" >&2
    exit 1
fi

status=0
# WC1_NATIVE_COUNT repeats the walk in one run (block DW1), each count with its own 10 minutes.
# WC1_NATIVE_RUN runs the matching tests alone (block WC1i): of two patterns, go test keeps the last.
count="${WC1_NATIVE_COUNT:-1}"
WC1_NATIVE_OUT="$out" go test -tags wc1native -count="$count" -timeout "$((count * 10))m" -json \
    -run "^(TestWC1Native(Close|Recovery|ViewEvidence|FirstPreview|ZoomGesture)|TestWalk(Wait(Lost|Late)|ExitReadsEvents))$" \
    ${WC1_NATIVE_RUN:+"-run=$WC1_NATIVE_RUN"} ./cmd/inkwell >"$out/native.jsonl" || status=$?
if ! kill -0 "$compositor" 2>/dev/null; then
    echo "WC1 native: headless Mutter exited during the GTK walk ($out/mutter.log)" >&2
    exit 1
fi
if ((status)); then
    echo "WC1 native: GTK walk exited $status ($out/native.jsonl)" >&2
fi
exit "$status"
WC1_SESSION
)

if [[ -n "${CI:-}" ]]; then
    # GitHub's runner: the browsers and their libraries come from the CI image (the `desktop-walk` job of ci.yml, block
    # CI5, runs this with --native-only), so e2e:build only checks that the engine is there. The walk needs the
    # instrumented frontend it leaves in frontend/dist. Installing WebKit with its apt dependencies is for the browser legs.
    INKWELL_E2E_BROWSER=chromium mise run e2e:build
    ((native_only)) || (cd frontend && ./node_modules/.bin/playwright install --with-deps webkit)
fi
if ((native_only)); then
    # The browser leg builds the instrumented frontend (VITE_E2E_OBSERVE) the app embeds; alone, build it here
    # (CI built it above).
    [[ -n "${CI:-}" ]] || INKWELL_E2E_BROWSER=chromium mise run e2e:build
    native_walk
    exit
fi
browser_walk webkit
browser_walk chromium
python3 -I - "$out" <<'PY'
import json
from pathlib import Path
import sys

out = Path(sys.argv[1])
engines = [json.loads((out / ("browser-" + name + ".json")).read_text()) for name in ("webkit", "chromium")]
report = {
    "suites": [suite for engine in engines for suite in engine["suites"]],
    "errors": [error for engine in engines for error in engine["errors"]],
}
(out / "webkit.json").write_text(json.dumps(report) + "\n")
PY
native_walk
