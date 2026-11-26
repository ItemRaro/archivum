# Changelog

Todas as mudanças relevantes deste projeto ficam registradas neste arquivo. A
versão em inglês, com as mesmas mudanças, está em
[CHANGELOG.md](../../CHANGELOG.md).

O formato segue o [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/),
e o projeto usa [Versionamento Semântico](https://semver.org/lang/pt-BR/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-11-26

Primeira versão: backup e restauração locais da pasta WTF.

### Adicionado
- `archivum add <exe>` registra um jogo a partir do `.exe`. A versão e a
  build do jogo vêm do `.build.info`, com o nome da pasta como alternativa.
  Suporta Retail, Classic, Classic Era, WoW Forever, PTR/Beta.
- `archivum backup` salva a WTF como um `.tar.gz` comum, com o nome
  `<versão>_wtf_<horário UTC>_<conta>.tar.gz`. O nome não leva o nome da
  máquina, então os backups são iguais em qualquer PC. O backup é pulado
  quando nada mudou desde o último.
- `archivum restore` restaura tudo, um personagem (`--char`), as
  SavedVariables de um addon (`--addon`) ou os dois. `--keep-config` mantém
  o `Config.wtf` atual, e `--dry-run` mostra as mudanças antes.
- Um backup de segurança é feito antes de toda restauração.
  `archivum restore undo` desfaz.
- A restauração é recusada com o jogo aberto. A detecção funciona no
  Wine/Proton.
- `WTF/archivum/addons.json`: a lista de addons instalados, guardada dentro
  da WTF para ir junto em todo backup. Depois de uma restauração, o archivum
  lista os addons que a configuração espera e que estão faltando.
- `archivum list`, `show`, `status`, `addons`, `games`, `forget`, `prune`,
  `config`.
- Retenção automática: 20 backups manuais e 10 automáticos por versão, ambos
  configuráveis.
- Documentação em inglês e português, e CI que gera binários estáticos para
  Linux (amd64, arm64) e Windows.

[Unreleased]: https://shiva.ddns.net/aerona-bot/archivum/-/compare/v0.1.0...main
[0.1.0]: https://shiva.ddns.net/aerona-bot/archivum/-/releases/v0.1.0
