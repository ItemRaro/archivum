# Jogos e versões

> 🇺🇸 [English version](../games-and-flavors.md)

O WoW só tem binários para Windows, então no Linux ele sempre roda via Wine
ou Proton (Lutris, Bottles, Steam ou um prefixo comum). Em vez de adivinhar
onde está esse prefixo, o archivum pede uma vez o exe da versão que você
quer:

```sh
archivum add "/srv/games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Wow.exe"
```

## O que ele lê

Uma instalação do Battle.net tem esta estrutura:

```
World of Warcraft/
├── .build.info            ← código do produto e build de cada versão instalada
├── _retail_/
├── _classic_era_/
└── _forever_/             ← pasta da versão: a pasta onde está o exe
    ├── Wow.exe            ← o arquivo que você aponta
    ├── Interface/AddOns/  ← addons
    └── WTF/               ← configuração (o que o archivum guarda)
```

1. A pasta da versão é a pasta onde está o exe. `WTF/` e
   `Interface/AddOns/` são encontradas a partir dela.
2. O archivum lê o `World of Warcraft/.build.info`, arquivo da Blizzard
   separado por `|` com uma linha por produto instalado. Ele escolhe a linha
   cujo produto corresponde à pasta da versão e guarda o código do produto e
   a build do jogo (ex.: `1.60.1.71139`). A build fica registrada em cada
   backup.
3. Se o produto for desconhecido, ou se o `.build.info` não existir (ex.: uma
   instalação copiada), vale o nome da pasta: `_anniversary_` vira
   `anniversary`.
4. `--flavor <nome>` tem prioridade sobre tudo.

A build é lida de novo a cada backup, então depois de um patch cada backup
registra a build que de fato gravou os arquivos.

## Versões conhecidas

| Pasta | Código do produto | Nome da versão |
| --- | --- | --- |
| `_retail_` | `wow` | `retail` |
| `_ptr_` | `wowt` | `ptr` |
| `_xptr_` | `wowxptr` | `xptr` |
| `_beta_` | `wow_beta` | `beta` |
| `_classic_` | `wow_classic` | `classic` |
| `_classic_ptr_` | `wow_classic_ptr` | `classic_ptr` |
| `_classic_beta_` | `wow_classic_beta` | `classic_beta` |
| `_classic_era_` | `wow_classic_era` | `classic_era` |
| `_classic_era_ptr_` | `wow_classic_era_ptr` | `classic_era_ptr` |
| `_forever_` | `wowf` | `forever` |

Qualquer outra pasta funciona pelo nome da pasta. Até agora, só
`_forever_` / `wowf` foi conferida numa instalação real. As outras linhas
usam os códigos de produto publicados pela Blizzard. Se você joga uma versão
que não está na tabela, abra uma issue com o nome da pasta e a coluna
`Product` do `.build.info`, para ela ser incluída.

## Contas e personagens

Dentro da WTF, o WoW mantém uma pasta por conta do jogo:

```
WTF/Account/300954433#1/              ← conta (número da conta Battle.net + índice da licença)
WTF/Account/300954433#1/SavedVariables/        ← dados de addons da conta inteira
WTF/Account/300954433#1/91/Lylleen-Cappin/     ← um personagem ("91" é a pasta do reino)
```

- O nome da pasta da conta é definido pela Blizzard e é o mesmo em todos os
  PCs. É por ele que o archivum identifica seus backups entre máquinas.
- O Battle.net não guarda sua BattleTag no disco, só o e-mail de login. Se
  quiser que ela fique registrada nos backups, passe `--battletag Nome#1234`
  no `archivum add`.

## Detecção do jogo em execução

Uma restauração feita com o jogo aberto seria desfeita: o WoW regrava a WTF
quando você desloga ou fecha o jogo. Antes de cada restauração, o archivum
verifica os processos em execução:

- No Wine/Proton, a linha de comando tem o caminho do Windows
  (`C:\...\_forever_\Wow.exe`). O archivum compara a pasta da versão mais o
  nome do exe, tratando `\` e `/` como iguais e sem diferenciar maiúsculas.
- Um `Wow.exe` de outra versão (ex.: `_retail_`) não conta.
- Se só o nome do exe aparece, o archivum olha a pasta de trabalho do
  processo. Se ainda assim não der para saber a versão, ele considera que o
  jogo está aberto: na dúvida, não mexe na WTF.
- No Windows, a fase 1 não verifica processos. As restaurações mostram um
  aviso.

Várias versões podem ser registradas ao mesmo tempo. Escolha uma com
`-g <nome>`, ex.: `archivum backup -g retail`.
