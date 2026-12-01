# Instalação

> 🇺🇸 [English version](../installation.md)

## Baixar uma versão pronta

Cada release na
[página de releases](https://shiva.ddns.net/aerona-bot/archivum/-/releases) tem:

| Arquivo | Para |
| --- | --- |
| `archivum-linux-amd64` | Linux em x86-64 (a maioria dos desktops e notebooks) |
| `archivum-windows-amd64.exe` | Windows 10/11 em x86-64 |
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
- Os backups podem ir para qualquer lugar, por exemplo um disco maior:
  `archivum config backup-dir /mnt/dados/wow-backups`.

O arquivo de configuração é JSON simples, escrito pelo próprio archivum.
Normalmente não é preciso editá-lo.

## Atualizar

Baixe o binário novo e substitua o antigo. A configuração e os backups são
mantidos. Cada backup registra a versão do seu formato, e versões novas do
archivum continuam lendo os formatos antigos.

## Desinstalar

```sh
rm ~/.local/bin/archivum
rm -r ~/.config/archivum                   # configuração
rm -r ~/.local/share/archivum              # backups: só se não precisar mais deles!
rm -r "<jogo>/_<versão>_/WTF/archivum"     # lista de addons dentro da WTF (inofensiva se ficar)
```
