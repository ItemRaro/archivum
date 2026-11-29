# Desenvolvimento

> 🇺🇸 [English version](../development.md)

## Estrutura

```
cmd/archivum/          CLI: só leitura de argumentos e saída
cmd/archivum/ui.go     `archivum ui`: net/http + html/template, roda os comandos da CLI no mesmo processo
cmd/archivum/ui/       modelos das páginas e CSS embutidos (sem JavaScript)
internal/gameinstall/  exe → detecção da versão, leitor do .build.info, busca de instalações
internal/config/       configuração da máquina (JSON)
internal/wtf/          estrutura da WTF: contas, personagens, SavedVariables, hash do conteúdo
internal/addons/       leitura de .toc, varredura de addons
internal/archive/      gravação/leitura de .tar.gz, extração segura
internal/backup/       nomes de backup, criar/listar/resolver/restaurar/limpar
internal/remote/       backends de sincronização (pasta sincronizada), registros de checksum
internal/syncstate/    base de sincronização da máquina (state.json)
internal/proc/         "o jogo está aberto?" (/proc do Linux, entende Wine)
internal/testutil/     instalações falsas do WoW para os testes
docs/                  documentação em inglês; docs/pt-BR/ tem a versão em português
```

Regras que o código segue:

- **Só a biblioteca padrão.** Nenhum módulo de terceiros, para o binário
  continuar pequeno e estático e compilar offline.
- **Nada na WTF é gravado no lugar.** Arquivos vão para um temporário e são
  renomeados. Pastas são montadas ao lado e trocadas.
- **Tudo o que o archivum grava na WTF precisa ser idempotente.** Gravar a
  mesma coisa duas vezes tem que gerar os mesmos bytes. Senão o "nada mudou"
  (e, no futuro, a sincronização) quebra.
- **Nada que identifica um backup leva o nome da máquina.** Os backups têm
  que ser iguais vindos de qualquer máquina.

## Testes

```sh
go test ./...                # todos os testes
go test -race ./...          # o que a CI roda (precisa de cgo)
go vet ./...
golangci-lint run ./...      # errcheck, staticcheck, unused (.golangci.yml)
```

Os testes montam uma instalação falsa realista numa pasta temporária
(`internal/testutil`), com `.build.info`, WTF com contas, reinos e
personagens, e addons com `.toc` simples, específicos de versão e com BOM.
Eles cobrem a detecção, os nomes, todos os escopos de restauração, o undo, a
verificação de jogo aberto num `/proc` falso, a recusa de caminhos com `..` e
uma execução completa da CLI.

Antes de uma release, teste também numa cópia de uma WTF real. Nunca na WTF
em uso. Uma restauração completa tem que deixar a pasta idêntica byte a byte:

```sh
cp -a "$WTF" /tmp/original
archivum backup && archivum restore latest --yes
diff -r /tmp/original "$WTF" && echo idênticas
```

## CI

O `.gitlab-ci.yml` roda em merge requests, na `main` e em tags de versão:

| Etapa | Jobs |
| --- | --- |
| check | `fmt` (gofmt), `vet`, `lint` (golangci-lint) |
| test | `go test -race` com cobertura |
| build | binários estáticos para linux/amd64, linux/arm64, windows/amd64 + `SHA256SUMS` |
| release | só em tags: envia os binários para o registro de pacotes e cria a release no GitLab |

## Publicando uma versão

1. Atualize o `VERSION` (ex.: `0.2.0`).
2. Mova as entradas de `[Unreleased]` **nos dois** changelogs, `CHANGELOG.md`
   e `docs/pt-BR/CHANGELOG.md`, para uma nova seção
   `## [0.2.0] - AAAA-MM-DD`.
3. Faça o commit, depois crie a tag e envie:
   ```sh
   git tag v0.2.0 && git push origin main v0.2.0
   ```
4. O job `release` confere se a tag bate com o `VERSION`, envia os binários e
   cria a release. As notas são a seção dessa versão dos dois changelogs.

O versionamento segue o [Versionamento Semântico](https://semver.org/lang/pt-BR/).
O formato dos backups tem seu próprio número (`"format"` no
`archivum.json`). Aumentar esse número exige manter a leitura de todos os
formatos antigos.

## Documentação

O inglês é o idioma principal. Todo documento tem uma versão em português
(pt-BR) em `docs/pt-BR/`, com o mesmo nome de arquivo. Altere os dois no
mesmo commit.
