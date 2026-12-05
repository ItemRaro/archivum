#!/usr/bin/env bash
# Assembles the archivum website (archivum.occuria.com.br) into dist/site:
# the static files from site/ plus the app's own art (emblem, font, flags)
# and the documentation screenshots, so the site always matches the app.
#   site/build.sh [out-dir]
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
out="${1:-$root/dist/site}"
front="$root/internal/wui/frontend"

mkdir -p "$out/assets" "$out/docs/en" "$out/docs/pt-BR"
cp "$root/site/index.html" "$root/site/docs.html" "$root/site/style.css" \
  "$root/site/i18n.js" "$root/site/app.js" "$root/site/docs.js" "$out/"
cp "$front/img/icon-64.png" "$front/img/icon-256.png" \
  "$front/img/flag-br.svg" "$front/img/flag-us.svg" \
  "$front/fonts/Cinzel.ttf" "$front/fonts/Cinzel-OFL.txt" "$out/assets/"
cp "$root"/docs/img/gui-*.png "$out/assets/"
# documentation (rendered in the browser by docs.js); README is the site itself
cp "$root"/docs/*.md "$root/CHANGELOG.md" "$out/docs/en/"
cp "$root"/docs/pt-BR/*.md "$out/docs/pt-BR/"
rm -f "$out/docs/pt-BR/README.md"
echo "site ready: $out"
