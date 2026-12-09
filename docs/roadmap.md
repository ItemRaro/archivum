# Roadmap

> 🇧🇷 [Versão em português](pt-BR/roadmap.md)

The order follows what matters most: first a configuration that can't be
lost, then the same configuration on every PC, then addon management.

## ✅ Phase 1: local backup and restore (0.1.0)

Detecting the game from its exe, `.tar.gz` snapshots, restores of everything,
one character or one addon, safety backups with `undo`, the running-game
check, the addon list inside WTF, retention.

## Phase 2: sync between machines

Goal: play on the desktop, pick up the laptop, and find the same addon
settings there, without copying files by hand. Details in
[sync.md](sync.md).

**Done:**

- **Synced folder** (0.4.0): any folder kept in sync by something else
  (Syncthing, the Google Drive/Dropbox/OneDrive desktop apps, a NAS share,
  an rclone mount). `remote`, `push`, `pull`, `sync`.
- **archivum-cloudsync** (0.6.0-beta), our own sync server in a separate
  project that anyone can host: account and password, one revocable
  session per PC, end-to-end encryption (the server only stores
  ciphertext). Signing in from the window or the CLI makes it the sync
  target.
- **Automatic sync in the tray app**: every interval it sends new backups
  and downloads the other PCs' ones. It never restores by itself and does
  nothing while the game runs; when the game closes it backs up, installs
  the queued addons, then syncs.
- **The same settings on every PC**: archivum's own settings go to the
  Cloudsync account too (shared ones, plus each PC's game folders).
- **PC identity**: every backup records the PC that made it; Settings >
  This PC lists the account's PCs.
- `archivum sync` only restores after showing the plan and asking, keeps
  this PC's `Config.wtf` (graphics), and stops when both sides changed.

**Still planned:**

- `archivum launch` (start the game through archivum: offer a newer backup
  before, back up and sync after) and `archivum watch`.
- `Config.wtf` sync as an opt-in.
- More backends: WebDAV, S3-compatible storage, an rclone passthrough, then
  Dropbox, OneDrive and Google Drive sign-in.

## Phase 3: addons through CurseForge

**Done:**

- Install an addon from a `.zip` or a CurseForge download link, also with
  the **Install** button on the CurseForge site (`curseforge://` links open
  in archivum). Every zip is checked before anything is written; replaced
  folders go to an archivum trash (emptied only if you set a trash
  retention in days).
- An install queue while the game runs, installed when it closes (after
  the automatic backup).
- Update checks without an API key (newest release for the game's
  version, by archivum's install record, the `.toc` project id or a link
  you set), one-click/one-command updates, tray notifications.
- Uninstall (to the trash), and the comparison with a backup: missing,
  outdated and extra addons, grouped by addon (also multi-folder addons
  without CurseForge IDs).

**Still planned** (needs a CurseForge API key from console.curseforge.com):

- `archivum search`, and addon images/summaries, using the CurseForge API.
- `archivum adopt`: recognize the addons you already have, through
  `## X-Curse-Project-ID` in the `.toc`, then CurseForge's fingerprint
  matching.
- After a restore or sync, install the addons the configuration expects
  (`install --missing`).
- A lock file recording which folders each CurseForge project installed.
- Limitation: some authors block third-party downloads. archivum will say so
  and skip that addon instead of working around it.

## Later

- A small TUI.
- Optional `--full` backups that include `Interface/AddOns`, for addons that
  aren't on CurseForge.
