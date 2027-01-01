// archivum window: plain JS, no framework, no npm. The Go side is bound by
// Wails v3 as the service wui.App (see api below); every user-visible text comes from the Go
// i18n catalog (the t function), and user data only ever goes into textContent.
"use strict";

const S = {
  lang: "en", texts: {}, version: "",
  tab: "games",
  compact: false,        // side menu collapsed to icons (saved in config)
  side: { games: "home", addons: "manage", settings: "general" },
  open: new Set(),       // expanded game cards
  last: null,            // last action result shown in the output panel
  addonsGame: "",        // game picked on the Addons tab
  addonsBackup: "",      // backup the differences compare with ("" = newest)
  addonOpen: new Set(),  // expanded addon cards
  detection: null,
  pendingLink: "",       // curseforge:// link to put in Addons > Install
  originFilter: {},      // game -> backups shown: "" all, "@here", or a PC name
  queueTimer: 0,         // Queue page refresh while a run goes on
  queueWasRunning: false,
};

// api().Method(args...) calls the bound Go method wui.App.Method through the
// Wails v3 runtime (served by Wails at /wails/runtime.js, sets window.wails).
const APP = "github.com/ItemRaro/archivum/internal/wui.App.";
const api = () => new Proxy({}, {
  get: (_, name) => (...args) => window.wails.Call.ByName(APP + String(name), ...args),
});

// ---- helpers -------------------------------------------------------------

function t(key, ...args) {
  let s = (S.texts[S.lang] || {})[key];
  if (s === undefined) return key;
  let i = 0;
  return s.replace(/%[-+# 0-9.]*([sdqv%])/g, (m, verb) => {
    if (verb === "%") return "%";
    const v = args[i++];
    return verb === "q" ? JSON.stringify(String(v)) : String(v);
  });
}

// el("div.card", {onclick: f, title: "x"}, child, "text", ...)
function el(spec, attrs, ...kids) {
  const [tag, ...cls] = spec.split(".");
  const n = document.createElement(tag || "div");
  if (cls.length) n.className = cls.join(" ");
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k.startsWith("on")) n.addEventListener(k.slice(2), v);
    else if (k === "text") n.textContent = v;
    else n.setAttribute(k, v === true ? "" : v);
  }
  for (const k of kids.flat()) {
    if (k === null || k === undefined || k === false) continue;
    n.append(k instanceof Node ? k : document.createTextNode(String(k)));
  }
  return n;
}

function btn(label, onclick, kind = "") {
  return el("button.btn" + (kind ? "." + kind : ""), { type: "button", onclick }, label);
}

function output(r) {
  S.last = r;
  const out = document.getElementById("out");
  const head = document.getElementById("out-title");
  let text = (r && r.out) || "";
  if (r && r.err) text = (text ? text + "\n" : "") + t("error_prefix") + r.err;
  out.textContent = text || t("output_empty");
  out.classList.toggle("error", !!(r && r.err));
  head.textContent = r && r.err ? t("output_error") : t("output");
}

// call runs a bound method behind the busy overlay; errors land in output.
async function call(method, ...args) {
  const busy = document.getElementById("busy");
  const timer = setTimeout(() => { busy.hidden = false; }, 150);
  try {
    return await api()[method](...args);
  } catch (e) {
    output({ err: String(e) });
    throw e;
  } finally {
    clearTimeout(timer);
    busy.hidden = true;
  }
}

// ask shows the modal dialog; resolves true on OK. cancelLabel replaces
// "Cancel" on the second button.
function ask(title, body, okLabel, danger = false, noCancel = false, cancelLabel = "") {
  const dlg = document.getElementById("dlg");
  document.getElementById("dlg-title").textContent = title;
  const b = document.getElementById("dlg-body");
  b.replaceChildren(...[].concat(body));
  const ok = document.getElementById("dlg-ok");
  ok.textContent = okLabel;
  ok.className = "btn " + (danger ? "danger" : "primary");
  const cancel = document.getElementById("dlg-cancel");
  cancel.textContent = cancelLabel || t("cancel");
  cancel.hidden = noCancel;
  return new Promise((resolve) => {
    dlg.addEventListener("close", () => resolve(dlg.returnValue === "ok"), { once: true });
    dlg.returnValue = "";
    dlg.showModal();
  });
}

// ---- shell -----------------------------------------------------------------

// SIDES = each top tab's side tabs: [id, label, icon].
const SIDES = {
  games: [["home", () => t("side_my_games"), "gamepad"], ["add", () => t("side_add_game"), "plus"]],
  addons: [["manage", () => t("side_manage"), "puzzle"], ["diff", () => t("side_diff"), "compare"],
    ["install", () => t("side_install"), "download"], ["queue", () => t("side_queue"), "clock"]],
  settings: [["general", () => t("side_general"), "gear"], ["backups", () => t("backups"), "archive"],
    ["addons", () => t("side_addons_settings"), "link"], ["device", () => t("side_device"), "monitor"],
    ["cloudsync", () => t("side_cloudsync"), "cloud"]],
};

// ICONS = the side tabs' line icons (24 x 24, drawn with currentColor so
// every theme colors them). Own simple paths, no icon library.
const ICON_PATHS = {
  gamepad: '<path d="M6.5 6h11a4 4 0 0 1 3.95 3.4l.95 6.6a2.7 2.7 0 0 1-4.9 1.9L16 16H8l-1.5 1.9a2.7 2.7 0 0 1-4.9-1.9l.95-6.6A4 4 0 0 1 6.5 6z"/><path d="M8 9.5v4M6 11.5h4"/><circle cx="15.5" cy="10.5" r=".6"/><circle cx="17.5" cy="12.5" r=".6"/>',
  plus: '<circle cx="12" cy="12" r="9"/><path d="M12 8v8M8 12h8"/>',
  compare: '<path d="M8 3 4 7l4 4M4 7h16M16 13l4 4-4 4M20 17H4"/>',
  puzzle: '<path d="M10 4.5a2 2 0 0 1 4 0V6h3.5a.5.5 0 0 1 .5.5V10h1.5a2 2 0 0 1 0 4H18v3.5a.5.5 0 0 1-.5.5H14v-1.5a2 2 0 0 0-4 0V18H6.5a.5.5 0 0 1-.5-.5V14h1.5a2 2 0 0 0 0-4H6V6.5a.5.5 0 0 1 .5-.5H10z"/>',
  download: '<path d="M12 3v12M7 10l5 5 5-5M5 20h14"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.5 2"/>',
  archive: '<rect x="3" y="4" width="18" height="4" rx="1"/><path d="M5 8v11a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V8M10 12h4"/>',
  gear: '<path d="M19.30 9.88L21.88 10.44L21.88 13.56L19.30 14.12L18.66 15.66L20.09 17.88L17.88 20.09L15.66 18.66L14.12 19.30L13.56 21.88L10.44 21.88L9.88 19.30L8.34 18.66L6.12 20.09L3.91 17.88L5.34 15.66L4.70 14.12L2.12 13.56L2.12 10.44L4.70 9.88L5.34 8.34L3.91 6.12L6.12 3.91L8.34 5.34L9.88 4.70L10.44 2.12L13.56 2.12L14.12 4.70L15.66 5.34L17.88 3.91L20.09 6.12L18.66 8.34Z"/><circle cx="12" cy="12" r="3.2"/>',
  monitor: '<rect x="2.5" y="4" width="19" height="13" rx="2"/><path d="M8 21h8M12 17v4"/>',
  link: '<path d="M10 13.5a4.5 4.5 0 0 0 6.8.5l2.9-2.9a4.5 4.5 0 0 0-6.4-6.4l-1.6 1.6"/><path d="M14 10.5a4.5 4.5 0 0 0-6.8-.5l-2.9 2.9a4.5 4.5 0 0 0 6.4 6.4l1.6-1.6"/>',
  cloud: '<path d="M7 19a4.5 4.5 0 0 1-.6-8.96A6 6 0 0 1 18 9.5h.5a4.75 4.75 0 0 1 0 9.5z"/><path d="M12 12v5M9.5 14.5 12 12l2.5 2.5"/>',
};

// sideIcon = the icon of a side tab, by what that page does.
function sideIcon(name) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("fill", "none");
  svg.setAttribute("stroke", "currentColor");
  svg.setAttribute("stroke-width", "1.8");
  svg.setAttribute("stroke-linecap", "round");
  svg.setAttribute("stroke-linejoin", "round");
  svg.innerHTML = ICON_PATHS[name] || ICON_PATHS.gear; // static strings above only
  return svg;
}

function applyTexts() {
  document.documentElement.lang = S.lang;
  for (const n of document.querySelectorAll("[data-t]")) n.textContent = t(n.dataset.t);
  const other = S.lang === "pt-BR" ? "en" : "pt-BR";
  const flag = document.getElementById("flag");
  flag.firstElementChild.src = other === "pt-BR" ? "img/flag-br.svg" : "img/flag-us.svg";
  flag.title = t("lang_switch");
  flag.setAttribute("aria-label", t("lang_switch"));
}

async function render() {
  applyTexts();
  output(S.last); // the empty-output hint follows the language too
  for (const b of document.querySelectorAll(".tab")) b.classList.toggle("active", b.dataset.tab === S.tab);
  const side = document.getElementById("side");
  document.body.classList.toggle("compact", S.compact);
  const glyph = el("span.side-toggle-ico", { "aria-hidden": "true" });
  const toggle = el("button.side-toggle", {
    type: "button", id: "side-toggle",
    onclick: async () => {
      S.compact = !S.compact;
      paintToggle(); // no re-render: the page keeps what was typed
      const r = await call("SetSideCompact", S.compact);
      if (r.err) output(r);
    },
  }, glyph);
  const paintToggle = () => {
    document.body.classList.toggle("compact", S.compact);
    const label = S.compact ? t("side_expand") : t("side_collapse");
    toggle.title = label;
    toggle.setAttribute("aria-label", label);
    toggle.setAttribute("aria-expanded", S.compact ? "false" : "true");
    glyph.textContent = S.compact ? "»" : "«";
  };
  paintToggle();
  side.replaceChildren(...SIDES[S.tab].map(([id, label, icon]) =>
    el("button.side-tab" + (S.side[S.tab] === id ? ".active" : ""), {
      type: "button", "data-side": id, "data-label": label(), title: label(),
      onclick: () => { S.side[S.tab] = id; render(); },
    }, el("span.side-ico", { "aria-hidden": "true" }, sideIcon(icon), el("span.badge.dot", { id: "dot-" + id, hidden: true })),
    el("span.side-label", {}, label()))), toggle);
  const content = document.getElementById("content");
  const page = PAGES[S.tab + "/" + S.side[S.tab]];
  content.replaceChildren(el("p.muted", {}, t("loading")));
  try {
    content.replaceChildren(...[].concat(await page()));
    refreshBadges(); // after the page: it may have picked the game
  } catch (e) {
    content.replaceChildren(el("p.error", {}, t("error_prefix") + String(e)));
  }
}

// ---- Games -----------------------------------------------------------------

// logo is the game exe's own icon (extracted by Go), else a generic one.
function logo(g) {
  const src = g && /^data:image\/(png|x-icon);base64,/.test(g.icon) ? g.icon : "img/game.svg";
  return el("img.logo", { src, alt: "" });
}

async function gamesHome() {
  const games = await call("Games");
  const title = el("h1.center", {}, t("detected_games"));
  if (!games || games.length === 0) {
    return [title, el("div.empty", {}, el("p", {}, t("no_games")), el("p.muted", {}, t("no_games_add")),
      btn(t("side_add_game"), () => { S.side.games = "add"; render(); }, "primary"))];
  }
  return [title, el("div.cards", {}, games.map(gameCard))];
}

function gameCard(g) {
  const state = g.running ? el("span.pill.warn", {}, t("game_running", g.pid))
    : el("span.pill.ok", {}, t("game_not_running"));
  const body = el("div.card-body", {});
  const card = el("details.card", { open: S.open.has(g.name) },
    el("summary", {},
      logo(g),
      el("div.card-main", {},
        el("div.card-title", {}, g.name),
        el("div.muted", {}, t("game_sub", g.flavor, g.version || "-")),
        el("div.meta", {}, el("span", {}, t("card_backups", g.backups)),
          el("span", {}, t("card_last", g.lastBackup || t("never"))), state)),
      el("span.btn.primary.summary-btn", {}, S.open.has(g.name) ? t("hide") : t("details"))),
    body);
  card.addEventListener("toggle", () => {
    if (card.open) { S.open.add(g.name); fillGame(body, g); } else { S.open.delete(g.name); }
    card.querySelector(".summary-btn").textContent = card.open ? t("hide") : t("details");
  });
  if (card.open) fillGame(body, g);
  return card;
}

async function fillGame(body, g) {
  const note = el("input.grow", { type: "text", placeholder: t("note_placeholder") });
  const launchBtn = btn(t("launch_bnet"), async () => output(await call("Launch", g.name)));
  if (g.running) launchBtn.disabled = true;
  const actions = el("div.row", {},
    note,
    btn(t("backup_now"), async () => {
      const r = await call("BackupNow", g.name, note.value);
      output(r);
      if (!r.err) render();
    }, "primary"),
    launchBtn,
    btn(t("friend_restore"), () => friendFlow(g, false, false, false)));
  const cmd = el("input.grow.mono", { type: "text", spellcheck: "false" });
  const src = el("div.muted", {});
  const launcherBox = el("div.launcher", {},
    el("label", {}, t("launcher_cmd")),
    el("div.muted.small", {}, t("launcher_hint")),
    el("div.row", {}, cmd, btn(t("save"), async () => {
      const r = await call("SetLauncher", g.name, cmd.value);
      output(r);
      fillLauncher();
    })),
    src);
  async function fillLauncher() {
    const l = await call("Launcher", g.name);
    cmd.value = l.cmd || "";
    src.textContent = l.err || l.source;
    src.className = l.err ? "warn-text" : "muted";
    launchBtn.disabled = g.running || !l.cmd;
  }
  fillLauncher();
  const list = el("div.list", {}, el("p.muted", {}, t("loading")));
  body.replaceChildren(el("div.muted.mono", {}, g.exe), actions, launcherBox, el("h3", {}, t("backups")), list);
  const items = await call("Backups", g.name);
  if (!items || items.length === 0) { list.replaceChildren(el("p.muted", {}, t("no_backups"))); return; }
  // backups from other PCs carry their name; a filter appears when there
  // is more than one origin
  const others = [...new Set(items.filter((b) => !b.here).map((b) => b.from || "?"))].sort();
  const fill = () => {
    const f = S.originFilter[g.name] || "";
    const shown = items.map((b, i) => [b, i]).filter(([b]) =>
      f === "" || (f === "@here" ? b.here : !b.here && (b.from || "?") === f));
    list.replaceChildren(...shown.map(([b, i]) => backupRow(g, b, i)));
    if (shown.length === 0) list.append(el("p.muted", {}, t("no_backups")));
  };
  if (others.length > 0) {
    const sel = el("select", { id: "origin-filter" },
      el("option", { value: "" }, t("origin_all")),
      el("option", { value: "@here" }, t("origin_here")),
      others.map((n) => el("option", { value: n }, n)));
    sel.value = S.originFilter[g.name] || "";
    sel.addEventListener("change", () => { S.originFilter[g.name] = sel.value; fill(); });
    list.before(el("div.row", {}, el("label", { for: "origin-filter" }, t("origin_filter")), sel));
  }
  fill();
}

function backupRow(g, b, i) {
  return el("div.item", {},
    el("div.item-main", {},
      el("div", {}, el("b", {}, (i + 1) + ". " + b.time), " ",
        el("span.pill", {}, b.kind ? t("kind_auto", b.kind) : t("kind_manual")), " ",
        b.here ? null : el("span.pill.warn", {}, t("origin_from", b.from || "?")), b.here ? null : " ",
        el("span.muted", {}, (b.build || "-") + "  " + b.size)),
      b.note ? el("div.note", {}, b.note) : null),
    btn(t("restore"), () => restoreFlow(g, b.file, false)),
    customBtn(g, b.file),
    exportBtn(g, b.file),
    btn(t("delete"), () => deleteFlow(g, b.file), "danger"));
}

function exportBtn(g, file) {
  const b = btn(t("export"), () => exportFlow(g, file));
  b.title = t("export_tip");
  return b;
}

// exportFlow saves a copy of a backup: the place comes from the system save
// dialog (Go keeps the path); an existing file is replaced only after a yes.
async function exportFlow(g, file) {
  const r = await call("ExportBackup", g.name, file);
  if (r.replace) {
    if (!(await ask(t("export_replace"), [el("p", {}, t("export_ask", r.replace))], t("export_replace"), true))) return;
    output(await call("ExportReplace"));
    return;
  }
  if (r.out || r.err) output(r);
}

async function restoreFlow(g, file, keepConf) {
  const plan = await call("Restore", g.name, file, keepConf, true);
  if (plan.err) { output(plan); return; }
  const check = el("input", { type: "checkbox", id: "keepconf", checked: keepConf });
  check.addEventListener("change", () => {
    document.getElementById("dlg").close("cancel");
    restoreFlow(g, file, check.checked);
  });
  const body = [el("p", {}, t("restore_ask", file)), el("pre.plan", {}, plan.out)];
  if (!g.runCheck) body.push(el("p.warn-text", {}, t("cant_check_running")));
  body.push(el("label.check", {}, check, t("keep_conf")));
  if (!(await ask(t("restore_preview"), body, t("restore_confirm")))) return;
  const r = await call("Restore", g.name, file, keepConf, false);
  output(r);
  render();
}

function customBtn(g, file) {
  const b = btn(t("restore_custom"), () => customFlow(g, file));
  b.title = t("custom_tip");
  return b;
}

// customFlow = custom restore: mark the addons whose settings come back
// (and whether this PC's graphics/sound stay), then the usual preview.
async function customFlow(g, file, picked, keepConf = true, warn = false) {
  const list = await call("RestoreAddons", g.name, file);
  if (!list || list.length === 0) { output({ err: t("custom_empty") }); return; }
  const chosen = new Set(picked || []);
  const boxes = [];
  const row = (c) => {
    const box = el("input", { type: "checkbox", checked: chosen.has(c.key) });
    box.dataset.key = c.key;
    boxes.push(box);
    const where = c.characters > 0 ? t("custom_chars", c.characters) : t("custom_account");
    const bits = [c.version, where, c.folders > 1 ? t("custom_folders", c.folders) : ""].filter(Boolean);
    return el("label.check.choice", {}, box, el("span", {}, el("b", {}, c.name), " ",
      el("span.muted.small", {}, bits.join(" · "))));
  };
  const section = (kind, head) => {
    const items = list.filter((c) => c.kind === kind);
    return items.length ? [el("h3.choice-head", {}, head), ...items.map(row)] : [];
  };
  const setAll = (on) => boxes.forEach((b) => { b.checked = on; });
  const conf = el("input", { type: "checkbox", id: "customconf", checked: keepConf });
  const body = [el("p", {}, t("custom_help", file))];
  if (warn) body.push(el("p.warn-text", {}, t("custom_none")));
  body.push(el("div.row", {}, btn(t("custom_all"), () => setAll(true)), btn(t("custom_clear"), () => setAll(false))),
    el("div.choices", {}, section("addon", t("custom_addons")), section("other", t("custom_other")),
      section("game", t("custom_game"))),
    el("p.muted.small", {}, t("custom_conf_help")),
    el("label.check", {}, conf, t("keep_conf")));
  if (!(await ask(t("custom_title"), body, t("custom_next")))) return;
  const keys = boxes.filter((b) => b.checked).map((b) => b.dataset.key);
  if (keys.length === 0) { customFlow(g, file, keys, conf.checked, true); return; }
  const plan = await call("RestoreCustom", g.name, file, keys, conf.checked, true);
  if (plan.err) { output(plan); return; }
  const prev = [el("p", {}, t("custom_ask", keys.length, file)), el("pre.plan", {}, plan.out)];
  if (!g.runCheck) prev.push(el("p.warn-text", {}, t("cant_check_running")));
  if (!(await ask(t("restore_preview"), prev, t("restore_confirm")))) return;
  output(await call("RestoreCustom", g.name, file, keys, conf.checked, false));
  render();
}

// friendFlow restores a friend's backup file: picked once in the system
// dialog (Go keeps the path), then preview + two opt-in extras.
async function friendFlow(g, conf, chars, picked) {
  if (!picked) {
    const p = await call("PickFriendBackup");
    if (!p || !p.name) return;
    S.friendName = p.name;
  }
  const plan = await call("FriendRestore", g.name, conf, chars, true);
  if (plan.err) { output(plan); return; }
  const again = (c, ch) => {
    document.getElementById("dlg").close("cancel");
    friendFlow(g, c, ch, true);
  };
  const cConf = el("input", { type: "checkbox", id: "friendconf", checked: conf });
  cConf.addEventListener("change", () => again(cConf.checked, chars));
  const cChars = el("input", { type: "checkbox", id: "friendchars", checked: chars });
  cChars.addEventListener("change", () => again(conf, cChars.checked));
  const body = [el("p", {}, t("friend_ask", S.friendName || "")), el("pre.plan", {}, plan.out)];
  if (!g.runCheck) body.push(el("p.warn-text", {}, t("cant_check_running")));
  body.push(el("p.muted.small", {}, t("friend_help")),
    el("label.check", {}, cConf, t("friend_config")),
    el("label.check", {}, cChars, t("friend_chars")));
  if (!(await ask(t("friend_preview"), body, t("friend_confirm")))) return;
  const r = await call("FriendRestore", g.name, conf, chars, false);
  output(r);
  render();
}

async function deleteFlow(g, file) {
  if (!(await ask(t("delete_title"), [el("p", {}, t("delete_ask", file))], t("delete"), true))) return;
  output(await call("Delete", g.name, file));
  render();
}

async function gamesAdd() {
  const path = el("input.grow", { type: "text", placeholder: t("path_placeholder") });
  const row = el("div.row", {}, path,
    btn(t("browse"), async () => { const p = await call("BrowseExe"); if (p) path.value = p; }),
    btn(t("detect"), async () => { S.detection = await call("Detect", path.value); render(); }),
    btn(t("add"), async () => { const r = await call("Add", path.value); output(r); if (!r.err) render(); }, "primary"));
  const out = [el("h1", {}, t("add_game")), el("p.muted", {}, t("add_game_hint")), row];
  const d = S.detection;
  if (d) {
    out.push(el("pre.muted", {}, t("searched_in", d.searched.join("\n"))));
    if (d.found.length === 0) out.push(el("p", {}, t("nothing_found")));
    for (const c of d.found) {
      let right;
      if (c.err) right = el("span.error", {}, c.err);
      else if (c.registered) right = el("span.pill.ok", {}, t("registered_as", c.registered));
      else right = btn(t("add"), async () => { const r = await call("Add", c.exe); output(r); if (!r.err) { S.detection = null; render(); } }, "primary");
      out.push(el("div.item", {}, el("div.item-main", {}, el("div.mono", {}, c.exe),
        el("div.muted", {}, c.flavor ? t("game_sub", c.flavor, c.version || "-") : "")), right));
    }
  }
  const games = await call("Games");
  out.push(el("h2", {}, t("registered_games")));
  if (!games || games.length === 0) out.push(el("p.muted", {}, t("no_games")));
  for (const g of games || []) {
    out.push(el("div.item", {}, logo(g), el("div.item-main", {}, el("b", {}, g.name),
      el("div.muted.mono", {}, g.exe)),
    btn(t("forget"), async () => {
      if (await ask(t("forget"), [el("p", {}, t("forget_ask", g.name))], t("forget"), true)) {
        output(await call("Forget", g.name)); render();
      }
    }, "danger")));
  }
  return out;
}

// ---- Addons ----------------------------------------------------------------

async function addonsHeader() {
  const games = (await call("Games")) || [];
  if (games.length === 0) return { games, head: [el("p.muted", {}, t("no_games"))] };
  if (!games.some((g) => g.name === S.addonsGame)) S.addonsGame = games[0].name;
  const head = [];
  if (games.length > 1) {
    const sel = el("select", { onchange: (e) => { S.addonsGame = e.target.value; S.addonsBackup = ""; render(); } },
      games.map((g) => el("option", { value: g.name, selected: g.name === S.addonsGame }, g.name)));
    head.push(el("div.row", {}, el("label", {}, t("addons_game")), sel));
  }
  return { games, head };
}

function addonCard(a, extra, installed = false, diff = "") {
  const key = a.name + "|" + a.folders.join(",");
  const name = a.folders.length > 1 ? a.name + "  " + t("addons_folders", a.folders.length) : a.name;
  const src = a.source;
  const icon = /^data:image\/png;base64,/.test(a.icon || "") ? a.icon : "img/addon.svg";
  const page = (src && src.page) || a.link;
  const u = installed ? a.update : null;
  const card = el("details.card.small.addon", { open: S.addonOpen.has(key) },
    el("summary", {},
      el("img.addon-icon", { src: icon, alt: "" }),
      el("div.card-main", {}, el("div.card-title", {}, name,
        u && u.status === "update" ? el("span.pill.warn.addon-upd", {}, t("update")) : null,
        u && u.backupListed && !u.backupSame && u.backupFile ? el("span.pill.addon-upd", {}, t("addon_match")) : null),
        el("div.muted", {}, extra || a.installed || a.expected || "-"),
        a.notes ? el("div.addon-notes", {}, a.notes) : null)),
    el("div.card-body", {},
      a.notes ? el("p.addon-desc", {}, a.notes) : null,
      u ? el("div", {}, t("addon_installed_ver", u.installed || a.installed || "-"))
        : (a.installed || a.expected ? el("div", {}, t("addon_version", a.installed || a.expected)) : null),
      a.author ? el("div", {}, t("addon_author", a.author)) : null,
      src ? el("div", {}, src.kind === "curseforge"
        ? t("addon_source_cf", src.fileId, src.installed)
        : t("addon_source_zip", src.file, src.installed)) : null,
      src && src.installedFor ? el("div", {}, t("addon_installed_for", src.installedFor)) : null,
      src && src.updated ? el("div", {}, t("addon_file_updated", src.fileName || "-", src.updated)) : null,
      src && src.gameVersions.length ? el("div.muted", {}, t("addon_made_for", src.gameVersions.join(", "))) : null,
      el("div.muted", {}, t("addon_folders_list", a.folders.join(", "))),
      ...backupLines(u),
      ...updateLines(u),
      el("div.row", {},
        btn(a.curseId || (src && src.page) ? t("addons_get") : t("addons_search"), async () => output(await call("OpenURL", page))),
        ...updateButtons(a, u),
        ...diffButtons(a, diff),
        installed ? btn(t("uninstall"), async () => {
          const body = [el("p", {}, t("uninstall_ask", a.name)), el("pre.plan", {}, a.folders.join("\n"))];
          if (!(await ask(t("uninstall_title"), body, t("uninstall"), true))) return;
          queued(await call("Uninstall", S.addonsGame, a.folders, a.name));
        }, "danger") : null)));
  card.addEventListener("toggle", () => { if (card.open) S.addonOpen.add(key); else S.addonOpen.delete(key); });
  return card;
}

// queued shows what happened to an addon change: it went to the queue,
// which runs now (-> the Queue page, live) or when the game closes.
function queued(r) {
  if (r.err) { output(r); return; }
  const note = r.queue === "started" ? t("queue_started") : r.queue === "waiting" ? t("queue_waiting") : "";
  output({ out: [r.out, note].filter(Boolean).join("\n") });
  if (r.queue === "started") { S.side.addons = "queue"; S.tab = "addons"; }
  render();
}

// backupLines: the installed version (always the AddOns folder's) against
// the newest backup's.
function backupLines(u) {
  if (!u || !u.backup) return [];
  if (!u.backupListed) return [el("div.muted", {}, t("addon_backup_absent"))];
  if (u.backupSame) return [el("div.muted", {}, t("addon_backup_same"))];
  const out = [el("div.warn-text", {}, t("addon_backup_differs", u.backupVersion || "-"))];
  if (!u.backupFile && !u.needsLink) out.push(el("div.muted", {}, t("addon_backup_nofile")));
  return out;
}

// updateLines: what the last CurseForge check said about an installed addon.
function updateLines(u) {
  if (!u) return [];
  const when = u.created || "-";
  let line;
  switch (u.status) {
    case "update": line = el("div.warn-text", {}, t("addon_update_available", u.latest, when)); break;
    case "maybe": line = el("div", {}, t("addon_update_maybe", u.latest, when)); break;
    case "current": line = el("div.muted", {}, t("addon_up_to_date", u.latest)); break;
    case "nofile": line = el("div.muted", {}, t("addon_no_file")); break;
    case "unlinked": line = el("div.muted", {}, t("addon_unlinked")); break;
    default: line = el("div.muted", {}, u.err ? t("addon_check_failed", u.err) : t("addon_not_checked"));
  }
  const out = [line];
  if (u.via === "link") out.push(el("div.muted", {}, t("addon_linked_by_you", u.modId)));
  if (u.needsLink) out.push(el("p.notice", {}, t("addon_needs_link")));
  return out;
}

// linkDialog asks for one addon's CurseForge project; true = linked.
async function linkDialog(a, main, title) {
  const field = el("input.grow.mono", { type: "text", spellcheck: "false", placeholder: "61284" });
  const search = (await call("SearchLink", a.name)) || "";
  const body = [el("p", {}, t("addon_link_ask", a.name)), field];
  if (title) body.push(el("p.muted", {}, t("addon_link_skip_hint")));
  if (search) body.push(el("div.row", {}, btn(t("addon_link_search"), async () => output(await call("OpenURL", search)))));
  setTimeout(() => field.focus(), 0);
  if (!(await ask(title || t("addon_link_title"), body, t("addon_link_confirm")))) return null;
  if (!field.value.trim()) return false;
  const r = await call("LinkAddon", S.addonsGame, main, field.value);
  output(r);
  return !r.err;
}

// noCompareBox is the update dialogs' "don't compare with the previous
// backup" box (help text above it); it starts as the last choice.
function noCompareBox() {
  const box = el("input", { type: "checkbox", id: "nocompare", checked: !!S.updateNoCompare });
  return {
    nodes: [el("p.muted", {}, t("update_nocompare_hint")), el("label.check", {}, box, t("update_nocompare"))],
    checked: () => { S.updateNoCompare = box.checked; return box.checked; },
  };
}

// updateButtons: Update (newer or maybe-newer file), Match backup, and the
// CurseForge link for addons archivum can't tie to a project by itself.
function updateButtons(a, u) {
  if (!u) return [];
  const out = [];
  if (u.status === "update" || u.status === "maybe") {
    out.push(btn(t("update"), async () => {
      const g = ((await call("Games")) || []).find((x) => x.name === S.addonsGame);
      const nc = noCompareBox();
      const body = [el("p", {}, g && g.running ? t("addon_update_queue_ask", a.name, u.latest) : t("addon_update_ask", a.name, u.latest)), ...nc.nodes];
      if (!(await ask(t("addon_update_title"), body, t("update")))) return;
      queued(await call("UpdateAddon", S.addonsGame, u.main, nc.checked()));
    }, u.status === "update" ? "primary" : ""));
  }
  if (u.backupListed && !u.backupSame && u.backupFile) {
    out.push(btn(t("addon_match"), async () => {
      const body = [el("p", {}, t("addon_match_ask", a.name, u.backupFile)),
        el("pre.plan", {}, (u.installed || "-") + "  ->  " + (u.backupVersion || "-"))];
      if (!(await ask(t("addon_match_title"), body, t("addon_match")))) return;
      queued(await call("MatchBackup", S.addonsGame, u.main, ""));
    }));
  }
  if (u.status === "unlinked" || u.via === "link" || u.needsLink) {
    out.push(btn(t("addon_link"), async () => {
      if (await linkDialog(a, u.main, "")) render();
    }, u.needsLink ? "primary" : ""));
  }
  if (u.via === "link") {
    out.push(btn(t("addon_unlink"), async () => {
      output(await call("LinkAddon", S.addonsGame, u.main, ""));
      render();
    }));
  }
  return out;
}

// diffButtons: on the Differences page, put the compared backup's version
// back (missing addons, or installed with another version).
function diffButtons(a, diff) {
  if (!diff || !(a.curseId || (a.source && a.source.fileId))) return [];
  const label = diff === "missing" ? t("addon_match_missing") : t("addon_match");
  return [btn(label, async () => {
    const body = [el("p", {}, t("addon_match_missing_ask", a.name, a.expected || "-"))];
    if (!(await ask(t("addon_match_title"), body, label))) return;
    queued(await call("MatchBackup", S.addonsGame, a.folders[0], S.addonsBackup));
  })];
}

// refreshBadges paints the red alerts (no busy overlay: only a hint):
// a plain dot on the Addons top tab when any game differs from its newest
// backup or has queued installs, and on the Addons pages a dot with the
// number on the icon of Differences (missing + extra addons) and Queue.
async function refreshBadges() {
  let m;
  try { m = await api().AddonAlerts(); } catch (e) { return; }
  const top = document.getElementById("badge-addons");
  if (top) {
    top.hidden = !m.alert;
    top.textContent = "";
    top.title = t("addons_alert");
    top.setAttribute("aria-label", t("addons_alert"));
  }
  const games = m.games || {};
  const g = games[S.addonsGame] || games[Object.keys(games)[0]];
  if (S.tab !== "addons" || !g) return;
  const dot = (id, n, label) => {
    const node = document.getElementById("dot-" + id);
    if (!node) return;
    node.hidden = !(n > 0);
    node.textContent = n > 99 ? "99+" : String(n);
    node.title = label;
    // collapsed menu: the tab's tooltip carries the alert too
    const tab = node.closest(".side-tab");
    if (tab) tab.title = tab.dataset.label + (n > 0 ? " - " + label : "");
  };
  dot("diff", g.missing + g.extra, t("badge_diff", g.missing + g.extra, g.missing, g.extra));
  dot("queue", g.queue, t("badge_queue", g.queue));
  dot("manage", g.updates, t("badge_updates", g.updates));
}

async function addonsDiff() {
  const { games, head } = await addonsHeader();
  if (games.length === 0) return head;
  const v = await call("Addons", S.addonsGame, S.addonsBackup);
  const out = [...head];
  if (v.backups.length === 0) { out.push(el("p.muted", {}, t("no_backups"))); return out; }
  const sel = el("select", { onchange: (e) => { S.addonsBackup = e.target.value; render(); } },
    v.backups.map((b) => el("option", { value: b.file, selected: b.file === v.chosen },
      b.time + "  " + (b.kind ? t("kind_auto", b.kind) : t("kind_manual")))));
  out.push(el("div.row", {}, el("label", {}, t("addons_compare_with")), sel));
  out.push(el("p.muted.mono", {}, t("addons_dir", v.dir)));
  if (v.noList) out.push(el("p", {}, t("addons_none_in_backup")));
  if (v.kept > 0) out.push(el("p.muted", {}, t("addons_kept", v.kept)));
  out.push(el("p.summary", {}, t("addons_summary", v.missing.length, v.update.length, v.ok.length, v.extra.length)));
  const section = (title, list, extra, installed, diff) => {
    if (list.length === 0) return;
    out.push(el("h3", {}, title), el("div.cards", {}, list.map((a) => addonCard(a, extra && extra(a), installed, diff))));
  };
  section(t("addons_missing", v.missing.length), v.missing, (a) => a.expected || "-", false, "missing");
  section(t("addons_update", v.update.length), v.update, (a) => t("addons_versions", a.installed || "-", a.expected || "-"), false, "update");
  section(t("addons_extra", v.extra.length), v.extra, null, true);
  section(t("addons_ok", v.ok.length), v.ok);
  return out;
}

async function addonsManage() {
  const { games, head } = await addonsHeader();
  if (games.length === 0) return head;
  const v = await call("Addons", S.addonsGame, S.addonsBackup);
  const ups = v.installed.filter((a) => a.update && a.update.status === "update");
  const matches = v.installed.filter((a) => a.update && a.update.backupListed && !a.update.backupSame && a.update.backupFile);
  const unlinked = v.installed.filter((a) => a.update && a.update.needsLink);
  const row = el("div.row", {}, btn(t("addons_check_updates"), async () => {
    const r = await call("CheckAddonUpdates", S.addonsGame);
    output(r.err ? { err: r.err } : { out: [r.updates + r.maybe > 0 ? t("addons_updates_found", r.updates, r.maybe) : t("addons_updates_none"),
      t("addons_check_summary", r.differ, r.match, r.needsLink)].join("\n") });
    render();
  }, ups.length ? "" : "primary"));
  if (ups.length) {
    row.append(btn(t("addons_update_all", ups.length), async () => {
      const nc = noCompareBox();
      const body = [el("p", {}, t("addons_update_all_ask", ups.length)),
        el("pre.plan", {}, ups.map((a) => a.name + "  " + (a.update.installed || "-") + "  ->  " + a.update.latest).join("\n")), ...nc.nodes];
      if (!(await ask(t("addons_update_all", ups.length), body, t("update")))) return;
      queued(await call("UpdateAll", S.addonsGame, nc.checked()));
    }, "primary"));
  }
  if (matches.length) {
    row.append(btn(t("addons_match_all", matches.length), async () => {
      const body = [el("p", {}, t("addons_match_all_ask", matches[0].update.backup, matches.length)),
        el("pre.plan", {}, matches.map((a) => a.name + "  " + (a.update.installed || "-") + "  ->  " + (a.update.backupVersion || "-")).join("\n"))];
      if (!(await ask(t("addons_match_all", matches.length), body, t("addon_match")))) return;
      queued(await call("MatchBackup", S.addonsGame, "", ""));
    }));
  }
  const out = [...head, el("p.muted", {}, t("addons_updates_hint")), row];
  if (unlinked.length) {
    // archivum can't reach these on CurseForge: suggest linking, one by one
    out.push(el("div.notice-box", {}, el("p", {}, t("addons_needs_link_notice", unlinked.length)),
      el("pre.plan", {}, unlinked.map((a) => a.name).join("\n")),
      el("div.row", {}, btn(t("addons_link_now"), async () => {
        let linked = 0;
        for (let i = 0; i < unlinked.length; i++) {
          const a = unlinked[i];
          const r = await linkDialog(a, a.update.main, t("addon_link_step", i + 1, unlinked.length));
          if (r === null) break;
          if (r) linked++;
        }
        if (linked) render();
      }, "primary"))));
  }
  out.push(el("p.muted.mono", {}, t("addons_dir", v.dir)), el("p.summary", {}, t("installed_count", v.installed.length)),
    el("div.cards", {}, v.installed.map((a) => addonCard(a, null, true))));
  return out;
}

async function addonsInstall() {
  const { games, head } = await addonsHeader();
  if (games.length === 0) return head;
  const zip = el("input.grow.mono", { type: "text", spellcheck: "false", placeholder: t("zip_placeholder") });
  const fromDesktop = S.pendingLink; // keep the raw link visible in the output
  const fetched = { path: "", link: "" }; // the downloaded zip remembers its link
  const go = async () => {
    const link = zip.value.trim();
    if (/^(https?:\/\/|curseforge:)/i.test(link)) {
      // links are downloaded once; the field then holds the local zip
      const pre = fromDesktop && link === fromDesktop ? t("link_received", link) : "";
      output({ out: [pre, t("downloading", link)].filter(Boolean).join("\n") });
      const f = await call("FetchAddon", link);
      output({ out: [pre, f.out].filter(Boolean).join("\n"), err: f.err });
      if (f.err) return;
      zip.value = f.path;
      fetched.path = f.path;
      fetched.link = link;
    }
    const source = zip.value === fetched.path ? fetched.link : "";
    let anyVersion = false;
    let plan = await call("InstallZip", S.addonsGame, zip.value, true, source, false);
    if (plan.err && plan.otherVersion) {
      // made for another game version: say why, install only if the user insists
      if (!(await ask(t("version_title"), [el("p", {}, t("version_ask")), el("pre.plan", {}, plan.err.split("; ")[0])], t("install_anyway"), true))) {
        output(plan);
        return;
      }
      anyVersion = true;
      plan = await call("InstallZip", S.addonsGame, zip.value, true, source, true);
    }
    if (plan.err) { output(plan); return; }
    // the CLI's "Dry run: nothing changed." line is noise in a confirm dialog;
    // its "Addon: <title>" line becomes the dialog's heading
    const lines = plan.out.split("\n");
    const titleLine = lines.find((l) => l.startsWith("Addon: "));
    const addonTitle = titleLine ? titleLine.slice("Addon: ".length).trim() : "";
    const preview = lines.filter((l) => !l.startsWith("Dry run:") && l !== titleLine).join("\n");
    const g = games.find((x) => x.name === S.addonsGame);
    const queue = g && g.running; // game open: nothing written now, queued for its exit
    const body = [];
    if (addonTitle && addonTitle !== "-") body.push(el("h2.addon-title", {}, addonTitle));
    body.push(el("p", {}, queue ? t("queue_ask", S.addonsGame) : t("install_ask", S.addonsGame)), el("pre.plan", {}, preview));
    if (g && !g.runCheck) body.push(el("p.warn-text", {}, t("cant_check_running")));
    if (!(await ask(t("install_title"), body, queue ? t("queue_confirm") : t("install_confirm")))) return;
    queued(await call("InstallZip", S.addonsGame, zip.value, false, source, anyVersion));
  };
  if (S.pendingLink) {
    // a curseforge:// link from the desktop: fill it in and go straight to
    // the download + confirm dialog (nothing is installed without the OK)
    zip.value = S.pendingLink;
    S.pendingLink = "";
    setTimeout(go, 0);
  }
  return [...head, el("h1", {}, t("install_title")), el("p.muted", {}, t("install_hint")),
    el("div.row", {}, zip,
      btn(t("browse_zip"), async () => { const p = await call("BrowseZip"); if (p) zip.value = p; }),
      btn(t("install_check"), go, "primary"))];
}

// addonsQueue: every addon change waits here (Marcus: game open or not);
// with the game closed it runs at once and this page follows it live.
async function addonsQueue() {
  const { games, head } = await addonsHeader();
  if (games.length === 0) return head;
  const st = await api().QueueState(S.addonsGame); // no busy overlay: it is polled
  const out = [...head, el("h1", {}, t("side_queue")), el("p.muted", {}, t("queue_hint"))];
  if (st.running) out.push(el("p.notice", {}, el("span.spinner", { "aria-hidden": "true" }), " ", t("queue_status_running")));
  else if (st.gameRunning && st.items.length) out.push(el("p.notice", {}, t("queue_status_game", st.pid)));
  if (st.items.length === 0) out.push(el("p.muted", {}, t("queue_empty")));
  else {
    const run = btn(t("queue_run"), async () => {
      const r = await call("QueueRun", S.addonsGame);
      if (r.err || r.out) output(r);
      render();
    }, "primary");
    if (st.gameRunning) { run.disabled = true; run.title = t("blocked_addons", st.pid); }
    if (st.running) run.disabled = true;
    out.push(el("div.row", {}, run));
    const kinds = { install: t("qkind_install"), update: t("qkind_update"), backup: t("qkind_backup"), uninstall: t("qkind_uninstall") };
    out.push(el("div.cards", {}, st.items.map((it) => el("div.card.small.queue-item", {},
      el("div.card-main", {}, el("div.card-title", {}, it.label,
        el("span.pill" + (it.state === "running" ? ".warn" : ""), {}, it.state === "running" ? t("queue_state_running") : t("queue_state_waiting"))),
        el("div.muted", {}, kinds[it.kind] + "  ·  " + it.added),
        it.folders.length ? el("div.muted", {}, t("queue_folders", it.folders.join(", "))) : null,
        it.download ? el("div.muted", {}, t("queue_download")) : it.name ? el("div.muted", {}, t("queue_zip", it.name)) : null,
        it.replace && it.kind === "install" ? el("div.muted", {}, t("queue_replaces")) : null,
        it.error ? el("div.warn-text", {}, t("queue_failed", it.error)) : null),
      it.state === "running" ? null : el("div.row", {}, btn(t("queue_remove"), async () => {
        if (!(await ask(t("queue_remove"), [el("p", {}, t("queue_remove_ask", it.label))], t("queue_remove"), true))) return;
        output(await call("QueueRemove", [it.id]));
        render();
      }))))));
  }
  if (st.lastOut || st.lastErr) {
    out.push(el("h3", {}, t("queue_log", st.lastAt || "-")),
      el("pre.plan.queue-log" + (st.lastErr ? ".error" : ""), {}, [st.lastOut, st.lastErr ? t("error_prefix") + st.lastErr : ""].filter(Boolean).join("\n")));
  }
  if (st.history.length) {
    out.push(el("h3", {}, t("queue_history")), el("div.cards", {}, st.history.map((h) => el("div.card.small.queue-item", {},
      el("div.card-main", {}, el("div.card-title", {}, (h.error ? "✗ " : "✓ ") + h.label),
        el("div.muted", {}, t("queue_rec_took", h.finished, h.seconds.toFixed(1))),
        h.installed.length ? el("div", {}, t("queue_rec_installed", h.installed.join(", "))) : null,
        h.moved.length ? el("div.muted", {}, t("queue_rec_moved", h.moved.join(", "))) : null,
        h.error ? el("div.warn-text", {}, t("queue_rec_failed", h.error)) : null)))));
  }
  // a run that just ended: its log goes to the output panel too
  if (S.queueWasRunning && !st.running && (st.lastOut || st.lastErr)) output({ out: st.lastOut, err: st.lastErr });
  S.queueWasRunning = st.running;
  if (st.running || (st.gameRunning && st.items.length)) pollQueue(st.running ? 700 : 3000);
  return out;
}

// pollQueue refreshes the Queue page while it is shown and something is
// going on (a run, or waiting for the game to close).
function pollQueue(ms) {
  clearTimeout(S.queueTimer);
  S.queueTimer = setTimeout(async () => {
    if (S.tab !== "addons" || S.side.addons !== "queue") return;
    const content = document.getElementById("content");
    const y = content.scrollTop;
    try {
      content.replaceChildren(...[].concat(await addonsQueue()));
      content.scrollTop = y;
      refreshBadges();
    } catch (e) { /* the next render shows errors */ }
  }, ms);
}

// ---- Settings --------------------------------------------------------------

async function settingsBackups() {
  const s = await call("GetSettings");
  const dir = el("input.grow", { type: "text", value: s.copyDir || "", placeholder: t("copy_dir_none") });
  const keep = el("input.num", { type: "number", min: "0", value: String(s.keep) });
  const keepAuto = el("input.num", { type: "number", min: "0", value: String(s.keepAuto) });
  const days = el("input.num", { type: "number", min: "0", max: "3650", id: "retention-days", value: String(s.retentionDays || 0) });
  const sizes = el("div.list", {});
  const measure = async () => {
    sizes.replaceChildren(el("p.muted", {}, t("loading")));
    const list = await call("Sizes");
    sizes.replaceChildren(...list.map((x) => el("div.item", {},
      el("div.item-main", {}, el("b", {}, x.label), el("div.muted.mono", {}, x.path)),
      el("span.size", {}, x.err ? t("error_prefix") + x.err : x.size))));
  };
  const copyRow = el("div.row", {}, dir, btn(t("browse_folder"), async () => { const p = await call("BrowseFolder"); if (p) dir.value = p; }));
  if (s.copyDir) {
    copyRow.append(btn(t("copy_dir_import"), async () => output(await call("ImportCopies"))));
  }
  return [el("h1", {}, t("backups")),
    el("div.form", {},
      el("label", {}, t("backup_dir")),
      el("div", {}, el("p.muted", {}, t("backup_dir_fixed")), el("div.mono", { id: "main-dir" }, s.backupDir)),
      el("label", {}, t("copy_dir")),
      el("div", {}, el("p.muted", { id: "copy-hint" }, t("copy_dir_hint")), copyRow),
      el("label", {}, t("keep")), keep,
      el("label", {}, t("keep_auto")), keepAuto,
      el("label", {}, t("retention_days")),
      el("div", {}, el("p.muted", {}, t("retention_days_hint")), el("div.row", {}, days, el("span.muted", {}, t("days_off_hint"))))),
    el("div.row", {}, btn(t("save"), async () => {
      output(await call("SaveSettings", { copyDir: dir.value, keep: Number(keep.value), keepAuto: Number(keepAuto.value),
        retentionDays: Number(days.value) }));
      render();
    }, "primary")),
    el("h2", {}, t("sizes")), el("div.row", {}, btn(t("measure"), measure)), sizes];
}

async function settingsGeneral() {
  const a = await call("Autostart");
  const box = el("input", { type: "checkbox", id: "autostart", checked: a.enabled, disabled: !a.supported });
  box.addEventListener("change", async () => {
    output(await call("SetAutostart", box.checked));
    render();
  });
  const out = [el("h1", {}, t("side_general")),
    el("h2", {}, t("language")), el("p", {}, t("language_hint")),
    ...themeSection(),
    el("h2", {}, t("autostart")),
    el("p.muted", {}, t("autostart_hint")),
    el("label.check", {}, box, t("autostart_label"))];
  if (!a.supported) out.push(el("p.muted", {}, t("autostart_unsupported")));
  else if (a.err) out.push(el("p.warn-text", {}, t("error_prefix") + a.err));
  else if (a.enabled) out.push(el("p.muted.mono", {}, a.where));
  return out.concat(await noticeSection(), await syncSection(), updateSection());
}

// noticeSection: which notices the tray app shows by itself, and how
// (archivum's own notice window or the system's notifications).
async function noticeSection() {
  const p = await call("Notices");
  const save = async (key, value) => {
    const r = await call("SetNotice", key, value);
    if (r.err) output(r);
    render();
  };
  const app = el("input", { type: "checkbox", id: "notice-app", checked: p.app });
  app.addEventListener("change", () => save("app", app.checked ? "on" : "off"));
  const addons = el("input", { type: "checkbox", id: "notice-addons", checked: p.addons });
  addons.addEventListener("change", () => save("addons", addons.checked ? "on" : "off"));
  const sys = el("input", { type: "checkbox", id: "notice-system", checked: p.style === "system" || !p.own, disabled: !p.own });
  sys.addEventListener("change", () => save("style", sys.checked ? "system" : "archivum"));
  const out = [el("h2", {}, t("notices")), el("p.muted", {}, t("notices_hint")),
    el("label.check", {}, app, t("notice_app")),
    el("label.check", {}, addons, t("notice_addons")),
    el("p.muted", {}, t("notice_system_hint")),
    el("label.check", {}, sys, t("notice_system"))];
  if (!p.own) out.push(el("p.muted", {}, t("notice_own_unavailable")));
  out.push(el("div.row", {}, btn(t("notice_sample_btn"), async () => {
    const r = await call("SampleNotice");
    if (r.err) output(r);
  })));
  return out;
}

// THEMES = the window's color themes (same layout, other colors); the
// first is the default. Labels are literal t() calls for the i18n test.
const THEMES = [["dark", () => t("theme_dark")], ["light", () => t("theme_light")],
  ["classic", () => t("theme_classic")], ["retail", () => t("theme_retail")], ["forever", () => t("theme_forever")]];

function applyTheme() {
  document.documentElement.dataset.theme = S.theme || THEMES[0][0];
}

// themeSection = one preview swatch per theme; a click applies it at
// once and saves it (config theme).
function themeSection() {
  const current = S.theme || THEMES[0][0];
  const pick = el("div.themes", { role: "radiogroup", "aria-label": t("theme") }, THEMES.map(([id, label], i) =>
    el("button.theme-pick" + (id === current ? ".active" : ""), {
      type: "button", role: "radio", "aria-checked": id === current ? "true" : "false", "data-theme-id": id,
      onclick: async () => {
        S.theme = id;
        applyTheme();
        const r = await call("SetTheme", id);
        if (r.err) output(r);
        render();
      },
    },
    el("span.swatch", { "data-theme": id, "aria-hidden": "true" },
      el("span.sw-side"), el("span.sw-main", {}, el("span.sw-title"), el("span.sw-line"), el("span.sw-btn"))),
    el("span.theme-name", {}, label() + (i === 0 ? " (" + t("theme_default") + ")" : "")))));
  return [el("h2", {}, t("theme")), el("p.muted", {}, t("theme_hint")), pick];
}

// updateSection = this version + "Check for a new version" (on click only:
// the page never calls the network by itself) + "Update to X" when the
// server has a newer release for this platform.
function updateSection() {
  const out = [el("h2", {}, t("app_update")), el("p.muted", {}, t("app_update_hint")),
    el("p", {}, t("app_update_current", S.version || ""))];
  const u = S.appUpdate;
  if (u) {
    if (u.error) out.push(el("p.warn-text", {}, t("error_prefix") + u.error));
    else {
      out.push(el("p", {}, t("app_update_latest", u.latest)));
      if (u.dev_build) out.push(el("p.muted", {}, t("app_update_dev")));
      else if (!u.newer) out.push(el("p.muted", {}, t("app_update_uptodate")));
      else if (!u.can_apply) out.push(el("p.muted", {}, t("app_update_noasset")));
    }
  }
  const row = el("div.row", {}, btn(t("app_update_check"), async () => {
    S.appUpdate = await call("UpdateCheck");
    render();
  }));
  if (u && u.can_apply) row.append(btn(t("app_update_install", u.latest), async () => {
    if (!(await ask(t("app_update"), [el("p", {}, t("app_update_ask", u.latest))], t("app_update_install", u.latest)))) return;
    const r = await call("UpdateInstall");
    output(r);
    if (!r.err) S.appUpdate = null;
    render();
    if (!r.err) await restartAfterUpdate(u.latest);
  }, "primary"));
  out.push(row);
  return out;
}

// restartAfterUpdate warns that archivum closes and opens again (the new
// binary only runs in a new process), counts down and restarts; "Later"
// leaves it for the next start.
async function restartAfterUpdate(ver) {
  const dlg = document.getElementById("dlg");
  let left = 10;
  const count = el("p.muted", {}, t("app_restart_in", left));
  const tick = setInterval(() => {
    left--;
    if (left <= 0) dlg.close("ok");
    else count.textContent = t("app_restart_in", left);
  }, 1000);
  const go = await ask(t("app_restart_title"), [el("p", {}, t("app_restart_msg", ver)), count],
    t("app_restart_now"), false, false, t("app_restart_later"));
  clearInterval(tick);
  if (!go) {
    output({ out: t("app_restart_later_note") });
    return;
  }
  const r = await call("RestartApp");
  if (r.err) output(r);
}

// syncSection = the tray timer's settings: interval, pause, last run and a
// manual "Sync now" (any remote; the timer itself only uses Cloudsync).
async function syncSection() {
  const st = await call("AutoSync");
  const out = [el("h2", {}, t("sync_auto")), el("p.muted", {}, t("sync_auto_hint"))];
  if (!st.remote) return out.concat(el("p.warn-text", {}, t("sync_no_remote")));
  if (!st.cloud) out.push(el("p", {}, t("sync_needs_cloud")));
  else {
    const pause = el("input", { type: "checkbox", id: "sync-pause", checked: st.paused });
    pause.addEventListener("change", async () => { output(await call("SetSyncPaused", pause.checked)); render(); });
    const iv = el("input.num", { type: "number", id: "sync-interval", min: "5", max: "1440", value: String(st.interval) });
    out.push(el("label.check", {}, pause, t("sync_pause_label")),
      el("div.form", {}, el("label", {}, t("sync_interval")),
        el("div.row", {}, iv, btn(t("save"), async () => { output(await call("SetSyncInterval", Number(iv.value))); render(); }))));
    if (st.gameRunning) out.push(el("p.warn-text", {}, t("sync_game_running")));
    out.push(el("p.muted", {}, st.lastSync ? t("sync_last", st.lastSync) : t("sync_never")));
    if (st.lastError) out.push(el("p.warn-text", {}, t("error_prefix") + st.lastError));
  }
  out.push(el("div.row", {}, btn(t("sync_now"), async () => {
    const s = await call("SyncNow");
    const lines = [t("sync_result", s.pushed, s.downloaded, s.conflicts)];
    if (s.downloaded > 0) lines.push(t("notify_downloaded", s.downloaded));
    if (s.conflicts > 0) lines.push(t("notify_conflicts", s.conflicts));
    output({ out: lines.join("\n"), err: (s.errors || []).join("; ") });
    render();
  }, "primary")));
  return out;
}

async function settingsCloudsync() {
  const st = await call("CloudStatus");
  const head = [el("h1", {}, el("img.page-logo", { src: "img/cloudsync.png", alt: "" }), t("side_cloudsync")), el("p.muted", {}, t("cloud_intro"))];
  if (st.signedIn) return head.concat(await cloudAccount(st));
  const signup = S.cloudSignup === true;
  const field = (label, input) => [el("label", {}, label), input];
  const server = el("input.grow.mono", { type: "url", spellcheck: "false", value: S.cloudServer || st.defaultServer });
  const user = el("input.grow", { type: "text", spellcheck: "false", autocomplete: "username" });
  const pw = el("input.grow", { type: "password", autocomplete: signup ? "new-password" : "current-password" });
  const pw2 = el("input.grow", { type: "password", autocomplete: "new-password" });
  const pcName = el("div.row", {}, el("b", {}, st.device),
    btn(t("cloud_device_change"), () => { S.side.settings = "device"; render(); }));
  const email = el("input.grow", { type: "email" });
  const invite = el("input.grow.mono", { type: "text", spellcheck: "false" });
  const mode = el("div.row.seg", {},
    el("button.btn" + (signup ? "" : ".primary"), { type: "button", onclick: () => { S.cloudSignup = false; S.cloudServer = server.value; render(); } }, t("cloud_mode_signin")),
    el("button.btn" + (signup ? ".primary" : ""), { type: "button", onclick: () => { S.cloudSignup = true; S.cloudServer = server.value; render(); } }, t("cloud_mode_signup")));
  const form = el("div.form", {},
    field(t("cloud_server"), server), field(t("cloud_username"), user), field(t("cloud_password"), pw),
    signup ? field(t("cloud_password_again"), pw2) : null,
    field(t("cloud_device"), el("div", {}, el("p.muted", {}, t("cloud_device_hint")), pcName)),
    signup ? field(t("cloud_email"), email) : null,
    signup ? field(t("cloud_invite"), invite) : null);
  const go = async () => {
    if (signup && pw.value !== pw2.value) { output({ err: t("cloud_pw_mismatch") }); return; }
    const r = await call("CloudSignIn", server.value.trim(), user.value.trim(), pw.value, signup, email.value.trim(), invite.value.trim());
    pw.value = ""; pw2.value = "";
    output({ out: r.out, err: r.err });
    if (r.err) return;
    if (r.recovery) {
      const body = [el("p", {}, t("cloud_recovery_text")), el("pre.recovery", {}, r.recovery)];
      // shown until confirmed: closing with Esc would lose the key
      while (!(await ask(t("cloud_recovery_title"), body, t("cloud_recovery_ok"), false, true))) { /* again */ }
    }
    S.cloudServer = "";
    await refreshPrefs(); // the account's language and theme may apply now
    render();
  };
  return head.concat(mode, form, el("div.row", {}, btn(signup ? t("cloud_signup") : t("cloud_signin"), go, "primary")));
}

async function cloudAccount(st) {
  const out = [el("div.item", {}, el("div.item-main", {},
    el("b", {}, t("cloud_signed_as", st.username)),
    el("div.muted.mono", {}, t("cloud_since", st.server, st.since)),
    st.err ? el("div.warn-text", {}, t("cloud_offline", st.err)) : el("div", {}, t("cloud_storage", st.used, st.quota, st.backups))),
  btn(t("cloud_signout"), async () => {
    if (!(await ask(t("cloud_signout"), [el("p", {}, t("cloud_signout_ask", st.server))], t("cloud_signout"), true))) return;
    output(await call("CloudSignOut"));
    render();
  }, "danger"))];
  if (st.err) return out;
  const devs = (await call("CloudDevices")) || [];
  out.push(el("h2", {}, t("cloud_devices")));
  for (const d of devs) {
    out.push(el("div.item", {}, el("div.item-main", {},
      el("b", {}, d.name || d.id), d.current ? el("span.pill.ok", {}, t("cloud_this_pc")) : null,
      el("div.muted.mono", {}, d.id + "  " + t("cloud_last_used", d.lastUsed || "-"))),
    d.current ? null : btn(t("cloud_remove_device"), async () => {
      if (!(await ask(t("cloud_remove_device"), [el("p", {}, t("cloud_remove_ask", d.name || d.id))], t("cloud_remove_device"), true))) return;
      output(await call("CloudRemoveDevice", d.id));
      render();
    }, "danger")));
  }
  return out;
}

// settingsDevice = this install's sync identity (name, comment, id) and,
// with Cloudsync, the account's PCs from the encrypted device registry.
async function settingsDevice() {
  const d = await call("Devices");
  const out = [el("h1", {}, t("side_device")), el("p.muted", {}, t("device_intro"))];
  if (d.err) return out.concat(el("p.warn-text", {}, t("error_prefix") + d.err));
  const name = el("input.grow", { type: "text", id: "device-name", maxlength: "64", value: d.this.name });
  const comment = el("input.grow", { type: "text", id: "device-comment", maxlength: "200", value: d.this.comment, placeholder: t("device_comment_hint") });
  out.push(el("div.form", {}, el("label", {}, t("device_name")), name, el("label", {}, t("device_comment")), comment),
    el("p.muted.mono", {}, t("device_id", d.this.id)),
    el("div.row", {}, btn(t("save"), async () => {
      output(await call("SetDevice", name.value.trim(), comment.value.trim()));
      render();
    }, "primary")));
  out.push(el("h2", {}, t("device_account")));
  if (!d.cloud) return out.concat(el("p.muted", {}, t("device_not_cloud")));
  if (d.cloudErr) return out.concat(el("p.warn-text", {}, t("error_prefix") + d.cloudErr));
  out.push(el("p.muted", {}, t("device_account_hint")));
  out.push(el("div.row", {},
    btn(t("settings_push"), async () => output(await call("SettingsPush")), "primary"),
    btn(t("settings_pull"), () => pullSettings(""))));
  for (const p of d.devices || []) {
    out.push(el("div.item", {}, el("div.item-main", {},
      el("b", {}, p.name || p.id), p.current ? el("span.pill.ok", {}, t("cloud_this_pc")) : null,
      p.comment ? el("div", {}, p.comment) : null,
      el("div.muted.mono", {}, p.id + "  " + t("device_seen", p.seen || "-") + "  " + t("device_backups", p.backups))),
    p.current ? null : btn(t("device_adopt"), async () => {
      if (!(await ask(t("device_adopt"), [el("p", {}, t("device_adopt_ask", p.name || p.id))], t("device_adopt")))) return;
      await pullSettings(p.id);
    }),
    p.current ? null : btn(t("device_forget"), async () => {
      if (!(await ask(t("device_forget"), [el("p", {}, t("device_forget_ask", p.name || p.id))], t("device_forget"), true))) return;
      output(await call("ForgetDevice", p.id));
      render();
    }, "danger")));
  }
  if (d.legacy > 0) out.push(el("p.muted", {}, t("device_legacy", d.legacy)));
  return out;
}

// pullSettings applies the account's settings (as = adopt that PC) and
// picks up a language change.
async function pullSettings(as) {
  const r = await call("SettingsPull", as);
  output(r);
  if (!r.err) await refreshPrefs();
  render();
}

// settingsAddons: opt-in handler for the CurseForge site's Install button.
async function settingsAddons() {
  const st = await call("CurseForgeLinks");
  const s = await call("GetSettings");
  const trash = el("input.num", { type: "number", min: "0", max: "3650", id: "trash-days", value: String(s.trashDays || 0) });
  const trashPart = [el("h2", {}, t("trash_days")), el("p.muted", {}, t("trash_days_hint")),
    el("div.row", {}, trash, el("span.muted", {}, t("days_off_hint")),
      btn(t("save"), async () => { output(await call("SetTrashDays", Number(trash.value))); render(); }, "primary"))];
  const out = [el("h1", {}, t("side_addons_settings")), el("h2", {}, t("cf_links")), el("p.muted", {}, t("cf_links_hint"))];
  if (st.err) return out.concat(el("p.warn-text", {}, t("error_prefix") + st.err), ...trashPart);
  const box = el("input", { type: "checkbox", id: "cf-links", checked: st.on });
  box.addEventListener("change", async () => {
    output(await call("SetCurseForgeLinks", box.checked));
    render();
  });
  out.push(el("label.check", {}, box, t("cf_links_label")),
    el("p.muted.mono", {}, t("cf_links_current", st.current || t("cf_links_none"))),
    el("p.muted.mono", {}, st.where),
    el("p.muted", {}, t("cf_links_report")), ...trashPart);
  return out;
}

const PAGES = {
  "settings/device": settingsDevice, "settings/addons": settingsAddons,
  "games/home": gamesHome, "games/add": gamesAdd,
  "addons/diff": addonsDiff, "addons/manage": addonsManage, "addons/install": addonsInstall, "addons/queue": addonsQueue,
  "settings/backups": settingsBackups, "settings/general": settingsGeneral, "settings/cloudsync": settingsCloudsync,
};

// refreshPrefs re-reads the prefs the account's settings may have changed.
async function refreshPrefs() {
  const b = await api().Init();
  S.lang = b.lang; S.theme = b.theme || ""; S.compact = !!b.sideCompact; S.updateNoCompare = !!b.updateNoCompare;
  applyTheme();
}

// ---- boot ------------------------------------------------------------------

async function boot() {
  const b = await api().Init();
  S.lang = b.lang; S.texts = b.texts; S.version = b.version; S.compact = !!b.sideCompact;
  S.theme = b.theme || "";
  applyTheme();
  document.getElementById("version").textContent = b.version;
  for (const tab of document.querySelectorAll(".tab")) {
    tab.addEventListener("click", () => { S.tab = tab.dataset.tab; render(); });
  }
  document.getElementById("flag").addEventListener("click", async () => {
    S.lang = S.lang === "pt-BR" ? "en" : "pt-BR";
    const r = await call("SetLang", S.lang);
    if (r.err) output(r);
    render();
  });
  // Optional start page for screenshots/tests: #tab/side
  const m = location.hash.match(/^#(\w+)\/(\w+)$/);
  if (m && SIDES[m[1]]) { S.tab = m[1]; S.side[m[1]] = m[2]; }
  output(null);
  render();
  pollLinks();
}

// pollLinks picks up curseforge:// links handed to archivum (at start or
// by a second launch) and opens Addons > Install with the link.
async function pollLinks() {
  try {
    const page = await api().TakePage(); // a notice's "Open"
    const m = page && page.match(/^(\w+)\/(\w+)$/);
    if (m && SIDES[m[1]]) {
      S.tab = m[1]; S.side[m[1]] = m[2];
      await render();
    }
    const uri = await api().TakeURI();
    if (uri) {
      S.pendingLink = uri;
      S.tab = "addons"; S.side.addons = "install";
      output({ out: t("link_received", uri) });
      await render();
    }
  } catch (e) { /* window closing */ }
  setTimeout(pollLinks, 1500);
}

window.addEventListener("DOMContentLoaded", () => {
  // the Wails runtime module sets window.wails once it has loaded
  const wait = () => (window.wails && window.wails.Call ? boot() : setTimeout(wait, 20));
  wait();
});
