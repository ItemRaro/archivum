#!/usr/bin/env bash
# build.sh - build archivum (Wails window + CLI) from this checkout.
#
#   ./build.sh            Linux binary for this PC   -> dist/archivum
#   ./build.sh --windows  Windows binary (no cgo, cross build from Linux)
#                                                     -> dist/archivum.exe
#   ./build.sh --fyne     old Fyne window (0.5.x)    -> dist/archivum-fyne
#
# Needs Go (go.mod's version; GOTOOLCHAIN=auto downloads it if yours is
# older). ARCHIVUM_VERSION=<x.y.z> stamps a release version (CI tags);
# otherwise the binary says VERSION-dev+<commit>. Linux also needs gcc,
# pkg-config, GTK 3 and WebKitGTK 4.1:
#   Arch/CachyOS:  sudo pacman -S --needed go gcc pkgconf gtk3 webkit2gtk-4.1
#   Debian/Ubuntu: sudo apt install golang gcc pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
set -euo pipefail
cd "$(dirname "$0")"

target=linux
case "${1:-}" in
  "") ;;
  --windows) target=windows ;;
  --fyne) target=fyne ;;
  -h|--help) sed -n '2,14p' "$0"; exit 0 ;;
  *) echo "unknown option: $1 (try --help)" >&2; exit 2 ;;
esac

command -v go >/dev/null || { echo "Go not found. Install it first (see ./build.sh --help)." >&2; exit 1; }

version="${ARCHIVUM_VERSION:-$(cat VERSION)-dev+$(git rev-parse --short HEAD 2>/dev/null || echo local)}"
ldflags="-s -w -X main.version=$version"
mkdir -p dist

case "$target" in
  linux)
    if ! pkg-config --exists gtk+-3.0 webkit2gtk-4.1 2>/dev/null; then
      echo "Missing GTK 3 / WebKitGTK 4.1 development files (or pkg-config)." >&2
      echo "  Arch/CachyOS:  sudo pacman -S --needed gcc pkgconf gtk3 webkit2gtk-4.1" >&2
      echo "  Debian/Ubuntu: sudo apt install gcc pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev" >&2
      exit 1
    fi
    out=dist/archivum
    CGO_ENABLED=1 go build -trimpath -tags wails,gtk3,production -ldflags "$ldflags" -o "$out" ./cmd/archivum
    ;;
  windows)
    out=dist/archivum.exe
    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -tags wails,production \
      -ldflags "$ldflags -H windowsgui" -o "$out" ./cmd/archivum
    ;;
  fyne)
    out=dist/archivum-fyne
    CGO_ENABLED=1 go build -trimpath -ldflags "$ldflags" -o "$out" ./cmd/archivum
    ;;
esac
echo "built $out ($version)"
