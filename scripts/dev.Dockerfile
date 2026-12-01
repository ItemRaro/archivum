# Development/CI image for archivum: Go + the C toolchain and headers Fyne
# needs (OpenGL, X11), the MinGW cross compiler for the Windows build, Xvfb
# for headless runs, and golangci-lint.
#
#   docker build -f scripts/dev.Dockerfile -t archivum-dev .
#   docker run --rm -v "$PWD":/src -w /src archivum-dev go test -race ./...
FROM golangci/golangci-lint:latest-alpine AS lint

FROM golang:1.27.1-bookworm
RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      gcc libc6-dev libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev wayland-protocols \
      gcc-mingw-w64-x86-64 xvfb xauth xdotool x11-apps \
      pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev \
      dbus-x11 \
 && rm -rf /var/lib/apt/lists/*
COPY --from=lint /usr/bin/golangci-lint /usr/local/bin/golangci-lint
