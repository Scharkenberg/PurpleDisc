#!/usr/bin/env bash
# Builds the Purple Disc iOS app for the Simulator:
#   1. binds the Go engine (mobile/) into Pdmobile.xcframework via gomobile
#   2. generates PurpleDisc.xcodeproj from project.yml via xcodegen
#   3. builds the app with xcodebuild (no code signing, simulator only)
#
# Usage: gui/ios/build.sh [--skip-bind] [--skip-gen]
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
IOS_DIR="$ROOT/gui/ios"

SKIP_BIND=0
SKIP_GEN=0
for arg in "$@"; do
  case "$arg" in
    --skip-bind) SKIP_BIND=1 ;;
    --skip-gen) SKIP_GEN=1 ;;
  esac
done

if [[ "$SKIP_BIND" -eq 0 ]]; then
  echo "==> binding Go engine -> Pdmobile.xcframework"
  cd "$ROOT"
  TOOLS_DIR="$(mktemp -d "${TMPDIR:-/tmp}/purpledisc-mobile-tools.XXXXXX")"
  trap 'rm -rf "$TOOLS_DIR"' EXIT
  "$ROOT/scripts/build-mobile-tools.sh" "$TOOLS_DIR"
  export PATH="$TOOLS_DIR:$PATH"
  rm -rf "$IOS_DIR/Pdmobile.xcframework"
  gomobile bind -trimpath -ldflags="-s -w" -target=ios -o "$IOS_DIR/Pdmobile.xcframework" ./mobile
fi

if [[ "$SKIP_GEN" -eq 0 ]]; then
  echo "==> xcodegen generate"
  cd "$IOS_DIR"
  xcodegen generate
fi

echo "==> xcodebuild (iphonesimulator)"
cd "$IOS_DIR"
xcodebuild -project PurpleDisc.xcodeproj -scheme PurpleDisc -sdk iphonesimulator \
  -destination 'generic/platform=iOS Simulator' -derivedDataPath build \
  CODE_SIGNING_ALLOWED=NO build
