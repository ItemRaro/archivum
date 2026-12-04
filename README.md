# archivum

> 🇧🇷 [Versão em português](./docs/pt-BR/README.md)

**The WoW Addon & Config Manager.** Like the Titan archive under Ulduar, archivum
keeps your game's knowledge safe. That knowledge is the `WTF` folder: settings,
keybinds, macros, and the saved data of every addon. archivum backs it up in
one command and puts it back when something breaks, or when you move to
another PC.

- One program: a desktop window for everyday use, plus the full command
  line for scripts. Linux (WoW under Wine/Proton) is the main target; there
  is a Windows build too. English and Brazilian Portuguese.
- Works with every WoW flavor (Retail, Classic, Classic Era, WoW Forever,
  PTR/Beta). You point it at the game's `.exe` and it works out the rest.
- Backups are plain `.tar.gz` files, so any archive tool can open them.
- Every restore takes a safety backup first, and `archivum restore undo`
  goes back.

Status: **0.5.2**, local backup and restore from a desktop window or the
command line, and sync between machines through a synced folder
(Syncthing, a cloud drive app, a NAS share). Our own sync server and addon
install/update through CurseForge are next (see the [roadmap](docs/roadmap.md)).

## Install

### Download a release

Grab the binary for your system from the
[releases page](https://shiva.ddns.net/aerona-bot/archivum/-/releases):

| System | File |
| --- | --- |
| Linux x86-64 | `archivum-linux-amd64` |
| Windows x86-64 | `archivum-windows-amd64.exe` |

```sh
install -Dm755 archivum-linux-amd64 ~/.local/bin/archivum
archivum          # opens the window
```

`~/.local/bin` must be on your `PATH`. On Linux the window needs GTK 3
and WebKitGTK 4.1 (`./install.sh` checks and offers to install them); on
Windows it uses WebView2, which Windows 10/11 already has. Every release also
ships a `SHA256SUMS` file. See [docs/installation.md](docs/installation.md)
for how to check the download against it.

### Build from source

You need Go, gcc, pkg-config and the GTK 3 + WebKitGTK 4.1 development
files (the window uses [Wails](https://wails.io) and the system's web
view). On Debian/Ubuntu:

```sh
sudo apt install golang gcc pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
git clone https://shiva.ddns.net/aerona-bot/archivum.git
cd archivum
./build.sh                       # -> dist/archivum (./build.sh --windows -> dist/archivum.exe)
./install.sh install --local dist/archivum
```

Other systems, the Windows cross-build and a Docker image with everything:
[docs/installation.md](docs/installation.md#build-from-source).

## Use

The easiest way: run `archivum` and use the window. Under **Games > Add
game**, click **Find** (or browse to your `Wow.exe`) and **Add**; then open
the game's card with **Details** and click **Back up now**. Restoring shows
what will change before doing anything. The flag button in the corner
switches between English and Português. See [docs/gui.md](docs/gui.md).

![archivum window](docs/img/gui-games.png)

Everything also works from a terminal:

**1. Register the game once**, by pointing at the game's exe inside your Wine
prefix:

```sh
archivum add "/srv/games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Wow.exe"
```

```
Registered "forever"
  flavor:  forever (product wowf, build 1.60.1.71139)
  WTF:     .../_forever_/WTF
  AddOns:  .../_forever_/Interface/AddOns
  backups: ~/.local/share/archivum/backups/forever
```

**2. Back up**, any time. Before patch day, before trying a new UI, or just
regularly:

```sh
archivum backup --note "before EllesmereUI update"
```

**3. List your backups:**

```sh
archivum list
```

```
#  DATE (local)         KIND             BUILD         SIZE    NOTE
1  2026-11-26 14:30:12  manual           1.60.1.71139  1.2 MB  before EllesmereUI update
2  2026-11-20 21:02:40  manual           1.60.1.70980  1.2 MB
```

**4. Restore.** Quit the game first.

```sh
archivum restore latest                      # everything
archivum restore 2 --char Lylleen-Cappin     # one character from backup #2
archivum restore latest --addon Auctionator  # one addon's saved data
archivum restore undo                        # back to the state before the last restore
```

Add `--dry-run` to see what a restore would change without touching anything.

### The web UI (deprecated)

`archivum ui` still opens the browser page from 0.3.0, but the window
replaces it and it will be removed in a later release. See
[docs/ui.md](docs/ui.md).

### Same settings on every PC: `archivum sync`

Point every PC at the same synced folder once, then run `archivum sync`
after playing and before playing on another PC:

```sh
archivum remote set folder ~/Sync/archivum
archivum sync
```

It pushes when only this PC changed, pulls and restores (with the plan,
a confirmation and a safety backup, keeping this PC's graphics settings)
when only the other side changed, and stops and asks when both did. See
[docs/sync.md](docs/sync.md).

## Commands

| Command | What it does |
| --- | --- |
| `archivum` / `archivum gui` | Open the desktop window |
| `archivum add <exe>` | Register a game (`--battletag`, `--name`, `--flavor`) |
| `archivum games` / `forget <name>` | List registered games / unregister one |
| `archivum backup` | Snapshot WTF (`--note`, `--force`) |
| `archivum list` / `show <ref>` | List backups / show one in detail |
| `archivum restore <ref>` | Restore (`--char`, `--addon`, `--no-conf`, `--dry-run`, `--yes`) |
| `archivum prune` | Delete old backups (`--keep`, `--keep-auto`, `--dry-run`) |
| `archivum status` | Paths, whether the game is running, last backup, missing or outdated addons |
| `archivum addons` | Installed addons with version and CurseForge ID |
| `archivum config` | Show or change the backup folder, retention and window language |
| `archivum ui` | Deprecated local web UI (`--port`, `--no-browser`) |
| `archivum remote` | Show or set the sync remote (`set folder <path>`, `off`) |
| `archivum push` / `pull` | Upload a backup / download one (never restores) |
| `archivum sync` | Push or pull, whichever side changed (`--keep local\|remote`, `--yes`) |

`<ref>` can be `latest`, `undo`, a number from `archivum list` (1 = newest),
or a file name or path. With more than one game registered, choose one with
`-g <name>`.

## Documentation

- [Installation](docs/installation.md): downloads, checksums, building,
  config locations, uninstalling
- [Usage](docs/usage.md): every command and flag
- [Desktop window](docs/gui.md): the pages, language, what each button runs
- [Web UI](docs/ui.md) (deprecated): `archivum ui`, its pages and how it is secured
- [Games and flavors](docs/games-and-flavors.md): how the exe is detected,
  supported flavors
- [Backups](docs/backups.md): file format, naming, what's inside, retention
- [Restoring](docs/restore.md): scopes, safety rules, moving to another PC
- [Sync](docs/sync.md): sync between machines, how it decides, what travels
- [Roadmap](docs/roadmap.md): cloud sync and CurseForge plans
- [Development](docs/development.md): code layout, tests, CI, releases
- [Changelog](CHANGELOG.md)

## License

Not decided yet. Until then, all rights reserved.

The window embeds the Cinzel font (Copyright 2020 The Cinzel Project
Authors), licensed under the SIL Open Font License 1.1:
[internal/wui/frontend/fonts/Cinzel-OFL.txt](internal/wui/frontend/fonts/Cinzel-OFL.txt).
