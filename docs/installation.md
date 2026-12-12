# Installation

> 🇧🇷 [Versão em português](pt-BR/installation.md)

archivum installs per user, without admin rights, from its public update
server. No account and no token are needed, and every download is checked
against the server's SHA-256 before it is used.

## Linux

```sh
curl -fsSL https://releases.archivum.occuria.com.br/updates/v1/archivum/latest/archivum-install.sh | bash
```

Needs an x86-64 PC, `curl` and `python3`. The window uses the system's
GTK 3 and WebKitGTK 4.1: the script checks them and offers to install them
(`pacman`, `apt`, `dnf` or `zypper`).

It installs, all under your home:

| What | Where |
| --- | --- |
| the program | `~/.local/bin/archivum` |
| app menu entry and icon | `~/.local/share/applications/archivum.desktop`, `~/.local/share/icons/hicolor/scalable/apps/archivum.svg` |
| the install script, for later | `~/.local/share/archivum-installer/install.sh` |
| daily update timer (only with automatic updates) | `~/.config/systemd/user/archivum-update.{service,timer}` |

Later, with the saved script:

```sh
~/.local/share/archivum-installer/install.sh status
~/.local/share/archivum-installer/install.sh update            # install the latest release now
~/.local/share/archivum-installer/install.sh auto-update on    # or off
~/.local/share/archivum-installer/install.sh uninstall         # keeps settings and backups
~/.local/share/archivum-installer/install.sh uninstall --purge # asks, then deletes them too
```

Uninstall also removes the menu entry, the icon, the "Start with the
system" entry and the update timer, and gives `curseforge://` links back to
the program that had them before.

From a clone of the repository, the same script installs your own build:
`./install.sh install --build` (runs `./build.sh` first) or
`./install.sh install --local dist/archivum`.

## Windows

In PowerShell:

```powershell
irm https://releases.archivum.occuria.com.br/updates/v1/archivum/latest/archivum-install.ps1 | iex
```

Needs Windows 10 or 11 (x86-64). The window uses WebView2, which Windows
already has. It installs, all under your user:

- the program in `%LOCALAPPDATA%\Programs\archivum\archivum.exe`;
- a Start menu entry **archivum**;
- that folder in your user `PATH`, so `archivum status` and the other
  commands work in a new terminal;
- an entry in **Settings > Apps** (its Uninstall button removes archivum).

Running the same line again updates archivum. Options go through a script
block:

```powershell
$url = "https://releases.archivum.occuria.com.br/updates/v1/archivum/latest/archivum-install.ps1"
& ([scriptblock]::Create((irm $url))) -Uninstall          # keeps settings and backups
& ([scriptblock]::Create((irm $url))) -Uninstall -Purge   # asks, then deletes them too
& ([scriptblock]::Create((irm $url))) -Status
```

Uninstall also removes the Start menu entry, the `PATH` entry, the Apps
entry, the "Start with Windows" entry and the `curseforge://` link handler.

archivum checks whether the game is running on Windows too (from the
process list, no extra permissions): backup, restore and addon changes are
refused while it runs. If the check itself fails, archivum warns you and
asks you to make sure the game is closed.

## Updates

- The tray app checks for a new version about once a day and shows one
  notification per new version. It never checks while the game runs.
- **Settings > General > archivum updates > Update to …** (or
  `archivum update install`) downloads it, checks size and SHA-256 and
  replaces the program. In the window archivum then warns that it will
  close and open again, and restarts itself on the new version; after
  `archivum update install`, quit archivum from the tray and open it again.
- Or run the installer again: `install.sh update` on Linux, the one-line
  install on Windows.
- Linux only: with `install.sh auto-update on`, a daily timer installs new
  versions by itself.

Versions ending in `-beta` (also `-beta.2`, `-rc`...) are pre-releases of
the version before the dash: `0.6.0-beta` comes before `0.6.0`. Updates
treat them as normal releases and move on to the final version when it
comes out. Builds from source (`-dev+<commit>`) are never replaced by an
update.

Your settings and backups are kept across updates. Every backup records its
format version, and newer archivum versions keep reading older formats.

## Download by hand

The update server lists the newest release, with every file's size and
SHA-256:

```sh
curl -fsSL https://releases.archivum.occuria.com.br/updates/v1/archivum/latest
```

| File | For |
| --- | --- |
| `archivum-linux-amd64` | Linux on x86-64 |
| `archivum-windows-amd64.exe` | Windows 10/11 on x86-64 |
| `archivum-install.sh` / `archivum-install.ps1` | the install scripts of that version |
| `archivum-logo.svg` | the app menu icon (used by `install.sh`) |

Each file is at `.../updates/v1/archivum/latest/<file>` (always the newest)
or `.../updates/v1/archivum/<version>/<file>`. Compare
`sha256sum <file>` (Windows: `Get-FileHash <file>`) with the `sha256` in
the list before running it.

## Build from source

Requirements: Go (the version in `go.mod`; with `GOTOOLCHAIN=auto` an older
Go downloads it), git, gcc, pkg-config and the GTK 3 + WebKitGTK 4.1
development files. The window is [Wails](https://wails.io) v3 on the
system's web view (cgo on Linux).

| System | Packages |
| --- | --- |
| Debian/Ubuntu | `golang gcc pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev` |
| Fedora | `golang gcc pkgconf gtk3-devel webkit2gtk4.1-devel` |
| Arch/CachyOS | `go gcc pkgconf gtk3 webkit2gtk-4.1` |

```sh
git clone https://github.com/ItemRaro/archivum.git
cd archivum
./build.sh            # -> dist/archivum
./run.sh              # builds when the code changed, then opens the window
```

`./build.sh` stamps `VERSION-dev+<commit>` as the version (what
`archivum version` prints). `ARCHIVUM_VERSION=<x.y.z> ./build.sh` sets
another one, as CI does for releases.

The Windows binary is a pure Go cross build (no cgo, no MinGW):

```sh
./build.sh --windows  # -> dist/archivum.exe
```

Don't want to install the headers? `scripts/dev.Dockerfile` is an image
with all of them (see [development](development.md#tests)).

## Where archivum keeps things

| What | Linux | Windows |
| --- | --- | --- |
| Config file | `~/.config/archivum/config.json` | `%AppData%\archivum\config.json` |
| Backups and other data | `~/.local/share/archivum/` | `%LocalAppData%\archivum\` |
| Addon list | `<game>/_<flavor>_/WTF/archivum/addons.json` | same |

- `XDG_CONFIG_HOME` and `XDG_DATA_HOME` are honored on Linux.
- `ARCHIVUM_CONFIG=/path/to/config.json` points archivum at a different
  config file. This is handy for testing.
- `ARCHIVUM_UPDATES_URL` points the installers and the in-app update at
  another update server.
- The main backup folder is fixed. To also keep a copy somewhere else (a
  Google Drive/Syncthing folder or a bigger disk):
  `archivum config copy-dir /mnt/data/wow-backups`.

The config file is plain JSON that archivum writes itself. You normally
don't need to edit it.

## Removing by hand

Without the install scripts:

```sh
rm ~/.local/bin/archivum
rm -r ~/.config/archivum                  # config
rm -r ~/.local/share/archivum             # backups: only if you don't need them!
rm -r "<game>/_<flavor>_/WTF/archivum"    # addon list inside WTF (harmless if left)
```
