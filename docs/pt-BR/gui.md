# Janela do programa

> 🇺🇸 [English version](../gui.md)

Rode `archivum` sem argumentos (ou dê dois cliques nele, ou use a entrada
de menu que o instalador cria) e uma janela abre. Ela faz tudo o que você
precisa no dia a dia: cadastrar o jogo, fazer backup, restaurar, comparar e
instalar addons, sincronizar com o Cloudsync. Cada botão roda o mesmo
código do [comando](cli.md) correspondente e mostra as mesmas mensagens
no painel **Saída**, embaixo, então os dois nunca discordam.

```sh
archivum          # abre a janela
archivum gui      # a mesma coisa
archivum --tray   # inicia escondido na bandeja do sistema
archivum status   # qualquer comando continua funcionando no terminal
```

No Windows o binário da release é um programa gráfico: dois cliques nele
não abrem console. Comandos digitados no `cmd` ou no PowerShell continuam
imprimindo lá; o prompt pode voltar antes da saída, então tecle Enter uma
vez se parecer travado. No Linux a janela precisa de GTK 3 e WebKitGTK 4.1
(veja a [instalação](installation.md)).

![janela do archivum: Jogos](../img/gui-games-pt-BR.png)

## Organização

- **Abas de cima**: **Jogos**, **Addons**, **Configurações**.
- **Menu lateral** à esquerda: as páginas da aba atual, cada uma com um
  ícone. O botão **«** no pé do menu o recolhe só para os ícones (a dica ao
  passar o mouse continua mostrando o nome); **»** abre de novo. A escolha
  fica salva.
- **Marcas vermelhas** apontam o que precisa de você: um ponto na aba
  **Addons** quando os addons instalados diferem do backup mais novo ou há
  instalações esperando na fila, e um número nos ícones de
  **Divergências** e **Fila**.
- **Bandeira** no canto superior direito: o idioma PARA O QUAL o clique
  muda (a bandeira dos EUA com a janela em português, a do Brasil com a
  janela em inglês). Muda na hora, sem reiniciar, e fica salvo. Enquanto
  você não escolher, o archivum segue o idioma do sistema (qualquer locale
  em português dá pt-BR, todo o resto inglês). Pelo terminal:
  `archivum config language pt-BR` (ou `en`, `auto`).
- Painel **Saída** embaixo: o que cada ação imprimiu. A janela é
  traduzida; a saída dos comandos nesse painel ainda é em inglês.

## Jogos

**Meus jogos** lista os jogos cadastrados como cartões: o ícone do jogo
(tirado do próprio `Wow.exe`), nome, flavor, build, número de backups,
último backup manual e se o jogo está aberto. **Detalhes** abre o cartão:

- **Fazer backup agora**, com uma nota opcional (`archivum backup --note`).
- **Abrir Battle.net**: roda o comando do launcher mostrado logo abaixo. No
  Linux o archivum acha a entrada do Lutris cujo prefixo do Wine contém o
  jogo (`lutris lutris:rungame/<slug>`); no Windows usa o `Battle.net.exe`.
  Ele abre o Battle.net, onde você clica em Jogar. Edite o comando se o seu
  for outro; deixe vazio para detectar de novo (`archivum launcher`).
- **Restaurar configurações de um amigo...**: escolha um arquivo de backup
  que um amigo mandou; por padrão só as configurações de addons da conta
  dele são aplicadas, o Config.wtf e as configurações de personagens só se
  você marcar
  ([restore-friend](cli.md#archivum-restore-friend-arquivo)).
- **Backups**, do mais novo para o mais antigo: data, tipo (manual ou
  `auto:...`), build, tamanho, nota e o PC de onde veio, com o filtro
  **Mostrar backups de**. Cada linha tem **Restaurar**, **Restaurar addons...**,
  **Exportar...** (salvar uma cópia em outro lugar, por
  exemplo para um amigo) e **Apagar**.

**Restaurar** mostra primeiro o plano, o mesmo texto de `archivum restore
--dry-run`. Marque **Manter os gráficos e o som deste PC** para manter o
Config.wtf desta máquina (gráficos, som, modo de teclas; `--no-conf`); o plano é
recalculado. **Restaurar agora** executa; como sempre, o archivum faz antes
um backup de segurança, então `archivum restore undo` (ou restaurar o
backup `auto:undo`) volta atrás. Os backups são escolhidos pelo nome do
arquivo na lista do próprio jogo, nunca por um caminho.

**Restaurar addons...** traz de volta só as configurações de
alguns addons: o archivum lê o backup e lista os addons cujas
configurações estão nele (um addon de várias pastas é uma linha só; addons
que não estavam instalados na época e a interface da Blizzard aparecem à
parte). Marque os que quiser (**Marcar todos** / **Desmarcar todos**),
deixe **Manter os gráficos e o som deste PC** marcado ou desmarque para
trazer também o Config.wtf do backup, e clique em **Continuar**: o plano e
o **Restaurar agora** seguem como sempre, com o backup de segurança
(`archivum restore --addon ... [--conf]`).

**Adicionar** cadastra um jogo: digite ou use **Escolher arquivo...** até o
`Wow.exe` do jogo e clique em **Adicionar** (`archivum add`). **Procurar**
busca na pasta digitada, nos lugares comuns do Wine, Lutris, Bottles, Steam
e Windows e nas pastas dos jogos que você já tem, e lista o que achou, cada
um com seu botão **Adicionar**. Os jogos cadastrados também aparecem lá,
cada um com **Esquecer** (só o cadastro sai; o jogo e os backups ficam).

## Addons

Com mais de um jogo, escolha o jogo no topo.

- **Gerenciar**: os addons instalados, um cartão por addon (addons de
  várias pastas, como DBM, EllesmereUI ou Polestar, aparecem uma vez só:
  pastas com o mesmo id do CurseForge, pastas cujo `.toc` indica uma pasta
  principal em `## Group` (como a própria lista de addons do jogo), ou com
  o nome de uma pasta principal do mesmo autor). O
  cartão mostra o ícone do próprio addon (o ícone `.tga`, `.png` ou `.jpg`
  dele; um genérico quando não tem ou é `.blp`/ícone do jogo), título, versão e descrição; aberto, mostra o autor, como
  e quando o archivum instalou, o jogo para o qual foi instalado, a data do
  arquivo no CurseForge e as versões do jogo para as quais foi feito, as
  pastas, um botão para a página dele no CurseForge, e **Desinstalar**: as pastas vão
  para `Interface/archivum-trash` (desfazer
  = movê-las de volta); as configurações salvas do addon no WTF ficam.
  **Procurar atualizações** pergunta ao CurseForge qual é a versão mais
  nova feita para a versão deste jogo. Cada cartão mostra então três
  versões: a **instalada** (lida sempre da pasta do addon em `AddOns`), a
  do seu **backup mais recente** e a mais nova no **CurseForge** (a
  etiqueta **Atualizar** no cartão e um número vermelho em **Gerenciar**).
  **Atualizar** põe o arquivo mais novo na fila; **Igualar ao backup** volta
  para a versão do backup (quando o archivum acha esse arquivo no
  CurseForge). **Atualizar todos (N)** e **Igualar ao backup (N)**, no topo,
  fazem isso com todos de uma vez, depois de uma confirmação que lista
  cada um. As janelas de Atualizar têm **Não comparar com o backup
  anterior após atualizar**: uma atualização costuma adicionar, renomear ou
  remover pastas, e o addon ficaria diferente do backup feito antes dela;
  com a caixa marcada o addon atualizado conta como igual aos backups mais
  antigos (eles não mudam, e o próximo backup já lista as pastas novas). A
  caixa lembra a última escolha
  ([`--no-compare`](cli.md#archivum-addons-update--g-jogo-nomepasta----all---yes---refresh---queue---no-compare)). O archivum sabe o projeto do CurseForge de um addon quando ele
  mesmo o instalou por link ou pelo `.toc` do addon; quando não consegue
  ligar um addon a uma página do CurseForge, o cartão avisa e oferece
  **Vincular ao CurseForge...**, e uma caixa no topo lista esses addons
  com **Vincular agora...**, que pergunta um por um (cole o "Project ID"
  que aparece na página do addon no CurseForge, deixe vazio para pular;
  **Procurar no CurseForge** abre a busca). As respostas ficam guardadas
  por 6 horas. O mesmo que `archivum addons outdated` / `update` /
  `match-backup` / `link`.
- **Divergências**: compara os addons de um backup (o mais novo vem
  escolhido) com os instalados: **Faltando**, **Para atualizar**,
  **Instalados** e **Fora deste backup** (estes podem ser desinstalados
  ali). Abra o cartão de um addon faltando para ir à página dele no
  CurseForge (ou a uma busca pelo nome) e **Instalar a versão do backup**;
  um cartão em **Para atualizar** oferece **Igualar ao backup**. Use depois de
  reinstalar o jogo para ver o que instalar antes de restaurar. O mesmo que
  `archivum addons --compare`.
- **Instalar**: escolha o `.zip` do addon ou cole um link de download do
  CurseForge
  (`https://www.curseforge.com/api/v1/mods/<id>/files/<id>/download`).
  **Conferir e instalar...** confere o zip antes (nenhum caminho fora de
  AddOns, nenhum link, limites de tamanho, toda pasta com seu `.toc`) e
  mostra o que vai instalar ou substituir antes de gravar qualquer coisa.
  Um addon feito para outra versão do jogo (segundo o CurseForge ou o
  próprio `.toc`) abre uma caixa com o motivo; **Instalar mesmo assim**
  segue em frente.
- **Fila**: toda mudança de addon (instalar, atualizar, igualar ao
  backup, desinstalar) passa por aqui primeiro, com o jogo aberto ou não.
  Com o jogo fechado ela roda na hora e esta página acompanha ao vivo: o
  que espera, o que está **em andamento**, o **registro da última
  execução** passo a passo (download, conferência do zip, versões antes e
  depois, para onde foram as pastas substituídas, tempo gasto) e os itens
  **concluídos recentemente**. Com o jogo aberto os itens esperam; assim
  que o jogo fecha o archivum faz o backup de saída (seu caminho de volta)
  e roda a fila. **Tirar da fila** remove um item; **Executar agora** só
  funciona com o jogo fechado.

![janela do archivum: divergências de addons](../img/gui-addons-pt-BR.png)

## Configurações

![janela do archivum: Configurações > Geral](../img/gui-settings-pt-BR.png)

- **Geral**: aviso do idioma, **Tema** (Escuro é o padrão; Claro, Clássico,
  Retail e Forever só mudam as cores), **Iniciar com o sistema** (desligado
  por padrão; inicia escondido na bandeja), **Sincronização automática**
  (pausar, intervalo, última sincronização automática e o erro dela,
  **Sincronizar agora**), **Notificações** e **Atualizações do archivum**
  (procurar uma versão nova e atualizar o programa depois de confirmar).
  **Notificações**: se a conferência diária avisa sobre uma versão nova do
  archivum e sobre atualizações de addons (as duas ligadas por padrão), e
  como os avisos aparecem: o aviso próprio do archivum (padrão) ou **Usar
  as notificações do sistema**; **Mostrar um aviso de exemplo** mostra um.
- **Backups**: a pasta de backups (fixa, do próprio archivum; o Cloudsync
  trabalha nela), a **Pasta de cópia** opcional para Google Drive,
  Syncthing e afins (o archivum só copia os backups novos para ela;
  **Importar backups dela** traz backups de lá), quantos backups manuais e
  automáticos manter por jogo, **Guardar por (dias)** (opcional: aí essas
  quantidades viram o mínimo guardado, veja [Retenção](backups.md#retenção))
  e o uso de disco dos backups, do WTF e de AddOns.
- **Addons**: **Abrir os links do CurseForge no archivum**: o botão
  Instalar do site do CurseForge passa a abrir o archivum em vez do app do
  CurseForge; o addon é baixado e mostrado para confirmar
  ([curseforge-links](cli.md#archivum-curseforge-links-status--on--off)).
  **Lixeira de addons**: depois de quantos dias as pastas de
  `Interface/archivum-trash` são apagadas (0 = nunca).
- **Este PC**: o nome, o comentário e o id com que esta instalação aparece
  na sincronização. Com o Cloudsync: os PCs da conta (visto por último,
  backups, **Esquecer**), **Salvar configurações na conta**, **Aplicar
  configurações da conta** e, depois de reinstalar, **Este PC é este** para
  assumir a identidade de um PC antigo
  ([device](cli.md#archivum-device-show----json--set---name-n---comment-c--forget-id)).
- **Cloudsync**: endereço do servidor, **Já tenho conta** / **Criar conta**
  (usuário, senha, código de convite quando o servidor pedir). Ao criar a
  conta, a chave de recuperação aparece uma única vez: anote. Depois:
  espaço usado, PCs conectados (**Desconectar** em cada um) e **Sair** para
  este PC. Entrar na conta faz do Cloudsync o destino da sincronização.
  Veja [sincronização](sync.md).

## Bandeja do sistema

Quando o ambiente tem bandeja (KDE e a maioria dos outros; o GNOME precisa
da extensão AppIndicator), fechar a janela deixa o archivum rodando lá. O
menu da bandeja tem **Mostrar o archivum**, **Procurar atualizações**
(backups novos no Cloudsync, versão nova do archivum e atualizações de
addons), **Pausar
sincronização** e **Sair**. Um segundo `archivum` aberto enquanto um já roda
só mostra a janela existente.

Enquanto roda na bandeja, o archivum:

- sincroniza com o Cloudsync a cada intervalo: envia os backups novos e
  baixa os feitos nos seus outros PCs, sem nunca restaurar nada sozinho
  (você recebe uma notificação);
- quando o jogo fecha: percebe na hora (espera o processo do jogo, sem
  ficar conferindo enquanto você joga), faz um backup automático, roda a
  fila de addons e então sincroniza;
- procura uma versão nova do archivum e atualizações de addons uma vez
  por dia e avisa uma vez por versão (nunca instala sozinho; cada
  conferência pode ser desligada em Configurações > Geral > Notificações).

Os avisos são do próprio archivum por padrão: uma janelinha no canto
inferior direito da tela, com o tema da janela (emblema, título, texto,
**Abrir** e **Fechar**). **Abrir** mostra o archivum na página do aviso
(Addons > Gerenciar para atualizações de addons, Configurações > Geral para
uma versão nova...). Ele fecha sozinho depois de 12 segundos; com o
ponteiro em cima, ele fica. Roda como um segundo processo curto do
archivum. Numa área de trabalho Wayland ele aparece pelo XWayland (o
Wayland não deixa uma janela se posicionar nem ficar por cima); sem
XWayland, ou quando ele não consegue aparecer, a notificação do sistema é
usada. **Usar as notificações do sistema**, em Configurações > Geral,
escolhe essas de vez.

## Com o jogo aberto

O jogo vem primeiro: o timer para e nada grava no WTF nem em AddOns.
Backup, restauração, instalar/desinstalar addons e configurações que gravam
no jogo são recusados, com o motivo; mudanças de addon vão para a fila e
esperam o jogo fechar. A sincronização manual continua funcionando.
