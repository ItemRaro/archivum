# Installation

> 🇧🇷 [Versão em português](pt-BR/installation.md)

## Linux: install script

`install.sh` installs archivum for your user (no root): the program in
`~/.local/bin`, an app menu entry with the icon, and a daily check for new
releases that sends a desktop notification. With automatic updates on, the
check installs the new release by itself (checksum verified against
`SHA256SUMS`); otherwise you are notified once per new release.

```sh
git clone -b dev https://shiva.ddns.net/aerona-bot/archivum.git && cd archivum
./install.sh install                 # latest release
./install.sh install --auto-update   # ... and install new releases by themselves
./install.sh install --build         # build this clone (./build.sh) and install it
```

Releases come from archivum's public update server
(`https://sync.archivum.occuria.com.br/updates/v1/archivum`, no token; each
file's SHA-256 is checked, and files from any other host are refused). Set
`ARCHIVUM_UPDATES_URL` to use another server, or to an empty value to skip
it. When the update server can't be reached the script falls back to GitLab,
which needs a token with `read_api` while the repository is private:
`--token <token>` once (saved with mode 600 for the update checks) or
`ARCHIVUM_TOKEN`. The token is only ever sent to GitLab. The script also
checks GTK 3 / WebKitGTK 4.1 and offers to install them.

After installing, the script lives in `~/.local/share/archivum-installer/`:

```sh
~/.local/share/archivum-installer/install.sh status
~/.local/share/archivum-installer/install.sh update            # now
~/.local/share/archivum-installer/install.sh auto-update on    # or off
~/.local/share/archivum-installer/install.sh uninstall         # keeps settings and backups
~/.local/share/archivum-installer/install.sh uninstall --purge # asks, then deletes them too
```

Uninstall also removes the menu entry, the icon, the "Start with the system"
entry and the release check (`archivum-update.timer`). A running archivum
keeps the old version until you quit it from the tray and open it again.

## Download a release

Each release on the
[releases page](https://shiva.ddns.net/aerona-bot/archivum/-/releases) has:

| File | For |
| --- | --- |
| `archivum-linux-amd64` | Linux on x86-64 (most desktops and laptops) |
| `archivum-windows-amd64.exe` | Windows 10/11 on x86-64 |
| `archivum-install.sh` | the Linux install script of that version (used by the update server) |
| `archivum-logo.svg` | the app menu icon (used by the install script) |
| `SHA256SUMS` | Checksums of the files above |

The Linux binary uses the system's GTK 3 and WebKitGTK 4.1 (Debian/Ubuntu
`libgtk-3-0 libwebkit2gtk-4.1-0`, Arch `gtk3 webkit2gtk-4.1`; the install
script checks them). The Windows binary needs the WebView2 runtime, which
Windows 10/11 already has.

Versions ending in `-beta` (also `-beta.2`, `-rc`...) are pre-releases of
the version before the dash: `0.6.0-beta` comes before `0.6.0`. The install
script and the in-app update treat them as normal releases and move on to
the final version when it comes out.

### Check the download

Put the binary and `SHA256SUMS` in the same folder, then:

```sh
sha256sum --check --ignore-missing SHA256SUMS
```

It should print `archivum-linux-amd64: OK`.

### Put it on your PATH

```sh
install -Dm755 archivum-linux-amd64 ~/.local/bin/archivum
archivum version
```

Most distributions already include `~/.local/bin` in `PATH`. If yours doesn't:

- bash/zsh: add `export PATH="$HOME/.local/bin:$PATH"` to `~/.bashrc` or
  `~/.zshrc`.
- fish: run `fish_add_path ~/.local/bin` once.

On Windows, put `archivum-windows-amd64.exe` in any folder (rename it to
`archivum.exe` if you like) and add that folder to `PATH`, or run it from
there. archivum checks whether the game is running on Windows too (from
the process list, no extra permissions): backup, restore and addon changes
are refused while it runs. If the check itself fails, archivum warns you and
asks you to make sure the game is closed.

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
git clone https://shiva.ddns.net/aerona-bot/archivum.git
cd archivum
./build.sh            # -> dist/archivum
dist/archivum version
```

`./build.sh` stamps `VERSION-dev+<commit>` as the version (what
`archivum version` prints; source builds are never replaced by the in-app
update). `ARCHIVUM_VERSION=<x.y.z> ./build.sh` sets another one, as CI does
for releases.

The Windows binary is a pure Go cross build (no cgo, no MinGW); WebView2
comes with Windows 10/11:

```sh
./build.sh --windows  # -> dist/archivum.exe
```

`./build.sh --fyne` still builds the old 0.5.x Fyne window (needs the
OpenGL/X11/Wayland headers); it is no longer released.

Don't want to install the headers? `scripts/dev.Dockerfile` is an image
with all of them (see [development](development.md#tests)).

## Where archivum keeps things

| What | Linux | Windows |
| --- | --- | --- |
| Config file | `~/.config/archivum/config.json` | `%AppData%\archivum\config.json` |
| Backups | `~/.local/share/archivum/backups/<flavor>/` | `%LocalAppData%\archivum\backups\<flavor>\` |
| Addon list | `<game>/_<flavor>_/WTF/archivum/addons.json` | same |

- `XDG_CONFIG_HOME` and `XDG_DATA_HOME` are honored on Linux.
- `ARCHIVUM_CONFIG=/path/to/config.json` points archivum at a different
  config file. This is handy for testing.
- The main backup folder is fixed. To also keep a copy somewhere else (a
  Google Drive/Syncthing folder or a bigger disk):
  `archivum config copy-dir /mnt/data/wow-backups`.

The config file is plain JSON that archivum writes itself. You normally
don't need to edit it.

## Updating

With the install script: `install.sh update` (or automatic updates, above).
By hand: download the new binary and replace the old one. The config and backups are
kept. Every backup records its format version, and newer archivum versions
keep reading older formats.

## Uninstalling

With the install script: `install.sh uninstall [--purge]` (above). By hand:

```sh
rm ~/.local/bin/archivum
rm -r ~/.config/archivum                  # config
rm -r ~/.local/share/archivum             # backups: only if you don't need them!
rm -r "<game>/_<flavor>_/WTF/archivum"    # addon list inside WTF (harmless if left)
```
