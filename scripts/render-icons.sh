#!/usr/bin/env bash
# render-icons.sh - rebuild the raster app icons from the vector logo.
#
#   scripts/render-icons.sh [chromium-binary]
#
# internal/wui/frontend/img/logo.svg (the grimoire with the archivum "A"
# in the gold ring, hand-made vector art) is the source of truth;
# icon-64.png (tray) and icon-256.png (window, task bar) are rendered from
# it with a headless Chromium (transparent background). Run it after
# changing logo.svg, then commit the PNGs. Needs Chromium/Chrome or its
# headless shell.
set -euo pipefail
cd "$(dirname "$0")/../internal/wui/frontend/img"

chrome=${1:-}
if [[ -z $chrome ]]; then
  for c in chromium chromium-browser google-chrome chrome-headless-shell headless_shell; do
    if command -v "$c" >/dev/null; then chrome=$c; break; fi
  done
fi
[[ -n $chrome ]] || { echo "Chromium not found: pass its path as the first argument" >&2; exit 1; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for s in 64 256; do
  printf '<html><body style="margin:0;background:transparent"><img src="file://%s/logo.svg" width="%s" height="%s"></body></html>' \
    "$PWD" "$s" "$s" > "$tmp/i$s.html"
  "$chrome" --headless --no-sandbox --disable-gpu --hide-scrollbars --default-background-color=00000000 \
    --user-data-dir="$tmp/profile" --window-size="$s,$s" --screenshot="$PWD/icon-$s.png" "file://$tmp/i$s.html" 2>/dev/null
  echo "icon-$s.png"
done
