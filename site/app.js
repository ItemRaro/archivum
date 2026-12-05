// archivum site: vanilla JS, no libraries. Language switch (pt-BR is the
// HTML default, English below), OS detection for the download button and
// the newest release from the public update server (selfupdate API).
"use strict";

// ---- settings ------------------------------------------------------------
// Public update server (same one the installers and the app use).
const RELEASES = "https://releases.archivum.occuria.com.br/updates/v1/archivum";
// Source code link ("Code on GitHub"); empty = the buttons stay hidden.
const REPO_URL = "";

const EN = {
  "nav.features": "Features", "nav.shots": "Screens", "nav.download": "Download",
  "hero.beta": "Open beta",
  "hero.tagline": "The WoW Addon & Config Manager",
  "hero.lead": "Like the Titan archive under Ulduar, archivum keeps your game's knowledge safe: the WTF folder, with settings, keybinds, macros and the saved data of every addon. It backs it up, puts it back when something breaks, brings it to your other PCs and looks after your addons.",
  "cta.download": "Download", "cta.repo": "Code on GitHub",
  "hero.os": "Linux (x86-64) and Windows 10/11. No account needed.",
  "features.title": "What it does",
  "f1.t": "Backups you can trust",
  "f1.d": "One click makes a plain .tar.gz copy of WTF; with the tray app, closing the game makes one too. Restore everything, one character or one addon, always with a preview and a safety backup you can undo.",
  "f2.t": "The same setup on every PC",
  "f2.d": "Sync through archivum Cloudsync, our end-to-end encrypted server (you can host your own), or any synced folder. Nothing is ever restored on its own.",
  "f3.t": "Addons under control",
  "f3.d": "See what is missing or outdated compared with your backup, install from a zip or a CurseForge link (also the site's Install button) and uninstall to a trash.",
  "f4.t": "Game first",
  "f4.d": "While the game runs, archivum doesn't touch WTF or your addons and does no background work. Whatever you ask for goes into a queue and runs when you quit.",
  "f5.t": "Every WoW flavor",
  "f5.d": "Retail, Classic, Classic Era, WoW Forever, PTR and Beta. On Linux (WoW under Wine/Proton) and Windows.",
  "f6.t": "Your way",
  "f6.d": "English and Brazilian Portuguese, five color themes and a full command line for those who like scripts.",
  "shots.title": "Screens", "shots.games": "Games", "shots.addons": "Addons", "shots.settings": "Settings",
  "dl.title": "Download",
  "dl.loading": "Looking up the newest version…",
  "dl.latest": "Newest version: {v}",
  "dl.offline": "Couldn't reach the update server right now; the commands below still work.",
  "dl.yours": "your system",
  "dl.win.req": "Windows 10 or 11, 64-bit",
  "dl.win.how": "In PowerShell (no admin), paste:",
  "dl.win.note": "Installs into %LOCALAPPDATA%\\Programs\\archivum with a Start menu entry and an entry in Settings > Apps. Running it again updates.",
  "dl.win.file": "Download the .exe",
  "dl.lin.req": "x86-64, GTK 3 and WebKitGTK 4.1",
  "dl.lin.how": "In a terminal (no sudo), paste:",
  "dl.lin.note": "Installs into ~/.local/bin with an app menu entry. Needs curl and python3. Running it again updates.",
  "dl.lin.file": "Download the binary",
  "dl.copy": "Copy", "dl.copied": "Copied",
  "dl.sums": "Files and SHA-256",
  "dl.update": "Once installed, the app tells you when a new version is out (Settings > General installs it).",
  "foot.made": "archivum is an independent project. World of Warcraft is a registered trademark of Blizzard Entertainment, which has no connection with this project.",
  "foot.repo": "Source code",
};
const PT = {}; // filled from the HTML at start
const PT_EXTRA = {
  "dl.latest": "Versão mais recente: {v}",
  "dl.offline": "Não deu para falar com o servidor de atualizações agora; os comandos abaixo funcionam assim mesmo.",
  "dl.copied": "Copiado",
};

let lang = "pt-BR";
let latest = null;
let shot = "games";

const $ = (id) => document.getElementById(id);
function t(key, vars) {
  const dict = lang === "en" ? EN : PT;
  let s = dict[key] ?? PT_EXTRA[key] ?? EN[key] ?? key;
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
  showShot(shot);
  showStatus();
}

function showShot(name) {
  shot = name;
  document.querySelectorAll("[data-shot]").forEach((b) => b.classList.toggle("active", b.dataset.shot === name));
  const img = $("shot");
  img.src = "/assets/gui-" + name + (lang === "en" ? "" : "-pt-BR") + ".png";
  img.alt = t("shots." + name);
}

// ---- downloads -------------------------------------------------------------
function detectOS() {
  const p = (navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || navigator.userAgent;
  if (/win/i.test(p)) return "windows";
  if (/linux|x11/i.test(p) && !/android/i.test(navigator.userAgent)) return "linux";
  return "";
}

function fileURL(name) {
  const a = latest && latest.assets.find((x) => x.name === name);
  // asset URLs are absolute paths on the update server's host
  if (a) return new URL(a.url, RELEASES + "/").href;
  return RELEASES + "/latest/" + name;
}

function showStatus() {
  const st = $("dl-status");
  if (latest) st.textContent = t("dl.latest", { v: latest.version });
  else if (latest === false) st.textContent = t("dl.offline");
  else st.textContent = t("dl.loading");
}

function fillDownloads() {
  $("cmd-win").textContent = "irm " + RELEASES + "/latest/archivum-install.ps1 | iex";
  $("cmd-lin").textContent = "curl -fsSL " + RELEASES + "/latest/archivum-install.sh | bash";
  $("file-win").href = fileURL("archivum-windows-amd64.exe");
  $("file-lin").href = fileURL("archivum-linux-amd64");
  const list = $("assets");
  list.replaceChildren();
  for (const a of (latest && latest.assets) || []) {
    const li = document.createElement("li");
    const link = document.createElement("a");
    link.href = fileURL(a.name); link.textContent = a.name;
    const sum = document.createElement("span");
    sum.textContent = " " + a.sha256;
    li.append(link, sum);
    list.append(li);
  }
  $("ver").textContent = latest ? latest.version : "";
  // A release without an installer script (0.6.0-beta has no .ps1): offer
  // only the direct download for that system.
  const has = (n) => !latest || latest.assets.some((x) => x.name === n);
  for (const [id, asset] of [["cmd-win", "archivum-install.ps1"], ["cmd-lin", "archivum-install.sh"]]) {
    const box = $(id).parentElement;
    box.hidden = !has(asset);
    box.previousElementSibling.hidden = box.hidden; // "paste in ..." line
    box.nextElementSibling.hidden = box.hidden; // what the installer does
  }
  showStatus();
}

async function loadLatest() {
  try {
    const r = await fetch(RELEASES + "/latest", { cache: "no-store" });
    if (!r.ok) throw new Error(r.status);
    const j = await r.json();
    if (!j || !j.version || !Array.isArray(j.assets)) throw new Error("bad answer");
    latest = j;
  } catch {
    latest = false;
  }
  fillDownloads();
}

function copy(btn) {
  const text = $(btn.dataset.copy).textContent;
  const done = () => {
    btn.textContent = t("dl.copied"); btn.classList.add("done");
    setTimeout(() => { btn.textContent = t("dl.copy"); btn.classList.remove("done"); }, 1600);
  };
  if (navigator.clipboard && window.isSecureContext) navigator.clipboard.writeText(text).then(done, () => {});
  else {
    const r = document.createRange(); r.selectNodeContents($(btn.dataset.copy));
    const s = getSelection(); s.removeAllRanges(); s.addRange(r);
    if (document.execCommand("copy")) done();
  }
}

// ---- start -----------------------------------------------------------------
document.querySelectorAll("[data-t]").forEach((el) => { PT[el.dataset.t] = el.textContent; });
const saved = localStorage.getItem("archivum-site-lang");
lang = saved || (/^pt/i.test(navigator.language || "") ? "pt-BR" : "en");

$("lang").addEventListener("click", () => {
  lang = lang === "en" ? "pt-BR" : "en";
  localStorage.setItem("archivum-site-lang", lang);
  applyTexts();
});
document.querySelectorAll("[data-shot]").forEach((b) => b.addEventListener("click", () => showShot(b.dataset.shot)));
document.querySelectorAll(".copy").forEach((b) => b.addEventListener("click", () => copy(b)));

const os = detectOS();
if (os) {
  const card = $("dl-" + os);
  card.classList.add("yours");
  card.querySelector(".tag").hidden = false;
  card.parentElement.prepend(card); // your system first
  $("cta-main").href = "#dl-" + os;
}
if (REPO_URL) {
  $("cta-repo").href = REPO_URL; $("cta-repo").hidden = false;
  $("foot-repo").href = REPO_URL; $("foot-repo-wrap").hidden = false;
}

applyTexts();
fillDownloads();
loadLatest();
