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
configurações de addons lá, sem copiar arquivos na mão. A configuração deve
ser tão fácil quanto entrar no Google Drive, porque o archivum vai ser
público.

Plano (detalhes em [sync.md](sync.md)). **Saiu na 0.4.0:** o backend de
pasta sincronizada com `remote`, `push`, `pull` e `sync`.

- **Destinos de armazenamento atrás de uma única interface** (listar, enviar,
  baixar, apagar), mais um manifesto remoto com checksums, para que um
  arquivo sincronizado pela metade nunca seja oferecido. Você escolhe o
  destino; para o archivum tanto faz. Ordem:
  1. **Pasta sincronizada.** Qualquer pasta mantida em sincronia por outra
     ferramenta (Syncthing, os apps de desktop do Google Drive, Dropbox ou
     OneDrive, um compartilhamento de NAS, uma montagem do rclone).
  2. **archivum-cloudsync**, nosso próprio servidor de sincronização, num
     projeto separado que qualquer pessoa pode hospedar. Conta e senha, um
     token revogável por dispositivo, criptografia de ponta a ponta (o
     servidor só guarda dados cifrados). Acessível pela internet ou só por
     um túnel privado (WireGuard, Tailscale, Twingate, Pangolin).
  3. Depois: WebDAV, armazenamento compatível com S3, um repasse opcional
     para o rclone e, por fim, login com Dropbox, OneDrive e Google Drive.
- **Backups novos são avisados, nunca aplicados sozinhos.** Todo comando
  avisa quando há um backup mais novo de outra máquina. O `archivum launch`
  (abrir o jogo por ele) oferece aplicá-lo antes de o jogo abrir e, quando o
  jogo fecha, faz o backup e envia. Um `archivum watch` opcional manda uma
  notificação na área de trabalho.
- **`archivum sync`** = envia o snapshot local mais novo, se ele for o mais
  recente, ou baixa o remoto mais novo, se esse for o mais recente. Cada
  máquina lembra o snapshot da última sincronização (a base). Duas máquinas
  divergem quando as duas mudaram desde a base. Aí o archivum para, mostra os
  dois lados (quando, qual máquina) e pergunta qual vale. Ele nunca
  sobrescreve em silêncio.
- **O que vai junto:** SavedVariables, atalhos, macros, layouts, `AddOns.txt`
  e a lista de addons. **O que não vai:** `Config.wtf`, a menos que você
  escolha (ele tem configurações de gráficos de cada máquina), e os arquivos
  `*.old` e `cache.md5` do próprio WoW.
- A identidade entre máquinas é a versão do jogo mais a pasta da conta na
  WTF. Essas já são as chaves usadas no nome dos backups, então não vai ser
  preciso migrar nada.

## Fase 3: addons via CurseForge

- `archivum search`, `install`, `uninstall`, `update`, `list`, usando a API
  da CurseForge (precisa de uma chave de API em console.curseforge.com).
- Um arquivo de controle registra quais pastas cada projeto da CurseForge
  instalou, para a desinstalação ser limpa mesmo em addons com muitas pastas
  (DBM, EllesmereUI).
- Toda atualização ou desinstalação faz um backup automático antes.
- `archivum adopt` reconhece os addons que você já tem, primeiro pelo
  `## X-Curse-Project-ID` do `.toc`, depois pela comparação de fingerprints da
  CurseForge.
- Depois de uma restauração ou sincronização, `archivum install --missing`
  instala os addons que a configuração espera.
- Limitação: alguns autores bloqueiam downloads por ferramentas de terceiros.
  O archivum vai avisar e pular esse addon, em vez de contornar o bloqueio.

## Depois

- Detecção de processos no Windows.
- Uma pequena interface de terminal (TUI).
- Backups `--full` opcionais incluindo `Interface/AddOns`, para addons que
  não estão na CurseForge.
