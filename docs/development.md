# Development

> 🇧🇷 [Versão em português](pt-BR/development.md)

## Layout

```
cmd/archivum/          CLI: argument parsing and output only; no args = the window
cmd/archivum/gui.go    starts the Fyne app with the in-process CLI as backend
cmd/archivum/ui.go     `archivum ui` (deprecated): net/http + html/template
cmd/archivum/ui/       embedded page templates and CSS (no JavaScript)
internal/gui/          the desktop window (Fyne): pages, dialogs, drawn flags
internal/i18n/         en + pt-BR string catalog of the window
internal/gameinstall/  exe → flavor detection, .build.info parser, finding installs
internal/config/       per-machine config (JSON)
internal/wtf/          WTF layout: accounts, characters, SavedVariables, content hash
internal/addons/       .toc parsing, addon scan
internal/archive/      .tar.gz writing/reading, safe extraction
internal/backup/       backup naming, create/list/resolve/restore/prune
internal/remote/       sync backends (synced folder), checksum records
internal/syncstate/    per-machine sync base (state.json)
internal/proc/         "is the game running" (Linux /proc, Wine-aware)
internal/testutil/     fake WoW installs for tests
docs/                  English docs; docs/pt-BR/ holds the Portuguese ones
```

Rules the code follows:

- **Standard library only, plus [Fyne](https://fyne.io) for the window.**
  No other third-party modules. Fyne needs cgo, so building needs a C
  compiler and the OpenGL/X11/Wayland headers (see
  [installation](installation.md#build-from-source)).
- **The window stays thin.** Every action runs the matching CLI command
  in-process and shows its output; new features go into the CLI first.
  Window texts live in `internal/i18n` only, in both languages.
- **Nothing in WTF is written in place.** Files go to a temp file and are
  renamed. Folders are staged and swapped.
- **Anything archivum writes into WTF must be idempotent.** Writing the same
  thing twice must give the same bytes. Otherwise "nothing changed" (and
  sync, later) breaks.
- **No hostname in anything that identifies a backup.** Backups must look
  the same from every machine.

## Tests

```sh
go test ./...                # all tests
go test -race ./...          # what CI runs (needs cgo)
go vet ./...
golangci-lint run ./...      # errcheck, staticcheck, unused (.golangci.yml)
```

Without the C headers installed, run everything in the dev image
(`scripts/dev.Dockerfile`: Go, gcc, the headers, MinGW, Xvfb, xdotool,
golangci-lint):

```sh
docker build -f scripts/dev.Dockerfile -t archivum-dev scripts
scripts/dev.sh go test -race ./...
scripts/dev.sh golangci-lint run ./...
scripts/dev.sh go build -o .build/archivum ./cmd/archivum
scripts/dev.sh scripts/gui-smoke.sh .build/smoke 930,145   # real window under Xvfb
```

`gui-smoke.sh` builds a fake install, starts the real window on a virtual
display, clicks the given `x,y` points with xdotool and saves an `xwd`
screenshot after each (convert with `ffmpeg -i 00.xwd 00.png`).

The window is tested headless with Fyne's test driver
(`cmd/archivum/gui_test.go`): it taps the real buttons and checks backup,
restore (preview, confirm, files back), delete, the running-game block, the
language switch and the settings page. `internal/i18n` fails if a key is
missing in a language, unused, or has different `%` verbs.

The tests build a realistic fake install in a temp folder
(`internal/testutil`), including `.build.info`, WTF with accounts, realms
and characters, and addons with plain, flavor-specific and BOM-prefixed
`.toc` files. They cover detection, naming, every restore scope, undo, the
running-game check against a fake `/proc`, path-traversal rejection, and an
end-to-end CLI run.

Before a release, also test against a copy of a real WTF. Never test
against the live one. A full restore must give a byte-identical folder:

```sh
cp -a "$WTF" /tmp/pristine
archivum backup && archivum restore latest --yes
diff -r /tmp/pristine "$WTF" && echo identical
```

## CI

`.gitlab-ci.yml` runs on merge requests, on `main` and on version tags:

| Stage | Jobs |
| --- | --- |
| check | `fmt` (gofmt), `vet`, `lint` (golangci-lint) |
| test | `go test -race` with coverage |
| build | `build:linux` (linux/amd64) and `build:windows` (MinGW, `-H windowsgui`) in parallel |
| release | tags only: write `SHA256SUMS`, upload the binaries to the package registry, create the GitLab release |

Every job that compiles installs gcc and the OpenGL/X11/Wayland headers
first (`apt-get` in the Go image, `apk` in the golangci-lint image).

## Releasing

1. Update `VERSION` (e.g. `0.2.0`).
2. Move the `[Unreleased]` entries in **both** `CHANGELOG.md` and
   `docs/pt-BR/CHANGELOG.md` into a new `## [0.2.0] - YYYY-MM-DD` section.
3. Commit, then tag and push:
   ```sh
   git tag v0.2.0 && git push origin main v0.2.0
   ```
4. The `release` job checks that the tag matches `VERSION`, uploads the
   binaries and creates the release. Its notes are this version's section
   from both changelogs.

Versioning follows [Semantic Versioning](https://semver.org/). The backup
format has its own number (`"format"` in `archivum.json`). Bumping it requires
keeping a reader for every older format.

## Documentation

English is the primary language. Every document has a Portuguese (pt-BR)
twin under `docs/pt-BR/` with the same file name. Change both in the same
commit.
