# Installation

> 🇧🇷 [Versão em português](pt-BR/installation.md)

## Download a release

Each release on the
[releases page](https://shiva.ddns.net/aerona-bot/archivum/-/releases) has:

| File | For |
| --- | --- |
| `archivum-linux-amd64` | Linux on x86-64 (most desktops and laptops) |
| `archivum-linux-arm64` | Linux on ARM64 |
| `archivum-windows-amd64.exe` | Windows 10/11 on x86-64 |
| `SHA256SUMS` | Checksums of the files above |

The binaries are static. They don't depend on glibc or any other library, so
they run on any distribution.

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
there. Phase 1 can't detect a running game on Windows: the restore warns you
about this and asks you to make sure the game is closed.

## Build from source

Requirements: Go 1.22 or newer, and git. No C compiler is needed.

```sh
git clone https://shiva.ddns.net/aerona-bot/archivum.git
cd archivum
go build -trimpath -ldflags "-s -w -X main.version=$(cat VERSION)" -o archivum ./cmd/archivum
./archivum version
```

`-X main.version=...` only sets what `archivum version` prints. Without it the
binary reports `dev`.

Cross-compiling works from any machine:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o archivum.exe ./cmd/archivum
GOOS=linux   GOARCH=arm64 CGO_ENABLED=0 go build -o archivum-arm64 ./cmd/archivum
```

## Where archivum keeps things

| What | Linux | Windows |
| --- | --- | --- |
| Config file | `~/.config/archivum/config.json` | `%AppData%\archivum\config.json` |
| Backups | `~/.local/share/archivum/backups/<flavor>/` | `%LocalAppData%\archivum\backups\<flavor>\` |
| Addon list | `<game>/_<flavor>_/WTF/archivum/addons.json` | same |

- `XDG_CONFIG_HOME` and `XDG_DATA_HOME` are honored on Linux.
- `ARCHIVUM_CONFIG=/path/to/config.json` points archivum at a different
  config file. This is handy for testing.
- Move the backups anywhere, for example to a bigger disk:
  `archivum config backup-dir /mnt/data/wow-backups`.

The config file is plain JSON that archivum writes itself. You normally
don't need to edit it.

## Updating

Download the new binary and replace the old one. The config and backups are
kept. Every backup records its format version, and newer archivum versions
keep reading older formats.

## Uninstalling

```sh
rm ~/.local/bin/archivum
rm -r ~/.config/archivum                  # config
rm -r ~/.local/share/archivum             # backups: only if you don't need them!
rm -r "<game>/_<flavor>_/WTF/archivum"    # addon list inside WTF (harmless if left)
```
