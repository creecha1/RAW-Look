#!/bin/sh
# Installiert die neueste Version von ARW Sichter.
main() {
  set -e
  [ "$(uname)" = Darwin ] || { echo "ARW Sichter läuft nur auf dem Mac."; exit 1; }
  dir=/Applications
  [ -w "$dir" ] || { dir="$HOME/Applications"; mkdir -p "$dir"; }
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  echo "Lade ARW Sichter ..."
  curl -fL --progress-bar -o "$tmp/app.zip" https://github.com/creecha1/RAW-Look/releases/latest/download/ARW-Sichter.zip
  ditto -xk "$tmp/app.zip" "$tmp"
  codesign --verify --deep --strict "$tmp/ARW Sichter.app"
  rm -rf "$dir/ARW Sichter.app"
  mv "$tmp/ARW Sichter.app" "$dir/"
  echo "Fertig: $dir/ARW Sichter.app"
  open "$dir/ARW Sichter.app"
}
main
