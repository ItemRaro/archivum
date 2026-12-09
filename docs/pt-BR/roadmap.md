# Roadmap

> 🇺🇸 [English version](../roadmap.md)

A ordem segue o que mais importa: primeiro uma configuração que não se perde,
depois a mesma configuração em todos os PCs, e por fim o gerenciamento de
addons.

## ✅ Fase 1: backup e restauração locais (0.1.0)

Detecção do jogo pelo exe, snapshots `.tar.gz`, restauração de tudo, de um
personagem ou de um addon, backups de segurança com `undo`, verificação de
jogo aberto, lista de addons dentro da WTF, retenção.

## Fase 2: sincronização entre máquinas

Objetivo: jogar no desktop, pegar o notebook e encontrar as mesmas
configurações de addons lá, sem copiar arquivos na mão. Detalhes em
[sync.md](sync.md).

**Pronto:**

- **Pasta sincronizada** (0.4.0): qualquer pasta mantida em sincronia por
  outra ferramenta (Syncthing, os apps de desktop do Google Drive, Dropbox
  ou OneDrive, uma pasta de rede, uma montagem do rclone). `remote`,
  `push`, `pull`, `sync`.
- **archivum-cloudsync** (0.6.0-beta), nosso próprio servidor de
  sincronização, num projeto separado que qualquer pessoa pode hospedar:
  conta e senha, uma sessão revogável por PC, criptografia de ponta a
  ponta (o servidor só guarda dados cifrados). Entrar na conta pela janela
  ou pela CLI já a torna o destino da sincronização.
- **Sincronização automática no app da bandeja**: a cada intervalo envia
  os backups novos e baixa os dos outros PCs. Nunca restaura sozinha e não
  faz nada com o jogo aberto; quando o jogo fecha, faz o backup, instala os
  addons da fila e depois sincroniza.
- **As mesmas configurações em todo PC**: as configurações do próprio
  archivum também vão para a conta do Cloudsync (as compartilhadas e as
  pastas dos jogos de cada PC).
- **Identidade do PC**: todo backup registra o PC que o fez;
  Configurações > Este PC lista os PCs da conta.
- O `archivum sync` só restaura depois de mostrar o plano e perguntar,
  mantém o `Config.wtf` (gráficos) deste PC e para quando os dois lados
  mudaram.

**Ainda planejado:**

- `archivum launch` (abrir o jogo pelo archivum: oferecer um backup mais
  novo antes, fazer backup e sincronizar depois) e `archivum watch`.
- Sincronizar o `Config.wtf` como opção.
- Mais destinos: WebDAV, armazenamento compatível com S3, um repasse para o
  rclone e, depois, login com Dropbox, OneDrive e Google Drive.

## Fase 3: addons via CurseForge

**Pronto:**

- Instalar um addon de um `.zip` ou de um link de download da CurseForge,
  também pelo botão **Install** do site da CurseForge (links `curseforge://`
  abrem no archivum). Todo zip é conferido antes de gravar qualquer coisa;
  pastas substituídas vão para uma lixeira do archivum (esvaziada só se
  você definir uma retenção em dias para ela).
- Uma fila de instalação enquanto o jogo está aberto, instalada quando ele
  fecha (depois do backup automático).
- Consulta de atualizações sem chave de API (versão estável mais nova
  para a versão do jogo, pelo registro de instalação do archivum, pelo id
  do projeto no `.toc` ou por um vínculo seu), atualizar com um clique ou
  um comando, avisos na bandeja.
- Desinstalar (para a lixeira) e a comparação com um backup: addons
  faltando, desatualizados e a mais, agrupados por addon (inclusive addons
  de várias pastas sem id da CurseForge).

**Ainda planejado** (precisa de uma chave de API em console.curseforge.com):

- `archivum search`, e imagens/resumos dos addons, usando a API da CurseForge.
- `archivum adopt`: reconhecer os addons que você já tem, pelo
  `## X-Curse-Project-ID` do `.toc` e depois pela comparação de
  fingerprints da CurseForge.
- Depois de uma restauração ou sincronização, instalar os addons que a
  configuração espera (`install --missing`).
- Um arquivo de controle com as pastas que cada projeto da CurseForge
  instalou.
- Limitação: alguns autores bloqueiam downloads por ferramentas de terceiros.
  O archivum vai avisar e pular esse addon, em vez de contornar o bloqueio.

## Depois

- Uma pequena interface de terminal (TUI).
- Backups `--full` opcionais incluindo `Interface/AddOns`, para addons que
  não estão na CurseForge.
