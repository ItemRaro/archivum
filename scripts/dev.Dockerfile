# Development/CI image for archivum: Go + gcc, GTK 3 + WebKitGTK 4.1 for the
# Wails window, Xvfb/xdotool for headless window runs, D-Bus for the tray
# and single-instance tests, and golangci-lint.
#
#   docker build -f scripts/dev.Dockerfile -t archivum-dev .
#   docker run --rm -v "$PWD":/src -w /src archivum-dev go test -race ./...
FROM golangci/golangci-lint:latest-alpine AS lint

FROM golang:1.27.1-bookworm
RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      gcc libc6-dev pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev \
      xvfb xauth xdotool x11-apps \
      dbus-x11 \
 && rm -rf /var/lib/apt/lists/*
COPY --from=lint /usr/bin/golangci-lint /usr/local/bin/golangci-lint
