// archivum site, home page: OS detection for the download button and the
// newest release from the public update server (selfupdate API). Shared
// settings and the language switch are in i18n.js.
"use strict";

let latest = null;
let shot = "games";

function showShot(name) {
  shot = name;
  document.querySelectorAll("[data-shot]").forEach((b) => b.classList.toggle("active", b.dataset.shot === name));
  const img = $("shot");
  img.src = "/assets/gui-" + name + (lang === "en" ? "" : "-pt-BR") + ".png";
  img.alt = t("shots." + name);
}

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
  $("inst-win").hidden = !has("archivum-install.ps1");
  $("inst-lin").hidden = !has("archivum-install.sh");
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

langHooks.push(() => showShot(shot), showStatus);
applyTexts();
fillDownloads();
loadLatest();
