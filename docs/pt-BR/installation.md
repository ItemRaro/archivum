# Instalação

> 🇺🇸 [English version](../installation.md)

O archivum é instalado por usuário, sem permissão de administrador, a
partir do servidor público de atualizações dele. Não precisa de conta nem
de token, e todo download é conferido com o SHA-256 informado pelo
servidor antes de ser usado.

## Linux

```sh
curl -fsSL https://releases.archivum.occuria.com.br/updates/v1/archivum/latest/archivum-install.sh | bash
```

Precisa de um PC x86-64, `curl` e `python3`. A janela usa o GTK 3 e o
WebKitGTK 4.1 do sistema: o script confere e oferece instalá-los
(`pacman`, `apt`, `dnf` ou `zypper`).

Ele instala, tudo dentro da sua pasta pessoal:

| O quê | Onde |
| --- | --- |
| o programa | `~/.local/bin/archivum` |
| entrada no menu de aplicativos e ícone | `~/.local/share/applications/archivum.desktop`, `~/.local/share/icons/hicolor/scalable/apps/archivum.svg` |
| o script de instalação, para depois | `~/.local/share/archivum-installer/install.sh` |
| timer diário de atualização (só com atualização automática) | `~/.config/systemd/user/archivum-update.{service,timer}` |

Depois, com o script salvo:

```sh
~/.local/share/archivum-installer/install.sh status
~/.local/share/archivum-installer/install.sh update            # instala a versão mais nova agora
~/.local/share/archivum-installer/install.sh auto-update on    # ou off
~/.local/share/archivum-installer/install.sh uninstall         # mantém configurações e backups
~/.local/share/archivum-installer/install.sh uninstall --purge # pergunta e apaga também
```

A desinstalação também tira a entrada do menu, o ícone, a entrada de
"Iniciar com o sistema" e o timer de atualização, e devolve os links
`curseforge://` ao programa que cuidava deles antes.

Num clone do repositório, o mesmo script instala a sua própria compilação:
`./install.sh install --build` (roda o `./build.sh` antes) ou
`./install.sh install --local dist/archivum`.

## Windows

No PowerShell:

```powershell
irm https://releases.archivum.occuria.com.br/updates/v1/archivum/latest/archivum-install.ps1 | iex
```

Precisa do Windows 10 ou 11 (x86-64). A janela usa o WebView2, que já vem
no Windows. Ele instala, tudo no seu usuário:

- o programa em `%LOCALAPPDATA%\Programs\archivum\archivum.exe`;
- uma entrada **archivum** no menu Iniciar;
- essa pasta no `PATH` do usuário, para o `archivum status` e os outros
  comandos funcionarem num terminal novo;
- uma entrada em **Configurações > Aplicativos** (o botão Desinstalar
  dela remove o archivum).

Rodar a mesma linha de novo atualiza o archivum. Opções vão por um bloco
de script:

```powershell
$url = "https://releases.archivum.occuria.com.br/updates/v1/archivum/latest/archivum-install.ps1"
& ([scriptblock]::Create((irm $url))) -Uninstall          # mantém configurações e backups
& ([scriptblock]::Create((irm $url))) -Uninstall -Purge   # pergunta e apaga também
& ([scriptblock]::Create((irm $url))) -Status
```

A desinstalação também tira a entrada do menu Iniciar, a do `PATH`, a de
Aplicativos, a de "Iniciar com o Windows" e o tratador de links
`curseforge://`.

O archivum também confere se o jogo está aberto no Windows (pela lista de
processos, sem permissões extras): backup, restauração e mudanças em addons
são recusados enquanto ele roda. Se a própria verificação falhar, o
archivum avisa e pede para você garantir que o jogo está fechado.

## Atualizações

- O app da bandeja procura uma versão nova mais ou menos uma vez por dia e
  mostra uma notificação por versão nova. Ele nunca procura com o jogo
  aberto.
- **Configurações > Geral > Atualizações do archivum > Atualizar para …**
  (ou `archivum update install`) baixa a versão, confere tamanho e SHA-256
  e substitui o programa. Na janela o archivum então avisa que vai fechar e
  abrir de novo, e reinicia sozinho na versão nova; depois de `archivum
  update install`, saia do archivum pela bandeja e abra de novo.
- Ou rode o instalador de novo: `install.sh update` no Linux, a linha de
  instalação no Windows.
- Só no Linux: com `install.sh auto-update on`, um timer diário instala as
  versões novas sozinho.

Versões terminadas em `-beta` (também `-beta.2`, `-rc`...) são
pré-lançamentos da versão antes do traço: `0.6.0-beta` vem antes da
`0.6.0`. As atualizações tratam essas versões como releases normais e
passam para a versão final quando ela sai. Compilações do código
(`-dev+<commit>`) nunca são trocadas por uma atualização.

Suas configurações e backups continuam depois de atualizar. Todo backup
registra a versão do formato, e as versões novas do archivum continuam
lendo os formatos antigos.

## Baixar à mão

O servidor de atualizações lista a release mais nova, com o tamanho e o
SHA-256 de cada arquivo:

```sh
curl -fsSL https://releases.archivum.occuria.com.br/updates/v1/archivum/latest
```

| Arquivo | Para |
| --- | --- |
| `archivum-linux-amd64` | Linux em x86-64 |
| `archivum-windows-amd64.exe` | Windows 10/11 em x86-64 |
| `archivum-install.sh` / `archivum-install.ps1` | os scripts de instalação daquela versão |
| `archivum-logo.svg` | o ícone do menu de aplicativos (usado pelo `install.sh`) |

Cada arquivo fica em `.../updates/v1/archivum/latest/<arquivo>` (sempre o
mais novo) ou em `.../updates/v1/archivum/<versão>/<arquivo>`. Compare o
`sha256sum <arquivo>` (Windows: `Get-FileHash <arquivo>`) com o `sha256` da
lista antes de rodar.

## Compilar a partir do código

Requisitos: Go (a versão do `go.mod`; com `GOTOOLCHAIN=auto` um Go mais
antigo baixa a certa), git, gcc, pkg-config e os arquivos de
desenvolvimento do GTK 3 + WebKitGTK 4.1. A janela é o
[Wails](https://wails.io) v3 sobre a visualização web do sistema (cgo no
Linux).

| Sistema | Pacotes |
| --- | --- |
| Debian/Ubuntu | `golang gcc pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev` |
| Fedora | `golang gcc pkgconf gtk3-devel webkit2gtk4.1-devel` |
| Arch/CachyOS | `go gcc pkgconf gtk3 webkit2gtk-4.1` |

```sh
git clone https://github.com/ItemRaro/archivum.git
cd archivum
./build.sh            # -> dist/archivum
./run.sh              # compila se o código mudou e abre a janela
```

O `./build.sh` grava `VERSION-dev+<commit>` como versão (o que o
`archivum version` mostra). `ARCHIVUM_VERSION=<x.y.z> ./build.sh` grava
outra, como o CI faz nas releases.

O binário de Windows é compilado só com Go (sem cgo, sem MinGW):

```sh
./build.sh --windows  # -> dist/archivum.exe
```

Não quer instalar os headers? O `scripts/dev.Dockerfile` é uma imagem com
todos eles (veja [desenvolvimento](development.md#testes)).

## Onde o archivum guarda as coisas

| O quê | Linux | Windows |
| --- | --- | --- |
| Arquivo de configuração | `~/.config/archivum/config.json` | `%AppData%\archivum\config.json` |
| Backups e outros dados | `~/.local/share/archivum/` | `%LocalAppData%\archivum\` |
| Lista de addons | `<jogo>/_<versão>_/WTF/archivum/addons.json` | igual |

- No Linux, `XDG_CONFIG_HOME` e `XDG_DATA_HOME` são respeitados.
- `ARCHIVUM_CONFIG=/caminho/config.json` faz o archivum usar outro arquivo
  de configuração. Útil para testes.
- `ARCHIVUM_UPDATES_URL` aponta os instaladores e a atualização do app para
  outro servidor de atualizações.
- A pasta principal de backups é fixa. Para manter também uma cópia em
  outro lugar (uma pasta do Google Drive/Syncthing ou um disco maior):
  `archivum config copy-dir /mnt/dados/wow-backups`.

O arquivo de configuração é um JSON que o próprio archivum grava. Em geral
você não precisa editá-lo.

## Remover à mão

Sem os scripts de instalação:

```sh
rm ~/.local/bin/archivum
rm -r ~/.config/archivum                  # configuração
rm -r ~/.local/share/archivum             # backups: só se não precisar deles!
rm -r "<jogo>/_<versão>_/WTF/archivum"    # lista de addons na WTF (pode ficar)
```
