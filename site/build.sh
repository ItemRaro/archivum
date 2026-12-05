#!/usr/bin/env bash
# Assembles the archivum website (archivum.occuria.com.br) into dist/site:
# the static files from site/ plus the app's own art (emblem, font, flags)
# and the documentation screenshots, so the site always matches the app.
#   site/build.sh [out-dir]
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
out="${1:-$root/dist/site}"
front="$root/internal/wui/frontend"

mkdir -p "$out/assets"
cp "$root/site/index.html" "$root/site/style.css" "$root/site/app.js" "$out/"
cp "$front/img/icon-64.png" "$front/img/icon-256.png" \
  "$front/img/flag-br.svg" "$front/img/flag-us.svg" \
  "$front/fonts/Cinzel.ttf" "$front/fonts/Cinzel-OFL.txt" "$out/assets/"
cp "$root"/docs/img/gui-*.png "$out/assets/"
echo "site ready: $out"
