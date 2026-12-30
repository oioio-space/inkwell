#!/bin/sh
# Runs after the files are removed (deb: postrm, rpm: %postun): drop the menu entry, the icons
# and the file type from the caches the desktop reads. Nothing in the home directory is touched:
# the projects and the identity of the user stay (docs/adr/0025).
refresh() {
  command -v "$1" >/dev/null 2>&1 || return 0
  "$@" >/dev/null 2>&1 || true
}

# deb purge only (rpm passes a number). preremove unloaded the profile, but a restart between remove and purge loaded
# the kept conffile again, and dpkg has deleted it since: unload it by name. Then drop what an administrator or the
# parser left under the profile's name, as dh_apparmor does.
if [ "${1:-}" = purge ]; then
  if command -v apparmor_parser >/dev/null 2>&1 &&
    [ "$(cat /sys/module/apparmor/parameters/enabled 2>/dev/null)" = Y ] &&
    grep -q '^inkwell ' /sys/kernel/security/apparmor/profiles 2>/dev/null; then
    echo 'profile inkwell {}' | apparmor_parser -R ||
      echo "inkwell: apparmor_parser could not unload the inkwell profile" >&2
  fi
  rm -f /etc/apparmor.d/disable/inkwell /etc/apparmor.d/force-complain/inkwell /etc/apparmor.d/local/inkwell \
    /var/cache/apparmor/*/inkwell
fi

refresh update-desktop-database -q /usr/share/applications
refresh update-mime-database /usr/share/mime
if [ -f /usr/share/icons/hicolor/icon-theme.cache ]; then
  refresh gtk4-update-icon-cache -q -t -f /usr/share/icons/hicolor
  refresh gtk-update-icon-cache -q -t -f /usr/share/icons/hicolor
fi
exit 0
