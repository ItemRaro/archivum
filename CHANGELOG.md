# Changelog

All notable changes to this project are documented in this file. The
Portuguese version, with the same changes, is in
[docs/pt-BR/CHANGELOG.md](docs/pt-BR/CHANGELOG.md).

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.12.0-beta] - 2026-12-31

### Added
- **Update without comparing with the previous backup**: the Update and
  Update all dialogs have a **Don't compare with the previous backup after
  updating** box (it remembers the last choice). An update often adds,
  renames or drops folders, so the addon differed from the backup made
  before it (Differences, the Addons badge, `status`, and Match backup
  offering to go back). With the box ticked the updated addon counts as
  matching the older backups; the backups themselves don't change. CLI:
  `archivum addons update --no-compare`, `config update-compare on|off`.
- **archivum's own notices**: a small window in the corner of the screen,
  in the window's theme (emblem, title, text, **Open** / **Close**, closes
  after 12 s, stays while the pointer is over it). **Open** shows archivum
  on the page the notice is about. On Wayland it is shown through XWayland;
  where it can't show, the system notification is used.
- **Settings > General > Notifications**: turn the daily notice of a new
  archivum version and of addon updates on or off (both on by default; the
  check that is off isn't made), **Use the system's notifications**, and
  **Show a sample notice**. CLI: `config notify-app|notify-addons on|off`,
  `config notify-style archivum|system`.

## [0.11.0-beta] - 2026-12-30

### Security

- Built with Go 1.27.5 (fixes the net/http, HTTP/2 and crypto/x509 vulnerabilities of Go 1.27.1); golang.org/x/crypto 0.62.0.


### Added
- **Custom restore**: each backup in a game's card (Games > Details) has
  **Restore addons...**: archivum lists the addons whose settings the backup has
  (multi-folder addons as one line; addons that weren't installed then and
  the game's own Blizzard interface apart), you mark the ones to bring back
  and choose whether this PC keeps its graphics and sound settings, then
  the usual plan, safety backup and restore. CLI: `archivum restore <ref>
  --list-addons [--json]`, `--addon` takes several names (repeat it or
  commas) and a multi-folder addon comes back whole, `--conf` also restores
  the backup's Config.wtf.

## [0.10.1-beta] - 2026-12-12

### Changed
- **Restart after an update**: after *Update to X* the window says archivum
  will close and open again, counts down 10 seconds and restarts itself on
  the new version (**Restart now** skips the wait, **Later** leaves it for
  the next start). It waits for a running sync or backup to finish and
  doesn't restart while an addon queue runs. Before, you had to quit from
  the tray and open archivum again yourself.

## [0.10.0-beta] - 2026-12-11

### Added
- **Update all**: Addons > Manage has **Update all (N)** (confirmation
  lists each addon with its version now and the new one); CLI `archivum
  addons update --all` as before.
- **Match the backup**: archivum compares each addon's version with your
  newest backup too, and can put the backup's version back instead of
  updating (the exact CurseForge file the backup recorded, or a file of
  the addon's project with that version in its name). Cards show the
  installed, backup and CurseForge versions with **Match backup**;
  **Match the backup (N)** does all; on Differences, missing addons get
  **Install the backup's version**. CLI: `archivum addons match-backup
  <name>|--all [--backup ref]`, and a BACKUP column in `addons outdated`
  (`--backup` picks the backup).
- **Link suggestions**: when archivum can't tie an addon to a CurseForge
  page (no project, a project id without files, or no file for this game),
  Manage lists those addons with **Link now...**, which asks for each one in
  turn (with **Search on CurseForge**); `addons outdated` names them. A link
  you set now also replaces a wrong project id from a `.toc`.
- Queue page: live state (waiting / in progress), the step-by-step log of
  the last run and the last finished items (kept in `history.json`).

### Changed
- **Every addon change goes through the queue**, game open or not:
  install, update, update all, match backup and uninstall (window and
  CLI). With the game closed the queue runs right away; with it open it
  waits for the game to close. Updates are queued as their CurseForge link
  and downloaded when they run, so nothing is downloaded while you play.
  The same change isn't queued twice. `--queue` only queues.
- More informative output: each queue item prints what it does
  (`[1/3] Update DialogKey 1.2.62 -> DialogKey-1.2.63`), the download and
  its size, the zip check, every folder's version before and after, where
  replaced folders went and how long it took; a summary line counts
  installed, updated, matched, removed and failed.
- The game's exit is seen at once: the tray app waits on the game's
  process (Linux pidfd, Windows process handle) instead of checking every
  30 seconds plus a 10-second wait, so the game-exit backup and the addon
  queue start right after the game closes.
- The installed version shown and compared is always the one in the
  addon's folder in AddOns; an addon archivum installed from CurseForge
  keeps its project after it was changed by hand (only the file is
  unknown then).

## [0.9.0-beta] - 2026-12-09

### Added
- Addon updates from CurseForge (no API key needed): archivum asks
  CurseForge for the newest release made for your game's version and tells
  you which addons have an update. It knows an addon's CurseForge project
  when archivum installed it from a link, or from the addon's own `.toc`
  (`## X-Curse-Project-ID`); other addons can be linked by hand (the
  "Project ID" from the addon's page). Answers are kept for 6 hours.
  - Window: **Addons > Manage** has **Check for updates**; each card says
    whether it is up to date or which update is available, with an
    **Update** button (downloaded and checked like any install; queued if
    the game is open) and **Link to CurseForge...** for addons without a
    project. A red number on **Manage** counts the updates.
  - The tray's **Check for updates** and the daily check also notify
    addon updates (the daily one only when the count changes). Nothing is
    ever installed by itself.
  - CLI: `archivum addons outdated`, `archivum addons update <name>|--all`
    and `archivum addons link <folder> <project id|link>`.

## [0.8.1-beta] - 2026-12-07

### Fixed
- Addons made of many folders are shown as one addon in more cases: a
  folder whose `.toc` says `## Group: <main folder>` (as the game's own
  addon list groups it) joins that main folder, and authors are compared
  without the credits after `;` ("Polestar; walking maps: ..." =
  "Polestar"). All 23 Polestar folders are now one addon (4 were shown
  apart). Plugins by other authors still stay apart. The addon list saves
  the group (`group` in `addons.json`); older backups group by name as
  before.

## [0.8.0-beta] - 2026-12-07

### Added
- Addon database: `WTF/archivum/addons.json` also keeps each addon's
  description and icon from its `.toc`, and for CurseForge installs what
  CurseForge says about the file (name, date, game versions it is made
  for), the game it was installed into and the CurseForge page. The addon
  cards show the addon's icon (`.tga`, `.png` or `.jpg`), description, version, install and file
  dates and the game versions.
- Addons are installed for the game version in use: a CurseForge file
  made for another game version (e.g. a Classic Era file for WoW Forever)
  is not installed without asking: in a terminal archivum warns and asks
  "Install it anyway?" (before downloading), in scripts it is refused with
  the reason; `addons install --any-version` installs it anyway. When CurseForge can't say, or for a zip you
  picked, the addon's own `.toc` files decide (`## Interface` numbers;
  one `.toc` of a folder for this game is enough), asked/refused the same way;
  a zip whose `.toc` files list no interface is installed with a note. In
  the window such an addon opens a warning with the reason and an
  **Install anyway** button.
- The addon list (`WTF/archivum/addons.json`) records how archivum
  installed each addon: from a zip or a CurseForge link, the zip name, its
  SHA-256, the CurseForge addon and file IDs and the install time
  (`archivum addons install`, the window's Install page and the install
  queue). The addon's card in the window shows it. Addons updated by hand
  or by another tool lose the record. `archivum addons install --source
  <link>` tells archivum where an already downloaded zip came from.

### Changed
- Installing or removing addons alone now counts as a change for
  `archivum backup` ("Nothing changed" was shown before, so the newest
  backup could carry an old addon list). Sync still recognizes WTF states
  recorded by older versions.

### Fixed
- The addon list was rewritten at every backup when an addon declared
  dependencies, although nothing had changed.

## [0.7.0-beta] - 2026-12-05

### Added
- Public source code on GitHub (https://github.com/ItemRaro/archivum)
  under the PolyForm Noncommercial License 1.0.0 ([LICENSE.md](LICENSE.md)):
  free for any noncommercial use. The Go module path is now
  `github.com/ItemRaro/archivum`.
- Website `site/` for https://archivum.occuria.com.br: downloads (one-liners
  + files with SHA-256 read live from the update server, your OS first),
  getting started, the full documentation (these `docs/*.md`, rendered in
  the browser) and the source link; English and Portuguese, same look as
  the app. Plain HTML/CSS/JS; `site/build.sh` puts it together,
  `site/caddy.conf` is the server block.
- Retention in days (opt-in): `archivum config retention-days N` /
  Settings > Backups > *Keep for (days)* deletes backups older than N
  days, but the keep counts become the minimum, so the newest backups of
  each kind always stay (a long break from the game never wipes them).
  `archivum prune --days D` does it once. `archivum config trash-days N` /
  Settings > Addons > *Addon trash* empties `Interface/archivum-trash`
  folders older than N days after the next addon install, uninstall or
  queue run. Both are off by default and travel with the Cloudsync shared
  settings.
- Windows installer `install.ps1` (per user, no admin):
  `irm https://releases.archivum.occuria.com.br/updates/v1/archivum/latest/archivum-install.ps1 | iex`
  installs `archivum.exe` into `%LOCALAPPDATA%\Programs\archivum` (size +
  SHA-256 checked), a Start menu entry, the folder in the user `PATH` and
  an entry in Settings > Apps; running it again updates. `-Uninstall`
  (also from Settings > Apps) removes all of it plus the start-with-Windows
  entry and the `curseforge://` handler, `-Purge` also the settings and
  backups after asking, `-Local <file>` installs your own build. Releases
  ship it as `archivum-install.ps1`.
- The tray app checks for a new archivum version by itself about once a
  day (Windows and Linux; first check 2 minutes after start, then a day
  after the last one, also across restarts) and shows one notification
  per new version. It never installs by itself and never checks while the
  game runs or the game-exit backup runs. State in `update-check.json` in
  the data folder; a version already announced by the tray's *Check for
  updates* isn't announced again.

### Changed
- Simpler window texts: what archivum saves and restores (your game and
  addon settings) instead of folder names; the Install page and
  Settings > Addons explain the easiest way first (turn on CurseForge
  links, then click Install on the CurseForge site); uninstall, queue and
  trash messages say "archivum's trash" instead of folder paths.
- The update server moved to its own address,
  `https://releases.archivum.occuria.com.br/updates/v1/archivum`
  (installers, in-app update check and docs). Cloudsync stays on
  `sync.archivum.occuria.com.br`. Installs of 0.6.0-beta still ask the old
  address, which keeps answering.
- `install.sh` needs no GitLab token any more: releases come only from the
  public update server, and the one-line install works without a clone
  (`curl -fsSL .../latest/archivum-install.sh | bash`). `--token` is
  ignored with a note, and the token saved by older installers is
  deleted. The daily systemd timer is only installed with automatic
  updates on (it installs new releases); otherwise the tray app's daily
  check tells you about new versions, so you no longer get two
  notifications. An old notify-only timer is removed. Uninstall gives
  `curseforge://` links back to the previous handler.
- Cloudsync sign-in always names the session after this PC (Settings >
  This PC, `archivum device set --name`; default = the host name): the
  separate "Name of this PC" field at sign-in and the `--device` option of
  `cloud signup|login` are gone, so the PC has one name everywhere. The
  sign-in page shows that name with a "Change name..." button. Renaming
  the PC renames the signed-in session too (needs archivum-cloudsync
  0.3.0; older servers keep the old session name until the next sign-in,
  with a note in the output).
- Addons made of many folders are also recognized without a CurseForge
  ID: a folder whose name starts with another installed folder's name, by
  the same author (`## Author`), is part of that addon. EllesmereUI's 23
  folders (WoW Forever, no CurseForge IDs) now show as one addon in Manage
  and Differences instead of 23; a few missing parts of an addon show as
  one "EllesmereUI" entry listing the missing folders. Plugins by other
  authors (e.g. `ElvUI_WindTools`) stay separate. `archivum addons
  --compare`, `status`, the restore plan and the friend-restore plan group
  with the backup's whole addon list too: missing modules of an installed
  addon print as one line, e.g. `EllesmereUI parts: EllesmereUIActionBars,
  EllesmereUINameplates`. The `addons --compare` and `status` counts are
  addons the same way as the window, with the folder count next to them
  when they differ (`Missing: 1 (2 folders)`).

### Removed
- The old Fyne window (0.5.x): its code (`internal/gui`), `./build.sh
  --fyne` and the CI jobs that still built it. The window is the Wails one
  only; a plain `go build` without the `wails` tag has no window and says
  so (the CLI works the same). CI no longer installs the OpenGL/X11/Wayland
  headers or MinGW, and the dev image (`scripts/dev.Dockerfile`) is smaller.
- `archivum ui`, the browser page from 0.3.0 (deprecated since 0.5.0): use
  the window. `docs/ui.md` is gone with it.

### Documentation
- README rewritten: what archivum does now, install (Linux and Windows
  one-liners), build from source, short GUI and CLI sections and what it
  is built with; the details live in `docs/`. `docs/usage.md` is now
  `docs/cli.md` (command line). `docs/installation.md` rewritten for the
  installers, updates and manual downloads; roadmap updated (Cloudsync,
  automatic sync and addon installs are done); `docs/restore.md` explains
  restoring a friend's settings.
- `docs/gui.md` rewritten for the new window (it still described the old
  0.5 Fyne window): top tabs and side menus, game cards, addon pages and
  queue, every Settings page, the tray, and what is blocked while the game
  runs; new screenshots. The README's quick start points at Games > Add
  game.

## [0.6.0-beta] - 2026-12-03

First release of the new window (Wails): tray icon, themes, addon install
and queue, Cloudsync sign-in and automatic sync, friend restore, in-app
updates. A beta: please report anything odd.

### Added
- Pre-release versions: `X.Y.Z-beta` (also `-beta.N`, `-alpha`, `-rc`).
  The in-app update and `install.sh` order them like Semantic Versioning
  (`0.6.0-beta` < `0.6.0-beta.2` < `0.6.0`), so a beta moves on to the final
  release; CI releases `vX.Y.Z-beta[.N]` tags like normal ones.
- Red alerts for addons: a red dot on the window's Addons tab when any game
  differs from its newest backup (missing or extra addons) or has installs
  waiting in the queue; on the Addons pages a red badge with the number on
  the icon of Differences (missing + extra) and Queue (waiting installs),
  also with the side menu collapsed. Hidden when there is nothing. The
  side tabs no longer show counts after their names.
- In-app updates from the public update server: `archivum update [check]
  [--json] | install` (size + SHA-256 checked before the running binary is
  replaced; other hosts refused; source builds never replaced), Settings >
  General "archivum updates" section, and the tray's "Check for updates"
  also notifies about a new version. When the window starts it removes
  what an earlier update left behind (Windows `archivum.exe.old`,
  unfinished downloads older than a day).
- Export a backup: `archivum export <ref> <file or folder> [--force]` and
  **Export...** on every backup row in the window (system save dialog,
  asks before replacing a file) -- e.g. to send it to a friend for
  `restore-friend`.
- Restore a FRIEND'S backup file: `archivum restore-friend <file>` and the
  window's Games card button "Restore a friend's settings..." (system file
  dialog). By default only their account-wide addon settings
  (SavedVariables) are written into your account folder, and the plan
  lists the addons their setup uses that you lack or have older; opt-in
  `--config` (their Config.wtf) and `--characters` (only characters with
  the same realm + name here). Nothing of yours is removed; a safety
  backup comes first.
- The install confirmation shows the addon's name on top (its .toc title,
  e.g. EllesmereUI; for packs, the main addon the other folders depend on
  or are named after). `addons install --dry-run` prints it as the first
  line, `Addon: <title>`.
- Backups record the PC that made them (device id + name in the archive's
  manifest; the id is made on the first backup). `archivum list` has a PC
  column and `archivum show` prints
  `PC: <name> (this PC | another PC)`; the window's backup list tags other
  PCs' backups "from <name>" and gets a "Show backups from" filter when
  there is more than one origin. Older backups fall back to the host name.
- CurseForge Install button: `archivum curseforge-links on|off|status` and
  the window's new Settings > Addons switch (off by default) make archivum
  open `curseforge://` links (Linux: desktop entry + mimeapps.list default;
  Windows: HKCU\Software\Classes\curseforge). The previous handler is saved
  and given back on `off`. A clicked link opens Addons > Install in the
  running window (or starts it): download, preview, confirm; queued while
  the game runs. `addons install`/`download` accept `curseforge://` links
  too. Each received link is shown in the output panel (the link format
  isn't documented yet).
- Signing in to Cloudsync (CLI or window) makes the account the sync target
  by itself (no extra step; `archivum cloud use` does it by hand) and syncs
  the settings once (`archivum settings sync`: the account's shared
  settings win when it has any; a fresh install with no game only takes
  them and isn't added to the account's PCs yet). The window app pushes the
  settings to the account every time it quits.
- Collapsible side menu in the window: the « button at the bottom of the
  side menu shrinks it to icons (the label shows as a tooltip), » expands it again. The choice is remembered
  (`archivum config side-menu full|compact`).
- Install an addon from a link: `archivum addons install <link>` and the
  Addons > Install field accept a CurseForge download link
  (`https://www.curseforge.com/api/v1/mods/<id>/files/<id>/download`, no
  API key needed) or a forgecdn.net file link. https only, only those
  hosts, checked on every redirect; 256 MiB cap; the downloaded zip goes
  through the same checks. CurseForge Install-page links are refused with
  an explanation. New `archivum addons download <link>`.
- Device id: archivum makes a random id for this install once (kept in
  `config.json`) and stamps every uploaded backup with it, plus the
  device name and an optional comment, so backups can be grouped by PC
  across re-logins. With Cloudsync the account's device list lives inside
  the encrypted backup list. New `archivum device [set --name/--comment |
  forget <id>]`; the sign-in session uses the device name by default.
- Wails window: Settings > **This PC** side tab (name, comment, id; with
  Cloudsync the account's PCs with last seen, backup count and
  **Forget**) and `archivum device --json` behind it. Settings >
  Cloudsync now calls the server's list "Sessions (signed-in PCs)" to keep
  it apart from the PC list.
- Settings in the Cloudsync account: `archivum settings [show | push |
  pull [--as <id>]]`. Shared prefs (language, keep counts, sync interval)
  plus each PC's own section (backup folder, games) inside the encrypted
  backup list, validated when read; `pull --as` adopts another PC's
  identity after a reinstall, re-checking every game path. In the window:
  Settings > This PC buttons (save / apply / "This PC is this one").
- Addon install queue: `archivum addons install <zip> --queue` (while the
  game runs) checks the zip and keeps a copy in archivum's data folder,
  never in AddOns/WTF; `archivum addons queue [--remove <id>] [--run]`
  lists, removes or runs it. When the game closes the tray app takes the
  game-exit backup first, then installs the queue (each copy checked again
  by SHA-256 and in full), then syncs, and notifies the result; failed
  items stay queued with the reason. A plain `addons install` while the
  game runs now points to `--queue`. In the Wails window: Addons > Queue
  (remove items, "Install now" when the game is
  closed), and Addons > Install offers "Add to queue" while the game runs.
- Prototype of the new window built with Wails (system web view, plain
  HTML/CSS/JavaScript, no npm): main tabs Games | Addons | Settings with
  side tabs, expandable game cards (back up with a note, backups with
  restore preview and delete), addon differences with counts and an
  installed-addons list, settings with disk usage of the backup, WTF and
  AddOns folders. Game cards show the icon read from the game's own exe
  (no bundled game art). Built with `-tags wails`; CI builds it as job artifacts
  for testing. The released window is still the Fyne one. It runs on Wails
  v3 (system tray, start with the system and single instance are built in
  there); on Linux it uses GTK 3 + WebKitGTK 4.1 (`-tags wails,gtk3,production`).
  It lives in the system tray (Show / Quit menu, closing the window hides
  it, a second launch shows the running window); `archivum --tray` starts
  hidden in the tray. Settings > General (replaces the Language side tab)
  has "Start with the system" (opt-in; starts hidden in the tray); the tray
  menu follows the language switch. Without a D-Bus session bus it runs as a
  plain window (no tray, closing quits) and says why on stderr instead of
  exiting silently.
- `archivum launcher [--set "command" | --auto] [--start]`: the command that
  opens Battle.net for a game, detected from Lutris on Linux (no database
  needed, the game's `.yml` file is enough) or from Program Files on
  Windows, or your own. The Wails game card has an **Open Battle.net**
  button with the command editable below it (refused while the game runs).
- `archivum addons install <file.zip> [--yes] [--dry-run]` and
  `archivum addons uninstall <folder>...`: install an addon from a
  downloaded zip (checked as untrusted: folders with their own `.toc`, no
  path tricks, size limits) and uninstall addons. Replaced and uninstalled
  folders are moved to `Interface/archivum-trash`, never deleted; both are
  refused while the game runs. In the Wails window: **Addons > Install**
  (choose the zip, preview, confirm) and an **Uninstall** button on
  installed addon cards.
- Windows: archivum now detects a running game (Toolhelp process snapshot +
  the exe's full path, Go standard library only). Backup, restore, addon
  install/uninstall and the launcher are refused while it runs, as on Linux;
  a process with the same exe name whose path can't be read counts as
  running.
- `archivum cloud signup|login|logout|status|devices` (preview): account on
  an archivum-cloudsync server with end-to-end encryption (the password
  derives the key on your PC; argon2id parameters from the server are
  bounds-checked). Sign-up shows the recovery key once. The session token
  and data key are kept in `cloudsync.json` (mode 0600), never the
  password. In the Wails window:
  **Settings > Cloudsync** (sign in or create an account, recovery key in a
  dialog that only closes with "I wrote it down", storage used, signed-in
  PCs with sign-out for the others, sign out).
- `archivum remote set cloud`: sync (`push`, `pull`, `sync`, `remote
  show`) through the signed-in archivum-cloudsync account. Backups are
  sealed on the PC; the backup list is an encrypted manifest whose counter
  only goes up (an older list from the server is refused); concurrent
  writes retry; downloads are kept only if every chunk authenticates and
  size + SHA-256 match.
- `archivum sync --background`: pushes the manual and game-exit backups
  the remote lacks and downloads the remote backups this PC lacks, never
  restores; same name + size + SHA-256 = skipped, a same-name remote with
  other content is a reported conflict and the local file wins.
  `archivum backup --exit` takes a game-exit backup (`_auto-exit`, pruned
  with the automatic ones, synced like manual ones; refused while the game
  runs). Internal `autosync` timer: nothing
  automatic while the game runs, game exit -> wait -> exit backup -> sync,
  interval sync pausable, manual check-now.
- Wails window: the timer runs in the tray app. Tray menu gains "Check for
  updates" (background sync now, also while paused or while the game
  runs) and a "Pause sync" check item. When the game closes: game-exit
  backup of every registered game, then background sync (if a remote is
  set); nothing automatic while the game runs. Desktop notification only
  for news (backups from other PCs downloaded, conflicts, errors) through
  Wails' notification service. `archivum config sync-interval` /
  `sync-pause`. CLI commands from the window and the timer run one at a
  time.
- Wails Settings > General: **Automatic sync** section (pause, interval,
  last automatic sync and its error, **Sync now** with the result in the
  output panel). The timer and the game-exit sync only use a Cloudsync
  remote; a synced folder is synced on clicks (Sync now, tray Check for
  updates). The tray's Check for updates always answers with a
  notification ("up to date" included).

### Changed
- Releases ship the Wails window: `archivum-linux-amd64` needs GTK 3 +
  WebKitGTK 4.1 (no more OpenGL), `archivum-windows-amd64.exe` uses WebView2.
  Build from source with `./build.sh`. The Fyne window (0.5.x) stays in the
  code (`./build.sh --fyne`) but is no longer released.
- Side menus: Addons starts with Manage (then Differences, Install, Queue)
  and Settings with General (then Backups, Addons, This PC, Cloudsync);
  each opens on that first page.
- New look for the window with COLOR THEMES (Settings > General > Theme, or
  `archivum config theme <name>`): **Dark** (default, modern flat charcoal
  with amber), **Light**, **Classic** (World of Warcraft frames: bronze
  edges, gold titles, red buttons), **Retail** (navy, Blizzard blue, gold
  titles) and **Forever** (deep violet with teal). Only the colors change;
  the theme goes to the Cloudsync account with the other shared settings.
  The top left corner shows the new archivum emblem (a grimoire with the
  "A", in a gold frame) with the name "Archivum" below it (only the logo
  when the side menu is collapsed); the version moved under the name. Titles
  use the Cinzel font (SIL Open Font License, embedded).
- The tray icon, the window/task bar icon and the menu entry icon
  (installer) are the new emblem now (the Cloudsync settings page shows the
  Cloudsync emblem), and every side tab has a line icon for what it does
  (controller for games, gear for general settings, cloud for Cloudsync, box
  for backups, puzzle piece for addons, ...).
- `install.sh` gets releases from archivum's public update server
  (`https://sync.archivum.occuria.com.br/updates/v1/archivum`, the new
  selfupdate service) without a token: each file's SHA-256 from the server is
  checked and files from any other host are refused. It falls back to GitLab
  (token) when the server can't be reached; `ARCHIVUM_UPDATES_URL` picks
  another server (empty = off). Releases now also ship
  `archivum-install.sh` and `archivum-logo.svg`, so updates refresh the
  installer and the menu icon from the same server.
- Settings in the Cloudsync account follow one rule: everything is shared
  except where each PC's games are. The copy folder (one per operating
  system, used only if it works on the receiving PC) and the side menu
  mode are now shared too, like language, keep counts and sync interval;
  the registered games (exe path, launcher command) stay per PC and are
  only taken over with `settings pull --as`.
- The main backup folder is now FIXED (archivum's own data folder,
  `~/.local/share/archivum/backups` / `%LOCALAPPDATA%\archivum\backups`);
  Cloudsync works on it. `config backup-dir` is gone; the new optional
  **copy folder** (`archivum config copy-dir <path|off>`, Settings >
  Backups) gets a one-way copy of every new backup, for Google Drive,
  Syncthing and similar apps or an extra safety copy. `archivum copies
  [push|import]` compares, fills or imports from it (import checks every
  archive and never restores). An older config with its own backup folder
  is migrated on the first run: its backups are copied into the main folder
  and that folder becomes the copy folder (a folder that no longer exists
  is just forgotten). Cloudsync settings carry the copy folder.
- `archivum backup` is refused while the game is running (it used to warn
  and back up anyway): no backups while you play.
- Work moves to the `dev` branch with a fast pipeline (checks, tests, Wails
  builds); the slow Fyne cgo builds run only on `main`, MRs into `main` and
  tags. Newer pushes cancel older pipelines. Releases v0.1.0-v0.5.2 removed
  (the tags stay); the next release comes from `main` after the merge.
- Linux install script `install.sh` (per user, no root): install from the
  latest release (SHA-256 checked), `--build` from a clone or `--local`;
  app menu entry + icon; daily release check (systemd user timer) that
  notifies once per new release, or installs it with `auto-update on`;
  `update`, `status`, `uninstall [--purge]` (asks before deleting
  settings/backups). CI: `shellcheck` job and `install-test` (fake release
  over file://).
- New `./build.sh` (`--windows`, `--fyne`) and `./run.sh` to build and run
  from a clone; CI's Wails jobs use the same script.
- CI lint job downloads the Go modules first, with retries (proxy
  timeouts used to fail it as a lint finding).

### Fixed
- The tray icon showed up as "Wails" on Linux (item title and the first
  line of its tooltip): it is named "archivum" now, with "WoW addons and
  settings" below it (translated; on Windows the tooltip carries both).
- Wails window without a D-Bus session bus (e.g. a bare X session): the
  notifications service failed to start and the app quit at once; it now
  runs as a plain window without notifications.
- Wails tray app: the timer starts only after the app has started; a sync
  error on the first poll crashed it inside Wails' notifier (nil D-Bus
  connection). Notification failures now fall back to stderr.

## [0.5.2] - 2026-11-30

### Added
- **Addons** tab on a game's page: pick a backup and see which of its
  addons are missing (with a CurseForge link), need an update, are already
  installed, or are installed but not in the backup. Multi-folder addons are
  shown once. For reinstalling the game.
- `archivum addons --compare <latest|N|file>`: the same comparison from a
  terminal.

### Changed
- The language button shows only a flag, and it is the flag of the language
  a click switches to (it used to show the current one, with its name).

## [0.5.1] - 2026-11-30

First published release of the desktop window: the `v0.5.0` tag pipeline
failed in CI (lint timed out loading the cgo packages), so 0.5.0 never got
binaries. No program changes since 0.5.0.

### Changed
- CI builds the Linux and Windows binaries in two parallel jobs; the
  release job writes `SHA256SUMS`.
- CI lint job: its own cache (including the golangci-lint cache) and a
  longer timeout.

## [0.5.0] - 2026-11-30

A desktop window: run `archivum` and click.

### Added
- Desktop window (Fyne), opened by `archivum` with no arguments or
  `archivum gui`: a games list; a page per game with **Back up now** (with
  a note), the backups with **Restore** (shows the plan first, optional
  "keep this PC's Config.wtf" = `--no-conf`) and delete, and the
  `archivum status` output; **Settings** to find, add and forget games and
  set the backup folder and retention. Every button runs the same command
  as the CLI and shows its output. Backup and restore are refused while the
  game runs; long operations run in the background behind a progress
  dialog. See [docs/gui.md](docs/gui.md).
- The window is in English and Brazilian Portuguese: the flag button in the
  corner switches on the fly and the choice is saved; by default it follows
  the system language. `archivum config language en|pt-BR|auto`.
- `scripts/dev.Dockerfile`, `scripts/dev.sh` and `scripts/gui-smoke.sh`:
  build/test image with all C headers, and a real-window smoke test under
  Xvfb with screenshots.

### Changed
- archivum now needs cgo to build (Fyne): a C compiler and the
  OpenGL/X11/Wayland headers. The Linux binary links against the system's
  libc and OpenGL/X11 libraries.
- The Windows binary is a GUI program (`-H windowsgui`); commands typed in
  a terminal still print there.
- Releases ship `linux-amd64` and `windows-amd64` only.

### Deprecated
- `archivum ui` (the browser page): the window replaces it; it will be
  removed in a later release.

### Removed
- The `linux-arm64` release binary.

## [0.4.0] - 2026-11-29

Sync between machines, first backend: a synced folder.

### Added
- `archivum sync`: compares this PC and the remote with the last sync and
  pushes (only this PC changed), pulls and restores with `--no-conf` after
  showing the plan (only the remote changed), or stops and shows both sides
  (both changed; choose with `--keep local|remote`). Graphics-only changes
  to `Config.wtf` don't count. Never restores without confirmation (or
  `--yes`).
- `archivum remote [show | set folder <path> | off]`, `archivum push` and
  `archivum pull`: use a folder kept in sync by Syncthing, a cloud drive
  app or a NAS share as the remote, upload manual backups to it and download
  other machines' backups. Every backup gets a checksum record; a backup
  still syncing, damaged or tampered with is never offered or kept. Pull
  never restores. See [docs/sync.md](docs/sync.md).
- `status`, `list` and `backup` note when the remote has a newer backup.
  `remote show` shows the backup this PC last synced with (kept in
  `state.json` next to the config).

## [0.3.0] - 2026-11-29

### Added
- `archivum ui`: a simple local web UI. Find and register the game
  (**Detect** searches the usual Windows, macOS, Wine, Lutris, Bottles,
  Steam/Proton and `/srv/games` folders, or a folder you type), set the
  backup folder and retention, see each game's status, back up with a note,
  preview a restore (same text as `--dry-run`) and run it, with or without
  `--no-conf`, and delete backups. Backup and restore are blocked while the
  game is running. It listens on 127.0.0.1 only, needs the per-run link,
  checks Host, CSRF and same-origin on every form, and has no JavaScript.
  See `docs/ui.md` (removed after 0.6.0-beta).

### Fixed
- A flavor folder whose product is missing from `.build.info` (for example a
  leftover `_retail_` next to `_forever_` when `.build.info` only lists
  `wowf`) is no longer reported as the other flavor; its flavor comes from
  the folder name.

## [0.2.0] - 2026-11-27

Changes from the first days of real use.

### Changed
- Backup files are named after the game flavor and the time only:
  `forever_2026-11-27_173012Z.tar.gz` (safety backups keep the
  `_auto-prerestore` suffix). The account, characters and BattleTag stay
  inside the backup. Backups with 0.1.x names keep working.
- `archivum restore --no-conf` replaces `--keep-config` (which still works)
  and keeps more of the PC's own game config: `Config.wtf` and its copies,
  plus the gamepad files (`GamePadConfig_*.json`, `gamecontrollerdb.txt`).
  Account and character settings are still restored.

### Added
- Addon check: before a restore (also with `--dry-run`) and in
  `archivum status`, archivum compares the addons the backup expects with
  `Interface/AddOns` and lists the ones that are missing, older than in the
  backup (need an update), or of a version that can't be compared. Addons
  with many folders are listed once.


## [0.1.1] - 2026-11-27

Hardening of backup and restore before sync arrives. From now on, backups
can come from another machine or a server, so archivum treats every archive
as untrusted.

### Security
- Only WoW config file types are backed up and restored: `.lua`, `.bak`,
  `.old`, `.txt`, `.wtf`, `.md5`, `.json`. Anything else inside an archive
  (scripts, executables) is never written, and the restore lists what it
  skipped.
- Size limits on every archive that is read (512 MB per file, 4 GB in
  total, 200,000 entries), so a damaged or hostile archive can't fill the
  disk.
- The whole archive is validated before the first file is written. A bad
  entry anywhere stops the restore with WTF untouched.
- Permissions stored in an archive are ignored. Files are always written as
  `0644` and folders as `0755`, so a restore can't create executable or
  setuid files.
- Paths with `:` (Windows alternate data streams) or control characters are
  rejected, in addition to `..`, absolute paths and drive letters.

### Fixed
- A full or per-character restore no longer deletes files archivum doesn't
  manage (your own notes, other tools' files) or symlinks you created inside
  WTF. They stay where they are.
- A symlinked `WTF` folder (shared between installs) is now backed up
  through the link. Before, the backup came out empty. A restore replaces
  the real folder and keeps the link.

### Changed
- `archivum backup` and `archivum show` list files that were left out
  because they aren't WoW config files.

## [0.1.0] - 2026-11-26

First release: local backup and restore of the WTF folder.

### Added
- `archivum add <exe>` registers a game from its `.exe`. The flavor and game
  build come from `.build.info`, with the folder name as fallback. Supports
  Retail, Classic, Classic Era, WoW Forever, PTR/Beta.
- `archivum backup` saves WTF as a plain `.tar.gz` named
  `<flavor>_wtf_<UTC time>_<account>.tar.gz`. The name has no machine name,
  so backups look the same on every PC. It skips the backup when nothing
  changed since the last one.
- `archivum restore` restores everything, one character (`--char`), one
  addon's SavedVariables (`--addon`) or both. `--keep-config` keeps the
  current `Config.wtf`, and `--dry-run` shows the changes first.
- A safety backup is taken before every restore. `archivum restore undo`
  goes back.
- The restore is refused while the game is running. Detection works under
  Wine/Proton.
- `WTF/archivum/addons.json`: the list of installed addons, stored inside WTF
  so it travels with every backup. After a restore, archivum lists the
  addons the configuration expects but that are missing.
- `archivum list`, `show`, `status`, `addons`, `games`, `forget`, `prune`,
  `config`.
- Automatic retention: 20 manual and 10 automatic backups per flavor, both
  configurable.
- Documentation in English and Portuguese, and CI that builds static
  binaries for Linux (amd64, arm64) and Windows.

[Unreleased]: https://github.com/ItemRaro/archivum/compare/v0.12.0-beta...main
[0.12.0-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.12.0-beta
[0.11.0-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.11.0-beta
[0.10.1-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.10.1-beta
[0.10.0-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.10.0-beta
[0.9.0-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.9.0-beta
[0.8.1-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.8.1-beta
[0.8.0-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.8.0-beta
[0.7.0-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.7.0-beta
