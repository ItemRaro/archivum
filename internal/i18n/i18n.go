// Package i18n is the string catalog of the desktop window: English and
// Brazilian Portuguese. Every key must exist in both (see i18n_test.go).
package i18n

import (
	"fmt"
	"sort"
	"strings"
)

// Supported languages.
const (
	EN = "en"
	PT = "pt-BR"
)

// Parse normalizes a user-given language. "auto" and "" mean "follow the
// system locale" and return "".
func Parse(s string) (string, bool) {
	switch l := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), "_", "-")); {
	case l == "" || l == "auto":
		return "", true
	case l == "en" || strings.HasPrefix(l, "en-"):
		return EN, true
	case l == "pt" || strings.HasPrefix(l, "pt-"):
		return PT, true
	}
	return "", false
}

// FromLocale maps a system locale ("pt-BR", "pt_PT.UTF-8", "en-US") to a
// supported language: any Portuguese -> pt-BR, everything else -> en.
func FromLocale(loc string) string {
	if strings.HasPrefix(strings.ToLower(loc), "pt") {
		return PT
	}
	return EN
}

// T returns the text for key in lang, formatted with args. A missing key
// returns the key itself (the test makes sure that never ships).
func T(lang, key string, args ...any) string {
	m, ok := catalog[key]
	if !ok {
		return key
	}
	s := m.en
	if lang == PT {
		s = m.pt
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// Keys lists all catalog keys (sorted).
func Keys() []string {
	keys := make([]string, 0, len(catalog))
	for k := range catalog {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

type text struct{ en, pt string }

var catalog = map[string]text{
	"nav_games":    {"Games", "Jogos"},
	"nav_settings": {"Settings", "Configurações"},
	"output":       {"Output", "Saída"},
	"output_error": {"Output (error)", "Saída (erro)"},
	"output_empty": {"Results of your actions appear here.", "Os resultados das suas ações aparecem aqui."},
	"error_prefix": {"error: ", "erro: "},
	"working":      {"Working, please wait...", "Trabalhando, aguarde..."},
	"loading":      {"Loading...", "Carregando..."},

	"no_games":         {"No game registered yet.", "Nenhum jogo cadastrado ainda."},
	"never":            {"never", "nunca"},
	"game_running":     {"game running (pid %d)", "jogo aberto (pid %d)"},
	"game_not_running": {"game not running", "jogo fechado"},
	"game_sub":         {"%s, build %s", "%s, build %s"},

	"note_placeholder": {"Note for this backup (optional)", "Nota para este backup (opcional)"},
	"backup_now":       {"Back up now", "Fazer backup agora"},
	"backups":          {"Backups", "Backups"},

	"addons_compare_with":   {"Compare with backup:", "Comparar com o backup:"},
	"addons_dir":            {"Installed addons folder: %s", "Pasta de addons instalados: %s"},
	"addons_none_in_backup": {"This backup has no addon list.", "Este backup não tem lista de addons."},
	"addons_summary":        {"Missing: %d   To update: %d   Installed: %d   Not in this backup: %d", "Faltando: %d   Para atualizar: %d   Instalados: %d   Fora deste backup: %d"},
	"addons_missing":        {"Missing (%d): in the backup, not installed", "Faltando (%d): estão no backup, não instalados"},
	"addons_update":         {"To update (%d): installed version / backup version", "Para atualizar (%d): versão instalada / versão do backup"},
	"addons_ok":             {"Installed (%d)", "Instalados (%d)"},
	"addons_extra":          {"Installed, not in this backup (%d)", "Instalados, fora deste backup (%d)"},
	"addons_versions":       {"%s / %s", "%s / %s"},
	"addons_folders":        {"(%d folders)", "(%d pastas)"},
	"addons_get":            {"CurseForge page", "Página no CurseForge"},
	"addons_search":         {"Search on CurseForge", "Buscar no CurseForge"},
	"no_backups":            {"No backups yet.", "Nenhum backup ainda."},
	"kind_manual":           {"manual", "manual"},
	"kind_auto":             {"auto:%s", "auto:%s"},
	"blocked_backup":        {"The game is running (pid %d). Quit it first so WoW has written your latest settings.", "O jogo está aberto (pid %d). Feche-o antes, para o WoW gravar suas configurações mais recentes."},
	"blocked_restore":       {"The game is running (pid %d). Close it first: WoW saves its settings when it closes and would undo the restore.", "O jogo está aberto (pid %d). Feche-o antes: o WoW salva as configurações ao fechar e desfaria a restauração."},

	"restore":         {"Restore", "Restaurar"},
	"restore_preview": {"Restore preview", "Prévia da restauração"},
	"restore_ask":     {"Restore %s? This is what will change:", "Restaurar %s? Isto é o que vai mudar:"},
	"restore_confirm": {"Restore now", "Restaurar agora"},
	"keep_conf":       {"Keep this PC's graphics and sound settings", "Manter os gráficos e o som deste PC"},
	"friend_restore":  {"Restore a friend's settings...", "Restaurar configurações de um amigo..."},
	"friend_browse":   {"Choose the friend's backup file (.tar.gz)", "Escolha o arquivo de backup do amigo (.tar.gz)"},
	"friend_none":     {"Choose the friend's backup file first.", "Escolha primeiro o arquivo de backup do amigo."},
	"friend_preview":  {"A friend's settings", "Configurações de um amigo"},
	"friend_ask":      {"Apply settings from %s? This is what will change:", "Aplicar as configurações de %s? Isto é o que vai mudar:"},
	"friend_help":     {"By default only their addon settings are applied; the list above also shows the addons they use that you don't have or have older (install them under Addons). Your characters, keybindings and the rest stay as they are. A safety backup is made first, so you can undo.", "Por padrão só as configurações dos addons dele são aplicadas; a lista acima também mostra os addons que ele usa e que você não tem ou tem mais antigos (instale em Addons). Seus personagens, atalhos e o resto ficam como estão. Antes é feito um backup de segurança, para você poder desfazer."},
	"friend_config":   {"Also their graphics and sound settings (from their PC)", "Também os gráficos e o som dele (do PC dele)"},
	"friend_chars":    {"Also character settings (only characters with the same name and realm here)", "Também as configurações de personagens (só personagens com o mesmo nome e reino aqui)"},
	"friend_confirm":  {"Apply", "Aplicar"},
	"export":          {"Export...", "Exportar..."},
	"export_tip":      {"Save a copy of this backup elsewhere (e.g. to send it to a friend)", "Salvar uma cópia deste backup em outro lugar (por exemplo, para enviar a um amigo)"},
	"export_title":    {"Save a copy of the backup", "Salvar uma cópia do backup"},
	"export_none":     {"Nothing to export: choose the backup again.", "Nada para exportar: escolha o backup de novo."},
	"export_replace":  {"Replace file", "Substituir arquivo"},
	"export_ask":      {"%s already exists. Replace it with this backup?", "%s já existe. Substituir pelo backup?"},
	"cancel":          {"Cancel", "Cancelar"},
	"cant_check_running": {"archivum can't tell on this system whether the game is running: make sure it is closed before you restore.",
		"Neste sistema o archivum não consegue saber se o jogo está aberto: confira que ele está fechado antes de restaurar."},
	"delete_title": {"Delete backup", "Apagar backup"},
	"delete":       {"Delete", "Apagar"},
	"delete_ask":   {"Delete %s? This cannot be undone.", "Apagar %s? Isso não pode ser desfeito."},
	"deleted":      {"Deleted %s", "%s apagado"},

	"registered_games": {"Registered games", "Jogos cadastrados"},
	"forget":           {"Forget", "Esquecer"},
	"forget_ask":       {"Forget %s? Only archivum's registration is removed; game files and backups stay.", "Esquecer %s? Só o cadastro no archivum é removido; arquivos do jogo e backups ficam."},
	"add_game":         {"Add a game", "Adicionar um jogo"},
	"add_game_hint":    {"Path to Wow.exe (or the World of Warcraft folder for Find).", "Caminho do Wow.exe (ou da pasta World of Warcraft para Procurar)."},
	"path_placeholder": {".../World of Warcraft/_retail_/Wow.exe", ".../World of Warcraft/_retail_/Wow.exe"},
	"browse":           {"Browse...", "Escolher arquivo..."},
	"browse_folder":    {"Choose folder...", "Escolher pasta..."},
	"add":              {"Add", "Adicionar"},
	"detect":           {"Find", "Procurar"},
	"searched_in":      {"Searched in:\n%s", "Procurado em:\n%s"},
	"nothing_found":    {"No game found there. Type the path and press Find again.", "Nenhum jogo encontrado. Digite o caminho e clique em Procurar de novo."},
	"registered_as":    {"already registered as %q", "já cadastrado como %q"},
	"backup_dir":       {"Backup folder", "Pasta de backups"},
	"backup_dir_fixed": {"Fixed folder of archivum; Cloudsync works on it.", "Pasta fixa do archivum; o Cloudsync trabalha nela."},
	"copy_dir":         {"Copy folder (optional)", "Pasta de cópia (opcional)"},
	"copy_dir_none":    {"none (leave empty to turn it off)", "nenhuma (deixe vazio para desligar)"},
	"copy_dir_hint": {"Folder for third-party sync services (Google Drive, Syncthing and others) or for an additional safety copy. archivum only copies backups into it; uploading and syncing are handled by the service you choose.",
		"Pasta destinada à sincronização por serviços de terceiros (Google Drive, Syncthing, entre outros) ou a uma cópia de segurança adicional. O archivum apenas copia os backups para ela; o envio e a sincronização ficam a cargo do serviço escolhido."},
	"copy_dir_import": {"Import backups from it", "Importar backups dela"},
	"size_copy_dir":   {"Copy folder", "Pasta de cópia"},
	"keep":            {"Keep manual", "Manter manuais"},
	"keep_auto":       {"Keep automatic", "Manter automáticos"},
	"retention_days":  {"Keep for (days)", "Guardar por (dias)"},
	"retention_days_hint": {"Backups older than this are deleted. The keep counts above become the minimum: the newest ones of each kind always stay, so a long break from the game never removes every backup.",
		"Backups mais antigos que isso são apagados. As quantidades acima viram o mínimo: os mais novos de cada tipo sempre ficam, então uma pausa longa no jogo nunca apaga todos os backups."},
	"days_off_hint":   {"0 = off", "0 = desligado"},
	"trash_days":      {"Addon trash", "Lixeira de addons"},
	"trash_days_hint": {"Uninstalled and replaced addons stay in archivum's trash so you can undo. After this many days they are deleted for good.", "Addons desinstalados e substituídos ficam na lixeira do archivum para você poder desfazer. Depois desse número de dias eles são apagados de vez."},
	"save":            {"Save", "Salvar"},
	"nothing_changed": {"Nothing changed.", "Nada mudou."},

	// Wails window (internal/wui)
	"nav_addons":                 {"Addons", "Addons"},
	"lang_switch":                {"Mudar para português", "Switch to English"},
	"side_my_games":              {"My games", "Meus jogos"},
	"side_add_game":              {"Add game", "Adicionar"},
	"detected_games":             {"Detected games", "Jogos detectados"},
	"details":                    {"Details", "Detalhes"},
	"hide":                       {"Hide", "Recolher"},
	"no_games_add":               {"Open \"Add game\" on the left and pick your Wow.exe, or let archivum find it.", "Abra \"Adicionar\" à esquerda e escolha o seu Wow.exe, ou deixe o archivum encontrar."},
	"card_backups":               {"%d backups", "%d backups"},
	"card_last":                  {"last manual backup: %s", "último backup manual: %s"},
	"launch_bnet":                {"Open Battle.net", "Abrir Battle.net"},
	"path_empty":                 {"Type or choose the path first.", "Digite ou escolha o caminho antes."},
	"addons_game":                {"Game", "Jogo"},
	"side_install":               {"Install", "Instalar"},
	"side_queue":                 {"Queue", "Fila"},
	"queue_hint":                 {"Every addon change (install, update, match the backup, uninstall) goes through this queue. With the game closed it runs right away; with the game open it waits and runs the moment the game closes, right after the game-exit backup.", "Toda mudança de addon (instalar, atualizar, igualar ao backup, desinstalar) passa por esta fila. Com o jogo fechado ela roda na hora; com o jogo aberto ela espera e roda assim que o jogo fecha, logo depois do backup de saída."},
	"queue_empty":                {"Nothing in the queue.", "Nada na fila."},
	"queue_run":                  {"Run now", "Executar agora"},
	"queue_remove":               {"Remove from queue", "Tirar da fila"},
	"queue_remove_ask":           {"Remove %s from the queue? Nothing installed changes.", "Tirar %s da fila? Nada do que está instalado muda."},
	"queue_replaces":             {"Replaces installed folders (confirmed)", "Substitui pastas instaladas (confirmado)"},
	"queue_failed":               {"Last attempt failed: %s", "A última tentativa falhou: %s"},
	"queue_ask":                  {"The game %s is open, so this goes to the queue and runs as soon as the game closes. It was checked:", "O jogo %s está aberto, então isto vai para a fila e roda assim que o jogo fechar. Foi conferido:"},
	"queue_confirm":              {"Add to queue", "Pôr na fila"},
	"queue_status_running":       {"Working on the queue now...", "Processando a fila agora..."},
	"queue_status_game":          {"The game is open (pid %d): the queue runs the moment it closes, right after the game-exit backup.", "O jogo está aberto (pid %d): a fila roda assim que ele fechar, logo depois do backup de saída."},
	"queue_state_running":        {"in progress", "em andamento"},
	"queue_state_waiting":        {"waiting", "aguardando"},
	"queue_download":             {"Downloaded from CurseForge when it runs", "Baixado do CurseForge na hora de executar"},
	"queue_zip":                  {"Zip: %s", "Zip: %s"},
	"queue_folders":              {"Folders: %s", "Pastas: %s"},
	"queue_history":              {"Done recently", "Concluídos recentemente"},
	"queue_rec_installed":        {"Installed: %s", "Instalado: %s"},
	"queue_rec_moved":            {"Moved to archivum's trash: %s", "Movido para a lixeira do archivum: %s"},
	"queue_rec_failed":           {"Failed: %s", "Falhou: %s"},
	"queue_rec_took":             {"%s, took %s s", "%s, levou %s s"},
	"queue_log":                  {"Log of the last run (%s)", "Registro da última execução (%s)"},
	"queue_started":              {"Queued. The queue is running now: Addons > Queue shows each step.", "Na fila. A fila está rodando agora: Addons > Fila mostra cada passo."},
	"queue_waiting":              {"Queued. The game is open: it runs the moment the game closes.", "Na fila. O jogo está aberto: roda assim que o jogo fechar."},
	"qkind_install":              {"Install", "Instalar"},
	"qkind_update":               {"Update", "Atualizar"},
	"qkind_backup":               {"Match backup", "Igualar ao backup"},
	"qkind_uninstall":            {"Uninstall", "Desinstalar"},
	"addons_update_all":          {"Update all (%d)", "Atualizar todos (%d)"},
	"addons_update_all_ask":      {"Update these %d addons? They go to the queue: each newest file is downloaded from CurseForge and checked, then installed; replaced folders go to archivum's trash.", "Atualizar estes %d addons? Vão para a fila: cada arquivo mais novo é baixado do CurseForge e conferido, depois instalado; as pastas substituídas vão para a lixeira do archivum."},
	"addons_match_all":           {"Match the backup (%d)", "Igualar ao backup (%d)"},
	"addons_match_all_ask":       {"Put back the versions of your newest backup (%s) for these %d addons? They go to the queue: each file is downloaded from CurseForge and checked; replaced folders go to archivum's trash.", "Voltar para as versões do seu backup mais recente (%s) nestes %d addons? Vão para a fila: cada arquivo é baixado do CurseForge e conferido; as pastas substituídas vão para a lixeira do archivum."},
	"addons_check_summary":       {"%d addon(s) differ from the newest backup, %d can be matched. %d not tied to CurseForge.", "%d addon(s) diferente(s) do backup mais recente, %d dá(ão) para igualar. %d sem vínculo com o CurseForge."},
	"addon_installed_ver":        {"Installed (AddOns folder): %s", "Instalada (pasta AddOns): %s"},
	"addon_backup_same":          {"Same version as the newest backup", "Mesma versão do backup mais recente"},
	"addon_backup_differs":       {"Newest backup has %s", "O backup mais recente tem a %s"},
	"addon_backup_nofile":        {"That version wasn't found on CurseForge (archivum looks among the project's newest files).", "Essa versão não foi encontrada no CurseForge (o archivum procura entre os arquivos mais novos do projeto)."},
	"addon_backup_absent":        {"Not in the newest backup", "Não está no backup mais recente"},
	"addon_match":                {"Match backup", "Igualar ao backup"},
	"addon_match_title":          {"Match the backup", "Igualar ao backup"},
	"addon_match_ask":            {"Install the backup's version of %s? It goes to the queue: %s is downloaded from CurseForge and checked; the current folders go to archivum's trash.", "Instalar a versão do backup de %s? Vai para a fila: %s é baixado do CurseForge e conferido; as pastas atuais vão para a lixeira do archivum."},
	"addon_match_missing":        {"Install the backup's version", "Instalar a versão do backup"},
	"addon_match_missing_ask":    {"Install %s %s, the version the backup lists? It goes to the queue: archivum looks for that file on CurseForge, downloads and checks it.", "Instalar %s %s, a versão que o backup lista? Vai para a fila: o archivum procura esse arquivo no CurseForge, baixa e confere."},
	"addon_needs_link":           {"archivum can't tie this addon to a CurseForge page, so it can't look for its updates or find the backup's version. Link it once: paste its Project ID.", "O archivum não consegue ligar este addon a uma página do CurseForge, então não procura atualizações nem acha a versão do backup. Vincule uma vez: cole o Project ID dele."},
	"addons_needs_link_notice":   {"%d addon(s) aren't tied to a CurseForge page: no update check and no backup match for them. Link them once and archivum does the rest.", "%d addon(s) sem vínculo com uma página do CurseForge: sem busca de atualização e sem igualar ao backup para eles. Vincule uma vez e o archivum faz o resto."},
	"addons_link_now":            {"Link now...", "Vincular agora..."},
	"addon_link_step":            {"Link to CurseForge (%d of %d)", "Vincular ao CurseForge (%d de %d)"},
	"addon_link_skip_hint":       {"Leave it empty to skip this one; Cancel stops.", "Deixe vazio para pular este; Cancelar para."},
	"addon_link_search":          {"Search on CurseForge", "Procurar no CurseForge"},
	"side_manage":                {"Manage", "Gerenciar"},
	"side_diff":                  {"Differences", "Divergências"},
	"install_hint":               {"Easiest way: turn on Settings > Addons > CurseForge links, then click Install on the addon's CurseForge page. You can also paste a CurseForge download link here or choose an addon .zip. archivum checks the file before installing and keeps the replaced version in its trash.", "Jeito mais fácil: ligue Configurações > Addons > Links do CurseForge e clique em Instalar na página do addon no CurseForge. Você também pode colar aqui um link de download do CurseForge ou escolher o .zip do addon. O archivum confere o arquivo antes de instalar e guarda a versão substituída na lixeira."},
	"zip_placeholder":            {"addon .zip or CurseForge download link", "addon .zip ou link de download do CurseForge"},
	"zip_empty":                  {"Choose the addon .zip or paste a download link first.", "Escolha o .zip do addon ou cole um link de download antes."},
	"downloading":                {"Downloading %s...", "Baixando %s..."},
	"browse_zip":                 {"Choose .zip...", "Escolher .zip..."},
	"addons_alert":               {"Addons need a look: differences with the newest backup, updates or changes in the queue", "Addons pedem atenção: divergências com o backup mais recente, atualizações ou mudanças na fila"},
	"badge_diff":                 {"%d difference(s) with the newest backup: %d missing, %d extra", "%d divergência(s) com o backup mais recente: %d faltando, %d a mais"},
	"badge_queue":                {"%d addon change(s) waiting in the queue", "%d mudança(s) de addon esperando na fila"},
	"tray_tooltip":               {"WoW addons and settings", "Addons e configurações do WoW"},
	"tray_show":                  {"Show archivum", "Mostrar o archivum"},
	"tray_quit":                  {"Quit", "Sair"},
	"tray_check":                 {"Check for updates", "Procurar atualizações"},
	"tray_pause":                 {"Pause sync", "Pausar sincronização"},
	"notify_sync_title":          {"archivum sync", "Sincronização do archivum"},
	"notify_downloaded":          {"%d new backup(s) from other PCs downloaded. Nothing was restored: pick one in the game's card to apply it.", "%d backup(s) novo(s) de outros PCs baixado(s). Nada foi restaurado: escolha um no cartão do jogo para aplicar."},
	"notify_conflicts":           {"%d remote backup(s) have the name of a local one but other content; the local copy was kept.", "%d backup(s) remoto(s) têm o nome de um local mas outro conteúdo; a cópia local foi mantida."},
	"notify_sync_failed":         {"Sync failed: %s", "A sincronização falhou: %s"},
	"notify_no_remote":           {"No sync remote is set, nothing to check.", "Nenhum destino de sincronização configurado, nada a conferir."},
	"notify_up_to_date":          {"Up to date: no new backups from other PCs (%d sent).", "Tudo em dia: nenhum backup novo de outros PCs (%d enviado(s))."},
	"sync_auto":                  {"Automatic sync", "Sincronização automática"},
	"sync_auto_hint":             {"While archivum runs in the tray it sends new backups to Cloudsync and downloads the ones made on your other PCs, every interval and right after the game closes (after a game-exit backup). It never restores anything by itself, and it does nothing while the game is running.", "Enquanto o archivum roda na bandeja ele envia os backups novos para o Cloudsync e baixa os feitos nos seus outros PCs, a cada intervalo e logo depois que o jogo fecha (após um backup de saída). Ele nunca restaura nada sozinho e não faz nada enquanto o jogo está aberto."},
	"sync_interval":              {"Interval (minutes, 5 to 1440)", "Intervalo (minutos, de 5 a 1440)"},
	"sync_pause_label":           {"Pause automatic sync", "Pausar a sincronização automática"},
	"sync_last":                  {"Last automatic sync: %s", "Última sincronização automática: %s"},
	"sync_never":                 {"No automatic sync yet in this session.", "Nenhuma sincronização automática nesta sessão ainda."},
	"sync_game_running":          {"The game is running: automatic sync waits until it closes.", "O jogo está aberto: a sincronização automática espera ele fechar."},
	"sync_needs_cloud":           {"Automatic sync only works with a Cloudsync remote. The current remote is a synced folder: it is synced only when you click below.", "A sincronização automática só funciona com o Cloudsync como destino. O destino atual é uma pasta sincronizada: ela só é sincronizada quando você clica abaixo."},
	"sync_no_remote":             {"No sync remote yet. Sign in under Cloudsync and set it as the remote (archivum remote set cloud).", "Ainda sem destino de sincronização. Entre na sua conta em Cloudsync e defina-a como destino (archivum remote set cloud)."},
	"sync_now":                   {"Sync now", "Sincronizar agora"},
	"app_update":                 {"archivum updates", "Atualizações do archivum"},
	"app_update_hint":            {"Asks the archivum update server whether a newer version exists. Updating downloads it, checks its size and SHA-256 and replaces this program; restart archivum afterwards. The tray's \"Check for updates\" also looks for a new version.", "Pergunta ao servidor de atualizações do archivum se existe uma versão mais nova. Atualizar baixa a versão, confere o tamanho e o SHA-256 e substitui este programa; depois reinicie o archivum. O \"Procurar atualizações\" da bandeja também procura uma versão nova."},
	"app_update_check":           {"Check for a new version", "Procurar nova versão"},
	"app_update_current":         {"This version: %s", "Esta versão: %s"},
	"app_update_latest":          {"Latest release: %s", "Versão mais recente: %s"},
	"app_update_uptodate":        {"archivum is up to date.", "O archivum está atualizado."},
	"app_update_dev":             {"Development build (from source): update it with git.", "Versão de desenvolvimento (do código-fonte): atualize pelo git."},
	"app_update_noasset":         {"A new version exists, but there is no ready-made binary for this system.", "Existe uma versão nova, mas não há um binário pronto para este sistema."},
	"app_update_install":         {"Update to %s", "Atualizar para %s"},
	"app_update_ask":             {"Download archivum %s, check it and replace this program? Restart archivum afterwards to use it.", "Baixar o archivum %s, conferir e substituir este programa? Depois reinicie o archivum para usar a versão nova."},
	"notify_app_update_title":    {"New archivum version", "Nova versão do archivum"},
	"notify_app_update":          {"archivum %s is available (you have %s). Update it in Settings > General.", "O archivum %s está disponível (você tem a %s). Atualize em Configurações > Geral."},
	"sync_result":                {"Sent %d, downloaded %d, conflicts %d.", "Enviados %d, baixados %d, conflitos %d."},
	"notify_exit_title":          {"Game closed", "Jogo fechado"},
	"notify_exit_failed":         {"Game-exit backup of %s failed: %s", "O backup de saída de %s falhou: %s"},
	"notify_queue_title":         {"Addon queue", "Fila de addons"},
	"notify_queue_done":          {"%s: %d addon change(s) done, %d failed (failed ones stay in the queue).", "%s: %d mudança(s) de addon concluída(s), %d com falha (as com falha ficam na fila)."},
	"install_check":              {"Check and install...", "Conferir e instalar..."},
	"install_title":              {"Install addon", "Instalar addon"},
	"install_ask":                {"Install into %s? The zip was checked:", "Instalar em %s? O zip foi conferido:"},
	"install_confirm":            {"Install", "Instalar"},
	"version_title":              {"Made for another game version", "Feito para outra versão do jogo"},
	"version_ask":                {"This addon says it is made for another version of the game, so it may not work or may cause errors. Install it anyway?", "Este addon diz que foi feito para outra versão do jogo, então pode não funcionar ou causar erros. Instalar mesmo assim?"},
	"install_anyway":             {"Install anyway", "Instalar mesmo assim"},
	"uninstall_title":            {"Uninstall addon", "Desinstalar addon"},
	"uninstall_ask":              {"Uninstall %s? It goes to the queue (now, or when the game closes) and then to archivum's trash, so you can undo. Its saved settings are kept.", "Desinstalar %s? Vai para a fila (agora, ou quando o jogo fechar) e depois para a lixeira do archivum, então dá para desfazer. As configurações salvas dele são mantidas."},
	"blocked_addons":             {"The game is running (pid %d). Quit it before changing addons.", "O jogo está aberto (pid %d). Feche-o antes de mexer nos addons."},
	"addons_check_updates":       {"Check for updates", "Procurar atualizações"},
	"addons_updates_hint":        {"archivum reads each addon's version from its folder in AddOns and compares it with the newest release on CurseForge for this game's version and with your newest backup. Addons archivum can't tie to a CurseForge page can be linked by hand.", "O archivum lê a versão de cada addon na pasta dele em AddOns e compara com a versão mais nova no CurseForge para a versão deste jogo e com o seu backup mais recente. Addons que o archivum não consegue ligar a uma página do CurseForge podem ser vinculados à mão."},
	"addons_updates_found":       {"Updates: %d available, %d maybe.", "Atualizações: %d disponível(is), %d talvez."},
	"addons_updates_none":        {"No addon updates found.", "Nenhuma atualização de addon encontrada."},
	"addon_update_available":     {"Update available: %s (%s)", "Atualização disponível: %s (%s)"},
	"addon_update_maybe":         {"Newest on CurseForge: %s (%s). archivum can't tell which file you have.", "Mais nova no CurseForge: %s (%s). O archivum não sabe qual arquivo você tem."},
	"addon_up_to_date":           {"Up to date (%s)", "Em dia (%s)"},
	"addon_no_file":              {"CurseForge has no release for this game version.", "O CurseForge não tem versão para esta versão do jogo."},
	"addon_check_failed":         {"Couldn't check on CurseForge: %s", "Não deu para consultar o CurseForge: %s"},
	"addon_not_checked":          {"Not checked yet: use Check for updates.", "Ainda não consultado: use Procurar atualizações."},
	"addon_unlinked":             {"No CurseForge link: archivum doesn't know this addon's project.", "Sem vínculo com o CurseForge: o archivum não sabe qual é o projeto deste addon."},
	"addon_linked_by_you":        {"Linked by you to CurseForge project %d.", "Vinculado por você ao projeto %d do CurseForge."},
	"addon_link":                 {"Link to CurseForge...", "Vincular ao CurseForge..."},
	"addon_unlink":               {"Remove link", "Remover vínculo"},
	"addon_link_title":           {"Link to CurseForge", "Vincular ao CurseForge"},
	"addon_link_ask":             {"Paste the addon's Project ID (shown on its CurseForge page, under About this Project) or a CurseForge download link for %s.", "Cole o Project ID do addon (aparece na página dele no CurseForge, em About this Project) ou um link de download do CurseForge para %s."},
	"addon_link_confirm":         {"Link", "Vincular"},
	"addon_update_title":         {"Update addon", "Atualizar addon"},
	"addon_update_ask":           {"Update %s to %s? It goes to the queue: the file is downloaded from CurseForge and checked, then installed; the old folders go to archivum's trash.", "Atualizar %s para %s? Vai para a fila: o arquivo é baixado do CurseForge e conferido, depois instalado; as pastas antigas vão para a lixeira do archivum."},
	"addon_update_queue_ask":     {"The game is open: update %s to %s when it closes? It goes to the queue; the file is downloaded and checked when the game closes.", "O jogo está aberto: atualizar %s para %s quando ele fechar? Vai para a fila; o arquivo é baixado e conferido quando o jogo fechar."},
	"badge_updates":              {"%d addon update(s) available", "%d atualização(ões) de addon disponível(is)"},
	"notify_addon_updates_title": {"Addon updates", "Atualizações de addons"},
	"notify_addon_updates":       {"%d addon update(s) available. See Addons > Manage.", "%d atualização(ões) de addon disponível(is). Veja em Addons > Gerenciar."},
	"installed_count":            {"%d addons installed", "%d addons instalados"},
	"addon_author":               {"Author: %s", "Autor: %s"},
	"addon_folders_list":         {"Folders: %s", "Pastas: %s"},
	"addon_source_cf":            {"Installed by archivum from CurseForge (file %d) on %s", "Instalado pelo archivum do CurseForge (arquivo %d) em %s"},
	"addon_source_zip":           {"Installed by archivum from %s on %s", "Instalado pelo archivum a partir de %s em %s"},
	"addon_version":              {"Version: %s", "Versão: %s"},
	"addon_installed_for":        {"Installed for: %s", "Instalado para: %s"},
	"addon_file_updated":         {"CurseForge file: %s, updated on %s", "Arquivo do CurseForge: %s, atualizado em %s"},
	"addon_made_for":             {"Made for WoW %s", "Feito para o WoW %s"},
	"uninstall":                  {"Uninstall", "Desinstalar"},
	"update":                     {"Update", "Atualizar"},
	"side_general":               {"General", "Geral"},
	"side_collapse":              {"Collapse the side menu", "Recolher o menu lateral"},
	"side_expand":                {"Expand the side menu", "Expandir o menu lateral"},
	"language":                   {"Language", "Idioma"},
	"theme":                      {"Theme", "Tema"},
	"theme_hint":                 {"Colors of the window. The layout stays the same; the choice goes to your Cloudsync account with the other settings.", "Cores da janela. O layout continua o mesmo; a escolha vai para a sua conta do Cloudsync junto com as outras configurações."},
	"theme_dark":                 {"Dark", "Escuro"},
	"theme_light":                {"Light", "Claro"},
	"theme_classic":              {"Classic", "Clássico"},
	"theme_retail":               {"Retail", "Retail"},
	"theme_forever":              {"Forever", "Forever"},
	"theme_default":              {"default", "padrão"},
	"autostart":                  {"Start with the system", "Iniciar com o sistema"},
	"autostart_label":            {"Start archivum when I log in (it starts hidden in the system tray)", "Abrir o archivum quando eu entrar no sistema (ele começa escondido na bandeja)"},
	"autostart_hint":             {"Closing the window keeps archivum running in the system tray; use Quit in the tray menu to exit. On GNOME the tray icon needs the AppIndicator extension.", "Fechar a janela deixa o archivum rodando na bandeja do sistema; para sair use Sair no menu da bandeja. No GNOME o ícone da bandeja precisa da extensão AppIndicator."},
	"autostart_on":               {"archivum will start with the system (%s).", "O archivum vai iniciar com o sistema (%s)."},
	"autostart_off":              {"archivum will no longer start with the system.", "O archivum não vai mais iniciar com o sistema."},
	"autostart_unsupported":      {"Not available in this window.", "Não disponível nesta janela."},
	"side_cloudsync":             {"Cloudsync", "Cloudsync"},
	"side_addons_settings":       {"Addons", "Addons"},
	"cf_links":                   {"CurseForge links", "Links do CurseForge"},
	"cf_links_hint":              {"With this on, the Install button on the CurseForge site sends the addon straight to archivum: it downloads it and asks before installing (if the game is open, it waits in the queue). Turn it off to give the links back to the CurseForge app.", "Com isto ligado, o botão Instalar do site do CurseForge manda o addon direto para o archivum: ele baixa e pergunta antes de instalar (com o jogo aberto, espera na fila). Desligue para devolver os links ao aplicativo do CurseForge."},
	"cf_links_label":             {"Open CurseForge links in archivum", "Abrir os links do CurseForge no archivum"},
	"cf_links_current":           {"Links open with: %s", "Os links abrem com: %s"},
	"cf_links_none":              {"nothing set for this user", "nada definido para este usuário"},
	"cf_links_report":            {"Each received link is shown in the output panel. If an install from a link fails, include that line when you report it.", "Cada link recebido aparece no painel de saída. Se uma instalação por link falhar, mande essa linha junto ao relatar."},
	"link_received":              {"CurseForge link received: %s", "Link do CurseForge recebido: %s"},
	"origin_filter":              {"Show backups from", "Mostrar backups de"},
	"origin_all":                 {"all PCs", "todos os PCs"},
	"origin_here":                {"this PC", "este PC"},
	"origin_from":                {"from %s", "de %s"},
	"cloud_intro":                {"Account on an archivum-cloudsync server (yours or a shared one). Backups are encrypted on this PC with a key made from your password; the server can't read them. Automatic sync settings are under General.", "Conta num servidor archivum-cloudsync (seu ou compartilhado). Os backups são criptografados neste PC com uma chave gerada da sua senha; o servidor não consegue lê-los. A sincronização automática se configura em Geral."},
	"cloud_mode_signin":          {"I have an account", "Já tenho conta"},
	"cloud_mode_signup":          {"Create an account", "Criar conta"},
	"cloud_server":               {"Server", "Servidor"},
	"cloud_username":             {"Username", "Usuário"},
	"cloud_password":             {"Password", "Senha"},
	"cloud_password_again":       {"Password again", "Senha de novo"},
	"cloud_device":               {"Name of this PC", "Nome deste PC"},
	"cloud_device_hint":          {"Cloudsync shows this PC under the name set in Settings > This PC.", "O Cloudsync mostra este PC com o nome definido em Configurações > Este PC."},
	"cloud_device_change":        {"Change name...", "Mudar nome..."},
	"cloud_email":                {"E-mail (optional)", "E-mail (opcional)"},
	"cloud_invite":               {"Invite code (if the server asks)", "Código de convite (se o servidor pedir)"},
	"cloud_signin":               {"Sign in", "Entrar"},
	"cloud_signup":               {"Create account", "Criar conta"},
	"cloud_pw_mismatch":          {"The two passwords differ.", "As duas senhas não são iguais."},
	"cloud_need_user_pw":         {"Type the username and the password.", "Digite o usuário e a senha."},
	"cloud_already":              {"Already signed in as %s on %s; sign out first.", "Já conectado como %s em %s; saia primeiro."},
	"cloud_signed_in":            {"Signed in as %s on %s.", "Conectado como %s em %s."},
	"cloud_signed_out":           {"Signed out of %s.", "Saiu de %s."},
	"cloud_signed_out_local":     {"Signed out on this PC; the server could not be told (%s).", "Saiu neste PC; não deu para avisar o servidor (%s)."},
	"cloud_signed_as":            {"Signed in as %s", "Conectado como %s"},
	"cloud_since":                {"on %s since %s", "em %s desde %s"},
	"cloud_storage":              {"Storage: %s of %s, %d backup(s)", "Espaço: %s de %s, %d backup(s)"},
	"cloud_offline":              {"Could not reach the account: %s", "Não deu para acessar a conta: %s"},
	"cloud_devices":              {"Sessions (signed-in PCs)", "Sessões (PCs conectados)"},
	"cloud_this_pc":              {"this PC", "este PC"},
	"cloud_last_used":            {"last used %s", "último uso %s"},
	"cloud_signout":              {"Sign out", "Sair"},
	"cloud_signout_ask":          {"Sign this PC out of %s? You'll need the password to sign in again.", "Desconectar este PC de %s? Para entrar de novo será preciso a senha."},
	"cloud_remove_device":        {"Sign out", "Desconectar"},
	"cloud_remove_ask":           {"Sign %s out? That PC will need the password to sign in again.", "Desconectar %s? Aquele PC vai precisar da senha para entrar de novo."},
	"cloud_device_removed":       {"Device %s signed out.", "Dispositivo %s desconectado."},
	"side_device":                {"This PC", "Este PC"},
	"device_intro":               {"How this install is known to sync: every backup it sends carries this id, so the other PCs can tell where a backup came from. The name and comment are yours to change; the id stays.", "Como esta instalação aparece na sincronização: cada backup que ela envia leva este id, assim os outros PCs sabem de onde veio o backup. Nome e comentário você muda à vontade; o id não muda."},
	"device_name":                {"Name", "Nome"},
	"device_comment":             {"Comment", "Comentário"},
	"device_comment_hint":        {"e.g. \"notebook, raids only\"", "ex.: \"notebook, só raide\""},
	"device_id":                  {"Id: %s", "Id: %s"},
	"device_need_name":           {"The name can't be empty.", "O nome não pode ficar vazio."},
	"device_account":             {"PCs in the Cloudsync account", "PCs na conta Cloudsync"},
	"device_account_hint":        {"Every PC that ever sent a backup or signed in. Forget removes a PC from this list only; its backups stay.", "Todo PC que já enviou backup ou entrou na conta. Esquecer só tira o PC desta lista; os backups dele ficam."},
	"device_not_cloud":           {"With Cloudsync as the remote, the PCs of the account are listed here.", "Com o Cloudsync como remoto, os PCs da conta aparecem aqui."},
	"device_seen":                {"last seen %s", "visto por último %s"},
	"device_backups":             {"%d backups", "%d backups"},
	"device_legacy":              {"%d backups from before device ids (no PC known).", "%d backups de antes dos ids de dispositivo (PC desconhecido)."},
	"device_forget":              {"Forget", "Esquecer"},
	"settings_push":              {"Save settings to the account", "Salvar configurações na conta"},
	"settings_pull":              {"Apply the account's settings", "Aplicar configurações da conta"},
	"device_adopt":               {"This PC is this one", "Este PC é este"},
	"device_adopt_ask":           {"Use %s's identity and settings here (e.g. after reinstalling)? This PC takes its id, name, backup folder and games (paths checked again); new backups count as that PC's.", "Usar aqui a identidade e as configurações de %s (por exemplo, depois de reinstalar)? Este PC assume o id, o nome, a pasta de backups e os jogos dele (caminhos conferidos de novo); os backups novos contam como daquele PC."},
	"device_forget_ask":          {"Remove %s from the account's PC list? Its backups stay. If that PC sends a backup again, it comes back.", "Tirar %s da lista de PCs da conta? Os backups dele ficam. Se aquele PC enviar backup de novo, ele volta à lista."},
	"cloud_recovery_title":       {"Your recovery key", "Sua chave de recuperação"},
	"cloud_recovery_text":        {"Write this key down and keep it somewhere safe. It is shown only now. If you forget your password, only this key can unlock your cloud backups; nobody else can, not even the server's admin.", "Anote esta chave e guarde num lugar seguro. Ela só aparece agora. Se você esquecer a senha, só ela abre seus backups na nuvem; ninguém mais consegue, nem o administrador do servidor."},
	"cloud_recovery_ok":          {"I wrote it down", "Já anotei"},
	"language_hint":              {"The flag at the top right switches the language at once; it is saved.", "A bandeira no alto à direita troca o idioma na hora; a escolha fica salva."},
	"sizes":                      {"Disk usage", "Uso de disco"},
	"size_backups_total":         {"Backups (all)", "Backups (todos)"},
	"size_backups_flavor":        {"Backups of %s", "Backups de %s"},
	"size_wtf":                   {"%s: settings", "%s: configurações"},
	"size_addons":                {"%s: addons", "%s: addons"},
	"measure":                    {"Measure", "Medir"},
	"launcher_cmd":               {"Launcher command", "Comando do launcher"},
	"launcher_hint":              {"Opens Battle.net (press Play there). Edit the command if yours differs; empty = detect again.", "Abre o Battle.net (clique em Jogar lá). Edite o comando se o seu for outro; vazio = detectar de novo."},
	"launcher_own":               {"your own command", "comando seu"},
	"launcher_detected":          {"detected: %s", "detectado: %s"},
	"launcher_none":              {"Nothing detected (Lutris on Linux, Battle.net.exe on Windows): type the command that opens Battle.net.", "Nada detectado (Lutris no Linux, Battle.net.exe no Windows): digite o comando que abre o Battle.net."},
	"launcher_started":           {"Battle.net is opening; press Play there.", "O Battle.net está abrindo; clique em Jogar lá."},
	"blocked_launch":             {"The game is already running (pid %d).", "O jogo já está aberto (pid %d)."},
}

// All returns the whole catalog in lang (for the web view, which formats
// the %d/%s verbs itself).
func All(lang string) map[string]string {
	out := make(map[string]string, len(catalog))
	for k := range catalog {
		out[k] = T(lang, k)
	}
	return out
}
