# archivum

The WoW Addon & Config Manager. Like the Titan archive under Ulduar, it keeps
your game's knowledge (the WTF folder: settings, keybinds, macros and every
addon's saved data) and lets you bring it back.

One static binary, no runtime dependencies. Linux (Wine/Proton) is the primary
target. The code also builds for Windows.

## Status

Phase 1 (done): local backups and restores of WTF.
Next: cloud sync between machines, then addon install/update via CurseForge.

## Quick start

    # 1. Point archivum at the game's exe (whatever your Wine prefix is)
    archivum add "/srv/games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Wow.exe"

    # optional: label backups with your BattleTag instead of the account number
    archivum add ".../_forever_/Wow.exe" --battletag Name#1234

    # 2. Back up
    archivum backup --note "before trying a new UI"

    # 3. See what you have
    archivum list
    archivum show latest

    # 4. Restore (the game must be closed)
    archivum restore latest
    archivum restore undo          # changed your mind: back to the state before the last restore

## How flavors are detected

You pass the game exe. archivum then:

- takes the folder holding the exe (`_retail_`, `_classic_`, `_forever_`, ...) as
  the flavor directory, with `WTF/` and `Interface/AddOns/` inside it.
- reads `../.build.info` for the product code (`wow`, `wow_classic_era`, `wowf`, ...)
  and the game build.
- falls back to the folder name for unknown products. `--flavor` overrides both.

## Backups

Stored in `~/.local/share/archivum/backups/<flavor>/` (change with
`archivum config backup-dir <path>`). Each one is a plain `.tar.gz`, so any
archive tool can open it:

    forever_wtf_2026-11-26_173012Z_300954433-1.tar.gz
    forever_wtf_2026-11-26_180501Z_300954433-1_auto-prerestore.tar.gz

- The time is in UTC, so sorting by name also sorts by date, on any machine.
- The last part is the account: your BattleTag if you set one, otherwise
  the WTF account folder name. Machine names are never used, so backups from
  different PCs look the same.
- Every archive holds `archivum.json` (time, game build, accounts, characters,
  addon list, content hash) plus the full `WTF/` folder.
- `archivum backup` skips the backup when nothing changed since the last one
  (use `--force` to save anyway).
- Old backups are pruned automatically: 20 manual and 10 automatic per flavor
  are kept (`archivum config keep N`, `archivum config keep-auto N`).

archivum also writes `WTF/archivum/addons.json`, the list of installed addons
(from their `.toc` files, including the CurseForge project ID when the author
provides one). The game ignores that file. Because it sits inside WTF, the
addon list travels with every backup, and after a restore archivum tells you
which addons the configuration expects but that aren't installed.

## Restores

    archivum restore <ref> [--char Name] [--addon Name] [--keep-config] [--dry-run] [--yes]

`<ref>` can be `latest` (newest manual backup), `undo`, a number from
`archivum list` (1 = newest), or a file name or path. Passing a path lets you
restore a backup copied over from another machine.

Restore rules:

- It refuses to run while the game is running. WoW rewrites WTF on logout and
  exit, which would undo the restore.
- It always takes an automatic safety backup first.
- A full restore replaces the whole WTF folder. The backup is extracted next
  to it, then swapped in with a rename. Files that aren't in the backup are
  removed, and an interrupted restore never leaves a half-written folder.
- `--char Lylleen-Cappin` restores one character's folder only.
- `--addon WeakAuras` restores only that addon's SavedVariables (account-wide
  and for every character, or for one character when combined with `--char`).
- `--keep-config` leaves the current `Config.wtf` (graphics, resolution) in
  place. Use it when moving settings between PCs with different hardware.
- Archive paths are validated, so a malicious archive can't write outside WTF.

## Other commands

    archivum status     # paths, running?, last backup, WTF changed since?, addon drift
    archivum addons     # installed addons with versions and CurseForge IDs
    archivum games      # registered games
    archivum prune --keep 5 --dry-run

## Building

    go build -o archivum ./cmd/archivum
    go test ./...
