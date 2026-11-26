# Instalação

> 🇺🇸 [English version](../installation.md)

## Baixar uma versão pronta

Cada release na
[página de releases](https://shiva.ddns.net/aerona-bot/archivum/-/releases) tem:

| Arquivo | Para |
| --- | --- |
| `archivum-linux-amd64` | Linux em x86-64 (a maioria dos desktops e notebooks) |
| `archivum-linux-arm64` | Linux em ARM64 |
| `archivum-windows-amd64.exe` | Windows 10/11 em x86-64 |
| `SHA256SUMS` | Checksums dos arquivos acima |

Os binários são estáticos. Não dependem da glibc nem de nenhuma outra
biblioteca, então rodam em qualquer distribuição.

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
mesmo. Na fase 1 o archivum não consegue detectar o jogo aberto no Windows: a
restauração avisa disso e pede que você confirme que o jogo está fechado.

## Compilar a partir do código

Requisitos: Go 1.22 ou mais novo, e git. Não precisa de compilador C.

```sh
git clone https://shiva.ddns.net/aerona-bot/archivum.git
cd archivum
go build -trimpath -ldflags "-s -w -X main.version=$(cat VERSION)" -o archivum ./cmd/archivum
./archivum version
```

`-X main.version=...` só define o que `archivum version` mostra. Sem ele, o
binário informa `dev`.

Compilar para outro sistema funciona de qualquer máquina:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o archivum.exe ./cmd/archivum
GOOS=linux   GOARCH=arm64 CGO_ENABLED=0 go build -o archivum-arm64 ./cmd/archivum
```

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
