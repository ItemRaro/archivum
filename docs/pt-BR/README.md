# archivum

> 🇺🇸 [English version](../../README.md)

<img src="../../internal/wui/frontend/img/icon-256.png" alt="emblema do archivum" width="96" align="right">

**O gerenciador de addons e configurações do WoW.** Como o arquivo dos
Titãs sob Ulduar, o archivum guarda o conhecimento do seu jogo. Esse
conhecimento é a pasta `WTF`: configurações, atalhos, macros e os dados
salvos de cada addon. O archivum faz backup dela, devolve tudo quando algo
quebra, leva para os seus outros PCs e ajuda a manter os addons que
combinam com ela.

- **Backups confiáveis.** Um clique (ou um comando) faz um snapshot
  `.tar.gz` comum da WTF; com o app da bandeja, fechar o jogo também faz
  um. Restaure tudo, um personagem ou um addon, sempre com uma prévia
  antes e um backup de segurança que dá para desfazer.
- **A mesma configuração em todo PC.** Sincronize pelo archivum-cloudsync
  (nosso servidor com criptografia de ponta a ponta, que você mesmo pode
  hospedar) ou por qualquer pasta sincronizada (Syncthing, o app de um
  drive na nuvem, uma pasta de rede). O app da bandeja sincroniza em
  segundo plano e nunca restaura nada sozinho.
- **Addons.** Veja o que um backup espera e o que está faltando ou
  desatualizado aqui, instale de um zip ou de um link da CurseForge
  (também pelo botão **Install** do site), veja e instale atualizações do
  CurseForge, deixe instalações na fila enquanto joga, desinstale para
  uma lixeira.
- **O jogo em primeiro lugar.** Com o jogo aberto, o archivum não mexe na
  WTF nem em AddOns e não faz trabalho em segundo plano; o que ficou na
  fila roda depois que você sai.
- Todas as versões do WoW (Retail, Classic, Classic Era, WoW Forever,
  PTR/Beta). Linux (WoW via Wine/Proton) e Windows. Inglês e português do
  Brasil, cinco temas de cores.

Status: **0.7.0-beta**. Veja o [changelog](CHANGELOG.md) e o
[roadmap](roadmap.md).

![janela do archivum](../img/gui-games-pt-BR.png)

## Instalação

**Linux** (x86-64):

```sh
curl -fsSL https://releases.archivum.occuria.com.br/updates/v1/archivum/latest/archivum-install.sh | bash
```

**Windows** 10/11 (PowerShell):

```powershell
irm https://releases.archivum.occuria.com.br/updates/v1/archivum/latest/archivum-install.ps1 | iex
```

Os dois instalam só para o seu usuário, sem permissão de administrador, a
partir do servidor público de atualizações do archivum: sem conta, sem
token, cada arquivo conferido pelo SHA-256. O app da bandeja avisa quando
sai uma versão nova, e **Configurações > Geral** instala. Detalhes,
atualizações, desinstalação e download à mão:
[instalação](installation.md).

## Compilar a partir do código

Precisa do Go, gcc, pkg-config e dos arquivos de desenvolvimento do GTK 3
e do WebKitGTK 4.1. No Debian/Ubuntu:

```sh
sudo apt install golang gcc pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
git clone https://github.com/ItemRaro/archivum.git
cd archivum
./run.sh                # compila dist/archivum se o código mudou e abre
./build.sh --windows    # dist/archivum.exe (compilação cruzada só com Go)
./install.sh install --local dist/archivum   # opcional: instala a sua compilação
```

Outros sistemas e uma imagem Docker com tudo:
[instalação](installation.md#compilar-a-partir-do-código).

## Como usar

### A janela (GUI)

Rode `archivum` (ou abra pelo menu de aplicativos / menu Iniciar). Em
**Jogos > Adicionar**, clique em **Procurar** (ou escolha o seu
`Wow.exe`) e em **Adicionar**; depois use **Fazer backup agora** no
cartão do jogo. **Addons** compara os seus addons com o último backup e
instala novos; **Configurações** tem as opções de backup, o login no
Cloudsync, o nome deste PC e o tema. A bandeira no canto troca entre
English e Português. Fechar a janela deixa o archivum na bandeja.

Todas as páginas e botões: [gui.md](gui.md).

### A linha de comando (CLI)

O mesmo programa, com um subcomando, funciona no terminal e em scripts:

```sh
archivum add ".../World of Warcraft/_retail_/Wow.exe"   # cadastra um jogo, uma vez
archivum backup --note "antes de atualizar a UI"
archivum list                                           # numerados, o mais novo primeiro
archivum restore latest --dry-run                       # o que mudaria
archivum restore 2 --char Lylleen-Cappin                # um personagem, do backup nº 2
archivum restore undo                                   # volta para antes da última restauração
archivum addons --compare latest                        # o que os addons do backup pedem aqui
archivum sync                                           # envia ou baixa, conforme o lado que mudou
```

Todos os comandos e opções: [cli.md](cli.md) (ou `archivum help`).

## Feito com

- **[Go](https://go.dev)**, biblioteca padrão em primeiro lugar. As únicas
  outras dependências diretas são o [Wails v3](https://wails.io) e o
  `golang.org/x/crypto` (Argon2 para as chaves de ponta a ponta do
  Cloudsync).
- **A janela**: Wails v3 sobre a visualização web do sistema (WebKitGTK
  4.1 + GTK 3 no Linux, WebView2 no Windows), com a bandeja, a instância
  única e o iniciar com o sistema do próprio Wails. A página é HTML, CSS e
  JavaScript puros embutidos no binário: sem framework JavaScript, sem npm.
- **Sincronização**: [archivum-cloudsync](https://github.com/ItemRaro/archivum-cloudsync),
  nosso servidor em Go (criptografia de ponta a ponta; ele só guarda dados
  cifrados).
- **Atualizações**: nosso próprio servidor de atualizações (selfupdate),
  que espelha releases conferidas em https://releases.archivum.occuria.com.br.
- **Instaladores**: Bash (`install.sh`, com um timer de usuário do systemd
  para a atualização automática) e PowerShell (`install.ps1`, para o
  Windows PowerShell 5.1 e o PowerShell 7).
- **Verificações**: `go test -race`, `go vet`, golangci-lint, ShellCheck,
  PSScriptAnalyzer, testes dos instaladores contra um servidor de
  atualizações falso e a janela de verdade rodando no Xvfb, no GitLab CI.
  Detalhes: [desenvolvimento](development.md).

## Documentação

- [Instalação](installation.md): instalar, atualizar, desinstalar,
  compilar, onde ficam os arquivos
- [A janela](gui.md): todas as páginas e botões
- [Linha de comando](cli.md): todos os comandos e opções
- [Jogos e versões](games-and-flavors.md): como o exe é detectado
- [Backups](backups.md): formato, nome dos arquivos, conteúdo, retenção
- [Restauração](restore.md): escopos, regras de segurança, configurações
  de um amigo
- [Sincronização](sync.md): entre PCs, como ela decide, o que viaja
- [Roadmap](roadmap.md), [Desenvolvimento](development.md),
  [Changelog](CHANGELOG.md)

## Licença

O archivum é livre para qualquer uso **sem fins lucrativos**: jogar,
compartilhar, modificar, estudar, usar na guilda, na escola ou numa
entidade sem fins lucrativos. Vender ou usar para ganhar dinheiro não é
permitido. Os termos são a
[PolyForm Noncommercial License 1.0.0](../../LICENSE.md) (texto oficial em
inglês); mantenha a linha `Required Notice` ao compartilhar cópias.

A janela embute a fonte Cinzel (Copyright 2020 The Cinzel Project
Authors), sob a SIL Open Font License 1.1:
[internal/wui/frontend/fonts/Cinzel-OFL.txt](../../internal/wui/frontend/fonts/Cinzel-OFL.txt).
