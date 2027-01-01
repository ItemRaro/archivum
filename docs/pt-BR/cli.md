# Linha de comando (CLI)

> 🇺🇸 [English version](../cli.md)

```
archivum <comando> [opções] [argumentos]
```

As opções podem vir antes ou depois dos argumentos. Quando há só um jogo
registrado, o `-g <jogo>` pode ser omitido em todos os comandos.

## Escolhendo um backup: `<ref>`

`show` e `restore` recebem uma referência a um backup:

| `<ref>` | Significa |
| --- | --- |
| `latest` | O backup **manual** mais novo |
| `undo` | O backup automático de pré-restauração mais novo, ou seja, o estado logo antes da sua última restauração |
| `1`, `2`, … | O número mostrado por `archivum list` (1 = o mais novo, de qualquer tipo) |
| nome de arquivo | Um arquivo da pasta de backups, ex.: `forever_2026-11-26_173012Z.tar.gz` |
| caminho | Qualquer backup do archivum em qualquer lugar do disco, ex.: um copiado de outro PC |

## Jogos

### `archivum add <caminho/do/Wow.exe>`

Registra um jogo. Veja em [jogos e versões](games-and-flavors.md) como o exe
é detectado.

| Opção | Significado |
| --- | --- |
| `--battletag Nome#1234` | Sua BattleTag, mostrada no `archivum games` e guardada em todo backup. |
| `--name N` | Nome local do jogo (padrão: a versão, ex.: `forever`) |
| `--flavor F` | Substitui a versão detectada |

Rodar `add` de novo para o mesmo jogo atualiza o registro (ex.: depois de
mover o prefixo do Wine). A BattleTag é mantida, a menos que você passe uma
nova. Cada versão do jogo só pode ser registrada uma vez, porque os backups
são guardados por versão.

### `archivum games`

Lista os jogos registrados: nome, versão, build do jogo, BattleTag e caminho
do exe.

### `archivum forget <nome>`

Remove o registro de um jogo. Os arquivos do jogo e os backups não são
tocados.

### `archivum launcher [-g jogo] [--set "comando" | --auto] [--start]`

Mostra o comando que abre o launcher do jogo e de onde ele veio. No Linux o
archivum procura uma entrada do Lutris cujo prefixo Wine contém o `Wow.exe`
do jogo (os arquivos `*.yml` em `~/.local/share/lutris/games`,
`~/.config/lutris/games` e nas pastas do Flatpak) e usa
`lutris lutris:rungame/<slug>`. No Windows usa o `Battle.net.exe` da pasta
Arquivos de Programas. Nos dois casos isso abre o **Battle.net**, onde você
clica em Jogar.

- `--set "comando"`: usa um comando seu (aspas agrupam palavras; nenhum
  shell é usado). Fica guardado quando o jogo é adicionado de novo.
- `--auto`: esquece o seu comando e detecta de novo.
- `--start`: executa. Recusado se o jogo já estiver aberto.

```
$ archivum launcher
Launcher for "forever":
  command: lutris lutris:rungame/battlenet
  source:  detected: /home/eu/.local/share/lutris/games/battlenet-1796078573.yml
```

## Backups

### `archivum backup`

Faz um snapshot da pasta `WTF` inteira. Veja [backups](backups.md).

| Opção | Significado |
| --- | --- |
| `--note "texto"` | Anotação mostrada por `list` e `show` |
| `--force` | Salva mesmo que nada tenha mudado desde o último backup |
| `--exit` | Backup de saída do jogo (o que o app da bandeja faz quando o jogo fecha): tipo automático (`_auto-exit`, limpo pelo `keep-auto`), mas sincronizado como um manual; recusado com o jogo aberto |
| `-g jogo` | Qual jogo |

Com o jogo aberto, o `backup` é recusado (o desempenho do jogo vem antes, e
o WoW só grava os dados dos addons quando você desloga ou dá `/reload`):
feche o jogo antes; o app da bandeja faz sozinho um backup de saída quando o
jogo fecha. Depois, os backups antigos que passarem dos limites de retenção
são apagados.

### `archivum list`

Lista os backups, do mais novo para o mais antigo, numerados, com data local,
tipo (`manual` ou `auto:prerestore`), build do jogo, tamanho e anotação.

### `archivum show [ref]`

Mostra os detalhes de um backup (padrão: `latest`): quando e onde foi feito,
build do jogo, contas, número de arquivos, cada personagem e cada addon com
sua versão.

### `archivum prune`

Apaga os backups antigos que as regras de retenção descartam. Backups
manuais e automáticos são contados separadamente.

| Opção | Significado |
| --- | --- |
| `--keep N` | Backups manuais a manter (padrão: configuração, 20) |
| `--keep-auto N` | Backups automáticos a manter (padrão: configuração, 10) |
| `--days D` | Guarda os backups por D dias (padrão: `retention-days` da configuração, desligado). Com ele, `--keep`/`--keep-auto` passam a ser o mínimo guardado em vez do máximo |
| `--dry-run` | Só mostra o que seria apagado |

O `archivum backup` já faz essa limpeza automaticamente com os limites
configurados. Use `prune` para limpar uma vez com outros números.

## Restauração

### `archivum restore <ref>`

Restaura um backup. Veja em [restauração](restore.md) os detalhes e as regras
de segurança.

| Opção | Significado |
| --- | --- |
| `--char Nome` | Só este personagem. Aceita `Nome-Reino` como mostrado por `show`, `Reino/Nome` ou `Conta/Reino/Nome` |
| `--addon Nome` | Restauração personalizada: só as configurações destes addons (SavedVariables, conta + todos os personagens). Repita a opção ou use vírgulas (`--addon Details,Questie`). O nome é uma entrada de `--list-addons` (nome ou chave) ou qualquer pasta dela; um addon de várias pastas volta inteiro |
| `--conf` | Com `--addon`: também a configuração do jogo que está no backup (`Config.wtf`, arquivos de controle). Sem ela a restauração personalizada mantém os gráficos e o som deste PC |
| `--list-addons` | Lista os addons cujas configurações estão no backup (pastas agrupadas como na página Addons; configurações de addons que não estavam instalados na época e a interface do próprio jogo, `Blizzard_*`, aparecem à parte) e não restaura nada. `--json` para scripts |
| `--no-conf` | Mantém a configuração do jogo deste PC: o `Config.wtf` (gráficos, resolução, som) e os arquivos de controle. `--keep-config` é o nome antigo. |
| `--dry-run` | Mostra o que mudaria e para |
| `--yes` | Não pede confirmação (obrigatório quando não roda num terminal) |
| `--force` | Permite restaurar um backup feito para outra versão do jogo |

`--char` e `--addon` podem ser combinados. A restauração personalizada só
grava os arquivos dos addons escolhidos (nada é apagado); o
**Restaurar addons...** da janela roda o mesmo comando.

### `archivum restore-friend <arquivo>`

Pega as configurações do arquivo de backup de um AMIGO (feito em outra
conta Battle.net e enviado a você, ex.: um `.tar.gz` do archivum dele). Por
padrão só as **configurações de addons da conta inteira** dele são
aplicadas: `WTF/Account/<conta dele>/SavedVariables/*.lua`, gravadas na sua
própria pasta de conta. O plano também lista os addons que ele usa e que
você não tem ou tem numa versão mais antiga (instale com
`archivum addons install`). Nada mais seu é alterado e nada é removido;
antes é feito um backup de segurança (`archivum restore undo`). O arquivo é
conferido como qualquer outro backup (só tipos de arquivo de configuração
do WoW, caminhos seguros, limites de tamanho). Recusado com o jogo aberto.

| Opção | Significado |
| --- | --- |
| `--config` | Também o `Config.wtf` dele (gráficos, som: configurações do PC dele) |
| `--characters` | Também as pastas dos personagens que existem do seu lado com o mesmo reino + nome (os outros são listados e pulados) |
| `--account CONTA` | Sua pasta de conta, quando `WTF/Account` tem mais de uma |
| `--from CONTA` | A pasta de conta dele, quando o backup tem mais de uma |
| `--dry-run`, `--yes`, `--force` | Como no `restore` |

Na janela: Jogos > card do jogo > **Restaurar configurações de um
amigo...** abre o seletor de arquivos do sistema, mostra o plano e as duas
opções (ambas desligadas por padrão).

### `archivum export [-g jogo] <ref> <arquivo ou pasta> [--force]`

Salva uma cópia de um backup em outro lugar, por exemplo para enviar a um
amigo (que a aplica com `restore-friend`). Numa pasta existente o backup
mantém o próprio nome; um arquivo existente só é substituído com
`--force`. A cópia é gravada primeiro ao lado do destino e depois
renomeada, então uma cópia que falha não deixa nada pela metade. A cópia
só pode ser lida por você (modo 0600), como os próprios backups.

Na janela: cada linha de backup tem **Exportar...** (diálogo de salvar do
sistema; se o arquivo escolhido já existe, a janela pergunta antes de
substituir).

## Sincronização

Estes comandos levam backups entre este PC e um **remoto**: uma pasta
sincronizada (Syncthing, o app de um drive na nuvem, uma pasta de rede)
ou uma conta do Cloudsync. `remote`, `push` e `pull` nunca mexem na WTF; o
`sync` só restaura depois de mostrar o plano e perguntar. Como ele decide:
[sync.md](sync.md).

### `archivum remote [show | set folder <caminho> | set cloud | off]`

`set folder` usa como remoto uma pasta que outro programa mantém
sincronizada (Syncthing, app de nuvem, compartilhamento de NAS); ela
precisa existir. `set cloud` usa a conta archivum-cloudsync em que você
entrou (`archivum cloud login` antes); os backups são criptografados neste
PC antes do envio (veja [sync.md](sync.md#backend-archivum-cloudsync)).
`show` (o padrão) lista os backups do remoto por jogo, do
mais novo para o mais antigo, com a máquina que enviou cada um e se ele já
está aqui. `off` esquece o remoto (nada nele é apagado).

### `archivum push [-g jogo] [ref]`

Envia um backup manual (padrão: `latest`) com o seu registro de checksum.
Backups já enviados são pulados. Backups de segurança nunca são enviados.

### `archivum pull [-g jogo] [latest|N|arquivo]`

Baixa um backup do remoto (padrão: o mais novo; `N` conforme a numeração
do `remote show`) para a pasta de backups local. O tamanho e o SHA-256 são
conferidos com o registro e o arquivo é validado antes de ser mantido; um
backup ainda sincronizando ou danificado é recusado. Não restaura: rode
`archivum restore <arquivo> --dry-run` para ver o que mudaria, e use
`--no-conf` para manter as configurações gráficas deste PC.

`status`, `list` e `backup` terminam com um aviso de uma linha quando o
remoto tem um backup mais novo que todos os locais. Depois de um `push` (de
um backup igual à WTF) ou de uma restauração completa de um backup que está
no remoto, o archivum guarda esse backup como a base de sincronização deste
PC (`state.json`, ao lado da configuração; o `remote show` mostra como
"synced with"). O `archivum sync` usa isso para saber qual lado mudou.

### `archivum sync [-g jogo] [--keep local|remote] [--yes]`

Compara este PC e o remoto com a base de sincronização e faz a única coisa
segura ([tabela](sync.md#o-que-o-archivum-sync-decide)): nada mudou → "Up
to date"; só este PC mudou → faz backup (ou reaproveita um backup igual) e
envia; só o remoto mudou → baixa o backup mais novo e roda a restauração
normal com `--no-conf` (plano, confirmação a não ser com `--yes`, backup de
segurança). Mudanças só no `Config.wtf` e nos arquivos de gamepad não
contam.

Se os dois lados mudaram, ou se este PC nunca sincronizou e o remoto já
tem backups, ele não muda nada, mostra os dois lados e sai com erro. Rode
de novo com `--keep local` (envia o estado deste PC) ou `--keep remote`
(restaura o remoto aqui; `archivum restore undo` desfaz).

### `archivum sync [-g jogo] --background`

O que o timer do app da bandeja roda (só com o Cloudsync como remoto; com uma
pasta sincronizada, só quando você clica em **Sincronizar agora** em
Configurações > Geral ou em **Procurar atualizações** na bandeja): envia todo backup manual e de saída
do jogo que o remoto não tem e baixa todo backup do remoto que este PC não
tem, para a pasta de backups. **Nunca restaura** e nunca mexe em `WTF` nem
em `AddOns`. Um backup remoto com o mesmo nome, tamanho e SHA-256 de um
local é pulado. A cópia local sempre vence: um backup remoto com o nome de
um local mas conteúdo diferente fica no remoto e aparece como `Conflict:`.
A última linha é sempre
`Background sync: pushed N, downloaded M, conflicts K.`

### `archivum cloud`

Conta num servidor [archivum-cloudsync](https://github.com/ItemRaro/archivum-cloudsync)
(dá para hospedar o seu). Entrar na conta já a torna o remoto de
sincronização (veja [sincronização](sync.md)) e sincroniza as
configurações uma vez (`archivum settings sync`).

- `archivum cloud signup <usuário> [--server URL] [--invite CÓDIGO] [--email E]`
- `archivum cloud login <usuário> [--server URL]`

  O servidor lista a sessão com o nome deste PC (`archivum device set
  --name`, na janela: Configurações > Este PC; padrão = o nome do host).
  Não existe um nome separado no login.
- `archivum cloud use`: o passo que roda depois de todo login, feito à mão
  (a conta vira o remoto de sincronização e as configurações são
  sincronizadas uma vez). Um remoto de pasta sincronizada deixa de ser
  usado (nada nele é apagado); para uma pasta do Drive/Syncthing use a
  pasta de cópia (`archivum config copy-dir`).
- `archivum cloud status`: servidor, usuário, dispositivo e espaço usado.
- `archivum cloud devices [--remove ID]`: PCs conectados; `--remove` desconecta um.
- `archivum cloud logout`

A senha é lida como uma linha da entrada padrão (para scripts:
`printf '%s\n' "$PW" | archivum cloud login alice`); a janela terá um campo
de senha. Os backups são criptografados no seu PC: a senha gera a chave,
então o servidor não consegue lê-los, e o primeiro login em cada PC precisa
da senha. O cadastro mostra uma **chave de recuperação** uma única vez; sem
ela, uma senha esquecida significa que ninguém consegue decifrar seus
backups na nuvem. Na janela Wails o mesmo fica em **Configurações >
Cloudsync**, com campo de senha. O endereço do servidor tem que ser `https://` (`http://`
só para `localhost`). Este PC guarda o token da sessão e a chave de dados
decifrada em `cloudsync.json`, ao lado do `config.json`, legível só por
você; a senha nunca é guardada.

### `archivum device [show | --json | set [--name N] [--comment C] | forget <id>]`

A identidade deste PC para a sincronização. O archivum cria uma única vez
um **id de dispositivo** aleatório (guardado no `config.json`) e todo
backup que ele envia leva esse id, então dá para separar os backups por PC
mesmo depois de sair e entrar de novo na conta (as sessões de login do
servidor mudam a cada login; o id do dispositivo não). O nome padrão é o
nome do computador; o comentário é texto livre (por exemplo, "PC da sala").

- `archivum device`: nome, id e comentário deste PC; com remoto Cloudsync,
  também os PCs da conta (visto por último, número de backups, comentário).
- `archivum device set --name "PC de jogos" --comment "sala"`: altera
  esses dados (com Cloudsync, também na lista da conta). Um nome novo
  também renomeia a sessão Cloudsync deste PC quando há login; um servidor
  anterior ao archivum-cloudsync 0.3.0 não sabe fazer isso, então a sessão
  fica com o nome antigo até o próximo login (o comando avisa).
- `archivum device forget <id>`: tira outro PC da lista da conta; os backups
  dele ficam.
- `archivum device --json`: o mesmo em JSON para scripts (`this`, `cloud`,
  `devices`, `legacy` = backups enviados antes dos ids de dispositivo). Se
  a conta não puder ser lida (sem rede, sessão encerrada), `cloudErr` diz o
  motivo e o comando termina com sucesso mesmo assim.

Na janela: Configurações > **Este PC** edita nome e comentário e lista os
PCs da conta com **Esquecer**.

Cada backup também guarda o PC que o fez (id + nome do dispositivo, dentro
do arquivo). `archivum list` tem a coluna PC (`this` = este PC),
`archivum show <ref>` mostra `PC: <nome> (this PC | another
PC)`, e no card do jogo na janela os backups de outros PCs trazem a marca
"de <nome>" e um filtro "Mostrar backups de" (todos os PCs / este PC / cada
PC). Backups feitos antes disso só têm o nome do host, então contam como
deste PC quando o nome do host bate.

### `archivum settings [show | push | sync | pull [--as <device id>]]`

Guarda as configurações do archivum na conta Cloudsync, dentro da mesma
lista criptografada dos backups (o servidor não consegue lê-las). Precisa
do Cloudsync como remoto. Elas são sincronizadas sozinhas logo depois do
login e enviadas toda vez que o app da janela fecha (Sair na bandeja, ou
fechar a janela quando não há bandeja); também há botões para fazer isso à
mão.

A regra: **tudo é compartilhado, menos onde ficam os jogos de cada PC.**

- Compartilhadas por todos os PCs: idioma, quantidades a manter, intervalo
  da sincronização, menu lateral (completo ou compacto) e a pasta de
  cópia. A pasta de cópia é guardada uma vez por sistema operacional (uma
  pasta do Windows não significa nada no Linux), e um PC só a usa se ela
  funcionar nele: caminho absoluto cuja pasta, ou pelo menos a pasta-mãe,
  existe, e que não é a pasta principal de backups. Senão esse PC mantém a
  própria pasta de cópia e diz o motivo.
- Por PC (pela chave do id de dispositivo), nunca aplicados em outro PC:
  os jogos cadastrados (caminho do exe, comando do launcher). Só o
  `pull --as` (este PC É aquele PC, depois de reinstalar) os recebe.
- Não são configurações, então nunca sincronizam: a chave de pausar a
  sincronização, a de interceptar links curseforge:// e "Iniciar com o
  sistema" (são entradas do sistema deste PC), o id de dispositivo.
- Nunca enviados: a sessão, a senha, a chave de recuperação.

Comandos:

- `archivum settings`: o que a conta tem (compartilhadas + seção de cada PC).
- `archivum settings push`: salva as configurações deste PC (as
  compartilhadas e a seção própria).
- `archivum settings sync`: o passo do login. Se a conta já tem
  configurações compartilhadas, elas são aplicadas aqui e só a seção deste
  PC é salva; se não tem, as deste PC viram as da conta. Um PC ainda sem
  jogo cadastrado (instalação nova) só recebe as compartilhadas e não entra
  na lista de PCs da conta, para você ainda poder dizer qual PC ele é.
- `archivum settings pull`: aplica aqui as configurações compartilhadas.
- `archivum settings pull --as <id>`: depois de reinstalar, "este PC é
  aquele PC": adota o id de dispositivo, nome e comentário dele (os backups
  novos contam como daquele PC) e os jogos (e a pasta de backups de um
  cliente mais antigo como pasta de cópia, quando a conta não tem uma para
  este sistema). Cada
  caminho de jogo é conferido de novo como no `archivum add`; um jogo que
  não está naquele caminho neste PC é avisado e pulado (cadastre de novo ou
  use Detectar).

Na janela: Configurações > **Este PC** tem **Salvar configurações na
conta** (= push), **Aplicar configurações da conta** (= pull) e, em cada
outro PC da conta, **Este PC é este** (= pull --as, pergunta antes).

Com Cloudsync a lista de dispositivos fica dentro da lista de backups
criptografada, então o servidor nunca vê nomes, comentários nem ids.
`archivum cloud devices` é outra coisa: as sessões de login do servidor.

## Informações

### `archivum status`

Para um jogo, mostra:

- os caminhos do exe, da WTF e dos backups;
- se o jogo está aberto agora;
- as contas e o número de personagens;
- quando foi o último backup manual e se a WTF mudou desde então;
- quantos addons estão instalados; quais addons o último backup espera que
  faltam ou estão mais antigos agora; e quais foram instalados desde então.
  Veja [verificando os addons](restore.md#verificando-os-addons).

### `archivum addons`

Lista os addons instalados, lidos dos arquivos `.toc`: pasta, versão, ID do
projeto na CurseForge (quando o autor informa) e título. Pastas `Blizzard_*`
são ignoradas.

`--compare <latest|N|arquivo>` compara a lista de addons de um backup com o
que está instalado: quantos faltam, quantos precisam de atualização e quantos
estão ok, e depois a lista (addons de várias pastas aparecem uma vez só; as
contagens também são de addons, com o número de pastas entre parênteses
quando é diferente).
Útil depois de reinstalar o jogo, antes ou depois de restaurar:

```sh
archivum addons --compare latest
```

### `archivum addons install [-g jogo] <arquivo.zip | link> [--yes] [--dry-run] [--queue] [--any-version]`

Instala um addon a partir de um `.zip` que você baixou, ou direto de um link
de download do CurseForge:

- `https://www.curseforge.com/api/v1/mods/<id do mod>/files/<id do arquivo>/download`
  (funciona sem chave de API do CurseForge; redireciona para forgecdn.net), ou
- um link de arquivo em `forgecdn.net`, por exemplo
  `https://mediafilez.forgecdn.net/files/9951/88/EllesmereUI-v10.0.zip`.

O link precisa ser `https` e ficar em `www.curseforge.com` /
`*.forgecdn.net` em **todos** os redirecionamentos; qualquer outro é
recusado antes de baixar um byte. O download tem limite de 256 MiB, vai
para `downloads/` na pasta de dados do archivum e é apagado depois da
instalação (ou depois que a cópia do zip foi para a fila). O link da página
do botão **Install** do CurseForge (`/wow/addons/<nome>/install/<id do
arquivo>`) não serve: não tem o id do mod e só abre no navegador -- use o
link de download, baixe o zip e escolha o arquivo, ou deixe o archivum
abrir os links `curseforge://` do botão Install (veja
[`archivum curseforge-links`](#archivum-curseforge-links-status--on--off)).
Um link `curseforge://` (com id do addon e id do arquivo) também é aceito
aqui. `archivum addons
download <link>` só baixa e mostra o caminho local (a janela usa isso: um
download, depois prévia e instalação a partir do arquivo; esses downloads
são apagados depois de um dia).

O zip inteiro é conferido antes de gravar qualquer coisa:

- cada item do nível de cima precisa ser uma pasta com o seu próprio `.toc`
  (`<Pasta>.toc` ou `<Pasta>_<versão>.toc`); arquivos soltos, `Blizzard_*`
  e pastas ocultas são recusados;
- nada de caminhos absolutos, `..`, barras invertidas, links simbólicos ou
  arquivos especiais, nem nomes inválidos ou repetidos no Windows;
- no máximo 20 000 itens, 256 MiB por arquivo e 1 GiB no total (o tamanho
  real descompactado também é limitado, não só o que o zip declara).

Os arquivos são descompactados numa pasta temporária ao lado de `AddOns` e
depois movidos para o lugar. Pastas já instaladas só são substituídas depois
que você confirma (ou com `--yes`), e as antigas são **movidas** para
`Interface/archivum-trash/<hora>/`, não apagadas (só o `config trash-days`
esvazia pastas antigas da lixeira). `--dry-run` só mostra o
que seria instalado. Como toda mudança de addon, a instalação passa pela
[fila](#archivum-addons-queue--g-jogo---remove-id---run): com o jogo
fechado ela roda na hora e mostra cada passo; com o jogo aberto espera o
jogo fechar. `--queue` só põe na fila. Na WTF só muda a lista de addons do archivum
(`WTF/archivum/addons.json`): ela registra de onde veio cada pasta
instalada (nome e SHA-256 do zip, link e IDs do CurseForge, hora; veja
[backups](backups.md#a-lista-de-addons-dentro-da-wtf)). As configurações
salvas dos addons nunca são tocadas. `--source <link>` informa o link de
download de um zip que você já baixou (a janela passa isso depois de baixar
um link); precisa ser um link que o archivum aceita, como acima.

**Versão do jogo.** Os addons são instalados para o jogo em que vão entrar:
um arquivo feito para o WoW Forever no `_forever_`, um do Retail no
`_retail_`, e assim por diante. Para um link do CurseForge, o archivum
primeiro pergunta ao CurseForge para quais versões do jogo o arquivo foi
feito (sem chave de API) e recusa, antes de baixar, um arquivo cujas versões
não incluem o `major.minor` do jogo (WoW Forever `1.60.x`, Classic Era
`1.15.x`, Retail `12.x`...). Um arquivo assim nunca é instalado sem
perguntar: no terminal o archivum avisa e pergunta, antes de baixar:

```
warning: Details-71.zip is made for WoW 1.15.9, not for this game (forever 1.60.1.71139); it may not work or may cause errors.
Install it anyway? [y/N]
```

`y` instala; qualquer outra coisa (ou Enter) não instala nada. Sem terminal
(scripts) e com `--dry-run` não há pergunta; ele é recusado:

```
error: Details-71.zip is made for WoW 1.15.9, not for this game (forever 1.60.1.71139); pick the file for your game version, or add --any-version to install it anyway
```

`--any-version` instala mesmo assim, sem perguntar. Quando o CurseForge não tem como dizer
(sem internet, o site mudou, ou um zip que você mesmo escolheu), o archivum
lê os próprios arquivos `.toc` do addon: cada `.toc` de uma pasta que o
jogo pode carregar (`Nome.toc`, `Nome_Vanilla.toc`, ...) lista números
`## Interface`, e a pasta precisa ter pelo menos um do `major.minor` do
jogo (WoW Forever 1.60 = `160xx`, Retail 12.0 = `1200xx`). Senão o archivum
pergunta do mesmo jeito, ou recusa sem terminal:

```
error: the .toc of ClassicOnly (interface 11508) is made for another game version, not for this game (forever 1.60.1.71139); get the version for your game, or add --any-version to install it anyway
```

Um zip cujos `.toc` não listam nenhuma interface não tem como ser
conferido: o archivum instala e avisa. Nome, data e versões do jogo do
arquivo (do CurseForge) ficam na lista de addons, junto com o jogo para o
qual ele foi instalado. Na janela, um addon assim abre um aviso que
explica o motivo, com o botão **Instalar mesmo assim**.

### `archivum curseforge-links [status | on | off]`

O botão **Install** do site do CurseForge abre um link `curseforge://`,
normalmente no aplicativo do CurseForge. `on` torna o archivum quem abre
esses links para o seu usuário (opcional; na janela fica em
Configurações > Addons):

- Linux: uma entrada de menu oculta `archivum-curseforge.desktop` em
  `~/.local/share/applications` e o padrão `x-scheme-handler/curseforge`
  em `~/.config/mimeapps.list` (o arquivo que o `xdg-mime` grava);
- Windows: a chave de registro `HKCU\Software\Classes\curseforge`.

O programa que abria os links antes fica salvo no `config.json` e volta
com `off` (se você escolheu outro aplicativo nesse meio-tempo, o `off` não
mexe nele). Clicar em Install passa a iniciar `archivum --open-uri <link>`
-- ou entrega o link ao archivum que já está aberto -- e a janela abre
Addons > Instalar com o link: baixa o arquivo
(`https://www.curseforge.com/api/v1/mods/<id do addon>/files/<id do arquivo>/download`)
e mostra a prévia e a confirmação de sempre; nada é instalado sem o seu
OK, e com o jogo aberto vai para a fila. O formato exato dos links do
CurseForge não é documentado: o archivum aceita qualquer link
`curseforge://` com `addonId` (ou `projectId`/`modId`) e `fileId`
numéricos, e mostra cada link recebido no painel de saída -- mande essa
linha se uma instalação por link falhar.

### `archivum addons queue [-g jogo] [--remove <id>...] [--run]`

Toda mudança de addon -- `install`, `update`, `match-backup`, `uninstall`,
e os mesmos botões da janela -- passa por esta fila, com o jogo aberto ou
não. Com o jogo fechado o comando roda a fila na hora; com o jogo aberto
nada é gravado em `AddOns` e a fila roda assim que o jogo fecha. `--queue`
nesses comandos só põe na fila.

- Um zip que você escolheu é conferido como acima e uma **cópia** vai para
  a pasta de dados do archivum (`~/.local/share/archivum/queue/` ou
  `%LOCALAPPDATA%\archivum\queue\`), nunca para AddOns/WTF. Se for
  substituir pastas instaladas, a confirmação é pedida na hora de pôr na
  fila.
- Atualizações e igualar ao backup entram na fila como o link do
  CurseForge e são **baixadas na hora de executar** (nada de rede enquanto
  você joga).
- A mesma mudança não entra duas vezes (mesmo zip, mesmo link, mesmas
  pastas a remover): `Already queued (id ...)`.

Quando o jogo fecha, o app da bandeja percebe na hora (ele espera o
processo do jogo em vez de conferir a cada 30 segundos), faz o backup de
saída do jogo (o ponto de volta), roda a fila, depois sincroniza, e avisa
o resultado. Cada item é conferido de novo logo antes de instalar
(SHA-256 da cópia, o zip inteiro, a versão do jogo). Se o jogo abrir de
novo no meio, para e o resto fica na fila; um item com falha fica na fila
com o motivo. A fila sobrevive a reinícios.

Uma execução mostra cada passo (a saída da linha de comando é em inglês):

```
Addon queue of forever: 2 item(s).
[1/2] Update DialogKey 1.2.62 -> DialogKey-1.2.63
  downloading from CurseForge (project 1093429, file 7316021)
  downloaded DialogKey-1.2.63.zip (312.4 KiB)
  zip checked: 1 addon folder(s), 14 files, 1.1 MiB unpacked
  CurseForge file: DialogKey-1.2.63.zip, updated 2026-12-08, for WoW 1.60.1
  DialogKey: 1.2.62 -> 1.2.63
  Installed: DialogKey
  Old folders moved to: .../Interface/archivum-trash/2026-12-10_140102Z
  done in 1.3 s
[2/2] Uninstall Grid
  Moved to .../Interface/archivum-trash/2026-12-10_140103Z: Grid
  done in 0.0 s

Queue finished in 1.4 s: 1 updated, 1 removed.
Install queue: installed 2, failed 0.
```

Sem opções, lista a fila do jogo (id, hora, o que faz, pastas, zip ou
link, último erro). `--remove <id>` tira itens (e apaga as cópias);
`--run` roda a fila agora (jogo fechado). Os últimos 50 itens concluídos
ficam em `history.json`, ao lado da fila (a página Fila da janela mostra
eles).

### `archivum addons outdated [-g jogo] [--json] [--refresh] [--offline] [--backup ref]`

Pergunta ao CurseForge, para cada addon instalado, qual é a **versão
estável** (não beta/alpha) mais nova feita para a versão deste jogo (o
mesmo major.minor do build do jogo, por exemplo 1.60 no WoW Forever) e
compara com o que está instalado. A versão instalada é **sempre** a da
pasta do addon em `AddOns` (o `.toc` dela), nunca uma versão que o
archivum guardou: um addon mudado à mão ou por outra ferramenta mostra a
versão real. Não precisa de chave de API: o archivum
usa o endpoint público do site do CurseForge, uma consulta por addon,
algumas por vez. Se o CurseForge não responder, aquele addon só aparece
como "unknown" (desconhecido).

O projeto do CurseForge de um addon vem, nesta ordem: do registro de
instalação do próprio archivum (addons instalados por link do CurseForge;
o projeto continua valendo mesmo depois que a pasta mudou), de um vínculo
que você define com `addons link` ou do `.toc` do addon
(`## X-Curse-Project-ID`). Addons sem nada disso aparecem como "no
CurseForge link" (sem vínculo). Quando o archivum não consegue ligar um
addon a uma página do CurseForge que funcione (sem projeto, um id de
projeto sem arquivos, ou nenhum arquivo para este jogo vindo de um id que
ele mesmo não instalou), a lista termina com esses addons e como
vinculá-los.

A coluna **BACKUP** compara a versão instalada com a lista de addons do
seu backup mais recente (`--backup` escolhe outro: `latest`, um número ou
um arquivo): `= 1.2` é a mesma versão, `1.1` outra, `-` fora do backup.
Quando são diferentes, o archivum procura o arquivo do CurseForge com a
versão do backup (o arquivo exato quando o backup registrou, senão um
arquivo do projeto com essa versão no nome) para o
[`match-backup`](#archivum-addons-match-backup--g-jogo-nomepasta----all---backup-ref---yes---queue)
poder voltar para ela.

Como compara: quando o archivum instalou o addon pelo CurseForge ele sabe
qual é o arquivo, então um arquivo com id maior = atualização. Senão, o
`## Version` do `.toc` é comparado com a versão no nome do arquivo mais
novo (`v1.2.62` contra `DialogKey_Numy-v1.2.63.zip` = atualização); quando
não dá para saber, diz "maybe newer" (talvez mais nova).

As respostas ficam guardadas por 6 horas na pasta de dados do archivum
(`addon-updates.json`). `--refresh` pergunta de novo agora; `--offline` usa
só as respostas guardadas (o que a janela mostra ao abrir uma página).
`--json` é para scripts.

### `archivum addons update [-g jogo] <nome|pasta>... | --all [--yes] [--refresh] [--queue] [--no-compare]`

Atualiza addons para o arquivo mais novo achado pelo `outdated`. Cada
atualização entra na fila como o link do CurseForge; quando a fila roda
(agora, ou quando o jogo fecha) o arquivo é baixado e instalado
exatamente como `addons install <link>` (conferência do zip, da versão do
jogo, pastas antigas para a lixeira, instalação registrada na lista de
addons, para a próxima consulta comparar pelo arquivo). `--all` atualiza
todos os addons com atualização disponível (os "maybe" só quando citados
pelo nome). Pergunta antes de começar, a não ser com `--yes`.

`--no-compare`: uma atualização costuma adicionar, renomear ou remover
pastas do addon, e aí ele fica diferente do backup feito antes dela (a
página Diferenças, o `status`, o `addons --compare` e o selo da aba Addons
mostram isso, e o `match-backup` ofereceria voltar). Com `--no-compare`,
depois que a atualização é instalada, as pastas dela como ficaram instaladas
contam como o que todo backup feito **antes** da atualização espera. Os
backups em si não mudam (uma restauração continua mostrando e restaurando a
lista real de addons deles), e um backup feito depois da atualização já
lista as pastas novas. Fica guardado em `addon-reference/<flavor>.json` na
pasta de dados do archivum. Na janela é a caixa **Não comparar com o backup
anterior após atualizar** das janelas de Atualizar (ela lembra a última
escolha).

### `archivum addons match-backup [-g jogo] <nome|pasta>... | --all [--backup ref] [--yes] [--queue]`

Volta para a versão de um addon que o seu backup mais recente (ou o do
`--backup`) lista, em vez de atualizar para a mais nova: para um addon
cuja versão em `AddOns` é diferente da do backup, ou um que o backup lista
e não está instalado. O archivum precisa do arquivo do CurseForge: o
exato que o backup registrou (o archivum instalou), ou um arquivo do
projeto do addon com essa versão no nome. Sem vínculo com o CurseForge ele
diz para vincular o addon antes. Como as atualizações, passa pela fila
(baixa na hora de executar). `--all` iguala todos os addons diferentes
que dá para igualar.

### `archivum addons link [-g jogo] <pasta|nome> <project id|link>` / `--remove <pasta|nome>`

Liga um addon ao projeto dele no CurseForge, para o `outdated` conseguir
consultá-lo e o `match-backup` achar a versão do backup. Use para addons
cujos arquivos não dizem o projeto, ou para trocar um id de projeto errado
ou morto num `.toc` (o seu vínculo vale mais). Use o **Project ID** que
aparece na página do addon no CurseForge (em "About this Project"), um
link `https://www.curseforge.com/projects/<id>` ou um link de download do
CurseForge. Links da página do addon (`/wow/addons/<nome>`) não têm o id e
são recusados com essa dica; um id sem nenhum arquivo no CurseForge também
é recusado. O vínculo fica em `WTF/archivum/addons.json` (vai junto com os
backups) até o `--remove`. Recusado com o jogo aberto, como toda gravação
no WTF.

### `archivum addons uninstall [-g jogo] <pasta>... [--yes] [--queue]`

Move as pastas do addon para `Interface/archivum-trash/<hora>/` (para
desfazer, mova de volta para `AddOns`). As configurações salvas do addon na
WTF ficam. Passa pela fila: na hora com o jogo fechado, senão quando ele
fechar.

## Configurações

### `archivum copies`

Compara a pasta principal de backups com a pasta de cópia (`config
copy-dir`). O archivum copia sozinho cada backup novo (feito aqui ou
baixado) para a pasta de cópia; ele nunca apaga nem substitui nada lá.

| Comando | Efeito |
| --- | --- |
| `archivum copies [-g jogo]` | Quantos backups existem só na pasta principal / só na pasta de cópia |
| `archivum copies push` | Copia agora para a pasta de cópia os backups que faltam nela |
| `archivum copies import` | Traz para a pasta principal os backups que só existem na pasta de cópia (por exemplo, de outro PC via Syncthing). Cada um é conferido como um download; os quebrados são ignorados. Nada é restaurado |

A janela tem o mesmo: Configurações > Backups mostra a pasta principal
fixa, o campo da pasta de cópia e **Importar backups dela**.

### `archivum config`

Sem argumentos, mostra o caminho do arquivo de configuração e os valores
atuais.

| Comando | Efeito |
| --- | --- |
| `archivum config copy-dir <caminho\|off>` | Pasta de cópia opcional: cada backup novo também é copiado para ela (veja [`archivum copies`](#archivum-copies)) |
| `archivum config keep <N>` | Backups manuais mantidos por jogo |
| `archivum config keep-auto <N>` | Backups automáticos mantidos por jogo |
| `archivum config retention-days <N\|off>` | Guarda os backups por N dias (1 a 3650). As quantidades viram o mínimo: os mais novos de cada tipo sempre ficam. `off` (padrão) = valem só as quantidades. Veja [Retenção](backups.md#retenção) |
| `archivum config trash-days <N\|off>` | Apaga as pastas de `Interface/archivum-trash` com mais de N dias depois da próxima instalação, desinstalação ou execução da fila de addons (nunca com o jogo aberto). `off` (padrão) = a lixeira é mantida |
| `archivum config language <en\|pt-BR\|auto>` | Idioma da janela (`auto` = idioma do sistema) |
| `archivum config sync-interval <minutos\|default>` | De quanto em quanto tempo o app da bandeja sincroniza (5 a 1440 minutos; padrão 30) |
| `archivum config sync-pause <on\|off>` | Pausa as sincronizações automáticas do app da bandeja (o backup de saída do jogo continua) |
| `archivum config side-menu <full\|compact>` | Menu lateral da janela com nomes, ou recolhido só com ícones (o botão « / » no fim do menu faz o mesmo) |
| `archivum config theme <dark\|light\|classic\|retail\|forever>` | Cores da janela (Configurações > Geral > Tema faz o mesmo); `dark` (escuro) é o padrão. Só as cores mudam, o layout não. Vai para a conta do Cloudsync junto com as outras configurações compartilhadas |
| `archivum config update-compare <on\|off>` | Padrão das janelas de Atualizar: `off` marca **Não comparar com o backup anterior após atualizar** (veja [`addons update --no-compare`](#archivum-addons-update--g-jogo-nomepasta----all---yes---refresh---queue---no-compare)); `on` (padrão) = compara como antes |
| `archivum config notify-app <on\|off>` | Aviso diário do app da bandeja sobre uma versão nova do archivum (padrão `on`) |
| `archivum config notify-addons <on\|off>` | Aviso diário do app da bandeja sobre atualizações de addons (padrão `on`) |
| `archivum config notify-style <archivum\|system>` | `archivum` (padrão) = aviso próprio do archivum no canto da tela, com o tema da janela; `system` = notificações do sistema |

### `archivum` / `archivum gui`

Sem comando, abre a janela do programa. Detalhes em
[Janela do programa](gui.md).

### `archivum update [check] [--json] | install`

Pergunta ao servidor público de atualizações do archivum
(`https://releases.archivum.occuria.com.br/updates/v1/archivum`, sem conta nem
token; `ARCHIVUM_UPDATES_URL` escolhe outro, vazio = desligado) qual é a
versão mais recente e compara com esta. `--json` mostra a resposta para
scripts (`current`, `latest`, `newer`, `can_apply`, `error`).

`install` baixa o binário deste sistema (`archivum-linux-amd64` ou
`archivum-windows-amd64.exe`), confere o tamanho e o SHA-256 com a resposta
do servidor e só então substitui o programa em execução (no Windows o
arquivo antigo fica como `archivum.exe.old` e é apagado na próxima vez que
a janela abre; downloads incompletos com mais de um dia também são apagados
nessa hora).
Arquivos de outro host são recusados. Depois reinicie o archivum. Versões
compiladas do código-fonte (`version` = `dev`) nunca são substituídas:
atualize-as pelo git.

Na janela: **Configurações > Geral > Atualizações do archivum** (*Procurar
nova versão*, depois *Atualizar para X*), e o *Procurar atualizações* da
bandeja também avisa quando existe uma versão nova. Depois da atualização a
janela avisa que o archivum vai fechar e abrir de novo, conta 10 segundos e
reinicia sozinho na versão nova (**Reiniciar agora** pula a espera,
**Depois** deixa para a próxima vez que abrir; com uma fila de addons
rodando ele não reinicia).

Enquanto está aberto (bandeja), o archivum também confere sozinho **uma vez
por dia** (a primeira dois minutos depois de abrir, depois um dia após a
conferência anterior, mesmo entre reinícios) e mostra **um aviso por versão
nova**; ele nunca instala nada sozinho (`config notify-app off` desliga
essa conferência; `notify-addons off`, o aviso diário de atualizações de
addons). Nada é conferido enquanto o jogo
roda ou enquanto o backup de saída do jogo está sendo feito. O estado fica
em `update-check.json` na pasta de dados do archivum.

### `archivum version`

Mostra a versão.

## Códigos de saída

`0` em caso de sucesso, `1` em qualquer erro. Os erros vão para a stderr com o
prefixo `archivum:`.
