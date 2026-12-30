#!/bin/sh
# Runs before the files are removed (deb: prerm, rpm: %preun): unload the AppArmor profile (ADR 0044 point 6). Here
# and not in postremove: after a purge the file apparmor_parser reads is gone. Only on a final removal ("remove" for
# deb, 0 for rpm); on an upgrade the new postinstall reloads it. The parser's error is shown, never fatal.
case "${1:-}" in
remove | 0) ;;
*) exit 0 ;;
esac
profile=/etc/apparmor.d/inkwell
if [ -f "$profile" ] && command -v apparmor_parser >/dev/null 2>&1 &&
  [ "$(cat /sys/module/apparmor/parameters/enabled 2>/dev/null)" = Y ]; then
  apparmor_parser -R "$profile" || echo "inkwell: apparmor_parser could not unload $profile" >&2
fi
exit 0
