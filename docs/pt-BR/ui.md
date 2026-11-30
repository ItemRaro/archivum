# Interface web

> 🇺🇸 [English version](../ui.md)

> **Obsoleta desde a 0.5.0.** A [janela do programa](gui.md) (rode
> `archivum` sem argumentos) substitui esta página; o `archivum ui` será
> removido numa versão futura.

`archivum ui` abre uma pequena página no navegador para as tarefas do dia a
dia: apontar o archivum para o jogo, fazer backup e restaurar. Ela roda o
mesmo código da linha de comando e mostra as mesmas mensagens, então tudo em
[Uso](usage.md) continua valendo. A linha de comando continua funcionando
como antes; use a que preferir.

```sh
archivum ui
```

```
archivum UI running at
  http://127.0.0.1:41733/?t=5f0c...e91a
Press Ctrl-C to stop.
```

O archivum abre esse link no navegador padrão (`xdg-open` no Linux, `open`
no macOS, o programa padrão no Windows). Se nenhum navegador abrir, copie o
link do terminal. Pare a interface com Ctrl-C; um backup ou uma restauração
em andamento termina antes.

| Opção | O que faz |
| --- | --- |
| `--port N` | Usa a porta N em vez de uma porta livre aleatória |
| `--no-browser` | Só mostra o link |

## Páginas

### Settings (configurações)

- **Games**: os jogos registrados, com **Forget** (tira o jogo do registro;
  os arquivos do jogo e os backups não são tocados, igual ao
  `archivum forget`).
- **Add a game**: digite a pasta do jogo ou o caminho do `Wow.exe` e clique
  em **Detect**. Qualquer um destes serve: o prefixo do Wine
  (`~/Games/battlenet`), o `drive_c` dele, a pasta `World of Warcraft`, uma
  pasta de versão como `_retail_`, ou o próprio exe. Com o campo vazio, o
  archivum procura nos lugares de sempre:
  - Windows: `Program Files (x86)\World of Warcraft` e
    `Program Files\World of Warcraft`
  - macOS: `/Applications/World of Warcraft`
  - Linux: a pasta `drive_c/Program Files (x86)/World of Warcraft` (e
    `Program Files`) de cada prefixo do Wine em `~/.wine`, `~/Games/*`
    (Lutris), `~/.local/share/wineprefixes/*`, Bottles (também o Flatpak),
    Steam/Proton `compatdata/*/pfx` e `/srv/games/*`

  Cada exe do jogo encontrado aparece com a versão (flavor) e o build,
  detectados do mesmo jeito que no `archivum add` (veja
  [Jogos e versões](games-and-flavors.md)). **Add** registra o jogo.
  Programas auxiliares como o `WowVoiceProxy.exe` e o launcher nunca
  aparecem.
- **Backups**: a pasta de backups e quantos backups manuais e automáticos
  manter por jogo (igual ao `archivum config`).

### Games (jogos)

A página inicial lista cada jogo registrado: versão, build, se está aberto,
quantos backups tem e quando foi feito o último manual.

### Um jogo

- **Status**: a saída do `archivum status` (caminhos, último backup, se o
  WTF mudou desde então, addons faltando ou desatualizados).
- **Back up now**, com uma nota opcional (igual ao
  `archivum backup --note`).
- **Backups**: do mais novo para o mais antigo, numerados como no
  `archivum list`.
  - **Restore...** mostra primeiro o plano da restauração, o mesmo texto do
    `archivum restore --dry-run`, com a verificação de addons. Nada muda até
    você clicar em **Restore now**. Marque **keep this PC's Config.wtf**
    para restaurar com `--no-conf` (veja [Restauração](restore.md)). Como
    sempre, um backup de segurança é feito antes; ele aparece como
    `auto:prerestore` e pode ser restaurado do mesmo jeito.
  - **Delete...** pede confirmação e então apaga aquele arquivo de backup.

Com o jogo aberto, **Back up now** e **Restore now** ficam desativados e a
página explica o motivo: o WoW grava suas configurações quando você sai do
personagem ou fecha o jogo, então um backup perderia as últimas mudanças e
uma restauração seria sobrescrita quando o jogo fechasse.

## Segurança

A interface pode alterar arquivos no seu disco, então ela só aceita pedidos
da sua própria sessão no navegador:

- Ela escuta só em `127.0.0.1`, nunca na rede.
- O link leva um token aleatório, novo a cada início. Abrir o link cria um
  cookie de sessão (`HttpOnly`, `SameSite=Strict`) e tira o token da barra de
  endereço. Pedidos sem esse cookie são recusados.
- Pedidos cujo `Host` não seja `127.0.0.1:<porta>` ou `localhost:<porta>` são
  recusados, o que bloqueia ataques de DNS rebinding vindos de páginas web.
- Todo formulário leva um token CSRF da execução atual, e envios de
  formulário vindos de outros sites são recusados (`Sec-Fetch-Site`, ou
  `Origin` em navegadores sem ele).
- As páginas não têm nenhum JavaScript, e uma Content Security Policy
  rígida (`default-src 'none'`) garante isso.
- Os backups são escolhidos só pelo nome do arquivo, dentro da pasta de
  backups do próprio jogo. A interface nunca aceita um caminho.

Quem já consegue rodar programas com o seu usuário na mesma máquina já pode
alterar seus arquivos, então a interface não tenta se proteger disso.
