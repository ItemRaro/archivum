# Desktop window

> 🇧🇷 [Versão em português](pt-BR/gui.md)

Run `archivum` with no arguments (or double-click it, or use the menu entry
the installer adds) and a window opens. It does everything you need day to
day: register the game, back up, restore, compare and install addons,
sync with Cloudsync. Every button runs the same code as the matching
[command](cli.md) and shows the same messages in the **Output** panel at
the bottom, so the two never disagree.

```sh
archivum          # opens the window
archivum gui      # same thing
archivum --tray   # starts hidden in the system tray
archivum status   # any command still works from a terminal
```

On Windows the release binary is a GUI program: double-clicking it doesn't
open a console. Commands typed in `cmd` or PowerShell still print there;
the prompt can come back before the output, so press Enter once if it
looks stuck. On Linux the window needs GTK 3 and WebKitGTK 4.1 (see
[installation](installation.md)).

![archivum window: Games](img/gui-games.png)

## Layout

- **Top tabs**: **Games**, **Addons**, **Settings**.
- **Side menu** on the left: the pages of the current tab, each with an
  icon. The **«** button at its bottom collapses it to icons only (the
  tooltip still says the name); **»** opens it again. The choice is saved.
- **Red marks** point at things that need you: a dot on the **Addons** tab
  when the installed addons differ from the newest backup or installs are
  waiting in the queue, and a number on the **Differences** and **Queue**
  icons.
- **Flag** in the top-right corner: the language a click switches TO (the
  Brazilian flag while the window is in English, the US flag while it is in
  Portuguese). It changes at once, no restart, and is saved. Until you pick
  one, archivum follows the system language (any Portuguese locale gives
  pt-BR, everything else English). From a terminal:
  `archivum config language pt-BR` (or `en`, `auto`).
- **Output** panel at the bottom: what each action printed. The window is
  translated; the command output in this panel is still in English.

## Games

**My games** lists the registered games as cards: the game's icon (taken
from its own `Wow.exe`), name, flavor, build, number of backups, last manual
backup and whether the game is running. **Details** opens the card:

- **Back up now**, with an optional note (`archivum backup --note`).
- **Open Battle.net**: runs the launcher command shown below it. On Linux
  archivum finds the Lutris entry whose Wine prefix holds the game
  (`lutris lutris:rungame/<slug>`); on Windows it uses `Battle.net.exe`. It
  opens Battle.net, where you press Play. Edit the command if yours
  differs; empty it to detect again (`archivum launcher`).
- **Restore a friend's settings...**: pick a backup file a friend sent you;
  by default only their account-wide addon settings are applied, Config.wtf
  and character settings only when you tick them
  ([restore-friend](cli.md#archivum-restore-friend-file)).
- **Backups**, newest first: date, kind (manual or `auto:...`), build,
  size, note and the PC it came from, with a **Show backups from** filter.
  Each row has **Restore**, **Restore addons...**, **Export...** (save a
  copy elsewhere, e.g. for a friend) and **Delete**.

**Restore** first shows the plan, the same text as `archivum restore
--dry-run`. Tick **Keep this PC's graphics and sound settings** to keep
this machine's Config.wtf (graphics, sound, keybind mode; `--no-conf`); the plan is recomputed.
**Restore now** runs it; as always, archivum takes a safety backup first, so
`archivum restore undo` (or restoring the `auto:undo` backup) goes back.
Backups are picked by file name from the game's own list, never by a path.

**Restore addons...** brings back only some addons' settings: archivum
reads the backup and lists the addons whose settings it has (an addon made
of many folders is one line; addons that weren't installed then and the
game's own Blizzard interface are listed apart). Mark the ones you want
(**Mark all** / **Unmark all**), leave **Keep this PC's graphics and sound
settings** ticked or untick it to bring the backup's Config.wtf back too,
and **Continue**: the plan and **Restore now** follow as usual, safety
backup included (`archivum restore --addon ... [--conf]`).

**Add game** registers a game: type or **Browse...** to the game's
`Wow.exe` and click **Add** (`archivum add`). **Find** searches the folder
you typed, the usual Wine, Lutris, Bottles, Steam and Windows locations and
the folders of the games you already have, then lists what it found with an
**Add** button each. The registered games are listed there too, each with
**Forget** (only the registration goes; the game and the backups stay).

## Addons

With more than one game, pick the game at the top.

- **Manage**: the installed addons, one card per addon (addons made of many
  folders, like DBM, EllesmereUI or Polestar, are shown once: folders
  sharing a CurseForge id, folders whose `.toc` names a main folder in
  `## Group` (like the game's own addon list), or named after a main folder
  by the same author). A card
  shows the addon's own icon (its `.tga`, `.png` or `.jpg` icon; a generic one otherwise, e.g. for
  `.blp` or game icons),
  title, version and description; open it for the author, how and when
  archivum installed it, the game it was installed for, the CurseForge
  file's date and the game versions it is made for, the folders, a button
  to its CurseForge page, and **Uninstall**: the folders are moved to
  `Interface/archivum-trash`
  (undo = move them back); the addon's saved settings in WTF stay.
  **Check for updates** asks CurseForge for the newest release made for
  this game's version. Each card then shows three versions: the
  **installed** one (always read from the addon's folder in `AddOns`), the
  one in your **newest backup**, and the newest on **CurseForge** (an
  **Update** tag on the card and a red number on **Manage**). **Update**
  puts the newest file in the queue; **Match backup** puts the backup's
  version back instead (when archivum finds that file on CurseForge).
  **Update all (N)** and **Match the backup (N)** at the top do it for every
  addon at once, after a confirmation that lists them. The Update dialogs
  have **Don't compare with the previous backup after updating**: an
  update often adds, renames or drops folders, so the addon would differ
  from the backup made before it; with the box ticked the updated addon
  counts as matching the older backups (they aren't changed, and the next
  backup lists the new folders). The box remembers the last choice
  ([`--no-compare`](cli.md#archivum-addons-update--g-game-namefolder----all---yes---refresh---queue---no-compare)). archivum knows an
  addon's CurseForge project when it installed it from a link or from the
  addon's `.toc`; when it can't tie an addon to a CurseForge page, the card
  says so and offers **Link to CurseForge...**, and a box at the top lists
  those addons with **Link now...**, which asks for each one in turn
  (paste the "Project ID" shown on the addon's CurseForge page, leave it
  empty to skip; **Search on CurseForge** opens the search). Answers are
  kept for 6 hours. Same as `archivum addons outdated` / `update` /
  `match-backup` / `link`.
- **Differences**: compares the addons of a backup (the newest is
  selected) with the installed ones: **Missing**, **To update**,
  **Installed** and **Not in this backup** (these can be uninstalled
  there). Open a missing addon's card for its CurseForge page (or a search
  by name) and **Install the backup's version**; a card under **To
  update** offers **Match backup**. Use it after
  reinstalling the game to see what to install before restoring. Same as
  `archivum addons --compare`.
- **Install**: choose an addon `.zip` or paste a CurseForge download link
  (`https://www.curseforge.com/api/v1/mods/<id>/files/<id>/download`).
  **Check and install...** checks the zip first (no paths outside AddOns, no
  links, size limits, every folder has its `.toc`) and shows what it will
  install or replace before anything is written. An addon made for another
  game version (by CurseForge or by its own `.toc`) opens a dialog with the
  reason; **Install anyway** goes on.
- **Queue**: every addon change (install, update, match the backup,
  uninstall) goes here first, whether the game runs or not. With the game
  closed it runs at once and this page follows it live: what waits, what
  is **in progress**, the step-by-step **log of the last run** (download,
  zip check, versions before and after, where replaced folders went, time
  taken) and the items **done recently**. With the game open the items
  wait; the moment the game closes archivum makes the game-exit backup
  (your way back) and runs them. **Remove from queue** drops one; **Run
  now** works only while the game is closed.

![archivum window: addon differences](img/gui-addons.png)

## Settings

![archivum window: Settings > General](img/gui-settings.png)

- **General**: language note, **Theme** (Dark is the default; Light,
  Classic, Retail and Forever only change colors), **Start with the
  system** (off by default; starts hidden in the tray), **Automatic sync**
  (pause, interval, last automatic sync and its error, **Sync now**),
  **Notifications** and **archivum updates** (check for a new version and
  update the program after a confirmation). **Notifications**: whether the
  daily check tells you about a new archivum version and about addon
  updates (both on by default), and how notices look: archivum's own notice
  (default) or **Use the system's notifications**; **Show a sample notice**
  shows one.
- **Backups**: the backup folder (fixed, archivum's own; Cloudsync works on
  it), the optional **Copy folder** for Google Drive, Syncthing and the
  like (archivum only copies new backups into it; **Import backups from
  it** brings backups from there), how many manual and automatic backups to
  keep per game, **Keep for (days)** (optional: then those counts are the
  minimum kept, see [Retention](backups.md#retention)), and the disk usage
  of backups, WTF and AddOns.
- **Addons**: **Open CurseForge links in archivum**: the Install button on
  the CurseForge site then opens archivum instead of the CurseForge app; the
  addon is downloaded and shown for confirmation
  ([curseforge-links](cli.md#archivum-curseforge-links-status--on--off)).
  **Addon trash**: after how many days folders in
  `Interface/archivum-trash` are deleted (0 = never).
- **This PC**: the name, comment and id this install is known by in sync.
  With Cloudsync: the account's PCs (last seen, backups, **Forget**),
  **Save settings to the account**, **Apply the account's settings** and,
  after a reinstall, **This PC is this one** to take over an old PC's
  identity ([device](cli.md#archivum-device-show----json--set---name-n---comment-c--forget-id)).
- **Cloudsync**: server address, **I have an account** / **Create an
  account** (username, password, invite code when the server asks). After
  creating the account the recovery key is shown once: write it down. Then:
  storage used, signed-in PCs (**Sign out** for each) and **Sign out** for
  this PC. Signing in makes Cloudsync the sync target. See [sync](sync.md).

## System tray

When the desktop has a tray (KDE, most others; GNOME needs the
AppIndicator extension), closing the window keeps archivum running there.
The tray menu has **Show archivum**, **Check for updates** (new backups on
Cloudsync, a new archivum version and addon updates), **Pause sync** and **Quit**. A
second `archivum` started while one runs just shows the existing window.

While it runs in the tray, archivum:

- syncs with Cloudsync every interval: sends new backups and downloads the
  ones made on your other PCs, never restoring anything by itself (you get
  a notification);
- when the game closes: sees it at once (it waits on the game's process,
  no polling while you play), makes an automatic backup, runs the addon
  queue, then syncs;
- checks once a day for a new archivum version and for addon updates and
  notifies once per version (it never installs by itself; each check can be
  turned off in Settings > General > Notifications).

Notices are archivum's own by default: a small window in the bottom-right
corner of the screen, in the window's theme (emblem, title, text,
**Open** and **Close**). **Open** shows archivum on the page the notice is
about (Addons > Manage for addon updates, Settings > General for a new
version...). It closes by itself after 12 seconds; with the pointer over
it, it stays. It runs as a short second archivum process. On a Wayland
desktop it is shown through XWayland (Wayland doesn't let a window place
itself or stay on top); without XWayland, or when it can't show, the
system's notification is used instead. **Use the system's notifications**
in Settings > General picks those for good.

## While the game is running

The game comes first: the timer stops, and nothing writes into WTF or
AddOns. Backup, restore, addon install/uninstall and settings that write
into the game are refused with the reason; addon changes go to the queue
and wait for the game to close. Manual sync still works.
