#!/bin/sh
# Run a command inside the archivum-dev image (see scripts/dev.Dockerfile)
# with the repo at /src and Go caches kept in named volumes.
#   scripts/dev.sh go test -race ./...
#   scripts/dev.sh golangci-lint run ./...
set -eu
DOCKER="${DOCKER:-docker}"
exec $DOCKER run --rm -u "$(id -u):$(id -g)" -e HOME=/tmp \
  -e GOMODCACHE=/cache/mod -e GOCACHE=/cache/build -e GOLANGCI_LINT_CACHE=/cache/lint \
  -e GOFLAGS="${GOFLAGS:-}" \
  -v archivum-dev-cache:/cache -v "$PWD":/src -w /src archivum-dev "$@"
