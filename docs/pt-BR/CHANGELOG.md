# Changelog

Todas as mudanças relevantes deste projeto ficam registradas neste arquivo. A
versão em inglês, com as mesmas mudanças, está em
[CHANGELOG.md](../../CHANGELOG.md).

O formato segue o [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/),
e o projeto usa [Versionamento Semântico](https://semver.org/lang/pt-BR/spec/v2.0.0.html).

## [Unreleased]

## [0.12.0-beta] - 2026-12-31

### Adicionado
- **Atualizar sem comparar com o backup anterior**: as janelas de Atualizar
  e Atualizar todos têm a caixa **Não comparar com o backup anterior após
  atualizar** (ela lembra a última escolha). Uma atualização costuma
  adicionar, renomear ou remover pastas, e o addon ficava diferente do
  backup feito antes dela (Diferenças, o selo da aba Addons, `status`, e
  Igualar ao backup oferecendo voltar). Com a caixa marcada o addon
  atualizado conta como igual aos backups mais antigos; os backups em si
  não mudam. CLI: `archivum addons update --no-compare`,
  `config update-compare on|off`.
- **Avisos próprios do archivum**: uma janelinha no canto da tela, com o
  tema da janela (emblema, título, texto, **Abrir** / **Fechar**, fecha em
  12 s, fica enquanto o ponteiro está em cima). **Abrir** mostra o archivum
  na página do aviso. No Wayland ele aparece pelo XWayland; onde não
  consegue aparecer, a notificação do sistema é usada.
- **Configurações > Geral > Notificações**: ligar ou desligar o aviso
  diário de versão nova do archivum e de atualizações de addons (os dois
  ligados por padrão; a conferência desligada nem é feita), **Usar as
  notificações do sistema** e **Mostrar um aviso de exemplo**. CLI:
  `config notify-app|notify-addons on|off`,
  `config notify-style archivum|system`.

## [0.11.0-beta] - 2026-12-30

### Segurança

- Compilado com Go 1.27.5 (corrige as vulnerabilidades de net/http, HTTP/2 e crypto/x509 do Go 1.27.1); golang.org/x/crypto 0.62.0.


### Adicionado
- **Restauração personalizada**: cada backup no cartão do jogo (Jogos >
  Detalhes) tem **Restaurar addons...**: o archivum lista os addons cujas
  configurações estão no backup (addons de várias pastas numa linha só;
  addons que não estavam instalados na época e a interface da Blizzard à
  parte), você marca os que devem voltar e escolhe se este PC mantém os
  gráficos e o som, e segue o plano, o backup de segurança e a restauração
  de sempre. Linha de comando: `archivum restore <ref> --list-addons
  [--json]`, `--addon` aceita vários nomes (repetindo ou com vírgulas) e um
  addon de várias pastas volta inteiro, `--conf` restaura também o
  Config.wtf do backup.

## [0.10.1-beta] - 2026-12-12

### Alterado
- **Reiniciar depois de atualizar**: depois de *Atualizar para X* a janela
  avisa que o archivum vai fechar e abrir de novo, conta 10 segundos e
  reinicia sozinho na versão nova (**Reiniciar agora** pula a espera,
  **Depois** deixa para a próxima vez que abrir). Ele espera uma
  sincronização ou backup em andamento terminar e não reinicia com uma fila
  de addons rodando. Antes era preciso sair pela bandeja e abrir o archivum
  de novo.

## [0.10.0-beta] - 2026-12-11

### Adicionado
- **Atualizar todos**: Addons > Gerenciar tem **Atualizar todos (N)** (a
  confirmação lista cada addon com a versão atual e a nova); na linha de
  comando, `archivum addons update --all` como antes.
- **Igualar ao backup**: o archivum compara a versão de cada addon também
  com o seu backup mais recente e pode voltar para a versão do backup em
  vez de atualizar (o arquivo exato do CurseForge que o backup registrou,
  ou um arquivo do projeto do addon com essa versão no nome). Os cartões
  mostram as versões instalada, do backup e do CurseForge, com **Igualar
  ao backup**; **Igualar ao backup (N)** faz todos; em Divergências, os
  addons faltando ganham **Instalar a versão do backup**. Linha de
  comando: `archivum addons match-backup <nome>|--all [--backup ref]` e
  uma coluna BACKUP em `addons outdated` (`--backup` escolhe o backup).
- **Sugestão de vínculo**: quando o archivum não consegue ligar um addon a
  uma página do CurseForge (sem projeto, um id de projeto sem arquivos, ou
  nenhum arquivo para este jogo), Gerenciar lista esses addons com
  **Vincular agora...**, que pergunta um por um (com **Procurar no
  CurseForge**); o `addons outdated` cita os nomes. Um vínculo seu agora
  também substitui um id de projeto errado vindo de um `.toc`.
- Página Fila: estado ao vivo (aguardando / em andamento), o registro
  passo a passo da última execução e os últimos itens concluídos
  (guardados em `history.json`).

### Alterado
- **Toda mudança de addon passa pela fila**, com o jogo aberto ou não:
  instalar, atualizar, atualizar todos, igualar ao backup e desinstalar
  (janela e linha de comando). Com o jogo fechado a fila roda na hora; com
  ele aberto, espera o jogo fechar. Atualizações entram na fila como o
  link do CurseForge e são baixadas na hora de executar, então nada é
  baixado enquanto você joga. A mesma mudança não entra duas vezes.
  `--queue` só põe na fila.
- Saída mais informativa: cada item da fila diz o que faz
  (`[1/3] Update DialogKey 1.2.62 -> DialogKey-1.2.63`), o download e o
  tamanho, a conferência do zip, a versão de cada pasta antes e depois,
  para onde foram as pastas substituídas e quanto tempo levou; uma linha
  de resumo conta instalados, atualizados, igualados, removidos e falhas.
- O fechamento do jogo é percebido na hora: o app da bandeja espera o
  processo do jogo (pidfd no Linux, handle do processo no Windows) em vez
  de conferir a cada 30 segundos mais uma espera de 10 segundos, então o
  backup de saída e a fila de addons começam logo depois que o jogo fecha.
- A versão instalada mostrada e comparada é sempre a da pasta do addon em
  AddOns; um addon que o archivum instalou do CurseForge mantém o projeto
  depois de ser mudado à mão (só o arquivo fica desconhecido).

## [0.9.0-beta] - 2026-12-09

### Adicionado
- Atualizações de addons pelo CurseForge (sem precisar de chave de API): o
  archivum pergunta ao CurseForge qual é a versão mais nova feita para a
  versão do seu jogo e mostra quais addons têm atualização. Ele sabe o
  projeto do CurseForge de um addon quando o próprio archivum o instalou
  por link, ou pelo `.toc` do addon (`## X-Curse-Project-ID`); os outros
  podem ser vinculados à mão (o "Project ID" da página do addon). As
  respostas ficam guardadas por 6 horas.
  - Janela: **Addons > Gerenciar** tem **Procurar atualizações**; cada
    cartão diz se está em dia ou qual atualização existe, com o botão
    **Atualizar** (baixado e conferido como qualquer instalação; vai para
    a fila se o jogo estiver aberto) e **Vincular ao CurseForge...** para
    addons sem projeto. Um número vermelho em **Gerenciar** conta as
    atualizações.
  - **Procurar atualizações** da bandeja e a verificação diária também
    avisam das atualizações de addons (a diária só quando o número muda).
    Nada é instalado sozinho.
  - CLI: `archivum addons outdated`, `archivum addons update <nome>|--all`
    e `archivum addons link <pasta> <project id|link>`.

## [0.8.1-beta] - 2026-12-07

### Corrigido
- Addons de várias pastas aparecem como um addon só em mais casos: uma
  pasta cujo `.toc` diz `## Group: <pasta principal>` (como a própria lista
  de addons do jogo agrupa) entra nessa pasta principal, e os autores são
  comparados sem os créditos depois do `;` ("Polestar; walking maps: ..." =
  "Polestar"). As 23 pastas do Polestar agora são um addon só (4 apareciam
  separadas). Plugins de outros autores continuam separados. A lista de
  addons guarda o grupo (`group` no `addons.json`); backups antigos agrupam
  pelo nome, como antes.

## [0.8.0-beta] - 2026-12-07

### Adicionado
- Banco de dados dos addons: o `WTF/archivum/addons.json` guarda também a
  descrição e o ícone de cada addon (do `.toc`) e, para instalações do
  CurseForge, o que o CurseForge diz do arquivo (nome, data, versões do
  jogo para as quais foi feito), o jogo em que foi instalado e a página no
  CurseForge. Os cartões de addon mostram o ícone (`.tga`, `.png` ou `.jpg`), a descrição, a versão,
  as datas de instalação e do arquivo e as versões do jogo.
- Os addons são instalados para a versão do jogo em uso: um arquivo do
  CurseForge feito para outra versão (por exemplo, um do Classic Era para
  o WoW Forever) não é instalado sem perguntar: no terminal o archivum
  avisa e pergunta "Install it anyway?" (antes de baixar), em scripts é
  recusado com o motivo; `addons install --any-version` instala mesmo
  assim. Quando o CurseForge não tem como dizer,
  ou para um zip que você escolheu, quem decide são os `.toc` do próprio
  addon (números `## Interface`; basta um `.toc` da pasta para este jogo),
  com a mesma pergunta/recusa; um zip cujos `.toc` não listam interface é instalado
  com um aviso. Na janela, um addon assim abre um aviso com o motivo e o
  botão **Instalar mesmo assim**.
- A lista de addons (`WTF/archivum/addons.json`) registra como o archivum
  instalou cada addon: por zip ou por link do CurseForge, o nome do zip, o
  SHA-256 dele, os IDs do addon e do arquivo no CurseForge e a hora da
  instalação (`archivum addons install`, a página Instalar da janela e a
  fila de instalação). O cartão do addon na janela mostra isso. Addons
  atualizados à mão ou por outra ferramenta perdem o registro. `archivum
  addons install --source <link>` informa de onde veio um zip já baixado.

### Alterado
- Instalar ou remover addons, sozinho, agora conta como mudança para o
  `archivum backup` (antes aparecia "nada mudou", e o backup mais novo podia
  levar uma lista de addons antiga). A sincronização continua reconhecendo
  estados da WTF registrados por versões anteriores.

### Corrigido
- A lista de addons era regravada a cada backup quando algum addon
  declarava dependências, mesmo sem nada ter mudado.

## [0.7.0-beta] - 2026-12-05

### Adicionado
- Código-fonte público no GitHub (https://github.com/ItemRaro/archivum)
  sob a PolyForm Noncommercial License 1.0.0
  ([LICENSE.md](../../LICENSE.md)): livre para qualquer uso sem fins
  lucrativos. O caminho do módulo Go agora é
  `github.com/ItemRaro/archivum`.
- Site `site/` para https://archivum.occuria.com.br: downloads (comandos
  de uma linha + arquivos com SHA-256 lidos na hora do servidor de
  atualizações, seu sistema primeiro), primeiros passos, a documentação
  completa (estes `docs/*.md`, renderizados no navegador) e o link do
  código; em inglês e português, com a mesma cara do app. HTML/CSS/JS
  puros; o `site/build.sh` monta tudo e o `site/caddy.conf` é o bloco do
  servidor.
- Retenção em dias (opcional): `archivum config retention-days N` /
  Configurações > Backups > *Guardar por (dias)* apaga backups com mais
  de N dias, mas as quantidades viram o mínimo, então os backups mais
  novos de cada tipo sempre ficam (uma pausa longa no jogo nunca apaga
  todos). `archivum prune --days D` faz isso uma vez.
  `archivum config trash-days N` / Configurações > Addons > *Lixeira de
  addons* esvazia as pastas de `Interface/archivum-trash` com mais de N
  dias depois da próxima instalação, desinstalação ou execução da fila de
  addons. Os dois vêm desligados e vão junto com as configurações
  compartilhadas do Cloudsync.
- Instalador para Windows `install.ps1` (por usuário, sem administrador):
  `irm https://releases.archivum.occuria.com.br/updates/v1/archivum/latest/archivum-install.ps1 | iex`
  instala o `archivum.exe` em `%LOCALAPPDATA%\Programs\archivum` (tamanho
  e SHA-256 conferidos), uma entrada no menu Iniciar, a pasta no `PATH` do
  usuário e uma entrada em Configurações > Aplicativos; rodar de novo
  atualiza. `-Uninstall` (também por Configurações > Aplicativos) remove
  tudo isso, mais a entrada de iniciar com o Windows e o tratador de
  `curseforge://`; `-Purge` também as configurações e os backups, depois
  de perguntar; `-Local <arquivo>` instala a sua própria compilação. As
  releases trazem ele como `archivum-install.ps1`.
- O app da bandeja procura sozinho uma versão nova do archivum mais ou
  menos uma vez por dia (Windows e Linux; a primeira 2 minutos depois de
  abrir, depois um dia após a última, mesmo entre reinícios) e mostra um
  aviso por versão nova. Nunca instala sozinho e nunca confere enquanto o
  jogo roda ou o backup de saída do jogo está rodando. Estado em
  `update-check.json` na pasta de dados; uma versão já avisada pelo
  *Procurar atualizações* da bandeja não é avisada de novo.

### Alterado
- Textos da janela mais simples: o que o archivum salva e restaura (as
  configurações do jogo e dos addons) em vez de nomes de pastas; a página
  Instalar e Configurações > Addons explicam primeiro o jeito mais fácil
  (ligar os links do CurseForge e clicar em Instalar no site do
  CurseForge); as mensagens de desinstalar, fila e lixeira falam em
  "lixeira do archivum" em vez de caminhos de pastas.
- O servidor de atualizações ganhou endereço próprio,
  `https://releases.archivum.occuria.com.br/updates/v1/archivum`
  (instaladores, verificação de atualização no app e docs). O Cloudsync
  continua em `sync.archivum.occuria.com.br`. Instalações da 0.6.0-beta
  ainda perguntam no endereço antigo, que continua respondendo.
- O `install.sh` não precisa mais de token do GitLab: as versões vêm só
  do servidor público de atualizações, e a instalação em uma linha
  funciona sem clone (`curl -fsSL .../latest/archivum-install.sh | bash`).
  O `--token` é ignorado com um aviso, e o token salvo por instaladores
  antigos é apagado. O timer diário do systemd só é instalado com a
  atualização automática ligada (ele instala as versões novas); senão, a
  verificação diária do app da bandeja avisa das versões novas, então
  você não recebe mais dois avisos. Um timer antigo que só avisava é
  removido. A desinstalação devolve os links `curseforge://` ao tratador
  anterior.
- O login no Cloudsync sempre dá à sessão o nome deste PC (Configurações >
  Este PC, `archivum device set --name`; padrão = o nome do host): o campo
  separado "Nome deste PC" no login e a opção `--device` de `cloud
  signup|login` saíram, então o PC tem um nome só em todo lugar. A página
  de login mostra esse nome com um botão "Mudar nome...". Renomear o PC
  renomeia também a sessão logada (precisa do archivum-cloudsync 0.3.0;
  servidores mais antigos mantêm o nome antigo da sessão até o próximo
  login, com um aviso na saída).
- Addons de várias pastas também são reconhecidos sem id do CurseForge:
  uma pasta cujo nome começa com o nome de outra pasta instalada, do mesmo
  autor (`## Author`), faz parte daquele addon. As 23 pastas do
  EllesmereUI (WoW Forever, sem ids do CurseForge) agora aparecem como um
  addon só em Gerenciar e Divergências, em vez de 23; algumas partes
  faltando de um addon aparecem como uma entrada "EllesmereUI" com as
  pastas que faltam. Plugins de outros autores (por exemplo
  `ElvUI_WindTools`) continuam separados. `archivum addons --compare`,
  `status`, o plano de restauração e o de restauração de um amigo também
  agrupam usando a lista inteira de addons do backup: módulos faltando de
  um addon instalado saem numa linha só, ex. `EllesmereUI parts:
  EllesmereUIActionBars, EllesmereUINameplates`. As contagens de `addons
  --compare` e `status` são de addons, do mesmo jeito que a janela, com o
  número de pastas ao lado quando é diferente (`Missing: 1 (2 folders)`).

### Removido
- A janela Fyne antiga (0.5.x): o código dela (`internal/gui`), o
  `./build.sh --fyne` e os jobs da CI que ainda a compilavam. A janela é só
  a do Wails; um `go build` simples, sem a tag `wails`, não tem janela e
  avisa isso (a CLI funciona igual). A CI não instala mais os headers de
  OpenGL/X11/Wayland nem o MinGW, e a imagem de desenvolvimento
  (`scripts/dev.Dockerfile`) ficou menor.
- `archivum ui`, a página no navegador da 0.3.0 (obsoleta desde a 0.5.0):
  use a janela. O `docs/ui.md` saiu junto.

### Documentação
- README reescrito: o que o archivum faz hoje, instalação (uma linha no
  Linux e no Windows), compilação a partir do código, seções curtas de
  GUI e CLI e com o que ele é feito; os detalhes ficam em `docs/`. O
  `docs/usage.md` agora é `docs/cli.md` (linha de comando). O
  `docs/installation.md` foi reescrito para os instaladores, as
  atualizações e o download à mão; roadmap atualizado (Cloudsync,
  sincronização automática e instalação de addons estão prontos); o
  `docs/restore.md` explica como restaurar as configurações de um amigo.
- `docs/gui.md` reescrito para a janela nova (ainda descrevia a janela
  antiga em Fyne da 0.5): abas de cima e menus laterais, cartões dos
  jogos, páginas de addons e fila, todas as páginas de Configurações, a
  bandeja e o que fica bloqueado com o jogo aberto; capturas de tela novas.
  O início rápido do README aponta para Jogos > Adicionar.

## [0.6.0-beta] - 2026-12-03

Primeira release da janela nova (Wails): ícone na bandeja, temas,
instalação e fila de addons, login no Cloudsync e sincronização
automática, restaurar backup de um amigo, atualização pelo próprio app.
É uma beta: avise se algo estiver estranho.

### Adicionado
- Versões de pré-lançamento: `X.Y.Z-beta` (também `-beta.N`, `-alpha`,
  `-rc`). A atualização do app e o `install.sh` ordenam como o
  Versionamento Semântico (`0.6.0-beta` < `0.6.0-beta.2` < `0.6.0`), então
  uma beta passa para a release final; o CI publica tags `vX.Y.Z-beta[.N]`
  como as normais.
- Alertas vermelhos de addons: um ponto vermelho na aba Addons da janela
  quando algum jogo diverge do backup mais recente (addons faltando ou a
  mais) ou tem instalações esperando na fila; nas páginas de Addons um
  marcador vermelho com o número no ícone de Divergências (faltando + a
  mais) e de Fila (instalações esperando), também com o menu lateral
  recolhido. Some quando não há nada. As abas laterais não mostram mais
  contagens depois do nome.
- Atualizações pelo próprio app, do servidor público de atualizações:
  `archivum update [check] [--json] | install` (tamanho + SHA-256 conferidos
  antes de substituir o binário em execução; outros hosts recusados;
  versões do código-fonte nunca substituídas), seção "Atualizações do
  archivum" em Configurações > Geral, e o "Procurar atualizações" da bandeja
  também avisa quando há uma versão nova. Ao abrir, a janela apaga o que
  uma atualização anterior deixou (no Windows `archivum.exe.old`, downloads
  incompletos com mais de um dia).
- Exportar um backup: `archivum export <ref> <arquivo ou pasta> [--force]`
  e **Exportar...** em cada linha de backup na janela (diálogo de salvar do
  sistema, pergunta antes de substituir um arquivo) -- por exemplo, para
  enviar a um amigo usar com `restore-friend`.
- Restaurar o arquivo de backup de um AMIGO: `archivum restore-friend
  <arquivo>` e o botão "Restaurar configurações de um amigo..." no card do
  jogo na janela (seletor de arquivos do sistema). Por padrão só as
  configurações de addons da conta inteira dele (SavedVariables) são
  gravadas na sua pasta de conta, e o plano lista os addons que ele usa e
  que você não tem ou tem mais antigos; opcionais `--config` (o Config.wtf
  dele) e `--characters` (só personagens com o mesmo reino + nome aqui).
  Nada seu é removido; antes é feito um backup de segurança.
- A confirmação de instalação mostra o nome do addon no topo (o título do
  .toc, ex.: EllesmereUI; em pacotes, o addon principal do qual as outras
  pastas dependem ou que dá nome a elas). `addons install --dry-run` mostra
  esse nome na primeira linha, `Addon: <título>`.
- Os backups guardam o PC que os fez (id + nome do dispositivo no manifesto
  do arquivo; o id é criado no primeiro backup). `archivum list` tem a
  coluna PC e `archivum show` mostra
  `PC: <nome> (this PC | another PC)`; a lista de backups da janela marca
  os de outros PCs com "de <nome>" e ganha o filtro "Mostrar backups de"
  quando há mais de uma origem. Backups antigos usam o nome do host.
- Botão Install do CurseForge: `archivum curseforge-links on|off|status` e a
  nova opção em Configurações > Addons da janela (desligada por padrão)
  fazem o archivum abrir os links `curseforge://` (Linux: entrada de menu +
  padrão no mimeapps.list; Windows: HKCU\Software\Classes\curseforge). O
  programa anterior fica salvo e volta com `off`. Um link clicado abre
  Addons > Instalar na janela aberta (ou abre a janela): download, prévia,
  confirmação; com o jogo aberto vai para a fila. `addons install`/
  `download` também aceitam links `curseforge://`. Cada link recebido
  aparece no painel de saída (o formato do link ainda não é documentado).
- Entrar no Cloudsync (CLI ou janela) já torna a conta o destino da
  sincronização (sem passo extra; `archivum cloud use` faz isso à mão) e
  sincroniza as configurações uma vez (`archivum settings sync`: as
  configurações compartilhadas da conta valem quando ela tem; uma
  instalação nova sem jogo só as recebe e ainda não entra na lista de PCs
  da conta). O app da janela envia as configurações para a conta toda vez
  que fecha.
- Menu lateral recolhível na janela: o botão « no fim do menu lateral o
  reduz a ícones (o nome aparece na dica ao passar o mouse), » expande de novo. A escolha fica
  salva (`archivum config side-menu full|compact`).
- Instalar addon a partir de um link: `archivum addons install <link>` e o
  campo da página Addons > Instalar aceitam um link de download do
  CurseForge (`https://www.curseforge.com/api/v1/mods/<id>/files/<id>/download`,
  sem chave de API) ou um link de arquivo do forgecdn.net. Só `https` e só
  esses hosts, conferidos em cada redirecionamento; limite de 256 MiB; o
  zip baixado passa pelas mesmas verificações. Links da página Install do
  CurseForge são recusados com explicação. Novo `archivum addons download
  <link>`.
- Id de dispositivo: o archivum cria uma única vez um id aleatório para
  esta instalação (guardado no `config.json`) e marca com ele todo backup
  enviado, junto com o nome do dispositivo e um comentário opcional, para
  agrupar os backups por PC mesmo depois de um novo login. Com Cloudsync a
  lista de dispositivos da conta fica dentro da lista de backups
  criptografada. Novo `archivum device [set --name/--comment | forget
  <id>]`; a sessão de login usa o nome do dispositivo por padrão.
- Janela Wails: aba lateral Configurações > **Este PC** (nome, comentário,
  id; com Cloudsync, os PCs da conta com visto por último, número de
  backups e **Esquecer**) e `archivum device --json` por trás dela.
  Configurações > Cloudsync agora chama a lista do servidor de "Sessões
  (PCs conectados)" para não confundir com a lista de PCs.
- Configurações na conta Cloudsync: `archivum settings [show | push |
  pull [--as <id>]]`. Preferências compartilhadas (idioma, quantidades a
  manter, intervalo da sincronização) mais a seção de cada PC (pasta de
  backups, jogos) dentro da lista criptografada de backups, validadas na
  leitura; `pull --as` adota a identidade de outro PC depois de
  reinstalar, conferindo de novo cada caminho de jogo. Na janela: botões
  em Configurações > Este PC (salvar / aplicar / "Este PC é este").
- Fila de instalação de addons: `archivum addons install <zip> --queue`
  (com o jogo aberto) confere o zip e guarda uma cópia na pasta de dados do
  archivum, nunca em AddOns/WTF; `archivum addons queue [--remove <id>]
  [--run]` lista, remove ou executa a fila. Quando o jogo fecha, o app da
  bandeja faz primeiro o backup de saída, depois instala a fila (cada cópia
  conferida de novo por SHA-256 e por inteiro), depois sincroniza, e avisa o
  resultado; itens com falha ficam na fila com o motivo. Um `addons install`
  comum com o jogo aberto agora indica o `--queue`. Na janela Wails:
  Addons > Fila (tirar itens, "Instalar agora" com o jogo
  fechado), e Addons > Instalar oferece "Pôr na fila" com o jogo aberto.
- Protótipo da janela nova feita com Wails (visualização web do sistema,
  HTML/CSS/JavaScript puros, sem npm): abas principais Jogos | Addons |
  Configurações com abas laterais, cartões de jogo que expandem (backup com
  nota, backups com prévia da restauração e apagar), divergências de addons
  com contagens e lista de addons instalados, configurações com o uso de
  disco das pastas de backup, WTF e AddOns. Os cartões mostram o ícone lido
  do próprio exe do jogo (sem arte do jogo embutida). Compilada com `-tags wails`; a
  CI gera os binários como artefatos para teste. A janela publicada ainda é
  a do Fyne. Roda no Wails v3 (que já traz ícone na bandeja, iniciar com o
  sistema e instância única); no Linux usa GTK 3 + WebKitGTK 4.1
  (`-tags wails,gtk3,production`). Fica na bandeja do sistema (menu Mostrar
  / Sair, fechar a janela só esconde, abrir de novo mostra a janela que já
  está rodando); `archivum --tray` inicia escondido na bandeja.
  Configurações > Geral (no lugar da aba Idioma) tem "Iniciar com o sistema"
  (opcional; começa escondido na bandeja); o menu da bandeja acompanha a
  troca de idioma. Sem barramento de sessão D-Bus roda como janela simples
  (sem bandeja, fechar encerra) e explica no stderr em vez de sair calado.
- `archivum launcher [--set "comando" | --auto] [--start]`: o comando que
  abre o Battle.net de um jogo, detectado pelo Lutris no Linux (sem banco de
  dados, basta o arquivo `.yml` do jogo) ou pela pasta Arquivos de Programas
  no Windows, ou um comando seu. O cartão do jogo na janela Wails tem o
  botão **Abrir Battle.net** com o comando editável logo abaixo (recusado
  com o jogo aberto).
- `archivum addons install <arquivo.zip> [--yes] [--dry-run]` e
  `archivum addons uninstall <pasta>...`: instala um addon de um zip baixado
  (conferido como não confiável: pastas com o próprio `.toc`, sem truques de
  caminho, limites de tamanho) e desinstala addons. Pastas substituídas ou
  desinstaladas vão para `Interface/archivum-trash`, nunca são apagadas; os
  dois são recusados com o jogo aberto. Na janela Wails: **Addons >
  Instalar** (escolher o zip, prévia, confirmar) e o botão **Desinstalar**
  nos cartões de addons instalados.
- Windows: o archivum agora detecta o jogo aberto (lista de processos do
  Toolhelp + caminho completo do exe, só a biblioteca padrão do Go). Backup,
  restauração, instalar/desinstalar addons e o launcher são recusados com o
  jogo aberto, como no Linux; um processo com o mesmo nome de exe cujo
  caminho não dá para ler conta como aberto.
- `archivum cloud signup|login|logout|status|devices` (prévia): conta num
  servidor archivum-cloudsync com criptografia de ponta a ponta (a senha
  gera a chave no seu PC; os parâmetros do argon2id vindos do servidor têm
  limites conferidos). O cadastro mostra a chave de recuperação uma vez. O
  token da sessão e a chave de dados ficam em `cloudsync.json` (modo 0600),
  nunca a senha. Na janela Wails:
  **Configurações > Cloudsync** (entrar ou criar conta, chave de
  recuperação num diálogo que só fecha com "Já anotei", espaço usado, PCs
  conectados com opção de desconectar os outros, sair).
- `archivum remote set cloud`: sincronização (`push`, `pull`, `sync`,
  `remote show`) pela conta archivum-cloudsync conectada. Os backups são
  selados no PC; a lista de backups é um manifesto criptografado com um
  contador que só sobe (uma lista mais antiga vinda do servidor é
  recusada); gravações simultâneas tentam de novo; downloads só ficam se
  todos os blocos se autenticam e tamanho + SHA-256 batem.
- `archivum sync --background`: envia os backups manuais e de saída do
  jogo que faltam no remoto e baixa os backups do remoto que faltam neste
  PC, nunca restaura; mesmo nome + tamanho + SHA-256 = pulado, um remoto
  com o mesmo nome e outro conteúdo é um conflito informado e o arquivo
  local vence. `archivum backup --exit` faz o backup de saída do jogo
  (`_auto-exit`, limpo junto com os automáticos, sincronizado como os
  manuais; recusado com o jogo aberto). Timer interno `autosync`: nada automático com o jogo aberto, saída do jogo
  -> espera -> backup de saída -> sincronização, sincronização periódica
  pausável, verificação manual imediata.
- Janela Wails: o timer roda no app da bandeja. O menu da bandeja ganha
  "Procurar atualizações" (sincronização em segundo plano na hora, mesmo
  pausada ou com o jogo aberto) e o item marcável "Pausar sincronização".
  Quando o jogo fecha: backup de saída de cada jogo cadastrado, depois a
  sincronização em segundo plano (se houver remoto); nada automático com
  o jogo aberto. Notificação na área de trabalho só para novidades
  (backups de outros PCs baixados, conflitos, erros) pelo serviço de
  notificações do Wails. `archivum config sync-interval` / `sync-pause`.
  Os comandos da janela e do timer rodam um de cada vez.
- Configurações > Geral do Wails: seção **Sincronização automática**
  (pausar, intervalo, última sincronização automática e o erro dela,
  **Sincronizar agora** com o resultado no painel de saída). O timer e a
  sincronização de saída do jogo só usam o Cloudsync como remoto; uma pasta
  sincronizada é sincronizada nos cliques (Sincronizar agora, Procurar
  atualizações na bandeja). O Procurar atualizações da bandeja sempre
  responde com uma notificação ("tudo em dia" inclusive).

### Alterado
- As releases trazem a janela Wails: o `archivum-linux-amd64` precisa do
  GTK 3 + WebKitGTK 4.1 (não mais OpenGL), o `archivum-windows-amd64.exe`
  usa o WebView2. Para compilar do código, `./build.sh`. A janela Fyne
  (0.5.x) continua no código (`./build.sh --fyne`), mas não sai mais nas
  releases.
- Menus laterais: Addons começa por Gerenciar (depois Divergências,
  Instalar, Fila) e Configurações por Geral (depois Backups, Addons, Este
  PC, Cloudsync); cada um abre nessa primeira página.
- Visual novo da janela com TEMAS DE CORES (Configurações > Geral > Tema, ou
  `archivum config theme <nome>`): **Escuro** (padrão, moderno e liso,
  grafite com âmbar), **Claro**, **Clássico** (janelas do World of Warcraft:
  bordas de bronze, títulos dourados, botões vermelhos), **Retail**
  (azul-marinho, azul Blizzard, títulos dourados) e **Forever** (violeta
  profundo com turquesa). Só as cores mudam; o tema vai para a conta do
  Cloudsync junto com as outras configurações compartilhadas. No canto
  superior esquerdo fica o novo emblema do archivum (um grimório com o "A",
  numa moldura dourada) com o nome "Archivum" embaixo (só o logo quando o
  menu lateral está recolhido); a versão foi para baixo do nome. Os títulos
  usam a fonte Cinzel (SIL Open Font License, embutida).
- O ícone da bandeja, o da janela/barra de tarefas e o do menu de
  aplicativos (instalador) agora são o novo emblema (a página de
  configurações do Cloudsync mostra o emblema do Cloudsync), e cada aba
  lateral tem um ícone do que ela faz (controle para jogos, engrenagem para
  configurações gerais, nuvem para o Cloudsync, caixa para backups, peça de
  quebra-cabeça para addons, ...).
- O `install.sh` busca as versões no servidor público de atualizações do
  archivum (`https://sync.archivum.occuria.com.br/updates/v1/archivum`, o
  novo serviço selfupdate) sem token: o SHA-256 de cada arquivo informado
  pelo servidor é conferido e arquivos de qualquer outro host são recusados.
  Se o servidor não responde, usa o GitLab (com token);
  `ARCHIVUM_UPDATES_URL` escolhe outro servidor (vazio = desligado). Os
  releases agora também trazem `archivum-install.sh` e `archivum-logo.svg`,
  então as atualizações renovam o instalador e o ícone do menu pelo mesmo
  servidor.
- As configurações na conta Cloudsync seguem uma regra: tudo é
  compartilhado, menos onde ficam os jogos de cada PC. A pasta de cópia
  (uma por sistema operacional, usada só se funcionar no PC que recebe) e
  o modo do menu lateral agora também são compartilhados, como idioma,
  quantidades a manter e intervalo da sincronização; os jogos cadastrados
  (caminho do exe, comando do launcher) ficam por PC e só são assumidos
  com `settings pull --as`.
- A pasta principal de backups agora é FIXA (a pasta de dados do próprio
  archivum, `~/.local/share/archivum/backups` /
  `%LOCALAPPDATA%\archivum\backups`); o Cloudsync trabalha nela. O `config
  backup-dir` saiu; a nova **pasta de cópia** opcional (`archivum config
  copy-dir <caminho|off>`, Configurações > Backups) recebe uma cópia, em
  sentido único, de cada backup novo, para Google Drive, Syncthing e apps
  parecidos ou como cópia de segurança adicional. `archivum copies
  [push|import]` compara, completa ou importa dela (a importação confere
  cada arquivo e nunca restaura). Uma configuração antiga com pasta de
  backups própria é migrada na primeira execução: os backups dela são
  copiados para a pasta principal e ela vira a pasta de cópia (uma pasta
  que não existe mais é apenas esquecida). As configurações no Cloudsync
  levam a pasta de cópia.
- `archivum backup` é recusado com o jogo aberto (antes avisava e fazia o
  backup mesmo assim): nada de backup enquanto você joga.
- O trabalho passa para a branch `dev`, com um pipeline rápido
  (verificações, testes, builds Wails); os builds Fyne com cgo, que são
  lentos, rodam só na `main`, em MRs para a `main` e em tags. Um push novo
  cancela o pipeline anterior. Releases v0.1.0-v0.5.2 removidas (as tags
  ficam); a próxima release sai da `main` depois do merge.
- Script de instalação para Linux `install.sh` (por usuário, sem root):
  instala a última versão (SHA-256 conferido), `--build` a partir de um
  clone ou `--local`; entrada no menu + ícone; verificação diária de versões
  (timer de usuário do systemd) que avisa uma vez a cada versão nova, ou a
  instala com `auto-update on`; `update`, `status`, `uninstall [--purge]`
  (pergunta antes de apagar configurações/backups). CI: job `shellcheck` e
  `install-test` (versão falsa via file://).
- Novos `./build.sh` (`--windows`, `--fyne`) e `./run.sh` para compilar e
  rodar a partir de um clone; os jobs Wails do CI usam o mesmo script.
- O job de lint do CI baixa os módulos Go antes, com novas tentativas
  (timeouts do proxy o faziam falhar como se fosse um achado do lint).

### Corrigido
- O ícone da bandeja aparecia como "Wails" no Linux (título do item e
  primeira linha da dica): agora se chama "archivum", com "Addons e
  configurações do WoW" embaixo (traduzido; no Windows a dica traz os dois).
- Janela Wails sem barramento de sessão D-Bus (ex.: uma sessão X simples):
  o serviço de notificações não iniciava e o app fechava na hora; agora
  ela abre como janela comum, sem notificações.
- App da bandeja do Wails: o timer só começa depois que o app iniciou; um
  erro de sincronização na primeira checagem derrubava o app dentro do
  notificador do Wails (conexão D-Bus nula). Falhas de notificação agora
  vão para o stderr.

## [0.5.2] - 2026-11-30

### Adicionado
- Aba **Addons** na página de um jogo: escolha um backup e veja quais addons
  dele estão faltando (com link para a CurseForge), precisam de atualização,
  já estão instalados ou estão instalados mas fora do backup. Addons de
  várias pastas aparecem uma vez só. Para quando você reinstala o jogo.
- `archivum addons --compare <latest|N|arquivo>`: a mesma comparação pelo
  terminal.

### Alterado
- O botão de idioma mostra só a bandeira, e é a bandeira do idioma para o
  qual o clique muda (antes mostrava o idioma atual, com o nome).

## [0.5.1] - 2026-11-30

Primeira versão publicada da janela do programa: o pipeline da tag `v0.5.0`
falhou no CI (o lint estourou o tempo carregando os pacotes cgo), então a
0.5.0 nunca recebeu binários. Nenhuma mudança no programa desde a 0.5.0.

### Alterado
- O CI compila os binários de Linux e Windows em dois jobs paralelos; o job
  de release gera o `SHA256SUMS`.
- Job de lint do CI: cache próprio (incluindo o cache do golangci-lint) e
  tempo limite maior.

## [0.5.0] - 2026-11-30

Uma janela de programa: rode `archivum` e clique.

### Adicionado
- Janela do programa (Fyne), aberta por `archivum` sem argumentos ou
  `archivum gui`: a lista de jogos; uma página por jogo com **Fazer backup
  agora** (com nota), os backups com **Restaurar** (mostra o plano antes,
  com a opção "manter o Config.wtf deste PC" = `--no-conf`) e apagar, e a
  saída do `archivum status`; **Configurações** para procurar, adicionar e
  esquecer jogos e definir a pasta de backups e a retenção. Cada botão roda
  o mesmo comando da CLI e mostra a saída. Backup e restauração são
  recusados com o jogo aberto; operações demoradas rodam em segundo plano
  atrás de um diálogo de progresso. Veja [gui.md](gui.md).
- A janela está em inglês e português do Brasil: o botão com a bandeira no
  canto troca na hora e a escolha fica salva; por padrão segue o idioma do
  sistema. `archivum config language en|pt-BR|auto`.
- `scripts/dev.Dockerfile`, `scripts/dev.sh` e `scripts/gui-smoke.sh`:
  imagem de build/testes com todos os headers C, e um teste da janela de
  verdade no Xvfb com screenshots.

### Alterado
- O archivum agora precisa de cgo para compilar (Fyne): um compilador C e
  os headers de OpenGL/X11/Wayland. O binário de Linux usa a libc e as
  bibliotecas OpenGL/X11 do sistema.
- O binário de Windows é um programa gráfico (`-H windowsgui`); comandos
  digitados num terminal continuam imprimindo lá.
- As releases trazem só `linux-amd64` e `windows-amd64`.

### Obsoleto
- `archivum ui` (a página no navegador): a janela a substitui; será
  removida numa versão futura.

### Removido
- O binário `linux-arm64` das releases.

## [0.4.0] - 2026-11-29

Sincronização entre máquinas, primeiro backend: uma pasta sincronizada.

### Adicionado
- `archivum sync`: compara este PC e o remoto com a última sincronização e
  envia (só este PC mudou), baixa e restaura com `--no-conf` depois de
  mostrar o plano (só o remoto mudou), ou para e mostra os dois lados (os
  dois mudaram; escolha com `--keep local|remote`). Mudanças só gráficas no
  `Config.wtf` não contam. Nunca restaura sem confirmação (ou `--yes`).
- `archivum remote [show | set folder <caminho> | off]`, `archivum push` e
  `archivum pull`: use como remoto uma pasta mantida pelo Syncthing, por um
  app de nuvem ou por um compartilhamento de NAS, envie backups manuais para
  ela e baixe os backups das outras máquinas. Cada backup ganha um registro
  de checksum; um backup ainda sincronizando, danificado ou adulterado nunca
  é oferecido nem mantido. O pull nunca restaura. Veja [sync.md](sync.md).
- `status`, `list` e `backup` avisam quando o remoto tem um backup mais
  novo. O `remote show` mostra o backup com que este PC sincronizou por
  último (guardado em `state.json`, ao lado da configuração).

## [0.3.0] - 2026-11-29

### Adicionado
- `archivum ui`: uma interface web local simples. Encontre e registre o
  jogo (**Detect** procura nas pastas de sempre do Windows, macOS, Wine,
  Lutris, Bottles, Steam/Proton e `/srv/games`, ou numa pasta que você
  digitar), defina a pasta de backups e a retenção, veja o status de cada
  jogo, faça backup com uma nota, veja o plano de uma restauração (o mesmo
  texto do `--dry-run`) e execute, com ou sem `--no-conf`, e apague backups.
  Backup e restauração ficam bloqueados com o jogo aberto. Ela só escuta em
  127.0.0.1, exige o link da execução, confere Host, CSRF e mesma origem em
  todo formulário, e não tem JavaScript. Veja `docs/ui.md` (removido depois da 0.6.0-beta).

### Corrigido
- Uma pasta de versão cujo produto não está no `.build.info` (por exemplo
  um `_retail_` que sobrou ao lado do `_forever_` quando o `.build.info` só
  lista `wowf`) não é mais reconhecida como a outra versão; a versão vem do
  nome da pasta.

## [0.2.0] - 2026-11-27

Mudanças vindas dos primeiros dias de uso real.

### Alterado
- Os arquivos de backup levam só a versão do jogo e o horário:
  `forever_2026-11-27_173012Z.tar.gz` (os backups de segurança mantêm o
  sufixo `_auto-prerestore`). A conta, os personagens e a BattleTag ficam
  dentro do backup. Backups com os nomes da 0.1.x continuam funcionando.
- `archivum restore --no-conf` substitui o `--keep-config` (que continua
  funcionando) e mantém mais da configuração do jogo do próprio PC: o
  `Config.wtf` e suas cópias, mais os arquivos de controle
  (`GamePadConfig_*.json`, `gamecontrollerdb.txt`). As configurações da conta
  e dos personagens continuam sendo restauradas.

### Adicionado
- Verificação de addons: antes de uma restauração (também com `--dry-run`) e
  no `archivum status`, o archivum compara os addons que o backup espera com
  a `Interface/AddOns` e lista os que faltam, os mais antigos do que no
  backup (precisam de atualização) e os de versão que não dá para comparar.
  Addons com várias pastas aparecem uma vez só.


## [0.1.1] - 2026-11-27

Reforço de segurança do backup e da restauração antes da chegada da
sincronização. A partir de agora, backups podem vir de outra máquina ou de
um servidor, então o archivum trata todo arquivo de backup como não
confiável.

### Segurança
- Só os tipos de arquivo de configuração do WoW entram no backup e na
  restauração: `.lua`, `.bak`, `.old`, `.txt`, `.wtf`, `.md5`, `.json`.
  Qualquer outra coisa dentro de um backup (scripts, executáveis) nunca é
  gravada, e a restauração lista o que pulou.
- Limites de tamanho em todo backup lido (512 MB por arquivo, 4 GB no
  total, 200.000 entradas), para que um arquivo corrompido ou malicioso não
  consiga lotar o disco.
- O backup inteiro é validado antes de o primeiro arquivo ser gravado. Uma
  entrada ruim em qualquer ponto interrompe a restauração com a WTF intacta.
- As permissões guardadas no backup são ignoradas. Arquivos são sempre
  gravados como `0644` e pastas como `0755`, então uma restauração não
  consegue criar arquivos executáveis ou setuid.
- Caminhos com `:` (fluxos alternativos do Windows) ou caracteres de
  controle são recusados, além de `..`, caminhos absolutos e letras de
  unidade.

### Corrigido
- Uma restauração completa ou de um personagem não apaga mais arquivos que o
  archivum não gerencia (suas anotações, arquivos de outras ferramentas) nem
  links simbólicos que você criou dentro da WTF. Eles ficam onde estão.
- Uma pasta `WTF` que é um link simbólico (compartilhada entre instalações)
  agora entra no backup através do link. Antes, o backup saía vazio. A
  restauração substitui a pasta real e mantém o link.

### Alterado
- `archivum backup` e `archivum show` listam os arquivos que ficaram de fora
  por não serem arquivos de configuração do WoW.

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

[Unreleased]: https://github.com/ItemRaro/archivum/compare/v0.12.0-beta...main
[0.12.0-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.12.0-beta
[0.11.0-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.11.0-beta
[0.10.1-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.10.1-beta
[0.10.0-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.10.0-beta
[0.9.0-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.9.0-beta
[0.8.1-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.8.1-beta
[0.8.0-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.8.0-beta
[0.7.0-beta]: https://github.com/ItemRaro/archivum/releases/tag/v0.7.0-beta
