# Development

> 🇧🇷 [Versão em português](pt-BR/development.md)

## Layout

```
cmd/archivum/          CLI: argument parsing and output only
cmd/archivum/ui.go     `archivum ui`: net/http + html/template, runs the CLI commands in-process
cmd/archivum/ui/       embedded page templates and CSS (no JavaScript)
internal/gameinstall/  exe → flavor detection, .build.info parser, finding installs
internal/config/       per-machine config (JSON)
internal/wtf/          WTF layout: accounts, characters, SavedVariables, content hash
internal/addons/       .toc parsing, addon scan
internal/archive/      .tar.gz writing/reading, safe extraction
internal/backup/       backup naming, create/list/resolve/restore/prune
internal/remote/       sync backends (synced folder), checksum records
internal/syncstate/    per-machine sync base (state.json)
internal/proc/         "is the game running" (Linux /proc, Wine-aware)
internal/testutil/     fake WoW installs for tests
docs/                  English docs; docs/pt-BR/ holds the Portuguese ones
```

Rules the code follows:

- **Standard library only.** No third-party modules, so the binary stays small
  and static and builds offline.
- **Nothing in WTF is written in place.** Files go to a temp file and are
  renamed. Folders are staged and swapped.
- **Anything archivum writes into WTF must be idempotent.** Writing the same
  thing twice must give the same bytes. Otherwise "nothing changed" (and
  sync, later) breaks.
- **No hostname in anything that identifies a backup.** Backups must look
  the same from every machine.

## Tests

```sh
go test ./...                # all tests
go test -race ./...          # what CI runs (needs cgo)
go vet ./...
golangci-lint run ./...      # errcheck, staticcheck, unused (.golangci.yml)
```

The tests build a realistic fake install in a temp folder
(`internal/testutil`), including `.build.info`, WTF with accounts, realms
and characters, and addons with plain, flavor-specific and BOM-prefixed
`.toc` files. They cover detection, naming, every restore scope, undo, the
running-game check against a fake `/proc`, path-traversal rejection, and an
end-to-end CLI run.

Before a release, also test against a copy of a real WTF. Never test
against the live one. A full restore must give a byte-identical folder:

```sh
cp -a "$WTF" /tmp/pristine
archivum backup && archivum restore latest --yes
diff -r /tmp/pristine "$WTF" && echo identical
```

## CI

`.gitlab-ci.yml` runs on merge requests, on `main` and on version tags:

| Stage | Jobs |
| --- | --- |
| check | `fmt` (gofmt), `vet`, `lint` (golangci-lint) |
| test | `go test -race` with coverage |
| build | static binaries for linux/amd64, linux/arm64, windows/amd64 + `SHA256SUMS` |
| release | tags only: upload the binaries to the package registry, create the GitLab release |

## Releasing

1. Update `VERSION` (e.g. `0.2.0`).
2. Move the `[Unreleased]` entries in **both** `CHANGELOG.md` and
   `docs/pt-BR/CHANGELOG.md` into a new `## [0.2.0] - YYYY-MM-DD` section.
3. Commit, then tag and push:
   ```sh
   git tag v0.2.0 && git push origin main v0.2.0
   ```
4. The `release` job checks that the tag matches `VERSION`, uploads the
   binaries and creates the release. Its notes are this version's section
   from both changelogs.

Versioning follows [Semantic Versioning](https://semver.org/). The backup
format has its own number (`"format"` in `archivum.json`). Bumping it requires
keeping a reader for every older format.

## Documentation

English is the primary language. Every document has a Portuguese (pt-BR)
twin under `docs/pt-BR/` with the same file name. Change both in the same
commit.
