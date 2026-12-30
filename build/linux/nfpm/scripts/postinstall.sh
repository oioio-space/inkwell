#!/bin/sh
# Runs after the files are installed (deb: postinst, rpm: %post): refresh the caches the desktop
# reads, so the menu entry, the icon and the .typ association show at once. Every step is
# optional and never fails the installation (a server has none of these tools).
refresh() {
  command -v "$1" >/dev/null 2>&1 || return 0
  "$@" >/dev/null 2>&1 || true
}

# The AppArmor profile (ADR 0044 point 6; only the .deb ships it): load it now, so that no restart is needed. The
# parser's error is shown and never fails the installation: in a container, or where AppArmor cannot be written to,
# there is nothing to load.
profile=/etc/apparmor.d/inkwell
if [ -f "$profile" ] && command -v apparmor_parser >/dev/null 2>&1 &&
  [ "$(cat /sys/module/apparmor/parameters/enabled 2>/dev/null)" = Y ]; then
  apparmor_parser -r -T -W "$profile" || echo "inkwell: apparmor_parser could not load $profile" >&2
fi

refresh update-desktop-database -q /usr/share/applications
refresh update-mime-database /usr/share/mime
# The icon cache only exists where something built it; keep it in step with the new icons.
if [ -f /usr/share/icons/hicolor/icon-theme.cache ]; then
  refresh gtk4-update-icon-cache -q -t -f /usr/share/icons/hicolor
  refresh gtk-update-icon-cache -q -t -f /usr/share/icons/hicolor
fi
exit 0
