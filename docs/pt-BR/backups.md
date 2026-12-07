# Backups

> 🇺🇸 [English version](../backups.md)

## O que entra no backup

A pasta `WTF` de uma versão do jogo, como está no disco. Só entram os tipos
de arquivo de configuração do WoW (veja [tipos de arquivo](#tipos-de-arquivo)):

| Caminho na WTF | Conteúdo |
| --- | --- |
| `Config.wtf` | Configurações do cliente: gráficos, resolução, som, CVars |
| `SavedVariables/`, `Account/SavedVariables/` | Dados globais da Blizzard |
| `Account/<CONTA>/SavedVariables/` | Dados de addons da conta inteira |
| `Account/<CONTA>/bindings-cache.wtf`, `macros-cache.txt`, … | Atalhos, macros, layouts do modo de edição |
| `Account/<CONTA>/<Reino>/<Personagem>/` | Dados de addons do personagem, `AddOns.txt` (addons ativos), macros, layout |
| `archivum/addons.json` | A lista de addons do archivum (veja abaixo) |

Os addons em si (`Interface/AddOns`, muitas vezes por volta de 1 GB) **não**
entram. Eles sempre podem ser baixados de novo, enquanto a WTF (normalmente
menos de 10 MB) é o que não tem como recuperar.

### Tipos de arquivo

O archivum só faz backup e restaura os tipos de arquivo que o WoW guarda na
WTF: `.lua` e `.bak` (SavedVariables), `.txt`, `.wtf` e `.md5` (caches,
atalhos, macros e layouts da Blizzard), `.old` (as cópias que o próprio jogo
rotaciona) e `.json` (o `addons.json` do archivum). Maiúsculas e minúsculas
não importam.

Qualquer outra coisa na WTF (suas anotações, arquivos de outras ferramentas)
fica fora do backup, aparece listada no `archivum backup` e no
`archivum show`, e fica onde está quando você restaura. A restauração nunca
apaga esses arquivos.

A mesma regra protege você de backups que não foram feitos por você: um
backup que traz um script ou um executável só restaura os arquivos de
configuração, e o archivum lista o que pulou.

## Nome do arquivo

```
<versão>_<AAAA-MM-DD>_<HHMMSS>Z[_auto-<motivo>].tar.gz

forever_2026-11-26_173012Z.tar.gz
forever_2026-11-26_180501Z_auto-prerestore.tar.gz
```

- **Horário em UTC** (o `Z`). Ordenar os arquivos pelo nome também os ordena
  pela data, e a ordem é a mesma em qualquer máquina e qualquer fuso horário.
  O `archivum list` mostra o horário local.
- **Só a versão do jogo e o horário.** A conta, os personagens, o build do
  jogo e a sua BattleTag ficam dentro do backup (`archivum.json`, mostrado
  pelo `archivum show`).
- **Sem nome da máquina.** Um backup feito no ThinkPad e um feito no desktop
  têm o mesmo formato, e é isso que vai permitir sincronizar os dois depois.
- `_auto-prerestore` marca os backups de segurança que o archivum faz por
  conta própria.
- Os backups feitos pelo archivum 0.1.x se chamam
  `<versão>_wtf_<horário>_<conta>.tar.gz`. Eles continuam funcionando em
  todo lugar.

Os backups ficam na pasta principal fixa do archivum, `<backups>/<versão>/`:
`~/.local/share/archivum/backups/forever/` no Linux,
`%LOCALAPPDATA%\archivum\backups\forever\` no Windows (com
`ARCHIVUM_CONFIG` definido: uma pasta `backups` ao lado desse arquivo de
configuração). O Cloudsync trabalha nessa pasta. Uma **pasta de cópia**
opcional (`archivum config copy-dir <caminho>`) recebe uma cópia de cada
backup novo, para Google Drive, Syncthing e apps parecidos ou como cópia de
segurança adicional. O archivum só copia para ela; ler dela só acontece com
`archivum copies import`. Uma configuração antiga com pasta de backups
própria é migrada uma vez: os backups dela são copiados (e conferidos) para
a pasta principal, e ela vira a pasta de cópia.

## Formato

Um arquivo tar padrão, compactado com gzip. Abre no Ark, File Roller, 7-Zip,
Explorer do Windows ou com `tar xzf`:

```
archivum.json   ← metadados, sempre a primeira entrada
WTF/            ← a pasta, com as datas originais
```

Gzip foi escolhido em vez de zstd/xz de propósito. A WTF é texto e compacta
mais ou menos 8:1 (9,3 MB → 1,2 MB na prática), e `.tar.gz` abre nativamente
em qualquer sistema, sem ferramentas extras.

### `archivum.json`

```json
{
  "format": 1,
  "tool": "archivum 0.1.0",
  "created": "2026-11-26T17:30:12Z",
  "kind": "manual",
  "note": "antes de atualizar o EllesmereUI",
  "flavor": "forever",
  "product": "wowf",
  "game_version": "1.60.1.71139",
  "accounts": ["123456789#1"],
  "characters": ["123456789#1/91/Lylleen-Cappin", "..."],
  "addons": [{"folder": "Auctionator", "title": "Auctionator", "version": "354", "curse_id": 21500}],
  "wtf_hash": "sha256 do caminho e do conteúdo de cada arquivo",
  "files": 334,
  "machine": "occuria"
}
```

`machine` é só informativo (aparece no `show`). Nada depende dele.

## A lista de addons dentro da WTF

A cada backup, o archivum lê `Interface/AddOns/*/*.toc` e grava
`WTF/archivum/addons.json`: pasta, título, versão, autor, versão da
interface, descrição (`## Notes`), ícone (`## IconTexture`), grupo
(`## Group`, a pasta principal de um addon de várias pastas) e ID do projeto
na CurseForge (`## X-Curse-Project-ID`, quando o autor informa). É um
pequeno banco de dados dos seus addons: os cartões de addon da janela saem
dele.

- O jogo ignora essa pasta.
- Como a lista fica dentro da WTF, ela vai junto em todo backup e, no futuro,
  em toda sincronização. Uma configuração sempre informa quais addons espera.
- Antes de uma restauração (e com `--dry-run`), e no `archivum status`, o
  archivum compara essa lista com o que está instalado e avisa sobre addons
  que faltam ou que estão mais antigos do que quando o backup foi feito. Veja
  [restauração](restore.md#verificando-os-addons).
- Os addons que o próprio archivum instala (`archivum addons install`, a
  página Addons > Instalar da janela, a fila de instalação) ganham também um
  registro `source`: como foram instalados (`zip` ou `curseforge`), o nome
  do zip, o SHA-256 dele, o link de download do CurseForge com os IDs do
  addon e do arquivo (quando instalado por link) e a hora da instalação.
  Para links do CurseForge guarda também o que o CurseForge diz do arquivo
  (`file_name`, `updated` = a data do arquivo, `game_versions` para as quais
  foi feito), o jogo em que foi instalado (`installed_for`, por exemplo
  `forever 1.60.1.71139`) e a `page` do addon no CurseForge. `image` e
  `summary` ficam vazios até o archivum usar a API do CurseForge. A janela
  mostra tudo isso no cartão do addon. O registro só fica enquanto a pasta
  mantém a versão que o archivum instalou: um addon atualizado à mão ou por
  outra ferramenta perde o registro.
- O arquivo só é regravado quando o conjunto de addons (ou um registro)
  muda. Uma WTF que não foi mexida continua idêntica byte a byte, e a
  detecção de "nada mudou" continua funcionando.

## "Nada mudou"

O `archivum backup` calcula um hash da WTF (caminho e conteúdo de cada
arquivo; da pasta do próprio archivum só conta o `archivum/addons.json`,
então instalar ou remover addons já é uma mudança). Se ele bate com o do backup mais novo, nada é
salvo:

```
Nothing changed since the last backup (forever_2026-...). Use --force to save another copy.
```

O `archivum status` usa o mesmo hash para dizer se a WTF mudou desde o seu
último backup.

## Retenção

Depois de cada backup, os arquivos mais antigos que passarem dos limites são
apagados:

- 20 backups manuais por versão (`archivum config keep N`)
- 10 backups automáticos por versão (`archivum config keep-auto N`)

Os dois tipos são contados separadamente, então uma sequência de
restaurações nunca empurra para fora os seus backups manuais.
`archivum prune --dry-run` mostra o que sairia.

### Guardar backups por um número de dias

`archivum config retention-days N` (Configurações > Backups > *Guardar
por (dias)*) guarda os backups por N dias. As quantidades passam a ser um
**mínimo**: um backup só é apagado quando tem mais de N dias **e** não
está entre os 20 manuais / 10 automáticos mais novos. Assim, depois de
uma pausa longa no jogo você ainda tem seus últimos backups, e quando
joga muito podem ficar mais de 20 backups se forem recentes. `off`
(padrão) volta aos limites simples acima.

### Lixeira de addons

Addons desinstalados e substituídos vão para `Interface/archivum-trash`,
para você poder desfazer. Essa pasta é mantida, a não ser que você ligue
`archivum config trash-days N` (Configurações > Addons > *Lixeira de
addons*): aí, depois de cada instalação, desinstalação ou execução da
fila de addons, as pastas da lixeira com mais de N dias são apagadas. Só
as pastas com data criadas pelo archivum são mexidas.

As duas configurações vão para a conta do Cloudsync junto com as outras
configurações compartilhadas.

## Fazendo na mão

Tudo o que o archivum grava é padrão, então você nunca depende dele para ler
seus dados:

```sh
tar tzf forever_2026-11-26_173012Z.tar.gz | head              # listar
tar xzf forever_2026-11-26_173012Z.tar.gz -O archivum.json     # metadados
tar xzf forever_2026-11-26_173012Z.tar.gz -C /tmp/inspecionar  # extrair
```
