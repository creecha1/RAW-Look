#!/bin/sh
# Baut "ARW Sichter.app" (Apple Silicon + Intel). Aufruf: ./build.sh
# Unter Linux wird rcodesign gebraucht (RCODESIGN=/pfad/rcodesign).
set -e
cd "$(dirname "$0")"
rm -rf build && mkdir -p "build/ARW Sichter.app/Contents/MacOS" "build/ARW Sichter.app/Contents/Resources"
app="build/ARW Sichter.app"
for a in arm64 amd64; do CGO_ENABLED=0 GOOS=darwin GOARCH=$a go build -trimpath -ldflags "-s -w" -o build/$a . ; done
bin="$app/Contents/MacOS/arw-sichter"
cp Info.plist "$app/Contents/Info.plist"
cp icon.icns "$app/Contents/Resources/icon.icns"
if command -v lipo >/dev/null && command -v codesign >/dev/null; then
  lipo -create -output "$bin" build/arm64 build/amd64
  codesign --force --sign - "$app"
else
  "${RCODESIGN:-rcodesign}" macho-universal-create -o "$bin" build/arm64 build/amd64
  chmod +x "$bin"
  "${RCODESIGN:-rcodesign}" sign "$app"
fi
rm build/arm64 build/amd64
(cd build && zip -qry ARW-Sichter.zip "ARW Sichter.app")
