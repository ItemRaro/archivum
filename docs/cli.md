# Command line (CLI)

> 🇧🇷 [Versão em português](pt-BR/cli.md)

```
archivum <command> [flags] [arguments]
```

Flags can go before or after the arguments. When only one game is
registered, `-g <game>` can be left out of every command.

## Picking a backup: `<ref>`

`show` and `restore` take a reference to a backup:

| `<ref>` | Means |
| --- | --- |
| `latest` | The newest **manual** backup |
| `undo` | The newest automatic pre-restore backup, i.e. the state right before your last restore |
| `1`, `2`, … | The number shown by `archivum list` (1 = newest of any kind) |
| file name | A file in the backup folder, e.g. `forever_2026-11-26_173012Z.tar.gz` |
| path | Any archivum backup anywhere on disk, e.g. one copied from another PC |

## Games

### `archivum add <path/to/Wow.exe>`

Registers a game. See [games and flavors](games-and-flavors.md) for how the
exe is detected.

| Flag | Meaning |
| --- | --- |
| `--battletag Name#1234` | Your BattleTag, shown by `archivum games` and stored in every backup. |
| `--name N` | Local name for the game (default: the flavor, e.g. `forever`) |
| `--flavor F` | Override the detected flavor |

Running `add` again for the same game updates it (e.g. after moving the Wine
prefix). The BattleTag is kept unless you pass a new one. Each flavor can be
registered only once, because backups are stored per flavor.

### `archivum games`

Lists registered games: name, flavor, game build, BattleTag, exe path.

### `archivum forget <name>`

Unregisters a game. The game files and backups aren't touched.

### `archivum launcher [-g game] [--set "command" | --auto] [--start]`

Shows the command that opens the game's launcher, and where it came from.
On Linux archivum looks for a Lutris entry whose Wine prefix holds the
game's `Wow.exe` (the `*.yml` files in `~/.local/share/lutris/games`,
`~/.config/lutris/games` and the Flatpak's folders) and uses
`lutris lutris:rungame/<slug>`. On Windows it uses `Battle.net.exe` from
Program Files. Either way this opens **Battle.net**, where you press Play.

- `--set "command"`: use your own command instead (quotes group words; no
  shell is involved). Kept when the game is added again.
- `--auto`: forget your own command and detect again.
- `--start`: run it. Refused while the game is already running.

```
$ archivum launcher
Launcher for "forever":
  command: lutris lutris:rungame/battlenet
  source:  detected: /home/me/.local/share/lutris/games/battlenet-1796078573.yml
```

## Backups

### `archivum backup`

Snapshots the whole `WTF` folder. See [backups](backups.md).

| Flag | Meaning |
| --- | --- |
| `--note "text"` | Note shown by `list` and `show` |
| `--force` | Save even when nothing changed since the last backup |
| `--exit` | Game-exit backup (what the tray app takes when the game closes): automatic kind (`_auto-exit`, pruned with `keep-auto`) but synced like a manual one; refused while the game runs |
| `-g game` | Which game |

While the game is running, `backup` is refused (game performance first,
and WoW only writes addon data when you log out or `/reload` anyway): quit
the game first; the tray app takes a game-exit backup by itself when the
game closes. Older backups beyond the retention limits are pruned
afterwards.

### `archivum list`

Lists the backups, newest first, numbered, with local date, kind (`manual` or
`auto:prerestore`), game build, size and note.

### `archivum show [ref]`

Shows the details of one backup (default `latest`): when and where it was
made, game build, accounts, file count, every character and every addon with
its version.

### `archivum prune`

Deletes the old backups the retention rules drop. Manual and automatic
backups are counted separately.

| Flag | Meaning |
| --- | --- |
| `--keep N` | Manual backups to keep (default: config, 20) |
| `--keep-auto N` | Automatic backups to keep (default: config, 10) |
| `--days D` | Keep backups for D days (default: config `retention-days`, off). With it, `--keep`/`--keep-auto` are the minimum kept instead of the maximum |
| `--dry-run` | Only show what would be deleted |

`archivum backup` already prunes automatically with the configured limits.
Use `prune` to clean up with different numbers once.

## Restoring

### `archivum restore <ref>`

Restores a backup. See [restoring](restore.md) for the details and safety
rules.

| Flag | Meaning |
| --- | --- |
| `--char Name` | Only this character. Accepts `Name-Realm` as shown by `show`, `Realm/Name`, or `Account/Realm/Name` |
| `--addon Name` | Custom restore: only these addons' settings (SavedVariables, account + every character). Repeat it or use commas (`--addon Details,Questie`). A name is an entry of `--list-addons` (its name or key) or any of its folders; an addon made of several folders comes back whole |
| `--conf` | With `--addon`: also the backup's own game config (`Config.wtf`, gamepad files). Without it a custom restore keeps this PC's graphics and sound |
| `--list-addons` | List the addons whose settings the backup has (folders grouped like the Addons page; settings of addons that weren't installed then, and the game's own `Blizzard_*` interface, are listed apart) and restore nothing. `--json` for scripts |
| `--no-conf` | Keep this PC's game config: `Config.wtf` (graphics, resolution, sound) and gamepad files. `--keep-config` is the old name. |
| `--dry-run` | Show what would change and stop |
| `--yes` | Don't ask for confirmation (needed when not run from a terminal) |
| `--force` | Allow restoring a backup made for a different flavor |

`--char` and `--addon` can be combined. A custom restore only writes the
chosen addons' files (nothing is removed); the window's **Custom
restore...** runs the same command.

### `archivum restore-friend <file>`

Takes the settings from a FRIEND'S backup file (made on another Battle.net
account and sent to you, e.g. a `.tar.gz` from their archivum). By
default only their **account-wide addon settings** are applied:
`WTF/Account/<their account>/SavedVariables/*.lua`, written into your own
account folder. The plan also lists the addons their setup uses that you
don't have or have in an older version (install them with
`archivum addons install`). Nothing else of yours is changed and nothing
is removed; a safety backup comes first (`archivum restore undo`). The
file is checked like any other backup (only WoW config file types, safe
paths, size limits). Refused while the game runs.

| Flag | Meaning |
| --- | --- |
| `--config` | Also their `Config.wtf` (graphics, sound: their PC's settings) |
| `--characters` | Also the character folders of characters that exist on your side with the same realm + name (others are listed and skipped) |
| `--account ACCT` | Your account folder, when `WTF/Account` has more than one |
| `--from ACCT` | Their account folder, when the backup has more than one |
| `--dry-run`, `--yes`, `--force` | As for `restore` |

In the window: Games > a game's card > **Restore a friend's settings...**
opens the system file dialog, shows the plan and the two options (both
off by default).

### `archivum export [-g game] <ref> <file or folder> [--force]`

Saves a copy of one backup somewhere else, e.g. to send it to a friend
(who applies it with `restore-friend`). An existing folder keeps the
backup's own name; an existing file is replaced only with `--force`. The
copy is written next to the destination first and then renamed, so a
failed copy leaves nothing half-written. The copy is readable only by you
(mode 0600), like the backups themselves.

In the window: each backup row has **Export...** (system save dialog;
when the chosen file exists, the window asks before replacing it).

## Sync

These commands move backups between this PC and a **remote**: a synced
folder (Syncthing, a cloud drive app, a NAS share) or a Cloudsync account.
`remote`, `push` and `pull` never change WTF; `sync` restores only after
showing the plan and asking. How it decides: [sync.md](sync.md).

### `archivum remote [show | set folder <path> | set cloud | off]`

`set folder` uses a folder kept in sync by something else (Syncthing, a
cloud drive app, a NAS share) as the remote; it must exist. `set cloud`
uses the archivum-cloudsync account you're signed in to (`archivum cloud
login` first); backups are encrypted on this PC before upload (see
[sync.md](sync.md#archivum-cloudsync-backend)). `show` (the
default) lists the remote's backups per game, newest first, with the
machine that uploaded each one and whether it's already here. `off`
forgets the remote (nothing on it is deleted).

### `archivum push [-g game] [ref]`

Uploads a manual backup (default: `latest`) with its checksum record.
Already-uploaded backups are skipped. Safety backups are never pushed.

### `archivum pull [-g game] [latest|N|file]`

Downloads a remote backup (default: the newest; `N` as numbered by
`remote show`) into the local backup folder. The size and SHA-256 are
checked against the record and the archive is validated before it's kept;
a backup still syncing or damaged is refused. It doesn't restore: run
`archivum restore <file> --dry-run` to see what would change, and add
`--no-conf` to keep this PC's graphics settings.

`status`, `list` and `backup` end with a one-line note when the remote has
a backup newer than every local one. After a `push` (of a backup that
matches WTF) or a full restore of a backup that's on the remote, archivum
remembers it as this PC's sync base (`state.json`, next to the config;
shown by `remote show` as "synced with"). `archivum sync` uses it to tell
which side changed.

### `archivum sync [-g game] [--keep local|remote] [--yes]`

Compares this PC and the remote with the sync base and does the one safe
thing ([table](sync.md#what-archivum-sync-decides)): nothing changed → "Up
to date"; only this PC changed → back up (or reuse an identical backup)
and push; only the remote changed → pull the newest backup and run the
normal restore with `--no-conf` (plan, confirmation unless `--yes`, safety
backup). Changes to `Config.wtf` and the gamepad files alone don't count.

If both sides changed, or this PC never synced and the remote already has
backups, it changes nothing, shows both sides and exits with an error.
Run it again with `--keep local` (push this PC's state) or `--keep remote`
(restore the remote one here; `archivum restore undo` goes back).

### `archivum sync [-g game] --background`

What the tray app's timer runs (only with a Cloudsync remote; with a
synced folder only when you click **Sync now** in Settings > General or
**Check for updates** in the tray): pushes every manual and game-exit backup
the remote doesn't have, and downloads every remote backup this PC doesn't
have, into the backup folder. It **never restores** and never touches
`WTF` or `AddOns`. A remote backup with the same name, size and SHA-256 as
a local one is skipped. The local copy always wins: a remote backup with
the name of a local one but different content stays on the remote and is
reported as `Conflict:`. The last line is always
`Background sync: pushed N, downloaded M, conflicts K.`

### `archivum cloud`

Account on an [archivum-cloudsync](https://github.com/ItemRaro/archivum-cloudsync)
server (self-hostable). Signing in makes it the sync remote by itself (see
[sync](sync.md)) and syncs the settings once (`archivum settings sync`).

- `archivum cloud signup <username> [--server URL] [--invite CODE] [--email E]`
- `archivum cloud login <username> [--server URL]`

  The server lists the session under this PC's name (`archivum device set
  --name`, window: Settings > This PC; default = the host name). There is
  no separate name at sign-in.
- `archivum cloud use`: the step that runs after every sign-in, by hand (the
  account becomes the sync remote, settings synced once). A synced-folder
  remote stops being used (nothing in it is deleted); for a Drive/Syncthing
  folder use the copy folder (`archivum config copy-dir`).
- `archivum cloud status`: server, user, device and storage used.
- `archivum cloud devices [--remove ID]`: signed-in PCs; `--remove` signs one out.
- `archivum cloud logout`

The password is read as one line from standard input (for scripts:
`printf '%s\n' "$PW" | archivum cloud login alice`); the window will have a
password field. Backups are encrypted on your PC: the password derives the
key, so the server can't read them, and the first sign-in on each PC needs
the password. Sign-up prints a **recovery key** once; without it a forgotten
password means nobody can decrypt your cloud backups. In the Wails window
the same is under **Settings > Cloudsync**, with a password field. The server address
must be `https://` (plain `http://` only for `localhost`). This PC keeps
the session token and the decrypted data key in `cloudsync.json` next to
`config.json`, readable only by you; the password is never stored.

### `archivum device [show | --json | set [--name N] [--comment C] | forget <id>]`

This PC's identity for sync. archivum makes a random **device id** once
(stored in `config.json`) and every backup it uploads carries it, so
backups can be told apart by PC even after you sign out and in again
(the server's sign-in sessions change on every login; the device id
doesn't). The name defaults to the host name; the comment is free text
(e.g. "living room PC").

- `archivum device`: this PC's name, id and comment; with a Cloudsync remote
  also the account's PCs (last seen, number of backups, comment).
- `archivum device set --name "Gaming PC" --comment "living room"`: changes
  them (with Cloudsync, the account's list too). A new name also renames
  this PC's Cloudsync session when signed in; a server older than
  archivum-cloudsync 0.3.0 can't do that, so the session keeps its old name
  until the next sign-in (the command says so).
- `archivum device forget <id>`: removes another PC from the account's list;
  its backups stay.
- `archivum device --json`: the same as JSON for scripts (`this`, `cloud`,
  `devices`, `legacy` = backups uploaded before device ids). If the account
  can't be read (offline, signed out), `cloudErr` says why and the command
  still succeeds.

In the window: Settings > **This PC** edits the name and comment and lists
the account's PCs with **Forget**.

Every backup also records the PC that made it (device id + name, inside the
archive). `archivum list` has a PC column (`this` = this PC),
`archivum show <ref>` prints `PC: <name> (this PC | another PC)`,
and in the window's game card backups from other PCs carry a "from <name>"
tag plus a "Show backups from" filter (all PCs / this PC / each PC). Backups
made before this have only the host name, so they count as this PC's when
the host name matches.

### `archivum settings [show | push | sync | pull [--as <device id>]]`

Keeps archivum's settings in the Cloudsync account, inside the same
encrypted list as the backups (the server can't read them). Needs
Cloudsync as the remote. They are synced by themselves right after you
sign in, and pushed every time the window app quits (Quit in the tray, or
closing the window when there is no tray); there are buttons for doing it
by hand too.

The rule: **everything is shared except where each PC's games are.**

- Shared by every PC: language, keep counts, sync interval, side menu
  (full or compact) and the copy folder. The copy folder is kept once per
  operating system (a Windows folder means nothing on Linux), and a PC
  only uses it if it works there: an absolute path whose folder, or at
  least its parent folder, exists, and that isn't the main backup folder.
  Otherwise that PC keeps its own copy folder and says why.
- Per PC (keyed by the device id), never applied on another PC: the
  registered games (exe path, launcher command). Only `pull --as` (this
  PC IS that PC, after a reinstall) takes them.
- Not settings, so never synced: the sync pause switch, the curseforge://
  link switch and "Start with the system" (they are entries of this PC's
  system), the device id.
- Never uploaded: the session, the password, the recovery key.

Commands:

- `archivum settings`: what the account has (shared + each PC's section).
- `archivum settings push`: saves this PC's settings (shared + own section).
- `archivum settings sync`: the sign-in step. If the account already has
  shared settings, they are applied here and only this PC's section is
  saved; if it has none, this PC's become the account's. A PC with no game
  registered yet (fresh install) only takes the shared settings and isn't
  added to the account's PCs, so you can still say which PC it is.
- `archivum settings pull`: applies the shared settings here.
- `archivum settings pull --as <id>`: after a reinstall, "this PC is that
  PC": adopts its device id, name and comment (new backups count as that
  PC's) and its games (and an older client's backup folder as the copy
  folder when the account has none for this system). Every game path is checked again
  like `archivum add`; a game that isn't at that path on this PC is
  reported and skipped (add it again or use Detect).

In the window: Settings > **This PC** has **Save settings to the account**
(= push), **Apply the account's settings** (= pull) and, on every other
PC of the account, **This PC is this one** (= pull --as, asks first).

With Cloudsync the device list lives inside the encrypted backup list, so
the server never sees names, comments or ids. `archivum cloud devices` is
something else: the server's sign-in sessions.

## Information

### `archivum status`

For one game, shows:

- the exe, WTF and backup paths;
- whether the game is running right now;
- accounts and character count;
- when the last manual backup was made and whether WTF has changed since;
- how many addons are installed; which addons the last backup expects that
  are missing or older now; and which were installed since. See
  [checking addons](restore.md#checking-addons).

### `archivum addons`

Lists installed addons, read from their `.toc` files: folder, version,
CurseForge project ID (when the author included one) and title. `Blizzard_*`
folders are skipped.

`--compare <latest|N|file>` compares a backup's addon list with what is
installed: how many are missing, need an update or are fine, then the list
(addons made of many folders are shown once; the counts are addons too,
with the folder count in parentheses when it differs). Handy after reinstalling the
game, before or after restoring:

```sh
archivum addons --compare latest
```

### `archivum addons install [-g game] <file.zip | link> [--yes] [--dry-run] [--queue] [--any-version]`

Installs an addon from a `.zip` you downloaded, or straight from a
CurseForge download link:

- `https://www.curseforge.com/api/v1/mods/<mod id>/files/<file id>/download`
  (works without a CurseForge API key; it redirects to forgecdn.net), or
- a file link on `forgecdn.net`, e.g.
  `https://mediafilez.forgecdn.net/files/9951/88/EllesmereUI-v10.0.zip`.

Links must be `https` and stay on `www.curseforge.com` / `*.forgecdn.net`
on **every** redirect; anything else is refused before a byte is
downloaded. The download is capped at 256 MiB, goes into
`downloads/` in archivum's data folder and is deleted after the install
(or after the zip copy went into the queue). The CurseForge **Install**
button's page link (`/wow/addons/<name>/install/<file id>`) does not work:
it has no mod id and only opens in a browser -- use the download link,
download the zip and pick the file, or let archivum take the Install
button's `curseforge://` links (see
[`archivum curseforge-links`](#archivum-curseforge-links-status--on--off)).
A `curseforge://` link (with an addon id and a file id) is accepted here
too. `archivum addons download <link>` only
downloads and prints the local path (the window uses it: one download,
then preview and install from the file; those downloads are removed after
a day).

The whole zip is checked before anything is written:

- every top-level entry must be a folder with its own `.toc`
  (`<Folder>.toc` or `<Folder>_<flavor>.toc`); loose files, `Blizzard_*`
  and hidden folders are refused;
- no absolute paths, no `..`, no backslashes, no symlinks or special
  files, no names that are invalid or collide on Windows;
- at most 20 000 entries, 256 MiB per file and 1 GiB in total (the real
  unpacked size is enforced too, not just what the zip declares).

Files are unpacked into a temporary folder next to `AddOns` and then moved
into place. Folders that are already installed are only replaced after you
confirm (or with `--yes`), and the old ones are **moved** to
`Interface/archivum-trash/<time>/`, not deleted (only `config trash-days`
empties old trash folders). `--dry-run` only shows
what would be installed. Like every addon change, the install goes
through the [queue](#archivum-addons-queue--g-game---remove-id---run):
with the game closed it runs right away and prints each step; with the
game open it waits for the game to close. `--queue` only queues it. In WTF only archivum's addon list
(`WTF/archivum/addons.json`) changes: it records where each installed
folder came from (zip name and SHA-256, CurseForge link and IDs, time; see
[backups](backups.md#the-addon-list-inside-wtf)). Saved addon settings are
never touched. `--source <link>` names the download link of a zip you
already downloaded (the window passes it after downloading a link); it must
be a link archivum accepts, as above.

**Game version.** Addons are installed for the game they go into: a file
made for WoW Forever into `_forever_`, a Retail file into `_retail_`, and
so on. For a CurseForge link archivum first asks CurseForge which game
versions the file is made for (no API key needed) and refuses a file whose
versions don't include the game's own `major.minor` (WoW Forever
`1.60.x`, Classic Era `1.15.x`, Retail `12.x`...). Such a file is never
installed without asking: in a terminal archivum warns and asks, before
downloading it:

```
warning: Details-71.zip is made for WoW 1.15.9, not for this game (forever 1.60.1.71139); it may not work or may cause errors.
Install it anyway? [y/N]
```

`y` installs it; anything else (or Enter) installs nothing. Without a
terminal (scripts) and with `--dry-run` there is no question; it is refused:

```
error: Details-71.zip is made for WoW 1.15.9, not for this game (forever 1.60.1.71139); pick the file for your game version, or add --any-version to install it anyway
```

`--any-version` installs it anyway without asking. When CurseForge can't say (offline,
the site changed, or a zip you picked yourself), archivum reads the
addon's own `.toc` files instead: every `.toc` of a folder the game could
load (`Name.toc`, `Name_Vanilla.toc`, ...) lists `## Interface` numbers,
and a folder needs at least one for the game's `major.minor` (WoW Forever
1.60 = `160xx`, Retail 12.0 = `1200xx`). Otherwise archivum asks the same
way, or refuses without a terminal:

```
error: the .toc of ClassicOnly (interface 11508) is made for another game version, not for this game (forever 1.60.1.71139); get the version for your game, or add --any-version to install it anyway
```

A zip whose `.toc` files list no interface can't be checked: archivum
installs it and says so. The file's name, date and game versions (from
CurseForge) are saved in the addon list, with the game it was installed
for. In the window, such an addon opens a warning that explains why, with
an **Install anyway** button.

### `archivum curseforge-links [status | on | off]`

The **Install** button on the CurseForge site opens a `curseforge://` link,
normally in the CurseForge app. `on` makes archivum the handler of those
links for your user (opt-in; also in the window under Settings > Addons):

- Linux: a hidden menu entry `archivum-curseforge.desktop` in
  `~/.local/share/applications` and the `x-scheme-handler/curseforge`
  default in `~/.config/mimeapps.list` (the file `xdg-mime` writes);
- Windows: the `HKCU\Software\Classes\curseforge` registry key.

The handler that was set before is saved in `config.json` and given back
by `off` (if you picked another app meanwhile, `off` leaves it alone).
Clicking Install then starts `archivum --open-uri <link>` -- or hands the
link to the archivum that is already running -- and the window opens
Addons > Install with the link: it downloads the file
(`https://www.curseforge.com/api/v1/mods/<addon id>/files/<file id>/download`)
and shows the usual preview and confirmation; nothing is installed without
your OK, and while the game runs it goes to the queue. The exact form of
CurseForge's links is not documented: archivum takes any `curseforge://`
link with a numeric `addonId` (or `projectId`/`modId`) and `fileId`, and
shows each received link in the output panel -- include that line if an
install from a link fails.

### `archivum addons queue [-g game] [--remove <id>...] [--run]`

Every addon change -- `install`, `update`, `match-backup`, `uninstall`,
and the same buttons in the window -- goes through this queue, whether the
game runs or not. With the game closed the command runs the queue right
away; with the game open nothing is written into `AddOns` and the queue
runs the moment the game closes. `--queue` on those commands only queues.

- A zip you picked is checked as above and a **copy** goes into
  archivum's data folder (`~/.local/share/archivum/queue/` or
  `%LOCALAPPDATA%\archivum\queue\`), never into AddOns/WTF. If it would
  replace installed folders, you confirm that when queueing.
- Updates and backup matches are queued as their CurseForge link and
  **downloaded when the item runs** (no network work while you play).
- The same change is not queued twice (same zip, same link, same folders
  to remove): `Already queued (id ...)`.

When the game closes, the tray app sees it at once (it waits on the game's
process instead of checking it every 30 seconds), takes the game-exit
backup (the rollback point), runs the queue, then syncs, and tells you the
result. Each item is checked again right before it is installed (SHA-256
of the copy, the whole zip, the game version). If the game opens again
midway it stops and the rest stays queued; a failed item stays in the
queue with the reason. The queue survives restarts.

A run prints every step:

```
Addon queue of forever: 2 item(s).
[1/2] Update DialogKey 1.2.62 -> DialogKey-1.2.63
  downloading from CurseForge (project 1093429, file 7316021)
  downloaded DialogKey-1.2.63.zip (312.4 KiB)
  zip checked: 1 addon folder(s), 14 files, 1.1 MiB unpacked
  CurseForge file: DialogKey-1.2.63.zip, updated 2026-12-08, for WoW 1.60.1
  DialogKey: 1.2.62 -> 1.2.63
  Installed: DialogKey
  Old folders moved to: .../Interface/archivum-trash/2026-12-10_140102Z
  done in 1.3 s
[2/2] Uninstall Grid
  Moved to .../Interface/archivum-trash/2026-12-10_140103Z: Grid
  done in 0.0 s

Queue finished in 1.4 s: 1 updated, 1 removed.
Install queue: installed 2, failed 0.
```

With no options it lists the game's queue (id, time, what it does,
folders, zip or link, last error). `--remove <id>` drops items (and
deletes their copies); `--run` runs the queue now (game closed). The last
50 finished items are kept in `history.json` next to the queue (the
window's Queue page shows them).

### `archivum addons outdated [-g game] [--json] [--refresh] [--offline] [--backup ref]`

Asks CurseForge, for every installed addon, which is the newest **release**
(not beta/alpha) made for this game's version (the same major.minor as the
game build, e.g. 1.60 for WoW Forever) and compares it with what is
installed. The installed version is **always** the one in the addon's
folder in `AddOns` (its `.toc`), never a version archivum remembers: an
addon changed by hand or by another tool shows its real version. No API key is needed: archivum uses the public endpoint of the
CurseForge site, one request per addon, a few at a time. If CurseForge
doesn't answer, that addon just shows "unknown".

The CurseForge project of an addon comes from, in order: archivum's own
install record (addons installed from a CurseForge link; the project is
kept even after the folder changed), a link you set with `addons link`,
or the addon's `.toc` (`## X-Curse-Project-ID`). Addons with none of these
show "no CurseForge link". When archivum can't tie an addon to a working
CurseForge page (no project, a project id without files, or no file for
this game from an id it didn't install itself), the list ends with those
addons and how to link them.

The **BACKUP** column compares the installed version with the addon list
of your newest backup (`--backup` picks another: `latest`, a number or a
file): `= 1.2` means the same version, `1.1` another one, `-` not in the
backup. When they differ archivum looks for the CurseForge file with the
backup's version (the exact file when the backup recorded it, else a file
of the project with that version in its name) so
[`match-backup`](#archivum-addons-match-backup--g-game-namefolder----all---backup-ref---yes---queue)
can put it back.

How it compares: when archivum installed the addon from CurseForge it
knows the file, so a newer file id = update. Otherwise the `.toc`
`## Version` is compared with the version in the newest file's name
(`v1.2.62` vs `DialogKey_Numy-v1.2.63.zip` = update); when that can't be
told it says "maybe newer".

Answers are kept for 6 hours in archivum's data folder
(`addon-updates.json`). `--refresh` asks again now; `--offline` uses only
the kept answers (what the window shows when a page opens). `--json` is
for scripts.

### `archivum addons update [-g game] <name|folder>... | --all [--yes] [--refresh] [--queue] [--no-compare]`

Updates addons to the newest file found by `outdated`. Each update goes to
the queue as its CurseForge link; when the queue runs (now, or when the
game closes) the file is downloaded and installed exactly like `addons
install <link>` (zip checks, game-version check, old folders to the trash,
the install recorded in the addon list, so the next check compares by
file). `--all` updates every addon with an update available ("maybe" ones
only when named). Asks before starting unless `--yes`.

`--no-compare`: an update often adds, renames or drops an addon's folders,
so the addon then differs from the backup made before the update (the
Differences page, `status`, `addons --compare` and the Addons badge show
it, and `match-backup` would offer to go back). With `--no-compare`, once
the update is installed, its folders as installed then count as what every
backup made **before** the update expects. The backups themselves don't
change (a restore still shows and restores their real addon list), and a
backup made after the update lists the new folders anyway. Kept in
`addon-reference/<flavor>.json` in archivum's data folder. In the window
it is the **Don't compare with the previous backup after updating** box of
the Update dialogs (it remembers the last choice).

### `archivum addons match-backup [-g game] <name|folder>... | --all [--backup ref] [--yes] [--queue]`

Puts back the version of an addon that your newest backup (or `--backup`)
lists, instead of updating to the newest: for an addon whose `AddOns`
version differs from the backup's, or one the backup lists that isn't
installed. archivum needs the CurseForge file: the exact one the backup
recorded (archivum installed it), or a file of the addon's project whose
name carries that version. Without a CurseForge link it says to link the
addon first. Like updates, it goes through the queue (download when it
runs). `--all` matches every addon that differs and can be matched.

### `archivum addons link [-g game] <folder|name> <project id|link>` / `--remove <folder|name>`

Ties an addon to its CurseForge project, so `outdated` can check it and
`match-backup` can find the backup's version. Use it for addons whose
files don't name their project, or to replace a wrong or dead project id
in a `.toc` (your link wins). Give the **Project ID** shown on the addon's
CurseForge page (in "About this Project"), a
`https://www.curseforge.com/projects/<id>` link or a CurseForge download
link. Addon page links (`/wow/addons/<name>`) don't carry the id and are
refused with that hint; an id without any file on CurseForge is refused
too. The link is kept in `WTF/archivum/addons.json` (so it travels with
backups) until `--remove`. Refused while the game runs, like every write
into WTF.

### `archivum addons uninstall [-g game] <folder>... [--yes] [--queue]`

Moves the addon folders to `Interface/archivum-trash/<time>/` (undo = move
them back into `AddOns`). The addon's saved settings in WTF stay. Goes
through the queue: right away with the game closed, else when it closes.

## Settings

### `archivum copies`

Compares the main backup folder with the copy folder (`config copy-dir`).
archivum copies every new backup (made here or downloaded) into the copy
folder by itself; it never deletes or replaces anything there.

| Command | Effect |
| --- | --- |
| `archivum copies [-g game]` | How many backups exist only in the main folder / only in the copy folder |
| `archivum copies push` | Copy the missing backups into the copy folder now |
| `archivum copies import` | Bring backups found only in the copy folder (e.g. from another PC through Syncthing) into the main folder. Each one is checked like a download; broken ones are skipped. Nothing is restored |

The window has the same: Settings > Backups shows the fixed main folder,
the copy folder field and **Import backups from it**.

### `archivum config`

With no arguments, shows the config file path and the current settings.

| Command | Effect |
| --- | --- |
| `archivum config copy-dir <path\|off>` | Optional copy folder: every new backup is also copied there (see [`archivum copies`](#archivum-copies)) |
| `archivum config keep <N>` | Manual backups kept per game |
| `archivum config keep-auto <N>` | Automatic backups kept per game |
| `archivum config retention-days <N\|off>` | Keep backups for N days (1 to 3650). The keep counts then become the minimum: the newest ones of each kind always stay. `off` (default) = only the keep counts apply. See [Retention](backups.md#retention) |
| `archivum config trash-days <N\|off>` | Empty folders in `Interface/archivum-trash` older than N days after the next addon install, uninstall or queue run (never while the game runs). `off` (default) = the trash is kept |
| `archivum config language <en\|pt-BR\|auto>` | Language of the window (`auto` = system language) |
| `archivum config sync-interval <minutes\|default>` | How often the tray app syncs (5 to 1440 minutes; default 30) |
| `archivum config sync-pause <on\|off>` | Pause the tray app's automatic syncs (the game-exit backup still happens) |
| `archivum config side-menu <full\|compact>` | Window side menu with labels, or collapsed to icons (the « / » button at its bottom does the same) |
| `archivum config theme <dark\|light\|classic\|retail\|forever>` | Window colors (Settings > General > Theme does the same); `dark` is the default. Only the colors change, not the layout. Goes to the Cloudsync account with the other shared settings |
| `archivum config update-compare <on\|off>` | Default of the window's Update dialogs: `off` ticks **Don't compare with the previous backup after updating** (see [`addons update --no-compare`](#archivum-addons-update--g-game-namefolder----all---yes---refresh---queue---no-compare)); `on` (default) = compare as before |
| `archivum config notify-app <on\|off>` | The tray app's daily notice of a new archivum version (default `on`) |
| `archivum config notify-addons <on\|off>` | The tray app's daily notice of addon updates (default `on`) |
| `archivum config notify-style <archivum\|system>` | `archivum` (default) = archivum's own notice in the corner of the screen, in the window's theme; `system` = the system's notifications |

### `archivum` / `archivum gui`

With no command, opens the desktop window. Details in
[Desktop window](gui.md).

### `archivum update [check] [--json] | install`

Asks archivum's public update server
(`https://releases.archivum.occuria.com.br/updates/v1/archivum`, no account or
token; `ARCHIVUM_UPDATES_URL` picks another one, empty = off) for the newest
release and compares it with this version. `--json` prints the answer for
scripts (`current`, `latest`, `newer`, `can_apply`, `error`).

`install` downloads this system's binary (`archivum-linux-amd64` or
`archivum-windows-amd64.exe`), checks its size and SHA-256 against the
server's answer and only then replaces the running program (on Windows the
old file is kept as `archivum.exe.old` and removed the next time the
window starts; unfinished downloads older than a day are removed then
too). Files from
another host are refused. Restart archivum afterwards. Builds from source
(`version` = `dev`) are never replaced: update those with git.

In the window: **Settings > General > archivum updates** (*Check for a new
version*, then *Update to X*), and the tray's *Check for updates* also
notifies when a new version exists. After the update the window says
archivum will close and open again, counts down 10 seconds and restarts
itself on the new version (**Restart now** skips the wait, **Later** leaves
it for the next start; while an addon queue runs it doesn't restart).

While it runs (tray), archivum also checks by itself about **once a day**
(the first time two minutes after start, then a day after the previous
check, also across restarts) and shows **one notification per new
version**; it never installs anything by itself (`config notify-app off`
turns this check off; `notify-addons off` the daily addon-update notice). Nothing is checked while
the game runs or while the game-exit backup is being made. The state is
kept in `update-check.json` in archivum's data folder.

### `archivum version`

Prints the version.

## Exit codes

`0` on success, `1` on any error. Errors are printed to stderr prefixed with
`archivum:`.
