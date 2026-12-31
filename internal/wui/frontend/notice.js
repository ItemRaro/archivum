// archivum's own notice (internal/wui/notice.go): one small window per
// notice, drawn with the app's theme. Plain JS like app.js; the texts come
// from the tray app (already translated) and only go into textContent.
"use strict";

const SVC = "github.com/ItemRaro/archivum/internal/wui.NoticeService.";
const svc = (name, ...args) => window.wails.Call.ByName(SVC + name, ...args);

async function start() {
  const n = await svc("Data");
  document.documentElement.dataset.theme = n.theme || "dark";
  document.getElementById("toast-title").textContent = n.title || "";
  document.getElementById("toast-body").textContent = n.body || "";
  const open = document.getElementById("toast-open");
  const close = document.getElementById("toast-close");
  open.textContent = n.open || "Open";
  close.textContent = n.close || "Close";
  let finished = false;
  const done = (answer) => {
    if (finished) return;
    finished = true;
    document.getElementById("toast").classList.add("leaving");
    setTimeout(() => svc("Done", answer), 180);
  };
  open.addEventListener("click", () => done("open"));
  close.addEventListener("click", () => done("close"));
  document.getElementById("toast-x").addEventListener("click", () => done("close"));
  // the time left runs down in the bar; the pointer over the notice holds it
  const total = Math.max(3, n.seconds || 12) * 1000;
  const bar = document.getElementById("toast-bar");
  let left = total, last = performance.now(), held = false;
  const toast = document.getElementById("toast");
  toast.addEventListener("mouseenter", () => { held = true; toast.classList.add("held"); });
  toast.addEventListener("mouseleave", () => { held = false; toast.classList.remove("held"); });
  const tick = (now) => {
    if (!held) left -= now - last;
    last = now;
    bar.style.width = Math.max(0, (left / total) * 100) + "%";
    if (left <= 0) done("close");
    else if (!finished) requestAnimationFrame(tick);
  };
  // fonts first, so the height measured is the drawn one
  try { await document.fonts.ready; } catch (e) { /* no font API */ }
  await svc("Fit", Math.ceil(toast.getBoundingClientRect().height));
  toast.classList.add("shown");
  requestAnimationFrame((now) => { last = now; tick(now); });
}

window.addEventListener("DOMContentLoaded", () => {
  const wait = () => (window.wails && window.wails.Call ? start() : setTimeout(wait, 20));
  wait();
});
