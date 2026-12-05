// archivum site, documentation page: shows the repo's docs/*.md (copied in
// by site/build.sh) with a small Markdown renderer. No libraries; raw HTML
// in the Markdown is escaped, never interpreted.
"use strict";

// Pages in menu order (file name without .md under /docs/<lang>/).
const PAGES = ["installation", "gui", "backups", "restore", "sync", "games-and-flavors", "cli", "roadmap", "CHANGELOG", "development"];
const DEFAULT_PAGE = "installation";

let page = new URLSearchParams(location.search).get("p") || DEFAULT_PAGE;
if (!PAGES.includes(page)) page = DEFAULT_PAGE;

// ---- Markdown -------------------------------------------------------------
const esc = (s) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

// GitLab-style heading anchors (same rule the docs' links are checked with).
function slug(text) {
  return text.trim().replace(/[`*]/g, "").toLowerCase()
    .replace(/[^\p{L}\p{N}_\- ]/gu, "").replace(/ /g, "-");
}

// Turns a link target found in docs/<lang>/<page>.md into a site URL.
function linkTarget(href) {
  if (/^(https?:|mailto:)/i.test(href)) return { url: href, ext: true };
  if (href.startsWith("#")) return { url: href };
  const [path, hash] = href.split("#");
  const base = path.split("/").pop();
  if (/\.md$/i.test(base)) {
    const p = base.replace(/\.md$/i, "");
    if (PAGES.includes(p)) return { url: "/docs.html?p=" + p + (hash ? "#" + hash : "") };
    if (p === "README") return { url: "/" };
  }
  if (/\.(png|jpe?g|svg|webp)$/i.test(base) && /(^|\/)img\//.test(path)) return { url: "/assets/" + base };
  // anything else lives in the repository
  const clean = path.replace(/^(\.\.\/)+/, "").replace(/^\.\//, "");
  return { url: REPO_URL ? REPO_URL + "/-/blob/main/" + clean + (hash ? "#" + hash : "") : "#", ext: true };
}

function inline(src) {
  // code spans first, kept out of the other rules
  const codes = [];
  let s = src.replace(/`([^`]+)`/g, (_, c) => { codes.push("<code>" + esc(c) + "</code>"); return "\u0000" + (codes.length - 1) + "\u0000"; });
  s = esc(s);
  s = s.replace(/!\[([^\]]*)\]\(([^)\s]+)\)/g, (_, alt, href) => '<img src="' + esc(linkTarget(href).url) + '" alt="' + alt + '" loading="lazy">');
  s = s.replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (_, text, href) => {
    const l = linkTarget(href.replace(/&amp;/g, "&"));
    return '<a href="' + esc(l.url) + '"' + (l.ext ? ' rel="noopener"' : "") + ">" + text + "</a>";
  });
  s = s.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
  s = s.replace(/(^|[^\w*])\*([^*\s][^*]*)\*(?!\w)/g, "$1<em>$2</em>");
  s = s.replace(/(^|[^\w])_([^_\s][^_]*)_(?!\w)/g, "$1<em>$2</em>");
  return s.replace(/\u0000(\d+)\u0000/g, (_, i) => codes[+i]);
}

function render(md) {
  const lines = md.replace(/\r/g, "").split("\n");
  const out = [];
  const seen = {};
  let i = 0;
  const isBlank = (l) => /^\s*$/.test(l);
  const listRe = /^(\s*)([-*+]|\d+[.)])\s+(.*)$/;

  function list(start) {
    // nested lists by indentation
    const m0 = lines[start].match(listRe);
    const indent = m0[1].length;
    const ordered = /\d/.test(m0[2]);
    const items = [];
    const addText = (s) => {
      const b = items[items.length - 1].blocks;
      if (b.length && b[b.length - 1].text) b[b.length - 1].text.push(s);
      else b.push({ text: [s] });
    };
    let j = start;
    while (j < lines.length) {
      const m = lines[j].match(listRe);
      if (m && m[1].length === indent) {
        items.push({ blocks: [{ text: [m[3]] }] });
        j++;
      } else if (m && m[1].length > indent) {
        const [html, next] = list(j);
        items[items.length - 1].blocks.push({ html });
        j = next;
      } else if (!isBlank(lines[j]) && lines[j].startsWith(" ".repeat(indent + 1)) && items.length) {
        const f = lines[j].match(/^(\s*)```/);
        if (f) {
          // fenced code inside the item
          const body = [];
          j++;
          while (j < lines.length && !/^\s*```/.test(lines[j])) body.push(lines[j++].slice(f[1].length));
          j++;
          items[items.length - 1].blocks.push({ html: "<pre><code>" + esc(body.join("\n")) + "</code></pre>" });
        } else {
          addText(lines[j].trim());
          j++;
        }
      } else if (isBlank(lines[j]) && j + 1 < lines.length && (lines[j + 1].match(listRe) || []).length && lines[j + 1].match(listRe)[1].length >= indent) {
        j++;
      } else break;
    }
    const tag = ordered ? "ol" : "ul";
    const html = "<" + tag + ">" + items.map((it) => "<li>" +
      it.blocks.map((b, k) => (b.text ? (k ? "<p>" + inline(b.text.join(" ")) + "</p>" : inline(b.text.join(" "))) : b.html)).join("") + "</li>").join("") + "</" + tag + ">";
    return [html, j];
  }

  while (i < lines.length) {
    const l = lines[i];
    if (isBlank(l)) { i++; continue; }
    // the "other language" line at the top of every doc: the flag does that here
    if (/^>\s*(🇧🇷|🇺🇸)/u.test(l)) { i++; continue; }
    const fence = l.match(/^(\s*)```\s*(\S*)/);
    if (fence) {
      const body = [];
      i++;
      while (i < lines.length && !/^\s*```/.test(lines[i])) body.push(lines[i++].slice(fence[1].length));
      i++;
      out.push("<pre><code>" + esc(body.join("\n")) + "</code></pre>");
      continue;
    }
    const h = l.match(/^(#{1,6})\s+(.*?)\s*#*$/);
    if (h) {
      let id = slug(h[2]);
      if (seen[id] !== undefined) { seen[id]++; id += "-" + seen[id]; } else seen[id] = 0;
      const n = h[1].length;
      out.push("<h" + n + ' id="' + esc(id) + '">' + inline(h[2]) + '<a class="anchor" href="#' + esc(id) + '" aria-hidden="true">#</a></h' + n + ">");
      i++;
      continue;
    }
    if (/^\s*([-*_])(\s*\1){2,}\s*$/.test(l)) { out.push("<hr>"); i++; continue; }
    if (/^\|/.test(l) && i + 1 < lines.length && /^\|?\s*:?-{3,}/.test(lines[i + 1])) {
      const cells = (row) => row.trim().replace(/^\||\|$/g, "").split(/(?<!\\)\|/).map((c) => inline(c.trim().replace(/\\\|/g, "|")));
      const head = cells(l);
      i += 2;
      const rows = [];
      while (i < lines.length && /^\|/.test(lines[i])) rows.push(cells(lines[i++]));
      out.push('<div class="table"><table><thead><tr>' + head.map((c) => "<th>" + c + "</th>").join("") + "</tr></thead><tbody>" +
        rows.map((r) => "<tr>" + r.map((c) => "<td>" + c + "</td>").join("") + "</tr>").join("") + "</tbody></table></div>");
      continue;
    }
    if (/^>/.test(l)) {
      const body = [];
      while (i < lines.length && /^>/.test(lines[i])) body.push(lines[i++].replace(/^>\s?/, ""));
      out.push("<blockquote>" + render(body.join("\n")) + "</blockquote>");
      continue;
    }
    if (listRe.test(l)) {
      const [html, next] = list(i);
      out.push(html);
      i = next;
      continue;
    }
    const para = [];
    while (i < lines.length && !isBlank(lines[i]) && !/^(#{1,6}\s|```|>|\|)/.test(lines[i].trim()) && !listRe.test(lines[i])) para.push(lines[i++].trim());
    if (!para.length) { out.push("<p>" + inline(lines[i++]) + "</p>"); continue; }
    out.push("<p>" + inline(para.join(" ")) + "</p>");
  }
  return out.join("\n");
}

// ---- page ----------------------------------------------------------------
function fillNav() {
  const ul = $("doc-list");
  ul.replaceChildren();
  for (const p of PAGES) {
    const li = document.createElement("li");
    const a = document.createElement("a");
    a.href = "/docs.html?p=" + p;
    a.textContent = t("docs." + p);
    if (p === page) a.className = "active";
    li.append(a);
    ul.append(li);
  }
}

async function load() {
  const doc = $("doc");
  try {
    const r = await fetch("/docs/" + (lang === "en" ? "en" : "pt-BR") + "/" + page + ".md");
    if (!r.ok) throw new Error(r.status);
    doc.innerHTML = render(await r.text());
    const h1 = doc.querySelector("h1");
    document.title = "archivum: " + (h1 ? h1.textContent.replace(/#$/, "") : t("docs." + page));
    if (location.hash) {
      const target = document.getElementById(decodeURIComponent(location.hash.slice(1)));
      if (target) target.scrollIntoView();
    }
  } catch {
    doc.replaceChildren();
    const p = document.createElement("p");
    p.className = "muted"; p.textContent = t("docs.missing");
    doc.append(p);
  }
}

$("docs-toggle").addEventListener("click", () => document.body.classList.toggle("docs-open"));
langHooks.push(fillNav, load);
applyTexts();
