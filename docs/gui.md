# Desktop window

> 🇧🇷 [Versão em português](pt-BR/gui.md)

Run `archivum` with no arguments (or double-click it) and a window opens.
It does everything you need day to day: register the game, back up, look
at your backups, restore one, delete old ones. Every button runs the same
code as the matching [command](usage.md) and shows the same messages in
the **Output** panel at the bottom, so the two never disagree.

```sh
archivum          # opens the window
archivum gui      # same thing
archivum status   # any command still works from a terminal
```

On Windows the release binary is a GUI program: double-clicking it doesn't
open a console. Commands typed in `cmd` or PowerShell still print there;
the prompt can come back before the output, so press Enter once if it
looks stuck.

## Language

The flag button in the top-right corner shows the language a click
switches TO: the Brazilian flag while the window is in English, the US flag
while it is in Portuguese. The window
changes right away, no restart, and the choice is saved in `archivum.json`.
Until you pick one, archivum follows the system language (any Portuguese
locale gives pt-BR, everything else English). From a terminal:

```sh
archivum config language pt-BR   # or: en, auto
```

The window is translated; the output of the commands (the **Output** panel
and the **Status** pane) is still in English for now.

## Games

The first page lists the registered games: name, flavor, build, how many
backups there are, the last manual backup, and whether the game is
running. **Open** goes to the game's page. With no game registered yet,
the page sends you to **Settings**.

## A game's page

- **Back up now**, with an optional note. Same as `archivum backup --note`.
- **Backups**, newest first: date, kind (manual or `auto:...`), build, size
  and note. Each one has **Restore** and a red delete button.
- **Status** on the right: the output of `archivum status` (paths, last
  backup, whether WTF changed since, missing or outdated addons).
- **Refresh** reloads the page.

The page has two tabs: **Backups** (the list above) and **Addons**.

### Addons tab

Pick a backup (the newest is selected) and the tab compares the addons it
had with the `Interface/AddOns` folder of this install:

- **Missing**: in the backup, not installed. Each has a link to its
  CurseForge page (or a CurseForge search when the addon's `.toc` has no
  project ID).
- **To update**: installed version / backup version, when the installed one
  is older or can't be compared.
- **Installed**: already there, same or newer version.
- **Installed, not in this backup**.

Addons made of many folders (DBM, ElvUI...) are shown once, with the folder
count. Use it after reinstalling the game to see what to install before
restoring. Same as `archivum addons --compare`.

**Restore** first shows the plan, the same text as `archivum restore
--dry-run`, in a dialog. Tick **Keep this PC's Config.wtf** to keep this
machine's graphics, sound and keybind mode (`--no-conf`); the plan is
recomputed. **Restore now** runs it; as always, archivum takes a safety
backup first, so `archivum restore undo` (or restoring the `auto:undo`
backup) goes back.

The delete button asks before removing the backup file. The backup is
picked by its file name from the game's own backup list, never by a path.

## Settings

- **Registered games**, each with **Forget** (`archivum forget`: only the
  registration goes; the game and the backups stay).
- **Add a game**: type or **Browse...** to the game's `Wow.exe` and click
  **Add** (`archivum add`). **Find** searches the folder you typed (or the
  folder of the exe), the usual Wine, Lutris, Bottles, Steam and Windows
  locations, and the folders of the games you already have, then lists
  what it found with an **Add** button each.
- **Backups**: the backup folder and how many manual and automatic backups
  to keep per game. **Save** runs `archivum config` for each changed value.

## While the game is running

Backup and restore are refused while the game is running, with the
reason in a dialog: WoW writes your settings when it exits, so a backup
would miss the latest ones and a restore would be overwritten.

## Long operations

Backups and restores run in the background behind a small progress dialog,
so the window keeps redrawing. Only one runs at a time.

## The web UI

`archivum ui`, the browser page from 0.3.0, still works but is deprecated:
the window replaces it, and it will be removed in a later release. See
[ui.md](ui.md).
