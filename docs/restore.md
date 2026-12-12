# Restoring

> 🇧🇷 [Versão em português](pt-BR/restore.md)

```sh
archivum restore <ref> [--char Name] [--addon Name[,Name...] [--conf]] [--no-conf] [--dry-run] [--yes]
archivum restore <ref> --list-addons [--json]
```

`<ref>` is `latest`, `undo`, a number from `archivum list`, or a file name or
path. See [command line](cli.md#picking-a-backup-ref).

## What happens

1. **Plan.** archivum reads the backup, works out the scope and prints what
   it will do:
   ```
   Backup:  forever_2026-11-26_150124Z.tar.gz
            2026-11-26 12:01, build 1.60.1.71139, manual, "real data test"
   Scope:   entire WTF
   Changes: 334 file(s) written, 1 file(s) not in the backup will be removed
   ```
   With `--dry-run` it stops here.
2. **Game check.** If the game is running, the restore is refused. WoW
   rewrites WTF on logout and exit, so it would overwrite what was just
   restored. See [detecting a running game](games-and-flavors.md#detecting-a-running-game).
3. **Confirmation.** It asks `Restore now? [y/N]`. Pass `--yes` to skip the
   question. `--yes` is required when stdin isn't a terminal (scripts, cron).
4. **Safety backup.** The current WTF is saved as an
   `..._auto-prerestore.tar.gz` backup. If that fails, nothing is restored.
5. **Restore.** See the scopes below.
6. **Report.** archivum prints what was restored and the name of the safety
   backup.

Changed your mind? `archivum restore undo` puts back the state from step 4.
An undo is a restore like any other, so it takes its own safety backup, and
running `undo` again swaps back.

## Scopes

| Command | What changes |
| --- | --- |
| `restore latest` | The whole WTF folder. Config files that aren't in the backup are removed; files of other types stay (see [file types](backups.md#file-types)). |
| `restore latest --no-conf` | The same, but this PC keeps its own game config: `Config.wtf` (graphics, resolution, sound) and the gamepad files. See [below](#keeping-this-pcs-game-config). |
| `restore latest --char Lylleen-Cappin` | Only that character's folder, replaced as a whole. |
| `restore latest --addon WeakAuras` | Only `WeakAuras.lua` / `.lua.bak` in every `SavedVariables` folder (account and all characters). Everything else is untouched. |
| `restore latest --addon WeakAuras --char Lylleen-Cappin` | Only that addon's file for that character. |
| `restore latest --list-addons` | Nothing: lists the addons whose settings the backup has, the choices of a custom restore. |
| `restore latest --addon Details,EllesmereUI` | Custom restore: the settings of these addons, every folder of each (EllesmereUI's modules too). Config.wtf stays. |
| `restore latest --addon Details --conf` | The same plus the backup's own `Config.wtf` and gamepad files (graphics, sound). |

`--char` accepts the name as shown by `archivum show` (`Lylleen-Cappin`),
`Realm/Name` (`91/Lylleen-Cappin`) or `Account/Realm/Name`. Matching ignores
case. If the name exists on two realms, archivum asks you to be more
specific.

## Keeping this PC's game config

Some files in WTF belong to the PC, not to you. `--no-conf` leaves this PC's
copies in place and doesn't restore the backup's:

| File | Holds |
| --- | --- |
| `Config.wtf` (and the game's `Config.wtf.*` copies) | Graphics, resolution, window mode, sound devices, client CVars |
| `GamePadConfig_*.json`, `gamecontrollerdb.txt` | Gamepad and controller setup |

Everything else is restored as usual: addon settings, keybinds, macros,
edit mode layouts, chat settings, and the `config-cache.wtf` files of the
account and characters (Blizzard syncs those to your account, so they
aren't tied to the PC). `--keep-config`, the name used in 0.1.x, still
works.

## Checking addons

Every backup records which addons were installed and their versions (see
[backups](backups.md#the-addon-list-inside-wtf)). When you restore, archivum compares
that list with `Interface/AddOns` and shows the result in the plan, before
you confirm (so `--dry-run` shows it too):

```
Addons this configuration expects, compared with Interface/AddOns:
  missing  Auctionator: not installed; backup had 354 (CurseForge 21500)
  update   Baganator: installed 860, backup had 869
  differs  Plater: installed release, backup had beta
```

- **missing**: the backup's settings for it are restored, but they only take
  effect once the addon is installed.
- **update**: the installed version is older than the one the backup was made
  with. Settings saved by a newer version may not load in an older one.
- **differs**: the versions can't be ordered (e.g. `beta` and `release`).
- Addons that are newer than in the backup, or that the backup didn't have,
  are fine and not listed. Addons made of many folders (DBM, ElvUI) are
  listed once.

`archivum status` runs the same check against the last backup, and also lists
addons installed since then.

## Why the folder is never half-written

For a full or a per-character restore:

1. The backup is extracted into a hidden staging folder next to the target
   (`.archivum-restore-*`).
2. Only when extraction has succeeded is the current folder renamed aside
   (`.archivum-old-*`) and the staging folder renamed into place.
3. Then the old folder is deleted.

Renames within a folder are atomic. If anything fails before step 2, your
WTF is untouched. If the second rename fails, the old folder is put back.

Per-addon restores replace each file atomically (write to a temp file, then
rename).

Files archivum doesn't manage, and symlinks you created inside WTF, are
copied into the staging folder too, so replacing the folder never deletes
them. If `WTF` itself is a symlink, the real folder is replaced and the
link stays.

## Untrusted archives

Every archive is treated as untrusted, because with sync it may come from
another machine or a server. Before the first file is written, the whole
archive is checked:

- Paths: absolute paths, drive letters, `..`, `:` and control characters
  are rejected.
- Size: at most 512 MB per file, 4 GB in total and 200,000 entries, so a
  damaged or hostile archive (a "zip bomb") can't fill the disk.
- Any problem stops the restore with WTF untouched.

While writing:

- Only WoW config file types are written (see
  [file types](backups.md#file-types)). Anything else is skipped and listed.
- Links and device files are never created.
- Permissions from the archive are ignored: files are written as `0644` and
  folders as `0755`, so nothing executable or setuid can be planted.

A malicious or damaged archive can't write outside WTF or drop anything but
config files into it.

## Moving your configuration to another PC

Until sync arrives (see the [roadmap](roadmap.md)), copy a backup by hand:

```sh
# on PC A
archivum backup --note "to the laptop"
# copy ~/.local/share/archivum/backups/forever/forever_2026-...tar.gz to PC B, then on PC B:
archivum restore ~/Downloads/forever_2026-11-26_173012Z.tar.gz --no-conf
```

- `--no-conf` keeps PC B's own graphics, resolution, sound and gamepad
  settings, which usually differ between a desktop and a laptop.
- The account folder in WTF is the same on every PC, so characters and
  account data land in the right place even when the game is installed in a
  different path.
- If PC B lacks some addons, or has older versions, archivum lists them
  before you confirm.

## A friend's settings

A friend can send you a backup of theirs (`archivum export`, or the
**Export...** button on a backup in the window). `archivum restore-friend
<file>` (window: a game's card > **Restore a friend's settings...**)
applies only their **account-wide addon settings** by default, written
into your own account folder: your characters, keybinds and graphics stay
yours. Optional: their `Config.wtf` (`--config`) and the folders of
characters that exist on your side too (`--characters`). The plan also
lists the addons their setup uses that you don't have or have in an older
version. Same safety as any restore: the file is checked first, a safety
backup comes first (`undo` goes back), and nothing is removed. Details:
[command line](cli.md#archivum-restore-friend-file).

## Restoring a different flavor

A backup from `retail` won't be restored into `forever` unless you pass
`--force`. SavedVariables formats differ between game versions, and mixing
them is rarely what you want.
