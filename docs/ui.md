# Web UI

> 🇧🇷 [Versão em português](pt-BR/ui.md)

> **Deprecated since 0.5.0.** The [desktop window](gui.md) (run `archivum`
> with no arguments) replaces this page; `archivum ui` will be removed in a
> later release.

`archivum ui` opens a small web page in your browser for the everyday tasks:
pointing archivum at the game, backing up, and restoring. It runs the same
code as the command line and shows the same messages, so everything in
[Usage](usage.md) still applies. The command line keeps working as before;
use whichever you like.

```sh
archivum ui
```

```
archivum UI running at
  http://127.0.0.1:41733/?t=5f0c...e91a
Press Ctrl-C to stop.
```

archivum opens that link in your default browser (`xdg-open` on Linux,
`open` on macOS, the default handler on Windows). If no browser opens, copy
the link from the terminal. Stop the UI with Ctrl-C; a backup or restore in
progress finishes first.

| Flag | What it does |
| --- | --- |
| `--port N` | Listen on port N instead of a random free port |
| `--no-browser` | Only print the link |

## Pages

### Settings

- **Games**: the registered games, with **Forget** (unregisters the game;
  game files and backups are not touched, same as `archivum forget`).
- **Add a game**: type the game folder or the path to `Wow.exe` and press
  **Detect**. Any of these work: the Wine prefix
  (`~/Games/battlenet`), its `drive_c`, the `World of Warcraft` folder, a
  flavor folder such as `_retail_`, or the exe itself. With the field empty,
  archivum searches the usual places:
  - Windows: `Program Files (x86)\World of Warcraft` and
    `Program Files\World of Warcraft`
  - macOS: `/Applications/World of Warcraft`
  - Linux: the `drive_c/Program Files (x86)/World of Warcraft` (and
    `Program Files`) folder of every Wine prefix in `~/.wine`, `~/Games/*`
    (Lutris), `~/.local/share/wineprefixes/*`, Bottles (also the Flatpak),
    Steam/Proton `compatdata/*/pfx` and `/srv/games/*`

  Every game exe found is listed with its flavor and build, detected the same
  way as `archivum add` (see [Games and flavors](games-and-flavors.md)).
  **Add** registers it. Helper programs such as `WowVoiceProxy.exe` and the
  launcher are never listed.
- **Backups**: the backup folder and how many manual and automatic backups
  to keep per game (same as `archivum config`).

### Games

The start page lists each registered game: flavor, build, whether it is
running, how many backups it has and when the last manual one was made.

### A game

- **Status**: the output of `archivum status` (paths, last backup, whether
  WTF changed since, missing or outdated addons).
- **Back up now**, with an optional note (same as `archivum backup --note`).
- **Backups**: newest first, numbered like `archivum list`.
  - **Restore...** shows the restore plan first, the same text as
    `archivum restore --dry-run`, including the addon check. Nothing changes
    until you press **Restore now**. Tick **keep this PC's Config.wtf** to
    restore with `--no-conf` (see [Restoring](restore.md)). As always, a
    safety backup is taken first; it shows up as `auto:prerestore` and can be
    restored the same way.
  - **Delete...** asks for confirmation, then deletes that backup file.

While the game is running, **Back up now** and **Restore now** are disabled
and the page says why: WoW writes your settings when you log out or quit,
so a backup would miss the latest changes and a restore would be overwritten
when the game exits.

## Security

The UI can change files on your disk, so it only accepts requests from your
own browser session:

- It listens on `127.0.0.1` only, never on the network.
- The link carries a random token that is new on every start. Opening it
  sets a session cookie (`HttpOnly`, `SameSite=Strict`) and removes the token
  from the address bar. Requests without that cookie are refused.
- Requests whose `Host` is not `127.0.0.1:<port>` or `localhost:<port>` are
  refused, which blocks DNS rebinding attacks from web pages.
- Every form carries a per-run CSRF token, and form posts from other sites
  are refused (`Sec-Fetch-Site`, or `Origin` on browsers without it).
- The pages contain no JavaScript at all, and a strict Content Security
  Policy (`default-src 'none'`) keeps it that way.
- Backups are chosen by file name only, from the game's own backup folder.
  The UI never accepts a path.

Anyone who can run programs as your user on the same machine can already
change your files, so the UI does not try to protect against that.
