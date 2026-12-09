# archivum

> 🇧🇷 [Versão em português](./docs/pt-BR/README.md)

<img src="internal/wui/frontend/img/icon-256.png" alt="archivum emblem" width="96" align="right">

**The WoW Addon & Config Manager.** Like the Titan archive under Ulduar,
archivum keeps your game's knowledge safe. That knowledge is the `WTF`
folder: settings, keybinds, macros, and the saved data of every addon.
archivum backs it up, puts it back when something breaks, brings it to
your other PCs and helps you keep the addons that go with it.

- **Backups you can trust.** One click (or one command) makes a plain
  `.tar.gz` snapshot of WTF; with the tray app, closing the game makes one
  too. Restore everything, one character or one addon, always with a
  preview first and a safety backup you can undo.
- **The same setup on every PC.** Sync through archivum-cloudsync (our own
  end-to-end encrypted server, which you can host yourself) or any synced
  folder (Syncthing, a cloud drive app, a NAS). The tray app syncs in the
  background and never restores anything on its own.
- **Addons.** See what a backup expects and what is missing or outdated
  here, install from a zip or a CurseForge link (also the site's
  **Install** button), see and install updates from CurseForge, queue
  installs while you play, uninstall to a trash.
- **Game first.** While the game runs, archivum doesn't touch WTF or
  AddOns and does no background work; queued work runs after you quit.
- Every WoW flavor (Retail, Classic, Classic Era, WoW Forever, PTR/Beta).
  Linux (WoW under Wine/Proton) and Windows. English and Brazilian
  Portuguese, five color themes.

Status: **0.7.0-beta**. See the [changelog](CHANGELOG.md) and the
[roadmap](docs/roadmap.md).

![archivum window](docs/img/gui-games.png)

## Install

**Linux** (x86-64):

```sh
curl -fsSL https://releases.archivum.occuria.com.br/updates/v1/archivum/latest/archivum-install.sh | bash
```

**Windows** 10/11 (PowerShell):

```powershell
irm https://releases.archivum.occuria.com.br/updates/v1/archivum/latest/archivum-install.ps1 | iex
```

Both install for your user only, without admin rights, from archivum's
public update server: no account, no token, every file checked against
its SHA-256. The tray app tells you when a new version is out, and
**Settings > General** installs it. Details, updates, uninstalling and
manual downloads: [docs/installation.md](docs/installation.md).

## Build from source

You need Go, gcc, pkg-config and the GTK 3 + WebKitGTK 4.1 development
files. On Debian/Ubuntu:

```sh
sudo apt install golang gcc pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
git clone https://github.com/ItemRaro/archivum.git
cd archivum
./run.sh                # builds dist/archivum when the code changed, then opens it
./build.sh --windows    # dist/archivum.exe (pure Go cross build)
./install.sh install --local dist/archivum   # optional: install your build
```

Other systems and a Docker image with everything:
[docs/installation.md](docs/installation.md#build-from-source).

## Using archivum

### The window (GUI)

Run `archivum` (or open it from the app menu / Start menu). On **Games >
Add game**, click **Find** (or browse to your `Wow.exe`) and **Add**; then
use **Back up now** on the game's card. **Addons** compares your addons
with the last backup and installs new ones; **Settings** holds the backup
options, the Cloudsync sign-in, this PC's name and the theme. The flag in
the corner switches between English and Português. Closing the window
keeps archivum in the tray.

Every page and button: [docs/gui.md](docs/gui.md).

### The command line (CLI)

The same program, with a subcommand, works in a terminal and in scripts:

```sh
archivum add ".../World of Warcraft/_retail_/Wow.exe"   # register a game once
archivum backup --note "before the UI update"
archivum list                                           # numbered, newest first
archivum restore latest --dry-run                       # what would change
archivum restore 2 --char Lylleen-Cappin                # one character from backup #2
archivum restore undo                                   # back to before the last restore
archivum addons --compare latest                        # what the backup's addons need here
archivum sync                                           # push or pull, whichever side changed
```

Every command and flag: [docs/cli.md](docs/cli.md) (or `archivum help`).

## Built with

- **[Go](https://go.dev)**, standard library first. The only other direct
  dependencies are [Wails v3](https://wails.io) and `golang.org/x/crypto`
  (Argon2 for the Cloudsync end-to-end keys).
- **The window**: Wails v3 on the system's web view (WebKitGTK 4.1 + GTK 3
  on Linux, WebView2 on Windows), with the system tray, single instance
  and start-with-the-system from Wails. The page is plain HTML, CSS and
  JavaScript embedded in the binary: no JavaScript framework, no npm.
- **Sync**: [archivum-cloudsync](https://github.com/ItemRaro/archivum-cloudsync),
  our own Go server (end-to-end encrypted; it only stores ciphertext).
- **Updates**: our own update server (selfupdate), which mirrors checked
  releases to https://releases.archivum.occuria.com.br.
- **Installers**: Bash (`install.sh`, with a systemd user timer for
  automatic updates) and PowerShell (`install.ps1`, for Windows PowerShell
  5.1 and PowerShell 7).
- **Checks**: `go test -race`, `go vet`, golangci-lint, ShellCheck,
  PSScriptAnalyzer, installer tests against a fake update server, and
  real-window runs under Xvfb, in GitLab CI. Details:
  [docs/development.md](docs/development.md).

## Documentation

- [Installation](docs/installation.md): install, update, uninstall, build,
  where files live
- [The window](docs/gui.md): every page and button
- [Command line](docs/cli.md): every command and flag
- [Games and flavors](docs/games-and-flavors.md): how the exe is detected
- [Backups](docs/backups.md): file format, naming, what's inside, retention
- [Restoring](docs/restore.md): scopes, safety rules, a friend's settings
- [Sync](docs/sync.md): between PCs, how it decides, what travels
- [Roadmap](docs/roadmap.md), [Development](docs/development.md),
  [Changelog](CHANGELOG.md)

## License

archivum is free for any **noncommercial** use: play with it, share it,
change it, study it, use it in your guild, school or nonprofit. Selling it
or using it to make money is not allowed. The terms are the
[PolyForm Noncommercial License 1.0.0](LICENSE.md); keep the
`Required Notice` line when you share copies.

The window embeds the Cinzel font (Copyright 2020 The Cinzel Project
Authors), licensed under the SIL Open Font License 1.1:
[internal/wui/frontend/fonts/Cinzel-OFL.txt](internal/wui/frontend/fonts/Cinzel-OFL.txt).
