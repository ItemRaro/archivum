# Backups

> 🇧🇷 [Versão em português](pt-BR/backups.md)

## What is backed up

The `WTF` folder of one flavor, as it is on disk. Only WoW config file
types are included (see [file types](#file-types)):

| Path in WTF | Contents |
| --- | --- |
| `Config.wtf` | Client settings: graphics, resolution, sound, CVars |
| `SavedVariables/`, `Account/SavedVariables/` | Global Blizzard data |
| `Account/<ACCOUNT>/SavedVariables/` | Account-wide addon data |
| `Account/<ACCOUNT>/bindings-cache.wtf`, `macros-cache.txt`, … | Keybinds, macros, edit mode layouts |
| `Account/<ACCOUNT>/<Realm>/<Character>/` | Per-character addon data, `AddOns.txt` (enabled addons), macros, layout |
| `archivum/addons.json` | archivum's addon list (see below) |

The addons themselves (`Interface/AddOns`, often around 1 GB) are **not**
backed up. They can always be downloaded again, while WTF (usually under
10 MB) is what you can't get back.

### File types

archivum only backs up and restores the file types WoW keeps in WTF:
`.lua` and `.bak` (SavedVariables), `.txt`, `.wtf` and `.md5` (Blizzard's
caches, keybinds, macros, layouts), `.old` (the game's rotated copies) and
`.json` (archivum's own `addons.json`). Matching ignores case.

Anything else in WTF (your own notes, files from other tools) is left out
of the backup, listed by `archivum backup` and `archivum show`, and left
where it is when you restore. A restore never deletes it.

The same rule protects you from archives you didn't make yourself: a backup
that carries a script or an executable restores only the config files, and
archivum lists what it skipped.

## File name

```
<flavor>_<YYYY-MM-DD>_<HHMMSS>Z[_auto-<reason>].tar.gz

forever_2026-11-26_173012Z.tar.gz
forever_2026-11-26_180501Z_auto-prerestore.tar.gz
```

- **Time in UTC** (the `Z`). Sorting the files by name also sorts them by
  date, and the order is the same on every machine and in every time zone.
  `archivum list` shows local time.
- **Only the game flavor and the time.** The account, characters, game
  build and your BattleTag are inside the backup (`archivum.json`, shown by
  `archivum show`).
- **No machine name.** A backup made on the ThinkPad and one made on the
  desktop have the same shape, which is what makes syncing between them
  possible later.
- `_auto-prerestore` marks the safety backups that archivum takes by itself.
- Backups made by archivum 0.1.x are named
  `<flavor>_wtf_<time>_<account>.tar.gz`. They keep working everywhere.

Backups live in archivum's fixed main folder, `<backups>/<flavor>/`:
`~/.local/share/archivum/backups/forever/` on Linux,
`%LOCALAPPDATA%\archivum\backups\forever\` on Windows (with
`ARCHIVUM_CONFIG` set: a `backups` folder next to that config file).
Cloudsync works on this folder. An optional **copy folder**
(`archivum config copy-dir <path>`) gets a copy of every new backup, for
Google Drive, Syncthing and similar apps or as an extra safety copy.
archivum only copies into it; reading from it happens only on
`archivum copies import`. An older config with its own backup folder is
migrated once: its backups are copied (and checked) into the main folder,
and that folder becomes the copy folder.

## Format

A standard gzip-compressed tar archive. It opens in Ark, File Roller,
7-Zip, Windows Explorer, or with `tar xzf`:

```
archivum.json   ← metadata, always the first entry
WTF/            ← the folder, with original timestamps
```

Gzip was chosen over zstd/xz on purpose. WTF is text and compresses about 8:1
(9.3 MB → 1.2 MB in practice), and `.tar.gz` opens natively on every OS
without extra tools.

### `archivum.json`

```json
{
  "format": 1,
  "tool": "archivum 0.1.0",
  "created": "2026-11-26T17:30:12Z",
  "kind": "manual",
  "note": "before EllesmereUI update",
  "flavor": "forever",
  "product": "wowf",
  "game_version": "1.60.1.71139",
  "accounts": ["123456789#1"],
  "characters": ["123456789#1/91/Lylleen-Cappin", "..."],
  "addons": [{"folder": "Auctionator", "title": "Auctionator", "version": "354", "curse_id": 21500}],
  "wtf_hash": "sha256 of every file's path and content",
  "files": 334,
  "machine": "occuria"
}
```

`machine` is informational only (shown by `show`). Nothing depends on it.

## The addon list inside WTF

At every backup archivum scans `Interface/AddOns/*/*.toc` and writes
`WTF/archivum/addons.json`: folder, title, version, author, interface
version, description (`## Notes`), icon (`## IconTexture`), group
(`## Group`, the main folder of a multi-folder addon) and CurseForge
project ID (`## X-Curse-Project-ID`, when the author provides it). It is a
small database of your addons: the window's addon cards are drawn from it.

- The game ignores this folder.
- Because the list is inside WTF, it travels with every backup and, later,
  with every sync. A configuration always says which addons it expects.
- Before a restore (and with `--dry-run`), and in `archivum status`,
  archivum compares this list with what is installed and warns about addons
  that are missing or older than when the backup was made. See
  [restoring](restore.md#checking-addons).
- Addons archivum installs itself (`archivum addons install`, the window's
  Addons > Install page, the install queue) also get a `source` record: how
  they were installed (`zip` or `curseforge`), the zip name, its SHA-256,
  the CurseForge download link with addon and file IDs (when installed from
  a link) and the install time. For CurseForge links it also keeps what
  CurseForge says about the file (`file_name`, `updated` = the file's date,
  `game_versions` it is made for), the game it was installed into
  (`installed_for`, e.g. `forever 1.60.1.71139`) and the addon's CurseForge
  `page`. `image` and `summary` stay empty until archivum uses the
  CurseForge API. The window shows all of it on the addon's card. A
  record stays only while the folder keeps the version archivum installed:
  an addon updated by hand or by another tool loses it.
- The file is only rewritten when the set of addons (or a record) changes.
  An untouched WTF stays byte-identical, so "nothing changed" detection
  keeps working.

## "Nothing changed"

`archivum backup` computes a hash of WTF (every file's path and content;
of archivum's own folder only `archivum/addons.json` counts, so installing
or removing addons alone is a change). If it matches the newest backup, nothing is saved:

```
Nothing changed since the last backup (forever_2026-...). Use --force to save another copy.
```

`archivum status` uses the same hash to tell you whether WTF has changed
since your last backup.

## Retention

After every backup, the oldest files beyond the limits are deleted:

- 20 manual backups per flavor (`archivum config keep N`)
- 10 automatic backups per flavor (`archivum config keep-auto N`)

The two kinds are counted separately, so a burst of restores never pushes
out your manual backups. `archivum prune --dry-run` shows what would go.

### Keeping backups for a number of days

`archivum config retention-days N` (Settings > Backups > *Keep for
(days)*) keeps backups for N days instead. The keep counts then become a
**minimum**: a backup is deleted only when it is older than N days **and**
not one of the newest 20 manual / 10 automatic. So after a long break from
the game you still have your last backups, and while you play a lot, more
than 20 backups can stay if they are recent. `off` (default) goes back to
the plain limits above.

### Addon trash

Uninstalled and replaced addons are moved to `Interface/archivum-trash`,
so you can undo. That folder is kept unless you turn on
`archivum config trash-days N` (Settings > Addons > *Addon trash*): then,
after each addon install, uninstall or queue run, trash folders older than
N days are deleted. Only the dated folders archivum made are touched.

Both settings go to the Cloudsync account with the other shared settings.

## Doing it by hand

Everything archivum writes is standard, so you never depend on it to read
your data:

```sh
tar tzf forever_2026-11-26_173012Z.tar.gz | head          # list
tar xzf forever_2026-11-26_173012Z.tar.gz -O archivum.json # metadata
tar xzf forever_2026-11-26_173012Z.tar.gz -C /tmp/inspect  # extract
```
