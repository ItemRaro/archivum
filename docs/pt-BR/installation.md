# Instalação

> 🇺🇸 [English version](../installation.md)

## Linux: script de instalação

O `install.sh` instala o archivum para o seu usuário (sem root): o programa
em `~/.local/bin`, uma entrada no menu de aplicativos com o ícone e uma
verificação diária de versões novas que manda uma notificação. Com a
atualização automática ligada, a verificação instala a versão nova sozinha
(com o checksum conferido no `SHA256SUMS`); senão, você é avisado uma vez a
cada versão nova.

```sh
git clone -b dev https://shiva.ddns.net/aerona-bot/archivum.git && cd archivum
./install.sh install                 # última versão
./install.sh install --auto-update   # ... e instala as próximas sozinho
./install.sh install --build         # compila este clone (./build.sh) e instala
```

As versões vêm do servidor público de atualizações do archivum
(`https://sync.archivum.occuria.com.br/updates/v1/archivum`, sem token; o
SHA-256 de cada arquivo é conferido, e arquivos de qualquer outro host são
recusados). Use `ARCHIVUM_UPDATES_URL` para outro servidor, ou deixe vazio
para não usá-lo. Quando o servidor de atualizações não responde, o script
usa o GitLab, que precisa de um token com `read_api` enquanto o repositório
for privado: `--token <token>` uma vez (salvo com modo 600 para as
verificações) ou `ARCHIVUM_TOKEN`. O token só é enviado ao GitLab. O script
também confere o GTK 3 e o WebKitGTK 4.1 e oferece instalá-los.

Depois de instalado, o script fica em `~/.local/share/archivum-installer/`:

```sh
~/.local/share/archivum-installer/install.sh status
~/.local/share/archivum-installer/install.sh update            # agora
~/.local/share/archivum-installer/install.sh auto-update on    # ou off
~/.local/share/archivum-installer/install.sh uninstall         # mantém configurações e backups
~/.local/share/archivum-installer/install.sh uninstall --purge # pergunta e apaga também
```

A desinstalação também remove a entrada do menu, o ícone, a entrada de
"Iniciar com o sistema" e a verificação de versões (`archivum-update.timer`).
Um archivum aberto continua na versão antiga até você sair pela bandeja e
abrir de novo.

## Baixar uma versão pronta

Cada release na
[página de releases](https://shiva.ddns.net/aerona-bot/archivum/-/releases) tem:

| Arquivo | Para |
| --- | --- |
| `archivum-linux-amd64` | Linux em x86-64 (a maioria dos desktops e notebooks) |
| `archivum-windows-amd64.exe` | Windows 10/11 em x86-64 |
| `archivum-install.sh` | o script de instalação Linux daquela versão (usado pelo servidor de atualizações) |
| `archivum-logo.svg` | o ícone do menu de aplicativos (usado pelo script de instalação) |
| `SHA256SUMS` | Checksums dos arquivos acima |

O binário de Linux usa a biblioteca C e as bibliotecas OpenGL/X11 do
sistema (a janela é desenhada com OpenGL), que toda distribuição desktop
tem. O binário de Windows não depende de nada.

### Conferir o download

Deixe o binário e o `SHA256SUMS` na mesma pasta e rode:

```sh
sha256sum --check --ignore-missing SHA256SUMS
```

A saída deve ser `archivum-linux-amd64: OK`.

### Colocar no PATH

```sh
install -Dm755 archivum-linux-amd64 ~/.local/bin/archivum
archivum version
```

A maioria das distribuições já inclui `~/.local/bin` no `PATH`. Se a sua não
inclui:

- bash/zsh: acrescente `export PATH="$HOME/.local/bin:$PATH"` ao `~/.bashrc`
  ou `~/.zshrc`.
- fish: rode `fish_add_path ~/.local/bin` uma vez.

No Windows, coloque o `archivum-windows-amd64.exe` em qualquer pasta (pode
renomear para `archivum.exe`) e adicione essa pasta ao `PATH`, ou rode de lá
mesmo. O archivum também confere no Windows se o jogo está aberto (pela lista
de processos, sem permissões extras): backup, restauração e mudanças em
addons são recusados com o jogo aberto. Se a própria verificação falhar, o
archivum avisa e pede que você confirme que o jogo está fechado.

## Compilar a partir do código

Requisitos: Go 1.22 ou mais novo, git, um compilador C e os headers de
desenvolvimento de OpenGL, X11 e Wayland (o [Fyne](https://fyne.io), o
toolkit da janela, usa cgo).

| Sistema | Pacotes |
| --- | --- |
| Debian/Ubuntu | `gcc libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev` |
| Fedora | `gcc libXcursor-devel libXrandr-devel mesa-libGL-devel libXi-devel libXinerama-devel libXxf86vm-devel wayland-devel libxkbcommon-devel` |
| Arch | `gcc libxcursor libxrandr libxinerama libxi mesa wayland libxkbcommon` |

```sh
git clone https://shiva.ddns.net/aerona-bot/archivum.git
cd archivum
go build -trimpath -ldflags "-s -w -X main.version=$(cat VERSION)" -o archivum ./cmd/archivum
./archivum version
```

`-X main.version=...` só define o que `archivum version` mostra. Sem ele, o
binário informa `dev`.

O binário de Windows é compilado com o MinGW (pacote Debian
`gcc-mingw-w64-x86-64`); `-H windowsgui` faz dele um programa gráfico, sem
janela de console:

```sh
CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32-gcc \
  go build -trimpath -ldflags "-s -w -H windowsgui" -o archivum.exe ./cmd/archivum
```

Não quer instalar os headers? `scripts/dev.Dockerfile` é uma imagem com
todos eles (veja [desenvolvimento](development.md#testes)).

## Onde o archivum guarda as coisas

| O quê | Linux | Windows |
| --- | --- | --- |
| Configuração | `~/.config/archivum/config.json` | `%AppData%\archivum\config.json` |
| Backups | `~/.local/share/archivum/backups/<versão>/` | `%LocalAppData%\archivum\backups\<versão>\` |
| Lista de addons | `<jogo>/_<versão>_/WTF/archivum/addons.json` | igual |

- No Linux, `XDG_CONFIG_HOME` e `XDG_DATA_HOME` são respeitados.
- `ARCHIVUM_CONFIG=/caminho/config.json` faz o archivum usar outro arquivo de
  configuração. É útil para testes.
- A pasta principal de backups é fixa. Para manter também uma cópia em
  outro lugar (uma pasta do Google Drive/Syncthing ou um disco maior):
  `archivum config copy-dir /mnt/dados/wow-backups`.

O arquivo de configuração é JSON simples, escrito pelo próprio archivum.
Normalmente não é preciso editá-lo.

## Atualizar

Com o script de instalação: `install.sh update` (ou a atualização automática,
acima). À mão: baixe o binário novo e substitua o antigo. A configuração e os backups são
mantidos. Cada backup registra a versão do seu formato, e versões novas do
archivum continuam lendo os formatos antigos.

## Desinstalar

Com o script de instalação: `install.sh uninstall [--purge]` (acima). À mão:

```sh
rm ~/.local/bin/archivum
rm -r ~/.config/archivum                   # configuração
rm -r ~/.local/share/archivum              # backups: só se não precisar mais deles!
rm -r "<jogo>/_<versão>_/WTF/archivum"     # lista de addons dentro da WTF (inofensiva se ficar)
```
