# Restoring

> 🇧🇷 [Versão em português](pt-BR/restore.md)

```sh
archivum restore <ref> [--char Name] [--addon Name] [--keep-config] [--dry-run] [--yes]
```

`<ref>` is `latest`, `undo`, a number from `archivum list`, or a file name or
path. See [usage](usage.md#picking-a-backup-ref).

## What happens

1. **Plan.** archivum reads the backup, works out the scope and prints what
   it will do:
   ```
   Backup:  forever_wtf_2026-11-26_150124Z_300954433-1.tar.gz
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
6. **Report.** archivum prints what was restored, the name of the safety
   backup, and any addons the restored configuration expects that aren't
   installed.

Changed your mind? `archivum restore undo` puts back the state from step 4.
An undo is a restore like any other, so it takes its own safety backup, and
running `undo` again swaps back.

## Scopes

| Command | What changes |
| --- | --- |
| `restore latest` | The whole WTF folder. Config files that aren't in the backup are removed; files of other types stay (see [file types](backups.md#file-types)). |
| `restore latest --keep-config` | The same, but your current `Config.wtf` stays. |
| `restore latest --char Lylleen-Cappin` | Only that character's folder, replaced as a whole. |
| `restore latest --addon WeakAuras` | Only `WeakAuras.lua` / `.lua.bak` in every `SavedVariables` folder (account and all characters). Everything else is untouched. |
| `restore latest --addon WeakAuras --char Lylleen-Cappin` | Only that addon's file for that character. |

`--char` accepts the name as shown by `archivum show` (`Lylleen-Cappin`),
`Realm/Name` (`91/Lylleen-Cappin`) or `Account/Realm/Name`. Matching ignores
case. If the name exists on two realms, archivum asks you to be more
specific.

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
# copy ~/.local/share/archivum/backups/forever/forever_wtf_...tar.gz to PC B, then on PC B:
archivum restore ~/Downloads/forever_wtf_2026-11-26_173012Z_300954433-1.tar.gz --keep-config
```

- `--keep-config` keeps PC B's own graphics and resolution settings, which
  usually differ between a desktop and a laptop.
- The account folder in WTF is the same on every PC, so characters and
  account data land in the right place even when the game is installed in a
  different path.
- If PC B lacks some addons, archivum lists them after the restore.

## Restoring a different flavor

A backup from `retail` won't be restored into `forever` unless you pass
`--force`. SavedVariables formats differ between game versions, and mixing
them is rarely what you want.
