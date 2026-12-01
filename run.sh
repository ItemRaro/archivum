#!/usr/bin/env bash
# run.sh - build (when the code changed) and run archivum from this checkout.
#
#   ./run.sh               opens the window
#   ./run.sh status        any CLI subcommand works too
#   ./run.sh --tray        starts in the system tray
#
# After `git pull` it rebuilds by itself. Build needs: see ./build.sh --help.
set -euo pipefail
cd "$(dirname "$0")"

bin=dist/archivum
stamp=dist/.built-from
head="$(git rev-parse HEAD 2>/dev/null || echo local)$(git status --porcelain 2>/dev/null | sha256sum | cut -c1-12)"
if [ ! -x "$bin" ] || [ "$(cat "$stamp" 2>/dev/null)" != "$head" ]; then
  ./build.sh
  echo "$head" > "$stamp"
fi
exec "$bin" "$@"
