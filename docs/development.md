# Development

> 🇧🇷 [Versão em português](pt-BR/development.md)

## Layout

```
cmd/archivum/          CLI: argument parsing and output only; no args = the window
cmd/archivum/gui_wails.go starts the Wails window (build tag `wails`; the released window since 0.6.0-beta)
cmd/archivum/gui_fyne.go  starts the old Fyne window (build without the `wails` tag; 0.5.x, not released)
cmd/archivum/ui.go     `archivum ui` (deprecated): net/http + html/template
cmd/archivum/ui/       embedded page templates and CSS (no JavaScript)
internal/gui/          the old desktop window (Fyne): pages, dialogs, drawn flags
internal/wui/          the window (Wails): Go methods bound to the page
internal/wui/frontend/ its page: plain HTML + CSS + JavaScript, embedded, no npm
internal/peicon/       the game exe's own icon (PE resources) for the game cards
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

- **Standard library only, plus [Wails](https://wails.io) for the window (and [Fyne](https://fyne.io) for the old one).**
  No other third-party modules. On Linux the window needs cgo, GTK 3 and
  WebKitGTK 4.1 (see [installation](installation.md#build-from-source)).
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
(`cmd/archivum/gui_fyne_test.go`): it taps the real buttons and checks backup,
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

## Wails window

The window moved from Fyne to [Wails](https://wails.io) (the system web
view: WebKitGTK on Linux, WebView2 on Windows), because a web page can look
modern and adapt to the window size. It is the released window since
0.6.0-beta; the old Fyne window is still in the code (build without the
`wails` tag, `./build.sh --fyne`) but no longer released. The CLI is the
same.

- The page is plain HTML, CSS and JavaScript in `internal/wui/frontend/`,
  embedded with `go:embed`. No JavaScript framework, no npm, no bundler, no
  Wails CLI needed. It uses Wails **v3** (v3 has a system tray, start with
  the system and single instance built in). `wui.App` is a Wails service;
  the page loads the runtime Wails serves at `/wails/runtime.js` and calls
  the Go methods by name (`window.wails.Call.ByName(...)`, wrapped by
  `api()` in `app.js`), so no generated bindings either. Texts come from
  `internal/i18n` (the page gets both catalogs at start). User data is only
  put into the page as text, never as HTML, and the page has a
  `default-src 'self'` CSP.
- Build. On Linux the `gtk3` tag selects GTK 3 + WebKitGTK 4.1 (`libgtk-3-dev
  libwebkit2gtk-4.1-dev pkg-config`): Wails v3's default GTK 4 port needs
  GTK 4.10+ (`GtkFileDialog`), which Debian 12 and Ubuntu 22.04 don't have,
  so GTK 3 runs on more systems. The Windows build needs no cgo; Windows
  10/11 already ship WebView2:

  ```sh
  go build -tags wails,gtk3,production -o archivum ./cmd/archivum
  CGO_ENABLED=0 GOOS=windows go build -tags wails,production \
    -ldflags -H=windowsgui -o archivum.exe ./cmd/archivum
  ```

- `cmd/archivum/wui_test.go` drives the bound methods without a web view
  (backup, running-game block, restore preview and restore, delete, addon
  comparison, settings, sizes, language, detect, forget, link allowlist).
- Real window under Xvfb (the dev image has WebKitGTK):

  ```sh
  scripts/dev.sh go build -tags wails,gtk3,production -o .build/archivum-wails ./cmd/archivum
  docker run --rm -u "$(id -u):$(id -g)" -e HOME=/tmp -e BIN=.build/archivum-wails -e WAIT=8 \
    -e WEBKIT_DISABLE_COMPOSITING_MODE=1 -e WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1 \
    -v "$PWD":/src -w /src archivum-dev scripts/gui-smoke.sh .build/wails 995,200
  ```

  The sandbox variable is for the throwaway test container only.
- System tray: the Wails window puts an archivum icon in the tray (menu
  "Show archivum" | "Quit"; a click shows the window). Closing the window
  only hides it; Quit really exits. A second launch does not start another
  copy, it shows the running window. `archivum --tray` starts hidden in the
  tray (for "start with the system"). On Linux the tray is a
  StatusNotifierItem over D-Bus: KDE, Xfce and Cinnamon show it, GNOME needs
  the AppIndicator extension. The tray and window icons are
  made from `img/logo.png` (the archivum emblem, square, transparent,
  512 px): after replacing it run `scripts/render-icons.sh` (python3 +
  Pillow) and commit `icon-64.png` (tray), `icon-256.png` (window) and
  `logo.svg` (menu entry icon shipped by the installer, wraps the PNG).
  `img/cloudsync.png` is the Cloudsync logo. The tray menu follows
  the language switch. Without a D-Bus session bus (no
  `$DBUS_SESSION_BUS_ADDRESS` and no `$XDG_RUNTIME_DIR/bus`) archivum runs
  as a plain window: no tray, no single-instance check, closing the window
  quits, and it says so on stderr. With a bus but no tray host (GNOME
  without the extension) the window still hides on close; launching
  archivum again brings it back. Wails errors go to stderr too.
- Start with the system: Settings > General has the opt-in checkbox (off by
  default). It uses Wails' autostart: on Linux
  `~/.config/autostart/archivum.desktop` (`$XDG_CONFIG_HOME` respected), on
  Windows the `archivum` value under `HKCU\...\CurrentVersion\Run`; both run
  `archivum --tray`. The OS entry is the only state (nothing in
  `archivum.json`), so the checkbox always shows what will really happen.

## Build and run from a clone

```sh
git clone https://shiva.ddns.net/aerona-bot/archivum.git && cd archivum
git checkout dev
./run.sh              # builds when the code changed, then opens the window
./run.sh status       # any subcommand; ./run.sh --tray starts in the tray
./build.sh --windows  # dist/archivum.exe (pure Go cross build, no cgo)
```

`./build.sh` builds the Wails window for this PC into `dist/archivum`
(`--fyne` = the old 0.5.x window). It needs Go, gcc, pkg-config, GTK 3 and
WebKitGTK 4.1 (Arch/CachyOS: `sudo pacman -S --needed go gcc pkgconf gtk3
webkit2gtk-4.1`) and says what is missing. CI builds with the same script.

## Branches

- `dev`: day-to-day work. Its pipeline is the fast one: checks, tests and
  the Wails builds (job artifacts, no release).
- `main`: only merges from `dev`, once a version is tested; full pipeline.
  Releases are cut by tagging `main`.

## CI

`.gitlab-ci.yml` runs on merge requests, on `main`, on `dev` and on version
tags. A newer push cancels the older running pipeline:

| Stage | Jobs |
| --- | --- |
| check | `fmt` (gofmt), `vet`, `lint` (golangci-lint) |
| test | `go test -race` with coverage |
| build | `build:wails-linux` and `build:wails-windows` with `./build.sh` (everywhere; on tags they are the release binaries `archivum-linux-amd64` and `archivum-windows-amd64.exe`, stamped with the tag's version); the old Fyne window `build:linux` and `build:windows` (MinGW) on `main` and MRs into `main` only, never released |
| release | tags `vX.Y.Z` and pre-release tags `vX.Y.Z-beta[.N]` (also `-alpha`, `-rc`): write `SHA256SUMS`, upload the binaries to the package registry, create the GitLab release |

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

A pre-release works the same with the suffix in `VERSION`, the changelog
heading and the tag (`0.6.0-beta`, `## [0.6.0-beta] - ...`, `v0.6.0-beta`;
then `-beta.2`, ...). Semantic Versioning order: `0.6.0-beta` <
`0.6.0-beta.2` < `0.6.0-rc` < `0.6.0`; `internal/appupdate` and
`install.sh` compare versions that way, so beta users move on to the final
release. Only `alpha`, `beta` and `rc` are accepted.

Versioning follows [Semantic Versioning](https://semver.org/). The backup
format has its own number (`"format"` in `archivum.json`). Bumping it requires
keeping a reader for every older format.

## Documentation

English is the primary language. Every document has a Portuguese (pt-BR)
twin under `docs/pt-BR/` with the same file name. Change both in the same
commit.
