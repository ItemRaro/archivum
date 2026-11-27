# Restauração

> 🇺🇸 [English version](../restore.md)

```sh
archivum restore <ref> [--char Nome] [--addon Nome] [--keep-config] [--dry-run] [--yes]
```

`<ref>` é `latest`, `undo`, um número de `archivum list`, ou um nome ou
caminho de arquivo. Veja em [uso](usage.md#escolhendo-um-backup-ref).

## O que acontece

1. **Plano.** O archivum lê o backup, define o escopo e mostra o que vai
   fazer:
   ```
   Backup:  forever_wtf_2026-11-26_150124Z_300954433-1.tar.gz
            2026-11-26 12:01, build 1.60.1.71139, manual, "real data test"
   Scope:   entire WTF
   Changes: 334 file(s) written, 1 file(s) not in the backup will be removed
   ```
   Com `--dry-run`, ele para aqui.
2. **Verificação do jogo.** Se o jogo estiver aberto, a restauração é
   recusada. O WoW regrava a WTF quando você desloga ou fecha o jogo, e
   apagaria o que acabou de ser restaurado. Veja
   [detecção do jogo em execução](games-and-flavors.md#detecção-do-jogo-em-execução).
3. **Confirmação.** Ele pergunta `Restore now? [y/N]`. Use `--yes` para pular
   a pergunta. `--yes` é obrigatório quando a entrada não é um terminal
   (scripts, cron).
4. **Backup de segurança.** A WTF atual é salva como um backup
   `..._auto-prerestore.tar.gz`. Se isso falhar, nada é restaurado.
5. **Restauração.** Veja os escopos abaixo.
6. **Relatório.** O archivum mostra o que foi restaurado, o nome do backup de
   segurança, e os addons que a configuração restaurada espera e que não
   estão instalados.

Mudou de ideia? `archivum restore undo` devolve o estado do passo 4. Um
`undo` é uma restauração como qualquer outra, então faz o seu próprio backup
de segurança, e rodar `undo` de novo volta para o outro estado.

## Escopos

| Comando | O que muda |
| --- | --- |
| `restore latest` | A pasta WTF inteira. Arquivos de configuração que não estão no backup são removidos; arquivos de outros tipos ficam (veja [tipos de arquivo](backups.md#tipos-de-arquivo)). |
| `restore latest --keep-config` | O mesmo, mas o seu `Config.wtf` atual fica. |
| `restore latest --char Lylleen-Cappin` | Só a pasta desse personagem, substituída por inteiro. |
| `restore latest --addon WeakAuras` | Só `WeakAuras.lua` / `.lua.bak` em todas as pastas `SavedVariables` (conta e todos os personagens). Todo o resto fica intacto. |
| `restore latest --addon WeakAuras --char Lylleen-Cappin` | Só o arquivo desse addon para esse personagem. |

`--char` aceita o nome como aparece no `archivum show` (`Lylleen-Cappin`),
`Reino/Nome` (`91/Lylleen-Cappin`) ou `Conta/Reino/Nome`, sem diferenciar
maiúsculas. Se o nome existir em dois reinos, o archivum pede que você seja
mais específico.

## Por que a pasta nunca fica pela metade

Numa restauração completa ou de um personagem:

1. O backup é extraído numa pasta temporária escondida ao lado do destino
   (`.archivum-restore-*`).
2. Só depois que a extração deu certo, a pasta atual é renomeada para o lado
   (`.archivum-old-*`) e a pasta temporária é renomeada para o lugar dela.
3. Aí a pasta antiga é apagada.

Renomear dentro de uma mesma pasta é atômico. Se algo falhar antes do passo
2, sua WTF fica intacta. Se a segunda renomeação falhar, a pasta antiga volta
para o lugar.

Restaurações de um addon substituem cada arquivo de forma atômica (grava num
arquivo temporário e renomeia).

Arquivos que o archivum não gerencia, e links simbólicos que você criou
dentro da WTF, também são copiados para a pasta temporária, então substituir
a pasta nunca os apaga. Se a própria `WTF` for um link simbólico, a pasta
real é substituída e o link continua.

## Backups não confiáveis

Todo backup é tratado como não confiável, porque com a sincronização ele pode
vir de outra máquina ou de um servidor. Antes de o primeiro arquivo ser
gravado, o backup inteiro é verificado:

- Caminhos: caminhos absolutos, letras de unidade, `..`, `:` e caracteres de
  controle são recusados.
- Tamanho: no máximo 512 MB por arquivo, 4 GB no total e 200.000 entradas,
  para que um arquivo corrompido ou malicioso (uma "bomba zip") não consiga
  lotar o disco.
- Qualquer problema interrompe a restauração com a WTF intacta.

Durante a gravação:

- Só os tipos de arquivo de configuração do WoW são gravados (veja
  [tipos de arquivo](backups.md#tipos-de-arquivo)). O resto é pulado e
  listado.
- Links e arquivos de dispositivo nunca são criados.
- As permissões do backup são ignoradas: arquivos são gravados como `0644` e
  pastas como `0755`, então nada executável ou setuid pode ser plantado.

Um backup malicioso ou corrompido não consegue gravar fora da WTF nem colocar
nela nada além de arquivos de configuração.

## Levando sua configuração para outro PC

Até a sincronização chegar (veja o [roadmap](roadmap.md)), copie um backup na
mão:

```sh
# no PC A
archivum backup --note "para o notebook"
# copie ~/.local/share/archivum/backups/forever/forever_wtf_...tar.gz para o PC B e, no PC B:
archivum restore ~/Downloads/forever_wtf_2026-11-26_173012Z_300954433-1.tar.gz --keep-config
```

- `--keep-config` mantém as configurações de gráficos e resolução do próprio
  PC B, que costumam ser diferentes entre um desktop e um notebook.
- A pasta da conta na WTF é a mesma em todos os PCs, então personagens e
  dados da conta caem no lugar certo mesmo que o jogo esteja instalado em
  outro caminho.
- Se faltar algum addon no PC B, o archivum lista quais depois da
  restauração.

## Restaurando outra versão do jogo

Um backup do `retail` não é restaurado no `forever` a menos que você passe
`--force`. O formato das SavedVariables muda entre versões do jogo, e
misturá-las raramente é o que se quer.
