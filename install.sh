#!/bin/sh
# Installiert die neueste Version von RAW-Look.
main() {
  set -e
  [ "$(uname)" = Darwin ] || { echo "RAW-Look läuft nur auf dem Mac."; exit 1; }
  dir=/Applications
  [ -w "$dir" ] || { dir="$HOME/Applications"; mkdir -p "$dir"; }
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  echo "Lade RAW-Look ..."
  curl -fL --progress-bar -o "$tmp/app.zip" https://github.com/creecha1/RAW-Look/releases/latest/download/RAW-Look.zip
  ditto -xk "$tmp/app.zip" "$tmp"
  codesign --verify --deep --strict "$tmp/RAW-Look.app"
  rm -rf "$dir/RAW-Look.app"
  mv "$tmp/RAW-Look.app" "$dir/"
  rm -rf "$dir/ARW Sichter.app" # früherer Name
  echo "Fertig: $dir/RAW-Look.app"
  open "$dir/RAW-Look.app"
}
main
