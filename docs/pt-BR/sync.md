# Sincronização entre máquinas (design, em andamento)

> 🇺🇸 [English version](../sync.md)

> **Status:** o backend de pasta sincronizada funciona de ponta a ponta:
> `remote`, `push`, `pull` e `sync` ([uso](usage.md#sincronização-início)),
> avisos de backup novo e a base em `state.json`. Ainda planejado:
> `archivum launch`, `archivum watch`, `sync_config_wtf`, o backend
> archivum-cloudsync. Esta página é atualizada conforme eles saem.

O objetivo do [roadmap](roadmap.md#fase-2-sincronização-entre-máquinas):
jogar num PC, sentar em outro e encontrar lá as mesmas configurações de
addons, sem copiar arquivos na mão e sem o archivum sobrescrever nada por
conta própria.

## A ideia em um parágrafo

O archivum já faz backups autocontidos (`.tar.gz` com um `archivum.json`
dentro). Sincronizar é só levar esses backups para um lugar compartilhado,
o **remoto**, e trazer de volta. Cada máquina lembra de qual backup
sincronizou por último, a sua **base**. Comparando a base com o que está
neste PC e com o que está no remoto, o archivum sabe se envia, se oferece
ou se para e pergunta. Restaurar continua sendo a
[restauração](restore.md) normal, com plano e backup de segurança.

## Remotos

Um remoto é um entre vários **backends** com as mesmas quatro operações:
listar, enviar, baixar, apagar. O primeiro é:

- **Pasta sincronizada**: qualquer pasta que outro programa mantém
  sincronizada (Syncthing, os apps de desktop do Google Drive / Dropbox /
  OneDrive, um compartilhamento de NAS, um mount do rclone). O archivum só
  lê e grava arquivos ali.

Depois vêm o servidor
[archivum-cloudsync](roadmap.md#fase-2-sincronização-entre-máquinas)
(criptografia ponta a ponta) e, mais tarde, WebDAV, S3 e outros.

### Estrutura da pasta sincronizada

```text
<pasta>/
  forever/
    forever_2026-11-29_051200Z.tar.gz
    forever_2026-11-29_051200Z.tar.gz.json   <- registro de checksum
  retail/
    ...
```

Uma subpasta por flavor do jogo, os mesmos nomes de arquivo da pasta de
backups local e, ao lado de cada backup, um pequeno **registro de
checksum** em JSON:

```json
{
  "format": 1,
  "key": "forever/forever_2026-11-29_051200Z.tar.gz",
  "size": 1214332,
  "sha256": "9f2c…",
  "machine": "desktop",
  "uploaded": "2026-11-29T05:12:03Z"
}
```

Por que um registro por backup e não um índice único para a pasta toda:
duas máquinas enviando ao mesmo tempo nunca editam o mesmo arquivo, então
a ferramenta de sincronização nunca precisa resolver conflito (o Syncthing
criaria cópias `.sync-conflict`, e os apps de Drive uma cópia "(1)").

### Arquivo sincronizado pela metade nunca é oferecido

Ferramentas de sincronização copiam arquivos em qualquer ordem e em
pedaços. Por isso:

- No envio, o archivum grava primeiro o backup e depois o registro. Os
  dois são gravados com um nome temporário oculto, descarregados no disco
  e renomeados, então nenhum aparece pela metade nesta máquina.
- Um backup só é listado quando o registro é válido **e** o arquivo tem
  exatamente o tamanho registrado.
- No download, o arquivo é copiado para um nome temporário enquanto o
  SHA-256 é calculado. Só se o tamanho e o checksum baterem com o registro
  ele é renomeado para a pasta de backups local. Senão nada fica para trás
  e o archivum avisa que o backup provavelmente ainda está sincronizando.
- O arquivo baixado passa depois pelas mesmas verificações de qualquer
  backup antes de restaurar (só tipos de arquivo permitidos, sem links,
  sem caminhos saindo do WTF, limites de tamanho; veja
  [restore.md](restore.md)).

### Tudo que vem do remoto é não confiável

Uma pasta compartilhada pode conter qualquer coisa. O archivum só aceita
chaves no formato `<flavor>/<nome do backup>` em que o nome do backup é
válido e é do mesmo flavor, então um registro não consegue apontar para
fora da pasta. Registros que são symlinks, grandes demais, de formato
desconhecido, ou com tamanho ou checksum inválidos são ignorados.
Arquivos desconhecidos na pasta são ignorados, nunca apagados.

A pasta sincronizada é sua, então os backups ficam ali como são (sem
criptografia). O backend archivum-cloudsync vai criptografar no cliente
antes do envio; o servidor só vê dados cifrados.

## O que viaja

- Backups manuais. Os backups de segurança automáticos
  (`_auto-prerestore`) ficam na máquina que os fez.
- Tudo que um backup já guarda: SavedVariables, atalhos, macros, layouts,
  `AddOns.txt`, a lista de addons.
- O `Config.wtf` e os outros arquivos por máquina (gráficos, som, gamepad;
  o mesmo conjunto que `restore --no-conf` mantém) estão dentro do backup,
  mas **não** são aplicados ao restaurar um backup feito em outra máquina,
  a não ser que você ligue `sync_config_wtf` na configuração.

## Comandos

`remote`, `push`, `pull` e `sync` já existem.

| Comando | O que faz |
| --- | --- |
| `archivum remote set folder <caminho>` | Usa uma pasta sincronizada como remoto. |
| `archivum remote show` | Mostra o remoto e o que há nele para cada jogo. |
| `archivum push [backup]` | Envia o backup manual mais novo (ou o indicado). |
| `archivum pull [backup]` | Baixa o backup remoto mais novo (ou o indicado) para a pasta de backups local. Não restaura. |
| `archivum sync` | Decide pela tabela abaixo. |

Todo comando também mostra um aviso de uma linha quando o remoto tem um
backup mais novo que a base desta máquina.

### O que o `archivum sync` decide

"Local mudou" quer dizer que a pasta WTF é diferente da base: o archivum
compara um hash dos arquivos do jogo, sem o `Config.wtf` e os outros
arquivos por máquina, com o guardado na base (configuração gráfica nova
não é motivo para sincronizar). "Remoto mudou" quer dizer que o backup mais
novo no remoto não é a base.

| Local mudou | Remoto mudou | Resultado |
| --- | --- | --- |
| não | não | Em dia. |
| sim | não | Faz backup se precisar, envia, o novo backup vira a base. |
| não | sim | Baixa o backup remoto e mostra o plano de restauração. Restaurar precisa da sua confirmação (ou de `archivum restore`). |
| sim | sim | **Divergiu.** Mostra os dois lados (hora, máquina, personagens) e para. `sync --keep local` envia o estado deste PC, `sync --keep remote` baixa e restaura o remoto (com o backup de segurança de sempre). |

Ele nunca restaura sem perguntar. Um PC que nunca sincronizou, com backups
já no remoto, conta como divergência: você escolhe com `--keep`. O
`archivum launch` (planejado) faz a mesma checagem antes de abrir o jogo e
envia depois que ele fecha.

### Estado por máquina

A base fica ao lado da configuração, em `state.json`: por flavor, a chave
do último backup sincronizado e esse hash da WTF logo depois da
sincronização. Ela é gravada depois de um `push` de um backup igual à WTF
e depois de uma restauração completa de um backup que está no remoto. É
por máquina e nunca viaja.
