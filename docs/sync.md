# Sync between machines

> 🇧🇷 [Versão em português](pt-BR/sync.md)

> **Status:** the synced-folder and the archivum-cloudsync backends work
> end to end: `remote`, `push`, `pull` and `sync`
> ([command line](cli.md#sync)), new-backup notices and the base in
> `state.json`; in the window, Settings > Cloudsync and the tray app's
> automatic sync ([window](gui.md)). Still planned: `archivum launch`,
> `archivum watch`, `sync_config_wtf`.

The goal from the [roadmap](roadmap.md#phase-2-sync-between-machines):
play on one PC, sit down at another, and get the same addon settings
there, without copying files by hand and without archivum ever overwriting
anything on its own.

## The idea in one paragraph

archivum already makes self-contained backups (`.tar.gz` with an
`archivum.json` inside). Sync just moves those backups to a shared place,
the **remote**, and back. Each machine remembers which backup it last
synced from, its **base**. Comparing the base with what's on this PC and
what's on the remote tells archivum whether to send, offer, or stop and
ask. Restoring is still the normal [restore](restore.md), with its plan
and safety backup.

## Remotes

A remote is one of several **backends** behind the same four operations:
list, upload, download, delete. There are two:

- **Synced folder**: any folder that something else keeps in sync
  (Syncthing, the Google Drive / Dropbox / OneDrive desktop apps, a NAS
  share, an rclone mount). archivum only reads and writes files there.
- **archivum-cloudsync**: an account on an
  [archivum-cloudsync](https://shiva.ddns.net/aerona-bot/archivum-cloudsync)
  server (self-hostable), end-to-end encrypted. See
  [below](#archivum-cloudsync-backend).

WebDAV, S3 and others may come later.

### Layout of a synced folder

```text
<folder>/
  forever/
    forever_2026-11-29_051200Z.tar.gz
    forever_2026-11-29_051200Z.tar.gz.json   <- checksum record
  retail/
    ...
```

One subfolder per game flavor, the same file names as the local backup
folder, and next to every backup a small JSON **checksum record**:

```json
{
  "format": 1,
  "key": "forever/forever_2026-11-29_051200Z.tar.gz",
  "size": 1214332,
  "sha256": "9f2c…",
  "machine": "desktop",
  "uploaded": "2026-11-29T05:12:03Z"
}
```

Why one record per backup and not one index file for the whole folder:
two machines that upload at the same time never edit the same file, so
the sync tool never has to resolve a conflict (Syncthing would otherwise
create `.sync-conflict` copies, and Drive apps a "(1)" copy).

### Half-synced files are never offered

Sync tools copy files in any order and in pieces. So:

- On upload, archivum writes the backup first, then the record. Both are
  written to a hidden temporary name, flushed to disk and renamed, so
  neither ever appears half-written on this machine.
- A backup is listed only when its record is valid **and** the backup file
  has exactly the recorded size.
- On download, the file is copied to a temporary name while its SHA-256 is
  computed. Only if the size and checksum match the record is it renamed
  into the local backup folder. Otherwise nothing is left behind and
  archivum says the backup is probably still syncing.
- The downloaded archive then goes through the same checks as any other
  backup before a restore (allowed file types only, no links, no paths
  leaving WTF, size limits; see [restore.md](restore.md)).

### Everything from a remote is untrusted

A shared folder can contain anything. archivum only accepts keys of the
form `<flavor>/<backup name>` where the backup name parses and belongs to
the same flavor, so a record can't point outside the folder. Records that
are symlinks, too big, of an unknown format, or with a bad size or
checksum are skipped. Unknown files in the folder are ignored, never
deleted.

The synced folder is yours, so the backups are stored there as they are
(not encrypted). The archivum-cloudsync backend encrypts on the client
before upload; the server only ever sees ciphertext.

## archivum-cloudsync backend

Sign in once with `archivum cloud login` (or `cloud signup`; see
[command line](cli.md#archivum-cloud)): signing in makes the account the
remote by itself (`archivum remote set cloud` does the same by hand). From
then on `push`, `pull`, `sync` and `remote show` work exactly
as with a synced folder.

- Every backup is sealed on this PC with the account's data key (derived
  from your password; AES-256-GCM in 64 KiB chunks, the last chunk marked
  so a cut-off file doesn't open). The server stores only that ciphertext
  under an id it hands out.
- The list of backups (names, sizes, SHA-256, which PC uploaded) is one
  **encrypted manifest** on the server. The server can't read or edit it
  without the data key being noticed. It carries a counter that only goes
  up; each PC remembers the highest one it has seen (in `cloudsync.json`)
  and refuses an older list, so a server can't silently roll the account
  back or hide new backups.
- Two PCs writing at once: the manifest is replaced only if it hasn't
  changed since it was read (`If-Match`); otherwise archivum reads the new
  one and tries again.
- Downloads are decrypted into a temporary file and kept only when every
  chunk authenticates and the size and SHA-256 match the manifest. A
  changed byte on the server means the download fails and nothing is left
  behind. Then the backup goes through the usual restore checks.
- If uploading the manifest fails after the backup itself was uploaded,
  the orphan upload is deleted again.

## What travels

- Manual backups. Automatic safety backups (`_auto-prerestore`) stay on the
  machine that made them.
- Everything a backup already holds: SavedVariables, keybinds, macros,
  layouts, `AddOns.txt`, the addon list.
- `Config.wtf` and the other per-machine files (graphics, sound, gamepad;
  the same set `restore --no-conf` keeps) are inside the backup but are
  **not** applied when restoring a backup made on another machine, unless
  you turn on `sync_config_wtf` in the config.

## Commands

`remote`, `push`, `pull` and `sync` are available now.

| Command | What it does |
| --- | --- |
| `archivum remote set folder <path>` | Use a synced folder as the remote. |
| `archivum remote set cloud` | Use the signed-in archivum-cloudsync account as the remote. |
| `archivum remote show` | Show the remote and what's on it for each game. |
| `archivum push [backup]` | Upload the newest (or the named) manual backup. |
| `archivum pull [backup]` | Download the newest (or the named) remote backup into the local backup folder. Doesn't restore. |
| `archivum sync` | Decide by the table below. |

Every command also prints a one-line notice when the remote has a backup
newer than this machine's base.

### What `archivum sync` decides

"Local changed" means the WTF folder differs from the base: archivum
compares a hash of the game files, without `Config.wtf` and the other
per-machine files, with the one stored in the base (new graphics settings
are not a reason to sync). "Remote changed" means the newest backup on the
remote is not the base.

| Local changed | Remote changed | Result |
| --- | --- | --- |
| no | no | Up to date. |
| yes | no | Back up if needed, push, the new backup becomes the base. |
| no | yes | Download the remote backup and show its restore plan. Restoring needs your confirmation (or `archivum restore`). |
| yes | yes | **Diverged.** Shows both sides (time, machine, characters) and stops. `sync --keep local` pushes this PC's state, `sync --keep remote` downloads and restores the remote one (with the usual safety backup). |

It never restores without asking. A PC that never synced, with backups
already on the remote, counts as diverged: you choose with `--keep`.
`archivum launch` (planned) runs the same check before starting the game
and pushes after it exits.

### Per-machine state

The base lives next to the config, in `state.json`: per flavor, the key
of the last backup synced and that hash of WTF right after the sync. It's
recorded after a `push` of a backup that matches WTF and after a full
restore of a backup that's on the remote. It's per machine and never
travels.
