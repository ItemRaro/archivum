# Janela do programa

> 🇺🇸 [English version](../gui.md)

Rode `archivum` sem argumentos (ou dê dois cliques nele) e uma janela abre.
Ela faz tudo o que você precisa no dia a dia: cadastrar o jogo, fazer
backup, ver seus backups, restaurar um, apagar os antigos. Cada botão roda
o mesmo código do [comando](usage.md) correspondente e mostra as mesmas
mensagens no painel **Saída**, embaixo, então os dois nunca discordam.

```sh
archivum          # abre a janela
archivum gui      # a mesma coisa
archivum status   # qualquer comando continua funcionando no terminal
```

No Windows o binário da release é um programa gráfico: dois cliques nele
não abrem console. Comandos digitados no `cmd` ou no PowerShell continuam
imprimindo lá; o prompt pode voltar antes da saída, então tecle Enter uma
vez se parecer travado.

## Idioma

O botão de bandeira no canto superior direito mostra o idioma PARA O QUAL
o clique muda: a bandeira dos EUA com a janela em português, a do Brasil
com a janela em inglês. A janela
muda na hora, sem reiniciar, e a escolha fica salva no `archivum.json`.
Enquanto você não escolher, o archivum segue o idioma do sistema (qualquer
locale em português dá pt-BR, todo o resto inglês). Pelo terminal:

```sh
archivum config language pt-BR   # ou: en, auto
```

A janela é traduzida; a saída dos comandos (o painel **Saída** e o quadro
**Status**) ainda está em inglês por enquanto.

## Jogos

A primeira página lista os jogos cadastrados: nome, flavor, build, quantos
backups existem, o último backup manual e se o jogo está aberto. **Abrir**
vai para a página do jogo. Sem nenhum jogo cadastrado, a página manda você
para **Configurações**.

## A página de um jogo

- **Fazer backup agora**, com uma nota opcional. Igual a
  `archivum backup --note`.
- **Backups**, do mais novo para o mais antigo: data, tipo (manual ou
  `auto:...`), build, tamanho e nota. Cada um tem **Restaurar** e um botão
  vermelho de apagar.
- **Status** à direita: a saída do `archivum status` (caminhos, último
  backup, se a WTF mudou desde então, addons faltando ou desatualizados).
- **Atualizar** recarrega a página.

A página tem duas abas: **Backups** (a lista acima) e **Addons**.

### Aba Addons

Escolha um backup (o mais novo já vem selecionado) e a aba compara os addons
que ele tinha com a pasta `Interface/AddOns` desta instalação:

- **Faltando**: estão no backup, não estão instalados. Cada um tem um link
  para a página na CurseForge (ou uma busca na CurseForge quando o `.toc` do
  addon não tem o ID do projeto).
- **Para atualizar**: versão instalada / versão do backup, quando a
  instalada é mais antiga ou não dá para comparar.
- **Instalados**: já estão lá, na mesma versão ou mais nova.
- **Instalados, fora deste backup**.

Addons de várias pastas (DBM, ElvUI...) aparecem uma vez só, com o número de
pastas. Use depois de reinstalar o jogo para ver o que instalar antes de
restaurar. Igual a `archivum addons --compare`.

**Restaurar** primeiro mostra o plano, o mesmo texto do `archivum restore
--dry-run`, num diálogo. Marque **Manter o Config.wtf deste PC** para
manter os gráficos, o som e o modo de teclas desta máquina (`--no-conf`);
o plano é recalculado. **Restaurar agora** executa; como sempre, o archivum
faz um backup de segurança antes, então `archivum restore undo` (ou
restaurar o backup `auto:undo`) desfaz.

O botão de apagar pergunta antes de remover o arquivo do backup. O backup é
escolhido pelo nome do arquivo na própria lista de backups do jogo, nunca
por um caminho.

## Configurações

- **Jogos cadastrados**, cada um com **Esquecer** (`archivum forget`: só o
  cadastro sai; o jogo e os backups ficam).
- **Adicionar um jogo**: digite ou use **Escolher arquivo...** até o
  `Wow.exe` do jogo e clique em **Adicionar** (`archivum add`).
  **Procurar** busca na pasta digitada (ou na pasta do exe), nos lugares de
  sempre do Wine, Lutris, Bottles, Steam e Windows, e nas pastas dos jogos
  que você já tem, e lista o que achou, cada um com um botão **Adicionar**.
- **Backups**: a pasta dos backups e quantos backups manuais e automáticos
  manter por jogo. **Salvar** roda `archivum config` para cada valor
  alterado.

## Com o jogo aberto

Backup e restauração são recusados com o jogo aberto, com o motivo num
diálogo: o WoW grava suas configurações ao sair, então um backup perderia
as mais recentes e uma restauração seria sobrescrita.

## Operações demoradas

Backups e restaurações rodam em segundo plano atrás de um pequeno diálogo
de progresso, para a janela continuar respondendo. Só uma roda por vez.

## A interface web

O `archivum ui`, a página no navegador da 0.3.0, ainda funciona mas está
obsoleto: a janela o substitui, e ele será removido numa versão futura.
Veja [ui.md](ui.md).
