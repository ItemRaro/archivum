// archivum site: shared settings + language switch (vanilla JS, no
// libraries). pt-BR texts live in the HTML; English ones here.
"use strict";

// ---- settings ------------------------------------------------------------
// Public update server (same one the installers and the app use).
const RELEASES = "https://releases.archivum.occuria.com.br/updates/v1/archivum";
// Source code (git) link; empty = the code buttons stay hidden.
const REPO_URL = "https://shiva.ddns.net/aerona-bot/archivum";

const EN = {
  "nav.download": "Download", "nav.docs": "Docs", "nav.repo": "Code", "foot.docs": "Documentation",
  "hero.beta": "Open beta",
  "hero.lead": "Backs up your World of Warcraft settings (the WTF folder: keybinds, macros, addon data), restores them when something breaks, brings them to your other PCs and looks after your addons.",
  "cta.download": "Download", "cta.docs": "How to use", "cta.repo": "Source code",
  "hero.os": "Linux (x86-64) and Windows 10/11. No account needed.",
  "dl.title": "Download",
  "dl.loading": "Looking up the newest version…",
  "dl.latest": "Newest version: {v}",
  "dl.offline": "Couldn't reach the update server right now; the commands below still work.",
  "dl.yours": "your system",
  "dl.win.req": "Windows 10 or 11, 64-bit",
  "dl.win.how": "Installer: in PowerShell (no admin), paste:",
  "dl.win.note": "Installs into %LOCALAPPDATA%\\Programs\\archivum with a Start menu entry and an entry in Settings > Apps. Running it again updates.",
  "dl.win.file": "Download archivum.exe",
  "dl.win.plain": "No install needed: save the .exe anywhere and open it. The window uses WebView2, which Windows 10/11 already have.",
  "dl.lin.req": "x86-64, GTK 3 and WebKitGTK 4.1",
  "dl.lin.how": "Installer: in a terminal (no sudo), paste:",
  "dl.lin.note": "Installs into ~/.local/bin with an app menu entry. Needs curl and python3. Running it again updates.",
  "dl.lin.file": "Download the binary",
  "dl.copy": "Copy", "dl.copied": "Copied",
  "dl.sums": "Files and SHA-256",
  "dl.update": "Once installed, the app tells you when a new version is out (Settings > General installs it).",
  "start.title": "Getting started",
  "s1.t": "Add your game", "s1.d": "Games > Add game > Find (or pick your Wow.exe) > Add.",
  "s2.t": "Make a backup", "s2.d": "Back up now on the game's card. With the tray app, closing the game makes one too.",
  "s3.t": "Restore when needed", "s3.d": "Details > pick a backup > Restore. You see what changes first, and a safety backup lets you undo.",
  "s4.t": "Sync your PCs", "s4.d": "Settings > Cloudsync: sign in on each PC. Backups travel encrypted; nothing is restored on its own.",
  "start.more": "Full documentation",
  "features.title": "What it does",
  "f1.t": "Backups you can trust",
  "f1.d": "Plain .tar.gz copies of WTF. Restore everything, one character or one addon, always with a preview and an undo.",
  "f2.t": "The same setup on every PC",
  "f2.d": "archivum Cloudsync (end-to-end encrypted, self-hostable) or any synced folder.",
  "f3.t": "Addons under control",
  "f3.d": "See what is missing or outdated, install from a zip or a CurseForge link, uninstall to a trash.",
  "f4.t": "Game first",
  "f4.d": "While the game runs, archivum doesn't touch your files; requests wait in a queue until you quit.",
  "shots.title": "Screens", "shots.games": "Games", "shots.addons": "Addons", "shots.settings": "Settings",
  "foot.made": "archivum is an independent project. World of Warcraft is a registered trademark of Blizzard Entertainment, which has no connection with this project.",
  "docs.menu": "Pages", "docs.loading": "Loading…", "docs.missing": "Page not found.",
  "docs.installation": "Installation", "docs.gui": "The window", "docs.backups": "Backups",
  "docs.restore": "Restoring", "docs.sync": "Sync between PCs", "docs.games-and-flavors": "Games and flavors",
  "docs.cli": "Command line", "docs.roadmap": "Roadmap", "docs.CHANGELOG": "What's new",
  "docs.development": "Development",
};
const PT = {}; // filled from the HTML at start
const PT_EXTRA = {
  "dl.latest": "Versão mais recente: {v}",
  "dl.offline": "Não deu para falar com o servidor de atualizações agora; os comandos abaixo funcionam assim mesmo.",
  "dl.copied": "Copiado",
  "docs.missing": "Página não encontrada.",
  "docs.installation": "Instalação", "docs.gui": "A janela", "docs.backups": "Backups",
  "docs.restore": "Restaurar", "docs.sync": "Sincronizar PCs", "docs.games-and-flavors": "Jogos e versões",
  "docs.cli": "Linha de comando", "docs.roadmap": "Roadmap", "docs.CHANGELOG": "Novidades",
  "docs.development": "Desenvolvimento",
};

const $ = (id) => document.getElementById(id);
let lang = localStorage.getItem("archivum-site-lang") ||
  (/^pt/i.test(navigator.language || "") ? "pt-BR" : "en");
const langHooks = [];

function t(key, vars) {
  const dict = lang === "en" ? EN : PT;
  let s = dict[key] ?? (lang === "en" ? undefined : PT_EXTRA[key]) ?? EN[key] ?? key;
  for (const [k, v] of Object.entries(vars || {})) s = s.replace("{" + k + "}", v);
  return s;
}

function applyTexts() {
  document.documentElement.lang = lang;
  document.querySelectorAll("[data-t]").forEach((el) => { el.textContent = t(el.dataset.t); });
  const other = lang === "en" ? "Português" : "English";
  const flag = $("lang");
  flag.title = other; flag.setAttribute("aria-label", other);
  flag.querySelector("img").src = lang === "en" ? "/assets/flag-br.svg" : "/assets/flag-us.svg";
  langHooks.forEach((f) => f());
}

document.querySelectorAll("[data-t]").forEach((el) => { PT[el.dataset.t] = el.textContent; });
$("lang").addEventListener("click", () => {
  lang = lang === "en" ? "pt-BR" : "en";
  localStorage.setItem("archivum-site-lang", lang);
  applyTexts();
});
if (REPO_URL) {
  document.querySelectorAll(".repo-link").forEach((a) => { a.href = REPO_URL; a.hidden = false; });
}
