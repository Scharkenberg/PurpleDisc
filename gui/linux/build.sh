#!/usr/bin/env bash
# Build the unified Linux client: both toolkit backends as shared libraries plus
# the dlopen launcher, assembled into dist/linux/ at the repository root. Run
# dist/linux/purpledisc — it picks the
# Qt backend on KDE-family desktops and the GTK backend elsewhere.
#
# Deps: Go 1.27+, gcc, meson+ninja, GTK4/libadwaita/json-glib dev, Qt6 dev,
#       libasound2-dev. (Same as the two standalone GUIs combined.)
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../.." && pwd)"   # repo root: module github.com/Scharkenberg/PurpleDisc/v4
DIST="$ROOT/dist/linux"
rm -rf "$DIST"; mkdir -p "$DIST"

echo "==> [1/5] Go engine c-archive"
mkdir -p "$ROOT/gui/gnome/lib" "$ROOT/gui/kde/lib"
( cd "$ROOT" && CGO_ENABLED=1 go build -buildmode=c-archive \
    -o gui/gnome/lib/libdeezercore.a ./corelib )
sh "$ROOT/corelib/musl/patch.sh" "$ROOT/gui/gnome/lib/libdeezercore.a"
cp "$ROOT/gui/gnome/lib/libdeezercore.a" "$ROOT/gui/kde/lib/libdeezercore.a"
cp "$ROOT/gui/gnome/lib/libdeezercore.h" "$ROOT/gui/kde/lib/libdeezercore.h"

echo "==> [2/5] GTK backend (libpurpledisc-gtk.so)"
( cd "$ROOT/gui/gnome"
  if [ -d build ]; then meson setup --reconfigure build .; else meson setup build .; fi
  meson compile -C build )
cp "$ROOT/gui/gnome/build/libpurpledisc-gtk.so" "$DIST/"

echo "==> [3/5] Qt backend (libpurpledisc-qt.so)"
( cd "$ROOT/gui/kde"
  cmake -S . -B build -DCMAKE_BUILD_TYPE=Release >/dev/null
  cmake --build build -j "$(nproc 2>/dev/null || echo 2)" --target purpledisc-qt purpledisc-login )
cp "$ROOT/gui/kde/build/libpurpledisc-qt.so" "$DIST/"
# Standalone login webview helper — the launcher/app spawns it (QtWebEngine
# out-of-process so it works despite the backend being dlopen'd).
cp "$ROOT/gui/kde/build/purpledisc-login" "$DIST/"

# The backends are always stripped, and packed with UPX only when UPX_EXE names it, as
# build-linux.yml does (docs/UPX.md: pack at the release step only; --best --lzma, then upx -t). A
# file UPX refuses stays unpacked with one line saying so; a packed file that fails its test ends
# the build. They are the UI, so nothing hides their unpacking.
UPX_BIN="${UPX_EXE:-}"
[ -n "$UPX_BIN" ] || echo "    UPX_EXE not set: the backends are not packed (a release sets it)"
for so in "$DIST"/libpurpledisc-*.so; do
  strip --strip-unneeded "$so"
  [ -n "$UPX_BIN" ] || continue
  if "$UPX_BIN" -q --best --lzma "$so" >/dev/null; then
    "$UPX_BIN" -q -t "$so"
  else
    echo "    UPX refused $(basename "$so"); it ships unpacked"
  fi
done

echo "==> [4/5] launcher"
cc -O2 -o "$DIST/purpledisc" "$HERE/launcher.c" -ldl -Wl,-rpath,'$ORIGIN'

echo "==> [5/5] desktop entry + icon"
cp "$HERE/dev.scharkenberg.PurpleDisc.desktop" "$DIST/"
# Basename must match the desktop file's Icon= key for icon-theme lookup; every theme size of the
# set too, the small cut at 24 px and below (assets/make-icons.ps1).
cp "$ROOT/assets/icon.png" "$DIST/dev.scharkenberg.PurpleDisc.png"
for size in 16 22 24 32 48 64 128 256 512; do
  mkdir -p "$DIST/icons/hicolor/${size}x${size}/apps"
  cp "$ROOT/assets/icons/$size.png" "$DIST/icons/hicolor/${size}x${size}/apps/dev.scharkenberg.PurpleDisc.png"
done
# The GTK backend's catalogs, read from locale/ beside the executable.
mkdir -p "$DIST/locale"
for mo in "$ROOT"/gui/gnome/build/po/*/LC_MESSAGES/purpledisc-gnome.mo; do
  lang="$(basename "$(dirname "$(dirname "$mo")")")"
  mkdir -p "$DIST/locale/$lang/LC_MESSAGES"
  cp "$mo" "$DIST/locale/$lang/LC_MESSAGES/"
done
# Inter for the GTK backend, which reads fonts/ beside the executable (Qt embeds it).
mkdir -p "$DIST/fonts"
cp "$ROOT/assets/fonts/InterVariable.ttf" "$ROOT/assets/fonts/Inter-OFL.txt" "$ROOT/assets/symbols/Symbols-LICENSE.txt" "$DIST/fonts/"
cp "$ROOT/internal/audio/cdec/faad2/COPYING" "$DIST/fonts/FAAD2-COPYING.txt"
cp "$ROOT/internal/audio/cdec/faac/COPYING" "$DIST/fonts/FAAC-COPYING.txt"

echo "==> done -> $DIST  (run: $DIST/purpledisc)"
