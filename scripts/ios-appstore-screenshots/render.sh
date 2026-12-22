#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
SCRIPT_DIR="$ROOT/scripts/ios-appstore-screenshots"
OUT_DIR="$ROOT/ios/appstore/screenshots"

if [ -d "/Applications/Xcode.app/Contents/Developer" ] && [ -z "${DEVELOPER_DIR:-}" ]; then
  export DEVELOPER_DIR="/Applications/Xcode.app/Contents/Developer"
fi

# Pick the first available 6.9-inch Pro Max simulator unless overridden.
SIM_ID="${SIM_ID:-$(xcrun simctl list devices available -j | jq -r '
  [.devices[] | .[] | select(.isAvailable == true and (.name | test("Pro Max")))]
  | first | .udid // empty
')}"

if [ -z "$SIM_ID" ]; then
  echo "error: no available iPhone Pro Max Simulator found (set SIM_ID explicitly)" >&2
  exit 1
fi

WORK="$(mktemp -d)"
cleanup() {
  xcrun simctl shutdown "$SIM_ID" >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

echo "Building Clipsync for Simulator ($SIM_ID)..."
xcodebuild \
  -project "$ROOT/ios/Clipsync.xcodeproj" \
  -scheme Clipsync \
  -configuration Debug \
  -destination "id=$SIM_ID" \
  -derivedDataPath "$WORK/dd" \
  ARCHS=arm64 ONLY_ACTIVE_ARCH=YES \
  build >/dev/null

echo "Capturing raw iOS screenshots..."
uv run --with cryptography python3 \
  "$SCRIPT_DIR/capture.py" \
  "$SIM_ID" \
  "$WORK/dd/Build/Products/Debug-iphonesimulator/Clipsync.app" \
  "$WORK"

echo "Rendering SF Symbols..."
swift "$SCRIPT_DIR/render_symbols.swift" "$WORK/symbols"

echo "Composing App Store screenshots into $OUT_DIR..."
uv run --with pillow python3 "$SCRIPT_DIR/compose.py" "$WORK" "$WORK/symbols" "$OUT_DIR"

echo "Done:"
ls -lh "$OUT_DIR"/*.png
