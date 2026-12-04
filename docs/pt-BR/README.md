# archivum

> 🇺🇸 [English version](../../README.md)

**O gerenciador de addons e configurações do WoW.** Como o arquivo dos Titãs
sob Ulduar, o archivum guarda o conhecimento do seu jogo. Esse conhecimento é
a pasta `WTF`: configurações, atalhos, macros e os dados salvos de cada addon.
O archivum faz backup dela com um comando e devolve tudo quando algo quebra ou
quando você troca de PC.

- Um programa só: uma janela para o dia a dia, mais a linha de comando
  completa para scripts. O alvo principal é Linux (WoW rodando via
  Wine/Proton); também há versão para Windows. Em inglês e português.
- Funciona com todas as versões do WoW (Retail, Classic, Classic Era, WoW
  Forever, PTR/Beta). Você aponta o `.exe` do jogo e ele descobre o resto.
- Os backups são arquivos `.tar.gz` comuns, que abrem em qualquer
  descompactador.
- Toda restauração faz um backup de segurança antes, e
  `archivum restore undo` desfaz.

Status: **0.5.2**, backup e restauração locais por uma janela ou pela linha
de comando, e sincronização entre máquinas por uma pasta
sincronizada (Syncthing, app de nuvem, compartilhamento de NAS). O nosso
servidor de sincronização e a instalação/atualização de addons via
CurseForge vêm a seguir (veja o [roadmap](roadmap.md)).

## Instalação

### Baixar uma versão pronta

Baixe o binário do seu sistema na
[página de releases](https://shiva.ddns.net/aerona-bot/archivum/-/releases):

| Sistema | Arquivo |
| --- | --- |
| Linux x86-64 | `archivum-linux-amd64` |
| Windows x86-64 | `archivum-windows-amd64.exe` |

```sh
install -Dm755 archivum-linux-amd64 ~/.local/bin/archivum
archivum          # abre a janela
```

`~/.local/bin` precisa estar no seu `PATH`. No Linux a janela precisa do
GTK 3 e do WebKitGTK 4.1 (o `./install.sh` confere e oferece instalar); no
Windows ela usa o WebView2, que o Windows 10/11 já tem. Toda release traz também
um arquivo `SHA256SUMS`. Veja em [instalação](installation.md) como conferir
o download com ele.

### Compilar a partir do código

Precisa do Go, gcc, pkg-config e dos arquivos de desenvolvimento do GTK 3
e do WebKitGTK 4.1 (a janela usa o [Wails](https://wails.io) e a
visualização web do sistema). No Debian/Ubuntu:

```sh
sudo apt install golang gcc pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
git clone https://shiva.ddns.net/aerona-bot/archivum.git
cd archivum
./build.sh                       # -> dist/archivum (./build.sh --windows -> dist/archivum.exe)
./install.sh install --local dist/archivum
```

Outros sistemas, a compilação para Windows e uma imagem Docker com tudo:
[instalação](installation.md#compilar-a-partir-do-código).

## Uso

O jeito mais fácil: rode `archivum` e use a janela. Em **Jogos >
Adicionar**, clique em **Procurar** (ou escolha o seu `Wow.exe`) e em
**Adicionar**; depois abra o cartão do jogo com **Detalhes** e clique em
**Fazer backup agora**. Restaurar mostra o que vai mudar antes de fazer
qualquer coisa. O botão com a bandeira no canto troca entre English e
Português. Veja [gui.md](gui.md).

![janela do archivum](../img/gui-games-pt-BR.png)

Tudo também funciona pelo terminal:

**1. Registre o jogo uma vez**, apontando o exe do jogo dentro do seu
prefixo do Wine:

```sh
archivum add "/srv/games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Wow.exe"
```

```
Registered "forever"
  flavor:  forever (product wowf, build 1.60.1.71139)
  WTF:     .../_forever_/WTF
  AddOns:  .../_forever_/Interface/AddOns
  backups: ~/.local/share/archivum/backups/forever
```

**2. Faça backup**, quando quiser: antes do dia de patch, antes de testar uma
UI nova, ou só regularmente:

```sh
archivum backup --note "antes de atualizar o EllesmereUI"
```

**3. Veja seus backups:**

```sh
archivum list
```

```
#  DATE (local)         KIND             BUILD         SIZE    NOTE
1  2026-11-26 14:30:12  manual           1.60.1.71139  1.2 MB  antes de atualizar o EllesmereUI
2  2026-11-20 21:02:40  manual           1.60.1.70980  1.2 MB
```

**4. Restaure.** Feche o jogo antes.

```sh
archivum restore latest                      # tudo
archivum restore 2 --char Lylleen-Cappin     # um personagem, do backup nº 2
archivum restore latest --addon Auctionator  # os dados de um addon
archivum restore undo                        # volta ao estado de antes da última restauração
```

Acrescente `--dry-run` para ver o que uma restauração mudaria, sem mexer em
nada.

### A interface web (obsoleta)

O `archivum ui` ainda abre a página no navegador da 0.3.0, mas a janela a
substitui e ela será removida numa versão futura. Veja [ui.md](ui.md).

### As mesmas configurações em todo PC: `archivum sync`

Aponte todos os PCs para a mesma pasta sincronizada uma vez e rode
`archivum sync` depois de jogar e antes de jogar em outro PC:

```sh
archivum remote set folder ~/Sync/archivum
archivum sync
```

Ele envia quando só este PC mudou, baixa e restaura (com o plano, uma
confirmação e um backup de segurança, mantendo as configurações gráficas
deste PC) quando só o outro lado mudou, e para e pergunta quando os dois
mudaram. Veja [sync.md](sync.md).

## Comandos

| Comando | O que faz |
| --- | --- |
| `archivum` / `archivum gui` | Abre a janela do programa |
| `archivum add <exe>` | Registra um jogo (`--battletag`, `--name`, `--flavor`) |
| `archivum games` / `forget <nome>` | Lista os jogos registrados / remove um registro |
| `archivum backup` | Faz backup da WTF (`--note`, `--force`) |
| `archivum list` / `show <ref>` | Lista os backups / mostra um em detalhes |
| `archivum restore <ref>` | Restaura (`--char`, `--addon`, `--no-conf`, `--dry-run`, `--yes`) |
| `archivum prune` | Apaga backups antigos (`--keep`, `--keep-auto`, `--dry-run`) |
| `archivum status` | Caminhos, se o jogo está aberto, último backup, addons faltando ou desatualizados |
| `archivum addons` | Addons instalados, com versão e ID da CurseForge |
| `archivum config` | Mostra ou muda a pasta de backups, a retenção e o idioma da janela |
| `archivum ui` | Interface web local, obsoleta (`--port`, `--no-browser`) |
| `archivum remote` | Mostra ou define o remoto de sincronização (`set folder <caminho>`, `off`) |
| `archivum push` / `pull` | Envia um backup / baixa um (nunca restaura) |
| `archivum sync` | Envia ou baixa, conforme o lado que mudou (`--keep local\|remote`, `--yes`) |

`<ref>` pode ser `latest`, `undo`, um número de `archivum list` (1 = o mais
novo), ou um nome ou caminho de arquivo. Com mais de um jogo registrado,
escolha qual com `-g <nome>`.

## Documentação

- [Instalação](installation.md): downloads, checksums, compilação,
  onde ficam os arquivos, desinstalação
- [Uso](usage.md): todos os comandos e opções
- [Janela do programa](gui.md): as páginas, o idioma, o que cada botão roda
- [Interface web](ui.md) (obsoleta): o `archivum ui`, suas páginas e como é protegida
- [Jogos e versões](games-and-flavors.md): como o exe é detectado,
  versões suportadas
- [Backups](backups.md): formato, nome dos arquivos, conteúdo, retenção
- [Restauração](restore.md): escopos, regras de segurança, levar para outro PC
- [Sincronização](sync.md): sincronização entre máquinas, como ela decide, o que viaja
- [Roadmap](roadmap.md): planos de sincronização e CurseForge
- [Desenvolvimento](development.md): estrutura do código, testes, CI, releases
- [Changelog](CHANGELOG.md)

## Licença

Ainda não definida. Até lá, todos os direitos reservados.

A janela embute a fonte Cinzel (Copyright 2020 The Cinzel Project
Authors), sob a SIL Open Font License 1.1:
[internal/wui/frontend/fonts/Cinzel-OFL.txt](../../internal/wui/frontend/fonts/Cinzel-OFL.txt).
