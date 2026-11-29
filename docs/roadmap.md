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
settings there, without copying files by hand. Setup should be as easy as
signing in to Google Drive, because archivum will be public.

Planned design (details in [sync.md](sync.md)). **Shipped in 0.4.0:** the
synced-folder backend with `remote`, `push`, `pull` and `sync`.

- **Storage backends behind one interface** (list, upload, download,
  delete), plus a remote manifest with checksums so a half-synced file is
  never offered. You pick the backend; archivum doesn't care which. Order:
  1. **Synced folder.** Any folder kept in sync by something else
     (Syncthing, the Google Drive/Dropbox/OneDrive desktop apps, a NAS
     share, an rclone mount).
  2. **archivum-cloudsync**, our own sync server, in a separate project
     that anyone can host. Account and password, one revocable token per
     device, end-to-end encryption (the server only ever stores ciphertext).
     Reachable over the internet or only through a private tunnel
     (WireGuard, Tailscale, Twingate, Pangolin).
  3. Later: WebDAV, S3-compatible storage, an optional rclone passthrough,
     then Dropbox, OneDrive and Google Drive sign-in.
- **New backups are noticed, never applied on their own.** Every command
  reports a newer backup from another machine. `archivum launch` (start the
  game through it) offers to apply one before the game starts and backs up
  and pushes after it exits. An optional `archivum watch` sends a desktop
  notification.
- **`archivum sync`** = push the newest local snapshot if it's newer, or pull
  the newest remote one if that's newer. Each machine remembers the snapshot
  it last synced from (its base). Two machines diverge when both changed
  since the base. archivum then stops, shows both sides (when, which
  machine) and asks which one wins. It never overwrites silently.
- **What travels:** SavedVariables, keybinds, macros, layouts, `AddOns.txt`,
  and the addon list. **What doesn't:** `Config.wtf` unless you opt in (it
  holds per-machine graphics settings), and WoW's own `*.old` and
  `cache.md5` files.
- Identity across machines is the flavor plus the WTF account folder. These
  are already the keys used in backup names, so no migration is needed.

## Phase 3: addons through CurseForge

- `archivum search`, `install`, `uninstall`, `update`, `list`, using the
  CurseForge API (needs an API key from console.curseforge.com).
- A lock file records which folders each CurseForge project installed, so
  uninstalling is clean even for addons that ship many folders (DBM,
  EllesmereUI).
- Every update or uninstall takes an automatic backup first.
- `archivum adopt` recognizes addons you already have, first through
  `## X-Curse-Project-ID` in the `.toc`, then through CurseForge's
  fingerprint matching.
- After a restore or sync, `archivum install --missing` installs the addons
  the configuration expects.
- Limitation: some authors block third-party downloads. archivum will say so
  and skip that addon instead of working around it.

## Later

- Process detection on Windows.
- A small TUI.
- Optional `--full` backups that include `Interface/AddOns`, for addons that
  aren't on CurseForge.
