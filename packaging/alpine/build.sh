#!/bin/sh
# Build the desktop apps for Linux systems on musl: Alpine, postmarketOS (Nura), Void's musl
# edition. Run as root on Alpine, or from any system with Docker, as build-musl.yml does:
#   docker run --rm -v "$PWD:/src" -w /src alpine packaging/alpine/build.sh
# It installs what they need, builds them, starts each one for a few seconds and leaves
# dist/PurpleDisc-{gnome,kde,linux}-musl-<arch>.tar.gz.
set -eu
cd "$(dirname "$0")/../.."

apk add --no-progress go gcc g++ musl-dev binutils bash pkgconf meson ninja-build ninja cmake make \
  gettext gtk4.0-dev libadwaita-dev json-glib-dev webkit2gtk-6.0-dev libsoup3-dev alsa-lib-dev \
  qt6-qtbase-dev qt6-qtwebengine-dev qt6-qtmultimedia-dev qt6-qttools-dev \
  xvfb-run dbus font-dejavu
export GOFLAGS=-buildvcs=false

gui/linux/build.sh
gui/gnome/build.sh
gui/kde/build.sh

# An app that fails to load or crashes does so at once: each has to run for ten seconds.
starts() {
  home=$(mktemp -d)
  unset WAYLAND_DISPLAY # on the virtual X screen only
  echo "==> starting $*"
  HOME=$home QTWEBENGINE_DISABLE_SANDBOX=1 dbus-run-session xvfb-run -a sh -c '
    "$@" & app=$!
    sleep 10
    kill "$app" 2>/dev/null || { echo "it did not keep running"; exit 1; }' sh "$@"
}
starts gui/gnome/purpledisc-gnome
starts gui/kde/purpledisc-kde
starts env XDG_CURRENT_DESKTOP=GNOME dist/linux/purpledisc
starts env XDG_CURRENT_DESKTOP=KDE dist/linux/purpledisc

arch=$(uname -m)
stage=$(mktemp -d)
mkdir -p "$stage/fonts" "$stage/locale"
strip -o "$stage/purpledisc-gnome" gui/gnome/purpledisc-gnome
cp -R gui/gnome/build/po/*/ "$stage/locale/"
find "$stage/locale" -type f ! -name '*.mo' -delete
cp dist/linux/fonts/* "$stage/fonts/"
tar -czf "dist/PurpleDisc-gnome-musl-$arch.tar.gz" -C "$stage" .
strip gui/kde/purpledisc-kde gui/kde/purpledisc-login
tar -czf "dist/PurpleDisc-kde-musl-$arch.tar.gz" -C gui/kde purpledisc-kde purpledisc-login
tar -czf "dist/PurpleDisc-linux-musl-$arch.tar.gz" -C dist/linux .
ls -l dist/*-musl-*.tar.gz
