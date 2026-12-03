# Desenvolvimento

> 🇺🇸 [English version](../development.md)

## Estrutura

```
cmd/archivum/          CLI: só leitura de argumentos e saída; sem argumentos = a janela
cmd/archivum/gui_wails.go inicia a janela Wails (build tag `wails`; a janela das releases desde a 0.6.0-beta)
cmd/archivum/gui_fyne.go  inicia a janela Fyne antiga (build sem a tag `wails`; 0.5.x, fora das releases)
cmd/archivum/ui.go     `archivum ui` (obsoleto): net/http + html/template
cmd/archivum/ui/       modelos das páginas e CSS embutidos (sem JavaScript)
internal/gui/          a janela antiga do programa (Fyne): páginas, diálogos, bandeiras desenhadas
internal/wui/          a janela (Wails): métodos Go ligados à página
internal/wui/frontend/ a página dela: HTML + CSS + JavaScript puros, embutidos, sem npm
internal/peicon/       o ícone do próprio exe do jogo (recursos PE) para os cartões
internal/i18n/         catálogo de textos da janela em en + pt-BR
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

- **Só a biblioteca padrão, mais o [Wails](https://wails.io) para a janela (e o [Fyne](https://fyne.io) para a antiga).**
  Nenhum outro módulo de terceiros. No Linux a janela precisa de cgo, GTK 3
  e WebKitGTK 4.1 (veja
  [instalação](installation.md#compilar-a-partir-do-código)).
- **A janela continua fina.** Cada ação roda o comando da CLI
  correspondente no mesmo processo e mostra a saída; funcionalidades novas
  entram primeiro na CLI. Os textos da janela ficam só em `internal/i18n`,
  nos dois idiomas.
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

Sem os headers C instalados, rode tudo na imagem de desenvolvimento
(`scripts/dev.Dockerfile`: Go, gcc, os headers, MinGW, Xvfb, xdotool,
golangci-lint):

```sh
docker build -f scripts/dev.Dockerfile -t archivum-dev scripts
scripts/dev.sh go test -race ./...
scripts/dev.sh golangci-lint run ./...
scripts/dev.sh go build -o .build/archivum ./cmd/archivum
scripts/dev.sh scripts/gui-smoke.sh .build/smoke 930,145   # a janela de verdade no Xvfb
```

O `gui-smoke.sh` monta uma instalação falsa, abre a janela de verdade num
display virtual, clica nos pontos `x,y` dados com o xdotool e salva um
screenshot `xwd` depois de cada um (converta com `ffmpeg -i 00.xwd 00.png`).

A janela é testada sem tela com o driver de testes do Fyne
(`cmd/archivum/gui_fyne_test.go`): os testes clicam nos botões de verdade e
conferem backup, restauração (prévia, confirmação, arquivos de volta),
apagar, o bloqueio com o jogo aberto, a troca de idioma e a página de
configurações. O `internal/i18n` falha se uma chave faltar num idioma, não
for usada ou tiver verbos `%` diferentes.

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

## Janela Wails

A janela passou do Fyne para o [Wails](https://wails.io) (a visualização
web do sistema: WebKitGTK no Linux, WebView2 no Windows), porque uma página
web consegue ter visual moderno e se adaptar ao tamanho da janela. Ela é a
janela das releases desde a 0.6.0-beta; a janela Fyne antiga continua no
código (build sem a tag `wails`, `./build.sh --fyne`), mas não sai mais nas
releases. A CLI é a mesma.

- A página é HTML, CSS e JavaScript puros em `internal/wui/frontend/`,
  embutidos com `go:embed`. Sem framework JavaScript, sem npm, sem bundler,
  sem precisar da CLI do Wails. Usa o Wails **v3** (o v3 já traz ícone na
  bandeja, iniciar com o sistema e instância única). `wui.App` é um serviço
  do Wails; a página carrega o runtime que o Wails serve em
  `/wails/runtime.js` e chama os métodos Go pelo nome
  (`window.wails.Call.ByName(...)`, embrulhado por `api()` no `app.js`),
  então também não há bindings gerados. Os textos vêm do `internal/i18n` (a
  página recebe os dois catálogos ao abrir). Dados do usuário só entram na
  página como texto, nunca como HTML, e a página tem CSP
  `default-src 'self'`.
- Compilar. No Linux a tag `gtk3` escolhe GTK 3 + WebKitGTK 4.1
  (`libgtk-3-dev libwebkit2gtk-4.1-dev pkg-config`): a versão GTK 4 padrão do
  Wails v3 precisa do GTK 4.10+ (`GtkFileDialog`), que o Debian 12 e o
  Ubuntu 22.04 não têm, então o GTK 3 roda em mais sistemas. A build do
  Windows não precisa de cgo; Windows 10/11 já vêm com o WebView2:

  ```sh
  go build -tags wails,gtk3,production -o archivum ./cmd/archivum
  CGO_ENABLED=0 GOOS=windows go build -tags wails,production \
    -ldflags -H=windowsgui -o archivum.exe ./cmd/archivum
  ```

- `cmd/archivum/wui_test.go` chama os métodos sem visualização web
  (backup, bloqueio com o jogo aberto, prévia e restauração, apagar,
  comparação de addons, configurações, tamanhos, idioma, procurar, esquecer,
  lista de links permitidos).
- Janela de verdade no Xvfb (a imagem de dev tem o WebKitGTK):

  ```sh
  scripts/dev.sh go build -tags wails,gtk3,production -o .build/archivum-wails ./cmd/archivum
  docker run --rm -u "$(id -u):$(id -g)" -e HOME=/tmp -e BIN=.build/archivum-wails -e WAIT=8 \
    -e WEBKIT_DISABLE_COMPOSITING_MODE=1 -e WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1 \
    -v "$PWD":/src -w /src archivum-dev scripts/gui-smoke.sh .build/wails 995,200
  ```

  A variável do sandbox é só para o contêiner descartável de teste.
- Bandeja do sistema: a janela Wails põe um ícone do archivum na bandeja
  (menu "Mostrar o archivum" | "Sair"; um clique mostra a janela). Fechar a
  janela só a esconde; Sair fecha de verdade. Abrir de novo não inicia outra
  cópia, mostra a janela que já está rodando. `archivum --tray` inicia
  escondido na bandeja (para "iniciar com o sistema"). No Linux a bandeja é
  um StatusNotifierItem via D-Bus: KDE, Xfce e Cinnamon mostram, o GNOME
  precisa da extensão AppIndicator. Os ícones da bandeja e da janela
  são gerados a partir do `img/logo.png` (o emblema do archivum,
  quadrado, transparente, 512 px): depois de trocá-lo rode
  `scripts/render-icons.sh` (python3 + Pillow) e faça commit do
  `icon-64.png` (bandeja), do `icon-256.png` (janela) e do `logo.svg`
  (ícone do menu de aplicativos que o instalador usa, embrulha o PNG). O
  `img/cloudsync.png` é o logo do Cloudsync. O menu da bandeja
  acompanha a troca de idioma. Sem barramento de sessão D-Bus (sem
  `$DBUS_SESSION_BUS_ADDRESS` e sem `$XDG_RUNTIME_DIR/bus`) o archivum roda
  como janela simples: sem bandeja, sem checagem de instância única, fechar
  a janela encerra, e ele avisa no stderr. Com barramento mas sem host de
  bandeja (GNOME sem a extensão) a janela ainda se esconde ao fechar; abrir
  o archivum de novo traz a janela de volta. Erros do Wails também vão para
  o stderr.
- Iniciar com o sistema: Configurações > Geral tem a caixa de opção
  (desligada por padrão). Usa o autostart do Wails: no Linux
  `~/.config/autostart/archivum.desktop` (respeita `$XDG_CONFIG_HOME`), no
  Windows o valor `archivum` em `HKCU\...\CurrentVersion\Run`; os dois rodam
  `archivum --tray`. A entrada do sistema é o único estado (nada no
  `archivum.json`), então a caixa sempre mostra o que vai acontecer de fato.

## Compilar e rodar a partir de um clone

```sh
git clone https://shiva.ddns.net/aerona-bot/archivum.git && cd archivum
git checkout dev
./run.sh              # compila se o código mudou e abre a janela
./run.sh status       # qualquer subcomando; ./run.sh --tray abre na bandeja
./build.sh --windows  # dist/archivum.exe (Go puro, sem cgo)
```

O `./build.sh` compila a janela Wails para este PC em `dist/archivum`
(`--fyne` = a janela antiga da 0.5.x). Precisa de Go, gcc, pkg-config, GTK 3
e WebKitGTK 4.1 (Arch/CachyOS: `sudo pacman -S --needed go gcc pkgconf gtk3
webkit2gtk-4.1`) e avisa o que estiver faltando. O CI compila com o mesmo
script.

## Branches

- `dev`: o trabalho do dia a dia. O pipeline dela é o rápido: verificações,
  testes e os builds Wails (artefatos do job, sem release).
- `main`: só recebe merges da `dev` quando uma versão foi testada; pipeline
  completo. As releases saem de tags na `main`.

## CI

O `.gitlab-ci.yml` roda em merge requests, na `main`, na `dev` e em tags de
versão. Um push novo cancela o pipeline anterior que ainda estiver rodando:

| Etapa | Jobs |
| --- | --- |
| check | `fmt` (gofmt), `vet`, `lint` (golangci-lint) |
| test | `go test -race` com cobertura |
| build | `build:wails-linux` e `build:wails-windows` com o `./build.sh` (sempre; em tags são os binários da release `archivum-linux-amd64` e `archivum-windows-amd64.exe`, com a versão da tag); a janela Fyne antiga `build:linux` e `build:windows` (MinGW) só na `main` e em MRs para a `main`, nunca nas releases |
| release | tags `vX.Y.Z` e tags de pré-lançamento `vX.Y.Z-beta[.N]` (também `-alpha`, `-rc`): gera o `SHA256SUMS`, envia os binários para o registro de pacotes e cria a release no GitLab |

Todo job que compila instala antes o gcc e os headers de
OpenGL/X11/Wayland (`apt-get` na imagem do Go, `apk` na do golangci-lint).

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

Um pré-lançamento funciona igual, com o sufixo no `VERSION`, no título do
changelog e na tag (`0.6.0-beta`, `## [0.6.0-beta] - ...`, `v0.6.0-beta`;
depois `-beta.2`, ...). Ordem do Versionamento Semântico: `0.6.0-beta` <
`0.6.0-beta.2` < `0.6.0-rc` < `0.6.0`; o `internal/appupdate` e o
`install.sh` comparam as versões assim, então quem usa a beta passa para a
release final. Só `alpha`, `beta` e `rc` são aceitos.

O versionamento segue o [Versionamento Semântico](https://semver.org/lang/pt-BR/).
O formato dos backups tem seu próprio número (`"format"` no
`archivum.json`). Aumentar esse número exige manter a leitura de todos os
formatos antigos.

## Documentação

O inglês é o idioma principal. Todo documento tem uma versão em português
(pt-BR) em `docs/pt-BR/`, com o mesmo nome de arquivo. Altere os dois no
mesmo commit.
