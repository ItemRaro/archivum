# Changelog

All notable changes to this project are documented in this file. The
Portuguese version, with the same changes, is in
[docs/pt-BR/CHANGELOG.md](docs/pt-BR/CHANGELOG.md).

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-11-26

First release: local backup and restore of the WTF folder.

### Added
- `archivum add <exe>` registers a game from its `.exe`. The flavor and game
  build come from `.build.info`, with the folder name as fallback. Supports
  Retail, Classic, Classic Era, WoW Forever, PTR/Beta.
- `archivum backup` saves WTF as a plain `.tar.gz` named
  `<flavor>_wtf_<UTC time>_<account>.tar.gz`. The name has no machine name,
  so backups look the same on every PC. It skips the backup when nothing
  changed since the last one.
- `archivum restore` restores everything, one character (`--char`), one
  addon's SavedVariables (`--addon`) or both. `--keep-config` keeps the
  current `Config.wtf`, and `--dry-run` shows the changes first.
- A safety backup is taken before every restore. `archivum restore undo`
  goes back.
- The restore is refused while the game is running. Detection works under
  Wine/Proton.
- `WTF/archivum/addons.json`: the list of installed addons, stored inside WTF
  so it travels with every backup. After a restore, archivum lists the
  addons the configuration expects but that are missing.
- `archivum list`, `show`, `status`, `addons`, `games`, `forget`, `prune`,
  `config`.
- Automatic retention: 20 manual and 10 automatic backups per flavor, both
  configurable.
- Documentation in English and Portuguese, and CI that builds static
  binaries for Linux (amd64, arm64) and Windows.

[Unreleased]: https://shiva.ddns.net/aerona-bot/archivum/-/compare/v0.1.0...main
[0.1.0]: https://shiva.ddns.net/aerona-bot/archivum/-/releases/v0.1.0
