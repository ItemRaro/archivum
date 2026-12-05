# Games and flavors

> 🇧🇷 [Versão em português](pt-BR/games-and-flavors.md)

WoW only ships Windows binaries, so on Linux it always runs through Wine or
Proton (Lutris, Bottles, Steam, or a plain prefix). Instead of guessing where
that prefix lives, archivum asks you once for the exe of the flavor you want:

```sh
archivum add "/srv/games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Wow.exe"
```

## What it reads

A Battle.net install looks like this:

```
World of Warcraft/
├── .build.info            ← product code and game build of every installed flavor
├── _retail_/
├── _classic_era_/
└── _forever_/             ← flavor directory: the exe's parent
    ├── Wow.exe            ← the file you point at
    ├── Interface/AddOns/  ← addons
    └── WTF/               ← configuration (what archivum backs up)
```

1. The flavor directory is the folder holding the exe. `WTF/` and
   `Interface/AddOns/` are taken from there.
2. archivum reads `World of Warcraft/.build.info`, Blizzard's pipe-separated
   file with one row per installed product. It picks the row whose product
   matches the flavor directory and records the product code and the game
   build (e.g. `1.60.1.71139`). The build is saved in every backup.
3. If the product is unknown, or `.build.info` is missing (e.g. a copied
   install), the flavor directory's name is used: `_anniversary_` becomes
   `anniversary`.
4. `--flavor <name>` overrides everything.

The build is read again at every backup, so after a patch each backup
records the build that actually wrote its files.

## Known flavors

| Folder | Product code | Flavor name |
| --- | --- | --- |
| `_retail_` | `wow` | `retail` |
| `_ptr_` | `wowt` | `ptr` |
| `_xptr_` | `wowxptr` | `xptr` |
| `_beta_` | `wow_beta` | `beta` |
| `_classic_` | `wow_classic` | `classic` |
| `_classic_ptr_` | `wow_classic_ptr` | `classic_ptr` |
| `_classic_beta_` | `wow_classic_beta` | `classic_beta` |
| `_classic_era_` | `wow_classic_era` | `classic_era` |
| `_classic_era_ptr_` | `wow_classic_era_ptr` | `classic_era_ptr` |
| `_forever_` | `wowf` | `forever` |

Any other folder works through the folder-name fallback. Only `_forever_` /
`wowf` has been checked against a real install so far. The other rows use
Blizzard's published product codes. If you run a flavor
that isn't in this table, please open an issue with its folder name and the
`Product` column from `.build.info`, so it can be added.

## Accounts and characters

Inside WTF, WoW keeps one folder per game account:

```
WTF/Account/123456789#1/              ← account (Battle.net account number + license index)
WTF/Account/123456789#1/SavedVariables/        ← account-wide addon data
WTF/Account/123456789#1/91/Lylleen-Cappin/     ← one character ("91" is the realm folder)
```

- The account folder name is assigned by Blizzard and is the same on every
  PC. archivum uses it to identify your backups across machines.
- Battle.net doesn't store your BattleTag on disk, only the login email. If
  you want it recorded in your backups, pass `--battletag Name#1234` to
  `archivum add`.

## Detecting a running game

Restoring while the game runs would be undone: WoW rewrites WTF when you log
out or quit. Before every restore archivum scans the running processes:

- Under Wine/Proton the command line holds the Windows path
  (`C:\...\_forever_\Wow.exe`). archivum matches on the flavor folder plus the
  exe name, with `\` and `/` treated alike and case ignored.
- A `Wow.exe` from another flavor (e.g. `_retail_`) doesn't count.
- If only the bare exe name is visible, archivum looks at the process's
  working directory. If it still can't tell the flavor, it assumes the game
  is running: when in doubt, it won't touch WTF.
- On Windows, phase 1 can't check processes. Restores print a warning
  instead.

Several flavors can be registered at the same time. Pick one with
`-g <name>`, e.g. `archivum backup -g retail`.
